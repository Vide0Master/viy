package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxImage bounds one picture; the page cuts and shrinks it before sending.
const MaxImage = 8 << 20

var (
	imageKinds = []string{"logo", "logoDark", "banner"}
	// A service's logo is named after the service.
	serviceKind = regexp.MustCompile(`^service(?:Dark)?-([0-9]+)$`)
	// No SVG: it can carry scripts, and the page sends ordinary pictures only.
	imageTypes = []string{"image/png", "image/jpeg", "image/webp"}
	accent     = regexp.MustCompile(`^(#[0-9a-f]{6})?$`)
)

// Appearance is how the pages look to everyone. Empty values are Viy's own.
type Appearance struct {
	Title     string `json:"title"`
	Accent    string `json:"accent"`
	HideTitle bool   `json:"hideTitle"` // the logo says the name itself
	// Images has the version of every picture there is, by its kind.
	Images map[string]string `json:"images,omitempty"`
}

func (a *Appearance) clean() string {
	a.Title, a.Accent = strings.TrimSpace(a.Title), strings.ToLower(a.Accent)
	if utf8.RuneCountInString(a.Title) > maxName {
		return "title"
	}
	if !accent.MatchString(a.Accent) {
		return "accent"
	}
	return ""
}

func (d *DB) Appearance(ctx context.Context) (a Appearance, err error) {
	var value []byte
	err = d.SQL.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'appearance'`).Scan(&value)
	if err == nil {
		err = json.Unmarshal(value, &a)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return a, err
	}
	rows, err := d.SQL.QueryContext(ctx, `SELECT kind, version FROM images WHERE kind IN ('logo', 'logoDark', 'banner')`)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	a.Images = map[string]string{}
	for rows.Next() {
		var kind, version string
		if err := rows.Scan(&kind, &version); err != nil {
			return a, err
		}
		a.Images[kind] = version
	}
	return a, rows.Err()
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func saveAppearance(ctx context.Context, x execer, a Appearance) error {
	if field := a.clean(); field != "" {
		return Invalid{field}
	}
	a.Images = nil
	value, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = x.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('appearance', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, value)
	return err
}

// SaveAppearance saves everything but the pictures.
func (d *DB) SaveAppearance(ctx context.Context, a Appearance) error {
	return saveAppearance(ctx, d.SQL, a)
}

func saveImage(ctx context.Context, x execer, kind string, data []byte) error {
	if m := serviceKind.FindStringSubmatch(kind); m != nil {
		var n int
		if err := x.QueryRowContext(ctx, `SELECT count(*) FROM services WHERE id = ?`, m[1]).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
	} else if !slices.Contains(imageKinds, kind) {
		return Invalid{"kind"}
	}
	typ := http.DetectContentType(data)
	if len(data) > MaxImage || !slices.Contains(imageTypes, typ) {
		return Invalid{"image"}
	}
	sum := sha256.Sum256(data)
	// A replaced picture is gone at once, so nothing piles up.
	_, err := x.ExecContext(ctx, `INSERT OR REPLACE INTO images (kind, version, type, data) VALUES (?, ?, ?, ?)`, kind, hex.EncodeToString(sum[:8]), typ, data)
	return err
}

func (d *DB) SaveImage(ctx context.Context, kind string, data []byte) error {
	return saveImage(ctx, d.SQL, kind, data)
}

func (d *DB) DeleteImage(ctx context.Context, kind string) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM images WHERE kind = ?`, kind)
	return err
}

func (d *DB) Image(ctx context.Context, kind string) (data []byte, typ string, err error) {
	err = d.SQL.QueryRowContext(ctx, `SELECT data, type FROM images WHERE kind = ?`, kind).Scan(&data, &typ)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return data, typ, err
}

// Brand is the appearance as the exported file holds it.
type Brand struct {
	Appearance
	Files map[string][]byte `json:"files,omitempty"`
}

func (d *DB) brand(ctx context.Context) (*Brand, error) {
	a, err := d.Appearance(ctx)
	if err != nil {
		return nil, err
	}
	b := &Brand{Appearance: a, Files: map[string][]byte{}}
	for kind := range a.Images {
		if b.Files[kind], _, err = d.Image(ctx, kind); err != nil {
			return nil, err
		}
	}
	b.Images = nil
	return b, nil
}

func restoreBrand(ctx context.Context, tx *sql.Tx, b *Brand) error {
	if err := saveAppearance(ctx, tx, b.Appearance); err != nil {
		return prefixed(err, "appearance")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM images WHERE kind IN ('logo', 'logoDark', 'banner')`); err != nil {
		return err
	}
	for kind, data := range b.Files {
		if err := saveImage(ctx, tx, kind, data); err != nil {
			return prefixed(err, "appearance")
		}
	}
	return nil
}

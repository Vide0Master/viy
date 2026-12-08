package db

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

var png = []byte("\x89PNG\r\n\x1a\n0000")

func TestAppearance(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for field, a := range map[string]Appearance{
		"title":  {Title: strings.Repeat("я", 81)},
		"accent": {Accent: "red"},
	} {
		var invalid Invalid
		if err := d.SaveAppearance(ctx, a); !errors.As(err, &invalid) || invalid.Field != field {
			t.Fatal(field, err)
		}
	}
	if err := d.SaveAppearance(ctx, Appearance{Title: "  Status  ", Accent: "#AA0011", HideTitle: true}); err != nil {
		t.Fatal(err)
	}
	for kind, data := range map[string][]byte{"favicon": png, "logo": []byte("<svg onload=alert(1)>")} {
		if err := d.SaveImage(ctx, kind, data); err == nil {
			t.Fatal("accepted", kind)
		}
	}
	if err := d.SaveImage(ctx, "logo", append(png, make([]byte, MaxImage)...)); err == nil {
		t.Fatal("accepted an oversized image")
	}
	if err := d.SaveImage(ctx, "logo", png); err != nil {
		t.Fatal(err)
	}
	data, typ, err := d.Image(ctx, "logo")
	if err != nil || typ != "image/png" || !bytes.Equal(data, png) {
		t.Fatal(typ, err)
	}
	a, err := d.Appearance(ctx)
	if err != nil || a.Title != "Status" || a.Accent != "#aa0011" || !a.HideTitle || a.Images["logo"] == "" {
		t.Fatal(a, err)
	}

	// The exported file carries it all; a restore puts it back.
	e, err := d.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteImage(ctx, "logo"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Image(ctx, "logo"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := d.SaveAppearance(ctx, Appearance{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Restore(ctx, e); err != nil {
		t.Fatal(err)
	}
	if b, err := d.Appearance(ctx); err != nil || b.Title != "Status" || b.Images["logo"] != a.Images["logo"] {
		t.Fatal(b, err)
	}
	// A file from an earlier version says nothing of it and changes nothing.
	e.Appearance = nil
	if _, err := d.Restore(ctx, e); err != nil {
		t.Fatal(err)
	}
	if b, _ := d.Appearance(ctx); b.Title != "Status" {
		t.Fatal(b)
	}
}

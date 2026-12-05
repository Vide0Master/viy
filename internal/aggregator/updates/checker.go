package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

const (
	githubAPI  = "https://api.github.com"
	perPage    = 100
	maxPages   = 5
	maxAnswer  = 8 << 20
	maxMessage = 180
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

var (
	ErrOff   = errors.New("update checks are off")
	ErrLocal = errors.New("a local build has no version to compare")

	errNotFound  = errors.New("not_found") // no such repository, or it is private
	errOvertaken = errors.New("the setting changed during the check")
	errTooMany   = errors.New("GitHub: too many releases to reach the installed version")
)

type Options struct {
	DB           *db.DB
	Installed    string
	Changelog    string // "" for a local build
	Now          func() time.Time
	BaseURL      string        // "" is GitHub itself
	First, Every time.Duration // 0: one minute, six hours
}

// View is what the admin sees.
type View struct {
	Installed string     `json:"installed"`
	Channel   string     `json:"channel"`
	Enabled   bool       `json:"enabled"`
	Latest    string     `json:"latest"`
	Releases  []Release  `json:"releases"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Error     string     `json:"error,omitempty"` // "not_found", or what went wrong
}

// Checker remembers the last answer in memory. mu is never held while asking GitHub.
type Checker struct {
	o        Options
	checking chan struct{} // holds one token: one check at a time

	mu        sync.Mutex
	enabled   bool
	gen       int // grows when the setting changes; older answers are dropped
	latest    string
	releases  []Release
	checkedAt time.Time
	problem   string
}

func New(ctx context.Context, o Options) (*Checker, error) {
	if o.BaseURL == "" {
		o.BaseURL = githubAPI
	}
	if o.First == 0 {
		o.First = time.Minute
	}
	if o.Every == 0 {
		o.Every = 6 * time.Hour
	}
	enabled, err := o.DB.UpdateChecks(ctx)
	if err != nil {
		return nil, err
	}
	return &Checker{o: o, enabled: enabled, checking: make(chan struct{}, 1)}, nil
}

// Run checks on schedule until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	timer := time.NewTimer(c.o.First)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_ = c.Check(ctx) // off or local: nothing to do; failures are in the view
			timer.Reset(c.o.Every)
		}
	}
}

// Check asks GitHub now. A failed request is reported in the view, not returned.
func (c *Checker) Check(ctx context.Context) error {
	if channel(c.o.Installed) == "" {
		return ErrLocal
	}
	// Not a mutex: whoever waits has to be able to leave, or shutdown waits for GitHub.
	select {
	case c.checking <- struct{}{}:
		defer func() { <-c.checking }()
	case <-ctx.Done():
		return nil
	}
	c.mu.Lock()
	enabled, gen := c.enabled, c.gen
	c.mu.Unlock()
	if !enabled {
		return ErrOff
	}
	all, complete, err := c.fetch(ctx, gen)
	if ctx.Err() != nil {
		return nil // shutting down, or the admin left
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return nil
	}
	c.checkedAt = c.o.Now()
	if err != nil {
		message := []rune(err.Error())
		c.problem = string(message[:min(len(message), maxMessage)])
		return nil
	}
	latest, releases := newer(c.o.Installed, all)
	if latest == "" && !complete {
		c.problem = errTooMany.Error()
		return nil
	}
	c.problem, c.latest, c.releases = "", latest, releases
	return nil
}

func (c *Checker) current(gen int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return gen == c.gen
}

// fetch reads pages until one reaches what is installed: many dev builds may lie above a release.
func (c *Checker) fetch(ctx context.Context, gen int) (all []githubRelease, complete bool, err error) {
	installed, _ := parse(c.o.Installed)
	for page := 1; page <= maxPages; page++ {
		if !c.current(gen) {
			return nil, false, errOvertaken
		}
		list, err := c.page(ctx, page)
		if err != nil {
			return nil, false, err
		}
		all = append(all, list...)
		reached := slices.ContainsFunc(list, func(r githubRelease) bool {
			f, ok := inChannel(channel(c.o.Installed), r)
			return ok && !installed.less(f.number)
		})
		if len(list) < perPage || reached {
			return all, true, nil
		}
	}
	return all, false, nil
}

// page sends nothing about this installation but the program's name.
func (c *Checker) page(ctx context.Context, page int) ([]githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.o.BaseURL+"/repos/Vide0Master/viy/releases?per_page="+strconv.Itoa(perPage)+"&page="+strconv.Itoa(page), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "viy")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub: HTTP %d", res.StatusCode)
	}
	var list []githubRelease
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&list); err != nil {
		return nil, fmt.Errorf("GitHub: unreadable answer: %w", err)
	}
	return list, nil
}

func (c *Checker) SetEnabled(ctx context.Context, on bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.o.DB.SetUpdateChecks(ctx, on); err != nil {
		return err
	}
	if on != c.enabled {
		c.enabled = on
		c.gen++
		c.latest, c.releases, c.checkedAt, c.problem = "", nil, time.Time{}, ""
	}
	return nil
}

func (c *Checker) View() View {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := View{Installed: c.o.Installed, Channel: channel(c.o.Installed), Enabled: c.enabled,
		Latest: c.latest, Releases: append([]Release{}, c.releases...), Error: c.problem}
	if !c.checkedAt.IsZero() {
		at := c.checkedAt
		v.CheckedAt = &at
	}
	return v
}

func (c *Checker) Changelog() string { return c.o.Changelog }

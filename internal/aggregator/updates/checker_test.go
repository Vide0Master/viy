package updates

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

var ctx = context.Background()

type github struct {
	mu    sync.Mutex
	calls int
	// answer writes page n, counting from 1.
	answer func(w http.ResponseWriter, page int)
}

func releases(tags ...string) func(http.ResponseWriter, int) {
	return func(w http.ResponseWriter, page int) {
		list := []githubRelease{}
		if page == 1 {
			list = published(tags...)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
}

func (g *github) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

func (g *github) set(answer func(http.ResponseWriter, int)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.answer = answer
}

func setup(t *testing.T, o Options, answer func(http.ResponseWriter, int)) (*Checker, *github) {
	t.Helper()
	g := &github{answer: answer}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/Vide0Master/viy/releases" || r.URL.Query().Get("per_page") != "100" ||
			r.Header.Get("User-Agent") != "viy" || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request", r.URL, r.Header)
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		g.mu.Lock()
		g.calls++
		answer := g.answer
		g.mu.Unlock()
		answer(w, page)
	}))
	t.Cleanup(srv.Close)
	if o.DB == nil {
		d, err := db.Open(filepath.Join(t.TempDir(), "viy.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		o.DB = d
	}
	if o.Installed == "" {
		o.Installed = "0.1.0"
	}
	o.BaseURL, o.Now = srv.URL, time.Now
	c, err := New(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	return c, g
}

func check(t *testing.T, c *Checker) View {
	t.Helper()
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	return c.View()
}

func TestFinds(t *testing.T) {
	c, _ := setup(t, Options{}, releases("v0.2.0", "v0.1.0"))
	if v := c.View(); !v.Enabled || v.Channel != "release" || v.Installed != "0.1.0" || v.Releases == nil || v.CheckedAt != nil {
		t.Fatalf("%+v", v)
	}
	if v := check(t, c); v.Latest != "0.2.0" || len(v.Releases) != 1 || v.CheckedAt == nil || v.Error != "" {
		t.Fatalf("%+v", v)
	}
}

func TestOffAndLocalAskNothing(t *testing.T) {
	c, g := setup(t, Options{First: time.Millisecond, Every: time.Millisecond}, releases("v0.2.0"))
	if err := c.SetEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	local, l := setup(t, Options{Installed: "dev", First: time.Millisecond, Every: time.Millisecond}, releases("v0.2.0"))
	if err := c.Check(ctx); !errors.Is(err, ErrOff) {
		t.Fatal(err)
	}
	if err := local.Check(ctx); !errors.Is(err, ErrLocal) {
		t.Fatal(err)
	}
	for _, c := range []*Checker{c, local} {
		short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		c.Run(short)
		cancel()
	}
	if g.count() != 0 || l.count() != 0 {
		t.Fatal(g.count(), l.count())
	}
}

func TestSettingSurvivesRestart(t *testing.T) {
	c, _ := setup(t, Options{}, releases())
	if err := c.SetEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	again, _ := setup(t, Options{DB: c.o.DB}, releases())
	if again.View().Enabled {
		t.Fatal("on again")
	}
}

func TestFailureKeepsResult(t *testing.T) {
	c, g := setup(t, Options{}, releases("v0.2.0"))
	check(t, c)
	for want, answer := range map[string]func(http.ResponseWriter, int){
		"GitHub: HTTP 403": func(w http.ResponseWriter, _ int) {
			w.WriteHeader(403)
			_, _ = w.Write([]byte("<html>rate limit</html>"))
		},
		"not_found": func(w http.ResponseWriter, _ int) { w.WriteHeader(404) },
		"":          func(w http.ResponseWriter, _ int) { _, _ = w.Write([]byte("<html>" + string(make([]byte, 5000)))) },
	} {
		g.set(answer)
		v := check(t, c)
		if v.Latest != "0.2.0" || len(v.Releases) != 1 || v.Error == "" || len(v.Error) >= 200 || want != "" && v.Error != want {
			t.Fatalf("%q %+v", want, v)
		}
	}
	g.set(releases("v0.3.0"))
	if v := check(t, c); v.Error != "" || v.Latest != "0.3.0" {
		t.Fatalf("%+v", v)
	}
}

// full is a page of a hundred dev builds newer than 0.1.0.
func full(w http.ResponseWriter, page int) {
	var tags []string
	for i := range 100 {
		tags = append(tags, "v0.2.1-dev."+strconv.Itoa(1000-page*100+i))
	}
	_ = json.NewEncoder(w).Encode(published(tags...))
}

func TestPages(t *testing.T) {
	c, g := setup(t, Options{}, func(w http.ResponseWriter, page int) {
		if page == 1 {
			full(w, page)
			return
		}
		releases("v0.2.0", "v0.1.0")(w, 1)
	})
	if v := check(t, c); v.Latest != "0.2.0" || g.count() != 2 {
		t.Fatalf("%+v %d", v, g.count())
	}
	c, g = setup(t, Options{}, func(w http.ResponseWriter, _ int) {
		var tags []string
		for range 99 {
			tags = append(tags, "v0.2.1-dev.1")
		}
		_ = json.NewEncoder(w).Encode(published(append(tags, "v0.1.0")...))
	})
	if check(t, c); g.count() != 1 {
		t.Fatal(g.count())
	}
	c, g = setup(t, Options{}, full)
	if check(t, c); g.count() != 5 {
		t.Fatal(g.count())
	}
}

func TestTurnedOffMidCheck(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	c, g := setup(t, Options{}, func(w http.ResponseWriter, page int) {
		if page == 1 {
			close(entered)
			<-release
		}
		full(w, page)
	})
	done := make(chan error)
	go func() { done <- c.Check(ctx) }()
	<-entered
	seen := make(chan View)
	go func() { seen <- c.View() }()
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Error("the page waits for GitHub")
	}
	if err := c.SetEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	if v := c.View(); g.count() != 1 || v.Latest != "" || v.CheckedAt != nil {
		t.Fatalf("%d %+v", g.count(), v)
	}
	if err := c.SetEnabled(ctx, true); err != nil {
		t.Fatal(err)
	}
	if v := c.View(); v.Latest != "" {
		t.Fatalf("a half-done check was kept: %+v", v)
	}
}

func TestRunSchedule(t *testing.T) {
	c, g := setup(t, Options{First: 10 * time.Millisecond, Every: 10 * time.Millisecond}, releases())
	running, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(running)
	}()
	for deadline := time.Now().Add(5 * time.Second); g.count() < 3; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(g.count())
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop")
	}
}

// Running out of pages before reaching what is installed must not read as "nothing newer".
func TestTooManyReleasesIsNotUpToDate(t *testing.T) {
	c, _ := setup(t, Options{}, full) // dev builds only, which the release channel skips
	if v := check(t, c); v.Latest != "" || v.Error == "" {
		t.Fatalf("%+v", v)
	}
	c, _ = setup(t, Options{Installed: "0.1.0-dev.1"}, full)
	if v := check(t, c); v.Latest == "" || v.Error != "" {
		t.Fatalf("what was found is still worth telling: %+v", v)
	}
}

// A check waiting for another one gives up with its context, so shutdown does not wait for GitHub.
func TestWaitingCheckStopsWithItsContext(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	c, _ := setup(t, Options{}, func(w http.ResponseWriter, page int) {
		close(entered)
		<-release
		releases()(w, page)
	})
	first := make(chan error)
	go func() { first <- c.Check(ctx) }()
	<-entered
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	second := make(chan error)
	go func() { second <- c.Check(short) }()
	select {
	case <-second:
	case <-time.After(time.Second):
		t.Error("stuck behind the other check")
		defer func() { <-second }()
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}

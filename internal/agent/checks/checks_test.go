package checks

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func probe(t *testing.T, spec *viyv1.CheckSpec) *viyv1.CheckResult {
	t.Helper()
	if spec.TimeoutS == 0 {
		spec.TimeoutS = 2
	}
	r := Probe(context.Background(), spec)
	if r.Id != spec.Id || r.Revision != spec.Revision {
		t.Fatalf("result for another check: %v", r)
	}
	return r
}

func web(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func TestHTTPOk(t *testing.T) {
	r := probe(t, &viyv1.CheckSpec{Id: 7, Revision: 2, Type: "http", Target: web(t, status(200))})
	if !r.Ok || r.Code != 200 || r.Error != "" {
		t.Fatal(r)
	}
}

func TestHTTPStatus(t *testing.T) {
	url := web(t, status(503))
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: url}); r.Ok || r.Code != 503 || r.Error == "" {
		t.Fatal(r)
	}
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: url, ExpectCode: 503}); !r.Ok {
		t.Fatal(r)
	}
}

func TestHTTPRedirects(t *testing.T) {
	url := web(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/next", http.StatusMovedPermanently)
			return
		}
		w.WriteHeader(204)
	})
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: url}); !r.Ok || r.Code != 204 {
		t.Fatal(r)
	}
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: url, ExpectCode: 301}); !r.Ok || r.Code != 301 {
		t.Fatal(r)
	}
	loop := web(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) })
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: loop}); r.Ok {
		t.Fatal(r)
	}
}

func TestHTTPBadCertificate(t *testing.T) {
	s := httptest.NewTLSServer(status(200))
	t.Cleanup(s.Close)
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: s.URL}); r.Ok {
		t.Fatal(r)
	}
	if r := probe(t, &viyv1.CheckSpec{Type: "http", Target: s.URL, SkipVerify: true}); !r.Ok {
		t.Fatal(r)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func TestHTTPNeverAnswers(t *testing.T) {
	// Connections land in the backlog and nothing ever reads them.
	ln := listen(t)
	start := time.Now()
	r := probe(t, &viyv1.CheckSpec{Type: "http", Target: "http://" + ln.Addr().String(), TimeoutS: 1})
	if took := time.Since(start); r.Ok || r.Error == "" || took > 2*time.Second || r.LatencyMs < 900 {
		t.Fatal(r, took)
	}
}

func TestTCP(t *testing.T) {
	ln := listen(t)
	if r := probe(t, &viyv1.CheckSpec{Type: "tcp", Target: ln.Addr().String()}); !r.Ok {
		t.Fatal(r)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	if r := probe(t, &viyv1.CheckSpec{Type: "tcp", Target: addr}); r.Ok || r.Error == "" {
		t.Fatal(r)
	}
}

func TestErrorIsShortAndValid(t *testing.T) {
	r := probe(t, &viyv1.CheckSpec{Type: "tcp", Target: strings.Repeat("\xff", 500) + ":1"})
	if r.Ok || len([]rune(r.Error)) > 200 || !strings.HasPrefix(strings.ToValidUTF8(r.Error, "?"), r.Error) {
		t.Fatal(len(r.Error), r.Error)
	}
}

func TestUnknownType(t *testing.T) {
	if r := probe(t, &viyv1.CheckSpec{Type: "icmp"}); r.Ok || r.Error == "" {
		t.Fatal(r)
	}
}

// fake counts probes and how many of one check run at once.
type fake struct {
	mu            sync.Mutex
	takes         time.Duration
	runs, current map[int64]int
	overlap       bool
	results       []*viyv1.CheckResult
}

func newScheduler(t *testing.T, takes time.Duration) (*Scheduler, *fake) {
	t.Helper()
	f := &fake{takes: takes, runs: map[int64]int{}, current: map[int64]int{}}
	s := New(context.Background(), func(ctx context.Context, spec *viyv1.CheckSpec) *viyv1.CheckResult {
		f.mu.Lock()
		f.runs[spec.Id]++
		f.current[spec.Id]++
		f.overlap = f.overlap || f.current[spec.Id] > 1
		f.mu.Unlock()
		select {
		case <-time.After(f.takes):
		case <-ctx.Done():
		}
		f.mu.Lock()
		f.current[spec.Id]--
		f.mu.Unlock()
		return &viyv1.CheckResult{Ok: true}
	}, func(r *viyv1.CheckResult) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.results = append(f.results, r)
	}, func() time.Time { return time.UnixMilli(1234) })
	s.unit = 10 * time.Millisecond
	t.Cleanup(s.Close)
	return s, f
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.results)
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out")
		}
	}
}

func spec(id, revision int64) *viyv1.CheckSpec {
	return &viyv1.CheckSpec{Id: id, Revision: revision, IntervalS: 2, TimeoutS: 1}
}

func TestSchedulerRunsAndStops(t *testing.T) {
	s, f := newScheduler(t, 0)
	s.Set([]*viyv1.CheckSpec{spec(1, 3)})
	eventually(t, func() bool { return f.count() >= 3 })
	s.Set(nil)
	n := f.count()
	time.Sleep(100 * time.Millisecond)
	if f.count() != n {
		t.Fatal("results after removal")
	}
	if r := f.results[0]; r.Id != 1 || r.Revision != 3 || r.UnixMs != 1234 {
		t.Fatal(r)
	}
}

func TestSchedulerNoOverlap(t *testing.T) {
	s, f := newScheduler(t, 50*time.Millisecond)
	s.Set([]*viyv1.CheckSpec{spec(1, 1)})
	eventually(t, func() bool { return f.count() >= 3 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.overlap {
		t.Fatal("two runs of one check at once")
	}
}

func TestSchedulerKeepsUnchanged(t *testing.T) {
	s, f := newScheduler(t, 0)
	slow := &viyv1.CheckSpec{Id: 1, Revision: 1, IntervalS: 100000, TimeoutS: 1}
	s.Set([]*viyv1.CheckSpec{slow})
	eventually(t, func() bool { return f.count() == 1 })
	s.Set([]*viyv1.CheckSpec{slow})
	time.Sleep(100 * time.Millisecond)
	if f.count() != 1 {
		t.Fatal("restarted an unchanged check")
	}
	s.Set([]*viyv1.CheckSpec{{Id: 1, Revision: 2, IntervalS: 100000, TimeoutS: 1}})
	eventually(t, func() bool { return f.count() == 2 })
}

func TestSchedulerCloseStops(t *testing.T) {
	s, f := newScheduler(t, time.Hour)
	s.Set([]*viyv1.CheckSpec{spec(1, 1)})
	eventually(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.runs[1] == 1 })
	s.Close()
	s.Set([]*viyv1.CheckSpec{spec(2, 1)})
	time.Sleep(50 * time.Millisecond)
	if f.count() != 0 || f.runs[2] != 0 {
		t.Fatal("still working after Close")
	}
}

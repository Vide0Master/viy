package link

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/config"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"net"
)

// panel is an aggregator whose administrator has set, or not set, the agent's settings.
type panel struct {
	s   *server
	hub *hub.Hub

	mu    sync.Mutex
	wants *viyv1.Settings
}

func newPanel(t *testing.T, s *server) *panel {
	t.Helper()
	p := &panel{s: s}
	p.hub = hub.New(s.store, func(_ context.Context, got string) (string, bool, error) { return "alpha", got == token, nil }, []string{"alpha"}, time.Now, nil)
	p.hub.Dictated = func(context.Context, string) *viyv1.Settings {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.wants
	}
	return p
}

func (p *panel) start(t *testing.T) *panel {
	t.Helper()
	ln, err := net.Listen("tcp", p.s.addr)
	if err != nil {
		t.Fatal(err)
	}
	g := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&p.s.cert)))
	viyv1.RegisterAgentServiceServer(g, p.hub)
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	return p
}

func (p *panel) dictate(s *viyv1.Settings) {
	p.mu.Lock()
	p.wants = s
	p.mu.Unlock()
	p.hub.Refresh()
}

func (p *panel) reported() (*viyv1.Settings, string) {
	a, _ := p.hub.Reported("alpha")
	return a.Settings, a.SettingsError
}

// settings is what a plain agent of server s runs with.
func settings(s *server) *viyv1.Settings {
	return &viyv1.Settings{Server: s.addr, Fingerprint: s.fingerprint, IntervalS: 1, Host: true, Checks: true}
}

func write(t *testing.T, path, address, fingerprint string, host bool) {
	t.Helper()
	enabled := "false"
	if host {
		enabled = "true"
	}
	text := "# mine\nserver: " + address + "\ntoken: " + token + "\nfingerprint: " + fingerprint + "\nhost:\n  enabled: " + enabled + "\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// agent runs from a file, as it does for real.
func agent(t *testing.T, address, fingerprint string) string {
	t.Helper()
	every := watchEvery
	watchEvery = 100 * time.Millisecond
	path := filepath.Join(t.TempDir(), "agent.yaml")
	write(t, path, address, fingerprint, true)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Run(ctx, cfg, (&recorder{}).collect)
	}()
	t.Cleanup(func() { cancel(); <-done; watchEvery = every })
	return path
}

func inFile(path string) config.Config {
	c, _ := config.Load(path)
	return c
}

func connected(p *panel) func() bool {
	return func() bool { s, _ := p.reported(); return s != nil }
}

func TestDictatedSettingsAreAppliedAndWritten(t *testing.T) {
	p := newPanel(t, newServer(t)).start(t)
	path := agent(t, p.s.addr, p.s.fingerprint)
	waitFor(t, 10*time.Second, connected(p))
	if got, _ := p.reported(); !proto.Equal(got, settings(p.s)) {
		t.Fatal(got)
	}
	// Nothing is set yet, so the owner's file stays as written.
	if data, _ := os.ReadFile(path); !strings.HasPrefix(string(data), "# mine") {
		t.Fatalf("%s", data)
	}
	want := settings(p.s)
	want.IntervalS, want.Host, want.Docker, want.DockerExclude = 2, false, true, []string{"db"}
	p.dictate(want)
	waitFor(t, 10*time.Second, func() bool {
		c := inFile(path)
		got, problem := p.reported()
		return !c.Host.Enabled && c.Interval == 2*time.Second && c.Docker.Enabled && slices.Equal(c.Docker.Exclude, []string{"db"}) &&
			c.Token == token && proto.Equal(got, want) && problem == ""
	})
	a, _ := p.hub.Reported("alpha")
	if slices.Contains(a.Modules, "host") || !slices.Contains(a.Modules, "checks") {
		t.Fatal(a.Modules)
	}
}

func TestWrongAddressNeverStrands(t *testing.T) {
	p := newPanel(t, newServer(t)).start(t)
	path := agent(t, p.s.addr, p.s.fingerprint)
	waitFor(t, 10*time.Second, connected(p))
	want := settings(p.s)
	want.Server = "127.0.0.1:1"
	p.dictate(want)
	waitFor(t, 20*time.Second, func() bool { _, problem := p.reported(); return strings.Contains(problem, "127.0.0.1:1") })
	if c := inFile(path); c.Server != p.s.addr {
		t.Fatal(c.Server)
	}
	have := len(p.s.stored())
	waitFor(t, 10*time.Second, func() bool { return len(p.s.stored()) > have+1 })
	// Putting the address right clears the complaint.
	p.dictate(settings(p.s))
	waitFor(t, 10*time.Second, func() bool { _, problem := p.reported(); return problem == "" })
}

func TestMovesToProvenAddress(t *testing.T) {
	old := newPanel(t, newServer(t)).start(t)
	next := newPanel(t, newServer(t)).start(t)
	path := agent(t, old.s.addr, old.s.fingerprint)
	waitFor(t, 10*time.Second, connected(old))
	old.dictate(settings(next.s))
	waitFor(t, 20*time.Second, func() bool {
		c := inFile(path)
		return c.Server == next.s.addr && c.Fingerprint == next.s.fingerprint && len(next.s.stored()) > 2
	})
}

func TestFileRulesWhileAway(t *testing.T) {
	p := newPanel(t, newServer(t)).start(t)
	path := agent(t, "127.0.0.1:1", p.s.fingerprint)
	time.Sleep(500 * time.Millisecond)
	write(t, path, p.s.addr, p.s.fingerprint, true)
	waitFor(t, 20*time.Second, connected(p))
}

func TestManualEditIsUndoneWhileDictated(t *testing.T) {
	p := newPanel(t, newServer(t))
	p.wants = settings(p.s)
	p.start(t)
	path := agent(t, p.s.addr, p.s.fingerprint)
	waitFor(t, 10*time.Second, connected(p))
	time.Sleep(500 * time.Millisecond)
	write(t, path, p.s.addr, p.s.fingerprint, false)
	waitFor(t, 10*time.Second, func() bool { return inFile(path).Host.Enabled })
}

func TestAbandonedChecksAreLeftOut(t *testing.T) {
	list := []*viyv1.CheckSpec{{Id: 1, Type: "docker", Target: "db"}, {Id: 2, Type: "docker", Target: "web"}, {Id: 3, Type: "tcp", Target: "db"}}
	var c config.Config
	c.Checks.Enabled = true
	c.Docker.Exclude = []string{"db"}
	ids := func() (out []int64) {
		for _, s := range wanted(c, list) {
			out = append(out, s.Id)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []int64{2, 3}) {
		t.Fatal(got)
	}
	c.Checks.Enabled = false
	if got := ids(); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestLeftToTheAgentTheFileRulesAgain(t *testing.T) {
	p := newPanel(t, newServer(t)).start(t)
	path := agent(t, p.s.addr, p.s.fingerprint)
	waitFor(t, 10*time.Second, connected(p))
	want := settings(p.s)
	want.Server = "127.0.0.1:1"
	p.dictate(want)
	waitFor(t, 20*time.Second, func() bool { _, problem := p.reported(); return problem != "" })
	p.dictate(nil) // the session stays up
	waitFor(t, 10*time.Second, func() bool { _, problem := p.reported(); return problem == "" })
	write(t, path, p.s.addr, p.s.fingerprint, false)
	waitFor(t, 10*time.Second, func() bool { s, _ := p.reported(); return !s.Host })
	if inFile(path).Host.Enabled {
		t.Fatal("the edit was undone")
	}
}

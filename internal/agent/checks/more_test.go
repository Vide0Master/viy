package checks

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func TestHTTPSReportsCertificate(t *testing.T) {
	s := httptest.NewTLSServer(status(200))
	t.Cleanup(s.Close)
	r := probe(t, &viyv1.CheckSpec{Type: "http", Target: s.URL, SkipVerify: true})
	if !r.Ok || r.CertExpiresUnix != s.Certificate().NotAfter.Unix() {
		t.Fatal(r)
	}
}

func TestTLS(t *testing.T) {
	s := httptest.NewTLSServer(status(200))
	t.Cleanup(s.Close)
	target := s.Listener.Addr().String()
	if r := probe(t, &viyv1.CheckSpec{Type: "tls", Target: target, SkipVerify: true}); !r.Ok || r.CertExpiresUnix != s.Certificate().NotAfter.Unix() {
		t.Fatal(r)
	}
	// Nobody trusts the test certificate.
	if r := probe(t, &viyv1.CheckSpec{Type: "tls", Target: target}); r.Ok || !strings.Contains(r.Error, "certificate") {
		t.Fatal(r)
	}
}

func TestTLSBanner(t *testing.T) {
	s := httptest.NewTLSServer(status(200))
	t.Cleanup(s.Close)
	l, err := tls.Listen("tcp", "127.0.0.1:0", s.TLS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = io.WriteString(c, "220 mail.example.com ESMTP\r\n")
				_ = c.Close()
			}()
		}
	}()
	spec := func(want string) *viyv1.CheckSpec {
		return &viyv1.CheckSpec{Type: "tls", Target: l.Addr().String(), SkipVerify: true, Expect: want}
	}
	if r := probe(t, spec("ESMTP")); !r.Ok {
		t.Fatal(r)
	}
	if r := probe(t, spec("IMAP")); r.Ok || !strings.Contains(r.Error, "220 mail.example.com") {
		t.Fatal(r)
	}
}

// resolver answers A and TXT questions about known.test and nothing else.
func resolver(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(buf[:n]) != nil || len(m.Questions) != 1 {
				continue
			}
			q := m.Questions[0]
			m.Response, m.Authoritative, m.Additionals = true, true, nil
			h := dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 60}
			switch {
			case q.Name.String() != "known.test.":
				m.RCode = dnsmessage.RCodeNameError
			case q.Type == dnsmessage.TypeA:
				m.Answers = []dnsmessage.Resource{{Header: h, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 7}}}}
			case q.Type == dnsmessage.TypeTXT:
				m.Answers = []dnsmessage.Resource{{Header: h, Body: &dnsmessage.TXTResource{TXT: []string{"v=spf1 -all"}}}}
			}
			out, err := m.Pack()
			if err == nil {
				_, _ = conn.WriteTo(out, from)
			}
		}
	}()
	return conn.LocalAddr().String()
}

func TestDNS(t *testing.T) {
	at := resolver(t)
	ask := func(name, record, expect string) *viyv1.CheckResult {
		return probe(t, &viyv1.CheckSpec{Type: "dns", Target: name, Record: record, Expect: expect, Resolver: at})
	}
	for _, r := range []*viyv1.CheckResult{ask("known.test", "A", ""), ask("known.test", "A", "192.0.2.7"), ask("known.test", "TXT", "SPF1")} {
		if !r.Ok {
			t.Fatal(r)
		}
	}
	if r := ask("known.test", "A", "192.0.2.8"); r.Ok || !strings.Contains(r.Error, "192.0.2.7") {
		t.Fatal(r)
	}
	for _, r := range []*viyv1.CheckResult{ask("unknown.test", "A", ""), ask("known.test", "MX", ""), ask("known.test", "SOA", "")} {
		if r.Ok || r.Error == "" {
			t.Fatal(r)
		}
	}
}

// engine plays the parts of the Docker API an agent reads.
func engine(t *testing.T, events chan string) *Docker {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("an agent only reads, got %s", r.Method)
		}
		switch r.URL.Path {
		case "/containers/web/json":
			_, _ = io.WriteString(w, `{"State":{"Status":"running","Running":true,"Health":{"Status":"healthy"}},"RestartCount":3}`)
		case "/containers/sick/json":
			_, _ = io.WriteString(w, `{"State":{"Status":"running","Running":true,"Health":{"Status":"unhealthy"}}}`)
		case "/containers/gone/json":
			_, _ = io.WriteString(w, `{"State":{"Status":"exited","Running":false}}`)
		case "/containers/web/stats":
			_, _ = io.WriteString(w, `{"cpu_stats":{"cpu_usage":{"total_usage":300},"system_cpu_usage":2000,"online_cpus":2},
				"precpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":1000},
				"memory_stats":{"usage":5000,"stats":{"inactive_file":1000}}}`)
		case "/containers/json":
			if r.URL.Query().Get("all") != "1" {
				t.Error("stopped containers are named too")
			}
			_, _ = io.WriteString(w, `[{"Names":["/web"]},{"Names":["/api-1","/web/alias"]},{"Names":["/bad name"]},{"Names":["/gone"]}]`)
		case "/events":
			f := w.(http.Flusher)
			f.Flush()
			for {
				select {
				case line := <-events:
					_, _ = io.WriteString(w, line+"\n")
					f.Flush()
				case <-r.Context().Done():
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return dockerAt(func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", s.Listener.Addr().String())
	})
}

func TestDocker(t *testing.T) {
	d := engine(t, nil)
	run := func(name string) *viyv1.CheckResult {
		return Prober{Docker: d}.Probe(context.Background(), &viyv1.CheckSpec{Type: "docker", Target: name, TimeoutS: 2})
	}
	r := run("web")
	if c := r.Container; !r.Ok || c == nil || c.State != "running" || c.Restarts != 3 || c.CpuPercent != 40 || c.MemoryBytes != 4000 {
		t.Fatal(r)
	}
	if r := run("sick"); r.Ok || !strings.Contains(r.Error, "unhealthy") {
		t.Fatal(r)
	}
	if r := run("gone"); r.Ok || r.Container.State != "exited" {
		t.Fatal(r)
	}
	for _, name := range []string{"absent", "../events", "web/stats"} {
		if r := run(name); r.Ok || r.Error == "" || r.Container != nil {
			t.Fatal(name, r)
		}
	}
	if r := probe(t, &viyv1.CheckSpec{Type: "docker", Target: "web"}); r.Ok || !strings.Contains(r.Error, "turned off") {
		t.Fatal(r)
	}
}

// A container that dies is looked at straight away, not at the next interval.
func TestDockerEventsPokeTheCheck(t *testing.T) {
	events := make(chan string)
	d := engine(t, events)
	s, f := newScheduler(t, 0)
	s.unit = time.Second
	s.Set([]*viyv1.CheckSpec{
		{Id: 1, Type: "docker", Target: "web", IntervalS: 3600},
		{Id: 2, Type: "docker", Target: "other", IntervalS: 3600},
	})
	eventually(t, func() bool { return f.count() == 2 })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); d.Watch(ctx, s.Poke) }()
	events <- `{"Type":"container","Action":"die","Actor":{"Attributes":{"name":"web"}}}`
	eventually(t, func() bool { return f.count() == 3 })
	cancel()
	<-done
	if f.runs[1] != 2 || f.runs[2] != 1 {
		t.Fatal(f.runs)
	}
}

func TestDockerNames(t *testing.T) {
	names, err := engine(t, nil).Names(context.Background())
	// Sorted; what no check could name is left out; a link alias is not a container.
	if err != nil || strings.Join(names, ",") != "api-1,gone,web" {
		t.Fatal(names, err)
	}
}

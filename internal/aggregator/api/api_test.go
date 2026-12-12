package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/history"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/aggregator/notify"
	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

const email, password = "owner@example.com", "correct-horse"

type env struct {
	db      *db.DB
	auth    *auth.Auth
	hub     *hub.Hub
	srv     *httptest.Server
	client  *http.Client
	options Options

	telegram *telegramtest.Fake
}

func setup(t *testing.T) *env {
	t.Helper()
	return setupWith(t, nil)
}

func setupWith(t *testing.T, change func(*Options)) *env {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	a, err := auth.New(d, dir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := metrics.NewStore(5 * time.Minute)
	mon := monitor.New(time.Now)
	if err := Reload(context.Background(), d, mon); err != nil {
		t.Fatal(err)
	}
	h := hub.New(store, d.LookupToken, nil, time.Now, mon)
	h.Dictated = Dictated(d)
	telegram := telegramtest.New(t)
	notifier, err := notify.New(context.Background(), notify.Options{DB: d, Now: time.Now, BaseURL: telegram.URL(),
		Snapshot: func() monitor.Snapshot { return mon.Snapshot(h.Capable()) }})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{History: history.New(d, time.Now), Changelog: "# Changelog\n", Notify: notifier, DB: d, Auth: a, Hub: h, Store: store, Monitor: mon,
		Server: "viy.example.com:9443", Fingerprint: "sha256:abc",
		Static: fstest.MapFS{"index.html": {Data: []byte("<title>Viy</title>")}, "assets/app.js": {Data: []byte("console.log(1)")}}}
	if change != nil {
		change(&options)
	}
	srv := httptest.NewServer(New(options))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &env{d, a, h, srv, &http.Client{Jar: jar}, options, telegram}
}

func (e *env) do(t *testing.T, method, path, body string, header ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, strings.TrimSpace(string(data))
}

func (e *env) expect(t *testing.T, method, path, body string, code int, want string) string {
	t.Helper()
	res, got := e.do(t, method, path, body)
	if res.StatusCode != code || !strings.Contains(got, want) {
		t.Fatalf("%s %s: %d %s, want %d %s", method, path, res.StatusCode, got, code, want)
	}
	return got
}

func (e *env) register(t *testing.T) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"secret": e.auth.SetupSecret(), "email": email, "password": password})
	e.expect(t, "POST", "/api/setup", string(body), 204, "")
}

func (e *env) createAgent(t *testing.T, name string) (token, config string) {
	t.Helper()
	res, body := e.do(t, "POST", "/api/agents", `{"name":"`+name+`"}`)
	var out struct{ Name, Token, Config string }
	if res.StatusCode != 201 || res.Header.Get("Cache-Control") != "no-store" || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("create: %d %s", res.StatusCode, body)
	}
	return out.Token, out.Config
}

func TestProtectedRoutesNeedSession(t *testing.T) {
	e := setup(t)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/agents"}, {"POST", "/api/agents"}, {"DELETE", "/api/agents/a"},
		{"GET", "/api/agents/a/metrics?name=host.cpu.percent"}, {"GET", "/api/stream"}, {"POST", "/api/logout"},
	} {
		e.expect(t, route.method, route.path, `{"name":"a"}`, 401, `"unauthorized"`)
	}
	if names, _ := e.db.Agents(context.Background()); len(names) != 0 {
		t.Fatal(names)
	}
}

func TestSetupLoginFlow(t *testing.T) {
	e := setup(t)
	e.expect(t, "GET", "/api/state", "", 200, `{"canLogin":true,"canReset":false,"loggedIn":false,"needsSetup":true,"version":"dev"}`)
	e.expect(t, "POST", "/api/setup", `{"secret":"no","email":"a@b.cd","password":"0123456789"}`, 401, `"wrong_secret"`)
	e.expect(t, "POST", "/api/setup", `{"secret":"`+e.auth.SetupSecret()+`","email":"x","password":"0123456789"}`, 400, `"bad_email"`)
	e.expect(t, "POST", "/api/setup", `{"secret":"`+e.auth.SetupSecret()+`","email":"a@b.cd","password":"short"}`, 400, `"password_length"`)
	e.register(t)
	e.expect(t, "GET", "/api/state", "", 200, `{"canLogin":true,"canReset":false,"loggedIn":true,"needsSetup":false,"version":"dev"}`)
	e.expect(t, "POST", "/api/setup", `{}`, 409, `"already_set_up"`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "GET", "/api/agents", "", 401, "")
	e.expect(t, "POST", "/api/login", `{"email":"`+email+`","password":"wrong-password"}`, 401, `"wrong_credentials"`)
	res, _ := e.do(t, "POST", "/api/login", `{"email":"`+email+`","password":"`+password+`"}`)
	c := res.Cookies()
	if res.StatusCode != 204 || len(c) != 1 || c[0].Name != "viy_session" || !c[0].HttpOnly ||
		c[0].SameSite != http.SameSiteStrictMode || c[0].Path != "/" || c[0].MaxAge != 7*24*3600 {
		t.Fatalf("%d %+v", res.StatusCode, c)
	}
	e.expect(t, "GET", "/api/agents", "", 200, "[]")
}

func TestThrottled(t *testing.T) {
	e := setup(t)
	e.register(t)
	wrong := `{"email":"a@b.cd","password":"wrong-password"}`
	for range 5 {
		e.expect(t, "POST", "/api/login", wrong, 401, "")
	}
	e.expect(t, "POST", "/api/login", wrong, 429, `"throttled"`)
}

func TestCreateAgentReturnsConfigOnce(t *testing.T) {
	e := setup(t)
	e.register(t)
	token, config := e.createAgent(t, "alpha")
	if want := "server: viy.example.com:9443\ntoken: " + token + "\nfingerprint: sha256:abc\n"; config != want {
		t.Fatalf("config %q", config)
	}
	list := e.expect(t, "GET", "/api/agents", "", 200, `"Name":"alpha"`)
	if strings.Contains(list, token) || !strings.Contains(list, `"Online":false`) {
		t.Fatal(list)
	}
	e.expect(t, "POST", "/api/agents", `{"name":"ALPHA"}`, 409, `"exists"`)
	e.expect(t, "POST", "/api/agents", `{"name":"a b"}`, 400, `"bad_name"`)
	e.expect(t, "POST", "/api/agents", `nope`, 400, `"bad_request"`)
}

func TestDeleteRevokes(t *testing.T) {
	e := setup(t)
	e.register(t)
	token, _ := e.createAgent(t, "alpha")
	e.expect(t, "DELETE", "/api/agents/alpha", "", 204, "")
	if _, ok, _ := e.db.LookupToken(context.Background(), token); ok || len(e.hub.Agents()) != 0 {
		t.Fatal("not revoked")
	}
	e.expect(t, "DELETE", "/api/agents/alpha", "", 404, `"not_found"`)
}

func TestRenameKeepsTheKey(t *testing.T) {
	e := setup(t)
	e.register(t)
	token, _ := e.createAgent(t, "alpha")
	e.expect(t, "PUT", "/api/agents/alpha/name", `{"name":"beta"}`, 204, "")
	if name, ok, _ := e.db.LookupToken(context.Background(), token); !ok || name != "beta" {
		t.Fatal(name, ok)
	}
	if got := e.hub.Agents(); len(got) != 1 || got[0].Name != "beta" {
		t.Fatal(got)
	}
	e.createAgent(t, "gamma")
	e.expect(t, "PUT", "/api/agents/beta/name", `{"name":"GAMMA"}`, 409, `"exists"`)
	e.expect(t, "PUT", "/api/agents/beta/name", `{"name":"a b"}`, 400, `"bad_name"`)
	e.expect(t, "PUT", "/api/agents/nobody/name", `{"name":"x"}`, 404, `"not_found"`)
}

func TestCrossOriginPostRejected(t *testing.T) {
	e := setup(t)
	e.register(t)
	res, _ := e.do(t, "POST", "/api/agents", `{"name":"evil"}`, "Sec-Fetch-Site", "cross-site")
	if names, _ := e.db.Agents(context.Background()); res.StatusCode != 403 || len(names) != 0 {
		t.Fatal(res.StatusCode, names)
	}
}

func TestOversizedBody(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.expect(t, "POST", "/api/agents", `{"name":"a","pad":"`+strings.Repeat("x", 5000)+`"}`, 400, `"bad_request"`)
}

func TestStaticAndHeaders(t *testing.T) {
	e := setup(t)
	res, body := e.do(t, "GET", "/", "")
	if res.StatusCode != 200 || !strings.Contains(body, "<title>Viy</title>") ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal(res.StatusCode, body, res.Header)
	}
}

// The page decides what an address shows, so a direct load or reload of any of them must get it.
// A missing file or API route must not: a tab left open across an update would run HTML as a script.
func TestPageAddresses(t *testing.T) {
	e := setup(t)
	for _, path := range []string{"/", "/admin", "/admin/", "/a/b", "/admin?x=1"} {
		res, body := e.do(t, "GET", path, "")
		if res.StatusCode != 200 || !strings.Contains(body, "<title>Viy</title>") ||
			!strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal(path, res.StatusCode, body)
		}
	}
	if res, body := e.do(t, "GET", "/assets/app.js", ""); res.StatusCode != 200 || body != "console.log(1)" {
		t.Fatal(res.StatusCode, body)
	}
	for _, path := range []string{"/api", "/api/nothing", "/assets/gone.js", "/assets", "/assets/"} {
		if res, body := e.do(t, "GET", path, ""); res.StatusCode != 404 {
			t.Fatal(path, res.StatusCode, body)
		}
	}
}

func TestEmptySeriesIsArray(t *testing.T) {
	e := setup(t)
	e.register(t)
	if body := e.expect(t, "GET", "/api/agents/alpha/metrics?name=host.cpu.percent", "", 200, ""); body != "[]" {
		t.Fatal(body)
	}
}

func ingest(t *testing.T, h *hub.Hub, token string) {
	t.Helper()
	ln := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	viyv1.RegisterAgentServiceServer(g, h)
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return ln.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	s, err := viyv1.NewAgentServiceClient(conn).Connect(
		metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+token))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	for _, m := range []*viyv1.AgentMessage{
		{Msg: &viyv1.AgentMessage_Hello{Hello: &viyv1.Hello{UnixMs: now}}},
		{Msg: &viyv1.AgentMessage_Batch{Batch: &viyv1.MetricBatch{Seq: 1, Samples: []*viyv1.Sample{{Name: "host.cpu.percent", UnixMs: now, Value: 42}}}}},
	} {
		if err := s.Send(m); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *env) openStream(t *testing.T) *bufio.Scanner {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/api/stream", nil)
	res, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatal(res.StatusCode, ct)
	}
	// Without it nginx holds the stream back and the signed-in page never leaves "Loading".
	if v := res.Header.Get("X-Accel-Buffering"); v != "no" {
		t.Fatalf("X-Accel-Buffering = %q", v)
	}
	return bufio.NewScanner(res.Body)
}

func TestStreamSendsMetric(t *testing.T) {
	e := setup(t)
	e.register(t)
	token, _ := e.createAgent(t, "alpha")
	lines := e.openStream(t)
	ingest(t, e.hub, token)
	var sawMetric, sawAgents bool
	var event string
	for !(sawMetric && sawAgents) && lines.Scan() {
		if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			event = name
		}
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			sawMetric = sawMetric || (event == "metric" && strings.Contains(data, `"v":42`))
			sawAgents = sawAgents || (event == "agents" && strings.Contains(data, `"alpha"`))
		}
	}
	if !sawMetric || !sawAgents {
		t.Fatalf("metric=%v agents=%v err=%v", sawMetric, sawAgents, lines.Err())
	}
}

func TestStreamEndsOnLogout(t *testing.T) {
	e := setup(t)
	e.register(t)
	lines := e.openStream(t)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	start := time.Now()
	for lines.Scan() {
	}
	if lines.Err() != nil || time.Since(start) > 2*time.Second {
		t.Fatal(lines.Err(), time.Since(start))
	}
}

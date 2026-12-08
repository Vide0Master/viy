package api

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/status"
)

type agentStream = grpc.BidiStreamingClient[viyv1.AgentMessage, viyv1.ServerMessage]

// connectAgent runs a fake agent that can do checks, up to its first check list.
func (e *env) connectAgent(t *testing.T, token string) agentStream {
	t.Helper()
	ln := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	viyv1.RegisterAgentServiceServer(g, e.hub)
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return ln.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	s, err := viyv1.NewAgentServiceClient(conn).Connect(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Hello{Hello: &viyv1.Hello{
		Hostname: "secret-hostname", Modules: []string{"checks"}, UnixMs: time.Now().UnixMilli()}}}); err != nil {
		t.Fatal(err)
	}
	if m, err := s.Recv(); err != nil || m.GetWelcome() == nil {
		t.Fatal(m, err)
	}
	nextList(t, s)
	return s
}

// recv skips the "nothing is dictated" notes that follow each list.
func recv(s agentStream) (*viyv1.ServerMessage, error) {
	for {
		m, err := s.Recv()
		if !m.GetSettings().GetReleased() {
			return m, err
		}
	}
}

func nextList(t *testing.T, s agentStream) []*viyv1.CheckSpec {
	t.Helper()
	m, err := recv(s)
	if err != nil || m.GetCheckList() == nil {
		t.Fatal(m, err)
	}
	return m.GetCheckList().Checks
}

// fail reports n failed runs of a check and waits until they are taken.
func fail(t *testing.T, s agentStream, c *viyv1.CheckSpec, n int) {
	t.Helper()
	batch := &viyv1.MetricBatch{Seq: 1}
	for i := range n {
		batch.Results = append(batch.Results, &viyv1.CheckResult{Id: c.Id, Revision: c.Revision,
			UnixMs: time.Now().Add(time.Duration(i-n) * time.Second).UnixMilli(), Error: "secret-error-text", Code: 502})
	}
	if err := s.Send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Batch{Batch: batch}}); err != nil {
		t.Fatal(err)
	}
	if m, err := recv(s); err != nil || m.GetAck() == nil {
		t.Fatal(m, err)
	}
}

const serviceBody = `{"name":"Site","rule":"all","checks":[{"type":"http","target":"http://secret-target.internal/x","agent":"secret-agent","interval":30,"timeout":5}]}`

// withService registers, adds an agent with one check and connects it.
func (e *env) withService(t *testing.T) (agentStream, *viyv1.CheckSpec, int64) {
	t.Helper()
	e.register(t)
	token, _ := e.createAgent(t, "secret-agent")
	s := e.connectAgent(t, token)
	id := e.create(t, "services", serviceBody)
	list := nextList(t, s)
	if len(list) != 1 {
		t.Fatal(list)
	}
	return s, list[0], id
}

func (e *env) create(t *testing.T, kind, body string) int64 {
	t.Helper()
	var out struct{ ID int64 }
	if err := json.Unmarshal([]byte(e.expect(t, "POST", "/api/"+kind, body, 201, `"id"`)), &out); err != nil || out.ID == 0 {
		t.Fatal(out, err)
	}
	return out.ID
}

type page struct {
	Banner   string
	Statuses []struct {
		ID      int64
		Builtin string
		Color   string
	}
	Groups []struct {
		ID       int64
		Banner   string
		Open     bool
		Name     string
		Services []struct {
			Name   string
			Status int64
		}
	}
}

func (e *env) page(t *testing.T) (page, string) {
	t.Helper()
	res, body := e.do(t, "GET", "/api/public", "")
	var p page
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || json.Unmarshal([]byte(body), &p) != nil {
		t.Fatal(res.StatusCode, body)
	}
	return p, body
}

func (p page) builtinOf(id int64) string {
	for _, s := range p.Statuses {
		if s.ID == id {
			return s.Builtin
		}
	}
	return "?"
}

func TestPublicNeedsNoSession(t *testing.T) {
	p, body := setup(t).page(t)
	if p.Banner != "nodata" || len(p.Statuses) != 1 || p.Statuses[0].Builtin != "nodata" || !strings.Contains(body, `"groups":[]`) {
		t.Fatal(body)
	}
}

func TestPublicLeaksNothing(t *testing.T) {
	e := setup(t)
	s, check, _ := e.withService(t)
	fail(t, s, check, 3)
	e.client.Jar = nil // a visitor
	p, body := e.page(t)
	if p.builtinOf(p.Groups[0].Services[0].Status) != "down" {
		t.Fatal(body)
	}
	for _, secret := range []string{"secret-target", "secret-agent", "secret-hostname", "secret-error", "502", "condition", "checks", "interval", "agent", "effect"} {
		if strings.Contains(body, secret) {
			t.Fatalf("%q in %s", secret, body)
		}
	}
}

func TestServiceStatusOnPage(t *testing.T) {
	e := setup(t)
	s, check, id := e.withService(t)
	group := e.create(t, "groups", `{"name":"Web"}`)
	nextList(t, s)
	e.create(t, "groups", `{"name":"Empty"}`)
	nextList(t, s)
	fail(t, s, check, 3)
	// Moving a service to a group changes nothing about its check.
	e.expect(t, "PUT", "/api/services/"+strconv.FormatInt(id, 10), `{"id":999,"name":"Site","rule":"all","group":`+strconv.FormatInt(group, 10)+
		`,"checks":[{"id":`+strconv.FormatInt(check.Id, 10)+`,"type":"http","target":"http://secret-target.internal/x","agent":"secret-agent","interval":30,"timeout":5}]}`, 200, `"revision":1`)
	p, body := e.page(t)
	if p.Banner != "major" || len(p.Groups) != 1 || p.Groups[0].Name != "Web" || p.builtinOf(p.Groups[0].Services[0].Status) != "down" {
		t.Fatal(body)
	}
}

func TestCreateServiceReachesAgent(t *testing.T) {
	e := setup(t)
	s, check, id := e.withService(t)
	if check.Target != "http://secret-target.internal/x" || check.IntervalS != 30 {
		t.Fatal(check)
	}
	e.expect(t, "DELETE", "/api/services/"+strconv.FormatInt(id, 10), "", 204, "")
	if list := nextList(t, s); len(list) != 0 {
		t.Fatal(list)
	}
}

func TestConfigRoutesNeedSession(t *testing.T) {
	e := setup(t)
	for _, route := range []string{"GET /api/config", "POST /api/order/services",
		"POST /api/statuses", "PUT /api/statuses/1", "DELETE /api/statuses/2",
		"POST /api/groups", "PUT /api/groups/1", "DELETE /api/groups/1",
		"POST /api/services", "PUT /api/services/1", "DELETE /api/services/1"} {
		method, path, _ := strings.Cut(route, " ")
		e.expect(t, method, path, `{"name":"x","rule":"all","ids":[]}`, 401, `"unauthorized"`)
	}
	ctx := context.Background()
	defs, _ := e.db.Statuses(ctx)
	groups, _ := e.db.Groups(ctx)
	services, _ := e.db.Services(ctx)
	if len(defs) != 6 || len(groups) != 0 || len(services) != 0 {
		t.Fatal(defs, groups, services)
	}
}

func TestConfigAnswer(t *testing.T) {
	e := setup(t)
	e.register(t)
	body := e.expect(t, "GET", "/api/config", "", 200, `"builtin":"down"`)
	if !strings.Contains(body, `"groups":[]`) || !strings.Contains(body, `"services":[]`) {
		t.Fatal(body)
	}
}

func TestStatusEditedShowsOnPage(t *testing.T) {
	e := setup(t)
	e.register(t)
	defs, _ := e.db.Statuses(context.Background())
	var none status.Status
	for _, s := range defs {
		if s.Builtin == "nodata" {
			none = s
		}
	}
	e.expect(t, "PUT", "/api/statuses/"+strconv.FormatInt(none.ID, 10), `{"icon":"info","color":"#123456"}`, 200, `"#123456"`)
	if p, body := e.page(t); p.Statuses[0].Color != "#123456" {
		t.Fatal(body)
	}
}

func TestInvalidNamesField(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.expect(t, "POST", "/api/services", `{"name":"x","rule":"all","checks":[{"type":"tcp","target":"nope","interval":30,"timeout":5}]}`, 400, `"field":"checks.0.target"`)
	e.expect(t, "POST", "/api/groups", `{"name":""}`, 400, `"field":"name"`)
	e.expect(t, "POST", "/api/groups", `nope`, 400, `"bad_request"`)
	e.expect(t, "POST", "/api/groups", `{"name":"`+strings.Repeat("x", 70<<10)+`"}`, 400, `"bad_request"`)
	e.expect(t, "PUT", "/api/groups/77", `{"name":"x"}`, 404, `"not_found"`)
	e.expect(t, "PUT", "/api/groups/0", `{"name":"x"}`, 404, `"not_found"`)
	e.expect(t, "DELETE", "/api/services/abc", "", 404, `"not_found"`)
}

func TestBuiltinDelete(t *testing.T) {
	e := setup(t)
	e.register(t)
	defs, _ := e.db.Statuses(context.Background())
	e.expect(t, "DELETE", "/api/statuses/"+strconv.FormatInt(defs[0].ID, 10), "", 409, `"builtin"`)
}

func TestOrder(t *testing.T) {
	e := setup(t)
	e.register(t)
	a, b := e.create(t, "services", `{"name":"a","rule":"all"}`), e.create(t, "services", `{"name":"b","rule":"all"}`)
	e.expect(t, "POST", "/api/order/services", `{"ids":[`+strconv.FormatInt(b, 10)+`,`+strconv.FormatInt(a, 10)+`]}`, 204, "")
	if p, body := e.page(t); p.Groups[0].Services[0].Name != "b" {
		t.Fatal(body)
	}
	e.expect(t, "POST", "/api/order/services", `{"ids":[1]}`, 400, `"field":"ids"`)
	e.expect(t, "POST", "/api/order/agents", `{"ids":[]}`, 400, `"field":"kind"`)
}

func TestRevokeUnassignsChecks(t *testing.T) {
	e := setup(t)
	s, check, _ := e.withService(t)
	fail(t, s, check, 3)
	e.expect(t, "DELETE", "/api/agents/secret-agent", "", 204, "")
	services, _ := e.db.Services(context.Background())
	if services[0].Checks[0].Agent != "" {
		t.Fatal(services)
	}
	if p, body := e.page(t); p.builtinOf(p.Groups[0].Services[0].Status) != "nodata" {
		t.Fatal(body)
	}
}

func TestStreamSendsState(t *testing.T) {
	e := setup(t)
	s, check, _ := e.withService(t)
	fail(t, s, check, 3)
	lines := e.openStream(t)
	var event string
	for lines.Scan() {
		if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			event = name
		}
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && event == "state" {
			if !strings.Contains(data, `"banner":"major"`) || !strings.Contains(data, "secret-error-text") || strings.Contains(data, "secret-target") {
				t.Fatal(data)
			}
			return
		}
	}
	t.Fatal("no state event", lines.Err())
}

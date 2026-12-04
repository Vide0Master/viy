package api

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	viyv1 "viy/gen/viy/v1"
	"viy/internal/aggregator/hub"
	"viy/internal/aggregator/metrics"
)

const token = "test-token-0123456789"

func setup(t *testing.T) (*hub.Hub, *httptest.Server) {
	t.Helper()
	store := metrics.NewStore(5 * time.Minute)
	h := hub.New(store, func(_ context.Context, got string) (string, bool, error) { return "alpha", got == token, nil }, []string{"alpha"}, time.Now)
	srv := httptest.NewServer(New(h, store))
	t.Cleanup(srv.Close)
	return h, srv
}

func get(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("%d %q %s", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	return strings.TrimSpace(string(body))
}

func TestAgentsJSON(t *testing.T) {
	_, srv := setup(t)
	body := get(t, srv.URL+"/api/agents")
	if !strings.Contains(body, `"Name":"alpha"`) || !strings.Contains(body, `"Online":false`) {
		t.Fatal(body)
	}
}

func TestEmptySeriesIsArray(t *testing.T) {
	_, srv := setup(t)
	if body := get(t, srv.URL+"/api/agents/alpha/metrics?name=host.cpu.percent"); body != "[]" {
		t.Fatal(body)
	}
}

func ingest(t *testing.T, h *hub.Hub) {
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
		{Msg: &viyv1.AgentMessage_Batch{Batch: &viyv1.MetricBatch{Seq: 1, Samples: []*viyv1.Sample{{Name: "m", UnixMs: now, Value: 42}}}}},
	} {
		if err := s.Send(m); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStreamSendsMetric(t *testing.T) {
	h, srv := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/stream", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatal(ct)
	}
	ingest(t, h)
	var sawMetric, sawAgents bool
	lines := bufio.NewScanner(res.Body)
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

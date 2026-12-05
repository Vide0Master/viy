package link

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/config"
	"github.com/Vide0Master/viy/internal/pki"
	"github.com/Vide0Master/viy/internal/version"
)

type firstMessage struct {
	viyv1.UnimplementedAgentServiceServer
	got chan *viyv1.AgentMessage
}

func (f firstMessage) Connect(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage]) error {
	m, err := s.Recv()
	if err != nil {
		return err
	}
	select {
	case f.got <- m:
	default:
	}
	<-s.Context().Done()
	return nil
}

func TestHelloCarriesVersion(t *testing.T) {
	old := version.Version
	version.Version = "9.9.9-test"
	t.Cleanup(func() { version.Version = old })

	cert, fingerprint, err := pki.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&cert)))
	fake := firstMessage{got: make(chan *viyv1.AgentMessage, 1)}
	viyv1.RegisterAgentServiceServer(server, fake)
	go func() { _ = server.Serve(ln) }()
	t.Cleanup(server.Stop)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		cfg := config.Config{Server: ln.Addr().String(), Token: "t", Fingerprint: fingerprint, Interval: time.Second}
		_ = Run(ctx, cfg, func(context.Context) ([]*viyv1.Sample, error) { return nil, nil })
	}()
	t.Cleanup(func() { cancel(); <-done })

	select {
	case m := <-fake.got:
		if v := m.GetHello().GetVersion(); v != "9.9.9-test" {
			t.Fatalf("hello version %q", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no hello")
	}
}

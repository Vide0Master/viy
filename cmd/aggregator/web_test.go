package main

import (
	"bufio"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/api"
	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
)

// The read timeout guards against slow clients; it must not cut the live stream.
func TestStreamOutlivesReadTimeout(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(dir + "/viy.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	a, err := auth.New(d, dir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store, mon := metrics.NewStore(time.Minute), monitor.New(time.Now)
	server := newWebServer(api.New(api.Options{DB: d, Auth: a, Store: store, Monitor: mon,
		Hub: hub.New(store, d.LookupToken, nil, time.Now, mon)}))
	if server.ReadHeaderTimeout != 10*time.Second || server.ReadTimeout != 30*time.Second ||
		server.IdleTimeout != 2*time.Minute || server.WriteTimeout != 0 {
		t.Fatal("timeouts")
	}
	server.ReadTimeout = time.Second
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = server.Close() })

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	url := "http://" + ln.Addr().String()
	res, err := client.Post(url+"/api/setup", "application/json",
		strings.NewReader(`{"secret":"`+a.SetupSecret()+`","email":"a@b.cd","password":"0123456789"}`))
	if err != nil || res.StatusCode != 204 {
		t.Fatal(res, err)
	}
	_ = res.Body.Close()
	res, err = client.Get(url + "/api/stream")
	if err != nil || res.StatusCode != 200 {
		t.Fatal(res, err)
	}
	defer res.Body.Close()
	start := time.Now()
	for lines := bufio.NewScanner(res.Body); lines.Scan(); {
		if time.Since(start) > 2500*time.Millisecond {
			return
		}
	}
	t.Fatal("stream ended after", time.Since(start))
}

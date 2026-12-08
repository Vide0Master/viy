// Package checks runs the probes the aggregator asks an agent for.
package checks

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

const (
	defaultTimeout = 5 * time.Second
	maxRedirects   = 10
	maxError       = 200
)

// Prober runs checks. Docker is nil unless this agent may read the Docker socket.
type Prober struct{ Docker *Docker }

// Probe runs one check once, without Docker.
func Probe(ctx context.Context, spec *viyv1.CheckSpec) *viyv1.CheckResult {
	return Prober{}.Probe(ctx, spec)
}

// Probe runs one check once. The caller stamps the time.
func (p Prober) Probe(ctx context.Context, spec *viyv1.CheckSpec) *viyv1.CheckResult {
	timeout := time.Duration(spec.TimeoutS) * time.Second
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r := &viyv1.CheckResult{Id: spec.Id, Revision: spec.Revision}
	start := time.Now()
	var err error
	switch spec.Type {
	case "http":
		err = probeHTTP(ctx, spec, r)
	case "tcp":
		err = probeTCP(ctx, spec.Target)
	case "tls":
		err = probeTLS(ctx, spec, r)
	case "dns":
		err = probeDNS(ctx, spec)
	case "ping":
		err = probePing(ctx, spec.Target)
	case "docker":
		err = p.Docker.probe(ctx, spec.Target, r)
	default:
		err = fmt.Errorf("this agent cannot run %q checks", spec.Type)
	}
	// A Docker check times itself: gathering CPU figures takes a second of its own.
	if spec.Type != "docker" {
		r.LatencyMs = uint32(time.Since(start).Milliseconds())
	}
	if r.Ok = err == nil; !r.Ok {
		r.Error = short(err.Error())
	}
	return r
}

// short keeps error text small and valid UTF-8, which protobuf strings require.
func short(s string) string {
	runes := []rune(strings.ToValidUTF8(s, "?"))
	return string(runes[:min(len(runes), maxError)])
}

func probeTCP(ctx context.Context, target string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
	if err != nil {
		return err
	}
	return conn.Close()
}

func probeHTTP(ctx context.Context, spec *viyv1.CheckSpec, r *viyv1.CheckResult) error {
	// A fresh connection every time, so the whole path is checked and timed.
	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, ForceAttemptHTTP2: true,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: spec.SkipVerify}},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			// Someone expecting a redirect wants to see it, not where it leads.
			if spec.ExpectCode/100 == 3 {
				return http.ErrUseLastResponse
			}
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.Target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Viy")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.TLS != nil {
		r.CertExpiresUnix = expiry(res.TLS.PeerCertificates)
	}
	r.Code = uint32(res.StatusCode)
	ok := res.StatusCode >= 200 && res.StatusCode < 400
	if spec.ExpectCode != 0 {
		ok = r.Code == spec.ExpectCode
	}
	if !ok {
		return fmt.Errorf("unexpected status %d", res.StatusCode)
	}
	return nil
}

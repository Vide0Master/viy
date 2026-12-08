package checks

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

const maxBanner = 1024

// expiry is when the server's own certificate runs out, 0 if it showed none.
func expiry(chain []*x509.Certificate) int64 {
	if len(chain) == 0 {
		return 0
	}
	return chain[0].NotAfter.Unix()
}

func probeTLS(ctx context.Context, spec *viyv1.CheckSpec, r *viyv1.CheckResult) error {
	dialer := &tls.Dialer{Config: &tls.Config{InsecureSkipVerify: spec.SkipVerify}}
	conn, err := dialer.DialContext(ctx, "tcp", spec.Target)
	if err != nil {
		return err
	}
	defer conn.Close()
	r.CertExpiresUnix = expiry(conn.(*tls.Conn).ConnectionState().PeerCertificates)
	if spec.Expect == "" {
		return nil
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(deadline)
	}
	line, err := bufio.NewReader(io.LimitReader(conn, maxBanner)).ReadString('\n')
	if line = strings.TrimRight(line, "\r\n"); strings.Contains(line, spec.Expect) {
		return nil
	}
	if line == "" && err != nil {
		return fmt.Errorf("no greeting from the server: %w", err)
	}
	return fmt.Errorf("unexpected greeting %q", line)
}

func probeDNS(ctx context.Context, spec *viyv1.CheckSpec) error {
	found, err := lookup(ctx, resolverFor(spec.Resolver), spec.Record, spec.Target)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return fmt.Errorf("no %s record", spec.Record)
	}
	if spec.Expect == "" || slices.ContainsFunc(found, func(v string) bool { return holds(spec.Record, v, spec.Expect) }) {
		return nil
	}
	return fmt.Errorf("got %s", strings.Join(found, ", "))
}

// holds compares one answer with what was asked for. TXT records are long, so a
// piece of one is enough.
func holds(record, got, want string) bool {
	switch record {
	case "TXT":
		return strings.Contains(strings.ToLower(got), strings.ToLower(want))
	case "A", "AAAA":
		a, errA := netip.ParseAddr(got)
		b, errB := netip.ParseAddr(want)
		return errA == nil && errB == nil && a == b
	}
	return strings.EqualFold(strings.TrimSuffix(got, "."), strings.TrimSuffix(want, "."))
}

func resolverFor(server string) *net.Resolver {
	if server == "" {
		return net.DefaultResolver
	}
	if _, _, err := net.SplitHostPort(server); err != nil {
		server = net.JoinHostPort(server, "53")
	}
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server)
	}}
}

func lookup(ctx context.Context, r *net.Resolver, record, name string) ([]string, error) {
	var out []string
	switch record {
	case "A", "AAAA":
		network := map[string]string{"A": "ip4", "AAAA": "ip6"}[record]
		ips, err := r.LookupNetIP(ctx, network, name)
		for _, ip := range ips {
			out = append(out, ip.Unmap().String())
		}
		return out, err
	case "CNAME":
		target, err := r.LookupCNAME(ctx, name)
		// A name without an alias comes back as itself.
		if err != nil || strings.EqualFold(strings.TrimSuffix(target, "."), strings.TrimSuffix(name, ".")) {
			return nil, err
		}
		return []string{target}, nil
	case "MX":
		hosts, err := r.LookupMX(ctx, name)
		for _, h := range hosts {
			out = append(out, h.Host)
		}
		return out, err
	case "NS":
		hosts, err := r.LookupNS(ctx, name)
		for _, h := range hosts {
			out = append(out, h.Host)
		}
		return out, err
	case "TXT":
		return r.LookupTXT(ctx, name)
	}
	return nil, errors.New("this agent cannot look up " + record + " records")
}

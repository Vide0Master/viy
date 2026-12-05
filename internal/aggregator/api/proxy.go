package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// ParseProxies reads the addresses and ranges of trusted reverse proxies.
func ParseProxies(values []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, v := range values {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			a, addrErr := netip.ParseAddr(v)
			if addrErr != nil {
				return nil, fmt.Errorf("trusted proxy %q: want an address or a CIDR range", v)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func (o Options) trusted(a netip.Addr) bool {
	return slices.ContainsFunc(o.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(a) })
}

func peer(r *http.Request) (netip.Addr, bool) {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	return ap.Addr().Unmap(), err == nil
}

func list(r *http.Request, header string) []string {
	var out []string
	for _, line := range r.Header.Values(header) {
		for v := range strings.SplitSeq(line, ",") {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// client is whom login attempts are counted against: the address the request came
// from, as far as trusted proxies vouch for it. One IPv6 user holds a whole /64.
func (o Options) client(r *http.Request) string {
	addr, ok := peer(r)
	if !ok {
		return r.RemoteAddr // an unparsable address stays one shared client
	}
	if o.trusted(addr) {
		// Each proxy appends what it saw, so only the right end can be believed.
		for _, v := range slices.Backward(list(r, "X-Forwarded-For")) {
			a, err := netip.ParseAddr(v)
			if err != nil {
				break
			}
			if a = a.Unmap(); !o.trusted(a) {
				addr = a
				break
			}
		}
	}
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// secure says a trusted proxy received the request over HTTPS.
func (o Options) secure(r *http.Request) bool {
	addr, ok := peer(r)
	proto := list(r, "X-Forwarded-Proto")
	return ok && o.trusted(addr) && len(proto) > 0 && proto[len(proto)-1] == "https"
}

// direct says the request was made on this machine, not passed on by anything.
func direct(r *http.Request) bool {
	addr, ok := peer(r)
	if !ok || !addr.IsLoopback() {
		return false
	}
	for _, h := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "Forwarded", "X-Real-IP"} {
		if len(r.Header.Values(h)) > 0 {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]") // no port
	}
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

// canLogin says a password may travel on this request.
func (o Options) canLogin(r *http.Request) bool { return o.secure(r) || direct(r) }

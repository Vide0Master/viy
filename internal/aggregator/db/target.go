package db

import (
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Vide0Master/viy/internal/wire"
)

// Lengths of a URL and of host:port, a name being 253 at most.
const (
	maxExpect  = 200
	maxURL     = 2000
	maxAddress = 260
)

var (
	dnsName = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*\.?$`)
	records = []string{"A", "AAAA", "CNAME", "MX", "TXT", "NS"}
)

// checkTarget validates what a check points at, clears what its type does not
// use and names the refused field, if any.
func checkTarget(c *Check) string {
	c.Target, c.Expect, c.Resolver = strings.TrimSpace(c.Target), strings.TrimSpace(c.Expect), strings.TrimSpace(c.Resolver)
	if c.Type != "http" {
		c.ExpectCode = 0
	}
	if c.Type != "http" && c.Type != "tls" {
		c.SkipVerify = false
	}
	if c.Type != "tls" && c.Type != "dns" {
		c.Expect = ""
	}
	if c.Type != "dns" {
		c.Record, c.Resolver = "", ""
	}
	switch c.Type {
	case "http":
		u, err := url.Parse(c.Target)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || len(c.Target) > maxURL || strings.ContainsAny(c.Target, " \t\r\n") {
			return "target"
		}
	case "tcp", "tls":
		if !hostPort(c.Target) {
			return "target"
		}
	case "dns":
		if len(c.Target) > 253 || !dnsName.MatchString(c.Target) {
			return "target"
		}
		if !slices.Contains(records, c.Record) {
			return "record"
		}
		if len(c.Resolver) > maxAddress {
			return "resolver"
		}
		if c.Resolver != "" && !dnsName.MatchString(c.Resolver) && net.ParseIP(c.Resolver) == nil && !hostPort(c.Resolver) {
			return "resolver"
		}
	case "ping":
		if net.ParseIP(c.Target) == nil && (len(c.Target) > 253 || !dnsName.MatchString(c.Target)) {
			return "target"
		}
	case "docker":
		if !wire.ContainerName.MatchString(c.Target) {
			return "target"
		}
	default:
		return "type"
	}
	if utf8.RuneCountInString(c.Expect) > maxExpect || strings.ContainsFunc(c.Expect, unicode.IsControl) {
		return "expect"
	}
	return ""
}

func hostPort(s string) bool {
	host, port, err := net.SplitHostPort(s)
	n, errPort := strconv.Atoi(port)
	return len(s) <= maxAddress && err == nil && errPort == nil && host != "" && n >= 1 && n <= 65535 && !strings.ContainsAny(s, " \t\r\n/")
}

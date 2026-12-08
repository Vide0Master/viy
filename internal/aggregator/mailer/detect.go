package mailer

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

const (
	detectTimeout = 25 * time.Second
	stepTimeout   = 4 * time.Second
	maxConfig     = 1 << 20
	thunderbird   = "https://autoconfig.thunderbird.net/v1.1/"
)

var ErrAddress = errors.New("not an email address with a public domain")

var publicDomain = regexp.MustCompile(`^([a-z0-9-]+\.)+[a-z][a-z0-9-]+$`)

// Found is a guess at how to send from an address.
type Found struct {
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Login    string `json:"login"`
	Source   string `json:"source"` // "domain", "thunderbird", "srv", "mx" or "ports"
}

// Detector looks a mail server up. Its parts are the outside world.
type Detector struct {
	Fetch func(ctx context.Context, url string) ([]byte, error)
	SRV   func(ctx context.Context, service, domain string) (host string, port int, ok bool)
	MX    func(ctx context.Context, domain string) []string
	Open  func(ctx context.Context, address string) bool
}

// Detect asks, in turn, the domain itself, Mozilla's database (which learns the
// domain only), DNS and finally the usual ports.
func (d Detector) Detect(ctx context.Context, email string) (Found, bool, error) {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return Found{}, false, ErrAddress
	}
	local, domain := email[:at], strings.ToLower(email[at+1:])
	if len(domain) > 253 || !publicDomain.MatchString(domain) {
		return Found{}, false, ErrAddress
	}
	ctx, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	found := func(server string, port int, security, login, source string) (Found, bool, error) {
		return Found{server, port, security, login, source}, true, nil
	}
	config := func(url, source string) (Found, bool) {
		step, cancel := context.WithTimeout(ctx, stepTimeout)
		defer cancel()
		data, err := d.Fetch(step, url)
		if err != nil {
			return Found{}, false
		}
		f, ok := outgoingServer(data, local, domain, email)
		f.Source = source
		return f, ok
	}
	for _, source := range [][2]string{
		{"https://autoconfig." + domain + "/mail/config-v1.1.xml", "domain"},
		{"https://" + domain + "/.well-known/autoconfig/mail/config-v1.1.xml", "domain"},
		{thunderbird + domain, "thunderbird"},
	} {
		if f, ok := config(source[0], source[1]); ok {
			return f, true, nil
		}
	}
	for _, s := range []struct{ service, security string }{{"submissions", "tls"}, {"submission", "starttls"}} {
		if host, port, ok := d.SRV(ctx, s.service, domain); ok {
			if host = strings.ToLower(strings.TrimSuffix(host, ".")); publicDomain.MatchString(host) {
				return found(host, port, s.security, email, "srv")
			}
		}
	}
	// Whoever receives the domain's mail usually sends it too.
	if hosts := d.MX(ctx, domain); len(hosts) > 0 {
		base, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(strings.TrimSuffix(hosts[0], ".")))
		if err == nil && base != domain && publicDomain.MatchString(base) {
			if f, ok := config(thunderbird+base, "mx"); ok {
				return f, true, nil
			}
		}
	}
	for _, name := range []string{"smtp.", "mail."} {
		for _, p := range []struct {
			port     int
			security string
		}{{465, "tls"}, {587, "starttls"}} {
			step, cancel := context.WithTimeout(ctx, stepTimeout)
			open := d.Open(step, net.JoinHostPort(name+domain, strconv.Itoa(p.port)))
			cancel()
			if open {
				return found(name+domain, p.port, p.security, email, "ports")
			}
		}
	}
	return Found{}, false, nil
}

// outgoingServer reads the first encrypted SMTP server of an autoconfig file.
func outgoingServer(data []byte, local, domain, email string) (Found, bool) {
	var file struct {
		Servers []struct {
			Type     string `xml:"type,attr"`
			Host     string `xml:"hostname"`
			Port     int    `xml:"port"`
			Socket   string `xml:"socketType"`
			Username string `xml:"username"`
		} `xml:"emailProvider>outgoingServer"`
	}
	if xml.Unmarshal(data, &file) != nil {
		return Found{}, false
	}
	fill := strings.NewReplacer("%EMAILADDRESS%", email, "%EMAILLOCALPART%", local, "%EMAILDOMAIN%", domain)
	for _, s := range file.Servers {
		security := map[string]string{"SSL": "tls", "STARTTLS": "starttls"}[s.Socket]
		host := strings.ToLower(fill.Replace(s.Host))
		if s.Type != "smtp" || security == "" || s.Port < 1 || s.Port > 65535 || !publicDomain.MatchString(host) {
			continue
		}
		login := fill.Replace(s.Username)
		if login == "" {
			login = email
		}
		return Found{Server: host, Port: s.Port, Security: security, Login: login}, true
	}
	return Found{}, false
}

// NewDetector looks things up for real.
func NewDetector() Detector {
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 3 {
			return errors.New("refused redirect")
		}
		return nil
	}}
	return Detector{
		Fetch: func(ctx context.Context, url string) ([]byte, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return nil, err
			}
			res, err := client.Do(req)
			if err != nil {
				return nil, err
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				return nil, errors.New(res.Status)
			}
			return io.ReadAll(io.LimitReader(res.Body, maxConfig))
		},
		SRV: func(ctx context.Context, service, domain string) (string, int, bool) {
			_, records, err := net.DefaultResolver.LookupSRV(ctx, service, "tcp", domain)
			if err != nil || len(records) == 0 || records[0].Target == "." {
				return "", 0, false
			}
			return records[0].Target, int(records[0].Port), true
		},
		MX: func(ctx context.Context, domain string) []string {
			records, _ := net.DefaultResolver.LookupMX(ctx, domain)
			var out []string
			for _, r := range records {
				out = append(out, r.Host)
			}
			return out
		},
		Open: func(ctx context.Context, address string) bool {
			conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
			if err != nil {
				return false
			}
			_ = conn.Close()
			return true
		},
	}
}

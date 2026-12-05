package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const credentialsBody = `{"email":"` + email + `","password":"` + password + `"}`

// call runs one request against a handler as if it came from peer.
func (e *env) call(h http.Handler, method, path, body, peer, host string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.RemoteAddr = peer
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Add(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// registered is an installation with an admin, and its handler behind the given proxies.
func registered(t *testing.T, proxies ...string) (*env, http.Handler) {
	t.Helper()
	e := setup(t)
	e.register(t)
	trusted, err := ParseProxies(proxies)
	if err != nil {
		t.Fatal(err)
	}
	o := e.options
	o.TrustedProxies = trusted
	return e, New(o)
}

func wantAnswer(t *testing.T, w *httptest.ResponseRecorder, code int, body string) {
	t.Helper()
	if w.Code != code || !strings.Contains(w.Body.String(), body) {
		t.Fatalf("%d %s, want %d %s", w.Code, w.Body, code, body)
	}
}

func TestDirectLoopbackMayLogin(t *testing.T) {
	e, h := registered(t)
	for _, host := range []string{"127.0.0.1:8080", "localhost:8080", "[::1]:8080", "localhost"} {
		w := e.call(h, "POST", "/api/login", credentialsBody, "127.0.0.1:5000", host)
		wantAnswer(t, w, 204, "")
		if w.Result().Cookies()[0].Secure {
			t.Fatal("secure cookie over plain HTTP would never come back")
		}
	}
	wantAnswer(t, e.call(h, "GET", "/api/state", "", "[::1]:5000", "localhost"), 200, `"canLogin":true`)
}

func TestUntrustedProxyOnSameHostRefused(t *testing.T) {
	e, h := registered(t)
	for _, header := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "Forwarded", "X-Real-IP"} {
		wantAnswer(t, e.call(h, "POST", "/api/login", credentialsBody, "127.0.0.1:5000", "localhost:8080", header, "https"), 403, `"insecure"`)
	}
}

func TestPublicHostOverPlainRefused(t *testing.T) {
	e, h := registered(t)
	wantAnswer(t, e.call(h, "POST", "/api/login", credentialsBody, "127.0.0.1:5000", "viy.example.com"), 403, `"insecure"`)
	wantAnswer(t, e.call(h, "GET", "/api/state", "", "127.0.0.1:5000", "viy.example.com"), 200, `"canLogin":false`)
	wantAnswer(t, e.call(h, "POST", "/api/setup", `{}`, "127.0.0.1:5000", "viy.example.com"), 403, `"insecure"`)
	// Reading the page needs neither.
	wantAnswer(t, e.call(h, "GET", "/api/public", "", "203.0.113.5:5000", "viy.example.com"), 200, `"banner"`)
}

func TestTrustedHTTPSAllowsAndSecureCookie(t *testing.T) {
	e, h := registered(t, "10.0.0.2")
	w := e.call(h, "POST", "/api/login", credentialsBody, "10.0.0.2:5000", "viy.example.com",
		"X-Forwarded-For", "203.0.113.5", "X-Forwarded-Proto", "https")
	wantAnswer(t, w, 204, "")
	if c := w.Result().Cookies()[0]; !c.Secure || !c.HttpOnly {
		t.Fatalf("%+v", c)
	}
	wantAnswer(t, e.call(h, "GET", "/api/state", "", "[::ffff:10.0.0.2]:5000", "viy.example.com", "X-Forwarded-Proto", "https"), 200, `"canLogin":true`)
}

func TestTrustedPlainRefused(t *testing.T) {
	e, h := registered(t, "127.0.0.1")
	for _, proto := range []string{"http", "https, http"} {
		wantAnswer(t, e.call(h, "POST", "/api/login", credentialsBody, "127.0.0.1:5000", "localhost",
			"X-Forwarded-For", "203.0.113.5", "X-Forwarded-Proto", proto), 403, `"insecure"`)
	}
}

func TestSpoofedHeaderFromStranger(t *testing.T) {
	e, h := registered(t, "10.0.0.2")
	wantAnswer(t, e.call(h, "POST", "/api/login", credentialsBody, "203.0.113.5:5000", "localhost",
		"X-Forwarded-Proto", "https", "X-Forwarded-For", "127.0.0.1"), 403, `"insecure"`)
	wantAnswer(t, e.call(h, "POST", "/api/login", credentialsBody, "203.0.113.5:5000", "localhost"), 403, `"insecure"`)
}

func TestClientAddress(t *testing.T) {
	trusted, err := ParseProxies([]string{"10.0.0.0/8", "::1"})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{TrustedProxies: trusted}
	for _, tc := range []struct {
		peer      string
		forwarded []string
		want      string
	}{
		{"203.0.113.5:1", nil, "203.0.113.5"},
		{"203.0.113.5:1", []string{"198.51.100.1"}, "203.0.113.5"},
		{"10.0.0.2:1", []string{"198.51.100.1"}, "198.51.100.1"},
		{"10.0.0.2:1", []string{"6.6.6.6, 198.51.100.1, 10.0.0.3"}, "198.51.100.1"},
		{"10.0.0.2:1", []string{"6.6.6.6", "198.51.100.1"}, "198.51.100.1"},
		{"10.0.0.2:1", []string{"198.51.100.1, junk"}, "10.0.0.2"},
		{"10.0.0.2:1", []string{"10.0.0.3"}, "10.0.0.2"},
		{"10.0.0.2:1", nil, "10.0.0.2"},
		{"[::1]:1", []string{"2001:db8:1:2:3:4:5:6"}, "2001:db8:1:2::/64"},
		{"[2001:db8::9]:1", nil, "2001:db8::/64"},
		{"10.0.0.2:1", []string{"::ffff:198.51.100.1"}, "198.51.100.1"},
		{"nonsense", nil, "nonsense"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		for _, f := range tc.forwarded {
			r.Header.Add("X-Forwarded-For", f)
		}
		if got := o.client(r); got != tc.want {
			t.Errorf("%s %q: %s, want %s", tc.peer, tc.forwarded, got, tc.want)
		}
	}
}

func TestThrottlePerForwardedClient(t *testing.T) {
	e, h := registered(t, "10.0.0.2")
	login := func(client, body string) *httptest.ResponseRecorder {
		return e.call(h, "POST", "/api/login", body, "10.0.0.2:5000", "viy.example.com",
			"X-Forwarded-For", client, "X-Forwarded-Proto", "https")
	}
	for range 5 {
		wantAnswer(t, login("198.51.100.1", `{"email":"a@b.cd","password":"wrong-password"}`), 401, "")
	}
	wantAnswer(t, login("198.51.100.1", credentialsBody), 429, `"throttled"`)
	wantAnswer(t, login("198.51.100.2", credentialsBody), 204, "")
}

func TestParseProxies(t *testing.T) {
	got, err := ParseProxies([]string{"10.0.0.1", "172.16.5.0/12", "::1"})
	if err != nil || len(got) != 3 || got[0].String() != "10.0.0.1/32" || got[1].String() != "172.16.0.0/12" || got[2].String() != "::1/128" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"x", "", "10.0.0.1:80", "10.0.0.0/33"} {
		if _, err := ParseProxies([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

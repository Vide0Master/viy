package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppearanceRoutes(t *testing.T) {
	e := setup(t)
	e.register(t)
	image := "\x89PNG\r\n\x1a\n0000"
	e.expect(t, "PUT", "/api/appearance", `{"title":"Status","accent":"#aa0011"}`, 204, "")
	e.expect(t, "PUT", "/api/appearance", `{"accent":"url(x)"}`, 400, `"accent"`)
	e.expect(t, "PUT", "/api/brand/logo", image, 204, "")
	e.expect(t, "PUT", "/api/brand/logo", "<html>", 400, `"image"`)
	e.expect(t, "GET", "/api/appearance", "", 200, `"title":"Status"`)
	res, body := e.do(t, "GET", "/api/brand/logo", "")
	if res.StatusCode != 200 || body != image || res.Header.Get("Content-Type") != "image/png" {
		t.Fatal(res.StatusCode, res.Header, body)
	}
	e.expect(t, "DELETE", "/api/brand/logo", "", 204, "")
	e.expect(t, "GET", "/api/brand/logo", "", 404, "")

	// Anyone may look, only the administrator may change.
	h := New(e.options)
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/appearance", http.StatusOK},
		{"PUT", "/api/appearance", http.StatusUnauthorized},
		{"PUT", "/api/brand/logo", http.StatusUnauthorized},
		{"DELETE", "/api/brand/logo", http.StatusUnauthorized},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(c.method, c.path, strings.NewReader("{}")))
		if w.Code != c.want {
			t.Fatal(c.method, c.path, w.Code)
		}
	}
}

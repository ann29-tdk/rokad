package site

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func files() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html>home")}, "assets/app-1a2b.js": {Data: []byte("plain js")}, "assets/app-1a2b.js.br": {Data: []byte("br js")}, "assets/app-1a2b.js.gz": {Data: []byte("gz js")},
		"assets/app-1a2b.wasm": {Data: []byte("wasm")}, "icon.svg": {Data: []byte("<svg/>")}, "notes.key": {Data: []byte("secret")},
	}
}

func TestSite(t *testing.T) {
	s, err := Load(files())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, accept string
		status               int
		body, kind, packed   string
	}{
		{"GET", "/", "", 200, "<!doctype html>home", "text/html; charset=utf-8", ""},
		{"GET", "/passbook", "br", 200, "<!doctype html>home", "text/html; charset=utf-8", ""},
		{"GET", "/month/2026-12", "", 200, "<!doctype html>home", "text/html; charset=utf-8", ""},
		{"GET", "/assets/app-1a2b.js", "", 200, "plain js", "text/javascript; charset=utf-8", ""},
		{"GET", "/assets/app-1a2b.js", "gzip, br", 200, "br js", "text/javascript; charset=utf-8", "br"},
		{"GET", "/assets/app-1a2b.js", "gzip", 200, "gz js", "text/javascript; charset=utf-8", "gzip"},
		{"GET", "/assets/app-1a2b.js", "br;q=0, gzip;q=0.5", 200, "gz js", "text/javascript; charset=utf-8", "gzip"},
		{"GET", "/assets/app-1a2b.wasm", "br", 200, "wasm", "application/wasm", ""},
		{"HEAD", "/icon.svg", "", 200, "", "image/svg+xml", ""},
		{"GET", "/assets/missing.js", "", 404, "404 page not found\n", "text/plain; charset=utf-8", ""},
		{"GET", "/notes.key", "", 404, "404 page not found\n", "text/plain; charset=utf-8", ""},
		{"GET", "/../../etc/passwd", "", 200, "<!doctype html>home", "text/html; charset=utf-8", ""},
		{"GET", "/assets/app-1a2b.js.br", "", 404, "404 page not found\n", "text/plain; charset=utf-8", ""},
		{"POST", "/", "", 405, "Method not allowed\n", "text/plain; charset=utf-8", ""},
	} {
		r := httptest.NewRequest(c.method, "http://x"+c.path, nil)
		r.Header.Set("Accept-Encoding", c.accept)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != c.status || w.Body.String() != c.body || w.Header().Get("Content-Type") != c.kind || w.Header().Get("Content-Encoding") != c.packed {
			t.Errorf("%s %s (%s) gave %d %q %s %s", c.method, c.path, c.accept, w.Code, w.Body, w.Header().Get("Content-Type"), w.Header().Get("Content-Encoding"))
		}
	}
}

func TestCaching(t *testing.T) {
	s, _ := Load(files())
	get := func(path, accept, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", accept)
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	page, script := get("/", "", ""), get("/assets/app-1a2b.js", "", "")
	if page.Header().Get("Cache-Control") != "public, max-age=0, must-revalidate" || script.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Error("cache rules are wrong")
	}
	if w := get("/", "", page.Header().Get("ETag")); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("an unchanged page gave %d", w.Code)
	}
	if get("/assets/app-1a2b.js", "br", "").Header().Get("ETag") == script.Header().Get("ETag") {
		t.Error("packed and plain files share a tag")
	}
}

func TestBuiltSiteLoads(t *testing.T) {
	s, err := Built()
	if err != nil || s.files["/index.html"] == nil {
		t.Fatalf("got %v", err)
	}
}

func TestUnbuiltSiteSaysSo(t *testing.T) {
	s, err := Load(fstest.MapFS{".keep": {}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "make build") {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

package site

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
)

//go:embed all:dist
var built embed.FS

var types = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".wasm": "application/wasm", ".woff2": "font/woff2", ".svg": "image/svg+xml", ".png": "image/png",
	".json": "application/json", ".webmanifest": "application/manifest+json", ".txt": "text/plain; charset=utf-8",
}

type asset struct {
	kind   string
	tag    string
	plain  []byte
	packed map[string][]byte
}

type Site struct{ files map[string]*asset }

func Built() (*Site, error) {
	dist, err := fs.Sub(built, "dist")
	if err != nil {
		return nil, err
	}
	return Load(dist)
}

func Load(dist fs.FS) (*Site, error) {
	s := &Site{files: map[string]*asset{}}
	raw := map[string][]byte{}
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(dist, name)
		raw["/"+name] = body
		return err
	})
	if err != nil {
		return nil, err
	}
	if raw["/index.html"] == nil {
		raw["/index.html"] = []byte(unbuilt)
	}
	for name, body := range raw {
		ext := path.Ext(name)
		if kind, ok := types[ext]; ok {
			sum := sha256.Sum256(body)
			a := &asset{kind: kind, tag: hex.EncodeToString(sum[:8]), plain: body, packed: map[string][]byte{}}
			for encoding, suffix := range map[string]string{"br": ".br", "gzip": ".gz"} {
				if packed, ok := raw[name+suffix]; ok {
					a.packed[encoding] = packed
				}
			}
			s.files[name] = a
		}
	}
	return s, nil
}

const (
	hashed  = "/assets/"
	unbuilt = "<!doctype html><title>Rokad</title><p>The server is running, but the app is not built yet. Run <b>make build</b>."
)

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean("/" + r.URL.Path)
	if path.Ext(name) == "" {
		name = "/index.html"
	}
	a, ok := s.files[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.kind)
	h.Set("Vary", "Accept-Encoding")
	h.Set("Vercel-CDN-Cache-Control", "public, max-age=31536000")
	h.Set("Cache-Control", "public, max-age=0, must-revalidate")
	if strings.HasPrefix(name, hashed) {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	body, tag := a.plain, a.tag
	for _, encoding := range []string{"br", "gzip"} {
		if packed, ok := a.packed[encoding]; ok && accepts(r, encoding) {
			h.Set("Content-Encoding", encoding)
			body, tag = packed, a.tag+"-"+encoding
			break
		}
	}
	tag = `"` + tag + `"`
	h.Set("ETag", tag)
	if match := r.Header.Get("If-None-Match"); match == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		return
	}
	w.Write(body)
}

func accepts(r *http.Request, encoding string) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, weight, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(name, encoding) {
			return strings.ReplaceAll(weight, " ", "") != "q=0"
		}
	}
	return false
}

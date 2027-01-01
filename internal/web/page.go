package web

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
)

//go:embed app
var app embed.FS

// page serves the files of the page. Safari starts a page again with the scripts it still has in memory, although it is told
// to ask whether they have changed. So scripts and styles have the version of the page in their address: a new version asks
// for files that no browser knows yet, and all that a page consists of belongs together.
type page struct {
	files   fs.FS
	version string // changes with the content of the files only
	index   string
	small   sync.Map // compressed scripts and styles by name
}

func newPage() (*page, error) {
	files, err := fs.Sub(app, "app")
	if err != nil {
		return nil, err
	}
	p, sum := &page{files: files}, sha256.New()
	err = fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(files, name)
		if name == "index.html" {
			p.index = string(raw)
		}
		one := sha256.Sum256(raw)
		sum.Write([]byte(name))
		sum.Write(one[:])
		return err
	})
	p.version = hex.EncodeToString(sum.Sum(nil))[:12]
	p.index = strings.ReplaceAll(p.index, "/v/0/", "/v/"+p.version+"/")
	return p, err
}

func (p *page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, name := w.Header(), strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(p.index))
		return
	}
	caching := "no-cache"
	if rest, ok := strings.CutPrefix(name, "v/"); ok {
		version, file, _ := strings.Cut(rest, "/")
		name = file
		caching = "max-age=31536000, immutable"
		if version != p.version { // the program has been updated while the page was loading, which starts again when it hears of it
			caching = "no-store"
		}
	}
	if s, err := fs.Stat(p.files, cmp.Or(name, ".")); err != nil || s.IsDir() || name == "index.html" {
		http.NotFound(w, r)
		return
	}
	h.Set("Cache-Control", caching)
	h.Set("ETag", `"`+p.version+`"`)
	if strings.HasSuffix(name, ".webmanifest") {
		h.Set("Content-Type", "application/manifest+json")
	}
	if raw := p.compressed(name); raw != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		_, _ = w.Write(raw)
		return
	}
	http.ServeFileFS(w, r, p.files, name)
}

// compressed returns a script or a style the way it is sent over a slow connection. What draws PDFs has more than a megabyte.
func (p *page) compressed(name string) []byte {
	if !slices.Contains([]string{".js", ".mjs", ".css"}, path.Ext(name)) {
		return nil
	}
	if raw, ok := p.small.Load(name); ok {
		return raw.([]byte)
	}
	raw, err := fs.ReadFile(p.files, name)
	if err != nil {
		return nil
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write(raw)
	_ = z.Close()
	p.small.Store(name, b.Bytes())
	return b.Bytes()
}

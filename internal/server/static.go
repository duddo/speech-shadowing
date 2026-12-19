package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/duddo/speech-shadowing/internal/web"
)

// Static files carry a version in their URL (D197): the page links
// /static/app.css?v=<hash of its content>. A changed file gets a new URL,
// so no browser or edge cache serves the old one with a new page, and a
// versioned URL can be kept for a year. A file the pages don't link, such
// as a font the stylesheet names, has no version: caches check it each
// time, with its ETag, and get a 304 while it hasn't changed.

// staticVersions maps a static file's path, e.g. "app.css", to its
// version: the start of the SHA-256 of its content.
var staticVersions = hashStatic(web.Static)

func hashStatic(fsys fs.FS) map[string]string {
	versions := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		versions[path] = hex.EncodeToString(sum[:6])
		return nil
	})
	if err != nil {
		panic(err) // embedded files: can't happen
	}
	return versions
}

// staticURL is the template function "static": the versioned URL of a
// static file. A file that doesn't exist stops the page with an error,
// which the tests catch.
func staticURL(path string) (string, error) {
	v, ok := staticVersions[path]
	if !ok {
		return "", fmt.Errorf("no static file %q", path)
	}
	return "/static/" + path + "?v=" + v, nil
}

// robots serves robots.txt (D198): what crawlers may index, and no AI
// training. It changes only with a release, so caches keep it a day.
func robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(web.Robots)
}

// staticFiles serves the embedded static files, without directory
// listings. The current version's URL is kept for a year; any other URL
// is checked each time.
func staticFiles() http.Handler {
	files := http.FileServerFS(web.Static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		v, ok := staticVersions[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"`+v+`"`)
		if r.URL.Query().Get("v") == v {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

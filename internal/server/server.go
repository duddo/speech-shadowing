// Package server runs the HTTP server: routes, middleware and page rendering.
package server

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/web"
)

// shutdownTimeout is how long running requests may take to finish on
// shutdown (D89).
const shutdownTimeout = 30 * time.Second

// Config holds the start-up settings given on the command line (06.04).
type Config struct {
	Addr    string
	DataDir string
	Version string
}

// Run starts the server and blocks until ctx is cancelled, then shuts down
// gracefully (06.04, D89).
func Run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	handler, err := Handler(logger)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	logger.Info("listening", "addr", ln.Addr().String(), "version", cfg.Version, "data_dir", cfg.DataDir)

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Info("stopped")
	return nil
}

// Handler returns the app's routes wrapped in the common middleware.
func Handler(logger *slog.Logger) (http.Handler, error) {
	pages, err := parsePages("home")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		pages.render(w, "home", nil)
	})
	mux.HandleFunc("GET /health", health)
	mux.Handle("GET /static/", http.StripPrefix("/static", staticFiles()))

	return logRequests(logger, securityHeaders(recoverPanics(logger, checkOrigin(mux)))), nil
}

// health reports that the app is up (NFR-REL-04, D149).
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, "OK\n")
}

// staticFiles serves the embedded static files, without directory listings.
func staticFiles() http.Handler {
	files := http.FileServerFS(web.Static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

// pages maps a page name to its template: the layout plus the page's file.
type pages map[string]*template.Template

func parsePages(names ...string) (pages, error) {
	p := pages{}
	for _, name := range names {
		t, err := template.ParseFS(web.Templates, "layout.html", name+".html")
		if err != nil {
			return nil, err
		}
		p[name] = t
	}
	return p, nil
}

// render writes a full page. It renders into a buffer first, so a template
// error gives a clean 500 instead of half a page.
func (p pages) render(w http.ResponseWriter, name string, data any) {
	var buf bytes.Buffer
	if err := p[name].ExecuteTemplate(&buf, "layout", data); err != nil {
		slog.Error("render page", "page", name, "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

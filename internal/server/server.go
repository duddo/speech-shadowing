// Package server runs the HTTP server: routes, middleware and page rendering.
package server

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/web"
)

// shutdownTimeout is how long running requests may take to finish on
// shutdown (D89).
const shutdownTimeout = 30 * time.Second

// healthTimeout bounds the database check of /health.
const healthTimeout = 5 * time.Second

// Config holds the start-up settings given on the command line (06.04).
type Config struct {
	Addr    string
	DataDir string
	Version string
}

// Run starts the server and blocks until ctx is cancelled, then shuts down
// gracefully (06.04, D89).
func Run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	// Start-up sequence (06.04).
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	db, err := database.Open(filepath.Join(cfg.DataDir, database.FileName))
	if err != nil {
		return err
	}
	defer db.Close() // last, after the server has stopped (D89)
	from, to, err := database.Migrate(ctx, db)
	if err != nil {
		return err
	}
	if from != to {
		logger.Info("database migrated", "from_version", from, "to_version", to)
	}
	if err := prepareDataDir(cfg.DataDir); err != nil {
		return err
	}

	handler, err := Handler(logger, db)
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
func Handler(logger *slog.Logger, db *sql.DB) (http.Handler, error) {
	pages, err := parsePages("home")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		pages.render(w, "home", nil)
	})
	mux.HandleFunc("GET /health", health(logger, db))
	mux.Handle("GET /static/", http.StripPrefix("/static", staticFiles()))

	return logRequests(logger, securityHeaders(recoverPanics(logger, checkOrigin(mux)))), nil
}

// health reports whether the app and the database work: 200 if they do,
// 503 if not (NFR-REL-04, 06.02, D149).
func health(logger *slog.Logger, db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		var tables int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&tables); err != nil {
			logger.Error("health check", "err", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "database unavailable\n")
			return
		}
		io.WriteString(w, "OK\n")
	}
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

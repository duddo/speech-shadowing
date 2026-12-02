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
	"github.com/duddo/speech-shadowing/internal/i18n"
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
	catalog, err := i18n.Load(web.I18n)
	if err != nil {
		return nil, err
	}
	pages, err := parsePages(catalog, "home")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		pages.render(w, r, "home", nil)
	})
	mux.HandleFunc("POST /lang", setLang(catalog))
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

// pages holds every page's template, parsed once per UI language, each
// with that language's template functions: t, number, date, datetime.
type pages struct {
	catalog *i18n.Catalog
	byLang  map[string]map[string]*template.Template // language code → page name → template
}

func parsePages(catalog *i18n.Catalog, names ...string) (*pages, error) {
	p := &pages{catalog: catalog, byLang: map[string]map[string]*template.Template{}}
	for _, lang := range catalog.Languages() {
		funcs := template.FuncMap{
			"t":        lang.T,
			"number":   lang.Number,
			"date":     lang.Date,
			"datetime": lang.DateTime,
		}
		p.byLang[lang.Code] = map[string]*template.Template{}
		for _, name := range names {
			t, err := template.New("layout.html").Funcs(funcs).ParseFS(web.Templates, "layout.html", name+".html")
			if err != nil {
				return nil, err
			}
			p.byLang[lang.Code][name] = t
		}
	}
	return p, nil
}

// view is what a page's template receives: the page's own data, plus what
// the layout shows on every page.
type view struct {
	Lang      *i18n.Lang
	Languages []*i18n.Lang // for the language switch
	Return    string       // the current page, where the switch goes back to (D99)
	Data      any          // the page's own data
}

// render writes a full page in the request's language. It renders into a
// buffer first, so a template error gives a clean 500 instead of half a
// page.
func (p *pages) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	lang := requestLang(p.catalog, r)
	v := view{
		Lang:      lang,
		Languages: p.catalog.Languages(),
		Return:    r.URL.RequestURI(),
		Data:      data,
	}
	var buf bytes.Buffer
	if err := p.byLang[lang.Code][name].ExecuteTemplate(&buf, "layout", v); err != nil {
		slog.Error("render page", "page", name, "lang", lang.Code, "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// The language comes from the cookie or the header: a cache must not
	// give this page to a browser that would get another language.
	h.Set("Vary", "Accept-Language, Cookie")
	buf.WriteTo(w)
}

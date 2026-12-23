// Package server runs the HTTP server: routes, middleware and page rendering.
package server

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/duddo/speech-shadowing/internal/accounts"
	"github.com/duddo/speech-shadowing/internal/audio"
	"github.com/duddo/speech-shadowing/internal/cleanup"
	"github.com/duddo/speech-shadowing/internal/database"
	"github.com/duddo/speech-shadowing/internal/email"
	"github.com/duddo/speech-shadowing/internal/engine"
	"github.com/duddo/speech-shadowing/internal/exercises"
	"github.com/duddo/speech-shadowing/internal/i18n"
	"github.com/duddo/speech-shadowing/internal/learners"
	"github.com/duddo/speech-shadowing/internal/scoring"
	"github.com/duddo/speech-shadowing/internal/settings"
	"github.com/duddo/speech-shadowing/internal/web"
)

// shutdownTimeout is how long running requests may take to finish on
// shutdown (D89).
const shutdownTimeout = 30 * time.Second

// healthTimeout bounds the database check of /health.
const healthTimeout = 5 * time.Second

// readTimeout is how long a request, headers and body, may take to arrive
// (D188). With no IdleTimeout, it is also how long an idle keep-alive
// connection stays open.
const readTimeout = 60 * time.Second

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

	a, err := newApp(ctx, logger, db, cfg.DataDir)
	if err != nil {
		return err
	}
	a.version = cfg.Version
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           a.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       readTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	logger.Info("listening", "addr", ln.Addr().String(), "version", cfg.Version, "data_dir", cfg.DataDir)

	// The TTS queue (D79) runs until the server stops.
	queueCtx, stopQueue := context.WithCancel(context.Background())
	queueDone := make(chan struct{})
	go func() {
		a.queue.Run(queueCtx)
		close(queueDone)
	}()
	defer func() {
		stopQueue()
		<-queueDone
	}()

	// The daily cleanup (05, D113, D202) runs until the server stops.
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	cleanupDone := make(chan struct{})
	go func() {
		job := cleanup.Job{DB: a.db, Settings: a.settings, AudioDir: a.audioDir, TmpDir: a.tmpDir, Logger: a.logger}
		job.Run(cleanupCtx)
		close(cleanupDone)
	}()
	defer func() {
		stopCleanup()
		<-cleanupDone
	}()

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
	a.waitBackground(shutdownCtx)
	logger.Info("stopped")
	return nil
}

// Handler returns the app's routes wrapped in the common middleware. If
// setup isn't finished, it creates the setup secret and logs the setup path
// (06.04 start-up step 4, FR-ACC-16). The TTS queue doesn't run.
func Handler(ctx context.Context, logger *slog.Logger, db *sql.DB, dataDir string) (http.Handler, error) {
	a, err := newApp(ctx, logger, db, dataDir)
	if err != nil {
		return nil, err
	}
	return a.routes(), nil
}

// app holds what the handlers share.
type app struct {
	version  string // the running version, for the footer (D208)
	logger   *slog.Logger
	db       *sql.DB
	catalog  *i18n.Catalog
	pages    *pages
	settings *settings.Store
	limiter  *rateLimiter // sign-in requests (FR-ACC-05)
	// sleep waits: time.Sleep, replaced in tests. The sign-in reply uses
	// it to take the same time either way (D190).
	sleep func(time.Duration)

	// sendEmail sends an email: email.Send, replaced in tests.
	sendEmail func(context.Context, email.Server, email.Message) error
	// The speech engines (05): the OpenAI-compatible adapter, replaced in
	// tests.
	stt engine.STT
	tts engine.TTS
	// background tracks the emails sent after the reply (D172).
	background sync.WaitGroup

	// Reference audio (D72): its folder, the processing (T13), and the TTS
	// queue (D79).
	audioDir string
	tmpDir   string
	audio    audioProcessor // audio.FFmpeg, replaced in tests
	queue    *exercises.Queue

	// Scoring (FR-SCO): the transcriptions running at once (D73), and the
	// scorer (FR-SCO-04).
	transcriptions slots
	scorer         scoring.Scorer

	// setupDone is false until the admin account exists (D127). Once true,
	// it stays true: the admin can't be deleted.
	setupDone atomic.Bool
	// setupSecret is the secret in the setup path, created at start while
	// setup isn't finished. It is kept only in memory (D57).
	setupSecret string
}

// newApp returns the app. dataDir must hold the audio and tmp folders
// (prepareDataDir).
func newApp(ctx context.Context, logger *slog.Logger, db *sql.DB, dataDir string) (*app, error) {
	catalog, err := i18n.Load(web.I18n)
	if err != nil {
		return nil, err
	}
	pages, err := parsePages(catalog, "home", "error", "setup", "setup-progress", "settings", "sign-in", "auth",
		"author", "exercise-new", "exercise", "start", "practice", "summary", "progress", "forget",
		"about", "terms", "accounts")
	if err != nil {
		return nil, err
	}
	store, err := settings.Load(ctx, db)
	if err != nil {
		return nil, err
	}
	engines := engine.New(store, logger)
	audioDir, tmpDir := filepath.Join(dataDir, audioFolder), filepath.Join(dataDir, tmpFolder)
	processor := audio.New(store, tmpDir)
	a := &app{logger: logger, db: db, catalog: catalog, pages: pages, settings: store,
		limiter: newRateLimiter(), sleep: time.Sleep, sendEmail: email.Send, stt: engines, tts: engines,
		audioDir: audioDir, tmpDir: tmpDir, audio: processor, scorer: scoring.Words{},
		queue: exercises.NewQueue(db, store, engines, processor, audioDir, tmpDir, logger)}
	done, err := accounts.AdminExists(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("check setup: %w", err)
	}
	a.setupDone.Store(done)
	if !done {
		a.setupSecret = newSetupSecret()
		logger.Info("setup isn't finished: open the setup path to create the admin",
			"path", setupPath(a.setupSecret))
	}
	return a, nil
}

// The routes that take a file, a recording, as a multipart body (D188).
const (
	attemptRoute   = "POST /exercises/{id}/segments/{n}/attempts"
	recordingRoute = "POST /author/exercises/{id}/segments/{sid}/recording"
	sttTestRoute   = "POST /admin/settings/stt/test"
)

// uploadRoutes are the routes of limitBodies that may take a file.
var uploadRoutes = map[string]bool{attemptRoute: true, recordingRoute: true, sttTestRoute: true}

// routes returns the routes of 06.02 wrapped in the common middleware.
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.home)
	mux.HandleFunc("GET /exercises/{id}", a.exerciseStart)
	mux.HandleFunc("POST /exercises/{id}/start", a.start)
	mux.HandleFunc("GET /exercises/{id}/segments/{n}", a.practicePage)
	mux.HandleFunc(attemptRoute, a.attempt)
	mux.HandleFunc("GET /exercises/{id}/summary", a.summary)
	mux.HandleFunc("GET /progress", oldProgress)
	mux.Handle("GET /me", a.requireLearner(a.progressPage))
	mux.Handle("POST /me/nickname", a.requireLearner(a.setNickname))
	mux.Handle("GET /me/forget", a.requireLearner(a.forgetPage))
	mux.Handle("POST /me/forget", a.requireLearner(a.forget))
	mux.HandleFunc("GET /about", a.about)
	mux.HandleFunc("GET /terms", a.terms)
	mux.HandleFunc("POST /lang", a.setLang)
	mux.HandleFunc("POST /theme", a.setTheme)
	mux.HandleFunc("GET /health", health(a.logger, a.db))
	mux.Handle("GET /static/", http.StripPrefix("/static", staticFiles()))
	mux.HandleFunc("GET /robots.txt", robots)

	mux.HandleFunc("GET /setup/{secret}", a.setupPage)
	mux.HandleFunc("POST /setup/{secret}", a.createAdmin)
	mux.HandleFunc("GET /sign-in", a.signInPage)
	mux.HandleFunc("POST /sign-in", a.requestLink)
	mux.HandleFunc("GET /auth/{token}", a.linkPage)
	mux.HandleFunc("POST /auth/{token}", a.useLink)
	mux.Handle("POST /sign-out", a.requireAccount(a.signOut))
	mux.Handle("GET /admin/accounts", a.requireAdmin(a.accountsPage))
	mux.Handle("POST /admin/accounts", a.requireAdmin(a.invite))
	mux.Handle("POST /admin/accounts/{aid}/resend", a.requireAdmin(a.resend))
	mux.Handle("POST /admin/accounts/{aid}/revoke", a.requireAdmin(a.revoke))
	mux.Handle("POST /admin/accounts/{aid}/reinstate", a.requireAdmin(a.reinstate))
	mux.Handle("POST /admin/accounts/{aid}/delete", a.requireAdmin(a.deleteAccount))
	mux.Handle("GET /admin/settings", a.requireAdmin(a.settingsPage))
	mux.Handle("POST /admin/settings/{group}", a.requireAdmin(a.saveSettings))
	mux.Handle("POST /admin/settings/smtp/test", a.requireAdmin(a.testEmail))
	mux.Handle(sttTestRoute, a.requireAdmin(a.testSTT))
	mux.Handle("POST /admin/settings/tts/test", a.requireAdmin(a.testTTS))
	mux.Handle("POST /admin/settings/tts/regenerate-all", a.requireAdmin(a.regenerateAll))
	mux.HandleFunc("GET /audio/{file}", a.audioFile)

	// Authoring (06.02): every route needs an account; each checks that the
	// exercise is the account's own, or that it is the admin (D20).
	author := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.requireAccount(h)) }
	author("GET /author", a.myExercises)
	author("GET /author/exercises/new", a.newExercise)
	author("POST /author/exercises", a.createExercise)
	author("GET /author/exercises/{id}", a.exercisePage)
	author("POST /author/exercises/{id}", a.updateExercise)
	author("POST /author/exercises/{id}/publish", a.publish)
	author("POST /author/exercises/{id}/unpublish", a.unpublish)
	author("POST /author/exercises/{id}/delete", a.deleteExercise)
	author("POST /author/exercises/{id}/segments", a.addSegment)
	author("POST /author/exercises/{id}/segments/{sid}", a.updateSegment)
	author("POST /author/exercises/{id}/segments/{sid}/move", a.moveSegment)
	author("POST /author/exercises/{id}/segments/{sid}/delete", a.deleteSegment)
	author(recordingRoute, a.uploadRecording)
	author("POST /author/exercises/{id}/segments/{sid}/use-tts", a.useTTS)
	author("POST /author/exercises/{id}/segments/{sid}/retry-tts", a.retryTTS)
	author("GET /author/exercises/{id}/segments/{sid}/status", a.segmentStatus)

	mux.HandleFunc("/", a.notFound) // everything else

	return logRequests(a.logger, securityHeaders(recoverPanics(a.logger,
		checkOrigin(a.limitBodies(mux, a.setupGate(a.loadSession(a.loadLearner(mux))))))))
}

// waitBackground waits for the emails being sent, until ctx ends.
func (a *app) waitBackground(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		a.background.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		a.logger.Warn("shutdown: stopped waiting for emails being sent")
	}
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

// pages holds every page's template, parsed once per UI language, each
// with that language's template functions: t, date, datetime, decimal,
// hasPrefix and static. A page of contentPages also gets its text in that language,
// as the "content" template.
type pages struct {
	byLang map[string]map[string]*template.Template // language code → page name → template
}

// quoteWords returns the template function "quote": a message, as "t", with
// each value marked as words of wordsLang, so that a screen reader says
// them in it.
func quoteWords(lang *i18n.Lang) func(key, wordsLang string, args ...string) (template.HTML, error) {
	return func(key, wordsLang string, args ...string) (template.HTML, error) {
		// Each value is put between two private-use characters, which
		// escaping leaves alone, and which then become the mark.
		const open, shut = "\ue000", "\ue001"
		values := make([]any, len(args))
		for i, v := range args {
			if i%2 == 1 {
				v = open + v + shut
			}
			values[i] = v
		}
		text, err := lang.T(key, values...)
		if err != nil {
			return "", err
		}
		return template.HTML(strings.NewReplacer(
			open, `<span lang="`+template.HTMLEscapeString(wordsLang)+`">`, shut, "</span>",
		).Replace(template.HTMLEscapeString(text))), nil
	}
}

// contentPages are the pages whose text is a file per UI language in
// web.Content, <page>.<lang>.html: long texts the owner writes, the About
// page's privacy notes and the author terms (D91, D156, D157). A missing
// file stops the app at start, as a missing message does.
var contentPages = map[string]bool{"about": true, "terms": true}

func parsePages(catalog *i18n.Catalog, names ...string) (*pages, error) {
	p := &pages{byLang: map[string]map[string]*template.Template{}}
	for _, lang := range catalog.Languages() {
		funcs := template.FuncMap{
			"t":         lang.T,
			"quote":     quoteWords(lang),
			"date":      lang.Date,
			"datetime":  lang.DateTime,
			"decimal":   lang.Decimal,
			"hasPrefix": strings.HasPrefix,
			"static":    staticURL,
		}
		p.byLang[lang.Code] = map[string]*template.Template{}
		for _, name := range names {
			t, err := template.New("layout.html").Funcs(funcs).ParseFS(web.Templates, "layout.html", "partials.html", name+".html")
			if err != nil {
				return nil, err
			}
			if contentPages[name] {
				file := name + "." + lang.Code + ".html"
				text, err := fs.ReadFile(web.Content, file)
				if err != nil {
					return nil, fmt.Errorf("page text: %w", err)
				}
				if _, err := t.New("content").Parse(string(text)); err != nil {
					return nil, fmt.Errorf("page text %s: %w", file, err)
				}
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
	Languages []*i18n.Lang      // for the language switch
	Return    string            // the current page, where the switch goes back to (D99)
	Path      string            // the current page's path, to mark its link in the header
	Theme     string            // "light" or "dark" if chosen with the switch, "" to follow the device (D184)
	Account   *accounts.Account // the signed-in account, or nil
	Learner   *learners.Learner // the learner of the cookie, or nil
	// SetupMode is true until setup is finished. The layout then hides the
	// language switch: POST /lang would show "setup in progress" too.
	SetupMode bool
	// EmailBanner: an admin page, while email features are disabled
	// (FR-ACC-19, S14).
	EmailBanner bool
	Version     string // the running version, for the footer (D208)
	Data        any    // the page's own data
}

// render writes a full page in the request's language, with the given
// status.
func (a *app) render(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	a.execute(w, r, status, name, "layout", data)
}

// renderFragment writes only the template block of a page, for htmx
// (D83).
func (a *app) renderFragment(w http.ResponseWriter, r *http.Request, status int, page, block string, data any) {
	a.execute(w, r, status, page, block, data)
}

// execute writes the template block of a page. It renders into a buffer
// first, so a template error gives a clean 500 instead of half a page.
func (a *app) execute(w http.ResponseWriter, r *http.Request, status int, name, block string, data any) {
	lang := requestLang(a.catalog, r)
	v := view{
		Lang:      lang,
		Languages: a.catalog.Languages(),
		Return:    r.URL.RequestURI(),
		Path:      r.URL.Path,
		Theme:     requestTheme(r),
		SetupMode: !a.setupDone.Load(),
		Version:   a.version,
		Data:      data,
	}
	if l, ok := currentLearner(r); ok {
		v.Learner = &l
	}
	if acc, ok := signedIn(r); ok {
		v.Account = &acc
		v.EmailBanner = acc.IsAdmin() && strings.HasPrefix(r.URL.Path, "/admin/") &&
			!a.settings.Get().EmailReady()
	}
	var buf bytes.Buffer
	if err := a.pages.byLang[lang.Code][name].ExecuteTemplate(&buf, block, v); err != nil {
		slog.Error("render page", "page", name, "lang", lang.Code, "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// The language comes from the cookie or the header: a cache must not
	// give this page to a browser that would get another language. htmx
	// gets only a part of some pages, at the same URL (D83).
	h.Set("Vary", "Accept-Language, Cookie, HX-Request")
	// No shared cache keeps a page: it shows the visitor's nickname, their
	// drafts, the admin's settings. An account's pages aren't kept at all,
	// for the next person at a shared computer. A response that sets a
	// cookie, or holds a sign-in token, already says no-store.
	if h.Get("Cache-Control") == "" {
		if _, ok := signedIn(r); ok {
			h.Set("Cache-Control", "no-store")
		} else {
			h.Set("Cache-Control", "private, no-cache")
		}
	}
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// errorPage is an error page's title and text: message keys (S17).
type errorPage struct {
	Title, Text string
}

var errorPages = map[int]errorPage{
	http.StatusForbidden:           {"error.forbidden.title", "error.forbidden.text"},
	http.StatusConflict:            {"error.busy.title", "error.busy.text"},
	http.StatusNotFound:            {"error.not_found.title", "error.not_found.text"},
	http.StatusInternalServerError: {"error.server.title", "error.server.text"},
}

// renderError writes the error page of a status in errorPages (S17).
func (a *app) renderError(w http.ResponseWriter, r *http.Request, status int) {
	a.render(w, r, status, "error", errorPages[status])
}

func (a *app) notFound(w http.ResponseWriter, r *http.Request) {
	a.renderError(w, r, http.StatusNotFound)
}

// serverError logs err and writes the "something went wrong" page.
func (a *app) serverError(w http.ResponseWriter, r *http.Request, err error) {
	a.logger.Error("request failed", "method", r.Method, "path", redactPath(r.URL.Path), "err", err)
	a.renderError(w, r, http.StatusInternalServerError)
}

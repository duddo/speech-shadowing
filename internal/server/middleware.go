package server

import (
	"errors"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"path"
	"runtime/debug"
	"strings"
	"time"
)

// contentSecurityPolicy allows scripts and styles only from the site itself
// (NFR-SEC-05). media-src allows blob: so learners can play back their own
// recording (D138), and data: for the admin's voice test (D174); img-src
// allows data: for the stylesheet's inline icons (the select arrow).
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data:; " +
	"media-src 'self' blob: data:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// securityHeaders sets the response headers of NFR-SEC-05 on every response.
// Referrer-Policy same-origin keeps URLs with sign-in tokens from reaching
// other sites, while browsers still send a real Origin on the site's own
// POSTs for checkOrigin (D148).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// Browsers keep to HTTPS for a year (D189); they ignore the header
		// on a plain-HTTP response, such as in development.
		h.Set("Strict-Transport-Security", "max-age=31536000")
		next.ServeHTTP(w, r)
	})
}

// checkOrigin rejects every request that changes state (any method but GET
// and HEAD) unless it comes from the site itself (CSRF, D83, D124).
func checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin reports whether the browser says the request comes from this
// site (D189). If the browser sends Sec-Fetch-Site, its verdict decides:
// only same-origin passes. Browsers without it (Safari 16.0–16.3, D148) are
// checked by Origin, which must be this site over HTTPS: the app speaks
// plain HTTP behind the edge, so it can't see the browser's scheme, but
// people reach it only over HTTPS (NFR-SEC-01). HTTP is accepted only on
// a loopback host, for development. A request with neither header is
// refused.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	origin := r.Header.Get("Origin")
	return origin == "https://"+r.Host || (loopback(r.Host) && origin == "http://"+r.Host)
}

// loopback reports whether host, with or without a port, is this machine.
func loopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// formMax is the largest body of a request to a route that takes no file
// (D188): far above the largest form, an exercise's description at its
// longest, URL-encoded.
const formMax = 1 << 20

// limitBodies bounds the body of every request that changes state (D188).
// A route in uploadRoutes takes a body up to the upload limit, which its
// handler reads with readUpload. Any other route takes a URL-encoded form
// of at most formMax, parsed here, before its handler: a multipart body is
// refused, so no route but an upload one parses one, and none leaves a
// temporary file. mux tells the route of a request.
func (a *app) limitBodies(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if _, pattern := mux.Handler(r); uploadRoutes[pattern] {
			r.Body = http.MaxBytesReader(w, r.Body, a.settings.Get().Params.UploadMax()+multipartSlack)
			next.ServeHTTP(w, r)
			return
		}
		if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); strings.HasPrefix(media, "multipart/") {
			http.Error(w, http.StatusText(http.StatusUnsupportedMediaType), http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, formMax)
		if err := r.ParseForm(); err != nil {
			status := http.StatusBadRequest
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			http.Error(w, http.StatusText(status), status)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoverPanics turns a panic in a handler into a 500 and a log line. It
// replaces net/http's own recovery, which logs the client's IP address (D93).
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			logger.Error("panic", "method", r.Method, "path", redactPath(r.URL.Path),
				"err", v, "stack", string(debug.Stack()))
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}

// logRequests logs one line per request: method, path, status and duration.
// No IP addresses or other personal data (D93); secrets in paths are hidden
// (D147). The query string is not logged.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		logger.Info("request", "method", r.Method, "path", redactPath(r.URL.Path),
			"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}

// secretPrefixes are the paths whose next segment is a secret: sign-in
// tokens and the setup secret (D147).
var secretPrefixes = []string{"/auth/", "/setup/"}

// redactPath hides the secret segment of a sign-in or setup path.
func redactPath(p string) string {
	p = path.Clean(p)
	for _, prefix := range secretPrefixes {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			return prefix + "***" + rest[i:]
		}
		return prefix + "***"
	}
	return p
}

// statusRecorder remembers the status code written to a response.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

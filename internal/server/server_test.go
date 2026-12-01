package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	h, err := Handler(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestRoutes(t *testing.T) {
	h := newHandler(t)
	tests := []struct {
		path        string
		status      int
		contentType string
	}{
		{"/", http.StatusOK, "text/html; charset=utf-8"},
		{"/health", http.StatusOK, "text/plain; charset=utf-8"},
		{"/static/htmx.min.js", http.StatusOK, "text/javascript; charset=utf-8"},
		{"/static/pico.classless.min.css", http.StatusOK, "text/css; charset=utf-8"},
		{"/static/", http.StatusNotFound, ""},
		{"/missing", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.status {
			t.Errorf("GET %s: status %d, want %d", tt.path, rec.Code, tt.status)
		}
		if tt.contentType != "" && rec.Header().Get("Content-Type") != tt.contentType {
			t.Errorf("GET %s: Content-Type %q, want %q", tt.path, rec.Header().Get("Content-Type"), tt.contentType)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newHandler(t)
	for _, path := range []string{"/", "/missing", "/static/app.css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		for name, want := range map[string]string{
			"Content-Security-Policy": contentSecurityPolicy,
			"Referrer-Policy":         "same-origin",
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, want)
			}
		}
	}
}

func TestCheckOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := checkOrigin(ok)
	tests := []struct {
		name    string
		method  string
		headers map[string]string
		status  int
	}{
		{"GET needs no check", http.MethodGet, nil, http.StatusOK},
		{"POST without headers", http.MethodPost, nil, http.StatusForbidden},
		{"Sec-Fetch-Site same-origin", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"Sec-Fetch-Site same-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"Sec-Fetch-Site cross-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"Origin equals Host", http.MethodPost, map[string]string{"Origin": "https://example.com"}, http.StatusOK},
		{"Origin of another host", http.MethodPost, map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"Origin with another port", http.MethodPost, map[string]string{"Origin": "https://example.com:8443"}, http.StatusForbidden},
		{"Origin null", http.MethodPost, map[string]string{"Origin": "null"}, http.StatusForbidden},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(tt.method, "https://example.com/lang", strings.NewReader(""))
		for k, v := range tt.headers {
			r.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != tt.status {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.status)
		}
	}
}

func TestRedactPath(t *testing.T) {
	tests := map[string]string{
		"/":                    "/",
		"/exercises/3":         "/exercises/3",
		"/auth/s3cret":         "/auth/***",
		"/auth//s3cret":        "/auth/***",
		"/setup/s3cret":        "/setup/***",
		"/setup/s3cret/extra":  "/setup/***/extra",
		"/authors/not-a-token": "/authors/not-a-token",
	}
	for in, want := range tests {
		if got := redactPath(in); got != want {
			t.Errorf("redactPath(%q) = %q, want %q", in, got, want)
		}
	}
}

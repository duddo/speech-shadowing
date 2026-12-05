package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// rateWindow is the period the sign-in limit counts requests over: the
// limit is per hour (FR-ACC-05).
const rateWindow = time.Hour

// rateLimiter counts requests per key, e.g. per IP address, over the last
// rateWindow. Counts are kept in memory only and reset on restart (D80).
type rateLimiter struct {
	mu    sync.Mutex
	hits  map[string][]time.Time // key → times of its counted requests, oldest first
	swept time.Time              // when keys with no recent request were last dropped
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}}
}

// allow reports whether one more request fits within limit for every key.
// If it does, the request is counted for each key; a refused request isn't
// counted, so it doesn't push the next allowed one further away.
func (l *rateLimiter) allow(now time.Time, limit int, keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	since := now.Add(-rateWindow)
	if now.Sub(l.swept) > rateWindow {
		// Drop the keys whose newest request is too old, so the map
		// doesn't grow forever.
		for k, times := range l.hits {
			if !times[len(times)-1].After(since) {
				delete(l.hits, k)
			}
		}
		l.swept = now
	}
	for _, k := range keys {
		if len(recent(l.hits[k], since)) >= limit {
			return false
		}
	}
	for _, k := range keys {
		l.hits[k] = append(recent(l.hits[k], since), now)
	}
	return true
}

// recent returns the times after since.
func recent(times []time.Time, since time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(since) {
		i++
	}
	return times[i:]
}

// clientIP returns the client's IP address: from the CF-Connecting-IP
// header that Cloudflare sets, always trusted (D125), else from the
// connection.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

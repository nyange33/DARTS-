package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type windowLimit struct {
	mu sync.Mutex
	m  map[string][]time.Time
}

func (l *windowLimit) allow(key string, max int, window time.Duration) bool {
	now := time.Now()
	cut := now.Add(-window)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string][]time.Time{}
	}
	hits := l.m[key]
	kept := hits[:0]
	for _, at := range hits {
		if at.After(cut) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= max {
		if len(kept) == 0 {
			delete(l.m, key)
		} else {
			l.m[key] = kept
		}
		return false
	}
	l.m[key] = append(kept, now)
	return true
}

var attempts = windowLimit{m: map[string][]time.Time{}}

func resetAttempts() {
	attempts = windowLimit{m: map[string][]time.Time{}}
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		first := strings.TrimSpace(strings.Split(fwd, ",")[0])
		if first != "" && net.ParseIP(first) != nil {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) allowAttempt(w http.ResponseWriter, r *http.Request, kind string) bool {
	ip := clientIP(r)
	if !attempts.allow(kind+":ip:"+ip, 40, 10*time.Minute) ||
		!attempts.allow(kind+":min", 60, time.Minute) ||
		!attempts.allow(kind+":day", 500, 24*time.Hour) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много попыток, подождите"})
		return false
	}
	return true
}

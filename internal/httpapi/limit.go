package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type attemptWindow struct {
	at     []time.Time
	window time.Duration
}

type windowLimit struct {
	mu sync.Mutex
	m  map[string]attemptWindow
}

func (l *windowLimit) allow(key string, max int, window time.Duration) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]attemptWindow{}
	}
	l.evict(now)
	slot := l.m[key]
	cut := now.Add(-window)
	kept := make([]time.Time, 0, len(slot.at))
	for _, at := range slot.at {
		if at.After(cut) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= max {
		l.m[key] = attemptWindow{at: kept, window: window}
		return false
	}
	l.m[key] = attemptWindow{at: append(kept, now), window: window}
	return true
}

func (l *windowLimit) evict(now time.Time) {
	for key, slot := range l.m {
		win := slot.window
		if win <= 0 || len(slot.at) == 0 || !slot.at[len(slot.at)-1].After(now.Add(-win)) {
			delete(l.m, key)
		}
	}
}

var attempts = windowLimit{m: map[string]attemptWindow{}}

func resetAttempts() {
	attempts.mu.Lock()
	defer attempts.mu.Unlock()
	attempts.m = map[string]attemptWindow{}
}

// ParseTrustedProxies разбирает список IP и сетей через запятую.
// Пустая строка значит, что заголовок X-Forwarded-For не используется.
func ParseTrustedProxies(list string) ([]*net.IPNet, error) {
	list = strings.TrimSpace(list)
	if list == "" {
		return nil, nil
	}
	var nets []*net.IPNet
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]") {
			part = part[1 : len(part)-1]
		}
		if strings.Contains(part, "/") {
			_, n, err := net.ParseCIDR(part)
			if err != nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES: %q не адрес и не сеть", part)
			}
			nets = append(nets, n)
			continue
		}
		ip := net.ParseIP(part)
		if ip == nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q не адрес и не сеть", part)
		}
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(len(ip)*8, len(ip)*8)})
	}
	return nets, nil
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		host = r.RemoteAddr
	}
	return strings.Trim(host, "[]")
}

func (s *Server) trusts(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, n := range s.TrustedProxies {
		if n.Contains(parsed) {
			return true
		}
	}
	return false
}

// clientIP — адрес соединения. X-Forwarded-For читается, только если этот
// адрес входит в TrustedProxies: с конца заголовка пропускаются доверенные
// прокси, остаётся адрес клиента.
func (s *Server) clientIP(r *http.Request) string {
	host := remoteHost(r)
	if !s.trusts(host) {
		return host
	}
	if ip := forwardedClientIP(r, s.trusts); ip != "" {
		return ip
	}
	return host
}

func forwardedClientIP(r *http.Request, trusted func(string) bool) string {
	fwd := r.Header.Get("X-Forwarded-For")
	if strings.TrimSpace(fwd) == "" {
		return ""
	}
	parts := strings.Split(fwd, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand := strings.TrimSpace(parts[i])
		if net.ParseIP(cand) == nil {
			continue
		}
		if trusted(cand) {
			continue
		}
		return cand
	}
	return ""
}

// AllowKeyed ограничивает попытки.
// Вход клиента дополнительно режется общим счётчиком за минуту и за сутки:
// так перебор номера заказа с разных адресов не раздувается.
// Вход администратора считается только по своему ключу. Общий счётчик
// позволял чужим адресам закрыть вход.
func AllowKeyed(kind, key string) bool {
	if !attempts.allow(kind+":ip:"+key, 40, 10*time.Minute) {
		return false
	}
	if kind == "admin" {
		return true
	}
	return attempts.allow(kind+":min", 60, time.Minute) &&
		attempts.allow(kind+":day", 500, 24*time.Hour)
}

func (s *Server) allowAttempt(w http.ResponseWriter, r *http.Request, kind string) bool {
	if !AllowKeyed(kind, s.clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много попыток, подождите"})
		return false
	}
	return true
}

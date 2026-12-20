package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEvictsExpiredAttempts(t *testing.T) {
	l := windowLimit{m: map[string]attemptWindow{}}
	old := time.Now().Add(-2 * time.Hour)
	l.m["gone"] = attemptWindow{at: []time.Time{old}, window: time.Minute}
	l.m["stay"] = attemptWindow{at: []time.Time{time.Now()}, window: time.Minute}
	for i := 0; i < 50; i++ {
		l.m[fmt.Sprintf("idle-%d", i)] = attemptWindow{at: []time.Time{old}, window: 10 * time.Minute}
	}
	if !l.allow("new", 5, time.Minute) {
		t.Fatal("allow")
	}
	if _, ok := l.m["gone"]; ok {
		t.Fatal("expired key kept")
	}
	if _, ok := l.m["stay"]; !ok {
		t.Fatal("fresh key evicted")
	}
	if _, ok := l.m["new"]; !ok {
		t.Fatal("new key missing")
	}
	if len(l.m) != 2 {
		t.Fatalf("idle keys left: %d", len(l.m))
	}
}

func TestResetAttemptsClearsUnderLock(t *testing.T) {
	resetAttempts()
	t.Cleanup(resetAttempts)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			AllowKeyed("admin", "198.51.100.9")
		}
		close(done)
	}()
	for i := 0; i < 50; i++ {
		resetAttempts()
	}
	<-done
	resetAttempts()
	if !AllowKeyed("admin", "198.51.100.9") {
		t.Fatal("limit stayed after reset")
	}
}

func TestAdminLimitDoesNotLockOtherAddresses(t *testing.T) {
	resetAttempts()
	t.Cleanup(resetAttempts)
	for i := 0; i < 40; i++ {
		if !AllowKeyed("admin", "198.51.100.1") {
			t.Fatalf("attempt %d", i)
		}
	}
	if AllowKeyed("admin", "198.51.100.1") {
		t.Fatal("the same address was not limited")
	}
	if !AllowKeyed("admin", "198.51.100.2") {
		t.Fatal("another address was locked out of admin login")
	}
}

func TestClientLookupLimitStaysGlobal(t *testing.T) {
	resetAttempts()
	t.Cleanup(resetAttempts)
	for i := 0; i < 60; i++ {
		if !AllowKeyed("number", fmt.Sprintf("198.51.100.%d", i)) {
			t.Fatalf("attempt %d", i)
		}
	}
	if AllowKeyed("number", "203.0.113.9") {
		t.Fatal("order lookup no longer has a global cap")
	}
}

func TestClientIPIgnoresForwardedHeader(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.9, 203.0.113.5")
	if got := s.clientIP(req); got != "203.0.113.5" {
		t.Fatal(got)
	}
}

func TestClientIPUsesForwardedHeaderFromTrustedProxy(t *testing.T) {
	nets, err := ParseTrustedProxies("10.0.0.1, 192.168.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{TrustedProxies: nets}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "198.51.100.4, 203.0.113.9")
	if got := s.clientIP(req); got != "203.0.113.9" {
		t.Fatal(got)
	}

	req.RemoteAddr = "192.168.1.8:5000"
	req.Header.Set("X-Forwarded-For", "198.51.100.4, 203.0.113.9, 192.168.1.8")
	if got := s.clientIP(req); got != "203.0.113.9" {
		t.Fatal(got)
	}

	req.RemoteAddr = "203.0.113.8:5000"
	req.Header.Set("X-Forwarded-For", "198.51.100.50")
	if got := s.clientIP(req); got != "203.0.113.8" {
		t.Fatal(got)
	}

	req.RemoteAddr = "10.0.0.1:5000"
	req.Header.Del("X-Forwarded-For")
	if got := s.clientIP(req); got != "10.0.0.1" {
		t.Fatal(got)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	if nets, err := ParseTrustedProxies("  "); err != nil || nets != nil {
		t.Fatal(err, nets)
	}
	if _, err := ParseTrustedProxies("nope"); err == nil {
		t.Fatal("expected error")
	}
	nets, err := ParseTrustedProxies("[::1], 10.1.0.0/16")
	if err != nil || len(nets) != 2 {
		t.Fatal(err, len(nets))
	}
}

func TestSpoofedForwardedForDoesNotBypassLimit(t *testing.T) {
	resetAttempts()
	s := &Server{}
	for i := 0; i < 40; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.RemoteAddr = "203.0.113.8:1000"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		rec := httptest.NewRecorder()
		if !s.allowAttempt(rec, req, "spoof") {
			t.Fatalf("attempt %d blocked early: %s", i, rec.Body.String())
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.RemoteAddr = "203.0.113.8:1000"
	req.Header.Set("X-Forwarded-For", "198.51.100.250")
	rec := httptest.NewRecorder()
	if s.allowAttempt(rec, req, "spoof") {
		t.Fatal("spoofed X-Forwarded-For bypassed the limit")
	}
	if rec.Code != http.StatusTooManyRequests {
		t.Fatal(rec.Code)
	}
}

func TestTrustedProxyLimitsByClientAddress(t *testing.T) {
	resetAttempts()
	nets, err := ParseTrustedProxies("10.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{TrustedProxies: nets}
	for i := 0; i < 40; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.RemoteAddr = "10.1.1.1:4000"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d, 203.0.113.9", (i%200)+1))
		rec := httptest.NewRecorder()
		if !s.allowAttempt(rec, req, "proxy") {
			t.Fatalf("attempt %d blocked early", i)
		}
	}
	blocked := httptest.NewRequest(http.MethodPost, "/", nil)
	blocked.RemoteAddr = "10.1.1.1:4000"
	blocked.Header.Set("X-Forwarded-For", "198.51.100.200, 203.0.113.9")
	rec := httptest.NewRecorder()
	if s.allowAttempt(rec, blocked, "proxy") {
		t.Fatal("same client behind the proxy was not limited")
	}
	other := httptest.NewRequest(http.MethodPost, "/", nil)
	other.RemoteAddr = "10.1.1.1:4000"
	other.Header.Set("X-Forwarded-For", "198.51.100.200, 203.0.113.10")
	rec = httptest.NewRecorder()
	if !s.allowAttempt(rec, other, "proxy") {
		t.Fatal(rec.Body.String())
	}
}

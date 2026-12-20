package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func lockAuth(t *testing.T, st *store.Store) {
	t.Helper()
	unlock, err := st.LockAuth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if err := st.ClearAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAdminEndpointsNeedLogin(t *testing.T) {
	st, h := testServer(t)
	lockAuth(t, st)
	paths := []struct{ method, path string }{
		{http.MethodGet, "/api/shop/settings"},
		{http.MethodPut, "/api/shop/settings"},
		{http.MethodPost, "/api/shop/logo"},
		{http.MethodPost, "/api/shop/logo/reset"},
		{http.MethodGet, "/api/shop/reviews"},
		{http.MethodPost, "/api/shop/reviews"},
		{http.MethodPost, "/api/shop/reviews/00000000-0000-0000-0000-000000000000/publish"},
		{http.MethodGet, "/api/admin/stats"},
		{http.MethodGet, "/api/shop/images"},
		{http.MethodPost, "/api/shop/images"},
		{http.MethodDelete, "/api/shop/images/00000000-0000-0000-0000-000000000000"},
	}
	for _, p := range paths {
		withKey := shopDo(h, p.method, p.path, `{}`)
		if withKey.Code != http.StatusUnauthorized {
			t.Fatalf("shop key %s %s: %d %s", p.method, p.path, withKey.Code, withKey.Body.String())
		}
		anon := do(h, p.method, p.path, `{}`, nil)
		if anon.Code != http.StatusUnauthorized {
			t.Fatalf("anon %s %s: %d %s", p.method, p.path, anon.Code, anon.Body.String())
		}
	}
	orders := shopDo(h, http.MethodGet, "/api/shop/orders", "")
	if orders.Code != http.StatusUnauthorized {
		t.Fatalf("shop key must not open orders: %d %s", orders.Code, orders.Body.String())
	}
}

func TestAdminLoginSession(t *testing.T) {
	st, h := testServer(t)
	lockAuth(t, st)

	status := do(h, http.MethodGet, "/api/admin/status", "", nil)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"needsSetup":true`) {
		t.Fatalf("status: %d %s", status.Code, status.Body.String())
	}
	short := do(h, http.MethodPost, "/api/admin/setup", `{"password":"short"}`, nil)
	if short.Code != http.StatusBadRequest {
		t.Fatalf("short: %d %s", short.Code, short.Body.String())
	}
	setup := do(h, http.MethodPost, "/api/admin/setup", `{"password":"correct-horse"}`, nil)
	if setup.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", setup.Code, setup.Body.String())
	}
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != adminCookie || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Secure {
		t.Fatalf("cookie: %+v", cookies)
	}
	again := do(h, http.MethodPost, "/api/admin/setup", `{"password":"another-horse"}`, nil)
	if again.Code != http.StatusConflict {
		t.Fatalf("second setup: %d %s", again.Code, again.Body.String())
	}
	denied := do(h, http.MethodPut, "/api/shop/settings", `{"name":"DARTS","color":"#2F6FED","address":"ул. Ленина, 12"}`, nil)
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("put without cookie: %d", denied.Code)
	}
	saved := do(h, http.MethodPut, "/api/shop/settings", `{"name":"Мастер","color":"#2F6FED","address":"ул. Ленина, 12"}`, cookies[0])
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), "Мастер") {
		t.Fatalf("put: %d %s", saved.Code, saved.Body.String())
	}
	out := do(h, http.MethodPost, "/api/admin/logout", "", cookies[0])
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", out.Code)
	}
	after := do(h, http.MethodGet, "/api/shop/reviews", "", cookies[0])
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d %s", after.Code, after.Body.String())
	}

	bad := do(h, http.MethodPost, "/api/admin/login", `{"password":"wrong-horse"}`, nil)
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("bad login: %d %s", bad.Code, bad.Body.String())
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"password":"correct-horse"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
	secure := rec.Result().Cookies()
	if len(secure) != 1 || !secure[0].Secure || !secure[0].HttpOnly {
		t.Fatalf("secure cookie: %+v", secure)
	}
}

func TestAdminLoginLockout(t *testing.T) {
	st, h := testServer(t)
	lockAuth(t, st)
	var saw bool
	for i := 0; i < 45; i++ {
		rec := do(h, http.MethodPost, "/api/admin/login", `{"password":"wrong-horse"}`, nil)
		if rec.Code == http.StatusTooManyRequests {
			saw = true
			break
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("login %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if !saw {
		t.Fatal("admin login was not limited")
	}
}

func TestProductionSetupIsClosed(t *testing.T) {
	st, err := store.OpenTest(context.Background())
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	lockAuth(t, st)
	resetAttempts()
	h := (&Server{Store: st, ShopKey: "test-shop-key", DataDir: t.TempDir(), AllowAdminSetup: false}).Handler()
	rec := do(h, http.MethodPost, "/api/admin/setup", `{"password":"correct-horse"}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("production setup: %d %s", rec.Code, rec.Body.String())
	}
}

func TestProductionLoginRejectsPlaceholder(t *testing.T) {
	st, err := store.OpenTest(context.Background())
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	lockAuth(t, st)
	resetAttempts()
	if err := st.SetAdminPassword(context.Background(), "change-me-admin"); err != nil {
		t.Fatal(err)
	}
	h := (&Server{Store: st, Production: true}).Handler()
	bad := do(h, http.MethodPost, "/api/admin/login", `{"password":"change-me-admin"}`, nil)
	if bad.Code != http.StatusUnauthorized || !strings.Contains(bad.Body.String(), "заглушка") {
		t.Fatalf("placeholder login: %d %s", bad.Code, bad.Body.String())
	}
	if len(bad.Result().Cookies()) != 0 {
		t.Fatal("placeholder login set a cookie")
	}
	if err := st.SetAdminPassword(context.Background(), "correct-horse"); err != nil {
		t.Fatal(err)
	}
	ok := do(h, http.MethodPost, "/api/admin/login", `{"password":"correct-horse"}`, nil)
	if ok.Code != http.StatusOK {
		t.Fatalf("real login: %d %s", ok.Code, ok.Body.String())
	}
	adminCookie := ok.Result().Cookies()
	if len(adminCookie) != 1 || adminCookie[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("admin cookie: %+v", adminCookie)
	}
	placeholderWorker := do(h, http.MethodPost, "/api/admin/workers", `{"login":"ivan","name":"Иван","password":"change-me"}`, adminCookie[0])
	if placeholderWorker.Code != http.StatusBadRequest || !strings.Contains(placeholderWorker.Body.String(), "заглушка") {
		t.Fatalf("placeholder worker: %d %s", placeholderWorker.Code, placeholderWorker.Body.String())
	}
	worker := do(h, http.MethodPost, "/api/admin/workers", `{"login":"ivan","name":"Иван","password":"worker-pass-1"}`, adminCookie[0])
	if worker.Code != http.StatusOK {
		t.Fatalf("create worker: %d %s", worker.Code, worker.Body.String())
	}
	workerBad := do(h, http.MethodPost, "/api/admin/login", `{"login":"ivan","password":"change-me"}`, nil)
	if workerBad.Code != http.StatusUnauthorized || !strings.Contains(workerBad.Body.String(), "заглушка") {
		t.Fatalf("worker placeholder: %d %s", workerBad.Code, workerBad.Body.String())
	}
	workerOK := do(h, http.MethodPost, "/api/admin/login", `{"login":"ivan","password":"worker-pass-1"}`, nil)
	if workerOK.Code != http.StatusOK {
		t.Fatalf("worker login: %d %s", workerOK.Code, workerOK.Body.String())
	}
	staffCookie := workerOK.Result().Cookies()
	if len(staffCookie) != 1 || staffCookie[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("worker cookie: %+v", staffCookie)
	}
}

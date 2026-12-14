package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func testServer(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	resetAttempts()
	st, err := store.OpenTest(context.Background())
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	srv := &Server{Store: st, ShopKey: "test-shop-key", DataDir: t.TempDir(), AllowAdminSetup: true}
	return st, srv.Handler()
}

func do(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestClientNeedsSession(t *testing.T) {
	st, h := testServer(t)
	order, err := st.CreateOrder(context.Background(), store.CreateInput{
		ClientName: "Ольга", Phone: "+7 900 222-33-44", Model: "Pixel", Fault: "не заряжается",
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateOrder(context.Background(), store.CreateInput{
		ClientName: "Илья", Phone: "+7 900 222-33-55", Model: "iPad", Fault: "стекло",
	})
	if err != nil {
		t.Fatal(err)
	}

	denied := do(h, http.MethodPost, "/api/client/orders/"+order.ID+"/confirm", "{}", nil)
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("confirm without session: %d %s", denied.Code, denied.Body.String())
	}

	found := do(h, http.MethodPost, "/api/client/by-number", `{"number":"#`+order.Number+`"}`, nil)
	if found.Code != http.StatusOK {
		t.Fatal(found.Code, found.Body.String())
	}
	cookies := found.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != clientCookie {
		t.Fatalf("cookie: %+v", cookies)
	}

	if _, err := st.SetStatus(context.Background(), order.ID, "Диагностика"); err != nil {
		t.Fatal(err)
	}
	ok := do(h, http.MethodPost, "/api/client/orders/"+order.ID+"/confirm", "{}", cookies[0])
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"priceConfirmed":true`) {
		t.Fatalf("confirm: %d %s", ok.Code, ok.Body.String())
	}
	foreign := do(h, http.MethodGet, "/api/client/orders/"+other.ID+"/messages", "", cookies[0])
	if foreign.Code != http.StatusNotFound {
		t.Fatalf("other order: %d %s", foreign.Code, foreign.Body.String())
	}

	phoneLogin := do(h, http.MethodPost, "/api/client/by-phone", `{"phone":"8 900 222 33 44"}`, nil)
	if phoneLogin.Code != http.StatusOK {
		t.Fatal(phoneLogin.Code, phoneLogin.Body.String())
	}
	phoneCookie := phoneLogin.Result().Cookies()[0]
	msgs := do(h, http.MethodGet, "/api/client/orders/"+order.ID+"/messages", "", phoneCookie)
	if msgs.Code != http.StatusOK {
		t.Fatalf("phone session: %d %s", msgs.Code, msgs.Body.String())
	}
	stillForeign := do(h, http.MethodPost, "/api/client/orders/"+other.ID+"/messages", `{"body":"чужой"}`, phoneCookie)
	if stillForeign.Code != http.StatusNotFound {
		t.Fatalf("phone cannot write another order: %d %s", stillForeign.Code, stillForeign.Body.String())
	}
}

func shopDo(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-Shop-Key", "test-shop-key")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func asAdmin(t *testing.T, st *store.Store, h http.Handler) *http.Cookie {
	t.Helper()
	lockAuth(t, st)
	rec := do(h, http.MethodPost, "/api/admin/setup", `{"password":"correct-horse"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookie: %+v", cookies)
	}
	return cookies[0]
}

func TestInvalidOrderID(t *testing.T) {
	st, h := testServer(t)
	cookie := asAdmin(t, st, h)
	bad := do(h, http.MethodGet, "/api/shop/orders/not-a-uuid", "", cookie)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad uuid: %d %s", bad.Code, bad.Body.String())
	}
	missing := do(h, http.MethodGet, "/api/shop/orders/00000000-0000-0000-0000-000000000000", "", cookie)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing uuid: %d %s", missing.Code, missing.Body.String())
	}
}

func TestHugeAmountIsBadRequest(t *testing.T) {
	st, h := testServer(t)
	cookie := asAdmin(t, st, h)
	rec := do(h, http.MethodPost, "/api/shop/orders", `{
		"clientName":"Анна","phone":"+7 900 111-22-33","model":"X","fault":"не включается",
		"diagnosisAmount":3000000000,"repairAmount":1
	}`, cookie)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "сумма") {
		t.Fatalf("huge amount: %d %s", rec.Code, rec.Body.String())
	}
}

func TestClientOrderListUsesSession(t *testing.T) {
	st, h := testServer(t)
	order, err := st.CreateOrder(context.Background(), store.CreateInput{
		ClientName: "Мария", Phone: "+7 900 333-44-55", Model: "Watch", Fault: "стекло",
	})
	if err != nil {
		t.Fatal(err)
	}
	login := do(h, http.MethodPost, "/api/client/by-phone", `{"phone":"+7 900 333-44-55"}`, nil)
	if login.Code != http.StatusOK {
		t.Fatal(login.Code, login.Body.String())
	}
	cookie := login.Result().Cookies()[0]
	list := do(h, http.MethodGet, "/api/client/orders", "", cookie)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), order.Number) {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	anon := do(h, http.MethodGet, "/api/client/orders", "", nil)
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon: %d", anon.Code)
	}
}

func TestLookupLockout(t *testing.T) {
	_, h := testServer(t)
	var sawTooMany bool
	for i := 0; i < 45; i++ {
		rec := do(h, http.MethodPost, "/api/client/by-number", `{"number":"000000"}`, nil)
		if rec.Code == http.StatusTooManyRequests {
			sawTooMany = true
			break
		}
		if rec.Code != http.StatusNotFound {
			t.Fatalf("lookup %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if !sawTooMany {
		t.Fatal("enumeration was not limited")
	}
}

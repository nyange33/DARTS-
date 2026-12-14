package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func testServer(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	resetAttempts()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://darts:darts@127.0.0.1:5432/darts?sslmode=disable"
	}
	st, err := store.Open(context.Background(), url)
	if err != nil {
		if strings.Contains(err.Error(), "connect") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	srv := &Server{Store: st, ShopKey: "test-shop-key", DataDir: t.TempDir()}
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

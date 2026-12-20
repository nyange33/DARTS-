package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWorkerCannotReadForeignChatOrPhoto(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan7", "Иван", "worker-pass-1")
	olga := createWorker(t, h, admin, "olga7", "Ольга", "worker-pass-2")
	own := createAssigned(t, h, admin, ivan, "КлиентИвана7", "+7 900 555-71-01")
	foreign := createAssigned(t, h, admin, olga, "КлиентОльги7", "+7 900 555-71-02")
	ivanCookie := loginStaff(t, h, "ivan7", "worker-pass-1", http.StatusOK)

	list := do(h, http.MethodGet, "/api/shop/chats", "", ivanCookie)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), own.Number) || strings.Contains(list.Body.String(), foreign.Number) {
		t.Fatalf("ivan chats: %d %s", list.Code, list.Body.String())
	}
	for _, p := range []struct{ method, path string }{
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/read"},
		{http.MethodDelete, "/api/shop/orders/" + foreign.ID + "/photos/00000000-0000-0000-0000-000000000001"},
	} {
		rec := do(h, p.method, p.path, "", ivanCookie)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("ivan %s %s: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
	}
	ownRead := do(h, http.MethodPost, "/api/shop/orders/"+own.ID+"/read", "", ivanCookie)
	if ownRead.Code != http.StatusNoContent {
		t.Fatalf("own read: %d %s", ownRead.Code, ownRead.Body.String())
	}
}

func TestListSortQuery(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	do(h, http.MethodPost, "/api/shop/orders", `{"clientName":"ЯковСорт","phone":"+7 900 555-71-03","model":"Z","fault":"тест"}`, admin)
	do(h, http.MethodPost, "/api/shop/orders", `{"clientName":"АннаСорт","phone":"+7 900 555-71-04","model":"A","fault":"тест"}`, admin)
	rec := do(h, http.MethodGet, "/api/shop/orders?q=Сорт&sort=client&dir=asc&limit=20", "", admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Orders []struct {
			ClientName string `json:"clientName"`
		} `json:"orders"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Orders) < 2 || res.Orders[0].ClientName > res.Orders[1].ClientName {
		t.Fatalf("sorted %+v", res.Orders)
	}
}

package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nyange33/darts/internal/store"
)

func TestMasterStatsAccessAndPeriod(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan-st", "Иван", "worker-pass-1")
	empty := createWorker(t, h, admin, "empty-st", "Пустой", "worker-pass-2")
	ivanCookie := loginStaff(t, h, "ivan-st", "worker-pass-1", http.StatusOK)

	today := time.Now().In(time.FixedZone("MSK", 3*60*60)).Format("2006-01-02")
	anon := do(h, http.MethodGet, "/api/admin/stats?from="+today+"&to="+today, "", nil)
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon stats: %d %s", anon.Code, anon.Body.String())
	}
	denied := do(h, http.MethodGet, "/api/admin/stats?from="+today+"&to="+today, "", ivanCookie)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("worker stats: %d %s", denied.Code, denied.Body.String())
	}
	linkDenied := do(h, http.MethodPost, "/api/shop/reviews/00000000-0000-0000-0000-000000000000/order", `{"orderId":"00000000-0000-0000-0000-000000000000"}`, ivanCookie)
	if linkDenied.Code != http.StatusForbidden {
		t.Fatalf("worker link review: %d %s", linkDenied.Code, linkDenied.Body.String())
	}

	order := createAssigned(t, h, admin, ivan, "КлиентСтат", "+7 900 622-00-01")
	issueOrder(t, h, admin, order.ID)

	created := do(h, http.MethodPost, "/api/shop/reviews", `{"name":"Анна","body":"Хорошо","stars":5,"orderId":"`+order.ID+`"}`, admin)
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), ivan) {
		t.Fatalf("review: %d %s", created.Code, created.Body.String())
	}

	ok := do(h, http.MethodGet, "/api/admin/stats?from="+today+"&to="+today, "", admin)
	if ok.Code != http.StatusOK {
		t.Fatalf("admin stats: %d %s", ok.Code, ok.Body.String())
	}
	var payload struct {
		Masters []store.MasterStat `json:"masters"`
	}
	if err := json.Unmarshal(ok.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	var ivanRow, emptyRow *store.MasterStat
	for i := range payload.Masters {
		if payload.Masters[i].ID == ivan {
			ivanRow = &payload.Masters[i]
		}
		if payload.Masters[i].ID == empty {
			emptyRow = &payload.Masters[i]
		}
	}
	if ivanRow == nil || ivanRow.IssuedCount != 1 || ivanRow.ReviewCount != 1 {
		t.Fatalf("ivan payload: %+v body %s", ivanRow, ok.Body.String())
	}
	if emptyRow == nil || emptyRow.IssuedCount != 0 || emptyRow.ReviewCount != 0 {
		t.Fatalf("empty payload: %+v", emptyRow)
	}

	outside := do(h, http.MethodGet, "/api/admin/stats?from=2020-01-01&to=2020-01-02", "", admin)
	if outside.Code != http.StatusOK {
		t.Fatalf("outside: %d %s", outside.Code, outside.Body.String())
	}
	if err := json.Unmarshal(outside.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, row := range payload.Masters {
		if row.ID == ivan && row.IssuedCount != 0 {
			t.Fatalf("order leaked outside period: %+v", row)
		}
	}

	pub := do(h, http.MethodGet, "/api/public/masters", "", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("public masters: %d %s", pub.Code, pub.Body.String())
	}
	if strings.Contains(pub.Body.String(), "issuedSum") || strings.Contains(pub.Body.String(), "avgCheck") {
		t.Fatalf("public masters leaked money: %s", pub.Body.String())
	}
}

func issueOrder(t *testing.T, h http.Handler, admin *http.Cookie, id string) {
	t.Helper()
	steps := []struct{ path, body string }{
		{"/status", `{"status":"Диагностика"}`},
		{"/confirm", `{}`},
		{"/status", `{"status":"В ремонте"}`},
		{"/status", `{"status":"Готов"}`},
		{"/status", `{"status":"Выдан"}`},
	}
	for _, step := range steps {
		rec := do(h, http.MethodPost, "/api/shop/orders/"+id+step.path, step.body, admin)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step.path, rec.Code, rec.Body.String())
		}
	}
}

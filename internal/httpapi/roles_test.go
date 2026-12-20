package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func TestWorkerSeesOnlyOwnOrders(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan", "Иван", "worker-pass-1")
	olga := createWorker(t, h, admin, "olga", "Ольга", "worker-pass-2")

	own := createAssigned(t, h, admin, ivan, "КлиентИвана", "+7 900 555-10-01")
	foreign := createAssigned(t, h, admin, olga, "КлиентОльги", "+7 900 555-10-02")

	ivanCookie := loginStaff(t, h, "ivan", "worker-pass-1", http.StatusOK)
	olgaCookie := loginStaff(t, h, "olga", "worker-pass-2", http.StatusOK)
	if loginStaff(t, h, "ivan", "wrong-pass-1", http.StatusUnauthorized) != nil {
		t.Fatal("wrong password returned a cookie")
	}

	list := do(h, http.MethodGet, "/api/shop/orders?assignee="+olga, "", ivanCookie)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), own.Number) || strings.Contains(list.Body.String(), foreign.Number) {
		t.Fatalf("ivan list: %d %s", list.Code, list.Body.String())
	}
	search := do(h, http.MethodGet, "/api/shop/orders?q="+url.QueryEscape(foreign.Client), "", ivanCookie)
	if search.Code != http.StatusOK || strings.Contains(search.Body.String(), foreign.Number) {
		t.Fatalf("ivan search: %d %s", search.Code, search.Body.String())
	}

	foreignPaths := []struct{ method, path, body string }{
		{http.MethodGet, "/api/shop/orders/" + foreign.ID, ""},
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/status", `{"status":"Диагностика"}`},
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/price", `{"diagnosisAmount":1,"repairAmount":2}`},
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/confirm", `{}`},
		{http.MethodGet, "/api/shop/orders/" + foreign.ID + "/messages", ""},
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/messages", `{"body":"чужой"}`},
		{http.MethodPost, "/api/shop/orders/" + foreign.ID + "/photo", ""},
		{http.MethodDelete, "/api/shop/orders/" + foreign.ID, ""},
	}
	for _, p := range foreignPaths {
		rec := do(h, p.method, p.path, p.body, ivanCookie)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("ivan %s %s: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
	}
	ownCard := do(h, http.MethodGet, "/api/shop/orders/"+own.ID, "", ivanCookie)
	if ownCard.Code != http.StatusOK || !strings.Contains(ownCard.Body.String(), own.Number) {
		t.Fatalf("own card: %d %s", ownCard.Code, ownCard.Body.String())
	}
	msg := do(h, http.MethodPost, "/api/shop/orders/"+own.ID+"/messages", `{"body":"свой"}`, ivanCookie)
	if msg.Code != http.StatusOK {
		t.Fatalf("own message: %d %s", msg.Code, msg.Body.String())
	}

	for _, p := range []struct{ method, path string }{
		{http.MethodGet, "/api/shop/settings"},
		{http.MethodPut, "/api/shop/settings"},
		{http.MethodGet, "/api/shop/reviews"},
		{http.MethodPost, "/api/shop/reviews"},
		{http.MethodGet, "/api/shop/images"},
		{http.MethodGet, "/api/admin/workers"},
		{http.MethodPost, "/api/admin/workers"},
		{http.MethodGet, "/api/admin/stats"},
		{http.MethodPost, "/api/shop/orders/" + own.ID + "/assign"},
	} {
		rec := do(h, p.method, p.path, `{}`, ivanCookie)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("ivan %s %s: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
	}

	all := do(h, http.MethodGet, "/api/shop/orders?q="+url.QueryEscape("Клиент"), "", admin)
	if all.Code != http.StatusOK || !strings.Contains(all.Body.String(), own.Number) || !strings.Contains(all.Body.String(), foreign.Number) {
		t.Fatalf("admin list: %d %s", all.Code, all.Body.String())
	}
	filtered := do(h, http.MethodGet, "/api/shop/orders?assignee="+olga, "", admin)
	if filtered.Code != http.StatusOK || strings.Contains(filtered.Body.String(), own.Number) || !strings.Contains(filtered.Body.String(), foreign.Number) {
		t.Fatalf("filter: %d %s", filtered.Code, filtered.Body.String())
	}
	moved := do(h, http.MethodPost, "/api/shop/orders/"+foreign.ID+"/assign", `{"userId":"`+ivan+`"}`, admin)
	if moved.Code != http.StatusOK || !strings.Contains(moved.Body.String(), `"assignedTo":"`+ivan+`"`) {
		t.Fatalf("assign: %d %s", moved.Code, moved.Body.String())
	}
	now := do(h, http.MethodGet, "/api/shop/orders/"+foreign.ID, "", ivanCookie)
	if now.Code != http.StatusOK {
		t.Fatalf("ivan after assign: %d %s", now.Code, now.Body.String())
	}
	hidden := do(h, http.MethodGet, "/api/shop/orders/"+foreign.ID, "", olgaCookie)
	if hidden.Code != http.StatusNotFound {
		t.Fatalf("olga after assign: %d %s", hidden.Code, hidden.Body.String())
	}

	renamed := do(h, http.MethodPost, "/api/admin/workers/"+olga, `{"login":"olga2","name":"Ольга Петрова","blocked":false}`, admin)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), "olga2") {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body.String())
	}
	if loginStaff(t, h, "olga", "worker-pass-2", http.StatusUnauthorized) != nil {
		t.Fatal("old login still works")
	}
	olgaCookie = loginStaff(t, h, "olga2", "worker-pass-2", http.StatusOK)

	reset := do(h, http.MethodPost, "/api/admin/workers/"+olga+"/password", `{"password":"worker-pass-3"}`, admin)
	if reset.Code != http.StatusNoContent {
		t.Fatalf("reset: %d %s", reset.Code, reset.Body.String())
	}
	if do(h, http.MethodGet, "/api/shop/orders", "", olgaCookie).Code != http.StatusUnauthorized {
		t.Fatal("reset left the session open")
	}
	olgaCookie = loginStaff(t, h, "olga2", "worker-pass-3", http.StatusOK)

	blocked := do(h, http.MethodPost, "/api/admin/workers/"+olga, `{"login":"olga2","name":"Ольга Петрова","blocked":true}`, admin)
	if blocked.Code != http.StatusOK {
		t.Fatalf("block: %d %s", blocked.Code, blocked.Body.String())
	}
	blockedLogin := do(h, http.MethodPost, "/api/admin/login", `{"login":"olga2","password":"worker-pass-3"}`, nil)
	if blockedLogin.Code != http.StatusForbidden || !strings.Contains(blockedLogin.Body.String(), "заблокирован") {
		t.Fatalf("blocked login: %d %s", blockedLogin.Code, blockedLogin.Body.String())
	}
	if do(h, http.MethodGet, "/api/shop/orders", "", olgaCookie).Code != http.StatusUnauthorized {
		t.Fatal("blocked session still opens orders")
	}

	byWorker := do(h, http.MethodPost, "/api/shop/orders", `{
		"clientName":"Сам","phone":"+7 900 555-10-03","model":"C","fault":"сам создал"
	}`, ivanCookie)
	if byWorker.Code != http.StatusOK || !strings.Contains(byWorker.Body.String(), `"assignedTo":"`+ivan+`"`) {
		t.Fatalf("worker create: %d %s", byWorker.Code, byWorker.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(byWorker.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatal(err, byWorker.Body.String())
	}
	removedOrder := do(h, http.MethodDelete, "/api/shop/orders/"+created.ID, "", ivanCookie)
	if removedOrder.Code != http.StatusNoContent {
		t.Fatalf("delete own: %d %s", removedOrder.Code, removedOrder.Body.String())
	}
	if do(h, http.MethodGet, "/api/shop/orders/"+created.ID, "", ivanCookie).Code != http.StatusNotFound {
		t.Fatal("deleted order still opens")
	}

	removed := do(h, http.MethodDelete, "/api/admin/workers/"+ivan, "", admin)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete worker: %d %s", removed.Code, removed.Body.String())
	}
	adminID := accountID(t, h, admin)
	left := do(h, http.MethodGet, "/api/shop/orders/"+own.ID, "", admin)
	if left.Code != http.StatusOK || !strings.Contains(left.Body.String(), `"assignedTo":"`+adminID+`"`) {
		t.Fatalf("orders after delete: %d %s", left.Code, left.Body.String())
	}
	if loginStaff(t, h, "ivan", "worker-pass-1", http.StatusUnauthorized) != nil {
		t.Fatal("deleted worker logged in")
	}
}

func TestOrdersMigrateToFirstAdmin(t *testing.T) {
	st, h := testServer(t)
	lockAuth(t, st)
	order, err := st.CreateOrder(context.Background(), store.CreateInput{
		ClientName: "До входа", Phone: "+7 900 555-20-01", Model: "Old", Fault: "был раньше",
	})
	if err != nil {
		t.Fatal(err)
	}
	if order.AssignedTo != "" {
		t.Fatalf("assigned before admin: %s", order.AssignedTo)
	}
	setup := do(h, http.MethodPost, "/api/admin/setup", `{"password":"correct-horse"}`, nil)
	if setup.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", setup.Code, setup.Body.String())
	}
	cookie := setup.Result().Cookies()[0]
	adminID := accountID(t, h, cookie)
	got := do(h, http.MethodGet, "/api/shop/orders/"+order.ID, "", cookie)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"assignedTo":"`+adminID+`"`) {
		t.Fatalf("migrated: %d %s", got.Code, got.Body.String())
	}
	fresh := do(h, http.MethodPost, "/api/shop/orders", `{
		"clientName":"После","phone":"+7 900 555-20-02","model":"New","fault":"новый"
	}`, cookie)
	if fresh.Code != http.StatusOK || !strings.Contains(fresh.Body.String(), `"assignedTo":"`+adminID+`"`) {
		t.Fatalf("default assignee: %d %s", fresh.Code, fresh.Body.String())
	}
}

type madeOrder struct {
	ID     string
	Number string
	Client string
}

func createWorker(t *testing.T, h http.Handler, admin *http.Cookie, login, name, password string) string {
	t.Helper()
	body := fmt.Sprintf(`{"login":%q,"name":%q,"password":%q}`, login, name, password)
	rec := do(h, http.MethodPost, "/api/admin/workers", body, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("create worker: %d %s", rec.Code, rec.Body.String())
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil || user.ID == "" {
		t.Fatal(err, rec.Body.String())
	}
	return user.ID
}

func createAssigned(t *testing.T, h http.Handler, admin *http.Cookie, worker, client, phone string) madeOrder {
	t.Helper()
	body := fmt.Sprintf(`{"clientName":%q,"phone":%q,"model":"X","fault":"тест","assignedTo":%q}`, client, phone, worker)
	rec := do(h, http.MethodPost, "/api/shop/orders", body, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("create order: %d %s", rec.Code, rec.Body.String())
	}
	var order struct {
		ID         string `json:"id"`
		Number     string `json:"number"`
		AssignedTo string `json:"assignedTo"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	if order.AssignedTo != worker {
		t.Fatalf("assigned %s, want %s", order.AssignedTo, worker)
	}
	return madeOrder{ID: order.ID, Number: order.Number, Client: client}
}

func loginStaff(t *testing.T, h http.Handler, login, password string, want int) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"login":%q,"password":%q}`, login, password)
	rec := do(h, http.MethodPost, "/api/admin/login", body, nil)
	if rec.Code != want {
		t.Fatalf("login %s: %d %s", login, rec.Code, rec.Body.String())
	}
	if want != http.StatusOK {
		if len(rec.Result().Cookies()) != 0 {
			t.Fatalf("unexpected cookie: %+v", rec.Result().Cookies())
		}
		return nil
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != adminCookie {
		t.Fatalf("cookie: %+v", cookies)
	}
	return cookies[0]
}

func accountID(t *testing.T, h http.Handler, cookie *http.Cookie) string {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/admin/status", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body.String())
	}
	var status struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.ID == "" {
		t.Fatal(err, rec.Body.String())
	}
	return status.ID
}

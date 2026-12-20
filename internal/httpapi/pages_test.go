package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPublicPagesAreSeeded(t *testing.T) {
	_, h := testServer(t)
	chrome := do(h, http.MethodGet, "/api/public/chrome", "", nil)
	if chrome.Code != http.StatusOK || !strings.Contains(chrome.Body.String(), "Главная") || !strings.Contains(chrome.Body.String(), "Прайс-листы") {
		t.Fatalf("chrome: %d %s", chrome.Code, chrome.Body.String())
	}
	home := do(h, http.MethodGet, "/api/public/pages/home", "", nil)
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `"slug":"home"`) || !strings.Contains(home.Body.String(), `"blocks"`) {
		t.Fatalf("home: %d %s", home.Code, home.Body.String())
	}
	about := do(h, http.MethodGet, "/api/public/pages/about", "", nil)
	prices := do(h, http.MethodGet, "/api/public/pages/prices", "", nil)
	if about.Code != http.StatusOK || prices.Code != http.StatusOK {
		t.Fatalf("about/prices: %d %d", about.Code, prices.Code)
	}
}

func TestPageCRUDAndPublish(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)

	anon := do(h, http.MethodGet, "/api/admin/pages", "", nil)
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon pages: %d", anon.Code)
	}

	bad := do(h, http.MethodPut, "/api/admin/pages/sandbox", `{"title":"Песочница","blocks":[{"id":"not-a-uuid","type":"text","data":{"body":"x"}}]}`, admin)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad blocks: %d %s", bad.Code, bad.Body.String())
	}

	draft := `{
		"title":"Песочница",
		"blocks":[{"id":"11111111-1111-1111-1111-111111111111","type":"text","data":{"title":"Черновик","body":"Ещё не на сайте"}}]
	}`
	saved := do(h, http.MethodPut, "/api/admin/pages/sandbox", draft, admin)
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), "Черновик") {
		t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
	}
	publicBefore := do(h, http.MethodGet, "/api/public/pages/sandbox", "", nil)
	if publicBefore.Code != http.StatusNotFound || strings.Contains(publicBefore.Body.String(), "Черновик") {
		t.Fatalf("draft leaked to the public page: %d %s", publicBefore.Code, publicBefore.Body.String())
	}
	listedBefore := do(h, http.MethodGet, "/api/public/pages", "", nil)
	if listedBefore.Code != http.StatusOK || strings.Contains(listedBefore.Body.String(), `"slug":"sandbox"`) {
		t.Fatalf("draft listed publicly: %d %s", listedBefore.Code, listedBefore.Body.String())
	}

	published := do(h, http.MethodPost, "/api/admin/pages/sandbox/publish", `{}`, admin)
	if published.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", published.Code, published.Body.String())
	}
	publicAfter := do(h, http.MethodGet, "/api/public/pages/sandbox", "", nil)
	if publicAfter.Code != http.StatusOK || !strings.Contains(publicAfter.Body.String(), "Черновик") {
		t.Fatalf("public after publish: %d %s", publicAfter.Code, publicAfter.Body.String())
	}
	if do(h, http.MethodDelete, "/api/admin/pages/sandbox", "", admin).Code != http.StatusNoContent {
		t.Fatal("sandbox page was not removed")
	}

	created := do(h, http.MethodPut, "/api/admin/pages/warranty", `{
		"title":"Гарантия",
		"blocks":[{"id":"22222222-2222-2222-2222-222222222222","type":"text","data":{"body":"Гарантия мастерской"}}]
	}`, admin)
	if created.Code != http.StatusOK {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	listed := do(h, http.MethodGet, "/api/admin/pages", "", admin)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"slug":"warranty"`) {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	removed := do(h, http.MethodDelete, "/api/admin/pages/warranty", "", admin)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", removed.Code, removed.Body.String())
	}
	keepHome := do(h, http.MethodDelete, "/api/admin/pages/home", "", admin)
	if keepHome.Code != http.StatusBadRequest {
		t.Fatalf("delete home: %d %s", keepHome.Code, keepHome.Body.String())
	}

	chrome := do(h, http.MethodPut, "/api/admin/chrome", `{
		"nav":[{"label":"Главная","href":"/"},{"label":"О нас","href":"/about"},{"label":"Прайс-листы","href":"/prices"}],
		"phone":"+7 900 111-22-33",
		"hours":"Ежедневно 9–21",
		"footer":{"note":"Новая подпись","columns":[{"title":"Помощь","links":[{"label":"Статус","href":"/status"}]}]}
	}`, admin)
	if chrome.Code != http.StatusOK {
		t.Fatalf("chrome save: %d %s", chrome.Code, chrome.Body.String())
	}
	pubChrome := do(h, http.MethodPost, "/api/admin/chrome/publish", `{}`, admin)
	if pubChrome.Code != http.StatusOK {
		t.Fatalf("chrome publish: %d %s", pubChrome.Code, pubChrome.Body.String())
	}
	live := do(h, http.MethodGet, "/api/public/chrome", "", nil)
	if !strings.Contains(live.Body.String(), "Ежедневно 9–21") {
		t.Fatalf("chrome public: %s", live.Body.String())
	}
	restore := `{
		"nav":[{"label":"Главная","href":"/"},{"label":"О нас","href":"/about"},{"label":"Прайс-листы","href":"/prices"}],
		"phone":"+7 900 000-00-00",
		"hours":"Пн–Сб 10:00–19:00",
		"footer":{"note":"Сервисный центр. Статус ремонта можно проверить по номеру заказа.","columns":[{"title":"Покупателям","links":[{"label":"Проверить заказ","href":"/status"}]}]}
	}`
	if do(h, http.MethodPut, "/api/admin/chrome", restore, admin).Code != http.StatusOK {
		t.Fatal("restore chrome draft")
	}
	if do(h, http.MethodPost, "/api/admin/chrome/publish", `{}`, admin).Code != http.StatusOK {
		t.Fatal("restore chrome publish")
	}
}

func TestWorkerCannotEditPages(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	_ = createWorker(t, h, admin, "petya", "Петя", "worker-pass-9")
	cookie := loginStaff(t, h, "petya", "worker-pass-9", http.StatusOK)
	for _, p := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/pages", ""},
		{http.MethodPut, "/api/admin/pages/home", `{"title":"X","blocks":[]}`},
		{http.MethodPost, "/api/admin/pages/home/publish", `{}`},
		{http.MethodGet, "/api/admin/chrome", ""},
		{http.MethodPut, "/api/admin/chrome", `{}`},
		{http.MethodPost, "/api/admin/uploads", ""},
	} {
		rec := do(h, p.method, p.path, p.body, cookie)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("worker %s %s: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
	}
}

func TestOrderLookupByNumber(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	order := createAssigned(t, h, admin, accountID(t, h, admin), "Анна", "+7 900 444-55-66")

	found := do(h, http.MethodPost, "/api/client/by-number", `{"number":"#`+order.Number+`"}`, nil)
	if found.Code != http.StatusOK || !strings.Contains(found.Body.String(), order.Number) {
		t.Fatalf("lookup: %d %s", found.Code, found.Body.String())
	}
	var got struct {
		Status string `json:"status"`
		Total  int    `json:"total"`
		Phone  string `json:"phone"`
	}
	if err := json.Unmarshal(found.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status == "" {
		t.Fatal("status missing")
	}
	if got.Phone != "" {
		t.Fatal("public lookup returned a phone")
	}

	missing := do(h, http.MethodPost, "/api/client/by-number", `{"number":"000000"}`, nil)
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "Заказ не найден") {
		t.Fatalf("missing: %d %s", missing.Code, missing.Body.String())
	}
}

func TestSupportChatAccess(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan-chat", "Иван", "worker-pass-1")
	olga := createWorker(t, h, admin, "olga-chat", "Ольга", "worker-pass-2")
	ivanOrder := createAssigned(t, h, admin, ivan, "КлиентИвана", "+7 900 555-30-01")
	olgaOrder := createAssigned(t, h, admin, olga, "КлиентОльги", "+7 900 555-30-02")

	ivanCookie := loginStaff(t, h, "ivan-chat", "worker-pass-1", http.StatusOK)
	olgaCookie := loginStaff(t, h, "olga-chat", "worker-pass-2", http.StatusOK)

	lookup := do(h, http.MethodPost, "/api/client/by-number", `{"number":"`+ivanOrder.Number+`"}`, nil)
	if lookup.Code != http.StatusOK {
		t.Fatal(lookup.Body.String())
	}
	clientCookie := lookup.Result().Cookies()[0]

	started := do(h, http.MethodPost, "/api/client/support", `{"name":"Клиент","orderId":"`+ivanOrder.ID+`"}`, clientCookie)
	if started.Code != http.StatusOK {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	var chat struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &chat); err != nil || chat.ID == "" {
		t.Fatal(err, started.Body.String())
	}
	supportCookie := started.Result().Cookies()
	var guest *http.Cookie
	for _, c := range supportCookie {
		if c.Name == "darts_support" {
			guest = c
		}
	}
	if guest == nil {
		t.Fatal("no support cookie")
	}
	posted := do(h, http.MethodPost, "/api/client/support/messages", `{"body":"Когда будет готово?"}`, guest)
	if posted.Code != http.StatusOK {
		t.Fatalf("client post: %d %s", posted.Code, posted.Body.String())
	}

	ivanList := do(h, http.MethodGet, "/api/shop/support", "", ivanCookie)
	if ivanList.Code != http.StatusOK || !strings.Contains(ivanList.Body.String(), chat.ID) {
		t.Fatalf("ivan list: %d %s", ivanList.Code, ivanList.Body.String())
	}
	olgaRead := do(h, http.MethodGet, "/api/shop/support/"+chat.ID+"/messages", "", olgaCookie)
	if olgaRead.Code != http.StatusNotFound {
		t.Fatalf("olga read foreign chat: %d %s", olgaRead.Code, olgaRead.Body.String())
	}
	olgaWrite := do(h, http.MethodPost, "/api/shop/support/"+chat.ID+"/messages", `{"body":"чужой"}`, olgaCookie)
	if olgaWrite.Code != http.StatusNotFound {
		t.Fatalf("olga write foreign chat: %d %s", olgaWrite.Code, olgaWrite.Body.String())
	}
	ivanRead := do(h, http.MethodGet, "/api/shop/support/"+chat.ID+"/messages", "", ivanCookie)
	if ivanRead.Code != http.StatusOK || !strings.Contains(ivanRead.Body.String(), "Когда будет готово?") {
		t.Fatalf("ivan read: %d %s", ivanRead.Code, ivanRead.Body.String())
	}
	adminRead := do(h, http.MethodGet, "/api/shop/support/"+chat.ID+"/messages", "", admin)
	if adminRead.Code != http.StatusOK {
		t.Fatalf("admin read: %d %s", adminRead.Code, adminRead.Body.String())
	}

	guestChat := do(h, http.MethodPost, "/api/client/support", `{"name":"Гость"}`, nil)
	if guestChat.Code != http.StatusOK {
		t.Fatalf("guest chat: %d %s", guestChat.Code, guestChat.Body.String())
	}
	var open struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(guestChat.Body.Bytes(), &open)
	if do(h, http.MethodGet, "/api/shop/support/"+open.ID, "", ivanCookie).Code != http.StatusNotFound {
		t.Fatal("worker saw unassigned guest chat")
	}
	if do(h, http.MethodGet, "/api/shop/support/"+open.ID, "", admin).Code != http.StatusOK {
		t.Fatal("admin missed guest chat")
	}
	assigned := do(h, http.MethodPost, "/api/shop/support/"+open.ID+"/assign", `{"userId":"`+olga+`"}`, admin)
	if assigned.Code != http.StatusOK {
		t.Fatalf("assign: %d %s", assigned.Code, assigned.Body.String())
	}
	if do(h, http.MethodGet, "/api/shop/support/"+open.ID, "", olgaCookie).Code != http.StatusOK {
		t.Fatal("assigned worker cannot open chat")
	}
	if do(h, http.MethodGet, "/api/shop/support/"+open.ID, "", ivanCookie).Code != http.StatusNotFound {
		t.Fatal("other worker opened assigned chat")
	}

	foreignStart := do(h, http.MethodPost, "/api/client/support", `{"name":"Чужой","orderId":"`+olgaOrder.ID+`"}`, clientCookie)
	if foreignStart.Code != http.StatusNotFound {
		t.Fatalf("attach foreign order: %d %s", foreignStart.Code, foreignStart.Body.String())
	}
}

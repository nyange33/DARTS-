package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func TestPublicReviewsHideOrderAccess(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan-pub", "Иван", "worker-pass-1")
	order := createAssigned(t, h, admin, ivan, "КлиентОтзыва", "+7 900 555-80-01")

	created := do(h, http.MethodPost, "/api/shop/reviews", `{"name":"Анна","body":"Хорошо сделали","stars":5,"orderId":"`+order.ID+`"}`, admin)
	if created.Code != http.StatusOK {
		t.Fatalf("create review: %d %s", created.Code, created.Body.String())
	}
	var rev struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &rev); err != nil || rev.ID == "" {
		t.Fatal(err, created.Body.String())
	}
	if do(h, http.MethodPost, "/api/shop/reviews/"+rev.ID+"/publish", `{"published":true}`, admin).Code != http.StatusNoContent {
		t.Fatal("publish")
	}

	pub := do(h, http.MethodGet, "/api/public/reviews", "", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("public reviews: %d %s", pub.Code, pub.Body.String())
	}
	body := pub.Body.String()
	for _, leak := range []string{order.Number, order.ID, ivan, "ivan-pub", `"orderNumber"`, `"orderId"`, `"assignedTo"`} {
		if strings.Contains(body, leak) {
			t.Fatalf("public reviews leaked %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, "Хорошо сделали") || !strings.Contains(body, `"masterName":"Иван"`) {
		t.Fatalf("public review shape: %s", body)
	}

	shop := do(h, http.MethodGet, "/api/shop/reviews", "", admin)
	if shop.Code != http.StatusOK || !strings.Contains(shop.Body.String(), order.Number) {
		t.Fatalf("admin reviews should keep the order: %d %s", shop.Code, shop.Body.String())
	}
}

func TestPublicMastersHideLogin(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "secret-login", "Иван", "worker-pass-1")
	if err := st.ClearWorkerName(context.Background(), ivan); err != nil {
		t.Fatal(err)
	}
	order := createAssigned(t, h, admin, ivan, "КлиентМастера", "+7 900 555-80-02")
	created := do(h, http.MethodPost, "/api/shop/reviews", `{"name":"Анна","body":"Отлично","stars":5,"orderId":"`+order.ID+`"}`, admin)
	if created.Code != http.StatusOK {
		t.Fatalf("review: %d %s", created.Code, created.Body.String())
	}
	var rev struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(created.Body.Bytes(), &rev)
	if do(h, http.MethodPost, "/api/shop/reviews/"+rev.ID+"/publish", `{"published":true}`, admin).Code != http.StatusNoContent {
		t.Fatal("publish")
	}
	pub := do(h, http.MethodGet, "/api/public/masters", "", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("masters: %d %s", pub.Code, pub.Body.String())
	}
	if strings.Contains(pub.Body.String(), "secret-login") {
		t.Fatalf("login leaked: %s", pub.Body.String())
	}
	if !strings.Contains(pub.Body.String(), `"name":"Мастер"`) {
		t.Fatalf("fallback name: %s", pub.Body.String())
	}
}

func TestReassignedSupportChatHidesFromOrderMaster(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	ivan := createWorker(t, h, admin, "ivan-re", "Иван", "worker-pass-1")
	olga := createWorker(t, h, admin, "olga-re", "Ольга", "worker-pass-2")
	order := createAssigned(t, h, admin, ivan, "КлиентЧата", "+7 900 555-80-03")
	ivanCookie := loginStaff(t, h, "ivan-re", "worker-pass-1", http.StatusOK)
	olgaCookie := loginStaff(t, h, "olga-re", "worker-pass-2", http.StatusOK)

	lookup := do(h, http.MethodPost, "/api/client/by-number", `{"number":"`+order.Number+`"}`, nil)
	if lookup.Code != http.StatusOK {
		t.Fatal(lookup.Body.String())
	}
	started := do(h, http.MethodPost, "/api/client/support", `{"name":"Клиент","orderId":"`+order.ID+`"}`, lookup.Result().Cookies()[0])
	if started.Code != http.StatusOK {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	var chat struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &chat); err != nil || chat.ID == "" {
		t.Fatal(err)
	}
	moved := do(h, http.MethodPost, "/api/shop/support/"+chat.ID+"/assign", `{"userId":"`+olga+`"}`, admin)
	if moved.Code != http.StatusOK {
		t.Fatalf("assign: %d %s", moved.Code, moved.Body.String())
	}
	ivanList := do(h, http.MethodGet, "/api/shop/support", "", ivanCookie)
	if ivanList.Code != http.StatusOK || strings.Contains(ivanList.Body.String(), chat.ID) {
		t.Fatalf("ivan still sees reassigned chat: %d %s", ivanList.Code, ivanList.Body.String())
	}
	if do(h, http.MethodGet, "/api/shop/support/"+chat.ID+"/messages", "", ivanCookie).Code != http.StatusNotFound {
		t.Fatal("ivan can still read reassigned chat")
	}
	if do(h, http.MethodGet, "/api/shop/support/"+chat.ID+"/messages", "", olgaCookie).Code != http.StatusOK {
		t.Fatal("olga cannot read assigned chat")
	}
}

func TestUndoUsesDatabaseClock(t *testing.T) {
	st, h := testServer(t)
	admin := asAdmin(t, st, h)
	order := createAssigned(t, h, admin, accountID(t, h, admin), "КлиентОтката", "+7 900 555-80-04")
	moved := do(h, http.MethodPost, "/api/shop/orders/"+order.ID+"/status", `{"status":"Диагностика"}`, admin)
	if moved.Code != http.StatusOK {
		t.Fatalf("status: %d %s", moved.Code, moved.Body.String())
	}
	if err := st.ShiftStatusChanged(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}
	undone := do(h, http.MethodPost, "/api/shop/orders/"+order.ID+"/undo-status", `{}`, admin)
	if undone.Code != http.StatusOK || !strings.Contains(undone.Body.String(), `"status":"Принят"`) {
		t.Fatalf("undo after db clock skew: %d %s", undone.Code, undone.Body.String())
	}
}

func TestPhotoLimitDoesNotLeaveFile(t *testing.T) {
	st, err := store.OpenTest(context.Background())
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	dir := t.TempDir()
	up := filepath.Join(dir, "uploads")
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}
	resetAttempts()
	h := (&Server{Store: st, DataDir: dir, AllowAdminSetup: true}).Handler()
	admin := asAdmin(t, st, h)
	order, err := st.CreateOrder(context.Background(), store.CreateInput{
		ClientName: "Фото", Phone: "+7 900 555-80-05", Model: "Cam", Fault: "тест",
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := st.AddPhoto(context.Background(), order.ID, "kept.jpg"); err != nil {
			t.Fatal(err)
		}
	}
	before := countFiles(t, up)
	jpg := append([]byte{0xFF, 0xD8, 0xFF}, []byte("jpeg-ninth")...)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "ninth.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(jpg); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/shop/orders/"+order.ID+"/photo", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(admin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ninth photo: %d %s", rec.Code, rec.Body.String())
	}
	if countFiles(t, up) != before {
		t.Fatal("rejected upload stayed on disk")
	}
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatal(err)
	}
	return len(entries)
}

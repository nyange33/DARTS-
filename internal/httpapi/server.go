package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/color"
	"github.com/nyange33/darts/internal/files"
	"github.com/nyange33/darts/internal/phone"
	"github.com/nyange33/darts/internal/store"
)

type Server struct {
	Store           *Store
	ShopKey         string
	DataDir         string
	TrustedProxies  []*net.IPNet
	AllowAdminSetup bool
	Production      bool
	keyMu           sync.Mutex
	macSecret       []byte
	dbMu            sync.RWMutex
}

func (s *Server) db() *Store {
	s.dbMu.RLock()
	defer s.dbMu.RUnlock()
	return s.Store
}

// AttachStore подменяет базу после повторного подключения без перезапуска.
func (s *Server) AttachStore(st *Store) {
	s.dbMu.Lock()
	s.Store = st
	s.dbMu.Unlock()
	s.keyMu.Lock()
	s.macSecret = nil
	s.keyMu.Unlock()
}

type Store = store.Store

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/public/settings", s.publicSettings)
	mux.HandleFunc("GET /api/public/reviews", s.publicReviews)
	mux.HandleFunc("GET /api/public/masters", s.publicMasters)
	mux.HandleFunc("GET /api/public/images", s.publicImages)
	mux.HandleFunc("GET /api/public/chrome", s.publicChrome)
	mux.HandleFunc("GET /api/public/pages", s.publicPages)
	mux.HandleFunc("GET /api/public/pages/{slug}", s.publicPage)
	mux.HandleFunc("POST /api/client/by-phone", s.byPhone)
	mux.HandleFunc("POST /api/client/by-number", s.byNumber)
	mux.HandleFunc("POST /api/client/logout", s.logout)
	mux.HandleFunc("GET /api/client/orders", s.clientOrders)
	mux.HandleFunc("GET /api/client/orders/{id}", s.clientGet)
	mux.HandleFunc("POST /api/client/orders/{id}/confirm", s.confirm)
	mux.HandleFunc("POST /api/client/orders/{id}/reject", s.reject)
	mux.HandleFunc("GET /api/client/orders/{id}/messages", s.clientMessages)
	mux.HandleFunc("POST /api/client/orders/{id}/messages", s.clientPostMessage)
	mux.HandleFunc("POST /api/client/support", s.startSupport)
	mux.HandleFunc("GET /api/client/support", s.clientSupport)
	mux.HandleFunc("GET /api/client/support/messages", s.clientSupportMessages)
	mux.HandleFunc("POST /api/client/support/messages", s.clientSupportPost)

	mux.HandleFunc("GET /api/shop/orders", s.staff(s.list))
	mux.HandleFunc("GET /api/shop/chats", s.staff(s.listChats))
	mux.HandleFunc("POST /api/shop/orders", s.staff(s.create))
	mux.HandleFunc("GET /api/shop/orders/{id}", s.staff(s.get))
	mux.HandleFunc("DELETE /api/shop/orders/{id}", s.staff(s.deleteOrder))
	mux.HandleFunc("POST /api/shop/orders/{id}/status", s.staff(s.setStatus))
	mux.HandleFunc("POST /api/shop/orders/{id}/undo-status", s.staff(s.undoStatus))
	mux.HandleFunc("POST /api/shop/orders/{id}/price", s.staff(s.setPrice))
	mux.HandleFunc("POST /api/shop/orders/{id}/confirm", s.staff(s.confirm))
	mux.HandleFunc("POST /api/shop/orders/{id}/assign", s.admin(s.assignOrder))
	mux.HandleFunc("GET /api/shop/orders/{id}/messages", s.staff(s.staffMessages))
	mux.HandleFunc("POST /api/shop/orders/{id}/messages", s.staff(s.staffPostMessage))
	mux.HandleFunc("GET /api/shop/support", s.staff(s.staffSupportList))
	mux.HandleFunc("GET /api/shop/support/{id}", s.staff(s.staffSupportGet))
	mux.HandleFunc("GET /api/shop/support/{id}/messages", s.staff(s.staffSupportMessages))
	mux.HandleFunc("POST /api/shop/support/{id}/messages", s.staff(s.staffSupportPost))
	mux.HandleFunc("POST /api/shop/support/{id}/assign", s.admin(s.adminAssignSupport))
	mux.HandleFunc("POST /api/shop/orders/{id}/photo", s.staff(s.uploadPhoto))
	mux.HandleFunc("DELETE /api/shop/orders/{id}/photos/{photoId}", s.staff(s.deletePhoto))
	mux.HandleFunc("POST /api/shop/orders/{id}/read", s.staff(s.markRead))
	mux.HandleFunc("GET /api/admin/status", s.adminStatus)
	mux.HandleFunc("POST /api/admin/setup", s.adminSetup)
	mux.HandleFunc("POST /api/admin/login", s.adminLogin)
	mux.HandleFunc("POST /api/admin/logout", s.adminLogout)
	mux.HandleFunc("GET /api/admin/workers", s.admin(s.listWorkers))
	mux.HandleFunc("POST /api/admin/workers", s.admin(s.createWorker))
	mux.HandleFunc("POST /api/admin/workers/{id}", s.admin(s.updateWorker))
	mux.HandleFunc("POST /api/admin/workers/{id}/password", s.admin(s.resetWorkerPassword))
	mux.HandleFunc("DELETE /api/admin/workers/{id}", s.admin(s.deleteWorker))
	mux.HandleFunc("GET /api/shop/settings", s.admin(s.getSettings))
	mux.HandleFunc("PUT /api/shop/settings", s.admin(s.putSettings))
	mux.HandleFunc("POST /api/shop/logo", s.admin(s.uploadLogo))
	mux.HandleFunc("POST /api/shop/logo/reset", s.admin(s.resetLogo))
	mux.HandleFunc("GET /api/shop/reviews", s.admin(s.shopReviews))
	mux.HandleFunc("POST /api/shop/reviews", s.admin(s.createReview))
	mux.HandleFunc("POST /api/shop/reviews/{id}/publish", s.admin(s.publishReview))
	mux.HandleFunc("POST /api/shop/reviews/{id}/order", s.admin(s.linkReview))
	mux.HandleFunc("GET /api/admin/stats", s.admin(s.adminStats))
	mux.HandleFunc("GET /api/shop/images", s.admin(s.shopImages))
	mux.HandleFunc("POST /api/shop/images", s.admin(s.uploadSiteImage))
	mux.HandleFunc("DELETE /api/shop/images/{id}", s.admin(s.deleteImage))
	mux.HandleFunc("GET /api/admin/pages", s.admin(s.adminPages))
	mux.HandleFunc("GET /api/admin/pages/{slug}", s.admin(s.adminPage))
	mux.HandleFunc("PUT /api/admin/pages/{slug}", s.admin(s.adminSavePage))
	mux.HandleFunc("POST /api/admin/pages/{slug}/publish", s.admin(s.adminPublishPage))
	mux.HandleFunc("DELETE /api/admin/pages/{slug}", s.admin(s.adminDeletePage))
	mux.HandleFunc("GET /api/admin/chrome", s.admin(s.adminChrome))
	mux.HandleFunc("PUT /api/admin/chrome", s.admin(s.adminSaveChrome))
	mux.HandleFunc("POST /api/admin/chrome/publish", s.admin(s.adminPublishChrome))
	mux.HandleFunc("POST /api/admin/uploads", s.admin(s.adminUpload))
	mux.HandleFunc("POST /api/admin/pages/validate", s.admin(s.adminValidateBlocks))

	mux.HandleFunc("GET /uploads", s.serveUpload)
	mux.HandleFunc("GET /uploads/", s.serveUpload)
	return guardWrites(s.recoverPanics(s.requireDB(mux)))
}

func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic %s: %v", r.URL.Path, rec)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "внутренняя ошибка сервера"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	st := s.db()
	if st == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "down", "db": "down"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := st.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "down", "db": "down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "ok"})
}

func (s *Server) requireDB(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		if s.db() == nil && strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "база данных не подключена"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func guardWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if site != "" && site != "same-origin" && site != "none" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "запрос с другого сайта отклонён"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) publicSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.db().Settings(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) publicReviews(w http.ResponseWriter, r *http.Request) {
	list, err := s.db().PublicReviews(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) publicMasters(w http.ResponseWriter, r *http.Request) {
	list, err := s.db().PublicMasters(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) publicImages(w http.ResponseWriter, r *http.Request) {
	list, err := s.db().Images(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) byPhone(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r, "phone") {
		return
	}
	var body struct {
		Phone string `json:"phone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	digits, err := phone.Normalize(body.Phone)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"orders": []store.Order{}, "error": "Заказов с этим телефоном нет"})
		return
	}
	list, err := s.db().OrdersByPhone(r.Context(), digits)
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(list) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"orders": []store.Order{}, "error": "Заказов с этим телефоном нет"})
		return
	}
	if err := s.setClientSession(w, r, digits, ""); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": list})
}

func (s *Server) byNumber(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r, "number") {
		return
	}
	var body struct {
		Number string `json:"number"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	o, err := s.db().OrderByNumber(r.Context(), body.Number, false)
	if errors.Is(err, store.ErrNotFound) || errors.As(err, &store.InputError{}) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Заказ не найден"})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.setClientSession(w, r, "", o.ID); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.clearClientSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clientOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.readSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "войдите по телефону или номеру заказа"})
		return
	}
	if sess.Phone != "" {
		list, err := s.db().OrdersByPhone(r.Context(), sess.Phone)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"orders": list})
		return
	}
	o, err := s.db().OrderByID(r.Context(), sess.OrderID, false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": []store.Order{o}})
}

func (s *Server) clientGet(w http.ResponseWriter, r *http.Request) {
	if !s.allowClient(w, r) {
		return
	}
	o, err := s.db().OrderByID(r.Context(), r.PathValue("id"), false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	if staffRequest(r) {
		if !s.allowOrder(w, r) {
			return
		}
	} else if !s.allowClient(w, r) {
		return
	}
	o, err := s.db().ConfirmPrice(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if !staffRequest(r) {
		o.Phone = ""
		o.SerialNumber = ""
		o.Kit = ""
		o.Fault = ""
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) reject(w http.ResponseWriter, r *http.Request) {
	if !s.allowClient(w, r) {
		return
	}
	o, err := s.db().Reject(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	o.Phone = ""
	o.SerialNumber = ""
	o.Kit = ""
	o.Fault = ""
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) clientMessages(w http.ResponseWriter, r *http.Request) {
	if !s.allowClient(w, r) {
		return
	}
	s.messages(w, r, false)
}

func (s *Server) staffMessages(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	s.messages(w, r, true)
}

func (s *Server) messages(w http.ResponseWriter, r *http.Request, staff bool) {
	if _, err := s.db().OrderByID(r.Context(), r.PathValue("id"), staff); err != nil {
		writeErr(w, err)
		return
	}
	list, err := s.db().Messages(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) clientPostMessage(w http.ResponseWriter, r *http.Request) {
	if !s.allowClient(w, r) {
		return
	}
	s.postMessage(w, r, "client")
}

func (s *Server) staffPostMessage(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	s.postMessage(w, r, "worker")
}

func (s *Server) postMessage(w http.ResponseWriter, r *http.Request, author string) {
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	m, err := s.db().AddMessage(r.Context(), r.PathValue("id"), author, body.Body)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	account := accountFrom(r)
	assignee := strings.TrimSpace(q.Get("assignee"))
	if account.Role != auth.RoleAdmin {
		assignee = account.ID
	}
	res, err := s.db().ListSorted(r.Context(), q.Get("q"), q.Get("status"), assignee, q.Get("sort"), q.Get("dir"), limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) listChats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	account := accountFrom(r)
	assignee := strings.TrimSpace(q.Get("assignee"))
	if account.Role != auth.RoleAdmin {
		assignee = account.ID
	}
	res, err := s.db().ListChats(r.Context(), q.Get("q"), assignee, limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) markRead(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	if err := s.db().MarkChatRead(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var body store.CreateInput
	if !readJSON(w, r, &body) {
		return
	}
	account := accountFrom(r)
	if account.Role != auth.RoleAdmin {
		body.AssignedTo = account.ID
	}
	o, err := s.db().CreateOrder(r.Context(), body)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	o, err := s.db().OrderByID(r.Context(), r.PathValue("id"), true)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	o, err := s.db().SetStatus(r.Context(), r.PathValue("id"), body.Status)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) undoStatus(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	o, err := s.db().UndoStatus(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) setPrice(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	var body struct {
		DiagnosisAmount int `json:"diagnosisAmount"`
		RepairAmount    int `json:"repairAmount"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	o, err := s.db().SetPrice(r.Context(), r.PathValue("id"), body.DiagnosisAmount, body.RepairAmount)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.publicSettings(w, r)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Color   string `json:"color"`
		Address string `json:"address"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	parsed, err := color.Parse(body.Color)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	st, err := s.db().SaveSettings(r.Context(), body.Name, parsed, body.Address)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) uploadLogo(w http.ResponseWriter, r *http.Request) {
	name, err := s.saveUpload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.db().SetLogo(r.Context(), name); err != nil {
		writeErr(w, err)
		return
	}
	s.publicSettings(w, r)
}

func (s *Server) resetLogo(w http.ResponseWriter, r *http.Request) {
	if err := s.db().SetLogo(r.Context(), ""); err != nil {
		writeErr(w, err)
		return
	}
	s.publicSettings(w, r)
}

func (s *Server) uploadPhoto(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	name, err := s.saveUpload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, err := s.db().AddPhoto(r.Context(), r.PathValue("id"), name); err != nil {
		if base := filepath.Base(name); base != "" && base != "." && base != string(filepath.Separator) {
			_ = os.Remove(filepath.Join(s.DataDir, "uploads", base))
		}
		writeErr(w, err)
		return
	}
	s.get(w, r)
}

func (s *Server) deletePhoto(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	path, err := s.db().DeletePhoto(r.Context(), r.PathValue("id"), r.PathValue("photoId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if name := filepath.Base(path); name != "" && name != "." && name != string(filepath.Separator) {
		_ = os.Remove(filepath.Join(s.DataDir, "uploads", name))
	}
	s.get(w, r)
}

func (s *Server) uploadSiteImage(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "cover" && kind != "gallery" {
		kind = "gallery"
	}
	name, err := s.saveUpload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.db().AddImage(r.Context(), kind, r.URL.Query().Get("label"), name); err != nil {
		writeErr(w, err)
		return
	}
	s.shopImages(w, r)
}

func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request) {
	path, err := s.db().DeleteImage(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if name := filepath.Base(path); name != "" && name != "." && name != string(filepath.Separator) {
		_ = os.Remove(filepath.Join(s.DataDir, "uploads", name))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) shopImages(w http.ResponseWriter, r *http.Request) {
	s.publicImages(w, r)
}

func (s *Server) shopReviews(w http.ResponseWriter, r *http.Request) {
	list, err := s.db().Reviews(r.Context(), false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Body    string `json:"body"`
		Stars   int    `json:"stars"`
		OrderID string `json:"orderId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.db().AddReview(r.Context(), body.Name, body.Body, body.Stars, body.OrderID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) linkReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrderID string `json:"orderId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.db().LinkReview(r.Context(), r.PathValue("id"), body.OrderID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	from, to, err := store.ParseStatsPeriod(r.URL.Query().Get("from"), r.URL.Query().Get("to"), time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	list, err := s.db().MasterStats(r.Context(), from, to)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from":    from,
		"to":      to,
		"masters": list,
	})
}

func (s *Server) publishReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Published bool `json:"published"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.db().PublishReview(r.Context(), r.PathValue("id"), body.Published); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) saveUpload(r *http.Request) (string, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, files.MaxInputBytes+1024)
	if err := r.ParseMultipartForm(files.MaxInputBytes); err != nil {
		return "", errors.New("нужна картинка png, jpg или webp до 20 МБ")
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return "", errors.New("файл не приложен")
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		return "", errors.New("нужна картинка png, jpg или webp до 20 МБ")
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	buf, err := io.ReadAll(file)
	if err != nil {
		return "", errors.New("нужна картинка png, jpg или webp до 20 МБ")
	}
	return files.Save(filepath.Join(s.DataDir, "uploads"), "upload"+ext, buf)
}

func (s *Server) allowOrder(w http.ResponseWriter, r *http.Request) bool {
	o, err := s.db().OrderByID(r.Context(), r.PathValue("id"), true)
	if err != nil {
		writeErr(w, err)
		return false
	}
	account := accountFrom(r)
	if account.Role != auth.RoleAdmin && o.AssignedTo != account.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
		return false
	}
	return true
}

func (s *Server) deleteOrder(w http.ResponseWriter, r *http.Request) {
	if !s.allowOrder(w, r) {
		return
	}
	paths, _ := s.db().PhotoPaths(r.Context(), r.PathValue("id"))
	if err := s.db().DeleteOrder(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	for _, path := range paths {
		if name := filepath.Base(path); name != "" && name != "." && name != string(filepath.Separator) {
			_ = os.Remove(filepath.Join(s.DataDir, "uploads", name))
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) assignOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"userId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	o, err := s.db().AssignOrder(r.Context(), r.PathValue("id"), body.UserID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func staffRequest(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/api/shop/")
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "некорректный запрос"})
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, err error) {
	var input store.InputError
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &input):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": input.Error()})
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
	case errors.As(err, &pgErr) && (pgErr.Code == "22P02" || pgErr.Code == "22003"):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "некорректный запрос"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ошибка сервера"})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

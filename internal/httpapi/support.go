package httpapi

import (
	"net/http"
	"strings"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/store"
)

const supportCookie = "darts_support"

func (s *Server) startSupport(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r, "chat") {
		return
	}
	var body struct {
		Name    string `json:"name"`
		OrderID string `json:"orderId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.OrderID != "" {
		if !s.clientOwnsOrder(r, body.OrderID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
			return
		}
	}
	chat, token, err := s.Store.CreateSupportChat(r.Context(), body.Name, body.OrderID)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.setSupportCookie(w, r, token)
	writeJSON(w, http.StatusOK, chat)
}

func (s *Server) clientSupport(w http.ResponseWriter, r *http.Request) {
	chat, ok := s.supportFromCookie(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, chat)
}

func (s *Server) clientSupportMessages(w http.ResponseWriter, r *http.Request) {
	chat, ok := s.supportFromCookie(w, r)
	if !ok {
		return
	}
	list, err := s.Store.SupportMessages(r.Context(), chat.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) clientSupportPost(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r, "chat") {
		return
	}
	chat, ok := s.supportFromCookie(w, r)
	if !ok {
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	msg, err := s.Store.AddSupportMessage(r.Context(), chat.ID, "client", chat.VisitorName, body.Body)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func (s *Server) staffSupportList(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r)
	list, err := s.Store.ListSupportChats(r.Context(), account.ID, account.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) staffSupportGet(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r)
	chat, err := s.Store.SupportVisible(r.Context(), r.PathValue("id"), account.ID, account.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chat)
}

func (s *Server) staffSupportMessages(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r)
	chat, err := s.Store.SupportVisible(r.Context(), r.PathValue("id"), account.ID, account.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	list, err := s.Store.SupportMessages(r.Context(), chat.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) staffSupportPost(w http.ResponseWriter, r *http.Request) {
	account := accountFrom(r)
	chat, err := s.Store.SupportVisible(r.Context(), r.PathValue("id"), account.ID, account.Role)
	if err != nil {
		writeErr(w, err)
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	author := "worker"
	if account.Role == auth.RoleAdmin {
		author = "admin"
	}
	msg, err := s.Store.AddSupportMessage(r.Context(), chat.ID, author, account.Name, body.Body)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func (s *Server) adminAssignSupport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"userId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	chat, err := s.Store.AssignSupportChat(r.Context(), r.PathValue("id"), body.UserID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chat)
}

func (s *Server) supportFromCookie(w http.ResponseWriter, r *http.Request) (store.SupportChat, bool) {
	cookie, err := r.Cookie(supportCookie)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "чат ещё не начат"})
		return store.SupportChat{}, false
	}
	chat, err := s.Store.SupportChatByToken(r.Context(), cookie.Value)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "чат ещё не начат"})
		return store.SupportChat{}, false
	}
	return chat, true
}

func (s *Server) setSupportCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     supportCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   cookieSecure(r),
		MaxAge:   30 * 24 * 3600,
	})
}

func (s *Server) clientOwnsOrder(r *http.Request, orderID string) bool {
	sess, ok := s.readSession(r)
	if !ok {
		return false
	}
	if sess.OrderID != "" {
		return sess.OrderID == orderID
	}
	if sess.Phone == "" {
		return false
	}
	list, err := s.Store.OrdersByPhone(r.Context(), sess.Phone)
	if err != nil {
		return false
	}
	for _, o := range list {
		if o.ID == orderID {
			return true
		}
	}
	return false
}

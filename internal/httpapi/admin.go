package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/store"
)

type accountCtxKey struct{}

func accountFrom(r *http.Request) store.Account {
	account, _ := r.Context().Value(accountCtxKey{}).(store.Account)
	return account
}

const adminCookie = "darts_admin"

func (s *Server) staff(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := s.adminAccount(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "войдите"})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), accountCtxKey{}, account)))
	}
}

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := s.adminAccount(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "войдите как администратор"})
			return
		}
		if account.Role != auth.RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "недостаточно прав"})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), accountCtxKey{}, account)))
	}
}

func (s *Server) adminStatus(w http.ResponseWriter, r *http.Request) {
	exists, err := s.Store.AdminExists(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	account, ok := s.adminAccount(r)
	body := map[string]any{
		"needsSetup": !exists,
		"loggedIn":   ok,
		"role":       "",
		"login":      "",
		"name":       "",
		"id":         "",
	}
	if ok {
		body["role"] = account.Role
		body["login"] = account.Login
		body["name"] = account.Name
		body["id"] = account.ID
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) adminSetup(w http.ResponseWriter, r *http.Request) {
	if !s.AllowAdminSetup {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "в рабочей среде пароль задают переменной DARTS_ADMIN_PASSWORD или командой darts admin reset-password"})
		return
	}
	if !s.allowAttempt(w, r, "admin") {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	created, err := s.Store.EnsureAdmin(r.Context(), body.Password)
	if err != nil {
		writePasswordErr(w, err)
		return
	}
	if !created {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "пароль администратора уже задан"})
		return
	}
	s.startAdminSession(w, r, body.Password)
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r, "admin") {
		return
	}
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.Production && auth.IsPlaceholder(body.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "этот пароль — известная заглушка"})
		return
	}
	if strings.TrimSpace(body.Login) == "" {
		s.startAdminSession(w, r, body.Password)
		return
	}
	account, err := s.Store.CheckLogin(r.Context(), body.Login, body.Password)
	if errors.Is(err, store.ErrBlocked) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "аккаунт заблокирован"})
		return
	}
	if errors.Is(err, store.ErrBadPassword) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "неверный логин или пароль"})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	s.issueSession(w, r, account)
}

func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(adminCookie); err == nil {
		_ = s.Store.DeleteSession(r.Context(), cookie.Value)
	}
	s.clearAdminCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) startAdminSession(w http.ResponseWriter, r *http.Request, password string) {
	if s.Production && auth.IsPlaceholder(password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "этот пароль — известная заглушка"})
		return
	}
	id, err := s.Store.CheckAdminPassword(r.Context(), password)
	if errors.Is(err, store.ErrBadPassword) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "неверный пароль"})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	s.issueSession(w, r, store.Account{ID: id, Role: auth.RoleAdmin, Login: "admin", Name: "Администратор"})
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, account store.Account) {
	token, err := s.Store.CreateSession(r.Context(), account.ID, auth.SessionTTL)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.setAdminCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]string{
		"role":  account.Role,
		"login": account.Login,
		"name":  account.Name,
		"id":    account.ID,
	})
}

func (s *Server) adminAccount(r *http.Request) (store.Account, bool) {
	cookie, err := r.Cookie(adminCookie)
	if err != nil || cookie.Value == "" {
		return store.Account{}, false
	}
	account, err := s.Store.AccountByToken(r.Context(), cookie.Value)
	if err != nil {
		return store.Account{}, false
	}
	return account, true
}

func (s *Server) setAdminCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   cookieSecure(r),
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
}

func (s *Server) clearAdminCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   cookieSecure(r),
		MaxAge:   -1,
	})
}

func writePasswordErr(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrPasswordShort) || errors.Is(err, auth.ErrPasswordLong) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeErr(w, err)
}

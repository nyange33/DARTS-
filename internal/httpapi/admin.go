package httpapi

import (
	"errors"
	"net/http"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/store"
)

const adminCookie = "darts_admin"

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := s.adminAccount(r)
		if !ok || account.Role != auth.RoleAdmin {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "войдите как администратор"})
			return
		}
		next(w, r)
	}
}

func (s *Server) adminStatus(w http.ResponseWriter, r *http.Request) {
	exists, err := s.Store.AdminExists(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	account, ok := s.adminAccount(r)
	writeJSON(w, http.StatusOK, map[string]bool{
		"needsSetup": !exists,
		"loggedIn":   ok && account.Role == auth.RoleAdmin,
	})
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
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	s.startAdminSession(w, r, body.Password)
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
	token, err := s.Store.CreateSession(r.Context(), id, auth.SessionTTL)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.setAdminCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]string{"role": auth.RoleAdmin})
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

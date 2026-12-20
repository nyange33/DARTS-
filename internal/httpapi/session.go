package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const clientCookie = "potok_client"

type clientSession struct {
	Phone   string `json:"p,omitempty"`
	OrderID string `json:"o,omitempty"`
	Exp     int64  `json:"e"`
}

func (s *Server) macKey(ctx context.Context) ([]byte, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	if len(s.macSecret) > 0 {
		return s.macSecret, nil
	}
	st := s.db()
	if st == nil {
		return nil, errors.New("база данных не подключена")
	}
	encoded, err := st.SessionSecret(ctx)
	if err != nil {
		return nil, err
	}
	if encoded == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		encoded = hex.EncodeToString(buf)
		if err := st.SaveSessionSecret(ctx, encoded); err != nil {
			return nil, err
		}
	}
	raw, err := hex.DecodeString(encoded)
	if err != nil || len(raw) < 32 {
		return nil, errors.New("секрет сессии повреждён")
	}
	s.macSecret = raw
	return raw, nil
}

func (s *Server) setClientSession(w http.ResponseWriter, r *http.Request, phone, orderID string) error {
	key, err := s.macKey(r.Context())
	if err != nil {
		return err
	}
	raw, err := json.Marshal(clientSession{
		Phone:   phone,
		OrderID: orderID,
		Exp:     time.Now().Add(7 * 24 * time.Hour).Unix(),
	})
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	token := base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	cookie := &http.Cookie{
		Name:     clientCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	}
	cookie.Secure = cookieSecure(r)
	http.SetCookie(w, cookie)
	return nil
}

func cookieSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) clearClientSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     clientCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) readSession(r *http.Request) (clientSession, bool) {
	cookie, err := r.Cookie(clientCookie)
	if err != nil || cookie.Value == "" {
		return clientSession{}, false
	}
	key, err := s.macKey(r.Context())
	if err != nil {
		return clientSession{}, false
	}
	payload, sig, ok := splitToken(cookie.Value)
	if !ok {
		return clientSession{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return clientSession{}, false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return clientSession{}, false
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return clientSession{}, false
	}
	var sess clientSession
	if err := json.Unmarshal(raw, &sess); err != nil {
		return clientSession{}, false
	}
	if sess.Exp < time.Now().Unix() || (sess.Phone == "" && sess.OrderID == "") {
		return clientSession{}, false
	}
	return sess, true
}

func splitToken(token string) (string, string, bool) {
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			if i == 0 || i == len(token)-1 {
				return "", "", false
			}
			return token[:i], token[i+1:], true
		}
	}
	return "", "", false
}

func (s *Server) allowClient(w http.ResponseWriter, r *http.Request) bool {
	sess, ok := s.readSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "войдите по телефону или номеру заказа"})
		return false
	}
	id := r.PathValue("id")
	if _, err := s.db().OrderByID(r.Context(), id, false); err != nil {
		writeErr(w, err)
		return false
	}
	if sess.OrderID != "" {
		if sess.OrderID != id {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
			return false
		}
		return true
	}
	digits, err := s.db().PhoneDigits(r.Context(), id)
	if err != nil || digits != sess.Phone {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
		return false
	}
	return true
}

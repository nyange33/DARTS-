package httpapi

import (
	"net/http"

	"github.com/nyange33/darts/internal/auth"
)

func (s *Server) listWorkers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListWorkers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createWorker(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Login    string `json:"login"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.Production && auth.IsPlaceholder(body.Password) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "этот пароль — известная заглушка"})
		return
	}
	user, err := s.Store.CreateWorker(r.Context(), body.Login, body.Name, body.Password)
	if err != nil {
		writePasswordErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) updateWorker(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Login   string `json:"login"`
		Name    string `json:"name"`
		Blocked bool   `json:"blocked"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	user, err := s.Store.UpdateWorker(r.Context(), r.PathValue("id"), body.Login, body.Name, body.Blocked)
	if err != nil {
		writePasswordErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) resetWorkerPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.Production && auth.IsPlaceholder(body.Password) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "этот пароль — известная заглушка"})
		return
	}
	if err := s.Store.ResetWorkerPassword(r.Context(), r.PathValue("id"), body.Password); err != nil {
		writePasswordErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteWorker(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteWorker(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

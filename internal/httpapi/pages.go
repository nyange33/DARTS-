package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"

	"github.com/nyange33/darts/internal/pages"
)

func (s *Server) publicChrome(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.Chrome(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, json.RawMessage(c.Published))
}

func (s *Server) publicPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.Store.Page(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if page.PublishedAt == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":   page.Slug,
		"title":  page.Title,
		"blocks": json.RawMessage(page.Published),
	})
}

func (s *Server) publicPages(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListPages(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]string, 0, len(list))
	for _, p := range list {
		if p.PublishedAt == nil {
			continue
		}
		out = append(out, map[string]string{"slug": p.Slug, "title": p.Title})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) adminPages(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListPages(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) adminPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.Store.Page(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) adminSavePage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title  string          `json:"title"`
		Blocks json.RawMessage `json:"blocks"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	page, err := s.Store.SavePageDraft(r.Context(), r.PathValue("slug"), body.Title, body.Blocks)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) adminPublishPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.Store.PublishPage(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) adminDeletePage(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeletePage(r.Context(), r.PathValue("slug")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminChrome(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.Chrome(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) adminSaveChrome(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	c, err := s.Store.SaveChromeDraft(r.Context(), raw)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) adminPublishChrome(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.PublishChrome(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) adminUpload(w http.ResponseWriter, r *http.Request) {
	name, err := s.saveUpload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": "/uploads/" + filepath.Base(name)})
}

func (s *Server) adminValidateBlocks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Blocks json.RawMessage `json:"blocks"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if _, err := pages.ParseBlocks(body.Blocks); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

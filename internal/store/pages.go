package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/nyange33/darts/internal/pages"
)

type SitePage struct {
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Draft       json.RawMessage `json:"draft"`
	Published   json.RawMessage `json:"published"`
	PublishedAt *time.Time      `json:"publishedAt,omitempty"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type SiteChrome struct {
	Draft     json.RawMessage `json:"draft"`
	Published json.RawMessage `json:"published"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

func (s *Store) seedSite(ctx context.Context) error {
	chrome, err := json.Marshal(pages.DefaultChrome())
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `
INSERT INTO site_chrome (id, draft, published) VALUES (1, $1, $1)
ON CONFLICT (id) DO NOTHING`, chrome); err != nil {
		return err
	}
	for _, page := range pages.DefaultPages() {
		raw, err := json.Marshal(page.Blocks)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `
INSERT INTO site_pages (slug, title, draft, published, published_at)
VALUES ($1, $2, $3, $3, now())
ON CONFLICT (slug) DO NOTHING`, page.Slug, page.Title, raw); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListPages(ctx context.Context) ([]SitePage, error) {
	rows, err := s.pool.Query(ctx, `
SELECT slug, title, draft, published, published_at, updated_at
FROM site_pages ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SitePage{}
	for rows.Next() {
		var p SitePage
		if err := rows.Scan(&p.Slug, &p.Title, &p.Draft, &p.Published, &p.PublishedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Page(ctx context.Context, slug string) (SitePage, error) {
	if !pages.ValidSlug(slug) {
		return SitePage{}, InputError{Msg: "некорректный адрес страницы"}
	}
	var p SitePage
	err := s.pool.QueryRow(ctx, `
SELECT slug, title, draft, published, published_at, updated_at
FROM site_pages WHERE slug = $1`, slug).Scan(&p.Slug, &p.Title, &p.Draft, &p.Published, &p.PublishedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SitePage{}, ErrNotFound
	}
	return p, err
}

func (s *Store) SavePageDraft(ctx context.Context, slug, title string, blocks json.RawMessage) (SitePage, error) {
	if !pages.ValidSlug(slug) {
		return SitePage{}, InputError{Msg: "некорректный адрес страницы"}
	}
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 80 {
		return SitePage{}, InputError{Msg: "нужно название страницы"}
	}
	parsed, err := pages.ParseBlocks(blocks)
	if err != nil {
		return SitePage{}, InputError{Msg: err.Error()}
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		return SitePage{}, err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO site_pages (slug, title, draft, published, updated_at)
VALUES ($1, $2, $3, '[]'::jsonb, now())
ON CONFLICT (slug) DO UPDATE SET title = EXCLUDED.title, draft = EXCLUDED.draft, updated_at = now()`,
		slug, title, raw)
	if err != nil {
		return SitePage{}, err
	}
	return s.Page(ctx, slug)
}

func (s *Store) PublishPage(ctx context.Context, slug string) (SitePage, error) {
	page, err := s.Page(ctx, slug)
	if err != nil {
		return SitePage{}, err
	}
	if _, err := pages.ParseBlocks(page.Draft); err != nil {
		return SitePage{}, InputError{Msg: err.Error()}
	}
	_, err = s.pool.Exec(ctx, `
UPDATE site_pages SET published = draft, published_at = now(), updated_at = now() WHERE slug = $1`, slug)
	if err != nil {
		return SitePage{}, err
	}
	return s.Page(ctx, slug)
}

func (s *Store) DeletePage(ctx context.Context, slug string) error {
	if slug == "home" || slug == "about" || slug == "prices" {
		return InputError{Msg: "основные страницы нельзя удалить"}
	}
	if !pages.ValidSlug(slug) {
		return InputError{Msg: "некорректный адрес страницы"}
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM site_pages WHERE slug = $1`, slug)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Chrome(ctx context.Context) (SiteChrome, error) {
	var c SiteChrome
	err := s.pool.QueryRow(ctx, `SELECT draft, published, updated_at FROM site_chrome WHERE id = 1`).
		Scan(&c.Draft, &c.Published, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := s.seedSite(ctx); err != nil {
			return SiteChrome{}, err
		}
		return s.Chrome(ctx)
	}
	return c, err
}

func (s *Store) SaveChromeDraft(ctx context.Context, raw json.RawMessage) (SiteChrome, error) {
	parsed, err := pages.ParseChrome(raw)
	if err != nil {
		return SiteChrome{}, InputError{Msg: err.Error()}
	}
	clean, err := json.Marshal(parsed)
	if err != nil {
		return SiteChrome{}, err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO site_chrome (id, draft, published, updated_at) VALUES (1, $1, $1, now())
ON CONFLICT (id) DO UPDATE SET draft = EXCLUDED.draft, updated_at = now()`, clean)
	if err != nil {
		return SiteChrome{}, err
	}
	return s.Chrome(ctx)
}

func (s *Store) PublishChrome(ctx context.Context) (SiteChrome, error) {
	c, err := s.Chrome(ctx)
	if err != nil {
		return SiteChrome{}, err
	}
	if _, err := pages.ParseChrome(c.Draft); err != nil {
		return SiteChrome{}, InputError{Msg: err.Error()}
	}
	_, err = s.pool.Exec(ctx, `UPDATE site_chrome SET published = draft, updated_at = now() WHERE id = 1`)
	if err != nil {
		return SiteChrome{}, err
	}
	return s.Chrome(ctx)
}

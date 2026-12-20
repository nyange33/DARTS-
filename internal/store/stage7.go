package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nyange33/darts/internal/phone"
)

const maxOrderPhotos = 8

func (s *Store) backfillOrderPhotos(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `
SELECT id::text, photo_path FROM orders
WHERE photo_path <> ''
  AND NOT EXISTS (SELECT 1 FROM order_photos p WHERE p.order_id = orders.id)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type pair struct{ id, path string }
	var pending []pair
	for rows.Next() {
		var item pair
		if err := rows.Scan(&item.id, &item.path); err != nil {
			return err
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range pending {
		if _, err := s.pool.Exec(ctx, `INSERT INTO order_photos (id, order_id, path) VALUES ($1,$2,$3)`, uuid.NewString(), item.id, item.path); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) attachPhotos(ctx context.Context, o *Order) error {
	rows, err := s.pool.Query(ctx, `SELECT id::text, path FROM order_photos WHERE order_id = $1 ORDER BY created_at, id`, o.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	photos := []Photo{}
	for rows.Next() {
		var p Photo
		var path string
		if err := rows.Scan(&p.ID, &path); err != nil {
			return err
		}
		p.URL = "/uploads/" + path
		photos = append(photos, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(photos) == 0 && o.PhotoURL != "" {
		photos = append(photos, Photo{ID: "", URL: o.PhotoURL})
	}
	o.Photos = photos
	if o.PhotoURL == "" && len(photos) > 0 {
		o.PhotoURL = photos[0].URL
	}
	return nil
}

func (s *Store) AddPhoto(ctx context.Context, id, path string) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return Order{}, InputError{Msg: "нужен файл фото"}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	var locked string
	err = tx.QueryRow(ctx, `SELECT id::text FROM orders WHERE id = $1 FOR UPDATE`, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM order_photos WHERE order_id = $1`, id).Scan(&n); err != nil {
		return Order{}, err
	}
	if n >= maxOrderPhotos {
		return Order{}, InputError{Msg: "у заказа уже 8 фото"}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO order_photos (id, order_id, path) VALUES ($1,$2,$3)`, uuid.NewString(), id, path); err != nil {
		return Order{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET photo_path = CASE WHEN photo_path = '' THEN $1 ELSE photo_path END WHERE id = $2`, path, id); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

func (s *Store) DeletePhoto(ctx context.Context, orderID, photoID string) (string, error) {
	if err := checkID(orderID); err != nil {
		return "", err
	}
	if err := checkID(photoID); err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var path string
	err = tx.QueryRow(ctx, `DELETE FROM order_photos WHERE id = $1 AND order_id = $2 RETURNING path`, photoID, orderID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	var next string
	_ = tx.QueryRow(ctx, `SELECT path FROM order_photos WHERE order_id = $1 ORDER BY created_at, id LIMIT 1`, orderID).Scan(&next)
	if _, err := tx.Exec(ctx, `UPDATE orders SET photo_path = $1 WHERE id = $2`, next, orderID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Store) PhotoPaths(ctx context.Context, orderID string) ([]string, error) {
	if err := checkID(orderID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT path FROM order_photos WHERE order_id = $1`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

func (s *Store) MarkChatRead(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE orders SET staff_read_at = now() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListChats(ctx context.Context, query, assignee string, limit, offset int) (ListResult, error) {
	q := strings.TrimSpace(query)
	who := strings.TrimSpace(assignee)
	rawDigits := digitsOnly(q)
	phoneDigits := phoneSearchDigits(q)
	limit, offset = clampPage(limit, offset)
	escapedQ := escapeLike(q)
	var matched int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE `+listFilter, escapedQ, rawDigits, phoneDigits, "", who).Scan(&matched); err != nil {
		return ListResult{}, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT `+orderCols+`,
       COALESCE((SELECT body FROM messages WHERE order_id = orders.id ORDER BY created_at DESC LIMIT 1), ''),
       (SELECT created_at FROM messages WHERE order_id = orders.id ORDER BY created_at DESC LIMIT 1),
       (SELECT count(*) FROM messages WHERE order_id = orders.id AND author = 'client'
          AND (orders.staff_read_at IS NULL OR created_at > orders.staff_read_at))
FROM orders
WHERE `+listFilter+`
ORDER BY COALESCE((SELECT created_at FROM messages WHERE order_id = orders.id ORDER BY created_at DESC LIMIT 1), created_at) DESC
LIMIT $6 OFFSET $7`, escapedQ, rawDigits, phoneDigits, "", who, limit, offset)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()
	list := []Order{}
	for rows.Next() {
		o, lastBody, lastAt, unread, err := scanChatOrder(rows)
		if err != nil {
			return ListResult{}, err
		}
		o.LastBody = lastBody
		o.LastAt = lastAt
		o.Unread = unread
		list = append(list, o)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}
	var c Counts
	err = s.pool.QueryRow(ctx, `
SELECT count(*),
       count(*) FILTER (WHERE status IN ('Диагностика','В ремонте')),
       count(*) FILTER (WHERE status = 'Готов'),
       count(*) FILTER (WHERE status = 'Выдан')
FROM orders
WHERE ($1 = '' OR assigned_to::text = $1)`, who).Scan(&c.Total, &c.InWork, &c.Ready, &c.Issued)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{Orders: list, Counts: c, Matched: matched}, nil
}

func scanChatOrder(row scanner) (Order, string, *time.Time, int, error) {
	var o Order
	var digits, photo, assigned, assigneeName, prevStatus, lastBody string
	var issued, changedAt, lastAt *time.Time
	var unread int
	var canUndo bool
	err := row.Scan(&o.ID, &o.Number, &o.ClientName, &digits, &o.Model, &o.SerialNumber, &o.Kit, &o.Fault, &o.DiagnosisAmount, &o.RepairAmount, &o.PriceConfirmed, &o.Status, &photo, &o.CreatedAt, &issued, &assigned, &assigneeName, &prevStatus, &changedAt, &canUndo, &lastBody, &lastAt, &unread)
	if err != nil {
		return Order{}, "", nil, 0, err
	}
	o.Total = o.DiagnosisAmount + o.RepairAmount
	o.IssuedAt = issued
	o.prevStatus = prevStatus
	o.statusChangedAt = changedAt
	o.Phrase = ""
	if photo != "" {
		o.PhotoURL = "/uploads/" + photo
	}
	o.Phone = phone.Display(digits)
	o.AssignedTo = assigned
	o.AssigneeName = assigneeName
	o.CanUndo = canUndo
	return o, lastBody, lastAt, unread, nil
}

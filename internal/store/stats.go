package store

import (
	"context"
	"time"

	"github.com/nyange33/darts/internal/status"
)

// MasterStat — цифры одного мастера за период.
// Заказы считаются только в статусе «Выдан» по issued_at.
// Отзывы привязаны к мастеру через заказ: reviews.order_id → orders.assigned_to.
type MasterStat struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Login          string  `json:"login"`
	Role           string  `json:"role"`
	IssuedCount    int     `json:"issuedCount"`
	IssuedSum      int     `json:"issuedSum"`
	AvgCheck       float64 `json:"avgCheck"`
	AvgRepairHours float64 `json:"avgRepairHours"`
	ReviewCount    int     `json:"reviewCount"`
	Rating         float64 `json:"rating"`
}

// PublicMaster — то, что можно показать на сайте: имя, рейтинг и число отзывов.
type PublicMaster struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Rating  float64 `json:"rating"`
	Reviews int     `json:"reviews"`
}

type StatsPeriod struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// ParseStatsPeriod читает даты YYYY-MM-DD по Москве.
// Начало дня from входит в период, день to тоже: верхняя граница — полночь следующих суток.
func ParseStatsPeriod(fromRaw, toRaw string, now time.Time) (time.Time, time.Time, error) {
	loc := moscow()
	now = now.In(loc)
	var from, endDay time.Time
	var err error
	if fromRaw == "" {
		from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	} else {
		from, err = time.ParseInLocation("2006-01-02", fromRaw, loc)
		if err != nil {
			return time.Time{}, time.Time{}, InputError{Msg: "дата начала вида ГГГГ-ММ-ДД"}
		}
	}
	if toRaw == "" {
		endDay = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	} else {
		endDay, err = time.ParseInLocation("2006-01-02", toRaw, loc)
		if err != nil {
			return time.Time{}, time.Time{}, InputError{Msg: "дата конца вида ГГГГ-ММ-ДД"}
		}
	}
	to := endDay.AddDate(0, 0, 1)
	if !to.After(from) {
		return time.Time{}, time.Time{}, InputError{Msg: "конец периода раньше начала"}
	}
	return from, to, nil
}

// MasterStats собирает строку на каждого сотрудника, даже если за период у него пусто.
func (s *Store) MasterStats(ctx context.Context, from, to time.Time) ([]MasterStat, error) {
	rows, err := s.pool.Query(ctx, `
SELECT
  u.id::text,
  CASE WHEN u.name <> '' THEN u.name ELSE u.login END,
  u.login,
  u.role,
  COALESCE(ord.cnt, 0),
  COALESCE(ord.sum, 0),
  COALESCE(ord.avg_check, 0),
  COALESCE(ord.avg_hours, 0),
  COALESCE(rev.cnt, 0),
  COALESCE(rev.rating, 0)
FROM users u
LEFT JOIN (
  SELECT assigned_to,
    COUNT(*)::int AS cnt,
    COALESCE(SUM(diagnosis_amount + repair_amount), 0)::int AS sum,
    COALESCE(AVG(diagnosis_amount + repair_amount), 0)::float8 AS avg_check,
    COALESCE(AVG(EXTRACT(EPOCH FROM (issued_at - created_at)) / 3600.0), 0)::float8 AS avg_hours
  FROM orders
  WHERE status = $3
    AND issued_at IS NOT NULL
    AND issued_at >= $1 AND issued_at < $2
    AND assigned_to IS NOT NULL
  GROUP BY assigned_to
) ord ON ord.assigned_to = u.id
LEFT JOIN (
  SELECT o.assigned_to,
    COUNT(*)::int AS cnt,
    COALESCE(AVG(r.stars), 0)::float8 AS rating
  FROM reviews r
  JOIN orders o ON o.id = r.order_id
  WHERE r.created_at >= $1 AND r.created_at < $2
    AND o.assigned_to IS NOT NULL
  GROUP BY o.assigned_to
) rev ON rev.assigned_to = u.id
WHERE u.role IN ('admin', 'worker')
ORDER BY u.role = 'admin' DESC, lower(CASE WHEN u.name <> '' THEN u.name ELSE u.login END), u.id`,
		from, to, status.Issued)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MasterStat{}
	for rows.Next() {
		var m MasterStat
		if err := rows.Scan(&m.ID, &m.Name, &m.Login, &m.Role, &m.IssuedCount, &m.IssuedSum, &m.AvgCheck, &m.AvgRepairHours, &m.ReviewCount, &m.Rating); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PublicMasters — мастера с опубликованными отзывами, без сумм и внутренних цифр.
func (s *Store) PublicMasters(ctx context.Context) ([]PublicMaster, error) {
	rows, err := s.pool.Query(ctx, `
SELECT
  u.id::text,
  CASE WHEN u.name <> '' THEN u.name ELSE 'Мастер' END,
  COALESCE(AVG(r.stars), 0)::float8,
  COUNT(*)::int
FROM reviews r
JOIN orders o ON o.id = r.order_id
JOIN users u ON u.id = o.assigned_to
WHERE r.published
  AND u.role = 'worker'
  AND u.blocked = false
GROUP BY u.id, u.name, u.login
ORDER BY AVG(r.stars) DESC, COUNT(*) DESC, lower(CASE WHEN u.name <> '' THEN u.name ELSE 'Мастер' END), u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PublicMaster{}
	for rows.Next() {
		var m PublicMaster
		if err := rows.Scan(&m.ID, &m.Name, &m.Rating, &m.Reviews); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

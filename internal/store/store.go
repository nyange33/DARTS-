package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nyange33/darts/internal/config"
	"github.com/nyange33/darts/internal/phone"
	"github.com/nyange33/darts/internal/status"
)

type InputError struct{ Msg string }

func (e InputError) Error() string { return e.Msg }

var ErrNotFound = errors.New("не найдено")

type Order struct {
	ID              string     `json:"id"`
	Number          string     `json:"number"`
	ClientName      string     `json:"clientName"`
	Phone           string     `json:"phone,omitempty"`
	Model           string     `json:"model"`
	SerialNumber    string     `json:"serialNumber,omitempty"`
	Kit             string     `json:"kit,omitempty"`
	Fault           string     `json:"fault,omitempty"`
	DiagnosisAmount int        `json:"diagnosisAmount"`
	RepairAmount    int        `json:"repairAmount"`
	Total           int        `json:"total"`
	PriceConfirmed  bool       `json:"priceConfirmed"`
	Status          string     `json:"status"`
	Phrase          string     `json:"phrase,omitempty"`
	PhotoURL        string     `json:"photoUrl,omitempty"`
	Photos          []Photo    `json:"photos,omitempty"`
	AssignedTo      string     `json:"assignedTo,omitempty"`
	AssigneeName    string     `json:"assigneeName,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	IssuedAt        *time.Time `json:"issuedAt,omitempty"`
	CanUndo         bool       `json:"canUndo,omitempty"`
	LastBody        string     `json:"lastBody,omitempty"`
	LastAt          *time.Time `json:"lastAt,omitempty"`
	Unread          int        `json:"unread,omitempty"`
	prevStatus      string
	statusChangedAt *time.Time
}

type Photo struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type Review struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Body         string    `json:"body"`
	Stars        int       `json:"stars"`
	Published    bool      `json:"published"`
	CreatedAt    time.Time `json:"createdAt"`
	OrderID      string    `json:"orderId,omitempty"`
	OrderNumber  string    `json:"orderNumber,omitempty"`
	AssignedTo   string    `json:"assignedTo,omitempty"`
	AssigneeName string    `json:"assigneeName,omitempty"`
}

// PublicReview — то, что можно отдать без входа.
// Номер заказа, id заказа и логин сотрудника сюда не попадают:
// по номеру заказа клиентская сессия открывается без второго секрета.
type PublicReview struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	Stars      int       `json:"stars"`
	CreatedAt  time.Time `json:"createdAt"`
	MasterName string    `json:"masterName,omitempty"`
}

type Settings struct {
	Name    string `json:"name"`
	Color   string `json:"color"`
	Address string `json:"address"`
	LogoURL string `json:"logoUrl,omitempty"`
}

type Counts struct {
	Total  int `json:"total"`
	InWork int `json:"inWork"`
	Ready  int `json:"ready"`
	Issued int `json:"issued"`
}

type CreateInput struct {
	ClientName      string `json:"clientName"`
	Phone           string `json:"phone"`
	Model           string `json:"model"`
	SerialNumber    string `json:"serialNumber"`
	Kit             string `json:"kit"`
	Fault           string `json:"fault"`
	DiagnosisAmount int    `json:"diagnosisAmount"`
	RepairAmount    int    `json:"repairAmount"`
	AssignedTo      string `json:"assignedTo,omitempty"`
}

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	s := &Store{pool: pool}
	if err := s.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// OpenConfig пробует localhost сначала как 127.0.0.1, потом ::1.
func OpenConfig(ctx context.Context, cfg config.Config) (*Store, error) {
	var last error
	for _, host := range config.HostFallbacks(cfg.Host) {
		st, err := Open(ctx, config.DatabaseURLFor(cfg, host))
		if err == nil {
			return st, nil
		}
		last = err
		problem := config.ClassifyDBError(err, cfg)
		if problem.MissingDB || problem.Reason == "неверный пароль или пользователь" {
			return nil, err
		}
	}
	if last == nil {
		last = errors.New("нет связи с базой")
	}
	return nil, last
}

func (s *Store) Close() {
	if s == nil || s.pool == nil {
		return
	}
	s.pool.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("нет базы")
	}
	return s.pool.Ping(ctx)
}

func (s *Store) migrate(ctx context.Context) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = s.migrateLocked(ctx)
		if !deadlock(err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 40 * time.Millisecond)
	}
	return err
}

func (s *Store) migrateLocked(ctx context.Context) error {
	// Два теста открывают базу сразу. CREATE TABLE одновременно ломает каталог Postgres.
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	const migrateLock = int64(87411027)
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLock); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrateLock)

	_, err = conn.Exec(ctx, `
CREATE TABLE IF NOT EXISTS settings (
    id int PRIMARY KEY CHECK (id = 1),
    name text NOT NULL,
    color text NOT NULL,
    address text NOT NULL DEFAULT '',
    logo_path text NOT NULL DEFAULT '',
    shop_key text NOT NULL DEFAULT '',
    session_secret text NOT NULL DEFAULT ''
);
ALTER TABLE settings ADD COLUMN IF NOT EXISTS shop_key text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS session_secret text NOT NULL DEFAULT '';
INSERT INTO settings (id, name, color, address) VALUES (1, 'DARTS', '#0F766E', '')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS schema_migrations (
    id text PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS orders (
    id uuid PRIMARY KEY,
    public_number text NOT NULL UNIQUE,
    client_name text NOT NULL,
    phone_digits text NOT NULL,
    model text NOT NULL,
    serial_number text NOT NULL DEFAULT '',
    kit text NOT NULL DEFAULT '',
    fault text NOT NULL,
    diagnosis_amount int NOT NULL,
    repair_amount int NOT NULL,
    price_confirmed boolean NOT NULL DEFAULT false,
    status text NOT NULL,
    photo_path text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    issued_at timestamptz,
    assigned_to uuid,
    prev_status text NOT NULL DEFAULT '',
    status_changed_at timestamptz
);
CREATE INDEX IF NOT EXISTS orders_phone_idx ON orders (phone_digits);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS assigned_to uuid;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS prev_status text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS status_changed_at timestamptz;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS staff_read_at timestamptz;
CREATE INDEX IF NOT EXISTS orders_assigned_idx ON orders (assigned_to);

CREATE TABLE IF NOT EXISTS order_photos (
    id uuid PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    path text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS order_photos_order_idx ON order_photos (order_id);

CREATE TABLE IF NOT EXISTS messages (
    id uuid PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES orders (id),
    author text NOT NULL,
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS messages_order_idx ON messages (order_id);

CREATE TABLE IF NOT EXISTS reviews (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    body text NOT NULL,
    stars int NOT NULL,
    published boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    order_id uuid
);
ALTER TABLE reviews ADD COLUMN IF NOT EXISTS order_id uuid;
CREATE INDEX IF NOT EXISTS reviews_order_idx ON reviews (order_id);

CREATE TABLE IF NOT EXISTS site_images (
    id uuid PRIMARY KEY,
    kind text NOT NULL,
    label text NOT NULL DEFAULT '',
    path text NOT NULL,
    sort int NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
    id uuid PRIMARY KEY,
    role text NOT NULL,
    login text NOT NULL DEFAULT '',
    name text NOT NULL DEFAULT '',
    password_hash text NOT NULL,
    blocked boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_role_chk CHECK (role IN ('admin', 'worker'))
);
ALTER TABLE users ADD COLUMN IF NOT EXISTS login text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS blocked boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX IF NOT EXISTS users_one_admin ON users (role) WHERE role = 'admin';
CREATE UNIQUE INDEX IF NOT EXISTS users_login_lower ON users (lower(login)) WHERE login <> '';
UPDATE users SET login = 'admin' WHERE role = 'admin' AND login = '';
UPDATE users SET name = 'Администратор' WHERE role = 'admin' AND name = '';

CREATE TABLE IF NOT EXISTS sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions (user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_idx ON sessions (expires_at);

CREATE TABLE IF NOT EXISTS site_pages (
    slug text PRIMARY KEY,
    title text NOT NULL,
    draft jsonb NOT NULL,
    published jsonb NOT NULL,
    published_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS site_chrome (
    id int PRIMARY KEY CHECK (id = 1),
    draft jsonb NOT NULL,
    published jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS support_chats (
    id uuid PRIMARY KEY,
    token_hash text NOT NULL UNIQUE,
    visitor_name text NOT NULL DEFAULT '',
    order_id uuid REFERENCES orders (id) ON DELETE SET NULL,
    assigned_to uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS support_chats_order_idx ON support_chats (order_id);
CREATE INDEX IF NOT EXISTS support_chats_assigned_idx ON support_chats (assigned_to);

CREATE TABLE IF NOT EXISTS support_messages (
    id uuid PRIMARY KEY,
    chat_id uuid NOT NULL REFERENCES support_chats (id) ON DELETE CASCADE,
    author text NOT NULL,
    author_name text NOT NULL DEFAULT '',
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS support_messages_chat_idx ON support_messages (chat_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'orders_assigned_fk') THEN
        ALTER TABLE orders
            ADD CONSTRAINT orders_assigned_fk
            FOREIGN KEY (assigned_to) REFERENCES users (id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'reviews_order_fk') THEN
        ALTER TABLE reviews
            ADD CONSTRAINT reviews_order_fk
            FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE SET NULL;
    END IF;
END $$;
`)
	if err != nil {
		return err
	}
	if err := s.migrateShopName(ctx); err != nil {
		return err
	}
	if err := s.keepNewestCover(ctx); err != nil {
		return err
	}
	if err := s.seedSite(ctx); err != nil {
		return err
	}
	if err := s.backfillOrderPhotos(ctx); err != nil {
		return err
	}
	return s.AssignOrphanOrders(ctx)
}

// migrateShopName один раз переименовывает старое имя «Поток» в «DARTS».
// Повторный запуск имя не трогает: мастерская может называться «Поток» нарочно.
func (s *Store) migrateShopName(ctx context.Context) error {
	var done bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE id = $1)`, "rename-potok-to-darts").Scan(&done); err != nil {
		return err
	}
	if done {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `UPDATE settings SET name = 'DARTS' WHERE id = 1 AND name = 'Поток'`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO schema_migrations (id) VALUES ($1) ON CONFLICT (id) DO NOTHING`, "rename-potok-to-darts")
	return err
}

// keepNewestCover оставляет одну обложку — самую новую. Прежние снимки остаются в галерее.
func (s *Store) keepNewestCover(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
UPDATE site_images SET kind = 'gallery'
WHERE kind = 'cover'
  AND id NOT IN (
    SELECT id FROM site_images WHERE kind = 'cover' ORDER BY created_at DESC, id DESC LIMIT 1
  )`)
	return err
}

func (s *Store) CreateOrder(ctx context.Context, in CreateInput) (Order, error) {
	name := strings.TrimSpace(in.ClientName)
	model := strings.TrimSpace(in.Model)
	fault := strings.TrimSpace(in.Fault)
	if name == "" || model == "" || fault == "" {
		return Order{}, InputError{Msg: "нужны имя, модель и неисправность"}
	}
	if utf8.RuneCountInString(name) > 80 || utf8.RuneCountInString(model) > 80 {
		return Order{}, InputError{Msg: "имя или модель слишком длинные"}
	}
	if utf8.RuneCountInString(fault) > 2000 {
		return Order{}, InputError{Msg: "неисправность слишком длинная"}
	}
	serial := strings.TrimSpace(in.SerialNumber)
	kit := strings.TrimSpace(in.Kit)
	if utf8.RuneCountInString(serial) > 80 || utf8.RuneCountInString(kit) > 80 {
		return Order{}, InputError{Msg: "серийный номер или комплект слишком длинные"}
	}
	digits, err := phone.Normalize(in.Phone)
	if err != nil {
		return Order{}, InputError{Msg: err.Error()}
	}
	if err := checkAmounts(in.DiagnosisAmount, in.RepairAmount); err != nil {
		return Order{}, err
	}
	assignee, err := s.resolveAssignee(ctx, in.AssignedTo)
	if err != nil {
		return Order{}, err
	}
	id := uuid.NewString()
	var assigned any
	if assignee != "" {
		assigned = assignee
	}
	// freeNumber проверяет занятость заранее, но два создания могут взять один номер.
	// Уникальный индекс тогда отвечает 23505 — берём другой номер и пишем снова.
	var number string
	for attempt := 0; attempt < 8; attempt++ {
		number, err = s.freeNumber(ctx)
		if err != nil {
			return Order{}, err
		}
		_, err = s.pool.Exec(ctx, `
INSERT INTO orders (id, public_number, client_name, phone_digits, model, serial_number, kit, fault, diagnosis_amount, repair_amount, status, assigned_to)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			id, number, name, digits, model, serial, kit, fault, in.DiagnosisAmount, in.RepairAmount, status.Accepted, assigned)
		if err == nil {
			return s.OrderByID(ctx, id, true)
		}
		if !isUnique(err) {
			return Order{}, err
		}
	}
	return Order{}, fmt.Errorf("не удалось выдать номер заказа")
}

func (s *Store) freeNumber(ctx context.Context) (string, error) {
	for i := 0; i < 8; i++ {
		n, err := randomDigits(6)
		if err != nil {
			return "", err
		}
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE public_number = $1)`, n).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return n, nil
		}
	}
	return "", fmt.Errorf("не удалось выдать номер заказа")
}

func randomDigits(n int) (string, error) {
	var b strings.Builder
	for i := 0; i < n; i++ {
		v, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		b.WriteByte(byte('0' + v.Int64()))
	}
	return b.String(), nil
}

func (s *Store) OrderByID(ctx context.Context, id string, staff bool) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	o, err := s.one(ctx, `SELECT `+orderCols+` FROM orders WHERE id = $1`, staff, id)
	if err != nil {
		return Order{}, err
	}
	if err := s.attachPhotos(ctx, &o); err != nil {
		return Order{}, err
	}
	return o, nil
}

func (s *Store) OrderByNumber(ctx context.Context, raw string, staff bool) (Order, error) {
	number := digitsOnly(raw)
	if number == "" {
		return Order{}, InputError{Msg: "нужен номер заказа"}
	}
	o, err := s.one(ctx, `SELECT `+orderCols+` FROM orders WHERE public_number = $1`, staff, number)
	if err != nil {
		return Order{}, err
	}
	if err := s.attachPhotos(ctx, &o); err != nil {
		return Order{}, err
	}
	return o, nil
}

func (s *Store) OrdersByPhone(ctx context.Context, raw string) ([]Order, error) {
	digits, err := phone.Normalize(raw)
	if err != nil {
		return nil, InputError{Msg: err.Error()}
	}
	rows, err := s.pool.Query(ctx, `SELECT `+orderCols+` FROM orders WHERE phone_digits = $1 ORDER BY created_at DESC`, digits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrders(rows, false)
}

type ListResult struct {
	Orders  []Order `json:"orders"`
	Counts  Counts  `json:"counts"`
	Matched int     `json:"matched"`
}

func (s *Store) List(ctx context.Context, query, statusFilter, assignee string, limit, offset int) (ListResult, error) {
	return s.ListSorted(ctx, query, statusFilter, assignee, "", "", limit, offset)
}

func (s *Store) ListSorted(ctx context.Context, query, statusFilter, assignee, sort, dir string, limit, offset int) (ListResult, error) {
	q := strings.TrimSpace(query)
	st := strings.TrimSpace(statusFilter)
	who := strings.TrimSpace(assignee)
	rawDigits := digitsOnly(q)
	phoneDigits := phoneSearchDigits(q)
	limit, offset = clampPage(limit, offset)
	escapedQ := escapeLike(q)
	var matched int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE `+listFilter, escapedQ, rawDigits, phoneDigits, st, who).Scan(&matched); err != nil {
		return ListResult{}, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT `+orderCols+` FROM orders
WHERE `+listFilter+`
ORDER BY `+listOrderBy(sort, dir)+`
LIMIT $6 OFFSET $7`, escapedQ, rawDigits, phoneDigits, st, who, limit, offset)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()
	list, err := scanOrders(rows, true)
	if err != nil {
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

const orderCols = `id::text, public_number, client_name, phone_digits, model, serial_number, kit, fault, diagnosis_amount, repair_amount, price_confirmed, status, photo_path, created_at, issued_at, COALESCE(assigned_to::text, ''), COALESCE((SELECT CASE WHEN name <> '' THEN name ELSE login END FROM users WHERE users.id = orders.assigned_to), ''), COALESCE(prev_status, ''), status_changed_at, (COALESCE(prev_status, '') <> '' AND status_changed_at IS NOT NULL AND now() - status_changed_at <= interval '10 seconds')`

func (s *Store) one(ctx context.Context, sql string, staff bool, arg any) (Order, error) {
	row := s.pool.QueryRow(ctx, sql, arg)
	o, err := scanOrder(row, staff)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	return o, err
}

type scanner interface{ Scan(dest ...any) error }

func scanOrder(row scanner, staff bool) (Order, error) {
	var o Order
	var digits, photo, assigned, assigneeName, prevStatus string
	var issued, changedAt *time.Time
	var canUndo bool
	err := row.Scan(&o.ID, &o.Number, &o.ClientName, &digits, &o.Model, &o.SerialNumber, &o.Kit, &o.Fault, &o.DiagnosisAmount, &o.RepairAmount, &o.PriceConfirmed, &o.Status, &photo, &o.CreatedAt, &issued, &assigned, &assigneeName, &prevStatus, &changedAt, &canUndo)
	if err != nil {
		return Order{}, err
	}
	o.Total = o.DiagnosisAmount + o.RepairAmount
	o.IssuedAt = issued
	o.prevStatus = prevStatus
	o.statusChangedAt = changedAt
	label := issuedLabel(issued)
	o.Phrase = status.ClientPhrase(o.Status, label)
	if photo != "" {
		o.PhotoURL = "/uploads/" + photo
	}
	if staff {
		o.Phone = phone.Display(digits)
		o.AssignedTo = assigned
		o.AssigneeName = assigneeName
		o.CanUndo = canUndo
	} else {
		o.SerialNumber = ""
		o.Kit = ""
		o.Fault = ""
	}
	return o, nil
}

func scanOrders(rows pgx.Rows, staff bool) ([]Order, error) {
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows, staff)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) SetStatus(ctx context.Context, id, to string) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.lock(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	if o.Status == to {
		if err := tx.Commit(ctx); err != nil {
			return Order{}, err
		}
		return s.OrderByID(ctx, id, true)
	}
	if err := status.CanMove(o.Status, to, o.PriceConfirmed); err != nil {
		return Order{}, InputError{Msg: err.Error()}
	}
	var issued any
	if to == status.Issued {
		issued = time.Now()
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1, issued_at = COALESCE($2, issued_at), prev_status = $3, status_changed_at = now() WHERE id = $4`, to, issued, o.Status, id); err != nil {
		return Order{}, err
	}
	if to == status.Ready {
		addr, err := s.address(ctx, tx)
		if err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO messages (id, order_id, author, body) VALUES ($1,$2,'system',$3)`, uuid.NewString(), id, status.ReadyLine(addr)); err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

// UndoStatus возвращает заказ на предыдущий статус, если прошло не больше 10 секунд.
// Из «Выдан» и «Отменён» обычный переход закрыт, откат за это окно разрешён.
func (s *Store) UndoStatus(ctx context.Context, id string) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.lock(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	var open bool
	if err := tx.QueryRow(ctx, `
SELECT COALESCE(prev_status, '') <> ''
   AND status_changed_at IS NOT NULL
   AND now() - status_changed_at <= interval '10 seconds'
FROM orders WHERE id = $1`, id).Scan(&open); err != nil {
		return Order{}, err
	}
	if !open {
		return Order{}, InputError{Msg: "отменить можно только сразу после смены статуса"}
	}
	prev := o.prevStatus
	var issued any
	if prev != status.Issued {
		issued = nil
	} else {
		issued = o.IssuedAt
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1, issued_at = $2, prev_status = '', status_changed_at = NULL WHERE id = $3`, prev, issued, id); err != nil {
		return Order{}, err
	}
	if o.Status == status.Ready {
		if _, err := tx.Exec(ctx, `
DELETE FROM messages WHERE id = (
  SELECT id FROM messages WHERE order_id = $1 AND author = 'system' ORDER BY created_at DESC LIMIT 1
)`, id); err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

func (s *Store) lock(ctx context.Context, tx pgx.Tx, id string) (Order, error) {
	row := tx.QueryRow(ctx, `SELECT `+orderCols+` FROM orders WHERE id = $1 FOR UPDATE`, id)
	o, err := scanOrder(row, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	return o, err
}

func (s *Store) address(ctx context.Context, tx pgx.Tx) (string, error) {
	var addr string
	err := tx.QueryRow(ctx, `SELECT address FROM settings WHERE id = 1`).Scan(&addr)
	return strings.TrimSpace(addr), err
}

// SetPrice меняет суммы, пока заказ в «Принят» или «Диагностика».
// Строка блокируется, чтобы сохранение не затёрло подтверждение, пришедшее в ту же секунду.
// Та же сумма подтверждение не снимает: «Подтвердил на месте», затем «Сохранить сумму»
// оставляет цену подтверждённой. Новая сумма снимает подтверждение — клиент соглашался на другую цену.
func (s *Store) SetPrice(ctx context.Context, id string, diagnosis, repair int) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	if err := checkAmounts(diagnosis, repair); err != nil {
		return Order{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.lock(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	if o.Status != status.Accepted && o.Status != status.Diagnosis {
		return Order{}, InputError{Msg: "сумму можно менять только до начала ремонта"}
	}
	if o.DiagnosisAmount == diagnosis && o.RepairAmount == repair {
		if err := tx.Commit(ctx); err != nil {
			return Order{}, err
		}
		return o, nil
	}
	if _, err := tx.Exec(ctx, `
UPDATE orders SET diagnosis_amount = $1, repair_amount = $2, price_confirmed = false
WHERE id = $3`, diagnosis, repair, id); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

func (s *Store) ConfirmPrice(ctx context.Context, id string) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.lock(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	if o.Status == status.Cancelled || o.PriceConfirmed {
		_ = tx.Commit(ctx)
		return s.OrderByID(ctx, id, true)
	}
	if o.Status != status.Diagnosis && o.Status != status.Repair {
		return Order{}, InputError{Msg: "цену подтверждают на диагностике или в ремонте"}
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET price_confirmed = true WHERE id = $1`, id); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

func (s *Store) Reject(ctx context.Context, id string) (Order, error) {
	if err := checkID(id); err != nil {
		return Order{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.lock(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	if o.Status == status.Cancelled {
		_ = tx.Commit(ctx)
		return s.OrderByID(ctx, id, true)
	}
	if o.Status != status.Diagnosis && o.Status != status.Accepted {
		return Order{}, InputError{Msg: "отказаться можно до начала ремонта"}
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1, prev_status = $2, status_changed_at = now() WHERE id = $3`, status.Cancelled, o.Status, id); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return s.OrderByID(ctx, id, true)
}

func (s *Store) AddMessage(ctx context.Context, id, author, body string) (Message, error) {
	if err := checkID(id); err != nil {
		return Message{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Message{}, InputError{Msg: "пустое сообщение не отправляется"}
	}
	if utf8.RuneCountInString(body) > 1000 {
		return Message{}, InputError{Msg: "сообщение слишком длинное"}
	}
	if author != "client" && author != "worker" {
		return Message{}, InputError{Msg: "неизвестный автор"}
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); err != nil {
		return Message{}, err
	}
	if !exists {
		return Message{}, ErrNotFound
	}
	m := Message{ID: uuid.NewString(), Author: author, Body: body, CreatedAt: time.Now().UTC()}
	_, err := s.pool.Exec(ctx, `INSERT INTO messages (id, order_id, author, body, created_at) VALUES ($1,$2,$3,$4,$5)`, m.ID, id, m.Author, m.Body, m.CreatedAt)
	return m, err
}

func (s *Store) Messages(ctx context.Context, id string) ([]Message, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, author, body, created_at FROM messages WHERE order_id = $1 ORDER BY created_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Author, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Settings(ctx context.Context) (Settings, error) {
	var st Settings
	var logo string
	err := s.pool.QueryRow(ctx, `SELECT name, color, address, logo_path FROM settings WHERE id = 1`).Scan(&st.Name, &st.Color, &st.Address, &logo)
	if logo != "" {
		st.LogoURL = "/uploads/" + logo
	}
	return st, err
}

func (s *Store) SaveSettings(ctx context.Context, name, color, address string) (Settings, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Settings{}, InputError{Msg: "название не может быть пустым"}
	}
	if utf8.RuneCountInString(name) > 24 {
		return Settings{}, InputError{Msg: "название длиннее 24 знаков"}
	}
	address = strings.TrimSpace(address)
	if utf8.RuneCountInString(address) > 200 {
		return Settings{}, InputError{Msg: "адрес слишком длинный"}
	}
	_, err := s.pool.Exec(ctx, `UPDATE settings SET name = $1, color = $2, address = $3 WHERE id = 1`, name, color, address)
	if err != nil {
		return Settings{}, err
	}
	return s.Settings(ctx)
}

// SeedCompany подставляет название и адрес с установки, только пока стоят пустые значения по умолчанию.
func (s *Store) SeedCompany(ctx context.Context, name, address string) error {
	st, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	address = strings.TrimSpace(address)
	nextName, nextAddr := st.Name, st.Address
	if name != "" && (st.Name == "" || st.Name == "DARTS") {
		if utf8.RuneCountInString(name) > 24 {
			name = string([]rune(name)[:24])
		}
		nextName = name
	}
	if address != "" && st.Address == "" {
		if utf8.RuneCountInString(address) > 200 {
			address = string([]rune(address)[:200])
		}
		nextAddr = address
	}
	if nextName == st.Name && nextAddr == st.Address {
		return nil
	}
	if nextName == "" {
		nextName = st.Name
	}
	_, err = s.pool.Exec(ctx, `UPDATE settings SET name = $1, address = $2 WHERE id = 1`, nextName, nextAddr)
	return err
}

func (s *Store) ShopKey(ctx context.Context) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, `SELECT shop_key FROM settings WHERE id = 1`).Scan(&key)
	return strings.TrimSpace(key), err
}

func (s *Store) SaveShopKey(ctx context.Context, key string) error {
	_, err := s.pool.Exec(ctx, `UPDATE settings SET shop_key = $1 WHERE id = 1`, key)
	return err
}

func (s *Store) SessionSecret(ctx context.Context) (string, error) {
	var secret string
	err := s.pool.QueryRow(ctx, `SELECT session_secret FROM settings WHERE id = 1`).Scan(&secret)
	return strings.TrimSpace(secret), err
}

func (s *Store) SaveSessionSecret(ctx context.Context, secret string) error {
	_, err := s.pool.Exec(ctx, `UPDATE settings SET session_secret = $1 WHERE id = 1`, secret)
	return err
}

func (s *Store) PhoneDigits(ctx context.Context, id string) (string, error) {
	if err := checkID(id); err != nil {
		return "", err
	}
	var digits string
	err := s.pool.QueryRow(ctx, `SELECT phone_digits FROM orders WHERE id = $1`, id).Scan(&digits)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return digits, err
}

func (s *Store) SetLogo(ctx context.Context, path string) error {
	_, err := s.pool.Exec(ctx, `UPDATE settings SET logo_path = $1 WHERE id = 1`, path)
	return err
}

func (s *Store) resolveAssignee(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		id, err := s.FirstAdminID(ctx)
		if errors.Is(err, ErrNotFound) {
			return "", nil
		}
		return id, err
	}
	if err := checkID(raw); err != nil {
		return "", err
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, raw).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", InputError{Msg: "сотрудник не найден"}
	}
	return raw, nil
}

func (s *Store) AssignOrder(ctx context.Context, orderID, userID string) (Order, error) {
	if err := checkID(orderID); err != nil {
		return Order{}, err
	}
	userID, err := s.resolveAssignee(ctx, userID)
	if err != nil {
		return Order{}, err
	}
	if userID == "" {
		return Order{}, InputError{Msg: "сотрудник не найден"}
	}
	tag, err := s.pool.Exec(ctx, `UPDATE orders SET assigned_to = $1 WHERE id = $2`, userID, orderID)
	if err != nil {
		return Order{}, err
	}
	if tag.RowsAffected() == 0 {
		return Order{}, ErrNotFound
	}
	return s.OrderByID(ctx, orderID, true)
}

func (s *Store) DeleteOrder(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM messages WHERE order_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM order_photos WHERE order_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM orders WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) SetPhoto(ctx context.Context, id, path string) error {
	_, err := s.AddPhoto(ctx, id, path)
	return err
}

func (s *Store) AddImage(ctx context.Context, kind, label, path string) error {
	if kind != "cover" && kind != "gallery" {
		kind = "gallery"
	}
	if utf8.RuneCountInString(strings.TrimSpace(label)) > 80 {
		return InputError{Msg: "подпись слишком длинная"}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if kind == "cover" {
		if _, err := tx.Exec(ctx, `UPDATE site_images SET kind = 'gallery' WHERE kind = 'cover'`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO site_images (id, kind, label, path) VALUES ($1,$2,$3,$4)`, uuid.NewString(), kind, strings.TrimSpace(label), path); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) DeleteImage(ctx context.Context, id string) (string, error) {
	if err := checkID(id); err != nil {
		return "", err
	}
	var path string
	err := s.pool.QueryRow(ctx, `DELETE FROM site_images WHERE id = $1 RETURNING path`, id).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return path, err
}

type SiteImage struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

func (s *Store) Images(ctx context.Context) ([]SiteImage, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, kind, label, path FROM site_images ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SiteImage{}
	for rows.Next() {
		var im SiteImage
		var path string
		if err := rows.Scan(&im.ID, &im.Kind, &im.Label, &path); err != nil {
			return nil, err
		}
		im.URL = "/uploads/" + path
		out = append(out, im)
	}
	return out, rows.Err()
}

func (s *Store) AddReview(ctx context.Context, name, body string, stars int, orderID string) (Review, error) {
	name = strings.TrimSpace(name)
	body = strings.TrimSpace(body)
	orderID = strings.TrimSpace(orderID)
	if name == "" || body == "" || stars < 1 || stars > 5 {
		return Review{}, InputError{Msg: "нужны имя, текст и от 1 до 5 звёзд"}
	}
	if utf8.RuneCountInString(name) > 80 || utf8.RuneCountInString(body) > 1000 {
		return Review{}, InputError{Msg: "имя или текст отзыва слишком длинные"}
	}
	if orderID == "" {
		return Review{}, InputError{Msg: "нужен заказ, к которому относится отзыв"}
	}
	if err := checkID(orderID); err != nil {
		return Review{}, err
	}
	if _, err := s.OrderByID(ctx, orderID, true); err != nil {
		return Review{}, err
	}
	r := Review{ID: uuid.NewString(), Name: name, Body: body, Stars: stars, Published: false, CreatedAt: time.Now().UTC(), OrderID: orderID}
	_, err := s.pool.Exec(ctx, `INSERT INTO reviews (id, name, body, stars, published, created_at, order_id) VALUES ($1,$2,$3,$4,false,$5,$6)`, r.ID, r.Name, r.Body, r.Stars, r.CreatedAt, orderID)
	if err != nil {
		return Review{}, err
	}
	return s.reviewByID(ctx, r.ID)
}

// LinkReview привязывает старый отзыв к заказу. Мастер берётся из orders.assigned_to.
func (s *Store) LinkReview(ctx context.Context, reviewID, orderID string) (Review, error) {
	if err := checkID(reviewID); err != nil {
		return Review{}, err
	}
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return Review{}, InputError{Msg: "нужен заказ, к которому относится отзыв"}
	}
	if err := checkID(orderID); err != nil {
		return Review{}, err
	}
	if _, err := s.OrderByID(ctx, orderID, true); err != nil {
		return Review{}, err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE reviews SET order_id = $1 WHERE id = $2`, orderID, reviewID)
	if err != nil {
		return Review{}, err
	}
	if tag.RowsAffected() == 0 {
		return Review{}, ErrNotFound
	}
	return s.reviewByID(ctx, reviewID)
}

func (s *Store) PublishReview(ctx context.Context, id string, published bool) error {
	if err := checkID(id); err != nil {
		return err
	}
	if published {
		var name, body string
		var stars int
		err := s.pool.QueryRow(ctx, `SELECT name, body, stars FROM reviews WHERE id = $1`, id).Scan(&name, &body, &stars)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(name) == "" || strings.TrimSpace(body) == "" || stars < 1 || stars > 5 {
			return InputError{Msg: "пустой отзыв на сайт не попадает"}
		}
	}
	tag, err := s.pool.Exec(ctx, `UPDATE reviews SET published = $1 WHERE id = $2`, published, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const reviewCols = `r.id::text, r.name, r.body, r.stars, r.published, r.created_at,
COALESCE(r.order_id::text, ''), COALESCE(o.public_number, ''), COALESCE(o.assigned_to::text, ''),
COALESCE((SELECT CASE WHEN u.name <> '' THEN u.name ELSE u.login END FROM users u WHERE u.id = o.assigned_to), '')`

func scanReview(scan func(dest ...any) error) (Review, error) {
	var r Review
	err := scan(&r.ID, &r.Name, &r.Body, &r.Stars, &r.Published, &r.CreatedAt, &r.OrderID, &r.OrderNumber, &r.AssignedTo, &r.AssigneeName)
	return r, err
}

func (s *Store) reviewByID(ctx context.Context, id string) (Review, error) {
	r, err := scanReview(s.pool.QueryRow(ctx, `SELECT `+reviewCols+` FROM reviews r LEFT JOIN orders o ON o.id = r.order_id WHERE r.id = $1`, id).Scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrNotFound
	}
	return r, err
}

func (s *Store) Reviews(ctx context.Context, onlyPublished bool) ([]Review, error) {
	sql := `SELECT ` + reviewCols + ` FROM reviews r LEFT JOIN orders o ON o.id = r.order_id`
	if onlyPublished {
		sql += ` WHERE r.published`
	}
	sql += ` ORDER BY r.created_at DESC`
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Review{}
	for rows.Next() {
		r, err := scanReview(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) PublicReviews(ctx context.Context) ([]PublicReview, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id::text, r.name, r.body, r.stars, r.created_at,
       COALESCE((SELECT CASE WHEN u.name <> '' THEN u.name ELSE 'Мастер' END FROM users u WHERE u.id = o.assigned_to), '')
FROM reviews r
LEFT JOIN orders o ON o.id = r.order_id
WHERE r.published
ORDER BY r.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PublicReview{}
	for rows.Next() {
		var r PublicReview
		if err := rows.Scan(&r.ID, &r.Name, &r.Body, &r.Stars, &r.CreatedAt, &r.MasterName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// maxAmount — верх столбца integer в Postgres. Большее значение база отвергает, и API отвечал 500.
const maxAmount = 1<<31 - 1

const listFilter = `
($1 = '' OR client_name ILIKE '%' || $1 || '%' OR model ILIKE '%' || $1 || '%'
   OR ($2 <> '' AND public_number = $2)
   OR ($3 <> '' AND phone_digits LIKE '%' || $3 || '%'))
AND ($4 = '' OR status = $4)
AND ($5 = '' OR assigned_to::text = $5)`

// escapeLike экранирует \, % и _ для ILIKE. В Postgres обратный слэш —
// символ экранирования по умолчанию, отдельный ESCAPE не нужен.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

var (
	moscowOnce sync.Once
	moscowLoc  *time.Location
)

func moscow() *time.Location {
	moscowOnce.Do(func() {
		loc, err := time.LoadLocation("Europe/Moscow")
		if err != nil {
			loc = time.FixedZone("MSK", 3*60*60)
		}
		moscowLoc = loc
	})
	return moscowLoc
}

func issuedLabel(issued *time.Time) string {
	if issued == nil {
		return ""
	}
	label := issued.In(moscow()).Format("2 January")
	months := map[string]string{
		"January": "января", "February": "февраля", "March": "марта", "April": "апреля",
		"May": "мая", "June": "июня", "July": "июля", "August": "августа",
		"September": "сентября", "October": "октября", "November": "ноября", "December": "декабря",
	}
	for en, ru := range months {
		label = strings.ReplaceAll(label, en, ru)
	}
	return label
}

func deadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}

func checkAmounts(diagnosis, repair int) error {
	if diagnosis < 0 || repair < 0 {
		return InputError{Msg: "сумма не может быть отрицательной"}
	}
	if diagnosis > maxAmount || repair > maxAmount {
		return InputError{Msg: "сумма слишком большая"}
	}
	return nil
}

func checkID(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return InputError{Msg: "некорректный идентификатор"}
	}
	return nil
}

func listOrderBy(sort, dir string) string {
	col := "created_at"
	switch strings.TrimSpace(sort) {
	case "number":
		col = "public_number"
	case "client":
		col = "client_name"
	case "model":
		col = "model"
	case "status":
		col = "status"
	case "total":
		col = "(diagnosis_amount + repair_amount)"
	case "date":
		col = "created_at"
	}
	order := "DESC"
	if strings.EqualFold(strings.TrimSpace(dir), "asc") {
		order = "ASC"
	}
	return col + " " + order + ", created_at DESC"
}

func clampPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// phoneSearchDigits приводит запрос мастера к тем же 10 цифрам, что лежат в phone_digits.
// Полный номер с 7 или 8 впереди срезается. Короткий запрос, начатый с +7 или 8, тоже:
// «+7 918» ищет 918, а не 7918. Шестизначный номер заказа без плюса не трогаем.
func phoneSearchDigits(raw string) string {
	digits := digitsOnly(raw)
	if digits == "" {
		return ""
	}
	if len(digits) == 11 && (digits[0] == '7' || digits[0] == '8') {
		return digits[1:]
	}
	if len(digits) == 6 && !strings.Contains(raw, "+") {
		return digits
	}
	if len(digits) > 1 && len(digits) < 11 && (digits[0] == '7' || digits[0] == '8') && partialCountryPrefix(raw) {
		return digits[1:]
	}
	return digits
}

func partialCountryPrefix(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "+") {
		return true
	}
	return s[0] == '8'
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

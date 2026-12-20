package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nyange33/darts/internal/auth"
)

// ErrBadPassword — неверный пароль или администратора ещё нет.
// Ответ один и тот же, чтобы по ошибке не было видно, задан ли пароль.
var ErrBadPassword = errors.New("неверный пароль")

// ErrBlocked — пароль верный, но вход закрыт.
var ErrBlocked = errors.New("аккаунт заблокирован")

type Account struct {
	ID      string
	Role    string
	Login   string
	Name    string
	Blocked bool
}

type User struct {
	ID        string    `json:"id"`
	Login     string    `json:"login"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Blocked   bool      `json:"blocked"`
	CreatedAt time.Time `json:"createdAt"`
}

const authLock = int64(87411028)

// LockAuth держит соединение, пока идут проверки пароля.
// Тесты делят одну базу и без замка затирают друг друга.
func (s *Store) LockAuth(ctx context.Context) (func(), error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, authLock); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, authLock)
		conn.Release()
	}, nil
}

// ClearAuth удаляет пользователей и сессии. Нужен тестам на общей базе.
func (s *Store) ClearAuth(ctx context.Context) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = s.clearAuth(ctx)
		if !deadlock(err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 40 * time.Millisecond)
	}
	return err
}

func (s *Store) clearAuth(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `UPDATE orders SET assigned_to = NULL`); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM users`)
	return err
}

func (s *Store) AdminExists(ctx context.Context) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role = 'admin')`).Scan(&ok)
	return ok, err
}

// EnsureAdmin записывает пароль только если администратора ещё нет.
// Повторный вызов существующий хеш не меняет.
func (s *Store) EnsureAdmin(ctx context.Context, password string) (bool, error) {
	exists, err := s.AdminExists(ctx)
	if err != nil || exists || strings.TrimSpace(password) == "" {
		return false, err
	}
	hash, err := auth.Hash(password)
	if err != nil {
		return false, err
	}
	var id string
	err = s.pool.QueryRow(ctx, `
INSERT INTO users (id, role, login, name, password_hash)
VALUES ($1, 'admin', 'admin', 'Администратор', $2)
ON CONFLICT (role) WHERE role = 'admin' DO NOTHING
RETURNING id::text`, uuid.NewString(), hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.AssignOrphanOrders(ctx); err != nil {
		return true, err
	}
	return true, nil
}

// SetAdminPassword задаёт пароль заново и закрывает все входы администратора.
// Если пользователя ещё нет, создаёт первого с ролью admin.
func (s *Store) SetAdminPassword(ctx context.Context, password string) error {
	hash, err := auth.Hash(password)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id = uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, role, login, name, password_hash) VALUES ($1, 'admin', 'admin', 'Администратор', $2)`, id, hash); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.AssignOrphanOrders(ctx)
}

func (s *Store) CheckAdminPassword(ctx context.Context, password string) (string, error) {
	var id, hash string
	err := s.pool.QueryRow(ctx, `SELECT id::text, password_hash FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1`).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !auth.Check(hash, password)) {
		return "", ErrBadPassword
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) CreateSession(ctx context.Context, userID string, ttl time.Duration) (string, error) {
	if ttl == 0 {
		ttl = auth.SessionTTL
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`); err != nil {
		return "", err
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO sessions (id, user_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4)`, uuid.NewString(), userID, hashToken(token), time.Now().Add(ttl))
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) AccountByToken(ctx context.Context, token string) (Account, error) {
	if strings.TrimSpace(token) == "" {
		return Account{}, ErrNotFound
	}
	var account Account
	var exp time.Time
	err := s.pool.QueryRow(ctx, `
SELECT u.id::text, u.role, u.login, u.name, u.blocked, s.expires_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1`, hashToken(token)).Scan(&account.ID, &account.Role, &account.Login, &account.Name, &account.Blocked, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	if !exp.After(time.Now()) || account.Blocked {
		_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
		return Account{}, ErrNotFound
	}
	return account, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
	return err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) FirstAdminID(ctx context.Context) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// AssignOrphanOrders отдаёт заказы без исполнителя первому администратору.
// Повторный вызов уже назначенные строки не трогает.
func (s *Store) AssignOrphanOrders(ctx context.Context) error {
	id, err := s.FirstAdminID(ctx)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE orders SET assigned_to = $1 WHERE assigned_to IS NULL`, id)
	return err
}

func (s *Store) CheckLogin(ctx context.Context, login, password string) (Account, error) {
	login = strings.TrimSpace(login)
	var account Account
	var hash string
	err := s.pool.QueryRow(ctx, `
SELECT id::text, role, login, name, blocked, password_hash
FROM users WHERE lower(login) = lower($1)`, login).Scan(&account.ID, &account.Role, &account.Login, &account.Name, &account.Blocked, &hash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !auth.Check(hash, password)) {
		return Account{}, ErrBadPassword
	}
	if err != nil {
		return Account{}, err
	}
	if account.Blocked {
		return Account{}, ErrBlocked
	}
	return account, nil
}

func (s *Store) ListWorkers(ctx context.Context) ([]User, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id::text, login, name, role, blocked, created_at
FROM users WHERE role = 'worker'
ORDER BY lower(login), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Login, &u.Name, &u.Role, &u.Blocked, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CreateWorker(ctx context.Context, login, name, password string) (User, error) {
	login, err := normalizeLogin(login)
	if err != nil {
		return User{}, err
	}
	name, err = normalizeName(name)
	if err != nil {
		return User{}, err
	}
	if name == "" {
		name = login
	}
	hash, err := auth.Hash(password)
	if err != nil {
		return User{}, err
	}
	id := uuid.NewString()
	_, err = s.pool.Exec(ctx, `
INSERT INTO users (id, role, login, name, password_hash)
VALUES ($1, 'worker', $2, $3, $4)`, id, login, name, hash)
	if isUnique(err) {
		return User{}, InputError{Msg: "логин уже занят"}
	}
	if err != nil {
		return User{}, err
	}
	return s.userByID(ctx, id)
}

func (s *Store) UpdateWorker(ctx context.Context, id, login, name string, blocked bool) (User, error) {
	if err := checkID(id); err != nil {
		return User{}, err
	}
	login, err := normalizeLogin(login)
	if err != nil {
		return User{}, err
	}
	name, err = normalizeName(name)
	if err != nil {
		return User{}, err
	}
	if name == "" {
		name = login
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
UPDATE users SET login = $1, name = $2, blocked = $3
WHERE id = $4 AND role = 'worker'`, login, name, blocked, id)
	if isUnique(err) {
		return User{}, InputError{Msg: "логин уже занят"}
	}
	if err != nil {
		return User{}, err
	}
	if tag.RowsAffected() == 0 {
		return User{}, ErrNotFound
	}
	if blocked {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return s.userByID(ctx, id)
}

func (s *Store) ResetWorkerPassword(ctx context.Context, id, password string) error {
	if err := checkID(id); err != nil {
		return err
	}
	hash, err := auth.Hash(password)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2 AND role = 'worker'`, hash, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) DeleteWorker(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id = $1`, id).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if role != auth.RoleWorker {
		return InputError{Msg: "можно удалить только работника"}
	}
	var adminID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1`).Scan(&adminID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if adminID != "" {
		if _, err := tx.Exec(ctx, `UPDATE orders SET assigned_to = $1 WHERE assigned_to = $2`, adminID, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) userByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
SELECT id::text, login, name, role, blocked, created_at FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Login, &u.Name, &u.Role, &u.Blocked, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func normalizeLogin(raw string) (string, error) {
	login := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(login)
	if n < 2 || n > 32 {
		return "", InputError{Msg: "логин: от 2 до 32 знаков"}
	}
	for _, r := range login {
		if r == '.' || r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return "", InputError{Msg: "логин: буквы, цифры и ._-"}
	}
	return login, nil
}

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if utf8.RuneCountInString(name) > 80 {
		return "", InputError{Msg: "имя слишком длинное"}
	}
	return name, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

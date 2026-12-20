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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nyange33/darts/internal/auth"
)

// ErrBadPassword — неверный пароль или администратора ещё нет.
// Ответ один и тот же, чтобы по ошибке не было видно, задан ли пароль.
var ErrBadPassword = errors.New("неверный пароль")

type Account struct {
	ID   string
	Role string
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
INSERT INTO users (id, role, password_hash)
VALUES ($1, 'admin', $2)
ON CONFLICT (role) WHERE role = 'admin' DO NOTHING
RETURNING id::text`, uuid.NewString(), hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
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
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, role, password_hash) VALUES ($1, 'admin', $2)`, id, hash); err != nil {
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
	return tx.Commit(ctx)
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
SELECT u.id::text, u.role, s.expires_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1`, hashToken(token)).Scan(&account.ID, &account.Role, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	if !exp.After(time.Now()) {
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

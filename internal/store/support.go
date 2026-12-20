package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type SupportChat struct {
	ID           string    `json:"id"`
	VisitorName  string    `json:"visitorName"`
	OrderID      string    `json:"orderId,omitempty"`
	OrderNumber  string    `json:"orderNumber,omitempty"`
	AssignedTo   string    `json:"assignedTo,omitempty"`
	AssigneeName string    `json:"assigneeName,omitempty"`
	LastBody     string    `json:"lastBody,omitempty"`
	UpdatedAt    time.Time `json:"updatedAt"`
	CreatedAt    time.Time `json:"createdAt"`
}

type SupportMessage struct {
	ID         string    `json:"id"`
	Author     string    `json:"author"`
	AuthorName string    `json:"authorName,omitempty"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

func hashSupportToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newSupportToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Store) CreateSupportChat(ctx context.Context, visitorName, orderID string) (SupportChat, string, error) {
	visitorName = strings.TrimSpace(visitorName)
	if utf8.RuneCountInString(visitorName) > 80 {
		return SupportChat{}, "", InputError{Msg: "имя слишком длинное"}
	}
	if visitorName == "" {
		visitorName = "Гость"
	}
	var order any
	if strings.TrimSpace(orderID) != "" {
		if err := checkID(orderID); err != nil {
			return SupportChat{}, "", err
		}
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, orderID).Scan(&exists); err != nil {
			return SupportChat{}, "", err
		}
		if !exists {
			return SupportChat{}, "", ErrNotFound
		}
		order = orderID
	}
	token, err := newSupportToken()
	if err != nil {
		return SupportChat{}, "", err
	}
	id := uuid.NewString()
	_, err = s.pool.Exec(ctx, `
INSERT INTO support_chats (id, token_hash, visitor_name, order_id)
VALUES ($1, $2, $3, $4)`, id, hashSupportToken(token), visitorName, order)
	if err != nil {
		return SupportChat{}, "", err
	}
	chat, err := s.SupportChatByID(ctx, id)
	return chat, token, err
}

func (s *Store) SupportChatByToken(ctx context.Context, token string) (SupportChat, error) {
	if strings.TrimSpace(token) == "" {
		return SupportChat{}, ErrNotFound
	}
	return s.scanSupportChat(ctx, `WHERE c.token_hash = $1`, hashSupportToken(token))
}

func (s *Store) SupportChatByID(ctx context.Context, id string) (SupportChat, error) {
	if err := checkID(id); err != nil {
		return SupportChat{}, err
	}
	return s.scanSupportChat(ctx, `WHERE c.id = $1`, id)
}

func (s *Store) scanSupportChat(ctx context.Context, where string, arg any) (SupportChat, error) {
	var c SupportChat
	var orderID, assigned, assignee, number, last *string
	err := s.pool.QueryRow(ctx, `
SELECT c.id::text, c.visitor_name, c.order_id::text, o.public_number, c.assigned_to::text, u.name,
       (SELECT body FROM support_messages m WHERE m.chat_id = c.id ORDER BY created_at DESC LIMIT 1),
       c.updated_at, c.created_at
FROM support_chats c
LEFT JOIN orders o ON o.id = c.order_id
LEFT JOIN users u ON u.id = COALESCE(c.assigned_to, o.assigned_to)
`+where, arg).Scan(&c.ID, &c.VisitorName, &orderID, &number, &assigned, &assignee, &last, &c.UpdatedAt, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupportChat{}, ErrNotFound
	}
	if err != nil {
		return SupportChat{}, err
	}
	if orderID != nil {
		c.OrderID = *orderID
	}
	if number != nil {
		c.OrderNumber = *number
	}
	if assigned != nil {
		c.AssignedTo = *assigned
	}
	if assignee != nil {
		c.AssigneeName = *assignee
	}
	if last != nil {
		c.LastBody = *last
	}
	return c, nil
}

func (s *Store) ListSupportChats(ctx context.Context, staffID, role string) ([]SupportChat, error) {
	q := `
SELECT c.id::text, c.visitor_name, c.order_id::text, o.public_number, c.assigned_to::text, u.name,
       (SELECT body FROM support_messages m WHERE m.chat_id = c.id ORDER BY created_at DESC LIMIT 1),
       c.updated_at, c.created_at
FROM support_chats c
LEFT JOIN orders o ON o.id = c.order_id
LEFT JOIN users u ON u.id = COALESCE(c.assigned_to, o.assigned_to)`
	args := []any{}
	if role != "admin" {
		q += ` WHERE COALESCE(c.assigned_to, o.assigned_to) = $1`
		args = append(args, staffID)
	}
	q += ` ORDER BY c.updated_at DESC`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SupportChat{}
	for rows.Next() {
		var c SupportChat
		var orderID, assigned, assignee, number, last *string
		if err := rows.Scan(&c.ID, &c.VisitorName, &orderID, &number, &assigned, &assignee, &last, &c.UpdatedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		if orderID != nil {
			c.OrderID = *orderID
		}
		if number != nil {
			c.OrderNumber = *number
		}
		if assigned != nil {
			c.AssignedTo = *assigned
		}
		if assignee != nil {
			c.AssigneeName = *assignee
		}
		if last != nil {
			c.LastBody = *last
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SupportVisible(ctx context.Context, chatID, staffID, role string) (SupportChat, error) {
	chat, err := s.SupportChatByID(ctx, chatID)
	if err != nil {
		return SupportChat{}, err
	}
	if role == "admin" {
		return chat, nil
	}
	if chat.AssignedTo == staffID {
		return chat, nil
	}
	if chat.AssignedTo == "" && chat.OrderID != "" {
		o, err := s.OrderByID(ctx, chat.OrderID, true)
		if err != nil {
			return SupportChat{}, err
		}
		if o.AssignedTo == staffID {
			return chat, nil
		}
	}
	return SupportChat{}, ErrNotFound
}

func (s *Store) AssignSupportChat(ctx context.Context, chatID, userID string) (SupportChat, error) {
	if err := checkID(chatID); err != nil {
		return SupportChat{}, err
	}
	if strings.TrimSpace(userID) == "" {
		_, err := s.pool.Exec(ctx, `UPDATE support_chats SET assigned_to = NULL, updated_at = now() WHERE id = $1`, chatID)
		if err != nil {
			return SupportChat{}, err
		}
		return s.SupportChatByID(ctx, chatID)
	}
	if err := checkID(userID); err != nil {
		return SupportChat{}, err
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1 AND blocked = false)`, userID).Scan(&exists); err != nil {
		return SupportChat{}, err
	}
	if !exists {
		return SupportChat{}, InputError{Msg: "сотрудник не найден"}
	}
	tag, err := s.pool.Exec(ctx, `UPDATE support_chats SET assigned_to = $2, updated_at = now() WHERE id = $1`, chatID, userID)
	if err != nil {
		return SupportChat{}, err
	}
	if tag.RowsAffected() == 0 {
		return SupportChat{}, ErrNotFound
	}
	return s.SupportChatByID(ctx, chatID)
}

func (s *Store) SupportMessages(ctx context.Context, chatID string) ([]SupportMessage, error) {
	if err := checkID(chatID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT id::text, author, author_name, body, created_at
FROM support_messages WHERE chat_id = $1 ORDER BY created_at`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SupportMessage{}
	for rows.Next() {
		var m SupportMessage
		if err := rows.Scan(&m.ID, &m.Author, &m.AuthorName, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddSupportMessage(ctx context.Context, chatID, author, authorName, body string) (SupportMessage, error) {
	if err := checkID(chatID); err != nil {
		return SupportMessage{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return SupportMessage{}, InputError{Msg: "пустое сообщение не отправляется"}
	}
	if utf8.RuneCountInString(body) > 1000 {
		return SupportMessage{}, InputError{Msg: "сообщение слишком длинное"}
	}
	if author != "client" && author != "worker" && author != "admin" {
		return SupportMessage{}, InputError{Msg: "неизвестный автор"}
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM support_chats WHERE id = $1)`, chatID).Scan(&exists); err != nil {
		return SupportMessage{}, err
	}
	if !exists {
		return SupportMessage{}, ErrNotFound
	}
	m := SupportMessage{ID: uuid.NewString(), Author: author, AuthorName: strings.TrimSpace(authorName), Body: body, CreatedAt: time.Now().UTC()}
	_, err := s.pool.Exec(ctx, `
INSERT INTO support_messages (id, chat_id, author, author_name, body, created_at)
VALUES ($1,$2,$3,$4,$5,$6)`, m.ID, chatID, m.Author, m.AuthorName, m.Body, m.CreatedAt)
	if err != nil {
		return SupportMessage{}, err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE support_chats SET updated_at = now() WHERE id = $1`, chatID)
	return m, nil
}

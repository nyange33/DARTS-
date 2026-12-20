package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nyange33/darts/internal/auth"
)

func lockAuth(t *testing.T, s *Store) {
	t.Helper()
	unlock, err := s.LockAuth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if err := s.ClearAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAdminPasswordIsSetOnce(t *testing.T) {
	s := openTest(t)
	lockAuth(t, s)
	ctx := context.Background()

	created, err := s.EnsureAdmin(ctx, "first-pass-1")
	if err != nil || !created {
		t.Fatal(err, created)
	}
	again, err := s.EnsureAdmin(ctx, "second-pass-2")
	if err != nil || again {
		t.Fatal("existing password was replaced", err, again)
	}
	if _, err := s.CheckAdminPassword(ctx, "second-pass-2"); !errors.Is(err, ErrBadPassword) {
		t.Fatal(err)
	}
	id, err := s.CheckAdminPassword(ctx, "first-pass-1")
	if err != nil || id == "" {
		t.Fatal(err, id)
	}
	if _, err := s.EnsureAdmin(ctx, "tiny"); err != nil {
		t.Fatal("short env password must be ignored once an admin exists", err)
	}
}

func TestSessionExpiryAndReset(t *testing.T) {
	s := openTest(t)
	lockAuth(t, s)
	ctx := context.Background()
	if err := s.SetAdminPassword(ctx, "correct-horse"); err != nil {
		t.Fatal(err)
	}
	id, err := s.CheckAdminPassword(ctx, "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(ctx, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.AccountByToken(ctx, token)
	if err != nil || account.Role != auth.RoleAdmin || account.ID != id {
		t.Fatal(err, account)
	}
	expired, err := s.CreateSession(ctx, id, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AccountByToken(ctx, expired); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.SetAdminPassword(ctx, "correct-horse-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AccountByToken(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatal("reset left the session open", err)
	}
	if _, err := s.CheckAdminPassword(ctx, "correct-horse"); !errors.Is(err, ErrBadPassword) {
		t.Fatal(err)
	}
	if _, err := s.CheckAdminPassword(ctx, "correct-horse-2"); err != nil {
		t.Fatal(err)
	}
}

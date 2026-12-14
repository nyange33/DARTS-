package auth

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	RoleAdmin        = "admin"
	RoleWorker       = "worker"
	MinPasswordRunes = 8
	MaxPasswordBytes = 72
	SessionTTL       = 12 * time.Hour
)

var (
	ErrPasswordShort = errors.New("пароль короче 8 знаков")
	ErrPasswordLong  = errors.New("пароль длиннее 72 байт")
)

func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordRunes {
		return ErrPasswordShort
	}
	if len(password) > MaxPasswordBytes {
		return ErrPasswordLong
	}
	return nil
}

func Hash(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	sum, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(sum), nil
}

// IsPlaceholder — пароли из старого образца deploy/env.example.
// В рабочей среде их нельзя ни задать, ни принять.
func IsPlaceholder(password string) bool {
	switch strings.ToLower(strings.TrimSpace(password)) {
	case "change-me", "change-me-admin":
		return true
	default:
		return false
	}
}

func Check(hash, password string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

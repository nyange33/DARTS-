package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/nyange33/darts/internal/config"
)

// ErrTestDatabaseUnset — тесты базы не запускаются, пока не задана отдельная база.
var ErrTestDatabaseUnset = errors.New("DARTS_TEST_DATABASE_URL не задан: тесты не открывают рабочую базу")

// TestDatabaseURL читает адрес тестовой базы и отказывается от рабочей.
// Соединения ещё нет: при отказе рабочая база не открывается.
func TestDatabaseURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("DARTS_TEST_DATABASE_URL"))
	if raw == "" {
		return "", ErrTestDatabaseUnset
	}
	if err := RefuseMainDatabase(raw); err != nil {
		return "", err
	}
	return raw, nil
}

// OpenTest открывает только базу из DARTS_TEST_DATABASE_URL.
func OpenTest(ctx context.Context) (*Store, error) {
	raw, err := TestDatabaseURL()
	if err != nil {
		return nil, err
	}
	return Open(ctx, raw)
}

// RefuseMainDatabase не даёт тестам писать в базу сервиса.
// Имя в тестовом адресе должно отличаться от POSTGRES_DB / DATABASE_URL.
func RefuseMainDatabase(testURL string) error {
	testName, err := databaseName(testURL)
	if err != nil {
		return err
	}
	if testName == "" {
		return errors.New("в DARTS_TEST_DATABASE_URL не видно имени базы")
	}
	main := config.Load()
	mainName, err := databaseName(main.DatabaseURL)
	if err != nil {
		return err
	}
	if mainName == "" {
		mainName = strings.ToLower(strings.TrimSpace(main.Name))
	}
	if mainName != "" && strings.EqualFold(testName, mainName) {
		return fmt.Errorf("тесты отказываются открывать рабочую базу %q", mainName)
	}
	return nil
}

// IsUnavailable — базы нет или адрес тестовой базы не задан. Это пропуск теста, не падение.
func IsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrTestDatabaseUnset) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, part := range []string{
		"connect",
		"connection refused",
		"dial tcp",
		"no such host",
		"server closed",
		"failed to connect",
		"connection reset",
	} {
		if strings.Contains(msg, part) {
			return true
		}
	}
	return false
}

func databaseName(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("некорректный адрес базы: %w", err)
	}
	name := strings.Trim(u.Path, "/")
	if i := strings.IndexByte(name, '/'); i >= 0 {
		name = name[:i]
	}
	if name == "" {
		q := u.Query()
		name = q.Get("dbname")
	}
	return strings.ToLower(name), nil
}

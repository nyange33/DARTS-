package store

import (
	"net/url"
	"testing"

	"github.com/nyange33/darts/internal/config"
)

func TestRefuseMainDatabase(t *testing.T) {
	main := config.Load().DatabaseURL
	if err := RefuseMainDatabase(main); err == nil {
		t.Fatal("рабочий адрес базы принят")
	}
	t.Setenv("DARTS_TEST_DATABASE_URL", main)
	if _, err := TestDatabaseURL(); err == nil {
		t.Fatal("TestDatabaseURL открыл бы рабочую базу")
	}
}

func TestSeparateDatabaseNameAllowed(t *testing.T) {
	main := config.Load().DatabaseURL
	u, err := url.Parse(main)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/darts_stage2_test"
	if err := RefuseMainDatabase(u.String()); err != nil {
		t.Fatal(err)
	}
}

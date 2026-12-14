package store

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

// TestDatabaseURLGuard tests the behaviour of TestDatabaseURL, RefuseMainDatabase
// and IsUnavailable when the DARTS_TEST_DATABASE_URL environment variable
// is missing, blank, points to the main database or to a different database.
func TestDatabaseURLGuard(t *testing.T) {
	// Helper to create a postgres URL with the given path or query.
	makeURL := func(path string, query map[string]string) string {
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword("user", "pass"),
			Host:   "localhost:5432",
			Path:   path,
		}
		if len(query) > 0 {
			q := url.Values{}
			for k, v := range query {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
		}
		return u.String()
	}

	// The main database name used by the service.  We set it explicitly
	// via POSTGRES_DB so that the test does not depend on any config.env.
	const mainDBName = "darts"

	t.Run("MissingOrBlank", func(t *testing.T) {
		for _, val := range []struct {
			name string
			val  string
		}{
			{"empty", ""},
			{"spaces", "   "},
		} {
			t.Run(val.name, func(t *testing.T) {
				t.Setenv("DARTS_TEST_DATABASE_URL", val.val)
				t.Setenv("POSTGRES_DB", mainDBName) // ensure main DB name
				_, err := TestDatabaseURL()
				if !errors.Is(err, ErrTestDatabaseUnset) {
					t.Fatalf("expected ErrTestDatabaseUnset, got %v", err)
				}
				if !IsUnavailable(err) {
					t.Fatalf("IsUnavailable should be true for ErrTestDatabaseUnset")
				}
			})
		}
	})

	t.Run("SameName", func(t *testing.T) {
		t.Setenv("POSTGRES_DB", mainDBName)
		urlSame := makeURL("/"+mainDBName, nil)
		t.Setenv("DARTS_TEST_DATABASE_URL", urlSame)
		_, err := TestDatabaseURL()
		if err == nil {
			t.Fatal("expected error when test DB name equals main DB name")
		}
		if errors.Is(err, ErrTestDatabaseUnset) {
			t.Fatal("expected a different error, not ErrTestDatabaseUnset")
		}
		if IsUnavailable(err) {
			t.Fatal("IsUnavailable should be false for RefuseMainDatabase error")
		}
	})

	t.Run("SameNameCaseInsensitive", func(t *testing.T) {
		t.Setenv("POSTGRES_DB", mainDBName)
		urlSameUpper := makeURL("/"+strings.ToUpper(mainDBName), nil)
		t.Setenv("DARTS_TEST_DATABASE_URL", urlSameUpper)
		_, err := TestDatabaseURL()
		if err == nil {
			t.Fatal("expected error when test DB name equals main DB name (case-insensitive)")
		}
		if IsUnavailable(err) {
			t.Fatal("IsUnavailable should be false for RefuseMainDatabase error")
		}
	})

	t.Run("SameNameViaQuery", func(t *testing.T) {
		t.Setenv("POSTGRES_DB", mainDBName)
		urlSameQuery := makeURL("/", map[string]string{"dbname": mainDBName})
		t.Setenv("DARTS_TEST_DATABASE_URL", urlSameQuery)
		_, err := TestDatabaseURL()
		if err == nil {
			t.Fatal("expected error when test DB name equals main DB name via query")
		}
		if IsUnavailable(err) {
			t.Fatal("IsUnavailable should be false for RefuseMainDatabase error")
		}
	})

	t.Run("DifferentName", func(t *testing.T) {
		t.Setenv("POSTGRES_DB", mainDBName)
		urlDiff := makeURL("/"+mainDBName+"_stage2_test", nil)
		t.Setenv("DARTS_TEST_DATABASE_URL", urlDiff)
		got, err := TestDatabaseURL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != urlDiff {
			t.Fatalf("expected %q, got %q", urlDiff, got)
		}
		if IsUnavailable(err) {
			t.Fatal("IsUnavailable should be false for a valid test DB URL")
		}
	})

	t.Run("NoNameInURL", func(t *testing.T) {
		t.Setenv("POSTGRES_DB", mainDBName)
		// URL with empty path and no query
		urlNoName := makeURL("/", nil)
		t.Setenv("DARTS_TEST_DATABASE_URL", urlNoName)
		_, err := TestDatabaseURL()
		if err == nil {
			t.Fatal("expected error when URL has no database name")
		}
		if IsUnavailable(err) {
			t.Fatal("IsUnavailable should be false for missing name error")
		}
	})
}

// TestIsUnavailable checks that IsUnavailable correctly identifies
// connection-related errors and does not flag other errors.
func TestIsUnavailable(t *testing.T) {
	// Connection-like error
	connErr := errors.New("dial tcp: connect: connection refused")
	if !IsUnavailable(connErr) {
		t.Fatal("IsUnavailable should be true for connection errors")
	}

	// Non-connection error
	otherErr := errors.New("some other error")
	if IsUnavailable(otherErr) {
		t.Fatal("IsUnavailable should be false for non-connection errors")
	}
}

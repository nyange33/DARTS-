package admincli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func TestResetFromSetsPassword(t *testing.T) {
	url, err := store.TestDatabaseURL()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	unlock, err := st.LockAuth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if err := st.ClearAuth(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", url)
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	var out bytes.Buffer
	if code := ResetFrom(strings.NewReader("correct-horse\n"), &out, -1); code != 0 {
		t.Fatal(code, out.String())
	}
	if strings.Contains(out.String(), "correct-horse") {
		t.Fatal(out.String())
	}
	if _, err := st.CheckAdminPassword(ctx, "correct-horse"); err != nil {
		t.Fatal(err)
	}
}

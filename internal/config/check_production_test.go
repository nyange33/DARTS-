//go:build production

package config

import "testing"

func TestBuiltProductionRequiresPassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "")
	if !passwordRequired() {
		t.Fatal("production build must require a password")
	}
}

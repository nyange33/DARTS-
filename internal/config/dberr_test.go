package config

import (
	"errors"
	"strings"
	"testing"
)

func TestClassifyDBError(t *testing.T) {
	cfg := Config{Host: "127.0.0.1", Port: "5432", Password: "s3cret-value"}
	cases := []struct {
		err  error
		want string
		miss bool
	}{
		{errors.New("password authentication failed for user \"darts\""), "неверный пароль или пользователь", false},
		{errors.New("database \"darts\" does not exist"), "база не найдена", true},
		{errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"), "нет связи с 127.0.0.1:5432", false},
		{errors.New("tls: first record does not look like a TLS handshake"), "ошибка SSL при подключении к базе", false},
	}
	for _, c := range cases {
		got := ClassifyDBError(c.err, cfg)
		if got.Reason != c.want || got.MissingDB != c.miss {
			t.Fatalf("%v -> %+v", c.err, got)
		}
		if strings.Contains(got.Reason, "s3cret-value") {
			t.Fatal(got.Reason)
		}
	}
}

func TestSSLModeLocalHostDisable(t *testing.T) {
	cfg := Config{Host: "localhost", Env: "production"}
	if sslMode(cfg) != "disable" {
		t.Fatal(sslMode(cfg))
	}
	if got := HostFallbacks("localhost"); len(got) < 2 || got[0] != "127.0.0.1" {
		t.Fatal(got)
	}
}

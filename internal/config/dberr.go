package config

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// DBProblem — понятная причина для красной полосы. Пароля в тексте нет.
type DBProblem struct {
	Reason    string
	MissingDB bool
}

func ClassifyDBError(err error, cfg Config) DBProblem {
	if err == nil {
		return DBProblem{}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "28P01", "28000":
			return DBProblem{Reason: "неверный пароль или пользователь"}
		case "3D000":
			return DBProblem{Reason: "база не найдена", MissingDB: true}
		}
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "password authentication failed"), strings.Contains(msg, "28p01"):
		return DBProblem{Reason: "неверный пароль или пользователь"}
	case strings.Contains(msg, "does not exist") && strings.Contains(msg, "database"):
		return DBProblem{Reason: "база не найдена", MissingDB: true}
	case strings.Contains(msg, "tls"), strings.Contains(msg, "ssl"), strings.Contains(msg, "certificate"):
		return DBProblem{Reason: "ошибка SSL при подключении к базе"}
	case timeoutError(err) || strings.Contains(msg, "timeout") || strings.Contains(msg, "i/o timeout"):
		return DBProblem{Reason: fmt.Sprintf("нет связи с %s:%s", cfg.Host, cfg.Port)}
	case strings.Contains(msg, "connection refused"), strings.Contains(msg, "dial tcp"), strings.Contains(msg, "no such host"), strings.Contains(msg, "failed to connect"):
		return DBProblem{Reason: fmt.Sprintf("нет связи с %s:%s", cfg.Host, cfg.Port)}
	}
	if msg != "" && !looksLikeDriver(msg) {
		return DBProblem{Reason: redactSecrets(strings.TrimSpace(err.Error()), cfg)}
	}
	return DBProblem{Reason: fmt.Sprintf("нет связи с %s:%s", cfg.Host, cfg.Port)}
}

func timeoutError(err error) bool {
	var n net.Error
	return errors.As(err, &n) && n.Timeout()
}

func LocalDBHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// HostFallbacks: localhost на Windows часто сначала идёт в ::1, а Postgres слушает 127.0.0.1.
func HostFallbacks(host string) []string {
	h := strings.TrimSpace(host)
	if strings.EqualFold(h, "localhost") {
		return []string{"127.0.0.1", "::1", "localhost"}
	}
	if h == "" {
		return []string{"127.0.0.1"}
	}
	return []string{h}
}

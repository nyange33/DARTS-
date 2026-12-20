package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nyange33/darts/internal/config"
)

var dbNameOK = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// CreateDatabase создаёт базу из настроек, подключаясь к служебной базе postgres.
func CreateDatabase(cfg config.Config) error {
	name := cfg.Name
	if !dbNameOK.MatchString(name) {
		return fmt.Errorf("имя базы может содержать только латиницу, цифры и _")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var last error
	for _, host := range config.HostFallbacks(cfg.Host) {
		admin := cfg
		admin.Name = "postgres"
		admin.DatabaseURL = ""
		conn, err := pgx.Connect(ctx, config.DatabaseURLFor(admin, host))
		if err != nil {
			last = err
			continue
		}
		_, err = conn.Exec(ctx, `CREATE DATABASE `+pgx.Identifier{name}.Sanitize())
		_ = conn.Close(ctx)
		if err != nil {
			var pgErr *pgconn.PgError
			if errorsAsDuplicate(err, &pgErr) {
				return nil
			}
			return err
		}
		return nil
	}
	if last == nil {
		last = fmt.Errorf("нет связи с базой")
	}
	return last
}

func errorsAsDuplicate(err error, pgErr **pgconn.PgError) bool {
	if err == nil {
		return false
	}
	if pgconnErr, ok := err.(*pgconn.PgError); ok {
		*pgErr = pgconnErr
		return pgconnErr.Code == "42P04"
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already exists") || strings.Contains(msg, "42p04")
}

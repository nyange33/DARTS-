package config

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Config — подключение к базе и адрес, на котором открывается окно.
// Значения берутся из config.env, переменные окружения их перекрывают.
type Config struct {
	User           string
	Password       string
	Name           string
	Host           string
	Port           string
	Addr           string
	DataDir        string
	DatabaseURL    string
	TrustedProxies string
}

func Load() Config {
	cfg := Config{
		User:    "darts",
		Name:    "darts",
		Host:    "127.0.0.1",
		Port:    "5432",
		Addr:    "127.0.0.1:8741",
		DataDir: "data",
	}
	if path := find(); path != "" {
		apply(parse(path), &cfg)
	}
	apply(environ(), &cfg)
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = urlFor(cfg)
	}
	return cfg
}

func urlFor(cfg Config) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.User, cfg.Password),
		Host:     net.JoinHostPort(cfg.Host, cfg.Port),
		Path:     "/" + cfg.Name,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

func find() string {
	if path := strings.TrimSpace(os.Getenv("DARTS_CONFIG")); path != "" {
		return path
	}
	if exe, err := os.Executable(); err == nil {
		path := filepath.Join(filepath.Dir(exe), "config.env")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for i := 0; i < 6; i++ {
		path := filepath.Join(dir, "config.env")
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func parse(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = unquote(strings.TrimSpace(val))
	}
	return out
}

func environ() map[string]string {
	keys := []string{
		"DATABASE_URL", "POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB",
		"DB_HOST", "DB_PORT", "ADDR", "PORT", "DATA_DIR", "TRUSTED_PROXIES",
	}
	out := map[string]string{}
	for _, key := range keys {
		if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
			out[key] = v
		}
	}
	return out
}

func apply(vals map[string]string, cfg *Config) {
	set := func(key string, dest *string) {
		if v, ok := vals[key]; ok {
			*dest = v
		}
	}
	set("DATABASE_URL", &cfg.DatabaseURL)
	set("POSTGRES_USER", &cfg.User)
	set("POSTGRES_PASSWORD", &cfg.Password)
	set("POSTGRES_DB", &cfg.Name)
	set("DB_HOST", &cfg.Host)
	set("DB_PORT", &cfg.Port)
	set("ADDR", &cfg.Addr)
	set("DATA_DIR", &cfg.DataDir)
	set("TRUSTED_PROXIES", &cfg.TrustedProxies)
	if cfg.Addr == "" || (vals["PORT"] != "" && vals["ADDR"] == "") {
		if port := vals["PORT"]; port != "" {
			cfg.Addr = "0.0.0.0:" + port
		}
	}
}

// Validate останавливает рабочий запуск без пароля базы.
// Локальная сборка пароль не требует: его задают в config.env по образцу.
func (c Config) Validate() error {
	if !passwordRequired() || c.hasPassword() {
		return nil
	}
	return errors.New("не задан пароль базы: укажите POSTGRES_PASSWORD в config.env или в окружении, либо пароль в DATABASE_URL")
}

func (c Config) hasPassword() bool {
	if strings.TrimSpace(c.Password) != "" {
		return true
	}
	raw := strings.TrimSpace(c.DatabaseURL)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return false
	}
	pw, ok := u.User.Password()
	return ok && strings.TrimSpace(pw) != ""
}

func passwordRequired() bool {
	if builtProduction {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DARTS_ENV"))) {
	case "production", "prod":
		return true
	default:
		return false
	}
}

// ConnectionErrorText — текст окна или журнала при ошибке старта. Пароль в него не попадает.
func ConnectionErrorText(err error, cfg Config) string {
	detail := ""
	if err != nil {
		detail = redactSecrets(err.Error(), cfg)
	}
	return fmt.Sprintf("Не удалось открыть базу.\n\n%s\n\nПроверь config.env рядом с программой.\nПользователь %s, база %s, адрес %s, порт %s.",
		detail, cfg.User, cfg.Name, cfg.Host, cfg.Port)
}

var (
	urlPassword = regexp.MustCompile(`(?i)(://[^/\s:@]+:)[^@\s/]+@`)
	kvPassword  = regexp.MustCompile(`(?i)(password\s*[=:]\s*)('[^']*'|"[^"]*"|\S+)`)
)

func redactSecrets(msg string, cfg Config) string {
	if cfg.DatabaseURL != "" {
		msg = strings.ReplaceAll(msg, cfg.DatabaseURL, "postgres://••••")
	}
	seen := map[string]bool{}
	for _, secret := range []string{cfg.Password, passwordInURL(cfg.DatabaseURL)} {
		if secret == "" || seen[secret] {
			continue
		}
		seen[secret] = true
		msg = strings.ReplaceAll(msg, secret, "••••")
	}
	msg = urlPassword.ReplaceAllString(msg, "${1}••••@")
	msg = kvPassword.ReplaceAllString(msg, "${1}••••")
	return msg
}

func passwordInURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User == nil {
		return ""
	}
	pw, ok := u.User.Password()
	if !ok {
		return ""
	}
	return pw
}

func unquote(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

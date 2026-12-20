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
	"sort"
	"strings"

	"github.com/nyange33/darts/internal/auth"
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
	Env            string
	ServerURL      string
	AdminPassword  string
	CompanyName    string
	CompanyAddress string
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
	if strings.TrimSpace(cfg.Env) == "" {
		cfg.Env = "local"
	}
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = urlFor(cfg)
	}
	if strings.TrimSpace(cfg.ServerURL) == "" {
		cfg.ServerURL = "http://127.0.0.1:8741"
	}
	cfg.DataDir = absDataDir(cfg.DataDir)
	return cfg
}

func absDataDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "data"
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), dir)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func urlFor(cfg Config) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.User, cfg.Password),
		Host:     net.JoinHostPort(cfg.Host, cfg.Port),
		Path:     "/" + cfg.Name,
		RawQuery: "sslmode=" + sslMode(cfg),
	}
	return u.String()
}

// sslMode: локальная база без TLS. На сервере сначала пробуем TLS.
func sslMode(cfg Config) string {
	if LocalDBHost(cfg.Host) {
		return "disable"
	}
	if cfg.Production() {
		return "prefer"
	}
	return "disable"
}

// DatabaseURLFor собирает адрес Postgres для конкретного хоста.
func DatabaseURLFor(cfg Config, host string) string {
	next := cfg
	next.Host = host
	next.DatabaseURL = ""
	return urlFor(next)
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
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := decodeConfigBytes(raw)
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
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

// Path — файл config.env: переменная DARTS_CONFIG, иначе рядом с программой, иначе в каталоге запуска.
func Path() string {
	if path := find(); path != "" {
		return path
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "config.env")
	}
	return "config.env"
}

// LocalServerURL — окно ходит на этот же компьютер, значит нужна местная база.
func LocalServerURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return true
	}
	host := strings.ToLower(u.Hostname())
	return host == "" || host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// BannerReason — короткая причина для красной полосы. Пароля в тексте нет.
func BannerReason(err error, cfg Config) string {
	return ClassifyDBError(err, cfg).Reason
}

func looksLikeDriver(msg string) bool {
	low := strings.ToLower(msg)
	for _, part := range []string{"password=", "postgres://", "failed to connect", "dial tcp", "connection refused", "sqlstate"} {
		if strings.Contains(low, part) {
			return true
		}
	}
	return false
}

func environ() map[string]string {
	keys := []string{
		"DATABASE_URL", "POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB",
		"DB_HOST", "DB_PORT", "ADDR", "PORT", "DATA_DIR", "TRUSTED_PROXIES",
		"DARTS_ENV", "SERVER_URL", "DARTS_ADMIN_PASSWORD",
		"COMPANY_NAME", "COMPANY_ADDRESS",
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
	set("DARTS_ENV", &cfg.Env)
	set("SERVER_URL", &cfg.ServerURL)
	set("DARTS_ADMIN_PASSWORD", &cfg.AdminPassword)
	set("COMPANY_NAME", &cfg.CompanyName)
	set("COMPANY_ADDRESS", &cfg.CompanyAddress)
	if cfg.Addr == "" || (vals["PORT"] != "" && vals["ADDR"] == "") {
		if port := vals["PORT"]; port != "" {
			cfg.Addr = "0.0.0.0:" + port
		}
	}
}

// Validate останавливает рабочий запуск без пароля базы.
// Локальная сборка пароль не требует: его задают в config.env по образцу.
func (c Config) Validate() error {
	if (passwordRequired() || c.Production()) && (auth.IsPlaceholder(c.Password) || auth.IsPlaceholder(passwordInURL(c.DatabaseURL))) {
		return errors.New("пароль базы — известная заглушка: замените POSTGRES_PASSWORD")
	}
	if c.hasPassword() || (!passwordRequired() && !c.Production()) {
		return nil
	}
	return errors.New("не задан пароль базы: укажите POSTGRES_PASSWORD в config.env или в окружении, либо пароль в DATABASE_URL")
}

func (c Config) Production() bool {
	switch strings.ToLower(strings.TrimSpace(c.Env)) {
	case "production", "prod":
		return true
	default:
		return false
	}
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

// ConnectionErrorText — текст окна или журнала при ошибке старта.
// Сырой текст драйвера туда не входит: в нём бывает пароль.
func ConnectionErrorText(_ error, cfg Config) string {
	return fmt.Sprintf("Не удалось открыть базу.\n\nПроверь config.env рядом с программой.\nПользователь %s, база %s, адрес %s, порт %s.",
		cfg.User, cfg.Name, cfg.Host, cfg.Port)
}

var (
	// До последнего @ перед хостом: пароль с @ иначе обрезается на первом.
	userinfoPassword = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\s]*@`)
	kvPassword       = regexp.MustCompile(`(?i)(password\s*[=:]\s*)('[^']*'|"[^"]*"|\S+)`)
)

func redactSecrets(msg string, cfg Config) string {
	msg = userinfoPassword.ReplaceAllString(msg, "${1}••••@")
	msg = kvPassword.ReplaceAllString(msg, "${1}••••")
	done := map[string]bool{}
	for _, secret := range []string{cfg.Password, cfg.AdminPassword, passwordInURL(cfg.DatabaseURL)} {
		if len(secret) < 4 || done[secret] {
			continue
		}
		done[secret] = true
		for _, form := range passwordForms(secret) {
			if form != "" {
				msg = strings.ReplaceAll(msg, form, "••••")
			}
		}
	}
	return msg
}

func passwordForms(secret string) []string {
	userinfo := url.UserPassword("user", secret).String()
	_, encoded, _ := strings.Cut(userinfo, ":")
	forms := []string{secret, url.QueryEscape(secret), url.PathEscape(secret), encoded}
	out := make([]string, 0, len(forms)*2)
	seen := map[string]bool{}
	for _, form := range forms {
		for _, v := range []string{form, strings.ToLower(form)} {
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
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

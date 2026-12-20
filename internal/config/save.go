package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ConnSettings — поля окна «Настройки подключения» и мастера установки.
type ConnSettings struct {
	Host      string `json:"host"`
	Port      string `json:"port"`
	User      string `json:"user"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	ServerURL string `json:"serverUrl"`
}

func decodeConfigBytes(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		u16 := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			u16 = append(u16, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		return string(utf16.Decode(u16))
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	return string(raw)
}

func quoteValue(v string) string {
	if v == "" {
		return ""
	}
	if strings.ContainsAny(v, " \t#\"'") || strings.Contains(v, "=") {
		if !strings.Contains(v, `"`) {
			return `"` + v + `"`
		}
	}
	return v
}

// SaveConnection пишет host/port/user/password/db/SERVER_URL в config.env и сохраняет остальные строки.
func SaveConnection(s ConnSettings) error {
	path := Path()
	s.Host = strings.TrimSpace(s.Host)
	s.Port = strings.TrimSpace(s.Port)
	s.User = strings.TrimSpace(s.User)
	s.Name = strings.TrimSpace(s.Name)
	s.ServerURL = strings.TrimSpace(s.ServerURL)
	if s.Host == "" {
		s.Host = "127.0.0.1"
	}
	if s.Port == "" {
		s.Port = "5432"
	}
	if s.User == "" {
		s.User = "darts"
	}
	if s.Name == "" {
		s.Name = "darts"
	}
	want := map[string]string{
		"DB_HOST":           s.Host,
		"DB_PORT":           s.Port,
		"POSTGRES_USER":     s.User,
		"POSTGRES_PASSWORD": s.Password,
		"POSTGRES_DB":       s.Name,
		"SERVER_URL":        s.ServerURL,
	}
	return writeKeys(path, want)
}

func writeKeys(path string, want map[string]string) error {
	var lines []string
	if raw, err := os.ReadFile(path); err == nil {
		text := decodeConfigBytes(raw)
		sc := bufio.NewScanner(strings.NewReader(text))
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
	}
	seen := map[string]bool{}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		key, _, ok := strings.Cut(trim, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val, hit := want[key]
		if !hit {
			continue
		}
		lines[i] = key + "=" + quoteValue(val)
		seen[key] = true
	}
	order := []string{"POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB", "DB_HOST", "DB_PORT", "SERVER_URL"}
	for _, key := range order {
		if seen[key] {
			continue
		}
		if _, ok := want[key]; !ok {
			continue
		}
		lines = append(lines, key+"="+quoteValue(want[key]))
	}
	body := strings.Join(lines, "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return fmt.Errorf("не удалось записать config.env")
	}
	return nil
}

// CurrentConnection читает настройки для окна. Пароль отдаётся форме, в журнал не пишется.
func CurrentConnection() ConnSettings {
	cfg := Load()
	return ConnSettings{
		Host:      cfg.Host,
		Port:      cfg.Port,
		User:      cfg.User,
		Password:  cfg.Password,
		Name:      cfg.Name,
		ServerURL: cfg.ServerURL,
	}
}

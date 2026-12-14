package color

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse принимает только #RRGGBB и отвергает слишком светлый цвет,
// на котором пропадает белая подпись кнопки.
func Parse(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", fmt.Errorf("нужен цвет вида #2F6FED")
	}
	for _, c := range s[1:] {
		if !isHex(c) {
			return "", fmt.Errorf("нужен цвет вида #2F6FED")
		}
	}
	r, _ := strconv.ParseInt(s[1:3], 16, 0)
	g, _ := strconv.ParseInt(s[3:5], 16, 0)
	b, _ := strconv.ParseInt(s[5:7], 16, 0)
	bright := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
	if bright > 210 {
		return "", fmt.Errorf("слишком светлый цвет, кнопки пропадут")
	}
	return strings.ToUpper(s), nil
}

func isHex(c rune) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

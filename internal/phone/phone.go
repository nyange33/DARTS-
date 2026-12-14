package phone

import (
	"fmt"
	"unicode"
)

// Normalize приводит телефон к 10 цифрам без кода страны.
// 8 900… и +7 900… с теми же десятью цифрами — один номер.
func Normalize(raw string) (string, error) {
	digits := make([]rune, 0, 11)
	for _, r := range raw {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}
	s := string(digits)
	switch {
	case len(s) == 11 && (s[0] == '7' || s[0] == '8'):
		s = s[1:]
	case len(s) == 10:
	default:
		return "", fmt.Errorf("нужен телефон из 10 цифр")
	}
	return s, nil
}

// Display показывает номер как +7 (900) 123-45-67.
func Display(digits10 string) string {
	if len(digits10) != 10 {
		return digits10
	}
	return fmt.Sprintf("+7 (%s) %s-%s-%s", digits10[0:3], digits10[3:6], digits10[6:8], digits10[8:10])
}

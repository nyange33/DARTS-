package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPhoneSearchDigitsExtra(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// Full numbers with various separators
		{"plus7 spaces", "+7 918 123 45 67", "9181234567"},
		{"plus7 dashes", "+7-918-123-45-67", "9181234567"},
		{"plus7 brackets", "+7 (918) 123-45-67", "9181234567"},
		{"plus7 dots", "+7.918.123.45.67", "9181234567"},
		{"8 spaces", "8 918 123 45 67", "9181234567"},
		{"8 dashes", "8-918-123-45-67", "9181234567"},
		{"8 brackets", "8 (918) 123-45-67", "9181234567"},
		{"8 dots", "8.918.123.45.67", "9181234567"},
		{"7 no plus full", "7 918 123 45 67", "9181234567"},

		// Partial prefixes
		{"plus7 partial spaces", "+7 918", "918"},
		{"plus7 partial dashes", "+7-918", "918"},
		{"plus7 partial brackets", "+7 (918)", "918"},
		{"plus7 partial dots", "+7.918", "918"},
		{"8 partial spaces", "8 918", "918"},
		{"8 partial dashes", "8-918", "918"},
		{"8 partial brackets", "8(918)", "918"},
		{"8 partial dots", "8.918", "918"},
		{"7 partial no plus", "7 918", "7918"},
		{"7 partial no plus dashes", "7-918", "7918"},
		{"7 partial no plus brackets", "7(918)", "7918"},
		{"7 partial no plus dots", "7.918", "7918"},

		// 11-digit numbers starting with other digits
		{"11 digits start 1", "19181234567", "19181234567"},
		{"11 digits start 2", "29181234567", "29181234567"},
		{"11 digits start 9", "99181234567", "99181234567"},

		// 6-digit order numbers
		{"6 digits plain", "123456", "123456"},
		{"6 digits start 7", "712345", "712345"},
		{"6 digits start 8", "812345", "812345"},
		{"6 digits with hash", "#123456", "123456"},
		{"6 digits with spaces", "123 456", "123456"},
		{"6 digits start 7 with hash", "#712345", "712345"},
		{"6 digits start 8 with spaces", "812 345", "812345"},
		{"6 digits with leading plus", "+123456", "123456"},
		{"6 digits start 7 with leading plus", "+712345", "12345"}, // "+" = признак кода страны, срезается
		{"6 digits start 8 with leading plus", "+812345", "12345"}, // "+" = признак кода страны, срезается

		// Empty / no-digit queries
		{"empty string", "", ""},
		{"spaces only", "   ", ""},
		{"letters only", "abc", ""},
		{"mixed letters no digits", "abc def", ""},

		// Letters mixed with digits
		{"letters and full phone", "tel +7 918 123 45 67", "9181234567"},
		{"letters and partial phone", "call 8 918", "8918"}, // запрос не начинается с 8 или +, код не срезается
		{"letters and 7 no plus", "call 7 918", "7918"},
		{"letters and 6 digit order", "order #123456", "123456"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := phoneSearchDigits(tc.in)
			if got != tc.want {
				t.Errorf("phoneSearchDigits(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestListFindsPhoneAndOrderNumberFormats(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	// Generate unique phone digits and order number
	phoneDigits := fmt.Sprintf("918%07d", time.Now().UnixNano()%10_000_000)

	// Create an order with a specific phone
	prettyPhone := fmt.Sprintf("+7 %s %s-%s-%s", phoneDigits[0:3], phoneDigits[3:6], phoneDigits[6:8], phoneDigits[8:10])
	order, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Extra Edge Case",
		Phone:      prettyPhone,
		Model:      "Test Model " + phoneDigits,
		Fault:      "test fault",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Test various phone formats
	phoneQueries := []string{
		prettyPhone,
		"8 " + phoneDigits,
		"7" + phoneDigits,
		"+7 " + phoneDigits[:3],
		"8-918",
		"+7 (918)",
	}

	for _, q := range phoneQueries {
		t.Run("phone_"+q, func(t *testing.T) {
			res, err := s.List(ctx, q, "", "", 20, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !hasOrder(res.Orders, order.ID) {
				t.Errorf("query %q did not find order %s (phone digits %s, matched %d)", q, order.Number, phoneDigits, res.Matched)
			}
		})
	}

	// Test order number formats (6-digit numbers starting with 8)
	// Note: The order number is auto-generated, so we can't control it directly.
	// Instead, we test that searching by the actual order number works.
	orderNumQueries := []string{
		order.Number,
		"#" + order.Number,
		strings.Replace(order.Number, "", " ", 1), // Insert space after first char
	}

	for _, q := range orderNumQueries {
		t.Run("order_"+q, func(t *testing.T) {
			res, err := s.List(ctx, q, "", "", 20, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !hasOrder(res.Orders, order.ID) {
				t.Errorf("query %q did not find order %s (matched %d)", q, order.Number, res.Matched)
			}
		})
	}
}

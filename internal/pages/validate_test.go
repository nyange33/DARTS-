package pages

import (
	"encoding/json"
	"strings"
	"testing"
)

func raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func block(typ string, data any) Block {
	return Block{ID: "11111111-1111-1111-1111-111111111111", Type: typ, Data: raw(data)}
}

func TestValidateKnownBlocks(t *testing.T) {
	ok := []Block{
		block("hero", map[string]any{"title": "Ремонт", "subtitle": "За день", "buttonText": "Статус", "buttonHref": "/status", "bgColor": "#0F766E"}),
		{ID: "22222222-2222-2222-2222-222222222222", Type: "text", Data: raw(map[string]any{"title": "О нас", "body": "Чиним телефоны."})},
		{ID: "33333333-3333-3333-3333-333333333333", Type: "pricelist", Data: raw(map[string]any{"title": "Прайс", "rows": []map[string]string{{"name": "Диагностика", "price": "500 ₽"}}})},
		{ID: "44444444-4444-4444-4444-444444444444", Type: "faq", Data: raw(map[string]any{"title": "Вопросы", "items": []map[string]string{{"q": "Срок?", "a": "Обычно день."}}})},
		{ID: "55555555-5555-5555-5555-555555555555", Type: "contacts", Data: raw(map[string]any{"title": "Контакты", "address": "ул. Ленина, 12", "hours": "10–19"})},
		{ID: "66666666-6666-6666-6666-666666666666", Type: "gallery", Data: raw(map[string]any{"title": "Зал", "images": []map[string]string{{"url": "/uploads/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.jpg", "alt": "Зал"}}})},
		{ID: "77777777-7777-7777-7777-777777777777", Type: "image", Data: raw(map[string]any{"url": "/uploads/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb.png"})},
		{ID: "88888888-8888-8888-8888-888888888888", Type: "services", Data: raw(map[string]any{"title": "Услуги", "items": []map[string]string{{"title": "Экраны", "text": "Замена стекла"}}})},
		{ID: "99999999-9999-9999-9999-999999999999", Type: "masters", Data: raw(map[string]any{"title": "Лучшие мастера", "limit": 5, "enabled": true})},
	}
	if err := ValidateBlocks(ok); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsBadBlocks(t *testing.T) {
	cases := []struct {
		name string
		b    Block
		want string
	}{
		{"unknown", block("html", map[string]any{"body": "x"}), "неизвестный"},
		{"empty hero", block("hero", map[string]any{"title": ""}), "заголовок"},
		{"bad color", block("hero", map[string]any{"title": "A", "bgColor": "teal"}), "цвет"},
		{"foreign image", block("image", map[string]any{"url": "https://evil.example/a.jpg"}), "загрузок"},
		{"dotdot", block("image", map[string]any{"url": "/uploads/../secret.jpg"}), "некорректный"},
		{"js href", block("hero", map[string]any{"title": "A", "buttonHref": "javascript:alert(1)"}), "ссылка"},
		{"empty text", block("text", map[string]any{"body": "  "}), "текст"},
		{"price missing", block("pricelist", map[string]any{"title": "Прайс", "rows": []map[string]string{{"name": "A"}}}), "цена"},
	}
	for _, tc := range cases {
		err := ValidateBlocks([]Block{tc.b})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	dup := []Block{
		block("text", map[string]any{"body": "один"}),
		block("text", map[string]any{"body": "два"}),
	}
	if err := ValidateBlocks(dup); err == nil || !strings.Contains(err.Error(), "повторный") {
		t.Fatalf("dup: %v", err)
	}
}

func TestValidateChrome(t *testing.T) {
	ok := Chrome{
		Nav:   []NavItem{{Label: "Главная", Href: "/"}, {Label: "О нас", Href: "/about"}},
		Phone: "+7 900 000-00-00",
		Hours: "Пн–Сб 10:00–19:00",
		Footer: Footer{
			Note: "Сервисный центр",
			Columns: []FooterColumn{{
				Title: "Покупателям",
				Links: []FooterLink{{Label: "Статус заказа", Href: "/status"}},
			}},
		},
	}
	if err := ValidateChrome(ok); err != nil {
		t.Fatal(err)
	}
	bad := ok
	bad.Nav = nil
	if err := ValidateChrome(bad); err == nil {
		t.Fatal("empty nav accepted")
	}
	bad = ok
	bad.Nav = []NavItem{{Label: "X", Href: "http://insecure.example"}}
	if err := ValidateChrome(bad); err == nil {
		t.Fatal("http href accepted")
	}
}

func TestParseBlocksJSON(t *testing.T) {
	_, err := ParseBlocks(json.RawMessage(`{"type":"text"}`))
	if err == nil {
		t.Fatal("object accepted")
	}
	_, err = ParseBlocks(json.RawMessage(`[]`))
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidSlug(t *testing.T) {
	if !ValidSlug("home") || !ValidSlug("price-lists") {
		t.Fatal("good slug rejected")
	}
	if ValidSlug("Home") || ValidSlug("../x") || ValidSlug("") {
		t.Fatal("bad slug accepted")
	}
}

package pages

import "encoding/json"

func id(page byte, n byte) string {
	return "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaa" + string([]byte{page, '0' + n})
}

func must(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// DefaultChrome — меню и подвал свежей установки.
func DefaultChrome() Chrome {
	return Chrome{
		Nav: []NavItem{
			{Label: "Главная", Href: "/"},
			{Label: "О нас", Href: "/about"},
			{Label: "Прайс-листы", Href: "/prices"},
		},
		Phone: "+7 900 000-00-00",
		Hours: "Пн–Сб 10:00–19:00",
		Footer: Footer{
			Note: "Сервисный центр. Статус ремонта можно проверить по номеру заказа.",
			Columns: []FooterColumn{
				{Title: "Покупателям", Links: []FooterLink{
					{Label: "Проверить заказ", Href: "/status"},
					{Label: "Прайс-листы", Href: "/prices"},
					{Label: "Частые вопросы", Href: "/#faq"},
				}},
				{Title: "Сервис", Links: []FooterLink{
					{Label: "О мастерской", Href: "/about"},
					{Label: "Как проходит ремонт", Href: "/about"},
					{Label: "Гарантия", Href: "/about"},
				}},
				{Title: "Мастерская", Links: []FooterLink{
					{Label: "Контакты", Href: "/#contacts"},
					{Label: "Написать в чат", Href: "/#chat"},
				}},
			},
		},
	}
}

type SeedPage struct {
	Slug   string
	Title  string
	Blocks []Block
}

func DefaultPages() []SeedPage {
	return []SeedPage{
		{Slug: "home", Title: "Главная", Blocks: homeBlocks()},
		{Slug: "about", Title: "О нас", Blocks: aboutBlocks()},
		{Slug: "prices", Title: "Прайс-листы", Blocks: priceBlocks()},
	}
}

func homeBlocks() []Block {
	return []Block{
		{ID: id('a', 1), Type: "hero", Data: must(map[string]any{
			"title":      "Ремонт телефонов и ноутбуков",
			"subtitle":   "Принимаем устройство, называем цену до работы и пишем, когда можно забирать.",
			"buttonText": "Проверить заказ", "buttonHref": "/status", "bgColor": "#0F766E",
		})},
		{ID: id('a', 2), Type: "services", Data: must(map[string]any{
			"title": "Что чиним",
			"items": []map[string]string{
				{"title": "Смартфоны", "text": "Экран, батарея, разъём зарядки, залитие."},
				{"title": "Ноутбуки", "text": "Чистка, клавиатура, матрица, не включается."},
				{"title": "Планшеты", "text": "Стекло, аккумулятор, разъёмы."},
			},
		})},
		{ID: id('a', 3), Type: "text", Data: must(map[string]any{
			"title": "Как узнать статус",
			"body":  "Номер заказа на квитанции — шесть цифр. Введите его на странице проверки: там шаг ремонта, ориентир цены и чат с мастером.",
		})},
		{ID: id('a', 4), Type: "gallery", Data: must(map[string]any{"title": "Мастерская", "images": []any{}})},
		{ID: id('a', 5), Type: "faq", Data: must(map[string]any{
			"title": "Частые вопросы",
			"items": []map[string]string{
				{"q": "Когда будет готова цена?", "a": "После диагностики. Пока статус «Диагностика», цену можно подтвердить на странице заказа."},
				{"q": "Можно отказаться от ремонта?", "a": "Да, пока статус «Диагностика». После подтверждения цены работа уже идёт."},
				{"q": "Как забрать устройство?", "a": "Когда статус станет «Готов», в чат придёт сообщение. Адрес мастерской указан ниже."},
			},
		})},
		{ID: id('a', 6), Type: "contacts", Data: must(map[string]any{
			"title": "Контакты", "address": "", "phone": "",
			"hours": "", "showMap": true,
		})},
	}
}

func aboutBlocks() []Block {
	return []Block{
		{ID: id('b', 1), Type: "hero", Data: must(map[string]any{
			"title":      "О мастерской",
			"subtitle":   "Одна точка приёма, понятные статусы и цена до начала ремонта.",
			"buttonText": "Смотреть прайс", "buttonHref": "/prices", "bgColor": "#0F766E",
		})},
		{ID: id('b', 2), Type: "text", Data: must(map[string]any{
			"title": "Как мы работаем",
			"body":  "Принимаем устройство, записываем неисправность и выдаём квитанцию с номером. После осмотра называем сумму диагностики и ремонта. В работу берём после вашего подтверждения. Когда всё готово, пишем в чат заказа.",
		})},
		{ID: id('b', 3), Type: "text", Data: must(map[string]any{
			"title": "Гарантия",
			"body":  "На выполненную работу действует гарантия мастерской. Срок и условия мастер называет вместе с ценой, до начала ремонта.",
		})},
		{ID: id('b', 4), Type: "faq", Data: must(map[string]any{
			"title": "Перед визитом",
			"items": []map[string]string{
				{"q": "Нужна ли запись?", "a": "Нет, можно прийти в часы работы. Если устройство срочное, напишите в чат на сайте."},
				{"q": "Что взять с собой?", "a": "Само устройство и зарядку, если она относится к неисправности."},
			},
		})},
	}
}

func priceBlocks() []Block {
	return []Block{
		{ID: id('c', 1), Type: "hero", Data: must(map[string]any{
			"title":      "Прайс-листы",
			"subtitle":   "Ориентир по популярным работам. Точную сумму мастер называет после диагностики.",
			"buttonText": "Проверить заказ", "buttonHref": "/status", "bgColor": "#0F766E",
		})},
		{ID: id('c', 2), Type: "pricelist", Data: must(map[string]any{
			"title": "Смартфоны",
			"rows": []map[string]string{
				{"name": "Диагностика", "price": "500 ₽", "note": "Бесплатно при согласии на ремонт"},
				{"name": "Замена стекла / дисплея", "price": "от 2 500 ₽", "note": "Цена зависит от модели"},
				{"name": "Замена аккумулятора", "price": "от 1 800 ₽", "note": ""},
				{"name": "Чистка после залития", "price": "от 1 500 ₽", "note": ""},
			},
		})},
		{ID: id('c', 3), Type: "pricelist", Data: must(map[string]any{
			"title": "Ноутбуки",
			"rows": []map[string]string{
				{"name": "Диагностика", "price": "700 ₽", "note": ""},
				{"name": "Чистка и замена термопасты", "price": "от 2 000 ₽", "note": ""},
				{"name": "Замена клавиатуры", "price": "от 2 500 ₽", "note": ""},
				{"name": "Замена матрицы", "price": "от 4 500 ₽", "note": "Цена зависит от модели"},
			},
		})},
		{ID: id('c', 4), Type: "text", Data: must(map[string]any{
			"title": "Почему цена может измениться",
			"body":  "В прайсе указан ориентир. После осмотра мастер называет точную сумму диагностики и ремонта. Пока статус «Диагностика», вы подтверждаете цену на странице заказа.",
		})},
	}
}

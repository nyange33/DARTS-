package pages

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaxBlocks     = 40
	MaxTitle      = 120
	MaxBody       = 8000
	MaxShort      = 200
	MaxRows       = 80
	MaxFAQ        = 30
	MaxGallery    = 24
	MaxServices   = 12
	MaxNav        = 12
	MaxFooterCols = 6
	MaxFooterLink = 12
)

var (
	hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	slugOK   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// Block — один блок страницы. Data проверяется по Type.
type Block struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type NavItem struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

type FooterLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

type FooterColumn struct {
	Title string       `json:"title"`
	Links []FooterLink `json:"links"`
}

type Chrome struct {
	Nav    []NavItem `json:"nav"`
	Footer Footer    `json:"footer"`
	Phone  string    `json:"phone"`
	Hours  string    `json:"hours"`
}

type Footer struct {
	Columns []FooterColumn `json:"columns"`
	Note    string         `json:"note"`
}

func ValidSlug(slug string) bool {
	return slugOK.MatchString(slug) && utf8.RuneCountInString(slug) <= 40
}

func ParseBlocks(raw json.RawMessage) ([]Block, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("нужен список блоков")
	}
	var blocks []Block
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, fmt.Errorf("блоки должны быть JSON-массивом")
	}
	if err := ValidateBlocks(blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

func ValidateBlocks(blocks []Block) error {
	if len(blocks) > MaxBlocks {
		return fmt.Errorf("на странице не больше %d блоков", MaxBlocks)
	}
	seen := map[string]bool{}
	for i, b := range blocks {
		if _, err := uuid.Parse(b.ID); err != nil {
			return fmt.Errorf("блок %d: нужен id", i+1)
		}
		if seen[b.ID] {
			return fmt.Errorf("блок %d: повторный id", i+1)
		}
		seen[b.ID] = true
		if err := validateBlock(b); err != nil {
			return fmt.Errorf("блок %d: %w", i+1, err)
		}
	}
	return nil
}

func validateBlock(b Block) error {
	switch b.Type {
	case "hero":
		var d struct {
			Title      string `json:"title"`
			Subtitle   string `json:"subtitle"`
			ButtonText string `json:"buttonText"`
			ButtonHref string `json:"buttonHref"`
			ImageURL   string `json:"imageUrl"`
			BgColor    string `json:"bgColor"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := need("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if err := optional("подзаголовок", d.Subtitle, MaxBody); err != nil {
			return err
		}
		if err := optional("текст кнопки", d.ButtonText, MaxShort); err != nil {
			return err
		}
		if err := href(d.ButtonHref); err != nil {
			return err
		}
		if err := imageURL(d.ImageURL, false); err != nil {
			return err
		}
		return color(d.BgColor, false)
	case "text":
		var d struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		return need("текст", d.Body, MaxBody)
	case "image":
		var d struct {
			URL     string `json:"url"`
			Alt     string `json:"alt"`
			Caption string `json:"caption"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := imageURL(d.URL, false); err != nil {
			return err
		}
		if err := optional("подпись", d.Alt, MaxShort); err != nil {
			return err
		}
		return optional("описание", d.Caption, MaxShort)
	case "gallery":
		var d struct {
			Title  string `json:"title"`
			Images []struct {
				URL     string `json:"url"`
				Alt     string `json:"alt"`
				Caption string `json:"caption"`
			} `json:"images"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if len(d.Images) > MaxGallery {
			return fmt.Errorf("в галерее не больше %d фото", MaxGallery)
		}
		for _, im := range d.Images {
			if err := imageURL(im.URL, false); err != nil {
				return err
			}
			if err := optional("подпись", im.Alt, MaxShort); err != nil {
				return err
			}
			if err := optional("описание", im.Caption, MaxShort); err != nil {
				return err
			}
		}
		return nil
	case "pricelist":
		var d struct {
			Title string `json:"title"`
			Rows  []struct {
				Name  string `json:"name"`
				Price string `json:"price"`
				Note  string `json:"note"`
			} `json:"rows"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := need("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if len(d.Rows) > MaxRows {
			return fmt.Errorf("в прайсе не больше %d строк", MaxRows)
		}
		for _, row := range d.Rows {
			if err := need("услуга", row.Name, MaxShort); err != nil {
				return err
			}
			if err := need("цена", row.Price, 40); err != nil {
				return err
			}
			if err := optional("примечание", row.Note, MaxShort); err != nil {
				return err
			}
		}
		return nil
	case "contacts":
		var d struct {
			Title   string `json:"title"`
			Address string `json:"address"`
			Phone   string `json:"phone"`
			Hours   string `json:"hours"`
			ShowMap bool   `json:"showMap"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if err := optional("адрес", d.Address, MaxShort); err != nil {
			return err
		}
		if err := optional("телефон", d.Phone, 40); err != nil {
			return err
		}
		return optional("часы", d.Hours, MaxShort)
	case "faq":
		var d struct {
			Title string `json:"title"`
			Items []struct {
				Q string `json:"q"`
				A string `json:"a"`
			} `json:"items"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if len(d.Items) > MaxFAQ {
			return fmt.Errorf("в вопросах не больше %d пунктов", MaxFAQ)
		}
		for _, it := range d.Items {
			if err := need("вопрос", it.Q, MaxShort); err != nil {
				return err
			}
			if err := need("ответ", it.A, MaxBody); err != nil {
				return err
			}
		}
		return nil
	case "services":
		var d struct {
			Title string `json:"title"`
			Items []struct {
				Title string `json:"title"`
				Text  string `json:"text"`
			} `json:"items"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if len(d.Items) > MaxServices {
			return fmt.Errorf("карточек услуг не больше %d", MaxServices)
		}
		for _, it := range d.Items {
			if err := need("название услуги", it.Title, MaxShort); err != nil {
				return err
			}
			if err := optional("описание услуги", it.Text, MaxBody); err != nil {
				return err
			}
		}
		return nil
	case "masters":
		var d struct {
			Title   string `json:"title"`
			Limit   int    `json:"limit"`
			Enabled *bool  `json:"enabled"`
		}
		if err := decode(b.Data, &d); err != nil {
			return err
		}
		if err := optional("заголовок", d.Title, MaxTitle); err != nil {
			return err
		}
		if d.Limit < 0 || d.Limit > 12 {
			return fmt.Errorf("в блоке мастеров от 1 до 12 человек")
		}
		return nil
	default:
		return fmt.Errorf("неизвестный тип блока")
	}
}

func ParseChrome(raw json.RawMessage) (Chrome, error) {
	var c Chrome
	if err := json.Unmarshal(raw, &c); err != nil {
		return Chrome{}, fmt.Errorf("шапка и подвал должны быть JSON-объектом")
	}
	if err := ValidateChrome(c); err != nil {
		return Chrome{}, err
	}
	return c, nil
}

func ValidateChrome(c Chrome) error {
	if len(c.Nav) == 0 || len(c.Nav) > MaxNav {
		return fmt.Errorf("в меню от 1 до %d пунктов", MaxNav)
	}
	for _, item := range c.Nav {
		if err := need("пункт меню", item.Label, 40); err != nil {
			return err
		}
		if err := hrefRequired(item.Href); err != nil {
			return err
		}
	}
	if len(c.Footer.Columns) > MaxFooterCols {
		return fmt.Errorf("в подвале не больше %d колонок", MaxFooterCols)
	}
	for _, col := range c.Footer.Columns {
		if err := need("заголовок колонки", col.Title, 40); err != nil {
			return err
		}
		if len(col.Links) > MaxFooterLink {
			return fmt.Errorf("в колонке не больше %d ссылок", MaxFooterLink)
		}
		for _, link := range col.Links {
			if err := need("ссылка подвала", link.Label, 60); err != nil {
				return err
			}
			if err := hrefRequired(link.Href); err != nil {
				return err
			}
		}
	}
	if err := optional("подпись подвала", c.Footer.Note, MaxBody); err != nil {
		return err
	}
	if err := optional("телефон", c.Phone, 40); err != nil {
		return err
	}
	return optional("часы работы", c.Hours, MaxShort)
}

func decode(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return fmt.Errorf("нет данных блока")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("данные блока повреждены")
	}
	return nil
}

func need(name, value string, max int) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("нужен %s", name)
	}
	if utf8.RuneCountInString(value) > max {
		return fmt.Errorf("%s слишком длинный", name)
	}
	return nil
}

func optional(name, value string, max int) error {
	if utf8.RuneCountInString(strings.TrimSpace(value)) > max {
		return fmt.Errorf("%s слишком длинный", name)
	}
	return nil
}

func imageURL(value string, required bool) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return fmt.Errorf("нужна картинка")
		}
		return nil
	}
	if strings.Contains(value, "..") || strings.ContainsAny(value, " \t\n?#") {
		return fmt.Errorf("некорректный адрес картинки")
	}
	if !strings.HasPrefix(value, "/uploads/") {
		return fmt.Errorf("картинка должна быть из загрузок мастерской")
	}
	return nil
}

func href(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return hrefRequired(value)
}

func hrefRequired(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("нужна ссылка")
	}
	if strings.ContainsAny(value, " \t\n") || strings.Contains(value, "..") {
		return fmt.Errorf("некорректная ссылка")
	}
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
		return nil
	}
	if strings.HasPrefix(value, "https://") {
		return nil
	}
	return fmt.Errorf("ссылка должна начинаться с / или https://")
}

func color(value string, required bool) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return fmt.Errorf("нужен цвет")
		}
		return nil
	}
	if !hexColor.MatchString(value) {
		return fmt.Errorf("цвет только вида #0F766E")
	}
	return nil
}

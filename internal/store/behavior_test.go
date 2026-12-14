package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestPhoneSearchDigits(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"+7 918 123-45-67", "9181234567"},
		{"8 918 123 45 67", "9181234567"},
		{"79181234567", "9181234567"},
		{"9181234567", "9181234567"},
		{"+7 918", "918"},
		{"8 918", "918"},
		{"7 918", "7918"},
		{"104821", "104821"},
		{"812345", "812345"},
		{"+7", "7"},
	}
	for _, tc := range cases {
		if got := phoneSearchDigits(tc.in); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestCheckAmounts(t *testing.T) {
	if err := checkAmounts(0, 0); err != nil {
		t.Fatal(err)
	}
	if err := checkAmounts(-1, 0); err == nil {
		t.Fatal("negative accepted")
	}
	if err := checkAmounts(math.MaxInt32, 0); err != nil {
		t.Fatal(err)
	}
	if err := checkAmounts(math.MaxInt32+1, 1); err == nil {
		t.Fatal("overflow accepted")
	}
}

func TestInvalidID(t *testing.T) {
	if err := checkID("not-a-uuid"); err == nil {
		t.Fatal("expected error")
	}
	s := openTest(t)
	ctx := context.Background()
	_, err := s.OrderByID(ctx, "not-a-uuid", true)
	var input InputError
	if !errors.As(err, &input) {
		t.Fatalf("got %v", err)
	}
	_, err = s.SetPrice(ctx, "not-a-uuid", 1, 1)
	if !errors.As(err, &input) {
		t.Fatalf("set price: %v", err)
	}
	_, err = s.OrderByID(ctx, "00000000-0000-0000-0000-000000000000", true)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing uuid: %v", err)
	}
}

func TestHugeAmountRejected(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	_, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Анна", Phone: "+7 900 111-22-33", Model: "X", Fault: "не включается",
		DiagnosisAmount: math.MaxInt32 + 1,
	})
	var input InputError
	if !errors.As(err, &input) {
		t.Fatalf("got %v", err)
	}
}

func TestShopNameSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	url, err := TestDatabaseURL()
	if err != nil {
		if IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	s, err := Open(ctx, url)
	if err != nil {
		if IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if _, err := s.SaveSettings(ctx, "Поток", "#2F6FED", "ул. Тестовая, 1"); err != nil {
		t.Fatal(err)
	}
	again, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(again.Close)
	st, err := again.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Name != "Поток" {
		t.Fatalf("name reset to %q", st.Name)
	}
}

func TestListFindsPhoneWithCountryCode(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	digits := fmt.Sprintf("918%07d", time.Now().UnixNano()%10_000_000)
	pretty := fmt.Sprintf("+7 %s %s-%s-%s", digits[0:3], digits[3:6], digits[6:8], digits[8:10])
	withEight := "8 " + pretty[len("+7 "):]
	order, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Поиск Телефона", Phone: pretty, Model: "Pixel " + digits, Fault: "экран",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{pretty, withEight, "7" + digits, "+7 " + digits[:3]} {
		res, err := s.List(ctx, q, "", "", 20, 0)
		if err != nil {
			t.Fatal(q, err)
		}
		if !hasOrder(res.Orders, order.ID) {
			t.Fatalf("query %q did not find %s (digits %s, matched %d)", q, order.Number, digits, res.Matched)
		}
	}
}

func TestListPages(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	marker := fmt.Sprintf("page-%d", time.Now().UnixNano())
	var ids []string
	for i := 0; i < 3; i++ {
		o, err := s.CreateOrder(ctx, CreateInput{
			ClientName: "Страница", Phone: fmt.Sprintf("+7 901 000-%02d-%02d", time.Now().UnixNano()%100, i),
			Model: marker, Fault: "пыль",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, o.ID)
	}
	first, err := s.List(ctx, marker, "", "", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if first.Matched != 3 || len(first.Orders) != 1 {
		t.Fatalf("matched %d len %d", first.Matched, len(first.Orders))
	}
	second, err := s.List(ctx, marker, "", "", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Orders) != 1 || second.Orders[0].ID == first.Orders[0].ID {
		t.Fatalf("page2 %+v", second.Orders)
	}
	third, err := s.List(ctx, marker, "", "", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	seen := append(append(first.Orders, second.Orders...), third.Orders...)
	for _, id := range ids {
		if !hasOrder(seen, id) {
			t.Fatalf("order %s missing from pages", id)
		}
	}
}

func TestNewestCoverReplacesPrevious(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	oldLabel := fmt.Sprintf("old-%d", time.Now().UnixNano())
	newLabel := fmt.Sprintf("new-%d", time.Now().UnixNano())
	if err := s.AddImage(ctx, "cover", oldLabel, oldLabel+".png"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := s.AddImage(ctx, "cover", newLabel, newLabel+".png"); err != nil {
		t.Fatal(err)
	}
	images, err := s.Images(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var oldKind, newKind string
	var firstCover string
	for _, im := range images {
		if im.Label == oldLabel {
			oldKind = im.Kind
		}
		if im.Label == newLabel {
			newKind = im.Kind
		}
		if im.Kind == "cover" && firstCover == "" {
			firstCover = im.Label
		}
	}
	if newKind != "cover" || oldKind != "gallery" {
		t.Fatalf("old %q new %q", oldKind, newKind)
	}
	if firstCover != newLabel {
		t.Fatalf("first cover %q", firstCover)
	}
}

func hasOrder(list []Order, id string) bool {
	for _, o := range list {
		if o.ID == id {
			return true
		}
	}
	return false
}

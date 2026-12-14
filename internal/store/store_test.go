package store

import (
	"context"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := OpenTest(context.Background())
	if err != nil {
		if IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestOrderFlow(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	a, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Анна Тест", Phone: "8 (900) 111-22-33", Model: "iPhone 13", Fault: "не включается",
		DiagnosisAmount: 900, RepairAmount: 4000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "Принят" || a.Total != 4900 || len(a.Number) != 6 {
		t.Fatalf("created %+v", a)
	}
	byNumber, err := s.List(ctx, "#"+a.Number, "", "", 10, 0)
	if err != nil || !hasOrder(byNumber.Orders, a.ID) {
		t.Fatal("order number search", err, byNumber.Matched)
	}
	same, err := s.OrderByNumber(ctx, "#"+a.Number, true)
	if err != nil || same.ID != a.ID {
		t.Fatal(err, same.ID)
	}
	again, err := s.SetStatus(ctx, a.ID, "Принят")
	if err != nil || again.Status != "Принят" {
		t.Fatal(err, again.Status)
	}
	if _, err := s.SetStatus(ctx, a.ID, "Готов"); err == nil {
		t.Fatal("skip should fail")
	}
	a, err = s.SetStatus(ctx, a.ID, "Диагностика")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(ctx, a.ID, "В ремонте"); err == nil {
		t.Fatal("repair without price")
	}
	a, err = s.ConfirmPrice(ctx, a.ID)
	if err != nil || !a.PriceConfirmed {
		t.Fatal(err, a.PriceConfirmed)
	}
	kept, err := s.SetPrice(ctx, a.ID, a.DiagnosisAmount, a.RepairAmount)
	if err != nil || !kept.PriceConfirmed || kept.RepairAmount != 4000 {
		t.Fatal("same amount must keep confirmation", err, kept.PriceConfirmed, kept.RepairAmount)
	}
	a, err = s.SetPrice(ctx, a.ID, 900, 4100)
	if err != nil || a.PriceConfirmed || a.RepairAmount != 4100 {
		t.Fatal("price change should clear confirmation", err, a.PriceConfirmed, a.RepairAmount)
	}
	a, err = s.ConfirmPrice(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, err = s.SetStatus(ctx, a.ID, "В ремонте")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPrice(ctx, a.ID, 1, 1); err == nil {
		t.Fatal("price locked")
	}
	if _, err := s.SaveSettings(ctx, "Поток", "#2F6FED", "ул. Ленина, 12"); err != nil {
		t.Fatal(err)
	}
	a, err = s.SetStatus(ctx, a.ID, "Готов")
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := s.Messages(ctx, a.ID)
	if err != nil || len(msgs) == 0 || msgs[len(msgs)-1].Body != "Устройство можно забирать. ул. Ленина, 12" {
		t.Fatalf("%v %+v", err, msgs)
	}
	list, err := s.OrdersByPhone(ctx, "+7 900 111 22 33")
	if err != nil || len(list) == 0 || list[0].Phone != "" {
		t.Fatal(err, list)
	}
}

package store

import (
	"context"
	"testing"
)

func TestListSortedByClient(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	mark := "сорт" + t.Name()
	if _, err := s.CreateOrder(ctx, CreateInput{ClientName: "Яков " + mark, Phone: "+7 900 555-70-01", Model: "A", Fault: "тест", DiagnosisAmount: 100, RepairAmount: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateOrder(ctx, CreateInput{ClientName: "Анна " + mark, Phone: "+7 900 555-70-02", Model: "B", Fault: "тест", DiagnosisAmount: 10, RepairAmount: 5}); err != nil {
		t.Fatal(err)
	}
	res, err := s.ListSorted(ctx, mark, "", "", "client", "asc", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Orders) < 2 {
		t.Fatalf("matched %d", res.Matched)
	}
	if res.Orders[0].ClientName > res.Orders[1].ClientName {
		t.Fatalf("order %q then %q", res.Orders[0].ClientName, res.Orders[1].ClientName)
	}
}

func TestOrderPhotosAndChatMeta(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	order, err := s.CreateOrder(ctx, CreateInput{ClientName: "Фото", Phone: "+7 900 555-70-03", Model: "Cam", Fault: "тест"})
	if err != nil {
		t.Fatal(err)
	}
	order, err = s.AddPhoto(ctx, order.ID, "one.jpg")
	if err != nil || len(order.Photos) != 1 || order.PhotoURL != "/uploads/one.jpg" {
		t.Fatalf("first photo %+v %v", order, err)
	}
	order, err = s.AddPhoto(ctx, order.ID, "two.jpg")
	if err != nil || len(order.Photos) != 2 {
		t.Fatalf("second photo %+v %v", order, err)
	}
	if _, err := s.AddMessage(ctx, order.ID, "client", "Когда будет готово?"); err != nil {
		t.Fatal(err)
	}
	chats, err := s.ListChats(ctx, order.Number, "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(chats.Orders) == 0 || chats.Orders[0].LastBody != "Когда будет готово?" || chats.Orders[0].Unread != 1 {
		t.Fatalf("chat meta %+v", chats.Orders)
	}
	if err := s.MarkChatRead(ctx, order.ID); err != nil {
		t.Fatal(err)
	}
	chats, err = s.ListChats(ctx, order.Number, "", 20, 0)
	if err != nil || chats.Orders[0].Unread != 0 {
		t.Fatalf("after read %+v %v", chats.Orders, err)
	}
	path, err := s.DeletePhoto(ctx, order.ID, order.Photos[0].ID)
	if err != nil || path != "one.jpg" {
		t.Fatalf("delete photo %s %v", path, err)
	}
	fresh, err := s.OrderByID(ctx, order.ID, true)
	if err != nil || len(fresh.Photos) != 1 || fresh.PhotoURL != "/uploads/two.jpg" {
		t.Fatalf("after delete %+v %v", fresh, err)
	}
}

func TestConfirmPriceInRepair(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	order, err := s.CreateOrder(ctx, CreateInput{ClientName: "Ремонт", Phone: "+7 900 555-70-04", Model: "R", Fault: "тест"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(ctx, order.ID, "Диагностика"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmPrice(ctx, order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(ctx, order.ID, "В ремонте"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPrice(ctx, order.ID, 1, 1); err == nil {
		t.Fatal("price should stay locked")
	}
	got, err := s.ConfirmPrice(ctx, order.ID)
	if err != nil || !got.PriceConfirmed {
		t.Fatalf("confirm in repair: %+v %v", got, err)
	}
}

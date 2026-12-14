package store

import (
	"context"
	"testing"
)

func TestExistingOrdersAssignedToAdmin(t *testing.T) {
	s := openTest(t)
	lockAuth(t, s)
	ctx := context.Background()

	old, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Старый", Phone: "+7 900 555-00-01", Model: "A", Fault: "до админа",
	})
	if err != nil {
		t.Fatal(err)
	}
	if old.AssignedTo != "" {
		t.Fatalf("order without admin: %s", old.AssignedTo)
	}
	if err := s.SetAdminPassword(ctx, "correct-horse"); err != nil {
		t.Fatal(err)
	}
	admin, err := s.FirstAdminID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.OrderByID(ctx, old.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.AssignedTo != admin {
		t.Fatalf("migrated to %s, admin %s", got.AssignedTo, admin)
	}
	fresh, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Новый", Phone: "+7 900 555-00-02", Model: "B", Fault: "после админа",
	})
	if err != nil {
		t.Fatal(err)
	}
	if fresh.AssignedTo != admin {
		t.Fatalf("new order %s, admin %s", fresh.AssignedTo, admin)
	}
	worker, err := s.CreateWorker(ctx, "мастер", "Мастер", "worker-pass-1")
	if err != nil {
		t.Fatal(err)
	}
	chosen, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Выбранный", Phone: "+7 900 555-00-03", Model: "C", Fault: "чужой",
		AssignedTo: worker.ID,
	})
	if err != nil || chosen.AssignedTo != worker.ID {
		t.Fatal(err, chosen.AssignedTo)
	}
	moved, err := s.AssignOrder(ctx, chosen.ID, admin)
	if err != nil || moved.AssignedTo != admin {
		t.Fatal(err, moved.AssignedTo)
	}
}

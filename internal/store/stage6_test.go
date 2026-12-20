package store

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`a%b_c\d`); got != `a\%b\_c\\d` {
		t.Fatalf("escapeLike: %q", got)
	}
}

func TestIssuedLabelUsesMoscowDate(t *testing.T) {
	issued := time.Date(2026, 6, 21, 22, 30, 0, 0, time.UTC)
	if got := issuedLabel(&issued); got != "22 июня" {
		t.Fatalf("issued label %q", got)
	}
}

func TestListDoesNotTreatLikeWildcards(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	mark := fmt.Sprintf("WILD%d", time.Now().UnixNano()%1_000_000)
	plain, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Клиент " + mark, Phone: "+7 900 111-00-01", Model: "Alpha " + mark, Fault: "экран",
	})
	if err != nil {
		t.Fatal(err)
	}
	special, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Клиент " + mark, Phone: "+7 900 111-00-02", Model: "A%_" + mark, Fault: "экран",
	})
	if err != nil {
		t.Fatal(err)
	}
	found, err := s.List(ctx, "A%_"+mark, "", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !hasOrder(found.Orders, special.ID) {
		t.Fatal("literal percent and underscore were not found")
	}
	if hasOrder(found.Orders, plain.ID) {
		t.Fatal("wildcard search matched a different model")
	}
	all, err := s.List(ctx, "%", "", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hasOrder(all.Orders, plain.ID) {
		t.Fatal("percent query matched a model without a percent sign")
	}
	if !hasOrder(all.Orders, special.ID) {
		t.Fatal("literal percent in the model was not found")
	}
}

func TestEmptyAddressClearsSettings(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if _, err := s.SaveSettings(ctx, "Цех", "#2F6FED", "ул. Ленина, 12"); err != nil {
		t.Fatal(err)
	}
	cleared, err := s.SaveSettings(ctx, "Цех", "#2F6FED", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Address != "" {
		t.Fatalf("address kept: %q", cleared.Address)
	}
}

func TestConcurrentCreateOrderGetsUniqueNumbers(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	const n = 12
	var wg sync.WaitGroup
	errc := make(chan error, n)
	nums := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			o, err := s.CreateOrder(ctx, CreateInput{
				ClientName: fmt.Sprintf("Гонка %d", i),
				Phone:      fmt.Sprintf("+7 901 %03d-00-%02d", i, i),
				Model:      "Race",
				Fault:      "номер",
			})
			if err != nil {
				errc <- err
				return
			}
			nums <- o.Number
		}(i)
	}
	wg.Wait()
	close(errc)
	close(nums)
	for err := range errc {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for num := range nums {
		if seen[num] {
			t.Fatalf("duplicate number %s", num)
		}
		seen[num] = true
	}
	if len(seen) != n {
		t.Fatalf("created %d", len(seen))
	}
}

func TestUndoStatusWithinWindow(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	o, err := s.CreateOrder(ctx, CreateInput{
		ClientName: "Откат", Phone: "+7 900 333-22-11", Model: "Undo", Fault: "кнопка",
		DiagnosisAmount: 100, RepairAmount: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	o, err = s.SetStatus(ctx, o.ID, "Диагностика")
	if err != nil {
		t.Fatal(err)
	}
	if !o.CanUndo {
		t.Fatal("undo should be open right after the change")
	}
	back, err := s.UndoStatus(ctx, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.Status != "Принят" || back.CanUndo {
		t.Fatalf("undo: %+v", back)
	}
	if _, err := s.UndoStatus(ctx, o.ID); err == nil {
		t.Fatal("second undo should fail")
	}
}

func TestDeleteImageReturnsPathAndMissingIsNotFound(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if err := s.AddImage(ctx, "gallery", "зал", "keep-me.jpg"); err != nil {
		t.Fatal(err)
	}
	list, err := s.Images(ctx)
	if err != nil || len(list) == 0 {
		t.Fatal(err, list)
	}
	id := list[0].ID
	path, err := s.DeleteImage(ctx, id)
	if err != nil || path != "keep-me.jpg" {
		t.Fatalf("delete: %q %v", path, err)
	}
	if _, err := s.DeleteImage(ctx, id); err != ErrNotFound {
		t.Fatalf("missing image: %v", err)
	}
}

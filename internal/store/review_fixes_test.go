package store

import (
	"context"
	"sync"
	"testing"
)

func TestAddPhotoLimitHoldsUnderConcurrency(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	order, err := s.CreateOrder(ctx, CreateInput{ClientName: "Гонка", Phone: "+7 900 555-80-06", Model: "Race", Fault: "тест"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.AddPhoto(ctx, order.ID, "race.jpg")
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	ok := 0
	for err := range errCh {
		if err == nil {
			ok++
		}
	}
	got, err := s.OrderByID(ctx, order.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Photos) != 8 || ok != 8 {
		t.Fatalf("photos %d successful %d", len(got.Photos), ok)
	}
}

func TestUndoAllowsDatabaseClockAhead(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	o, err := s.CreateOrder(ctx, CreateInput{ClientName: "Часы", Phone: "+7 900 555-80-07", Model: "Clock", Fault: "тест"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(ctx, o.ID, "Диагностика"); err != nil {
		t.Fatal(err)
	}
	if err := s.ShiftStatusChanged(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	back, err := s.UndoStatus(ctx, o.ID)
	if err != nil || back.Status != "Принят" {
		t.Fatalf("undo: %+v %v", back, err)
	}
}

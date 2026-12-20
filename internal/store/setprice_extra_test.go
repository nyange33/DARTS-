package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestSetPriceAndConfirmation(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	// unique markers to avoid collisions with leftover rows
	now := time.Now().UnixNano()
	phone := fmt.Sprintf("8 (900) %03d-%02d-%02d", now%1000, (now/1000)%100, (now/100000)%100)
	serial := fmt.Sprintf("SN-%d", now)
	kit := fmt.Sprintf("Kit-%d", now)

	// create a new order
	order, err := s.CreateOrder(ctx, CreateInput{
		ClientName:      "Test User",
		Phone:           phone,
		Model:           "Test Model",
		SerialNumber:    serial,
		Kit:             kit,
		Fault:           "test fault",
		DiagnosisAmount: 1000,
		RepairAmount:    2000,
	})
	if err != nil {
		t.Fatalf("CreateOrder error: %v", err)
	}
	orderID := order.ID

	// ------------------------------------------------------------------
	// 1. Order starts in Принят
	// ------------------------------------------------------------------
	if order.Status != "Принят" {
		t.Fatalf("expected status Принят, got %q", order.Status)
	}

	// ------------------------------------------------------------------
	// 2. Move to Диагностика
	// ------------------------------------------------------------------
	order, err = s.SetStatus(ctx, orderID, "Диагностика")
	if err != nil {
		t.Fatalf("SetStatus to Диагностика error: %v", err)
	}
	if order.Status != "Диагностика" {
		t.Fatalf("expected status Диагностика, got %q", order.Status)
	}

	// ------------------------------------------------------------------
	// 3. Confirm price
	// ------------------------------------------------------------------
	order, err = s.ConfirmPrice(ctx, orderID)
	if err != nil {
		t.Fatalf("ConfirmPrice error: %v", err)
	}
	if !order.PriceConfirmed {
		t.Fatalf("price should be confirmed after ConfirmPrice")
	}

	// ------------------------------------------------------------------
	// 4. Same amounts keep confirmation
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 1000, 2000)
	if err != nil {
		t.Fatalf("SetPrice same amounts error: %v", err)
	}
	if !order.PriceConfirmed {
		t.Fatalf("price should remain confirmed after same amounts")
	}

	// ------------------------------------------------------------------
	// 5. Different repair amount clears confirmation
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 1000, 2100)
	if err != nil {
		t.Fatalf("SetPrice different repair error: %v", err)
	}
	if order.PriceConfirmed {
		t.Fatalf("price should be unconfirmed after repair amount change")
	}
	if order.RepairAmount != 2100 {
		t.Fatalf("repair amount not updated")
	}

	// ------------------------------------------------------------------
	// 6. Same amounts when unconfirmed keep unconfirmed
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 1000, 2100) // same amounts again
	if err != nil {
		t.Fatalf("SetPrice same amounts when unconfirmed error: %v", err)
	}
	if order.PriceConfirmed {
		t.Fatalf("price should remain unconfirmed after same amounts")
	}

	// ------------------------------------------------------------------
	// 7. Re-confirm after change
	// ------------------------------------------------------------------
	order, err = s.ConfirmPrice(ctx, orderID)
	if err != nil {
		t.Fatalf("ConfirmPrice after change error: %v", err)
	}
	if !order.PriceConfirmed {
		t.Fatalf("price should be confirmed after re-confirm")
	}

	// ------------------------------------------------------------------
	// 8. Different diagnosis amount clears confirmation
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 1100, 2100)
	if err != nil {
		t.Fatalf("SetPrice different diagnosis error: %v", err)
	}
	if order.PriceConfirmed {
		t.Fatalf("price should be unconfirmed after diagnosis amount change")
	}
	if order.DiagnosisAmount != 1100 {
		t.Fatalf("diagnosis amount not updated")
	}

	// ------------------------------------------------------------------
	// 9. Swapped amounts considered different
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 2100, 1100)
	if err != nil {
		t.Fatalf("SetPrice swapped amounts error: %v", err)
	}
	if order.PriceConfirmed {
		t.Fatalf("price should be unconfirmed after swapped amounts")
	}

	// ------------------------------------------------------------------
	// 10. Same amounts after swap keep unconfirmed
	// ------------------------------------------------------------------
	order, err = s.SetPrice(ctx, orderID, 1100, 2100)
	if err != nil {
		t.Fatalf("SetPrice same amounts after swap error: %v", err)
	}
	if order.PriceConfirmed {
		t.Fatalf("price should remain unconfirmed after same amounts")
	}

	// ------------------------------------------------------------------
	// 11. Confirm price before moving to В ремонте
	// ------------------------------------------------------------------
	order, err = s.ConfirmPrice(ctx, orderID)
	if err != nil {
		t.Fatalf("ConfirmPrice before moving to В ремонте error: %v", err)
	}
	if !order.PriceConfirmed {
		t.Fatalf("price should be confirmed before moving to В ремонте")
	}

	// ------------------------------------------------------------------
	// 12. Move to В ремонте
	// ------------------------------------------------------------------
	order, err = s.SetStatus(ctx, orderID, "В ремонте")
	if err != nil {
		t.Fatalf("SetStatus to В ремонте error: %v", err)
	}
	if order.Status != "В ремонте" {
		t.Fatalf("expected status В ремонте, got %q", order.Status)
	}

	if _, err := s.SetPrice(ctx, orderID, 1200, 2200); err == nil {
		t.Fatalf("SetPrice should fail when status is В ремонте")
	}

	// ------------------------------------------------------------------
	// 13. Move to Готов
	// ------------------------------------------------------------------
	order, err = s.SetStatus(ctx, orderID, "Готов")
	if err != nil {
		t.Fatalf("SetStatus to Готов error: %v", err)
	}
	if order.Status != "Готов" {
		t.Fatalf("expected status Готов, got %q", order.Status)
	}

	// ------------------------------------------------------------------
	// 14. SetPrice cannot be called in Готов
	// ------------------------------------------------------------------
	if _, err := s.SetPrice(ctx, orderID, 1200, 2200); err == nil {
		t.Fatalf("SetPrice should fail when status is Готов")
	}
}

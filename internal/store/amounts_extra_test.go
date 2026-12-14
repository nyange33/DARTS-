package store

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestAmountsEdgeCasesDirect(t *testing.T) {
	tests := []struct {
		name        string
		diagnosis   int
		repair      int
		expectError bool
	}{
		{"Zero amounts", 0, 0, false},
		{"Negative diagnosis", -1, 0, true},
		{"Negative repair", 0, -1, true},
		{"Both negative", -100, -50, true},
		{"Max allowed amount (2^31 - 1)", maxAmount, maxAmount, false},
		{"Exceeds max by 1", int(int64(maxAmount) + 1), 0, true},
		{"Repair exceeds max by 1", 0, int(int64(maxAmount) + 1), true},
		{"Very huge value (MaxInt64)", int(math.MaxInt64), 0, true},
		{"Very huge repair (MaxInt64)", 0, int(math.MaxInt64), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkAmounts(tt.diagnosis, tt.repair)
			if (err != nil) != tt.expectError {
				t.Errorf("checkAmounts(%d, %d) error = %v, expectError %v", tt.diagnosis, tt.repair, err, tt.expectError)
			}
			if tt.expectError {
				var inputErr InputError
				if !errors.As(err, &inputErr) {
					t.Errorf("expected InputError, got %T: %v", err, err)
				}
			}
		})
	}
}

func TestCreateOrderAmountsExtra(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	tests := []struct {
		name            string
		diagnosisAmount int
		repairAmount    int
		expectError     bool
	}{
		{"Valid zero amounts", 0, 0, false},
		{"Valid max amounts", maxAmount, maxAmount, false},
		{"Invalid negative diagnosis", -1, 100, true},
		{"Invalid negative repair", 100, -1, true},
		{"Invalid diagnosis above max", int(int64(maxAmount) + 1), 100, true},
		{"Invalid repair above max", 100, int(int64(maxAmount) + 1), true},
		{"Extremely huge amount", int(math.MaxInt64), 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.CreateOrder(ctx, CreateInput{
				ClientName:      "Тест Клиент",
				Phone:           "+79001234567",
				Model:           "Тест Модель",
				Fault:           "Не работает",
				DiagnosisAmount: tt.diagnosisAmount,
				RepairAmount:    tt.repairAmount,
			})

			if (err != nil) != tt.expectError {
				t.Errorf("CreateOrder amounts (%d, %d) error = %v, expectError %v", tt.diagnosisAmount, tt.repairAmount, err, tt.expectError)
			}

			if tt.expectError {
				var inputErr InputError
				if !errors.As(err, &inputErr) {
					t.Errorf("expected InputError for invalid amounts, got %T: %v", err, err)
				}
			}
		})
	}
}

func TestSetPriceAmountsExtra(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	tests := []struct {
		name        string
		diagnosis   int
		repair      int
		expectError bool
	}{
		{"Zero price update", 0, 0, false},
		{"Max allowed price update", maxAmount, maxAmount, false},
		{"Negative diagnosis price", -10, 500, true},
		{"Negative repair price", 100, -1, true},
		{"Diagnosis exceeds max", int(int64(maxAmount) + 1), 100, true},
		{"Repair exceeds max", 100, int(int64(maxAmount) + 1), true},
		{"Math MaxInt64 repair price", 0, int(math.MaxInt64), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order, err := s.CreateOrder(ctx, CreateInput{
				ClientName: "Тест Цен",
				Phone:      "+79007654321",
				Model:      "Устройство",
				Fault:      "Дефект",
			})
			if err != nil {
				t.Fatalf("failed to create base order: %v", err)
			}

			_, err = s.SetPrice(ctx, order.ID, tt.diagnosis, tt.repair)

			if (err != nil) != tt.expectError {
				t.Errorf("SetPrice(%d, %d) error = %v, expectError %v", tt.diagnosis, tt.repair, err, tt.expectError)
			}

			if tt.expectError {
				var inputErr InputError
				if !errors.As(err, &inputErr) {
					t.Errorf("expected InputError, got %T: %v", err, err)
				}
			}
		})
	}
}

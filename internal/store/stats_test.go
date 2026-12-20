package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nyange33/darts/internal/status"
)

func TestParseStatsPeriodBounds(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	from, to, err := ParseStatsPeriod("2026-03-10", "2026-03-10", now)
	if err != nil {
		t.Fatal(err)
	}
	loc := moscow()
	wantFrom := time.Date(2026, 3, 10, 0, 0, 0, 0, loc)
	wantTo := time.Date(2026, 3, 11, 0, 0, 0, 0, loc)
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("period %s .. %s", from, to)
	}
	if _, _, err := ParseStatsPeriod("2026-03-12", "2026-03-10", now); err == nil {
		t.Fatal("reversed period accepted")
	}
}

func TestMasterStatsSQL(t *testing.T) {
	s := openTest(t)
	lockAuth(t, s)
	ctx := context.Background()
	if err := s.SetAdminPassword(ctx, "correct-horse"); err != nil {
		t.Fatal(err)
	}
	ivan, err := s.CreateWorker(ctx, "ivan-stats", "Иван", "worker-pass-1")
	if err != nil {
		t.Fatal(err)
	}
	empty, err := s.CreateWorker(ctx, "empty-stats", "Пустой", "worker-pass-2")
	if err != nil {
		t.Fatal(err)
	}
	olga, err := s.CreateWorker(ctx, "olga-stats", "Ольга", "worker-pass-3")
	if err != nil {
		t.Fatal(err)
	}

	loc := moscow()
	from := time.Date(2026, 4, 10, 0, 0, 0, 0, loc)
	to := time.Date(2026, 4, 12, 0, 0, 0, 0, loc)

	inPeriod := mustIssued(t, s, ivan.ID, "КлиентА", "+7 900 611-00-01", 1000, 4000, from.Add(2*time.Hour), from.Add(26*time.Hour))
	mustIssued(t, s, ivan.ID, "КлиентБ", "+7 900 611-00-02", 500, 1500, from.Add(-time.Second), from.Add(-time.Second))
	mustIssued(t, s, ivan.ID, "КлиентВ", "+7 900 611-00-03", 700, 700, to, to.Add(time.Hour))
	ready := mustOrder(t, s, ivan.ID, "КлиентГ", "+7 900 611-00-04", 900, 900)
	if _, err := s.pool.Exec(ctx, `UPDATE orders SET status = $1, created_at = $2 WHERE id = $3`, status.Ready, from.Add(3*time.Hour), ready.ID); err != nil {
		t.Fatal(err)
	}
	mustIssued(t, s, olga.ID, "КлиентД", "+7 900 611-00-05", 200, 800, from.Add(4*time.Hour), from.Add(8*time.Hour))

	rev, err := s.AddReview(ctx, "Анна", "Сделали быстро", 5, inPeriod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE reviews SET created_at = $1 WHERE id = $2`, from.Add(5*time.Hour), rev.ID); err != nil {
		t.Fatal(err)
	}

	oldID := uuid.NewString()
	if _, err := s.pool.Exec(ctx, `INSERT INTO reviews (id, name, body, stars, published, created_at) VALUES ($1,'Старый','Без заказа',4,false,$2)`, oldID, from.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}

	list, err := s.MasterStats(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]MasterStat{}
	for _, row := range list {
		got[row.ID] = row
	}
	ivanRow, ok := got[ivan.ID]
	if !ok {
		t.Fatal("ivan missing from stats")
	}
	if ivanRow.IssuedCount != 1 || ivanRow.IssuedSum != 5000 {
		t.Fatalf("ivan issued: %+v", ivanRow)
	}
	if ivanRow.AvgCheck != 5000 {
		t.Fatalf("ivan avg check: %+v", ivanRow)
	}
	if ivanRow.AvgRepairHours < 23.9 || ivanRow.AvgRepairHours > 24.1 {
		t.Fatalf("ivan repair hours: %+v", ivanRow)
	}
	if ivanRow.ReviewCount != 1 || ivanRow.Rating != 5 {
		t.Fatalf("ivan reviews: %+v", ivanRow)
	}

	emptyRow, ok := got[empty.ID]
	if !ok {
		t.Fatal("empty master missing")
	}
	if emptyRow.IssuedCount != 0 || emptyRow.IssuedSum != 0 || emptyRow.AvgCheck != 0 || emptyRow.AvgRepairHours != 0 || emptyRow.ReviewCount != 0 || emptyRow.Rating != 0 {
		t.Fatalf("empty master: %+v", emptyRow)
	}

	olgaRow := got[olga.ID]
	if olgaRow.IssuedCount != 1 || olgaRow.IssuedSum != 1000 {
		t.Fatalf("olga: %+v", olgaRow)
	}

	if _, err := s.LinkReview(ctx, oldID, inPeriod.ID); err != nil {
		t.Fatal(err)
	}
	linked, err := s.MasterStats(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range linked {
		if row.ID == ivan.ID && (row.ReviewCount != 2 || row.Rating != 4.5) {
			t.Fatalf("old review not linked via order: %+v", row)
		}
	}

	if _, err := s.AssignOrder(ctx, inPeriod.ID, olga.ID); err != nil {
		t.Fatal(err)
	}
	moved, err := s.MasterStats(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range moved {
		if row.ID == ivan.ID && row.ReviewCount != 0 {
			t.Fatalf("review stayed on old master: %+v", row)
		}
		if row.ID == olga.ID && row.ReviewCount != 2 {
			t.Fatalf("review did not follow order: %+v", row)
		}
	}

	edgeFrom := mustIssued(t, s, empty.ID, "КлиентЕ", "+7 900 611-00-06", 100, 100, from, from.Add(time.Hour))
	_ = edgeFrom
	edge, err := s.MasterStats(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range edge {
		if row.ID == empty.ID && row.IssuedCount != 1 {
			t.Fatalf("inclusive from bound: %+v", row)
		}
	}
}

func mustOrder(t *testing.T, s *Store, assignee, name, phone string, diagnosis, repair int) Order {
	t.Helper()
	o, err := s.CreateOrder(context.Background(), CreateInput{
		ClientName: name, Phone: phone, Model: "X", Fault: "тест",
		DiagnosisAmount: diagnosis, RepairAmount: repair, AssignedTo: assignee,
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func mustIssued(t *testing.T, s *Store, assignee, name, phone string, diagnosis, repair int, created, issued time.Time) Order {
	t.Helper()
	o := mustOrder(t, s, assignee, name, phone, diagnosis, repair)
	_, err := s.pool.Exec(context.Background(), `
UPDATE orders SET status = $1, created_at = $2, issued_at = $3, price_confirmed = true WHERE id = $4`,
		status.Issued, created, issued, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	o.Status = status.Issued
	return o
}

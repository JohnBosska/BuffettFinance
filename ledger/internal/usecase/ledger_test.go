package usecase

import (
	"cashcraft/ledger/internal/domain"
	"context"
	"errors"
	"testing"
	"time"
)

type fake struct {
	Store
	data   map[string][]byte
	ttl    time.Duration
	reads  int
	failed bool
}

func (f *fake) Get(_ context.Context, k string) ([]byte, bool, error) {
	if f.failed {
		return nil, false, errors.New("offline")
	}
	b, ok := f.data[k]
	return b, ok, nil
}
func (f *fake) Set(_ context.Context, k string, b []byte, d time.Duration) error {
	if f.failed {
		return errors.New("offline")
	}
	f.data[k] = b
	f.ttl = d
	return nil
}
func (f *fake) Delete(_ context.Context, k string) error { delete(f.data, k); return nil }
func (f *fake) Summary(context.Context, string, string) (domain.Summary, error) {
	f.reads++
	return domain.Summary{Total: 42, ByCategory: map[string]int64{"food": 42}}, nil
}
func (f *fake) Budgets(context.Context) ([]domain.Budget, error) {
	f.reads++
	return []domain.Budget{{Category: "food", Amount: 100}}, nil
}
func (f *fake) SaveBudget(context.Context, domain.Budget) error {
	if f.failed {
		return errors.New("db failure")
	}
	return nil
}
func TestSummary(t *testing.T) {
	ctx := context.Background()
	f := &fake{data: map[string][]byte{}}
	l := Ledger{DB: f, Cache: f}
	const start = "2026-01-01"
	for _, tc := range []struct {
		end   string
		reads int
	}{{start, 1}, {start, 1}, {"2026-01-02", 2}} {
		v, err := l.GetReportSummary(ctx, start, tc.end)
		if err != nil || v.Total != 42 || v.ByCategory["food"] != 42 || f.reads != tc.reads || f.ttl != 30*time.Second {
			t.Fatal(tc, v, err)
		}
	}
	key := "report:summary:" + start + ":" + start
	f.data[key] = []byte("broken")
	if _, err := l.GetReportSummary(ctx, start, start); err != nil || f.reads != 3 {
		t.Fatal("corrupt JSON", err)
	}
	f.failed = true
	if v, err := l.GetReportSummary(ctx, start, start); err != nil || v.Total != 42 || f.reads != 4 {
		t.Fatal("fallback", err)
	}
	for _, end := range []string{"", "2026-02-29", "2025-01-01"} {
		if _, err := l.GetReportSummary(ctx, start, end); err != domain.Invalid {
			t.Error(end)
		}
	}
}
func TestBudgets(t *testing.T) {
	ctx := context.Background()
	f := &fake{data: map[string][]byte{}}
	l := Ledger{DB: f, Cache: f}
	for range 2 {
		b, err := l.ListBudgets(ctx)
		if err != nil || len(b) != 1 || b[0].Amount != 100 || f.reads != 1 || f.ttl != 15*time.Second {
			t.Fatal(b, err)
		}
	}
	b := domain.Budget{Category: "food", Amount: 200}
	f.failed = true
	if l.SetBudget(ctx, b) == nil || f.data["budgets:all"] == nil {
		t.Fatal("failed save must retain cache")
	}
	f.failed = false
	if l.SetBudget(ctx, b) != nil || f.data["budgets:all"] != nil {
		t.Fatal("invalidation")
	}
}

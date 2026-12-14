package usecase

import (
	"cashcraft/ledger/internal/domain"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"
)

type Store interface {
	Transactions(context.Context) ([]domain.Expense, error)
	Summary(context.Context, string, string) (domain.Summary, error)
	Budgets(context.Context) ([]domain.Budget, error)
	SaveBudget(context.Context, domain.Budget) error
	Add(context.Context, domain.Expense) error
}
type Cache interface {
	Get(context.Context, string) ([]byte, bool, error)
	Set(context.Context, string, []byte, time.Duration) error
	Delete(context.Context, string) error
}
type Ledger struct {
	DB    Store
	Cache Cache
}

const budgetsKey = "budgets:all"

func cached[T any](ctx context.Context, c Cache, key string, ttl time.Duration, fetch func() (T, error)) (T, error) {
	data, found, err := c.Get(ctx, key)
	if err != nil {
		slog.Warn("cache read failed", "error", err)
	}
	if found && err == nil {
		var value T
		if string(data) != "null" && json.Unmarshal(data, &value) == nil {
			slog.Info("cache hit", "key", key)
			return value, nil
		}
		slog.Warn("invalid cache JSON", "key", key)
	}
	slog.Info("cache miss", "key", key)
	value, err := fetch()
	if err != nil {
		return value, err
	}
	data, err = json.Marshal(value)
	if err == nil {
		err = c.Set(ctx, key, data, ttl)
	}
	if err != nil {
		slog.Warn("cache write failed", "error", err)
	} else {
		slog.Info("cache set", "key", key, "ttl", ttl)
	}
	return value, nil
}
func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil && s >= "0001-01-01"
}
func (l Ledger) GetReportSummary(ctx context.Context, from, to string) (domain.Summary, error) {
	if !validDate(from) || !validDate(to) || from > to {
		return domain.Summary{}, domain.Invalid
	}
	return cached(ctx, l.Cache, "report:summary:"+from+":"+to, 30*time.Second, func() (domain.Summary, error) { return l.DB.Summary(ctx, from, to) })
}
func (l Ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	return cached(ctx, l.Cache, budgetsKey, 15*time.Second, func() ([]domain.Budget, error) { return l.DB.Budgets(ctx) })
}
func valid(b domain.Budget) bool {
	return b.Category != "" && len(b.Category) <= 128 && !strings.ContainsRune(b.Category, 0) && b.Amount > 0
}
func (l Ledger) SetBudget(ctx context.Context, b domain.Budget) error {
	b.Category = strings.TrimSpace(b.Category)
	if !valid(b) {
		return domain.Invalid
	}
	if err := l.DB.SaveBudget(ctx, b); err != nil {
		return err
	}
	if err := l.Cache.Delete(ctx, budgetsKey); err != nil {
		slog.Warn("cache delete failed", "error", err)
	}
	return nil
}
func (l Ledger) AddExpense(ctx context.Context, e domain.Expense) error {
	e.Category = strings.TrimSpace(e.Category)
	if len(e.Description) > 2048 || strings.ContainsRune(e.Description, 0) || !valid(e.Budget) || !validDate(e.Date) {
		return domain.Invalid
	}
	return l.DB.Add(ctx, e)
}

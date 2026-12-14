package postgres

import (
	"cashcraft/ledger/internal/domain"
	"context"
	"database/sql"
	_ "github.com/lib/pq"
)

type Store struct{ *sql.DB }

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	_, err = db.ExecContext(ctx, `
 CREATE TABLE IF NOT EXISTS budgets(category text PRIMARY KEY, amount bigint NOT NULL CHECK(amount>0));
 CREATE TABLE IF NOT EXISTS expenses(id bigserial PRIMARY KEY, category text NOT NULL, amount bigint NOT NULL CHECK(amount>0), spent_on date NOT NULL);
 CREATE INDEX IF NOT EXISTS expenses_date ON expenses(spent_on);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}
func (s *Store) Add(ctx context.Context, e domain.Expense) error {
	_, err := s.ExecContext(ctx, "INSERT INTO expenses(category,amount,spent_on) VALUES($1,$2,$3)", e.Category, e.Amount, e.Date)
	return err
}
func (s *Store) SaveBudget(ctx context.Context, b domain.Budget) error {
	_, err := s.ExecContext(ctx, "INSERT INTO budgets(category,amount) VALUES($1,$2) ON CONFLICT(category) DO UPDATE SET amount=excluded.amount", b.Category, b.Amount)
	return err
}
func (s *Store) Budgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := s.QueryContext(ctx, "SELECT category,amount FROM budgets ORDER BY category")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Budget{}
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.Category, &b.Amount); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) Summary(ctx context.Context, from, to string) (domain.Summary, error) {
	out := domain.Summary{ByCategory: map[string]int64{}}
	rows, err := s.QueryContext(ctx, `SELECT category,sum(amount),sum(sum(amount)) OVER () FROM expenses WHERE spent_on BETWEEN $1 AND $2 GROUP BY category`, from, to)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var category string
		var amount int64
		if err := rows.Scan(&category, &amount, &out.Total); err != nil {
			return out, err
		}
		out.ByCategory[category] = amount
	}
	return out, rows.Err()
}

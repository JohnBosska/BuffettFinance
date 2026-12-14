package postgres

import (
	"cashcraft/ledger/internal/domain"
	"context"
	"database/sql"
	"embed"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var schema embed.FS

func Migrate(db *sql.DB) error {
	goose.SetBaseFS(schema)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, "migrations")
}

type Store struct {
	*sql.DB
	Owner int64
}

// Serialize budget changes and expense checks for one account, including the first budget.
func (s Store) write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", s.Owner); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func (s Store) Add(ctx context.Context, e domain.Expense) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var limit, spent int64
		err := tx.QueryRowContext(ctx, `SELECT b.amount,COALESCE(sum(e.amount),0) FROM budgets b
 LEFT JOIN expenses e ON e.owner=b.owner AND e.category=b.category
 AND e.spent_on>=date_trunc('month',$3::date::timestamp)
 AND e.spent_on<date_trunc('month',$3::date::timestamp)+interval '1 month'
 WHERE b.owner=$1 AND b.category=$2 GROUP BY b.amount`, s.Owner, e.Category, e.Date).Scan(&limit, &spent)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err = domain.CheckLimit(limit, spent, e.Amount); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO expenses(owner,category,amount,spent_on,description) VALUES($1,$2,$3,$4,$5)", s.Owner, e.Category, e.Amount, e.Date, e.Description)
		return err
	})
}
func (s Store) SaveBudget(ctx context.Context, b domain.Budget) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO budgets(owner,category,amount) VALUES($1,$2,$3) ON CONFLICT(owner,category) DO UPDATE SET amount=excluded.amount", s.Owner, b.Category, b.Amount)
		return err
	})
}
func (s Store) Budgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := s.QueryContext(ctx, "SELECT category,amount FROM budgets WHERE owner=$1 ORDER BY category", s.Owner)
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
func (s Store) Transactions(ctx context.Context) ([]domain.Expense, error) {
	rows, err := s.QueryContext(ctx, "SELECT category,amount,to_char(spent_on,'YYYY-MM-DD'),description FROM expenses WHERE owner=$1 ORDER BY spent_on,id", s.Owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Expense{}
	for rows.Next() {
		var e domain.Expense
		if err := rows.Scan(&e.Category, &e.Amount, &e.Date, &e.Description); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (s Store) Summary(ctx context.Context, from, to string) (domain.Summary, error) {
	out := domain.Summary{ByCategory: map[string]int64{}, Percent: map[string]float64{}}
	rows, err := s.QueryContext(ctx, `SELECT e.category,sum(e.amount),sum(sum(e.amount)) OVER (),
 round(100*sum(e.amount)/(b.amount*(1+12*(extract(year from $3::date)-extract(year from $2::date))+extract(month from $3::date)-extract(month from $2::date))),2)
 FROM expenses e LEFT JOIN budgets b USING(owner,category)
 WHERE e.owner=$1 AND spent_on BETWEEN $2::date AND $3::date GROUP BY e.category,b.amount`, s.Owner, from, to)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var cat string
		var amount int64
		var pct sql.NullFloat64
		if err := rows.Scan(&cat, &amount, &out.Total, &pct); err != nil {
			return out, err
		}
		out.ByCategory[cat] = amount
		if pct.Valid {
			out.Percent[cat] = pct.Float64
		}
	}
	return out, rows.Err()
}

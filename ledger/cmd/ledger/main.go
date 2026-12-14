package main

import (
	"cashcraft/internal/config"
	"cashcraft/ledger/internal/cache"
	"cashcraft/ledger/internal/domain"
	"cashcraft/ledger/internal/postgres"
	"cashcraft/ledger/internal/usecase"
	"cashcraft/rpc"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"net"
	"time"
)

type server struct {
	rpc.UnimplementedLedgerServer
	db *sql.DB
	c  *cache.Redis
}

func (s server) scope(id int64) usecase.Ledger {
	return usecase.Ledger{DB: postgres.Store{DB: s.db, Owner: id}, Cache: s.c.Scope(fmt.Sprintf("user:%d:", id))}
}
func failure(err error) error {
	switch err {
	case nil:
		return nil
	case domain.Invalid:
		return status.Error(codes.InvalidArgument, err.Error())
	case domain.Exceeded:
		return status.Error(codes.FailedPrecondition, err.Error())
	case context.Canceled, context.DeadlineExceeded:
		return status.FromContextError(err).Err()
	default:
		log.Print(err)
		return status.Error(codes.Internal, "ledger error")
	}
}
func result(v any, err error) (*rpc.Result, error) {
	if err != nil {
		return nil, failure(err)
	}
	b, err := json.Marshal(v)
	return &rpc.Result{Data: b}, failure(err)
}
func (s server) Ping(ctx context.Context, _ *rpc.Empty) (*rpc.Empty, error) {
	return &rpc.Empty{}, failure(s.db.PingContext(ctx))
}
func (s server) SetBudget(ctx context.Context, b *rpc.Budget) (*rpc.Empty, error) {
	return &rpc.Empty{}, failure(s.scope(b.Id).SetBudget(ctx, domain.Budget{Category: b.Category, Amount: b.Amount}))
}
func (s server) AddExpense(ctx context.Context, e *rpc.Expense) (*rpc.Empty, error) {
	return &rpc.Empty{}, failure(s.scope(e.Id).AddExpense(ctx, domain.Expense{Budget: domain.Budget{Category: e.Category, Amount: e.Amount}, Date: e.Date, Description: e.Description}))
}
func (s server) ListBudgets(ctx context.Context, u *rpc.User) (*rpc.Result, error) {
	return result(s.scope(u.Id).ListBudgets(ctx))
}
func (s server) Transactions(ctx context.Context, u *rpc.User) (*rpc.Result, error) {
	return result(s.scope(u.Id).DB.Transactions(ctx))
}
func (s server) Summary(ctx context.Context, p *rpc.Period) (*rpc.Result, error) {
	return result(s.scope(p.Id).GetReportSummary(ctx, p.From, p.To))
}
func (s server) Import(ctx context.Context, f *rpc.File) (*rpc.Result, error) {
	return result(s.scope(f.Id).Import(ctx, f.Data))
}
func (s server) Export(ctx context.Context, u *rpc.User) (*rpc.Result, error) {
	b, err := s.scope(u.Id).Export(ctx)
	return &rpc.Result{Data: b}, failure(err)
}
func main() {
	db := config.Database()
	defer db.Close()
	if err := postgres.Migrate(db); err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := cache.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	lis, err := net.Listen("tcp", config.Required("LEDGER_LISTEN"))
	if err != nil {
		log.Fatal(err)
	}
	g := grpc.NewServer()
	rpc.RegisterLedgerServer(g, server{db: db, c: c})
	log.Fatal(g.Serve(lis))
}

package main

import (
	"cashcraft/ledger/internal/cache"
	"cashcraft/ledger/internal/httpapi"
	"cashcraft/ledger/internal/postgres"
	"cashcraft/ledger/internal/usecase"
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("ledger stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:cashcraft@127.0.0.1:55432/cashcraft?sslmode=disable"
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	c, err := cache.Open(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	server := http.Server{Addr: "127.0.0.1:8080", Handler: httpapi.New(usecase.Ledger{DB: db, Cache: c}), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	slog.Info("Ledger listening", "addr", server.Addr)
	return server.ListenAndServe()
}

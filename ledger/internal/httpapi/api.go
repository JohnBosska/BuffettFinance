package httpapi

import (
	"cashcraft/ledger/internal/domain"
	"cashcraft/ledger/internal/usecase"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

func respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		if errors.Is(err, domain.Invalid) {
			status = 400
			value = map[string]string{"error": err.Error()}
		} else {
			slog.Error("request failed", "error", err)
			status = 500
			value = map[string]string{"error": "internal error"}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
func create[T any](save func(context.Context, T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v T
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		d.DisallowUnknownFields()
		if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
			respond(w, 400, nil, domain.Invalid)
			return
		}
		respond(w, 201, map[string]bool{"ok": true}, save(r.Context(), v))
	}
}
func New(l usecase.Ledger) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/transactions", create(l.AddExpense))
	m.HandleFunc("POST /api/budgets", create(l.SetBudget))
	m.HandleFunc("GET /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		v, err := l.ListBudgets(r.Context())
		respond(w, 200, v, err)
	})
	m.HandleFunc("GET /api/reports/summary", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := l.GetReportSummary(r.Context(), q.Get("from"), q.Get("to"))
		respond(w, 200, v, err)
	})
	return m
}

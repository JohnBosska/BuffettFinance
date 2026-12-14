package httpapi

import (
	"cashcraft/ledger/internal/usecase"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidRequests(t *testing.T) {
	handler := New(usecase.Ledger{})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/reports/summary?from=bad&to=2026-01-01", ""},
		{"POST", "/api/budgets", `{"category":" ","amount":5}`},
		{"POST", "/api/budgets", `{"category":"food","amount":0}`},
		{"POST", "/api/transactions", `{"category":"food","amount":1,"date":"2026-02-30"}`},
		{"POST", "/api/transactions", "{}{}"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != 400 || w.Header().Get("Content-Type") != "application/json" {
			t.Error(tc, w.Code)
		}
	}
}

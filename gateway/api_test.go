package main

import (
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInvalidRequests(t *testing.T) {
	handler := api{secret: []byte("test")}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "1", Issuer: "buffett", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}).SignedString(handler.secret)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/reports/summary?from=bad&to=2026-01-01", ""},
		{"POST", "/api/budgets", `{"category":" ","amount":5}`},
		{"POST", "/api/budgets", `{"category":"food","amount":0}`},
		{"POST", "/api/transactions", `{"category":"food","amount":1,"date":"2026-02-30"}`},
		{"POST", "/api/transactions", "{}{}"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+token)
		handler.ServeHTTP(w, req)
		if w.Code != 400 || w.Header().Get("Content-Type") != "application/json" {
			t.Error(tc, w.Code)
		}
	}
}
func TestErrors(t *testing.T) {
	for code, n := range map[codes.Code]int{codes.InvalidArgument: 400, codes.FailedPrecondition: 409, codes.Internal: 500, codes.Unavailable: 503} {
		w := httptest.NewRecorder()
		rpcError(w, status.Error(code, "test"))
		if w.Code != n {
			t.Error(code)
		}
	}
	w := httptest.NewRecorder()
	api{}.ServeHTTP(w, httptest.NewRequest("GET", "/api/budgets", nil))
	if w.Code != 401 {
		t.Error(w.Code)
	}
}

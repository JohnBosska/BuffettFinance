package main

import (
	"cashcraft/internal/config"
	"cashcraft/rpc"
	"context"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type api struct {
	ledger rpc.LedgerClient
	auth   rpc.AuthClient
	secret []byte
}

func fail(w http.ResponseWriter, n int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(n)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
func rpcError(w http.ResponseWriter, err error) {
	s := status.Convert(err)
	n := map[codes.Code]int{codes.InvalidArgument: 400, codes.Unauthenticated: 401, codes.PermissionDenied: 403, codes.NotFound: 404, codes.FailedPrecondition: 409, codes.AlreadyExists: 409, codes.Unavailable: 503, codes.DeadlineExceeded: 504, codes.ResourceExhausted: 413}[s.Code()]
	if n == 0 {
		fail(w, 500, "internal error")
		return
	}
	if n >= 500 {
		fail(w, n, http.StatusText(n))
		return
	}
	fail(w, n, s.Message())
}
func decode(r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func (a api) authorize(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			fail(w, 401, "missing bearer token")
			return
		}
		claims := new(jwt.RegisteredClaims)
		token, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return a.secret, nil }, jwt.WithIssuer("buffett"), jwt.WithExpirationRequired(), jwt.WithValidMethods([]string{"HS256"}))
		id, e := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil || !token.Valid || e != nil || id <= 0 {
			fail(w, 401, "invalid or expired token")
			return
		}
		next(w, r, id)
	}
}
func (a api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method + " " + r.URL.Path {
	case "GET /ping":
		if _, err := a.ledger.Ping(ctx, &rpc.Empty{}); err != nil {
			rpcError(w, err)
			return
		}
		io.WriteString(w, `{"status":"ok"}`)
	case "POST /auth/register", "POST /auth/login":
		var c rpc.Credentials
		if !decode(r, &c) || c.Login == "" || c.Password == "" {
			fail(w, 400, "invalid credentials")
			return
		}
		fn := a.auth.Login
		if r.URL.Path == "/auth/register" {
			fn = a.auth.Register
		}
		t, err := fn(ctx, &c)
		if err != nil {
			rpcError(w, err)
			return
		}
		if r.URL.Path == "/auth/register" {
			w.WriteHeader(201)
		}
		json.NewEncoder(w).Encode(t)
	default:
		a.authorize(a.business)(w, r)
	}
}
func date(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }
func (a api) business(w http.ResponseWriter, r *http.Request, id int64) {
	ctx := r.Context()
	u := &rpc.User{Id: id}
	var res *rpc.Result
	var err error
	switch r.Method + " " + r.URL.Path {
	case "GET /api/budgets":
		res, err = a.ledger.ListBudgets(ctx, u)
	case "GET /api/transactions":
		res, err = a.ledger.Transactions(ctx, u)
	case "POST /api/budgets":
		b := new(rpc.Budget)
		if !decode(r, b) || b.Id != 0 || strings.TrimSpace(b.Category) == "" || b.Amount <= 0 {
			fail(w, 400, "invalid budget")
			return
		}
		b.Id = id
		_, err = a.ledger.SetBudget(ctx, b)
	case "POST /api/transactions":
		e := new(rpc.Expense)
		if !decode(r, e) || e.Id != 0 || strings.TrimSpace(e.Category) == "" || e.Amount <= 0 || !date(e.Date) {
			fail(w, 400, "invalid transaction")
			return
		}
		e.Id = id
		_, err = a.ledger.AddExpense(ctx, e)
	case "GET /api/reports/summary":
		q := r.URL.Query()
		from, to := q.Get("from"), q.Get("to")
		if !date(from) || !date(to) || from > to {
			fail(w, 400, "invalid period")
			return
		}
		res, err = a.ledger.Summary(ctx, &rpc.Period{Id: id, From: from, To: to})
	case "POST /api/transactions/import.csv":
		b, e := io.ReadAll(r.Body)
		if e != nil {
			fail(w, 413, "CSV exceeds 1 MiB")
			return
		}
		res, err = a.ledger.Import(ctx, &rpc.File{Id: id, Data: b})
	case "GET /api/transactions/export.csv":
		res, err = a.ledger.Export(ctx, u)
		if err == nil {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=transactions.csv")
		}
	default:
		fail(w, 404, "not found")
		return
	}
	if err != nil {
		rpcError(w, err)
		return
	}
	if res == nil {
		w.WriteHeader(201)
		io.WriteString(w, `{"ok":true}`)
		return
	}
	w.Write(res.Data)
}
func dial(key string) *grpc.ClientConn {
	c, err := grpc.NewClient(config.Required(key), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(32<<20)))
	if err != nil {
		log.Fatal(err)
	}
	return c
}
func main() {
	l := dial("LEDGER_ADDR")
	defer l.Close()
	a := dial("AUTH_ADDR")
	defer a.Close()
	srv := http.Server{Addr: config.Required("HTTP_LISTEN"), Handler: api{rpc.NewLedgerClient(l), rpc.NewAuthClient(a), config.Secret()}, ReadTimeout: 10 * time.Second, WriteTimeout: 35 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

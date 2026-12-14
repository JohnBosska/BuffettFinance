package usecase

import (
	"bytes"
	"cashcraft/ledger/internal/domain"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

type Issue struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}
type ImportResult struct {
	Imported int     `json:"imported"`
	Errors   []Issue `json:"errors"`
}

var header = []string{"date", "category", "amount", "description"}

func (l Ledger) Import(ctx context.Context, data []byte) (ImportResult, error) {
	out := ImportResult{Errors: []Issue{}}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	h, err := r.Read()
	if err != nil || len(h) != 4 {
		return out, domain.Invalid
	}
	for i, v := range header {
		if v != h[i] {
			return out, domain.Invalid
		}
	}
	for n := 2; ; n++ {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err == nil && utf8.ValidString(row[1]) && utf8.ValidString(row[3]) {
			amount, parseErr := strconv.ParseInt(row[2], 10, 64)
			if parseErr == nil {
				err = l.AddExpense(ctx, domain.Expense{Date: row[0], Budget: domain.Budget{Category: row[1], Amount: amount}, Description: row[3]})
				if err == nil {
					out.Imported++
					continue
				}
				if !errors.Is(err, domain.Invalid) && !errors.Is(err, domain.Exceeded) {
					return out, err
				}
			}
		}
		msg := "invalid CSV record"
		if err == domain.Exceeded {
			msg = err.Error()
		}
		out.Errors = append(out.Errors, Issue{n, msg})
	}
	return out, nil
}
func (l Ledger) Export(ctx context.Context) ([]byte, error) {
	rows, err := l.DB.Transactions(ctx)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write(header)
	for _, e := range rows {
		w.Write([]string{e.Date, e.Category, strconv.FormatInt(e.Amount, 10), e.Description})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

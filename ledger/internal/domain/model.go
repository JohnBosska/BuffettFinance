package domain

import "errors"

var Invalid = errors.New("invalid category, amount or date range")

type Budget struct {
	Category string `json:"category"`
	Amount   int64  `json:"amount"`
}
type Expense struct {
	Budget
	Date string `json:"date"`
}
type Summary struct {
	ByCategory map[string]int64 `json:"by_category"`
	Total      int64            `json:"total"`
}

package domain

import "errors"

var Invalid = errors.New("invalid category, amount or date range")

type Budget struct {
	Category string `json:"category"`
	Amount   int64  `json:"amount"`
}
type Expense struct {
	Budget
	Date        string `json:"date"`
	Description string `json:"description"`
}
type Summary struct {
	Percent    map[string]float64 `json:"budget_percent"`
	ByCategory map[string]int64   `json:"by_category"`
	Total      int64              `json:"total"`
}

var Exceeded = errors.New("monthly budget exceeded")

func CheckLimit(limit, spent, amount int64) error {
	if amount <= 0 {
		return Invalid
	}
	if limit > 0 && amount > limit-spent {
		return Exceeded
	}
	return nil
}

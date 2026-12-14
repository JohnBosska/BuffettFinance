package domain

import "testing"

func TestLimit(t *testing.T) {
	for _, c := range []struct {
		limit, spent, amount int64
		want                 error
	}{
		{0, 100, 1, nil}, {100, 80, 20, nil}, {100, 80, 21, Exceeded}, {50, 60, 1, Exceeded}, {100, 0, -1, Invalid}, {100, 1, 9223372036854775807, Exceeded},
	} {
		if got := CheckLimit(c.limit, c.spent, c.amount); got != c.want {
			t.Errorf("%v: %v", c, got)
		}
	}
}

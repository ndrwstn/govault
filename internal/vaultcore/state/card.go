package state

import (
	"strconv"
	"strings"
	"time"
)

type CardExpiry struct {
	Month, Year int
	Remaining   time.Duration
}

func (e CardExpiry) Expired() bool {
	return e.Year != 0 && e.Remaining <= 0
}

// Expiry treats a card as valid through its last local month (December
// if omitted). A missing year or invalid date gives the zero value.
func (c *Card) Expiry(now time.Time) CardExpiry {
	if c == nil {
		return CardExpiry{}
	}
	year, err := strconv.Atoi(strings.TrimSpace(c.ExpYear))
	if err != nil || year <= 0 {
		return CardExpiry{}
	}
	if year < 100 {
		year += 2000
	}
	month := 12
	if m := strings.TrimSpace(c.ExpMonth); m != "" {
		if month, err = strconv.Atoi(m); err != nil || month < 1 || month > 12 {
			return CardExpiry{}
		}
	}
	end := time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, now.Location())
	return CardExpiry{Month: month, Year: year, Remaining: end.Sub(now)}
}

package restriction

import (
	"testing"
	"time"
)

func TestActiveAt(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	end := now.Add(2 * time.Hour)
	cases := []struct {
		r    Restriction
		at   time.Time
		want bool
	}{
		{Restriction{}, now, false},
		{Restriction{Active: true}, now, true},                // sem data de fim
		{Restriction{Active: true, EndsAt: &end}, now, true},  // antes do fim
		{Restriction{Active: true, EndsAt: &end}, end, false}, // no fim
		{Restriction{Active: true, EndsAt: &end}, end.Add(time.Hour), false},
		{Restriction{Active: false, EndsAt: &end}, now, false}, // aviso de fim
	}
	for i, c := range cases {
		if got := c.r.activeAt(c.at); got != c.want {
			t.Errorf("caso %d: got %v want %v", i, got, c.want)
		}
	}
}

package domain

import (
	"testing"
	"time"
)

func TestAccountActive(t *testing.T) {
	today := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	day := func(d int) *time.Time { x := today.AddDate(0, 0, d); return &x }
	for _, tt := range []struct {
		name   string
		active bool
		until  *time.Time
		want   bool
	}{
		{"on, no end", true, nil, true},
		{"off", false, nil, false},
		{"last day is today", true, day(0), true},
		{"ended yesterday", true, day(-1), false},
		{"ends later", true, day(30), true},
	} {
		if got := AccountActive(tt.active, tt.until, today); got != tt.want {
			t.Errorf("%s: got %v", tt.name, got)
		}
	}
}

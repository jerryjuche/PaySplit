package store

import (
	"testing"
	"time"
)

func TestExpectedDateForMonthClampsToMonthEnd(t *testing.T) {
	tests := []struct {
		name  string
		year  int
		month time.Month
		day   int
		want  string
	}{
		{name: "regular", year: 2026, month: time.March, day: 15, want: "2026-03-15"},
		{name: "feb non leap", year: 2026, month: time.February, day: 31, want: "2026-02-28"},
		{name: "feb leap", year: 2028, month: time.February, day: 31, want: "2028-02-29"},
		{name: "april", year: 2026, month: time.April, day: 31, want: "2026-04-30"},
		{name: "december", year: 2026, month: time.December, day: 31, want: "2026-12-31"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := expectedDateForMonth(tt.year, tt.month, tt.day).Format("2006-01-02")
			if got != tt.want {
				t.Fatalf("expectedDateForMonth = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestExpectedDateForMonthRollsDecemberForward(t *testing.T) {
	got := expectedDateForMonth(2026, time.December+1, 31)
	if want := "2027-01-31"; got.Format("2006-01-02") != want {
		t.Fatalf("next month date = %s, want %s", got.Format("2006-01-02"), want)
	}
}

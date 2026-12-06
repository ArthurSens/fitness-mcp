package domain

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestCivilDateBoundariesAcrossDST(t *testing.T) {
	for _, tt := range []struct{ zone, date, start, end string }{
		{"America/Sao_Paulo", "2018-11-04", "2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z"},
		{"America/Sao_Paulo", "2026-11-29", "2026-11-29T03:00:00Z", "2026-11-30T03:00:00Z"},
		{"America/New_York", "2026-03-08", "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},
	} {
		loc, err := time.LoadLocation(tt.zone)
		if err != nil {
			t.Fatal(err)
		}
		a, b, err := (Range{StartDate: tt.date, EndDate: tt.date}).Bounds(loc)
		if err != nil {
			t.Fatal(err)
		}
		if time.UnixMilli(a).UTC().Format(time.RFC3339) != tt.start || time.UnixMilli(b).UTC().Format(time.RFC3339) != tt.end {
			t.Fatalf("%s %s: %s to %s", tt.zone, tt.date, time.UnixMilli(a), time.UnixMilli(b))
		}
	}
}

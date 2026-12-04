package timeutil

import (
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseTimestamp(t *testing.T) {
	helsinki := mustLoc(t, "Europe/Helsinki")
	cases := []struct {
		in         string
		want       string
		withOffset bool
	}{
		{"2024-03-15", "2024-03-15T00:00:00+02:00", false},
		{"2024-07-15", "2024-07-15T00:00:00+03:00", false}, // summer time
		{"2024-03-15T10:30:00", "2024-03-15T10:30:00+02:00", false},
		{"2024-03-15 10:30", "2024-03-15T10:30:00+02:00", false},
		{"2024-03-15T10:30:00Z", "2024-03-15T12:30:00+02:00", true},
		{"2024-03-15T23:30:00-05:00", "2024-03-16T06:30:00+02:00", true},
		{" 2024-03-15 ", "2024-03-15T00:00:00+02:00", false},
	}
	for _, c := range cases {
		got, offset, err := ParseTimestamp(c.in, helsinki)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if g := got.In(helsinki).Format(time.RFC3339); g != c.want || offset != c.withOffset {
			t.Errorf("%q: got %s offset=%v, want %s offset=%v", c.in, g, offset, c.want, c.withOffset)
		}
	}
	for _, bad := range []string{"", "15.03.2024", "2024-02-30", "2024-13-01", "yesterday", "2024-03-15T25:00:00Z"} {
		if _, _, err := ParseTimestamp(bad, helsinki); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}

func TestParsePeriod(t *testing.T) {
	ok := map[string]Period{
		"P6Y":   {Years: 6},
		"P18M":  {Months: 18},
		"P90D":  {Days: 90},
		"P2W":   {Days: 14},
		"P1Y6M": {Years: 1, Months: 6},
	}
	for in, want := range ok {
		got, err := ParsePeriod(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got.Years != want.Years || got.Months != want.Months || got.Days != want.Days || got.String() != in {
			t.Errorf("%q: got %+v", in, got)
		}
	}
	for _, bad := range []string{"", "P", "P0Y", "6Y", "P1.5Y", "PT12H", "P-1Y", "P1001Y", "P99999999999999999999Y", "p6y"} {
		if _, err := ParsePeriod(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}

func TestAddToCalendarEdges(t *testing.T) {
	utc := time.UTC
	cases := []struct{ start, period, want string }{
		{"2020-02-29", "P1Y", "2021-03-01"}, // leap day overflows, never ends early
		{"2020-02-29", "P4Y", "2024-02-29"},
		{"2024-01-31", "P1M", "2024-03-02"}, // month end overflows
		{"2023-12-31", "P6Y", "2029-12-31"},
		{"2024-01-01", "P90D", "2024-03-31"},
	}
	for _, c := range cases {
		start, _, _ := ParseTimestamp(c.start, utc)
		p, _ := ParsePeriod(c.period)
		if got := p.AddTo(start).Format("2006-01-02"); got != c.want {
			t.Errorf("%s + %s = %s, want %s", c.start, c.period, got, c.want)
		}
	}
}

func TestAddToAcrossDaylightSavingKeepsLocalMidnight(t *testing.T) {
	helsinki := mustLoc(t, "Europe/Helsinki")
	start, _, _ := ParseTimestamp("2024-03-01", helsinki) // winter time
	p, _ := ParsePeriod("P60D")
	got := p.AddTo(start)
	if got.Format(time.RFC3339) != "2024-04-30T00:00:00+03:00" {
		t.Errorf("got %s; calendar days must not drift by an hour across the DST change", got.Format(time.RFC3339))
	}
}

func TestLoadLocation(t *testing.T) {
	if loc, err := LoadLocation(""); err != nil || loc != time.UTC {
		t.Errorf("empty name should be UTC")
	}
	if _, err := LoadLocation("Mars/Olympus_Mons"); err == nil {
		t.Errorf("unknown zone should fail")
	}
}

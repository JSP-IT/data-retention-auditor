// Package timeutil parses timestamps and ISO 8601 retention periods.
//
// Timestamps with an explicit offset (RFC 3339) are exact instants. Dates and
// timestamps without an offset are interpreted in the policy's time zone, so the
// same manifest gives the same result on every machine.
package timeutil

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	// Embed the IANA time zone database, so results do not depend on the zone
	// files of the machine (Windows and minimal containers often have none).
	_ "time/tzdata"
)

// Layouts accepted for timestamps without an offset, tried in order.
var localLayouts = []string{
	"2006-01-02",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04",
}

// ParseTimestamp parses an RFC 3339 timestamp, or a date or timestamp without an
// offset, which is interpreted in loc. It reports whether the value had an
// explicit offset.
func ParseTimestamp(value string, loc *time.Location) (time.Time, bool, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return time.Time{}, false, errors.New("empty timestamp")
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t, true, nil
	}
	for _, layout := range localLayouts {
		if t, err := time.ParseInLocation(layout, v, loc); err == nil {
			return t, false, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("unrecognised timestamp format (use YYYY-MM-DD or RFC 3339)")
}

// Period is a calendar period such as P6Y or P1Y6M. Only years, months, weeks and
// days are supported: retention periods are calendar periods, not exact durations.
type Period struct {
	Years, Months, Days int
	text                string
}

var periodPattern = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)W)?(?:(\d+)D)?$`)

// ParsePeriod parses an ISO 8601 period with years, months, weeks and days.
func ParsePeriod(value string) (Period, error) {
	v := strings.TrimSpace(value)
	m := periodPattern.FindStringSubmatch(v)
	if m == nil || v == "P" {
		return Period{}, fmt.Errorf("%q is not a supported ISO 8601 period (for example P6Y, P18M, P90D or P1Y6M)", value)
	}
	nums := make([]int, 4)
	for i, s := range m[1:] {
		if s == "" {
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil || n > 1000 {
			return Period{}, fmt.Errorf("%q has a component that is too large", value)
		}
		nums[i] = n
	}
	p := Period{Years: nums[0], Months: nums[1], Days: nums[2]*7 + nums[3], text: v}
	if p.Years == 0 && p.Months == 0 && p.Days == 0 {
		return Period{}, fmt.Errorf("%q is an empty period", value)
	}
	if p.Years*366+p.Months*31+p.Days > 1000*366 {
		return Period{}, fmt.Errorf("%q is longer than 1000 years", value)
	}
	return p, nil
}

// String returns the period as written.
func (p Period) String() string { return p.text }

// AddTo returns t plus the period, using calendar arithmetic in t's location.
// Month ends overflow like Go's time.AddDate: 2020-02-29 + P1Y is 2021-03-01,
// so a record is never treated as expired before a full period has passed.
func (p Period) AddTo(t time.Time) time.Time {
	return t.AddDate(p.Years, p.Months, p.Days)
}

// LessThan reports whether p is shorter than q when both start at from.
func (p Period) LessThan(q Period, from time.Time) bool {
	return p.AddTo(from).Before(q.AddTo(from))
}

// LoadLocation loads an IANA time zone name. An empty name means UTC.
func LoadLocation(name string) (*time.Location, error) {
	if strings.TrimSpace(name) == "" || name == "UTC" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q (use an IANA name such as Europe/Helsinki)", name)
	}
	return loc, nil
}

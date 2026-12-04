package evaluate

import (
	"strings"
	"testing"
	"time"

	"github.com/JSP-IT/data-retention-auditor/internal/inventory"
	"github.com/JSP-IT/data-retention-auditor/internal/policy"
	"github.com/JSP-IT/data-retention-auditor/internal/timeutil"
)

func mustPolicy(t *testing.T, doc string) *policy.Policy {
	t.Helper()
	p, err := policy.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func record(id, category string, fields map[string]string) *inventory.Record {
	if fields == nil {
		fields = map[string]string{}
	}
	return &inventory.Record{ID: id, Path: "data/" + id, Category: category, Fields: fields}
}

func at(t *testing.T, p *policy.Policy, value string) time.Time {
	t.Helper()
	ts, _, err := timeutil.ParseTimestamp(value, p.Location)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func one(t *testing.T, p *policy.Policy, r *inventory.Record, asOf string) Result {
	t.Helper()
	return Evaluate(p, []*inventory.Record{r}, at(t, p, asOf))[0]
}

const simple = `{"version": 1, "timeZone": %q, "rules": [
  {"id": "invoices", "match": {"categories": ["invoice"]}, "retain": "P6Y", "from": "created"}]}`

func policyIn(t *testing.T, zone string) *policy.Policy {
	return mustPolicy(t, strings.Replace(simple, "%q", `"`+zone+`"`, 1))
}

func TestDateBoundaries(t *testing.T) {
	p := policyIn(t, "UTC")
	r := record("R-1", "invoice", map[string]string{"created": "2020-01-15"})
	// Retained for six years: through 2026-01-14, due from the start of 2026-01-15.
	cases := []struct {
		asOf string
		want Status
		days int
	}{
		{"2026-01-14", Compliant, 1},
		{"2026-01-14T23:59:59Z", Compliant, 1},
		{"2026-01-15", Overdue, 0},
		{"2026-01-15T00:00:00Z", Overdue, 0},
		{"2026-02-14", Overdue, 30},
	}
	for _, c := range cases {
		got := one(t, p, r, c.asOf)
		if got.Status != c.want || got.Days != c.days {
			t.Errorf("as of %s: got %s (%d days), want %s (%d days)", c.asOf, got.Status, got.Days, c.want, c.days)
		}
	}
}

func TestLeapDayNeverExpiresEarly(t *testing.T) {
	p := mustPolicy(t, `{"version": 1, "rules": [{"id": "r", "match": {"categories": ["x"]}, "retain": "P1Y", "from": "created"}]}`)
	r := record("R-1", "x", map[string]string{"created": "2020-02-29"})
	if got := one(t, p, r, "2021-02-28"); got.Status != Compliant {
		t.Errorf("2021-02-28: got %s; a year from 29 February has not passed", got.Status)
	}
	if got := one(t, p, r, "2021-03-01"); got.Status != Overdue {
		t.Errorf("2021-03-01: got %s", got.Status)
	}
}

func TestTimeZonesDecideTheBoundaryDay(t *testing.T) {
	// The same instant is 2026-01-14 23:30 in UTC but 2026-01-15 01:30 in Helsinki.
	instant := "2026-01-14T23:30:00Z"
	r := record("R-1", "invoice", map[string]string{"created": "2020-01-15"})
	if got := one(t, policyIn(t, "UTC"), r, instant); got.Status != Compliant {
		t.Errorf("UTC: got %s", got.Status)
	}
	if got := one(t, policyIn(t, "Europe/Helsinki"), r, instant); got.Status != Overdue {
		t.Errorf("Helsinki: got %s", got.Status)
	}
	// A timestamp with an explicit offset is an exact instant in every zone.
	exact := record("R-2", "invoice", map[string]string{"created": "2020-01-14T23:00:00-05:00"}) // 2020-01-15 04:00 UTC
	if got := one(t, policyIn(t, "UTC"), exact, "2026-01-15T03:59:59Z"); got.Status != Compliant {
		t.Errorf("exact instant: got %s", got.Status)
	}
	if got := one(t, policyIn(t, "UTC"), exact, "2026-01-15T04:00:00Z"); got.Status != Overdue {
		t.Errorf("exact instant at expiry: got %s", got.Status)
	}
}

func TestDaylightSavingDoesNotShiftDays(t *testing.T) {
	p := mustPolicy(t, `{"version": 1, "timeZone": "Europe/Helsinki", "rules": [
	  {"id": "r", "match": {"categories": ["x"]}, "retain": "P30D", "from": "created"}]}`)
	r := record("R-1", "x", map[string]string{"created": "2024-03-15"}) // the clock changes on 2024-03-31
	if got := one(t, p, r, "2024-04-13"); got.Status != Compliant || got.Days != 1 {
		t.Errorf("2024-04-13: got %s %d", got.Status, got.Days)
	}
	if got := one(t, p, r, "2024-04-14"); got.Status != Overdue || got.Days != 0 {
		t.Errorf("2024-04-14: got %s %d", got.Status, got.Days)
	}
}

func TestMissingAndInvalidTimestampsAreUnknownNotOverdue(t *testing.T) {
	p := policyIn(t, "UTC")
	missing := one(t, p, record("R-1", "invoice", nil), "2099-01-01")
	if missing.Status != Unknown || missing.ReasonCode != ReasonMissingTimestamp || missing.BasisField != "created" {
		t.Errorf("missing: %+v", missing)
	}
	invalid := one(t, p, record("R-2", "invoice", map[string]string{"created": "15.1.2020"}), "2099-01-01")
	if invalid.Status != Unknown || invalid.ReasonCode != ReasonInvalidTimestamp {
		t.Errorf("invalid: %+v", invalid)
	}
	other := one(t, p, record("R-3", "photo", map[string]string{"created": "2000-01-01"}), "2099-01-01")
	if other.Status != Unknown || other.ReasonCode != ReasonNoMatchingRule {
		t.Errorf("no rule: %+v", other)
	}
}

const conflicting = `{"version": 1, "onConflict": %q, "rules": [
  {"id": "by-category", "match": {"categories": ["invoice"]}, "retain": "P6Y", "from": "created"},
  {"id": "by-path", "match": {"paths": ["data/**"]}, "retain": "P2Y", "from": "modified"}]}`

func TestConflictingRules(t *testing.T) {
	r := record("R-1", "invoice", map[string]string{"created": "2019-01-01", "modified": "2023-06-01"})
	// by-category ends 2025-01-01, by-path ends 2025-06-01.
	longest := one(t, mustPolicy(t, strings.Replace(conflicting, "%q", `"longest"`, 1)), r, "2025-03-01")
	if longest.Status != Compliant || longest.RuleID != "by-path" || len(longest.MatchedRules) != 2 || len(longest.Notes) != 1 {
		t.Errorf("longest: %+v", longest)
	}
	shortest := one(t, mustPolicy(t, strings.Replace(conflicting, "%q", `"shortest"`, 1)), r, "2025-03-01")
	if shortest.Status != Overdue || shortest.RuleID != "by-category" {
		t.Errorf("shortest: %+v", shortest)
	}
	strict := one(t, mustPolicy(t, strings.Replace(conflicting, "%q", `"error"`, 1)), r, "2025-03-01")
	if strict.Status != Unknown || strict.ReasonCode != ReasonConflictingRules {
		t.Errorf("error: %+v", strict)
	}
	// If one of the conflicting rules cannot be evaluated, the result is unknown,
	// because the longest period cannot be known.
	partial := record("R-2", "invoice", map[string]string{"created": "2019-01-01"})
	got := one(t, mustPolicy(t, strings.Replace(conflicting, "%q", `"longest"`, 1)), partial, "2030-01-01")
	if got.Status != Unknown || got.ReasonCode != ReasonMissingTimestamp {
		t.Errorf("partial: %+v", got)
	}
}

const withException = `{"version": 1, "rules": [
  {"id": "invoices", "match": {"categories": ["invoice"]}, "retain": "P1Y", "from": "created"}],
 "exceptions": [
  {"id": "hold", "reason": "Synthetic legal hold", "match": {"ids": ["R-1", "R-3"]}, "until": "2030-06-30"},
  {"id": "ended", "reason": "Old audit", "match": {"ids": ["R-2"]}, "until": "2021-01-31"}]}`

func TestExceptions(t *testing.T) {
	p := mustPolicy(t, withException)
	held := one(t, p, record("R-1", "invoice", map[string]string{"created": "2019-01-01"}), "2025-01-01")
	if held.Status != Exempt || held.ExceptionID != "hold" || held.RuleID != "invoices" || held.RetainUntil == nil {
		t.Errorf("held: %+v", held)
	}
	// An exception also covers records whose data is incomplete.
	heldUnknown := one(t, p, record("R-3", "invoice", nil), "2025-01-01")
	if heldUnknown.Status != Exempt || heldUnknown.ReasonCode != "" {
		t.Errorf("held without timestamp: %+v", heldUnknown)
	}
	// The until date is inclusive.
	if got := one(t, p, record("R-1", "invoice", map[string]string{"created": "2019-01-01"}), "2030-06-30T23:59:59Z"); got.Status != Exempt {
		t.Errorf("last day of the exception: %s", got.Status)
	}
	if got := one(t, p, record("R-1", "invoice", map[string]string{"created": "2019-01-01"}), "2030-07-01"); got.Status != Overdue {
		t.Errorf("after the exception: %s", got.Status)
	}
	expired := one(t, p, record("R-2", "invoice", map[string]string{"created": "2019-01-01"}), "2025-01-01")
	if expired.Status != Overdue || len(expired.Notes) != 1 || !strings.Contains(expired.Notes[0], "ended") {
		t.Errorf("expired exception: %+v", expired)
	}
}

func TestFutureTimestampIsNoted(t *testing.T) {
	p := policyIn(t, "UTC")
	got := one(t, p, record("R-1", "invoice", map[string]string{"created": "2030-01-01"}), "2025-01-01")
	if got.Status != Compliant || len(got.Notes) != 1 {
		t.Errorf("future: %+v", got)
	}
}

func TestSummarise(t *testing.T) {
	p := policyIn(t, "UTC")
	recs := []*inventory.Record{
		record("A", "invoice", map[string]string{"created": "2000-01-01"}),
		record("B", "invoice", map[string]string{"created": "2024-01-01"}),
		record("C", "invoice", nil),
		record("D", "other", nil),
	}
	s := Summarise(Evaluate(p, recs, at(t, p, "2025-01-01")))
	if s.Overdue != 1 || s.Compliant != 1 || s.Unknown != 2 || s.UnknownReasons[ReasonMissingTimestamp] != 1 || s.UnknownReasons[ReasonNoMatchingRule] != 1 {
		t.Errorf("summary: %+v", s)
	}
}

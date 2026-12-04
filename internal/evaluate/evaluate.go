// Package evaluate classifies inventory records against a retention policy at an
// explicit evaluation time. It only computes; it never touches the data the
// records describe.
package evaluate

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/JSP-IT/data-retention-auditor/internal/inventory"
	"github.com/JSP-IT/data-retention-auditor/internal/policy"
	"github.com/JSP-IT/data-retention-auditor/internal/timeutil"
)

// Status is the classification of one record.
type Status string

// Record statuses.
const (
	// Compliant: the retention period has not ended at the evaluation time.
	Compliant Status = "compliant"
	// Overdue: the retention period ended on or before the evaluation time.
	Overdue Status = "overdue"
	// Exempt: an active policy exception (for example a legal hold) applies.
	Exempt Status = "exempt"
	// Unknown: the policy cannot be applied; Reason says why. Never a violation.
	Unknown Status = "unknown"
)

// Reasons for Unknown.
const (
	ReasonMissingTimestamp = "missing-timestamp"
	ReasonInvalidTimestamp = "invalid-timestamp"
	ReasonNoMatchingRule   = "no-matching-rule"
	ReasonConflictingRules = "conflicting-rules"
)

// Result is the evaluation of one record.
type Result struct {
	Record       *inventory.Record
	Status       Status
	ReasonCode   string // set for Unknown
	Reason       string // human-readable explanation
	RuleID       string // the rule that decided the result, if any
	MatchedRules []string
	BasisField   string
	Basis        *time.Time
	RetainUntil  *time.Time
	// Days is the number of calendar days the record is overdue (Overdue) or
	// has left (Compliant), in the policy's time zone.
	Days            int
	ExceptionID     string
	ExceptionReason string
	Notes           []string
}

type candidate struct {
	rule  *policy.Rule
	basis time.Time
	until time.Time
}

// Evaluate classifies every record at asOf. Results are in input order.
func Evaluate(p *policy.Policy, records []*inventory.Record, asOf time.Time) []Result {
	results := make([]Result, 0, len(records))
	for _, rec := range records {
		results = append(results, evaluateOne(p, rec, asOf))
	}
	return results
}

func evaluateOne(p *policy.Policy, rec *inventory.Record, asOf time.Time) Result {
	res := Result{Record: rec}
	loc := p.Location

	var matched []*policy.Rule
	for i := range p.Rules {
		if p.Rules[i].Match.Matches(rec) {
			matched = append(matched, &p.Rules[i])
			res.MatchedRules = append(res.MatchedRules, p.Rules[i].ID)
		}
	}

	// Exceptions take precedence over everything else, including missing data.
	for i := range p.Exceptions {
		e := &p.Exceptions[i]
		if !e.Match.Matches(rec) {
			continue
		}
		if e.UntilTime != nil && !asOf.Before(*e.UntilTime) {
			res.Notes = append(res.Notes, fmt.Sprintf("exception %s ended before the evaluation time", e.ID))
			continue
		}
		if res.ExceptionID == "" {
			res.ExceptionID, res.ExceptionReason = e.ID, e.Reason
		}
	}

	// Work out the retention period first, so exempt records still show it.
	decided := decide(p, rec, matched, loc, &res)
	if res.ExceptionID != "" {
		res.Status = Exempt
		res.ReasonCode = ""
		res.Reason = "exception " + res.ExceptionID + ": " + res.ExceptionReason
		if decided != nil {
			res.RuleID = decided.rule.ID
		}
		return res
	}
	if decided == nil {
		res.Status = Unknown
		return res
	}
	res.RuleID = decided.rule.ID
	if decided.basis.After(asOf) {
		res.Notes = append(res.Notes, fmt.Sprintf("the %s timestamp is after the evaluation time", decided.rule.From))
	}
	if asOf.Before(decided.until) {
		res.Status = Compliant
		res.Days = civilDays(asOf, decided.until, loc)
		res.Reason = fmt.Sprintf("retained by rule %s until %s", decided.rule.ID, decided.until.In(loc).Format("2006-01-02"))
	} else {
		res.Status = Overdue
		res.Days = civilDays(decided.until, asOf, loc)
		res.Reason = fmt.Sprintf("the %s retention period of rule %s ended on %s", decided.rule.Retain, decided.rule.ID,
			decided.until.In(loc).Format("2006-01-02"))
	}
	return res
}

// decide picks the governing rule and its retention end. It returns nil, with
// the result's ReasonCode and Reason set, when that is not possible.
func decide(p *policy.Policy, rec *inventory.Record, matched []*policy.Rule, loc *time.Location, res *Result) *candidate {
	if len(matched) == 0 {
		res.ReasonCode = ReasonNoMatchingRule
		res.Reason = "no rule in the policy matches this record"
		return nil
	}
	if len(matched) > 1 && p.OnConflict == policy.ConflictError {
		res.ReasonCode = ReasonConflictingRules
		res.Reason = "rules " + strings.Join(res.MatchedRules, ", ") + " all match and the policy's onConflict is \"error\""
		return nil
	}
	candidates := make([]candidate, 0, len(matched))
	for _, r := range matched {
		raw, ok := rec.Fields[r.From]
		if !ok || strings.TrimSpace(raw) == "" {
			res.ReasonCode = ReasonMissingTimestamp
			res.Reason = fmt.Sprintf("the %s timestamp needed by rule %s is not available", r.From, r.ID)
			res.BasisField = r.From
			return nil
		}
		t, _, err := timeutil.ParseTimestamp(raw, loc)
		if err != nil {
			res.ReasonCode = ReasonInvalidTimestamp
			res.Reason = fmt.Sprintf("the %s timestamp needed by rule %s could not be read: %v", r.From, r.ID, err)
			res.BasisField = r.From
			return nil
		}
		local := t.In(loc)
		candidates = append(candidates, candidate{rule: r, basis: local, until: r.Period.AddTo(local)})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if !candidates[i].until.Equal(candidates[j].until) {
			if p.OnConflict == policy.ConflictShortest {
				return candidates[i].until.Before(candidates[j].until)
			}
			return candidates[i].until.After(candidates[j].until)
		}
		return candidates[i].rule.ID < candidates[j].rule.ID
	})
	chosen := candidates[0]
	if len(candidates) > 1 {
		res.Notes = append(res.Notes, fmt.Sprintf("rules %s match; %s applies (onConflict: %s)",
			strings.Join(res.MatchedRules, ", "), chosen.rule.ID, p.OnConflict))
	}
	res.BasisField = chosen.rule.From
	basis, until := chosen.basis, chosen.until
	res.Basis, res.RetainUntil = &basis, &until
	return &chosen
}

// civilDays counts calendar days from a to b (b after a) in loc.
func civilDays(a, b time.Time, loc *time.Location) int {
	ya, ma, da := a.In(loc).Date()
	yb, mb, db := b.In(loc).Date()
	start := time.Date(ya, ma, da, 0, 0, 0, 0, time.UTC)
	end := time.Date(yb, mb, db, 0, 0, 0, 0, time.UTC)
	return int(end.Sub(start).Hours() / 24)
}

// Summary counts results by status and unknown reason.
type Summary struct {
	Compliant, Overdue, Exempt, Unknown int
	UnknownReasons                      map[string]int
}

// Summarise counts the results.
func Summarise(results []Result) Summary {
	s := Summary{UnknownReasons: map[string]int{}}
	for _, r := range results {
		switch r.Status {
		case Compliant:
			s.Compliant++
		case Overdue:
			s.Overdue++
		case Exempt:
			s.Exempt++
		case Unknown:
			s.Unknown++
			s.UnknownReasons[r.ReasonCode]++
		}
	}
	return s
}

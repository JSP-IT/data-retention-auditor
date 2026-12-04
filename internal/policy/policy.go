// Package policy loads and validates user-defined retention policies.
//
// A policy is a statement of the user's own rules. The tool never infers legal
// retention requirements; it only applies the periods written in the policy.
package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/JSP-IT/data-retention-auditor/internal/timeutil"
)

// SchemaVersion is the supported policy file version.
const SchemaVersion = 1

// MaxPolicyBytes is the largest policy file accepted.
const MaxPolicyBytes = 4 << 20

// Conflict strategies for records that match more than one rule.
const (
	ConflictLongest  = "longest"
	ConflictShortest = "shortest"
	ConflictError    = "error"
)

// Match selects records. Every given criterion must match; a list matches when
// any of its values matches. An empty match is not allowed.
type Match struct {
	Categories []string          `json:"categories,omitempty"`
	Paths      []string          `json:"paths,omitempty"`
	IDs        []string          `json:"ids,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// Rule is one retention rule.
type Rule struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Match       Match  `json:"match"`
	Retain      string `json:"retain"`
	From        string `json:"from"`

	Period timeutil.Period `json:"-"`
}

// Exception exempts matching records, for example a legal hold. An exception
// without an end date applies until it is removed from the policy.
type Exception struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
	Match  Match  `json:"match"`
	Until  string `json:"until,omitempty"`

	UntilTime *time.Time `json:"-"`
}

// Redaction configures what reports reveal about records.
type Redaction struct {
	Paths string `json:"paths,omitempty"` // keep (default), hash or remove
	IDs   string `json:"ids,omitempty"`   // keep (default), hash or remove
}

// Policy is a validated retention policy.
type Policy struct {
	Version    int         `json:"version"`
	Name       string      `json:"name,omitempty"`
	TimeZone   string      `json:"timeZone,omitempty"`
	OnConflict string      `json:"onConflict,omitempty"`
	Rules      []Rule      `json:"rules"`
	Exceptions []Exception `json:"exceptions,omitempty"`
	Redaction  Redaction   `json:"redaction,omitempty"`

	Location *time.Location `json:"-"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var fieldPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// Parse reads and validates a policy document.
func Parse(r io.Reader) (*Policy, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxPolicyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the policy: %w", err)
	}
	if len(data) > MaxPolicyBytes {
		return nil, fmt.Errorf("the policy is larger than %d bytes", MaxPolicyBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("the policy is not valid JSON for this format: %w", err)
	}
	if dec.More() {
		return nil, errors.New("the policy has content after the JSON object")
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (p *Policy) validate() error {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if p.Version != SchemaVersion {
		add("version must be %d", SchemaVersion)
	}
	loc, err := timeutil.LoadLocation(p.TimeZone)
	if err != nil {
		add("timeZone: %v", err)
		loc = time.UTC
	}
	p.Location = loc
	switch p.OnConflict {
	case "":
		p.OnConflict = ConflictLongest
	case ConflictLongest, ConflictShortest, ConflictError:
	default:
		add("onConflict must be %q, %q or %q", ConflictLongest, ConflictShortest, ConflictError)
	}
	if len(p.Rules) == 0 {
		add("the policy has no rules")
	}
	seen := map[string]bool{}
	for i := range p.Rules {
		r := &p.Rules[i]
		where := fmt.Sprintf("rules[%d]", i)
		if !idPattern.MatchString(r.ID) {
			add("%s.id must be 1-64 letters, digits, '.', '_' or '-'", where)
		} else if seen[r.ID] {
			add("rule id %q is used more than once", r.ID)
		}
		seen[r.ID] = true
		period, err := timeutil.ParsePeriod(r.Retain)
		if err != nil {
			add("%s.retain: %v", where, err)
		}
		r.Period = period
		if !fieldPattern.MatchString(r.From) {
			add("%s.from must name a timestamp field such as created or modified", where)
		}
		validateMatch(r.Match, where, add)
	}
	exceptionIDs := map[string]bool{}
	for i := range p.Exceptions {
		e := &p.Exceptions[i]
		where := fmt.Sprintf("exceptions[%d]", i)
		if !idPattern.MatchString(e.ID) {
			add("%s.id must be 1-64 letters, digits, '.', '_' or '-'", where)
		} else if exceptionIDs[e.ID] || seen[e.ID] {
			add("id %q is used more than once", e.ID)
		}
		exceptionIDs[e.ID] = true
		if strings.TrimSpace(e.Reason) == "" {
			add("%s.reason is required, so that every exemption is explained", where)
		}
		if e.Until != "" {
			t, _, err := timeutil.ParseTimestamp(e.Until, loc)
			if err != nil {
				add("%s.until: %v", where, err)
			} else {
				if len(strings.TrimSpace(e.Until)) == len("2006-01-02") {
					// A date is inclusive: the exception applies for the whole day.
					t = t.AddDate(0, 0, 1)
				}
				e.UntilTime = &t
			}
		}
		validateMatch(e.Match, where, add)
	}
	for _, mode := range []struct{ name, value string }{{"redaction.paths", p.Redaction.Paths}, {"redaction.ids", p.Redaction.IDs}} {
		switch mode.value {
		case "", "keep", "hash", "remove":
		default:
			add("%s must be keep, hash or remove", mode.name)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("invalid policy:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

func validateMatch(m Match, where string, add func(string, ...any)) {
	if len(m.Categories) == 0 && len(m.Paths) == 0 && len(m.IDs) == 0 && len(m.Attributes) == 0 {
		add("%s.match needs at least one of categories, paths, ids or attributes", where)
	}
	for _, g := range m.Paths {
		if err := checkGlob(g); err != nil {
			add("%s.match.paths: %v", where, err)
		}
	}
	for k := range m.Attributes {
		if !fieldPattern.MatchString(k) {
			add("%s.match.attributes: %q is not a valid attribute name", where, k)
		}
	}
}

// Record is the view of an inventory record that matching needs.
type Record interface {
	RecordID() string
	RecordPath() string
	RecordCategory() string
	Attribute(name string) (string, bool)
}

// Matches reports whether a record satisfies every criterion of m.
func (m Match) Matches(r Record) bool {
	if len(m.Categories) > 0 && !containsFold(m.Categories, r.RecordCategory()) {
		return false
	}
	if len(m.IDs) > 0 && !contains(m.IDs, r.RecordID()) {
		return false
	}
	if len(m.Paths) > 0 {
		ok := false
		for _, g := range m.Paths {
			if GlobMatch(g, r.RecordPath()) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	keys := make([]string, 0, len(m.Attributes))
	for k := range m.Attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, ok := r.Attribute(k)
		if !ok || !strings.EqualFold(v, m.Attributes[k]) {
			return false
		}
	}
	return true
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func checkGlob(g string) error {
	if g == "" {
		return errors.New("empty pattern")
	}
	if strings.Count(g, "**") > 4 {
		return fmt.Errorf("%q has more than four ** segments", g)
	}
	for _, seg := range strings.Split(g, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("%q is not a valid pattern", g)
		}
	}
	return nil
}

// GlobMatch matches a slash-separated path against a pattern in which "*" and
// "?" match within one segment and "**" matches any number of segments.
// Matching is case-sensitive, like most storage systems.
func GlobMatch(pattern, name string) bool {
	return globSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func globSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(segs); i++ {
				if globSegments(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

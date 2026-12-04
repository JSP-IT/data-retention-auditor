package policy

import (
	"strings"
	"testing"
)

const validPolicy = `{
  "version": 1,
  "name": "Synthetic policy",
  "timeZone": "Europe/Helsinki",
  "rules": [
    {"id": "invoices", "match": {"categories": ["invoice"]}, "retain": "P6Y", "from": "created"},
    {"id": "logs", "match": {"paths": ["logs/**/*.log"]}, "retain": "P90D", "from": "modified"}
  ],
  "exceptions": [
    {"id": "hold-1", "reason": "Synthetic legal hold", "match": {"ids": ["R-9"]}, "until": "2027-06-30"}
  ],
  "redaction": {"paths": "hash"}
}`

func TestParseValidPolicy(t *testing.T) {
	p, err := Parse(strings.NewReader(validPolicy))
	if err != nil {
		t.Fatal(err)
	}
	if p.OnConflict != ConflictLongest || p.Location.String() != "Europe/Helsinki" || len(p.Rules) != 2 {
		t.Fatalf("unexpected policy: %+v", p)
	}
	if p.Rules[0].Period.Years != 6 {
		t.Errorf("period not parsed")
	}
	// A date "until" is inclusive: it ends at the start of the next day.
	if got := p.Exceptions[0].UntilTime.Format("2006-01-02T15:04:05Z07:00"); got != "2027-07-01T00:00:00+03:00" {
		t.Errorf("until = %s", got)
	}
}

func TestInvalidPolicies(t *testing.T) {
	cases := map[string]string{
		"version":            `{"version": 2, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`,
		"no rules":           `{"version": 1, "rules": []}`,
		"unknown field":      `{"version": 1, "rule": [], "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`,
		"bad period":         `{"version": 1, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"6 years","from":"created"}]}`,
		"duplicate rule":     `{"version": 1, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"},{"id":"a","match":{"categories":["y"]},"retain":"P1Y","from":"created"}]}`,
		"empty match":        `{"version": 1, "rules": [{"id":"a","match":{},"retain":"P1Y","from":"created"}]}`,
		"bad zone":           `{"version": 1, "timeZone": "Nowhere/City", "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`,
		"bad conflict":       `{"version": 1, "onConflict": "random", "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`,
		"exception reason":   `{"version": 1, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}], "exceptions": [{"id":"e","reason":"","match":{"ids":["1"]}}]}`,
		"bad glob":           `{"version": 1, "rules": [{"id":"a","match":{"paths":["logs/[a"]},"retain":"P1Y","from":"created"}]}`,
		"too many globstars": `{"version": 1, "rules": [{"id":"a","match":{"paths":["**/**/**/**/**/x"]},"retain":"P1Y","from":"created"}]}`,
		"bad redaction":      `{"version": 1, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}], "redaction": {"paths": "blur"}}`,
		"trailing content":   `{"version": 1, "rules": [{"id":"a","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]} {}`,
		"not json":           `version: 1`,
	}
	for name, doc := range cases {
		if _, err := Parse(strings.NewReader(doc)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestProblemsAreAllReportedTogether(t *testing.T) {
	_, err := Parse(strings.NewReader(`{"version": 1, "timeZone": "Nowhere/City", "rules": [{"id":"a","match":{},"retain":"x","from":"created"}]}`))
	if err == nil || strings.Count(err.Error(), "\n  - ") < 3 {
		t.Fatalf("expected several problems in one error, got %v", err)
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"logs/**/*.log", "logs/app.log", true},
		{"logs/**/*.log", "logs/2024/01/app.log", true},
		{"logs/**/*.log", "logs/2024/app.txt", false},
		{"logs/*.log", "logs/2024/app.log", false},
		{"**", "any/thing", true},
		{"finance/invoices/*", "finance/invoices/2024.pdf", true},
		{"finance/invoices/*", "Finance/invoices/2024.pdf", false},
		{"hr/??/*.pdf", "hr/fi/contract.pdf", true},
	}
	for _, c := range cases {
		if got := GlobMatch(c.pattern, c.name); got != c.want {
			t.Errorf("GlobMatch(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
}

type rec struct {
	id, path, category string
	attrs              map[string]string
}

func (r rec) RecordID() string       { return r.id }
func (r rec) RecordPath() string     { return r.path }
func (r rec) RecordCategory() string { return r.category }
func (r rec) Attribute(n string) (string, bool) {
	v, ok := r.attrs[n]
	return v, ok
}

func TestMatchRequiresEveryCriterion(t *testing.T) {
	m := Match{Categories: []string{"Invoice"}, Paths: []string{"finance/**"}, Attributes: map[string]string{"country": "fi"}}
	good := rec{"1", "finance/2024/a.pdf", "invoice", map[string]string{"country": "FI"}}
	if !m.Matches(good) {
		t.Errorf("should match (categories and attribute values are case-insensitive)")
	}
	for _, r := range []rec{
		{"1", "finance/a.pdf", "receipt", map[string]string{"country": "FI"}},
		{"1", "hr/a.pdf", "invoice", map[string]string{"country": "FI"}},
		{"1", "finance/a.pdf", "invoice", map[string]string{"country": "SE"}},
		{"1", "finance/a.pdf", "invoice", nil},
	} {
		if m.Matches(r) {
			t.Errorf("should not match %+v", r)
		}
	}
}

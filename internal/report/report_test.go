package report

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JSP-IT/data-retention-auditor/internal/evaluate"
	"github.com/JSP-IT/data-retention-auditor/internal/inventory"
	"github.com/JSP-IT/data-retention-auditor/internal/policy"
	"github.com/JSP-IT/data-retention-auditor/internal/redact"
)

func input(t *testing.T, records ...*inventory.Record) Input {
	t.Helper()
	p, err := policy.Parse(strings.NewReader(`{"version":1,"rules":[{"id":"r","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return Input{ToolVersion: "test", Policy: p, PolicyLabel: "p.json", InventoryLabel: "i.csv", InventoryFormat: "csv",
		AsOf: asOf, Results: evaluate.Evaluate(p, records, asOf), Paths: redact.New("", nil), IDs: redact.New("", nil)}
}

func TestMarkdownEscapesInventoryValues(t *testing.T) {
	hostile := &inventory.Record{ID: "id|`x`[link](javascript:x)", Path: "a|b/<img src=x>\n# heading\u202e", Category: "x",
		Fields: map[string]string{"created": "2000-01-01"}}
	md := string(Markdown(input(t, hostile)))
	// Inside code spans GitHub renders nothing, so only text outside them can inject markup.
	outside := regexp.MustCompile("`[^`\n]*`").ReplaceAllString(md, "")
	for _, bad := range []string{"<img", "[link](javascript"} {
		if strings.Contains(outside, bad) {
			t.Errorf("unescaped %q in Markdown", bad)
		}
	}
	for _, bad := range []string{"\n# heading", "\u202e"} {
		if strings.Contains(md, bad) {
			t.Errorf("%q must not reach the report", bad)
		}
	}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "| ") && strings.Contains(line, "a\\|b") {
			if strings.Count(line, " | ") != 6 {
				t.Errorf("a table row was split by inventory content: %q", line)
			}
		}
	}
}

func TestReportsAreDeterministicAndOrdered(t *testing.T) {
	recs := []*inventory.Record{
		{ID: "C", Path: "c", Category: "x", Fields: map[string]string{"created": "2025-06-01"}},
		{ID: "B", Path: "b", Category: "y", Fields: map[string]string{}},
		{ID: "A", Path: "a", Category: "x", Fields: map[string]string{"created": "2000-01-01"}},
	}
	first, _ := JSON(input(t, recs...))
	reversed := []*inventory.Record{recs[2], recs[1], recs[0]}
	second, _ := JSON(input(t, reversed...))
	if string(first) != string(second) {
		t.Errorf("record order in the manifest must not change the report")
	}
	s := string(first)
	if !(strings.Index(s, `"id": "A"`) < strings.Index(s, `"id": "B"`) && strings.Index(s, `"id": "B"`) < strings.Index(s, `"id": "C"`)) {
		t.Errorf("expected overdue, unknown, compliant order")
	}
	if string(Markdown(input(t, recs...))) != string(Markdown(input(t, reversed...))) {
		t.Errorf("Markdown must be deterministic too")
	}
}

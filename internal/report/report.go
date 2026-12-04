// Package report writes deterministic Markdown and versioned JSON reports.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/JSP-IT/data-retention-auditor/internal/evaluate"
	"github.com/JSP-IT/data-retention-auditor/internal/policy"
	"github.com/JSP-IT/data-retention-auditor/internal/redact"
)

// Version is the JSON report format version.
const Version = "1.0"

// Notice is included in every report.
const Notice = "This report applies the retention periods written in the supplied policy to the supplied inventory. " +
	"It does not determine legal retention requirements and does not establish compliance with the GDPR or any " +
	"other regulation. No data was accessed, changed, moved or deleted: only the inventory and policy files were read."

// Input describes one evaluation run.
type Input struct {
	ToolVersion     string
	Policy          *policy.Policy
	PolicyLabel     string
	InventoryLabel  string
	InventoryFormat string
	AsOf            time.Time
	Results         []evaluate.Result
	Paths, IDs      redact.Redactor
}

var statusOrder = map[evaluate.Status]int{evaluate.Overdue: 0, evaluate.Unknown: 1, evaluate.Exempt: 2, evaluate.Compliant: 3}

// sorted returns results ordered by status, then path, then id (before redaction),
// so reports are deterministic regardless of manifest order.
func sorted(results []evaluate.Result) []evaluate.Result {
	out := append([]evaluate.Result(nil), results...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if statusOrder[a.Status] != statusOrder[b.Status] {
			return statusOrder[a.Status] < statusOrder[b.Status]
		}
		if a.Record.Path != b.Record.Path {
			return a.Record.Path < b.Record.Path
		}
		return a.Record.ID < b.Record.ID
	})
	return out
}

func formatTime(t *time.Time, in Input) any {
	if t == nil {
		return nil
	}
	return t.In(in.Policy.Location).Format(time.RFC3339)
}

// JSON writes the versioned JSON report.
func JSON(in Input) ([]byte, error) {
	summary := evaluate.Summarise(in.Results)
	reasons := map[string]int{}
	for k, v := range summary.UnknownReasons {
		reasons[k] = v
	}
	type exception struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	type basis struct {
		Field string `json:"field"`
		Value any    `json:"value"`
	}
	type record struct {
		ID           string     `json:"id"`
		Path         string     `json:"path"`
		Category     string     `json:"category"`
		Status       string     `json:"status"`
		Reason       string     `json:"reason"`
		ReasonCode   *string    `json:"reasonCode"`
		Rule         *string    `json:"rule"`
		MatchedRules []string   `json:"matchedRules"`
		Basis        *basis     `json:"basis"`
		RetainUntil  any        `json:"retainUntil"`
		DaysOverdue  *int       `json:"daysOverdue"`
		DaysLeft     *int       `json:"daysRemaining"`
		Exception    *exception `json:"exception"`
		Notes        []string   `json:"notes"`
	}
	records := make([]record, 0, len(in.Results))
	for _, r := range sorted(in.Results) {
		rec := record{
			ID:           in.IDs.Apply(r.Record.ID),
			Path:         in.Paths.Apply(r.Record.Path),
			Category:     r.Record.Category,
			Status:       string(r.Status),
			Reason:       redactReason(r, in),
			MatchedRules: append([]string{}, r.MatchedRules...),
			RetainUntil:  formatTime(r.RetainUntil, in),
			Notes:        append([]string{}, r.Notes...),
		}
		if r.ReasonCode != "" {
			code := r.ReasonCode
			rec.ReasonCode = &code
		}
		if r.RuleID != "" {
			id := r.RuleID
			rec.Rule = &id
		}
		if r.BasisField != "" {
			rec.Basis = &basis{Field: r.BasisField, Value: formatTime(r.Basis, in)}
		}
		switch r.Status {
		case evaluate.Overdue:
			d := r.Days
			rec.DaysOverdue = &d
		case evaluate.Compliant:
			d := r.Days
			rec.DaysLeft = &d
		}
		if r.ExceptionID != "" {
			rec.Exception = &exception{ID: r.ExceptionID, Reason: r.ExceptionReason}
		}
		records = append(records, rec)
	}
	doc := map[string]any{
		"reportVersion": Version,
		"tool":          map[string]string{"name": "data-retention-auditor", "version": in.ToolVersion},
		"evaluation": map[string]any{
			"asOf":     in.AsOf.In(in.Policy.Location).Format(time.RFC3339),
			"timeZone": in.Policy.Location.String(),
			"policy": map[string]any{
				"file": in.PolicyLabel, "name": in.Policy.Name, "rules": len(in.Policy.Rules),
				"exceptions": len(in.Policy.Exceptions), "onConflict": in.Policy.OnConflict,
			},
			"inventory": map[string]any{"file": in.InventoryLabel, "format": in.InventoryFormat, "records": len(in.Results)},
			"redaction": map[string]any{"paths": in.Paths.Mode(), "ids": in.IDs.Mode(), "keyedHash": in.Paths.Keyed() || in.IDs.Keyed()},
		},
		"summary": map[string]any{
			"compliant": summary.Compliant, "overdue": summary.Overdue, "exempt": summary.Exempt,
			"unknown": summary.Unknown, "unknownReasons": reasons,
		},
		"records": records,
		"notice":  Notice,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(true)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// redactReason removes the record id from reason texts when ids are redacted.
// Reasons are built from rule ids, field names and dates, never from paths.
func redactReason(r evaluate.Result, in Input) string {
	reason := r.Reason
	if in.IDs.Mode() != redact.Keep && r.Record.ID != "" {
		reason = strings.ReplaceAll(reason, r.Record.ID, in.IDs.Apply(r.Record.ID))
	}
	return reason
}

// Markdown writes the Markdown report.
func Markdown(in Input) []byte {
	s := evaluate.Summarise(in.Results)
	var b strings.Builder
	loc := in.Policy.Location
	b.WriteString("# Data retention audit\n\n")
	fmt.Fprintf(&b, "- **Evaluation time:** %s (%s)\n", in.AsOf.In(loc).Format(time.RFC3339), md(loc.String()))
	name := in.Policy.Name
	if name == "" {
		name = in.PolicyLabel
	}
	fmt.Fprintf(&b, "- **Policy:** %s (%d rules, %d exceptions, on conflict: %s)\n", md(name), len(in.Policy.Rules),
		len(in.Policy.Exceptions), in.Policy.OnConflict)
	fmt.Fprintf(&b, "- **Inventory:** %s (%s, %d records)\n", md(in.InventoryLabel), in.InventoryFormat, len(in.Results))
	fmt.Fprintf(&b, "- **Redaction:** paths %s, ids %s\n", in.Paths.Mode(), in.IDs.Mode())
	fmt.Fprintf(&b, "- **Tool:** data-retention-auditor %s\n\n", md(in.ToolVersion))

	b.WriteString("| Status | Records | Meaning |\n|---|---:|---|\n")
	fmt.Fprintf(&b, "| Overdue | %d | The retention period ended on or before the evaluation time. |\n", s.Overdue)
	fmt.Fprintf(&b, "| Unknown | %d | The policy could not be applied (see reasons). Not a violation. |\n", s.Unknown)
	fmt.Fprintf(&b, "| Exempt | %d | An active policy exception applies. |\n", s.Exempt)
	fmt.Fprintf(&b, "| Compliant | %d | Still within its retention period. |\n\n", s.Compliant)
	if s.Unknown > 0 {
		keys := make([]string, 0, len(s.UnknownReasons))
		for k := range s.UnknownReasons {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("Unknown reasons: ")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%s %d", k, s.UnknownReasons[k])
		}
		b.WriteString(".\n\n")
	}

	results := sorted(in.Results)
	section := func(status evaluate.Status, title string, header string, row func(evaluate.Result) string, collapse bool) {
		var rows []string
		for _, r := range results {
			if r.Status == status {
				rows = append(rows, row(r))
			}
		}
		if len(rows) == 0 {
			return
		}
		if collapse {
			fmt.Fprintf(&b, "<details>\n<summary>%s (%d)</summary>\n\n", title, len(rows))
		} else {
			fmt.Fprintf(&b, "## %s (%d)\n\n", title, len(rows))
		}
		b.WriteString(header)
		for _, row := range rows {
			b.WriteString(row)
		}
		if collapse {
			b.WriteString("\n</details>\n")
		}
		b.WriteString("\n")
	}
	date := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(loc).Format("2006-01-02")
	}
	id := func(r evaluate.Result) string { return code(in.IDs.Apply(r.Record.ID)) }
	path := func(r evaluate.Result) string { return code(in.Paths.Apply(r.Record.Path)) }

	section(evaluate.Overdue, "Overdue",
		"| ID | Path | Category | Rule | Basis | Retain until | Overdue by |\n|---|---|---|---|---|---|---:|\n",
		func(r evaluate.Result) string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s %s | %s | %d days |\n", id(r), path(r), md(r.Record.Category),
				code(r.RuleID), md(r.BasisField), date(r.Basis), date(r.RetainUntil), r.Days)
		}, false)
	section(evaluate.Unknown, "Unknown",
		"| ID | Path | Category | Reason code | Explanation |\n|---|---|---|---|---|\n",
		func(r evaluate.Result) string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s |\n", id(r), path(r), md(r.Record.Category), code(r.ReasonCode),
				md(redactReason(r, in)))
		}, false)
	section(evaluate.Exempt, "Exempt",
		"| ID | Path | Category | Exception | Reason | Would be retained until |\n|---|---|---|---|---|---|\n",
		func(r evaluate.Result) string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", id(r), path(r), md(r.Record.Category),
				code(r.ExceptionID), md(r.ExceptionReason), date(r.RetainUntil))
		}, false)
	section(evaluate.Compliant, "Compliant",
		"| ID | Path | Category | Rule | Retain until | Days left |\n|---|---|---|---|---|---:|\n",
		func(r evaluate.Result) string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s | %d |\n", id(r), path(r), md(r.Record.Category), code(r.RuleID),
				date(r.RetainUntil), r.Days)
		}, true)

	var notes []string
	for _, r := range results {
		for _, n := range r.Notes {
			notes = append(notes, fmt.Sprintf("- %s: %s\n", id(r), md(n)))
		}
	}
	if len(notes) > 0 {
		fmt.Fprintf(&b, "## Notes (%d)\n\n", len(notes))
		for _, n := range notes {
			b.WriteString(n)
		}
		b.WriteString("\n")
	}
	b.WriteString("> " + Notice + "\n")
	return []byte(b.String())
}

// md escapes text for Markdown table cells and inline text.
func md(s string) string {
	var b strings.Builder
	for _, r := range clean(s) {
		if strings.ContainsRune("\\`*_{}[]()<>#+!|~&@", r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// code renders a value as an inline code span, or escaped text if it contains a backtick.
func code(s string) string {
	c := clean(s)
	if c == "" {
		return ""
	}
	if strings.Contains(c, "`") {
		return md(c)
	}
	return "`" + strings.ReplaceAll(c, "|", "\\|") + "`"
}

// clean replaces control and bidirectional formatting characters.
func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			b.WriteString("\\u" + strconv.FormatInt(int64(r), 16))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

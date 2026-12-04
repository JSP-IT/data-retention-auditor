package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regenerate the expected example reports after an intentional change with:
//
//	UPDATE_GOLDEN=1 go test ./cmd/retention-auditor
const examples = "../../examples"

func runCLI(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, func(k string) string { return env[k] })
	return code, stdout.String(), stderr.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join(examples, "expected", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		t.Errorf("%s differs from the expected report; run UPDATE_GOLDEN=1 go test ./cmd/retention-auditor after an intentional change", name)
	}
}

func evaluateArgs(extra ...string) []string {
	return append([]string{"evaluate", "--policy", filepath.Join(examples, "policy.json"),
		"--inventory", filepath.Join(examples, "inventory.csv"), "--as-of", "2026-12-04"}, extra...)
}

func TestExampleReports(t *testing.T) {
	code, md, _ := runCLI(t, nil, evaluateArgs()...)
	if code != exitFailOn {
		t.Errorf("overdue records exist, exit code %d", code)
	}
	golden(t, "report.md", md)
	_, js, _ := runCLI(t, nil, evaluateArgs("--format", "json")...)
	golden(t, "report.json", js)
	_, redacted, _ := runCLI(t, map[string]string{redactKeyEnv: "synthetic-example-key"},
		evaluateArgs("--redact-paths", "hash", "--redact-ids", "remove")...)
	golden(t, "report-redacted.md", redacted)
}

func TestCSVAndJSONInventoriesGiveTheSameReport(t *testing.T) {
	_, fromCSV, _ := runCLI(t, nil, evaluateArgs("--format", "json")...)
	args := evaluateArgs("--format", "json")
	args[4] = filepath.Join(examples, "inventory.json")
	_, fromJSON, _ := runCLI(t, nil, args...)
	normalise := func(s string) string {
		return strings.NewReplacer(`"file": "inventory.json"`, `"file": "x"`, `"file": "inventory.csv"`, `"file": "x"`,
			`"format": "json"`, `"format": "x"`, `"format": "csv"`, `"format": "x"`).Replace(s)
	}
	if normalise(fromCSV) != normalise(fromJSON) {
		t.Errorf("the CSV and JSON example inventories should evaluate identically")
	}
}

func TestJSONReportStructure(t *testing.T) {
	_, out, _ := runCLI(t, nil, evaluateArgs("--format", "json")...)
	var doc struct {
		ReportVersion string `json:"reportVersion"`
		Evaluation    struct {
			AsOf     string `json:"asOf"`
			TimeZone string `json:"timeZone"`
		} `json:"evaluation"`
		Summary map[string]any `json:"summary"`
		Records []struct {
			ID          string  `json:"id"`
			Status      string  `json:"status"`
			ReasonCode  *string `json:"reasonCode"`
			DaysOverdue *int    `json:"daysOverdue"`
		} `json:"records"`
		Notice string `json:"notice"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ReportVersion != "1.0" || doc.Evaluation.AsOf != "2026-12-04T00:00:00+02:00" || doc.Evaluation.TimeZone != "Europe/Helsinki" {
		t.Errorf("header: %+v", doc)
	}
	if doc.Records[0].Status != "overdue" || doc.Records[0].DaysOverdue == nil {
		t.Errorf("records must start with overdue ones: %+v", doc.Records[0])
	}
	for _, r := range doc.Records {
		if (r.Status == "unknown") != (r.ReasonCode != nil) {
			t.Errorf("reasonCode must be set exactly for unknown records: %+v", r)
		}
	}
	if !strings.Contains(doc.Notice, "does not establish compliance with the GDPR") {
		t.Errorf("notice missing")
	}
}

func TestRedactionHidesPathsAndIDs(t *testing.T) {
	inventory, err := os.ReadFile(filepath.Join(examples, "inventory.csv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"markdown", "json"} {
		_, out, _ := runCLI(t, map[string]string{redactKeyEnv: "k"},
			evaluateArgs("--format", format, "--redact-paths", "remove", "--redact-ids", "hash")...)
		for _, line := range strings.Split(string(inventory), "\n")[1:] {
			fields := strings.Split(line, ",")
			if len(fields) < 2 {
				continue
			}
			if strings.Contains(out, fields[0]) || strings.Contains(out, fields[1]) {
				t.Errorf("%s report leaks %q or %q", format, fields[0], fields[1])
			}
		}
	}
	_, keyed, _ := runCLI(t, map[string]string{redactKeyEnv: "one"}, evaluateArgs("--redact-ids", "hash")...)
	_, other, _ := runCLI(t, map[string]string{redactKeyEnv: "two"}, evaluateArgs("--redact-ids", "hash")...)
	if keyed == other {
		t.Errorf("keyed hashes must depend on the key")
	}
	code, _, stderr := runCLI(t, nil, evaluateArgs("--redact-ids", "hash")...)
	if code != exitFailOn || !strings.Contains(stderr, "unkeyed") {
		t.Errorf("an unkeyed hash must warn: %q", stderr)
	}
}

func TestFailOnLevels(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	pol := write("p.json", `{"version":1,"rules":[{"id":"r","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`)
	unknownOnly := write("u.csv", "id,category,created\nA,x,2026-01-01\nB,x,\n")
	base := []string{"evaluate", "--policy", pol, "--inventory", unknownOnly, "--as-of", "2026-06-01"}
	if code, _, _ := runCLI(t, nil, base...); code != exitOK {
		t.Errorf("unknown alone must not fail by default (got %d)", code)
	}
	if code, _, _ := runCLI(t, nil, append(base, "--fail-on", "unknown")...); code != exitFailOn {
		t.Errorf("--fail-on unknown must fail (got %d)", code)
	}
	if code, _, _ := runCLI(t, nil, evaluateArgs("--fail-on", "never")...); code != exitOK {
		t.Errorf("--fail-on never must pass (got %d)", code)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := map[string][]string{
		"no as-of":       {"evaluate", "--policy", filepath.Join(examples, "policy.json"), "--inventory", filepath.Join(examples, "inventory.csv")},
		"bad as-of":      evaluateArgs()[:6:6],
		"bad format":     evaluateArgs("--format", "html"),
		"bad fail-on":    evaluateArgs("--fail-on", "sometimes"),
		"bad redaction":  evaluateArgs("--redact-paths", "blur"),
		"unknown flag":   evaluateArgs("--delete"),
		"extra argument": evaluateArgs("stray"),
		"unknown cmd":    {"purge"},
		"missing policy": {"evaluate", "--policy", "nope.json", "--inventory", filepath.Join(examples, "inventory.csv"), "--as-of", "2026-01-01"},
		"unknown ext":    {"evaluate", "--policy", filepath.Join(examples, "policy.json"), "--inventory", filepath.Join(examples, "README.md"), "--as-of", "2026-01-01"},
	}
	cases["bad as-of"] = append(cases["bad as-of"], "--as-of", "yesterday")
	for name, args := range cases {
		if code, _, stderr := runCLI(t, nil, args...); code != exitUsage || stderr == "" {
			t.Errorf("%s: got exit %d, stderr %q", name, code, stderr)
		}
	}
}

func TestOutputFileAndInputProtection(t *testing.T) {
	dir := t.TempDir()
	inv := filepath.Join(dir, "inventory.csv")
	data, _ := os.ReadFile(filepath.Join(examples, "inventory.csv"))
	if err := os.WriteFile(inv, data, 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"evaluate", "--policy", filepath.Join(examples, "policy.json"), "--inventory", inv, "--as-of", "2026-12-04"}
	if code, _, _ := runCLI(t, nil, append(args, "--output", inv)...); code != exitUsage {
		t.Errorf("must refuse to overwrite the inventory")
	}
	after, _ := os.ReadFile(inv)
	if !bytes.Equal(after, data) {
		t.Errorf("the inventory was modified")
	}
	out := filepath.Join(dir, "report.md")
	if code, stdout, _ := runCLI(t, nil, append(args, "--output", out)...); code != exitFailOn || stdout != "" {
		t.Errorf("report to file: code %d, stdout %q", code, stdout)
	}
	if b, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(b), "# Data retention audit") {
		t.Errorf("report file not written")
	}
}

// The inventory may list real paths; they must never be opened, changed or removed.
func TestListedFilesAreNeverTouched(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "old-invoice.pdf")
	if err := os.WriteFile(target, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(target)
	sum := sha256.Sum256([]byte("synthetic"))
	inv := filepath.Join(dir, "inv.csv")
	content := "id,path,category,created\nA," + filepath.ToSlash(target) + ",x,2000-01-01\nB,/does/not/exist,x,2000-01-01\n"
	if err := os.WriteFile(inv, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	pol := filepath.Join(dir, "p.json")
	if err := os.WriteFile(pol, []byte(`{"version":1,"rules":[{"id":"r","match":{"categories":["x"]},"retain":"P1Y","from":"created"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, nil, "evaluate", "--policy", pol, "--inventory", inv, "--as-of", "2026-01-01")
	if code != exitFailOn || strings.Count(out, "| `A` |")+strings.Count(out, "| `B` |") != 2 {
		t.Fatalf("both records must be evaluated from the inventory alone (code %d)", code)
	}
	after, err := os.Stat(target)
	data, _ := os.ReadFile(target)
	if err != nil || !after.ModTime().Equal(before.ModTime()) || sha256.Sum256(data) != sum {
		t.Errorf("an overdue listed file was changed or removed")
	}
}

func TestCheckPolicyAndVersion(t *testing.T) {
	if code, out, _ := runCLI(t, nil, "check-policy", filepath.Join(examples, "policy.json")); code != exitOK || !strings.Contains(out, "4 rules") {
		t.Errorf("check-policy: %d %q", code, out)
	}
	if code, out, _ := runCLI(t, nil, "version"); code != exitOK || !strings.HasPrefix(out, "retention-auditor ") {
		t.Errorf("version: %d %q", code, out)
	}
	if code, _, _ := runCLI(t, nil, "check-policy"); code != exitUsage {
		t.Errorf("check-policy without a file must be a usage error")
	}
}

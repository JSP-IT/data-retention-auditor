// Command retention-auditor evaluates an explicitly supplied file inventory
// against a user-defined retention policy. It is read-only: it reads the
// inventory and policy files and writes a report. It never accesses, changes,
// moves or deletes the data the inventory describes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JSP-IT/data-retention-auditor/internal/evaluate"
	"github.com/JSP-IT/data-retention-auditor/internal/inventory"
	"github.com/JSP-IT/data-retention-auditor/internal/policy"
	"github.com/JSP-IT/data-retention-auditor/internal/redact"
	"github.com/JSP-IT/data-retention-auditor/internal/report"
	"github.com/JSP-IT/data-retention-auditor/internal/timeutil"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.1.0"

// Exit codes.
const (
	exitOK       = 0
	exitFailOn   = 1
	exitUsage    = 2
	redactKeyEnv = "RETENTION_AUDITOR_REDACTION_KEY"
)

const usage = `Usage:
  retention-auditor evaluate --policy <policy.json> --inventory <inventory.csv|json> --as-of <date> [options]
  retention-auditor check-policy <policy.json>
  retention-auditor version

Evaluates an explicitly supplied inventory against a user-defined retention policy.
Read-only: listed paths are never accessed, changed, moved or deleted.

evaluate options:
  --policy <file>          Retention policy (JSON, version 1).
  --inventory <file>       Inventory manifest (.csv or .json).
  --inventory-format <f>   csv or json, when the extension does not tell.
  --as-of <date>           Evaluation date (YYYY-MM-DD, in the policy's time zone) or RFC 3339 time. Required.
  --format <f>             markdown (default) or json.
  --output <file>          Write the report to a file instead of standard output.
  --fail-on <level>        overdue (default), unknown (overdue or unknown) or never.
  --redact-paths <mode>    keep, hash or remove (overrides the policy).
  --redact-ids <mode>      keep, hash or remove (overrides the policy).

Hashes use HMAC-SHA256 when ` + redactKeyEnv + ` is set, plain SHA-256 otherwise.

Exit codes: 0 report written and the --fail-on level not reached, 1 level reached,
2 usage error or invalid policy or inventory.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return exitOK
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintf(stdout, "retention-auditor %s\n", version)
		return exitOK
	case "check-policy":
		return checkPolicy(args[1:], stdout, stderr)
	case "evaluate":
		return evaluateCmd(args[1:], stdout, stderr, getenv)
	default:
		fmt.Fprintf(stderr, "error: unknown command %q\nRun 'retention-auditor --help' for usage.\n", sanitize(args[0]))
		return exitUsage
	}
}

func checkPolicy(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "error: check-policy needs exactly one policy file")
		return exitUsage
	}
	p, err := loadPolicy(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	fmt.Fprintf(stdout, "policy OK: %d rules, %d exceptions, time zone %s, on conflict %s\n",
		len(p.Rules), len(p.Exceptions), p.Location, p.OnConflict)
	return exitOK
}

func evaluateCmd(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	policyPath := fs.String("policy", "", "")
	inventoryPath := fs.String("inventory", "", "")
	inventoryFormat := fs.String("inventory-format", "", "")
	asOfText := fs.String("as-of", "", "")
	format := fs.String("format", "markdown", "")
	output := fs.String("output", "", "")
	failOn := fs.String("fail-on", "overdue", "")
	redactPaths := fs.String("redact-paths", "", "")
	redactIDs := fs.String("redact-ids", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "error: %v\nRun 'retention-auditor --help' for usage.\n", err)
		return exitUsage
	}
	problems := []string{}
	if *policyPath == "" {
		problems = append(problems, "--policy is required")
	}
	if *inventoryPath == "" {
		problems = append(problems, "--inventory is required")
	}
	if *asOfText == "" {
		problems = append(problems, "--as-of is required; the evaluation date is never taken from the clock")
	}
	if fs.NArg() > 0 {
		problems = append(problems, fmt.Sprintf("unexpected argument %q", sanitize(fs.Arg(0))))
	}
	if *format != "markdown" && *format != "json" {
		problems = append(problems, "--format must be markdown or json")
	}
	if *failOn != "overdue" && *failOn != "unknown" && *failOn != "never" {
		problems = append(problems, "--fail-on must be overdue, unknown or never")
	}
	for _, m := range []struct{ name, value string }{{"--redact-paths", *redactPaths}, {"--redact-ids", *redactIDs}} {
		if m.value != "" && m.value != redact.Keep && m.value != redact.Hash && m.value != redact.Remove {
			problems = append(problems, m.name+" must be keep, hash or remove")
		}
	}
	if len(problems) > 0 {
		fmt.Fprintf(stderr, "error: %s\nRun 'retention-auditor --help' for usage.\n", strings.Join(problems, "; "))
		return exitUsage
	}
	if *output != "" && sameFile(*output, *policyPath, *inventoryPath) {
		fmt.Fprintln(stderr, "error: --output must not overwrite the policy or the inventory")
		return exitUsage
	}

	p, err := loadPolicy(*policyPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	asOf, _, err := timeutil.ParseTimestamp(*asOfText, p.Location)
	if err != nil {
		fmt.Fprintf(stderr, "error: --as-of: %v\n", err)
		return exitUsage
	}
	invFormat := *inventoryFormat
	if invFormat == "" {
		invFormat = inventory.FormatFromName(*inventoryPath)
	}
	if invFormat == "" {
		fmt.Fprintln(stderr, "error: cannot tell the inventory format; use a .csv or .json file or --inventory-format")
		return exitUsage
	}
	records, err := loadInventory(*inventoryPath, invFormat)
	if err != nil {
		fmt.Fprintf(stderr, "error: inventory: %v\n", err)
		return exitUsage
	}

	key := []byte(getenv(redactKeyEnv))
	pathMode, idMode := pick(*redactPaths, p.Redaction.Paths), pick(*redactIDs, p.Redaction.IDs)
	results := evaluate.Evaluate(p, records, asOf)
	in := report.Input{
		ToolVersion: version, Policy: p, PolicyLabel: filepath.Base(*policyPath),
		InventoryLabel: filepath.Base(*inventoryPath), InventoryFormat: invFormat, AsOf: asOf, Results: results,
		Paths: redact.New(pathMode, key), IDs: redact.New(idMode, key),
	}
	var out []byte
	if *format == "json" {
		out, err = report.JSON(in)
		if err != nil {
			fmt.Fprintf(stderr, "error: writing the report: %v\n", err)
			return exitUsage
		}
	} else {
		out = report.Markdown(in)
	}
	if *output == "" {
		_, err = stdout.Write(out)
	} else {
		err = os.WriteFile(*output, out, 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: writing the report: %v\n", err)
		return exitUsage
	}
	if (pathMode == redact.Hash || idMode == redact.Hash) && len(key) == 0 {
		fmt.Fprintf(stderr, "warning: hashes are unkeyed SHA-256; set %s to make them hard to guess\n", redactKeyEnv)
	}

	s := evaluate.Summarise(results)
	switch {
	case *failOn == "never":
		return exitOK
	case s.Overdue > 0:
		return exitFailOn
	case *failOn == "unknown" && s.Unknown > 0:
		return exitFailOn
	}
	return exitOK
}

func pick(flagValue, policyValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return policyValue
}

func loadPolicy(path string) (*policy.Policy, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open the policy: %w", errors.Unwrap(err))
	}
	defer f.Close()
	return policy.Parse(f)
}

func loadInventory(path, format string) ([]*inventory.Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open the file: %w", errors.Unwrap(err))
	}
	defer f.Close()
	return inventory.Load(f, format)
}

func sameFile(output string, inputs ...string) bool {
	out, err := filepath.Abs(output)
	if err != nil {
		return false
	}
	for _, in := range inputs {
		abs, err := filepath.Abs(in)
		if err == nil && strings.EqualFold(abs, out) {
			return true
		}
	}
	return false
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
}

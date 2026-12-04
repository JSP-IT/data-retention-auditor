# Data Retention Auditor v0.1.0

First release of `retention-auditor`, a read-only Go command-line tool. It evaluates an explicitly supplied file inventory against your own retention policy, at an explicit evaluation date.

> It reads only the inventory and policy you give it. It never accesses, moves, changes or deletes the listed data, and it does not determine legal retention requirements or establish GDPR compliance.

## Highlights

- **Four statuses:** compliant, overdue, exempt (an active exception such as a legal hold) and unknown.
- **Unknown records carry a reason code:** `missing-timestamp`, `invalid-timestamp`, `no-matching-rule` or `conflicting-rules`. A missing timestamp is never reported as a violation.
- **Policies as JSON (version 1):**
  - rules match categories, path globs, ids and attributes;
  - periods are ISO 8601 calendar periods (`P6Y`, `P18M`, `P90D`), with a configurable start column per rule;
  - an IANA time zone applies to dates;
  - `longest`, `shortest` or `error` resolves conflicts;
  - exceptions have inclusive end dates.
- **Explicit evaluation dates:** `--as-of` is required and the clock is never used. Retention ends exactly at the start timestamp plus the period. Month ends overflow, so a period never ends early.
- **Inventories in CSV or JSON**, validated strictly. Malformed manifests are errors with line or record numbers, not partial results.
- **Deterministic Markdown and versioned JSON reports** (`reportVersion` 1.0). Inventory values are escaped in Markdown.
- **Redaction** of paths and ids (`hash` or `remove`). Hashes are keyed (HMAC-SHA256) when `RETENTION_AUDITOR_REDACTION_KEY` is set.
- **Exit codes for automation:** `--fail-on overdue|unknown|never` gives 0, 1 or 2.

## Downloads

Archives for Linux, macOS and Windows on amd64 and arm64, built reproducibly with `CGO_ENABLED=0`. Check them against `SHA256SUMS`. The module uses only the Go standard library.

## Known limitations

- The inventory is trusted as complete and correct. Records missing from it cannot be seen.
- Calendar periods only. Event-based retention needs the event as a timestamp column.
- The whole inventory is held in memory (up to 256 MiB and 1,000,000 records).

# Data Retention Auditor

[![CI](https://github.com/JSP-IT/data-retention-auditor/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/JSP-IT/data-retention-auditor/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/JSP-IT/data-retention-auditor)](https://github.com/JSP-IT/data-retention-auditor/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00add8)

`retention-auditor` is a read-only command-line tool. It evaluates an **explicitly supplied inventory** of files or records against **your own retention policy**, at an **explicit evaluation date**, and writes deterministic Markdown and versioned JSON reports.

Every record is classified as:

| Status | Meaning |
| --- | --- |
| **overdue** | Its retention period ended on or before the evaluation time. |
| **compliant** | It is still within its retention period. |
| **exempt** | An active exception in the policy, such as a legal hold, applies. |
| **unknown** | The policy cannot be applied: no rule matches, rules conflict, or the timestamp the rule needs is missing or unreadable. Unknown is never reported as a violation. |

> **Read-only, and not legal advice.**
> - The tool only reads the inventory and policy files you give it. It never opens, lists, moves, changes or deletes the files the inventory describes, and it does not connect to any storage system.
> - It applies the periods you wrote. It does not infer legal retention requirements and does not establish compliance with the GDPR or any other regulation.

## Install

Download the archive for your platform from the [releases](https://github.com/JSP-IT/data-retention-auditor/releases), check it against `SHA256SUMS`, and put `retention-auditor` on your `PATH`. Or build it with Go 1.26 or later:

```sh
go install github.com/JSP-IT/data-retention-auditor/cmd/retention-auditor@latest
```

## Usage

```sh
retention-auditor check-policy policy.json
retention-auditor evaluate --policy policy.json --inventory inventory.csv --as-of 2026-12-04
retention-auditor evaluate --policy policy.json --inventory inventory.json --as-of 2026-12-04 --format json --output report.json
```

| Option | Meaning |
| --- | --- |
| `--policy <file>` | The retention policy (JSON). See [docs/policy.md](docs/policy.md). |
| `--inventory <file>` | The inventory, as `.csv` or `.json`. See [docs/inventory.md](docs/inventory.md). |
| `--inventory-format csv\|json` | Use this when the extension does not show the format. |
| `--as-of <date>` | **Required.** The evaluation date (`YYYY-MM-DD`, start of that day in the policy's time zone) or an RFC 3339 time. The clock is never used. |
| `--format markdown\|json` | The report format. The default is `markdown`. |
| `--output <file>` | Write the report to a file. It never overwrites the policy or the inventory. |
| `--fail-on overdue\|unknown\|never` | Which result makes the exit code 1 (default `overdue`). `unknown` means overdue or unknown records. |
| `--redact-paths`, `--redact-ids` | `keep`, `hash` or `remove`. These override the policy's `redaction` settings. |

**Exit codes:**
- `0`: the report was written and the `--fail-on` level was not reached.
- `1`: the level was reached.
- `2`: usage error, or an invalid policy or inventory.

## Example

[examples/](examples) has a synthetic policy and the same 15-record inventory as CSV and JSON. The report for `--as-of 2026-12-04` ([examples/expected/report.md](examples/expected/report.md)) shows every status:

```text
| Status | Records | Meaning |
|---|---:|---|
| Overdue | 5 | The retention period ended on or before the evaluation time. |
| Unknown | 4 | The policy could not be applied (see reasons). Not a violation. |
| Exempt | 1 | An active policy exception applies. |
| Compliant | 5 | Still within its retention period. |

Unknown reasons: invalid-timestamp 1, missing-timestamp 1, no-matching-rule 2.
```

A policy rule looks like this:

```json
{
  "id": "accounting-records",
  "match": { "categories": ["invoice", "receipt"] },
  "retain": "P6Y",
  "from": "created"
}
```

## Policy semantics in brief

- **Retention end** is the `from` timestamp plus the `retain` period, using calendar arithmetic in the policy's `timeZone`. A record is **overdue from that instant on**. For example, a record created on 2020-01-15 with `P6Y` is compliant through 2026-01-14 and overdue from the start of 2026-01-15.
- **Dates and times without an offset** are read in the policy's time zone (default UTC). RFC 3339 timestamps with an offset are exact instants.
- **Month ends overflow** rather than clamp: 2020-02-29 + `P1Y` is 2021-03-01. A record is never treated as expired before a full period has passed.
- **Several matching rules** are resolved by `onConflict`:
  - `longest` (the default, keep the longer period);
  - `shortest`;
  - `error` (the record becomes unknown).

  If any matching rule cannot be evaluated, the record is unknown.
- **Exceptions** (for example legal holds) make matching records exempt until their `until` date, which is inclusive. After that date they no longer apply, and the report notes that.

The full rules are in [docs/policy.md](docs/policy.md).

## Privacy boundaries

- The only input is the inventory and policy you supply, and the only output is the report. Nothing is sent anywhere, and no storage, network or database is accessed.
- Reports contain the record ids, paths and categories from the inventory. Configure `redaction` (or `--redact-paths` / `--redact-ids`) to `hash` or `remove` them before sharing a report.
  - `hash` uses HMAC-SHA256 when `RETENTION_AUDITOR_REDACTION_KEY` is set.
  - Otherwise it uses plain SHA-256, which someone who can guess a value can confirm. The tool warns about this.
- Apart from the timestamp each rule uses, other inventory columns (such as owners) are never copied into reports. Attribute values are used for matching only.

Details are in [docs/privacy.md](docs/privacy.md).

## Limitations

- The tool is only as good as the inventory. It cannot see records that are missing from it, and it trusts the timestamps it is given.
- Matching uses categories, path globs, ids and attribute values. There is no content inspection.
- The periods are years, months, weeks and days (`P6Y`, `P18M`, `P2W`, `P90D`). Event-based retention, such as "until the contract ends plus five years", needs that event as a timestamp column.
- A whole inventory, up to 256 MiB and 1,000,000 records, is held in memory.

See [docs/limitations.md](docs/limitations.md).

## Development

```sh
go vet ./...
go test ./...
UPDATE_GOLDEN=1 go test ./cmd/retention-auditor   # after an intentional report change
```

The module uses only the Go standard library. See [docs/licensing.md](docs/licensing.md), [CHANGELOG.md](CHANGELOG.md) and [RELEASING.md](RELEASING.md).

## License

[Apache-2.0](LICENSE). See [NOTICE](NOTICE).

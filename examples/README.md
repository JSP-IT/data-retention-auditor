# Examples

Synthetic data only: the company, paths, people and dates are made up, and the retention periods in `policy.json` are illustrative, not legal advice.

| File | Contents |
| --- | --- |
| `policy.json` | Four rules (accounting records, job applications, logs, closed projects), a legal hold and an exception that has ended. |
| `inventory.csv` | 15 records covering every status: overdue, compliant (including one exactly on its last day), exempt, a missing timestamp, an unreadable timestamp, records no rule matches, and two rules matching one record. |
| `inventory.json` | The same records in the JSON format. They evaluate identically. |
| `expected/report.md`, `expected/report.json` | The reports for `--as-of 2026-12-04`. |
| `expected/report-redacted.md` | The same, with `--redact-paths hash --redact-ids remove` and a synthetic key. |

```sh
retention-auditor evaluate --policy examples/policy.json --inventory examples/inventory.csv --as-of 2026-12-04
retention-auditor evaluate --policy examples/policy.json --inventory examples/inventory.json --as-of 2026-12-04 --format json
```

The tests regenerate the expected reports and fail if they differ: run `UPDATE_GOLDEN=1 go test ./cmd/retention-auditor` after an intentional change.

# Data retention audit

- **Evaluation time:** 2026-12-04T00:00:00+02:00 (Europe/Helsinki)
- **Policy:** Example Oy synthetic retention policy (4 rules, 2 exceptions, on conflict: longest)
- **Inventory:** inventory.csv (csv, 15 records)
- **Redaction:** paths hash, ids remove
- **Tool:** data-retention-auditor 0.1.0

| Status | Records | Meaning |
|---|---:|---|
| Overdue | 5 | The retention period ended on or before the evaluation time. |
| Unknown | 4 | The policy could not be applied (see reasons). Not a violation. |
| Exempt | 1 | An active policy exception applies. |
| Compliant | 5 | Still within its retention period. |

Unknown reasons: invalid-timestamp 1, missing-timestamp 1, no-matching-rule 2.

## Overdue (5)

| ID | Path | Category | Rule | Basis | Retain until | Overdue by |
|---|---|---|---|---|---|---:|
| `[redacted]` | `h:ae49ec19de6ff8ba` | invoice | `accounting-records` | created 2018-05-02 | 2024-05-02 | 946 days |
| `[redacted]` | `h:e20b380aab1ad111` | invoice | `accounting-records` | created 2019-03-01 | 2025-03-01 | 643 days |
| `[redacted]` | `h:dd21a11cdee91713` | application | `job-applications` | modified 2025-09-30 | 2026-09-30 | 65 days |
| `[redacted]` | `h:abf54b29c1d005a1` | log | `application-logs` | modified 2026-08-31 | 2026-11-29 | 5 days |
| `[redacted]` | `h:cdc4e727c822b551` | drawing | `project-archive` | closed 2020-06-30 | 2023-06-30 | 1253 days |

## Unknown (4)

| ID | Path | Category | Reason code | Explanation |
|---|---|---|---|---|
| `[redacted]` | `h:bb155c9b6b77e0dc` | invoice | `invalid-timestamp` | the created timestamp needed by rule accounting-records could not be read: unrecognised timestamp format \(use YYYY-MM-DD or RFC 3339\) |
| `[redacted]` | `h:55876c5a2c71f6cc` | application | `missing-timestamp` | the modified timestamp needed by rule job-applications is not available |
| `[redacted]` | `h:573bcb3b904c341f` | brochure | `no-matching-rule` | no rule in the policy matches this record |
| `[redacted]` | `h:1c1fa0d545937af1` | plan | `no-matching-rule` | no rule in the policy matches this record |

## Exempt (1)

| ID | Path | Category | Exception | Reason | Would be retained until |
|---|---|---|---|---|---|
| `[redacted]` | `h:0cfbd4e4be47a901` | contract | `legal-hold-2026-01` | Synthetic legal hold for the example dispute | 2024-02-28 |

<details>
<summary>Compliant (5)</summary>

| ID | Path | Category | Rule | Retain until | Days left |
|---|---|---|---|---|---:|
| `[redacted]` | `h:80e31c1205775dbe` | receipt | `accounting-records` | 2026-12-04 | 0 |
| `[redacted]` | `h:542d9eb4dd7bc880` | invoice | `accounting-records` | 2027-11-20 | 351 |
| `[redacted]` | `h:7a229c1e42efac6e` | application | `job-applications` | 2026-12-10 | 6 |
| `[redacted]` | `h:c5c8a1a31d12163a` | invoice | `application-logs` | 2027-02-18 | 76 |
| `[redacted]` | `h:20f858b7c62d1856` | log | `application-logs` | 2027-02-28 | 86 |

</details>

## Notes (2)

- `[redacted]`: exception audit-2025 ended before the evaluation time
- `[redacted]`: rules accounting-records, application-logs match; application-logs applies \(onConflict: longest\)

> This report applies the retention periods written in the supplied policy to the supplied inventory. It does not determine legal retention requirements and does not establish compliance with the GDPR or any other regulation. No data was accessed, changed, moved or deleted: only the inventory and policy files were read.

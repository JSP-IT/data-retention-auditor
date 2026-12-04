# Data retention audit

- **Evaluation time:** 2026-12-04T00:00:00+02:00 (Europe/Helsinki)
- **Policy:** Example Oy synthetic retention policy (4 rules, 2 exceptions, on conflict: longest)
- **Inventory:** inventory.csv (csv, 15 records)
- **Redaction:** paths keep, ids keep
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
| `R-0007` | `finance/2018/invoice-0007.pdf` | invoice | `accounting-records` | created 2018-05-02 | 2024-05-02 | 946 days |
| `R-0001` | `finance/2019/invoice-0001.pdf` | invoice | `accounting-records` | created 2019-03-01 | 2025-03-01 | 643 days |
| `R-0004` | `hr/applications/applicant-17.pdf` | application | `job-applications` | modified 2025-09-30 | 2026-09-30 | 65 days |
| `R-0008` | `logs/web/2026/08/access.log` | log | `application-logs` | modified 2026-08-31 | 2026-11-29 | 5 days |
| `R-0011` | `projects/old-depot/drawings.dwg` | drawing | `project-archive` | closed 2020-06-30 | 2023-06-30 | 1253 days |

## Unknown (4)

| ID | Path | Category | Reason code | Explanation |
|---|---|---|---|---|
| `R-0013` | `finance/2020/invoice-0555.pdf` | invoice | `invalid-timestamp` | the created timestamp needed by rule accounting-records could not be read: unrecognised timestamp format \(use YYYY-MM-DD or RFC 3339\) |
| `R-0006` | `hr/applications/applicant-31.pdf` | application | `missing-timestamp` | the modified timestamp needed by rule job-applications is not available |
| `R-0015` | `marketing/brochure-2023.pdf` | brochure | `no-matching-rule` | no rule in the policy matches this record |
| `R-0012` | `projects/new-depot/plan.pdf` | plan | `no-matching-rule` | no rule in the policy matches this record |

## Exempt (1)

| ID | Path | Category | Exception | Reason | Would be retained until |
|---|---|---|---|---|---|
| `R-0010` | `projects/harbour-bridge/contract.pdf` | contract | `legal-hold-2026-01` | Synthetic legal hold for the example dispute | 2024-02-28 |

<details>
<summary>Compliant (5)</summary>

| ID | Path | Category | Rule | Retain until | Days left |
|---|---|---|---|---|---:|
| `R-0003` | `finance/2020/receipt-0099.pdf` | receipt | `accounting-records` | 2026-12-04 | 0 |
| `R-0002` | `finance/2021/invoice-0412.pdf` | invoice | `accounting-records` | 2027-11-20 | 351 |
| `R-0005` | `hr/applications/applicant-23.pdf` | application | `job-applications` | 2026-12-10 | 6 |
| `R-0014` | `logs/finance/2026/export.log` | invoice | `application-logs` | 2027-02-18 | 76 |
| `R-0009` | `logs/web/2026/11/access.log` | log | `application-logs` | 2027-02-28 | 86 |

</details>

## Notes (2)

- `R-0007`: exception audit-2025 ended before the evaluation time
- `R-0014`: rules accounting-records, application-logs match; application-logs applies \(onConflict: longest\)

> This report applies the retention periods written in the supplied policy to the supplied inventory. It does not determine legal retention requirements and does not establish compliance with the GDPR or any other regulation. No data was accessed, changed, moved or deleted: only the inventory and policy files were read.

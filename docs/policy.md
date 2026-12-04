# Policy format (version 1)

A policy is a JSON file that states **your** retention rules. The tool applies them exactly as written and never adds, infers or checks legal requirements.

```json
{
  "version": 1,
  "name": "Example Oy synthetic retention policy",
  "timeZone": "Europe/Helsinki",
  "onConflict": "longest",
  "rules": [
    { "id": "accounting-records", "match": { "categories": ["invoice", "receipt"] }, "retain": "P6Y", "from": "created" }
  ],
  "exceptions": [
    { "id": "legal-hold-2026-01", "reason": "Synthetic legal hold", "match": { "paths": ["projects/harbour-bridge/**"] }, "until": "2027-06-30" }
  ],
  "redaction": { "paths": "keep", "ids": "keep" }
}
```

Unknown properties are rejected, and all problems are reported together. Check a policy with `retention-auditor check-policy policy.json`.

| Property | Required | Meaning |
| --- | --- | --- |
| `version` | yes | `1`. |
| `name` | no | Shown in reports. |
| `timeZone` | no | IANA zone (default `UTC`) for dates and times without an offset, for calendar arithmetic and for report dates. |
| `onConflict` | no | `longest` (default), `shortest` or `error`. See below. |
| `rules` | yes | At least one rule. |
| `exceptions` | no | Exemptions such as legal holds. |
| `redaction` | no | `paths` and `ids`: `keep` (default), `hash` or `remove`. See [privacy.md](privacy.md). |

## Rules

| Property | Meaning |
| --- | --- |
| `id` | Unique, 1–64 letters, digits, `.`, `_` or `-`. |
| `description` | Optional text for people. |
| `match` | Which records the rule covers (see Matching). |
| `retain` | ISO 8601 period with years, months, weeks and days: `P6Y`, `P18M`, `P2W`, `P90D`, `P1Y6M`. Times (`PT12H`), fractions and negative values are not allowed, and the maximum is 1000 years. |
| `from` | The inventory column the period starts from, for example `created`, `modified` or `closed`. |

## Matching

A `match` needs at least one criterion. **Every** criterion that is given must match, and within a list, **any** value matches.

| Criterion | Matches when |
| --- | --- |
| `categories` | The record's `category` equals a value (case-insensitive). |
| `paths` | The record's `path` matches a glob. `*` and `?` match within one path segment, and `**` matches any number of segments. Matching is case-sensitive. Paths use `/`; backslashes in inventories are converted. |
| `ids` | The record's `id` equals a value. |
| `attributes` | Each named column equals the given value (case-insensitive). A missing column does not match. |

## Evaluation

For each record at the evaluation time (`--as-of`):

1. **Exceptions.** If a matching exception is active, the record is **exempt**. An exception is active when it has no `until`, or the evaluation time is before its end. A date `until` is inclusive: `"2027-06-30"` covers that whole day. Exceptions apply even when the record could not otherwise be evaluated. A matching exception that has ended is listed in the report's notes.
2. **No matching rule.** The record is **unknown** (`no-matching-rule`).
3. **Several matching rules.**
   - With `onConflict: "error"`, the record is **unknown** (`conflicting-rules`).
   - Otherwise every matching rule is evaluated, and the one with the latest (`longest`) or earliest (`shortest`) retention end applies. A tie goes to the rule id that sorts first, and the report notes the choice.
   - If any matching rule lacks its timestamp, the record is unknown, because the longest or shortest end cannot be known.
4. **Timestamp.** If the column named by `from` is missing or empty, the record is **unknown** (`missing-timestamp`). If it cannot be read, the record is **unknown** (`invalid-timestamp`). These are reported separately from violations.
5. **Retention end** = timestamp + period, using calendar arithmetic in the policy's time zone.
   - The record is **overdue** if the evaluation time is at or after the retention end, and **compliant** otherwise.
   - The report gives whole calendar days overdue, or remaining, in the policy's time zone.

### Timestamps

| Form | Interpretation |
| --- | --- |
| `2024-03-15` | The start of that day in the policy's time zone |
| `2024-03-15T10:30:00`, `2024-03-15 10:30` | That local time in the policy's time zone |
| `2024-03-15T10:30:00Z`, `2024-03-15T10:30:00+02:00` | The exact instant (RFC 3339) |

`--as-of` uses the same forms. Other formats, such as `15.3.2024`, are invalid timestamps and are not guessed.

### Calendar arithmetic

- Periods add years, then months, then days, in the policy's time zone. A daylight-saving change does not shift a day boundary.
- Month ends overflow instead of being clamped: 2020-02-29 + `P1Y` = 2021-03-01, and 2024-01-31 + `P1M` = 2024-03-02. A record is therefore never treated as expired before the full period has passed.
- A timestamp after the evaluation time is evaluated normally and noted in the report.

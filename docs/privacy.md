# Privacy boundaries

## What the tool reads and writes

| | |
| --- | --- |
| Reads | The policy file and the inventory file you name. Nothing else. |
| Writes | The report, to standard output or `--output`. It refuses to overwrite the policy or the inventory. |
| Never does | Open, list, stat, move, change or delete the files or records the inventory describes. Contact storage systems, databases, directories or the network. Use the system clock for the evaluation date. |

The tests check this. An inventory can list a real file that is overdue, and the file's content and modification time are compared before and after the run. Listed paths that do not exist are evaluated like any other.

## What reports contain

- **Always:** for each record, its id, path and category; the status, rule and reason; the timestamp the governing rule used, the retention end and the number of days; and the exception id and reason. Error messages name the column and the problem, not the value.
- **Never:** other inventory columns. `owner` and similar attributes are used for matching only.

## Redaction

Set `redaction.paths` and `redaction.ids` in the policy, or override them with `--redact-paths` and `--redact-ids`:

| Mode | Report shows |
| --- | --- |
| `keep` (default) | The value as in the inventory. |
| `hash` | `h:` and the first 16 hex characters of HMAC-SHA256 with the key in `RETENTION_AUDITOR_REDACTION_KEY`. Without a key it is plain SHA-256, and the tool prints a warning: anyone who can guess a path or id can confirm it by hashing it. |
| `remove` | `[redacted]`. |

The same key gives the same hash in every run, so redacted reports can still be compared over time. Keep the key secret, and change it if a report audience should not be able to correlate runs.

Categories, rule ids and exception reasons come from your policy and inventory schema. Choose them so that they do not contain personal data.

## Not provided

- No content inspection or classification of personal data. Categories come from the inventory.
- No statement about legal compliance. The report applies your policy only.

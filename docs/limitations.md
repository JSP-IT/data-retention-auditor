# Limitations

- **The inventory is the truth.** The tool cannot see records that are missing from the inventory, verify that listed paths exist, or detect timestamps that are wrong. A complete and correct export is the caller's responsibility.
- **No legal interpretation.** Retention periods, start events and exceptions are taken from the policy as written. The tool does not know legal requirements and does not establish GDPR or other regulatory compliance.
- **Calendar periods only.** Years, months, weeks and days. Event-based retention needs the event as a timestamp column, for example `closed`.
- **One timestamp per rule.** A rule starts from one column. Use several rules with `onConflict` to express "whichever is later".
- **Matching.** Categories and attribute values are compared case-insensitively, and path globs case-sensitively. There are no regular expressions and no matching on content.
- **Memory.** The whole inventory is loaded, up to 256 MiB and 1,000,000 records.
- **Hashing is not anonymisation.** Unkeyed hashes of guessable values can be confirmed, and keyed hashes are pseudonyms that stay linkable across reports with the same key.
- **Day counts** are calendar days in the policy's time zone, so a record that becomes overdue at 10:15 shows 0 days overdue for the rest of that day.

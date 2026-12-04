# Inventory format

The inventory is a list of records, one per file or item, exported from wherever your data lives. The tool reads only this list. It never opens or checks the listed paths.

## CSV

```csv
id,path,category,created,modified,closed,status,owner
R-0001,finance/2019/invoice-0001.pdf,invoice,2019-03-01,2019-03-01,,,finance
R-0006,hr/applications/applicant-31.pdf,application,2025-03-15,,,,hr
```

- UTF-8, optionally with a byte order mark. RFC 4180 quoting.
- The header is required and must have an `id` column. Column names are 1–64 letters, digits, `_`, `.` or `-`, starting with a letter or `_`. Duplicate column names are rejected.
- Every row must have as many fields as the header.
- `path` and `category` are optional. Every other column (`created`, `modified`, `owner`, ...) can be named by a rule's `from` or matched in `attributes`.
- **An empty cell means the value is unavailable.** It is not an empty timestamp. A rule that needs it makes the record unknown (`missing-timestamp`).

## JSON

```json
{
  "version": 1,
  "records": [
    { "id": "R-0001", "path": "finance/2019/invoice-0001.pdf", "category": "invoice", "created": "2019-03-01", "modified": null }
  ]
}
```

- Every property value is a string or `null`. `null` and absent both mean unavailable.
- Unknown top-level properties, duplicate property names, nested values and numbers are rejected.

## Rules for both formats

- Record ids must be present and unique. A missing or duplicate id is an error (exit code 2), reported with the line or record number.
- Malformed files are errors, not partial results. This covers broken quoting, rows with the wrong number of fields, invalid UTF-8 and truncated JSON.
- Limits: 256 MiB per file, 1,000,000 records and 64 KiB per value.
- Backslashes in paths are converted to `/`, so Windows exports match the same globs.

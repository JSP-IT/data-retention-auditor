# Changelog

All notable changes to this project are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- CI runs `govulncheck` with the Go release line used for the release binaries and fails on known vulnerabilities.

## [0.1.0] - 2026-12-04

Initial MVP.

### Added

- `retention-auditor evaluate`: classifies inventory records as compliant, overdue, exempt or unknown at an explicit `--as-of` date.
- `retention-auditor check-policy`: validates a policy and reports every problem.
- CSV and JSON inventory import with strict validation: header and field counts, unique ids, duplicate keys, UTF-8, and size and record limits.
- Policy format version 1:
  - rules matching categories, path globs (`**`), ids and attributes;
  - ISO 8601 calendar periods;
  - a configurable start timestamp per rule;
  - the time zone for dates;
  - conflict strategies (`longest`, `shortest`, `error`);
  - exceptions with inclusive end dates;
  - redaction settings.
- Unknown results with reason codes (`missing-timestamp`, `invalid-timestamp`, `no-matching-rule`, `conflicting-rules`), kept apart from violations.
- Deterministic Markdown report and versioned JSON report (`reportVersion` 1.0). Inventory values are escaped in Markdown.
- Path and id redaction in reports (`keep`, `hash`, `remove`). Hashes use HMAC-SHA256 when a key is set.
- `--fail-on overdue|unknown|never` with exit codes 0, 1 and 2.
- Synthetic example policy and inventories with expected reports, cross-platform CI, and a release workflow that uploads reproducible archives and SHA256SUMS to a draft release.

[Unreleased]: https://github.com/JSP-IT/data-retention-auditor/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/JSP-IT/data-retention-auditor/releases/tag/v0.1.0

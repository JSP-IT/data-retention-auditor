# Licensing review

Reviewed for v0.1.0 on 2026-12-04.

## Project license

`data-retention-auditor` is licensed under the [Apache License, Version 2.0](../LICENSE). The `LICENSE` file is the unmodified text published at <https://www.apache.org/licenses/LICENSE-2.0.txt> (SHA-256 `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30`).

A `NOTICE` file names the copyright holder. Under section 4(d), anyone who redistributes the software must keep that notice. Source files carry no per-file license headers; the repository-level `LICENSE` and `NOTICE` cover them.

## Dependencies

| Component | License | How it is used | Obligation |
| --- | --- | --- | --- |
| Go standard library, including the embedded `time/tzdata` | BSD-3-Clause | Compiled into every binary | Binary redistributions must reproduce the Go copyright notice and license. Release archives include it as `LICENSE-go`. |
| IANA time zone database (inside `time/tzdata`) | Public domain | Embedded zone data | None |

There are no third-party modules: `go.mod` has no `require` lines, and there is no `go.sum`. BSD-3-Clause and public domain are compatible with Apache-2.0.

If a dependency is added later, record its license here and check that it is compatible with Apache-2.0 before merging. No copyleft (GPL, LGPL, AGPL, MPL, EPL) dependencies are acceptable without a separate review.

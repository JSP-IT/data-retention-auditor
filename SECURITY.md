# Security policy

## Reporting a vulnerability

Please **do not open a public issue** for security problems. Report them privately through GitHub's [private vulnerability reporting](https://github.com/JSP-IT/data-retention-auditor/security/advisories/new) for this repository. Include affected versions, a description and reproduction steps. Use synthetic inventories only; never send real file lists.

We aim to acknowledge reports within 5 business days and will coordinate a fix and disclosure timeline with you.

## Supported versions

| Version | Supported |
| --- | --- |
| 0.1.x | Yes |

## Scope

Issues of particular interest include:
- any access to the files an inventory lists, or to storage, network or databases;
- writing anywhere other than the requested report;
- redacted paths or ids appearing in reports;
- inventory content that injects markup into Markdown reports;
- unbounded memory or CPU use on crafted inventories or policies.

The boundaries are documented in [docs/privacy.md](docs/privacy.md).

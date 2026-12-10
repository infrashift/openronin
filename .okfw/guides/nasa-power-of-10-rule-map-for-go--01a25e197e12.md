---
x-okfw-id: "01a25e19-7e12-79ad-9f33-902643312128"
title: "NASA Power of 10 rule map for Go"
type: "Guide"
tags:
  - "p10"
  - "standards"
  - "lint"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "How semscope and golangci-lint apply each NASA Power of 10 rule to OpenRonin Go code."
---

# NASA Power of 10 rule map for Go

## Tool

`zmake lint-code` runs semscope with the `nasa-p10` ruleset and the overlay in `.semscope/`. `zmake lint-go` runs golangci-lint in strict mode.

## Rule map

| Rule | Setting | Other checks |
|---|---|---|
| 01 no goto, no recursion | Error | — |
| 02 bounded loops | Error. A service event loop needs a comment that gives the reason: `// semscope: allow(NASA-P10-02) <reason>` on the line above the loop. | A retry loop needs a maximum count or a deadline |
| 03 no dynamic allocation | Warning. Go has a garbage collector. | Preallocate, use bounded channels |
| 04 functions of 60 lines or less | Error | `funlen`, `gocognit`, `nestif` |
| 05 two assertions in each function (average) | Error | No `panic` in request paths |
| 06 smallest scope | Error | `gochecknoglobals` |
| 07 check return values | Error | `errcheck`, `forcetypeassert` |
| 08 limited preprocessor | Error. Linux only. | `depguard` for `unsafe` and cgo |
| 09 pointer indirection | Error. Depth 1. | — |
| 10 zero warnings | Error | `go vet`, staticcheck, gosec, govulncheck |

## Ratchet

- `tools/ratchet` reads a SARIF report and keeps only the findings on lines that changed after commit `515895c`. A line that you remove does not count. An untracked file counts as fully changed.
- `zmake lint-code` (semscope), `zmake lint-docs` (lexiscope) and `zmake secrets` (whac) use it. golangci-lint uses its own `new-from-rev` setting.
- A finding without a location, for example the rule 05 average, does not refer to a line. Only the full scan of a clean path checks it.
- When a path is clean, add it to `.lint-clean`. Then the gates scan all of that path, and all findings count.

## Assertions

See [ADR-0013](/decisions/adr-0013-assertions-only-for-program-invariants--01a25e2d5124.md).

## Baseline

See [LOC and findings baseline](/metrics/loc-and-findings-baseline--01a25e197e1c.md).

Related: [ADR-0011](/decisions/adr-0011-build-system-and-quality-gates--01a25e197e89.md).

## Open work: the semgrep rules

Nomad 1.6.1 has 11 semgrep rules in `.semgrep/`. Some rules protect security. For example, `rpc_endpoint.yml` makes sure that each RPC endpoint does an ACL check. OpenRonin does not run semgrep. Do not delete these rules. Write each rule again as a semscope rule in `.semscope/`, then delete the semgrep file.

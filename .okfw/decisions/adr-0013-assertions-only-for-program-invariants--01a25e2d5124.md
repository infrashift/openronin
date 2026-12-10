---
x-okfw-id: "01a25e2d-5124-7df2-8dd8-7fd7f4c0f893"
title: "ADR-0013: Assertions only for program invariants"
type: "ADR"
tags:
  - "adr"
  - "p10"
x-okfw-created: "2026-12-09T22:19:17-06:00"
x-okfw-timestamp: "2026-12-09T22:19:17-06:00"
description: "assert.That checks invariants that the program controls; outside data gets an error."
---

# ADR-0013: Assertions only for program invariants

**Status:** Accepted
**Date:** 2026-12-09

## Context

NASA Power of 10 rule 5 asks for two assertions in each function, on average. semscope counts the calls that match `assert.*`. Go has no assert statement.

## Decision

- Use `helper/assert` in the main module and `tools/internal/assert` in the tools module. `assert.That(cond, msg)` panics when `cond` is false.
- Use `assert.That` only for conditions that the program controls: values that the program sets, loop limits, constants and results of its own functions.
- Return an error for data from users, files, the network, Raft peers and other tools.
- Do not add an assertion that is always true.
- The `forbidigo` linter blocks `panic` outside the assert packages.

## Consequences

- An assertion failure stops the process. This shows a program fault early.
- New and changed functions must reach the average. Old code gets assertions when a package becomes clean.

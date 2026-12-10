---
x-okfw-id: "01a25e19-7e95-7904-ac33-14502f9584db"
title: "ADR-0012: Fix CVEs, then bugs"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "After the removals, fix the applicable CVEs first and the valid bugs second, each with a test."
---

# ADR-0012: Fix CVEs, then bugs

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 has known vulnerabilities and known bugs. HashiCorp fixed them in BUSL releases.

## Decision

- After the feature removals, fix the CVEs that apply to OpenRonin. See [CVE register](/security/cve-register--01a25e197df7.md).
- Then fix the bugs that apply to OpenRonin. A bug is valid only when a regression test shows the bug on the trunk.
- Obey [ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md) for each fix.

## Consequences

- We do not fix code that we remove later.
- Each fix is one small commit with a test.

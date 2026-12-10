---
x-okfw-id: "01a25e19-7e00-7385-8af2-baba518554a7"
title: "Bug register"
type: "Register"
tags:
  - "bugs"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "Each upstream bug that can apply to Nomad 1.6.1, with its priority and state."
---

# Bug register

## Scope

This register lists the upstream bugs that can apply to Nomad 1.6.1. Phase 2c fills it.

## Sources

- The "BUG FIXES" lines of the upstream changelog for 1.6.2 and later.
- `hashicorp/nomad` bug issues that report 1.6.x or earlier.

## Rules

- Obey [ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md). Read the issue text and the changelog line only.
- A bug is valid only when a regression test shows the bug on the trunk.
- Priorities: 1 data loss, 2 scheduler correctness, 3 crash or deadlock, 4 resource leak, 5 wrong output, 6 cosmetic.

## Register

| Reference | Component | Priority | Group | State |
|---|---|---|---|---|
| Local: `TestHTTP_FreshClientAllocMetrics` fails under load (Phase 0) | `command/agent` metrics test | 6 | fix | fixed in Phase 0: the test ran in parallel, but go-metrics uses one global sink |
| Local: `TestLogmon_Start_restart` fails under load, passes on a rerun (Phase 0) | `client/logmon` test | 6 | to triage | open |
| Local: `TestHTTP_Alloc_Port_Response` fails under load, passes on a rerun (Phase 0) | `command/agent` test | 6 | to triage | open |
| Local: `TestServer_Reload_VaultConfig` fails one time in two, alone (Phase 1) | `command/agent` test | 6 | to triage | open |

---
x-okfw-id: "01a25e5f-2b67-77be-b581-5b6eb6d40292"
title: "ADR-0015: Small Go helpers for logmon and executor"
type: "ADR"
tags:
  - "adr"
  - "phase-2d"
  - "logmon"
  - "executor"
x-okfw-created: "2026-12-09T23:13:45-06:00"
x-okfw-timestamp: "2026-12-09T23:13:45-06:00"
description: "Replace the logmon and executor processes of each task with small Go programs."
---

# ADR-0015: Small Go helpers for logmon and executor

**Status:** Accepted for the roadmap. The design is a proposal until we measure the prototype.
**Date:** 2026-12-09

## Context

The client starts two helper processes for each task. `logmon` copies the task output from FIFOs to rotated files. `executor` starts and watches the task process for `exec`, `raw_exec` and `qemu`. Each helper runs the full agent binary again. The helpers continue to run when the agent stops, so that tasks continue to run during an agent restart.

The [memory concept](/metrics/per-task-helper-process-memory--01a25e54f024.md) shows about 13 MB of private memory for each `logmon` and about 17.5 MB for each `executor`. For 100 tasks, this is about 3 GB.

## Decision

- Add Phase 2d to the roadmap: small Go helpers for `logmon` and `executor`.
- Step 1: make a prototype of the small `logmon` helper and measure it. Use the same method as the memory concept. Continue only if the prototype uses much less memory.
- Proposed design, to verify with the prototype:
  - A separate Go program for each helper, with few imports. Do not use Rust or C, so that the same lint gates apply.
  - Do not use go-plugin or gRPC. The agent gives the configuration in a file. After a restart, the agent finds the helper again by its process ID and a state file.
  - One helper process for each task, as now. A single node process can block all tasks when it stops.
  - Fixed buffers (NASA Power of 10 rule 3).
- Keep the `alloc/logs/` files and the `alloc logs` API as they are.

## Result of step 1 (2026-12-11)

- The prototype `ronin-logmon` uses 1.2 MB USS and 1.5 MB PSS for each task. The `nomad logmon` plugin process uses 11.3 MB USS and 17.3 MB PSS. See [Per-task helper process memory](/metrics/per-task-helper-process-memory--01a25e54f024.md). So Phase 2d continues.
- Only a separate binary gives this result. A new start of the agent binary runs the `init` functions of all packages before `main`, so it cannot be small.
- The user decided: a release ships each helper as a separate binary next to `ronin` (`ronin-logmon`, and later `ronin-executor`). The agent finds a helper in the directory of its own executable. See [ADR-0025](/decisions/adr-0025-release-only-tar-gz-archives--01a261022583.md).

## Design of step 2: the agent uses ronin-logmon

- The agent starts the helper and writes the configuration as JSON to the standard input of the helper. Then it closes the standard input. There is no configuration file, so the task cannot change the configuration.
- The helper copies the two FIFOs with the package `client/logmon/tasklog`. When the task closes both FIFOs, for example in a task restart, the helper opens them again and continues.
- The helper ignores SIGPIPE, so a stop of the agent does not stop it. It stops on SIGTERM.
- The task runner keeps the process ID and the start time of the helper in its hook state. After an agent restart, it uses the helper again only on two conditions. The process with that ID must have the same start time, and it must run the helper binary. This keeps the check of the CVE fixes for a reattach.
- Tests use the test binary as the helper: package `logmon` runs the helper when the first argument is `ronin-logmon`.
- Then remove the go-plugin path of `logmon`: the plugin, the gRPC protocol and the `logmon` subcommand of the agent.

## Rejected options

- One log process for each node: when it stops, the FIFOs of all tasks fill and all tasks stop.
- journald or conmon: this changes the `alloc logs` API, needs systemd and removes the limits on log files for each allocation. It helps only containers.

## Consequences

- Phase 2d comes after the CVE fixes in Phase 2b. The regression tests for CVE-2026-6959 (logmon FIFO) and CVE-2026-107347 (executor log files) must pass on the new helpers.
- If neither helper uses go-plugin, Phase 4 does not need to upgrade go-plugin.

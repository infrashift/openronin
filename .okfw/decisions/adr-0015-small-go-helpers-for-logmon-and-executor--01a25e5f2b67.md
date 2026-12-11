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

## Step 2: the agent uses ronin-logmon (done 2026-12-11)

- The agent starts the helper with `ronin-logmon` as argument 0. It writes the configuration as JSON to the standard input of the helper and closes it. There is no configuration file, so the task cannot change the configuration.
- The helper writes the line `ready` to its standard output when both FIFOs exist and have a reader. `Prestart` waits for this line for at most 10 seconds, so the driver never opens a FIFO before it exists.
- The helper holds a write end of each FIFO. So the reader does not get the end of the file when the task stops, and the next task process connects to the same reader. The first design opened the FIFOs again after the end of the file. A test showed a gap: a task that opens the FIFO in that gap gets EPIPE, and SIGPIPE can stop it.
- Limit: if a task removes its FIFO and makes a new FIFO at the same path, its restarted process waits for a reader. This affects only that task.
- The helper ignores SIGPIPE, SIGINT and SIGHUP, and it runs in its own session. It stops on SIGTERM. The agent sends SIGKILL after 5 seconds.
- The hook state holds the process ID and the start time of the helper. After an agent restart, `logmon.Reattach` opens a pidfd and then checks the start time and the command line of the process. Signals go through the pidfd, so a reused process ID cannot get a signal.
- The agent looks for `ronin-logmon` in the directory of its own binary. If it is not there, the agent binary runs as the helper and the agent logs a warning. Test binaries use this path too.
- The agent forwards the log lines of the helper to its own log, at the level of each line. After an agent restart, the agent does not get the lines of a helper that it found again.
- Removed: the `logmon` subcommand, the logmon go-plugin and gRPC protocol, and `client/logmon/proto`.
- A dev agent test: the helper used 3.9 MB RSS. It continued to copy the logs while the agent did not run, and the new agent found the same helper again. A job stop stopped the helper.

## Next: the executor

- Do the same for the `executor` process. It includes libcontainer for the `exec` driver, so measure how much memory it saves first.

---
x-okfw-id: "01a25e54-f024-7002-a785-811469c94468"
title: "Per-task helper process memory"
type: "Reference"
tags:
  - "logmon"
  - "executor"
  - "memory"
x-okfw-created: "2026-12-09T23:02:34-06:00"
x-okfw-timestamp: "2026-12-09T23:02:34-06:00"
description: "Measured memory of the logmon and executor helper processes that the client starts for each task."
---

# Per-task helper process memory

## Measurement

- Date: 2026-12-09. Build: commit `7a72ce7` plus the Linux-only change, Go 1.27.5, Linux amd64.
- Setup: one `nomad agent -dev`, one job with 10 `raw_exec` tasks. Each task writes one log line each 50 ms.
- Tool: `/proc/<pid>/smaps_rollup`. USS is the private memory of one process. PSS adds a fair part of the shared memory. RSS counts all shared pages again in each process, so RSS is not the cost.

| Process | Count | RSS (average) | PSS (average) | USS (average) | Threads |
|---|---|---|---|---|---|
| `nomad logmon` | 10 (one for each task) | 80 MB | 16 MB | 12.9 MB | 10 to 12 |
| `nomad executor` | 10 (one for each task) | 85 MB | 20 MB | 17.5 MB | 12 to 15 |
| `nomad agent -dev` | 1 | 107 MB | 43 MB | not measured | not measured |

For each `raw_exec` or `exec` task, the two helper processes use about 30 MB of private memory. For 100 tasks, this is about 3 GB.

## Facts from the code

- The client starts `logmon` for each task, for all drivers. It starts `executor` for each `exec`, `raw_exec` and `qemu` task.
- Each helper runs the full agent binary again with a different subcommand. Go runs the `init` functions of all linked packages in each process.
- A task can set `logs { disabled = true }` in Nomad 1.6.1. Then the client does not start `logmon` for that task.
- The helpers continue to run when the agent stops. The agent connects to them again when it starts. This keeps tasks alive during an agent restart.

## Phase 2d prototype of the log helper

- Date: 2026-12-11. Branch `phase-2d-helpers`, Go 1.27.5, Linux amd64.
- Setup: `TestMeasure_HelperMemory` in `client/logmon` starts 10 `nomad logmon` processes through `LaunchLogMon`, as the client does, and 10 `ronin-logmon` prototypes. Each process gets one line each 50 ms on stdout and on stderr. The test reads `/proc/<pid>/smaps_rollup` after 15 seconds.
- Run it with `LOGMON_MEASURE_NOMAD=bin/ronin LOGMON_MEASURE_HELPER=bin/ronin-logmon go test -v -run TestMeasure_HelperMemory ./client/logmon/`. Without these variables, the test skips.

| Process | Binary size | RSS (average) | PSS (average) | USS (average) | Threads |
|---|---|---|---|---|---|
| `nomad logmon` (go-plugin and gRPC) | 88.8 MB | 73.2 MB | 17.3 MB | 11.3 MB | 11 to 14 |
| `ronin-logmon` (prototype) | 4.7 MB | 4.0 MB | 1.5 MB | 1.2 MB | 9 to 11 |

The prototype uses about one tenth of the private memory. For 100 tasks, the log helpers use about 120 MB in place of about 1.1 GB. The first measure (12.9 MB USS) used a dev agent; this measure starts the processes from a test, so the numbers differ a little.

## Phase 2d prototypes of the executor helper

- Date: 2026-12-11. Branch `phase-2d-helpers` at `5fd802f`, Go 1.27.5, Linux amd64. Two runs gave the same values to 0.2 MB.
- Setup: a test program starts 10 processes of each kind below. Each process starts one task, `/bin/sh` that writes one line each 50 ms to a FIFO. The test program reads the FIFOs. It asks each process for the task statistics each second, as the client does. It reads `/proc/<pid>/smaps_rollup` after 20 seconds.
- The prototypes are not in the tree. Step 4 of [ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md) adds a measure test, as for the log helper.

| Process | Packages outside the standard library | Binary size | RSS (average) | PSS (average) | USS (average) | Threads |
|---|---|---|---|---|---|---|
| `nomad executor` (go-plugin and gRPC) | all of the agent | 88.4 MB | 77.7 MB | 22.4 MB | 16.3 MB | 13 to 15 |
| Prototype with the standard library only | 3 | 5.1 MB | 4.4 MB | 1.6 MB | 1.3 MB | 6 to 9 |
| The same prototype plus libcontainer (cgo, `nsenter`), which makes a libcontainer factory | 80 | 12.8 MB | 9.8 MB | 2.2 MB | 1.5 MB | 6 to 8 |
| The current `drivers/shared/executor` package in a small program, without go-plugin and gRPC | 334 | 30.0 MB | 28.9 MB | 10.0 MB | 8.1 MB | 12 to 14 |

- libcontainer adds only about 0.3 MB of private memory.
- The current executor package costs about 7 MB of private memory in each process, also without go-plugin. Its imports cause this: `nomad/structs`, `plugins/drivers` with HCL and cty, gopsutil, gRPC and protobuf, and consul-template.
- Limit: the test ran without root. So no prototype started a container with libcontainer. A container start uses more libcontainer code. But all processes share the pages of the binary, so these pages do not add to USS.

## Phase 2d ronin-executor

`TestMeasure_HelperMemory` in `drivers/shared/executor` (2026-12-11). Ten helpers of each kind, without root. Each helper runs one `/bin/sh` task that writes a line each 50 ms. The agent side reads a resource usage sample each second. The values are averages after 20 seconds.

| Process | Binary size | RSS (average) | PSS (average) | USS (average) | Threads |
|---|---|---|---|---|---|
| The agent binary as the helper | 88 MB | 70.1 MB | 17.2 MB | 11.5 MB | 10 to 11 |
| `ronin-executor`, Go defaults | 13.4 MB | 16.2 MB | 7.8 MB | 7.0 MB | 12 to 13 |
| `ronin-executor`, garbage collection target 20 | 13.4 MB | 13.8 MB | 5.4 MB | 4.6 MB | 13 to 14 |
| `ronin-executor`, target 20 and `GOMAXPROCS` 2 | 13.4 MB | 13.4 MB | 5.1 MB | 4.3 MB | 9 |

- An idle helper without a task uses 1.4 MB USS. All helpers share the pages of the binary.
- Without the resource usage samples, the result is almost the same (6.9 MB with the Go defaults). So the samples do not cause the heap.
- The agent binary rows use the same garbage collection settings, because the helper code sets them.

## Analysis (not a measurement)

[ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md) adds Phase 2d to the roadmap. The executor costs more than `logmon`, so the change includes both helpers.

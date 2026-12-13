---
x-okfw-id: "01a26317-32b0-703c-b124-68e2066888c6"
title: "ADR-0027: Agent logs use log/slog"
type: "ADR"
tags:
  - "adr"
  - "logging"
  - "slog"
  - "dependencies"
x-okfw-created: "2026-12-10T21:13:14-06:00"
x-okfw-timestamp: "2026-12-10T21:13:14-06:00"
description: "Phase 4b moves the agent code from hclog to log/slog, with an adapter for the dependencies that need hclog."
---

# ADR-0027: Agent logs use log/slog

# ADR-0027: Agent logs use log/slog

**Status:** Accepted
**Date:** 2026-12-10

## Context

The agent writes its own logs through `hashicorp/go-hclog`. 194 files of the agent code (not tests) import it. The Go standard library has a structured logger, `log/slog`, since Go 1.21.

These dependencies take an `hclog.Logger`: raft, the Vault or OpenBao client, the Consul client, consul-template and go-plugin. So the `go-hclog` module stays in `go.mod` after this phase. On 2026-12-10, the newest `go-hclog` release (v1.6.3, MIT license) has no bridge to `slog`.

The `monitor` command streams the agent logs through the intercept logger and the sinks of `hclog`.

This ADR does not apply to task logs. `logmon` copies the bytes of a task from its FIFOs to files. It does not write structured logs. [ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md) covers `logmon`.

## Decision

Phase 4b moves the agent code from `hclog.Logger` to `*slog.Logger`. The phase comes after Phase 4 and Phase 2d. Phase 4 sets the versions of the dependencies ([ADR-0026](/decisions/adr-0026-use-the-openbao-client-module--01a261216ab3.md)). Phase 2d can remove go-plugin from `logmon` and the executor.

1. Write an adapter that gives an `hclog.Logger` on top of a `slog.Handler`. The dependencies above get their logger from it.
2. Write a `slog.Handler` that copies each record to the `monitor` streams.
3. Change the packages one at a time. Each change passes `zmake verify`.
4. Add a changelog entry for the new log format.

## Consequences

- The agent code uses the logger of the standard library and has one log path.
- The text format and the JSON keys change. For example, `hclog` writes `@level`, `@message` and `@module`, and `slog` writes `level` and `msg`. Log parsers must change. OpenRonin has no compatibility promise.
- The binary does not become much smaller. The `go-hclog` module stays, because the dependencies use it.

## Progress

### Steps 1 and 2: done on 2026-12-13

- `helper/logging` has the adapter. `NewHCLog` gives an `hclog.Logger` that sends each message to a `slog.Handler`. The logger name is the `logger` attribute, and the arguments of `With` are attributes. `SetLevel` changes a shared `slog.LevelVar`. `StandardWriter` finds the level from a `[LEVEL]` mark, so the messages of the `log` package and of the helper programs keep their level.
- `helper/logging.Sinks` is a `slog.Handler` for the `monitor` streams. Each stream adds a sink with its own level and format, and removes it at the end. A handler from `WithAttrs` or `WithGroup` shares the set of sinks, so a new stream also gets the messages of loggers that exist before it. The set holds at most 256 sinks.
- The agent root handler is a `slog.MultiHandler` of the console, the log file, syslog and the sinks. All outputs share one level, and a reload sets it. The text level filter (`hashicorp/logutils`) is gone from `go.mod`.
- The server and the client get an `hclog.Logger` and the sinks (`LogSinks`) in place of the `hclog` intercept logger.
- A logger writes a level when the agent output or a sink wants that level. So `IsDebug` is true while a debug stream runs, and the stream gets the debug messages that code writes only after an `IsDebug` check.

Step 3 changes the packages from `hclog.Logger` to `*slog.Logger`, one at a time.

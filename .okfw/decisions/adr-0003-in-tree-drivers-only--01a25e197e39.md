---
x-okfw-id: "01a25e19-7e39-7017-8936-c03f171c2d11"
title: "ADR-0003: In-tree drivers only"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "All task drivers compile into the binary. OpenRonin does not load external driver or device plugins."
---

# ADR-0003: In-tree drivers only

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 loads task drivers and device plugins as external go-plugin processes. The plugin protocol sends the driver configuration schema as HCL2 (`plugins/shared/hclspec`). The change to CUE breaks this protocol.

## Decision

- OpenRonin compiles all task drivers into the binary.
- OpenRonin does not load external task drivers or device plugins.
- The executor, logmon and docklog processes continue to use go-plugin. They run outside the agent process. This keeps a fault in a task away from the agent.
- CSI plugins stay. The CSI standard uses gRPC, not HCL. Later, [ADR-0022](/decisions/adr-0022-remove-csi--01a260e235f0.md) removed CSI.

## Consequences

- We can remove the external plugin loader, the external gRPC servers and `hclspec`.
- Third-party Nomad driver plugins do not operate with OpenRonin.

## Implementation (Phase 2)

- Step A removed the code that loads external plugins:
  - the scan of the plugin directory, the start of plugin processes, and the reattach to a plugin process after an agent restart
  - the `plugin_dir` agent setting and the `-plugin-dir` flag
  - the reattach data that the driver manager and the device manager kept in the client state database
- The loader now creates each plugin from its in-tree factory. A `plugin` block that names no in-tree plugin stops the agent with an error. Nomad 1.6.1 ignored such a block, because the name could be an external plugin.
- The driver manager and the device manager keep one instance of each plugin. An in-tree plugin cannot exit by itself, so the managers do not start a plugin again.
- Step B removed the gRPC layer for external plugins:
  - the gRPC client and server of the base, driver and device plugins, and the base and device protobuf packages
  - `plugins/serve.go`, the plugin launcher and the example device plugin
  - the driver test harness now calls the driver directly, as the agent does
- The logmon and executor processes keep go-plugin and their protobuf packages. The executor protobuf uses messages from the driver protobuf, so that package stays.
- The driver protobuf still defines the `Driver` gRPC service. No code uses it. Phase 4 removes it when it generates the protobuf code again.

## Implementation (Phase 4)

- Phase 2d removed go-plugin from the logmon and executor processes. After that, only four exec messages of the driver protobuf had users.
- Phase 4 removed `driver.proto`, `driver.pb.go` and the conversion functions in `plugins/drivers/utils.go`. No code called them. The four exec messages are plain Go types in `plugins/drivers/exec_messages.go`, with the same field names and JSON names. `TestExecStreaming_ResponseWire` and `TestExecStreaming_RequestWire` keep the wire form.
- Phase 4 also removed two gRPC helpers with no users, and replaced the gRPC `bufconn` listener of `helper/bufconndialer` with a `net.Pipe` listener.
- OpenRonin code does not import gRPC now. gRPC stays an indirect module of `go-discover` (cloud auto-join).
- `hclspec` and `plugins/shared/structs/proto` keep their protobuf messages until Phase 5 removes HCL2.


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
- CSI plugins stay. The CSI standard uses gRPC, not HCL.

## Consequences

- We can remove the external plugin loader, the external gRPC servers and `hclspec`.
- Third-party Nomad driver plugins do not operate with OpenRonin.

---
x-okfw-id: "01a25e19-7e2f-747e-8868-803401158c9c"
title: "ADR-0002: No compatibility with Nomad 1.6.1 data"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "OpenRonin clusters start empty and do not read Nomad Raft data or talk to Nomad clients."
---

# ADR-0002: No compatibility with Nomad 1.6.1 data

**Status:** Accepted
**Date:** 2026-12-09

## Context

Compatibility with Nomad 1.6.1 Raft logs, snapshots and clients keeps a large quantity of code. Examples are version gates, `COMPAT` blocks, client state upgrades and shims for removed Raft message types.

## Decision

- OpenRonin does not read Nomad 1.6.1 Raft data or snapshots.
- OpenRonin servers do not operate with Nomad 1.6.1 clients.
- A new OpenRonin cluster starts with an empty data directory.
- When you remove a Raft message type or a snapshot type, do not keep a shim. Do not renumber the other types.

## Consequences

- We can remove version gates, `COMPAT` blocks and client state upgrades.
- Operators must build a new cluster. There is no in-place upgrade from Nomad.

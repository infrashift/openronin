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

## Implementation (Phase 2)

- Step 1 removed the version gates:
  - the `ServersMeetMinimumVersion` function
  - the minimum versions of autopilot, the scheduler configuration, the cluster ID and the keyring
  - the minimum versions of the ACL roles, auth methods, binding rules and node pools
  - the minimum versions of the eval delete filter and the plan format
  - the check that refused RPC to a node older than Nomad 0.8
  - the bridge network exception for a node older than Nomad 0.12
  - the `operator debug` warning for Nomad 0.11.0 to 0.11.2
  - the old code that removes one node in each request, and the old plan format. The server used them only when an old server was present.
- The servers now always use the newest behaviour. Before this change, an OpenRonin version such as 0.1.0 failed every gate.
- The scheduler still has a flag for disconnected clients. The call sites always give `true`. A later step removes the flag.
- Step 2 removed the `COMPAT` blocks that only read data or settings from old Nomad versions:
  - the FSM cases for the event sink types of the Nomad 1.0 beta, and the repair of leaked deployments after a snapshot restore
  - the `vsn` Serf tag for servers older than Nomad 1.3
  - the driver attribute fallback of the scheduler for clients older than Nomad 0.8
  - the `vault_grace` template setting and the `enabled` log setting
  - the old allow and deny option names of the client. The agent refuses them, because a deny list that stops to operate without an error is not safe.
  - the old signature of the Go API `Allocations().Stop`
- Some blocks that had a `COMPAT` marker stay, because they are not only for old data. The parent job summary repair and the evaluation of a job register are examples. Their comments now say why they stay.
- Step 3 removed the plan format of Nomad 0.9. The plan applier has sent allocation diffs since Nomad 0.9.2. The state store now refuses full allocations in plan results, and the `NodePreemptions` field of the request is gone. The scheduler test harness used the old format by default, so the scheduler tests did not use the format of the servers. Now they do. This change found the bug of the lost state record (see the bug register).
- Step 4 removed `Node.Resources` and `Node.Reserved` (Nomad 0.8 layout). The agent fills only `ReservedResources`, the fingerprinters send only `NodeResources`, and `node status` reads them. The tests of the mock node got a hidden reserved network from the old `Reserved` field. Without it, `TestPreemption` found a bug: the preemptor changed the node networks in the state store (see the bug register).
- Step 5 removed `Allocation.Resources`, `Allocation.TaskResources` and `Allocation.SharedResources` (Nomad 0.8 layout), in the server and in the API. The schedulers set only `AllocatedResources`. The state store, the network index, the client and the plan no longer read the old fields. `alloc status` and `node status` read `AllocatedResources`. `TestNetworkIndex_AssignTaskNetwork` used allocations with the old fields; it now uses `AllocatedResources`.
- Step 5 also removed the client state upgrade (`client/state/upgrade.go`, `08types.go`) and the state files of Nomad 0.7, 0.8 and 1.2 in its tests. The agent refuses a client state database with another layout version and tells the operator to remove the client state directory.
- The task network resources and `IOPS` keep their markers. Step 6 removes them.


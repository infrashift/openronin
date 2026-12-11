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
- The scheduler had a flag for disconnected clients, and the call sites always gave `true`. Step 8 removed the flag. An allocation reconnects when its task group sets `max_client_disconnect`. The change also split `filterByTainted` into small functions. The order of its checks did not change.
- Step 9 removed the deprecated server settings `start_join`, `retry_join`, `retry_max`, `retry_interval` and `protocol_version`. The `server_join` block holds the join settings. The `-join` and `-retry-*` flags already wrote to `server_join`.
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
- Step 6a removed task networks and `IOPS`. The server task resources have no `Networks` or `IOPS` field. The API keeps `Resources.Networks`, because the HTTP API ignores unknown JSON fields. The register, plan and job check endpoints refuse a job that sets it. The scheduler, the in-place update check and the client network manager use only the group network. `AssignTaskNetwork` is gone. The `TestPreemption` cases that asked for a task network are gone. With group networks, their test node had no host network, so most of them passed and tested nothing. Three new cases make the scheduler preempt an allocation that holds a group reserved port, on a node with a host network.
- Step 6b removed the code that reads the task networks of an allocation. The `Networks` field of `AllocatedTaskResources` stays in the server, because the flattened sum of `ComparableResources` uses the same type for the group networks. The API field is gone. The task environment, the network index, the client resource sum, the in-place update, the task service hook and `alloc status` use only the group network. The task environment gets the port variables only from `Shared.Ports`. The scheduler puts each group port in `Shared.Ports`, so the old conversion from `Shared.Networks` gave no new variables. `SetDriverNetwork` of the task environment is gone: only the task network variables used the port map of the driver. The executor no longer copies the task networks to and from protobuf. The QEMU `port_map` read its host ports from the task network, so step 6a made it forward no ports, with no error. It now reads the group ports (`Resources.Ports`), in the order of the labels. The Podman `port_map` already failed with an error without a task network. The error now tells the user to use `ports`. The mock allocations put their networks in the group network. After step 6a, many tests set task networks that had no effect. These tests now set the group network, so each test keeps the same network index. Bandwidth (`MBits`) stays until step 6c.
- Step 6c removed bandwidth as a resource of the scheduler. In Nomad 1.6.1, `NetworkIndex.Overcommitted` had its body in a comment and always returned false, so the fit check did not use bandwidth. Only the network preempt step and the in-place update check used it. The group check now refuses `mbits`, so all bandwidth asks are zero. With zero bandwidth, `PreemptForNetwork` gave only the allocations that hold the needed reserved ports. It used the first device where no high priority allocation holds such a port. It now does only this. Gone: the bandwidth fields of the network index, the network preempt resource and its distance functions, the in-place `mbits` check and the client bandwidth metrics. The node keeps its link speed (`MBits` of the node networks) as information. The API keeps `NetworkResource.MBits`, so the agent refuses a job that sets it and does not ignore the value.
- Step 7 removed the last `COMPAT` markers. These items are gone:
  - the conversion of node networks for clients older than Nomad 0.12 in `Node.Canonicalize`;
  - the task networks of the network index, and `yieldIP`;
  - the empty `NetworkResource.Canonicalize` of the API;
  - the test for allocations from Nomad 0.8.

  The other markers were on code that OpenRonin uses. Their comments now say what the code does.


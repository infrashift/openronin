---
x-okfw-id: "01a2782d-0479-7702-975f-755b00a3bb0c"
title: "ADR-0045: Fence of orphaned RBD claims"
type: "ADR"
tags:
  - "adr"
  - "ceph"
  - "rbd"
  - "phase-5c"
x-okfw-created: "2026-12-14T23:29:05-06:00"
x-okfw-timestamp: "2026-12-14T23:29:05-06:00"
description: "An operator marks an orphaned RBD claim lost, and the next allocation fences the old client."
---

# ADR-0045: Fence of orphaned RBD claims

**Status:** Accepted
**Date:** 2026-12-14

## Context

[ADR-0023](adr-0023-ceph-rbd-block-volumes--01a260e23605.md) keeps an RBD claim until the client releases it after `rbd unmap`. The garbage collection of an allocation does not delete its claims, because a claim can show a map that still exists.

So a claim can stay after its allocation is gone. The client of a new allocation on that image waits for each claim of another allocation that is not lost. So it waits without an end. The scheduler does not see this claim as a conflict, so it places the new allocation and the allocation does not start.

The same problem occurs when an allocation stops on a node that goes down before the client releases the claim. The server does not mark a terminal allocation lost, so its claim does not become a lost claim.

ADR-0023 lists an operator command for this case as an open item.

## Decision

- An operator can fence an orphaned claim. A fence marks the claim lost. It does not delete the claim.
- A lost claim starts the procedure of ADR-0023, step 6. The client of the next allocation on the image breaks each lock on the image with `rbd lock rm`. With the default Ceph setting, this adds the old Ceph client to the blocklist. Then the client maps the image and deletes the lost claim.
- So a fence keeps the data safe also when the old node still maps the image. A delete of the claim does not do this.
- A claim is an orphan when one of these conditions is true:
  - its allocation does not exist;
  - its allocation is terminal, and its node does not exist or has the status `down`.
- The server refuses a fence of a claim that is not orphaned. An allocation that runs, or that stops on a live node, releases its claims itself.
- A lost claim stays until the next allocation on the image deletes it. It does not stop a new allocation, so it does not need a delete command.
- The list command shows each claim, the status of its allocation and node, and whether it is an orphan.

## Interfaces

- Raft message type 71 (`RBDClaimFenceRequestType`) marks claims lost.
- RPC `Operator.RBDClaimList` needs `operator:read`. RPC `Operator.RBDClaimFence` needs `operator:write`. A fence request names at most 64 claims.
- HTTP: `GET /v1/operator/rbd/claims` (query parameter `volume`, a prefix of the volume ID) and `PUT /v1/operator/rbd/fence`.
- API: `Operator().RBDClaims()` and `Operator().RBDClaimFence()`.
- CLI: `ronin operator rbd claims [-volume <prefix>] [-orphaned] [-json]` and `ronin operator rbd fence <volume> <alloc ID>`.

## Example

```shell
$ ronin operator rbd claims -orphaned
Volume            Alloc ID  Node ID   Mode   Alloc Status  Node Status  Lost   Orphaned
rbd/pg-data[0]    6f1d2a3b  9c0e4b21  write  <none>        ready        false  true

$ ronin operator rbd fence 'rbd/pg-data[0]' 6f1d2a3b-0c1e-4b6a-9d2f-1e2a3b4c5d6e
Claim of allocation "6f1d2a3b-0c1e-4b6a-9d2f-1e2a3b4c5d6e" on "rbd/pg-data[0]" is lost. The next allocation on the image fences the old Ceph client.
```

## Consequences

- An operator can free an image without a change of the state store by hand.
- A fence adds the old Ceph client to the blocklist when the next allocation maps the image. If the old node still uses the image, its writes then fail. This is the intended result.
- The fence needs the full allocation ID, because the allocation of an orphaned claim does not exist and a prefix search cannot find it.

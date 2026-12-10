---
x-okfw-id: "01a260e2-35f0-754b-917c-844129971f4c"
title: "ADR-0022: Remove CSI"
type: "ADR"
tags:
  - "adr"
  - "csi"
  - "storage"
x-okfw-created: "2026-12-10T10:56:07-06:00"
x-okfw-timestamp: "2026-12-10T10:56:07-06:00"
description: "Phase 2 removes CSI. Static host volumes stay, and Phase 5c adds Ceph RBD volumes."
---

# ADR-0022: Remove CSI

# ADR-0022: Remove CSI

**Status:** Accepted
**Date:** 2026-12-10

## Context

- CSI in Nomad 1.6.1 has about 20,600 lines of Go in 45 files (11,600 lines of code and 9,000 lines of tests). 100 more files refer to it.
- CSI plugins are external processes. Each storage system needs a controller job and a node job, often with privileged containers. [ADR-0003](/decisions/adr-0003-in-tree-drivers-only--01a25e197e39.md) keeps drivers in the tree only, and CSI does not agree with this rule.
- The CSI claim state in Raft has a history of bugs: claims that stay after the allocation stops, and wrong controller health counts.
- CVE-2024-10975 is in the CSI endpoint. See [CVE register](/security/cve-register--01a25e197df7.md).

## Decision

- Phase 2 removes CSI. These parts go:
  - the RPC endpoints, the state tables, the volume watcher and the scheduler checks
  - the client CSI hook and manager, the dynamic plugin registry and `plugins/csi`
  - the `volume` and `plugin` commands for CSI, and the CSI API
- Static host volumes stay.
- Phase 5c adds Ceph RBD block volumes without CSI. See [ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md).

## Consequences

- From Phase 2 to Phase 5c, OpenRonin has no network block storage. A job can use static host volumes, for example CephFS or NFS mounts that the operator makes on each node.
- CVE-2024-10975 closes, because its code is gone.
- The CSI Raft message types and snapshot types stay reserved.

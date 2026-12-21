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

## Implementation (Phase 2)

- Phase 2 removed these parts:
  - the `CSIVolume`, `CSIPlugin` and `ClientCSI` RPC endpoints, and the state tables `csi_volumes` and `csi_plugins`
  - the Raft message types 35 to 37, 39 and 40, and the snapshot types 17 and 18; the numbers stay reserved
  - the volume watcher, the CSI garbage collection core jobs and their agent settings `csi_volume_claim_gc_interval`, `csi_volume_claim_gc_threshold` and `csi_plugin_gc_threshold`
  - the CSI checks of the scheduler, and the CSI plugin fields of the node
  - the client CSI hook, the plugin supervisor hook, the CSI manager and the dynamic plugin registry
  - the client `CSI` RPC endpoint, and the two buckets of the client state database that kept CSI data
  - `plugins/csi`, the `csi_plugin` task block, and the `access_mode`, `attachment_mode` and `mount_options` fields of the volume block
  - `/v1/volumes`, `/v1/volume/csi/`, `/v1/plugins` and `/v1/plugin/csi/`, the `volume` and `plugin` commands, and the `plugins` and `volumes` search contexts
  - the `plugin` block of ACL policies and the namespace capabilities `csi-register-plugin`, `csi-write-volume`, `csi-read-volume`, `csi-list-volume` and `csi-mount-volume`
  - the module `github.com/container-storage-interface/spec`
- The server refuses a volume of a type other than `host`. Nomad 1.6.1 dropped a volume of an unknown type when it converted the API job, and the job ran without the volume. Now the conversion keeps each volume, and the job checks refuse the unknown type.
- `hcl.Decode` ignores unknown keys. So the policy parser refuses the `plugin` block explicitly. A policy with this block does not load.

## Consequences

- From Phase 2 to Phase 5c, OpenRonin has no network block storage. A job can use static host volumes, for example CephFS or NFS mounts that the operator makes on each node.
- CVE-2024-10975 closes, because its code is gone.
- The CSI Raft message types and snapshot types stay reserved.
- Phase 13 (2026-12-21) added dynamic host volumes, without CSI and without plugins. See [ADR-0049](/decisions/adr-0049-dynamic-host-volumes--01a299c10bba.md).

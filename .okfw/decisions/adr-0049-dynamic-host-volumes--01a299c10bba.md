---
x-okfw-id: "01a299c1-0bba-7a04-a031-b9819cdb01a5"
title: "ADR-0049: Dynamic host volumes"
type: "ADR"
tags:
  - "adr"
  - "volumes"
  - "scheduler"
  - "acl"
x-okfw-created: "2026-12-21T11:58:15-06:00"
x-okfw-timestamp: "2026-12-21T11:58:15-06:00"
description: "A user makes a volume on a node with the API. A sticky claim keeps a job on its data."
---

# ADR-0049: Dynamic host volumes

**Status:** Accepted
**Date:** 2026-12-21

## Context

- A host volume existed only when an operator changed the agent configuration of a node ([ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md) added the reload). [ADR-0022](/decisions/adr-0022-remove-csi--01a260e235f0.md) removed CSI. So a user could not make a volume with the API.
- A stateful job on local disks must return to its own data. Before, the scheduler selected each node that has a volume with the correct name.
- Nomad 1.10 has a function with the same name. This design comes from the public documents and the bulletins in the section "Sources", and from the RBD code of this repository. The author did not read the Nomad source ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

### Volumes

- A dynamic host volume is a record in the server state and a directory on one node. The name is unique on its node. The client knows a volume by its ID, a UUID.
- The backend `directory` makes a directory. The backend `image` makes a file of a fixed size with ext4 or xfs, and the client mounts it with a loop device. A register request makes a volume from a path that exists.
- The backends are part of the client. There are no external plugins ([ADR-0003](/decisions/adr-0003-in-tree-drivers-only--01a25e197e39.md)).
- The server writes the record first and then calls the client. So the server knows each volume that a client possibly made. If the client refuses, the server deletes the record.
- A delete marks the record, calls the client and then deletes the record. A user can send it again. The state store refuses a delete while an allocation uses the volume.
- The server does not store the state (`ready`, `pending`, `unavailable`, `deleting`). It finds the state from the record and the node.
- The client saves its volumes in its state database. A volume that fails to restore is not on the node, but the agent starts.

### Use in a job

- A job uses a dynamic volume with the type `host`. It must be in the namespace of the volume.
- The access modes are `single-writer`, `multi-writer` and `reader-only`. One function checks them for the scheduler and for the plan applier.
- An allocation has the IDs of its volumes. The client refuses to start a task when the ID on the node is different.
- The client also counts the allocations that use a volume. A new writer waits until the tasks of the last writer stop.

### Sticky claims

- A request with `Sticky` makes a claim: job, allocation name and request to volume ID. The state store writes the claim in the Raft entry of the allocation.
- The next allocation with the name goes only to this volume. If the node is down, the evaluation waits.
- A claim ends with `job stop -purge`, with the delete of the volume or with `volume claim delete`. The garbage collection of a job does not end it, so a job that stops for a night does not start on empty data.
- A claim of a writer keeps other writers off a `single-writer` volume.

### Permissions

- The namespace capabilities are `host-volume-read`, `host-volume-create`, `host-volume-delete` and `host-volume-register`. No policy level has the last one.
- A register request also needs the agent setting `Client.DynamicVolumes.RegisterPaths`. The client follows symbolic links before the check, and it does the check again at each start.
- Each endpoint checks the namespace of the object, not the namespace of the request. If a token cannot read an object, the answer is the same as for an object that does not exist.

## Security

The public bulletins show three faults of the Nomad function. This design does not have them, and a test checks each one:

| CVE | Fault | Here |
|---|---|---|
| CVE-2026-7474 | A path in the plugin ID | The backend is one of three fixed words. The client refuses an ID that is not a UUID |
| CVE-2026-14896 | A claim delete did not check the namespace of the claim | `HostVolume.DeleteClaim` checks it |
| CVE-2026-102260 | A list of all namespaces showed volumes without permission | `HostVolume.List` checks each volume |

The client endpoint is also an RPC that a user can call. So each server sends only the record of its own state, and it sends a delete only for a volume with a delete that started.

## Rejected choices

- External plugins: they are a second way to run programs as root.
- One Raft entry for a claim after the allocation: a second plan can then use the volume between the two entries.
- The end of a claim at the garbage collection of the job: the user loses the data without a request.
- A quota on the size of the volumes, a change of the size, snapshots and block devices are not in this phase.

## Consequences

- Upgrade all the servers before a user makes a volume. The change adds Raft message types that a v0.1.0 server does not know.
- A drain stops a sticky allocation until its node is eligible again.
- `volume delete -force` and a volume that the servers do not know leave data on the disk of the node. The operator must delete it.
- `ronin job plan` does not check the permissions of the volumes, as before.

## Sources

- <https://developer.hashicorp.com/nomad/docs/other-specifications/volume/host>, <https://developer.hashicorp.com/nomad/docs/other-specifications/volume/capability>
- <https://developer.hashicorp.com/nomad/docs/job-specification/volume>, <https://developer.hashicorp.com/nomad/docs/other-specifications/acl-policy>
- <https://developer.hashicorp.com/nomad/api-docs/volumes>, <https://developer.hashicorp.com/nomad/docs/configuration/client>, <https://developer.hashicorp.com/nomad/plugins/author/host-volume>
- <https://discuss.hashicorp.com/t/hcsec-2026-15-nomad-vulnerable-to-path-traversal-in-dynamic-host-volume-which-may-lead-to-code-execution/77417>
- <https://discuss.hashicorp.com/t/hcsec-2026-22-nomad-vulnerable-to-cross-namespace-host-volume-claim-deletion/77562>
- <https://discuss.hashicorp.com/t/hcsec-2026-51-nomad-vulnerable-to-cross-namespace-information-disclosure-in-multiple-endpoints/77929>

## Results

- `client/hostvolume` has the volumes of a client. `client/blockfs` has the mounts and the file system tools, and the RBD code uses it too.
- `TestClient_HostVolume_Life`, `TestClient_HostVolume_Blocked`, `TestClient_HostVolume_Register` and `TestClient_HostVolume_Namespaces` use a server and a client with ACLs on.
- `TestSmoke_HostVolume` uses the CLI and a dev agent. `scripts/volume-e2e-run.sh` checks the images with real loop devices. It needs root.

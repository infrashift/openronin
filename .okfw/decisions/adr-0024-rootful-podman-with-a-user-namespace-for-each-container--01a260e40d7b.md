---
x-okfw-id: "01a260e4-0d7b-7303-ab30-90a65692ce6f"
title: "ADR-0024: Rootful Podman with a user namespace for each container"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "podman"
x-okfw-created: "2026-12-10T10:58:08-06:00"
x-okfw-timestamp: "2026-12-10T10:58:29-06:00"
description: "Each Podman container gets its own user namespace. ID-mapped mounts keep the owners of the task files."
---

# ADR-0024: Rootful Podman with a user namespace for each container

# ADR-0024: Rootful Podman with a user namespace for each container

**Status:** Accepted
**Date:** 2026-12-10

## Context

- The client agent runs as root. It makes the network namespace of each group with CNI, it sets cgroups, and in Phase 5c it maps RBD images.
- Rootless Podman cannot join the network namespace that the client makes. So bridge networks and Consul Connect sidecars do not work with rootless Podman.
- Rootful Podman puts a container in the user namespace of the host when the task does not set `userns`. Then root in the container is root on the host.
- With `userns = "auto"`, Podman gives each container its own range of user and group IDs from `/etc/subuid` and `/etc/subgid`. Root in the container is then a user with no privilege on the host.

## Decision

Phase 2e makes these changes:

- **Rootful Podman is the supported mode.** The driver uses the socket of the root Podman service.
- **`auto` is the default.** A new driver option sets the default user namespace mode. Its default value is `auto`. The driver uses it when the task does not set `userns`.
- **The host user namespace needs privilege.** The gate of [ADR-0020](/decisions/adr-0020-podman-privilege-gates--01a26017d481.md) refuses `userns = "host"` when the driver does not allow privileged containers. The gate also refuses `keep-id`, because it applies only to rootless Podman.
- **ID-mapped mounts.** The driver mounts the `alloc`, `local` and `secrets` directories and the host volumes with the `idmap` option. The files then have the correct owner in the container. If the node cannot make an ID-mapped mount, the task fails with a clear error. It does not start with files that it cannot read.
- **Fingerprint.** The driver reports if Podman is rootless and if the node has ID ranges for the `containers` user.
- **Rootless Podman is only for local tests.** The driver refuses a task in a bridge network on rootless Podman.
- **Block devices.** A Podman task does not get a raw block device. An RBD volume in block mode is for the QEMU driver only. A Podman task gets an RBD volume in file system mode. See [ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md).

## Consequences

- Each node needs `/etc/subuid` and `/etc/subgid` ranges for the `containers` user. The ranges must be large enough for all the containers on the node.
- ID-mapped mounts need crun and kernel support for each file system type. The `secrets` directory is tmpfs, and an ID-mapped tmpfs mount needs Linux 6.3 or later.
- Phase 2e must test that a Connect sidecar in an automatic user namespace can join the network namespace of the group.
- The driver tests for this phase need root, as the `client` and `drivers` test groups do.

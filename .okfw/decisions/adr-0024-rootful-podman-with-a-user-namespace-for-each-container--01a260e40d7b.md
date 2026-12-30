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
- **The host user namespace needs privilege.** The gate of [ADR-0020](/decisions/adr-0020-podman-privilege-gates--01a26017d481.md) refuses `userns = "host"` when the driver does not allow privileged containers. The gate also refuses `keep-id`, because it applies only to rootless Podman. Since 2026-12-29, a task needs this permission for each value other than `auto` and `auto:size=<number>`. The values `ns` and `container` and the ID mappings can also select IDs of the host.
- **ID-mapped mounts.** The driver mounts the `alloc`, `local` and `secrets` directories and the host volumes with the `idmap` option. The files then have the correct owner in the container. If the node cannot make an ID-mapped mount, the task fails with a clear error. It does not start with files that it cannot read.
- **Fingerprint.** The driver reports if Podman is rootless and if the node has ID ranges for the `containers` user.
- **Rootless Podman is only for local tests.** The driver refuses a task in a bridge network on rootless Podman.
- **Block devices.** A Podman task does not get a raw block device. An RBD volume in block mode is for the QEMU driver only. A Podman task gets an RBD volume in file system mode. See [ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md).

## Consequences

- Each node needs `/etc/subuid` and `/etc/subgid` ranges for the `containers` user. The ranges must be large enough for all the containers on the node.
- ID-mapped mounts need crun and kernel support for each file system type. The `secrets` directory is tmpfs, and an ID-mapped tmpfs mount needs Linux 6.3 or later.
- Phase 2e must test that a Connect sidecar in an automatic user namespace can join the network namespace of the group.
- The driver tests for this phase need root, as the `client` and `drivers` test groups do.

## Implementation (Phase 2e, 2026-12-11)

- `drivers/podman/userns_policy.go` has the rules. `TestResolveUserNS`, `TestAddIDMapOptions`, `TestCheckSubIDRanges` and `TestCheckRootlessNetwork` cover them without root.
- The plugin option `default_userns` has the default `auto`. The agent refuses `keep-id` and `nomap` as the default.
- The driver parses the `userns` value before it checks the ID ranges. Then a syntax error in the task gets a syntax error message.
- Before a task in an `auto` user namespace starts, the driver reads `/etc/subuid` and `/etc/subgid`. It refuses the task with a clear error when the `containers` user has no range. The fingerprint reports the same check as `driver.podman.userns_auto`.
- The driver adds `idmap` after it makes the mounts. Only the binds of the task directories and of the host volumes get it. The binds of the `volumes` task option do not get it.
- When the operator sets `default_userns = "host"`, a task gets the host user namespace without `allow_privileged`. That is the choice of the operator.

## Root checks (2026-12-15)

`zmake podman-e2e-prepare` builds the checks, and `sudo scripts/podman-e2e-run.sh` runs them. The run script has its own mount and network namespaces, Podman service, storage and ID ranges. So it does not change the ID files, the firewall or the containers of the host.

The first runs were in a virtual machine with Rocky Linux 10.2, Linux 6.12, Podman 6.1.4, crun 1.30.1 and SELinux in the mode `Enforcing`.

- **Passed: ID-mapped binds.** A task as root and a task as user 1234 read and write the `alloc`, `local` and `secrets` directories and a host volume. The files have the correct owner on the host. The task cannot read a file of the host root user through a bind without ID mapping.
- **Passed: separate ranges.** Two tasks get different ID ranges, and root in each container is a user with no privilege on the host.
- **Failed at first: Connect sidecars with the default settings.** There were three causes:
  1. Podman sets the sysctl `net.ipv4.ping_group_range` in each container, from `default_sysctls` in `containers.conf`. A container in an `auto` user namespace cannot write it in the network namespace that the agent made. So no Podman task in a bridge network started. Podman 4.9.3 and 6.1.4 have the same rule in their source.
  2. The Envoy image starts as root and changes the owner of its output streams. In an `auto` user namespace, that fails and the sidecar stops.
  3. SELinux did not let a container connect to the Consul socket of the agent.

A bridge network on Rocky Linux 10 also needs the package `kernel-modules-extra`. The CNI plugins use the kernel module `xt_comment` from it.

## Fixes for Connect (2026-12-15)

The operator accepted these three fixes:

1. **Node setting.** A node needs `default_sysctls = []` in `containers.conf`. The Podman API cannot remove a default sysctl for one container. Without the setting, the error of the task tells the operator what to do (`explainStartError`).
2. **User 101.** The default sidecar and gateway tasks run as user `101`, the `envoy` user of the image. The `sidecar_task` block can set a different user. A task with a different driver does not get the default.
3. **SELinux module.** `dist/selinux/openronin-connect.cil` lets `container_t` connect to a Unix stream socket of `unconfined_service_t`. That is the domain of an agent that systemd starts. The release archive holds the module. The alternative was to run the sidecars without an SELinux label, and that gives a container more access.

`docs/podman.md` tells the operator how to prepare a node. On the Rocky Linux virtual machine with SELinux in the mode `Enforcing`, the root checks pass. An agent that systemd started, with the steps of that page, also passed. Without the sysctl setting the task failed with the new error. Without the module the sidecar did not get its configuration.

## No Connect test until OpenMiso (2026-12-15)

The operator decided that OpenRonin does not test against Consul. The Connect test comes back with OpenMiso, when OpenMiso has a release ([ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md)). The test with Consul 1.14.4 is in the commit `38da51a`, in `smoke/connect_test.go`. The fixes for Connect stay.

The root checks now have `TestBridgeE2E` in its place. Two Podman tasks in one group get different user namespaces and the same network namespace. This check does not need Consul, Envoy or the SELinux module. It passes on these two systems:

| System | Linux | Podman | crun | SELinux |
|---|---|---|---|---|
| Rocky Linux 10.2, virtual machine | 6.12 | 6.1.4 | 1.30.1 | `Enforcing` |
| Pop!_OS 24.04, host | 6.17 | 4.9.3 | 1.14.1 | none |

The two `TestRootfulE2E` tests also pass on the two systems. The Connect test with Consul did not start on the host. The hosts file had no line for `localhost`, so the agent did not find Consul.

## Connect check with OpenMiso (2026-12-16)

The Connect test is back as `TestConnectE2E`, with OpenMiso and Envoy 1.40.2. The operator ran the four root checks on Pop!_OS 24.04 with Linux 6.17, Podman 4.9.3 and crun 1.14.1. All four passed: `TestRootfulE2E_IDMappedBinds`, `TestRootfulE2E_SeparateRanges`, `TestBridgeE2E` and `TestConnectE2E`.

## Not verified

- Connect sidecars with OpenMiso on a system with SELinux in the mode `Enforcing`. The test with Consul passed there.

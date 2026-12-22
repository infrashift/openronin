---
x-okfw-id: "01a29fd4-ea49-7440-88c2-93435a86cb1b"
title: "ADR-0054: Each process of a group can bind each port"
type: "ADR"
tags:
  - "adr"
  - "network"
  - "podman"
  - "phase-23"
x-okfw-created: "2026-12-22T16:17:40-06:00"
x-okfw-timestamp: "2026-12-22T16:17:40-06:00"
description: "The agent sets ip_unprivileged_port_start to 0 in each group network namespace that it makes."
---

# ADR-0054: Each process of a group can bind each port


**Status:** Accepted
**Date:** 2026-12-22

## Context

- The agent makes the network namespace of each group with the mode `bridge` or `cni/<name>`, as host root. So the user namespace of the host owns it.
- Rootful Podman puts each container in its own user namespace ([ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md)). The root user of the container has no `CAP_NET_BIND_SERVICE` in a network namespace that the host owns. So a task cannot listen on a port below 1024. The Ansible collection found this with an SSH server that must listen on port 22 (finding J7).
- The container cannot change the sysctl itself. ADR-0024 found the same limit for `net.ipv4.ping_group_range`.
- Docker sets `net.ipv4.ip_unprivileged_port_start` to 0 in the network namespace of each container. Without this, a job that works with Docker does not work with OpenRonin.

## Decision

- When the agent makes the network namespace of a group, it sets `net.ipv4.ip_unprivileged_port_start` to 0 in it (`defaultNetworkManager.CreateNetwork`, `nsutil.SetSysctl`). Each process in the namespace can then bind each port.
- If the agent cannot set the sysctl, it removes the namespace and the allocation fails. The behavior is then the same on each node.
- The agent does not change the sysctl when it finds a namespace that exists, after a restart. It set the value when it made the namespace.
- There is no setting to turn this off.

## Consequences

- A task in a group network can listen on port 22, 80 or 443 without a capability.
- The change applies only in the namespace of one allocation. The host namespace and the namespaces of other allocations do not change. In the group namespace, each task of the allocation can bind each port. The tasks of a group already share the namespace.
- A task in the mode `host` does not change. It uses the host namespace and its rules.
- Test: `TestDefaultNetworkManager_UnprivilegedPorts` (needs root). It passed 5 runs of 5 on a Rocky Linux 10.3 lab VM. On the same VM, a process in a child user namespace tried to bind port 22 in a namespace of host root. It failed before the change of the sysctl, and worked after it.
- The Podman root checks of ADR-0024 pass on Rocky Linux 10.3 with this change (2026-12-22). They are the driver, the bridge network and Connect, with and without ACLs.

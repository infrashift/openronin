---
x-okfw-id: "01a26017-d481-7a0a-a7dd-0faeec2b0087"
title: "ADR-0020: Podman privilege gates"
type: "ADR"
tags:
  - "podman"
  - "security"
  - "driver"
x-okfw-created: "2026-12-10T07:15:04-06:00"
x-okfw-timestamp: "2026-12-10T07:15:04-06:00"
description: "The Podman driver refuses privileged mode, extra capabilities and host volumes unless the plugin configuration allows them."
---

# ADR-0020: Podman privilege gates

## Context

Podman is the first-class container driver of OpenRonin ([ADR-0008](/decisions/adr-0008-podman-replaces-docker-and-java--01a25e197e6a.md)). The imported Podman driver v0.5.1 has three unsafe defaults. Upstream v0.6.6 still has them.

- Each job can set `privileged = true`. No plugin option stops it.
- Each job can add each capability with `cap_add`, for example `sys_admin`.
- The default enables volumes. Each job can mount each host path, for example `/`.

With rootful Podman, each of these gives root on the host to each user who can submit a job. The Docker driver of Nomad 1.6.1 has `allow_privileged` (default false), `allow_caps` (default: the Nomad set) and volumes disabled by default.

## Decision

- Add `allow_privileged` to the Podman plugin configuration. The default is false. A privileged task fails when the option is false.
- Add `allow_caps` to the Podman plugin configuration. The default is the Nomad set of `drivers/shared/capabilities`, the same as the Docker driver. A task that adds a capability outside `allow_caps` fails. The container drops each Docker default capability that `allow_caps` does not have, so the default drops `NET_RAW`.
- Change the default of `volumes.enabled` to false.
- An option that weakens the isolation of the container also needs `allow_privileged`. In v0.5.1 these options are `devices`, `apparmor_profile = "unconfined"`, and the `container:` and `ns:` forms of `network_mode` and `userns`. Those forms join a namespace of another container or of a host path, and the other container can belong to a different job. The `task:` form joins a task of the same allocation, and `network_mode = "host"` is a normal Nomad network mode, so they stay allowed.
- Each later port that adds an option of this type adds it to `privilegedOptions`. The ports of #425, #382 and #515 added these values:
  - `oom_score_adj` below 0, because the OOM killer then stops other processes of the host first
  - `ipc_mode` with `host`, `container:` or `ns:`
  - `security_opt` with `seccomp` (also a custom profile, because a task can write a profile in its allocation directory), `apparmor=unconfined`, `label=disable`, `label=nested`, `unmask` or `systempaths`
- `security_gates.go` holds the checks. The checks use `capabilities.Delta`, as the Docker driver does.

## Consequences

- This is a change for users of the upstream driver. A job that uses `privileged`, a capability outside the Nomad set, or a host volume fails until the operator sets the plugin option.
- When a later port adds host namespace options, for example `ipc_mode` (#515), each host mode must have a gate too (the class of CVE-2026-14373).
- The Docker driver of Nomad 1.6.1 does not gate `devices` or the namespace forms. OpenRonin is stricter.
- The test harness of the driver sets `allow_privileged` and adds `sys_time` to `allow_caps`, because two tests need them.
- A smoke test on 2026-12-10 with rootless Podman 4.9.3 confirmed the gates. A privileged job, `cap_add = ["sys_admin"]` and a host volume failed. A plain job and `cap_add = ["chown"]` ran.

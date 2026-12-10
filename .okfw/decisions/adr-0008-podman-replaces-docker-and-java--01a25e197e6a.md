---
x-okfw-id: "01a25e19-7e6a-7118-9128-b3cc68d1f852"
title: "ADR-0008: Podman replaces Docker and Java"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The Podman driver becomes in-tree and the default container driver; Docker and Java go."
---

# ADR-0008: Podman replaces Docker and Java

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 has in-tree Docker and Java drivers. The Podman driver is an external plugin in `hashicorp/nomad-driver-podman`. That repository uses MPL-2.0. Its release v0.5.1 uses the Nomad v1.6.0 plugin interfaces.

## Decision

- Remove the Java driver.
- Copy the Podman driver v0.5.1 into `drivers/podman`. Make it an in-tree driver.
- Port the later Podman driver changes that use MPL-2.0 and do not need BUSL Nomad code. Port the security fixes first.
- Make Podman the default container driver, also for Consul Connect sidecars.
- Then remove the Docker driver.

## Consequences

- Clients need Podman to run container tasks.
- The Docker CVE classes (host namespace modes, symlink mounts) must have tests on the Podman driver.
- The [Podman driver import](/architecture/podman-driver-import--01a25fe16b29.md) records the source commit and the local changes.

---
x-okfw-id: "01a26847-cee3-77e2-903e-3268fbc5c9b7"
title: "ADR-0028: Scope of the rename to OpenRonin"
type: "ADR"
tags:
  - "adr"
  - "rename"
  - "phase-3"
x-okfw-created: "2026-12-11T21:24:26-06:00"
x-okfw-timestamp: "2026-12-11T21:24:26-06:00"
description: "Phase 3 renames the module, binary, environment variables, headers, metric prefix and text to OpenRonin, in steps."
---

# ADR-0028: Scope of the rename to OpenRonin

# ADR-0028: Scope of the rename to OpenRonin

**Status:** Accepted
**Date:** 2026-12-11

## Context

- The user chose the full rename. It covers the module path, the binary, the `NOMAD_*` environment variables and the `X-Nomad-*` headers. It also covers the metric prefix, the default paths and the text of the command line.
- "Nomad" is a trademark of HashiCorp. The MPL-2.0 license gives no right to use it.
- The rename must keep each HashiCorp copyright line and each SPDX line ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

Phase 3 does the rename in steps. Each step is one commit that passes the gates.

1. **Module path.** `github.com/hashicorp/nomad` becomes `github.com/infrashift/openronin`, also for the `api` and `tools` modules. A script changes only quoted paths. Links to upstream issues in comments do not change.
2. **Binary.** The agent and the command line are `ronin`. The helpers stay `ronin-logmon` and `ronin-executor`.
3. **Environment variables.** Each `NOMAD_*` name becomes `RONIN_*`: the command line, the task environment and the tests.
4. **HTTP headers.** Each `X-Nomad-*` header becomes `X-Ronin-*`.
5. **Metrics and node attributes.** The metric prefix becomes `ronin`. The node attributes `nomad.version`, `nomad.revision` and `nomad.advertise.address` become `ronin.*`. The fingerprinter that sets them is `ronin` in `fingerprint.allowlist` and `fingerprint.denylist`. The syslog tag is `ronin`.
6. **Text, default names and version.** Step 6 has four commits.
   - 6a: the text of the command line says OpenRonin and `ronin`.
   - 6b: the default names that other systems show change to `ronin`. These are the Consul service and check names, the `external-source` meta and the Circonus app. They are also the cgroup parents, the bridge, the CNI network, the iptables chain and the node attribute `ronin.bridge.hairpin_mode`. They also include the Envoy stats tags, the Podman labels (`com.github.infrashift.openronin.*`), the Podman log driver name and the default file names.
   - 6c: the TLS domain becomes `ronin`, for example `server.global.ronin`.
   - 6d: the version becomes 0.1.0 ([ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md)), and the README is new, in STE. The source has `0.1.0-dev` until the release commit.

These names do not change:

- The Go package directories and identifiers, for example the `nomad` package of the server and `NomadResources`. They are not visible to users.
- The field names of the HTTP API JSON. Phase 5 makes the CUE schemas from them.
- The second part of a metric name, for example `nomad` in `ronin.nomad.rpc.query`. It is the name of the server subsystem.
- Comments that tell where code came from, and links to upstream issues.
- The archived changelog `CHANGELOG-HashiCorp-Nomad-1.6.1.md` and the fork notice in `CHANGELOG.md`.
- `.release/`. Phase 3b deletes it ([ADR-0025](/decisions/adr-0025-release-only-tar-gz-archives--01a261022583.md)).

## Consequences

- consul-template v0.31.0 imports `github.com/hashicorp/nomad/api`. Before the rename, the `replace ./api` line gave it the local copy. Now it gets the upstream module from January 2023, which is MPL-2.0. The client blocks the Nomad template functions that use it. The consul-template upgrade of Phase 4 removes this dependency or changes it.
- The generated protobuf files keep the old `go_package` text in their compressed descriptors. Only their Go import lines change. The code does not use that text. `buf.gen.yaml` has the new path, so the next run of `buf` uses it.
- Users of Nomad tools must change their environment variables, headers and metric queries. The changelog lists each change.

---
x-okfw-id: "01a25fe1-6b29-7e0b-badd-2f92fbcc4d4d"
title: "Podman driver import"
type: "Note"
tags:
  - "podman"
  - "driver"
  - "import"
x-okfw-created: "2026-12-10T06:15:38-06:00"
x-okfw-timestamp: "2026-12-10T06:15:38-06:00"
description: "Source, version and local changes of the in-tree Podman driver, imported from nomad-driver-podman v0.5.1."
---

# Podman driver import

## Source

- Repository: `github.com/hashicorp/nomad-driver-podman`, license MPL-2.0.
- Version: tag `v0.5.1`, commit `ef9cf4b05613534549abbe92d7f687d9abc6cb18`.
- Path in OpenRonin: `drivers/podman`. The gates treat it as imported code ([ADR-0019](/decisions/adr-0019-imported-code-ratchets-from-its-import--01a25fe16b20.md)).

## Changes in the import commit

- Package `main` became package `podman`. OpenRonin did not import `main.go`, which served the external plugin.
- The import paths point to the in-tree packages.
- `CatalogEntry` registers the driver in `helper/pluginutils/catalog`.
- The upstream `version` package is not imported. The constant `pluginVersion` is `0.5.1`.
- The CPU stats types come from `helper/stats`, and `stats.Init` from `client/stats`. The driver calls `stats.Init(0)`, which does not change the CPU value that the client sets.
- `image_ref.go` replaces `containers/image/v5`. It uses `docker/distribution/reference`, which the tree already has. So the import adds no module to `go.mod`.
- The tests that use the driver harness need root, because the harness makes a cgroup for each task. Without root they skip.
- `selinux_test.go` replaces the upstream `ci.TestSELinux` helper.

## Ported changes

| Upstream | Version | Change in OpenRonin |
|---|---|---|
| GH-527 | 0.6.6 | When the plugin configuration disables volumes, the driver resolves the symbolic links in each volume source. A source outside the allocation directory stops the task. The upstream helper says that it came from Nomad 2.0.4, so OpenRonin did not copy it ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). `checkVolumeInAllocDir` uses the new `escapingfs.ResolvesOutside`. |

## Secret scan

whac finds 12 matches in the import. All are false positives: nine are field names that copy a registry credential, and three are base64 test values such as `user1:pass1`. `.whac/allowlist.cue` lists them with a reason for each.

## Checks

- Without root: the parser, config, API and registry tests pass; 46 harness tests skip.
- A dev agent with rootless Podman fingerprints the driver as healthy, and a busybox batch job runs and exits with code 0.

## Open items

- Log lines from Podman have a prefix with a time stamp and `stdout F`. Check this when we port the later upstream fixes (Phase 2, Podman step 2).
- Run the harness tests as root with rootful Podman.

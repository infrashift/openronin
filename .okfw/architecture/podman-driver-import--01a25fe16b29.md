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

## Local changes after the import

- [ADR-0020](/decisions/adr-0020-podman-privilege-gates--01a26017d481.md): `allow_privileged` and `allow_caps` in the plugin configuration, and volumes disabled by default.
- [ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md) (Phase 2e): `default_userns`, the `userns` rules for rootful Podman, ID-mapped binds and the refusal of group networks on rootless Podman. The code is in `drivers/podman/userns_policy.go`.

## Ported changes

| Upstream | Version | Change in OpenRonin |
|---|---|---|
| GH-527 | 0.6.6 | When the plugin configuration disables volumes, the driver resolves the symbolic links in each volume source. A source outside the allocation directory stops the task. The upstream helper says that it came from Nomad 2.0.4, so OpenRonin did not copy it ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). `checkVolumeInAllocDir` uses the new `escapingfs.ResolvesOutside`. |
| #332 | 0.6.0 | The driver can decode an inspect response of Podman 5.0. It does not read `Config.Entrypoint` and `Config.StopSignal`, which changed type. |
| #415 | 0.6.3 | Podman info without a host section makes the driver unhealthy. `StartTask` returns an error when it has no host information. Adapted to the single socket of v0.5.1. |
| #424 | 0.6.3 | The container delete request uses the `volumes` query parameter, so Podman removes the anonymous volumes. |
| #439 | 0.6.3 | A tmpfs entry can have mount options after a colon. |
| #508 | 0.6.5 | The log stream closes the response body also for a bad status code. |
| #481, #511 | 0.6.4, 0.6.5 | The `userns` option sends the ID mappings that Podman needs for the `auto` and `keep-id` modes. A bad option stops the task. OpenRonin also accepts the `private` and `container` modes, which v0.5.1 accepted and upstream does not. |
| #425 | 0.6.3 | Task option `oom_score_adj`. The value 0 keeps the default of Podman. Upstream always sends the value. A negative value needs `allow_privileged`. |
| #382 | 0.6.2 | Task option `security_opt`. The entries that weaken the isolation need `allow_privileged`. |
| #515 | 0.6.5 | Task option `ipc_mode`. The `host`, `container:` and `ns:` forms need `allow_privileged`. v0.5.1 has no `shm_size`, so the upstream check of `shm_size` does not apply. |
| #313 | 0.5.2 | runc 1.1.12 for CVE-2024-21626. OpenRonin has one `go.mod`, so the change applies to the executor too. |

## Upstream changes that OpenRonin did not port

| Upstream | Reason |
|---|---|
| #411 | It fixes a bug that #285 (plugin log defaults) caused. OpenRonin does not have #285. |
| #433 | It fixes the recovery of the multi-socket code (#371). In v0.5.1, recovery reads only public fields of the stored task configuration, so the bug is not present. |
| #510 | It changes the owner of the log FIFOs to the Podman user. A task can replace a FIFO with a symbolic link (CVE-2026-6959), so the change must not follow links. Port it after the Phase 2b fix for the FIFOs. |

## Secret scan

whac finds 12 matches in the import. All are false positives: nine are field names that copy a registry credential, and three are base64 test values such as `user1:pass1`. `.whac/allowlist.cue` lists them with a reason for each.

## Checks

- Without root: the parser, config, API and registry tests pass; 46 harness tests skip.
- A dev agent with rootless Podman fingerprints the driver as healthy, and a busybox batch job runs and exits with code 0.

## Open items

- Log lines from Podman have a prefix with a time stamp and `stdout F`. Check this when we port the later upstream fixes (Phase 2, Podman step 2).
- Run the harness tests as root with rootful Podman.
- Run a task with `userns = "auto"` and `userns = "keep-id"` on a host that can run them. On 2026-12-10 the Podman command line failed for both modes on the test host. The container storage is on a removable drive, and the subuid range has only 65536 IDs. Podman accepted the create request of the driver and failed at the same step as its command line.

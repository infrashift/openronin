---
x-okfw-id: "01a26102-2583-77ec-b0a7-a336f9b3e87c"
title: "ADR-0025: Release only tar.gz archives"
type: "ADR"
tags:
  - "adr"
  - "release"
  - "build"
x-okfw-created: "2026-12-10T11:31:00-06:00"
x-okfw-timestamp: "2026-12-10T11:31:00-06:00"
description: "Each release has tar.gz archives for amd64 and arm64 and a checksum file, and no Linux packages."
---

# ADR-0025: Release only tar.gz archives

**Status:** Accepted
**Date:** 2026-12-10

## Context

- Nomad 1.6.1 has the files of the HashiCorp release pipeline in `.release/`. That pipeline makes zip archives and Linux packages (`.deb` and `.rpm`). The Linux packages use the scripts `preinst`, `postinst` and `postrm`, and a systemd unit.
- OpenRonin does not use the HashiCorp release pipeline.

## Decision

- Each release has only `.tar.gz` archives. OpenRonin does not release `.deb`, `.rpm` or other packages for one type of Linux system. It does not release zip archives.
- There is one archive for each architecture: `ronin_<version>_linux_amd64.tar.gz` and `ronin_<version>_linux_arm64.tar.gz`. The version has the SemVer and the CalVer of [ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md).
- Each archive holds the `ronin` binary, the helper binaries (`ronin-logmon`, and later `ronin-executor`, see [ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md)), `LICENSE`, `README.md`, `CHANGELOG.md` and the SELinux module `openronin-connect.cil` ([ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md)). Install the helpers in the same directory as `ronin`.
- A `SHA256SUMS` file comes with the archives.
- A `release` target in the `Makefile` and in the `ZMakefile` makes the archives and the checksum file. See [ADR-0011](/decisions/adr-0011-build-system-and-quality-gates--01a25e197e89.md).
- Phase 3b deletes `.release/`, after the rename in Phase 3.

## Consequences

- An operator installs the binary and writes the service unit. The documentation gives an example systemd unit.
- The tar.gz archives work on all Linux systems.
- `ronin` and `ronin-executor` need cgo (libcontainer). So the `arm64` archive needs a C compiler for `arm64`. `CC_arm64` sets it; the default is `aarch64-linux-gnu-gcc`. The `release` task stops with an error when the compiler is not installed.
- OpenRonin also does not release a container image. Phase 3b deletes the `Dockerfile` and `scripts/docker-entrypoint.sh`.

## Result

Done in Phase 3b. `scripts/release.sh` makes the archives. Each archive has the files in a fixed order, with the time of the HEAD commit and the owner 0. `gzip -n` writes no name and no time. So two builds of the same commit give the same archives. The test on 2026-12-12 built the `amd64` archive two times with the same SHA-256. This machine has no `arm64` C compiler, so the `arm64` archive is not tested.

The release v0.1.0 (2026-12-19) built the `arm64` archive with `zig cc` (zig 0.17.1) through `scripts/zig-cc-arm64.sh`, because `aarch64-linux-gnu-gcc` was not installed. The target is glibc 2.17. Two builds gave the same SHA-256 for each archive. This machine cannot run `arm64` binaries, so the `arm64` binaries were not started. The default compiler is still `aarch64-linux-gnu-gcc`. See [Release procedure](/guides/release-procedure--01a28cf5a598.md). The file `docs/install.md` in the repository gives the example systemd unit; `systemd-analyze verify` accepts it.

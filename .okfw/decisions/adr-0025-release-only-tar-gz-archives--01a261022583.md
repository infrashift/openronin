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
- Each archive holds the `ronin` binary, the helper binaries (`ronin-logmon`, and later `ronin-executor`, see [ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md)), `LICENSE`, `README.md` and `CHANGELOG.md`. Install the helpers in the same directory as `ronin`.
- A `SHA256SUMS` file comes with the archives.
- A `release` target in the `Makefile` and in the `ZMakefile` makes the archives and the checksum file. See [ADR-0011](/decisions/adr-0011-build-system-and-quality-gates--01a25e197e89.md).
- Phase 3b deletes `.release/`, after the rename in Phase 3.

## Consequences

- An operator installs the binary and writes the service unit. The documentation gives an example systemd unit.
- The tar.gz archives work on all Linux systems.

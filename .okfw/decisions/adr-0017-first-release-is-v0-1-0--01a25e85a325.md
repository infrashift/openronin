---
x-okfw-id: "01a25e85-a325-7de7-a84e-c362a5a2c206"
title: "ADR-0017: First release is v0.1.0"
type: "ADR"
tags:
  - "adr"
  - "release"
  - "phase-3"
x-okfw-created: "2026-12-09T23:55:46-06:00"
x-okfw-timestamp: "2026-12-09T23:55:46-06:00"
description: "Each release has a SemVer and a CalVer (YYYYMM.N); the first is 0.1.0+YYYYMM.1."
---

# ADR-0017: First release is v0.1.0

**Status:** Accepted
**Date:** 2026-12-09

## Context

OpenRonin starts from Nomad 1.6.1. The binary reports its version in `version/version.go`, in the node attribute `nomad.version` and in the Serf tags of each server. OpenRonin is a new product with a new name ([ADR-0005](/decisions/adr-0005-rename-to-openronin--01a25e197e4c.md)). It does not stay compatible with Nomad 1.6.1 ([ADR-0002](/decisions/adr-0002-no-compatibility-with-nomad-1-6-1-data--01a25e197e2f.md)).

## Decision

- The first release of OpenRonin is **v0.1.0**.
- Version numbers obey SemVer 2.0.0 (semver.org). Before v1.0.0, a minor release can break the API.
- Each release also has a CalVer number in the form `YYYYMM.N`. `YYYYMM` is the year and the month of the release in UTC. `N` starts at 1 in each month and increases by 1 for each release in that month. `scripts/calver.sh next` (`zmake calver`) prints the next number.
- A release has two git tags on the same commit: the SemVer tag (for example `v0.1.0`) and the CalVer tag (for example `202612.1`). Go uses only the SemVer tag.
- The build puts the CalVer number in the version as SemVer build metadata, for example `0.1.0+202612.1`. The `CALVER` variable of the build files sets it. The default is the CalVer tag on `HEAD`. Build metadata does not change the order of versions.
- The version number starts at v0.1.0 for all components that OpenRonin releases: the `ronin` binary, the module `github.com/infrashift/openronin` and the module `github.com/infrashift/openronin/api`.
- Set the version in the rename phase (Phase 3), after Phase 2 removes the version gates.
- Between releases, the source has the version of the next release with the pre-release mark `dev`, for example `0.1.0-dev`. The release commit sets the empty mark. `Version` and `VersionPrerelease` in `version/version.go` are constants; the build sets only the commit, the build date and the CalVer metadata.
- `ronin version` shows `OpenRonin v<version>`.

## Consequences

The code compares the version of a server or a node with Nomad version numbers. If the version changes to 0.1.0 before these comparisons go, OpenRonin turns off features or does not place jobs. Remove or change each comparison before the version changes:

- `ServersMeetMinimumVersion` and the minimum versions in `nomad/leader.go` (0.8.0 to 1.6.0), `nomad/util.go`, `nomad/eval_endpoint.go` and `nomad/core_sched.go`. Phase 2 removes them.
- The constraint `${attr.nomad.version} >= 1.4.0` that `nomad/job_endpoint_hooks.go` added to groups with Nomad service checks. Phase 2 removed it with native service discovery.
- The version check in `scheduler/generic_sched.go` (1.3.0) and the semver check in `scheduler/feasible.go`.
- The version checks of Consul (`client/fingerprint/consul.go`, `command/agent/consul/version_checker.go`) compare Consul versions. They do not change.

Done in Phase 3 step 6d: the version is `0.1.0-dev`. Phase 2 removed each Nomad version comparison outside the tests. `version/version_test.go` checks the version and the text.

Test: after the version change, run the `quick` test group and the smoke test. A test that compares with a Nomad version must fail before the comparison goes.

## Changelog

- `CHANGELOG.md` obeys Keep a Changelog 1.1.0. Its first part tells the reader that OpenRonin is a hard fork of HashiCorp Nomad 1.6.1 under MPL-2.0. It also tells the reader that the version numbers start again at 0.1.0.
- A release heading is `## [SEMVER+CALVER] - YYYY-MM-DD`, for example `## [0.1.0+202612.1] - 2026-12-15`.
- Each change that a user can see adds a line under `## [Unreleased]` in the same commit.
- `scripts/check-changelog.sh` (`zmake changelog`) checks these rules. `zmake verify` runs it.
- `CHANGELOG-HashiCorp-Nomad-1.6.1.md` is the Nomad changelog as HashiCorp wrote it. It is an archive. Do not change it. The STE lint and the rename (Phase 3) do not touch it.

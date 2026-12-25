---
x-okfw-id: "01a28cf5-a598-7023-8536-7d700da0ecd9"
title: "Release procedure"
type: "Guide"
tags:
  - "release"
  - "guide"
x-okfw-created: "2026-12-19T00:20:38-06:00"
x-okfw-timestamp: "2026-12-19T00:20:38-06:00"
description: "The steps to make an OpenRonin release: version mark, changelog, gates, SemVer and CalVer tags, reproducible archives and the GitHub release."
---

# Release procedure

This guide gives the steps to make an OpenRonin release. The rules are in [ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md) (the version numbers) and [ADR-0025](/decisions/adr-0025-release-only-tar-gz-archives--01a261022583.md) (the archives). The first release, v0.1.0 (`0.1.0+202612.1`), used these steps on 2026-12-19.

## Before you start

- The `openronin` branch is clean, and the last CI run of the branch passed.
- `Version` in `version/version.go` is the SemVer number of the release.
- The `arm64` archive needs a C compiler for `arm64`, because `ronin` and `ronin-executor` use cgo. The default is `aarch64-linux-gnu-gcc` (the Ubuntu package `gcc-aarch64-linux-gnu`). `CC_arm64` sets a different compiler. If you do not have `aarch64-linux-gnu-gcc`, use `zig cc`: set `CC_arm64="$PWD/scripts/zig-cc-arm64.sh"`. Go needs an absolute path in `CC`. The v0.1.0 release used `zig cc` (zig 0.17.1), with glibc 2.17 as the target.
- Use the date in UTC for all the steps. `zmake calver` prints the CalVer number for this month.
- If OpenMiso has a new release, set `MISO_COMMIT` in `tools.lock` to the commit of that release, and run `zmake tools-install`.

## Steps

1. In `version/version.go`, set `VersionPrerelease` to the empty value.
2. In `CHANGELOG.md`, change the items under `## [Unreleased]` into a release section `## [SEMVER+CALVER] - YYYY-MM-DD`. Put a new empty `## [Unreleased]` section above it. Add the link definition of the release. Change the `[Unreleased]` link so that it compares the new SemVer tag with `HEAD`. The docs lint reads a block of link definitions as one sentence, with two words for each link. So put an empty line in the block before it has 13 links.
3. Update this wiki: the [roadmap](/roadmap--01a25e197ded.md) and the daily note.
4. Run `zmake verify`. Repeat the change and the gates until all the gates pass.
5. Commit the change with the message `Release vSEMVER (CALVER)`.
6. Put two annotated tags on the release commit: `git tag -a vSEMVER` and `git tag -a CALVER`. To sign the tags, use `-s`. The tags of v0.1.0 have no signature.
7. Run `zmake release` (or `zmake release CC_arm64="$PWD/scripts/zig-cc-arm64.sh"`). The build reads the CalVer tag on `HEAD`. Do the step two times and compare the `pkg/release/SHA256SUMS` files. The two files must be the same.
8. Extract the `linux/amd64` archive and run `ronin version`. It must show `OpenRonin vSEMVER+CALVER` and the commit of the release, with no `-dirty` suffix.
9. Push the branch and the two tags to the `origin` remote: `git push origin openronin vSEMVER CALVER`. The `origin` remote is `infrashift/openronin`. The `upstream` remote (HashiCorp) has no push URL.
10. Wait until the CI run of the release commit passes.
11. Make the GitHub release from the SemVer tag. Attach the two archives and `SHA256SUMS` from `pkg/release`. The release notes are the section of the release in `CHANGELOG.md`.
12. In a new commit, set the next version in `version/version.go`, for example `0.2.0` with the mark `dev` (ADR-0017).

## After the release

- A fix after a release goes under `## [Unreleased]`. Do not change the section of a release that has a tag.

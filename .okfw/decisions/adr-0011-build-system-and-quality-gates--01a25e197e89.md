---
x-okfw-id: "01a25e19-7e89-705c-80c3-ee27b5af17b7"
title: "ADR-0011: Build system and quality gates"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "zmake is the default with Make parity, and semscope, lexiscope, golangci-lint, whac and govulncheck gate each change."
---

# ADR-0011: Build system and quality gates

**Status:** Accepted
**Date:** 2026-12-09

## Context

OpenRonin uses the infrashift toolchain: zmake, semscope, lexiscope, whac, okfw and golangci-lint. The pattern comes from `infrashift/gojira`.

## Decision

- zmake is the default build tool. Use `zmake <task>`. `make <task>` also works.
- The `Makefile` and the `ZMakefile` have the same targets and the same `## ` help lines. The `parity` task proves this.
- When you change one build file, change the other file in the same commit.
- `tools.lock` pins each tool. `zmake tools-install` installs the tools in `.tools/`.
- The quality gates are `lint-code` (semscope, NASA Power of 10), `lint-docs` (lexiscope, ASD-STE100), `lint-go` (strict golangci-lint), `secrets` (whac), `vuln` (govulncheck) and `wiki` (okfw).
- The gates apply to the files that changed after commit `515895c`, and to the packages in `.lint-clean`. This is the ratchet.

- The `test` and `test-quick` tasks build `bin/ronin` first. `scripts/test.sh` puts `bin/` and the pinned Consul and Vault test servers first on `PATH`.
- `verify` runs `missing`, which fails when a package with tests is in no group of `ci/test-core.json`. Before Phase 2, `verify` did not run it, and the `jobspec2` tests ran in no gate.
- The `api` module has its own `go.mod`, so no package group can hold it. The `test-api` task (`scripts/test-api.sh`) runs its tests, and `verify` runs `test-api`. Before Phase 2, no gate ran the `api` tests.
- The `tools` module also has its own `go.mod`. The `test-tools` task runs its tests, and `verify` runs `test-tools`. Before, no gate ran the `tools` tests, so a ratchet test that failed stayed in the tree.
- gotestsum runs the tests. It runs a failed test again, up to 2 times, as Nomad 1.6.1 CI did. The file `bin/reports/test-reruns-<group>.txt` lists each test that passed only on a rerun. Add each one to the [bug register](/bugs/bug-register--01a25e197e00.md).
- The `secrets` gate uses the ratchet on the work tree. It scans all of the git history after commit `515895c`.

## Consequences

- New code and changed code must pass all gates.
- Old code becomes clean one package at a time.
- `testutil.NewTestServer` runs the `nomad` binary that it finds on `PATH`. If you run `go test` without the tasks, put `bin/` first on `PATH`. If you do not, the tests can run a different Nomad build. In Phase 0, a Nomad v1.11.3 binary in `~/.local/bin` caused a false test failure.
- The gates run as a user that is not root. Tests that make cgroups need root, so they skip. Run them with `sudo -E` to get full cover.
- The `test` task runs only the `quick` group. Some tests in the `client` and `drivers` groups need root. Run these groups with `sudo -E` before you merge a change to the client or to a driver.
- `ci.SkipTestWithoutRootAccess` skips a test when the user is not root. It does not look at `CI`, because the gates set `CI=true` without root.
- The task runner test harness makes its cgroup only as root. So the `client/allocrunner/taskrunner` tests run without root, and they all pass or skip (Phase 2c). Before this change, 43 of them failed without root.
- The shared executor tests use the libcontainer executor only as root. Without root they use only the universal executor, so the `drivers/shared/executor` tests pass without root (Phase 2c). Before this change, 7 of them failed at `chown`.
- `scripts/test.sh` sets `CI=true`, as Nomad 1.6.1 CI did. When `CI` is true, `ci.Parallel` does not run tests in parallel. Many tests stop their server with `defer` before their parallel subtests start, so these tests fail in parallel mode. If you run `go test` without the tasks, set `CI=true`.

## Phase 0 test findings

- The TLS test certificates were not valid after May 2024. New certificates are valid until 2126 (`helper/tlsutil/testdata/README.md`).
- Go 1.21 and later send the TLS 1.3 alert `certificate_required`. One test expected only `bad_certificate`.
- The landlock test knew only ABI versions v1 to v3.
- `TestHTTP_FreshClientAllocMetrics` failed when other tests ran at the same time. Its comment says that it must not run in parallel, but it called `ci.Parallel`. The test now runs alone.
- The Consul tests failed with the Consul v2.1.0 binary on the developer host. They pass with Consul 1.14.4, the version that Nomad 1.6.1 CI used. `tools.lock` now pins Consul 1.14.4 and Vault 1.12.2 for tests only. See [Consul and Vault versions](/architecture/consul-and-vault-versions--01a25e3bc506.md).

---
x-okfw-id: "01a27172-9b32-7ab4-a997-e0a33ad64044"
title: "ADR-0037: Local smoke suite with Ory Hydra"
type: "ADR"
tags:
  - "adr"
  - "testing"
  - "phase-5"
x-okfw-created: "2026-12-13T16:07:45-06:00"
x-okfw-timestamp: "2026-12-13T16:07:45-06:00"
description: "zmake smoke tests a dev agent, the CLI, and OIDC and JWT logins with a standalone Ory Hydra."
---

**Status:** Accepted
**Date:** 2026-12-13

## Context

Phase 1 removed the `e2e` tests of Nomad. They need a cloud test cluster, Consul and Vault. The [roadmap](/roadmap--01a25e197ded.md) puts a local smoke suite in their place. The suite must also test the OIDC and JWT login methods with a real external identity provider.

The user offered the Ory stack of the separate project `agentic-iam-controlplane`. Its dev stack cannot serve a test without a browser. Its Hydra has no login or consent URLs, and it issues opaque access tokens. Also, a token hook that fails closed needs the control plane of that project. The user approved a standalone Hydra container (2026-12-13).

## Decision

- The package `smoke/` holds the suite. `zmake smoke` (and `make smoke`) builds `bin/ronin` and runs it. The tests skip unless `RONIN_SMOKE=1`, so `go vet` and the linters check them in each build.
- Each test starts `ronin agent -dev` with ACLs, `raw_exec` and free ports, and bootstraps the ACLs.
- `TestSmoke_CLI` applies CUE files with the CLI: an ACL policy, a namespace, a node pool and a job. The job has a `-t` tag and `${...}` values. The test reads the task log. A token with only a read policy cannot run a job.
- `TestSmoke_OIDC` and `TestSmoke_JWT` start Ory Hydra with podman: an in-memory database, `serve all --dev` and JWT access tokens. The test accepts the login and the consent with the admin API of Hydra, so no browser is necessary.
- The OIDC test gives the ID token a `groups` claim. A binding rule with the bind name `oidc-${value.user}` gives a policy to members of `admins` ([ADR-0036](/decisions/adr-0036-no-hcl2-or-hil-at-run-time--01a2710573d0.md)). A user without the group gets no token.
- The JWT test logs in with a client credentials access token, which the agent checks with the JWKS of Hydra. A token of a different client and a changed token fail.
- The default image is `docker.io/oryd/hydra:v26.2.0`, pinned by digest. `HYDRA_IMAGE` replaces it, for example with an image of `trusted-service-containers`.

## Consequences

- `zmake verify` does not run the smoke suite, because the suite needs podman. Run `zmake smoke` before a phase ends.
- `tools/missing` skips `smoke/`, as it skipped `e2e/`.
- The suite does not change `agentic-iam-controlplane`.

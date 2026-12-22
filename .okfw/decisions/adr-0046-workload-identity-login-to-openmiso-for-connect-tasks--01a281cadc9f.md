---
x-okfw-id: "01a281ca-dc9f-7e68-9c55-002b97f9f8d8"
title: "ADR-0046: Workload identity login to OpenMiso for Connect tasks"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "openmiso"
  - "phase-10"
x-okfw-created: "2026-12-16T20:18:05-06:00"
x-okfw-timestamp: "2026-12-16T20:18:05-06:00"
description: "Connect tasks log in to OpenMiso with a workload identity JWT; servers make no tokens."
---

# ADR-0046: Workload identity login to OpenMiso for Connect tasks

**Status:** Accepted
**Date:** 2026-12-16

## Context

- [ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md) has the workload identity login to OpenMiso as its last plan item.
- A Connect sidecar or a Connect native task needs an OpenMiso token with a service identity. Now the servers make this token (`Node.DeriveSIToken`). So each server holds an OpenMiso token with `acl = "write"`. An attacker that controls a server gets full control of OpenMiso.
- [ADR-0039](/decisions/adr-0039-remove-the-vault-token-flow--01a274fb69da.md) removed the same type of flow for Vault.
- The `jwt` auth method of OpenMiso checks a JWT with the keys of a `JWKSURL`. A binding rule then gives the token a service identity. The bind name can contain a claim.
- The claims of a named identity do not name the Connect service or the OpenMiso namespace.
- OpenMiso has no renewal for a login token. `MaxTokenTTL` of the auth method sets its lifetime. OpenMiso checks the token of an open Envoy stream again at intervals, and stops the stream when the token is gone.
- The check of the token of the job submitter (`MisoToken`) also controls the service registration and the templates. These two use the token of the client agent.
- The sources are the public API documents of the `jwt` auth method and the code of OpenMiso. This work is clean-room ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

- The job admission adds the identity `miso_default` to each Connect task. It does this after the Connect hook, because that hook adds the sidecar tasks. A task that declares `miso_default` keeps its declaration.
- The server setting `Miso.DefaultIdentity` has `Audience` and `TTL`. The defaults are the audience `openmiso` and 1 hour.
- The token of a named identity of a Connect task has two new claims: `miso_service` and `miso_namespace`. The servers take them from the job in the state store, so a task cannot change them.
- The client logs in with `POST /v1/acl/login` when it has an OpenMiso token, as now. The client setting `Miso.JWTAuthMethod` has the default `jwt-ronin`.
- The client writes the token to `secrets/si_token`, as now. The Envoy bootstrap hook and the Connect native hook run only before the first start of a task. So with each new token, the client makes them run again at the next start. A usual restart does not need OpenMiso, as now.
- The client logs in at the OpenMiso namespace `default`. A namespace rule of the auth method (`${value.miso_namespace}`) puts the token in the namespace of the group.
- When the task stops, the client logs out, and OpenMiso deletes the token.
- When the token has an expiry time, the client logs in again. It does this one third of the lifetime before that time, but not more than 24 hours before. Then it restarts the task and deletes the old token. During a failure of OpenMiso, the task keeps the old token. Envoy reads its token only at the start. Superseded (2026-12-21): [ADR-0051](/decisions/adr-0051-refresh-of-the-openmiso-tokens--01a29b5ff8d8.md) refreshes the token, and the task does not restart. The new login stays for a refused refresh.
- The documents and the example use a `MaxTokenTTL` of 30 days (`720h`). The operator accepted the restart of the task and the tokens of lost nodes (2026-12-16). Superseded (2026-12-21): [ADR-0051](/decisions/adr-0051-refresh-of-the-openmiso-tokens--01a29b5ff8d8.md) uses 1 hour.
- Remove `Node.DeriveSIToken`, the table `si_token_accessors`, the code that makes and revokes service identity tokens, and the metrics of this code. The Raft message types and the snapshot type stay reserved.
- Keep `MisoToken`, `-miso-token` and `AllowUnauthenticated` until the service registration and the templates also use an identity. That is a later step. Superseded (2026-12-21): [ADR-0050](/decisions/adr-0050-workload-identity-login-to-openmiso-for-tasks-and-services--01a29ad28d8e.md) removes them.

## Consequences

- The servers do not need `acl = "write"` in OpenMiso.
- The operator must make the auth method and a binding rule. OpenMiso must reach the key set of an agent.
- The binding rule decides which jobs can use which service. A selector can compare `nomad_namespace` and `nomad_job_id`.
- When a node stops for good, nothing logs out. `MaxTokenTTL` then limits the life of its tokens, 30 days in the example. Without `MaxTokenTTL`, the operator must delete them. Before, the servers revoked them.
- OpenMiso must have the fix for `JWTSupportedAlgs` before a method can name `EdDSA`. Without the list, the login works.
- OpenMiso must have the fix for the login with a namespace rule. Without it, each login for another namespace fails. The test with a real server found this (2026-12-16).
- A Connect job from before this change has no identity, and its tasks do not start. The user must register it again.

## Plan

1. The claims, the identity `miso_default` and the two settings. Done.
2. The login, the logout and the new login in the client. Done, with the test of a Connect native task and a real server (`TestMiso_JWTLogin`).
3. Remove the server token flow. Done.
4. A test with a real `miso` server with ACLs on, and a Connect root check with ACLs on. Done: `TestConnectACLE2E` in `sudo scripts/podman-e2e-run.sh`.
5. The documents and an example in `dev/miso`. Done.

## Results

- The server code of the token flow is gone, about 1,900 lines with its tests. The table `si_token_accessors`, its FSM code and its snapshot code are also gone.
- The Raft types 33 and 34 and the snapshot type 15 stay reserved. The other numbers do not change.
- `consulACLsAPI` only checks the token of the user. It has no background work.
- The servers do not delete the tokens that an older build made. Their descriptions start with `_nomad_si`.
- A dry run of the Connect check with real Envoy proxies found a fault in OpenMiso. The top-level node rules did not apply to a service in another namespace. So a health query in that namespace was empty for an agent token, also for a management token, and the sidecars got no endpoints. OpenMiso commit `0d6670a` fixes it, and `tools.lock` pins it.
- `TestMiso_JWTLogin` uses the files in `dev/miso`: the auth method and the policy of the agent token. With the old OpenMiso, it fails.
- `TestConnectACLE2E` runs the two sidecars in the OpenMiso namespace `team-a` with the default policy `deny`. The `MaxTokenTTL` is 1 minute, so the sidecars get new tokens and restart in the test. A deny intention then stops the traffic, and a stop of the job deletes the tokens.
- The first root run of `TestConnectACLE2E` (2026-12-16) failed after the new tokens. The test read the restart count of the sidecars once. The client logs out the old token when the restart starts, and the server gets the count a short time later. Podman stopped the two sidecars at the time of the new login, so the restart occurred. The test now waits for the count. The other root checks passed in this run.
- The second root run (2026-12-17, commit e4767db) passed: the driver checks, the bridge check, `TestConnectE2E` and `TestConnectACLE2E` (61 seconds). The run was on Pop!_OS 24.04 with Podman 4.9.3, without SELinux.

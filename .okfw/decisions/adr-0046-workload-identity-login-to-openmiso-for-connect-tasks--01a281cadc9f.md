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
- The client writes the token to `secrets/si_token`, as now. The Envoy bootstrap hook and the Connect native hook do not change.
- When the task stops, the client logs out, and OpenMiso deletes the token.
- When the token has an expiry time, the client logs in again before that time, and restarts the task. Envoy reads its token only at the start.
- The documents and the example use a `MaxTokenTTL` of 30 days (`720h`). The operator accepted the restart of the task and the tokens of lost nodes (2026-12-16).
- Remove `Node.DeriveSIToken`, the table `si_token_accessors`, the code that makes and revokes service identity tokens, and the metrics of this code. The Raft message types and the snapshot type stay reserved.
- Keep `MisoToken`, `-miso-token` and `AllowUnauthenticated` until the service registration and the templates also use an identity. That is a later step.

## Consequences

- The servers do not need `acl = "write"` in OpenMiso.
- The operator must make the auth method and a binding rule. OpenMiso must reach the key set of an agent.
- The binding rule decides which jobs can use which service. A selector can compare `nomad_namespace` and `nomad_job_id`.
- When a node stops for good, nothing logs out. `MaxTokenTTL` then limits the life of its tokens, 30 days in the example. Without `MaxTokenTTL`, the operator must delete them. Before, the servers revoked them.
- OpenMiso must have the fix for `JWTSupportedAlgs` before a method can name `EdDSA`. Without the list, the login works.

## Plan

1. The claims, the identity `miso_default` and the two settings.
2. The login, the logout and the new login in the client.
3. Remove the server token flow.
4. A test with a real `miso` server with ACLs on, and a Connect root check with ACLs on.
5. The documents and an example in `dev/miso`.

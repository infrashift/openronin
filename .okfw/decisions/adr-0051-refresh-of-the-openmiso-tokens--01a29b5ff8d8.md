---
x-okfw-id: "01a29b5f-f8d8-73d8-bfdf-87728adbb60c"
title: "ADR-0051: Refresh of the OpenMiso tokens"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "openmiso"
  - "phase-15"
x-okfw-created: "2026-12-21T19:31:27-06:00"
x-okfw-timestamp: "2026-12-21T19:31:27-06:00"
description: "The client refreshes each OpenMiso token before it expires, so a Connect task keeps its token."
---

# ADR-0051: Refresh of the OpenMiso tokens

**Status:** Accepted
**Date:** 2026-12-21

## Context

- [ADR-0046](/decisions/adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md) and [ADR-0050](/decisions/adr-0050-workload-identity-login-to-openmiso-for-tasks-and-services--01a29ad28d8e.md) give tasks and services OpenMiso tokens from a login with a workload identity.
- OpenMiso had no renewal for a login token. So before a token expired, the client logged in again and got a new secret. A Connect sidecar then restarted, because Envoy reads its token only at the start. A service registered again with the new token.
- To make the restarts rare, the example used a `MaxTokenTTL` of 30 days. The tokens of a lost node stayed valid for up to 30 days.
- OpenMiso ADR-0036 (OpenMiso commit `27508d4220`) adds `POST /v1/acl/refresh`. A new bearer token of the same identity gives a login token a later expiry, and the token keeps its secret.
- This work is clean-room ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). The sources are the code of OpenRonin and OpenMiso.

## Decision

The operator decided (2026-12-21): the client refreshes each OpenMiso token before it expires.

- The client refreshes a token at the time of the old new login. This is one third of the TTL before the expiry, but not more than 24 hours before. It signs a new JWT of the same identity (`miso_default` or `miso_service`) for each refresh.
- A refresh keeps the secret. So the client does not write the token file again, and does not reset the Connect hooks. It does not restart the task, does not register the service again and logs out nothing.
- After a recoverable error, the client tries the refresh again while the token is valid. When OpenMiso refuses the refresh (a 4xx status), or when the token expires, the client logs in again as before. So an older OpenMiso, or a change of a binding rule, still works.
- The task hook keeps the times of the token in its state only at a start. After a restart of the client, the times can be older than the last refresh. So before a start, the hook tries one refresh of a token that seems expired, and logs in only when the refresh fails.
- The service token manager writes the new times to its state file.
- The example and the documents use a `MaxTokenTTL` of 1 hour.

## Consequences

- A Connect sidecar keeps its token for the life of the task. It restarts for a new token only when OpenMiso refuses the refresh.
- When a node stops for good, nothing refreshes its tokens, and they expire after 1 hour in the example.
- Each refresh is a Raft write in OpenMiso, as a login is. With a `MaxTokenTTL` of 1 hour, each token gets a refresh about every 40 minutes.
- The tests need OpenMiso commit `27508d4220` or later. `tools.lock` pins it.

## Plan

1. OpenMiso: `POST /v1/acl/refresh` and `ACL().Refresh` (OpenMiso ADR-0036). Done.
2. `LoginAPI.Refresh`, the refresh in the task hook and in the service token manager, and the unit tests. Done.
3. `TestMiso_JWTRefresh` with a real server, the documents and the example. Done.
4. The root check `TestConnectACLE2E` with the refresh (`sudo scripts/podman-e2e-run.sh`). Done.

## Results

- `TestMiso_JWTRefresh` runs a Connect native task with a `MaxTokenTTL` of 1 minute, the minimum of OpenMiso. The token of the task and the token of its service get a later expiry with the same accessor. The token file does not change, and the task does not restart.
- `TestConnectACLE2E` now expects a refresh of the two sidecar tokens and the two service tokens, and no restart of a sidecar. It checks the traffic after the first expiry.
- The root checks pass on 2026-12-21 (Pop!_OS 24.04, Linux 6.17.9, Podman 4.9.3, crun 1.14.1, no SELinux, OpenMiso `27508d4220`). `TestConnectACLE2E` takes 99 seconds. OpenMiso refreshes the four tokens with the same accessors, and no sidecar restarts. The traffic continues after the first expiry.

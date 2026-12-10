---
x-okfw-id: "01a25ead-2de1-7708-b2c6-dab24bb4363b"
title: "ADR-0016: Remove the Enterprise stubs"
type: "ADR"
tags:
  - "adr"
  - "phase-1"
x-okfw-created: "2026-12-10T00:38:57-06:00"
x-okfw-timestamp: "2026-12-10T00:38:57-06:00"
description: "Remove the Nomad Enterprise commands, routes, settings and multiregion code; keep the quota, audit and autopilot hooks."
---

# ADR-0016: Remove the Enterprise stubs

**Status:** Accepted
**Date:** 2026-12-10

## Context

Nomad 1.6.1 had code for Nomad Enterprise features that the open-source build did not have. This code did nothing useful:

- CLI commands for quotas, Sentinel policies, licenses and recommendations. Each one sent a request that the server refused.
- HTTP routes that returned the status 501 "Nomad Enterprise only endpoint".
- API client methods for these routes.
- Agent settings that only Nomad Enterprise used: the `sentinel` block and `license_path`.
- The multiregion job block. The open-source `Multiregion.Validate` refused each multiregion job as "unlicensed". So the multiregion code in the server, the scheduler and the deployment watcher could not run.

The roadmap adds some of these features again. OpenRonin must write them from the public documents only ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

- Remove the CLI commands, the API client methods and the 501 routes for quotas, Sentinel, licenses and recommendations.
- Remove the `sentinel` agent block, `license_path`, `NOMAD_LICENSE` and `NOMAD_LICENSE_PATH`.
- Remove the `-quota` flag of `namespace apply` and the quota part of `namespace status`.
- Remove the `recommendations` search context and its state hooks.
- Remove the `!ent` build constraint. Each file that had it is now a normal file.
- Remove the multiregion job block, the multiregion deployment states and the `deployment unblock` command.
- Remove the empty Enterprise hooks that the roadmap does not use. These are the client and agent feature hooks and the Enterprise RPC endpoints. They also include the Raft log, snapshot, leader and search hooks. Remove the `Features` field of the node update reply.
- Give each file of a kept hook a name that tells its use, for example `fsm_quota.go` and `http_audit.go`. No file name ends in `_oss` now.
- Keep the server hooks for quotas, audit and autopilot. The roadmap uses them:
  - `Namespace.Quota`, the quota checks in the state store and the `quotas` search context: per-namespace quotas.
  - The `audit` agent block and the audit HTTP hooks: audit logging.
  - `setupAutopilot` and the autopilot promoter: server operations.
  - `enforceSubmitJob` and the `-policy-override` option: admission policies at job submit.

## Consequences

- An HTTP request to a removed route gets 404, not 501.
- The `operator debug` bundle does not have `license.json`.
- `job stop` does not have the `-global` option. `deployment unblock` is not a command.
- A deployment has the states `running`, `paused`, `failed`, `successful` and `cancelled` only.
- An agent configuration that has a `sentinel` block or `license_path` does not load.
- The roadmap items for quotas, audit and server operations start from the kept hooks. See the [roadmap](/roadmap--01a25e197ded.md).

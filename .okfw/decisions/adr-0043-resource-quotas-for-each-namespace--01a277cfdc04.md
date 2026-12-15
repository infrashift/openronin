---
x-okfw-id: "01a277cf-dc04-738c-ae4f-d66f4ef186c4"
title: "ADR-0043: Resource quotas for each namespace"
type: "ADR"
tags:
  - "adr"
  - "quota"
  - "scheduler"
  - "phase-9"
x-okfw-created: "2026-12-14T21:47:20-06:00"
x-okfw-timestamp: "2026-12-14T21:47:20-06:00"
description: "A quota spec limits the CPU, the cores and the memory of the allocations of its namespaces."
---

# ADR-0043: Resource quotas for each namespace

**Status:** Accepted
**Date:** 2026-12-14

## Context

Item 4 of the [roadmap](/roadmap--01a25e197ded.md) asks for a resource quota for each namespace. Nomad Enterprise has quotas. Nomad 1.6.1 keeps only the hooks ([ADR-0016](/decisions/adr-0016-remove-the-enterprise-stubs--01a25ead2de1.md)):

- the `Quota` field of a namespace and the `quota` index of the namespace table;
- the quota iterator of the scheduler stack, which does nothing;
- the quota check of the plan applier, which does nothing;
- the quota part of the blocked evaluations and the `QuotaExhausted` metric of an allocation;
- the `quota` capability of an ACL policy.

This design comes from the public documents of Nomad Enterprise only. No code comes from Nomad Enterprise or from Nomad 1.6.2 or later ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

- A quota spec has a name, a description and one limit. The limit has four dimensions:
  - `CPU`: the sum of the `CPU` (MHz) of the tasks that do not reserve cores;
  - `Cores`: the sum of the reserved cores;
  - `MemoryMB`: the sum of the `MemoryMB` of the tasks;
  - `MemoryMaxMB`: the sum of the `MemoryMaxMB` of the tasks, or `MemoryMB` if a task does not set it.
- A value of 0 gives no limit. A value of -1 permits no use. A value below -1 is an error.
- A namespace names one quota in its `Quota` field. More than one namespace can name the same quota. The usage of a quota is the sum over all of its namespaces.
- The usage counts each allocation that is not terminal. An allocation that the server stops does not count.
- The spec has no region. The servers write quota specs in the authoritative region and copy them to the other regions, as for namespaces. Each region applies the limit to its own allocations.
- The scheduler applies the limit. It does not place an allocation that makes the usage go above the limit. The allocation metric names the dimensions. The scheduler creates a blocked evaluation that names the quota.
- The plan applier does the check again on the state that it applies to. If the plan makes the usage go above the limit, it refuses the plan, and the scheduler refreshes its state.
- A plan that does not increase the usage of a dimension passes, also when the usage is above the limit. So the operator can decrease a limit, and the jobs continue.
- A blocked evaluation of a quota becomes ready in three cases. An allocation of the quota stops, the quota spec changes, or a namespace changes its quota.
- The state store refuses a namespace that names a quota that does not exist. It refuses to delete a quota that a namespace names.
- Devices, disk, network and the `variables_limit` of Nomad Enterprise are not in the limit. Variables are gone ([ADR-0006](/decisions/adr-0006-remove-nomad-variables--01a25e197e56.md)).

## Interfaces

- Raft message types 67 and 68 write and delete quota specs. Snapshot type 31 holds the quota specs.
- The RPC endpoint is `Quota`. A write needs a management token or the `write` level of the `quota` ACL capability. A read needs the `read` level.
- The HTTP routes follow the public API of Nomad Enterprise:
  - `GET /v1/quotas` lists the specs;
  - `PUT /v1/quota` writes a spec;
  - `GET /v1/quota/<name>` reads a spec, and `DELETE /v1/quota/<name>` deletes it;
  - `GET /v1/quota-usages` lists the usages, and `GET /v1/quota/usage/<name>` reads one usage.
- The `api` module has `Client.Quotas()`.
- The CLI has `ronin quota apply`, `delete`, `list`, `status`, `inspect` and `init`. A quota file is CUE or JSON with a top-level `Quota` field, as for namespaces ([ADR-0035](/decisions/adr-0035-namespace-and-node-pool-specs-are-cue--01a270df761b.md)).

## Example

```cue
Quota: {
	Name:        "apps"
	Description: "The limit of the application namespaces"
	Limit: {
		CPU:      8000
		MemoryMB: 16384
	}
}
```

## Consequences

- A job that goes above its quota waits with a blocked evaluation. `ronin job status` shows the dimensions.
- The scheduler and the plan applier read all the allocations of the namespaces of the quota. The cost is linear in the number of these allocations.
- A namespace spec with a `Quota` field must come after the quota spec.

## Results

- Commit `082bad2` does the quotas. Nomad 1.6.1 had the hooks, and Phase 9 gives each one its function.
- The state store computes the usage from the allocations of the namespaces of the quota. It keeps no usage table.
- `TestQuotaIterator_ServiceJob` places three tasks of 500 MHz under a limit of 1500 MHz and gets a blocked evaluation that names the quota. `TestQuota_BlockedJobRunsAfterLimitChange` shows that a new limit makes the blocked evaluation ready.
- Without the quota iterator, these two tests fail.

## Phase 9 close-out

- Phase 9 closes with commit `da511cb` and merges into `openronin`.
- Each lint gate, `zmake verify` and the `nomad` and `command` test groups passed.

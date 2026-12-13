---
x-okfw-id: "01a270df-761b-76f6-b742-2f872b32fa3a"
title: "ADR-0035: Namespace and node pool specs are CUE"
type: "ADR"
tags:
  - "adr"
  - "cli"
  - "phase-5"
x-okfw-created: "2026-12-13T13:27:02-06:00"
x-okfw-timestamp: "2026-12-13T13:27:02-06:00"
description: "Namespace and node pool spec files are CUE or JSON with a top-level Namespace or NodePool field."
---

**Status:** Accepted
**Date:** 2026-12-13

## Context

`ronin namespace apply` reads a namespace spec as HCL1 or, with `-json`, as JSON. `ronin node pool apply` reads a node pool spec as HCL2 (`hclsimple`) or, with `-json`, as JSON. `ronin node pool init` writes an HCL or a JSON example.

Phase 5 of the [roadmap](/roadmap--01a25e197ded.md) removes HCL. Job files are CUE ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)), and ACL policies are JSON or CUE ([ADR-0034](/decisions/adr-0034-acl-policy-rules-are-json--01a270ad18fa.md)).

## Decision

- A namespace spec and a node pool spec are CUE or JSON files, as job files are. `internal/cueconfig` reads them.
- A namespace spec has a top-level `Namespace` field. A node pool spec has a top-level `NodePool` field. The field names are the names of the API JSON, with the same case, for example `Description` and `Capabilities`.
- An unknown field, or a name with a different case, is an error.
- The `-json` flag of the two `apply` commands is gone. CUE reads JSON, so one format covers both.
- `ronin node pool init` writes `pool.cue`. The `-out` flag is gone.
- `ronin namespace apply <name>` without a file stays. It creates or changes the namespace with that name.

## Example

```cue
NodePool: {
	Name:        "example"
	Description: "Example node pool"
	Meta: {environment: "prod", owner: "sre"}
}
```

```cue
Namespace: {
	Name:        "apps"
	Description: "Applications"
	Capabilities: DisabledTaskDrivers: ["raw_exec"]
}
```

## Consequences

- An HCL namespace or node pool spec of Nomad must change to CUE or JSON.
- The JSON of `-json` had no top-level field. Such a file must now put the object in `Namespace` or `NodePool`.
- `command` no longer imports `github.com/hashicorp/hcl` for namespaces or `hcl/v2/hclsimple` for node pools.
- The old JSON example set `SchedulerConfiguration`, which the server refuses: it is an Enterprise feature of Nomad. The CUE example does not set it. For the same reason, the server refuses `NodePoolConfiguration` in a namespace.

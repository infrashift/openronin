---
x-okfw-id: "01a270ad-18fa-71f0-b1a7-1aba42a43dfb"
title: "ADR-0034: ACL policy rules are JSON"
type: "ADR"
tags:
  - "adr"
  - "acl"
  - "phase-5"
x-okfw-created: "2026-12-13T12:32:02-06:00"
x-okfw-timestamp: "2026-12-13T12:32:02-06:00"
description: "ACL policy rules are strict JSON on the server; the CLI reads CUE or JSON policy files."
---

**Status:** Accepted
**Date:** 2026-12-13

## Context

Nomad 1.6.1 stores the rules of an ACL policy as HCL text. The server parses the text with HCL1 (`github.com/hashicorp/hcl`) in `acl.Parse`. HCL1 ignores an unknown key, so the fork added checks for the `plugin` and `variables` blocks. HCL1 also gives a wrong name to a block without a label, so `acl.Parse` parses the text a second time to find such blocks.

Phase 5 of the [roadmap](/roadmap--01a25e197ded.md) removes HCL. Job files are CUE ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)). OpenRonin has no release yet, so no cluster stores HCL rules.

## Decision

- The rules of a policy are JSON. The server accepts only JSON.
- The JSON has the shape of the HCL1 JSON form of Nomad 1.6.1. The top-level keys are `namespace`, `node_pool`, `host_volume`, `agent`, `node`, `operator` and `quota`. `namespace`, `node_pool` and `host_volume` are objects keyed by name. Each rule has `policy` and, for the keyed rules, `capabilities`.
- `acl.Parse` reads each level as an object of raw values. It refuses an unknown key and a key with a different case. It refuses a key that occurs two times and a second JSON value. Where it must have an object, it refuses a different value. It does not use reflection or recursion.
- The server refuses the list form of HCL1 JSON (`"namespace": [{"default": {...}}]`). One form is enough.
- `encoding/json` keeps the last value of a key that occurs two times. A reader of `{"default": {"policy": "deny"}, "default": {"policy": "write"}}` can see `deny`, but `write` applies. For this reason, the parser refuses the second key.
- `acl.Parse` sorts the namespace, node pool and host volume rules by name. JSON objects have no order.
- `ronin acl policy apply` reads a CUE or JSON file with `internal/cueconfig`. It sends the JSON of the unified value as the rules. The server checks the rules.
- `nomad/mock/acl.go` writes JSON rules for the tests. `mock.JoinPolicies` merges the rules of two or more helpers, as `+` did for HCL text.

## Example

```json
{
  "namespace": {
    "default": {"policy": "read", "capabilities": ["submit-job"]}
  },
  "node_pool": {"prod": {"policy": "read"}},
  "agent": {"policy": "read"}
}
```

The same policy in CUE:

```cue
namespace: default: {policy: "read", capabilities: ["submit-job"]}
node_pool: prod: policy: "read"
agent: policy: "read"
```

## Consequences

- An HCL policy file of Nomad must change to JSON or CUE.
- `acl` no longer imports `github.com/hashicorp/hcl`. The checks for the `plugin` and `variables` blocks and the second parse are gone: the JSON decoder refuses unknown keys.
- The order of the rules in a parsed policy is the order of the names, not the order of the text.
- The error for the `plugin` block (ADR-0022) and for the `variables` block (ADR-0006) is now the unknown key error.

## Results

- A temporary tool changed 165 HCL policy texts in 32 test files to JSON. The tool is not in the tree.
- `dev/acls/*.hcl` became CUE files.
- `ronin acl policy apply` reads the file with `internal/cueconfig`, as `ronin job run` does, and has the same 4 MiB limit.

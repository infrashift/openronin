---
x-okfw-id: "01a27105-73d0-76d3-8bc2-68b20c5fb984"
title: "ADR-0036: No HCL2 or HIL at run time"
type: "ADR"
tags:
  - "adr"
  - "phase-5"
x-okfw-created: "2026-12-13T14:08:32-06:00"
x-okfw-timestamp: "2026-12-13T14:08:32-06:00"
description: "Local code replaces hclsyntax for node meta keys and HIL for bind names."
---

**Status:** Accepted
**Date:** 2026-12-13

## Context

After [ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md) to [ADR-0035](/decisions/adr-0035-namespace-and-node-pool-specs-are-cue--01a270df761b.md), three parts of the runtime still use HCL2 or HIL:

- `nomad/structs/node.go` checks each part of a dynamic node meta key with `hclsyntax.ValidIdentifier`.
- `client/allocrunner/fail_hook.go`, a test hook, has a `LoadConfig` method that reads an HCL file. No code calls it.
- `lib/auth/binder.go` fills in the bind name of an ACL binding rule, for example `${value.user}`, with the HIL parser and evaluator.

`nomad/consul_policy.go` parses Consul ACL policies with HCL1.

## Decision

- `structs.ValidMetaKeyPart` replaces `hclsyntax.ValidIdentifier`. A part starts with `_`, a letter, a letter number or an `Other_ID_Start` character. The other characters can also be `-`, a mark, a digit, a connector character (Unicode `Pc`) or an `Other_ID_Continue` character (Unicode UAX #31). A part with a `.` is not one part.
- `FailHook.LoadConfig` and the `hcl` tags of `FailHook` are gone. A test sets the `Fail` fields.
- `interpolateBindName` replaces HIL in `lib/auth`. A `${name}` gives the claim value of `name`. `$${` gives the text `${`. An unknown name, a `${` without `}` and an empty name are errors. HIL expressions, for example `${"a"}` or functions, are errors.
- `nomad/consul_policy.go` stays. A Consul policy is a Consul format, and OpenRonin does not control it. It is the last user of HCL1 outside the agent configuration.

## Consequences

- `github.com/hashicorp/hcl/v2`, `github.com/hashicorp/hil`, `github.com/zclconf/go-cty` and two of their modules are gone from `go.mod`.
- The check of meta key parts accepts each identifier that `hclsyntax.ValidIdentifier` accepts. A test of all Unicode code points found no identifier that HCL accepts and the new check refuses. The new check uses newer Unicode tables, so it accepts some newer letters.
- A binding rule with a HIL expression in its bind name now fails at login. The documented form of Nomad has only variables, so a usual rule does not change.

## Results

- Step 6 removed 331 `hcl` and `hcl1` struct tags from the `api` module and from `NodePoolSchedulerConfiguration`, and the field `api.VolumeRequest.ExtraKeysHCL`. No code decodes these types from HCL.
- The `hcl` tags of the agent configuration types stay. The agent configuration is HCL until Phase 5b. These types are in `command/agent`, `client/config`, `nomad/structs/config` and some `nomad/structs` types, for example `SchedulerConfiguration`.

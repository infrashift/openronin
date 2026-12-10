---
x-okfw-id: "01a25e19-7e74-7424-b969-d7baf3f3791b"
title: "ADR-0009: CUE replaces HCL"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "CUE files mirror the API JSON and replace HCL for jobs, configuration and policies."
---

# ADR-0009: CUE replaces HCL

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 uses HCL1 and HCL2. HCL1 parses the old job files, the agent configuration and the ACL policies. HCL2 parses job files and the driver configuration schemas. `jobspec2` needs a private fork of `hcl/v2`. See [HCL inventory](/architecture/hcl-inventory--01a25e197de4.md).

## Decision

- Remove the HCL1 job file parser first. Phase 2 did this.
- Then replace HCL with CUE for job files, agent configuration, ACL policies and the CLI input files.
- A CUE file has the same structure and field names as the API JSON. No code changes the names between CUE and JSON.
- Only the CLI and the agent read CUE. The server API accepts JSON only.
- At run time, the client replaces `${...}` values with the `taskenv` replace function, not with HCL2.

## Consequences

- Job files, configuration files and policies must change to CUE.
- The HCL1 module stays in `go.sum`, because `vault/api` and `consul-template` import it.

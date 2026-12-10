---
x-okfw-id: "01a25e45-ef5e-7c1c-b205-73b2e820ed1c"
title: "ADR-0014: Remove the codecgen encoder"
type: "ADR"
tags:
  - "adr"
  - "phase-1"
  - "security"
x-okfw-created: "2026-12-09T22:46:11-06:00"
x-okfw-timestamp: "2026-12-09T22:46:11-06:00"
description: "All builds use the go-msgpack reflection encoder, which obeys the json tag; this closes CVE-2024-12678."
---

# ADR-0014: Remove the codecgen encoder

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad 1.6.1 had 255,000 lines of encoder code that codecgen made. Only release builds used it, with the `codegen_generated` build tag. Unit tests used the reflection encoder of `go-msgpack`.

The two encoders did not agree. The generated encoder ignored the `json:"-"` tag. This caused CVE-2024-12678: the HTTP API sent signed workload identities.

## Decision

- Remove the generated encoder and the `codegen_generated` build tag.
- All builds use the reflection encoder.
- `structs.MsgpackHandle` reads only the `codec` tag. RPC and Raft keep the fields that have `json:"-"`.
- The JSON handles read the `codec` tag and the `json` tag. The HTTP API does not send the fields that have `json:"-"`.

## Consequences

- Tests and releases use the same encoder.
- The test `nomad/structs/encoding_secrets_test.go` checks both handles.
- The reflection encoder is slower than the generated encoder. Measure the RPC and Raft encode time before the first release. If it is too slow, find a different solution. Do not add the generated code again.

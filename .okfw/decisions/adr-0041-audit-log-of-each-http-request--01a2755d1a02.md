---
x-okfw-id: "01a2755d-1a02-7527-a481-94057cf27a6b"
title: "ADR-0041: Audit log of each HTTP request"
type: "ADR"
tags:
  - "adr"
  - "audit"
  - "security"
  - "phase-7"
x-okfw-created: "2026-12-14T10:22:45-06:00"
x-okfw-timestamp: "2026-12-14T10:22:45-06:00"
description: "Each agent writes a JSON line for each stage of an HTTP request, without secrets."
---

# ADR-0041: Audit log of each HTTP request

**Status:** Accepted
**Date:** 2026-12-14

## Context

- Item 2 of the [roadmap](/roadmap--01a25e197ded.md) after phase 5 is an audit log: one JSON record for each HTTP request.
- Nomad Enterprise has an audit log. Its code is not public. The work is clean-room: only the public documents of the `audit` block and of the event format.
- [ADR-0016](/decisions/adr-0016-remove-the-enterprise-stubs--01a25ead2de1.md) kept the seams of Nomad 1.6.1 (MPL-2.0). One is the `Audit` agent block (`config.AuditConfig` with sinks and filters). The others are `event.Auditor`, a no-op auditor, the wrappers in `http_audit.go` and `reloadAuditor`.
- The agent has a file writer that rotates its files (`logFile`), and resolvers from a token to an ACL token or to workload identity claims.

## Decision

- Each agent writes its own audit log. An event goes to the log before the agent calls the handler (stage `OperationReceived`), and after the handler returns (stage `OperationComplete`). The two events have the same request ID.
- An event is one line of JSON. It has the request ID, the stage, the time, the method and the path without the query. It also has the namespace, the remote address and the user agent. A complete event also has the status code.
- The `auth` part of an event names the caller. For an ACL token, it has the accessor ID, the name, the type and the policies. For a workload identity, it has the claims. It never has a secret ID, a JWT, a request body or a response body.
- A sink has the type `file` and the format `json`. It uses `logFile` for the rotation (`RotateDuration`, `RotateBytes`, `RotateMaxFiles`). `Mode` sets the file mode; the default is `0600`.
- `DeliveryGuarantee` is `enforced` or `best-effort`. With `enforced`, a failed write of the received event stops the request with status 500, and the handler does not run. A failed write of the complete event also gives status 500. With `best-effort`, the agent logs the failure and continues.
- A filter removes events. It matches the type `HTTPEvent`, endpoint patterns (a `*` at the end matches each path with that prefix), stages and methods. `*` matches all.
- With `Enabled` and no sink, the agent writes to `<DataDir>/audit/audit.log` with `enforced`.
- The agent checks the `Audit` block at start and at each reload. A reload replaces the auditor. `SIGHUP` reopens the files.

## Plan

1. The check of the `Audit` block, its defaults, and the agent document.
2. The auditor: the event, the filters, the file sink with its mode, and the delivery guarantee.
3. The HTTP wrappers, the `auth` part, the reload, and a test through the HTTP API.

## Consequences

- An operator gets a record of each API call, with the caller, also when the call fails.
- With `enforced`, a full disk stops the API of the agent. This is the purpose of `enforced`.
- Each request resolves the token one more time for the `auth` part. The client and server caches keep this cost small.

## Results

- One change does the three plan steps. The step 1 check alone has no effect without the auditor, so the steps share one commit.
- `config.AuditConfig.WithDefaults` adds the default sink and the default values. `AuditConfig.Check` refuses a bad block. The agent calls both at start (`checkAuditSettings`) and at each reload.
- The limits are 8 sinks, 64 filters and 64 values in a filter list. `Mode` must let the agent read and write the file, and must not let all users write it.
- The HTTP servers keep one `auditLog`. A reload replaces its sinks and filters, not the auditor. A reload without an `Audit` block stops the audit log. A bad block on reload keeps the current audit log.
- `Reopen` closes the files, and the next event opens them again. A log rotation tool can move the files before `SIGHUP`.
- `Reload` holds the configuration lock. `reloadAuditor` gets the data directory from `Reload` and does not call `GetConfig`.
- A server agent resolves the token from its state (`ResolveSecretToken`, or `VerifyClaim` for a JWT). A client agent uses its cache through the new `Client.ResolveIdentity`.
- The 404 handler (`auditHTTPHandler`) sends its response before the complete event. A failure of that event goes only to the agent log.
- The `/debug/pprof` paths do not go through the wrappers, so they are not in the audit log.
- `TestHTTPServer_AuditLog` sends requests to an agent with ACLs. It checks the two stages, the `auth` part, the filter, the 404 path and the `enforced` failure. It also checks that no secret ID is in the file.

## Phase 7 close-out

- Phase 7 closes with commit `407aea0` and merges into `openronin`.
- Each of the 12 gates and `zmake verify` passed.

---
x-okfw-id: "01a29f25-de6f-7b9d-9c4f-c9b4e645d766"
title: "ADR-0053: HTTP request bodies refuse unknown fields"
type: "ADR"
tags:
  - "adr"
  - "api"
  - "phase-21"
x-okfw-created: "2026-12-22T13:06:28-06:00"
x-okfw-timestamp: "2026-12-22T13:06:28-06:00"
description: "Each HTTP endpoint refuses a JSON request body that has a field the target type does not have."
---

# ADR-0053: HTTP request bodies refuse unknown fields


**Status:** Accepted
**Date:** 2026-12-22

## Context

- The Ansible collection for OpenRonin found that the job endpoint ignores a field that it does not know (finding J1). A client can keep a Nomad name in place of the OpenRonin name, for example `Consul` in a task group in place of `Miso`. It gets no error. The job runs without the setting. Only the transform test of the collection found such a fault.
- The cause is `decodeBody` in `command/agent/http.go`. It decoded each request body with `encoding/json` and its default settings, which ignore an unknown field.
- The other inputs of OpenRonin already refuse an unknown field. These inputs are the CUE job files ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)), the driver configuration ([ADR-0033](/decisions/adr-0033-driver-configuration-decodes-into-go-structs--01a27050bd57.md)), the namespace and node pool specs ([ADR-0035](/decisions/adr-0035-namespace-and-node-pool-specs-are-cue--01a270df761b.md)) and the autopilot configuration endpoint ([ADR-0047](/decisions/adr-0047-remove-the-dormant-autopilot-settings--01a286029923.md)). A client of the HTTP API did not get the same check.
- OpenRonin does not keep client compatibility with Nomad 1.6.1 ([ADR-0002](/decisions/adr-0002-no-compatibility-with-nomad-1-6-1-data--01a25e197e2f.md)). Before 1.0.0, a minor release can break the API.

## Decision

- `decodeBody` calls `DisallowUnknownFields`. Each endpoint that uses it refuses a body with an unknown field, at each level. The status is 400, and the error gives the name of the field: `json: unknown field "Consul"`.
- This rule applies to each endpoint, not only to the job endpoints. One rule is easier to document and to test than a list of endpoints.
- `DisallowUnknownFields` does not get into an `UnmarshalJSON` method. So `structs.ACLToken`, `structs.ACLAuthMethod` and `structs.ACLAuthMethodConfig` decode with `unmarshalStrict` (`nomad/structs/acl.go`). Only the HTTP agent decodes these types from JSON. Raft and RPC use msgpack.
- The body of `PUT /v1/client/allocation/<id>/restart` has its own decoder. It also refuses an unknown field, with the status 400.
- The `UnmarshalJSON` methods of the `api` package stay as they are. A client must accept a new field in a response of a newer server.

## Not in the scope

- A different case of a known name, for example `id` in place of `ID`, is not an unknown field. `encoding/json` puts the value in the correct field, so no value goes away. The CUE path of the CLI refuses this case (ADR-0032).
- `encoding/json/v2` is case-sensitive and gives the path of the field. In Go 1.27 it is available only with `GOEXPERIMENT=jsonv2`, so OpenRonin does not use it. Do this again when v2 is stable.

## Consequences

- A client that sends a field the API does not have gets an error. It must not send the field again. A misspelled or old field no longer goes away silently.
- The strict check found these clients that sent a field the server type does not have. Before, the agent ignored each one:
  - `api.WriteRequest` always sent `SecretID`, also as an empty text. Only the job register and plan endpoints know this field. The field now has `omitempty`. The token goes in the `X-Ronin-Token` header.
  - `api.SearchRequest` and `api.FuzzySearchRequest` sent their `QueryOptions` in the body, with `WaitIndex`, `WaitTime`, `Params` and `Headers`. The server reads the query options from the URL. The field now has the tag `json:"-"`.
  - The test `TestHTTP_DeploymentPromote` sent the promote request to the pause endpoint. The test `TestHTTPServer_ACLAuthMethodRequest` sent an ACL role to the auth method endpoint. Both tests now send the correct request.
  - In `TestJobs_ScaleInvalidAction`, an empty job ID sends the body of a scale request to the job register endpoint. The error is now `json: unknown field "Count"`.
- Tests: `Test_decodeBody_UnknownField`, `TestHTTP_Job_UnknownField` (the register, plan and job check endpoints) and `TestHTTP_ACLTokenCreate_UnknownField`.
- The [Bug register](/bugs/bug-register--01a25e197e00.md) has the row for finding J1.

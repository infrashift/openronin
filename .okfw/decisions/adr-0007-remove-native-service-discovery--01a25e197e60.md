---
x-okfw-id: "01a25e19-7e60-71cb-8ef7-9c3fcc9de627"
title: "ADR-0007: Remove native service discovery"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The Consul catalog is the only service registry."
---

# ADR-0007: Remove native service discovery

**Status:** Accepted
**Date:** 2026-12-09

## Context

OpenRonin needs Consul for K/V data. Consul also has a service catalog. Nomad native service discovery is a second service registry.

## Decision

- Remove Nomad native service discovery. This includes `provider = "nomad"` services, the service endpoints and the service state table.
- Remove the client code that registers and checks Nomad services.
- Remove the `nomadService` and `nomadServices` template functions.
- Use the Consul service catalog.
- Keep workload identity and the Task API.

## Implementation (Phase 2)

- Phase 2 removed these parts:
  - the provider `nomad` and its checks; the server refuses a service with a provider other than `consul`
  - the `ServiceRegistration` RPC endpoint, the state table `service_registrations`, the Raft message types 47 to 49 and the snapshot type 21; the numbers stay reserved
  - `/v1/services`, `/v1/service/`, `/v1/job/:id/services`, `/v1/allocation/:id/services`, `/v1/client/allocation/:id/checks`, and the `service` and `alloc checks` commands
  - the client handler `nsd`, the provider wrapper, the client service checks, the check store and its bucket in the client state database
  - the `Service` event topic and the `nomad_service_discovery` client option with its node attribute `nomad.service_discovery`
  - the implicit constraints `${attr.nomad.service_discovery} = true` and `${attr.nomad.version} >= 1.4.0`
  - the check that a task group uses only one provider
- The alloc and task runner service hooks use the Consul handler directly. The wrapper skipped an update when the old and the new workload had no services. The Consul `UpdateWorkload` now does this check itself.
- The client always denies the template functions `nomadService` and `nomadServices`, together with the Variables functions (`client/allocrunner/taskrunner/template/denylist.go`).
- `api/services.go` stays for now. consul-template v0.31.0 uses `Services().Get`, `Services().List` and `ServiceRegistrationStub`. Phase 4 must remove this file together with the update or the fork of consul-template, as for `api/variables.go`.
- The `job init` example has the `service` block in comments. A Consul service needs Consul on the node, and the example must run on a node without Consul.

## Consequences

- Each cluster that uses services needs Consul.

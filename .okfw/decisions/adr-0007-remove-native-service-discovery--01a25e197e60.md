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

## Consequences

- Each cluster that uses services needs Consul.

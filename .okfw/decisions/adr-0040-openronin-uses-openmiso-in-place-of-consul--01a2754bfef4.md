---
x-okfw-id: "01a2754b-fef4-73c1-b862-8a04998ad8b6"
title: "ADR-0040: OpenRonin uses OpenMiso in place of Consul"
type: "ADR"
tags:
  - "adr"
  - "openmiso"
  - "consul"
  - "phase-6"
x-okfw-created: "2026-12-14T10:04:04-06:00"
x-okfw-timestamp: "2026-12-14T10:04:04-06:00"
description: "OpenRonin requires the published OpenMiso API module and drops the Consul API client."
---

# ADR-0040: OpenRonin uses OpenMiso in place of Consul

**Status:** Proposed
**Date:** 2026-12-14

## Context

- The roadmap item after Vault is the Consul workload identity login. The operator chose OpenMiso as the target (2026-12-14).
- OpenMiso is a hard fork of Consul 1.16.3. Its ADR-0004 changes the names that a client sees. Examples are the `X-Miso-*` headers, the `MISO_*` variables and the `.miso` domain. Others are the `miso-` metadata keys and the command `miso connect envoy`. OpenMiso does not accept `X-Consul-Token`.
- OpenRonin uses `github.com/hashicorp/consul/api` v1.35.1 in 17 files, and `github.com/hashicorp/consul/sdk` in 6 test files. consul-template v0.43.1 uses the same API client for its Consul functions. So OpenRonin cannot use OpenMiso now.
- The module `github.com/infrashift/openmiso/api` has no published repository. It requires `github.com/infrashift/openmiso/sdk` v0.14.1 through a local `replace`, and Go ignores the `replace` of a dependency.
- The operator chose to publish the OpenMiso API module, and to remove the Consul API client from OpenRonin (2026-12-14).
- The work waits until the OpenMiso agent is complete. Then the operator publishes OpenMiso (2026-12-14).

## Decision

- OpenRonin uses only OpenMiso. It requires the published `github.com/infrashift/openmiso/api` and `github.com/infrashift/openmiso/sdk` at fixed versions, and drops the Consul modules.
- The operator publishes the modules: the repository `github.com/infrashift/openmiso`, and a tag for each module (`sdk/v…` and `api/v…`).
- The operator keeps a fork of consul-template that uses the OpenMiso API client. OpenRonin requires this fork.
- The workload identity login to OpenMiso comes after this change, with the `jwt` auth method and `PUT /v1/acl/login`.

## Plan

1. The operator publishes the two modules.
2. Replace the imports of the Consul API and SDK modules. Send `X-Miso-Token`.
3. Use the new OpenMiso names: the Envoy bootstrap command, the domains, the metadata keys and the version attribute.
4. Use the consul-template fork of the operator. The fork uses the OpenMiso API client.
5. The tests run a pinned `miso` binary in `.tools`, in place of Consul 1.14.4. Change the Connect test of the commit `38da51a` (`smoke/connect_test.go`) to OpenMiso. It then becomes one of the root checks of [ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md).
6. Add the workload identity login to OpenMiso.

## Open questions

- Does the agent block `Consul` keep its name, or does it become `Miso`?

## Consequences

- OpenRonin does not work with HashiCorp Consul after this change.
- The release of OpenRonin depends on a published release of the OpenMiso API module.

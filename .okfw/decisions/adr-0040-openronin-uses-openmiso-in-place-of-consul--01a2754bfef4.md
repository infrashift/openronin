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
description: "OpenRonin uses the OpenMiso modules and Miso Template, and drops the Consul API client and consul-template."
---

# ADR-0040: OpenRonin uses OpenMiso in place of Consul

**Status:** Accepted (2026-12-16)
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

## Result of step 1 (2026-12-16)

This step did plan items 2 to 5, without the Connect test.

- **Modules.** The modules have no tag yet. `go.mod` uses `replace` lines for the sibling directories `../consul` and `../consul-template`. `tools.lock` pins the commits `MISO_COMMIT` and `MISO_TEMPLATE_COMMIT`. The Consul modules, consul-template, and the Vault and Nomad API modules are not in `go.mod`.
- **CI.** The workflow checks out the pinned commits of OpenMiso and Miso Template. Since 2026-12-20 the two repositories are public, so the checkout needs no key. The read-only deploy keys and `scripts/setup-ci-access.sh` are gone.
- **Versions.** OpenMiso starts again at version 0.1.0. A rule such as `consul.version >= 1.8.0` refuses each job. The rule now only wants a node with the attribute `consul.version`.
- **gRPC port.** Each OpenMiso agent has one port without TLS and one with TLS. The scheme of the HTTP address selects the port.
- **Namespaces.** Consul Enterprise shows a license. OpenMiso has no license, and each agent has namespaces. The agent lists them at each sync.
- **Servers without an answer.** Only the servers have the list of the namespaces. When they do not answer, the agent uses the last known list, and the namespaces of its own services. So the sync with the local agent continues.
- **Environment.** The clients of the agent and of the templates use `DisableEnvironment`. A task cannot get a token of the operator ([bug register](/bugs/bug-register--01a25e197e00.md)).
- **Clean-up.** The agent still removes the `MISO_*` variables from its environment, for the `raw_exec` and `exec` tasks and for the Envoy bootstrap command ([ADR-0021](/decisions/adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md)).

## Names (2026-12-16)

The operator decided that each name that a user can see becomes `Miso`. The rule is the rule of [ADR-0028](/decisions/adr-0028-scope-of-the-rename-to-openronin--01a26847cee3.md): the Go package directories and the internal identifiers do not change.

| Old | New |
|---|---|
| Agent block and task group block `Consul` | `Miso` |
| Job fields `ConsulToken` and `ConsulNamespace` | `MisoToken` and `MisoNamespace` |
| `Client.TemplateConfig.ConsulRetry` | `MisoRetry` |
| Service provider `consul` | `miso` |
| Node attributes `consul.*`, `unique.consul.name` | `miso.*`, `unique.miso.name` |
| Options `-consul-*` | `-miso-*` |
| Metrics `ronin.client.consul.*`, `ronin.nomad.consul.*` | `ronin.client.miso.*`, `ronin.nomad.miso.*` |
| Sockets `consul_grpc.sock`, `consul_http.sock` | `miso_grpc.sock`, `miso_http.sock` |
| Default Vault address `https://vault.service.consul:8200` | `https://vault.service.miso:8200` |

An old name in a file gives the error `unknown field`. The agent does not accept the two names, because OpenRonin has no release yet.

## Connect check

`smoke/connect_test.go` is back, with OpenMiso in place of Consul. `zmake podman-e2e-prepare` and `sudo scripts/podman-e2e-run.sh` run it with the other root checks. It uses Envoy 1.40.2. The operator must run it, because it needs root.

The operator ran it on 2026-12-16 and it passed. [ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md) has the details of the system. That run came before the change of the names. The operator ran the checks again the same day with the new names (commit `0c84372`), and all four passed.

## Result (2026-12-16)

- Each step of the plan has its result. Step 6 is [ADR-0046](/decisions/adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md).
- The tests use the pinned OpenMiso commit `0d6670a0c`. The root checks pass with OpenMiso, without ACLs and with ACLs.
- Phase 10 removed about 800 lines of handwritten Go. Most of them were the server token flow of OpenMiso.
- After the phase, Miso Template commit `c65f3b7a` changed to `log/slog` (its ADR-0010). The template hook gives the logger of the task to the runner.

## Consequences

- OpenRonin does not work with HashiCorp Consul after this change.
- The release of OpenRonin depends on a published release of the OpenMiso API module and of Miso Template.

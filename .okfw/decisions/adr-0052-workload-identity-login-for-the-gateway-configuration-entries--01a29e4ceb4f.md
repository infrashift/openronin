---
x-okfw-id: "01a29e4c-eb4f-705a-a8ea-588442d75b57"
title: "ADR-0052: Workload identity login for the gateway configuration entries"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "openmiso"
  - "phase-17"
x-okfw-created: "2026-12-22T09:09:30-06:00"
x-okfw-timestamp: "2026-12-22T09:09:30-06:00"
description: "Servers write gateway entries with a login token, not with the agent token."
---

# ADR-0052: Workload identity login for the gateway configuration entries

**Status:** Accepted
**Date:** 2026-12-22

## Context

- A live test of OpenRonin 0.3.0 on openhashistack-gcp (2026-12-22) found a fault. `Job.Register` writes the configuration entry of each `ingress-gateway` and `terminating-gateway` service of a job in OpenMiso. It writes with the OpenMiso agent token of the server. OpenMiso requires `mesh:write` for these entries. The documented agent policy (`dev/miso/agent-policy.cue`) has no `mesh:write`, and no document says that a server needs it. So OpenRonin refused each gateway job with `lacks permission mesh:write`.
- Nomad (public documents) gives the Consul token of its servers `mesh = "write"`, and the server writes the entries with it. Since Nomad 1.10, Nomad does not check a Consul token of the job submitter. So each job submitter can change each gateway entry through the server.
- Consul alone lets the operator write the entries (`consul config write`). consul-k8s writes them from custom resources with a controller that has a strong token.
- [ADR-0050](/decisions/adr-0050-workload-identity-login-to-openmiso-for-tasks-and-services--01a29ad28d8e.md) removed the check of the OpenMiso token of the user. With `mesh:write` in the agent token, a server becomes a confused deputy: each OpenRonin user with `submit-job` can change each gateway in each OpenMiso namespace. [ADR-0046](/decisions/adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md) removed `acl:write` from the servers for the same reason.
- OpenMiso uses the `mesh` rule only for a token in the namespace `default` (`acl/namespace_authorizer.go`). The rule applies to all the namespaces.
- This work is clean-room ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). The sources are the public documents of Nomad and Consul, and the code of OpenRonin and OpenMiso.

## Decision

The operator decided the method and refused a temporary lab token (2026-12-22).

- The agent token keeps the documented policy, without `mesh:write`.
- When the server has an OpenMiso token, it logs in for each gateway entry. It signs the identity `miso_gateway` of the gateway. It logs in to the auth method `Miso.GatewayAuthMethod` (default `jwt-ronin-gateways`) with it. It writes the entry with the token of the login, and then logs the token out. The logout has its own context. A failed logout makes a warning, and the `MaxTokenTTL` of the method limits the life of the token.
- Without an OpenMiso token, the server writes the entry without a token, as before.
- The identity has the audience and the TTL of `Miso.GatewayIdentity`. The defaults are `openmiso-gateways` and 5 minutes. The auth method of the tasks does not accept this audience, so the two methods do not accept the tokens of the other. The binding rules of the tasks do not change.
- The claims are `nomad_namespace`, `nomad_job_id`, `miso_gateway` (the gateway service), `miso_gateway_kind` (`ingress-gateway` or `terminating-gateway`) and `miso_namespace` (the OpenMiso namespace of the group). The token has no allocation. The subject is `<region>:<namespace>:<job>:<group>:<service>:miso_gateway`. No task can use the identity name `miso_gateway`.
- The auth method has no namespace rule, so the token is in the namespace `default`. A binding rule gives a role with `mesh:write` to the selected jobs. The documents and `dev/miso` use the role `${value.nomad_namespace}-gateways` for the OpenRonin namespace `default`. Superseded (2026-12-22): OpenMiso v0.4.0 allows a gateway entry with service rights (OpenMiso ADR-0037). Now the method has the namespace rule `${value.miso_namespace}`. A service rule gives a service identity for the gateway. The role gives `service:write` on the linked services only. The token needs no `mesh:write`.
- The server still refuses the job when it cannot write an entry. A gateway without its entry does not work. The error names the kind, the gateway and the OpenMiso namespace. When OpenMiso refuses the login, the error also names the auth method.
- `Job.GatewayConfigEntries` replaces `Job.ConfigEntries`. It keeps the group of each entry, for the subject.
- The server uses the login client of the client (`client/consul.NewGatewayLoginClient`). The plan was to move it to `command/agent/consul`, but that package already imports `client/consul`, so the move is not necessary.

## Consequences

- A gateway job works with the documented agent policy, when the operator makes the gateway auth method, its binding rule and the role.
- Without the gateway auth method, OpenRonin refuses each gateway job of a cluster with OpenMiso ACLs. Also the dev agent with the management token in `dev/miso` needs the method.
- The binding rule decides which OpenRonin namespaces and jobs can write gateway entries. The `mesh` rule is not limited to a gateway name: a selected job can write each gateway entry. The token stays on the leader, and the leader writes only the entries that the job declares.
- Each gateway entry makes one login and one logout at each register.
- A follow-up can make the check narrower in OpenMiso: for example, accept `service:write` on the gateway and its linked services in place of `mesh:write`. That is a change of the ACL rules of OpenMiso, and this ADR does not do it. Done (2026-12-22): OpenMiso ADR-0037, in OpenMiso v0.4.0. OpenRonin v0.3.2 uses it in its documents and tests.
- Nomad still has the confused-deputy path. OpenRonin does not have it.

## Plan

1. The settings, the claims, the reserved name and `Job.GatewayConfigEntries`. Done.
2. The gateway login in `nomad/consul.go` and the server. Done.
3. The documents and `dev/miso`. Done.
4. Unit tests and `TestMiso_GatewayConfigEntryLogin` with a real `miso` server, ACLs on and the agent policy without `mesh:write`. Done.
5. A new test of the gateway jobs on openhashistack-gcp after the release.

## Results

- `TestMiso_GatewayConfigEntryLogin`: without the gateway auth method, the server refuses the job, and the error names the method. With it, the job in `default` writes the `terminating-gateway` entry, and no token of the method stays. A job with a group in the OpenMiso namespace `team-a` also writes its entry. So the `mesh` rule of a token in `default` applies to the other namespaces. The server refuses a job in another OpenRonin namespace, and the entry does not change.
- `TestMiso_GatewayConfigEntryLogin` with OpenMiso v0.4.0 (2026-12-22): no token has `mesh:write`. The job that links `llm` writes its entry in `default` and in `team-a`. OpenMiso refuses a link to `db`, and the entry does not change. With OpenMiso v0.3.0, the test fails with `lacks permission 'mesh:write'`.

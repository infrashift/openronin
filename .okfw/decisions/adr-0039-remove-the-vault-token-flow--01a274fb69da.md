---
x-okfw-id: "01a274fb-69da-7e7d-8d65-990a22b0f030"
title: "ADR-0039: Remove the Vault token flow"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "vault"
  - "phase-6"
x-okfw-created: "2026-12-14T08:36:03-06:00"
x-okfw-timestamp: "2026-12-14T08:36:03-06:00"
description: "Tasks get Vault tokens only with the JWT login; servers keep no Vault token."
---

# ADR-0039: Remove the Vault token flow

**Status:** Accepted
**Date:** 2026-12-14

## Context

- [ADR-0038](/decisions/adr-0038-workload-identity-login-to-vault-and-openbao--01a2749ce7f8.md) added the JWT login to Vault and OpenBao. It kept the token flow of Nomad 1.6.1, and the operator had to decide when the token flow goes.
- In the token flow, each server keeps a Vault token that can make tokens for all task policies. A server that an attacker controls gives the attacker this token.
- The token flow is about 3,500 lines of code and tests in `nomad/vault*.go`, and changes in 28 other files. It has an RPC, a state table, a loop that revokes tokens, a job field, CLI flags and five agent settings.
- OpenRonin has no release yet (`0.1.0-dev`, [ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md)). So no user depends on the token flow. [ADR-0002](/decisions/adr-0002-no-compatibility-with-nomad-1-6-1-data--01a25e197e2f.md) already removes the compatibility with Nomad 1.6.1 data.
- The operator chose to remove the token flow before 0.1.0 (2026-12-14).

## Decision

- Remove the token flow. The JWT login of ADR-0038 is the only way that a task gets a Vault token.
- Remove the server Vault client (`nomad/vault.go`), the RPC `Node.DeriveVaultToken`, the table `vault_accessors`, and the code that revokes tokens when a node or an allocation stops. The Raft message types of the accessors stay reserved, so the numbers of the other types do not change.
- Remove `Job.VaultToken`, the CLI flag `-vault-token`, and the agent settings `Vault.Token`, `Vault.TokenFile`, `Vault.Role`, `Vault.TaskTokenTTL` and `Vault.AllowUnauthenticated`.
- Remove the client code that gets a token from the servers (`DeriveToken`).
- When Vault is on, the servers always add the identity `vault_default`. `Vault.DefaultIdentity` becomes optional. Its defaults are the audience `openbao` and the TTL of 1 hour.
- The job admission refuses a `Vault` block with `Policies`. The field stays only for this error. Without it, the JSON decoder of the API ignores the field. Then a job gets the policies of a role, and the user gets no message.

## Consequences

- No server keeps a Vault token. A task gets only the policies of its Vault role.
- Each job with a `Vault` block must name a role, or use the default role of the auth method.
- Vault or OpenBao must reach the key set of an agent, or have the public keys in its configuration.
- An agent file with a removed setting fails at start, because the CUE loader refuses an unknown field.

## Results

- The servers have no Vault client. `nomad/vault.go`, `nomad/vault_test.go` and `nomad/vault_testing.go` are gone, with the `vault_accessors` table and its FSM, snapshot and restore code.
- `Node.DeriveVaultToken` is gone, with the code that revoked tokens when a node or an allocation stopped. The client has no `DeriveToken`.
- The Raft types 11 and 12 and the snapshot type 8 stay reserved. The other numbers do not change.
- The agent refuses `Vault.Token`, `Vault.TokenFile`, `Vault.Role`, `Vault.TaskTokenTTL` and `Vault.AllowUnauthenticated`. The job file parser refuses `VaultToken`.
- `job run`, `job plan`, `job validate` and `job revert` have no `-vault-token`. `api.Jobs.Revert` has no `vaultToken` argument.
- The job admission refuses `Policies` in a `Vault` block, with the task and group names in the message.
- `Vault.DefaultIdentity` is optional. The default audience is `openbao`, and the default TTL is 1 hour.
- `dev/vault` tells how to configure the `jwt` auth method. The server policy and the token role of the token flow are gone.
- `gopkg.in/tomb.v2` left `go.mod`.

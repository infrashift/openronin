---
x-okfw-id: "01a2749c-e7f8-74a2-8f43-bcae84a0c2f4"
title: "ADR-0038: Workload identity login to Vault and OpenBao"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "vault"
  - "phase-6"
x-okfw-created: "2026-12-14T06:52:49-06:00"
x-okfw-timestamp: "2026-12-14T06:52:49-06:00"
description: "Tasks log in to Vault and OpenBao with a workload identity JWT."
---

# ADR-0038: Workload identity login to Vault and OpenBao

**Status:** Accepted
**Date:** 2026-12-14

## Context

- The [roadmap](/roadmap--01a25e197ded.md) requires JWT login to Vault and OpenBao with workload identity, and a `/.well-known/jwks.json` endpoint. Consul workload identity comes after this work.
- In Nomad 1.6.1, a task gets a Vault token from the servers. Each server holds a Vault token that can make child tokens (`Node.DeriveVaultToken`). So each server must keep a Vault token that can make tokens for all task policies.
- Nomad 1.6.1 signs one workload identity for each task at plan time (`alloc.SignedIdentities`). The token has no audience and no expiry. Only OpenRonin can check it, because no endpoint publishes the public keys. See [Keyring and workload identity](/architecture/keyring-and-workload-identity--01a25e197ddb.md).
- The Vault and OpenBao `jwt` auth method can check a JWT with the keys of a JWKS URL (`jwks_url`). Then it gives a token with the policies of a role. A role can require an audience (`bound_audiences`) and claim values (`bound_claims`).
- RFC 7517 defines a JWKS. RFC 8037 defines an Ed25519 key in a JWKS (`kty` `OKP`, `crv` `Ed25519`) and the algorithm `EdDSA`.
- This work is clean-room ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). Its sources are RFC 7517, RFC 7519 and RFC 8037. Other sources are the public API documents of the `jwt` auth method and the public Nomad documents.

## Decision

- Each agent serves `GET /.well-known/jwks.json` without an ACL token. The response has the Ed25519 public key of each key in the keyring, with its key ID (`kid`), `alg` `EdDSA` and `use` `sig`. An agent gets the keys from a server with the RPC `Keyring.PublicKeys`.
- A task can have named identities in a list `Identities`. Each identity has a name, a list of audiences, a TTL, and the `Env` and `File` settings. The identity without a name (`Identity`) stays the default identity of OpenRonin.
- A named identity token has the claims of the default identity, and also `sub`, `aud`, `iat`, `nbf` and `exp`. The `sub` claim is `<region>:<namespace>:<job>:<group>:<task>:<identity>`.
- The client gets a named identity token from a server with the RPC `Node.SignIdentities`. The server signs a token only for an allocation on the node of the caller that has not stopped. The client gets a new token before the old token expires.
- The task gets a named identity token in the file `secrets/<name>.jwt` when `File` is true. It gets the token in `RONIN_TOKEN_<name>` when `Env` is true.
- OpenRonin does not accept a workload identity token that has an audience. So a token for Vault does not give access to the OpenRonin API.
- The server setting `Vault.DefaultIdentity` turns on JWT login to Vault. Then the job admission adds the identity `vault_default` to each task with a `vault` block. The audience and the TTL come from the setting.
- A task with the identity `vault_default` logs in to Vault with the JWT of that identity. The client sends the role of the `vault` block (`Role`) to `auth/<JWTAuthPath>/login`. The client setting `Vault.JWTAuthPath` has the default `jwt-ronin`. When the role is empty, Vault uses the default role of the auth method.
- When the client cannot renew the Vault token, it gets a new JWT and logs in again.
- The flow of Nomad 1.6.1 stays in this phase. The operator decides when it goes. Update: [ADR-0039](/decisions/adr-0039-remove-the-vault-token-flow--01a274fb69da.md) removes it, and `DefaultIdentity` becomes optional.

## Plan

1. The RPC `Keyring.PublicKeys`, the endpoint `/.well-known/jwks.json` and the API client function.
2. Named identities: the job schema, the claims, the RPC `Node.SignIdentities` and the client hook.
3. JWT login to Vault: `Vault.DefaultIdentity`, `Vault.JWTAuthPath`, the `Role` of the `vault` block, and the client login and renewal.
4. A test with real `bao` and `vault` servers that log in with the JWKS of a test agent.

## Consequences

- The servers need no Vault token for a task that uses JWT login.
- Vault and OpenBao must reach the JWKS endpoint of an agent.
- A rotation of the root key adds a key to the JWKS. A token signed with an old key stays valid until the garbage collection removes the old key.
- A task that runs does not see a new token in its environment. It must read the file to get a new token.

## Results

Phase 6, step 1 (public keys):

- `Keyring.PublicKeys` returns the Ed25519 public key of each root key in the state store. It skips a key that is not yet in the local keyring. It needs no ACL token. `TestKeyringEndpoint_PublicKeys` checks a signed identity with the key, and finds two keys after a rotation.
- Each agent serves the keys at `GET /.well-known/jwks.json` with `Cache-Control: max-age=300`. Any server can answer, so the agent sends the RPC with `AllowStale`. `TestHTTP_JWKS` reads the key set through the API client.
- `docs/workload-identity.md` describes the endpoint.
- The lexiscope terms now include `audience`, the name of a JWT claim (RFC 7519).

Phase 6, step 2 (named identities):

- `Task.Identities` is a list of `WorkloadIdentity` with `Name`, `Audience`, `TTL`, `Env` and `File`. The server sets the default TTL of 1 hour, and checks the name, the audiences and the TTL. The default identity cannot have a name, an audience or a TTL.
- The job diff matches the named identities by name. It does not show a TTL of zero for the default identity, so the diff of the default identity stays the same.
- `Node.SignIdentities` signs up to 64 identities in one call. It needs the secret ID of the node. For an allocation of another node, the reason is "allocation not found", as for an allocation that does not exist. A server that stops the allocation still signs, because a poststop task can run. Only a terminal client status stops the signature.
- `VerifyClaim` refuses a token with an `aud` claim.
- The client identity hook gets all named tokens in one call before the task starts. It tries 6 times, but it does not try again when the server does not sign an identity. One third of the TTL before the first token expires, the hook gets new tokens. `Stop` and the shutdown of the task runner end the renewal.
- The hook sets the environment of the named identities with its own environment set. So the task runner does not write the tokens to its state database.

Phase 6, step 3 (JWT login to Vault):

- The agent setting `Vault.DefaultIdentity` has `Audience` and `TTL`. The client setting `Vault.JWTAuthPath` has the default `jwt-ronin`. The `Vault` block of a task has `Role`.
- The job admission adds `vault_default` to each task with a `Vault` block when the servers have `DefaultIdentity`. The canonicalizer runs before the mutator, so the mutator sets the default TTL itself. A task that declares `vault_default` keeps its declaration.
- With the JWT login, the job admission does not check a Vault token of the user, and a `Vault` block needs no policies. The token flow still needs policies. This check moved from `Vault.Validate` to the job admission, because only the server knows the flow.
- A server without a Vault token does not start the client of the token flow when it has `DefaultIdentity`. Before, the server did not start at all.
- The client vault hook gets a new `vault_default` token for each login, and logs in at `auth/<JWTAuthPath>/login`. A 4xx response, or a server that does not sign the identity, fails the task. Other errors get the backoff of the token flow. The renewal of the token flow stays. When a renewal fails, the hook logs in again.

Phase 6, step 4 (real secrets servers):

- `TestVault_JWTLogin` starts an agent with `DefaultIdentity`, and a `bao` v2.7.3 or a `vault` 1.12.2 dev server from `tools.lock`. The test mounts the `jwt` auth method with the `jwks_url` of the agent and `jwt_supported_algs=EdDSA`. Then it runs a job with `Role: "web"`.
- Both servers accept the EdDSA token. The task gets a Vault token with the policy `web` and the claim mapping `nomad_job_id` to the metadata `job`.

Phase 6 close-out:

- The phase closed with the Vault and OpenBao login, the key set endpoint and the named identities. [ADR-0039](/decisions/adr-0039-remove-the-vault-token-flow--01a274fb69da.md) removed the token flow.
- The Consul login did not start. OpenMiso changed the names of its API, so OpenRonin must first use the OpenMiso API module. [ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md) has the plan.
- ADR-0040 waits until the OpenMiso agent is complete. Then the operator publishes OpenMiso and a consul-template fork.

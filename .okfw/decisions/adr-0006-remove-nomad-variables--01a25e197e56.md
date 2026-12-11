---
x-okfw-id: "01a25e19-7e56-7367-b1c2-aea44894391a"
title: "ADR-0006: Remove Nomad Variables"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "Variables go, Consul K/V and Vault or OpenBao replace them, and the keyring stays."
---

# ADR-0006: Remove Nomad Variables

**Status:** Accepted
**Date:** 2026-12-09

## Context

Nomad Variables keep secret and configuration data in the Nomad Raft state. Consul K/V and Vault or OpenBao already give these functions.

## Decision

- Remove Nomad Variables: the RPC endpoint, the HTTP endpoint, the state tables, the ACL block, the CLI and the API.
- Use Consul K/V for configuration data.
- Use Vault or OpenBao for secret data.
- Keep the keyring. The keyring signs and verifies workload identity tokens. See [Keyring and workload identity](/architecture/keyring-and-workload-identity--01a25e197ddb.md).
- Add the template functions `nomadVar`, `nomadVarList`, `nomadVarListSafe` and `nomadVarExists` to the default function denylist.

## Implementation (Phase 2)

- Phase 2 removed these parts:
  - the `Variables` RPC endpoint, `/v1/vars`, `/v1/var/` and the `var` commands
  - the state tables `variables` and `variables_quota`
  - the Raft message type 50 and the snapshot types 22 and 23
  - the `vars` search context
  - the `-template` and `-list-templates` options of `job init`
- Variables can no longer stop the delete operation of a namespace, because there are no variables.
- The keyring keeps its root keys, because they sign the workload identities. The core job `variables-rekey`, the `-full` option of `operator root keyring rotate`, the `Full` field of the rotate API and the key state `rekeying` are gone. They only existed to encrypt the variables again with a new key.
- The client always denies the four template functions. The `function_denylist` of the client cannot allow them again, because the client adds them to each list (`client/allocrunner/taskrunner/template/denylist.go`).
- `api/variables.go` stays for now. consul-template v0.31.0 imports the `api` module of this tree through the `replace` directive, and its `nomadVar` functions need these types to compile. The server has no Variables endpoint, so these API calls get 404 Not Found. Phase 4 must remove this file together with the update or the fork of consul-template.
- The ACL `variables` block and the implicit read access of each workload to the `nomad/jobs/...` paths of its job are gone. The HCL decoder ignores unknown keys, so the parser refuses a `variables` block with an error. Without this check, an old policy loads and does not show that it gives no access.
- The keyring has no AES cipher now: `Encrypt`, `Decrypt` and the `cipher` field of each key set are gone. The keyring refuses a root key that does not have 32 bytes, because the key is the seed of the Ed25519 private key. See [Keyring and workload identity](/architecture/keyring-and-workload-identity--01a25e197ddb.md).

## Consequences

- A job cannot read secrets from Nomad. A job must use Consul or Vault or OpenBao.
- The Nomad 1.6.1 Vault integration needs a privileged Vault token on each server. The roadmap adds JWT authentication. See [Roadmap](/roadmap--01a25e197ded.md).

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

## Consequences

- A job cannot read secrets from Nomad. A job must use Consul or Vault or OpenBao.
- The Nomad 1.6.1 Vault integration needs a privileged Vault token on each server. The roadmap adds JWT authentication. See [Roadmap](/roadmap--01a25e197ded.md).

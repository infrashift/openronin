---
x-okfw-id: "01a25e19-7ddb-7bc4-a7bd-353387c2818d"
title: "Keyring and workload identity"
type: "Architecture"
tags:
  - "architecture"
  - "keyring"
  - "security"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The keyring root key signs workload identity tokens, so the keyring stays when Variables go."
---

# Keyring and workload identity

## Summary

The keyring in `nomad/encrypter.go` has one root key for each key ID. Two functions use the root key:

- AES-GCM encryption. Only Nomad Variables use it.
- Ed25519 signatures for workload identity tokens. The code makes the private key from the root key with `ed25519.NewKeyFromSeed(rootKey.Key)`.

## Users of workload identity

- `nomad/plan_apply.go` signs `alloc.SignedIdentities`.
- `nomad/acl.go` (`Authenticate`, `ResolveClaims`) verifies the tokens.
- The Task API (`client/allocrunner/taskrunner/api_hook.go`).
- Job-scoped ACL policies (`ACL.GetClaimPolicies`).
- The template token (`identity_hook.go` and `template_hook.go`).

## Rule

When you remove Variables, remove only these parts:

- `Encrypt` and `Decrypt`.
- The full rotation (`-full`, `RootKeyStateRekeying`, `CoreJobVariablesRekey`).
- The Variables lookup in `IsRootKeyMetaInUse`.

Keep all other keyring parts: replication, the `root_key_meta` table, rotation, garbage collection and the `operator root keyring` commands.

Related: [ADR-0006](/decisions/adr-0006-remove-nomad-variables--01a25e197e56.md).

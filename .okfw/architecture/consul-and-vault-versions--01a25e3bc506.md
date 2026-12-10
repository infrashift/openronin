---
x-okfw-id: "01a25e3b-c506-7541-91bc-01e3c5ad234e"
title: "Consul and Vault versions"
type: "Reference"
tags:
  - "consul"
  - "vault"
  - "tests"
x-okfw-created: "2026-12-09T22:35:05-06:00"
x-okfw-timestamp: "2026-12-09T22:35:05-06:00"
description: "The Consul and Vault versions that the tests use, and the open work on supported versions."
---

# Consul and Vault versions

## Facts

- Nomad 1.6.1 CI tested with Consul 1.14.4 and Vault 1.12.2.
- Consul 1.17 and later, and Vault 1.15 and later, use the BUSL license. OpenRonin can call their APIs. It must not copy their code.
- In Phase 0, `TestConsul_Connect` and `TestConsul_Integration` failed with Consul v2.1.0. They passed with Consul 1.14.4.
- `tools.lock` pins Consul 1.14.4 and Vault 1.12.2 as test servers. `scripts/test.sh` puts them first on `PATH`.

## Open work

- Find which Consul versions a live OpenRonin cluster can use. Consul is the only K/V store when Phase 2 removes Variables ([ADR-0006](/decisions/adr-0006-remove-nomad-variables--01a25e197e56.md)).
- Find why the two Consul tests fail with Consul 2.x. Record the result in the [bug register](/bugs/bug-register--01a25e197e00.md).
- Add OpenBao as a test server when the Vault work starts ([roadmap](/roadmap--01a25e197ded.md)).
- Keep the test server versions current with the supported range. Old test servers do not show the changes in new releases that break OpenRonin.

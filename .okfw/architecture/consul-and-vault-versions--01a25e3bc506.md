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
description: "The OpenMiso, OpenBao and Vault versions that the tests use."
---

# Consul and Vault versions

## Facts

- OpenRonin works only with OpenMiso ([ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md)). HashiCorp Consul does not accept the `X-Miso-*` headers.
- `tools.lock` pins the OpenMiso commit, OpenBao 2.7.3 and Vault 1.12.2 as test servers. `scripts/test.sh` puts them first on `PATH`.
- Nomad 1.6.1 CI tested with Consul 1.14.4 and Vault 1.12.2. OpenRonin used the same versions before Phase 10 and Phase 4.
- Vault 1.15 and later use the BUSL license. OpenRonin can call their APIs. It must not copy their code.

## Open work

- Keep the test server versions current with the supported range. Old test servers do not show the changes in new releases that break OpenRonin.

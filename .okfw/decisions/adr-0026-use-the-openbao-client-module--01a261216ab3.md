---
x-okfw-id: "01a26121-6ab3-7915-a104-77682457c336"
title: "ADR-0026: Use the OpenBao client module"
type: "ADR"
tags:
  - "adr"
  - "openbao"
  - "vault"
  - "dependencies"
x-okfw-created: "2026-12-10T12:05:09-06:00"
x-okfw-timestamp: "2026-12-10T12:05:09-06:00"
description: "Phase 4 replaces the Vault client module with the OpenBao client module, which reads BAO_ variables first."
---

# ADR-0026: Use the OpenBao client module

**Status:** Accepted
**Date:** 2026-12-10

## Context

- Nomad 1.6.1 uses the client module `github.com/hashicorp/vault/api` v1.9.1 in 14 files. The module has the MPL-2.0 license, also in v1.23.0.
- OpenBao publishes its client module as `github.com/openbao/openbao/api/v2`. Version v2.7.1 (October 2026) has the MPL-2.0 license. OpenBao made it from the Vault client module, so the two have almost the same API.
- The OpenBao client reads the `BAO_*` environment variables first. When a `BAO_*` variable is not set, it reads the `VAULT_*` variable with the same name.
- consul-template v0.31.0 also imports `github.com/hashicorp/vault/api`.

## Decision

- Phase 4 replaces `github.com/hashicorp/vault/api` with `github.com/openbao/openbao/api/v2` in all OpenRonin code. This step replaces the upgrade of the Vault client module.
- The test servers use the OpenBao `bao` binary in place of the `vault` binary. `tools.lock` pins it. The tests do not import `github.com/hashicorp/vault/sdk`.
- The CLI commands read `BAO_TOKEN` first and `VAULT_TOKEN` second, through the functions of the OpenBao client.
- The task environment gets `BAO_TOKEN` and `BAO_NAMESPACE` together with `VAULT_TOKEN` and `VAULT_NAMESPACE`.
- The agent reads no `BAO_*` or `VAULT_*` variable. `DefaultConfig` of the client reads them, so the agent sets each client setting from its configuration file. See [ADR-0021](/decisions/adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md).

## Consequences

- `github.com/hashicorp/vault/api` stays in `go.sum` while consul-template imports it. The Phase 4 update or fork of consul-template must change consul-template to the OpenBao client. Then the Vault module goes from the build.
- The OpenBao client has almost the same API as the Vault client. Phase 4 must show with a test that the agent works with a Vault server and with an OpenBao server.

## Result

Done in Phase 4:

- All OpenRonin code imports `github.com/openbao/openbao/api/v2` v2.7.1. `github.com/hashicorp/vault/sdk` is not in `go.mod`. `github.com/hashicorp/vault/api` v1.23.0 stays as an indirect module of consul-template v0.43.1.
- Phase 10 replaces consul-template with Miso Template, which uses the OpenBao client. `github.com/hashicorp/vault/api` is not in `go.mod` now ([ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md)).
- `ApiConfig` uses `NewConfig` of the OpenBao client, which reads no environment variable. `TestVaultConfig_ApiConfigIgnoresEnvironment` checks this.
- The test servers run `bao` v2.7.3 from `tools.lock`. `TestVaultClient_SecretsServers` makes and uses a task token with OpenBao and with Vault 1.12.2.
- The task gets `BAO_TOKEN` and `BAO_NAMESPACE` (`TestEnvironment_BaoToken`). The CLI reads `BAO_TOKEN` first (`TestVaultTokenFromEnv`), and `operator debug` reads the `BAO_*` names first.
- The agent still reads `VAULT_TOKEN` and `VAULT_NAMESPACE` when its configuration has no token or namespace. Phase 5b removes this, together with the `*_file` settings (ADR-0021).


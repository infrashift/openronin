---
x-okfw-id: "01a26d33-21c7-7ebb-8cba-3e91bb5b3523"
title: "ADR-0030: retry_join has the aws, azure, gce, mdns and srv providers"
type: "ADR"
tags:
  - "adr"
  - "dependencies"
  - "agent"
x-okfw-created: "2026-12-12T20:19:57-06:00"
x-okfw-timestamp: "2026-12-12T20:19:57-06:00"
description: "retry_join links five go-discover providers, so the agent is 17 MB smaller."
---

# ADR-0030: retry_join has the aws, azure, gce, mdns and srv providers

# ADR-0030: retry_join has the aws, azure, gce, mdns and srv providers

**Status:** Accepted
**Date:** 2026-12-12

## Context

The `retry_join` block of the agent finds servers with go-discover. Nomad 1.6.1 uses a go-discover version from 2022. That version brings gRPC v1.53 and `golang-jwt/jwt/v4` v4.4.3, which have known vulnerabilities. Phase 4 upgrades go-discover to v1.5.0 (MPL-2.0).

go-discover v1.5.0 has 15 providers. Its root package links all of them into the binary. With all 15 providers, the agent binary is 102.6 MB. With the 2022 version, it is 89.4 MB.

## Decision

- `retry_join` has 5 providers: `aws`, `azure`, `gce`, `mdns` and `srv`.
- OpenRonin does not import the root package of go-discover. It imports the 5 provider packages. The code is in `command/agent/discover.go`.
- OpenRonin has its own parser for the configuration string. The format does not change: `key=value` pairs with spaces between them. A key or a value with a space, `=` or a double quote must be in double quotes.
- The agent checks each `provider=` entry at start. An entry that does not parse, or names a different provider, stops the agent with an error. Before, the agent wrote the error on each retry and did not stop.

## Consequences

- The agent binary is 85.2 MB, 17.4 MB less than with all providers.
- The cost of each provider in the agent: `aws` 7.3 MB (AWS SDK v2), `gce` 4.4 MB, `azure` 2.2 MB. With only `mdns` and `srv`, the agent is 71.3 MB.
- A cluster that used `aliyun`, `digitalocean`, `linode`, `os`, `packet`, `scaleway`, `softlayer`, `tencentcloud`, `triton` or `vsphere` must use DNS (`srv`) or a list of addresses.
- gRPC moves to v1.83.2 as an indirect module, and `jwt/v4` is gone. govulncheck finds no vulnerability in them.

## Related

- [ADR-0029: Artifacts use go-getter v2 without S3 and GCS](/decisions/adr-0029-artifacts-use-go-getter-v2-without-s3-and-gcs--01a26ac239bb.md) also removes sources to make the binary smaller.

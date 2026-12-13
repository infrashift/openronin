---
x-okfw-id: "01a26d78-99dd-7d40-afa0-74d7e8548708"
title: "ADR-0031: The EC2 fingerprint uses its own metadata client"
type: "ADR"
tags:
  - "adr"
  - "dependencies"
  - "client"
x-okfw-created: "2026-12-12T21:35:49-06:00"
x-okfw-timestamp: "2026-12-12T21:35:49-06:00"
description: "The EC2 fingerprint has its own IMDSv2 client, so the agent has no AWS SDK v1."
---

# ADR-0031: The EC2 fingerprint uses its own metadata client

# ADR-0031: The EC2 fingerprint uses its own metadata client

**Status:** Accepted
**Date:** 2026-12-12

## Context

The EC2 fingerprint of the client reads the instance metadata service (IMDS). Nomad 1.6.1 uses AWS SDK for Go v1 (`aws-sdk-go` v1.44) for this. AWS stopped support for SDK v1 on 2025-07-31. The fingerprint was the only user of SDK v1 in the agent.

## Decision

- The fingerprint reads the metadata with a small `net/http` client in `client/fingerprint/ec2_metadata.go`.
- The client follows the public AWS documentation of IMDSv2. A `PUT` request to `/latest/api/token` gives a session token. Each `GET` request sends the token in the `X-aws-ec2-metadata-token` header.
- When the token request fails with an HTTP status, the client continues with no token (IMDSv1), as SDK v1 did. A connection error is an error.
- The fingerprint does not change: the same attributes, the same links, the same endpoint and the same `AWS_ENV_URL` override.

## Consequences

- SDK v1 is not in the agent. The agent binary is 79.4 MB, 5.8 MB less than before.
- govulncheck finds no vulnerability, reached or not reached, in the modules of the agent.
- The `tools/ec2info` program keeps SDK v1. It is a developer tool in its own module, and the agent does not include it.

## Related

- [ADR-0030: retry_join has the aws, azure, gce, mdns and srv providers](/decisions/adr-0030-retry-join-has-the-aws-azure-gce-mdns-and-srv-providers--01a26d3321c7.md) also makes the agent smaller.

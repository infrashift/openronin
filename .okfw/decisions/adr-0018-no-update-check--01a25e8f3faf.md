---
x-okfw-id: "01a25e8f-3faf-73fb-a9e7-fb82eec83371"
title: "ADR-0018: No update check"
type: "ADR"
tags:
  - "adr"
  - "phase-1"
  - "privacy"
x-okfw-created: "2026-12-10T00:06:15-06:00"
x-okfw-timestamp: "2026-12-10T00:06:15-06:00"
description: "OpenRonin agents do not connect to HashiCorp; OpenRonin removes the go-checkpoint update check."
---

# ADR-0018: No update check

**Status:** Accepted
**Date:** 2026-12-10

## Context

Nomad 1.6.1 agents used the `go-checkpoint` library to connect to a HashiCorp server. The agent did this 30 seconds after it started, and then each 24 hours. The request sent the product name "nomad", the version and an anonymous ID. The agent kept the ID in the file `checkpoint-signature` in its data directory. The answer told the agent about newer Nomad versions and security bulletins.

The update check was on by default. The settings `disable_update_check` and `disable_anonymous_signature` turned it off.

OpenRonin is not a HashiCorp product. An OpenRonin agent must not send data about itself to HashiCorp, and HashiCorp bulletins are about Nomad versions, not OpenRonin versions ([ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md)).

## Decision

- Remove the update check and the `go-checkpoint` module.
- Remove the agent settings `disable_update_check` and `disable_anonymous_signature`.
- An OpenRonin agent does not connect to a server that the operator did not configure.

## Consequences

- An agent configuration that has one of the removed settings does not load. The error names the key.
- The test servers in `testutil` and `api/internal/testutil` do not write `disable_update_check`.
- Operators learn about new releases and security fixes from `CHANGELOG.md` and from the release notes. They do not learn about them from the agent.
- A file `checkpoint-signature` that a Nomad agent wrote stays in the data directory. OpenRonin does not read it. OpenRonin does not read Nomad data directories ([ADR-0002](/decisions/adr-0002-no-compatibility-with-nomad-1-6-1-data--01a25e197e2f.md)).

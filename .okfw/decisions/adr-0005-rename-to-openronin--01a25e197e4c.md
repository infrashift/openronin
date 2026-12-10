---
x-okfw-id: "01a25e19-7e4c-75ee-8a98-6ace41c7c46e"
title: "ADR-0005: Rename to OpenRonin"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The project, command, module path, variables, headers and paths change from Nomad to OpenRonin."
---

# ADR-0005: Rename to OpenRonin

**Status:** Accepted
**Date:** 2026-12-09

## Context

"Nomad" is a trademark of HashiCorp. MPL-2.0 does not give rights to a trademark.

## Decision

- The project name is OpenRonin. The command is `ronin`.
- The Go module path is `github.com/infrashift/openronin`.
- Change the `NOMAD_*` environment variables to `RONIN_*`.
- Change the `X-Nomad-*` HTTP headers to `X-Ronin-*`.
- Change the metric prefix to `ronin.`.
- Change the default paths to `/etc/ronin.d` and `/opt/ronin`.
- Keep the ports 4646, 4647 and 4648.
- Do not change the HashiCorp copyright lines.

## Consequences

- Scripts and job files that use Nomad names must change.

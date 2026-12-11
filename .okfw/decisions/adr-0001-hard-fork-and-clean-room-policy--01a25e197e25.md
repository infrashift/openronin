---
x-okfw-id: "01a25e19-7e25-7941-aa8a-e5928a59e8e1"
title: "ADR-0001: Hard fork and clean-room policy"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "OpenRonin forks Nomad 1.6.1 under MPL-2.0 and never copies BUSL code."
---

# ADR-0001: Hard fork and clean-room policy

**Status:** Accepted
**Date:** 2026-12-09

## Context

HashiCorp released Nomad 1.6.1 on 2023-07-21 under the Mozilla Public License 2.0 (MPL-2.0). Later Nomad releases use the Business Source License 1.1 (BUSL). Nomad Enterprise code is not public.

## Decision

- OpenRonin starts from commit `515895c` (Nomad 1.6.1). OpenRonin does not merge changes back into Nomad.
- OpenRonin keeps the MPL-2.0 license.
- Do not copy code from Nomad 1.6.2 or later, or from Nomad Enterprise. Do not translate that code line by line.
- You can read public security bulletins, changelog lines, issue text and product documentation. Write each change from that text.
- Do not open the diff of an upstream fix pull request.
- Keep each HashiCorp copyright line and each SPDX line (MPL-2.0 section 3.4).
- You can copy code from repositories that still use MPL-2.0, for example `hashicorp/nomad-driver-podman`. Record the source repository and the commit.
- Do not copy code from an MPL-2.0 repository when the code says that it came from Nomad 1.6.2 or later. Write that change again from its description.

## Consequences

- We write each security fix and each bug fix again from the start. Each fix has a regression test.
- Reviewers must check that a change does not come from BUSL code.

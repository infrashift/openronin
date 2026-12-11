---
x-okfw-id: "01a25fe1-6b20-75f1-85a9-414d6acd7332"
title: "ADR-0019: Imported code ratchets from its import"
type: "ADR"
tags:
  - "lint"
  - "ratchet"
  - "podman"
x-okfw-created: "2026-12-10T06:15:38-06:00"
x-okfw-timestamp: "2026-12-10T06:15:46-06:00"
description: "The lint gates check imported MPL-2.0 code only on the lines that change after its import commit."
---

# Imported code ratchets from its import

## Context

OpenRonin imports code from other MPL-2.0 projects. The first import is the Podman driver: `hashicorp/nomad-driver-podman` v0.5.1, about 5,200 lines. The lint gates check each line that changed after the fork commit `515895c`. All imported lines count as new, so the import has 272 golangci-lint findings, 47 semscope errors and 797 STE findings.

## Decision

- Treat imported code like the inherited Nomad code. The gates check only the lines that change after the import.
- `.lint-import` lists each imported path. For each path, the ratchet base is the oldest commit that added a file under the path. Before that commit exists, no line under the path counts as changed.
- Code that OpenRonin writes in an imported path goes in `.lint-clean`. The gates check it in full.
- `scripts/lint-go.sh` gives golangci-lint a patch from `tools/ratchet -patch`. The patch has the same changed lines as the other gates.
- Make the import commit as close to the upstream code as possible. Keep the upstream copyright and SPDX lines.

## Consequences

- The imported code stays close to upstream, so later upstream fixes are easy to port.
- An edit to an imported line must obey all the rules, as for inherited code.
- Small changes that the import needs to build are in the import commit. Check them by hand against the gates, and record them in the import concept.
- See [Podman driver import](/architecture/podman-driver-import--01a25fe16b29.md).

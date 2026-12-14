---
x-okfw-id: "01a2759f-701b-7569-9cdf-7d151ad397f4"
title: "ADR-0042: Non-voting servers"
type: "ADR"
tags:
  - "adr"
  - "autopilot"
  - "raft"
  - "phase-8"
x-okfw-created: "2026-12-14T11:35:12-06:00"
x-okfw-timestamp: "2026-12-14T11:35:12-06:00"
description: "A server with the non-voting setting stays a Raft non-voter; autopilot does not promote it."
---

# ADR-0042: Non-voting servers

# ADR-0042: Non-voting servers

**Status:** Accepted
**Date:** 2026-12-14

## Context

- Item 3 of the [roadmap](/roadmap--01a25e197ded.md) is server operations: non-voting servers, redundancy zones and automated upgrades.
- The operator chose only non-voting servers. Redundancy zones and automated upgrades wait. The operator thinks that they add complexity without a need.
- A non-voting server has a full copy of the Raft log, but it has no vote. It answers stale reads, and it runs scheduler workers. It does not change the quorum.
- Nomad 1.6.1 (MPL-2.0) has most of the parts. The agent setting `Server.NonVotingServer` sets the serf tag `nonvoter`. The bootstrap does not count a non-voting server. Each new server joins Raft as a non-voter, and autopilot promotes it.
- The autopilot of Nomad 1.6.1 uses the default promoter of `raft-autopilot` (MPL-2.0). That promoter promotes each stable non-voter. So a non-voting server becomes a voter when it is stable for `ServerStabilizationTime`.
- [ADR-0016](/decisions/adr-0016-remove-the-enterprise-stubs--01a25ead2de1.md) kept the hook `autopilotPromoter` for this work.

## Decision

- A new promoter replaces the default promoter. It promotes a stable non-voter only when the server does not have the `nonvoter` tag.
- The promoter gives a server with the `nonvoter` tag the node type `nonvoter`. Autopilot does not count it as a potential voter in the failure tolerance.
- When a voter gets the `nonvoter` tag (the operator changes the setting and starts the server again), the promoter demotes it. It never demotes the leader. It demotes one server in each round, and only when the cluster is healthy and keeps at least `MinQuorum` voters.
- The settings of redundancy zones and automated upgrades stay as they are, without an effect: `Server.RedundancyZone`, `Server.UpgradeVersion`, and the autopilot settings `EnableRedundancyZones`, `DisableUpgradeMigration` and `EnableCustomUpgrades`. The documents say this.

## Plan

1. The promoter, the node type, and unit tests of the promotions and demotions.
2. A test with three voters and one non-voting server. The non-voting server stays a non-voter.
3. The agent document, the CHANGELOG, and the comments that say "Enterprise-only".

## Consequences

- An operator can add servers without a larger quorum. These servers answer stale reads and run scheduler workers.
- A non-voting server cannot become the leader. If the voters lose the quorum, the non-voting servers cannot help.

## Results

- One change does the three plan steps.
- `nonVoterPromoter` in `nomad/autopilot_promoter.go` replaces the default promoter. The serf tag `nonvoter` is the only input. The delegate and the promoter both give the node type `nonvoter`.
- The promoter returns the promotions in ID order. When it demotes, it demotes the server with the lowest ID.
- `TestAutopilot_NonVotingServer` starts three voters and one non-voting server. The non-voting server stays a non-voter for 2 seconds after it is stable, and the failure tolerance is 1. With the default promoter, the test fails.
- The bootstrap code of Nomad 1.6.1 already counted only voters (`TestNomad_BootstrapExpect_NonVoter`). It did not change.

## Phase 8 close-out

- Phase 8 closes with commit `e49a2cc` and merges into `openronin`.
- Each of the 12 gates, `zmake verify` and the `nomad` test group passed.

---
x-okfw-id: "01a28602-9923-7ac9-8b3e-368b99d84899"
title: "ADR-0047: Remove the dormant autopilot settings"
type: "ADR"
tags:
  - "adr"
  - "autopilot"
  - "security"
  - "phase-11"
x-okfw-created: "2026-12-17T15:57:26-06:00"
x-okfw-timestamp: "2026-12-17T15:57:26-06:00"
description: "Remove the redundancy zone and automated upgrade settings of autopilot; keep the core part."
---

# ADR-0047: Remove the dormant autopilot settings

**Status:** Accepted
**Date:** 2026-12-17

## Context

- Autopilot of OpenRonin has two parts. The core part promotes a stable new server, removes a dead server and gives the health of each server. The non-voting servers of [ADR-0042](/decisions/adr-0042-non-voting-servers--01a2759f701b.md) use the core part.
- Nomad Enterprise adds redundancy zones and automated upgrades. Nomad 1.6.1 keeps their settings in the CE code, but no CE code uses them.
- The `Autopilot` agent block has three of these settings: `EnableRedundancyZones`, `DisableUpgradeMigration` and `EnableCustomUpgrades`. The `Server` block has two: `RedundancyZone` and `UpgradeVersion`. The two `Server` settings go into the serf tags `ap_zone` and `ap_version`.
- The API, the state store and `ronin operator autopilot set-config` accept the three autopilot settings and keep them, but they do nothing. The help of `set-config` also gives the flags `-redundancy-zone-tag` and `-upgrade-version-tag`, which the command does not have.
- An operator can think that a setting has an effect when it does not. Each unused field is also more surface in the API, the state store, the serf tags and the tests.
- The roadmap kept redundancy zones and automated upgrades on hold (item 3 after phase 5, and phase 8). On 2026-12-17 the project owner decided to remove the settings.

## Decision

- **Keep the core part of autopilot.** `CleanupDeadServers`, `LastContactThreshold`, `MaxTrailingLogs`, `MinQuorum`, `ServerStabilizationTime`, `NonVotingServer` and the promoter of ADR-0042 do not change.
- **Remove the five settings** from the agent configuration (`command/agent/config.go`, `nomad/structs/config/autopilot.go`), the server configuration (`nomad/config.go`) and `structs.AutopilotConfig`.
- **Remove the serf tags** `ap_zone` and `ap_version`. A server does not send them.
- **Remove the fields from the API**: `EnableRedundancyZones`, `DisableUpgradeMigration` and `EnableCustomUpgrades` of `api.AutopilotConfiguration`.
- **Remove the flags** `-enable-redundancy-zones`, `-disable-upgrade-migration` and `-enable-custom-upgrades` of `ronin operator autopilot set-config`, and the two wrong flags of its help. `get-config` does not show the removed fields.
- **An old configuration fails.** The CUE decoder already refuses an unknown field. A test shows that each removed setting gives an error that names it.
- **An old request fails.** The endpoint `PUT /v1/operator/autopilot/configuration` refuses a body with an unknown field, and the error gives the field. Other endpoints do not change.
- **Old data stays readable.** A raft entry can hold the removed fields. The decoder ignores them, and a test shows this. The FSM snapshot of that time had no part for the autopilot configuration.
- Close the open part of item 3 after phase 5: OpenRonin does not do redundancy zones or automated upgrades.

## Consequences

- An operator with a removed setting gets a clear error at the start, and then deletes the setting. The `CHANGELOG.md` has a `Removed` line for each setting and flag.
- A Go program that uses a removed field of the `api` module does not compile. So old programs that use the `api` module can stop at the build. OpenRonin is before v1, so the version rules permit it.
- A server of an older OpenRonin can send `ap_zone` or `ap_version`. A new server ignores these tags.
- OpenMiso removes its own settings of the same type in its ADR-0033. The two changes do not depend on each other.

## Plan

1. Agent and server configuration: `command/agent/config.go`, `command/agent/agent.go`, `nomad/structs/config/autopilot.go`, `nomad/config.go`, the serf tags in `nomad/server.go` and `nomad/autopilot.go`, `testdata/basic.cue` and the tests.
2. State and endpoint: `structs.AutopilotConfig` and `command/agent/operator_endpoint.go`. The configuration endpoint refuses an unknown field. A test applies a raft entry that holds the removed fields.
3. API and command: `api/operator_autopilot.go`, the `set-config` and `get-config` commands, their help and their tests.
4. The `CHANGELOG.md` lines, the roadmap, the metrics (`zmake loc`) and the results of this ADR. Run `zmake ci` and the `nomad` and `command` test groups.

## Verification

- `grep` finds no `RedundancyZone`, `UpgradeVersion`, `UpgradeMigration`, `CustomUpgrades`, `ap_zone` or `ap_version` in the Go code, except in the decoder test of old data.
- An agent with `Autopilot: EnableRedundancyZones: true` does not start, and the error gives the field.
- `ronin operator autopilot set-config -enable-custom-upgrades=true` fails with an unknown flag.
- A `PUT` of the configuration with `"EnableCustomUpgrades": true` gets the status 400.
- `TestAutopilot_*` and the non-voting server tests pass.

## Results

- Done on 2026-12-17 in Phase 11. The five settings, the two serf tags, the three flags and the API fields are gone.
- `TestLoadConfig_Errors` shows that each removed setting gives an error that names it.
- `TestOperator_AutopilotSetConfigurationRemovedFields` shows that the endpoint refuses each removed field with the status 400, and that it still reads the durations of the api client.
- `api.AutopilotConfiguration` has its own `UnmarshalJSON`, and it accepts unknown fields. So the endpoint decodes the body into `autopilotConfigBody` with `DisallowUnknownFields`.
- `TestFSM_AutopilotEntryWithRemovedFields` shows that an old raft entry still loads.
- The FSM snapshot had no part for the autopilot configuration. So a change of `set-config` could go back to the file value after a snapshot. This bug is from Nomad 1.6.1. The snapshot type 33 now holds the configuration (see the [Bug register](/bugs/bug-register--01a25e197e00.md)).


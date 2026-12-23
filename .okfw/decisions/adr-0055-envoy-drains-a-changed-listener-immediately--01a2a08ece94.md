---
x-okfw-id: "01a2a08e-ce94-7886-ac43-0801f2de6ad7"
title: "ADR-0055: Envoy drains a changed listener immediately"
type: "ADR"
tags:
  - "adr"
  - "openmiso"
  - "envoy"
  - "security"
  - "phase-25"
x-okfw-created: "2026-12-22T19:40:43-06:00"
x-okfw-timestamp: "2026-12-22T19:40:43-06:00"
description: "Each sidecar and gateway starts with --drain-strategy immediate, so a new intention applies to an open HTTP connection."
---

# ADR-0055: Envoy drains a changed listener immediately

**Status:** Accepted
**Date:** 2026-12-22

## Context

- A new intention changes the RBAC filter in the public listener of a sidecar. Envoy keeps the listener and replaces its filter chain. An open connection stays on the old filter chain until it closes. So it keeps the old RBAC filter.
- The Ansible collection measured this on openhashistack-gcp (finding J4). OpenMiso changed the listener in 0.7 s to 3.0 s. A deny took effect after 17.8 s to 70.6 s, and an allow after 9.8 s to 82.5 s. So a caller without access kept its access for that time.
- Up to Envoy 1.39, a change of a filter chain always used the drain strategy `immediate`. Envoy then closed an open HTTP connection at its next response. Since Envoy 1.40.0, it uses the option `--drain-strategy`, and the default is `gradual`. The release notes of Envoy 1.40.0 give this change in the area "drain". OpenMiso prefers Envoy 1.40.2.
- With `gradual`, each response closes the connection at random. The probability increases from 0 to 1 in the first half of the drain time (300 s of 600 s). At one request each second, the median is about 20 s. A connection with no requests stays for 400 s to 600 s.
- The Connect root check did not find this. It used the protocol `tcp` and a new connection for each request.

## Decision

- The server starts each Envoy sidecar and gateway with `--drain-strategy immediate` (`connectSidecarDriverConfig`, `connectGatewayDriverConfig`).
- The drain time (`--drain-time-s`) stays at the default of 600 s. At the end of this time, Envoy closes each connection that is still on the old filter chain. It does this also in the middle of a request. A short time stops long requests, streams and TCP sessions at each change of the filter chain, not only at a new intention.
- OpenRonin does not use the runtime guard `envoy.reloadable_features.filter_chain_drain_uses_configured_strategy`. Envoy removes such a guard after some releases, and Envoy 1.37 to 1.39 do not know it.

## Consequences

- With HTTP, a new intention takes effect at the second request on each open connection. The first request can get the old answer, and its response closes the connection.
- With TCP, nothing changes. Envoy examines a TCP connection only when it opens. A connection that is open when the access stops stays until the end of the drain time of 600 s. This is so in each Envoy version.
- The option also applies when OpenMiso removes a full listener. Envoy then closes the HTTP connections of that listener at their next response, not at random times.
- A job that runs keeps its old arguments. It gets the option when a user runs its job file again. This replaces its allocations.
- A job that sets `args` in `SidecarTask: Config` replaces the full list, so it must include the option.
- `miso connect envoy` starts Envoy without OpenRonin. OpenMiso makes the same change (OpenMiso ADR-0038).

## Results

`TestConnectACLE2E` changes the intention six times with the protocol `http`, and each change must take effect in 10 s. The runs used Envoy 1.40.2 on a Rocky Linux 10.3 lab VM (2026-12-22).

| Change | Without the option | With the option |
|---|---|---|
| Deny 1 | 16.0 s | 4.0 s |
| Allow 1 | 25.5 s | 0.8 s |
| Deny 2 | 13.7 s | 0.9 s |
| Allow 2 | 5.8 s | 0.8 s |
| Deny 3 | 14.9 s | 0.8 s |
| Allow 3 | 6.9 s | 0.8 s |

- Without the option, the test fails. With the option, all the root checks pass.
- `TestJobEndpointConnect_drainStrategy` checks the arguments of the sidecar and of the gateways. No root check starts a gateway.

---
x-okfw-id: "01a29984-e08a-7af7-af4e-5f37f4c2ae10"
title: "ADR-0048: ACL rule for Ceph RBD volumes"
type: "ADR"
tags:
  - "adr"
  - "acl"
  - "ceph"
  - "rbd"
x-okfw-created: "2026-12-21T10:52:32-06:00"
x-okfw-timestamp: "2026-12-21T10:52:32-06:00"
description: "An rbd_volume policy rule, keyed by pool and image, authorizes the Ceph RBD volumes of a job."
---

# ADR-0048: ACL rule for Ceph RBD volumes

**Status:** Accepted
**Date:** 2026-12-21

## Context

- [ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md) added the volume type `rbd`. `Job.Register` checked the volume permissions with a switch that knew only the type `host`. It refused each other type with "Permission denied". This check stayed after Phase 2 removed CSI ([ADR-0022](/decisions/adr-0022-remove-csi--01a260e235f0.md)).
- So with ACLs on, no token could register a job with an `rbd` volume, also not a management token. OpenRonin v0.1.0 has this fault. The openhashistack collection found it (finding F45). The Ceph test calls the client manager directly, so it did not find the fault.
- An RBD image name is global. Jobs in two namespaces can name one image. So the `submit-job` capability is not enough: with it, each user who can submit a job can read the images of all teams.

## Decision

- A policy can have the key `rbd_volume`. It is an object keyed by the image, `pool/image`. A name can have wildcards, as in `host_volume`.
- A rule has the capabilities of a host volume: `mount-readonly`, `mount-readwrite` and `deny`. The policy level `read` gives `mount-readonly`. The level `write` gives both.
- Without a rule that matches, the server refuses the job. A management token can use each image.
- A volume that is not `ReadOnly` needs `mount-readwrite`. A `bidirectional` mount also needs it.
- For a `PerAlloc` volume, the rule names the image without the index of the allocation. The rule `rbd/pg-data` covers `rbd/pg-data[0]`.
- A policy level that gives no capability, for example `scale`, is an error.
- A volume of an unknown type stays refused.

## Rejected choices

- The `submit-job` capability alone: it gives access to the images of other namespaces.
- One namespace capability for all images: it cannot limit a team to its own images.
- The `host_volume` rule with an image name: a policy that gives `host_volume "*"` then gives all the images too.

## Example

```cue
namespace: db: policy: "write"
rbd_volume: "rbd/pg-*": policy: "write"
rbd_volume: "rbd/certs": policy: "read"
```

## Consequences

- A token that is not a management token needs an `rbd_volume` rule to submit a job with an `rbd` volume. The proof policy of openhashistack needs one more rule.
- A server of v0.1.0 refuses a policy with the key `rbd_volume`, because it is an unknown key. Upgrade all the servers before you write such a policy.
- `ronin job plan` does not check the volume rules, as before. So a plan can pass, and the register can fail.

## Results

- `authorizeVolumes` in `nomad/job_endpoint_volumes.go` holds the check for all the types.
- `TestJobEndpoint_Register_ACL_RBDVolume` checks the rules. `TestClient_RBDVolumeWithACLs` runs a job through a server and a client with ACLs on, with a fake `rbd` tool. The two tests fail without the change.
- `TestNodeEndpoint_RBDClaims` now also runs with ACLs on. The claim RPCs of the client had no fault.

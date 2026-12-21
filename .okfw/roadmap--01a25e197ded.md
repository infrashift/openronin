---
x-okfw-id: "01a25e19-7ded-7d6d-a6a3-daa50fcbd5c4"
title: "Roadmap"
type: "Roadmap"
tags:
  - "roadmap"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The phases of the OpenRonin fork and the clean-room features after phase 5."
---

# Roadmap

## Phases

| Phase | Work |
|---|---|
| 0 | Done. Branch, wiki, toolchain, quality gates |
| 1 | Done. Low-risk removals: peripheral files, codecgen, non-Linux code, Enterprise stubs |
| 2 | Done. Feature removals: UI, Java, Docker (Podman replaces it), HCL1 job files, Variables, native service discovery, CSI ([ADR-0022](/decisions/adr-0022-remove-csi--01a260e235f0.md)), external plugins, compatibility code |
| 2b | Done. CVE fixes. See [CVE register](/security/cve-register--01a25e197df7.md) |
| 2c | Done. Bug fixes of priority 1 to 3. Priorities 4 to 6 continue beside the later phases. See [Bug register](/bugs/bug-register--01a25e197e00.md) |
| 2d | Done. Small Go helpers for `logmon` and `executor`. Step 1 (prototype and measure) and step 2 (the agent uses `ronin-logmon`) are done. Step 3 measured the executor prototype. Step 4 is done: the exec, raw_exec and qemu drivers use `ronin-executor`, 4.3 MB in place of 16.3 MB of private memory for each task, and go-plugin is gone. See [ADR-0015](/decisions/adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md) |
| 2e | Done. The root checks pass with Podman 4.9 and with Podman 6.1. The Connect test passes with OpenMiso. Rootful Podman puts each container in its own user namespace (`userns = "auto"` by default), with ID-mapped mounts for the task files. See [ADR-0024](/decisions/adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md) |
| 3 | Done. Rename to OpenRonin: the module `github.com/infrashift/openronin`, the binary `ronin`, `RONIN_*` variables, `X-Ronin-*` headers, `ronin.` metrics, the default names, the TLS domain `ronin` and the CLI text. The version is `0.1.0-dev` until the release commit. See [ADR-0028](/decisions/adr-0028-scope-of-the-rename-to-openronin--01a26847cee3.md) and [ADR-0017](/decisions/adr-0017-first-release-is-v0-1-0--01a25e85a325.md) |
| 3b | Done. Release only tar.gz archives for amd64 and arm64, with a checksum file. Delete `.release/`. See [ADR-0025](/decisions/adr-0025-release-only-tar-gz-archives--01a261022583.md) |
| 4 | Done. Go 1.27 and dependency upgrades. govulncheck finds no reachable vulnerability, and `zmake ci` fails on one. go-getter v2 without S3 and GCS ([ADR-0029](/decisions/adr-0029-artifacts-use-go-getter-v2-without-s3-and-gcs--01a26ac239bb.md)), five `retry_join` providers ([ADR-0030](/decisions/adr-0030-retry-join-has-the-aws-azure-gce-mdns-and-srv-providers--01a26d3321c7.md)), an EC2 metadata client in place of AWS SDK v1 ([ADR-0031](/decisions/adr-0031-the-ec2-fingerprint-uses-its-own-metadata-client--01a26d7899dd.md)). The `hcl`, `hcl/v2` and `go-cty` modules stay until Phase 5. Replace the Vault client module with the OpenBao client module. See [ADR-0026](/decisions/adr-0026-use-the-openbao-client-module--01a261216ab3.md). The consul-template upgrade closes CVE-2024-1329 with a renderer and a reader that stay in the task directory (see the [CVE register](/security/cve-register--01a25e197df7.md)) |
| 4b | Done. The agent code uses `log/slog` in place of `hclog`. An adapter gives `hclog.Logger` to the dependencies that need it. See [ADR-0027](/decisions/adr-0027-agent-logs-use-log-slog--01a2631732b0.md) |
| 5 | Done. Job files are CUE ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)). Drivers decode their configuration into Go structs, without `hclspec` and `cty` ([ADR-0033](/decisions/adr-0033-driver-configuration-decodes-into-go-structs--01a27050bd57.md)). ACL policy rules are JSON ([ADR-0034](/decisions/adr-0034-acl-policy-rules-are-json--01a270ad18fa.md)). Namespace and node pool specs are CUE ([ADR-0035](/decisions/adr-0035-namespace-and-node-pool-specs-are-cue--01a270df761b.md)). No HCL2 or HIL at run time ([ADR-0036](/decisions/adr-0036-no-hcl2-or-hil-at-run-time--01a2710573d0.md)). CUE replaces HCL. A local smoke suite replaces the e2e tests ([ADR-0037](/decisions/adr-0037-local-smoke-suite-with-ory-hydra--01a271729b32.md)). It also tests the OIDC and JWT login methods with a real external identity provider: a standalone Ory Hydra container. The agent configuration stays HCL until Phase 5b |
| 5b | Done. The agent reads its settings only from CUE and JSON files. Only `-config`, `-dev`, `-dev-connect`, `-t` and `-validate` stay. The `Merge` functions are gone. Tokens come from files, and the agent does not read `VAULT_*` or `CONSUL_*` from its environment. See [ADR-0021](/decisions/adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md) |
| 5c | Done. The test on a real Ceph cluster passed. Ceph RBD block volumes without CSI, with claims in the state store, a fence of a lost client and block mode for QEMU. A reload of static host volumes. See [ADR-0023](/decisions/adr-0023-ceph-rbd-block-volumes--01a260e23605.md) |
| 6 | Done, except the Consul login. Tasks log in to Vault and OpenBao with the JWT of a named workload identity, and agents serve `/.well-known/jwks.json`. The servers keep no Vault token. See [ADR-0038](/decisions/adr-0038-workload-identity-login-to-vault-and-openbao--01a2749ce7f8.md) and [ADR-0039](/decisions/adr-0039-remove-the-vault-token-flow--01a274fb69da.md). Phase 10 does the OpenMiso login ([ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md)) |
| 7 | Done. The `Audit` agent block writes two JSON lines for each HTTP request, with the caller and no secret, to rotated files. Filters, an `enforced` or `best-effort` delivery, and a reload of the block. See [ADR-0041](/decisions/adr-0041-audit-log-of-each-http-request--01a2755d1a02.md) |
| 8 | Done. A server with `NonVotingServer` stays a Raft non-voter: a new autopilot promoter does not promote it, and demotes a voter that gets the setting. Phase 11 removes the settings of redundancy zones and automated upgrades ([ADR-0047](/decisions/adr-0047-remove-the-dormant-autopilot-settings--01a286029923.md)). See [ADR-0042](/decisions/adr-0042-non-voting-servers--01a2759f701b.md) |
| 9 | Done. Resource quotas for each namespace: the scheduler and the plan applier keep the CPU, cores and memory of the allocations in the limit ([ADR-0043](/decisions/adr-0043-resource-quotas-for-each-namespace--01a277cfdc04.md)). CUE admission policies, `mandatory` or `advisory`, check each job that a user registers or plans ([ADR-0044](/decisions/adr-0044-cue-admission-policies-at-job-submission--01a277ddee4b.md)) |
| 10 | Done. OpenMiso replaces Consul, and Miso Template replaces consul-template ([ADR-0040](/decisions/adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md)). Step 1 is done: the modules, the names, the version rules, the namespaces and the tests with a pinned `miso`. Step 2 is done: the Connect root check passes with OpenMiso. Step 2b is done: each name that a user can see is `Miso`. The root checks pass with the new names of the Connect sockets. Step 3 is the workload identity login to OpenMiso ([ADR-0046](/decisions/adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md)). Parts 1 to 5 are done: the identity `miso_default`, the login of the client, the removal of the server token flow, the tests with ACLs on and the example in `dev/miso`. The Connect root check with ACLs passed. Step 3 is done. |
| 11 | Done. Remove the dormant autopilot settings: the redundancy zones, the automated upgrades and their serf tags. The core part of autopilot stays. See [ADR-0047](/decisions/adr-0047-remove-the-dormant-autopilot-settings--01a286029923.md) |
| 12 | Done. The ACL rule `rbd_volume` authorizes the Ceph RBD volumes of a job. Before, the server refused each job with an `rbd` volume when ACLs were on. See [ADR-0048](/decisions/adr-0048-acl-rule-for-ceph-rbd-volumes--01a29984e08a.md) |
| 13 | Done. Dynamic host volumes: a user makes a volume on a node with the API, with a directory, an image or a path that exists. A sticky claim brings a job back to its data. See [ADR-0049](/decisions/adr-0049-dynamic-host-volumes--01a299c10bba.md) |
| Release | Done. The first release, v0.1.0 (`0.1.0+202612.1`, 2026-12-19): the tags `v0.1.0` and `202612.1`, the `tar.gz` archives for `linux/amd64` and `linux/arm64` and the GitHub release. The tests use the OpenMiso release v0.1.0. See [Release procedure](/guides/release-procedure--01a28cf5a598.md) |

## After phase 5 (clean-room, from public documents only)

1. Required: Vault and OpenBao JWT authentication with workload identity, and a `/.well-known/jwks.json` endpoint. Then Consul workload identity authentication. Phase 6 did the Vault and OpenBao part. Phase 10 does the Consul part with OpenMiso (ADR-0040).
2. Audit logging of each HTTP request as JSON. Phase 7 did this (ADR-0041).
3. Server operations: non-voting servers, redundancy zones, automated upgrades. Phase 8 did the non-voting servers (ADR-0042). Redundancy zones and automated upgrades are not in the plan: the operator thinks that they add complexity without a need. Phase 11 removes their dormant settings ([ADR-0047](/decisions/adr-0047-remove-the-dormant-autopilot-settings--01a286029923.md)).
4. Resource quotas for each namespace, and CUE admission policies at job submission. Phase 9 does both: quotas ([ADR-0043](/decisions/adr-0043-resource-quotas-for-each-namespace--01a277cfdc04.md)) and CUE admission policies ([ADR-0044](/decisions/adr-0044-cue-admission-policies-at-job-submission--01a277ddee4b.md)).
5. More than one Vault or OpenBao cluster and more than one Consul cluster. On hold (2026-12-14): the operator does not need this now. It can come back later. With ADR-0040, the Consul part means more than one OpenMiso cluster.

Not in the plan: multiregion deployments, Dynamic Application Sizing.

# decisions

<!-- okfw:generated — maintained by okfw; edits here are overwritten -->

## Concepts

* [ADR-0001: Hard fork and clean-room policy](adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md) - OpenRonin forks Nomad 1.6.1 under MPL-2.0 and never copies BUSL code.
* [ADR-0002: No compatibility with Nomad 1.6.1 data](adr-0002-no-compatibility-with-nomad-1-6-1-data--01a25e197e2f.md) - OpenRonin clusters start empty and do not read Nomad Raft data or talk to Nomad clients.
* [ADR-0003: In-tree drivers only](adr-0003-in-tree-drivers-only--01a25e197e39.md) - All task drivers compile into the binary. OpenRonin does not load external driver or device plugins.
* [ADR-0004: Linux only](adr-0004-linux-only--01a25e197e42.md) - OpenRonin builds and runs on Linux only.
* [ADR-0005: Rename to OpenRonin](adr-0005-rename-to-openronin--01a25e197e4c.md) - The project, command, module path, variables, headers and paths change from Nomad to OpenRonin.
* [ADR-0006: Remove Nomad Variables](adr-0006-remove-nomad-variables--01a25e197e56.md) - Variables go, Consul K/V and Vault or OpenBao replace them, and the keyring stays.
* [ADR-0007: Remove native service discovery](adr-0007-remove-native-service-discovery--01a25e197e60.md) - The Consul catalog is the only service registry.
* [ADR-0008: Podman replaces Docker and Java](adr-0008-podman-replaces-docker-and-java--01a25e197e6a.md) - The Podman driver becomes in-tree and the default container driver; Docker and Java go.
* [ADR-0009: CUE replaces HCL](adr-0009-cue-replaces-hcl--01a25e197e74.md) - CUE files mirror the API JSON and replace HCL for jobs, configuration and policies.
* [ADR-0010: Remove the website and write STE documents](adr-0010-remove-the-website-and-write-ste-documents--01a25e197e7e.md) - The Nomad website goes, and new documents in docs/ obey ASD-STE100.
* [ADR-0011: Build system and quality gates](adr-0011-build-system-and-quality-gates--01a25e197e89.md) - zmake is the default with Make parity, and semscope, lexiscope, golangci-lint, whac and govulncheck gate each change.
* [ADR-0012: Fix CVEs, then bugs](adr-0012-fix-cves-then-bugs--01a25e197e95.md) - After the removals, fix the applicable CVEs first and the valid bugs second, each with a test.
* [ADR-0013: Assertions only for program invariants](adr-0013-assertions-only-for-program-invariants--01a25e2d5124.md) - assert.That checks invariants that the program controls; outside data gets an error.
* [ADR-0014: Remove the codecgen encoder](adr-0014-remove-the-codecgen-encoder--01a25e45ef5e.md) - All builds use the go-msgpack reflection encoder, which obeys the json tag; this closes CVE-2024-12678.
* [ADR-0015: Small Go helpers for logmon and executor](adr-0015-small-go-helpers-for-logmon-and-executor--01a25e5f2b67.md) - Replace the logmon and executor processes of each task with small Go programs.
* [ADR-0016: Remove the Enterprise stubs](adr-0016-remove-the-enterprise-stubs--01a25ead2de1.md) - Remove the Nomad Enterprise commands, routes, settings and multiregion code; keep the quota, audit and autopilot hooks.
* [ADR-0017: First release is v0.1.0](adr-0017-first-release-is-v0-1-0--01a25e85a325.md) - Each release has a SemVer and a CalVer (YYYYMM.N); the first is 0.1.0+YYYYMM.1.
* [ADR-0018: No update check](adr-0018-no-update-check--01a25e8f3faf.md) - OpenRonin agents do not connect to HashiCorp; OpenRonin removes the go-checkpoint update check.
* [ADR-0019: Imported code ratchets from its import](adr-0019-imported-code-ratchets-from-its-import--01a25fe16b20.md) - The lint gates check imported MPL-2.0 code only on the lines that change after its import commit.
* [ADR-0020: Podman privilege gates](adr-0020-podman-privilege-gates--01a26017d481.md) - The Podman driver refuses privileged mode, extra capabilities and host volumes unless the plugin configuration allows them.
* [ADR-0021: Agent configuration comes only from CUE files](adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md) - The agent reads its settings only from CUE files. Flags and environment variables do not override them.
* [ADR-0022: Remove CSI](adr-0022-remove-csi--01a260e235f0.md) - Phase 2 removes CSI. Static host volumes stay, and Phase 5c adds Ceph RBD volumes.
* [ADR-0023: Ceph RBD block volumes](adr-0023-ceph-rbd-block-volumes--01a260e23605.md) - Phase 5c adds Ceph RBD volumes. Each volume has an exclusive map, a fence and a claim in Raft.
* [ADR-0024: Rootful Podman with a user namespace for each container](adr-0024-rootful-podman-with-a-user-namespace-for-each-container--01a260e40d7b.md) - Each Podman container gets its own user namespace. ID-mapped mounts keep the owners of the task files.
* [ADR-0025: Release only tar.gz archives](adr-0025-release-only-tar-gz-archives--01a261022583.md) - Each release has tar.gz archives for amd64 and arm64 and a checksum file, and no Linux packages.
* [ADR-0026: Use the OpenBao client module](adr-0026-use-the-openbao-client-module--01a261216ab3.md) - Phase 4 replaces the Vault client module with the OpenBao client module, which reads BAO_ variables first.
* [ADR-0027: Agent logs use log/slog](adr-0027-agent-logs-use-log-slog--01a2631732b0.md) - Phase 4b moves the agent code from hclog to log/slog, with an adapter for the dependencies that need hclog.
* [ADR-0028: Scope of the rename to OpenRonin](adr-0028-scope-of-the-rename-to-openronin--01a26847cee3.md) - Phase 3 renames the module, binary, environment variables, headers, metric prefix and text to OpenRonin, in steps.
* [ADR-0029: Artifacts use go-getter v2 without S3 and GCS](adr-0029-artifacts-use-go-getter-v2-without-s3-and-gcs--01a26ac239bb.md) - Artifacts use go-getter v2 with http, https, git and hg. OpenRonin copies the artifact subdirectory itself (CVE-2025-8959).
* [ADR-0030: retry_join has the aws, azure, gce, mdns and srv providers](adr-0030-retry-join-has-the-aws-azure-gce-mdns-and-srv-providers--01a26d3321c7.md) - retry_join links five go-discover providers, so the agent is 17 MB smaller.
* [ADR-0031: The EC2 fingerprint uses its own metadata client](adr-0031-the-ec2-fingerprint-uses-its-own-metadata-client--01a26d7899dd.md) - The EC2 fingerprint has its own IMDSv2 client, so the agent has no AWS SDK v1.
* [ADR-0032: Job files are CUE](adr-0032-job-files-are-cue--01a26f448f07.md) - Job files are CUE or JSON with the API JSON names, read by internal/cueconfig; -t tags replace HCL variables.
* [ADR-0033: Driver configuration decodes into Go structs](adr-0033-driver-configuration-decodes-into-go-structs--01a27050bd57.md) - Drivers give Go structs with defaults in place of hclspec schemas. confdecode decodes the task and plugin config into them.
* [ADR-0034: ACL policy rules are JSON](adr-0034-acl-policy-rules-are-json--01a270ad18fa.md) - ACL policy rules are strict JSON on the server; the CLI reads CUE or JSON policy files.
* [ADR-0035: Namespace and node pool specs are CUE](adr-0035-namespace-and-node-pool-specs-are-cue--01a270df761b.md) - Namespace and node pool spec files are CUE or JSON with a top-level Namespace or NodePool field.
* [ADR-0036: No HCL2 or HIL at run time](adr-0036-no-hcl2-or-hil-at-run-time--01a2710573d0.md) - Local code replaces hclsyntax for node meta keys and HIL for bind names.
* [ADR-0037: Local smoke suite with Ory Hydra](adr-0037-local-smoke-suite-with-ory-hydra--01a271729b32.md) - zmake smoke tests a dev agent, the CLI, and OIDC and JWT logins with a standalone Ory Hydra.
* [ADR-0038: Workload identity login to Vault and OpenBao](adr-0038-workload-identity-login-to-vault-and-openbao--01a2749ce7f8.md) - Tasks log in to Vault and OpenBao with a workload identity JWT.
* [ADR-0039: Remove the Vault token flow](adr-0039-remove-the-vault-token-flow--01a274fb69da.md) - Tasks get Vault tokens only with the JWT login; servers keep no Vault token.
* [ADR-0040: OpenRonin uses OpenMiso in place of Consul](adr-0040-openronin-uses-openmiso-in-place-of-consul--01a2754bfef4.md) - OpenRonin uses the OpenMiso modules and Miso Template, and drops the Consul API client and consul-template.
* [ADR-0041: Audit log of each HTTP request](adr-0041-audit-log-of-each-http-request--01a2755d1a02.md) - Each agent writes a JSON line for each stage of an HTTP request, without secrets.
* [ADR-0042: Non-voting servers](adr-0042-non-voting-servers--01a2759f701b.md) - A server with the non-voting setting stays a Raft non-voter; autopilot does not promote it.
* [ADR-0043: Resource quotas for each namespace](adr-0043-resource-quotas-for-each-namespace--01a277cfdc04.md) - A quota spec limits the CPU, the cores and the memory of the allocations of its namespaces.
* [ADR-0044: CUE admission policies at job submission](adr-0044-cue-admission-policies-at-job-submission--01a277ddee4b.md) - When a user registers or plans a job, the job JSON must unify with each CUE admission policy.
* [ADR-0045: Fence of orphaned RBD claims](adr-0045-fence-of-orphaned-rbd-claims--01a2782d0479.md) - An operator marks an orphaned RBD claim lost, and the next allocation fences the old client.
* [ADR-0046: Workload identity login to OpenMiso for Connect tasks](adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md) - Connect tasks log in to OpenMiso with a workload identity JWT; servers make no tokens.
* [ADR-0047: Remove the dormant autopilot settings](adr-0047-remove-the-dormant-autopilot-settings--01a286029923.md) - Remove the redundancy zone and automated upgrade settings of autopilot; keep the core part.
* [ADR-0048: ACL rule for Ceph RBD volumes](adr-0048-acl-rule-for-ceph-rbd-volumes--01a29984e08a.md) - An rbd_volume policy rule, keyed by pool and image, authorizes the Ceph RBD volumes of a job.
* [ADR-0049: Dynamic host volumes](adr-0049-dynamic-host-volumes--01a299c10bba.md) - A user makes a volume on a node with the API. A sticky claim keeps a job on its data.
* [ADR-0050: Workload identity login to OpenMiso for tasks and services](adr-0050-workload-identity-login-to-openmiso-for-tasks-and-services--01a29ad28d8e.md) - Tasks with miso_default and services log in to OpenMiso with their own identity.
* [ADR-0051: Refresh of the OpenMiso tokens](adr-0051-refresh-of-the-openmiso-tokens--01a29b5ff8d8.md) - The client refreshes each OpenMiso token before it expires, so a Connect task keeps its token.
* [ADR-0052: Workload identity login for the gateway configuration entries](adr-0052-workload-identity-login-for-the-gateway-configuration-entries--01a29e4ceb4f.md) - Servers write gateway entries with a login token, not with the agent token.

* [ADR-0053: HTTP request bodies refuse unknown fields](adr-0053-http-request-bodies-refuse-unknown-fields--01a29f25de6f.md) - Each HTTP endpoint refuses a JSON request body that has a field the target type does not have.
* [ADR-0054: Each process of a group can bind each port](adr-0054-each-process-of-a-group-can-bind-each-port--01a29fd4ea49.md) - The agent sets ip_unprivileged_port_start to 0 in each group network namespace that it makes.
* [ADR-0055: Envoy drains a changed listener immediately](adr-0055-envoy-drains-a-changed-listener-immediately--01a2a08ece94.md) - Each sidecar and gateway starts with --drain-strategy immediate, so a new intention applies to an open HTTP connection.

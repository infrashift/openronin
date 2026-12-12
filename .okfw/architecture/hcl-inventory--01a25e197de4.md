---
x-okfw-id: "01a25e19-7de4-7ddb-83a8-ec2c8c994fc3"
title: "HCL inventory"
type: "Architecture"
tags:
  - "architecture"
  - "hcl"
  - "cue"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:58:15-06:00"
description: "Each place that Nomad 1.6.1 uses HCL1 or HCL2, and the plan for each."
---

# HCL inventory

## HCL1 (`github.com/hashicorp/hcl`)

| Use | File | Plan |
|---|---|---|
| Job files, version 1 | `jobspec/` | Removed in Phase 2, with the `-hcl1` flags and the `HCLv1` field of the parse API |
| Agent configuration (`.hcl` and `.json`) | `command/agent/config_parse.go` | CUE in Phase 5 |
| Nomad ACL policies (server, each token resolve) | `acl/policy.go` | JSON on the server, CUE in the CLI, Phase 5 |
| Consul ACL policies (Consul format) | `nomad/consul_policy.go` | Stays, or goes with the Consul token check |
| Namespace, quota, volume and variable specification files | `command/*_apply.go`, `helper/funcs.go` | CUE in Phase 5 |
| Import by dependencies | `vault/api`, `consul-template` | Stays in `go.sum` |

## HCL2 (`github.com/hashicorp/hcl/v2`, private fork)

| Use | File | Plan |
|---|---|---|
| Job files | `jobspec2/` | CUE in Phase 5 |
| Driver configuration schema | `plugins/shared/hclspec`, `helper/pluginutils/hclspecutils`, `helper/pluginutils/hclutils` | Remove in Phase 5 |
| Task configuration decode and `${...}` evaluation | `client/allocrunner/taskrunner/task_runner.go` | Strict decode and `taskenv.ReplaceEnv` |
| Node pool specification | `command/node_pool_apply.go` | CUE |
| Format command | `command/fmt.go` | `cue/format` |
| Node metadata key check | `nomad/structs/node.go` | Regular expression |

## Other

- HIL (`hashicorp/hil`) in `lib/auth/binder.go`. Replace it with a `${value.x}` replace function.

## HCL1 module version (Phase 4)

Nomad 1.6.1 replaced `github.com/hashicorp/hcl` with a commit from 2020 (`a07e7d50bbee`). That commit has decoder changes that Nomad needed. A string can decode into a boolean. A boolean or a number can decode into a string.

In Phase 4, consul-template v0.43.1 needs `vault/api` v1.23, and `vault/api` v1.23 needs `hcl` v1.0.1-vault-7. The 2020 commit cannot build `vault/api` v1.23. So OpenRonin removed the replace and uses v1.0.1-vault-7.

Effects on the first-party HCL1 users (agent configuration, ACL policies, Consul policies and the CLI specifications):

- A boolean or a number in a string field is an error. For example, `meta { rack = 12 }` in the agent configuration fails; `meta { rack = "12" }` works. `TestConfig_ParseNonStringMeta` checks this.
- The other tests of these users pass with no change.

Phase 5 replaces these users with CUE, which has strict types too.

Related: [ADR-0009](/decisions/adr-0009-cue-replaces-hcl--01a25e197e74.md).

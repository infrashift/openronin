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

Related: [ADR-0009](/decisions/adr-0009-cue-replaces-hcl--01a25e197e74.md).

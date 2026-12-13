---
x-okfw-id: "01a27050-bd57-77d4-ab06-bad8bc272ffb"
title: "ADR-0033: Driver configuration decodes into Go structs"
type: "ADR"
tags:
  - "adr"
  - "drivers"
  - "phase-5"
x-okfw-created: "2026-12-13T10:51:09-06:00"
x-okfw-timestamp: "2026-12-13T10:51:09-06:00"
description: "Drivers give Go structs with defaults in place of hclspec schemas. confdecode decodes the task and plugin config into them."
---

# ADR-0033: Driver configuration decodes into Go structs

**Status:** Accepted
**Date:** 2026-12-13

## Context

Nomad 1.6.1 sends the configuration of a plugin and the `config` of a task through an HCL schema. Each driver gives an `hclspec.Spec` from `ConfigSchema` and `TaskConfigSchema`. External plugins sent the schema over gRPC, so the schema was a protobuf message.

The task runner encodes `task.Config` as JSON and parses it as HCL with the schema. HCL fills in each `${...}` expression from `taskenv` values in `cty` form. Then `cty` encodes the result as msgpack, and the driver decodes the msgpack into its Go struct with the `codec` tags.

[ADR-0003](/decisions/adr-0003-in-tree-drivers-only--01a25e197e39.md) removed the external plugins. Job files are CUE ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)). Only the driver schema still keeps `hcl/v2` and `go-cty` in the agent.

## Decision

- The Go struct of a driver is the schema. The `codec` tags give the names.
- `BasePlugin.ConfigSchema` becomes `NewConfig() any`. `DriverPlugin.TaskConfigSchema` becomes `NewTaskConfig() any`. Each returns a pointer to a new struct that holds the defaults. `NewConfig` returns nil when the plugin takes no configuration.
- The new package `helper/pluginutils/confdecode` decodes a `map[string]any` into the struct. It refuses an unknown key and reports the path of the key.
- A field with the tag `ronin:"required"` must have a value. A key with a null value keeps the default.
- `confdecode` converts the values as HCL did. A string can give a number or a bool, and a number or a bool can give a string. A number for an integer field must be a whole number in the range of the field.
- A struct field accepts an object. It also accepts a list with one object, because an HCL block of the agent configuration gives such a list. A map field accepts an object or a list of objects, and it merges the objects.
- The task runner fills in each `${...}` in a string value of `task.Config` with `taskenv.ReplaceEnv`, as for the other task fields. Then it decodes the map into the struct from `NewTaskConfig`. An error is a `TaskFailedValidation` event, as before. The task runner encodes the struct as msgpack for the driver.
- The plugin loader decodes the `config` of the agent `plugin` block into the struct from `NewConfig` in the same way. The driver still gets msgpack in `SetConfig`.
- The drivers still decode msgpack with the `codec` tags. Their `StartTask`, `RecoverTask` and `SetConfig` code does not change.
- `plugins/shared/hclspec`, `helper/pluginutils/hclspecutils`, `helper/pluginutils/hclutils`, `taskenv.AllValues` and the `cty` code in `plugins/drivers` go away. `MapStrStr` and `MapStrInt` move to `confdecode`.

## Consequences

- A task `config` cannot use HCL functions, for example `upper`, `jsonencode` or `coalesce`. A CUE job file can compute these values before the CLI sends the job.
- The HCL forms `${env["..."]}`, `${node.attr.x}` and `%{ if }` are gone. `${...}` takes the names that the other task fields take, for example `${attr.kernel.name}` and `${meta.rack}`.
- A `${...}` that names no known value stays as text. HCL refused it as an unknown variable. `$${` is not an escape.
- `taskenv.ReplaceEnv` fills in values only in strings. It does not change the keys of a map.
- A driver that takes a new field adds it to its struct only. No second schema can disagree with the struct.
- The server does not check the task `config`. The client checks it when the task starts, as before.
- `hcl/v2` and `go-cty` stay in `go.mod`. The ACL policies, the namespace and node pool specifications and the agent configuration still read HCL.

## Results

- 2026-12-13: the Podman driver pulled images with `tlsVerify=false` when a task had no `auth` block. The HCL default of `tls_verify` applied only inside the block. `NewTaskConfig` sets `TLSVerify: true`. See the [CVE register](/security/cve-register--01a25e197df7.md).
- 2026-12-13: `go-cty` is now an indirect module only, through `hcl/v2`. `vmihailenco/msgpack/v4`, `vmihailenco/tagparser` and `google.golang.org/appengine` left `go.sum`.

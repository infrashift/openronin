---
x-okfw-id: "01a26080-d68b-75dc-a4bf-ee6268351397"
title: "ADR-0021: Agent configuration comes only from CUE files"
type: "ADR"
tags:
  - "adr"
  - "cue"
  - "config"
x-okfw-created: "2026-12-10T09:09:45-06:00"
x-okfw-timestamp: "2026-12-10T09:37:06-06:00"
description: "The agent reads its settings only from CUE files. Flags and environment variables do not override them."
---

# ADR-0021: Agent configuration comes only from CUE files

**Status:** Accepted
**Date:** 2026-12-10

## Context

- The `agent` command of Nomad 1.6.1 has 62 flags. `readConfig` (235 lines) applies them on top of the configuration files.
- The `Merge` functions (about 1,130 lines in `command/agent` and `nomad/structs/config`) merge the defaults and each configuration file. The last file wins and no error shows a conflict.
- It is hard for an operator to find the source of a value. The value can come from a default, from one of many files, from a flag in a systemd unit, or from an environment variable.
- The flags `-vault-token`, `-consul-token` and `-acl-replication-token` put secrets in the process list and in the shell history.
- When CUE unifies its inputs, the order of the inputs has no effect. Two inputs with different values for one field give an error, not an override. See [ADR-0009](/decisions/adr-0009-cue-replaces-hcl--01a25e197e74.md).

## Decision

- The CUE files are the only source of agent settings. No flag and no environment variable changes a setting that a file can set. There are no exceptions.
- The `agent` command keeps only these flags:
  - `-config <path>`, which you can give more than one time
  - `-dev` and `-dev-connect`
  - `-t key=value`, to set a CUE tag
  - `-validate`, which prints the unified configuration and stops
- The flags `-log-level` and `-log-json` go too. Set the log level in the file. For live diagnosis, `monitor -log-level=debug` reads the debug logs of the agent while it runs, without a restart.
- Secrets come only from files. The CUE schema has `*_file` fields for the Vault token, the Consul token and the ACL replication token. The agent reads them at start and at each reload. The agent does not read `VAULT_TOKEN` or `VAULT_NAMESPACE` from the environment.
- A tag can set a field only when a CUE file marks the field with `@tag(...)`. A `-t` value that no file declares is an error.
- The agent unifies all the files with the built-in schema, and with the built-in `-dev` file when you give `-dev`. A conflict is an error. The schema holds the defaults.
- A reload (SIGHUP) reads and unifies the same files with the same tags. A reload and a new start give the same result.
- These rules are for the `agent` command only. The other commands, for example `job run`, keep the usual order: flag, then environment variable, then default.

## Consequences

- Phase 5b removes the 62 flag bindings, `readConfig`, and the `Merge` functions of the agent configuration.
- Phase 5b comes after the CUE loader of Phase 5, and moves the agent configuration to CUE with this model in one step. This order prevents code that applies flags on top of CUE and that a later step must remove.
- A file that sets a value two times with different values does not load. The operator must remove one of the two values.
- Scripts and systemd units that use the removed flags must move the values into a CUE file or into a tag.

## Results

Phase 5b, step 1:

- `LoadConfig` in `command/agent/config_load.go` reads the files, unifies them with `internal/cueconfig` and the `-t` tags, and decodes the result.
- A field name is the Go name of the field, as in `/v1/agent/self` ([ADR-0009](/decisions/adr-0009-cue-replaces-hcl--01a25e197e74.md)). A `time.Duration` field is a count of nanoseconds, for example `30 * time.Second`.
- The agent command has only `-config`, `-dev`, `-dev-connect`, `-t` and `-validate`. `ronin config validate` uses the same loader and also accepts `-t`.
- The HCL parser of the agent, the 21 string fields for durations, the `ExtraKeysHCL` fields and 328 `hcl` struct tags are gone.
- A file cannot set `Version`, `DevMode` or `Files`. A `null` value is an error.
- `Server.EncryptKey`, `Client.TemplateConfig.Wait` and `Client.TemplateConfig.WaitBounds` had `json:"-"`, so a file could not set them. They now have their JSON names. `/v1/agent/self` and `-validate` show `<redacted>` in place of the encryption key.
- The error messages of the checks name the fields of the file, for example `DataDir` and `Client.MinDynamicPort`.

Phase 5b, step 2:

- The 22 `Merge` functions of the agent configuration and `PluginConfigSetMerge` are gone, with their tests. The step removed about 2,300 lines.
- `TestIsValidConfig` and `TestEventBroker_Parse` load CUE text on top of `DefaultConfig()`, as the agent does.

### Change to the decision: the defaults stay in Go

The ADR first said that the built-in schema holds the defaults. The defaults stay in `DefaultConfig()` and `DevConfig()`, and the agent decodes the unified files into one of them. A file value replaces a default. The result is the same as a CUE default (`*x | y`): the files never conflict with a default.

- A CUE schema of all the fields repeats the Go types in a second language. The two can drift apart.
- The decoder already refuses a field name that the Go type does not have, and a value of the wrong type.

The `-dev` defaults are `DevConfig()`, not a built-in CUE file, for the same reason.


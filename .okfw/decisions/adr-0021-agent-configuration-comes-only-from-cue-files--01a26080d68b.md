---
x-okfw-id: "01a26080-d68b-75dc-a4bf-ee6268351397"
title: "ADR-0021: Agent configuration comes only from CUE files"
type: "ADR"
tags:
  - "adr"
  - "config"
  - "cue"
x-okfw-created: "2026-12-10T09:09:45-06:00"
x-okfw-timestamp: "2026-12-10T09:09:45-06:00"
description: "The agent reads its settings only from CUE files: no overlapping flags, no environment variables, secrets from files, declared tags."
---

# ADR-0021: Agent configuration comes only from CUE files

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

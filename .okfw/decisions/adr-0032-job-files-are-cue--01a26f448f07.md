---
x-okfw-id: "01a26f44-8f07-770a-b7d4-3537e2bc892e"
title: "ADR-0032: Job files are CUE"
type: "ADR"
tags:
  - "adr"
  - "cue"
  - "jobs"
x-okfw-created: "2026-12-13T05:58:13-06:00"
x-okfw-timestamp: "2026-12-13T05:58:13-06:00"
description: "Job files are CUE or JSON with the API JSON names, read by internal/cueconfig; -t tags replace HCL variables."
---

# ADR-0032: Job files are CUE

# ADR-0032: Job files are CUE

**Status:** Accepted
**Date:** 2026-12-13

## Context

Nomad 1.6.1 reads job files in HCL2 with `jobspec2`. `jobspec2` depends on a private fork of `hcl/v2` and on many HCL functions. It changes the HCL block names to the names of the API JSON, for example `group` to `TaskGroups`. A server endpoint, `/v1/jobs/parse`, also parses HCL. Phase 5 of the [roadmap](/roadmap--01a25e197ded.md) replaces HCL with CUE.

## Decision

- A job file is CUE or JSON. CUE reads JSON, so one reader accepts both. The CLI selects no format from a flag or from the file name.
- The file has the shape of the body of a job register request: a top-level `Job` field. The field names are the names of the API JSON, with the same case. No layer changes the names.
- `internal/cueconfig` reads the file. It compiles the CUE, unifies the texts and checks that each value is concrete. Then it decodes the JSON into `api.Job` and refuses an unknown field. `encoding/json` ignores the case of a name, so a name check also refuses `id` in place of `ID`. The design follows the `cueconfig` package of the OpenMiso fork of Consul.
- The Go struct `api.Job` is the schema. The CLI has no second schema in CUE, so the two cannot have differences.
- A duration is a number of nanoseconds, as in the API JSON. A file can import the `time` package of CUE and write `10 * time.Second`.
- `-t key=value` sets a field with the attribute `@tag(key)`. A tag that the file does not declare is an error. A tag cannot change a concrete value. The file must give a default: `ID: *"web" | string @tag(id)`. The `@tag` option `type` can be `int`, `number` or `bool`.
- `-t` replaces `-var` and `-var-file`. The `-json` and `-hcl2-strict` flags are gone.
- The job submission stores the source with `Format: "cue"` and the tags in `Tags`. The `VariableFlags` and `Variables` fields are gone.
- Only the CLI reads job files. The server gets JSON. `/v1/jobs/parse`, the API functions `ParseHCL` and `ParseHCLOpts`, and the `parse-job` capability are gone.
- `ronin job init` writes `example.cue`. `ronin fmt` formats `.cue` files with the CUE formatter.

## Consequences

- `jobspec2` (about 2,600 lines) is gone. `go-cty-funcs` and `go-cty-yaml` leave `go.mod`.
- The CUE module adds about 4.6 MB to `ronin`. Phase 5 removes HCL2 and `go-cty` later.
- A job file of Nomad must change. The names and the shape differ.
- `hcl/v2` stays until the task driver configuration no longer uses `hclspec`.

## Results

- 2026-12-13: a tag on a field that another field refers to failed with "reference not found". The parser links a reference to the old value of the field, so `cueconfig` links each reference again after it applies the tags. `TestDecode_TagReference` covers this.

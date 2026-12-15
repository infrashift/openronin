---
x-okfw-id: "01a277dd-ee4b-75f9-930f-8748ff30540d"
title: "ADR-0044: CUE admission policies at job submission"
type: "ADR"
tags:
  - "adr"
  - "admission"
  - "cue"
  - "phase-9"
x-okfw-created: "2026-12-14T22:02:42-06:00"
x-okfw-timestamp: "2026-12-14T22:02:42-06:00"
description: "When a user registers or plans a job, the job JSON must unify with each CUE admission policy."
---

# ADR-0044: CUE admission policies at job submission

**Status:** Accepted
**Date:** 2026-12-14

## Context

Item 4 of the [roadmap](/roadmap--01a25e197ded.md) asks for admission policies in CUE at job submission. Nomad Enterprise has Sentinel policies with the `submit-job` scope. OpenRonin has no Sentinel ([ADR-0016](/decisions/adr-0016-remove-the-enterprise-stubs--01a25ead2de1.md)). Job files are CUE ([ADR-0032](/decisions/adr-0032-job-files-are-cue--01a26f448f07.md)), so the operators already know CUE.

Nomad 1.6.1 has admission controllers in the job endpoint: mutators, then validators. A validator returns warnings and an error. `Job.Register` and `Job.Plan` call them.

This design comes from public documents only ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)).

## Decision

- An admission policy has a name, a description, a list of namespaces, a level (`EnforcementLevel`) and a CUE text.
- The namespace `*` matches each namespace. Other names match exactly.
- The level is `mandatory` or `advisory`. A `mandatory` policy refuses a job that does not obey it. An `advisory` policy gives a warning, and the job continues. Nomad Enterprise has a third level with an override. OpenRonin does not have it.
- A new validator of the job endpoint checks each policy of the job namespace. It runs after the mutators, so it sees the job with its defaults.
- The check unifies the CUE text of the policy with `{"Job": <job>}`. The job is the JSON of the job that the server keeps. Its field names are the API names, as in a job file.
- The job obeys the policy if the result has no conflict and each regular field is concrete. So the job fails a policy field that it does not set: the policy can require a field.
- A policy can use definitions (`#Name`) and hidden fields (`_name`) for helpers. The check does not require them to be concrete. A policy can import the CUE standard library, for example `strings`.
- The servers compile the CUE text when they write the policy, and refuse a text with an error. The text is at most 64 KiB, and the cluster has at most 64 policies.
- The servers write policies in the authoritative region and copy them to the other regions, as for quotas ([ADR-0043](/decisions/adr-0043-resource-quotas-for-each-namespace--01a277cfdc04.md)).
- A write or a read of a policy needs a management token. A policy can show how the operator protects the cluster.

## Interfaces

- Raft message types 69 and 70 write and delete policies. Snapshot type 32 holds them.
- The RPC endpoint is `AdmissionPolicy`.
- The HTTP routes are `GET /v1/admission-policies`, `PUT /v1/admission-policy`, and `GET` and `DELETE` of `/v1/admission-policy/<name>`.
- The `api` module has `Client.AdmissionPolicies()`.
- The CLI has `ronin admission policy apply`, `delete`, `list`, `inspect` and `init`. A policy file is CUE or JSON with a top-level `AdmissionPolicy` field. The CUE text of the policy is a string in the `Policy` field.

## Example

```cue
AdmissionPolicy: {
	Name:             "podman-only"
	Description:      "Each task uses the podman driver"
	Namespaces:       ["*"]
	EnforcementLevel: "mandatory"
	Policy: """
		Job: TaskGroups: [...{Tasks: [...{Driver: "podman"}]}]
		"""
}
```

## Consequences

- `ronin job run` and `ronin job plan` show the CUE error when a job does not obey a policy, with the position in the policy and in the job.
- The check does not run for `Job.Scale`, `Job.Dispatch` or a periodic launch. These change a job that a policy already checked, or start a copy of it.
- A policy that refers to a field name that the job JSON does not have always fails. The operator tests a policy with `ronin job plan` before it is `mandatory`.
- CUE evaluation has no time limit. The size limits keep the cost low, and only management tokens can write a policy.

## Results

- Commit `da511cb` does the admission policies.
- The check uses `cueconfig.Unify` on the policy text and the job JSON, then the new `cueconfig.Concrete`. The CUE errors give the position in the policy and in `job.json`.
- `TestAdmissionPolicyEndpoint_Register` shows that a mandatory policy refuses `Job.Register` and `Job.Plan`, an advisory policy gives a warning, and a policy of another namespace does nothing.

## Phase 9 close-out

- Phase 9 closes with commit `da511cb` and merges into `openronin`.
- Each lint gate, `zmake verify` and the `nomad` and `command` test groups passed.

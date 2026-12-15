# Admission policies

An admission policy is a CUE text that the jobs of its namespaces must obey
(ADR-0044). The servers check the policies when a user registers or plans a
job, after they set the defaults of the job.

## Shape of a policy

A policy file is CUE or JSON with a top-level `AdmissionPolicy` field. The
field names are the names of the API JSON, with the same case.
`ronin admission policy init` writes an example.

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

| Field | What it does |
|---|---|
| `Name` | The unique name of the policy |
| `Description` | A text for the operator |
| `Namespaces` | The namespaces of the jobs that the policy checks. `*` matches each namespace |
| `EnforcementLevel` | `mandatory` refuses a job that does not obey the policy. `advisory` gives a warning, and the job continues |
| `Policy` | The CUE text, at most 64 KiB |

## How the servers check a job

The servers unify the CUE text with `{"Job": <job>}`. The job is the JSON
of the job that the servers keep. Its field names are the API names, as in a
job file (see [jobs.md](jobs.md)).

The job obeys the policy if the result has no conflict and each regular
field has a concrete value. So the job fails a policy field that it does not
set. Use this to require a field:

```cue
Job: Meta: owner: string
```

A field that the job does not have is `null` in the JSON. A conflict with
`null` also refuses the job.

Use definitions (`#Name`) and hidden fields (`_name`) for helpers. The check
does not require them to be concrete. A policy can import the CUE standard
library:

```cue
import "strings"

#Allowed: "podman" | "exec"
Job: {
	Name: strings.MaxRunes(64) & =~"^team-"
	TaskGroups: [...{Tasks: [...{Driver: #Allowed}]}]
}
```

`ronin job run` and `ronin job plan` show the CUE error, with the position in
the policy and in `job.json`. Test a policy with `ronin job plan` while it is
`advisory`. Then change it to `mandatory`.

## Limits

- The cluster has at most 64 policies.
- The servers compile the CUE text when they write a policy, and refuse a
  text with an error.
- The check does not run for `ronin job scale`, `ronin job dispatch` or a
  periodic launch. These change a job that the policies checked, or start a
  copy of it.

## Regions

The servers write a policy in the authoritative region and copy it to the
other regions. Each region checks the jobs that it gets.

## Permissions

Each command and route needs a management token.

## Commands

| Command | What it does |
|---|---|
| `ronin admission policy init [file]` | Write an example policy file, `admission-policy.cue` by default |
| `ronin admission policy apply <file>` | Create or change a policy |
| `ronin admission policy list` | List the policies |
| `ronin admission policy inspect <name>` | Print the policy as JSON |
| `ronin admission policy delete <name>` | Delete a policy |

## HTTP API

| Method and path | What it does |
|---|---|
| `GET /v1/admission-policies` | List the policies |
| `PUT /v1/admission-policy` | Create or change a policy |
| `GET /v1/admission-policy/<name>` | Read a policy |
| `DELETE /v1/admission-policy/<name>` | Delete a policy |

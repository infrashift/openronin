# Resource quotas

A quota limits the resources of the allocations of one or more namespaces
(ADR-0043). A namespace names its quota in the `Quota` field. More than one
namespace can name the same quota. The usage of the quota is the sum over
all of its namespaces.

## Shape of a quota

A quota file is CUE or JSON with a top-level `Quota` field. The field names
are the names of the API JSON, with the same case. `ronin quota init` writes
an example.

```cue
Quota: {
	Name:        "apps"
	Description: "The limit of the application namespaces"
	Limit: {
		CPU:      8000
		MemoryMB: 16384
	}
}
```

The limit has four dimensions:

| Field | Unit | What it counts |
|---|---|---|
| `CPU` | MHz | The `CPU` of each task that does not reserve cores |
| `Cores` | cores | The `Cores` of each task |
| `MemoryMB` | MB | The `MemoryMB` of each task |
| `MemoryMaxMB` | MB | The `MemoryMaxMB` of each task, or `MemoryMB` if the task does not set it |

A value of 0 gives no limit. A value of -1 permits no use. A value below -1
is an error. Devices, disk and network are not in the limit.

## How the servers apply the limit

- The usage counts each allocation that is not terminal. An allocation that
  the servers stop does not count.
- The scheduler does not place an allocation that makes the usage go above
  the limit.
  `ronin job status` shows the dimension, and a blocked evaluation waits.
- The blocked evaluation becomes ready when an allocation of the quota
  stops, when the quota changes, or when a namespace changes its quota.
- A change that does not increase the usage passes, also when the usage is
  above the limit. So you can decrease a limit, and the jobs continue.
- The servers refuse a namespace that names a quota that does not exist.
  They refuse to delete a quota that a namespace names.

## Regions

The servers write a quota in the authoritative region and copy it to the
other regions, as for namespaces. Each region applies the limit to its own
allocations. `ronin quota status` shows the usage of one region.

## Permissions

- To write or delete a quota, use a management token or a token with the
  `write` level of the `quota` rule.
- To read a quota and its usage, use a token with the `read` level.

```cue
quota: policy: "read"
```

## Commands

| Command | What it does |
|---|---|
| `ronin quota init [file]` | Write an example quota file, `quota.cue` by default |
| `ronin quota apply <file>` | Create or change a quota |
| `ronin quota list` | List the quotas |
| `ronin quota status <name>` | Show the namespaces, the usage and the limit |
| `ronin quota inspect <name>` | Print the quota as JSON |
| `ronin quota delete <name>` | Delete a quota |

## HTTP API

| Method and path | What it does |
|---|---|
| `GET /v1/quotas` | List the quotas |
| `PUT /v1/quota` | Create or change a quota |
| `GET /v1/quota/<name>` | Read a quota |
| `DELETE /v1/quota/<name>` | Delete a quota |
| `GET /v1/quota-usages` | List the usage of each quota |
| `GET /v1/quota/usage/<name>` | Read the usage of a quota |

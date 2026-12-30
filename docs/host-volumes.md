# Dynamic host volumes

A dynamic host volume is a directory or an image on one node (ADR-0049). You
make it with the CLI or the API, without a change of the agent configuration.
A stateful job uses it to keep its data on the node.

## Create a volume

`ronin volume init` writes an example spec. The spec is CUE or JSON:

```cue
Volume: {
	Name:       "pg-data"
	Backend:    "image"
	SizeMB:     10240
	FSType:     "ext4"
	AccessMode: "single-writer"
	Constraints: [{LTarget: "${node.class}", RTarget: "storage", Operand: "="}]
	Mode: "0700"
	UID:  999
	GID:  999
}
```

```sh
ronin volume create volume.cue
```

The command waits until the volume is ready. With `-detach`, it does not wait.

| Field | Use |
|---|---|
| `Name` | Letters, digits and `-`. A node has one volume with the name. A name can end with an index, for example `pg-data[0]`, for a job with `PerAlloc`. |
| `Namespace` | The namespace of the volume. Only jobs of this namespace can use it. |
| `Backend` | `directory` (the default) or `image`. |
| `NodeID` | The node of the volume. If it is empty, the servers select a node. |
| `NodePool`, `Constraints` | The servers select a node of this pool that agrees with the constraints. Of these nodes, they use the node with the smallest number of dynamic volumes. |
| `AccessMode` | `single-writer` (the default), `multi-writer` or `reader-only`. |
| `SizeMB`, `FSType` | The size and the file system (`ext4` or `xfs`) of an image. |
| `Mode`, `UID`, `GID` | The permissions of the volume directory. The default mode is `0700`. |

### Backends

- `directory` is a directory in `Client.DynamicVolumes.Dir`. It has no size
  limit: a job can fill the disk of the node.
- `image` is a file of a fixed size with its own file system. The client
  mounts it with a loop device. The size is a limit for the job, and the client
  reserves the full size on the disk. The client needs root and the program
  `mkfs.ext4` or `mkfs.xfs`. The smallest size is 16 MB for `ext4` and 300 MB
  for `xfs`.

The node attributes `volume.host.directory`, `volume.host.image.ext4` and
`volume.host.image.xfs` show the backends of a node.

### Access modes

| Mode | Writers | Readers |
|---|---|---|
| `single-writer` | One allocation | No limit |
| `multi-writer` | No limit | No limit |
| `reader-only` | None | No limit |

An allocation is a writer when its volume request is not `ReadOnly`. When a
job replaces its allocation, the new allocation waits on the node until the old
allocation stops.

## Register a path that exists

`ronin volume register` makes a volume from a directory that is on the node:

```cue
Volume: {
	Name:   "old-data"
	NodeID: "f7476465-4d6e-c0de-26d0-e383c49be941"
	Path:   "/srv/databases/old"
}
```

The agent of the node must permit the path with
`Client.DynamicVolumes.RegisterPaths` (see
[Agent configuration](agent-configuration.md)). The token needs the capability
`host-volume-register`. A delete of the volume keeps the directory.

## Use a volume in a job

```cue
TaskGroups: [{
	Name: "db"
	Volumes: data: {Type: "host", Source: "pg-data", Sticky: true}
	Tasks: [{
		Name:   "postgres"
		Driver: "podman"
		VolumeMounts: [{Volume: "data", Destination: "/var/lib/postgresql/data"}]
	}]
}]
```

The task driver must support mounts. `raw_exec` does not. A `firecracker` task
uses the files of a volume as its drives. See
[Firecracker driver](firecracker.md).

### Sticky volumes

More than one node can have a volume with the same name. With `Sticky: true`,
the first allocation makes a claim on its volume. The claim belongs to the job,
the allocation name (for example `app.db[0]`) and the volume request. Each
later allocation with the name uses the same volume.

- If the node of the volume is down or does not have enough resources, the
  allocation waits. It does not start on a different volume.
- A drain of the node stops the allocation. The new allocation waits until the
  node is eligible again.
- A claim of a writer keeps other writers off a `single-writer` volume, also
  after the stop of the job.
- `ronin job stop -purge` deletes the claims of the job. The garbage collection
  of a stopped job does not delete them, so the job can start again later with
  its data.
- `ronin volume claim list` shows the claims. `ronin volume claim delete <id>`
  deletes one claim. The next allocation can then use a different volume.

## Show and delete volumes

```sh
ronin volume status
ronin volume status <id>
ronin volume delete <id>
```

| State | Meaning |
|---|---|
| `ready` | The node has the volume. |
| `pending` | The node did not report the volume. If this does not change, read the log of the client. |
| `unavailable` | The node is down or gone. |
| `deleting` | A delete started. If it stays in this state, send the delete again. |

A delete also deletes the data of the volume. The servers refuse it while an
allocation uses the volume.

When a node is gone, use `ronin volume delete -force <id>`. It deletes only the
record of the volume. If the node comes back, the data is still on its disk:
delete the directory of the volume by hand.

## HTTP API

| Route | Use |
|---|---|
| `GET /v1/volumes` | List the volumes. Parameters: `node_id`, `name`, `prefix`, `namespace` |
| `PUT /v1/volume/host/create` | Create the volume in the body |
| `PUT /v1/volume/host/register` | Register the volume in the body |
| `GET /v1/volume/host/<id>` | Show one volume |
| `DELETE /v1/volume/host/<id>` | Delete one volume. Parameter: `force` |
| `GET /v1/volumes/claims` | List the sticky claims. Parameters: `job_id`, `volume_id`, `prefix`, `namespace` |
| `DELETE /v1/volumes/claim/<id>` | Delete one claim |

The body is the volume itself, without the `Volume` field of the spec file.

## Upgrade

Upgrade all the servers before you make a volume. A server of v0.1.0 does not
know the new Raft entries. Then upgrade the clients.

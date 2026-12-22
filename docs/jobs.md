# Job files

A job file tells OpenRonin what to run. The file is CUE or JSON. CUE reads
JSON, so the CLI accepts both formats in one file type.

## Shape of a job file

The file has a top-level `Job` field. The field names are the names of the
API JSON, with the same case. For example, use `TaskGroups`, `Tasks` and
`MemoryMB`.

```cue
import "time"

Job: {
	ID:   "hello"
	Type: "batch"
	TaskGroups: [{
		Name: "greet"
		Tasks: [{
			Name:        "echo"
			Driver:      "raw_exec"
			KillTimeout: 5 * time.Second
			Config: {
				command: "/bin/echo"
				args: ["hello"]
			}
		}]
	}]
}
```

The CLI refuses an unknown field. It also refuses a name with a different
case, for example `id` in place of `ID`. The error shows each problem of the
file with its line and its column.

## Durations

A duration is a number of nanoseconds, as in the API JSON. Import the CUE
`time` package to write durations: `30 * time.Second` or
`time.ParseDuration("1m30s")`.

## Task config

The `Config` field of a task goes to the task driver. Its keys are the names
of the driver, for example `command` and `args` for `raw_exec`. The CLI does
not check these keys. The client checks them when the task starts. The task
fails when a key is unknown, when a required key has no value or when a value
has the wrong type.

A string in `Config` can hold `${...}`. The client replaces it with a value
of the task environment, for example `${RONIN_ALLOC_ID}`,
`${attr.kernel.name}` or `${meta.rack}`. A name that is not known stays as
text. A number or a bool field accepts a string, so `"${RONIN_META_port}"`
can set a number. `Config` has no HCL functions; compute such values in CUE.

## Host volumes

A task group uses a host volume with the type `host`. `Source` is the name of
a volume in the agent configuration, or of a
[dynamic host volume](host-volumes.md):

```cue
Volumes: data: {
	Type:   "host"
	Source: "pg-data"
	Sticky: true
}
```

- With `PerAlloc: true`, the source has the index of the allocation, for
  example `pg-data[0]`.
- `Sticky: true` is only for dynamic volumes. Each new allocation with the same
  index gets the same volume. If the node of the volume is down, the allocation
  waits. The job must have the type `service` and no canaries.
- A dynamic volume must be in the namespace of the job.

## Ceph RBD volumes

A task group can use a Ceph RBD image as a volume. Give the type `rbd` and
an `RBD` block:

```cue
Volumes: data: {
	Type:     "rbd"
	PerAlloc: true
	RBD: {
		Pool:   "rbd"
		Image:  "pg-data"
		FSType: "xfs"
		MakeFS: true
	}
}
```

- `Mode` is `filesystem` (the default) or `block`. Only a `qemu` task can
  mount a volume in block mode.
- `FSType` is `ext4` (the default) or `xfs`. In block mode, leave it out.
- `MakeFS: true` makes a file system on an empty image.
- A pool name or an image name has only letters, digits, `.`, `_` and `-`.
- An image has one writer. A volume that is not `ReadOnly` cannot be in a
  `system` or `sysbatch` job, and cannot have canaries. When the group
  count is more than 1, set `PerAlloc`. Then each allocation gets its own
  image, for example `pg-data[0]` and `pg-data[1]`.

With ACLs on, the token of the user needs an `rbd_volume` rule for the image
(see [ACL policies](acl-policies.md)).

The scheduler places a group with an `rbd` volume only on a node with the
attribute `ceph.rbd.version` (see `Client.Ceph` in the agent configuration).
While an allocation runs and writes an image, the scheduler does not place
another allocation that uses the image. Readers can share an image. When the old
allocation stops, the scheduler can place the new one, and its client waits
until the old client releases the image.

Before the tasks start, the client does these steps for each volume:

1. It waits until no other allocation has a claim that conflicts.
2. It maps the image. A writer gets an exclusive lock on the image.
3. It makes a file system if `MakeFS` is true and the image has none.
4. It mounts the file system at `<state_dir>/rbd/<alloc ID>/<volume>`.

Each task mounts this path at the `Destination` of its `VolumeMounts`.
After the tasks stop, the client unmounts and unmaps the image. Then it
releases the claim. If the client cannot unmap the image, it keeps the
claim, and no other allocation can use the image.

When the servers mark an allocation lost, its claims become lost claims. A
lost claim does not stop a new allocation. Before the new client maps the
image, it breaks each lock on the image with `rbd lock rm`. With the default
Ceph setting `rbd_blocklist_on_break_lock`, Ceph then blocklists the old
client, so the old node cannot write to the image again. The Ceph user of
the client must have the rights to break locks and to blocklist clients (the
Ceph `profile rbd` gives them). After the map, the new client deletes the
lost claims.

A claim can stay after its allocation is gone: the garbage collection does
not delete a claim, because a client can still map the image. A claim also
stays when an allocation stops on a node that goes down before the client
releases the claim. The next allocation on the image then waits. To free
the image, find the orphaned claims and fence them (ADR-0045):

```shell
$ ronin operator rbd claims -orphaned -verbose
$ ronin operator rbd fence 'rbd/pg-data[0]' <alloc ID>
```

A fence marks the claim lost, so the next client breaks the lock of the old
Ceph client as above. The servers refuse a claim that a client can still
release. The fence needs the `write` level of the operator ACL capability.
The HTTP routes are `GET /v1/operator/rbd/claims` and
`PUT /v1/operator/rbd/fence`.

Two readers on one client share one mapping of the image. The client unmaps
the image when the last reader stops.

In block mode, the client maps the image and does not mount it. The path
`<state_dir>/rbd/<alloc ID>/<volume>` is a link to the device. A `qemu` task
gets each volume in block mode as one more raw drive, after its
`image_path`, in the order of its `VolumeMounts`. The `Destination` has no
effect. The user of the task must be able to open the device. A volume that
is `ReadOnly` gets `readonly=on`.

## Tags

A tag gives a value to a field from the command line. Mark the field with
`@tag(name)`, and give a default if the field must also work with no tag:

```cue
Job: {
	ID:       *"hello" | string @tag(id)
	Priority: *50 | int @tag(priority,type=int)
}
```

Then run the job with `-t`:

```shell-session
$ ronin job run -t id=hello-test -t priority=70 hello.cue
```

A tag that the file does not declare is an error. A tag cannot change a value
that the file sets with no default.

## Commands

- `ronin job init` writes an example job file, `example.cue`.
- `ronin job validate <file>` checks a job file.
- `ronin job plan <file>` shows the changes that the job makes.
- `ronin job run <file>` submits the job.
- `ronin job run -output <file>` writes the JSON that the CLI sends.
- `ronin fmt <file>` writes the file in the canonical CUE format.

## HTTP API

The HTTP API refuses a request body that has a field the API does not
know. The status is 400, and the error gives the name of the field, for
example `json: unknown field "Consul"`. Each endpoint obeys this rule, not
only the job endpoints (ADR-0053). A different case of a known name, for
example `id` in place of `ID`, is not an unknown field. The CLI refuses
this case in a CUE file.

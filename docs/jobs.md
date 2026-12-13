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
case, for example `id` in place of `ID`.

## Durations

A duration is a number of nanoseconds, as in the API JSON. Import the CUE
`time` package to write durations: `30 * time.Second` or
`time.ParseDuration("1m30s")`.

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

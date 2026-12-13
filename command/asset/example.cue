// This file is an example job for OpenRonin. It starts one Redis container
// with the Podman driver.
//
// The field names are the names of the API JSON of a job. Run
// "ronin job run example.cue" to submit the job. Run
// "ronin job run -output example.cue" to see the JSON that the CLI sends.
//
// The "time" package of CUE gives durations in nanoseconds. For example,
// 10 * time.Second is ten seconds.
import "time"

Job: {
	// ID is the unique name of the job in its namespace.
	ID: "example"

	// The service scheduler keeps the tasks of the job in operation. The
	// other types are "batch", "sysbatch" and "system".
	Type: "service"

	// The scheduler can put the job in each datacenter that matches one of
	// these patterns.
	Datacenters: ["*"]

	// Update sets how the scheduler replaces the allocations of the job when
	// you change the job.
	Update: {
		// MaxParallel is the number of allocations that the scheduler replaces
		// at the same time.
		MaxParallel: 1

		// An allocation must be healthy for MinHealthyTime before the
		// scheduler replaces the next allocation.
		MinHealthyTime: 10 * time.Second

		// An allocation that is not healthy after HealthyDeadline is not
		// healthy.
		HealthyDeadline: 3 * time.Minute

		// A deployment fails when it makes no progress for ProgressDeadline.
		ProgressDeadline: 10 * time.Minute

		// AutoRevert puts back the last stable version of the job when a
		// deployment fails.
		AutoRevert: false

		// Canary is the number of new allocations that start before the
		// scheduler stops the old allocations.
		Canary: 0
	}

	// Migrate sets how the scheduler moves allocations off a node that you
	// drain.
	Migrate: {
		MaxParallel:     1
		HealthCheck:     "checks"
		MinHealthyTime:  10 * time.Second
		HealthyDeadline: 5 * time.Minute
	}

	// A job has one or more task groups. The scheduler puts all the tasks of
	// a group on the same node.
	TaskGroups: [{
		Name: "cache"

		// Count is the number of allocations of the group.
		Count: 1

		// The group network gives the task a port. The scheduler selects the
		// port on the node, and the container listens on port 6379.
		Networks: [{
			DynamicPorts: [{Label: "db", To: 6379}]
		}]

		// RestartPolicy sets how the client restarts a task that stops on the
		// same node.
		RestartPolicy: {
			Attempts: 2
			Interval: 30 * time.Minute
			Delay:    15 * time.Second
			Mode:     "fail"
		}

		// EphemeralDisk is the disk space in MB that the allocation can use.
		EphemeralDisk: SizeMB: 300

		Tasks: [{
			Name:   "redis"
			Driver: "podman"

			// The driver reads its own settings from Config.
			Config: {
				image:          "docker.io/library/redis:7"
				ports:          ["db"]
				auth_soft_fail: true
			}

			// Resources are the CPU in MHz and the memory in MB that the task
			// gets.
			Resources: {
				CPU:      500
				MemoryMB: 256
			}

			// The task gets its workload identity token in the RONIN_TOKEN
			// environment variable and in the secrets directory.
			Identity: {
				Env:  true
				File: true
			}
		}]
	}]
}

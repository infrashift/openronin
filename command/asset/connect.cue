// This file is an example job for OpenRonin with the OpenMiso service mesh.
// The "dashboard" group connects to the "count-api" service through an Envoy
// sidecar proxy.
//
// The field names are the names of the API JSON of a job. Run
// "ronin job run connect.cue" to submit the job. The node must have OpenMiso
// with the service mesh, CNI plugins and Podman.
import "time"

Job: {
	ID:          "countdash"
	Type:        "service"
	Datacenters: ["*"]

	Update: {
		MaxParallel:      1
		MinHealthyTime:   10 * time.Second
		HealthyDeadline:  3 * time.Minute
		ProgressDeadline: 10 * time.Minute
		AutoRevert:       false
		Canary:           0
	}

	Migrate: {
		MaxParallel:     1
		HealthCheck:     "checks"
		MinHealthyTime:  10 * time.Second
		HealthyDeadline: 5 * time.Minute
	}

	TaskGroups: [{
		Name:  "api"
		Count: 1

		// The bridge mode gives the group its own network namespace. The
		// sidecar proxy and the task share it.
		Networks: [{Mode: "bridge"}]

		// The service registers in OpenMiso. An empty SidecarService starts an
		// Envoy sidecar proxy with the default settings.
		Services: [{
			Name:      "count-api"
			PortLabel: "9001"
			Connect: SidecarService: {}
		}]

		RestartPolicy: {
			Attempts: 2
			Interval: 30 * time.Minute
			Delay:    15 * time.Second
			Mode:     "fail"
		}

		EphemeralDisk: SizeMB: 300

		Tasks: [{
			Name:   "web"
			Driver: "podman"
			Config: {
				image:          "docker.io/hashicorpdev/counter-api:v3"
				auth_soft_fail: true
			}
			Resources: {
				CPU:      500
				MemoryMB: 256
			}
		}]
	}, {
		Name: "dashboard"

		// The dashboard listens on port 9002 of the node.
		Networks: [{
			Mode:          "bridge"
			ReservedPorts: [{Label: "http", Value: 9002, To: 9002}]
		}]

		// The upstream makes the "count-api" service available on port 8080
		// of the group network namespace.
		Services: [{
			Name:      "count-dashboard"
			PortLabel: "9002"
			Connect: SidecarService: Proxy: Upstreams: [{
				DestinationName: "count-api"
				LocalBindPort:   8080
			}]
		}]

		Tasks: [{
			Name:   "dashboard"
			Driver: "podman"
			Config: {
				image:          "docker.io/hashicorpdev/counter-dashboard:v3"
				auth_soft_fail: true
			}
			// The client sets RONIN_UPSTREAM_ADDR_count_api to the address of
			// the upstream.
			Env: COUNTING_SERVICE_URL: "http://${RONIN_UPSTREAM_ADDR_count_api}"
		}]
	}]
}

Job: {
	ID: "countdash"
	TaskGroups: [{
		Name:     "api"
		Networks: [{Mode: "bridge"}]
		Services: [{
			Name:      "count-api"
			PortLabel: "9001"
			Connect: SidecarService: {}
		}]
		Tasks: [{
			Name:   "web"
			Driver: "podman"
			Config: {
				image:          "docker.io/hashicorpdev/counter-api:v3"
				auth_soft_fail: true
			}
		}]
	}, {
		Name: "dashboard"
		Networks: [{
			Mode:          "bridge"
			ReservedPorts: [{Label: "http", Value: 9002, To: 9002}]
		}]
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
			Env: COUNTING_SERVICE_URL: "http://${RONIN_UPSTREAM_ADDR_count_api}"
		}]
	}]
}

Job: {
	ID: "example"
	TaskGroups: [{
		Name: "cache"
		Networks: [{
			DynamicPorts: [{Label: "db", To: 6379}]
		}]
		Tasks: [{
			Name:   "redis"
			Driver: "podman"
			Config: {
				image:          "docker.io/library/redis:7"
				ports:          ["db"]
				auth_soft_fail: true
			}
			Resources: {
				CPU:      500
				MemoryMB: 256
			}
			Identity: {
				Env:  true
				File: true
			}
		}]
	}]
}

Job: {
	ID:          "vault"
	Name:        "vault"
	Datacenters: ["dc1"]
	TaskGroups: [{
		Name: "group"
		Tasks: [{
			Name:   "task"
			Driver: "docker"
			Config: image: "alpine:latest"
			Vault: {
				Role:        "my-role"
				Env:         true
				DisableFile: false
				ChangeMode:  "restart"
			}
		}]
	}]
}


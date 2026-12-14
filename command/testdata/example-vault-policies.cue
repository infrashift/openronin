Job: {
	ID:          "vault-policies"
	Name:        "vault-policies"
	Datacenters: ["dc1"]
	TaskGroups: [{
		Name: "group"
		Tasks: [{
			Name:   "task"
			Driver: "docker"
			Config: image: "alpine:latest"
			Vault: {
				Policies:    ["my-policy"]
				Env:         true
				DisableFile: false
				ChangeMode:  "restart"
			}
		}]
	}]
}


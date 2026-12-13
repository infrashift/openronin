Job: {
	ID:          "job1"
	Name:        "job1"
	Type:        "service"
	Datacenters: ["dc1"]
	TaskGroups: [{
		Name:  "group1"
		Count: 1
		Tasks: [{
			Name:   "task1"
			Driver: "exec"
			Config: command: "/bin/sleep"
			Resources: {
				CPU:      1000
				MemoryMB: 512
			}
		}]
	}]
}


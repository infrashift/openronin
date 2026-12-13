import "time"
Job: {
  ID:   "example"
    Datacenters: [ "dc1" ]
  TaskGroups: [{Name: "cache"
   Tasks: [{
      Name: "redis", Driver: "podman"
   Config: {"image": "docker.io/library/redis:7"}
   KillTimeout: 5*time.Second
   }]
  }]
}

// An example policy for the role "default-tasks" (ADR-0050). The tasks with
// the identity miso_default in the OpenRonin namespace "default" get this
// role. They can read the keys under "team-a/", the services and the nodes.
key_prefix: "team-a/": policy: "read"
service_prefix: "": policy: "read"
node_prefix: "": policy: "read"

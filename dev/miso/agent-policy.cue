// The policy of the OpenMiso token of an OpenRonin agent. The agent reads
// its OpenMiso agent and registers the services of the jobs and their checks
// in each OpenMiso namespace.
agent_prefix: "": policy: "read"
node_prefix: "": policy: "read"
service_prefix: "": policy: "write"
namespace_prefix: "": service_prefix: "": policy: "write"

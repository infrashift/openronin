// The policy of the OpenMiso token of an OpenRonin agent (ADR-0050). The agent
// reads its OpenMiso agent. It registers each service with the token of the
// service, not with this token. It needs "write" on the services for three
// tasks: to deregister the services of the jobs, to update their TTL checks,
// and to remove the services of the allocations that it does not know.
agent_prefix: "": policy: "read"
node_prefix: "": policy: "read"
service_prefix: "": policy: "write"
namespace_prefix: "": service_prefix: "": policy: "write"

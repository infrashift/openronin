// An example policy for the role "default-gateways" (ADR-0052). A server
// logs in with the identity of a gateway of a job in the OpenRonin namespace
// "default". The token gets this role and writes the configuration entry of
// the gateway. OpenMiso uses the mesh rule only for a token in the OpenMiso
// namespace "default", and the rule applies to all the namespaces.
mesh: "write"

// An example policy for the role "default-gateways" (ADR-0052). A server
// logs in with the identity of a gateway of a job in the OpenRonin namespace
// "default". The token gets this role and a service identity for the
// gateway. A terminating gateway gets the certificates of each linked
// service, so OpenMiso needs service:write on each linked service (OpenMiso
// ADR-0037). List only the services that the jobs can link.
service: "llm": policy: "write"

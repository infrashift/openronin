# Agent configuration

The `ronin agent` command reads its settings only from CUE or JSON files
([ADR-0021](../.okfw/decisions/adr-0021-agent-configuration-comes-only-from-cue-files--01a26080d68b.md)).
No flag and no environment variable changes a setting.

## Flags

| Flag | Function |
|---|---|
| `-config=<path>` | A CUE or JSON file, or a directory. You can give it more than one time. |
| `-t <key>=<value>` | Sets a field that has the attribute `@tag(key)` in a file. |
| `-dev` | Development mode: a server and a client on 127.0.0.1. |
| `-dev-connect` | Development mode with the service mesh of OpenMiso. It needs root and the `miso` command. |
| `-validate` | Prints the configuration as JSON, without the secrets, and stops. |

`ronin config validate <path>...` does the same checks without an agent. It
also accepts `-t`.

## Field names

A field name is the Go name of the field, with the same case. It is the same
name that `/v1/agent/self` shows. Some examples:

| HCL of Nomad 1.6.1 | CUE of OpenRonin |
|---|---|
| `data_dir = "/opt/ronin"` | `DataDir: "/opt/ronin"` |
| `name = "node1"` | `NodeName: "node1"` |
| `advertise { rpc = "10.0.0.1" }` | `AdvertiseAddrs: RPC: "10.0.0.1"` |
| `server { encrypt = "..." }` | `Server: EncryptKey: "..."` |
| `client { template { ... } }` | `Client: TemplateConfig: {...}` |
| `tls { http = true }` | `TLSConfig: EnableHTTP: true` |
| `plugin "raw_exec" { config { enabled = true } }` | `Plugins: [{Name: "raw_exec", Config: enabled: true}]` |
| `gc_interval = "5m"` | `GCInterval: 5 * time.Minute` |

A field with the type `time.Duration` is a count of nanoseconds. In CUE,
import `time` and multiply, for example `30 * time.Second`. In JSON, write
the number. Some older fields keep the type string, for example
`Client: MaxKillTimeout: "30s"`. The agent refuses a field name that it does
not know, so a wrong name or an HCL name gives an error.

The error shows each problem of all the files at one time, with the file, the
line and the column:

```
Error loading the configuration: 3 problems:
agent.cue:1:1: unknown field "data_dir"; use "DataDir"
agent.cue:2:1: Client is null; remove the field to use the default
agent.cue:3:8: Ports.HTTP must be an integer, not string
```

When the text of a file is not CUE or JSON, the error shows only the faults of
the syntax.

`ronin agent -dev -validate` prints each field with its default value.

## More than one file

The agent unifies all the files. The order of the files has no effect:

- A value in a file replaces the default value. This is also true for
  `false`, `0` and `""`. The HCL merge of Nomad 1.6.1 ignored these values
  for most fields.
- Two files that give the same value to a field are correct.
- Two files that give different values to a field are an error. The error
  shows the position in each file.
- A list is one value. Put all the plugins, host volumes and host networks
  of a node in one file.

In a directory, the agent reads the files with the extension `.cue` or
`.json` in name order. It ignores the other files, the subdirectories and
the temporary files of editors.

## Tags

A tag lets one file serve many nodes. The file declares the tag, and the
`-t` flag gives the value:

```cue
NodeName: string @tag(node)
Client: {
	Enabled:  true
	NodePool: *"default" | string @tag(pool)
}
```

```sh
ronin agent -config /etc/ronin.d -t node=web-1 -t pool=gpu
```

A field with a default (`*"default" | string`) does not need the tag. A field
without a default needs it. A `-t` value that no file declares is an error.
For a number or a boolean, give the type: `@tag(port,type=int)`.

## Tokens

Put each token in a file that only the agent can read, and give the path:

```cue
Miso: TokenFile:           "/etc/ronin.d/miso-token"
ACL: ReplicationTokenFile: "/etc/ronin.d/replication-token"
```

The agent reads each file at start and at each reload. It removes the white
space at the start and at the end of the token. A file can also set the
token itself, for example `Miso: Token: "..."`, but not both the token and
its file. The agent has no Vault token (ADR-0039). `-validate` and `/v1/agent/self` show `<redacted>` in place of a
token.

## Ceph RBD volumes

A client with a `Ceph` block can prepare the `rbd` volumes of a job
(ADR-0023):

```cue
Client: Ceph: {
	User:        "ronin"
	KeyringFile: "/etc/ceph/ceph.client.ronin.keyring"
	// The defaults:
	// RBDPath:    "/usr/bin/rbd"
	// ConfigFile: "/etc/ceph/ceph.conf"
}
```

- `User` is the Ceph user without the `client.` prefix. Give it the Ceph
  capabilities `mon 'profile rbd'` and `osd 'profile rbd pool=<pool>'`.
- The `rbd` tool reads the keyring file. The key does not go on a command
  line. Other users must not be able to read the file: use mode `0600` or
  `0640`.
- The key of the user must have the type `aes`. The `rbd` kernel module
  of Linux 6.17 cannot use the type `aes256k`, which Ceph 19.2.7 makes by
  default. With such a key, the map fails with `rbd: failed to add secret`
  and `(524) Unknown error 524`. On the cluster, add `aes` to the mon map
  setting `auth_allowed_ciphers`, set `auth_preferred_cipher` to `aes`, and
  then make the key. `scripts/ceph-e2e-bootstrap.sh` shows the commands.
- `ConfigFile` names the monitors, for example with `mon_host`.
- Load the `rbd` kernel module at boot, for example with
  `/etc/modules-load.d/rbd.conf`.

The agent checks the files at start and at each reload. When the `rbd` tool
runs and the kernel has the `rbd` module, the node gets the attribute
`ceph.rbd.version`. A reload can add, change or remove the `Ceph` block.

## Dynamic host volumes

The client keeps the [dynamic host volumes](host-volumes.md) in one directory
(ADR-0049):

```cue
Client: DynamicVolumes: {
	// The default is "host_volumes" in DataDir.
	Dir: "/srv/ronin-volumes"
	RegisterPaths: ["/srv/databases"]
}
```

- `Dir` is an absolute path. Do not change it while the node has volumes: the
  client then does not find their data.
- `RegisterPaths` has the directories that a registered volume can be in. The
  client follows symbolic links before it compares the paths. The default is
  empty: then the client refuses each `volume register` for this node.
- The two settings need a new start of the agent.
- A static volume in `Client.HostVolumes` and a dynamic volume cannot have the
  same name on one node. The agent does not start with such a configuration,
  and a reload keeps the current volumes.

## Vault and OpenBao login with a workload identity

A task logs in to Vault or OpenBao with the JWT of a workload identity
(ADR-0038). The servers have no Vault token (ADR-0039).

```cue
import "time"

Vault: {
	Enabled: true
	Addr:    "https://bao.example.com:8200"
	// Optional. The defaults are the audience "openbao" and 1 hour.
	DefaultIdentity: {
		Audience: ["openbao"]
		TTL:      30 * time.Minute
	}
	// The default:
	// JWTAuthPath: "jwt-ronin"
}
```

- Set `Enabled` on the servers. The servers give each task with a `Vault`
  block the named identity `vault_default`, with the audience and the TTL of
  `DefaultIdentity`.
- Set `Enabled`, `Addr` and `JWTAuthPath` on the clients. A client logs in at
  `auth/<JWTAuthPath>/login` with the role of the `Vault` block of the task.
- The agent refuses the settings of the token flow of Nomad 1.6.1: `Token`,
  `TokenFile`, `Role`, `TaskTokenTTL` and `AllowUnauthenticated`.

Configure the `jwt` auth method in Vault or OpenBao:

```
bao auth enable -path=jwt-ronin jwt
bao write auth/jwt-ronin/config \
    jwks_url=https://ronin.example.com:4646/.well-known/jwks.json \
    jwt_supported_algs=EdDSA
bao write auth/jwt-ronin/role/web role_type=jwt \
    bound_audiences=openbao user_claim=nomad_job_id \
    bound_claims=nomad_namespace=default token_policies=web token_ttl=1h
```

Vault and OpenBao must reach the key set URL of an agent. See
`docs/workload-identity.md`.

## OpenMiso login with a workload identity

The tasks with the identity `miso_default` and the services log in to
OpenMiso with the JWT of a workload identity (ADR-0046, ADR-0050). See
`docs/workload-identity.md`.

```cue
import "time"

Miso: {
	Addr:      "127.0.0.1:8500"
	TokenFile: "/etc/ronin/miso-token"
	// Optional, for the servers. The defaults are the audience "openmiso"
	// and 1 hour.
	DefaultIdentity: {
		Audience: ["openmiso"]
		TTL:      30 * time.Minute
	}
	// Optional, for the clients. The default:
	// JWTAuthMethod: "jwt-ronin"
	// Optional, for the servers: the login of the gateway entries
	// (ADR-0052). The defaults:
	// GatewayAuthMethod: "jwt-ronin-gateways"
	// GatewayIdentity: {Audience: ["openmiso-gateways"], TTL: 5 * time.Minute}
}
```

The servers make no OpenMiso tokens and do not read the ACLs of OpenMiso. The
agent refuses `AllowUnauthenticated`, and `ronin job run` has no
`-miso-token` option (ADR-0050).

A client logs in when it has an OpenMiso token, because that shows that
OpenMiso uses ACLs. The login itself does not use this token.

The agent registers each service and its checks with the token of the
service. The agent uses its own token to read its OpenMiso agent, to
deregister the services and to update the TTL checks. It also uses it to
remove the services of the allocations that it does not know. The templates of a task never use the
token of the agent. Give the token this policy (`dev/miso/agent-policy.cue`):

```cue
agent_prefix: "": policy: "read"
node_prefix: "": policy: "read"
service_prefix: "": policy: "write"
namespace_prefix: "": service_prefix: "": policy: "write"
```

Use OpenMiso commit `0d6670a` or later. In older builds, the top-level
`node_prefix` rule did not apply to a service in another namespace. Then the
health results of the service were empty, and its sidecars got no endpoints.

Put the configuration of the auth method in `jwt-config.json`:

```json
{
  "JWKSURL": "https://ronin.example.com:4646/.well-known/jwks.json",
  "JWTSupportedAlgs": ["EdDSA"],
  "BoundAudiences": ["openmiso"],
  "ClaimMappings": {
    "miso_service": "miso_service",
    "miso_namespace": "miso_namespace",
    "nomad_namespace": "nomad_namespace"
  }
}
```

Then make the auth method and two binding rules:

```
miso acl auth-method create -type=jwt -name=jwt-ronin \
    -max-token-ttl=1h -config=@jwt-config.json \
    -namespace-rule-selector='' \
    -namespace-rule-bind-namespace='${value.miso_namespace}'
miso acl binding-rule create -method=jwt-ronin -bind-type=service \
    -bind-name='${value.miso_service}' \
    -selector='value.nomad_namespace == "default" and value.miso_service != ""'
miso acl binding-rule create -method=jwt-ronin -bind-type=role \
    -bind-name='${value.nomad_namespace}-tasks' \
    -selector='value.nomad_namespace == "default" and value.miso_service == ""'
```

- The first rule gives a service identity to a Connect task and to a service.
  Their tokens have the claim `miso_service`.
- The second rule gives a role to each other task with `miso_default`. Its
  token has no `miso_service`, and OpenMiso then uses an empty value. The two
  selectors do not match the same token.
- Make the role in each OpenMiso namespace that the tasks use. For example,
  for the tasks in the OpenRonin namespace `default` that read the keys under
  `team-a/`:

```
miso acl policy create -name default-tasks -rules @task-policy.cue
miso acl role create -name default-tasks -policy-name default-tasks
```

```cue
key_prefix: "team-a/": policy: "read"
service_prefix: "": policy: "read"
node_prefix: "": policy: "read"
```

- When the role does not exist, the binding rule gives nothing, and OpenMiso
  refuses the login. Then the task fails.

- Make the auth method in the OpenMiso namespace `default`. Only such a method
  can have namespace rules. The rule puts the token in the OpenMiso namespace
  of the task group.
- OpenMiso reads the key set URL when you make the method. So an OpenRonin
  agent must run, and OpenMiso must reach it.
- The selector limits the jobs that can use the rule. Without a selector, each
  job can get a token for each service name.
- `-max-token-ttl` gives the life of a token. The client refreshes each token
  before it expires, so a task keeps its token. When a node stops for good,
  nothing refreshes its tokens, and they expire after this time. Without the
  flag, they do not expire.
- The two `-namespace-rule` flags make one namespace rule. The empty selector
  matches each login. Use OpenMiso commit `8c4a44d` or later for these flags.
- `dev/miso` has a dev configuration with these files.

## Gateway configuration entries

When a job has an `ingress-gateway` or a `terminating-gateway` service, a
server writes the configuration entry of the gateway in OpenMiso at each
`Job.Register`. When the server cannot write the entry, it refuses the job,
because a gateway without its entry does not work (ADR-0052). OpenMiso
requires `mesh:write` for these entries, or from v0.4.0 the service rights
below.

The agent token needs no `mesh:write`. When the server has an OpenMiso
token, it does not write the entry with it. It signs an identity for the
gateway, and logs in to the auth method `GatewayAuthMethod` with it. It
writes the entry with the token of the login, and then logs the token out. Without an
OpenMiso token, the server writes the entry without a token.

The JWT of the identity has these claims:

| Claim | Value |
|---|---|
| `nomad_namespace` | The OpenRonin namespace of the job. |
| `nomad_job_id` | The ID of the job, or of its parent job. |
| `miso_gateway` | The name of the gateway service. |
| `miso_gateway_kind` | `ingress-gateway` or `terminating-gateway`. |
| `miso_namespace` | The OpenMiso namespace of the group. Empty means `default`. |

The subject is `<region>:<namespace>:<job>:<group>:<service>:miso_gateway`.
A task cannot use the identity name `miso_gateway`.

Put the configuration of the auth method in `jwt-gateway-config.json`:

```json
{
  "JWKSURL": "https://ronin.example.com:4646/.well-known/jwks.json",
  "JWTSupportedAlgs": ["EdDSA"],
  "BoundAudiences": ["openmiso-gateways"],
  "ClaimMappings": {
    "nomad_namespace": "nomad_namespace",
    "nomad_job_id": "nomad_job_id",
    "miso_gateway": "miso_gateway",
    "miso_gateway_kind": "miso_gateway_kind",
    "miso_namespace": "miso_namespace"
  }
}
```

Then make the auth method, two binding rules and a role. This setup needs
OpenMiso v0.4.0 or later (OpenMiso ADR-0037):

```
miso acl auth-method create -type=jwt -name=jwt-ronin-gateways \
    -max-token-ttl=5m -config=@jwt-gateway-config.json \
    -namespace-rule-selector='' \
    -namespace-rule-bind-namespace='${value.miso_namespace}'
miso acl binding-rule create -method=jwt-ronin-gateways -bind-type=service \
    -bind-name='${value.miso_gateway}' \
    -selector='value.nomad_namespace == "default"'
miso acl binding-rule create -method=jwt-ronin-gateways -bind-type=role \
    -bind-name='${value.nomad_namespace}-gateways' \
    -selector='value.nomad_namespace == "default"'
miso acl policy create -name default-gateways -rules @gateway-policy.cue
miso acl role create -name default-gateways -policy-name default-gateways
```

```cue
service: "llm": policy: "write"
```

- The token needs no `mesh:write`. OpenMiso allows the write of a gateway
  entry with `service:write` on the gateway. A `terminating-gateway` entry
  also needs `service:write` on each linked service. An `ingress-gateway`
  entry also needs `service:read` on each service of its listeners. A
  wildcard service (`*`) still needs `mesh:write`.
- The service rule gives the token a service identity for the gateway. It
  gives `service:write` on the gateway and `service:read` on all the
  services. So an `ingress-gateway` needs only this rule.
- The role gives `service:write` on the services that the
  `terminating-gateway` entries link. Such a gateway gets the
  certificates of each linked service. So list only the services that the
  jobs of the namespace can link. Make the role in each OpenMiso namespace
  that the gateways use. When a link has no right, OpenMiso refuses the
  write, and the error names the service.
- The namespace rule puts the token in the OpenMiso namespace of the group.
- Use an audience that the auth method of the tasks does not accept. Then a
  task cannot log in to this method, and a gateway cannot log in to the
  method of the tasks.
- When no binding rule matches, OpenMiso refuses the login, and the error of
  `ronin job run` names the auth method.
- The server logs out each token after the write. `-max-token-ttl` limits
  the life of a token that a logout did not delete.

With an OpenMiso older than v0.4.0, a gateway entry needs `mesh:write`. Then
make the auth method without the namespace rule, use only the role rule, and
give the role in the namespace `default` the policy `mesh: "write"`. OpenMiso
uses the `mesh` rule only for a token in the namespace `default`. The rule
applies to all the gateways in all the namespaces, so each selected job can
change each gateway.

## Audit log

The `Audit` block writes a JSON line for each stage of each HTTP request
(ADR-0041):

```cue
import "time"

Audit: {
	Enabled: true
	Sinks: [{
		Name: "file"
		Path: "/var/log/ronin/audit.log"
		// The defaults:
		// Type:              "file"
		// Format:            "json"
		// DeliveryGuarantee: "enforced"
		// Mode:              "0600"
		// RotateDuration:    24 * time.Hour
		RotateBytes:    100 * 1024 * 1024
		RotateMaxFiles: 30
	}]
	Filters: [{
		Name:      "health"
		Endpoints: ["/v1/agent/health", "/v1/metrics"]
		// An empty list matches all values:
		// Stages:     ["OperationReceived", "OperationComplete"]
		// Operations: ["GET"]
	}]
}
```

- Each request gives two events with the same request ID. The
  `OperationReceived` event comes before the handler runs. The
  `OperationComplete` event has the status code.
- An event has the method, the path without the query, the namespace, the
  remote address and the user agent.
- When ACLs are on, the `auth` part names the caller. For an ACL token, it
  has the accessor ID, the name, the type, the policies and the roles. For a
  workload identity, it has the claims. When the token does not resolve,
  the `auth` part has an error.
- An event never has a token, a JWT, a request body or a response body.
- With `enforced`, a failed write gives status 500. When the received event
  fails, the handler does not run. With `best-effort`, the agent logs the
  failure and the request continues.
- A filter removes an event that matches each of its lists. A `*` matches
  all values. An endpoint with a `*` at the end matches each path with that
  prefix. The `/debug/pprof` paths of `EnableDebug` do not go to the audit
  log.
- With `Enabled` and no sink, the agent writes `<DataDir>/audit/audit.log`
  with the defaults.
- `Mode` is an octal file mode. The agent must be able to read and write
  the file, and other users must not be able to write it.

The agent checks the block at start and at each reload. A reload applies the
new sinks and filters. A reload without an `Audit` block stops the audit
log. On `SIGHUP`, the agent also closes the files and opens them again, so a
log rotation tool can move them.

## Non-voting servers

A server with `NonVotingServer` is a non-voter of the Raft cluster
(ADR-0042):

```cue
Server: {
	Enabled:         true
	NonVotingServer: true
}
```

- The server has a full copy of the Raft log. It answers stale reads and
  runs scheduler workers.
- The server has no vote. It cannot become the leader, and it does not
  change the quorum or the failure tolerance.
- Autopilot does not promote a non-voting server. When a voter starts again
  with `NonVotingServer`, autopilot demotes it. Autopilot does not demote
  the leader, and it keeps at least `MinQuorum` voters.
- `BootstrapExpect` counts only the voters. A non-voting server can have
  the same `BootstrapExpect` value as the voters.
- `operator raft list-peers` shows the server with `Voter` set to false.

OpenRonin has no redundancy zones and no automated upgrades. The agent
refuses the settings `Server.RedundancyZone`, `Server.UpgradeVersion` and
the `Autopilot` settings `EnableRedundancyZones`, `DisableUpgradeMigration`
and `EnableCustomUpgrades`. The error gives the name of the setting.

## Environment

The agent does not read `VAULT_TOKEN`, `VAULT_NAMESPACE`, or the `MISO_*`
variables. At start, the agent removes each `MISO_*` variable from its
environment and logs a warning with the names. The templates of a task also do
not read them, and do not read the `BAO_*` variables and the token file of the
operator (`~/.vault-token`).

As a result, the tasks do not get `MISO_*` from the agent. A `raw_exec` or `exec`
task that needs a `MISO_*` variable must set it in its `Env` block. The
Envoy bootstrap command gets its OpenMiso settings only from the `Miso`
block of the agent files.

## Expiry of the TLS certificates

An agent with `TLSConfig: EnableHTTP` or `TLSConfig: EnableRPC` writes two
gauges. A server and a client both write them. Use them for an alert.

| Metric | Prometheus name | Value |
|---|---|---|
| `ronin.agent.tls.cert.expiration_seconds` | `ronin_agent_tls_cert_expiration_seconds` | The seconds until the certificate of the agent expires |
| `ronin.agent.tls.ca.expiration_seconds` | `ronin_agent_tls_ca_expiration_seconds` | The seconds until the CA of the agent expires |

- A value is negative after the expiry time.
- The values are for the files that the agent loaded. When a tool renews a
  file, the value does not change until the agent gets a `SIGHUP`.
- When the CA file has more than one certificate, the value is for the
  certificate that expires first. Remove an old CA from the file when no agent
  uses it.
- An agent without TLS does not write the gauges.

## Reload

On `SIGHUP`, the agent reads the same paths with the same tags again. A
reload and a new start give the same configuration.

A client applies the `Client.HostVolumes` of the reloaded files and sends a
node update to the servers. As a result, you can add a CephFS or NFS mount as a host
volume while the agent runs. Each path must exist. If a path does not exist,
the client keeps its current host volumes and logs an error. The allocations
that run keep their mounts: the change has an effect only on where the
scheduler puts new allocations. A reload does not change the dynamic volumes.

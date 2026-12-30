# Changelog

> [!IMPORTANT]
> **OpenRonin is a hard fork of HashiCorp Nomad 1.6.1.**
>
> Nomad 1.6.1 (commit `515895c`, 21 July 2023) is the last Nomad release
> under the open-source Mozilla Public License 2.0 (MPL-2.0). OpenRonin
> starts from that release. OpenRonin does not merge changes from HashiCorp,
> and OpenRonin is also licensed under MPL-2.0.
>
> OpenRonin makes large changes that are not compatible with Nomad. So the
> version numbers start again at 0.1.0. OpenRonin 0.1.0 is not a newer
> version of Nomad 1.6.1.
>
> OpenRonin is not a HashiCorp product. HashiCorp does not support it.
> "Nomad" and "HashiCorp" are trademarks of HashiCorp, Inc.

This file records each change to OpenRonin that a user can see. The format
obeys [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/).

Each release has two version numbers:

- **SemVer** ([SemVer 2.0.0](https://semver.org/spec/v2.0.0.html)), for
  example `0.1.0`. The Go modules and the git tag `v0.1.0` use it. Before
  1.0.0, a minor release can break the API.
- **CalVer**, in the form `YYYYMM.N`, for example `202612.1`. `YYYYMM` is the
  year and the month of the release, in UTC. `N` starts at 1 in each month and
  increases by 1 for each release in that month. The git tag `202612.1` uses
  it. `zmake calver` prints the next number.

A release heading shows the two numbers as one SemVer string with build
metadata, for example `0.1.0+202612.1`. `ronin version` shows the same string.

The changes in Nomad 1.6.1 and in older Nomad releases are in
[CHANGELOG-HashiCorp-Nomad-1.6.1.md](CHANGELOG-HashiCorp-Nomad-1.6.1.md).
HashiCorp wrote that file. OpenRonin keeps it as an archive and does not
change it.

## [Unreleased]

## [0.5.0+202612.17] - 2026-12-30

### Added

- The task driver `firecracker` runs a task as a small VM. Each VM has its own
  user, a private root directory and no network. The driver is off by default.
  See [Firecracker driver](docs/firecracker.md) (ADR-0056).

### Security

- The `qemu` driver always starts the QEMU program of the host, and QEMU gets
  no environment variable of the task. Before this fix, a job could run its own
  code as the user of the agent, which is usually root. It could put a program
  in its task directory, for example with an artifact at
  `local/usr/bin/qemu-system-x86_64`. It could also set `LD_PRELOAD`. The fault
  is also in Nomad 1.6.1. The plugin option `args_allowlist` is still empty by
  default. Then a job can give QEMU each argument, also one that opens a file
  of the host. Set `args_allowlist` on a node that runs jobs that you do not trust.
- Podman driver: with rootful Podman, a task can use only `auto` and
  `auto:size=<number>` for `userns`. Each other value now needs
  `allow_privileged = true`. Before this fix, `ns:/proc/1/ns/user` and
  `auto:uidmapping=0:0:1` could give the container the root user of the host.
  `container:<name>` could join the user namespace of a different task.

### Fixed

- The stop of a `raw_exec` or `qemu` task cannot send a signal to a new
  process that got the ID of the old process.

## [0.4.10+202612.16] - 2026-12-25

### Security

- With ACLs on, the server gives no access to a request that has no identity.
  Before, an endpoint that forgot one check gave full access, as in the snapshot
  fault that 0.4.9 fixed. A search of the server code found no other such
  endpoint.

### Fixed

- The `raw_exec`, `exec` and `qemu` drivers stop all the processes of a task.
  Before, the agent sometimes thought that the helper process of the task had
  stopped. Then it did not stop the task, and its processes continued to run.
  A busy agent did this more often. OpenRonin 0.1.0 to 0.4.9 have this fault.
- The agent does not send a stop signal to the helper process of a different
  task after it stops a helper two times.
- The node drainer runs one event loop after a server becomes leader again.
  Before, an old loop could continue, and two loops did the drains.

## [0.4.9+202612.15] - 2026-12-25

### Security

- The server refuses a snapshot save or restore when it cannot authenticate the
  token. Before, a malformed or expired token gave full access to these two
  operations on the RPC port. A caller could read or replace all the cluster
  state. With mTLS, the caller also needed a certificate from the CA of the
  cluster. The HTTP API stopped at the first error, and tests did not find a
  leak there. If other hosts can get to the RPC port, update soon.

### Fixed

- `ronin operator snapshot restore` shows the error of the server when the
  server refuses the snapshot. Before, it could show "closed pipe".
- A snapshot restore stops with an error when the leader does not answer in one
  minute. Before, the request did not end.

## [0.4.8+202612.14] - 2026-12-25

### Fixed

- `ronin alloc exec` shows the error of the server, for example "Unknown
  allocation". Before, it sometimes showed "unexpected EOF". It could also lose
  the last output and the exit code of a command.

## [0.4.7+202612.13] - 2026-12-25

### Fixed

- The tests of the periodic dispatcher have no race. This release has no change
  that a user can see. The programs work as in 0.4.6.

## [0.4.6+202612.12] - 2026-12-25

### Fixed

- A sysbatch job starts again on each node when you stop it and then run it
  again with no change to its tasks. Before, a node that had an allocation of
  the job got no new one. `ronin job plan` showed the same result.

## [0.4.5+202612.11] - 2026-12-25

### Changed

- When a job stops, its failed allocations also get the desired status `stop`.
  Before, they kept the desired status `run`.

### Fixed

- A service job that failed starts again when you stop or purge it and then
  register it again. Before, a failed allocation of the old job kept its
  place. So the new job got no allocation and no error, or it waited for the
  reschedule delay of the old job. `ronin job plan` showed the same result.
- A sysbatch job starts again when you purge it and then register it again.

## [0.4.4+202612.10] - 2026-12-23

### Fixed

- `ronin alloc exec` gives the end of stdin to a task of the Podman driver.
  Before, a command that reads all its input did not stop, for example
  `echo hello | ronin alloc exec <alloc> sh -c 'cat > /tmp/t'`.

## [0.4.3+202612.9] - 2026-12-23

### Added

- Each agent with TLS exports two metrics: the time in seconds until its TLS
  certificate expires, and the time until its CA expires. The names are
  `ronin.agent.tls.cert.expiration_seconds` and
  `ronin.agent.tls.ca.expiration_seconds`. In Prometheus, they are
  `ronin_agent_tls_cert_expiration_seconds` and
  `ronin_agent_tls_ca_expiration_seconds`.

## [0.4.2+202612.8] - 2026-12-23

### Fixed

- A new intention takes effect immediately on an open HTTP connection between
  two sidecars (ADR-0055). With Envoy 1.40, a caller without access could keep
  its access for up to 10 minutes. OpenRonin now starts each Envoy sidecar and
  gateway with `--drain-strategy immediate`. A job gets the option when you
  run its job file again, and this replaces its allocations. A job that
  sets `args` in `SidecarTask: Config` must include the option.

## [0.4.1+202612.7] - 2026-12-22

### Changed

- A task in a group network (`bridge` or `cni/<name>`) can listen on a port
  below 1024, for example port 22 (ADR-0054). The agent sets
  `net.ipv4.ip_unprivileged_port_start` to 0 in the network namespace of the
  group. Before, a container in its own user namespace could not bind such a
  port.

### Fixed

- Use OpenMiso v0.4.1 or later. With it, an agent can deregister a service
  in a namespace other than `default` with its node identity. With OpenMiso
  v0.4.0, such a service can stay in the catalog with the status `passing`
  after its allocation stops (OpenMiso ADR-0024). The tests use v0.4.1.
- When a postrun hook of an allocation fails, the next hooks still run.
  Before, a failed teardown of the network stopped the logout of the
  OpenMiso tokens of the services.
- The agent closes the file of a new group network namespace. Before, the
  open file could make the teardown of the network fail with "device or
  resource busy".

## [0.4.0+202612.6] - 2026-12-22

### Changed

- The HTTP API refuses a request body that has an unknown field, with the
  status 400 and the name of the field (ADR-0053). Before, the agent ignored
  the field. Now a misspelled field gives an error. A Nomad name in place of
  the OpenRonin name also gives an error. This applies to each endpoint. A
  client must not send a field that the API does not have.
- The `api` client no longer sends an empty `SecretID` in a write request.
  It also no longer sends the query options of a search in the body. The
  server reads the query options from the URL (ADR-0053).

## [0.3.2+202612.5] - 2026-12-22

### Changed

- The gateway token needs no `mesh:write` with OpenMiso v0.4.0 or later
  (ADR-0052, OpenMiso ADR-0037). In the documents and `dev/miso`, the auth
  method `jwt-ronin-gateways` now has a namespace rule and a service binding
  rule for the gateway. Its role has `service:write` on the linked services
  only. The setup with `mesh:write` still works with older OpenMiso
  releases. The error of a refused gateway login no longer says that the
  role needs `mesh:write`.
- The tests use OpenMiso v0.4.0.

## [0.3.1+202612.4] - 2026-12-22

### Added

- The server settings `Miso.GatewayAuthMethod` (default `jwt-ronin-gateways`)
  and `Miso.GatewayIdentity` (default audience `openmiso-gateways`, TTL 5
  minutes) (ADR-0052). A task cannot use the identity name `miso_gateway`.

### Fixed

- OpenRonin no longer refuses a job with an `ingress-gateway` or a
  `terminating-gateway` service with `lacks permission mesh:write` when the
  agent token has the documented policy (ADR-0052). With an OpenMiso token,
  the server now writes the gateway entry with a login token, not with its
  agent token. It logs in with the identity `miso_gateway` at the auth
  method `jwt-ronin-gateways`. The
  operator must make this auth method, a binding rule and a role with
  `mesh:write`. See "Gateway configuration entries" in
  `docs/agent-configuration.md`. The error of a failed write now names the
  gateway, its OpenMiso namespace and the auth method.

## [0.3.0+202612.3] - 2026-12-22

### Added

- A task that declares the identity `miso_default` gets an OpenMiso token of
  its own in `secrets/miso_token`, and its templates use it (ADR-0050). See
  `docs/workload-identity.md`.
- The client registers each service and its checks with an OpenMiso token of
  the service. It logs in with the reserved identity `miso_service`, which the
  servers sign for each service of the allocation.
- Before an OpenMiso token of a task or a service expires, the client
  refreshes it with a new JWT (ADR-0051). The token keeps its secret. So a
  Connect task does not restart for a new token, and a service does not
  register again. When OpenMiso refuses the refresh, the client logs in again,
  as before. The refresh needs OpenMiso v0.3.0 or later.

### Changed

- The example and the documents use a `MaxTokenTTL` of 1 hour, not 30 days.
  So the tokens of a lost node expire after 1 hour.
- OpenRonin needs OpenMiso v0.3.0 (`0.3.0+202612.4`) or later. The tests use
  OpenMiso v0.3.0 and Miso Template v0.1.0 (`0.1.0+202612.1`).
- **Not compatible:** the templates never use the OpenMiso token of the client agent
  (ADR-0050). A task without `miso_default` sends no token to OpenMiso. Add
  `Identities: [{Name: "miso_default"}]` to each task with templates that read
  OpenMiso, and give the tokens a role with a binding rule. See
  `docs/agent-configuration.md`.
- The tokens of a Miso identity always have the claims `miso_service` and
  `miso_namespace`, also with an empty value. So a selector of a binding rule
  can use `value.miso_service == ""`.

### Removed

- **Not compatible:** the job field `MisoToken` and the `-miso-token` option of
  `ronin job run` and `ronin job revert` are gone (ADR-0050). The agent
  setting `Miso: AllowUnauthenticated` and the check of the OpenMiso token of
  the user in the servers are also gone. A job file or an agent file with one of these
  names gives `unknown field`.

## [0.2.0+202612.2] - 2026-12-21

### Added

- An ACL policy can have an `rbd_volume` rule for the Ceph RBD images that
  match a name, for example `rbd_volume: "rbd/pg-*": policy: "write"`
  (ADR-0048). Upgrade all the servers before you write such a policy: a
  server of v0.1.0 refuses the key.
- Dynamic host volumes (ADR-0049). `ronin volume create` makes a directory or
  an image of a fixed size on a node, and `ronin volume register` uses a
  directory that exists. See `docs/host-volumes.md`. Upgrade all the servers
  before you make a volume.
- A volume request can have `Sticky: true`. Then each new allocation gets the
  same dynamic host volume.
- The agent setting `Client.DynamicVolumes` has the directory of the volumes
  and the paths that a user can register.
- The ACL capabilities `host-volume-read`, `host-volume-create`,
  `host-volume-delete` and `host-volume-register`. The policy level `read` has
  the first one. The level `write` has the first three.
- `ronin node status -verbose` shows the ID of each dynamic host volume.

### Changed

- An error in a CUE or JSON file shows all the problems at one time, with their
  positions. This applies to the agent configuration, the job files and the
  spec files. Before, the command stopped at the first unknown field. An error
  about a wrong type or a null value had no position. The error for an HCL name
  such as `data_dir` also shows the correct name.
- The tests use OpenMiso v0.2.0 (`0.2.0+202612.3`) and Miso Template v0.1.0
  (`0.1.0+202612.1`).

### Fixed

- With ACLs on, a job can use an `rbd` volume. Before, the server refused
  each such job with "Permission denied", also with a management token. A
  token that is not a management token needs an `rbd_volume` rule (ADR-0048).
- The `exec` driver starts its tasks again. In v0.1.0, each `exec` task on a
  host with cgroup v2 failed with "cgroup manager is not configured to set
  device rules".
- A warning of the `rbd` tool no longer stops an `rbd` volume. Before, the
  client read the warnings as part of the data. So each `rbd` volume failed on
  a node that has its Ceph configuration at a path that is not
  `/etc/ceph/ceph.conf`.

## [0.1.0+202612.1] - 2026-12-19

### Added

- `dev/miso` has an OpenMiso dev configuration with ACLs (ADR-0046). It
  also has the `jwt` auth method for the login of the Connect tasks, and the
  policy of the OpenMiso token of an agent. `sudo scripts/podman-e2e-run.sh` also runs
  the Connect check with the ACLs of OpenMiso on. It checks the login, the
  intentions, the new login before the token expires, and the logout.
- `zmake podman-e2e-prepare` and `sudo scripts/podman-e2e-run.sh` run the
  root checks of the Podman driver: automatic user namespaces, ID-mapped
  mounts, bridge networks and Connect sidecars with OpenMiso (ADR-0024).
- `docs/podman.md` tells you how to prepare a node for Podman tasks. The
  SELinux module `openronin-connect.cil` in the release archive lets Connect
  sidecars use the OpenMiso socket of the agent.
- `scripts/ceph-e2e-cluster.sh` starts a one-node Ceph test cluster in a
  rootless container. `sudo scripts/ceph-e2e-run.sh` runs the test of the
  kernel RBD client against it (ADR-0023, step 7).
- `ronin operator rbd claims` lists the Ceph RBD claims and shows the
  orphaned claims. `ronin operator rbd fence` marks an orphaned claim lost,
  so the next allocation on the image can start (ADR-0045). The HTTP routes
  are `/v1/operator/rbd/claims` and `/v1/operator/rbd/fence`.
- CUE admission policies (ADR-0044). When a user registers or plans a job,
  the servers unify the CUE text of each policy of the job namespace with
  `{"Job": <job>}`. A `mandatory` policy refuses a job with a conflict or a
  field without a value. An `advisory` policy gives a warning. Use
  `ronin admission policy apply`, `delete`, `list`, `inspect` and `init`,
  the `/v1/admission-policy` routes and `Client.AdmissionPolicies()` of the
  API, with a management token. See `docs/admission-policies.md`.
- Resource quotas for each namespace (ADR-0043). A quota limits the CPU,
  the reserved cores, the memory and the maximum memory of the allocations
  of its namespaces. A namespace names its quota in the `Quota` field. The
  scheduler does not place an allocation above the limit. A blocked
  evaluation waits until an allocation stops or the limit changes. The plan
  applier checks the limit again. Use `ronin quota apply`, `delete`, `list`,
  `status`, `inspect` and `init`, the `/v1/quota` routes and
  `Client.Quotas()` of the API. See `docs/quotas.md`.

- A server with `Server.NonVotingServer` stays a non-voter of the Raft
  cluster (ADR-0042). It answers stale reads and runs scheduler workers,
  but it has no vote and cannot become the leader. Autopilot does not
  promote it. When a voter starts again with the setting, autopilot demotes
  it, but not the leader. Redundancy zones and automated upgrades are not
  available, and their settings have no effect.
- The `Audit` agent block writes an audit log of each HTTP request
  (ADR-0041). Each request gives two JSON lines: one when the agent gets it
  and one with the status code. Each line names the caller with the
  accessor ID of the ACL token or the claims of the workload identity. The
  log has no token, no JWT and no body. A sink is a rotated file with the
  `Mode` setting (default `0600`). Its delivery is `enforced` (a failed write
  gives status 500) or `best-effort`. Filters remove events by endpoint,
  stage and method. With `Enabled` and no sink, the agent writes
  `<DataDir>/audit/audit.log`. The agent checks the block at start and at
  each reload.
- A Connect task logs in to OpenMiso with the JWT of a workload identity
  (ADR-0046). The client gets the OpenMiso token, not the servers. The token
  goes to the OpenMiso namespace of the group. OpenMiso deletes it when the task
  stops. Before a token expires, the client gets a new token and restarts the
  task. The optional server setting `Miso.DefaultIdentity` sets the audience
  (default `openmiso`) and the TTL (default 1 hour) of the identity
  `miso_default`. The client setting `Miso.JWTAuthMethod` (default `jwt-ronin`)
  names the auth method. See `docs/agent-configuration.md`. The login needs
  OpenMiso commit `0d6670a` or later. With an older OpenMiso, the sidecars
  in a namespace other than `default` get no endpoints.
- A task logs in to Vault or OpenBao with the JWT of a workload identity
  (ADR-0038). Give the role of the `jwt` auth method in `Vault.Role` of the
  job. The optional server setting `Vault.DefaultIdentity` sets the
  audience (default `openbao`) and the TTL (default 1 hour) of the identity.
  The client setting `Vault.JWTAuthPath` (default `jwt-ronin`) names the
  mount of the `jwt` auth method.
- A task can have named identities in `Identities`, each with a `Name`, an
  `Audience`, a `TTL` and the `Env` and `File` settings. The client gets
  the tokens from the servers with the RPC `Node.SignIdentities`, writes
  them to `secrets/<name>.jwt` and renews them before they expire
  (ADR-0038). OpenRonin does not accept a token with an audience.
- Each agent serves the public keys of the keyring at
  `GET /.well-known/jwks.json` (RFC 7517), without an ACL token. Vault,
  OpenBao and other identity providers use the keys to check a workload
  identity. The API client gets them with `Keyring().PublicKeys` (ADR-0038).
- A `Client.Ceph` block (`User`, `KeyringFile`, `ConfigFile`, `RBDPath`)
  lets a client prepare RBD volumes. The agent checks the files at start and
  at each reload. The keyring file must not be readable by other users. A
  node that can run the `rbd` tool, with the kernel module loaded, gets the
  attribute `ceph.rbd.version` (ADR-0023).
- A job can declare a Ceph RBD volume: `Type: "rbd"` with an `RBD` block
  (`Pool`, `Image`, `Mode`, `FSType`, `MakeFS`). The server checks the
  request (ADR-0023).
- A client prepares the `rbd` volumes of an allocation before its tasks
  start. It waits for the release of other claims, maps the image, makes a
  file system if `MakeFS` is true, and mounts it for the tasks. After the
  tasks stop, it unmounts and unmaps the image and releases its claim
  (ADR-0023). A `qemu` task gets a volume in block mode as a raw drive.
- When the servers mark an allocation lost, its RBD claims become lost
  claims. Before the client of the new allocation maps the image, it
  breaks the old locks on the image. Then Ceph blocklists the old client
  (ADR-0023).
- The servers keep a claim for each allocation on each RBD image (ADR-0023).
  The scheduler places a group with an `rbd` volume only on a node with the
  attribute `ceph.rbd.version`. It does not place the group while another
  allocation that runs writes the image.
- A client agent applies the `Client.HostVolumes` of its files again on a
  reload (`SIGHUP`), and sends the new host volumes to the servers
  (ADR-0023). The allocations that run keep their mounts.
- The `smoke` task (`zmake smoke`) runs the local smoke suite (ADR-0037). It
  tests a dev agent with the CLI, and OIDC and JWT logins with an Ory Hydra
  container. It needs podman.
- The `release` task (`zmake release`) builds the release archives
  `ronin_<version>_linux_amd64.tar.gz` and `ronin_<version>_linux_arm64.tar.gz`
  and a `SHA256SUMS` file (ADR-0025). Each archive holds `ronin`, `ronin-logmon`,
  `ronin-executor`, `LICENSE`, `README.md` and `CHANGELOG.md`. Two builds of the
  same commit give the same archives.
- `docs/install.md` tells how to install an archive and gives an example
  systemd unit.
- Podman driver: the plugin option `default_userns` (default `auto`). With
  rootful Podman, a task without `userns` gets this value (ADR-0024).
- Podman driver: the node attribute `driver.podman.userns_auto`. It is true
  when rootful Podman has ID ranges for the `containers` user.
- Podman driver: the task options `ipc_mode`, `oom_score_adj` and
  `security_opt` (from `nomad-driver-podman` #515, #425 and #382). Some
  values need `allow_privileged = true` (ADR-0020).
- The Podman task driver is part of the agent. OpenRonin imported it from
  `nomad-driver-podman` v0.5.1. Configure it with a `plugin "podman"` block.
- This changelog, with SemVer and CalVer version numbers.
- zmake build tasks. A `Makefile` gives the same result. `zmake help` lists
  the tasks.

### Changed

- The tests use OpenMiso v0.1.0 (`0.1.0+202612.1`). OpenRonin v0.1.0 works
  with this release of OpenMiso.
- The default Connect sidecar and gateway tasks run as user `101`, the
  `envoy` user of the Envoy image (ADR-0024). Set `SidecarTask: User` for an
  image that needs a different user.
- The agent reads its configuration only from CUE or JSON files (ADR-0021).
  A field name is the Go name, for example `DataDir` and
  `Server: Enabled: true`. Two files that give different values to one field
  are an error. The agent has only the flags `-config`, `-dev`,
  `-dev-connect`, `-t` and `-validate`. See `docs/agent-configuration.md`.
- An explicit `false`, `0` or `""` in an agent configuration file now
  replaces the default value. The HCL merge ignored these values for most
  fields.
- `ronin config validate` reads CUE or JSON files and accepts `-t`.
- New agent fields `Miso.TokenFile` and `ACL.ReplicationTokenFile`. The agent
  reads each token file at start and at each reload.
- OpenRonin works only with OpenMiso, and does not work with HashiCorp Consul
  (ADR-0040). The agent and the CLI use the `X-Miso-*` headers, the `MISO_*`
  variables and the command `miso connect envoy`.
- These names change from `Consul` to `Miso` (ADR-0040):
  - The `Miso` block of the agent files and of a task group, and the job fields
    `MisoToken` and `MisoNamespace`.
  - The setting `Client.TemplateConfig.MisoRetry`.
  - The service provider `miso`. It is the default.
  - The node attributes `miso.*` and `unique.miso.name`, and the fingerprinter
    `miso` in the allow and deny lists.
  - The options `-miso-token`, `-miso-namespace` and the `-miso-*` options of
    `ronin operator debug`, and the `miso-*.json` files of its archive.
  - The metrics `ronin.client.miso.*` and `ronin.nomad.miso.*`.
  - The sockets `alloc/tmp/miso_grpc.sock` and `alloc/tmp/miso_http.sock`, and
    the TLS files `secrets/miso_*_file.pem`.
  - The default `Vault.Addr` is `https://vault.service.miso:8200`, because the
    DNS domain of OpenMiso is `miso`.
- When OpenMiso uses ACLs, make a `jwt` auth method and a binding rule for the
  Connect tasks, and then register each Connect job again (ADR-0046). Without
  this, the Connect tasks do not start.
- A job that uses OpenMiso runs on a node with an OpenMiso agent of any version.
  Before, the node needed Consul 1.7.0, 1.8.0 or 1.11.2.
- The agent syncs its services in each OpenMiso namespace that its token can
  read. Before, it did this only with a Consul Enterprise license.
- Miso Template replaces consul-template. The templates of a task use OpenMiso
  and OpenBao.
- The OpenMiso login example uses `miso acl auth-method create` with the
  `-namespace-rule` flags of OpenMiso commit `8c4a44d`, in place of the HTTP
  API. `dev/miso/jwt-config.json` replaces `dev/miso/auth-method.json`.
- The Miso Template runner of a task logs with the logger of the task, in the
  `template_hook.miso_template` logger. Each record has a `component`
  attribute, for example `runner` or `watcher`. Before, the records went to
  the standard Go logger with a level prefix in the text.
- The `MISO_*` environment of the agent does not change the OpenMiso defaults
  of the agent.
- At start, the agent removes each `MISO_*` variable from its environment
  and logs the names. `raw_exec` and `exec` tasks and the Envoy bootstrap
  command do not get these variables from the agent. Set them in the task
  `Env` block or in the agent `Miso` block.
- `/v1/agent/self` shows `Server.EncryptKey` as `<redacted>`, and shows
  `Client.TemplateConfig.Wait` and `WaitBounds`.
- The bind name of an ACL binding rule takes only `${name}` values, for
  example `${value.user}-role` (ADR-0036). `$${` gives the text `${`. A HIL
  expression or function is an error.
- Namespace and node pool spec files are CUE or JSON (ADR-0035). A file has
  a top-level `Namespace` or `NodePool` field with the names of the API JSON.
  `ronin node pool init` writes `pool.cue`.
- ACL policy rules are JSON (ADR-0034). The server refuses HCL rules, an
  unknown key, and a key that occurs two times. `ronin acl policy apply` reads
  a CUE or JSON file and sends JSON. `namespace`, `node_pool` and
  `host_volume` are objects keyed by name, for example
  `{"namespace": {"default": {"policy": "read"}}}`.
- A driver decodes its plugin block and the `config` of a task into its Go
  struct (ADR-0033). An unknown key, or a required key without a value, is an
  error that names the key. A string can give a number or a bool, so
  `"${RONIN_META_port}"` can set a number.
- A `${...}` in a task `config` takes the same names as the other task
  fields, for example `${attr.kernel.name}` and `${meta.rack}`. A name that is
  not known stays as text.
- Job files are CUE or JSON (ADR-0032). A file has a top-level `Job` field
  with the names of the API JSON, for example `TaskGroups` and `MemoryMB`. A
  duration is a number of nanoseconds; a file can import the CUE `time`
  package and write `10 * time.Second`. An unknown field, or a name with a
  different case, is an error.
- `job run`, `job plan` and `job validate` take `-t key=value`. A tag sets a
  field of the job file that has the attribute `@tag(key)`. A tag that the
  file does not declare is an error.
- A job submission stores the tags in `Tags` and the format `cue`. The
  `VariableFlags` and `Variables` fields are gone.
- `job init` writes `example.cue`. `ronin fmt` formats `.cue` files.
- The agent writes its logs with `log/slog` (ADR-0027). The text format is
  `time=... level=INFO msg="..." logger=agent.client key=value`. The JSON keys
  are `time`, `level`, `msg` and `logger`, in place of `@timestamp`, `@level`,
  `@message` and `@module`. The console, the log file, syslog and the
  `monitor` streams use the same formats. In JSON, a duration is a number of
  nanoseconds. Change the log parsers.
- The `ronin-logmon` and `ronin-executor` helpers write JSON log lines. The
  agent log shows each helper message with its level and its attributes.
- An agent accepts at most 256 `monitor` streams at one time. Another stream
  gets an error.
- Task artifacts and the CLI use go-getter v2 (ADR-0029). The artifact
  sources are http, https, git and hg. The CLI also reads local job files.
- OpenRonin uses runc 1.6.0 and the `opencontainers/cgroups` module in place of
  runc 1.1.12 for the `exec` driver and the task cgroups.
- The `exec` driver finds the task user in `etc/passwd` and `etc/group` of the
  task directory before the task starts. If a link in the task directory
  points out of it, the task does not start.
- OpenRonin uses the OpenBao client module in place of the Vault client module
  (ADR-0026). It works with OpenBao and with Vault servers.
- The agent ignores the `BAO_*` and `VAULT_*` client variables, such as
  `VAULT_ADDR` and `VAULT_CACERT`. The agent configuration sets the client.
- A task with a Vault token gets `BAO_TOKEN` and `BAO_NAMESPACE` too.
- The `job run`, `job plan`, `job revert`, `job validate` and `operator debug`
  commands read the `BAO_*` variables first and the `VAULT_*` variables second.
- The agent configuration, ACL policies and the CLI specifications use the HCL
  decoder v1.0.1-vault-7. A boolean or a number in a string field is an error.
  For example, write `meta { rack = "12" }`, not `meta { rack = 12 }`.
- Templates do not have the `sprig_env`, `sprig_expandenv` and
  `sprig_getHostByName` functions. Miso Template uses only the sprig
  functions that do not read the host.
- Raft, raft-boltdb, raft-autopilot, Serf, memberlist and yamux are at their
  current versions (Phase 4). The metrics come from `hashicorp/go-metrics`, the new
  name of `armon/go-metrics`. The names of the metrics do not change.
  Each server reports the voter type to autopilot, so autopilot can remove a
  failed server with the new version.
- The `golang.org/x` modules and about 30 small libraries are at their current
  versions (Phase 4). The list includes `go-bexpr`, `go-memdb`, `golang-lru`,
  `go-kms-wrapping`, `rs/cors`, `bbolt` and the Prometheus client.
- gopsutil v3.24.5 gives the host and task statistics, and go-landlock v1.3.1
  gives the sandbox of the artifact download (Phase 4).
- The CNI modules are at their current versions: `containerd/go-cni` v1.1.15,
  `containernetworking/cni` v1.3.1 and `containernetworking/plugins` v1.10.0
  (Phase 4). The agent binary grows by about 1.2 MB, because go-cni uses
  OpenTelemetry.
- The OIDC and JWT auth methods use `hashicorp/cap` v0.16.0 and
  `coreos/go-oidc` v3.11.0 (Phase 4). The old `square/go-jose.v2` module is
  gone.
- The EC2 fingerprint reads the instance metadata with its own HTTP client
  (IMDSv2, then IMDSv1). The agent does not include AWS SDK for Go v1, which
  AWS does not support now (ADR-0031).
- `retry_join` uses go-discover v1.5.0 with the `aws`, `azure`, `gce`, `mdns`
  and `srv` providers (ADR-0030). The agent checks each `provider=` entry at
  start, and stops with an error when the entry does not parse or names a
  different provider. Before, the agent wrote the error on each retry.
- OpenRonin now uses the Go 1.27 language version (Phase 4). This changes the
  defaults of the Go runtime settings (GODEBUG). One change is visible: the HTTP
  API redirects a path with an empty segment, for example `/v1/job//scale`, and
  keeps the method of the request. Before, the redirect changed the method to GET.
- The version is now 0.1.0-dev, the version of the first OpenRonin release
  (ADR-0017). `ronin version` shows `OpenRonin v0.1.0-dev`, not `Nomad v1.6.1`.
- The README now describes OpenRonin, its differences from Nomad 1.6.1 and
  its build, in ASD-STE100.
- The TLS domain is now `ronin` (ADR-0028). Agent certificates have names such
  as `server.global.ronin` and `client.global.ronin`. The agents refuse the old
  `.nomad` names. Make new certificates with `ronin tls`.
- The default CA of `ronin tls ca create` names `infrashift.io` in its subject
  field O, `OpenRonin` in its field OU and "OpenRonin Agent CA" as its name. It
  has no country and no address. The Nomad default named HashiCorp and its
  office address.
- The default names that other systems show are now `ronin` (ADR-0028):
  - OpenMiso: the service names `ronin` and `ronin-client`, the check names
    such as "OpenRonin Server HTTP Check", and the `external-source` meta.
  - Linux: the cgroup parents `ronin.slice` and `/ronin`, the bridge `ronin`,
    the CNI network `ronin` and the iptables chain `RONIN-ADMIN`.
  - The node attribute `ronin.bridge.hairpin_mode` and the Envoy stats tags,
    for example `ronin.alloc_id`.
  - Podman: the labels `com.github.infrashift.openronin.*` and the log driver
    name `ronin`.
  - Files: `ronin.log`, `ronin-debug-*`, `ronin-state-*.snap`,
    `RONIN-<id>-ERROR.log` and `.ronin-mount`.
- The text of the command line says OpenRonin and `ronin`, for example in
  `ronin -help` and in the output of `ronin agent` (ADR-0028).
- Metric names start with `ronin.`, for example `ronin.nomad.rpc.query`. The
  syslog tag is `ronin` (ADR-0028).
- The node attributes `nomad.version`, `nomad.revision` and
  `nomad.advertise.address` are now `ronin.*`. In `fingerprint.allowlist` and
  `fingerprint.denylist`, the fingerprinter that sets them is `ronin`.
- Each `X-Nomad-*` HTTP header is now `X-Ronin-*`, for example
  `X-Ronin-Token` and `X-Ronin-Index` (ADR-0028).
- Each `NOMAD_*` environment variable is now `RONIN_*` (ADR-0028). This
  applies to the command line, for example `RONIN_ADDR` and `RONIN_TOKEN`. It
  also applies to the task environment, for example `RONIN_ALLOC_DIR`, to
  `${RONIN_envoy_version}` and to the `RONIN_VAR_*` job variables.
- The binary of the agent and the command line is `ronin`. The tests look for
  `ronin`, not `nomad` (ADR-0028).
- The Go module path is `github.com/infrashift/openronin`. The `api` module is
  `github.com/infrashift/openronin/api` (ADR-0028).

- Podman driver: with rootful Podman, each container gets its own user
  namespace (`userns = "auto"`) by default. Root in the container is then not
  root on the host. Each node needs ranges for the `containers` user in
  `/etc/subuid` and `/etc/subgid` (ADR-0024).
- Podman driver: in an `auto` user namespace, the binds of `alloc`, `local`,
  `secrets` and the host volumes are ID-mapped mounts (`idmap`). The node
  needs crun and kernel support for them.
- Podman driver: with rootful Podman, `userns = "host"` needs
  `allow_privileged = true`. The driver refuses `keep-id` and `nomap`, which
  work only with rootless Podman.
- Podman driver: rootless Podman refuses a task in the network namespace of
  its group (bridge network or OpenMiso Connect). Use rootful Podman for them.

- The agent copies the logs of each task with the small `ronin-logmon` helper
  program. Install `ronin-logmon` in the same directory as the agent binary.
  Each helper uses about 1.2 MB of private memory, not about 11 MB. Without
  `ronin-logmon`, the agent binary runs as the helper (ADR-0015). A helper
  stops when the directory of its allocation is gone.
- The exec, raw_exec and qemu drivers start and watch each task with the small
  `ronin-executor` helper program. Install `ronin-executor` in the same
  directory as the agent binary. Each helper uses about 4.3 MB of private
  memory, not about 16 MB. Without `ronin-executor`, the agent binary runs as
  the helper (ADR-0015).
- OpenMiso Connect: the default sidecar proxy and the gateway tasks use the
  Podman driver.
- `job init` writes examples that use the Podman driver.
- Podman driver: privileged containers, extra capabilities and host volumes
  need a plugin option. Set `allow_privileged = true`, add the capability to
  `allow_caps`, or set `volumes { enabled = true }` (ADR-0020).
- Podman driver: `devices`, `apparmor_profile = "unconfined"`, and the
  `container:` and `ns:` forms of `network_mode` and `userns` need
  `allow_privileged = true` (ADR-0020).
- OpenRonin builds and runs on Linux only.
- Go API: `Allocations().Stop` takes the allocation ID and `WriteOptions`.
  `WriteOptions` has a new `Params` field for query parameters.
- The `port_map` of the QEMU driver uses the ports of the `network` block of
  the group. Each key is the label of a group port. A task with a `port_map`
  and no group ports does not start.
- The Podman driver gives a clear error for a `port_map` without task
  networks: use `ports` with the `network` block of the group.

### Removed

- The agent no longer accepts the settings `Server.RedundancyZone`,
  `Server.UpgradeVersion`, `Autopilot.EnableRedundancyZones`,
  `Autopilot.DisableUpgradeMigration` and `Autopilot.EnableCustomUpgrades`.
  Only Nomad Enterprise used them. Now a configuration with one of them
  gives an error that names the setting (ADR-0047).
- A server no longer sends the serf tags `ap_zone` and `ap_version`.
- `ronin operator autopilot set-config` no longer has the flags
  `-enable-redundancy-zones`, `-disable-upgrade-migration` and
  `-enable-custom-upgrades`. Its help no longer gives the flags
  `-redundancy-zone-tag` and `-upgrade-version-tag`, which it did not have.
  `get-config` no longer shows the removed settings.
- The autopilot API no longer has the fields `EnableRedundancyZones`,
  `DisableUpgradeMigration` and `EnableCustomUpgrades`. A `PUT` of
  `/v1/operator/autopilot/configuration` with one of them, or with another
  unknown field, gets the status 400.
- The servers make no OpenMiso tokens for Connect tasks (ADR-0046). The RPC
  `Node.DeriveSIToken` and the metrics of the service identity tokens are gone.
  The OpenMiso token of a server does not need `acl: "write"` now. The servers
  do not delete the tokens that they made before. Delete each OpenMiso token
  with a description that starts with `_nomad_si`.
- The node attributes `consul.sku` and `consul.ft.namespaces`. Each OpenMiso
  agent has namespaces.
- The agent setting `Client.TemplateConfig.NomadRetry`, and the template
  functions that read OpenRonin. They need the native service discovery or the
  Variables, which are gone (ADR-0006, ADR-0007).
- The agent does not read `VAULT_TOKEN` and `VAULT_NAMESPACE`. Use
  `Vault.Namespace` (ADR-0021).
- The Vault token flow of Nomad 1.6.1 (ADR-0039). The servers keep no Vault
  token and do not make tokens for tasks.
  - The agent settings `Vault.Token`, `Vault.TokenFile`, `Vault.Role`,
    `Vault.TaskTokenTTL` and `Vault.AllowUnauthenticated`.
  - The RPC `Node.DeriveVaultToken` and the job field `VaultToken`.
  - The flag `-vault-token` of `job run`, `job plan`, `job validate` and
    `job revert`, and the argument `vaultToken` of `api.Jobs.Revert`.
  - The servers refuse a job with `Policies` in a `Vault` block. The Vault
    role sets the policies.
- The HCL agent configuration files, and the 58 agent flags that set
  configuration values, for example `-server`, `-data-dir`, `-bind`,
  `-log-level`, `-vault-token` and `-miso-token` (ADR-0021).
- The `hcl` struct tags of the `api` Go module, and the field
  `api.VolumeRequest.ExtraKeysHCL` (ADR-0036).
- HCL namespace and node pool specs, the `-json` flag of `ronin namespace
  apply` and `ronin node pool apply`, and the `-out` flag of `ronin node pool
  init` (ADR-0035).
- HCL ACL policy rules, and the list form of HCL1 JSON rules (ADR-0034).
- HCL functions (for example `upper` and `jsonencode`), the `${env["..."]}`
  form and `%{ }` directives in a task `config` (ADR-0033). A CUE job file can
  compute these values.
- HCL job files, `-var`, `-var-file`, `-json` and `-hcl2-strict` of `job run`,
  `job plan` and `job validate` (ADR-0032).
- The `/v1/jobs/parse` endpoint, the `ParseHCL` and `ParseHCLOpts` API
  functions and the `parse-job` ACL capability.
- `ronin fmt` for HCL files.
- The `aliyun`, `digitalocean`, `linode`, `os`, `packet`, `scaleway`,
  `softlayer`, `tencentcloud`, `triton` and `vsphere` providers of
  `retry_join` (ADR-0030). Use the `srv` provider or a list of addresses.

- The `s3::` and `gcs::` artifact sources and the `gcs_timeout` and
  `s3_timeout` settings of the `artifact` block. A configuration with these
  settings does not load. Use an https URL in place of an S3 or GCS source.
- OpenRonin does not release `.deb`, `.rpm` or zip packages, or a container
  image (ADR-0025). The HashiCorp release files in `.release/` (the package
  scripts, the packaged configuration and the systemd unit), the `Dockerfile`
  and `scripts/docker-entrypoint.sh` are gone.
- The hidden `logmon` command and the go-plugin protocol of the log helper.
- The hidden `executor` command and the go-plugin protocol of the executor.
  OpenRonin does not use go-plugin.
- The web UI, the `ui` agent block and the `nomad ui` command. A request to
  `/` or `/ui/` gets 404 Not Found.
- The one-time token API (`/v1/acl/token/onetime` and
  `/v1/acl/token/onetime/exchange`). Only the web UI used it.
- The Java task driver and the `classes` context of the fuzzy search.
- The Docker task driver, its `docker.*` client options and the
  `docker_logger` process. Use the Podman driver.
- The HCL1 job file parser: the `-hcl1` flag of `job run`, `job plan` and
  `job validate`, and the `hclv1` field of `/v1/jobs/parse`. Use HCL2 job
  files.
- Nomad Variables: the `var` commands, `/v1/vars` and `/v1/var/`, the `vars`
  search context, and the `-template` and `-list-templates` options of
  `job init`. Use OpenMiso K/V for configuration data and Vault or OpenBao for
  secrets. Templates cannot call `nomadVar`, `nomadVarList`,
  `nomadVarListSafe` or `nomadVarExists`.
- The `-full` option of `operator root keyring rotate` and the key state
  `rekeying`. The option only encrypted the variables again with the new key.
- The `variables` block of ACL policies, and the read access that each
  workload had to the variables of its job. A policy with a `variables` block
  does not load.
- Nomad native service discovery. Use OpenMiso. These parts are gone:
  - `provider = "nomad"` services and the client service checks
  - the `service` and `alloc checks` commands
  - `/v1/services`, `/v1/service/` and the `services` endpoints of jobs and
    allocations
  - the `checks` endpoint of client allocations
  - the `Service` event topic and the `nomad_service_discovery` client option

  The server refuses a job with a `provider = "nomad"` service. Templates
  cannot call `nomadService` or `nomadServices`.
- CSI volumes and CSI plugins. Use host volumes. Phase 5c adds Ceph RBD
  volumes (ADR-0022, ADR-0023). These parts are gone:
  - the `volume` and `plugin` commands, `/v1/volumes`, `/v1/volume/csi/`,
    `/v1/plugins` and `/v1/plugin/csi/`
  - the `csi_plugin` task block, and the `access_mode`, `attachment_mode`
    and `mount_options` fields of the `volume` block
  - the `plugin` block of ACL policies, and the `csi-*` namespace
    capabilities
  - the server settings `csi_volume_claim_gc_interval`,
    `csi_volume_claim_gc_threshold` and `csi_plugin_gc_threshold`
  - the `plugins` and `volumes` search contexts, and the CSI files of the
    `operator debug` bundle

  The server refuses a job with a volume of a type other than `host`. An ACL
  policy with a `plugin` block or a `csi-*` capability does not load. An
  agent configuration with one of the three `csi_*` settings does not load.
- External task driver and device plugins. The agent loads only the plugins
  that are part of the binary. The `plugin_dir` setting and the `-plugin-dir`
  flag are gone. An agent configuration with `plugin_dir` does not load, and
  a `plugin` block that names no in-tree plugin stops the agent (ADR-0003).
- The checks that kept a feature off until all servers ran a given Nomad
  version. Servers now always use the newest behaviour, so the version
  number of OpenRonin does not change what the servers do (ADR-0002).
- Old names that Nomad kept for compatibility:
  - the `vault_grace` template setting, which Vault ignores
  - the `enabled` setting of the `logs` block, which the agent ignored. Use
    `disabled`.
  - the `function_blacklist` template setting of the client, which the
    client ignored. Use `function_denylist`.
  - the client options `driver.whitelist`, `driver.blacklist`,
    `fingerprint.whitelist`, `fingerprint.blacklist`, `env.blacklist` and
    `user.blacklist`. Use the `allowlist` and `denylist` names. An agent
    with an old name does not start.
  - the `-type` flag of `login`, which the command ignored
- The `Resources` and `Reserved` fields of a node in the API. Use
  `NodeResources` and `ReservedResources`. Clients have sent them since
  Nomad 0.9.
- The `Resources` and `TaskResources` fields of an allocation in the API, and
  the `SharedResources` field in the server. Use `AllocatedResources`.
  Servers have set it since Nomad 0.9.
- The upgrade of client state databases from Nomad 0.8 and later. A client
  does not start with a state database from another layout version. Stop the
  agent and remove the client state directory.
- Task networks: a `network` block in the `resources` block of a task. The
  agent refuses a job that has one (HTTP 400). Move the block to the `network`
  block of the group. Nomad 0.12 deprecated task networks.
- The `iops` setting of task resources. Nomad 0.9 deprecated it.
- The `Networks` field of `AllocatedTaskResources` in the Go package `api`.
  The HTTP API sends the field, but it is always empty. The ports of an
  allocation are in `AllocatedResources.Shared.Ports`.
- The `Addresses` column of the task resources table of `alloc status`. The
  "Allocation Addresses" table shows the ports of the allocation.
- Bandwidth as a resource of the scheduler. The agent refuses a job that sets
  `mbits` in a `network` block of a group. Nomad 0.12 deprecated `mbits`, and
  Nomad 1.6.1 did not use bandwidth to place an allocation.
- The client metrics `client.allocated.network` and
  `client.unallocated.network`. They showed bandwidth that the scheduler did
  not use.
- The method `NetworkResource.Canonicalize` of the Go `api` package. It did
  nothing.
- The server settings `start_join`, `retry_join`, `retry_max` and
  `retry_interval`. Nomad 0.10 deprecated them. Use the same settings in the
  `server_join` block. The agent does not start with a configuration that
  uses the old settings.
- The server setting `protocol_version`. Nomad did not use it.
- The scheduler does not accept a `driver.<name>` node attribute without the
  driver information of the node. Nodes have sent driver information since
  Nomad 0.8.
- Support for Windows, macOS and FreeBSD.
- The documentation website (`website/`), the end-to-end tests (`e2e/`), and
  the demo, Terraform and integration files.
- The encoder that codecgen made. All builds now use the same encoder as the
  tests.
- The Nomad Enterprise commands `quota`, `sentinel`, `license` and
  `recommendation`, and their API client methods.
- The HTTP routes that sent the error "Nomad Enterprise only endpoint" (status
  501). A request to one of these routes now gets status 404.
- The `/v1/operator/license` route, and the `license.json` file in the
  `operator debug` bundle.
- The agent settings `sentinel` and `server.license_path`, and the environment
  variables `NOMAD_LICENSE` and `NOMAD_LICENSE_PATH`. An agent configuration
  that has one of these settings does not load.
- The `-quota` option of `namespace apply`, and the quota part of
  `namespace status`.
- The `multiregion` job block. Nomad 1.6.1 refused each multiregion job as
  "unlicensed". Also removed: the deployment states `initializing`, `pending`,
  `blocked` and `unblocking`, the `deployment unblock` command, the
  `/v1/deployment/unblock/` route, and the `-global` option of `job stop`.
- The update check. Nomad 1.6.1 agents sent the product name, the version and
  an anonymous ID to a HashiCorp server each 24 hours. OpenRonin agents do not
  connect to HashiCorp. The agent settings `disable_update_check` and
  `disable_anonymous_signature` are also removed. An agent configuration that
  has one of these settings does not load.

### Fixed

- A Raft snapshot now holds the autopilot configuration (snapshot type 33).
  Before, a server that restored a snapshot had no configuration, and the
  leader wrote the values of its agent file again. So a change of
  `ronin operator autopilot set-config` could go back to the file value. An
  older OpenRonin server cannot read the new snapshot type, so upgrade all
  servers together. The code was from Nomad 1.6.1.
- OpenRonin refuses a job with a Connect native service in a group without a
  `network` block. Before, the job ran, and the task got no Connect settings
  and no message.
- `alloc status` shows `no` in the `Dynamic` column of a static port. Before,
  it showed `yes` for each port.
- The OpenMiso namespace of a job now has an effect. Before, the agent
  ignored `Miso: Namespace` of a group and the option `-miso-namespace`. The
  services, the Connect sidecars and the templates of a group now use this
  namespace. A Connect native task gets it in `MISO_NAMESPACE`. A job that has
  a namespace in its file moves its services there at the next update.
- With `Miso: AllowUnauthenticated: false`, the check of the OpenMiso token of
  the user obeys the namespace of the group. It also accepts a service identity
  only in the namespace of its token.
- The agent continues to sync its services with the local OpenMiso agent when
  the OpenMiso servers do not answer.
- The server makes no Service Identity token when it refuses the request of a
  client. A request for the tokens of two or more tasks could also stop the
  server.
- Connect sidecars start in an automatic user namespace. Before, the Envoy
  image stopped when it changed the owner of its output (ADR-0024).
- When `containers.conf` sets a network sysctl that stops a Podman task in a
  bridge network, the task error tells you to set `default_sysctls = []`.
- A Ceph RBD map that succeeded no longer fails when `rbd device map` gives a
  warning before the device. Before, the client did not accept the output,
  and the image stayed mapped with the lock. The test on a real Ceph 19.2.7
  cluster found this (ADR-0023, step 7).
- `ronin namespace apply -` panicked. It now reads the spec from stdin.
- Syslog now gets the error messages of the agent at the error priority.
  Before, they had the notice priority.
- A `git::` artifact now downloads in the sandbox. The download sets
  `GIT_CONFIG_GLOBAL`, so git does not read the personal git configuration of
  the agent user, and the sandbox lets git read `/dev/urandom`. Before, git
  stopped with "Permission denied".

- A failed seek in an allocation file showed the offset as a quoted character,
  for example `'A'` for 65. It now shows the number.
- The Podman driver used the error text of a container as a format string. A `%`
  in that text changed the error message.
- cgroup v2: the raw_exec and qemu drivers used the wrong cgroup for some
  tasks. The problem occurred when the task name started with one of the
  letters of `NOMAD_TASK_NAME`, for example `Agent`.
- cgroup v2: a task no longer waits until its start times out when the client
  makes its cgroup after the first check.
- The exec driver stops the command of an `alloc exec` session when the user
  goes away.
- A submit of the same job with a different ACL token no longer makes a new job version and a new deployment. Upstream reference: GH-26810.
- The scheduler now checks the host volumes of each node. Before, one node without a volume could hide all nodes of its node class. One node with the volume could let the scheduler use nodes without it. Upstream reference: GH-28422.
- An eval no longer refers to a deployment that the plan applier did not write. This can occur when the applier refuses each try of a plan. Upstream reference: GH-28307.
- The scheduler can now preempt allocations for the devices of more than one task in a group. Before, the scheduler could not place the allocation, or two tasks could get the same device. Upstream reference: GH-27880.
- A paused deployment no longer fails when its `progress_deadline` passes, and a resume gives it a new deadline. Upstream reference: GH-27804.
- A job with a `sticky` or `migrate` ephemeral disk now moves to its new node pool or datacenters after a job update. Before, the scheduler could keep a new allocation on its previous node outside them. Upstream reference: GH-26662.
- `job dispatch` now writes the dispatched job and its eval in one Raft entry. Before, a server failure between two entries could leave a dispatched job with no eval, and the job did not run. Upstream reference: GH-26710.
- The scheduler now gives a node that matches no `affinity` an affinity score of zero. Before, such a node could rank above a node with a low affinity. Upstream reference: GH-25800.
- An allocation that reconnects after a client disconnect now reschedules when it fails later. Before, it kept the follow-up eval of its disconnect, and the scheduler did not reschedule it. Upstream reference: GH-25923.
- A client that loses contact with the servers now stops all allocations with `stop_after_client_disconnect` on time. Before, two or more such allocations blocked the client, and new allocations moved the stop later. Upstream reference: GH-25946.
- A deployment with `auto_promote` now promotes after a node drain stops one of its canaries. Before, the drained canary and the new canary for it both counted, and the deployment did not promote. Upstream reference: GH-25726.
- A job update that changes only `affinity` or `spread` blocks now updates the allocations in place. Before, the scheduler stopped them and placed them again. Upstream reference: GH-25109.
- The scheduler now counts the reserved CPU cores of all tasks in a group, also of prestart and poststop tasks. Before, it counted only the larger set, so another allocation could get the same cores. Upstream reference: GH-24304.
- The scheduler now counts the CPU and memory of poststart tasks. Before, a node with such tasks looked to have more free resources than it had. Upstream reference: GH-24297.
- When a disconnected allocation reconnects and the new allocation for it failed, the scheduler now keeps the allocation that reconnects and stops the failed allocation. Upstream reference: GH-24165.
- Two allocations on one node can now use the same static port on a host network that has more than one address. The second allocation gets the port on the next address. Upstream reference: GH-23693.
- The scheduler no longer stops a failed allocation when it cannot place a new allocation for it. The failed allocation keeps its reschedule tracker, so the limits of the reschedule policy apply when a node is free again. Upstream reference: GH-12319.
- A job update now gives unique allocation indexes to a task group that has two allocations with the same index. Before, the update kept the duplicate, and no allocation got the free index. Upstream reference: GH-18873.
- A task no longer starts without its prestart hooks when the server stops its allocation while the task waits to start. Upstream reference: GH-18662.
- The interface in `network_interface` now gets the `default` network alias also when a `host_network` matches it. Before, ports without a `host_network` had no address on that interface. Upstream reference: GH-18096.
- A client no longer stops its allocations because of an old allocation list from a stale server. The client ignores a list with an index below the index it saw before. Upstream reference: GH-18269.
- A device constraint on `${device.ids}` now limits which device instances a task gets. Before, the scheduler used the constraint only to select the device group and then gave any free instance. Upstream reference: GH-18141.
- A template with `change_mode = "signal"` that renders again during a restart of the task no longer kills the task. The task reads the new template when it starts. Upstream reference: GH-27960.
- A large backlog of capacity changes for blocked evaluations no longer stops Raft applies on the leader. The leader merges the changes for each node class and quota. Upstream reference: GH-27184.
- The agent no longer panics when an `alloc exec` stream closes while the task writes output. Upstream reference: GH-19932.
- The client waits for a previous allocation on a different node and migrates its data. It now stops at a permanent server error, for example "Permission denied". Before, it tried again with no end. Upstream reference: GH-28191.
- After a client restart, the executor and logmon processes no longer stop with SIGPIPE when they write to standard output or standard error. Tasks still start with the default action for SIGPIPE. Upstream reference: GH-27825.
- The HCL job parser no longer panics on a duration with a null value, for example a variable with `default = null`. A null duration is the same as a duration that is not set. Upstream reference: GH-25294.
- After a client restart, the client no longer kills a process that has the PID of an old logmon. The client first checks that the process is a logmon that accepts connections on the stored socket. Upstream reference: GH-24798.
- After a client restart, the `exec`, `raw_exec` and `qemu` drivers no longer kill a process that has the PID of an old executor. The driver first checks that the process is the executor of the task. Upstream reference: GH-24538.
- A server that waits for the active key of the keyring now signs the workload identity when the key arrives. Before, it waited 5 seconds and gave an empty identity with no error.
- The leader no longer panics when the heartbeat timer of a node fires after the garbage collector removed the node. Upstream reference: GH-23383.
- A client no longer panics on restore when its state file has an allocation entry with no allocation. It reports the entry as an error. Upstream reference: GH-19972.
- `operator client-state` no longer panics on an allocation with no task state. It now also shows tasks that have no task handle. Upstream reference: GH-18996.
- The `Allocation.Stub` method of the Go API no longer panics when the allocation has no job, or the job has no type or version. Upstream reference: GH-19115.
- `alloc logs -f` with no stream or size option follows stdout and stderr. It no longer panics on an empty log frame, and it stops when both streams close. Upstream reference: GH-17815.
- An auto revert of a deployment no longer changes the stable job version in the state store of the leader.
- Two stopped copies of one allocation in a plan no longer overwrite the last allocation state of each other.
- An event of `Job.Scale` no longer changes the stored scale events of the job in place. Before, older state snapshots saw the change, and a server could crash when it read the events at the same time.
- Replication in a federated region no longer deletes namespaces, node pools, ACL policies or ACL roles when the replication token is not a management token. The list RPCs give such a token only the objects that it can read. Now replication deletes nothing and logs a warning.
- `acl token update` now keeps the type and the global mode of the token when you do not give `-type` or `-global`. Before, the command set the type to `client` and the global mode to false.
- An update to an ACL auth method now changes the stored method when only `JWTValidationPubKeys`, `JWKSURL`, `OIDCScopes`, `BoundIssuer`, `JWKSCACert` or a leeway changes. Before, the server dropped these updates without an error.
- A Raft snapshot now keeps the source of each job version (the job submission). Before, a server that restored a snapshot lost the source of each job. Upstream reference: GH-19605.
- The event broker read its list of subscriptions without the lock, while a
  client could stop a subscription at the same time. Go can stop the server
  process for this race.
- Scheduler: when the scheduler preempted allocations for a network ask, it
  added bandwidth to the node in the memory of the server. The bandwidth
  that later placements saw on that node increased each time.
- A lost allocation that the scheduler stops shows when it became lost, in
  `AllocStates`. Nomad 1.6.1 did not record the time.
- `alloc stop -no-shutdown-delay` and `job restart -no-shutdown-delay` send
  the parameter to the server. Nomad 1.6.1 did not send it.
- Podman driver: the driver can read container data from Podman 5.0.
- Podman driver: the driver removes the anonymous volumes of a container.
- Podman driver: a `tmpfs` entry can have mount options, for example
  `/cache:size=64m`.
- Podman driver: the log stream closes its connection when Podman returns
  an error.
- Podman driver: incomplete Podman host information makes the driver
  unhealthy. Before, the agent stopped with a panic.
- Podman driver: `userns = "auto"` sends the ID mappings to Podman, and a
  bad `userns` value stops the task with an error.

### Security

- The templates of a task do not use the secrets token of the operator. Before,
  the templates of a task without a `Vault` block used the token from
  `~/.vault-token` or from the environment of the agent. The same fault was
  there for the Consul token in the environment of the agent.
- A client agent with `RONIN_HTTP_AUTH` in its environment does not send
  these HTTP credentials to another node when it migrates the data of an
  allocation.
- Podman driver: an image pull verifies the TLS certificate of the registry
  also when the task has no `auth` block. Before, such a task pulled with
  `tlsVerify=false`.
- Fix CVE-2025-8959: an artifact subdirectory (`//sub`) that is a link to a
  directory out of the download stops the download. OpenRonin copies the
  subdirectory itself, because go-getter v2 does not have the fix.
- The go-getter v2 upgrade closes CVE-2024-3817, CVE-2024-6257,
  CVE-2026-4660, CVE-2026-88922 and CVE-2026-19585.
- golang.org/x/net v0.64.0 fixes GO-2026-7051, and klauspost/compress v1.20.2
  fixes GO-2026-6865. go-jose v4.1.9 fixes GO-2026-6810 to GO-2026-6813.
- A template does not write or read through a symbolic link that goes out of
  the task directory or the alloc directory (CVE-2024-1329). This applies when
  the template sandbox is on, which is the default.
- consul-template v0.43.1 fixes CVE-2026-5061, CVE-2026-14361 and
  CVE-2026-87993.
- memberlist v0.7.0 fixes CVE-2026-14362 (a peer can use all the memory), and
  go-retryablehttp v0.7.7 fixes CVE-2024-6104 (credentials in the log).
- With ACLs, the secret ID of a client node no longer works as a management token. Before, endpoints read its empty ACL as "ACLs off". A node can still drain itself.
- With ACLs, `Node.UpdateStatus`, `Node.UpdateAlloc` and `Node.EmitEvents` accept only the node itself or a management token, and `Alloc.GetAllocs` accepts only a node or a management token. Before, a caller with no token could mark a node down or change its allocations.
- Each process that the universal executor starts as a `user` (`raw_exec` with `user`, `alloc exec`) got the root group (GID 0) as a supplementary group. Now it gets only the groups of the user.
- Update runc to 1.1.12 for CVE-2024-21626. The executor of the exec driver
  uses runc.
- Podman driver: the plugin configuration can disable volumes. Then a task
  cannot mount a host path through a symbolic link in its allocation
  directory (from `nomad-driver-podman` GH-527).
- Close CVE-2024-12678 (HCSEC-2024-29). Release builds of Nomad 1.6.1 sent
  signed workload identities in HTTP API responses. OpenRonin removes the
  codecgen encoder, and this closes the problem. A test prevents a return of
  the problem.
- Fix CVE-2025-4922 (HCSEC-2025-12). The server found the ACL policies of a
  job by the start of the job ID. A workload of the job `web` got the policies
  of the job `web-admin` too. The server now uses the exact job ID.
- Fix CVE-2025-0937 (HCSEC-2025-02). An event stream request for all
  namespaces (`namespace=*`) passed the ACL check when the token could read
  jobs in one namespace. Then the stream sent the events of all namespaces.
  Now the stream sends only the events of the namespaces in which the token
  can read jobs. A change of the policies of the token changes the filter.
- Fix CVE-2026-102260 (HCSEC-2026-51). A search in all namespaces
  (`namespace=*`) gave the IDs of jobs, evaluations, allocations and
  deployments in each namespace. The token needed access to only one
  namespace. Now the search gives only the objects of the namespaces that the
  token can read. `Scaling.GetPolicy` checked the namespace of the request,
  not the namespace of the policy. Now it gives no policy when the token
  cannot read the namespace of the policy.
- Fix CVE-2025-1296 (HCSEC-2025-04), the part outside the audit log. The
  events of the `ACLAuthMethod` topic sent the OIDC client secret. Now the
  events send `<redacted>` in place of the secret.
- Fix CVE-2024-6717 (HCSEC-2024-15), CVE-2024-7625 (HCSEC-2024-17) and
  GH-19887. A client unpacks a migration archive from the old node of an
  allocation. A task on the old node controls that archive. The archive could
  write outside the allocation directory. It could use `..` in a name, a
  symbolic link to a path outside, or a path through a symbolic link. Now the
  client stops the migration for such an entry. It never follows a symbolic
  link when it unpacks.
- Fix CVE-2026-119168 (HCSEC-2026-53). A task could replace its `local`
  directory or the shared `alloc/data` directory with a symbolic link to a
  host directory. After a sticky disk move on the same node, the client made
  that host directory writable for all users. The client now refuses to move
  or change a directory that is a symbolic link.
- Fix CVE-2026-6959 (HCSEC-2026-14). A task could put a symbolic link in
  place of its log FIFO. Then the executor wrote the task output into the
  target, and logmon read the target into the task logs. Now the client opens
  only a real FIFO, and logmon makes a new FIFO in place of a link. The Podman
  driver checks its log FIFOs too.
- Fix CVE-2026-107347 (HCSEC-2026-52). The client wrote the dispatch payload,
  and the executor wrote its log file, through a symbolic link. Now both
  refuse to follow a link.
- The Alloc FS API (`alloc fs`, `alloc logs`) followed a symbolic link that a
  task made to a host path. A user with the `read-fs` capability could read
  host files. The check found only a link to a parent directory of the
  allocation. Now the API refuses each link that resolves outside the
  allocation directory.
- The Alloc FS API read a file in the `secrets` or `private` directory of a
  task through a symbolic link in the allocation directory. It also listed
  these directories. Now the API refuses these directories and the links to
  them. The error messages of the Alloc FS API now start with a lowercase
  letter.
- A template read the environment of the agent process with `sprig_env` or
  `sprig_expandenv`, for example the Vault token of the agent. A template
  could also send DNS queries from the client with `sprig_getHostByName`. Now
  a template can never call these three functions.
- The default `function_denylist` of the client now has `executeTemplate`. A
  template that calls itself with this function has no limit on its depth.
- The default `env.denylist` of the client now has more names of credentials:
  `CONSUL_HTTP_AUTH`, `BAO_TOKEN`, `NOMAD_TOKEN`, `AWS_SECURITY_TOKEN`,
  `GOOGLE_CREDENTIALS`, `GOOGLE_OAUTH_ACCESS_TOKEN`, `AZURE_CLIENT_SECRET`,
  `ARM_CLIENT_SECRET`, `ARM_ACCESS_KEY`, `GITHUB_TOKEN`, `GH_TOKEN` and
  `GITLAB_TOKEN`. A task without file system isolation (`raw_exec`) does not
  get these variables from the environment of the agent. The debug bundle
  redacts them.
- The server now refuses a job with a task named `alloc`, `.` or `..`. The
  client used the task name as the name of the task directory. `alloc` is the
  shared directory of all tasks, `.` is the allocation directory and `..` is
  the directory of all allocations on the node.
- The agent supports only TLS 1.2 and TLS 1.3. `tls_min_version` accepts
  `tls12` (the default) and the new value `tls13`. An agent configuration with
  `tls10` or `tls11` does not load.
- `tls_cipher_suites` accepts only the six ECDHE cipher suites with AES-GCM or
  ChaCha20. An agent configuration with a CBC suite or a suite with static RSA
  key exchange (`TLS_RSA_*`) does not load. These suites have no forward
  secrecy or are weak.
- The error responses of the HTTP API had no Content-Type, so a browser could
  detect the type from the body. Some error messages repeat request input.
  Now each error response has `text/plain; charset=utf-8`, and each API
  response has `X-Content-Type-Options: nosniff`.
- `operator debug` wrote the Nomad, Consul and Vault tokens of the command to
  `cluster/cli-flags.json` in the bundle. The file had the command line and
  the value and default of each flag, and the Consul and Vault defaults come
  from the environment. Now the bundle has `<redacted>` in place of these
  tokens.

[Unreleased]: https://github.com/infrashift/openronin/compare/v0.5.0...HEAD
[0.5.0+202612.17]: https://github.com/infrashift/openronin/compare/v0.4.10...v0.5.0

[0.4.10+202612.16]: https://github.com/infrashift/openronin/compare/v0.4.9...v0.4.10
[0.4.9+202612.15]: https://github.com/infrashift/openronin/compare/v0.4.8...v0.4.9
[0.4.8+202612.14]: https://github.com/infrashift/openronin/compare/v0.4.7...v0.4.8
[0.4.7+202612.13]: https://github.com/infrashift/openronin/compare/v0.4.6...v0.4.7
[0.4.6+202612.12]: https://github.com/infrashift/openronin/compare/v0.4.5...v0.4.6
[0.4.5+202612.11]: https://github.com/infrashift/openronin/compare/v0.4.4...v0.4.5
[0.4.4+202612.10]: https://github.com/infrashift/openronin/compare/v0.4.3...v0.4.4
[0.4.3+202612.9]: https://github.com/infrashift/openronin/compare/v0.4.2...v0.4.3
[0.4.2+202612.8]: https://github.com/infrashift/openronin/compare/v0.4.1...v0.4.2
[0.4.1+202612.7]: https://github.com/infrashift/openronin/compare/v0.4.0...v0.4.1
[0.4.0+202612.6]: https://github.com/infrashift/openronin/compare/v0.3.2...v0.4.0

[0.3.2+202612.5]: https://github.com/infrashift/openronin/compare/v0.3.1...v0.3.2
[0.3.1+202612.4]: https://github.com/infrashift/openronin/compare/v0.3.0...v0.3.1
[0.3.0+202612.3]: https://github.com/infrashift/openronin/compare/v0.2.0...v0.3.0
[0.2.0+202612.2]: https://github.com/infrashift/openronin/compare/v0.1.0...v0.2.0
[0.1.0+202612.1]: https://github.com/infrashift/openronin/compare/515895c...v0.1.0

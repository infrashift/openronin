# Podman nodes

This page tells you how to prepare a node that runs Podman tasks. The agent
uses the Podman service of the root user. Each container gets its own user
namespace by default, so root in a container has no privilege on the node
(ADR-0024).

| Requirement | Necessary for |
|---|---|
| ID ranges for the `containers` user | Each Podman task |
| crun and Linux 6.3 or later | Each Podman task |
| `default_sysctls = []` in `containers.conf` | Bridge networks and Connect |
| CNI plugins | Bridge networks and Connect |
| SELinux policy module | Connect on a node with SELinux |

## ID ranges

1. Add a range for the user `containers` to `/etc/subuid` and to
   `/etc/subgid`. The range must not overlap a different range in the files:

   ```text
   containers:1000000000:4194304
   ```

   A container uses up to 65,536 IDs, so this range is for 64 containers or
   more.

2. Make sure that the node attribute `driver.podman.userns_auto` is true:

   ```sh
   ronin node status -self -verbose | grep userns_auto
   ```

## Bridge networks

The default `containers.conf` of many distributions sets the sysctl
`net.ipv4.ping_group_range` in each container. A container in its own user
namespace cannot write that sysctl in the network namespace of its task group.
Then the task fails, and the error tells you to change `default_sysctls`.

1. Write `/etc/containers/containers.conf.d/50-openronin.conf`:

   ```toml
   [containers]
   default_sysctls = []
   ```

2. Restart the Podman service:

   ```sh
   sudo systemctl restart podman.service
   ```

The setting applies to each container of the root user on the node. In these
containers, a user without the capability `NET_RAW` possibly cannot use `ping`.

A task in a group network can listen on a port below 1024, for example port
22. The agent sets `net.ipv4.ip_unprivileged_port_start` to 0 in the network
namespace of each group that it makes (ADR-0054). The host does not change.

On Rocky Linux 10 and RHEL 10, also install the package
`kernel-modules-extra` for the kernel that runs. The CNI plugins need its
module `xt_comment`.

## Connect sidecars

The default Envoy sidecar and gateway tasks run as user `101`, the `envoy`
user of the official Envoy image. If the image needs a different user, set it
in the job:

```cue
Connect: SidecarTask: User: "1000"
```

A sidecar that uses a different driver does not get the user `101`.

### Open connections and intentions

OpenRonin starts each Envoy sidecar and gateway with
`--drain-strategy immediate` (ADR-0055). So a new intention also applies to a
connection that is open:

- HTTP: Envoy closes the connection after its next response. The first request
  after the change can get the old answer.
- TCP: Envoy examines a connection only when it opens. A connection that is
  open when you remove the access can stay for 10 minutes. To stop it
  immediately, restart the allocation of the service that receives the traffic.

If a job sets `args` in `SidecarTask: Config`, this list replaces the full
default list. Then include `"--drain-strategy", "immediate"` in it. Without the
option, Envoy 1.40 can keep the old intention for up to 10 minutes on an HTTP
connection.

## SELinux

With SELinux, set the label of the task directories in the agent
configuration:

```cue
Plugins: [{Name: "podman", Config: volumes: {enabled: true, selinuxlabel: "z"}}]
```

A Connect sidecar gets its configuration from a Unix socket of the agent.
SELinux does not permit that connection by default. The module
`openronin-connect.cil` permits it. The module is in the release archive and
in `dist/selinux/`.

1. Install the module:

   ```sh
   sudo semodule -i openronin-connect.cil
   ```

2. Start the agent with systemd. The module is for an agent in the domain
   `unconfined_service_t`. An agent that you start in a shell has a different
   domain, and its sidecars cannot connect.

The module has one rule. It lets a container connect to a Unix stream socket
of a service without its own SELinux domain. The container must also be able to
open the socket file, so it can use only the sockets in its own mounts.

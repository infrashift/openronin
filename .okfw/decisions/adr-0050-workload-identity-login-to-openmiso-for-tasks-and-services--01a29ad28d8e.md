---
x-okfw-id: "01a29ad2-8d8e-7d70-9611-03cfc770c831"
title: "ADR-0050: Workload identity login to OpenMiso for tasks and services"
type: "ADR"
tags:
  - "adr"
  - "security"
  - "openmiso"
  - "phase-15"
x-okfw-created: "2026-12-21T16:56:59-06:00"
x-okfw-timestamp: "2026-12-21T16:56:59-06:00"
description: "Tasks with miso_default and services log in to OpenMiso with their own identity."
---

# ADR-0050: Workload identity login to OpenMiso for tasks and services

**Status:** Accepted
**Date:** 2026-12-21

## Context

- [ADR-0046](/decisions/adr-0046-workload-identity-login-to-openmiso-for-connect-tasks--01a281cadc9f.md) gave an OpenMiso token only to the Connect tasks. It kept `MisoToken`, `-miso-token` and `AllowUnauthenticated` until the service registration and the templates also use an identity.
- The templates of an ordinary task read OpenMiso with the token of the client agent. So each task can read all that the agent token can read. Or the operator must give the agent token the keys of all tasks.
- The client registers the services and their checks with the agent token. So only the check of the token of the job submitter (`MisoToken`) limits the service names of a job. That check is off by default (`AllowUnauthenticated: true`).
- Four Ansible collections need a task token. Traefik, whoami and the SSH jump host read OpenMiso keys with `{{ key }}`. Prometheus reads a token file.
- This work is clean-room ([ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md)). The sources are the public API documents of the `jwt` auth method, and the code of OpenRonin and OpenMiso.

## Decision

The operator decided the first three items (2026-12-21).

- A task gets an OpenMiso token when it declares the identity `miso_default` in `Identities`. The job schema gets no new block. A Connect task gets the identity from the admission, as before. When the declaration has no audience, the admission sets the audience of `Miso.DefaultIdentity`.
- A task without `miso_default` has no OpenMiso token. Its templates send no token. They never use the agent token. This change is not compatible with the jobs of before.
- Each service with the provider `miso` registers with a token of its own. Remove `Job.MisoToken`, `JobRevertRequest.MisoToken` and the `-miso-token` option of `job run` and `job revert`. Also remove the agent setting `AllowUnauthenticated` and the check of the token of the user in the servers.
- The token hook of the Connect tasks runs for each task with `miso_default`, before the template hook. An ordinary task gets its token in `secrets/miso_token`, and the templates get it in the prestart request. At a new login, the client writes the file, gives the token to the update hooks, and logs out the old token one minute later. The task does not restart.
- No job can use the identity name `miso_service`. The client asks the servers to sign this identity for a service (`Node.SignIdentities` with `ServiceName`). The servers find the service in the job of the allocation in the state store. They interpolate its name as the client does. The claims have `miso_service`, the name of the service, and `miso_namespace`, the OpenMiso namespace of the group. The subject is `<region>:<namespace>:<job>:<group>:<service>:miso_service`. The audience and the TTL come from `Miso.DefaultIdentity`. The job declares nothing.
- The token of a Miso identity always has the claims `miso_service` and `miso_namespace`, also with an empty value. The token of another identity does not have them.
- The service registration keeps the token of each service. A new token causes a new registration of the service with it. A registration error with a service token does not stop the registration of the other services.
- The client keeps the service tokens in a JSON file with the mode 0600. The file of the group services is in the allocation directory. The file of the task services is in the `private` directory of the task. After a restart of the client, it uses them again or logs them out.
- The agent token deregisters the services, updates the TTL checks and removes the services of the allocations that the client does not know. So the agent policy keeps `service:write`.
- The documents and the example in `dev/miso` have two binding rules. The rule with the bind type `service` selects `value.miso_service != ""`. The rule with the bind type `role` and the bind name `${value.nomad_namespace}-tasks` selects `value.miso_service == ""`.

## Consequences

- An OpenMiso token can only do what its binding rule gives. The agent token does not give access to the keys.
- The job file and the API refuse `MisoToken` with `unknown field`. A stored job with the field still decodes: the msgpack decoder ignores it.
- A job with templates that read OpenMiso must declare `miso_default`, and the operator must make a role for its namespace. Without the role, OpenMiso refuses the login, and the task fails.
- A service name can have a variable that only the task gets, for example from a template. Such a name does not agree with the name of the servers. The registration of such a service fails. The names of OpenRonin and of the client use the node and the allocation only.
- Each service has one login and one token in OpenMiso. A job with many services makes many logins.
- A selector of OpenMiso sees a claim that is not in the token as different from an empty value. Then `value.x == ""` is false, and `value.x != ""` is true. So the claims are always present in a Miso token. The test with a real server found this.

## Plan

1. OpenMiso API: `ServiceRegisterOpts.Token` and `Agent.CheckRegisterOpts`. Done: OpenMiso commit `72c2b93d3d`.
2. The claims, the identity of a service, and `Node.SignIdentities` for a service. Done.
3. The token hook for each task with `miso_default`, and the templates with the task token. Done.
4. The service tokens (`client/misotokens`) and the service registration with them. Done.
5. Remove the token flow of the user. Done.
6. The documents, `dev/miso` and `TestMiso_JWTLoginTasks` with a real server. Done.
7. The root checks (`sudo scripts/podman-e2e-run.sh`). Done (2026-12-21). The change of the Ansible collections is a separate change.

## Results

- `TestMiso_JWTLoginTasks` runs with a real `miso` server, ACLs on and the default policy `deny`. The agent token has no key rights. A task with `miso_default` renders a key with its own token, which has the role `default-tasks`. A task without it does not render. The group service and the task service each have a token of the auth method. A stop of the job deletes all the tokens.
- The first run found the selector fault above. The client got the bind name `""` from the service rule for an ordinary task. OpenMiso commit `a67302f5ac` fixes the fault in OpenMiso too, and `tools.lock` pins it. OpenRonin does not need the fix, because it sends the claims.
- The server code of the check of the token of the user is gone, about 1,800 lines with its tests.
- The first root run (2026-12-21) failed in `TestConnectACLE2E`. The test counted each login token of `jwt-ronin` in `team-a` as the token of a sidecar, and found 4 in place of 2. The two Connect services now also have their own tokens. The client was correct. The test now separates the two types with the key `service` in the metadata of a service token. It expects 2 of each type, and it checks that the stop of the job deletes all 4.
- The second root run (2026-12-21) passed: the driver checks, the bridge check, `TestConnectE2E` and `TestConnectACLE2E` (72 seconds). The run was on Pop!_OS 24.04 with Podman 4.9.3 and crun 1.14.1, without SELinux.

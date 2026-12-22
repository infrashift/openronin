# Workload identity

OpenRonin gives each task a workload identity. A workload identity is a JWT
that the servers sign with the active root key of the keyring. The token
names the namespace, the job, the allocation and the task.

## Public keys

Each agent serves the public keys of the keyring as a JSON Web Key Set
(RFC 7517) at this path:

```
GET /.well-known/jwks.json
```

- The request needs no ACL token, because the keys are public.
- Each key has the type `OKP`, the curve `Ed25519` and the algorithm `EdDSA`
  (RFC 8037). The key ID (`kid`) is the ID of the root key. The JWT header
  `kid` names the key that signed the token.
- The response has a key for each root key in the keyring. After a key
  rotation, the old key stays in the set until the garbage collection
  removes it. So a token from the old key stays valid.
- The response has the header `Cache-Control: max-age=300`.

Give this URL to an identity provider that must check a workload identity.
For example, the `jwt` auth method of Vault and OpenBao reads it from its
`jwks_url` setting.

## Named identities

A task can have named identities in the list `Identities`. A named identity
gives a token for a service outside OpenRonin, for example Vault, OpenBao or
OpenMiso.

```cue
import "time"

Job: TaskGroups: [{
	Tasks: [{
		Name: "app"
		Identities: [{
			Name:     "bao"
			Audience: ["openbao"]
			File:     true
			TTL:      30 * time.Minute
		}]
	}]
}]
```

- `Name` has 1 to 64 letters, digits or underscores. A named identity cannot
  use the names `default`, `miso_service` and `miso_gateway`. Each name of a task must be
  unique.
- `Audience` has 1 to 16 values. The token has them in the `aud` claim. For
  `miso_default`, the servers can set it (see OpenMiso below).
- `TTL` is the time from the signature to the expiry of the token. It must
  be from 1 minute to 24 hours. The default is 1 hour.
- When `File` is true, the task gets the token in the file
  `secrets/<name>.jwt`.
- When `Env` is true, the task gets the token in the environment variable
  `RONIN_TOKEN_<name>`.
- A task can have at most 16 named identities.

The client gets the tokens from a server before the task starts. One third
of the TTL before a token expires, the client gets new tokens and writes the
files again. A task that runs does not see a new token in its environment.
So a task that runs for longer than the TTL must read the file.

The token has the claims of the default identity: `nomad_namespace`,
`nomad_job_id`, `nomad_allocation_id` and `nomad_task`. It also has these
claims:

| Claim | Value |
|---|---|
| `sub` | `<region>:<namespace>:<job>:<group>:<task>:<name>` |
| `aud` | The values of `Audience` |
| `iat`, `nbf` | The time of the signature |
| `exp` | The time of the signature plus the TTL |

The token of a Connect task also has `miso_service`, the name of its Connect
service. When the group has a `Miso: Namespace`, the token of a task with
`miso_default` has it in `miso_namespace`.

OpenRonin does not accept a token with an audience. So a token for another
service does not give access to the OpenRonin API.

## Vault and OpenBao

When the servers have Vault on, each task with a `Vault` block gets the named
identity `vault_default`. The client logs in to the `jwt` auth
method with its token, and writes the Vault token to `secrets/vault_token`.
See `docs/agent-configuration.md`.

```cue
Job: TaskGroups: [{
	Tasks: [{
		Name: "app"
		Vault: {Role: "web"}
	}]
}]
```

- `Role` names the role of the `jwt` auth method. When it is empty, Vault
  uses the default role of the auth method.
- The role gives the policies of the token. The servers refuse a `Vault`
  block with `Policies` (ADR-0039).
- A task can declare `vault_default` in `Identities` itself, for example
  with an other audience or TTL. The servers then keep its declaration.
- When the client cannot renew the Vault token, it gets a new JWT and logs
  in again. Then the `ChangeMode` of the `Vault` block applies.
- When Vault refuses the login with a 4xx status, the task fails. Another try
  gives the same result.

## OpenMiso

When the client has an OpenMiso token, the tasks and the services log in to
OpenMiso with the JWT of a workload identity (ADR-0046, ADR-0050). The binding
rules of the auth method decide what each token can do. The servers do not
check an OpenMiso token of the user. See `docs/agent-configuration.md`.

### Tasks

Each Connect task gets the named identity `miso_default` when a user registers
its job. A Connect task is a sidecar, a gateway or a Connect native task. An
other task gets an OpenMiso token only when it declares `miso_default`:

```cue
Job: TaskGroups: [{
	Miso: Namespace: "team-a"
	Tasks: [{
		Name: "traefik"
		Identities: [{Name: "miso_default"}]
		Templates: [{
			EmbeddedTmpl: "{{ key \"team-a/traefik/config\" }}"
			DestPath:     "local/traefik.yml"
		}]
	}]
}]
```

- When the declaration has no `Audience`, the servers set the audience of
  `Miso: DefaultIdentity`. The `TTL` of a declaration has the default of a
  named identity, 1 hour.
- A Connect task gets its token in `secrets/si_token`. An other task gets it in
  `secrets/miso_token`. The templates of the task use this token.
- A task without `miso_default` has no OpenMiso token. Its templates send no
  token to OpenMiso. They never use the token of the client agent.
- When the task stops, the client logs out, and OpenMiso deletes the token.
- Before the token expires, the client refreshes it with a new JWT
  (`POST /v1/acl/refresh`, ADR-0051). This is one third of the token lifetime
  before the expiry, but not more than 24 hours. The token keeps its secret, so
  the task and the token file do not change. During a failure of OpenMiso, the
  client tries again while the token is valid.
- When OpenMiso refuses the refresh, the client logs in again. OpenMiso refuses
  it when the binding rules give other grants than the token has, or when
  OpenMiso is older than the refresh.
  - A Connect task restarts. The restart does not count for the restart policy.
  - An other task does not restart. The client writes the new token to the file
  and gives it to the templates. One minute later, it logs out the old token.
  A program that reads the file must read it again before each use.
- When OpenMiso refuses the first login with a 4xx status, the task fails.
- A job from before ADR-0046 has no `miso_default` identity, and its Connect
  tasks do not start. Register the job again.
- A Connect native service needs a `Networks` block in its group. Without it,
  OpenRonin refuses the job, because the task cannot get Connect settings.

### Services

The client registers each service with provider `miso`, and its checks, with a
token of the service itself. For this, the client signs the identity
`miso_service` for the service, and logs in to OpenMiso with it. The job
declares nothing for this identity.

- The token has the claims of a task token. `miso_service` is the name of the
  service, after the client interpolates it. `sub` is
  `<region>:<namespace>:<job>:<group>:<service>:miso_service`.
- The servers sign the identity only for a service of the allocation. They
  interpolate the name of the service with the node and the allocation. A name
  with a variable that only the task gets, for example a variable from a
  template, does not agree, and the registration fails.
- The client refreshes the token before it expires, with the same rule as for
  a task. The registration does not change. When OpenMiso refuses the
  refresh, the client logs in again, registers the service again with the new
  token, and then logs out the old token.
- The client keeps the tokens in a file that only it can read. After a restart
  of the client, it uses them again, or logs them out.
- The client deregisters the services with its own token, and then logs out
  their tokens.

### Gateway entries

A server writes the configuration entry of each `ingress-gateway` and
`terminating-gateway` service of a job with the token of the identity `miso_gateway` (ADR-0052).
The server signs it at each `Job.Register` and logs in to the auth method
`GatewayAuthMethod` with it. The token has no allocation, and the job
declares nothing for it. See "Gateway configuration entries" in
`docs/agent-configuration.md` for the claims and the auth method.

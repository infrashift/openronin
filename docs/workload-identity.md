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
Consul.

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
  use the name `default`. Each name of a task must be unique.
- `Audience` has 1 to 16 values. The token has them in the `aud` claim.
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

OpenRonin does not accept a token with an audience. So a token for another
service does not give access to the OpenRonin API.

## Vault and OpenBao

When the servers have `Vault.DefaultIdentity`, each task with a `Vault` block
gets the named identity `vault_default`. The client logs in to the `jwt` auth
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
- The role gives the policies of the token. The `Policies` of the `Vault`
  block are not necessary. The token flow of Nomad 1.6.1 needs them.
- A task can declare `vault_default` in `Identities` itself, for example
  with an other audience or TTL. The servers then keep its declaration.
- When the client cannot renew the Vault token, it gets a new JWT and logs
  in again. Then the `ChangeMode` of the `Vault` block applies.
- When Vault refuses the login with a 4xx status, the task fails. Another try
  gives the same result.

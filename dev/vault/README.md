This directory tells how to configure a Vault or OpenBao dev server for a
test of the JWT login of OpenRonin tasks (ADR-0038, ADR-0039). The servers
do not need a Vault token.

In one shell, start the dev server:

```shell
bao server -dev
```

In another shell, start an agent in dev mode with Vault on:

```shell
ronin agent -dev -config vault.cue
```

```cue
Vault: {
	Enabled: true
	Addr:    "http://127.0.0.1:8200"
}
```

Then configure the `jwt` auth method and a role:

```shell
export BAO_ADDR='http://127.0.0.1:8200'
bao auth enable -path=jwt-ronin jwt
bao write auth/jwt-ronin/config \
    jwks_url=http://127.0.0.1:4646/.well-known/jwks.json \
    jwt_supported_algs=EdDSA
bao policy write web - <<POLICY
path "secret/data/web/*" { capabilities = ["read"] }
POLICY
bao write auth/jwt-ronin/role/web role_type=jwt \
    bound_audiences=openbao user_claim=nomad_job_id \
    token_policies=web token_ttl=1h
```

A task with `Vault: {Role: "web"}` then gets a token with the policy `web`.
The `vault` CLI accepts the same commands.

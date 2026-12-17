This directory tells how to run an OpenMiso dev agent with ACLs for a test of
the OpenMiso login of OpenRonin Connect tasks (ADR-0046). The full settings
are in `docs/agent-configuration.md`.

Run each command in this directory. First make the management token:

```shell
uuidgen > management-token
```

In one shell, start the OpenMiso dev agent with ACLs:

```shell
miso agent -dev -config=miso.json
```

In another shell, start an OpenRonin agent. The agent uses the management
token, so it can register the services in each OpenMiso namespace.
`-dev-connect` needs root:

```shell
sudo ronin agent -dev-connect -config agent.cue
```

Then make the auth method and the binding rule. OpenMiso reads the key set
of the OpenRonin agent when you make the auth method, so the agent must run.

```shell
export MISO_HTTP_TOKEN="$(cat management-token)"
miso acl auth-method create -type=jwt -name=jwt-ronin \
    -description='The workload identities of the OpenRonin Connect tasks' \
    -max-token-ttl=720h -config=@jwt-config.json \
    -namespace-rule-selector='' \
    -namespace-rule-bind-namespace='${value.miso_namespace}'
miso acl binding-rule create -method=jwt-ronin -bind-type=service \
    -bind-name='${value.miso_service}' \
    -selector='value.nomad_namespace == "default"'
```

Each Connect task of a job in the OpenRonin namespace `default` then gets a
token for its service. The token is in the OpenMiso namespace of the task
group. To use a namespace other than `default`, make it first, for example
with `miso namespace create -name team-a`.

The default policy is `deny`, so the intentions also deny the traffic. To
let the service `web` accept the traffic of the service `api`, write an
intention:

```shell
miso intention create -allow api web
```

`-max-token-ttl` is 30 days. A Connect task restarts with a new token before its
token expires.

The agent above uses the management token. On a real cluster, give the
token of each agent the policy in `agent-policy.cue`:

```shell
miso acl policy create -name ronin-agent -rules @agent-policy.cue
miso acl token create -description "OpenRonin agent" -policy-name ronin-agent
```

This directory tells how to run an OpenMiso dev agent with ACLs. Use it to
test the OpenMiso login of OpenRonin tasks, services and gateway entries
(ADR-0046, ADR-0050, ADR-0052). The full settings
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

Then make the auth method, the binding rules and the role of the tasks.
OpenMiso reads the key set of the OpenRonin agent when you make the auth
method, so the agent must run.

```shell
export MISO_HTTP_TOKEN="$(cat management-token)"
miso acl auth-method create -type=jwt -name=jwt-ronin \
    -description='The workload identities of the OpenRonin tasks and services' \
    -max-token-ttl=1h -config=@jwt-config.json \
    -namespace-rule-selector='' \
    -namespace-rule-bind-namespace='${value.miso_namespace}'
miso acl binding-rule create -method=jwt-ronin -bind-type=service \
    -bind-name='${value.miso_service}' \
    -selector='value.nomad_namespace == "default" and value.miso_service != ""'
miso acl binding-rule create -method=jwt-ronin -bind-type=role \
    -bind-name='${value.nomad_namespace}-tasks' \
    -selector='value.nomad_namespace == "default" and value.miso_service == ""'
miso acl policy create -name default-tasks -rules @task-policy.cue
miso acl role create -name default-tasks -policy-name default-tasks
```

Each Connect task and each service of a job in the OpenRonin namespace
`default` then gets a token for its service. Each other task with the
identity `miso_default` gets the role `default-tasks`. It can read the keys
under `team-a/`. The token is in the OpenMiso namespace of the task group. To
use a namespace other than `default`, make it first, for example with
`miso namespace create -name team-a`, and make the role in it.

A server writes the configuration entry of each `ingress-gateway` and
`terminating-gateway` service of a job. It does not use its own token for
this. It logs in to a second auth method with the identity of the gateway
(ADR-0052). This auth method has its own audience, so the tokens of the
tasks cannot log in to it. The token needs no `mesh:write` (OpenMiso
ADR-0037). The service rule gives `service:write` on the gateway. The role
gives `service:write` on the services that a `terminating-gateway` links,
here `llm`. Make the auth method, its binding rules and the role:

```shell
miso acl auth-method create -type=jwt -name=jwt-ronin-gateways \
    -description='The gateway entries of the OpenRonin jobs' \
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

The jobs in the OpenRonin namespace `default` can then write gateway
entries. Without the auth method, OpenRonin refuses each job with an
`ingress-gateway` or a `terminating-gateway` service. To use the OpenMiso
namespace `team-a`, also make the policy and the role in it.

The default policy is `deny`, so the intentions also deny the traffic. To
let the service `web` accept the traffic of the service `api`, write an
intention:

```shell
miso intention create -allow api web
```

`-max-token-ttl` is 1 hour. Before a token expires, the client refreshes it,
and the token keeps its secret. So a Connect task does not restart. When a
node stops for good, its tokens expire after 1 hour.

The agent above uses the management token. On a real cluster, give the
token of each agent, servers and clients, the policy in `agent-policy.cue`.
It has no `mesh:write`: the servers write the gateway entries with the
tokens of the gateway auth method.

```shell
miso acl policy create -name ronin-agent -rules @agent-policy.cue
miso acl token create -description "OpenRonin agent" -policy-name ronin-agent
```

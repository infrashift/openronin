# ACL policies

An ACL policy gives permissions to a token. The server keeps the rules of a
policy as JSON (ADR-0034). `ronin acl policy apply` reads a CUE or JSON file
and sends the rules as JSON.

## Shape of a policy

The top-level keys are `namespace`, `node_pool`, `host_volume`, `agent`,
`node`, `operator` and `quota`.

- `namespace`, `node_pool` and `host_volume` are objects keyed by name. Each
  rule has `policy`, `capabilities`, or both.
- `agent`, `node`, `operator` and `quota` are rules with only `policy`.
- `policy` is `deny`, `read`, `write` or `scale`. `scale` is only for a
  namespace.

```cue
namespace: default: {
	policy: "read"
	capabilities: ["submit-job", "dispatch-job"]
}
namespace: "team-*": policy: "write"
node_pool: dev: policy: "write"
host_volume: "certs-*": capabilities: ["mount-readonly"]
agent: policy: "read"
node: policy: "read"
```

The same policy as JSON:

```json
{
  "namespace": {
    "default": {"policy": "read", "capabilities": ["submit-job", "dispatch-job"]},
    "team-*": {"policy": "write"}
  },
  "node_pool": {"dev": {"policy": "write"}},
  "host_volume": {"certs-*": {"capabilities": ["mount-readonly"]}},
  "agent": {"policy": "read"},
  "node": {"policy": "read"}
}
```

## Apply a policy

```sh
ronin acl policy apply -description "Read access" readers readers.cue
```

Use `-` as the path to read the policy from stdin.

## Errors

The server refuses a policy with one of these problems:

- An unknown key, or a key with a different case, for example `Namespace`.
- A key that occurs two times in one object. In JSON, the last value of such
  a key applies, so the text can show a different rule.
- The `plugin` block or the `variables` block of Nomad. OpenRonin has no CSI
  plugins and no Variables.
- HCL text. Change an HCL policy to CUE: `namespace "default" { policy =
  "read" }` becomes `namespace: default: policy: "read"`.

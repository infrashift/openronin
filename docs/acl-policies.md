# ACL policies

An ACL policy gives permissions to a token. The server keeps the rules of a
policy as JSON (ADR-0034). `ronin acl policy apply` reads a CUE or JSON file
and sends the rules as JSON.

## Shape of a policy

The top-level keys are `namespace`, `node_pool`, `host_volume`,
`rbd_volume`, `agent`, `node`, `operator` and `quota`.

- `namespace`, `node_pool`, `host_volume` and `rbd_volume` are objects keyed
  by name. Each rule has `policy`, `capabilities`, or both.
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
rbd_volume: "rbd/pg-*": policy: "write"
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
  "rbd_volume": {"rbd/pg-*": {"policy": "write"}},
  "agent": {"policy": "read"},
  "node": {"policy": "read"}
}
```

## Volume rules

A job can use a volume only when a rule of the token permits it. A management
token can use each volume.

- `host_volume` names a host volume, the `Source` of the volume request.
- `rbd_volume` names a Ceph RBD image as `pool/image` (ADR-0048). An image
  name is global: jobs in two namespaces can use one image. So give each team
  a rule for its own images.

The capabilities of the two rules are the same:

| Capability | Use |
|---|---|
| `mount-readonly` | A volume with `ReadOnly: true` |
| `mount-readwrite` | Each volume, and a mount with the propagation mode `bidirectional` |
| `deny` | No use |

`policy: "read"` gives `mount-readonly`. `policy: "write"` gives the two
capabilities. For a volume with `PerAlloc`, the rule names the volume without
the index: the rule `rbd/pg-data` covers `rbd/pg-data[0]`.

## Dynamic host volume capabilities

These capabilities of a `namespace` rule control the
[dynamic host volumes](host-volumes.md) of the namespace (ADR-0049):

| Capability | Use | Policy level |
|---|---|---|
| `host-volume-read` | List and show the volumes and the sticky claims | `read`, `write` |
| `host-volume-create` | Create a volume | `write` |
| `host-volume-delete` | Delete a volume or a sticky claim | `write` |
| `host-volume-register` | Make a volume from a path that exists on a node | None |

`host-volume-register` gives a job access to a directory of the host, so no
policy level has it. Name it in `capabilities`. The agent of the node must also
permit the path. A job that uses a dynamic volume still needs a `host_volume`
rule for the name of the volume.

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

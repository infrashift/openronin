package whac

// Allowlist entries for false positives: test fixtures and documented examples.
// Rotate a real secret. Do not allowlist it.

allowlist: fingerprints: "whac1:97944abea65eb688af0e0ffcb9c45cbcb7de26e713580c977a4f7178280b9389": "Test-only TLS key for helper/tlsutil/testdata/bad-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:a8bd9a60c320883ef017ae72f02044935c289b1e1d7d10c5b9bd66194c5e44a6": "Test-only TLS key for helper/tlsutil/testdata/badRegion-client-bad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:261d7c11b2beb91a96279aa45f4f9e50c7bae2ec8220bcaefcc290df1ea0cde2": "Test-only TLS key for helper/tlsutil/testdata/badRegion-server-bad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:ea3bcc109f38145112c4c14472d2499fcf8128e67bc07fc08ca03e1b0ee637e0": "Test-only TLS key for helper/tlsutil/testdata/global-client-nomad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:dedfe1b24a72081cbd50d1aa9338b072097a4286695f15c7dbd7b84e50ecdfba": "Test-only TLS key for helper/tlsutil/testdata/global-server-nomad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:45a4a8e0132becde55a0abed51c121b87c0f1a925dc90f65a1a983a209db18e2": "Test-only TLS key for helper/tlsutil/testdata/nomad-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:b83a87c10e874790e3b0c374d64d93e7f81dcb46f5a2f8852f8d7f847c183f96": "Test-only TLS key for helper/tlsutil/testdata/regionFoo-client-nomad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:a65ad544b44295c4ea674d96023de6bfb1278cb6e07b39868c3b85fc8738118c": "Test-only TLS key for helper/tlsutil/testdata/regionFoo-server-nomad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:e785abee9e7f9bc344791dbc3cce18865bf183e1557830c3e6dd9ff759dde3dc": "Test-only TLS key for helper/tlsutil/testdata/whitespace-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:76f6d22a5ff2577c1fecf47f865ee34ef7dc1d24ac023f8aeff6eb733495ac46": "Fake workload identity in the CVE-2024-12678 regression test (nomad/structs/encoding_secrets_test.go); it is not a real token."

allowlist: fingerprints: "whac1:c345a72501497d61a60c6397595d68eaa88cc6cdd20e183a864b71813fe3ac7c": "Field name, not a value, in drivers/podman/config.go:16:11 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:fbddb5bec400b129ddf89551db590a7dd898c6d914ce604cc340f6b60d7e5365": "Field name, not a value, in drivers/podman/driver.go:1000:22 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:58d4b20f2b1a4afdce849738347c6b93f2a7876179058626c937bae2292e2f99": "Field name, not a value, in drivers/podman/driver.go:1001:22 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:94b9b9cbef2cc58d3f383ce49adaa583566f8dbebc620b8807c80d5884211df3": "Field name, not a value, in drivers/podman/registry/authentication.go:32:18 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:3a1350bf8018212937632d7e2fc9a6f118485f00d3a077d44263b424ba841f6e": "Field name, not a value, in drivers/podman/registry/authentication.go:179:19 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:9b7dfae1cfaa3e3bf4c9e7cc2e1893ef3311480a6257080ec8041a879a0f4c98": "Field name, not a value, in drivers/podman/registry/credshelper.go:76:14 (imported Podman driver): the line copies a registry credential field from the task configuration."

allowlist: fingerprints: "whac1:e5bc872238a6f16ccdddc861e4d87cb7ebdfa7cf1c622be1e4d76472c480204d": "Test fixture in drivers/podman/registry/fileconfig_test.go:70:14: base64 of a fake user:password pair (user1:pass1 and similar) (also in drivers/podman/registry/tests/auth.json) from the imported Podman driver tests; it protects no system."

allowlist: fingerprints: "whac1:f066d5b706e9b316003df424df259a972fa5552a26a77054d149932d0bf5e54d": "Test fixture in drivers/podman/registry/fileconfig_test.go:73:14: base64 of a fake user:password pair (user1:pass1 and similar) (also in drivers/podman/registry/tests/auth.json) from the imported Podman driver tests; it protects no system."

allowlist: fingerprints: "whac1:04075ab5c2aa77410e32faf152becbf12c9fc075e8add51ace1721b29729ed55": "Test fixture in drivers/podman/registry/fileconfig_test.go:76:14: base64 of a fake user:password pair (user1:pass1 and similar) (also in drivers/podman/registry/tests/auth.json) from the imported Podman driver tests; it protects no system."


allowlist: fingerprints: "whac1:cc2dd40353a25a5196e2343f76a5ae240c0068fcbc21a28b6aaa983eb77ae21c": "Name, not a value, in nomad/state/events.go:34: a Raft message type constant or a state table name. gofmt aligned the line again after Phase 2 removed entries."

allowlist: fingerprints: "whac1:f9698fd80911ff217bf87011994bd0e41cf379917a04d9b6b311a79b8bd9ed56": "Name, not a value, in nomad/state/events.go:35: a Raft message type constant or a state table name. gofmt aligned the line again after Phase 2 removed entries."

allowlist: fingerprints: "whac1:6b61e229bd01fbee9831f79cccb01a6b86c3989b4d16106cbf98b673d6e2a4cc": "Name, not a value, in nomad/state/events.go:40: a Raft message type constant or a state table name. gofmt aligned the line again after Phase 2 removed entries."

allowlist: fingerprints: "whac1:ff09e4571ba7524a32c606f17c09b841494a272ae14a393e44c4f5fa70226489": "Name, not a value, in nomad/state/events.go:41: a Raft message type constant or a state table name. gofmt aligned the line again after Phase 2 removed entries."

allowlist: fingerprints: "whac1:4e98a045c577b07e213db8b471e308b9f253d29176cc941b58b70c2fa56211d0": "Name, not a value, in nomad/state/schema.go:23: a Raft message type constant or a state table name. gofmt aligned the line again after Phase 2 removed entries."

allowlist: fingerprints: "whac1:36a4aef999024fbbce5ecd35cfa7a845fb279889980cdbffe5b539e657f87e87": "Field name, not a value, in nomad/stream/event_broker_test.go (CVE-2025-0937 regression test): the line gives the random test token ID to SubscribeRequest.Token."

allowlist: fingerprints: "whac1:7dd903cb01314ffc2e065d58e9963fbe4f396b2451ca8e4bcd95a85d2d676cfd": "Field name, not a value, in nomad/node_identity_acl_test.go (node secret ID regression test): the line gives the random test node secret ID to QueryOptions.AuthToken."

allowlist: fingerprints: "whac1:dee3735b15c176b89f962fbf7733a8ffee609b431494b7e2f51288d8138f0b15": "Field name, not a value, in nomad/replication_delete.go: the line gives the configured replication token (s.ReplicationToken()) to QueryOptions.AuthToken."

allowlist: fingerprints: "whac1:39830a3543f8d198a2571bceef0cd59d6597ae4246ed7f0662834262caf81873": "Constant name, not a value, in nomad/replication_filtered_test.go: the line uses structs.AnonymousACLToken, the built-in anonymous token, in a test case."

allowlist: fingerprints: "whac1:ff7ae52dd2d63cf640ebcb3002d4ec080460c3205b8bc1d84dbfbc6867369820": "Name, not a value, in client/taskenv/env.go:36: SecretsDir is the name of the environment variable RONIN_SECRETS_DIR. The Phase 3 rename changed the line."

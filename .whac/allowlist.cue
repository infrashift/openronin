package whac

// Allowlist entries for false positives: test fixtures and documented examples.
// Rotate a real secret. Do not allowlist it.

allowlist: fingerprints: "whac1:749ebb951515d7c915e75af2abdf9c6d73502d14cfdc88314bf06ce6df1df2a5": "Test-only TLS key for helper/tlsutil/testdata/bad-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:8c7b24003012386af8b5df199b2a0e77f8cb00adbd63394fa12c409fab652436": "Test-only TLS key for helper/tlsutil/testdata/badRegion-client-bad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:9e5530a5699b8772de51e61e9b7b691d815cc8027cc83094f11f77cfaa0b174e": "Test-only TLS key for helper/tlsutil/testdata/badRegion-server-bad-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:bd1b76f035a3ba7cf4b6ab405ed4e3944644b72fc7d67a7677a37704f7db79eb": "Test-only TLS key for helper/tlsutil/testdata/global-client-ronin-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:e4ed963cc4b1108328b4081a893621e2e3cc90e5bf10e969ce6cffd1facfd6a1": "Test-only TLS key for helper/tlsutil/testdata/global-server-ronin-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:a9fe0cd5febe077183449f8cdf10993460d3b368137138bb54afa3889212ac34": "Test-only TLS key for helper/tlsutil/testdata/ronin-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:ee4fd1294da79db1e612b663c665a96ac669cc0432bef2ed0160dd7aa70630ba": "Test-only TLS key for helper/tlsutil/testdata/regionFoo-client-ronin-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:57abee5cca4aa7e9935be8619985b5d5830a82ef5ac8e010ae1c1e4c339eb920": "Test-only TLS key for helper/tlsutil/testdata/regionFoo-server-ronin-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

allowlist: fingerprints: "whac1:6b306fe40e0ea5de18d4e0f54b1e5b9a268e5159cfff5fea47e0bdb57ed36bea": "Test-only TLS key for helper/tlsutil/testdata/whitespace-agent-ca-key.pem; the key protects no real system (helper/tlsutil/testdata/README.md)."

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

allowlist: fingerprints: "whac1:62217599bfc23a23ec759bc38fef96cdec266dd91b04a788c85092a1ef3296b0": "Example TLS key for dev/tls_cluster/certs/foo-cli-ronin-key.pem in the dev TLS cluster; the key protects no real system."

allowlist: fingerprints: "whac1:4de1da2fd2692416795818ea4827e42df444f41a9443b51076025beb34d2b2ca": "Example TLS key for dev/tls_cluster/certs/foo-client-ronin-key.pem in the dev TLS cluster; the key protects no real system."

allowlist: fingerprints: "whac1:d0c221c7549c9ef5b4966893456ca413da8f417b0fceecae29dc55b6eb21dfcf": "Example TLS key for dev/tls_cluster/certs/foo-server-ronin-key.pem in the dev TLS cluster; the key protects no real system."

allowlist: fingerprints: "whac1:6fe782a7b51387dbb3ebc61ce8a4af6b35f39e1d683a14bb01571b1240e96e50": "Example TLS key for dev/tls_cluster/certs/ronin-agent-ca-key.pem in the dev TLS cluster; the key protects no real system."

allowlist: fingerprints: "whac1:082d4e9cff75c415dff33a59a0fb99239ac3471418dfd36933ca0c6921ea4890": "Function call, not a value, in command/job_plan.go, job_revert.go, job_run.go and job_validate.go: vaultToken = vaultTokenFromEnv() reads BAO_TOKEN or VAULT_TOKEN at run time (ADR-0026)."

allowlist: fingerprints: "whac1:46f0ecf019f2f8d299f90f2c851b484de44dffd8530f93cfaf14cea0ebd6b75f": "Name, not a value, in client/fingerprint/ec2_metadata.go: ec2TokenHeader is the name of the IMDSv2 HTTP header X-aws-ec2-metadata-token."

allowlist: fingerprints: "whac1:3bdb9bc0b4987187d3100c2052329c92cbe0c21aeb520f6bd2dda4cf028815b9": "Function call, not a value, in client/fingerprint/ec2_metadata.go: m.token = strings.TrimSpace(token) keeps the IMDSv2 session token that the metadata service returns at run time."

allowlist: fingerprints: "whac1:01feb250ac9247d77598ae7f37b771eecd8ae68bf267f480bad88e2bcc8a46a1": "Variable name, not a value, in nomad/node_endpoint_test.go (two tests): validDefaultToken gets the result of mock.CreatePolicyAndToken; it is not a secret."

allowlist: fingerprints: "whac1:08d913e61f4d33f0cc16fe8e1e4e55462bee82fc723fa83ca7bb25fd42701d74": "Field name, not a value, in client/allocrunner/taskrunner/template/template.go: conf.Miso.Token gets the address of the Miso.Token setting at run time (ADR-0040)."

allowlist: fingerprints: "whac1:0e733ad8c67165725501a9c5fb2410b92903a40e36dd218a6aa4345484d23aad": "Field name, not a value, in client/allocrunner/taskrunner/template/template.go: conf.Miso.Auth gets a struct for the Miso.Auth setting at run time (ADR-0040)."

allowlist: fingerprints: "whac1:ef44b2dc3e00426ac7292f9b81e74bad32f9c0d26a377bf266cad1a832d95b90": "Field name, not a value, in client/allocrunner/taskrunner/template/template.go: conf.OpenBao.Token gets the address of the task token at run time (ADR-0040)."

allowlist: fingerprints: "whac1:4ff3b423cf5fa8e6c7ae1075ef2a53b9bc8c51466d5ffc18d8979f7179ab866c": "Constant name, not a value, in nomad/job_endpoint_register_test.go: request.Job.MisoToken gets the name of a mock token of the test. The Phase 10 rename changed the line."

allowlist: fingerprints: "whac1:e9400417ce95dfc001d8588cd14c4b6c63690aaa36b1e8dfd79e16223a6aaa88": "Constant name, not a value, in nomad/job_endpoint_register_test.go: request.Job.MisoToken gets the name of a mock token of the test. The Phase 10 rename changed the line."

allowlist: fingerprints: "whac1:784febd546a4ffff17e26c2bc28761906800a0031e7d7de5c17635af6ee327b1": "Constant name, not a value, in nomad/job_endpoint_register_test.go: request.Job.MisoToken gets the name of a mock token of the test. The Phase 10 rename changed the line."

allowlist: fingerprints: "whac1:8a684c69a5bfa43b532b34b3a8181476ce38c070c5326ac3000bc66328785f45": "Constant name, not a value, in nomad/job_endpoint_register_test.go: request.Job.MisoToken gets the name of a mock token of the test. The Phase 10 rename changed the line."

allowlist: fingerprints: "whac1:6d56ad8e3f24b6ab193abb060292f1bc5e746eedd58e36dec74589e44b7a9755": "Constant name, not a value, in nomad/job_endpoint_register_test.go: request.Job.MisoToken gets the name of a mock token of the test. The Phase 10 rename changed the line."

allowlist: fingerprints: "whac1:5e916f4d591493ed1dbaa2a7ac9013dc889ae4da6349297eccceae2e3234a93d": "Constant name, not a value, in command/agent/miso_jwt_test.go:162: the name of the jwt auth method in OpenMiso."

allowlist: fingerprints: "whac1:b9c522ec10fe99bce7f4c5318aacdcdb229af390ecadaa4e14bde3be556f1149": "Shell expansion, not a value, in dev/miso/README.md: MISO_HTTP_TOKEN gets the content of the file management-token that the user makes with uuidgen (ADR-0046)."

allowlist: fingerprints: "whac1:72271b6feadb77f1deab2c0a147171f69fb1b7e3183c60be99e920f1db239bb3": "File path, not a value, in dev/miso/agent.cue: TokenFile names the file management-token that the user makes with uuidgen. dev/miso/.gitignore keeps the file out of git (ADR-0046)."

allowlist: fingerprints: "whac1:6dfdf72a43289d9dcaf6224444e2b6b87ff72bf4b6839cc093bd8405f55f043a": "Name, not a value, in nomad/structs/config/miso_jwt.go and docs/agent-configuration.md: jwt-ronin-gateways is the default name of the gateway auth method in OpenMiso (ADR-0052)."

allowlist: fingerprints: "whac1:62dc16c7418044355fa28dacd27de240fdc8342682833ddafe6f741609cd8550": "Constant name, not a value, in command/agent/miso_jwt_test.go: config.DefaultMisoGatewayAuthMethod is the name of the gateway auth method in OpenMiso (ADR-0052)."

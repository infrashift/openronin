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

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

Region:   "foo"
DataDir:  "/tmp/server1"
LogLevel: "DEBUG"
Server: {
	Enabled:         true
	BootstrapExpect: 1
}
TLSConfig: {
	EnableHTTP:           true
	EnableRPC:            true
	VerifyServerHostname: true
	CAFile:               "certs/ronin-agent-ca.pem"
	CertFile:             "certs/foo-server-ronin.pem"
	KeyFile:              "certs/foo-server-ronin-key.pem"
	VerifyHTTPSClient:    true
}

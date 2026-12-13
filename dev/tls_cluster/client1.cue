// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

Region:   "foo"
DataDir:  "/tmp/client1"
LogLevel: "DEBUG"
Ports: HTTP: 5656
Client: {
	Enabled: true
	Servers: ["127.0.0.1:4647"]
}
TLSConfig: {
	EnableHTTP:           true
	EnableRPC:            true
	VerifyServerHostname: true
	CAFile:               "certs/ronin-agent-ca.pem"
	CertFile:             "certs/foo-client-ronin.pem"
	KeyFile:              "certs/foo-client-ronin-key.pem"
	VerifyHTTPSClient:    true
}

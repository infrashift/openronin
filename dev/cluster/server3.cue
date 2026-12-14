// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

NodeName: "server3"
DataDir:  "/tmp/nomad-dev-cluster/server3"
LogLevel: "DEBUG"
Ports: {
	HTTP: 6646
	RPC:  6647
	Serf: 6648
}
Server: {
	Enabled:         true
	BootstrapExpect: 3
	ServerJoin: RetryJoin: ["127.0.0.1:4648", "127.0.0.1:5648"]
}

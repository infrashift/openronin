// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

NodeName: "server2"
DataDir:  "/tmp/nomad-dev-cluster/server2"
LogLevel: "DEBUG"
Ports: {
	HTTP: 5646
	RPC:  5647
	Serf: 5648
}
Server: {
	Enabled:         true
	BootstrapExpect: 3
	ServerJoin: RetryJoin: ["127.0.0.1:4648", "127.0.0.1:6648"]
}

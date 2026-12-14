// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

NodeName: "server1"
DataDir:  "/tmp/nomad-dev-cluster/server1"
LogLevel: "DEBUG"
Server: {
	Enabled:         true
	BootstrapExpect: 3
	ServerJoin: RetryJoin: ["127.0.0.1:5648", "127.0.0.1:6648"]
}

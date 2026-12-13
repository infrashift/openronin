// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

NodeName:    "client2"
DataDir:     "/tmp/nomad-dev-cluster/client2"
LogLevel:    "DEBUG"
EnableDebug: true
Ports: HTTP: 8646
Client: {
	Enabled: true
	Meta: tag:             "foo"
	ServerJoin: RetryJoin: ["127.0.0.1:4647", "127.0.0.1:5647", "127.0.0.1:6647"]
}
Plugins: [
	{
		Name: "raw_exec"
		Config: enabled: true
	},
]

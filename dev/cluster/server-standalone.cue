// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

NodeName: "serverstandalone"
DataDir:  "/tmp/nomad-dev-cluster/serverstandalone"
LogLevel: "DEBUG"
Server: {
	Enabled:         true
	BootstrapExpect: 1
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

Client: MemoryMB: 5555
Plugins: [
	{
		Name: "docker"
		Config: allow_privileged: true
	},
	{
		Name: "raw_exec"
		Config: enabled: true
	},
]

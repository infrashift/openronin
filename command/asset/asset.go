// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package asset

import _ "embed"

//go:embed example.cue
var JobExample []byte

//go:embed example-short.cue
var JobExampleShort []byte

//go:embed connect.cue
var JobConnect []byte

//go:embed connect-short.cue
var JobConnectShort []byte

//go:embed pool.cue
var NodePoolSpec []byte

// QuotaSpec is the example quota spec of "ronin quota init" (ADR-0043).
const QuotaSpec = `// An example quota specification. Apply it with "ronin quota apply". A
// namespace names the quota in its Quota field (ADR-0043). The field names
// are the names of the API JSON, with the same case.
Quota: {
	Name:        "example"
	Description: "Example quota"

	// Limit is the limit of the sum of the resources of the allocations of
	// the namespaces of the quota. A value of 0 gives no limit. A value of
	// -1 permits no use.
	Limit: {
		// CPU is in MHz. It counts the tasks that do not reserve cores.
		CPU: 4000

		// Cores is the number of reserved cores.
		Cores: 0

		// MemoryMB is the memory of the tasks.
		MemoryMB: 8192

		// MemoryMaxMB is the maximum memory of the tasks. A task without a
		// maximum adds its MemoryMB.
		MemoryMaxMB: 0
	}
}
`

// AdmissionPolicy is the example admission policy of "ronin admission policy
// init" (ADR-0044).
const AdmissionPolicy = `// An example admission policy. Apply it with "ronin admission policy apply".
// When a user registers or plans a job of the namespaces, the servers unify
// the CUE text in Policy with {"Job": <job>} (ADR-0044). The field names are
// the names of the API JSON, with the same case.
AdmissionPolicy: {
	Name:        "example"
	Description: "Each task uses the podman driver and at most 4096 MB of memory"
	Namespaces: ["*"]

	// "mandatory" refuses a job that does not obey the policy. "advisory"
	// gives a warning, and the job continues.
	EnforcementLevel: "advisory"

	Policy: """
		Job: TaskGroups: [...{
			Tasks: [...{
				Driver: "podman"
				Resources: MemoryMB: <=4096
			}]
		}]
		"""
}
`

// HostVolumeSpec is the example volume spec of "ronin volume init"
// (ADR-0049).
const HostVolumeSpec = `// An example dynamic host volume. Create it with "ronin volume create". A job
// uses it with a volume of the type "host" (ADR-0049). The field names are the
// names of the API JSON, with the same case.
Volume: {
	// Name is the Source of the volume in a job. A node has one volume with
	// the name.
	Name:      "example"
	Namespace: "default"

	// Backend is "directory" or "image". An image has a fixed size:
	//
	//	Backend: "image"
	//	SizeMB:  1024
	//	FSType:  "ext4" // or "xfs"
	Backend: "directory"

	// AccessMode is "single-writer", "multi-writer" or "reader-only".
	AccessMode: "single-writer"

	// The servers select a node of the pool that agrees with the
	// constraints. NodeID names one node.
	NodePool: "default"
	Constraints: [{
		LTarget: "${attr.kernel.name}"
		RTarget: "linux"
		Operand: "="
	}]

	// The mode and the owner of the volume directory.
	Mode: "0700"
	UID:  0
	GID:  0
}
`

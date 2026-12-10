// SPDX-License-Identifier: MPL-2.0

// OpenRonin overlay on the semscope nasa-p10 ruleset. The OKF wiki concept
// "NASA Power of 10 rule map for Go" records the reason for each change.
package overlay

exclude: {
	// Generators write these files. A change to a generator is checked instead.
	"nomad/structs/structs.generated.go": "codecgen output"
	"client/structs/structs.generated.go": "codecgen output"
	"command/agent/bindata_assetfs.go":    "go-bindata output"
	"*.pb.go":                             "protobuf output"
	// Test data holds inputs for tests, not product code.
	"testdata":       "test inputs"
	"test-fixtures":  "test inputs"
	"test-resources": "test inputs"
}

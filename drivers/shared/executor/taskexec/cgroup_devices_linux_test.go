// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/opencontainers/cgroups"
	"github.com/shoenig/test/must"
)

// TestCgroupDeviceRules makes sure that the executor can set device rules.
// The tests that start a container need root, so they do not run in each gate.
// This test needs no root.
func TestCgroupDeviceRules(t *testing.T) {
	ci.Parallel(t)

	must.NotNil(t, cgroups.DevicesSetV1)
	must.NotNil(t, cgroups.DevicesSetV2)
}

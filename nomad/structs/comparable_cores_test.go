// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestAllocatedResources_Comparable_AllCores makes sure that the reserved
// cores of all tasks count, also of tasks with a different lifecycle. The
// scheduler gives each task its own cores. An old bug kept only the larger
// set of cores, so the other cores looked free on the node.
func TestAllocatedResources_Comparable_AllCores(t *testing.T) {
	ci.Parallel(t)

	a := &AllocatedResources{
		Tasks: map[string]*AllocatedTaskResources{
			"main": {Cpu: AllocatedCpuResources{CpuShares: 2000, ReservedCores: []uint16{0, 1}}},
			"init": {Cpu: AllocatedCpuResources{CpuShares: 1000, ReservedCores: []uint16{2}}},
		},
		TaskLifecycles: map[string]*TaskLifecycleConfig{
			"main": nil,
			"init": {Hook: TaskLifecycleHookPrestart},
		},
	}

	c := a.Comparable()
	must.SliceContainsAll(t, []uint16{0, 1, 2}, c.Flattened.Cpu.ReservedCores)
	// Only one of the two tasks runs at a time, so the shares do not add.
	must.Eq(t, int64(2000), c.Flattened.Cpu.CpuShares)
}

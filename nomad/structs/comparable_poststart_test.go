// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestAllocatedResources_Comparable_Poststart makes sure that the resources of
// poststart tasks count with the main tasks. Poststart tasks run beside the
// main tasks. An old bug did not count them, so a node looked to have more
// free CPU and memory than it had.
func TestAllocatedResources_Comparable_Poststart(t *testing.T) {
	ci.Parallel(t)

	task := func(cpu, mem int64) *AllocatedTaskResources {
		return &AllocatedTaskResources{
			Cpu:    AllocatedCpuResources{CpuShares: cpu},
			Memory: AllocatedMemoryResources{MemoryMB: mem},
		}
	}
	a := &AllocatedResources{
		Tasks: map[string]*AllocatedTaskResources{
			"main":    task(1000, 512),
			"sidecar": task(200, 64),
			"oneshot": task(100, 32),
		},
		TaskLifecycles: map[string]*TaskLifecycleConfig{
			"main":    nil,
			"sidecar": {Hook: TaskLifecycleHookPoststart, Sidecar: true},
			"oneshot": {Hook: TaskLifecycleHookPoststart},
		},
	}

	c := a.Comparable()
	must.Eq(t, int64(1300), c.Flattened.Cpu.CpuShares)
	must.Eq(t, int64(608), c.Flattened.Memory.MemoryMB)
}

// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"fmt"
	"sort"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// fourGPUNode returns a node with one device group of four GPUs with the
// instance IDs GPU-0 to GPU-3.
func fourGPUNode() *structs.Node {
	n := devNode()
	gpus := n.NodeResources.Devices[0]
	gpus.Instances = nil
	for i := 0; i < 4; i++ {
		gpus.Instances = append(gpus.Instances, &structs.NodeDevice{
			ID:      fmt.Sprintf("GPU-%d", i),
			Healthy: true,
		})
	}
	return n
}

// TestDeviceAllocator_DeviceIDsConstraint makes sure that the allocator gives
// only the device instances that a "${device.ids}" constraint allows. An old
// bug used the constraint only to select the device group, and then gave any
// free instance of the group.
func TestDeviceAllocator_DeviceIDsConstraint(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name     string
		operand  string
		value    string
		count    uint64
		expected []string
	}{
		{"set_contains one ID", structs.ConstraintSetContains, "GPU-2", 1, []string{"GPU-2"}},
		{"set_contains_any", structs.ConstraintSetContainsAny, "GPU-1,GPU-3", 2, []string{"GPU-1", "GPU-3"}},
		{"set_contains_all", structs.ConstraintSetContainsAll, "GPU-0,GPU-3", 2, []string{"GPU-0", "GPU-3"}},
		{"regexp", structs.ConstraintRegex, "^GPU-[01]$", 2, []string{"GPU-0", "GPU-1"}},
		{"not equal", "!=", "GPU-0", 3, []string{"GPU-1", "GPU-2", "GPU-3"}},
		{"not enough allowed instances", structs.ConstraintSetContainsAny, "GPU-1,GPU-3", 3, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Map order changes from run to run, so try many times.
			for try := 0; try < 20; try++ {
				_, ctx := testContext(t)
				d := newDeviceAllocator(ctx, fourGPUNode())
				ask := deviceRequest("gpu", tc.count, []*structs.Constraint{{
					LTarget: "${device.ids}",
					Operand: tc.operand,
					RTarget: tc.value,
				}}, nil)

				out, _, err := d.AssignDevice(ask)
				if tc.expected == nil {
					must.Error(t, err)
					continue
				}
				must.NoError(t, err)
				got := append([]string(nil), out.DeviceIDs...)
				sort.Strings(got)
				must.Eq(t, tc.expected, got)
			}
		})
	}
}

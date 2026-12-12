// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestGenericStack_HostVolumesPerNode makes sure that the scheduler checks the
// host volumes of each node. The host volumes are not part of the computed
// node class. An old bug cached the result of the host volume check for the
// computed class. So a node without the volume made all nodes of the class
// ineligible, and a node with the volume made all of them eligible.
func TestGenericStack_HostVolumesPerNode(t *testing.T) {
	ci.Parallel(t)

	newNode := func(withVolume bool) *structs.Node {
		n := mock.Node()
		if withVolume {
			n.HostVolumes = map[string]*structs.ClientHostVolumeConfig{"data": {Name: "data"}}
		}
		must.NoError(t, n.ComputeClass())
		return n
	}
	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Volumes = map[string]*structs.VolumeRequest{
		"data": {Name: "data", Type: structs.VolumeTypeHost, Source: "data"},
	}

	cases := []struct {
		name  string
		order []bool
	}{
		{name: "node without the volume first", order: []bool{false, true}},
		{name: "node with the volume first", order: []bool{true, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ctx := testContext(t)
			nodes := make([]*structs.Node, 0, len(tc.order))
			var want string
			for _, withVolume := range tc.order {
				n := newNode(withVolume)
				if withVolume {
					want = n.ID
				}
				nodes = append(nodes, n)
			}
			must.Eq(t, nodes[0].ComputedClass, nodes[1].ComputedClass)

			stack := NewGenericStack(false, ctx)
			stack.SetNodes(nodes)
			stack.SetJob(job)
			var got []string
			for i := 0; i < len(nodes); i++ {
				option := stack.Select(tg, &SelectOptions{AllocName: structs.AllocName(job.ID, tg.Name, uint(i))})
				if option == nil {
					break
				}
				got = append(got, option.Node.ID)
				// Select the next node in the next pass.
				stack.SetNodes(removeNode(nodes, option.Node.ID))
			}
			must.Eq(t, []string{want}, got)
		})
	}
}

// removeNode returns the nodes without the node with the ID id.
func removeNode(nodes []*structs.Node, id string) []*structs.Node {
	out := make([]*structs.Node, 0, len(nodes))
	for _, n := range nodes {
		if n.ID != id {
			out = append(out, n)
		}
	}
	return out
}

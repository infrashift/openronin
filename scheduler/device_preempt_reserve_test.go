// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestPreemption_DevicesForTwoTasks makes sure that the scheduler can preempt
// allocations for the devices of more than one task of a group. An old bug
// made a new device allocator after it preempted allocations, but it kept the old
// allocator for the next device requests. The old allocator still counted the
// preempted allocations, so the next request failed. The new allocator also
// lost the devices of the earlier tasks, so two tasks could get one device.
func TestPreemption_DevicesForTwoTasks(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name string
		// lowDevices are the devices of the low priority allocation.
		lowDevices []string
	}{
		{name: "both devices preempted", lowDevices: []string{"dev0", "dev1"}},
		{name: "second task preempts", lowDevices: []string{"dev1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHarness(t)
			node := mock.NvidiaNode()
			node.NodeResources.Devices[0].Instances = []*structs.NodeDevice{
				{ID: "dev0", Healthy: true},
				{ID: "dev1", Healthy: true},
			}
			must.NoError(t, h.State.UpsertNode(structs.MsgTypeTestSetup, h.NextIndex(), node))

			low := mock.Job()
			low.Priority = 5
			low.TaskGroups[0].Count = 1
			low.TaskGroups[0].Networks = nil
			low.TaskGroups[0].Tasks[0].Services = nil
			low.TaskGroups[0].Tasks[0].Resources.Devices = structs.ResourceDevices{{
				Name: "gpu", Count: uint64(len(tc.lowDevices)),
			}}
			must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, low))
			lowAlloc := createAllocWithDevice(uuid.Generate(), low, low.TaskGroups[0].Tasks[0].Resources,
				&structs.AllocatedDeviceResource{
					Type: "gpu", Vendor: "nvidia", Name: "1080ti", DeviceIDs: tc.lowDevices,
				})
			lowAlloc.NodeID = node.ID
			must.NoError(t, h.State.UpsertAllocs(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Allocation{lowAlloc}))

			high := mock.Job()
			high.Priority = 100
			high.TaskGroups[0].Count = 1
			high.TaskGroups[0].Networks = nil
			task := high.TaskGroups[0].Tasks[0]
			task.Services = nil
			task.Resources.CPU = 100
			task.Resources.MemoryMB = 64
			task.Resources.Devices = structs.ResourceDevices{{Name: "gpu", Count: 1}}
			second := task.Copy()
			second.Name = "second"
			high.TaskGroups[0].Tasks = append(high.TaskGroups[0].Tasks, second)
			must.NoError(t, h.State.UpsertJob(structs.MsgTypeTestSetup, h.NextIndex(), nil, high))

			eval := &structs.Evaluation{
				Namespace:   structs.DefaultNamespace,
				ID:          uuid.Generate(),
				Priority:    high.Priority,
				TriggeredBy: structs.EvalTriggerJobRegister,
				JobID:       high.ID,
				Status:      structs.EvalStatusPending,
			}
			must.NoError(t, h.State.UpsertEvals(structs.MsgTypeTestSetup, h.NextIndex(), []*structs.Evaluation{eval}))
			must.NoError(t, h.Process(NewServiceScheduler, eval))

			must.Len(t, 1, h.Plans)
			placed := h.Plans[0].NodeAllocation[node.ID]
			must.Len(t, 1, placed, must.Sprint("the scheduler did not place the allocation"))
			must.MapContainsKey(t, h.Plans[0].NodePreemptions, node.ID)

			seen := map[string]bool{}
			for name, tr := range placed[0].AllocatedResources.Tasks {
				must.Len(t, 1, tr.Devices, must.Sprintf("task %s", name))
				for _, id := range tr.Devices[0].DeviceIDs {
					must.False(t, seen[id], must.Sprintf("two tasks got device %s", id))
					seen[id] = true
				}
			}
		})
	}
}

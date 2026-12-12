// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package mock

import (
	"math/rand"

	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
)

// The group network of Alloc.
const (
	allocNetworkMode = "host"
	allocDevice      = "eth0"
	allocIP          = "192.168.0.100"
	allocPortAdmin   = "admin"
	allocPortHTTP    = "http"
)

func Alloc() *structs.Allocation {
	job := Job()
	alloc := &structs.Allocation{
		ID:        uuid.Generate(),
		EvalID:    uuid.Generate(),
		NodeID:    "12345678-abcd-efab-cdef-123456789abc",
		Namespace: structs.DefaultNamespace,
		TaskGroup: "web",

		// TODO Remove once clientv2 gets merged

		AllocatedResources: &structs.AllocatedResources{
			Tasks: map[string]*structs.AllocatedTaskResources{
				"web": {
					Cpu: structs.AllocatedCpuResources{
						CpuShares: 500,
					},
					Memory: structs.AllocatedMemoryResources{
						MemoryMB: 256,
					},
				},
			},
			Shared: structs.AllocatedSharedResources{
				DiskMB: 150,
				Networks: []*structs.NetworkResource{
					{
						Mode:          allocNetworkMode,
						Device:        allocDevice,
						IP:            allocIP,
						ReservedPorts: []structs.Port{{Label: allocPortAdmin, Value: 5000}},
						MBits:         50,
						DynamicPorts:  []structs.Port{{Label: allocPortHTTP, Value: 9876}},
					},
				},
				Ports: structs.AllocatedPorts{
					{Label: allocPortAdmin, Value: 5000, HostIP: allocIP},
					{Label: allocPortHTTP, Value: 9876, HostIP: allocIP},
				},
			},
		},
		Job:           job,
		DesiredStatus: structs.AllocDesiredStatusRun,
		ClientStatus:  structs.AllocClientStatusPending,
	}
	alloc.JobID = alloc.Job.ID
	alloc.Canonicalize()
	return alloc
}

func MinAlloc() *structs.Allocation {
	job := MinJob()
	group := job.TaskGroups[0]
	task := group.Tasks[0]
	return &structs.Allocation{
		ID:            uuid.Generate(),
		EvalID:        uuid.Generate(),
		NodeID:        uuid.Generate(),
		Job:           job,
		TaskGroup:     group.Name,
		ClientStatus:  structs.AllocClientStatusPending,
		DesiredStatus: structs.AllocDesiredStatusRun,
		AllocatedResources: &structs.AllocatedResources{
			Tasks: map[string]*structs.AllocatedTaskResources{
				task.Name: {
					Cpu: structs.AllocatedCpuResources{
						CpuShares: 100,
					},
					Memory: structs.AllocatedMemoryResources{
						MemoryMB: 256,
					},
				},
			},
			Shared: structs.AllocatedSharedResources{
				DiskMB: 150,
			},
		},
	}
}

func AllocWithoutReservedPort() *structs.Allocation {
	alloc := Alloc()
	shared := &alloc.AllocatedResources.Shared
	shared.Networks[0].ReservedPorts = nil
	shared.Ports = structs.AllocatedPorts{
		{Label: allocPortHTTP, Value: 9876, HostIP: shared.Networks[0].IP},
	}

	return alloc
}

// setAllocNetwork sets the IP address and the dynamic "http" port of the
// group network of a mock allocation.
func setAllocNetwork(alloc *structs.Allocation, ip string, httpPort int) {
	shared := &alloc.AllocatedResources.Shared
	shared.Networks[0].IP = ip
	shared.Networks[0].DynamicPorts = []structs.Port{{Label: allocPortHTTP, Value: httpPort}}
	for i := range shared.Ports {
		shared.Ports[i].HostIP = ip
		if shared.Ports[i].Label == allocPortHTTP {
			shared.Ports[i].Value = httpPort
		}
	}
}

func AllocForNode(n *structs.Node) *structs.Allocation {
	nodeIP := n.NodeResources.NodeNetworks[0].Addresses[0].Address

	dynamicPortRange := structs.DefaultMaxDynamicPort - structs.DefaultMinDynamicPort
	randomDynamicPort := rand.Intn(dynamicPortRange) + structs.DefaultMinDynamicPort

	alloc := Alloc()
	alloc.NodeID = n.ID

	setAllocNetwork(alloc, nodeIP, randomDynamicPort)

	return alloc

}

func AllocForNodeWithoutReservedPort(n *structs.Node) *structs.Allocation {
	nodeIP := n.NodeResources.NodeNetworks[0].Addresses[0].Address

	dynamicPortRange := structs.DefaultMaxDynamicPort - structs.DefaultMinDynamicPort
	randomDynamicPort := rand.Intn(dynamicPortRange) + structs.DefaultMinDynamicPort

	alloc := AllocWithoutReservedPort()
	alloc.NodeID = n.ID

	setAllocNetwork(alloc, nodeIP, randomDynamicPort)

	return alloc
}

func SysBatchAlloc() *structs.Allocation {
	job := SystemBatchJob()
	return &structs.Allocation{
		ID:        uuid.Generate(),
		EvalID:    uuid.Generate(),
		NodeID:    "12345678-abcd-efab-cdef-123456789abc",
		Namespace: structs.DefaultNamespace,
		TaskGroup: "pinger",
		AllocatedResources: &structs.AllocatedResources{
			Tasks: map[string]*structs.AllocatedTaskResources{
				"ping-example": {
					Cpu:    structs.AllocatedCpuResources{CpuShares: 500},
					Memory: structs.AllocatedMemoryResources{MemoryMB: 256},
				},
			},
			Shared: structs.AllocatedSharedResources{DiskMB: 150},
		},
		Job:           job,
		JobID:         job.ID,
		DesiredStatus: structs.AllocDesiredStatusRun,
		ClientStatus:  structs.AllocClientStatusPending,
	}
}

func SystemAlloc() *structs.Allocation {
	alloc := &structs.Allocation{
		ID:        uuid.Generate(),
		EvalID:    uuid.Generate(),
		NodeID:    "12345678-abcd-efab-cdef-123456789abc",
		Namespace: structs.DefaultNamespace,
		TaskGroup: "web",

		// TODO Remove once clientv2 gets merged

		AllocatedResources: &structs.AllocatedResources{
			Tasks: map[string]*structs.AllocatedTaskResources{
				"web": {
					Cpu: structs.AllocatedCpuResources{
						CpuShares: 500,
					},
					Memory: structs.AllocatedMemoryResources{
						MemoryMB: 256,
					},
				},
			},
			Shared: structs.AllocatedSharedResources{
				DiskMB: 150,
				Networks: []*structs.NetworkResource{
					{
						Mode:          allocNetworkMode,
						Device:        allocDevice,
						IP:            allocIP,
						ReservedPorts: []structs.Port{{Label: allocPortAdmin, Value: 5000}},
						MBits:         50,
						DynamicPorts:  []structs.Port{{Label: allocPortHTTP, Value: 9876}},
					},
				},
				Ports: structs.AllocatedPorts{
					{Label: allocPortAdmin, Value: 5000, HostIP: allocIP},
					{Label: allocPortHTTP, Value: 9876, HostIP: allocIP},
				},
			},
		},
		Job:           SystemJob(),
		DesiredStatus: structs.AllocDesiredStatusRun,
		ClientStatus:  structs.AllocClientStatusPending,
	}
	alloc.JobID = alloc.Job.ID
	return alloc
}

// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"io"
	"testing"
	"time"

	consulapi "github.com/infrashift/openmiso/api"
	"github.com/infrashift/openmiso/sdk/testutil"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestConsul_GroupNamespace uses a real OpenMiso agent. It checks that the
// services and the sidecars of a group go to the OpenMiso namespace of the
// group. It also checks that the agent removes them from there.
func TestConsul_GroupNamespace(t *testing.T) {
	ci.Parallel(t)

	server, err := testutil.NewTestServerConfigT(t, func(c *testutil.TestServerConfig) {
		if !testing.Verbose() {
			c.Stdout = io.Discard
			c.Stderr = io.Discard
		}
	})
	must.NoError(t, err)
	t.Cleanup(func() {
		if stopErr := server.Stop(); stopErr != nil {
			t.Logf("failed to stop the OpenMiso server: %v", stopErr)
		}
	})
	server.WaitForLeader(t)

	conf := consulapi.NewConfig()
	conf.Address = server.HTTPAddr
	client, err := consulapi.NewClient(conf)
	must.NoError(t, err)
	_, _, err = client.Namespaces().Create(&consulapi.Namespace{Name: "team-a"}, nil)
	must.NoError(t, err)

	namespaces := NewNamespacesClient(client.Namespaces(), testlog.Logger(t))
	serviceClient := NewServiceClient(client.Agent(), namespaces, testlog.Logger(t), true)
	serviceClient.periodicInterval = 50 * time.Millisecond
	serviceClient.deregisterProbationExpiry = time.Time{}
	go serviceClient.Run()
	t.Cleanup(func() { must.NoError(t, serviceClient.Shutdown()) })

	alloc := mock.Alloc()
	alloc.AllocatedResources.Shared.Networks = []*structs.NetworkResource{{
		Mode:         "bridge",
		IP:           "10.0.0.1",
		DynamicPorts: []structs.Port{{Label: "connect-proxy-web", Value: 9999, To: 9998}},
	}}
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
	tg.Miso = &structs.Miso{Namespace: "team-a"}
	tg.Services = []*structs.Service{{
		Name:      "web",
		PortLabel: "9999",
		Connect:   &structs.ConsulConnect{SidecarService: &structs.ConsulSidecarService{}},
	}}
	must.Eq(t, "team-a", alloc.MisoNamespace())

	workload := BuildAllocServices(mock.Node(), alloc, NoopRestarter())
	workload.ProviderNamespace = alloc.ServiceProviderNamespace()
	must.NoError(t, serviceClient.RegisterWorkload(workload))

	// count gives the number of services of the namespace in the agent.
	count := func(namespace string) int {
		services, err := client.Agent().ServicesWithFilterOpts("", &consulapi.QueryOptions{Namespace: namespace})
		must.NoError(t, err)
		return len(services)
	}
	waitFor := func(n int) {
		must.Wait(t, wait.InitialSuccess(
			wait.BoolFunc(func() bool { return count("team-a") == n }),
			wait.Timeout(10*time.Second),
			wait.Gap(100*time.Millisecond),
		))
	}

	waitFor(2)
	must.Zero(t, count("default"))

	// The periodic sync must not remove the services.
	time.Sleep(10 * serviceClient.periodicInterval)
	must.Eq(t, 2, count("team-a"))

	serviceClient.RemoveWorkload(workload)
	waitFor(0)
}

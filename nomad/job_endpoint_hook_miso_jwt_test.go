// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// TestJobEndpoint_Register_MisoIdentity checks that the server adds the
// identity miso_default to the sidecar task that the Connect hook adds, and
// not to the other tasks (ADR-0046).
func TestJobEndpoint_Register_MisoIdentity(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
		c.ConsulConfig.DefaultIdentity = &config.MisoIdentityConfig{Audience: []string{"miso"}, TTL: 30 * time.Minute}
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Networks = structs.Networks{{Mode: "bridge"}}
	tg.Tasks[0].Services = nil
	tg.Services = []*structs.Service{{
		Name:      "web",
		PortLabel: "8080",
		Connect:   &structs.ConsulConnect{SidecarService: &structs.ConsulSidecarService{}},
	}}
	req := &structs.JobRegisterRequest{
		Job:          job,
		WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
	}
	var resp structs.JobRegisterResponse

	// A second register keeps one identity.
	for range 2 {
		must.NoError(t, msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp))
		stored, err := s1.fsm.State().JobByID(nil, job.Namespace, job.ID)
		must.NoError(t, err)
		must.SliceLen(t, 2, stored.TaskGroups[0].Tasks)
		must.SliceEmpty(t, stored.TaskGroups[0].Tasks[0].Identities)

		sidecar := stored.TaskGroups[0].Tasks[1]
		must.True(t, sidecar.UsesConnectSidecar())
		must.Eq(t, []*structs.WorkloadIdentity{{
			Name:     structs.WorkloadIdentityMisoName,
			Audience: []string{"miso"},
			TTL:      30 * time.Minute,
		}}, sidecar.Identities)
	}
}

// TestJobMisoIdentityHook_Declared checks that a Connect task keeps the
// identity miso_default that it declares, and the default settings.
func TestJobMisoIdentityHook_Declared(t *testing.T) {
	ci.Parallel(t)

	hook := jobMisoIdentityHook{srv: &Server{config: &Config{}}}
	job := mock.ConnectNativeJob("host")
	task := job.TaskGroups[0].Tasks[0]
	task.Kind = structs.NewTaskKind(structs.ConnectNativePrefix, "web")

	_, warnings, err := hook.Mutate(job)
	must.NoError(t, err)
	must.SliceEmpty(t, warnings)
	wi := task.IdentityByName(structs.WorkloadIdentityMisoName)
	must.NotNil(t, wi)
	must.Eq(t, []string{config.DefaultMisoAudience}, wi.Audience)
	must.Eq(t, structs.WorkloadIdentityDefaultTTL, wi.TTL)

	declared := &structs.WorkloadIdentity{Name: structs.WorkloadIdentityMisoName, Audience: []string{"a"}, TTL: time.Minute}
	task.Identities = []*structs.WorkloadIdentity{declared}
	_, _, err = hook.Mutate(job)
	must.NoError(t, err)
	must.Eq(t, []*structs.WorkloadIdentity{declared}, task.Identities)
}

// TestJobMisoIdentityHook_OrdinaryTask checks that a task that is not a
// Connect task gets miso_default only when it declares it (ADR-0050). The
// hook sets the audience of a declaration without one.
func TestJobMisoIdentityHook_OrdinaryTask(t *testing.T) {
	ci.Parallel(t)

	conf := &Config{ConsulConfig: &config.ConsulConfig{
		DefaultIdentity: &config.MisoIdentityConfig{Audience: []string{"miso"}},
	}}
	hook := jobMisoIdentityHook{srv: &Server{config: conf}}
	job := mock.Job()
	job.TaskGroups[0].Tasks = append(job.TaskGroups[0].Tasks, job.TaskGroups[0].Tasks[0].Copy())
	declares, other := job.TaskGroups[0].Tasks[0], job.TaskGroups[0].Tasks[1]
	other.Name = "other"
	other.Services = nil
	declares.Identities = []*structs.WorkloadIdentity{{Name: structs.WorkloadIdentityMisoName, TTL: time.Hour}}

	_, warnings, err := hook.Mutate(job)
	must.NoError(t, err)
	must.SliceEmpty(t, warnings)
	must.Eq(t, []*structs.WorkloadIdentity{{
		Name:     structs.WorkloadIdentityMisoName,
		Audience: []string{"miso"},
		TTL:      time.Hour,
	}}, declares.Identities)
	must.SliceEmpty(t, other.Identities)
	must.NoError(t, job.Validate())
}

// SPDX-License-Identifier: MPL-2.0

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	structsconfig "github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// fakeRBDTool writes a program that acts as the rbd tool for one image,
// rbd/pg-data. It writes each map and unmap to the log file. It returns the
// paths of the program and the log.
func fakeRBDTool(t *testing.T) (tool, log string) {
	t.Helper()
	dir := t.TempDir()
	tool, log = filepath.Join(dir, "rbd"), filepath.Join(dir, "log")
	mapped := filepath.Join(dir, "mapped")
	script := fmt.Sprintf(`#!/bin/sh
case "$1 $2" in
"device list")
  if [ -e %[1]q ]; then
    echo '[{"pool":"rbd","namespace":"","name":"pg-data","snap":"-","device":"/dev/rbd-test"}]'
  else
    echo '[]'
  fi ;;
"device map") : > %[1]q; echo map >> %[2]q; echo /dev/rbd-test ;;
"device unmap") rm -f %[1]q; echo unmap >> %[2]q ;;
*) exit 1 ;;
esac
`, mapped, log)
	must.NoError(t, os.WriteFile(tool, []byte(script), 0o700)) //nolint:gosec // G306: the test runs this program.
	return tool, log
}

// TestClient_RBDVolumeWithACLs runs a job with an RBD volume through a server
// and a client with ACLs on (F45). The token has the submit-job capability
// and an rbd_volume rule. The rbd tool is a fake, and the volume is in block
// mode, so the test does not need root.
func TestClient_RBDVolumeWithACLs(t *testing.T) {
	ci.Parallel(t)

	s1, addr, _, cleanupS1 := testACLServer(t, func(c *nomad.Config) { c.Region = "global" })
	t.Cleanup(cleanupS1)
	testutil.WaitForLeader(t, s1.RPC)

	tool, log := fakeRBDTool(t)
	c1, cleanup := TestClient(t, func(c *config.Config) {
		c.Servers = []string{addr}
		c.ACLEnabled = true
		c.Ceph = &structsconfig.CephConfig{RBDPath: tool, User: "ronin", KeyringFile: "/none", ConfigFile: "/none"}
	})
	t.Cleanup(func() { must.NoError(t, cleanup()) })

	// The kernel of the test host possibly has no rbd module, so the
	// fingerprinter does not set the attribute.
	c1.UpdateNode(func(n *structs.Node) { n.Attributes["ceph.rbd.version"] = "19.2.7" })
	c1.updateNode()

	token := mock.CreatePolicyAndToken(t, s1.State(), 1000, "rbd", mock.JoinPolicies(
		mock.NamespacePolicy(structs.DefaultNamespace, "write", nil),
		mock.RBDVolumePolicy("rbd/pg-*", "write", nil))).SecretID

	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Count = 1
	tg.Networks = nil
	tg.Services = nil
	tg.Tasks[0].Services = nil
	tg.Tasks[0].Driver = "mock_driver"
	tg.Tasks[0].Config = map[string]any{"run_for": "60s"}
	tg.Constraints, job.Constraints = nil, nil
	tg.Volumes = map[string]*structs.VolumeRequest{"data": {
		Name: "data", Type: structs.VolumeTypeRBD,
		RBD: &structs.RBDVolume{Pool: "rbd", Image: "pg-data", Mode: structs.RBDModeBlock},
	}}
	write := structs.WriteRequest{Region: "global", Namespace: job.Namespace, AuthToken: token}
	var resp structs.JobRegisterResponse
	must.NoError(t, s1.RPC("Job.Register", &structs.JobRegisterRequest{Job: job, WriteRequest: write}, &resp))

	eventually := func(what string, check func() error) {
		t.Helper()
		must.Wait(t, wait.InitialSuccess(wait.ErrorFunc(check),
			wait.Timeout(30*time.Second), wait.Gap(50*time.Millisecond)), must.Sprint(what))
	}
	claims := func() []*structs.RBDClaim {
		out, err := s1.State().RBDClaimsByVolume(nil, "rbd/pg-data")
		must.NoError(t, err)
		return out
	}
	eventually("the allocation runs", func() error {
		allocs, err := s1.State().AllocsByJob(nil, job.Namespace, job.ID, true)
		if err != nil {
			return err
		}
		if len(allocs) != 1 || allocs[0].ClientStatus != structs.AllocClientStatusRunning {
			return fmt.Errorf("%d allocations, and none runs", len(allocs))
		}
		return nil
	})
	must.Len(t, 1, claims())

	var stopped structs.JobDeregisterResponse
	must.NoError(t, s1.RPC("Job.Deregister",
		&structs.JobDeregisterRequest{JobID: job.ID, WriteRequest: write}, &stopped))
	eventually("the client releases the claim", func() error {
		if n := len(claims()); n != 0 {
			return fmt.Errorf("%d claims stay", n)
		}
		return nil
	})
	out, err := os.ReadFile(log) //nolint:gosec // G304: the test made the path.
	must.NoError(t, err)
	must.Eq(t, []string{"map", "unmap"}, strings.Fields(string(out)))
}

// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// rbdVolumeJob returns a job with one RBD volume on the image rbd/pg-data.
func rbdVolumeJob(readOnly bool, propagation string) *structs.Job {
	j := mock.Job()
	tg := j.TaskGroups[0]
	tg.Count = 1
	tg.Volumes = map[string]*structs.VolumeRequest{
		"data": {
			Name: "data", Type: structs.VolumeTypeRBD, ReadOnly: readOnly,
			RBD: &structs.RBDVolume{Pool: "rbd", Image: "pg-data"},
		},
	}
	tg.Tasks[0].VolumeMounts = []*structs.VolumeMount{
		{Volume: "data", Destination: "/data", PropagationMode: propagation},
	}
	return j
}

// TestJobEndpoint_Register_ACL_RBDVolume checks the rbd_volume rule at a job
// register (ADR-0048). Before the rule, the server refused each job with an
// RBD volume when ACLs were on, also with a management token (F45).
func TestJobEndpoint_Register_ACL_RBDVolume(t *testing.T) {
	ci.Parallel(t)

	s1, root, cleanup := TestACLServer(t, func(c *Config) { c.NumSchedulers = 0 })
	t.Cleanup(cleanup)
	testutil.WaitForLeader(t, s1.RPC)
	codec := rpcClient(t, s1)

	submit := mock.NamespacePolicy(structs.DefaultNamespace, "", []string{acl.NamespaceCapabilitySubmitJob})
	index := uint64(1000)
	token := func(name string, rules ...string) string {
		index += 10
		policy := mock.JoinPolicies(append(rules, submit)...)
		return mock.CreatePolicyAndToken(t, s1.State(), index, name, policy).SecretID
	}
	none := token("none")
	read := token("read", mock.RBDVolumePolicy("rbd/pg-*", "read", nil))
	write := token("write", mock.RBDVolumePolicy("rbd/pg-*", "write", nil))
	otherImage := token("other", mock.RBDVolumePolicy("rbd/web", "write", nil))
	hostRule := token("host", mock.HostVolumePolicy("*", "write", nil))
	deny := token("deny", mock.RBDVolumePolicy("rbd/pg-data", "deny", nil))

	const bidirectional = structs.VolumeMountPropagationBidirectional
	cases := []struct {
		name        string
		token       string
		readOnly    bool
		propagation string
		allowed     bool
	}{
		{name: "management", token: root.SecretID, allowed: true},
		{name: "management bidirectional", token: root.SecretID, propagation: bidirectional, allowed: true},
		{name: "no rule", token: none},
		{name: "no rule and read-only", token: none, readOnly: true},
		{name: "a host volume rule", token: hostRule},
		{name: "a rule of another image", token: otherImage},
		{name: "deny", token: deny, readOnly: true},
		{name: "read rule and writer", token: read},
		{name: "read rule and read-only", token: read, readOnly: true, allowed: true},
		{name: "read rule and bidirectional", token: read, readOnly: true, propagation: bidirectional},
		{name: "write rule and writer", token: write, allowed: true},
		{name: "write rule and read-only", token: write, readOnly: true, allowed: true},
		{name: "write rule and bidirectional", token: write, propagation: bidirectional, allowed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			job := rbdVolumeJob(tc.readOnly, tc.propagation)
			req := &structs.JobRegisterRequest{
				Job: job,
				WriteRequest: structs.WriteRequest{
					Region: "global", Namespace: job.Namespace, AuthToken: tc.token,
				},
			}
			var resp structs.JobRegisterResponse
			err := msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp)
			out, lookupErr := s1.State().JobByID(nil, job.Namespace, job.ID)
			must.NoError(t, lookupErr)
			if !tc.allowed {
				must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())
				must.Nil(t, out)
				return
			}
			must.NoError(t, err)
			must.NotNil(t, out)
		})
	}
}

// TestAuthorizeVolumes_UnknownType checks that no rule gives access to a
// volume of an unknown type, or to an RBD volume with no image.
func TestAuthorizeVolumes_UnknownType(t *testing.T) {
	ci.Parallel(t)

	management, err := acl.NewACL(true, nil)
	must.NoError(t, err)
	for _, vol := range []*structs.VolumeRequest{{Type: "csi", Source: "x"}, {Type: structs.VolumeTypeRBD}} {
		job := rbdVolumeJob(false, "")
		job.TaskGroups[0].Volumes["data"] = vol
		must.ErrorIs(t, authorizeVolumes(management, job), structs.ErrPermissionDenied)
	}
}

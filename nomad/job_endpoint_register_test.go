// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"

	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/command/agent/consul"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
)

// TestJobEndpoint_Register_Connect_AllowUnauthenticatedFalse checks the
// OpenMiso token of the user that submits a Connect job. The token must have
// write access to the service in the OpenMiso namespace of the group.
func TestJobEndpoint_Register_Connect_AllowUnauthenticatedFalse(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0 // Prevent automatic dequeue
		c.ConsulConfig.AllowUnauthenticated = pointer.Of(false)
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	const (
		missing   = "missing OpenMiso token"
		unknown   = "unable to read OpenMiso token: no such token"
		noAccess  = `insufficient OpenMiso ACL permissions to write service "service1"`
		useBanana = `OpenMiso ACL token requires using namespace "banana"`
		noDefault = `OpenMiso ACL token cannot use namespace "default"`
	)

	// OpenMiso gives no namespace for a token in "default", so the tokens
	// without a namespace and the tokens in "default" have the same results.
	// The policies have no rules for other namespaces.
	tokens := []struct {
		name, secretID string
		// The error for a group without a namespace, in "default" and in
		// "banana". An empty text means that the server accepts the job.
		unset, inDefault, inBanana string
	}{
		{"no token", "", missing, missing, missing},
		{"unknown token", uuid.Generate(), unknown, unknown, unknown},
		{"no namespace, no access", consul.ExampleOperatorTokenID3, noAccess, noAccess, noAccess},
		{"no namespace, access", consul.ExampleOperatorTokenID1, "", "", noAccess},
		{"default, no access", consul.ExampleOperatorTokenID20, noAccess, noAccess, noAccess},
		{"default, access", consul.ExampleOperatorTokenID21, "", "", noAccess},
		{"banana, no access", consul.ExampleOperatorTokenID10, useBanana, noDefault, noAccess},
		{"banana, access", consul.ExampleOperatorTokenID11, useBanana, noDefault, ""},
	}

	// check registers a job with the token in the namespace.
	check := func(t *testing.T, namespace, token, expected string) {
		job := mock.Job()
		tg := job.TaskGroups[0]
		tg.Networks[0].Mode = "bridge"
		tg.Services = []*structs.Service{{
			Name:      "service1", // matches consul.ExamplePolicyID1
			PortLabel: "8080",
			Connect:   &structs.ConsulConnect{SidecarService: &structs.ConsulSidecarService{}},
		}}
		// The test checks only the access to the Connect service.
		tg.Tasks[0].Services = nil
		if namespace != "" {
			tg.Miso = &structs.Miso{Namespace: namespace}
		}
		job.MisoToken = token

		req := &structs.JobRegisterRequest{
			Job:          job,
			WriteRequest: structs.WriteRequest{Region: "global", Namespace: job.Namespace},
		}
		var resp structs.JobRegisterResponse
		err := msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp)
		if expected != "" {
			must.EqError(t, err, "job-submitter OpenMiso token denied: "+expected)
			return
		}
		must.NoError(t, err)
		stored, err := s1.State().JobByID(nil, job.Namespace, job.ID)
		must.NoError(t, err)
		must.NotNil(t, stored)
		must.Eq(t, "", stored.MisoToken)
	}

	for _, tc := range tokens {
		t.Run(tc.name, func(t *testing.T) {
			check(t, "", tc.secretID, tc.unset)
			check(t, "default", tc.secretID, tc.inDefault)
			check(t, "banana", tc.secretID, tc.inBanana)
		})
	}
}

func TestJobEndpoint_Register_NodePool(t *testing.T) {
	ci.Parallel(t)

	s, cleanupS := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
	})
	defer cleanupS()
	codec := rpcClient(t, s)
	testutil.WaitForLeader(t, s.RPC)

	// Create test namespace.
	ns := mock.Namespace()
	nsReq := &structs.NamespaceUpsertRequest{
		Namespaces:   []*structs.Namespace{ns},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}
	var nsResp structs.GenericResponse
	err := msgpackrpc.CallWithCodec(codec, "Namespace.UpsertNamespaces", nsReq, &nsResp)
	must.NoError(t, err)

	// Create test node pool.
	pool := mock.NodePool()
	poolReq := &structs.NodePoolUpsertRequest{
		NodePools:    []*structs.NodePool{pool},
		WriteRequest: structs.WriteRequest{Region: "global"},
	}
	var poolResp structs.GenericResponse
	err = msgpackrpc.CallWithCodec(codec, "NodePool.UpsertNodePools", poolReq, &poolResp)
	must.NoError(t, err)

	testCases := []struct {
		name         string
		namespace    string
		nodePool     string
		expectedPool string
		expectedErr  string
	}{
		{
			name:         "job in default namespace uses default node pool",
			namespace:    structs.DefaultNamespace,
			nodePool:     "",
			expectedPool: structs.NodePoolDefault,
		},
		{
			name:         "job without node pool uses default node pool",
			namespace:    ns.Name,
			nodePool:     "",
			expectedPool: structs.NodePoolDefault,
		},
		{
			name:         "job can set node pool",
			namespace:    ns.Name,
			nodePool:     pool.Name,
			expectedPool: pool.Name,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			job := mock.Job()
			job.Namespace = tc.namespace
			job.NodePool = tc.nodePool

			req := &structs.JobRegisterRequest{
				Job: job,
				WriteRequest: structs.WriteRequest{
					Region:    "global",
					Namespace: job.Namespace,
				},
			}
			var resp structs.JobRegisterResponse
			err = msgpackrpc.CallWithCodec(codec, "Job.Register", req, &resp)

			if tc.expectedErr != "" {
				must.ErrorContains(t, err, tc.expectedErr)
			} else {
				must.NoError(t, err)

				got, err := s.State().JobByID(nil, job.Namespace, job.ID)
				must.NoError(t, err)
				must.Eq(t, tc.expectedPool, got.NodePool)
			}
		})
	}
}

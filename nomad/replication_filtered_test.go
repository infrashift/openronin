// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// TestLeader_Replicate_WeakTokenDoesNotDelete makes sure that a follower
// region does not delete objects when its replication token is not a
// management token. The list RPCs of the authoritative region give such a
// token only the objects that it can read. An old bug deleted each local
// object that was not in that list.
func TestLeader_Replicate_WeakTokenDoesNotDelete(t *testing.T) {
	ci.Parallel(t)

	s1, _, cleanupS1 := TestACLServer(t, func(c *Config) {
		c.Region = "region1"
		c.AuthoritativeRegion = "region1"
	})
	t.Cleanup(cleanupS1)
	testutil.WaitForLeader(t, s1.RPC)

	// A client token that can read the built-in objects and the objects with
	// the name "a", but not the objects with the name "b".
	weak := mock.CreatePolicyAndToken(t, s1.State(), 100, "a", `{
	"namespace": {
		"default": {"policy": "read"},
		"a": {"policy": "read"}
	},
	"node_pool": {
		"all": {"policy": "read"},
		"default": {"policy": "read"},
		"a": {"policy": "read"}
	}
}`)

	nsA, nsB := mock.Namespace(), mock.Namespace()
	nsA.Name, nsB.Name = "a", "b"
	must.NoError(t, s1.State().UpsertNamespaces(110, []*structs.Namespace{nsA, nsB}))
	poolA, poolB := mock.NodePool(), mock.NodePool()
	poolA.Name, poolB.Name = "a", "b"
	must.NoError(t, s1.State().UpsertNodePools(structs.MsgTypeTestSetup, 111,
		[]*structs.NodePool{poolA, poolB}))

	s2, _, cleanupS2 := TestACLServer(t, func(c *Config) {
		c.Region = "region2"
		c.AuthoritativeRegion = "region1"
		c.ReplicationBackoff = 20 * time.Millisecond
		c.ReplicationToken = weak.SecretID
	})
	t.Cleanup(cleanupS2)

	// The follower has the "b" objects from an earlier replication.
	nsB2, poolB2 := nsB.Copy(), poolB.Copy()
	must.NoError(t, s2.State().UpsertNamespaces(10, []*structs.Namespace{nsB2}))
	must.NoError(t, s2.State().UpsertNodePools(structs.MsgTypeTestSetup, 11,
		[]*structs.NodePool{poolB2}))
	otherPolicy := mock.ACLPolicy()
	must.NoError(t, s2.State().UpsertACLPolicies(structs.MsgTypeTestSetup, 12,
		[]*structs.ACLPolicy{otherPolicy}))

	TestJoin(t, s1, s2)
	testutil.WaitForLeader(t, s2.RPC)

	// Wait until the follower has the policy "a", so replication ran. The
	// namespace and node pool replication cannot fetch objects with this
	// token, but they can still delete local objects.
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			policy, err := s2.State().ACLPolicyByName(nil, "a")
			return err == nil && policy != nil
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(20*time.Millisecond),
	))

	// Let replication run more times, then check that the follower kept
	// the objects that the token cannot read.
	time.Sleep(500 * time.Millisecond)
	ns, err := s2.State().NamespaceByName(nil, "b")
	must.NoError(t, err)
	must.NotNil(t, ns, must.Sprint("replication deleted namespace b"))
	pool, err := s2.State().NodePoolByName(nil, "b")
	must.NoError(t, err)
	must.NotNil(t, pool, must.Sprint("replication deleted node pool b"))
	policy, err := s2.State().ACLPolicyByName(nil, otherPolicy.Name)
	must.NoError(t, err)
	must.NotNil(t, policy, must.Sprint("replication deleted an ACL policy"))
}

// TestReplicationIdentityCanDelete covers each kind of identity that
// ACL.WhoAmI can return for the replication token.
func TestReplicationIdentityCanDelete(t *testing.T) {
	ci.Parallel(t)

	mgmt := mock.ACLManagementToken()
	client := mock.ACLToken()
	cases := []struct {
		name     string
		identity *structs.AuthenticatedIdentity
		want     bool
	}{
		{"no identity", nil, false},
		{"management token", &structs.AuthenticatedIdentity{ACLToken: mgmt}, true},
		{"client token", &structs.AuthenticatedIdentity{ACLToken: client}, false},
		{"anonymous token", &structs.AuthenticatedIdentity{ACLToken: structs.AnonymousACLToken}, false},
		{"node", &structs.AuthenticatedIdentity{ClientID: "node-1"}, false},
		{"workload claims", &structs.AuthenticatedIdentity{Claims: &structs.IdentityClaims{}}, false},
		{"ACLs off", &structs.AuthenticatedIdentity{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			must.Eq(t, tc.want, replicationIdentityCanDelete(tc.identity))
		})
	}
}

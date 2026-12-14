// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/raft"
	autopilot "github.com/hashicorp/raft-autopilot"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/testutil"
	"github.com/shoenig/test/must"
)

// testPromoterServer returns the autopilot state of one server.
func testPromoterServer(id string, state autopilot.RaftState, nonVoter, stable bool) *autopilot.ServerState {
	meta := map[string]string{"role": "nomad"}
	if nonVoter {
		meta[nonVoterTag] = "1"
	}
	since := time.Now()
	if stable {
		since = since.Add(-time.Hour)
	}
	return &autopilot.ServerState{
		Server: autopilot.Server{ID: raft.ServerID(id), Name: id, Meta: meta},
		State:  state,
		Health: autopilot.ServerHealth{Healthy: true, StableSince: since},
	}
}

// testPromoterState returns the autopilot state. The server "a" is the leader.
func testPromoterState(servers ...*autopilot.ServerState) *autopilot.State {
	st := &autopilot.State{
		Healthy: true,
		Leader:  "a",
		Servers: make(map[raft.ServerID]*autopilot.ServerState, len(servers)),
	}
	for _, srv := range servers {
		st.Servers[srv.Server.ID] = srv
		if srv.HasVotingRights() {
			st.Voters = append(st.Voters, srv.Server.ID)
		}
	}
	return st
}

// TestNonVoterPromoter_NodeTypes checks that a non-voting server is not a
// potential voter (ADR-0042).
func TestNonVoterPromoter_NodeTypes(t *testing.T) {
	ci.Parallel(t)

	p := &nonVoterPromoter{}
	st := testPromoterState(
		testPromoterServer("a", autopilot.RaftLeader, false, true),
		testPromoterServer("b", autopilot.RaftNonVoter, true, true),
	)
	types := p.GetNodeTypes(&autopilot.Config{}, st)
	must.Eq(t, map[raft.ServerID]autopilot.NodeType{"a": autopilot.NodeVoter, "b": nodeNonVoter}, types)
	must.True(t, p.IsPotentialVoter(autopilot.NodeVoter))
	must.False(t, p.IsPotentialVoter(nodeNonVoter))
	must.Nil(t, p.GetServerExt(nil, nil))
	must.Nil(t, p.GetStateExt(nil, nil))
	failed := &autopilot.FailedServers{}
	must.Eq(t, failed, p.FilterFailedServerRemovals(nil, nil, failed))
}

// TestNonVoterPromoter_Changes checks the promotions and the demotions.
func TestNonVoterPromoter_Changes(t *testing.T) {
	ci.Parallel(t)

	conf := &autopilot.Config{ServerStabilizationTime: 10 * time.Second}
	leader := testPromoterServer("a", autopilot.RaftLeader, false, true)
	cases := []struct {
		name    string
		st      *autopilot.State
		conf    *autopilot.Config
		promote []raft.ServerID
		demote  []raft.ServerID
	}{
		{
			name: "promote a stable voter",
			st: testPromoterState(leader,
				testPromoterServer("c", autopilot.RaftNonVoter, false, true),
				testPromoterServer("b", autopilot.RaftNonVoter, false, true),
				testPromoterServer("d", autopilot.RaftNonVoter, false, false),
			),
			promote: []raft.ServerID{"b", "c"},
		},
		{
			name: "keep a non-voting server",
			st: testPromoterState(leader,
				testPromoterServer("b", autopilot.RaftNonVoter, true, true),
			),
		},
		{
			name: "promote before demote",
			st: testPromoterState(leader,
				testPromoterServer("b", autopilot.RaftNonVoter, false, true),
				testPromoterServer("c", autopilot.RaftVoter, true, true),
			),
			promote: []raft.ServerID{"b"},
		},
		{
			name: "demote one voter that became non-voting",
			st: testPromoterState(leader,
				testPromoterServer("b", autopilot.RaftVoter, false, true),
				testPromoterServer("d", autopilot.RaftVoter, true, true),
				testPromoterServer("c", autopilot.RaftVoter, true, true),
			),
			demote: []raft.ServerID{"c"},
		},
		{
			name: "never demote the leader",
			st: testPromoterState(
				testPromoterServer("a", autopilot.RaftLeader, true, true),
				testPromoterServer("b", autopilot.RaftVoter, false, true),
			),
		},
		{
			name: "keep MinQuorum voters",
			st: testPromoterState(leader,
				testPromoterServer("b", autopilot.RaftVoter, false, true),
				testPromoterServer("c", autopilot.RaftVoter, true, true),
			),
			conf: &autopilot.Config{MinQuorum: 3},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := conf
			if tc.conf != nil {
				c = tc.conf
			}
			changes := (&nonVoterPromoter{}).CalculatePromotionsAndDemotions(c, tc.st)
			must.Eq(t, tc.promote, changes.Promotions)
			must.Eq(t, tc.demote, changes.Demotions)
			must.Eq(t, "", changes.Leader)
		})
	}

	// The promoter demotes no server in a cluster that is not healthy.
	st := testPromoterState(leader,
		testPromoterServer("b", autopilot.RaftVoter, false, true),
		testPromoterServer("c", autopilot.RaftVoter, true, true),
	)
	st.Healthy = false
	must.Nil(t, (&nonVoterPromoter{}).CalculatePromotionsAndDemotions(conf, st).Demotions)
}

// TestAutopilot_NonVotingServer starts three voters and one non-voting
// server. The non-voting server joins Raft and stays a non-voter after
// autopilot sees it as stable (ADR-0042).
func TestAutopilot_NonVotingServer(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.BootstrapExpect = 3
	})
	defer cleanupS1()
	s2, cleanupS2 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.BootstrapExpect = 3
	})
	defer cleanupS2()
	s3, cleanupS3 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.BootstrapExpect = 3
	})
	defer cleanupS3()
	nv, cleanupNV := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.BootstrapExpect = 0
		c.NonVoter = true
	})
	defer cleanupNV()

	servers := []*Server{s1, s2, s3, nv}
	TestJoin(t, servers...)
	testutil.WaitForLeader(t, s1.RPC)

	suffrage := func() (map[raft.ServerID]raft.ServerSuffrage, error) {
		future := s1.raft.GetConfiguration()
		if err := future.Error(); err != nil {
			return nil, err
		}
		out := make(map[raft.ServerID]raft.ServerSuffrage)
		for _, srv := range future.Configuration().Servers {
			out[srv.ID] = srv.Suffrage
		}
		return out, nil
	}
	nvID := raft.ServerID(nv.config.NodeID)
	testutil.WaitForResultUntil(20*time.Second, func() (bool, error) {
		got, err := suffrage()
		if err != nil {
			return false, err
		}
		if len(got) != len(servers) {
			return false, fmt.Errorf("expected %d servers, got %v", len(servers), got)
		}
		for id, s := range got {
			if id != nvID && s != raft.Voter {
				return false, fmt.Errorf("server %s is not a voter: %v", id, got)
			}
		}
		return got[nvID] == raft.Nonvoter, fmt.Errorf("the non-voting server is not a non-voter: %v", got)
	}, func(err error) { must.NoError(t, err) })

	// The test servers are stable after 100 ms. The default promoter
	// promotes in this time; this promoter must not.
	testutil.AssertUntil(2*time.Second, func() (bool, error) {
		got, err := suffrage()
		if err != nil {
			return false, err
		}
		return got[nvID] == raft.Nonvoter, fmt.Errorf("the non-voting server became a voter: %v", got)
	}, func(err error) { must.NoError(t, err) })

	// Autopilot sees the server with the non-voter type, and the failure
	// tolerance counts only the three voters.
	leader := s1
	for _, s := range servers {
		if s.IsLeader() {
			leader = s
		}
	}
	known := (&AutopilotDelegate{leader}).KnownServers()
	must.Eq(t, nodeNonVoter, known[nvID].NodeType)
	testutil.WaitForResultUntil(10*time.Second, func() (bool, error) {
		st := leader.autopilot.GetState()
		if st == nil || !st.Healthy {
			return false, fmt.Errorf("autopilot state not healthy: %v", st)
		}
		return st.FailureTolerance == 1 && len(st.Voters) == 3,
			fmt.Errorf("failure tolerance %d, voters %v", st.FailureTolerance, st.Voters)
	}, func(err error) { must.NoError(t, err) })
}

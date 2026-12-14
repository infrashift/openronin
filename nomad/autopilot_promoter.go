// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"slices"
	"time"

	"github.com/hashicorp/raft"
	autopilot "github.com/hashicorp/raft-autopilot"
)

const (
	// nonVoterTag is the serf tag of a server with the agent setting
	// Server.NonVotingServer.
	nonVoterTag = "nonvoter"

	// nodeNonVoter is the autopilot node type of a non-voting server.
	// Autopilot does not count it as a potential voter.
	nodeNonVoter autopilot.NodeType = "nonvoter"
)

// autopilotPromoter returns the autopilot promoter (ADR-0042).
func (s *Server) autopilotPromoter() autopilot.Promoter {
	return &nonVoterPromoter{}
}

// nonVoterPromoter promotes each stable non-voter to a voter, but not a
// non-voting server. It demotes a voter that became a non-voting server. It
// never changes the leader.
type nonVoterPromoter struct{}

// isNonVotingServer tells if the serf tags of a server have the nonvoter tag.
func isNonVotingServer(meta map[string]string) bool {
	_, ok := meta[nonVoterTag]
	return ok
}

// nodeTypeOf returns the autopilot node type of a server.
func nodeTypeOf(meta map[string]string) autopilot.NodeType {
	if isNonVotingServer(meta) {
		return nodeNonVoter
	}
	return autopilot.NodeVoter
}

func (*nonVoterPromoter) GetServerExt(*autopilot.Config, *autopilot.ServerState) any {
	return nil
}

func (*nonVoterPromoter) GetStateExt(*autopilot.Config, *autopilot.State) any {
	return nil
}

// GetNodeTypes gives each server the node type of its serf tags.
func (*nonVoterPromoter) GetNodeTypes(_ *autopilot.Config, st *autopilot.State) map[raft.ServerID]autopilot.NodeType {
	types := make(map[raft.ServerID]autopilot.NodeType, len(st.Servers))
	for id, srv := range st.Servers {
		types[id] = nodeTypeOf(srv.Server.Meta)
	}
	return types
}

// CalculatePromotionsAndDemotions promotes each stable non-voter that is not
// a non-voting server. When it promotes no server, it can demote one voter
// that is a non-voting server.
func (*nonVoterPromoter) CalculatePromotionsAndDemotions(c *autopilot.Config, st *autopilot.State) autopilot.RaftChanges {
	var changes autopilot.RaftChanges
	now := time.Now()
	minStable := st.ServerStabilizationTime(c)
	for id, srv := range st.Servers {
		if isNonVotingServer(srv.Server.Meta) {
			continue
		}
		if srv.State == autopilot.RaftNonVoter && srv.Health.IsStable(now, minStable) {
			changes.Promotions = append(changes.Promotions, id)
		}
	}
	slices.Sort(changes.Promotions)
	if len(changes.Promotions) > 0 {
		return changes
	}
	if id, ok := nonVoterToDemote(c, st); ok {
		changes.Demotions = []raft.ServerID{id}
	}
	return changes
}

// nonVoterToDemote returns a voter with the nonvoter tag. It returns no
// server when the cluster is not healthy. It also returns no server when the
// cluster then has fewer voters than MinQuorum, or no voter. It never returns
// the leader.
func nonVoterToDemote(c *autopilot.Config, st *autopilot.State) (raft.ServerID, bool) {
	minVoters := max(int(c.MinQuorum), 1)
	if !st.Healthy || len(st.Voters) <= minVoters {
		return "", false
	}
	var found []raft.ServerID
	for id, srv := range st.Servers {
		if id == st.Leader || srv.State != autopilot.RaftVoter {
			continue
		}
		if isNonVotingServer(srv.Server.Meta) {
			found = append(found, id)
		}
	}
	if len(found) == 0 {
		return "", false
	}
	return slices.Min(found), true
}

// FilterFailedServerRemovals lets autopilot remove each failed server.
func (*nonVoterPromoter) FilterFailedServerRemovals(_ *autopilot.Config, _ *autopilot.State, failed *autopilot.FailedServers) *autopilot.FailedServers {
	return failed
}

// IsPotentialVoter tells if a node type can vote.
func (*nonVoterPromoter) IsPotentialVoter(t autopilot.NodeType) bool {
	return t == autopilot.NodeVoter
}

// SPDX-License-Identifier: MPL-2.0

package scheduler

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestNodeAffinityIterator_NoMatchScoresZero makes sure that a node that
// matches no affinity gets an affinity score of zero. An old bug gave it no
// affinity score. So its final score was the average of its other scores
// only. It could rank above a node with a low affinity.
func TestNodeAffinityIterator_NoMatchScoresZero(t *testing.T) {
	ci.Parallel(t)

	_, ctx := testContext(t)
	low := &RankedNode{Node: mock.Node(), Scores: []float64{0.5}}
	none := &RankedNode{Node: mock.Node(), Scores: []float64{0.5}}
	low.Node.Datacenter = "dc1"
	none.Node.Datacenter = "dc2"

	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Affinities = []*structs.Affinity{
		{Operand: "=", LTarget: "${node.datacenter}", RTarget: "dc1", Weight: 10},
		{Operand: "=", LTarget: "${node.class}", RTarget: "large", Weight: 90},
	}

	static := NewStaticRankIterator(ctx, []*RankedNode{low, none})
	nodeAffinity := NewNodeAffinityIterator(ctx, static)
	nodeAffinity.SetTaskGroup(tg)
	out := collectRanked(NewScoreNormalizationIterator(ctx, nodeAffinity))
	must.Len(t, 2, out)

	scores := map[string]float64{}
	for _, n := range out {
		scores[n.Node.ID] = n.FinalScore
	}
	must.Greater(t, scores[none.Node.ID], scores[low.Node.ID],
		must.Sprint("a node with no affinity ranked above a node with a low affinity"))
	must.Eq(t, 0.25, scores[none.Node.ID])
}

// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"

	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
)

func TestOperatorRBDCommands_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &OperatorRBDCommand{}
	var _ cli.Command = &OperatorRBDClaimsCommand{}
	var _ cli.Command = &OperatorRBDFenceCommand{}
}

// TestOperatorRBDCommands_Run lists the claims and fences an orphaned claim
// (ADR-0045).
func TestOperatorRBDCommands_Run(t *testing.T) {
	ci.Parallel(t)
	srv, _, url := testServer(t, true, nil)
	defer srv.Shutdown()

	store := srv.Agent.Server().State()
	alloc := mock.Alloc()
	latest, err := store.LatestIndex()
	must.NoError(t, err)
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, latest+1, []*structs.Allocation{alloc}))
	running := &structs.RBDClaim{VolumeID: "rbd/live", AllocID: alloc.ID, NodeID: alloc.NodeID}
	orphan := &structs.RBDClaim{VolumeID: "rbd/pg-data[0]", AllocID: uuid.Generate(), NodeID: uuid.Generate()}
	must.NoError(t, store.UpsertRBDClaims(structs.MsgTypeTestSetup, latest+2, []*structs.RBDClaim{running, orphan}))

	ui := cli.NewMockUi()
	claims := &OperatorRBDClaimsCommand{Meta: Meta{Ui: ui}}
	must.Zero(t, claims.Run([]string{"-address", url}), must.Sprint(ui.ErrorWriter.String()))
	out := ui.OutputWriter.String()
	must.StrContains(t, out, "rbd/live")
	must.StrContains(t, out, "rbd/pg-data[0]")
	must.StrContains(t, out, "<none>")

	ui.OutputWriter.Reset()
	must.Zero(t, claims.Run([]string{"-address", url, "-orphaned", "-verbose"}))
	out = ui.OutputWriter.String()
	must.StrNotContains(t, out, "rbd/live")
	must.StrContains(t, out, orphan.AllocID)

	fence := &OperatorRBDFenceCommand{Meta: Meta{Ui: ui}}
	must.One(t, fence.Run([]string{"-address", url, "rbd/live"}))
	must.One(t, fence.Run([]string{"-address", url, "rbd/live", alloc.ID}))
	must.StrContains(t, ui.ErrorWriter.String(), "is not orphaned")

	ui.OutputWriter.Reset()
	must.Zero(t, fence.Run([]string{"-address", url, orphan.VolumeID, orphan.AllocID}), must.Sprint(ui.ErrorWriter.String()))
	must.StrContains(t, ui.OutputWriter.String(), "is lost")

	ui.OutputWriter.Reset()
	must.Zero(t, claims.Run([]string{"-address", url, "-volume", "rbd/pg", "-json"}))
	must.StrContains(t, ui.OutputWriter.String(), `"Lost": true`)
}

// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/state"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

// TestOperatorClientStateCommand_NoTaskState makes sure that the command
// works for an allocation with no task runner state. An old bug read the
// task handle of a nil local state and panicked.
func TestOperatorClientStateCommand_NoTaskState(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	db, err := state.NewBoltStateDB(logging.Discard(), dir)
	must.NoError(t, err)
	alloc := mock.Alloc()
	must.NoError(t, db.PutAllocation(alloc))
	must.NoError(t, db.Close())

	ui := cli.NewMockUi()
	cmd := &OperatorClientStateCommand{Meta: Meta{Ui: ui}}
	code := cmd.Run([]string{dir})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))
	must.StrContains(t, ui.OutputWriter.String(), alloc.ID)
}

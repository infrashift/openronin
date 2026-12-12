// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"testing"
	"time"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

// TestAllocLogs_PrintLogFrames_EmptyFrames makes sure that an empty (nil)
// frame and a closed stream do not crash the command. An old bug read the
// data of a nil frame and panicked.
func TestAllocLogs_PrintLogFrames_EmptyFrames(t *testing.T) {
	ci.Parallel(t)

	ui := cli.NewMockUi()
	signalCh := make(chan os.Signal, 1)
	stdoutFrames := make(chan *api.StreamFrame, 2)
	stderrFrames := make(chan *api.StreamFrame, 2)
	stdoutErr := make(chan error)
	stderrErr := make(chan error)

	stdoutFrames <- nil
	stdoutFrames <- &api.StreamFrame{Data: []byte("out\n")}
	stderrFrames <- &api.StreamFrame{Data: []byte("err\n")}
	close(stdoutFrames)
	close(stderrFrames)

	done := make(chan error, 1)
	go func() {
		done <- printLogFrames(ui, signalCh, stdoutFrames, stdoutErr, stderrFrames, stderrErr)
	}()

	select {
	case err := <-done:
		must.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("printLogFrames did not return after both streams closed")
	}
	must.StrContains(t, ui.OutputWriter.String(), "out")
	must.StrContains(t, ui.ErrorWriter.String(), "err")
}

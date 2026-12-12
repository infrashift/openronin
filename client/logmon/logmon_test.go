// SPDX-License-Identifier: MPL-2.0

package logmon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/lib/fifo"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// testConfig returns a log configuration in a new directory.
func testConfig(t *testing.T) *LogConfig {
	t.Helper()
	dir := t.TempDir()
	return &LogConfig{
		LogDir:        dir,
		StdoutLogFile: "web.stdout",
		StderrLogFile: "web.stderr",
		StdoutFifo:    filepath.Join(dir, ".web.stdout.fifo"),
		StderrFifo:    filepath.Join(dir, ".web.stderr.fifo"),
		MaxFiles:      2,
		MaxFileSizeMB: 1,
	}
}

// startHelper starts a helper for cfg and stops it at the test end. The test
// binary runs as the helper, through the init function of this package.
func startHelper(t *testing.T, cfg *LogConfig) *Helper {
	t.Helper()
	h, err := Start(cfg, testlog.HCLogger(t))
	must.NoError(t, err)
	t.Cleanup(func() {
		if h.Alive() {
			must.NoError(t, h.Stop())
		}
	})
	return h
}

// TestStart_CopiesLogs makes sure that the helper process copies the task
// output into the log file, and that Stop stops it.
func TestStart_CopiesLogs(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	h := startHelper(t, cfg)
	must.True(t, h.Alive())

	// Start returns when the FIFOs exist and have a reader.
	w, err := fifo.OpenWriterNonBlocking(cfg.StdoutFifo)
	must.NoError(t, err)
	_, err = w.Write([]byte("hello\n"))
	must.NoError(t, err)
	must.NoError(t, w.Close())

	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			raw, err := os.ReadFile(filepath.Join(cfg.LogDir, "web.stdout.0"))
			if err != nil {
				return err
			}
			if string(raw) != "hello\n" {
				return fmt.Errorf("unexpected log %q", raw)
			}
			return nil
		}),
		wait.Timeout(10*time.Second),
		wait.Gap(20*time.Millisecond),
	))

	must.NoError(t, h.Stop())
	must.False(t, h.Alive())
}

// TestStart_RefusesBadConfig makes sure that Start returns an error when the
// helper stops before it reports ready.
func TestStart_RefusesBadConfig(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	cfg.MaxFiles = 0
	_, err := Start(cfg, testlog.HCLogger(t))
	must.ErrorContains(t, err, "did not report ready")
}

// TestReattach makes sure that Reattach finds a helper that runs, and refuses a
// state with a different start time.
func TestReattach(t *testing.T) {
	ci.Parallel(t)
	h := startHelper(t, testConfig(t))

	logger := testlog.HCLogger(t)
	again, err := Reattach(h.State(), logger)
	must.NoError(t, err)
	must.True(t, again.Alive())
	again.Release()

	wrong := h.State()
	wrong.StartTime++
	_, err = Reattach(wrong, logger)
	must.ErrorContains(t, err, "not the helper ronin-logmon")

	_, err = Reattach(State{}, logger)
	must.Error(t, err)
}

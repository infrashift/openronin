// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

func TestSetupLoggers_FileAndLevel(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	ui := cli.NewMockUi()
	logs, err := setupLoggers(ui, &Config{LogLevel: "INFO", LogJson: true, LogFile: dir + "/"})
	must.NoError(t, err)
	logs.gate.Flush()

	logger := logging.NewHCLog(logs.handler, logs.level, "agent")
	logger.Debug("hidden")
	logger.Info("shown")

	// A reload sets the shared level.
	logs.level.Set(slog.LevelDebug)
	logger.Debug("after reload")

	data, err := os.ReadFile(filepath.Join(dir, "ronin.log")) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	file := string(data)
	must.StrNotContains(t, file, "hidden")
	must.StrContains(t, file, `"msg":"shown","logger":"agent"`)
	must.StrContains(t, file, `"level":"DEBUG","msg":"after reload"`)
	must.True(t, strings.Contains(ui.OutputWriter.String(), "after reload"))
}

func TestSetupLoggers_BadLevel(t *testing.T) {
	ci.Parallel(t)

	_, err := setupLoggers(cli.NewMockUi(), &Config{LogLevel: "verbose"})
	must.ErrorContains(t, err, `unknown log level "verbose"`)
}

// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"github.com/hashicorp/nomad/ci"
	"github.com/shoenig/test/must"
)

// TestReattachToExecutor_DoesNotKillOtherProcess makes sure that a reattach
// does not kill a process that is not the executor of the task. After a host
// restart, the stored PID can belong to a different process, and the socket
// of the old executor does not work. An old bug let go-plugin kill the
// process at the stored PID when it could not connect to the socket.
func TestReattachToExecutor_DoesNotKillOtherProcess(t *testing.T) {
	ci.Parallel(t)

	other := exec.CommandContext(context.Background(), "sleep", "60")
	must.NoError(t, other.Start())
	t.Cleanup(func() {
		if killErr := other.Process.Kill(); killErr != nil {
			t.Logf("kill: %v", killErr)
		}
		if waitErr := other.Wait(); waitErr != nil {
			t.Logf("wait: %v", waitErr)
		}
	})

	dir := t.TempDir()
	rc := &plugin.ReattachConfig{
		Protocol:        plugin.ProtocolGRPC,
		ProtocolVersion: 2,
		Addr:            &net.UnixAddr{Net: "unix", Name: filepath.Join(dir, "stale.sock")},
		Pid:             other.Process.Pid,
	}
	_, _, err := ReattachToExecutor(rc, hclog.NewNullLogger(), filepath.Join(dir, "executor.out"))
	must.Error(t, err)

	// A killed process stays as a zombie until Wait reaps it, so read its
	// state. The state is the first field after the command name.
	time.Sleep(200 * time.Millisecond)
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", other.Process.Pid))
	must.NoError(t, err)
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	must.SliceNotEmpty(t, fields)
	must.NotEq(t, "Z", fields[0], must.Sprint("the reattach killed a process that is not an executor"))
}

// TestCheckExecutorCmdline checks the parse of the command line of an
// executor process.
func TestCheckExecutorCmdline(t *testing.T) {
	ci.Parallel(t)

	const logFile = "/alloc/task/executor.out"
	cases := []struct {
		name    string
		cmdline string
		ok      bool
	}{
		{"executor of the task", "/usr/bin/nomad\x00executor\x00{\"LogFile\":\"/alloc/task/executor.out\",\"LogLevel\":\"debug\"}\x00", true},
		{"executor of another task", "/usr/bin/nomad\x00executor\x00{\"LogFile\":\"/alloc/other/executor.out\"}\x00", false},
		{"other program", "/usr/bin/sleep\x0060\x00", false},
		{"other subcommand", "/usr/bin/nomad\x00logmon\x00", false},
		{"bad config", "/usr/bin/nomad\x00executor\x00{\x00", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkExecutorCmdline([]byte(tc.cmdline), logFile)
			if tc.ok {
				must.NoError(t, err)
			} else {
				must.Error(t, err)
			}
		})
	}
}

// TestReattachToExecutor_ChecksTheExecutor reattaches to a real executor.
// The reattach works with the log file of the task, and it fails with the
// log file of a different task.
func TestReattachToExecutor_ChecksTheExecutor(t *testing.T) {
	ci.Parallel(t)

	logFile := filepath.Join(t.TempDir(), "executor.out")
	first, pluginClient, err := CreateExecutor(hclog.NewNullLogger(), nil, &ExecutorConfig{LogFile: logFile})
	must.NoError(t, err)
	t.Cleanup(func() {
		if shutdownErr := first.Shutdown("", 0); shutdownErr != nil {
			t.Logf("shutdown: %v", shutdownErr)
		}
		pluginClient.Kill()
	})
	rc := pluginClient.ReattachConfig()
	must.NotNil(t, rc)

	_, _, err = ReattachToExecutor(rc, hclog.NewNullLogger(), filepath.Join(t.TempDir(), "executor.out"))
	must.ErrorContains(t, err, "different task")

	again, againClient, err := ReattachToExecutor(rc, hclog.NewNullLogger(), logFile)
	must.NoError(t, err)
	must.NotNil(t, again)
	must.NotNil(t, againClient)
}

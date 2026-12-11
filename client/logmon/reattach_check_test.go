// SPDX-License-Identifier: MPL-2.0

package logmon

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

// TestLaunchLogMon_ReattachDoesNotKillOtherProcess makes sure that a reattach
// does not kill a process that is not the logmon of the task. After a host
// restart, the stored PID can belong to a different process, and the socket
// of the old logmon does not work. An old bug let go-plugin kill the process
// at the stored PID when it could not connect to the socket.
func TestLaunchLogMon_ReattachDoesNotKillOtherProcess(t *testing.T) {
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

	rc := &plugin.ReattachConfig{
		Protocol:        plugin.ProtocolGRPC,
		ProtocolVersion: 2,
		Addr:            &net.UnixAddr{Net: "unix", Name: filepath.Join(t.TempDir(), "stale.sock")},
		Pid:             other.Process.Pid,
	}
	_, _, err := LaunchLogMon(hclog.NewNullLogger(), rc)
	must.Error(t, err)

	// A killed process stays as a zombie until Wait reaps it, so read its
	// state. The state is the first field after the command name.
	time.Sleep(200 * time.Millisecond)
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", other.Process.Pid))
	must.NoError(t, err)
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	must.SliceNotEmpty(t, fields)
	must.NotEq(t, "Z", fields[0], must.Sprint("the reattach killed a process that is not a logmon"))
}

// TestCheckLogmonCmdline checks the parse of the command line of a logmon
// process.
func TestCheckLogmonCmdline(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		name    string
		cmdline string
		ok      bool
	}{
		{"logmon", "/usr/bin/nomad\x00logmon\x00", true},
		{"other program", "/usr/bin/sleep\x0060\x00", false},
		{"other subcommand", "/usr/bin/nomad\x00executor\x00{}\x00", false},
		{"extra argument", "/usr/bin/nomad\x00logmon\x00x\x00", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkLogmonCmdline([]byte(tc.cmdline))
			if tc.ok {
				must.NoError(t, err)
			} else {
				must.Error(t, err)
			}
		})
	}
}

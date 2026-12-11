// SPDX-License-Identifier: MPL-2.0

package logmon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/hashicorp/go-plugin"
)

// logmonSubcommand is the agent subcommand that runs a logmon process.
const logmonSubcommand = "logmon"

// maxCmdlineSize is the maximum size of a command line that the check reads.
const maxCmdlineSize = 64 * 1024

// reattachDialTimeout is the maximum time to connect to the stored socket.
const reattachDialTimeout = 2 * time.Second

// checkLogmonProcess returns an error when the process of rc is not a logmon
// that accepts connections on the stored socket. go-plugin kills the process
// at the stored PID when it cannot connect to the socket. After a host
// restart, that PID can belong to a different process. A socket that accepts
// connections shows that its logmon is alive, so its PID is still correct.
func checkLogmonProcess(rc *plugin.ReattachConfig) error {
	if rc.Pid <= 0 || rc.Addr == nil {
		return fmt.Errorf("invalid reattach configuration (pid %d)", rc.Pid)
	}
	f, err := os.Open(fmt.Sprintf("/proc/%d/cmdline", rc.Pid))
	if err != nil {
		return fmt.Errorf("cannot read the command line: %w", err)
	}
	cmdline, err := io.ReadAll(io.LimitReader(f, maxCmdlineSize))
	if closeErr := f.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("cannot read the command line: %w", err)
	}
	if cmdErr := checkLogmonCmdline(cmdline); cmdErr != nil {
		return cmdErr
	}
	dialer := net.Dialer{Timeout: reattachDialTimeout}
	conn, err := dialer.DialContext(context.Background(), rc.Addr.Network(), rc.Addr.String())
	if err != nil {
		return fmt.Errorf("the logmon socket does not accept connections: %w", err)
	}
	return conn.Close()
}

// checkLogmonCmdline returns an error when cmdline, the NUL-separated command
// line of a process, is not "<binary> logmon".
func checkLogmonCmdline(cmdline []byte) error {
	args := bytes.Split(bytes.TrimRight(cmdline, "\x00"), []byte{0})
	if len(args) != 2 || string(args[1]) != logmonSubcommand {
		return errors.New("the process is not a logmon")
	}
	return nil
}

// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// The agent and the helper talk through an abstract Unix socket. Each call
// uses a new connection. The agent writes one request, and the helper writes
// one or more responses. Each message is one line of JSON.

const (
	// maxMessageBytes is the largest message that a reader accepts.
	maxMessageBytes = 1024 * 1024

	methodLaunch     = "launch"
	methodWait       = "wait"
	methodShutdown   = "shutdown"
	methodSignal     = "signal"
	methodStats      = "stats"
	methodExec       = "exec"
	methodExecStream = "exec_stream"
)

// request is the first message on a connection.
type request struct {
	// Method is the name of the call.
	Method string

	// Command is the task process for launch.
	Command *Command `json:",omitempty"`

	// Signal is the signal name for shutdown, or the signal number for
	// signal.
	Signal    string `json:",omitempty"`
	SignalNum int    `json:",omitempty"`

	// Grace is the grace time for shutdown.
	Grace time.Duration `json:",omitempty"`

	// Interval is the time between two samples for stats.
	Interval time.Duration `json:",omitempty"`

	// Deadline, Cmd and Args are for exec. For exec_stream, Args is the
	// full command line.
	Deadline time.Time `json:",omitempty"`
	Cmd      string    `json:",omitempty"`
	Args     []string  `json:",omitempty"`

	// TTY gives the command of exec_stream a terminal.
	TTY bool `json:",omitempty"`
}

// response is a message from the helper.
type response struct {
	// Error is the error of the call. The call is complete.
	Error string `json:",omitempty"`

	// State is the process state for launch and wait.
	State *ProcessState `json:",omitempty"`

	// Usage is one sample of stats.
	Usage *TaskResourceUsage `json:",omitempty"`

	// Output and ExitCode are the result of exec.
	Output   []byte `json:",omitempty"`
	ExitCode int    `json:",omitempty"`

	// Stream is one message of exec_stream.
	Stream *StreamOut `json:",omitempty"`
}

// streamIn is a message from the agent during exec_stream.
type streamIn struct {
	// In is a message for the command.
	In *StreamIn `json:",omitempty"`

	// End tells that the user closed the stream. The agent keeps the
	// connection open until the command stops. When the connection closes
	// before, the helper stops the command.
	End bool `json:",omitempty"`
}

// codec reads and writes the messages of one connection.
type codec struct {
	conn    *net.UnixConn
	scanner *bufio.Scanner

	// mu serializes the writes, because the goroutines of exec_stream write
	// at the same time.
	mu  sync.Mutex
	enc *json.Encoder
}

// newCodec returns a codec for conn.
func newCodec(conn *net.UnixConn) *codec {
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), maxMessageBytes)
	return &codec{conn: conn, scanner: scanner, enc: json.NewEncoder(conn)}
}

// read decodes the next message into v. It returns io.EOF when the other side
// closes the connection.
func (c *codec) read(v any) error {
	if !c.scanner.Scan() {
		if err := c.scanner.Err(); err != nil {
			return err
		}
		return io.EOF
	}
	if err := json.Unmarshal(c.scanner.Bytes(), v); err != nil {
		return fmt.Errorf("decode a message: %w", err)
	}
	return nil
}

// write encodes v as one message.
func (c *codec) write(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enc.Encode(v)
}

// peerCred returns the process credentials of the other side of conn.
func peerCred(conn *net.UnixConn) (*unix.Ucred, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("get the socket: %w", err)
	}
	var cred *unix.Ucred
	var credErr error
	err = raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	if err != nil {
		return nil, fmt.Errorf("read the socket: %w", err)
	}
	if credErr != nil {
		return nil, fmt.Errorf("read the credentials of the other process: %w", credErr)
	}
	return cred, nil
}

// checkPeerUser returns an error if the other side of conn does not run as the
// user of this process.
func checkPeerUser(conn *net.UnixConn) error {
	cred, err := peerCred(conn)
	if err != nil {
		return err
	}
	uid := int64(os.Geteuid())
	if int64(cred.Uid) != uid {
		return fmt.Errorf("the user %d of the other process is not the user %d of the helper", cred.Uid, uid)
	}
	return nil
}

// errorOf returns the error of resp, or nil.
func errorOf(resp *response) error {
	if resp.Error == "" {
		return nil
	}
	return errors.New(resp.Error)
}

// errorText returns the text of err, or an empty string.
func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

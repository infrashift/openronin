// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"time"
)

// execGrace is the time that Exec waits for the helper after the deadline of
// the command. The helper stops the command at the deadline.
const execGrace = 5 * time.Second

// Client calls an executor helper through its socket. It implements
// Executor, so the agent and the tests use the helper as a local executor.
type Client struct {
	// socket is the name of the abstract Unix socket of the helper.
	socket string

	// pid is the process ID of the helper. The client refuses a socket of a
	// different process.
	pid int
}

// NewClient returns a client for the helper with the process ID pid that
// listens on the abstract Unix socket socket.
func NewClient(socket string, pid int) *Client {
	return &Client{socket: socket, pid: pid}
}

// dial connects to the helper and writes req.
func (c *Client) dial(ctx context.Context, req *request) (*codec, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", "@"+c.socket)
	if err != nil {
		return nil, fmt.Errorf("connect to the executor helper: %w", err)
	}
	uconn, ok := conn.(*net.UnixConn)
	if !ok {
		closeConn(conn, nil)
		return nil, fmt.Errorf("the executor connection is a %T", conn)
	}
	cred, err := peerCred(uconn)
	if err == nil && int(cred.Pid) != c.pid {
		err = fmt.Errorf("the socket belongs to process %d, not to the executor helper %d", cred.Pid, c.pid)
	}
	if err != nil {
		closeConn(conn, nil)
		return nil, err
	}
	cd := newCodec(uconn)
	if err := cd.write(req); err != nil {
		closeConn(conn, nil)
		return nil, fmt.Errorf("send the request to the executor helper: %w", err)
	}
	return cd, nil
}

// roundTrip sends req and returns the one response. It closes the connection
// when ctx ends.
func (c *Client) roundTrip(ctx context.Context, req *request) (*response, error) {
	cd, err := c.dial(ctx, req)
	if err != nil {
		return nil, err
	}
	defer closeConn(cd.conn, nil)
	defer watchContext(ctx, cd.conn).stop()

	var resp response
	if err := cd.read(&resp); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("read the response of the executor helper: %w", err)
	}
	return &resp, nil
}

// Launch starts the task process of cmd.
func (c *Client) Launch(cmd *Command) (*ProcessState, error) {
	resp, err := c.roundTrip(context.Background(), &request{Method: methodLaunch, Command: cmd})
	if err != nil {
		return nil, err
	}
	return resp.State, errorOf(resp)
}

// Wait returns the state of the task process when it stops, or the error of
// ctx when ctx ends first.
func (c *Client) Wait(ctx context.Context) (*ProcessState, error) {
	resp, err := c.roundTrip(ctx, &request{Method: methodWait})
	if err != nil {
		return nil, err
	}
	return resp.State, errorOf(resp)
}

// Shutdown stops the task process. See Executor.
func (c *Client) Shutdown(signal string, grace time.Duration) error {
	resp, err := c.roundTrip(context.Background(), &request{Method: methodShutdown, Signal: signal, Grace: grace})
	if err != nil {
		return err
	}
	return errorOf(resp)
}

// Signal sends s to the task process.
func (c *Client) Signal(s os.Signal) error {
	sig, ok := s.(syscall.Signal)
	if !ok {
		return fmt.Errorf("the signal %v is not a system signal", s)
	}
	resp, err := c.roundTrip(context.Background(), &request{Method: methodSignal, SignalNum: int(sig)})
	if err != nil {
		return err
	}
	return errorOf(resp)
}

// Exec runs cmd next to the task and returns its output and exit code.
func (c *Client) Exec(deadline time.Time, cmd string, args []string) (output []byte, exitCode int, err error) {
	ctx, cancel := context.WithDeadline(context.Background(), deadline.Add(execGrace))
	defer cancel()
	resp, err := c.roundTrip(ctx, &request{Method: methodExec, Deadline: deadline, Cmd: cmd, Args: args})
	if err != nil {
		return nil, 0, err
	}
	return resp.Output, resp.ExitCode, errorOf(resp)
}

// Stats returns a channel that gets one sample of the resource usage each
// interval. The helper closes the channel when ctx ends.
func (c *Client) Stats(ctx context.Context, interval time.Duration) (<-chan *TaskResourceUsage, error) {
	cd, err := c.dial(ctx, &request{Method: methodStats, Interval: interval})
	if err != nil {
		return nil, err
	}
	ch := make(chan *TaskResourceUsage)
	go readStats(ctx, cd, ch)
	return ch, nil
}

// readStats writes each sample from cd to ch, until ctx ends or the helper
// closes the connection.
func readStats(ctx context.Context, cd *codec, ch chan<- *TaskResourceUsage) {
	defer close(ch)
	defer closeConn(cd.conn, nil)
	defer watchContext(ctx, cd.conn).stop()
	// semscope: allow(NASA-P10-02) The loop ends when ctx ends or the connection closes.
	for {
		var resp response
		if err := cd.read(&resp); err != nil || resp.Usage == nil {
			return
		}
		select {
		case ch <- resp.Usage:
		case <-ctx.Done():
			return
		}
	}
}

// ExecStreaming runs cmd next to the task, and connects its input and output
// to stream. It returns when the command stops. When ctx ends, the helper
// stops the command.
func (c *Client) ExecStreaming(ctx context.Context, cmd []string, tty bool, stream Stream) error {
	cd, err := c.dial(ctx, &request{Method: methodExecStream, Args: cmd, TTY: tty})
	if err != nil {
		return err
	}
	defer closeConn(cd.conn, nil)
	defer watchContext(ctx, cd.conn).stop()
	go sendStream(cd, stream)

	// semscope: allow(NASA-P10-02) The loop ends at the last response of the helper.
	for {
		var resp response
		if err := cd.read(&resp); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read the stream of the executor helper: %w", err)
		}
		if resp.Stream == nil {
			return errorOf(&resp)
		}
		if err := stream.Send(resp.Stream); err != nil {
			return err
		}
	}
}

// sendStream sends the messages of stream to the helper. At the end of the
// stream it sends End and keeps the connection open, so the command can
// complete. When the stream fails, it closes the connection, and the helper
// stops the command.
func sendStream(cd *codec, stream Stream) {
	// semscope: allow(NASA-P10-02) The loop ends at the end of the stream.
	for {
		in, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			if werr := cd.write(&streamIn{End: true}); werr != nil {
				closeConn(cd.conn, nil)
			}
			return
		}
		if err != nil {
			closeConn(cd.conn, nil)
			return
		}
		if err := cd.write(&streamIn{In: in}); err != nil {
			return
		}
	}
}

// contextWatch closes a connection when a context ends.
type contextWatch struct {
	done chan struct{}
}

// watchContext closes conn when ctx ends. Call stop when the call is
// complete.
func watchContext(ctx context.Context, conn net.Conn) *contextWatch {
	w := &contextWatch{done: make(chan struct{})}
	go func() {
		select {
		case <-ctx.Done():
			closeConn(conn, nil)
		case <-w.done:
		}
	}()
	return w
}

// stop ends the watch.
func (w *contextWatch) stop() {
	close(w.done)
}

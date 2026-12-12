// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/helper/assert"
)

// streamQueue is the number of stream messages that wait for ExecStreaming.
const streamQueue = 8

// Serve accepts connections on l and runs each call on e. It returns nil when
// l closes.
func Serve(l *net.UnixListener, e Executor, logger hclog.Logger) error {
	assert.That(l != nil && e != nil, "Serve needs a listener and an executor")
	// semscope: allow(NASA-P10-02) The loop ends when the listener closes.
	for {
		conn, err := l.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("accept a connection: %w", err)
		}
		go serveConn(conn, e, logger)
	}
}

// session is one call on one connection. It is also the Stream of
// ExecStreaming.
type session struct {
	c      *codec
	e      Executor
	logger hclog.Logger
	ctx    context.Context

	// in holds the stream messages from the agent. watch closes it when the
	// agent ends the stream or the connection closes.
	in chan *StreamIn
}

// serveConn runs the call on conn.
func serveConn(conn *net.UnixConn, e Executor, logger hclog.Logger) {
	defer closeConn(conn, logger)
	if err := checkPeerUser(conn); err != nil {
		logger.Warn("refused a connection", "error", err)
		return
	}
	c := newCodec(conn)
	var req request
	if err := c.read(&req); err != nil {
		logger.Debug("failed to read a request", "error", err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &session{c: c, e: e, logger: logger, ctx: ctx, in: make(chan *StreamIn, streamQueue)}
	go s.watch(cancel)
	if err := s.run(&req); err != nil {
		logger.Debug("failed to write a response", "method", req.Method, "error", err)
	}
}

// watch reads the stream messages of the agent until the connection closes.
// Then it cancels the context of the call, so a call such as Wait stops when
// the agent goes away.
func (s *session) watch(cancel context.CancelFunc) {
	defer cancel()
	ended := false
	defer func() {
		if !ended {
			close(s.in)
		}
	}()
	// semscope: allow(NASA-P10-02) The loop ends when the connection closes.
	for {
		var m streamIn
		if err := s.c.read(&m); err != nil {
			return
		}
		switch {
		case ended:
		case m.End:
			ended = true
			close(s.in)
		case m.In != nil:
			select {
			case s.in <- m.In:
			case <-s.ctx.Done():
				return
			}
		}
	}
}

// run runs req and writes its responses.
func (s *session) run(req *request) error {
	switch req.Method {
	case methodLaunch:
		if req.Command == nil {
			return s.c.write(&response{Error: "launch needs a command"})
		}
		st, err := s.e.Launch(req.Command)
		return s.c.write(&response{State: st, Error: errorText(err)})
	case methodWait:
		st, err := s.e.Wait(s.ctx)
		return s.c.write(&response{State: st, Error: errorText(err)})
	case methodShutdown:
		return s.c.write(&response{Error: errorText(s.e.Shutdown(req.Signal, req.Grace))})
	case methodSignal:
		return s.c.write(&response{Error: errorText(s.e.Signal(syscall.Signal(req.SignalNum)))})
	case methodStats:
		return s.stats(req)
	case methodExec:
		out, code, err := s.e.Exec(req.Deadline, req.Cmd, req.Args)
		return s.c.write(&response{Output: out, ExitCode: code, Error: errorText(err)})
	case methodExecStream:
		err := s.e.ExecStreaming(s.ctx, req.Args, req.TTY, s)
		return s.c.write(&response{Error: errorText(err)})
	default:
		return s.c.write(&response{Error: fmt.Sprintf("unknown method %q", req.Method)})
	}
}

// stats writes one response for each sample, until the agent closes the
// connection.
func (s *session) stats(req *request) error {
	if req.Interval <= 0 {
		return s.c.write(&response{Error: "the stats interval must be more than zero"})
	}
	ch, err := s.e.Stats(s.ctx, req.Interval)
	if err != nil {
		return s.c.write(&response{Error: err.Error()})
	}
	// semscope: allow(NASA-P10-02) The executor closes ch when the context ends.
	for u := range ch {
		if err := s.c.write(&response{Usage: u}); err != nil {
			return err
		}
	}
	return nil
}

// Send writes a stream message to the agent.
func (s *session) Send(out *StreamOut) error {
	return s.c.write(&response{Stream: out})
}

// Recv returns the next stream message of the agent. It returns io.EOF when
// the agent ends the stream.
func (s *session) Recv() (*StreamIn, error) {
	m, ok := <-s.in
	if !ok {
		return nil, io.EOF
	}
	return m, nil
}

// closeConn closes a connection or a listener, and logs an error when logger
// is not nil.
func closeConn(conn io.Closer, logger hclog.Logger) {
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) && logger != nil {
		logger.Debug("failed to close a connection", "error", err)
	}
}

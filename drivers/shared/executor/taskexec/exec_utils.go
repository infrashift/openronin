// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	hclog "github.com/hashicorp/go-hclog"
)

// execHelper is a convenient wrapper for starting and executing commands, and handling their output
type execHelper struct {
	logger hclog.Logger

	// newTerminal function creates a tty appropriate for the command
	// The returned pty end of tty function is to be called after process start.
	newTerminal func() (pty func() (*os.File, error), tty *os.File, err error)

	// setTTY is a callback to configure the command with slave end of the tty of the terminal, when tty is enabled
	setTTY func(tty *os.File) error

	// setTTY is a callback to configure the command with std{in|out|err}, when tty is disabled
	setIO func(stdin io.Reader, stdout, stderr io.Writer) error

	// processStart starts the process, like `exec.Cmd.Start()`
	processStart func() error

	// processWait blocks until command terminates and returns its final state
	processWait func() (*os.ProcessState, error)
}

// run starts the command and connects it to stream. The caller stops the
// command when its context ends.
func (e *execHelper) run(tty bool, stream Stream) error {
	if tty {
		return e.runTTY(stream)
	}
	return e.runNoTTY(stream)
}

func (e *execHelper) runTTY(stream Stream) error {
	ptyF, tty, err := e.newTerminal()
	if err != nil {
		return fmt.Errorf("failed to open a tty: %v", err)
	}
	defer tty.Close()

	if err := e.setTTY(tty); err != nil {
		return fmt.Errorf("failed to set command tty: %v", err)
	}
	if err := e.processStart(); err != nil {
		return fmt.Errorf("failed to start command: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 3)

	pty, err := ptyF()
	if err != nil {
		return fmt.Errorf("failed to get pty: %v", err)
	}

	defer pty.Close()
	wg.Add(1)
	go handleStdin(pty, stream, errCh)
	// when tty is on, stdout and stderr point to the same pty so only read once
	go copyOutput(pty, &wg, stream, false, errCh)

	ps, err := e.processWait()

	// force close streams to close out the stream copying goroutines
	tty.Close()

	// wait until we get all process output
	wg.Wait()

	// wait to flush out output
	stream.Send(cmdExitResult(ps, err))

	select {
	case cerr := <-errCh:
		return cerr
	default:
		return nil
	}
}

func (e *execHelper) runNoTTY(stream Stream) error {
	locked := &lockedStream{stream: stream}

	stdinPr, stdinPw := io.Pipe()
	stdoutPr, stdoutPw := io.Pipe()
	stderrPr, stderrPw := io.Pipe()

	defer stdoutPw.Close()
	defer stderrPw.Close()

	if err := e.setIO(stdinPr, stdoutPw, stderrPw); err != nil {
		return fmt.Errorf("failed to set command io: %v", err)
	}

	if err := e.processStart(); err != nil {
		return fmt.Errorf("failed to start command: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 3)

	wg.Add(2)
	go handleStdin(stdinPw, stream, errCh)
	go copyOutput(stdoutPr, &wg, locked, false, errCh)
	go copyOutput(stderrPr, &wg, locked, true, errCh)

	ps, err := e.processWait()

	// force close streams to close out the stream copying goroutines
	stdinPr.Close()
	stdoutPw.Close()
	stderrPw.Close()

	// wait until we get all process output
	wg.Wait()

	// wait to flush out output
	stream.Send(cmdExitResult(ps, err))

	select {
	case cerr := <-errCh:
		return cerr
	default:
		return nil
	}
}
func cmdExitResult(ps *os.ProcessState, err error) *StreamOut {
	exitCode := -1

	if ps == nil {
		if ee, ok := err.(*exec.ExitError); ok {
			ps = ee.ProcessState
		}
	}

	if ps == nil {
		exitCode = -2
	} else if status, ok := ps.Sys().(syscall.WaitStatus); ok {
		exitCode = status.ExitStatus()
		if status.Signaled() {
			const exitSignalBase = 128
			signal := int(status.Signal())
			exitCode = exitSignalBase + signal
		}
	}

	return &StreamOut{
		Exited:   true,
		ExitCode: int32(exitCode),
	}
}

// handleStdin writes the input of the stream to stdin, until the stream
// ends.
func handleStdin(stdin io.WriteCloser, stream Stream, errCh chan<- error) {
	// semscope: allow(NASA-P10-02) The loop ends at the end of the stream.
	for {
		m, err := stream.Recv()
		if isClosedError(err) {
			return
		}
		if err == nil {
			err = applyStdin(stdin, m)
		}
		if err != nil {
			errCh <- err
			return
		}
	}
}

// applyStdin applies one input message to stdin: data, a close, or a new
// terminal size.
func applyStdin(stdin io.WriteCloser, m *StreamIn) error {
	if len(m.Stdin) != 0 {
		if _, err := stdin.Write(m.Stdin); err != nil {
			return err
		}
	}
	if m.StdinClose {
		if err := stdin.Close(); err != nil {
			return err
		}
	}
	if m.Resize != nil {
		if err := setTTYSize(stdin, m.Resize.Height, m.Resize.Width); err != nil {
			return fmt.Errorf("failed to resize tty: %w", err)
		}
	}
	return nil
}

// copyOutput sends the data of reader to the stream, until reader ends.
// isStderr selects the standard error of the stream.
func copyOutput(reader io.Reader, wg *sync.WaitGroup, stream Stream, isStderr bool, errCh chan<- error) {
	defer wg.Done()

	buf := make([]byte, 4096)
	// semscope: allow(NASA-P10-02) The loop ends when reader ends.
	for {
		n, readErr := reader.Read(buf)
		// Send the data before the error.
		if n > 0 {
			if err := stream.Send(outputMessage(isStderr, buf[:n], false)); err != nil {
				errCh <- err
				return
			}
		}
		if isClosedError(readErr) {
			if err := stream.Send(outputMessage(isStderr, nil, true)); err != nil {
				errCh <- err
			}
			return
		}
		if readErr != nil {
			errCh <- readErr
			return
		}
	}
}

// outputMessage returns a stream message with data or a close for the
// standard output or the standard error.
func outputMessage(isStderr bool, data []byte, closed bool) *StreamOut {
	if isStderr {
		return &StreamOut{Stderr: data, StderrClose: closed}
	}
	return &StreamOut{Stdout: data, StdoutClose: closed}
}

// lockedStream is a Stream that sends one message at a time. Two goroutines
// send the standard output and the standard error.
type lockedStream struct {
	mu     sync.Mutex
	stream Stream
}

// Send sends m to the stream.
func (s *lockedStream) Send(m *StreamOut) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stream.Send(m)
}

// Recv returns the next input message of the stream.
func (s *lockedStream) Recv() (*StreamIn, error) {
	return s.stream.Recv()
}

func isClosedError(err error) bool {
	if err == nil {
		return false
	}

	return err == io.EOF ||
		err == io.ErrClosedPipe ||
		isUnixEIOErr(err)
}

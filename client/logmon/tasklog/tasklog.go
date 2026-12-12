// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package tasklog copies the output of a task from its FIFOs into rotated
// log files. It has few imports, so a small helper program can use it.
package tasklog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/client/lib/fifo"
	"github.com/infrashift/openronin/client/logmon/logging"
)

const (
	// processOutputCloseTolerance is the maximum time that Close waits for the
	// task to close its stdout and stderr. Then Close closes the reader. The
	// logger does not get the data that the task writes after this time.
	processOutputCloseTolerance = 2 * time.Second
)

// Config is the log configuration of one task.
type Config struct {
	// LogDir is the host directory of the log files.
	LogDir string

	// StdoutLogFile is the path relative to LogDir for stdout logging
	StdoutLogFile string

	// StderrLogFile is the path relative to LogDir for stderr logging
	StderrLogFile string

	// StdoutFifo is the path on the host to the stdout pipe
	StdoutFifo string

	// StderrFifo is the path on the host to the stderr pipe
	StderrFifo string

	// MaxFiles is the max rotated files allowed
	MaxFiles int

	// MaxFileSizeMB is the max log file size in MB allowed before rotation occures
	MaxFileSizeMB int
}

// StreamConfig is the log configuration of one output stream of a task.
type StreamConfig struct {
	// LogDir is the host directory of the log files.
	LogDir string

	// LogFile is the name of the log files in LogDir.
	LogFile string

	// Fifo is the host path of the FIFO that the task writes to.
	Fifo string

	// MaxFiles is the maximum number of rotated log files.
	MaxFiles int

	// MaxFileSizeMB is the size in MB at which a log file rotates.
	MaxFileSizeMB int
}

// Stdout returns the configuration of the stdout stream of cfg.
func (cfg *Config) Stdout() StreamConfig {
	return StreamConfig{
		LogDir: cfg.LogDir, LogFile: cfg.StdoutLogFile, Fifo: cfg.StdoutFifo,
		MaxFiles: cfg.MaxFiles, MaxFileSizeMB: cfg.MaxFileSizeMB,
	}
}

// Stderr returns the configuration of the stderr stream of cfg.
func (cfg *Config) Stderr() StreamConfig {
	return StreamConfig{
		LogDir: cfg.LogDir, LogFile: cfg.StderrLogFile, Fifo: cfg.StderrFifo,
		MaxFiles: cfg.MaxFiles, MaxFileSizeMB: cfg.MaxFileSizeMB,
	}
}

// Stream copies one FIFO of a task into rotated log files. The stream holds a
// write end of the FIFO, so the copy does not stop when the task closes its
// write end. When the task restarts, its new write end connects to the same
// reader. The copy stops only on Close or on a read error.
type Stream struct {
	wrapper *logRotatorWrapper
}

// NewStream makes sure that the FIFO of cfg exists, and starts to copy it into
// the log files of cfg. When NewStream returns, the FIFO exists.
func NewStream(cfg StreamConfig, logger hclog.Logger) (*Stream, error) {
	if cfg.LogDir == "" || cfg.LogFile == "" || cfg.Fifo == "" {
		return nil, fmt.Errorf("the stream configuration is not complete: %+v", cfg)
	}
	if cfg.MaxFiles < 1 || cfg.MaxFileSizeMB < 1 {
		return nil, fmt.Errorf("the stream configuration needs a positive file count and size: %+v", cfg)
	}

	logFileSize := int64(cfg.MaxFileSizeMB) * 1024 * 1024
	rotator, err := logging.NewFileRotator(cfg.LogDir, cfg.LogFile, cfg.MaxFiles, logFileSize, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create logfile for %q: %w", cfg.LogFile, err)
	}

	wrapper, err := newLogRotatorWrapper(cfg.Fifo, logger, rotator)
	if err != nil {
		closeLogged(rotator, logger)
		return nil, err
	}
	return &Stream{wrapper: wrapper}, nil
}

// Done returns a channel that closes when the copy stops: after Close, or
// after a read error.
func (s *Stream) Done() <-chan struct{} {
	return s.wrapper.hasFinishedCopied
}

// Close stops the copy and closes the log files.
func (s *Stream) Close() {
	s.wrapper.Close()
}

// TaskLogger copies the output of one task into its log files.
type TaskLogger struct {
	// stdout is the stream of stdout.
	stdout *Stream

	// stderr is the stream of stderr.
	stderr *Stream
}

// Close stops the copy of both FIFOs and closes the log files.
func (tl *TaskLogger) Close() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		tl.stdout.Close()
	}()
	go func() {
		defer wg.Done()
		tl.stderr.Close()
	}()
	wg.Wait()
}

// NewTaskLogger starts to copy the stdout and stderr FIFOs of cfg into
// rotated log files.
func NewTaskLogger(cfg *Config, logger hclog.Logger) (*TaskLogger, error) {
	stdout, err := NewStream(cfg.Stdout(), logger)
	if err != nil {
		return nil, err
	}
	stderr, err := NewStream(cfg.Stderr(), logger)
	if err != nil {
		stdout.Close()
		return nil, err
	}
	return &TaskLogger{stdout: stdout, stderr: stderr}, nil
}

// logRotatorWrapper copies the data from a FIFO into a log rotator. The task
// writes to the FIFO.
type logRotatorWrapper struct {
	fifoPath          string
	rotatorWriter     io.WriteCloser
	hasFinishedCopied chan struct{}
	logger            hclog.Logger

	// reader is the read end of the FIFO.
	reader io.ReadCloser

	// keep is a write end of the FIFO that the wrapper holds. While it is
	// open, the reader does not get the end of the file. Then the write end
	// of the task never meets a FIFO without a reader (EPIPE).
	keep io.WriteCloser
}

// newLogRotatorWrapper makes sure that a FIFO is at path, opens it, and starts
// to copy from it into rotator. When it returns, the reader is open, so a
// task can open the FIFO to write at once.
func newLogRotatorWrapper(path string, logger hclog.Logger, rotator io.WriteCloser) (*logRotatorWrapper, error) {
	logger.Debug("opening fifo", "path", path)
	if err := prepareFIFO(path); err != nil {
		logger.Error("failed to create FIFO", "path", path, "error", err)
		return nil, fmt.Errorf("failed to create fifo for extracting logs: %w", err)
	}

	reader, err := fifo.OpenReaderNonBlocking(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open fifo for extracting logs: %w", err)
	}
	// The open fails if a different FIFO without a reader replaced the
	// FIFO after the open of the reader.
	keep, err := fifo.OpenWriterNonBlocking(path)
	if err != nil {
		closeLogged(reader, logger)
		return nil, fmt.Errorf("failed to open fifo for extracting logs: %w", err)
	}

	wrap := &logRotatorWrapper{
		fifoPath:          path,
		rotatorWriter:     rotator,
		hasFinishedCopied: make(chan struct{}),
		logger:            logger,
		reader:            reader,
		keep:              keep,
	}
	go wrap.copy()
	return wrap, nil
}

// prepareFIFO makes sure that a FIFO is at path. It uses a FIFO at path again,
// for example after a restart. A task can put a symbolic link or a file in
// place of the FIFO. prepareFIFO removes it and makes a new FIFO
// (CVE-2026-6959).
func prepareFIFO(path string) error {
	isFIFO, err := fifo.IsFIFO(path)
	switch {
	case err == nil && isFIFO:
		return nil
	case err == nil:
		if rerr := fifo.Remove(path); rerr != nil {
			return rerr
		}
		return fifo.Create(path)
	case os.IsNotExist(err):
		return fifo.Create(path)
	default:
		return err
	}
}

// copy copies from the FIFO into the rotator until the read ends.
func (l *logRotatorWrapper) copy() {
	defer close(l.hasFinishedCopied)
	_, err := io.Copy(l.rotatorWriter, l.reader)
	if err != nil && !errors.Is(err, os.ErrClosed) {
		l.logger.Warn("failed to read from log fifo", "error", err)
	}
}

// Close stops the copy and closes the rotator. If the task still holds a write
// end, Close waits for it at most for the close tolerance.
func (l *logRotatorWrapper) Close() {
	// Without the write end of the wrapper, the reader gets the end of the
	// file when the task has no write end.
	closeLogged(l.keep, l.logger)
	select {
	case <-l.hasFinishedCopied:
	case <-time.After(processOutputCloseTolerance):
		l.logger.Debug("the task holds the fifo open; closing it", "path", l.fifoPath)
	}

	// The close of the reader ends a read that waits for data.
	closeLogged(l.reader, l.logger)
	select {
	case <-l.hasFinishedCopied:
	case <-time.After(processOutputCloseTolerance):
		l.logger.Warn("timed out waiting for the copy from the log fifo to stop", "path", l.fifoPath)
	}

	closeLogged(l.rotatorWriter, l.logger)
}

// closeLogged closes c and logs an error. A second close is not an error.
func closeLogged(c io.Closer, logger hclog.Logger) {
	if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		logger.Warn("failed to close a log file or fifo", "error", err)
	}
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package tasklog copies the output of a task from its FIFOs into rotated
// log files. It has few imports, so a small helper program can use it.
package tasklog

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/hashicorp/nomad/client/lib/fifo"
	"github.com/hashicorp/nomad/client/logmon/logging"
)

const (
	// processOutputCloseTolerance is the maximum time that Close waits for the
	// task to close its stdout and stderr. Then Close closes them. The logger
	// does not get the data that the task writes after this time.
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

// TaskLogger copies the output of one task into its log files.
type TaskLogger struct {
	config *Config

	// rotator for stdout
	lro *logRotatorWrapper

	// rotator for stderr
	lre *logRotatorWrapper
}

// IsRunning returns true while both rotator wrappers copy data.
func (tl *TaskLogger) IsRunning() bool {
	lroRunning := tl.lro != nil && tl.lro.isRunning()
	lreRunning := tl.lre != nil && tl.lre.isRunning()

	return lroRunning && lreRunning
}

// Close stops the copy of both FIFOs and closes the log files.
func (tl *TaskLogger) Close() {
	var wg sync.WaitGroup
	if tl.lro != nil {
		wg.Add(1)
		go func() {
			tl.lro.Close()
			wg.Done()
		}()
	}
	if tl.lre != nil {
		wg.Add(1)
		go func() {
			tl.lre.Close()
			wg.Done()
		}()
	}
	wg.Wait()
}

// NewTaskLogger starts to copy the stdout and stderr FIFOs of cfg into
// rotated log files.
func NewTaskLogger(cfg *Config, logger hclog.Logger) (*TaskLogger, error) {
	tl := &TaskLogger{config: cfg}

	logFileSize := int64(cfg.MaxFileSizeMB * 1024 * 1024)
	lro, err := logging.NewFileRotator(cfg.LogDir, cfg.StdoutLogFile,
		cfg.MaxFiles, logFileSize, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout logfile for %q: %w", cfg.StdoutLogFile, err)
	}

	wrapperOut, err := newLogRotatorWrapper(cfg.StdoutFifo, logger, lro)
	if err != nil {
		return nil, err
	}

	tl.lro = wrapperOut

	lre, err := logging.NewFileRotator(cfg.LogDir, cfg.StderrLogFile,
		cfg.MaxFiles, logFileSize, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create stderr logfile for %q: %w", cfg.StderrLogFile, err)
	}

	wrapperErr, err := newLogRotatorWrapper(cfg.StderrFifo, logger, lre)
	if err != nil {
		return nil, err
	}

	tl.lre = wrapperErr

	return tl, nil
}

// logRotatorWrapper copies the data from a FIFO into a log rotator. The task
// writes to the other end of the FIFO.
type logRotatorWrapper struct {
	fifoPath          string
	rotatorWriter     io.WriteCloser
	hasFinishedCopied chan struct{}
	logger            hclog.Logger

	processOutReader io.ReadCloser
	openCompleted    chan struct{}
}

// isRunning returns true until the copy from the FIFO stops.
func (l *logRotatorWrapper) isRunning() bool {
	select {
	case <-l.hasFinishedCopied:
		return false
	default:
		return true
	}
}

// newLogRotatorWrapper makes sure that a FIFO is at path, and starts to copy
// from it into rotator. The task writes to the other end of the FIFO.
func newLogRotatorWrapper(path string, logger hclog.Logger, rotator io.WriteCloser) (*logRotatorWrapper, error) {
	logger.Debug("opening fifo", "path", path)
	if err := prepareFIFO(path); err != nil {
		logger.Error("failed to create FIFO", "path", path, "error", err)
		return nil, fmt.Errorf("failed to create fifo for extracting logs: %w", err)
	}

	wrap := &logRotatorWrapper{
		fifoPath:          path,
		rotatorWriter:     rotator,
		hasFinishedCopied: make(chan struct{}),
		openCompleted:     make(chan struct{}),
		logger:            logger,
	}

	wrap.start()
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

// start starts a goroutine that copies from the FIFO into the rotator. Only
// newLogRotatorWrapper calls it.
func (l *logRotatorWrapper) start() {
	go func() {
		defer close(l.hasFinishedCopied)

		// The open blocks until the task opens the FIFO to write.
		reader, err := fifo.OpenReader(l.fifoPath)
		if err != nil {
			l.logger.Warn("failed to open fifo", "error", err)
			// Close can continue: it has no reader to close.
			close(l.openCompleted)
			return
		}
		l.processOutReader = reader
		close(l.openCompleted)

		if _, err := io.Copy(l.rotatorWriter, reader); err != nil {
			l.logger.Warn("failed to read from log fifo", "error", err)
			// Close the reader, so the writer of the task also gets
			// an error.
			if cerr := reader.Close(); cerr != nil {
				l.logger.Debug("failed to close log fifo", "error", cerr)
			}
		}
	}()
}

// Close closes the FIFO reader and the rotator, so the wait for the task
// process can end.
func (l *logRotatorWrapper) Close() {
	// Wait for the end of the copy, at most for the close tolerance.
	select {
	case <-l.hasFinishedCopied:
	case <-time.After(processOutputCloseTolerance):
	}

	// Close the reader in a goroutine, and wait for it at most for the close
	// tolerance.
	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)

		// Close can close the reader only after the open completes, and it
		// cannot stop an open. If the open does not complete, the select below
		// stops the wait. The reader then closes when the process stops.
		<-l.openCompleted

		if l.processOutReader != nil {
			err := l.processOutReader.Close()
			if err != nil && !strings.Contains(err.Error(), "file already closed") {
				l.logger.Warn("error closing read-side of process output pipe", "error", err)
			}
		}
	}()

	select {
	case <-closeDone:
	case <-time.After(processOutputCloseTolerance):
		l.logger.Warn("timed out waiting for read-side of process output pipe to close")
	}

	if err := l.rotatorWriter.Close(); err != nil {
		l.logger.Warn("failed to close the log rotator", "error", err)
	}
}

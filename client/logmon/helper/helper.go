// SPDX-License-Identifier: MPL-2.0

// Package helper is the log helper of a task (ADR-0015). The helper copies
// the stdout and stderr FIFOs of one task into rotated log files.
//
// The agent starts the helper with Name as argument 0 and writes the log
// configuration as JSON to the standard input of the helper. The helper writes
// ReadyLine to its standard output when both FIFOs exist. The helper ignores
// SIGPIPE, SIGINT and SIGHUP, so a stop of the agent does not stop it. It
// stops on SIGTERM.
//
// The helper holds a write end of each FIFO, so a task restart does not end
// the copy. The write end of the new task process connects to the same
// reader, and the copy continues into the same files. If a read fails, the
// helper opens the FIFO again.
//
// The helper also stops when its log directory is gone or is a different
// directory. Then the allocation directory is gone, and no agent can send
// SIGTERM to the helper. While the log directory stays, the helper continues,
// so a new agent can find it again after a restart.
package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/infrashift/openronin/client/lib/helperproc"
	"github.com/infrashift/openronin/client/logmon/tasklog"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
)

const (
	// Name is the name of the helper program, and its argument 0.
	Name = "ronin-logmon"

	// ReadyLine is the line that the helper writes to its standard output
	// when both FIFOs exist.
	ReadyLine = helperproc.ReadyLine

	// maxConfigBytes is the largest configuration that the helper reads.
	maxConfigBytes = 64 * 1024

	// retryDelay is the minimum time between two opens of the same FIFO.
	// It stops a fast loop when the open of a FIFO fails at once.
	retryDelay = time.Second

	// logDirCheckInterval is the time between two checks of the log
	// directory.
	logDirCheckInterval = 5 * time.Second
)

// Main runs the helper and returns its exit code.
func Main() int {
	signal.Ignore(syscall.SIGPIPE, syscall.SIGINT, syscall.SIGHUP)
	// The agent reads these JSON lines from stderr (helperproc).
	logger := slog.New(logging.NewHandler(os.Stderr, true, slog.LevelInfo))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()

	if err := Run(ctx, os.Stdin, os.Stdout, logger); err != nil {
		logger.Error("stopped", "error", err)
		return 1
	}
	return 0
}

// Run reads the configuration from in and writes ReadyLine to ready when both
// FIFOs exist. Then it copies the FIFOs until ctx ends or the log directory
// is gone.
func Run(ctx context.Context, in io.Reader, ready io.Writer, logger *slog.Logger) error {
	return run(ctx, in, ready, logger, logDirCheckInterval)
}

// run does the work of Run. It checks the log directory after each interval.
func run(ctx context.Context, in io.Reader, ready io.Writer, logger *slog.Logger, interval time.Duration) error {
	assert.That(logger != nil, "Run needs a logger")
	assert.That(interval > 0, "the check interval must be positive")
	cfg, err := ReadConfig(in)
	if err != nil {
		return err
	}

	logDir, err := os.Stat(cfg.LogDir)
	if err != nil {
		return fmt.Errorf("read the log directory: %w", err)
	}

	stdout, err := tasklog.NewStream(cfg.Stdout(), logger)
	if err != nil {
		return fmt.Errorf("start the stdout stream: %w", err)
	}
	stderr, err := tasklog.NewStream(cfg.Stderr(), logger)
	if err != nil {
		stdout.Close()
		return fmt.Errorf("start the stderr stream: %w", err)
	}
	if _, err := fmt.Fprintln(ready, ReadyLine); err != nil {
		logger.Warn("failed to write the ready line", "error", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		watchLogDir(ctx, cancel, cfg.LogDir, logDir, interval, logger)
	}()
	go func() {
		defer wg.Done()
		follow(ctx, stdout, cfg.Stdout(), logger)
	}()
	go func() {
		defer wg.Done()
		follow(ctx, stderr, cfg.Stderr(), logger)
	}()
	wg.Wait()
	return nil
}

// follow copies one FIFO until ctx ends. If the copy of s stops after a read
// error, follow starts a new stream for the same FIFO and log files.
func follow(ctx context.Context, s *tasklog.Stream, cfg tasklog.StreamConfig, logger *slog.Logger) {
	started := time.Now()
	// semscope: allow(NASA-P10-02) the copy continues for the life of the task; ctx ends it.
	for {
		if s == nil {
			var err error
			s, err = tasklog.NewStream(cfg, logger)
			if err != nil {
				logger.Warn("failed to start the stream", "fifo", cfg.Fifo, "error", err)
				if !sleep(ctx, retryDelay) {
					return
				}
				continue
			}
			started = time.Now()
		}

		select {
		case <-ctx.Done():
			s.Close()
			return
		case <-s.Done():
		}
		s.Close()
		s = nil

		if time.Since(started) < retryDelay && !sleep(ctx, retryDelay) {
			return
		}
	}
}

// watchLogDir calls cancel when the directory at path is gone or is not the
// directory start any more. It returns when ctx ends.
func watchLogDir(ctx context.Context, cancel context.CancelFunc, path string, start os.FileInfo, interval time.Duration, logger *slog.Logger) {
	assert.That(start != nil, "watchLogDir needs the start directory")
	t := time.NewTicker(interval)
	defer t.Stop()
	// semscope: allow(NASA-P10-02) the check continues for the life of the task; ctx ends it.
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if logDirGone(path, start, logger) {
			logger.Info("the log directory is gone; the helper stops", "dir", path)
			cancel()
			return
		}
	}
}

// logDirGone reports whether the directory at path is gone or is not the
// directory start. Other errors of Stat do not stop the helper.
func logDirGone(path string, start os.FileInfo, logger *slog.Logger) bool {
	now, err := os.Stat(path)
	switch {
	case err == nil:
		return !os.SameFile(start, now)
	case errors.Is(err, os.ErrNotExist):
		return true
	default:
		logger.Debug("failed to read the log directory", "dir", path, "error", err)
		return false
	}
}

// sleep waits for d. It returns false when ctx ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// ReadConfig reads and checks the JSON configuration from in.
func ReadConfig(in io.Reader) (*tasklog.Config, error) {
	data, err := io.ReadAll(io.LimitReader(in, maxConfigBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the configuration: %w", err)
	}
	if len(data) > maxConfigBytes {
		return nil, fmt.Errorf("the configuration is larger than %d bytes", maxConfigBytes)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var cfg tasklog.Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode the configuration: %w", err)
	}
	if err := checkConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// checkConfig returns an error when a field of cfg has no usable value.
func checkConfig(cfg *tasklog.Config) error {
	switch {
	case cfg.LogDir == "":
		return errors.New("the configuration has no LogDir")
	case cfg.StdoutLogFile == "" || cfg.StderrLogFile == "":
		return errors.New("the configuration needs StdoutLogFile and StderrLogFile")
	case cfg.StdoutFifo == "" || cfg.StderrFifo == "":
		return errors.New("the configuration needs StdoutFifo and StderrFifo")
	case cfg.MaxFiles < 1 || cfg.MaxFileSizeMB < 1:
		return errors.New("MaxFiles and MaxFileSizeMB must be 1 or more")
	default:
		return nil
	}
}

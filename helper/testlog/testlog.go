// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package testlog creates a *log.Logger backed by *testing.T to ease logging
// in tests. This allows logs from components being tested to only be printed
// if the test fails (or the verbose flag is specified).
package testlog

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/logging"
)

// LogPrinter is the methods of testing.T (or testing.B) needed by the test
// logger.
type LogPrinter interface {
	Logf(format string, args ...interface{})
}

// NewWriter creates a new io.Writer backed by a Logger.
func NewWriter(t LogPrinter) io.Writer {
	return os.Stderr
}

// NewPrefixWriter creates a new io.Writer backed by a Logger with a custom
// prefix per Write.
func NewPrefixWriter(t LogPrinter, prefix string) io.Writer {
	return &prefixStderr{[]byte(prefix)}
}

// New returns a new test logger. See https://golang.org/pkg/log/#New
func New(t LogPrinter, prefix string, flag int) *log.Logger {
	return log.New(os.Stderr, prefix, flag)
}

// WithPrefix returns a new test logger with the Lmicroseconds flag set.
func WithPrefix(t LogPrinter, prefix string) *log.Logger {
	return New(t, prefix, log.Lmicroseconds)
}

// StdLogger returns a new log.Logger with the Lmicroseconds flag set and no
// prefix. Use it only where a library needs a log.Logger, for example yamux.
func StdLogger(t LogPrinter) *log.Logger {
	return WithPrefix(t, "")
}

// LevelName returns the name of the level of the test loggers: the value of
// RONIN_TEST_LOG_LEVEL, or "trace".
func LevelName() string {
	if name := os.Getenv("RONIN_TEST_LOG_LEVEL"); name != "" {
		return name
	}
	return "trace"
}

// level returns the level of the test loggers. A name that is not a level
// gives the trace level.
func level() slog.Level {
	parsed, err := logging.ParseLevel(LevelName())
	if err != nil {
		return logging.LevelTrace
	}
	return parsed
}

// Logger returns a new test logger with no name.
//
// Default log level is TRACE. Set RONIN_TEST_LOG_LEVEL for custom log level.
func Logger(_ LogPrinter) *slog.Logger {
	handler, sinks := newHandler(os.Stderr)
	assert.That(sinks != nil, "testlog: the logger has sinks")
	return logging.New(handler, "")
}

// LoggerSinks returns a new test logger and its log sinks. A test that
// streams logs with the monitor gives the sinks to the agent.
func LoggerSinks(_ LogPrinter) (*slog.Logger, *logging.Sinks) {
	handler, sinks := newHandler(os.Stderr)
	return logging.New(handler, ""), sinks
}

// LoggerNodeSinks returns a new test logger, its log sinks and its output.
// Each line starts with the node number. A node of -1 adds no prefix.
func LoggerNodeSinks(_ LogPrinter, node int32) (*slog.Logger, *logging.Sinks, io.Writer) {
	var output io.Writer = os.Stderr
	if node > -1 {
		output = &prefixStderr{[]byte(fmt.Sprintf("node-%03d ", node))}
	}
	handler, sinks := newHandler(output)
	return logging.New(handler, ""), sinks, output
}

// newHandler returns the handler of a test logger that writes to output, and
// its sinks.
func newHandler(output io.Writer) (slog.Handler, *logging.Sinks) {
	sinks := logging.NewSinks()
	handler := slog.NewMultiHandler(logging.NewHandler(output, false, level()), sinks)
	return handler, sinks
}

type prefixStderr struct {
	prefix []byte
}

// Write to stdout with a prefix per call containing non-whitespace characters.
func (w *prefixStderr) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	// Skip prefix if only writing whitespace
	if len(bytes.TrimSpace(p)) == 0 {
		return os.Stderr.Write(p)
	}

	// decrease likely hood of partial line writes that may mess up test
	// indicator success detection
	buf := make([]byte, 0, len(w.prefix)+len(p))
	buf = append(buf, w.prefix...)
	buf = append(buf, p...)

	return os.Stderr.Write(buf)
}

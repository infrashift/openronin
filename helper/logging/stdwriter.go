// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"bytes"
	"io"
	"log"
	"log/slog"
	"strings"
)

// stdWriter writes each write as one message to a handler. Libraries that
// use the log package write to it.
type stdWriter struct {
	handler slog.Handler

	// level is the level of each message when infer is false.
	level slog.Level

	// infer tells the writer to read the level from a mark such as
	// "[WARN]" at the start of each write.
	infer bool

	// skipTimestamp tells the writer to remove the text before the mark.
	skipTimestamp bool
}

// StdOptions tell how a standard writer finds the level of a message.
type StdOptions struct {
	// InferLevels reads the level from a mark such as "[WARN]" at the start
	// of each write. A write with no mark has the info level.
	InferLevels bool

	// WithTimestamp removes the text before the mark, for example the
	// timestamp that the log package writes.
	WithTimestamp bool
}

// StandardWriter returns a writer that writes each write as one message to
// logger.
func StandardWriter(logger *slog.Logger, opts StdOptions) io.Writer {
	return &stdWriter{
		handler:       logger.Handler(),
		level:         slog.LevelInfo,
		infer:         opts.InferLevels,
		skipTimestamp: opts.WithTimestamp,
	}
}

// StandardLogger returns a log.Logger that writes each line as one message
// to logger.
func StandardLogger(logger *slog.Logger, opts StdOptions) *log.Logger {
	return log.New(StandardWriter(logger, opts), "", 0)
}

// Write writes p as one message. It removes the end of line.
func (w *stdWriter) Write(p []byte) (int, error) {
	text := string(bytes.TrimRight(p, " \t\n"))
	level := w.level
	if w.infer {
		level, text = inferLevel(text, w.skipTimestamp)
	}
	writeRecord(w.handler, level, text, nil)
	return len(p), nil
}

// inferLevel returns the level of the mark at the start of text, and the
// text after the mark. When skipTimestamp is true, text before the mark is
// also removed, because the log package writes a timestamp first. A line
// with no mark keeps all its text and has the info level.
func inferLevel(text string, skipTimestamp bool) (level slog.Level, msg string) {
	start := 0
	if skipTimestamp {
		start = max(strings.IndexByte(text, '['), 0)
	}
	rest := text[start:]
	end := strings.IndexByte(rest, ']')
	if !strings.HasPrefix(rest, "[") || end < 0 {
		return slog.LevelInfo, text
	}
	level, ok := markLevel(rest[1:end])
	if !ok {
		return slog.LevelInfo, text
	}
	return level, strings.TrimSpace(rest[end+1:])
}

// markLevel returns the level of a level mark such as "WARN".
func markLevel(mark string) (slog.Level, bool) {
	switch mark {
	case "TRACE":
		return LevelTrace, true
	case "DEBUG":
		return slog.LevelDebug, true
	case "INFO":
		return slog.LevelInfo, true
	case "WARN", "WARNING":
		return slog.LevelWarn, true
	case "ERROR", "ERR":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

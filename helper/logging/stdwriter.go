// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"bytes"
	"log/slog"
	"strings"

	"github.com/hashicorp/go-hclog"
)

// stdWriter writes each write as one message to an hcLogger. Libraries
// that use the log package write to it.
type stdWriter struct {
	logger *hcLogger
	opts   hclog.StandardLoggerOptions
}

// Write writes p as one message. It removes the end of line.
func (w *stdWriter) Write(p []byte) (int, error) {
	text := string(bytes.TrimRight(p, " \t\n"))
	level := slog.LevelInfo
	switch {
	case w.opts.ForceLevel != hclog.NoLevel:
		level = FromHCLog(w.opts.ForceLevel)
	case w.opts.InferLevels:
		level, text = inferLevel(text, w.opts.InferLevelsWithTimestamp)
	}
	w.logger.log(level, text, nil)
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

// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"

	"github.com/hashicorp/go-hclog"
)

const (
	// LevelTrace is the level of trace messages. It is below the debug level.
	LevelTrace = slog.LevelDebug - 4

	// LevelOff is a level above all messages. A handler at this level
	// writes nothing.
	LevelOff = slog.Level(math.MaxInt32)

	// traceName is the name of LevelTrace in the output.
	traceName = "TRACE"
)

// ParseLevel returns the level for a level name: trace, debug, info, warn,
// error or off. The name is not case sensitive.
func ParseLevel(name string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "trace":
		return LevelTrace, nil
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	case "off":
		return LevelOff, nil
	default:
		return slog.LevelInfo, fmt.Errorf("unknown log level %q: use trace, debug, info, warn, error or off", name)
	}
}

// FromHCLog returns the slog level for an hclog level. NoLevel gives the
// info level.
func FromHCLog(level hclog.Level) slog.Level {
	switch level {
	case hclog.Trace:
		return LevelTrace
	case hclog.Debug:
		return slog.LevelDebug
	case hclog.Warn:
		return slog.LevelWarn
	case hclog.Error:
		return slog.LevelError
	case hclog.Off:
		return LevelOff
	case hclog.NoLevel, hclog.Info:
		return slog.LevelInfo
	default:
		return slog.LevelInfo
	}
}

// ToHCLog returns the hclog level for a slog level.
func ToHCLog(level slog.Level) hclog.Level {
	switch {
	case level >= LevelOff:
		return hclog.Off
	case level >= slog.LevelError:
		return hclog.Error
	case level >= slog.LevelWarn:
		return hclog.Warn
	case level >= slog.LevelInfo:
		return hclog.Info
	case level >= slog.LevelDebug:
		return hclog.Debug
	default:
		return hclog.Trace
	}
}

// NewHandler returns a text or JSON handler that writes to w. It writes
// the messages at level and above, and gives LevelTrace the name TRACE.
func NewHandler(w io.Writer, jsonFormat bool, level slog.Leveler) slog.Handler {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: replaceLevel}
	if jsonFormat {
		return slog.NewJSONHandler(w, opts)
	}
	return slog.NewTextHandler(w, opts)
}

// replaceLevel writes TRACE in place of "DEBUG-4" for LevelTrace.
func replaceLevel(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) != 0 || attr.Key != slog.LevelKey {
		return attr
	}
	level, ok := attr.Value.Any().(slog.Level)
	if ok && level == LevelTrace {
		return slog.String(slog.LevelKey, traceName)
	}
	return attr
}

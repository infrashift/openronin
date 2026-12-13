// SPDX-License-Identifier: MPL-2.0

// Package logging connects the agent logs to log/slog. It has an
// hclog.Logger on top of a slog.Handler, the log sinks of the monitor
// streams and the log levels of the agent.
package logging

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"slices"
	"time"

	"github.com/hashicorp/go-hclog"
)

const (
	// NameKey is the key of the logger name in each message.
	NameKey = "logger"

	// extraValueKey is the key of a value that has no key. hclog uses the
	// same key.
	extraValueKey = "EXTRA_VALUE_AT_END"
)

// hcLogger is an hclog.Logger that sends each message to a slog.Handler.
// Dependencies such as raft, the Consul and OpenBao clients and
// consul-template need an hclog.Logger.
type hcLogger struct {
	// base is the handler with no name and no implied arguments.
	base slog.Handler

	// handler is base with the name and the implied arguments.
	handler slog.Handler

	// level is the level that SetLevel changes. It can be nil.
	level *slog.LevelVar

	name    string
	implied []any
}

// NewHCLog returns an hclog.Logger with the name name that sends each
// message to handler. SetLevel changes level, which can be nil. The handler
// must read level to make SetLevel have an effect.
func NewHCLog(handler slog.Handler, level *slog.LevelVar, name string) hclog.Logger {
	return newHCLogger(handler, level, name, nil)
}

func newHCLogger(base slog.Handler, level *slog.LevelVar, name string, implied []any) *hcLogger {
	attrs := make([]slog.Attr, 0, 1+len(implied)/2)
	if name != "" {
		attrs = append(attrs, slog.String(NameKey, name))
	}
	attrs = append(attrs, toAttrs(implied)...)
	handler := base
	if len(attrs) > 0 {
		handler = base.WithAttrs(attrs)
	}
	return &hcLogger{base: base, handler: handler, level: level, name: name, implied: implied}
}

// Log writes a message at level. It writes nothing at hclog.Off.
func (l *hcLogger) Log(level hclog.Level, msg string, args ...any) {
	if level == hclog.Off {
		return
	}
	l.log(FromHCLog(level), msg, args)
}

// Trace writes a message at the trace level.
func (l *hcLogger) Trace(msg string, args ...any) { l.log(LevelTrace, msg, args) }

// Debug writes a message at the debug level.
func (l *hcLogger) Debug(msg string, args ...any) { l.log(slog.LevelDebug, msg, args) }

// Info writes a message at the info level.
func (l *hcLogger) Info(msg string, args ...any) { l.log(slog.LevelInfo, msg, args) }

// Warn writes a message at the warn level.
func (l *hcLogger) Warn(msg string, args ...any) { l.log(slog.LevelWarn, msg, args) }

// Error writes a message at the error level.
func (l *hcLogger) Error(msg string, args ...any) { l.log(slog.LevelError, msg, args) }

func (l *hcLogger) log(level slog.Level, msg string, args []any) {
	ctx := context.Background()
	if !l.handler.Enabled(ctx, level) {
		return
	}
	record := slog.NewRecord(time.Now(), level, msg, 0)
	record.AddAttrs(toAttrs(args)...)
	if err := l.handler.Handle(ctx, record); err != nil {
		// A log message has no other place to report its own failure.
		return
	}
}

// IsTrace tells if the logger writes trace messages.
func (l *hcLogger) IsTrace() bool { return l.enabled(LevelTrace) }

// IsDebug tells if the logger writes debug messages.
func (l *hcLogger) IsDebug() bool { return l.enabled(slog.LevelDebug) }

// IsInfo tells if the logger writes info messages.
func (l *hcLogger) IsInfo() bool { return l.enabled(slog.LevelInfo) }

// IsWarn tells if the logger writes warn messages.
func (l *hcLogger) IsWarn() bool { return l.enabled(slog.LevelWarn) }

// IsError tells if the logger writes error messages.
func (l *hcLogger) IsError() bool { return l.enabled(slog.LevelError) }

func (l *hcLogger) enabled(level slog.Level) bool {
	return l.handler.Enabled(context.Background(), level)
}

// ImpliedArgs returns a copy of the arguments that With added.
func (l *hcLogger) ImpliedArgs() []any { return slices.Clone(l.implied) }

// With returns a logger that adds args to each message.
func (l *hcLogger) With(args ...any) hclog.Logger {
	implied := append(slices.Clone(l.implied), args...)
	return newHCLogger(l.base, l.level, l.name, implied)
}

// Name returns the name of the logger.
func (l *hcLogger) Name() string { return l.name }

// Named returns a logger with name added to the current name.
func (l *hcLogger) Named(name string) hclog.Logger {
	full := name
	if l.name != "" {
		full = l.name + "." + name
	}
	return newHCLogger(l.base, l.level, full, l.implied)
}

// ResetNamed returns a logger with the name name.
func (l *hcLogger) ResetNamed(name string) hclog.Logger {
	return newHCLogger(l.base, l.level, name, l.implied)
}

// SetLevel changes the shared level. It has no effect when the logger has
// no level.
func (l *hcLogger) SetLevel(level hclog.Level) {
	if l.level != nil {
		l.level.Set(FromHCLog(level))
	}
}

// GetLevel returns the shared level, or the lowest level that the handler
// writes when the logger has no level.
func (l *hcLogger) GetLevel() hclog.Level {
	if l.level != nil {
		return ToHCLog(l.level.Level())
	}
	for _, level := range []slog.Level{LevelTrace, slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		if l.enabled(level) {
			return ToHCLog(level)
		}
	}
	return hclog.Off
}

// StandardLogger returns a log.Logger that writes to this logger.
func (l *hcLogger) StandardLogger(opts *hclog.StandardLoggerOptions) *log.Logger {
	return log.New(l.StandardWriter(opts), "", 0)
}

// StandardWriter returns a writer that writes each write as one message.
func (l *hcLogger) StandardWriter(opts *hclog.StandardLoggerOptions) io.Writer {
	if opts == nil {
		opts = &hclog.StandardLoggerOptions{}
	}
	return &stdWriter{logger: l, opts: *opts}
}

// toAttrs converts hclog key and value pairs to attributes.
func toAttrs(args []any) []slog.Attr {
	attrs := make([]slog.Attr, 0, (len(args)+1)/2)
	for i := 0; i < len(args); i += 2 {
		if i+1 == len(args) {
			attrs = append(attrs, slog.Any(extraValueKey, toValue(args[i])))
			break
		}
		attrs = append(attrs, slog.Attr{Key: toKey(args[i]), Value: toValue(args[i+1])})
	}
	return attrs
}

func toKey(key any) string {
	if s, ok := key.(string); ok {
		return s
	}
	return fmt.Sprint(key)
}

// toValue converts an hclog value. hclog.Format becomes the formatted text,
// and an error becomes its message.
func toValue(value any) slog.Value {
	switch v := value.(type) {
	case hclog.Format:
		if len(v) > 0 {
			if format, ok := v[0].(string); ok {
				return slog.StringValue(fmt.Sprintf(format, v[1:]...))
			}
		}
		return slog.StringValue(fmt.Sprint(v...))
	case error:
		return slog.StringValue(v.Error())
	default:
		return slog.AnyValue(v)
	}
}

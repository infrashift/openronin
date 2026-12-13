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
// Dependencies such as raft and raft-autopilot need an hclog.Logger.
type hcLogger struct {
	// handler holds the name, the implied arguments and the output.
	handler *nameHandler
}

// HCLog returns an hclog.Logger that writes to logger, with the same name
// and attributes. The level of logger applies. SetLevel has no effect.
func HCLog(logger *slog.Logger) hclog.Logger {
	if h, ok := logger.Handler().(*nameHandler); ok {
		return &hcLogger{handler: h}
	}
	return &hcLogger{handler: newNameHandler(logger.Handler(), "", nil)}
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
	writeRecord(l.handler, level, msg, toAttrs(args))
}

// writeRecord writes one record to handler when handler writes level.
func writeRecord(handler slog.Handler, level slog.Level, msg string, attrs []slog.Attr) {
	ctx := context.Background()
	if !handler.Enabled(ctx, level) {
		return
	}
	record := slog.NewRecord(time.Now(), level, msg, 0)
	record.AddAttrs(attrs...)
	if err := handler.Handle(ctx, record); err != nil {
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
func (l *hcLogger) ImpliedArgs() []any {
	var args []any
	if l.handler.node == nil {
		return args
	}
	for _, op := range l.handler.node.ops {
		for _, attr := range op.attrs {
			args = append(args, attr.Key, attr.Value.Any())
		}
	}
	return args
}

// With returns a logger that adds args to each message.
func (l *hcLogger) With(args ...any) hclog.Logger {
	if len(args) == 0 {
		return l
	}
	h := l.handler
	return &hcLogger{handler: newNameHandler(h.root, h.name, h.node.with(attrOp{attrs: toAttrs(args)}))}
}

// Name returns the name of the logger.
func (l *hcLogger) Name() string { return l.handler.name }

// Named returns a logger with name added to the current name.
func (l *hcLogger) Named(name string) hclog.Logger {
	full := name
	if l.handler.name != "" {
		full = l.handler.name + "." + name
	}
	return &hcLogger{handler: newNameHandler(l.handler.root, full, l.handler.node)}
}

// ResetNamed returns a logger with the name name.
func (l *hcLogger) ResetNamed(name string) hclog.Logger {
	return &hcLogger{handler: newNameHandler(l.handler.root, name, l.handler.node)}
}

// SetLevel has no effect. The level of the slog handler applies.
func (l *hcLogger) SetLevel(_ hclog.Level) {}

// GetLevel returns the lowest level that the handler writes.
func (l *hcLogger) GetLevel() hclog.Level {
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
	w := &stdWriter{handler: l.handler, level: slog.LevelInfo}
	if opts == nil {
		return w
	}
	w.infer = opts.InferLevels
	w.skipTimestamp = opts.InferLevelsWithTimestamp
	if opts.ForceLevel != hclog.NoLevel {
		w.level = FromHCLog(opts.ForceLevel)
		w.infer = false
	}
	return w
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

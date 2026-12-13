// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"context"
	"log/slog"

	gsyslog "github.com/hashicorp/go-syslog"
	"github.com/infrashift/openronin/helper/logging"
)

// syslogBuckets is the number of syslog priorities that the agent uses.
const syslogBuckets = 5

// syslogHandler is a slog.Handler that writes each record to syslog, at the
// syslog priority of the record level. It has one handler for each
// priority.
type syslogHandler struct {
	handlers [syslogBuckets]slog.Handler
}

// newSyslogHandler returns a handler that writes the records at level and
// above to l.
func newSyslogHandler(l gsyslog.Syslogger, jsonFormat bool, level slog.Leveler) slog.Handler {
	h := &syslogHandler{}
	for i := range h.handlers {
		h.handlers[i] = logging.NewHandler(&syslogWriter{l: l, priority: syslogPriority(i)}, jsonFormat, level)
	}
	return h
}

// syslogBucket returns the index of the handler for level.
func syslogBucket(level slog.Level) int {
	switch {
	case level >= slog.LevelError:
		return 4
	case level >= slog.LevelWarn:
		return 3
	case level >= slog.LevelInfo:
		return 2
	case level >= slog.LevelDebug:
		return 1
	default:
		return 0
	}
}

// syslogPriority returns the syslog priority of the handler at index i.
func syslogPriority(i int) gsyslog.Priority {
	switch i {
	case 4:
		return gsyslog.LOG_ERR
	case 3:
		return gsyslog.LOG_WARNING
	case 2:
		return gsyslog.LOG_NOTICE
	case 1:
		return gsyslog.LOG_INFO
	default:
		return gsyslog.LOG_DEBUG
	}
}

// Enabled tells if the handler writes records at level.
func (h *syslogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.handlers[0].Enabled(ctx, level)
}

// Handle writes record at the syslog priority of its level.
func (h *syslogHandler) Handle(ctx context.Context, record slog.Record) error { //nolint:gocritic // hugeParam: slog.Handler requires a Record value.
	return h.handlers[syslogBucket(record.Level)].Handle(ctx, record)
}

// WithAttrs returns a handler that adds attrs to each record.
func (h *syslogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &syslogHandler{}
	for i, handler := range h.handlers {
		next.handlers[i] = handler.WithAttrs(attrs)
	}
	return next
}

// WithGroup returns a handler that puts the next attributes in a group.
func (h *syslogHandler) WithGroup(name string) slog.Handler {
	next := &syslogHandler{}
	for i, handler := range h.handlers {
		next.handlers[i] = handler.WithGroup(name)
	}
	return next
}

// syslogWriter writes each line to syslog at one priority.
type syslogWriter struct {
	l        gsyslog.Syslogger
	priority gsyslog.Priority
}

// Write writes p without its end of line.
func (w *syslogWriter) Write(p []byte) (int, error) {
	if err := w.l.WriteLevel(w.priority, bytes.TrimRight(p, "\n")); err != nil {
		return 0, err
	}
	return len(p), nil
}

// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"context"
	"log/slog"
	"slices"
)

// nameHandler adds the logger name to each record. It keeps the name apart
// from the other attributes, so that Named can make a longer name. The
// name attribute comes before the attributes of WithAttrs, as in hclog.
type nameHandler struct {
	// root is the handler with no name and no operations.
	root slog.Handler

	// node holds the WithAttrs and WithGroup operations after the name.
	node *attrNode

	// handler is root with the name attribute and the operations of node.
	handler slog.Handler

	name string
}

func newNameHandler(root slog.Handler, name string, node *attrNode) *nameHandler {
	handler := root
	if name != "" {
		handler = root.WithAttrs([]slog.Attr{slog.String(NameKey, name)})
	}
	return &nameHandler{root: root, node: node, handler: node.apply(handler), name: name}
}

// Enabled tells if the handler writes records at level.
func (h *nameHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.handler.Enabled(ctx, level)
}

// Handle writes the record.
func (h *nameHandler) Handle(ctx context.Context, record slog.Record) error { //nolint:gocritic // hugeParam: slog.Handler requires a Record value.
	return h.handler.Handle(ctx, record)
}

// WithAttrs returns a handler that adds attrs to each record.
func (h *nameHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return newNameHandler(h.root, h.name, h.node.with(attrOp{attrs: slices.Clone(attrs)}))
}

// WithGroup returns a handler that puts the next attributes in a group.
func (h *nameHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return newNameHandler(h.root, h.name, h.node.with(attrOp{group: name}))
}

// Named returns a logger with name added to the name of logger, with a dot
// between the two names. A logger with no name gets the name name.
func Named(logger *slog.Logger, name string) *slog.Logger {
	if h, ok := logger.Handler().(*nameHandler); ok {
		full := name
		if h.name != "" {
			full = h.name + "." + name
		}
		return slog.New(newNameHandler(h.root, full, h.node))
	}
	return slog.New(newNameHandler(logger.Handler(), name, nil))
}

// ResetNamed returns a logger with the name name in place of the name of
// logger.
func ResetNamed(logger *slog.Logger, name string) *slog.Logger {
	if h, ok := logger.Handler().(*nameHandler); ok {
		return slog.New(newNameHandler(h.root, name, h.node))
	}
	return slog.New(newNameHandler(logger.Handler(), name, nil))
}

// Name returns the name of logger, or an empty string.
func Name(logger *slog.Logger) string {
	if h, ok := logger.Handler().(*nameHandler); ok {
		return h.name
	}
	return ""
}

// New returns a logger with the name name that writes to handler.
func New(handler slog.Handler, name string) *slog.Logger {
	return slog.New(newNameHandler(handler, name, nil))
}

// Discard returns a logger that writes nothing.
func Discard() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// Trace writes a message at the trace level. Code that has a context calls
// logger.Log with the context and LevelTrace.
func Trace(logger *slog.Logger, msg string, args ...any) {
	logger.Log(context.Background(), LevelTrace, msg, args...)
}

// IsTrace tells if logger writes trace messages.
func IsTrace(logger *slog.Logger) bool {
	return logger.Enabled(context.Background(), LevelTrace)
}

// IsDebug tells if logger writes debug messages.
func IsDebug(logger *slog.Logger) bool {
	return logger.Enabled(context.Background(), slog.LevelDebug)
}

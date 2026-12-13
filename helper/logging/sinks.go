// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
)

const (
	// MaxSinks is the maximum number of sinks at one time.
	MaxSinks = 256

	// maxDerived is the maximum number of derived handlers that a sink
	// keeps. A sink makes a handler again when the cache is full.
	maxDerived = 4096
)

// ErrTooManySinks is the error when Register finds MaxSinks sinks.
//
// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
var ErrTooManySinks = errors.New("too many log streams: the maximum is 256")

// Sinks is a slog.Handler that sends each record to a set of sinks that
// changes. Each monitor stream adds a sink, and removes it at the end. A
// handler from WithAttrs or WithGroup shares the set, so a new sink also
// gets the records of loggers that exist before it.
type Sinks struct {
	set  *sinkSet
	node *attrNode
}

// sinkSet is the set of sinks that all the handlers of one Sinks share.
type sinkSet struct {
	mu    sync.RWMutex
	sinks []*Sink

	// minLevel is the lowest level of the sinks, or LevelOff when there
	// are no sinks.
	minLevel atomic.Int64
}

// attrNode holds the WithAttrs and WithGroup operations of a handler, in
// order. Each node is a key in the cache of each sink.
type attrNode struct {
	ops []attrOp
}

// attrOp is one WithAttrs or WithGroup operation.
type attrOp struct {
	group string
	attrs []slog.Attr
}

// Sink is one receiver of records, with its own handler and level.
type Sink struct {
	handler slog.Handler
	level   slog.Level

	mu      sync.Mutex
	derived map[*attrNode]slog.Handler
}

// NewSinks returns a Sinks with no sinks.
func NewSinks() *Sinks {
	set := &sinkSet{}
	set.minLevel.Store(int64(LevelOff))
	return &Sinks{set: set}
}

// NewSink returns a sink that sends the records at level and above to
// handler.
func NewSink(handler slog.Handler, level slog.Level) *Sink {
	return &Sink{handler: handler, level: level, derived: map[*attrNode]slog.Handler{}}
}

// Register adds sink to the set. It returns ErrTooManySinks when the set
// is full.
func (s *Sinks) Register(sink *Sink) error {
	if sink == nil {
		return errors.New("logging: the sink is nil")
	}
	s.set.mu.Lock()
	defer s.set.mu.Unlock()
	if len(s.set.sinks) >= MaxSinks {
		return ErrTooManySinks
	}
	s.set.sinks = append(s.set.sinks, sink)
	s.set.updateMinLevel()
	return nil
}

// Deregister removes sink from the set. After Deregister returns, the sink
// gets no more records.
func (s *Sinks) Deregister(sink *Sink) {
	s.set.mu.Lock()
	defer s.set.mu.Unlock()
	s.set.sinks = slices.DeleteFunc(s.set.sinks, func(x *Sink) bool { return x == sink })
	s.set.updateMinLevel()
}

// updateMinLevel sets minLevel from the sinks. The caller holds the lock.
func (set *sinkSet) updateMinLevel() {
	minLevel := LevelOff
	for _, sink := range set.sinks {
		minLevel = min(minLevel, sink.level)
	}
	set.minLevel.Store(int64(minLevel))
}

// Enabled tells if a sink wants records at level.
func (s *Sinks) Enabled(_ context.Context, level slog.Level) bool {
	return int64(level) >= s.set.minLevel.Load()
}

// Handle sends record to each sink whose level it reaches.
func (s *Sinks) Handle(ctx context.Context, record slog.Record) error { //nolint:gocritic // hugeParam: slog.Handler requires a Record value.
	s.set.mu.RLock()
	defer s.set.mu.RUnlock()
	var errs []error
	for _, sink := range s.set.sinks {
		if record.Level < sink.level {
			continue
		}
		if err := sink.handlerFor(s.node).Handle(ctx, record); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// WithAttrs returns a handler that adds attrs to each record.
func (s *Sinks) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return s
	}
	return &Sinks{set: s.set, node: s.node.with(attrOp{attrs: slices.Clone(attrs)})}
}

// WithGroup returns a handler that puts the next attributes in a group.
func (s *Sinks) WithGroup(name string) slog.Handler {
	if name == "" {
		return s
	}
	return &Sinks{set: s.set, node: s.node.with(attrOp{group: name})}
}

// with returns a new node with the operations of n and then op. n can be
// nil.
func (n *attrNode) with(op attrOp) *attrNode {
	var ops []attrOp
	if n != nil {
		ops = slices.Clone(n.ops)
	}
	return &attrNode{ops: append(ops, op)}
}

// apply returns handler with the operations of the node, in order. A nil
// node has no operations.
func (n *attrNode) apply(handler slog.Handler) slog.Handler {
	if n == nil {
		return handler
	}
	for _, op := range n.ops {
		if op.group != "" {
			handler = handler.WithGroup(op.group)
			continue
		}
		handler = handler.WithAttrs(op.attrs)
	}
	return handler
}

// handlerFor returns the handler of the sink with the operations of node.
func (sink *Sink) handlerFor(node *attrNode) slog.Handler {
	if node == nil {
		return sink.handler
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if handler, ok := sink.derived[node]; ok {
		return handler
	}
	handler := node.apply(sink.handler)
	if len(sink.derived) < maxDerived {
		sink.derived[node] = handler
	}
	return handler
}

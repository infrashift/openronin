// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// sinkLogger returns a logger that writes to sinks only, so a record
// reaches the output only through a sink.
func sinkLogger() (*Sinks, *slog.LevelVar) {
	lv := &slog.LevelVar{}
	lv.Set(slog.LevelError)
	return NewSinks(), lv
}

func TestSinks_LateSinkGetsAttrs(t *testing.T) {
	ci.Parallel(t)
	var out bytes.Buffer
	sinks, lv := sinkLogger()
	root := slog.NewMultiHandler(NewHandler(&out, false, lv), sinks)

	// The logger exists before the sink, as in the agent.
	logger := NewHCLog(root, lv, "agent").Named("client").With("alloc_id", "a1")
	logger.Debug("before the sink")
	must.False(t, logger.IsDebug())

	var monitor bytes.Buffer
	sink := NewSink(NewHandler(&monitor, true, slog.LevelDebug), slog.LevelDebug)
	must.NoError(t, sinks.Register(sink))
	must.True(t, logger.IsDebug())
	must.False(t, logger.IsTrace())

	logger.Debug("to the sink", "k", "v")
	logger.Trace("below the sink")
	got := lines(t, &monitor)
	must.Len(t, 1, got)
	must.Eq(t, "agent.client", got[0][NameKey])
	must.Eq(t, "a1", got[0]["alloc_id"])
	must.Eq(t, "v", got[0]["k"])

	// The main output is at the error level, so it has nothing.
	must.Eq(t, 0, out.Len())

	sinks.Deregister(sink)
	must.False(t, logger.IsDebug())
	logger.Error("after the sink")
	must.Len(t, 1, lines(t, &monitor))
	must.True(t, strings.Contains(out.String(), "after the sink"))
}

func TestSinks_Groups(t *testing.T) {
	ci.Parallel(t)
	sinks := NewSinks()
	var monitor bytes.Buffer
	must.NoError(t, sinks.Register(NewSink(NewHandler(&monitor, true, LevelTrace), LevelTrace)))

	logger := slog.New(sinks).WithGroup("g").With("a", 1)
	logger.Info("one", "b", 2)
	logger.Info("two", "b", 3)

	got := lines(t, &monitor)
	must.Len(t, 2, got)
	group, ok := got[1]["g"].(map[string]any)
	must.True(t, ok)
	must.Eq[any](t, float64(1), group["a"])
	must.Eq[any](t, float64(3), group["b"])
}

func TestSinks_Limit(t *testing.T) {
	ci.Parallel(t)
	sinks := NewSinks()
	all := make([]*Sink, 0, MaxSinks)
	for range MaxSinks {
		sink := NewSink(slog.DiscardHandler, slog.LevelInfo)
		must.NoError(t, sinks.Register(sink))
		all = append(all, sink)
	}
	must.ErrorIs(t, sinks.Register(NewSink(slog.DiscardHandler, slog.LevelInfo)), ErrTooManySinks)
	must.Error(t, sinks.Register(nil))

	sinks.Deregister(all[0])
	must.NoError(t, sinks.Register(NewSink(slog.DiscardHandler, LevelTrace)))
	must.True(t, sinks.Enabled(t.Context(), LevelTrace))
}

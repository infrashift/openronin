// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// slogLogger returns a logger at the trace level with the name "agent"
// that writes JSON lines to the returned buffer.
func slogLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return New(NewHandler(&buf, true, LevelTrace), "agent"), &buf
}

func TestNamed_JoinsNames(t *testing.T) {
	ci.Parallel(t)
	logger, buf := slogLogger()

	client := Named(logger, "client").With("node_id", "n1")
	Named(client, "gc").Info("collected", "count", 3)
	ResetNamed(client, "raft").Warn("slow")
	Named(Discard(), "x").Info("lost")
	Trace(Named(slog.New(NewHandler(buf, true, LevelTrace)), "plain"), "detail")

	got := lines(t, buf)
	must.Len(t, 3, got)
	must.Eq(t, "agent.client.gc", got[0][NameKey])
	must.Eq(t, "n1", got[0]["node_id"])
	must.Eq(t, "raft", got[1][NameKey])
	must.Eq(t, "n1", got[1]["node_id"])
	must.Eq(t, "plain", got[2][NameKey])
	must.Eq(t, "TRACE", got[2]["level"])

	must.Eq(t, "agent.client", Name(client))
	must.Eq(t, "", Name(Discard()))
	must.True(t, IsTrace(logger))
	must.True(t, IsDebug(logger))
	must.False(t, IsDebug(Discard()))
}

func TestNamed_NameBeforeAttrs(t *testing.T) {
	ci.Parallel(t)
	var buf bytes.Buffer
	logger := New(NewHandler(&buf, false, slog.LevelInfo), "agent")

	Named(logger.With("k", "v"), "http").Info("request")

	must.StrContains(t, buf.String(), `msg=request logger=agent.http k=v`)
}

func TestNamed_Groups(t *testing.T) {
	ci.Parallel(t)
	logger, buf := slogLogger()

	Named(logger.WithGroup("req").With("id", 7), "http").Info("done")

	got := lines(t, buf)
	must.Len(t, 1, got)
	must.Eq(t, "agent.http", got[0][NameKey])
	group, ok := got[0]["req"].(map[string]any)
	must.True(t, ok)
	must.Eq[any](t, float64(7), group["id"])
}

func TestHCLog_FromSlog(t *testing.T) {
	ci.Parallel(t)
	logger, buf := slogLogger()

	hc := HCLog(Named(logger, "client").With("node_id", "n1"))
	must.Eq(t, "agent.client", hc.Name())
	must.Eq(t, []any{"node_id", "n1"}, hc.ImpliedArgs())
	hc.Named("raft").Info("from hclog")
	HCLog(Discard()).Error("nothing")

	got := lines(t, buf)
	must.Len(t, 1, got)
	must.Eq(t, "agent.client.raft", got[0][NameKey])
	must.Eq(t, "n1", got[0]["node_id"])
}

func TestStandardWriter_Slog(t *testing.T) {
	ci.Parallel(t)
	logger, buf := slogLogger()

	std := StandardLogger(logger, StdOptions{InferLevels: true})
	std.Print("[WARN] serf: slow")
	std.Print("no mark")
	w := StandardWriter(logger, StdOptions{InferLevels: true, WithTimestamp: true})
	_, err := w.Write([]byte("2026/12/13 10:00:00 [DEBUG] memberlist: ping\n"))
	must.NoError(t, err)

	got := lines(t, buf)
	must.Len(t, 3, got)
	must.Eq(t, "WARN", got[0]["level"])
	must.Eq(t, "serf: slow", got[0]["msg"])
	must.Eq(t, "INFO", got[1]["level"])
	must.Eq(t, "no mark", got[1]["msg"])
	must.Eq(t, "DEBUG", got[2]["level"])
	must.Eq(t, "memberlist: ping", got[2]["msg"])
}

func TestWriteJSONLine(t *testing.T) {
	ci.Parallel(t)
	logger, buf := slogLogger()
	helper := Named(logger, "logmon")

	var line bytes.Buffer
	New(NewHandler(&line, true, LevelTrace), "inner").Warn("fifo gone", "path", "/a", "n", 2)
	WriteJSONLine(helper, line.Bytes())
	WriteJSONLine(helper, []byte("panic: boom"))
	WriteJSONLine(helper, []byte(`{"level":"TRACE","msg":"tick"}`))
	WriteJSONLine(helper, []byte(`{"level":"bogus","msg":"odd level"}`))
	WriteJSONLine(helper, []byte("   "))

	got := lines(t, buf)
	must.Len(t, 4, got)
	must.Eq(t, "WARN", got[0]["level"])
	must.Eq(t, "fifo gone", got[0]["msg"])
	must.Eq(t, "agent.logmon", got[0][NameKey])
	must.Eq(t, "/a", got[0]["path"])
	must.Eq[any](t, float64(2), got[0]["n"])
	must.Eq(t, "INFO", got[1]["level"])
	must.Eq(t, "panic: boom", got[1]["msg"])
	must.Eq(t, "TRACE", got[2]["level"])
	must.Eq(t, "INFO", got[3]["level"])
}

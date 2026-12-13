// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// jsonLogger returns a logger at level that writes JSON lines to the
// returned buffer.
func jsonLogger(level slog.Level) (hclog.Logger, *slog.LevelVar, *bytes.Buffer) {
	var buf bytes.Buffer
	lv := &slog.LevelVar{}
	lv.Set(level)
	return HCLog(New(NewHandler(&buf, true, lv), "agent")), lv, &buf
}

// lines decodes each JSON line in buf.
func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		m := map[string]any{}
		must.NoError(t, json.Unmarshal([]byte(line), &m))
		out = append(out, m)
	}
	return out
}

func TestHCLog_NamesAndArgs(t *testing.T) {
	ci.Parallel(t)
	logger, _, buf := jsonLogger(LevelTrace)

	client := logger.Named("client").With("node_id", "n1")
	client.Named("gc").Info("collected", "count", 3)
	client.ResetNamed("raft").Warn("slow", "error", errors.New("timeout"))
	logger.Trace("detail", "value", hclog.Fmt("%03d", 7), "odd")

	got := lines(t, buf)
	must.Len(t, 3, got)

	must.Eq(t, "agent.client.gc", got[0][NameKey])
	must.Eq(t, "n1", got[0]["node_id"])
	must.Eq[any](t, float64(3), got[0]["count"])
	must.Eq(t, "INFO", got[0]["level"])

	must.Eq(t, "raft", got[1][NameKey])
	must.Eq(t, "n1", got[1]["node_id"])
	must.Eq(t, "timeout", got[1]["error"])

	must.Eq(t, "TRACE", got[2]["level"])
	must.Eq(t, "007", got[2]["value"])
	must.Eq(t, "odd", got[2][extraValueKey])

	must.Eq(t, []any{"node_id", "n1"}, client.ImpliedArgs())
	must.Eq(t, "agent.client", client.Name())
}

func TestHCLog_Levels(t *testing.T) {
	ci.Parallel(t)
	logger, lv, buf := jsonLogger(slog.LevelInfo)

	must.False(t, logger.IsDebug())
	must.True(t, logger.IsInfo())
	must.Eq(t, hclog.Info, logger.GetLevel())
	logger.Debug("hidden")
	must.Eq(t, 0, buf.Len())

	// SetLevel has no effect. The level of the handler applies.
	logger.Named("child").SetLevel(hclog.Debug)
	must.Eq(t, slog.LevelInfo, lv.Level())
	lv.Set(slog.LevelDebug)
	must.True(t, logger.IsDebug())
	must.Eq(t, hclog.Debug, logger.GetLevel())
	logger.Debug("shown")
	must.Len(t, 1, lines(t, buf))

	lv.Set(LevelOff)
	must.False(t, logger.IsError())
	must.Eq(t, hclog.Off, logger.GetLevel())
	logger.Log(hclog.Off, "never")
	must.Len(t, 1, lines(t, buf))
}

func TestHCLog_StandardWriter(t *testing.T) {
	ci.Parallel(t)
	logger, _, buf := jsonLogger(LevelTrace)

	w := logger.StandardWriter(&hclog.StandardLoggerOptions{InferLevels: true, InferLevelsWithTimestamp: true})
	_, err := w.Write([]byte("2026/12/13 10:00:00 [WARN] raft: slow peer\n"))
	must.NoError(t, err)
	_, err = w.Write([]byte("[DEBUG] memberlist: probe\n"))
	must.NoError(t, err)
	_, err = w.Write([]byte("no mark [x]\n"))
	must.NoError(t, err)

	forced := logger.StandardLogger(&hclog.StandardLoggerOptions{ForceLevel: hclog.Error})
	forced.Print("[DEBUG] still an error")

	got := lines(t, buf)
	must.Len(t, 4, got)
	must.Eq(t, "WARN", got[0]["level"])
	must.Eq(t, "raft: slow peer", got[0]["msg"])
	must.Eq(t, "DEBUG", got[1]["level"])
	must.Eq(t, "memberlist: probe", got[1]["msg"])
	must.Eq(t, "INFO", got[2]["level"])
	must.Eq(t, "no mark [x]", got[2]["msg"])
	must.Eq(t, "ERROR", got[3]["level"])
}

func TestParseLevel(t *testing.T) {
	ci.Parallel(t)
	for name, want := range map[string]slog.Level{
		"trace": LevelTrace, "DEBUG": slog.LevelDebug, "Info": slog.LevelInfo,
		"warn": slog.LevelWarn, "error": slog.LevelError, "OFF": LevelOff,
	} {
		got, err := ParseLevel(name)
		must.NoError(t, err)
		must.Eq(t, want, got, must.Sprint(name))
		must.Eq(t, want, FromHCLog(ToHCLog(want)), must.Sprint(name))
	}
	spaced, err := ParseLevel(" warn ")
	must.NoError(t, err)
	must.Eq(t, slog.LevelWarn, spaced)

	_, err = ParseLevel("verbose")
	must.ErrorContains(t, err, `unknown log level "verbose"`)
}

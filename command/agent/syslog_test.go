// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"log/slog"
	"strings"
	"testing"

	gsyslog "github.com/hashicorp/go-syslog"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/shoenig/test/must"
)

// fakeSyslog records each message and its priority.
type fakeSyslog struct {
	priorities []gsyslog.Priority
	messages   []string
}

func (f *fakeSyslog) WriteLevel(p gsyslog.Priority, b []byte) error {
	f.priorities = append(f.priorities, p)
	f.messages = append(f.messages, string(b))
	return nil
}

func (f *fakeSyslog) Write(b []byte) (int, error) {
	return len(b), f.WriteLevel(gsyslog.LOG_NOTICE, b)
}

func (f *fakeSyslog) Close() error { return nil }

func TestSyslogHandler(t *testing.T) {
	ci.Parallel(t)

	fake := &fakeSyslog{}
	level := &slog.LevelVar{}
	level.Set(logging.LevelTrace)
	logger := logging.NewHCLog(newSyslogHandler(fake, false, level), level, "agent").With("k", "v")

	logger.Trace("t")
	logger.Debug("d")
	logger.Info("i")
	logger.Warn("w")
	logger.Error("e")
	level.Set(slog.LevelInfo)
	logger.Debug("hidden")

	must.Eq(t, []gsyslog.Priority{
		gsyslog.LOG_DEBUG, gsyslog.LOG_INFO, gsyslog.LOG_NOTICE, gsyslog.LOG_WARNING, gsyslog.LOG_ERR,
	}, fake.priorities)
	must.Len(t, 5, fake.messages)
	must.True(t, strings.Contains(fake.messages[4], `level=ERROR msg=e logger=agent k=v`), must.Sprint(fake.messages[4]))
	must.False(t, strings.HasSuffix(fake.messages[4], "\n"))
}

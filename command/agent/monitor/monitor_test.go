// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package monitor

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/stretchr/testify/require"
)

// testLogger returns a logger at level whose main output goes nowhere, and
// its log sinks.
func testLogger(level slog.Level) (hclog.Logger, *logging.Sinks) {
	lv := &slog.LevelVar{}
	lv.Set(level)
	sinks := logging.NewSinks()
	handler := slog.NewMultiHandler(logging.NewHandler(io.Discard, false, lv), sinks)
	return logging.NewHCLog(handler, lv, "agent"), sinks
}

func TestMonitor_Start(t *testing.T) {
	ci.Parallel(t)

	logger, sinks := testLogger(slog.LevelError)

	m := New(512, sinks, slog.LevelDebug, false)

	logCh, err := m.Start()
	require.NoError(t, err)
	defer m.Stop()

	go func() {
		logger.Debug("test log")
		time.Sleep(10 * time.Millisecond)
	}()

	for {
		select {
		case log := <-logCh:
			require.Contains(t, string(log), `level=DEBUG msg="test log" logger=agent`)
			return
		case <-time.After(3 * time.Second):
			t.Fatal("Expected to receive from log channel")
		}
	}
}

// Ensure number of dropped messages are logged
func TestMonitor_DroppedMessages(t *testing.T) {
	ci.Parallel(t)

	logger, sinks := testLogger(slog.LevelWarn)

	m := newMonitor(5, sinks, slog.LevelDebug, false)
	m.droppedDuration = 5 * time.Millisecond

	doneCh := make(chan struct{})
	defer close(doneCh)

	logCh, err := m.Start()
	require.NoError(t, err)

	for i := 0; i <= 100; i++ {
		logger.Debug(fmt.Sprintf("test message %d", i))
	}

	received := ""
	passed := make(chan struct{})
	go func() {
		for {
			select {
			case recv := <-logCh:
				received += string(recv)
				if strings.Contains(received, `level=WARN msg="monitor dropped logs during monitor request" dropped=`) {
					close(passed)
				}
			}
		}
	}()

TEST:
	for {
		select {
		case <-passed:
			break TEST
		case <-time.After(2 * time.Second):
			require.Fail(t, "expected to see warn dropped messages")
		}
	}
}

// A monitor of an agent with no log sinks fails to start.
func TestMonitor_NoSinks(t *testing.T) {
	ci.Parallel(t)

	_, err := New(5, nil, slog.LevelDebug, false).Start()
	require.ErrorContains(t, err, "no log streams")
}

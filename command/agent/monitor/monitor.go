// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package monitor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/infrashift/openronin/helper"
	"github.com/infrashift/openronin/helper/logging"
)

// Monitor streams the agent logs. It adds a sink to the log sinks of the
// agent, so a stream can have a lower level than the agent logs.
type Monitor interface {
	// Start adds the sink and returns a channel that gets each log
	// message. It returns an error when the agent has too many streams.
	Start() (<-chan []byte, error)

	// Stop removes the sink and closes the log channels.
	Stop()
}

// monitor implements the Monitor interface
type monitor struct {
	// protects droppedCount and logCh
	sync.Mutex

	sink *logging.Sink

	// sinks are the log sinks of the agent.
	sinks *logging.Sinks

	// level and jsonFormat are the settings of the stream.
	level      slog.Level
	jsonFormat bool

	// logCh is a buffered chan where we send logs when streaming
	logCh chan []byte

	// doneCh coordinates the shutdown of logCh
	doneCh chan struct{}

	// droppedCount is the current count of messages
	// that were dropped from the logCh buffer.
	// only access under lock
	droppedCount int
	bufSize      int
	// droppedDuration is the amount of time we should
	// wait to check for dropped messages. Defaults
	// to 3 seconds
	droppedDuration time.Duration
}

// New creates a Monitor for the messages at level and above in sinks. The
// messages are JSON when jsonFormat is true. Call Start to start the
// stream.
func New(buf int, sinks *logging.Sinks, level slog.Level, jsonFormat bool) Monitor {
	return newMonitor(buf, sinks, level, jsonFormat)
}

func newMonitor(buf int, sinks *logging.Sinks, level slog.Level, jsonFormat bool) *monitor {
	sw := &monitor{
		sinks:           sinks,
		level:           level,
		jsonFormat:      jsonFormat,
		logCh:           make(chan []byte, buf),
		doneCh:          make(chan struct{}, 1),
		bufSize:         buf,
		droppedDuration: 3 * time.Second,
	}
	sw.sink = logging.NewSink(logging.NewHandler(sw, jsonFormat, level), level)
	return sw
}

// Stop removes the sink and stops the stream.
func (d *monitor) Stop() {
	d.sinks.Deregister(d.sink)
	close(d.doneCh)
}

// Start adds the sink to the agent log sinks and starts to send the log
// messages over the returned channel.
func (d *monitor) Start() (<-chan []byte, error) {
	if d.sinks == nil {
		return nil, errors.New("this agent has no log streams")
	}
	if err := d.sinks.Register(d.sink); err != nil {
		return nil, err
	}

	streamCh := make(chan []byte, d.bufSize)
	go d.forward(streamCh)
	go d.watchDropped()
	return streamCh, nil
}

// forward sends the messages in logCh to streamCh until Stop.
func (d *monitor) forward(streamCh chan<- []byte) {
	defer close(streamCh)

	// semscope: allow(NASA-P10-02) The stream runs until Stop closes doneCh.
	for {
		select {
		case log := <-d.logCh:
			select {
			case <-d.doneCh:
				return
			case streamCh <- log:
			}
		case <-d.doneCh:
			return
		}
	}
}

// watchDropped adds a warning to logCh at each interval when the stream
// dropped messages. It runs until Stop.
func (d *monitor) watchDropped() {
	timer, stop := helper.NewSafeTimer(d.droppedDuration)
	defer stop()

	// semscope: allow(NASA-P10-02) The check runs until Stop closes doneCh.
	for {
		timer.Reset(d.droppedDuration)

		select {
		case <-d.doneCh:
			return
		case <-timer.C:
			if !d.sendDropped() {
				return
			}
		}
	}
}

// sendDropped puts the dropped message warning in logCh. When logCh is
// full, it removes one message to make space. It returns false after Stop.
func (d *monitor) sendDropped() bool {
	d.Lock()
	defer d.Unlock()

	if d.droppedCount == 0 {
		return true
	}
	dropped := d.droppedMessage(d.droppedCount)
	select {
	case <-d.doneCh:
		return false
	case d.logCh <- dropped:
	default:
		// Remove a message to make space for the warning.
		select {
		case <-d.logCh:
			d.droppedCount++
			dropped = d.droppedMessage(d.droppedCount)
		default:
		}
		d.logCh <- dropped
	}
	d.droppedCount = 0
	return true
}

// droppedMessage returns a warning message, in the format of the stream,
// that tells how many messages the stream dropped.
func (d *monitor) droppedMessage(count int) []byte {
	var buf bytes.Buffer
	record := slog.NewRecord(time.Now(), slog.LevelWarn, "monitor dropped logs during monitor request", 0)
	record.AddAttrs(slog.Int("dropped", count))
	if err := logging.NewHandler(&buf, d.jsonFormat, slog.LevelWarn).Handle(context.Background(), record); err != nil {
		return []byte(fmt.Sprintf("monitor dropped %d logs during monitor request\n", count))
	}
	return buf.Bytes()
}

// Write attempts to send latest log to logCh
// it drops the log if channel is unavailable to receive
func (d *monitor) Write(p []byte) (n int, err error) {
	d.Lock()
	defer d.Unlock()

	// ensure logCh is still open
	select {
	case <-d.doneCh:
		return
	default:
	}

	bytes := make([]byte, len(p))
	copy(bytes, p)

	select {
	case d.logCh <- bytes:
	default:
		d.droppedCount++
	}

	return len(p), nil
}

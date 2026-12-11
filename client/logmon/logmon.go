// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package logmon

import (
	"sync"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/hashicorp/nomad/client/logmon/tasklog"
)

// LogConfig is the log configuration of one task.
type LogConfig = tasklog.Config

// LogMon copies the output of one task into log files. The client gets a
// LogMon from the logmon plugin process.
type LogMon interface {
	Start(*LogConfig) error
	Stop() error
}

// NewLogMon returns a LogMon that logs to logger.
func NewLogMon(logger hclog.Logger) LogMon {
	return &logmonImpl{
		logger: logger,
	}
}

type logmonImpl struct {
	logger hclog.Logger
	tl     *tasklog.TaskLogger
	lock   sync.Mutex
}

func (l *logmonImpl) Start(cfg *LogConfig) error {
	l.lock.Lock()
	defer l.lock.Unlock()

	// This is the first call to Start.
	if l.tl == nil {
		return l.start(cfg)
	}

	// The task closed stdout and stderr, for example in a task restart.
	// Start a new TaskLogger.
	if !l.tl.IsRunning() {
		l.tl.Close()
		return l.start(cfg)
	}

	// The TaskLogger copies the output now, so do nothing.
	return nil
}

func (l *logmonImpl) start(cfg *LogConfig) error {
	tl, err := tasklog.NewTaskLogger(cfg, l.logger)
	if err != nil {
		return err
	}
	l.tl = tl
	return nil
}

func (l *logmonImpl) Stop() error {
	l.lock.Lock()
	defer l.lock.Unlock()
	if l.tl != nil {
		l.tl.Close()
	}
	return nil
}

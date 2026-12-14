// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/infrashift/openronin/nomad/structs/config"
)

// auditEventType is the event type of an audit event.
const auditEventType = "audit"

// auditLog is the audit log of the agent (ADR-0041). It writes each event
// as one line of JSON to each sink. A reload replaces the sinks and the
// filters, and the HTTP servers keep the same auditLog.
type auditLog struct {
	lock    sync.RWMutex
	enabled bool
	sinks   []*auditSink
	filters []*config.AuditFilter
	logger  *slog.Logger
}

// auditSink is one file of the audit log.
type auditSink struct {
	name     string
	enforced bool
	file     *logFile
}

// newAuditLog returns an audit log that is off.
func newAuditLog(logger *slog.Logger) *auditLog {
	return &auditLog{logger: logger}
}

// apply sets the configuration of the audit log. It adds the defaults,
// checks the configuration, and replaces the sinks and the filters. On an
// error, the audit log does not change.
func (l *auditLog) apply(conf *config.AuditConfig, dataDir string) error {
	c := conf.WithDefaults(dataDir)
	if err := c.Check(); err != nil {
		return err
	}
	var sinks []*auditSink
	if c.IsEnabled() {
		var err error
		if sinks, err = openAuditSinks(c.Sinks); err != nil {
			return err
		}
	}

	l.lock.Lock()
	old := l.sinks
	l.enabled = c.IsEnabled()
	l.sinks = sinks
	l.filters = c.Filters
	l.lock.Unlock()

	// The new configuration is in use. A failure of the old files goes only
	// to the agent log.
	if err := closeAuditSinks(old); err != nil {
		l.logger.Warn("audit log close failed", "error", err)
	}
	return nil
}

// openAuditSinks makes the directory of each sink and checks that the agent
// can write the file.
func openAuditSinks(conf []*config.AuditSink) ([]*auditSink, error) {
	sinks := make([]*auditSink, 0, len(conf))
	for _, s := range conf {
		mode, err := s.FileMode()
		if err != nil {
			return nil, errors.Join(err, closeAuditSinks(sinks))
		}
		dir := filepath.Dir(s.Path)
		if merr := os.MkdirAll(dir, 0o700); merr != nil {
			return nil, errors.Join(fmt.Errorf("audit: sink %q: %w", s.Name, merr), closeAuditSinks(sinks))
		}
		file := &logFile{
			fileName: filepath.Base(s.Path),
			logPath:  dir,
			duration: s.RotateDuration,
			MaxBytes: s.RotateBytes,
			MaxFiles: s.RotateMaxFiles,
			mode:     mode,
		}
		file.acquire.Lock()
		err = file.openNew()
		file.acquire.Unlock()
		if err != nil {
			return nil, errors.Join(fmt.Errorf("audit: sink %q: %w", s.Name, err), closeAuditSinks(sinks))
		}
		sinks = append(sinks, &auditSink{
			name:     s.Name,
			enforced: s.DeliveryGuarantee == config.AuditDeliveryEnforced,
			file:     file,
		})
	}
	return sinks, nil
}

func closeAuditSinks(sinks []*auditSink) error {
	var errs []error
	for _, s := range sinks {
		if err := s.file.close(); err != nil && !errors.Is(err, os.ErrClosed) {
			errs = append(errs, fmt.Errorf("audit: sink %q: %w", s.name, err))
		}
	}
	return errors.Join(errs...)
}

// Event writes an audit event to each sink. The payload must be an
// *auditEvent. It returns an error when a sink with the delivery guarantee
// "enforced" fails. A failure of a "best-effort" sink only goes to the agent
// log.
func (l *auditLog) Event(_ context.Context, eventType string, payload any) error {
	ev, ok := payload.(*auditEvent)
	if !ok || eventType != auditEventType {
		return fmt.Errorf("audit: unknown event %q of type %T", eventType, payload)
	}

	l.lock.RLock()
	defer l.lock.RUnlock()
	if !l.enabled || auditFiltered(l.filters, ev) {
		return nil
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	line = append(line, '\n')

	var errs []error
	for _, s := range l.sinks {
		if _, err := s.file.Write(line); err != nil {
			if s.enforced {
				errs = append(errs, fmt.Errorf("audit: sink %q: %w", s.name, err))
				continue
			}
			l.logger.Warn("audit log write failed", "sink", s.name, "error", err)
		}
	}
	return errors.Join(errs...)
}

// Enabled tells if the audit log is on.
func (l *auditLog) Enabled() bool {
	l.lock.RLock()
	defer l.lock.RUnlock()
	return l.enabled
}

// SetEnabled turns the audit log on or off. It has an effect only when the
// audit log has sinks.
func (l *auditLog) SetEnabled(enabled bool) {
	l.lock.Lock()
	defer l.lock.Unlock()
	l.enabled = enabled && len(l.sinks) > 0
}

// Reopen closes the files. The next event opens them again, for example
// after an external tool moved the files.
func (l *auditLog) Reopen() error {
	l.lock.RLock()
	defer l.lock.RUnlock()
	return closeAuditSinks(l.sinks)
}

// DeliveryEnforced tells if a sink has the delivery guarantee "enforced".
func (l *auditLog) DeliveryEnforced() bool {
	l.lock.RLock()
	defer l.lock.RUnlock()
	for _, s := range l.sinks {
		if s.enforced {
			return true
		}
	}
	return false
}

// shutdown closes the files and turns the audit log off.
func (l *auditLog) shutdown() error {
	l.lock.Lock()
	sinks := l.sinks
	l.sinks = nil
	l.enabled = false
	l.lock.Unlock()
	return closeAuditSinks(sinks)
}

// auditFiltered tells if a filter removes the event. A filter matches when
// each of its lists matches. An empty list matches all values.
func auditFiltered(filters []*config.AuditFilter, ev *auditEvent) bool {
	for _, f := range filters {
		if f.Type != config.AuditFilterTypeHTTP {
			continue
		}
		if auditListMatches(f.Stages, ev.Stage, false) &&
			auditListMatches(f.Operations, ev.Request.Operation, false) &&
			auditListMatches(f.Endpoints, ev.Request.Endpoint, true) {
			return true
		}
	}
	return false
}

// auditListMatches tells if a value matches a pattern of the list. "*"
// matches all values. With prefix, a pattern with "*" at the end matches
// each value with that prefix.
func auditListMatches(list []string, value string, prefix bool) bool {
	if len(list) == 0 {
		return true
	}
	for _, p := range list {
		if p == config.AuditMatchAll || p == value {
			return true
		}
		if start, ok := strings.CutSuffix(p, config.AuditMatchAll); prefix && ok && strings.HasPrefix(value, start) {
			return true
		}
	}
	return false
}

// SPDX-License-Identifier: MPL-2.0

package config

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The values of the Audit block (ADR-0041).
const (
	AuditDeliveryEnforced   = "enforced"
	AuditDeliveryBestEffort = "best-effort"
	AuditSinkTypeFile       = "file"
	AuditFormatJSON         = "json"
	AuditFilterTypeHTTP     = "HTTPEvent"
	AuditStageReceived      = "OperationReceived"
	AuditStageComplete      = "OperationComplete"
	AuditMatchAll           = "*"

	// DefaultAuditSinkName and DefaultAuditFileName name the sink that the
	// agent adds when the Audit block has no sink.
	DefaultAuditSinkName = "audit"
	DefaultAuditFileName = "audit.log"

	// DefaultAuditRotateDuration is the rotation time of a sink without
	// RotateDuration.
	DefaultAuditRotateDuration = 24 * time.Hour

	// DefaultAuditMode is the file mode of a sink without Mode.
	DefaultAuditMode = "0600"

	// MaxAuditSinks, MaxAuditFilters and MaxAuditFilterValues limit the
	// size of the Audit block.
	MaxAuditSinks        = 8
	MaxAuditFilters      = 64
	MaxAuditFilterValues = 64
)

// IsEnabled tells if the audit log is on.
func (a *AuditConfig) IsEnabled() bool {
	return a != nil && a.Enabled != nil && *a.Enabled
}

// WithDefaults returns a copy of a with the default values. An Audit block
// without a sink gets one sink in <dataDir>/audit. A sink without a value
// gets the default value.
func (a *AuditConfig) WithDefaults(dataDir string) *AuditConfig {
	c := a.Copy()
	if c == nil {
		c = &AuditConfig{}
	}
	if len(c.Sinks) == 0 && dataDir != "" {
		c.Sinks = []*AuditSink{{
			Name: DefaultAuditSinkName,
			Path: filepath.Join(dataDir, "audit", DefaultAuditFileName),
		}}
	}
	for _, s := range c.Sinks {
		s.setDefaults()
	}
	for _, f := range c.Filters {
		if f.Type == "" {
			f.Type = AuditFilterTypeHTTP
		}
	}
	return c
}

func (s *AuditSink) setDefaults() {
	if s.Type == "" {
		s.Type = AuditSinkTypeFile
	}
	if s.Format == "" {
		s.Format = AuditFormatJSON
	}
	if s.DeliveryGuarantee == "" {
		s.DeliveryGuarantee = AuditDeliveryEnforced
	}
	if s.RotateDuration == 0 {
		s.RotateDuration = DefaultAuditRotateDuration
	}
	if s.Mode == "" {
		s.Mode = DefaultAuditMode
	}
}

// Check returns an error when the Audit block is not correct. Call it on
// the result of WithDefaults. An Audit block that is off is always correct.
func (a *AuditConfig) Check() error {
	if !a.IsEnabled() {
		return nil
	}
	if len(a.Sinks) == 0 {
		return errors.New("audit: the audit log needs a sink, or a data directory for the default sink")
	}
	if len(a.Sinks) > MaxAuditSinks {
		return fmt.Errorf("audit: %d sinks, the maximum is %d", len(a.Sinks), MaxAuditSinks)
	}
	if len(a.Filters) > MaxAuditFilters {
		return fmt.Errorf("audit: %d filters, the maximum is %d", len(a.Filters), MaxAuditFilters)
	}
	if err := checkAuditSinks(a.Sinks); err != nil {
		return err
	}
	return checkAuditFilters(a.Filters)
}

func checkAuditSinks(sinks []*AuditSink) error {
	names := make(map[string]bool, len(sinks))
	paths := make(map[string]bool, len(sinks))
	for _, s := range sinks {
		if err := s.validate(); err != nil {
			return fmt.Errorf("audit: sink %q: %w", s.Name, err)
		}
		if names[s.Name] {
			return fmt.Errorf("audit: two sinks have the name %q", s.Name)
		}
		if paths[s.Path] {
			return fmt.Errorf("audit: two sinks have the path %q", s.Path)
		}
		names[s.Name] = true
		paths[s.Path] = true
	}
	return nil
}

func checkAuditFilters(filters []*AuditFilter) error {
	names := make(map[string]bool, len(filters))
	for _, f := range filters {
		if err := f.validate(); err != nil {
			return fmt.Errorf("audit: filter %q: %w", f.Name, err)
		}
		if names[f.Name] {
			return fmt.Errorf("audit: two filters have the name %q", f.Name)
		}
		names[f.Name] = true
	}
	return nil
}

func (s *AuditSink) validate() error {
	switch {
	case s == nil:
		return errors.New("the sink is empty")
	case s.Name == "":
		return errors.New("the sink has no name")
	case s.Type != AuditSinkTypeFile:
		return fmt.Errorf("type %q: only %q is supported", s.Type, AuditSinkTypeFile)
	case s.Format != AuditFormatJSON:
		return fmt.Errorf("format %q: only %q is supported", s.Format, AuditFormatJSON)
	case s.DeliveryGuarantee != AuditDeliveryEnforced && s.DeliveryGuarantee != AuditDeliveryBestEffort:
		return fmt.Errorf("delivery guarantee %q: use %q or %q",
			s.DeliveryGuarantee, AuditDeliveryEnforced, AuditDeliveryBestEffort)
	case !filepath.IsAbs(s.Path):
		return fmt.Errorf("path %q is not absolute", s.Path)
	case strings.HasSuffix(s.Path, string(filepath.Separator)):
		return fmt.Errorf("path %q names a directory, not a file", s.Path)
	case s.RotateDuration < time.Minute:
		return fmt.Errorf("rotate duration %s is less than 1m", s.RotateDuration)
	case s.RotateBytes < 0 || s.RotateMaxFiles < 0:
		return errors.New("rotate bytes and rotate max files cannot be negative")
	}
	_, err := s.FileMode()
	return err
}

// FileMode returns the file mode of Mode. The mode must not let other users
// write the file.
func (s *AuditSink) FileMode() (os.FileMode, error) {
	m, err := strconv.ParseUint(s.Mode, 8, 32)
	if err != nil {
		return 0, fmt.Errorf("mode %q is not an octal number", s.Mode)
	}
	if m > 0o777 {
		return 0, fmt.Errorf("mode %q has bits other than the permission bits", s.Mode)
	}
	if m&0o002 != 0 {
		return 0, fmt.Errorf("mode %q lets all users write the audit log", s.Mode)
	}
	if m&0o600 != 0o600 {
		return 0, fmt.Errorf("mode %q does not let the agent read and write the audit log", s.Mode)
	}
	return os.FileMode(m), nil
}

func (f *AuditFilter) validate() error {
	switch {
	case f == nil:
		return errors.New("the filter is empty")
	case f.Name == "":
		return errors.New("the filter has no name")
	case f.Type != AuditFilterTypeHTTP:
		return fmt.Errorf("type %q: only %q is supported", f.Type, AuditFilterTypeHTTP)
	case len(f.Endpoints) > MaxAuditFilterValues || len(f.Stages) > MaxAuditFilterValues ||
		len(f.Operations) > MaxAuditFilterValues:
		return fmt.Errorf("a filter list has more than %d values", MaxAuditFilterValues)
	}
	for _, e := range f.Endpoints {
		if err := validAuditEndpoint(e); err != nil {
			return err
		}
	}
	for _, st := range f.Stages {
		if !slices.Contains([]string{AuditMatchAll, AuditStageReceived, AuditStageComplete}, st) {
			return fmt.Errorf("stage %q: use %q, %q or %q", st, AuditMatchAll, AuditStageReceived, AuditStageComplete)
		}
	}
	for _, op := range f.Operations {
		if !validAuditOperation(op) {
			return fmt.Errorf("operation %q is not an HTTP method or %q", op, AuditMatchAll)
		}
	}
	return nil
}

// validAuditEndpoint accepts "*", a path, or a path with one "*" at the end.
func validAuditEndpoint(e string) error {
	if e == AuditMatchAll {
		return nil
	}
	if !strings.HasPrefix(e, "/") {
		return fmt.Errorf("endpoint %q does not start with /", e)
	}
	if i := strings.Index(e, AuditMatchAll); i >= 0 && i != len(e)-1 {
		return fmt.Errorf("endpoint %q has a * that is not at the end", e)
	}
	return nil
}

func validAuditOperation(op string) bool {
	return slices.Contains([]string{
		AuditMatchAll, http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions,
	}, op)
}

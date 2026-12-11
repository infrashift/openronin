// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package tasklog

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/nomad/ci"
	"github.com/hashicorp/nomad/helper/testlog"
	"github.com/hashicorp/nomad/helper/uuid"
	"github.com/shoenig/test/must"
)

// countWriter counts the calls to it. The test expects no calls.
type countWriter struct {
	calls atomic.Int32
}

// Write counts the call and returns an error.
func (w *countWriter) Write([]byte) (int, error) {
	w.calls.Add(1)
	return 0, errors.New("the test does not expect a write")
}

// Close counts the call.
func (w *countWriter) Close() error {
	w.calls.Add(1)
	return nil
}

// TestTaskLog_NewError makes sure that newLogRotatorWrapper returns an error
// when it cannot make the FIFO.
func TestTaskLog_NewError(t *testing.T) {
	ci.Parallel(t)

	// This path does not exist.
	path := filepath.Join(uuid.Generate(), uuid.Generate(), uuid.Generate())
	rotator := &countWriter{}

	w, err := newLogRotatorWrapper(path, testlog.HCLogger(t), rotator)
	must.Error(t, err)
	must.Nil(t, w)
	must.Eq(t, 0, rotator.calls.Load())
}

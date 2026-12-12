// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"errors"
	"net/http"

	"github.com/infrashift/openronin/helper/assert"
)

// flushWriter writes to an HTTP response and flushes the response after
// each write, so that the client gets streamed data at once.
type flushWriter struct {
	resp http.ResponseWriter
	ctrl *http.ResponseController
}

// newFlushWriter returns a flushWriter for resp.
func newFlushWriter(resp http.ResponseWriter) *flushWriter {
	assert.That(resp != nil, "the response must be set")
	w := &flushWriter{resp: resp, ctrl: http.NewResponseController(resp)}
	assert.That(w.ctrl != nil, "the response controller must be set")
	return w
}

// Write writes p to the response and then flushes it. A response that
// cannot flush gets the data without a flush.
func (w *flushWriter) Write(p []byte) (int, error) {
	assert.That(w.resp != nil, "the response must be set")
	n, err := w.resp.Write(p)
	if err != nil {
		return n, err
	}
	assert.That(n <= len(p), "a write cannot write more than it gets")
	if flushErr := w.ctrl.Flush(); flushErr != nil && !errors.Is(flushErr, http.ErrNotSupported) {
		return n, flushErr
	}
	return n, nil
}

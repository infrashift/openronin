// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http/httptest"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestFlushWriter checks that each write reaches the response and flushes it.
func TestFlushWriter(t *testing.T) {
	ci.Parallel(t)
	rec := httptest.NewRecorder()
	w := newFlushWriter(rec)
	n, err := w.Write([]byte("first"))
	must.NoError(t, err)
	must.Eq(t, 5, n)
	must.True(t, rec.Flushed)
	must.Eq(t, "first", rec.Body.String())
}

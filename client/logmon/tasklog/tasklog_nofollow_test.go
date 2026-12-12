// SPDX-License-Identifier: MPL-2.0

package tasklog

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
)

// bufferCloser is a rotator for a test. It keeps all output in memory.
type bufferCloser struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write adds p to the buffer.
func (b *bufferCloser) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// Close does nothing.
func (*bufferCloser) Close() error { return nil }

// String returns the output.
func (b *bufferCloser) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestLogmon_ReplacesSymlinkFIFO checks that logmon does not read a file
// through a symbolic link in place of its FIFO (CVE-2026-6959). Logmon must
// make a new FIFO and read only from it.
func TestLogmon_ReplacesSymlinkFIFO(t *testing.T) {
	ci.Parallel(t)

	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	must.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
	path := filepath.Join(dir, ".web.stdout.fifo")
	must.NoError(t, os.Symlink(secret, path))

	rotator := &bufferCloser{}
	w, err := newLogRotatorWrapper(path, testlog.HCLogger(t), rotator)
	must.NoError(t, err)

	info, err := os.Lstat(path)
	must.NoError(t, err)
	must.True(t, info.Mode()&os.ModeNamedPipe != 0, must.Sprint("the path is not a FIFO"))

	// Open the write side and close it. Then stop the wrapper, so that the
	// reader gets the end of the stream.
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // G304: the test opens a file in its own temporary directory.
	must.NoError(t, err)
	must.NoError(t, f.Close())
	w.Close()
	select {
	case <-w.hasFinishedCopied:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader did not stop")
	}
	must.Eq(t, "", rotator.String())
}

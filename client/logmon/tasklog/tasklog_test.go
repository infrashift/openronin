// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package tasklog

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/lib/fifo"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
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

// testConfig returns a log configuration in a new directory.
func testConfig(t *testing.T) *Config {
	t.Helper()
	dir := t.TempDir()
	return &Config{
		LogDir:        dir,
		StdoutLogFile: "stdout",
		StderrLogFile: "stderr",
		StdoutFifo:    filepath.Join(dir, "stdout.fifo"),
		StderrFifo:    filepath.Join(dir, "stderr.fifo"),
		MaxFiles:      2,
		MaxFileSizeMB: 1,
	}
}

// TestTaskLogger_Rotate makes sure that the log files rotate at the size
// limit, and that no more than MaxFiles files stay.
func TestTaskLogger_Rotate(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	tl, err := NewTaskLogger(cfg, testlog.HCLogger(t))
	must.NoError(t, err)

	stdout, err := fifo.OpenWriter(cfg.StdoutFifo)
	must.NoError(t, err)

	// Write more than one file of data, so the file rotates.
	data := make([]byte, 1024*1024+1)
	_, err = rand.Read(data)
	must.NoError(t, err)
	_, err = stdout.Write(data)
	must.NoError(t, err)

	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			_, serr := os.Stat(filepath.Join(cfg.LogDir, "stdout.1"))
			return serr
		}),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))
	_, err = os.Stat(filepath.Join(cfg.LogDir, "stdout.2"))
	must.Error(t, err)
	must.NoError(t, stdout.Close())
	tl.Close()
}

// TestStream_CloseWithoutWriter makes sure that Close returns at once when no
// task opened the FIFO, and that Done closes.
func TestStream_CloseWithoutWriter(t *testing.T) {
	ci.Parallel(t)
	s, err := NewStream(testConfig(t).Stdout(), testlog.HCLogger(t))
	must.NoError(t, err)

	start := time.Now()
	s.Close()
	must.Less(t, time.Second, time.Since(start))

	select {
	case <-s.Done():
	default:
		t.Fatal("Done did not close")
	}
}

// TestStream_ContinuesAfterWriterCloses makes sure that the copy continues
// when the task closes its write end and opens a new one, as in a task
// restart. The new writer must not get EPIPE.
func TestStream_ContinuesAfterWriterCloses(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	s, err := NewStream(cfg.Stderr(), testlog.HCLogger(t))
	must.NoError(t, err)
	t.Cleanup(s.Close)

	for _, line := range []string{"one\n", "two\n"} {
		// The reader is open, so an open with O_NONBLOCK works at once.
		w, err := fifo.OpenWriterNonBlocking(cfg.StderrFifo)
		must.NoError(t, err)
		_, err = w.Write([]byte(line))
		must.NoError(t, err)
		must.NoError(t, w.Close())
	}

	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			raw, err := os.ReadFile(filepath.Join(cfg.LogDir, "stderr.0"))
			if err != nil {
				return err
			}
			if string(raw) != "one\ntwo\n" {
				return fmt.Errorf("unexpected log %q", raw)
			}
			return nil
		}),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))
	select {
	case <-s.Done():
		t.Fatal("the copy stopped when the writer closed")
	default:
	}
}

// TestNewStream_RefusesBadConfig makes sure that NewStream refuses a
// configuration without a FIFO or with a zero file count.
func TestNewStream_RefusesBadConfig(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t).Stdout()
	cfg.Fifo = ""
	_, err := NewStream(cfg, testlog.HCLogger(t))
	must.Error(t, err)

	cfg = testConfig(t).Stdout()
	cfg.MaxFiles = 0
	_, err = NewStream(cfg, testlog.HCLogger(t))
	must.Error(t, err)
}

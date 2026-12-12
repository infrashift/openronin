// SPDX-License-Identifier: MPL-2.0

package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/lib/fifo"
	"github.com/infrashift/openronin/client/logmon/tasklog"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
)

// syncBuffer is a bytes.Buffer that is safe for concurrent use.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns the data.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testConfig returns a log configuration in a new directory.
func testConfig(t *testing.T) *tasklog.Config {
	t.Helper()
	dir := t.TempDir()
	return &tasklog.Config{
		LogDir:        dir,
		StdoutLogFile: "stdout",
		StderrLogFile: "stderr",
		StdoutFifo:    filepath.Join(dir, "stdout.fifo"),
		StderrFifo:    filepath.Join(dir, "stderr.fifo"),
		MaxFiles:      2,
		MaxFileSizeMB: 1,
	}
}

// startRun starts Run for cfg and waits for the ready line. The returned
// function stops Run and waits for its end.
func startRun(t *testing.T, cfg *tasklog.Config) func() {
	t.Helper()
	data, err := json.Marshal(cfg)
	must.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	ready := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, bytes.NewReader(data), ready, testlog.HCLogger(t))
	}()
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool { return ready.String() == ReadyLine+"\n" }),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))

	stop := func() {
		cancel()
		select {
		case err := <-done:
			must.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not stop")
		}
	}
	t.Cleanup(cancel)
	return stop
}

// openWriter opens the FIFO at path to write, and closes it at the test end.
func openWriter(t *testing.T, path string) io.WriteCloser {
	t.Helper()
	w, err := fifo.OpenWriter(path)
	must.NoError(t, err)
	t.Cleanup(func() {
		if err := w.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	return w
}

// waitFile waits until the file at path holds want.
func waitFile(t *testing.T, path, want string) {
	t.Helper()
	must.Wait(t, wait.InitialSuccess(
		wait.ErrorFunc(func() error {
			raw, err := os.ReadFile(path) //nolint:gosec // G304: the test reads a log file in its own temporary directory.
			if err != nil {
				return err
			}
			if string(raw) != want {
				return fmt.Errorf("file %s holds %q, not %q", path, raw, want)
			}
			return nil
		}),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))
}

// TestRun_ContinuesEachStream makes sure that a new writer of one FIFO gets
// its output into the log file while the other FIFO stays open. A child
// process of a task can keep stdout open after the task stops.
func TestRun_ContinuesEachStream(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	stop := startRun(t, cfg)

	stdout := openWriter(t, cfg.StdoutFifo)
	stderr := openWriter(t, cfg.StderrFifo)
	_, err := stdout.Write([]byte("a\n"))
	must.NoError(t, err)
	_, err = stderr.Write([]byte("x\n"))
	must.NoError(t, err)
	waitFile(t, filepath.Join(cfg.LogDir, "stderr.0"), "x\n")

	// Close only stderr, then write to a new stderr writer.
	must.NoError(t, stderr.Close())
	stderr = openWriter(t, cfg.StderrFifo)
	_, err = stderr.Write([]byte("y\n"))
	must.NoError(t, err)
	waitFile(t, filepath.Join(cfg.LogDir, "stderr.0"), "x\ny\n")

	// stdout continues.
	_, err = stdout.Write([]byte("b\n"))
	must.NoError(t, err)
	waitFile(t, filepath.Join(cfg.LogDir, "stdout.0"), "a\nb\n")
	stop()
}

// TestRun_AppendsAfterRestart makes sure that the output of a restarted task
// goes to the end of the same log files.
func TestRun_AppendsAfterRestart(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	stop := startRun(t, cfg)

	for _, line := range []string{"test\n", "again\n"} {
		stdout := openWriter(t, cfg.StdoutFifo)
		stderr := openWriter(t, cfg.StderrFifo)
		_, err := stdout.Write([]byte(line))
		must.NoError(t, err)
		must.NoError(t, stdout.Close())
		must.NoError(t, stderr.Close())
	}
	waitFile(t, filepath.Join(cfg.LogDir, "stdout.0"), "test\nagain\n")
	stop()
}

// TestRun_StopsWithoutWriters makes sure that Run stops at once when no task
// opened the FIFOs. The FIFO opens wait for a writer, and Close ends them.
func TestRun_StopsWithoutWriters(t *testing.T) {
	ci.Parallel(t)
	stop := startRun(t, testConfig(t))

	start := time.Now()
	stop()
	must.Less(t, time.Second, time.Since(start))
}

// TestRun_StopsWhenLogDirGone makes sure that the helper stops when its log
// directory is gone or is a different directory. Then the allocation
// directory is gone, and no agent can stop the helper.
func TestRun_StopsWhenLogDirGone(t *testing.T) {
	ci.Parallel(t)

	for name, change := range map[string]func(t *testing.T, dir string){
		"removed": func(t *testing.T, dir string) {
			must.NoError(t, os.RemoveAll(dir))
		},
		"replaced": func(t *testing.T, dir string) {
			must.NoError(t, os.RemoveAll(dir))
			must.NoError(t, os.Mkdir(dir, 0o700))
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.LogDir = filepath.Join(cfg.LogDir, "logs")
			must.NoError(t, os.Mkdir(cfg.LogDir, 0o700))
			cfg.StdoutFifo = filepath.Join(cfg.LogDir, "stdout.fifo")
			cfg.StderrFifo = filepath.Join(cfg.LogDir, "stderr.fifo")
			data, err := json.Marshal(cfg)
			must.NoError(t, err)

			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			ready := &syncBuffer{}
			done := make(chan error, 1)
			go func() {
				done <- run(ctx, bytes.NewReader(data), ready, testlog.HCLogger(t), 20*time.Millisecond)
			}()
			must.Wait(t, wait.InitialSuccess(
				wait.BoolFunc(func() bool { return ready.String() == ReadyLine+"\n" }),
				wait.Timeout(5*time.Second),
				wait.Gap(10*time.Millisecond),
			))

			change(t, cfg.LogDir)
			select {
			case err := <-done:
				must.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not stop after the log directory changed")
			}
		})
	}
}

// TestRun_ContinuesWithLogDir makes sure that the helper continues while its
// log directory stays. An agent restart must find the helper again.
func TestRun_ContinuesWithLogDir(t *testing.T) {
	ci.Parallel(t)
	cfg := testConfig(t)
	data, err := json.Marshal(cfg)
	must.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	ready := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, bytes.NewReader(data), ready, testlog.HCLogger(t), 20*time.Millisecond)
	}()
	select {
	case err := <-done:
		t.Fatalf("Run stopped with the log directory in place: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	cancel()
	must.NoError(t, <-done)
}

// TestReadConfig makes sure that ReadConfig refuses a configuration that is
// not complete, too large or has unknown fields.
func TestReadConfig(t *testing.T) {
	ci.Parallel(t)
	good, err := json.Marshal(testConfig(t))
	must.NoError(t, err)

	cfg, err := ReadConfig(bytes.NewReader(good))
	must.NoError(t, err)
	must.Eq(t, 2, cfg.MaxFiles)

	cases := map[string]string{
		"unknown field": `{"LogDir":"/x","Other":1}`,
		"no fifo":       `{"LogDir":"/x","StdoutLogFile":"o","StderrLogFile":"e","MaxFiles":1,"MaxFileSizeMB":1}`,
		"zero files":    strings.Replace(string(good), `"MaxFiles":2`, `"MaxFiles":0`, 1),
		"too large":     strings.Repeat(" ", maxConfigBytes+1),
		"not json":      "LogDir=/x",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ReadConfig(strings.NewReader(in))
			must.Error(t, err)
		})
	}
}

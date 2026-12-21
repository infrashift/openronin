// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// startTestHelper runs the helper code in this process with a new socket, and
// returns a client for it.
func startTestHelper(t *testing.T) *Client {
	t.Helper()
	cfg := &Config{
		Socket:   testSocketName(t),
		LogFile:  filepath.Join(t.TempDir(), "executor.out"),
		LogLevel: "debug",
		// Run sets PATH for the full process, so also for the other tests.
		Path: os.Getenv("PATH"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, cfg, pw) }()
	line := make([]byte, 6)
	_, err := io.ReadFull(pr, line)
	must.NoError(t, err)
	must.Eq(t, "ready\n", string(line))
	t.Cleanup(func() {
		cancel()
		must.NoError(t, <-done)
	})
	return NewClient(cfg.Socket, os.Getpid())
}

// testSocketName returns a new random socket name.
func testSocketName(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	_, err := rand.Read(b)
	must.NoError(t, err)
	return "ronin-executor-test." + hex.EncodeToString(b)
}

// testCommand returns a command that runs bin with args in a new task
// directory.
func testCommand(t *testing.T, bin string, args ...string) *Command {
	t.Helper()
	return &Command{Cmd: bin, Args: args, TaskDir: t.TempDir(), Env: []string{"PATH=/bin:/usr/bin"}}
}

func TestClient_LaunchWait(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)

	st, err := c.Launch(testCommand(t, "/bin/sh", "-c", "exit 3"))
	must.NoError(t, err)
	must.Positive(t, st.Pid)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err = c.Wait(ctx)
	must.NoError(t, err)
	must.Eq(t, 3, st.ExitCode)
}

func TestClient_WaitStopsWithContext(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	_, err := c.Launch(testCommand(t, "/bin/sleep", "100"))
	must.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err = c.Wait(ctx)
	must.ErrorIs(t, err, context.DeadlineExceeded)

	must.NoError(t, c.Shutdown("SIGKILL", 0))
}

func TestClient_SignalAndShutdown(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	_, err := c.Launch(testCommand(t, "/bin/sleep", "100"))
	must.NoError(t, err)

	must.NoError(t, c.Signal(syscall.SIGTERM))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := c.Wait(ctx)
	must.NoError(t, err)
	must.Eq(t, int(syscall.SIGTERM), st.Signal)
	must.NoError(t, c.Shutdown("", 0))
}

func TestClient_Exec(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	_, err := c.Launch(testCommand(t, "/bin/sleep", "100"))
	must.NoError(t, err)
	defer func() { must.NoError(t, c.Shutdown("SIGKILL", 0)) }()

	out, code, err := c.Exec(time.Now().Add(10*time.Second), "/bin/sh", []string{"-c", "echo hello; exit 2"})
	must.NoError(t, err)
	must.Eq(t, 2, code)
	must.Eq(t, "hello\n", string(out))
}

// testStream is a Stream with fixed input. It keeps the output.
type testStream struct {
	in  []*StreamIn
	out []*StreamOut
}

func (s *testStream) Send(m *StreamOut) error {
	s.out = append(s.out, m)
	return nil
}

func (s *testStream) Recv() (*StreamIn, error) {
	if len(s.in) == 0 {
		return nil, io.EOF
	}
	m := s.in[0]
	s.in = s.in[1:]
	return m, nil
}

func TestClient_ExecStreaming(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	_, err := c.Launch(testCommand(t, "/bin/sleep", "100"))
	must.NoError(t, err)
	defer func() { must.NoError(t, c.Shutdown("SIGKILL", 0)) }()

	stream := &testStream{in: []*StreamIn{{Stdin: []byte("hello\n")}, {StdinClose: true}}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	must.NoError(t, c.ExecStreaming(ctx, []string{"/bin/cat"}, false, stream))

	var stdout bytes.Buffer
	exited := false
	for _, m := range stream.out {
		stdout.Write(m.Stdout)
		if m.Exited {
			exited = true
			must.Eq(t, int32(0), m.ExitCode)
		}
	}
	must.True(t, exited)
	must.Eq(t, "hello\n", stdout.String())
}

func TestClient_Stats(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	_, err := c.Launch(testCommand(t, "/bin/sleep", "100"))
	must.NoError(t, err)
	defer func() { must.NoError(t, c.Shutdown("SIGKILL", 0)) }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	ch, err := c.Stats(ctx, 100*time.Millisecond)
	must.NoError(t, err)
	u, ok := <-ch
	must.True(t, ok)
	must.NotNil(t, u.ResourceUsage)
	cancel()
	for range ch {
	}
}

func TestClient_RefusesOtherProcess(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	other := NewClient(c.socket, os.Getpid()+1)
	_, err := other.Launch(testCommand(t, "/bin/true"))
	must.ErrorContains(t, err, "not to the executor helper")
}

func TestClient_UnknownMethod(t *testing.T) {
	ci.Parallel(t)
	c := startTestHelper(t)
	resp, err := c.roundTrip(context.Background(), &request{Method: "nope"})
	must.NoError(t, err)
	must.ErrorContains(t, errorOf(resp), `unknown method "nope"`)
}

// TestRun_LinkedLogFile checks that the helper does not write its log
// through a symbolic link that the task made (CVE-2026-107347). It replaces
// the link with a regular file.
func TestRun_LinkedLogFile(t *testing.T) {
	ci.Parallel(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	must.NoError(t, os.WriteFile(target, []byte("secret"), 0o600))
	link := filepath.Join(dir, "executor.out")
	must.NoError(t, os.Symlink(target, link))

	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, &Config{Socket: testSocketName(t), LogFile: link, LogLevel: "debug", Path: os.Getenv("PATH")}, pw)
	}()
	line := make([]byte, 6)
	_, err := io.ReadFull(pr, line)
	must.NoError(t, err)
	cancel()
	must.NoError(t, <-done)

	b, err := os.ReadFile(target) //nolint:gosec // G304: the test reads a file in its own temporary directory.
	must.NoError(t, err)
	must.Eq(t, "secret", string(b))
	info, err := os.Lstat(link)
	must.NoError(t, err)
	must.True(t, info.Mode().IsRegular())
}

func TestReadConfig(t *testing.T) {
	ci.Parallel(t)
	_, err := ReadConfig(strings.NewReader(`{"Socket":"s","LogFile":"f","Extra":1}`))
	must.ErrorContains(t, err, "unknown field")
	_, err = ReadConfig(strings.NewReader(`{"Socket":"s"}`))
	must.ErrorContains(t, err, "needs a socket and a log file")
	cfg, err := ReadConfig(strings.NewReader(`{"Socket":"s","LogFile":"f","FSIsolation":true}`))
	must.NoError(t, err)
	must.True(t, cfg.FSIsolation)
}

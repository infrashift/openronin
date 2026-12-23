// SPDX-License-Identifier: MPL-2.0

package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/helper/testlog"
)

// serveExec accepts one connection and acts as an exec session of Podman that
// runs "cat". It reads its input to the end, and then it sends the input back
// in one stdout frame.
func serveExec(listener net.Listener) error {
	conn, err := listener.Accept()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	err = func() error {
		req, reqErr := http.ReadRequest(reader)
		if reqErr != nil {
			return reqErr
		}
		if _, reqErr = io.Copy(io.Discard, req.Body); reqErr != nil {
			return reqErr
		}
		if _, reqErr = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n"); reqErr != nil {
			return reqErr
		}
		input, reqErr := io.ReadAll(reader)
		if reqErr != nil {
			return reqErr
		}
		frame := binary.BigEndian.AppendUint32([]byte{1, 0, 0, 0}, uint32(len(input))) //nolint:gosec // G115: the input of the test is short.
		_, reqErr = conn.Write(append(frame, input...))
		return reqErr
	}()
	if closeErr := conn.Close(); err == nil {
		err = closeErr
	}
	return err
}

// TestExecStart_EndOfStdin checks that a command reads the end of its input,
// and that its output after this still arrives.
func TestExecStart_EndOfStdin(t *testing.T) {
	for _, input := range [...]string{"", "hello\n", strings.Repeat("x", 500)} {
		t.Run(fmt.Sprintf("%d bytes", len(input)), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "podman.sock")
			var config net.ListenConfig
			listener, err := config.Listen(t.Context(), "unix", path)
			must.NoError(t, err)
			served := make(chan error, 1)
			go func() { served <- serveExec(listener) }()

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var stdout, stderr bytes.Buffer
			client := NewClient(testlog.Logger(t), ClientConfig{SocketPath: "unix:" + path, HttpTimeout: time.Minute})
			must.NoError(t, client.ExecStart(ctx, "session", ExecStartRequest{
				Stdin: strings.NewReader(input), Stdout: &stdout, Stderr: &stderr,
				AttachInput: true, AttachOutput: true, AttachError: true,
			}))
			must.NoError(t, <-served)
			must.Eq(t, input, stdout.String())
			must.Eq(t, "", stderr.String())
		})
	}
}

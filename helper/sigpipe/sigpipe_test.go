// SPDX-License-Identifier: MPL-2.0

package sigpipe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

const helperEnv = "NOMAD_TEST_SIGPIPE_HELPER"

// TestHelperProcess is not a test. The other tests run the test binary with
// this function as a helper process.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("only for a helper process")
	}
	Handle()
	switch mode {
	case "write":
		_, err := os.Stdout.WriteString("output\n")
		if errors.Is(err, syscall.EPIPE) {
			os.Exit(0)
		}
		os.Exit(3)
	case "child":
		out, err := exec.CommandContext(context.Background(), "grep", "SigIgn", "/proc/self/status").Output()
		if err != nil {
			os.Exit(4)
		}
		fmt.Print(string(out))
		os.Exit(0)
	}
	os.Exit(5)
}

func helperCommand(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	//nolint:gosec // G204: the test starts its own test binary.
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnv+"="+mode)
	return cmd
}

// TestHandle_WriteToBrokenPipe makes sure that a write to a broken pipe on
// standard output does not end the process. An old bug ended the executor
// with SIGPIPE when it wrote to its log pipe after a client restart.
func TestHandle_WriteToBrokenPipe(t *testing.T) {
	ci.Parallel(t)

	r, w, err := os.Pipe()
	must.NoError(t, err)
	must.NoError(t, r.Close())

	cmd := helperCommand(t, "write")
	cmd.Stdout = w
	runErr := cmd.Run()
	must.NoError(t, w.Close())
	must.NoError(t, runErr, must.Sprint("the helper process did not survive the write to a broken pipe"))
}

// TestHandle_ChildHasDefaultAction makes sure that a child process of the
// helper does not ignore SIGPIPE. Tasks must start with the default action.
func TestHandle_ChildHasDefaultAction(t *testing.T) {
	ci.Parallel(t)

	cmd := helperCommand(t, "child")
	var out bytes.Buffer
	cmd.Stdout = &out
	must.NoError(t, cmd.Run())

	// The output is "SigIgn:<tab><mask in hex>".
	fields := strings.Fields(out.String())
	must.Len(t, 2, fields, must.Sprintf("unexpected output %q", out.String()))
	mask, err := strconv.ParseUint(fields[1], 16, 64)
	must.NoError(t, err)
	must.Zero(t, mask&(1<<(uint(syscall.SIGPIPE)-1)), must.Sprint("the child process ignores SIGPIPE"))
}

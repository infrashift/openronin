// SPDX-License-Identifier: MPL-2.0

package blockfs

import (
	"context"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
)

// TestRunCommand checks the exit code, the output and the program search.
func TestRunCommand(t *testing.T) {
	ci.Parallel(t)
	res, err := runCommand(context.Background(), "/bin/sh", "-c", "echo out; echo err >&2; exit 3")
	must.NoError(t, err)
	must.Eq(t, 3, res.Code)
	must.StrContains(t, res.Out, "out")
	must.StrContains(t, res.Out, "err")
	must.Eq(t, "out\n", res.Stdout)

	_, err = runCommand(context.Background(), "/does/not/exist")
	must.Error(t, err)

	_, err = findTool("does-not-exist-tool")
	must.Error(t, err)
	path, err := findTool("sh")
	must.NoError(t, err)
	must.StrHasSuffix(t, "/sh", path)
}

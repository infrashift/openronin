// SPDX-License-Identifier: MPL-2.0

package subproc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shoenig/test/must"
)

// TestSelf_TestBinaryFindsRonin checks that Self, in a test binary, returns
// the ronin binary on PATH and never a nomad binary.
func TestSelf_TestBinaryFindsRonin(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"nomad", "ronin"} {
		writeExecutable(t, filepath.Join(dir, name))
	}
	t.Setenv("PATH", dir)

	self, err := Self()
	must.NoError(t, err)
	must.Eq(t, filepath.Join(dir, "ronin"), self)
}

// TestSelf_TestBinaryNoRonin checks that Self returns an error when PATH has
// no ronin binary, also when it has a nomad binary.
func TestSelf_TestBinaryNoRonin(t *testing.T) {
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, "nomad"))
	t.Setenv("PATH", dir)

	_, err := Self()
	must.ErrorContains(t, err, "ronin")
}

// writeExecutable writes an empty shell script at path. exec.LookPath finds
// only files that have the execute bit.
func writeExecutable(t *testing.T, path string) {
	t.Helper()
	err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700) //nolint:gosec // LookPath needs the execute bit.
	must.NoError(t, err)
}

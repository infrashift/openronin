// SPDX-License-Identifier: MPL-2.0

package blockfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	// commandTimeout is the longest time that one command can run.
	commandTimeout = 2 * time.Minute

	// outputMaxBytes is the most output that Run keeps from one command.
	outputMaxBytes = 64 * 1024
)

// toolDirs returns the directories where Find looks for a system program.
// The agent does not use PATH, because an operator cannot always control it.
func toolDirs() []string {
	return []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"}
}

// HostCommands runs the programs of this host.
type HostCommands struct{}

// Run runs the program at path with args and an empty environment.
func (HostCommands) Run(ctx context.Context, path string, args ...string) (Result, error) {
	return runCommand(ctx, path, args...)
}

// Find returns the path of the system program name.
func (HostCommands) Find(name string) (string, error) {
	return findTool(name)
}

// findTool returns the path of the program name in toolDirs.
func findTool(name string) (string, error) {
	for _, dir := range toolDirs() {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path, nil
		}
	}
	return "", fmt.Errorf("program %s is not in %v", name, toolDirs())
}

// runCommand runs path with args, an empty environment and a timeout. It
// keeps at most outputMaxBytes of each output stream.
func runCommand(ctx context.Context, path string, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	// The path is the rbd path of the agent files or a path in toolDirs.
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // G204: path comes from the agent files or toolDirs.
	cmd.Env = []string{}
	cmd.Stdout = &limitedWriter{w: &stdout, n: outputMaxBytes}
	cmd.Stderr = &limitedWriter{w: &stderr, n: outputMaxBytes}
	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Out: stdout.String() + stderr.String()}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return res, nil
	case ctx.Err() != nil:
		return Result{}, fmt.Errorf("%s: %w", path, ctx.Err())
	case errors.As(err, &exitErr):
		res.Code = exitErr.ExitCode()
		return res, nil
	}
	return Result{}, fmt.Errorf("%s: %w", path, err)
}

// limitedWriter writes at most n bytes to w and drops the rest.
type limitedWriter struct {
	w *bytes.Buffer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if room := l.n - l.w.Len(); room > 0 {
		if len(p) > room {
			l.w.Write(p[:room])
		} else {
			l.w.Write(p)
		}
	}
	return len(p), nil
}

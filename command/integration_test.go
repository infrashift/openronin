// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/nomad/api"
	"github.com/hashicorp/nomad/ci"
	"github.com/hashicorp/nomad/client/testutil"
	"github.com/shoenig/test/must"
)

func TestIntegration_Command_NomadInit(t *testing.T) {
	ci.Parallel(t)
	tmpDir := t.TempDir()

	{
		cmd := exec.Command("nomad", "job", "init")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Fatalf("error running init: %v", err)
		}
	}

	{
		cmd := exec.Command("nomad", "job", "validate", "example.nomad.hcl")
		cmd.Dir = tmpDir
		cmd.Env = []string{`NOMAD_ADDR=http://127.0.0.1:0`}
		if err := cmd.Run(); err != nil {
			t.Fatalf("error validating example.nomad.hcl: %v", err)
		}
	}
}

// roundTripCommandTimeout limits each CLI command of the round-trip test. A
// command that waits longer than this fails the test. It does not hang it.
const roundTripCommandTimeout = 2 * time.Minute

// nomadCommand returns a command that runs the nomad binary in dir against
// the agent at addr. The command stops after roundTripCommandTimeout.
func nomadCommand(t *testing.T, dir, addr string, args ...string) *exec.Cmd {
	t.Helper()
	must.NotEq(t, "", dir)
	must.NotEq(t, "", addr)

	ctx, cancel := context.WithTimeout(t.Context(), roundTripCommandTimeout)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "nomad", args...) //nolint:gosec // G204: the tests give fixed arguments.
	cmd.Dir = dir
	cmd.Env = []string{"NOMAD_ADDR=" + addr}
	return cmd
}

func TestIntegration_Command_RoundTripJob(t *testing.T) {
	ci.Parallel(t)
	testutil.DockerCompatible(t)

	tmpDir := t.TempDir()

	// Start in dev mode so we get a node registration
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	must.NoError(t, nomadCommand(t, tmpDir, url, "job", "init", "-short").Run())

	// The test does not need a healthy job. With -detach, "job run" does not
	// wait for the deployment, so a job that cannot start does not stop the
	// test. Exit status 2 tells that the scheduler did not place the job.
	err := nomadCommand(t, tmpDir, url, "job", "run", "-detach", "example.nomad.hcl").Run()
	if err != nil && !strings.Contains(err.Error(), "exit status 2") {
		t.Fatalf("error running example.nomad.hcl: %v", err)
	}

	out, err := nomadCommand(t, tmpDir, url, "job", "inspect", "example").Output()
	must.NoError(t, err)

	var req api.JobRegisterRequest
	must.NoError(t, json.NewDecoder(bytes.NewReader(out)).Decode(&req))

	var resp api.JobRegisterResponse
	_, err = client.Raw().Write("/v1/jobs", req, &resp, nil)
	must.NoError(t, err)
	must.NotEq(t, "", resp.EvalID)

	_, err = nomadCommand(t, tmpDir, url, "job", "stop", "-detach", "example").Output()
	must.NoError(t, err)
}

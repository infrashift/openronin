// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package mock

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocdir"
	"github.com/infrashift/openronin/client/lib/fifo"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/helper/testtask"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	basePlug "github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/drivers"
	dtestutil "github.com/infrashift/openronin/plugins/drivers/testutils"
)

func TestMockDriver_StartWaitRecoverWaitStop(t *testing.T) {
	ci.Parallel(t)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	logger := testlog.HCLogger(t)
	d := NewMockDriver(ctx, logger).(*Driver)
	harness := dtestutil.NewDriverHarness(t, d)
	defer harness.Kill()

	var data []byte
	must.NoError(t, basePlug.MsgPackEncode(&data, &Config{}))
	bconfig := &basePlug.Config{PluginConfig: data}
	must.NoError(t, harness.SetConfig(bconfig))

	task := &drivers.TaskConfig{
		AllocID: uuid.Generate(),
		ID:      uuid.Generate(),
		Name:    "sleep",
		Env:     map[string]string{},
	}
	tc := &TaskConfig{
		Command: Command{
			RunFor:         "10s",
			runForDuration: time.Second * 10,
		},
		PluginExitAfter:         "30s",
		pluginExitAfterDuration: time.Second * 30,
	}
	must.NoError(t, task.EncodeConcreteDriverConfig(&tc))

	testtask.SetTaskConfigEnv(task)
	cleanup := mkTestAllocDir(t, harness, logger, task)
	t.Cleanup(cleanup)

	handle, _, err := harness.StartTask(task)
	must.NoError(t, err)

	// The task goroutine sets the state. Record the status after it runs.
	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			status, ierr := d.InspectTask(task.ID)
			return ierr == nil && status.State == drivers.TaskStateRunning
		}),
		wait.Timeout(5*time.Second),
		wait.Gap(10*time.Millisecond),
	))
	originalStatus, err := d.InspectTask(task.ID)
	must.NoError(t, err)

	// The driver forgets the task, as after an agent restart. The agent calls
	// an in-tree driver directly, so a wait for the task fails at once.
	d.tasks.Delete(task.ID)

	_, err = harness.WaitTask(context.Background(), task.ID)
	must.ErrorIs(t, err, drivers.ErrTaskNotFound)
	_, err = d.InspectTask(task.ID)
	must.Eq(t, drivers.ErrTaskNotFound, err)

	err = d.RecoverTask(handle)
	must.NoError(t, err)

	// need to make sure the task is left running and doesn't just immediately
	// exit after we recover it
	must.Wait(t, wait.ContinualSuccess(
		wait.BoolFunc(func() bool {
			status, err := d.InspectTask(task.ID)
			must.NoError(t, err)
			return status.State == "running"
		}),
		wait.Timeout(1*time.Second),
		wait.Gap(100*time.Millisecond),
	))

	status, err := d.InspectTask(task.ID)
	must.NoError(t, err)
	must.Eq(t, originalStatus, status)

	ch, err := harness.WaitTask(context.Background(), task.ID)
	must.NoError(t, err)

	var waitDone bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		result := <-ch
		must.NoError(t, result.Err)
		must.Zero(t, result.ExitCode)
		waitDone = true
	}()

	time.Sleep(300 * time.Millisecond)
	must.NoError(t, d.StopTask(task.ID, 0, "SIGKILL"))
	wg.Wait()
	must.NoError(t, d.DestroyTask(task.ID, false))
	must.True(t, waitDone)
}

func mkTestAllocDir(t *testing.T, h *dtestutil.DriverHarness, logger hclog.Logger, tc *drivers.TaskConfig) func() {
	dir, err := os.MkdirTemp("", "nomad_driver_harness-")
	must.NoError(t, err)

	allocDir := allocdir.NewAllocDir(logger, dir, tc.AllocID)
	must.NoError(t, allocDir.Build())

	tc.AllocDir = allocDir.AllocDir

	taskDir := allocDir.NewTaskDir(tc.Name)
	must.NoError(t, taskDir.Build(false, ci.TinyChroot))

	task := &structs.Task{
		Name: tc.Name,
		Env:  tc.Env,
	}

	// The driver writes only to a FIFO (CVE-2026-6959), so the test makes two
	// FIFOs and reads them, as logmon does.
	tc.StdoutPath = testFIFO(t, filepath.Join(dir, "stdout.fifo"))
	tc.StderrPath = testFIFO(t, filepath.Join(dir, "stderr.fifo"))

	// Create the mock allocation
	alloc := mock.Alloc()
	alloc.ID = tc.AllocID
	if tc.Resources != nil {
		alloc.AllocatedResources.Tasks[task.Name] = tc.Resources.NomadResources
	}

	taskBuilder := taskenv.NewBuilder(mock.Node(), alloc, task, "global")
	dtestutil.SetEnvvars(taskBuilder, drivers.FSIsolationNone, taskDir)

	taskEnv := taskBuilder.Build()
	if tc.Env == nil {
		tc.Env = taskEnv.Map()
	} else {
		for k, v := range taskEnv.Map() {
			if _, ok := tc.Env[k]; !ok {
				tc.Env[k] = v
			}
		}
	}

	return func() {
		allocDir.Destroy()
	}
}

// testFIFO makes a FIFO at path and returns path. A goroutine reads the FIFO
// and discards the data. The test keeps its own write end open until the
// cleanup, as ronin-logmon does. Then the reader stays when a task closes
// its write end, and a recovered task finds the reader.
func testFIFO(t *testing.T, path string) string {
	t.Helper()
	open, err := fifo.CreateAndRead(path)
	must.NoError(t, err)
	go drainFIFO(open)
	w, err := fifo.OpenWriter(path)
	must.NoError(t, err)
	t.Cleanup(func() { must.NoError(t, w.Close()) })
	return path
}

// drainFIFO opens a FIFO with open, reads it to the end and closes it.
func drainFIFO(open func() (io.ReadCloser, error)) {
	r, err := open()
	if err != nil {
		return
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return
	}
	if err := r.Close(); err != nil {
		return
	}
}

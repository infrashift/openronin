// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package executor is the agent side of the task executor (ADR-0015). The
// exec, raw_exec and qemu drivers use it. It starts the ronin-executor helper
// for each task and calls it through a Unix socket. The helper runs the code
// of package taskexec.
package executor

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	cstructs "github.com/infrashift/openronin/client/structs"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/drivers/shared/executor/taskexec"
	"github.com/infrashift/openronin/plugins/drivers"
)

const (
	// IsolationModePrivate is the private isolation mode for a namespace.
	IsolationModePrivate = taskexec.IsolationModePrivate

	// IsolationModeHost is the host isolation mode for a namespace.
	IsolationModeHost = taskexec.IsolationModeHost
)

// Executor starts and watches the process of one task for a driver.
type Executor interface {
	// Launch starts the task process of launchCmd.
	Launch(launchCmd *ExecCommand) (*ProcessState, error)

	// Wait returns the state of the task process when it stops, or an
	// error.
	Wait(ctx context.Context) (*ProcessState, error)

	// Shutdown stops the task process. First it sends signal to the process.
	// The default signal is SIGINT. Then it waits for the process to stop.
	// After gracePeriod, it kills the process. A gracePeriod of 0 kills the
	// process at once. Then Shutdown removes the resources of the task.
	Shutdown(signal string, gracePeriod time.Duration) error

	// Stats returns a channel that gets one sample of the resource usage
	// each interval.
	Stats(context.Context, time.Duration) (<-chan *cstructs.TaskResourceUsage, error)

	// Signal sends the signal to the task process.
	Signal(os.Signal) error

	// Exec runs cmd with args next to the task, and returns its output and
	// exit code.
	Exec(deadline time.Time, cmd string, args []string) ([]byte, int, error)

	// ExecStreaming runs cmd next to the task, and connects its input and
	// output to stream.
	ExecStreaming(ctx context.Context, cmd []string, tty bool,
		stream drivers.ExecTaskStream) error
}

// ExecCommand is the task process and its isolation settings.
type ExecCommand struct {
	// Cmd is the command of the task.
	Cmd string

	// Args are the arguments of the command.
	Args []string

	// HostCommand means that Cmd is an absolute path of the host, selected by
	// the driver and not by the task. The executor does not look for it in
	// the task directory.
	HostCommand bool

	// Resources are the resources of the task.
	Resources *drivers.Resources

	// StdoutPath is the FIFO for the standard output of the task.
	StdoutPath string

	// StderrPath is the FIFO for the standard error of the task.
	StderrPath string

	// Env is the environment of the task, as KEY=value items.
	Env []string

	// User is the user of the task process.
	User string

	// TaskDir is the task directory on the host.
	TaskDir string

	// ResourceLimits tells the executor to apply the resource limits.
	ResourceLimits bool

	// BasicProcessCgroup puts the process in a cgroup without limits. Then
	// the executor can find and stop all the processes of the task. To
	// apply limits, set ResourceLimits.
	BasicProcessCgroup bool

	// NoPivotRoot tells the executor not to use pivot_root. Use it when
	// the root file system is a RAM disk, which pivot_root does not support.
	NoPivotRoot bool

	// Mounts are the host paths that the task can use.
	Mounts []*drivers.MountConfig

	// Devices are the device nodes of the task.
	Devices []*drivers.DeviceConfig

	// NetworkIsolation is the network namespace of the task.
	NetworkIsolation *drivers.NetworkIsolationSpec

	// ModePID is the PID isolation mode (private or host).
	ModePID string

	// ModeIPC is the IPC isolation mode (private or host).
	ModeIPC string

	// Capabilities are the Linux capabilities of the task.
	Capabilities []string
}

// ProcessState is the state of a task process.
type ProcessState = taskexec.ProcessState

// Config is the configuration of the executor helper of a task.
type Config struct {
	// LogFile is the log file of the helper.
	LogFile string

	// LogLevel is the log level of the helper.
	LogLevel string

	// FSIsolation selects the executor with file system isolation.
	FSIsolation bool

	// CPUTotalTicks is the CPU capacity of the node, in MHz times the number
	// of cores. CreateExecutor sets it.
	CPUTotalTicks uint64
}

// helperExecutor is an Executor that calls the ronin-executor helper of a
// task.
type helperExecutor struct {
	client *taskexec.Client
	logger *slog.Logger
}

// Launch starts the task process of cmd in the helper.
func (e *helperExecutor) Launch(cmd *ExecCommand) (*ProcessState, error) {
	return e.client.Launch(taskCommand(cmd))
}

// Wait returns the state of the task process when it stops.
func (e *helperExecutor) Wait(ctx context.Context) (*ProcessState, error) {
	return e.client.Wait(ctx)
}

// Shutdown stops the task process. See Executor.
func (e *helperExecutor) Shutdown(signal string, gracePeriod time.Duration) error {
	return e.client.Shutdown(signal, gracePeriod)
}

// Stats returns a channel that gets the resource usage of the task each
// interval, until ctx ends.
func (e *helperExecutor) Stats(ctx context.Context, interval time.Duration) (<-chan *cstructs.TaskResourceUsage, error) {
	in, err := e.client.Stats(ctx, interval)
	if err != nil {
		return nil, err
	}
	out := make(chan *cstructs.TaskResourceUsage)
	go func() {
		defer close(out)
		for u := range in {
			select {
			case out <- taskUsage(u):
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

// Signal sends s to the task process.
func (e *helperExecutor) Signal(s os.Signal) error {
	return e.client.Signal(s)
}

// Exec runs cmd next to the task and returns its output and exit code.
func (e *helperExecutor) Exec(deadline time.Time, cmd string, args []string) (output []byte, exitCode int, err error) {
	return e.client.Exec(deadline, cmd, args)
}

// ExecStreaming runs cmd next to the task and connects it to stream.
func (e *helperExecutor) ExecStreaming(ctx context.Context, cmd []string, tty bool, stream drivers.ExecTaskStream) error {
	return e.client.ExecStreaming(ctx, cmd, tty, &execStream{stream: stream})
}

// taskCommand converts cmd into the command of the helper.
func taskCommand(cmd *ExecCommand) *taskexec.Command {
	tc := &taskexec.Command{
		Cmd:                cmd.Cmd,
		Args:               cmd.Args,
		HostCommand:        cmd.HostCommand,
		Resources:          taskResources(cmd.Resources),
		StdoutPath:         cmd.StdoutPath,
		StderrPath:         cmd.StderrPath,
		Env:                cmd.Env,
		User:               cmd.User,
		TaskDir:            cmd.TaskDir,
		AllocID:            envValue(cmd.Env, taskenv.AllocID),
		TaskName:           envValue(cmd.Env, taskenv.TaskName),
		CgroupParent:       envValue(cmd.Env, taskenv.CgroupParent),
		ResourceLimits:     cmd.ResourceLimits,
		BasicProcessCgroup: cmd.BasicProcessCgroup,
		NoPivotRoot:        cmd.NoPivotRoot,
		ModePID:            cmd.ModePID,
		ModeIPC:            cmd.ModeIPC,
		Capabilities:       cmd.Capabilities,
	}
	for _, m := range cmd.Mounts {
		tc.Mounts = append(tc.Mounts, &taskexec.Mount{
			TaskPath:        m.TaskPath,
			HostPath:        m.HostPath,
			Readonly:        m.Readonly,
			PropagationMode: m.PropagationMode,
		})
	}
	for _, d := range cmd.Devices {
		tc.Devices = append(tc.Devices, &taskexec.Device{
			TaskPath:    d.TaskPath,
			HostPath:    d.HostPath,
			Permissions: d.Permissions,
		})
	}
	if cmd.NetworkIsolation != nil {
		tc.NetworkIsolation = &taskexec.NetworkIsolation{Path: cmd.NetworkIsolation.Path}
	}
	return tc
}

// taskResources converts the resources of a driver into the resources of the
// helper.
func taskResources(r *drivers.Resources) *taskexec.Resources {
	if r == nil {
		return nil
	}
	out := &taskexec.Resources{}
	if r.LinuxResources != nil {
		out.CpusetCgroupPath = r.LinuxResources.CpusetCgroupPath
	}
	if n := r.NomadResources; n != nil {
		out.Limits = &taskexec.Limits{
			MemoryMB:    n.Memory.MemoryMB,
			MemoryMaxMB: n.Memory.MemoryMaxMB,
			CPUShares:   n.Cpu.CpuShares,
		}
	}
	return out
}

// envValue returns the value of the variable name in env, or an empty string.
// Nomad 1.6.1 used strings.TrimLeft here. TrimLeft removes a set of
// characters, so a task name such as "Nginx" became "ginx".
func envValue(env []string, name string) string {
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, name+"="); ok {
			return value
		}
	}
	return ""
}

// taskUsage converts a resource usage sample of the helper into the client
// type.
func taskUsage(u *taskexec.TaskResourceUsage) *cstructs.TaskResourceUsage {
	if u == nil {
		return nil
	}
	out := &cstructs.TaskResourceUsage{
		ResourceUsage: resourceUsage(u.ResourceUsage),
		Timestamp:     u.Timestamp,
	}
	if u.Pids != nil {
		out.Pids = make(map[string]*cstructs.ResourceUsage, len(u.Pids))
		for pid, r := range u.Pids {
			out.Pids[pid] = resourceUsage(r)
		}
	}
	return out
}

// resourceUsage converts the usage of the helper into the client type. The
// memory and CPU types have the same fields, so a type conversion copies
// them. The compiler refuses the conversion when the fields differ.
func resourceUsage(r *taskexec.ResourceUsage) *cstructs.ResourceUsage {
	if r == nil {
		return nil
	}
	out := &cstructs.ResourceUsage{}
	if r.MemoryStats != nil {
		ms := cstructs.MemoryStats(*r.MemoryStats)
		out.MemoryStats = &ms
	}
	if r.CPUStats != nil {
		cs := cstructs.CpuStats(*r.CPUStats)
		out.CpuStats = &cs
	}
	return out
}

// execStream connects the exec stream of a driver to the stream of the
// helper.
type execStream struct {
	stream drivers.ExecTaskStream
}

// Send sends one message of the helper to the user.
func (s *execStream) Send(out *taskexec.StreamOut) error {
	msg := &drivers.ExecTaskStreamingResponseMsg{}
	switch {
	case out.Exited:
		msg.Exited = true
		msg.Result = &drivers.ExecTaskStreamingExitResult{ExitCode: out.ExitCode}
	case len(out.Stdout) != 0 || out.StdoutClose:
		msg.Stdout = &drivers.ExecTaskStreamingIOOperation{Data: out.Stdout, Close: out.StdoutClose}
	case len(out.Stderr) != 0 || out.StderrClose:
		msg.Stderr = &drivers.ExecTaskStreamingIOOperation{Data: out.Stderr, Close: out.StderrClose}
	default:
		return nil
	}
	return s.stream.Send(msg)
}

// Recv returns the next message of the user for the helper. It skips messages
// without input or terminal size, such as heartbeats.
func (s *execStream) Recv() (*taskexec.StreamIn, error) {
	// semscope: allow(NASA-P10-02) The loop ends at the next message with content or at the end of the stream.
	for {
		m, err := s.stream.Recv()
		if err != nil {
			return nil, err
		}
		switch {
		case m.Stdin != nil:
			return &taskexec.StreamIn{Stdin: m.Stdin.Data, StdinClose: m.Stdin.Close}, nil
		case m.TtySize != nil:
			return &taskexec.StreamIn{Resize: &taskexec.TTYSize{Height: m.TtySize.Height, Width: m.TtySize.Width}}, nil
		}
	}
}

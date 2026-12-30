// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"io"
	"time"
)

// The types in this file are the parts of the driver and client types that
// the executor uses. They have no imports outside the standard library, so
// the ronin-executor helper stays small (ADR-0015). The agent converts the
// driver types into these types, in package executor.

const (
	// checkBufSize is the maximum size of the output of Exec. It is the same
	// as drivers.CheckBufSize.
	checkBufSize = 4 * 1024

	// taskLocal is the name of the local directory of a task. It is the same
	// as allocdir.TaskLocal.
	taskLocal = "local"

	// The mount propagation modes of a volume, the same as the
	// structs.VolumeMountPropagation constants.
	propagationPrivate       = "private"
	propagationHostToTask    = "host-to-task"
	propagationBidirectional = "bidirectional"
)

// Command is the task process that the executor starts, with its isolation
// settings.
type Command struct {
	// Cmd is the command that the task runs.
	Cmd string

	// Args are the arguments of the command.
	Args []string

	// Resources are the resource limits of the task. It can be nil.
	Resources *Resources

	// StdoutPath is the FIFO for the standard output of the task.
	StdoutPath string

	// StderrPath is the FIFO for the standard error of the task.
	StderrPath string

	// stdout and stderr are the open output files of the task.
	stdout io.WriteCloser
	stderr io.WriteCloser

	// Env is the list of KEY=value environment variables of the task.
	Env []string

	// User is the user that runs the command.
	User string

	// TaskDir is the directory of the task on the host.
	TaskDir string

	// HostCommand means that Cmd is an absolute path of the host. The executor
	// does not look for it in the task directory, where a task can put a
	// program with the same path.
	HostCommand bool

	// AllocID, TaskName and CgroupParent identify the cgroup of the task.
	AllocID      string
	TaskName     string
	CgroupParent string

	// ResourceLimits makes the executor apply the resource limits.
	ResourceLimits bool

	// BasicProcessCgroup puts the process in a cgroup, without limits. The
	// executor can then stop all processes of the task.
	BasicProcessCgroup bool

	// NoPivotRoot disables pivot_root for the isolation. Use it when the
	// root file system is a RAM disk, see pivot_root(2).
	NoPivotRoot bool

	// Mounts are the host paths that the executor makes available in the
	// root file system of the task.
	Mounts []*Mount

	// Devices are the device nodes that the executor makes in the root file
	// system of the task. The executor with no file system isolation makes no
	// node. It only lets the cgroup of the task use the device of the host.
	Devices []*Device

	// NetworkIsolation is the network namespace of the task. It can be nil.
	NetworkIsolation *NetworkIsolation

	// ModePID is the PID isolation mode: private or host.
	ModePID string

	// ModeIPC is the IPC isolation mode: private or host.
	ModeIPC string

	// Capabilities are the Linux capabilities of the task.
	Capabilities []string
}

// Resources are the resource settings of a task.
type Resources struct {
	// Limits are the memory and CPU limits. When Limits is nil, the
	// executor applies no limits.
	Limits *Limits

	// CpusetCgroupPath is the cpuset cgroup of the task. It can be empty.
	CpusetCgroupPath string
}

// Limits are the memory and CPU limits of a task.
type Limits struct {
	// MemoryMB is the reserved memory.
	MemoryMB int64

	// MemoryMaxMB is the maximum memory. Zero means MemoryMB.
	MemoryMaxMB int64

	// CPUShares is the relative CPU weight.
	CPUShares int64
}

// Mount is a host path that the executor makes available to the task.
type Mount struct {
	TaskPath        string
	HostPath        string
	Readonly        bool
	PropagationMode string
}

// Device is a device node that the executor makes for the task.
type Device struct {
	TaskPath    string
	HostPath    string
	Permissions string
}

// NetworkIsolation is the network namespace of a task.
type NetworkIsolation struct {
	// Path is the path of the network namespace.
	Path string
}

// ProcessState holds information about the state of a user process.
type ProcessState struct {
	Pid      int
	ExitCode int
	Signal   int
	Time     time.Time
}

// MemoryStats holds memory usage related stats. The fields are the same as
// those of the client type, so the agent decodes them directly.
type MemoryStats struct {
	RSS            uint64
	Cache          uint64
	Swap           uint64
	MappedFile     uint64
	Usage          uint64
	MaxUsage       uint64
	KernelUsage    uint64
	KernelMaxUsage uint64

	// Measured is the list of fields that the executor measured.
	Measured []string
}

// CPUStats holds cpu usage related stats.
type CPUStats struct {
	SystemMode       float64
	UserMode         float64
	TotalTicks       float64
	ThrottledPeriods uint64
	ThrottledTime    uint64
	Percent          float64

	// Measured is the list of fields that the executor measured.
	Measured []string
}

// ResourceUsage holds information related to cpu and memory stats.
type ResourceUsage struct {
	MemoryStats *MemoryStats
	CPUStats    *CPUStats
}

// TaskResourceUsage holds the aggregated resource usage of all processes of
// a task, and the resource usage of each process.
type TaskResourceUsage struct {
	ResourceUsage *ResourceUsage

	// Timestamp is the time of the measure, in Unix nanoseconds.
	Timestamp int64

	// Pids holds the usage of each process, by process ID.
	Pids map[string]*ResourceUsage
}

// StreamIn is one message from the user to a command that ExecStreaming
// runs.
type StreamIn struct {
	// Stdin is data for the standard input of the command.
	Stdin []byte `json:",omitempty"`

	// StdinClose closes the standard input of the command.
	StdinClose bool `json:",omitempty"`

	// Resize is the new size of the terminal of the command.
	Resize *TTYSize `json:",omitempty"`
}

// TTYSize is the size of a terminal.
type TTYSize struct {
	Height int32
	Width  int32
}

// StreamOut is one message from a command that ExecStreaming runs to the
// user.
type StreamOut struct {
	// Stdout is output of the command on its standard output.
	Stdout []byte `json:",omitempty"`

	// StdoutClose tells that the standard output of the command closed.
	StdoutClose bool `json:",omitempty"`

	// Stderr is output of the command on its standard error.
	Stderr []byte `json:",omitempty"`

	// StderrClose tells that the standard error of the command closed.
	StderrClose bool `json:",omitempty"`

	// Exited tells that the command stopped with ExitCode.
	Exited bool `json:",omitempty"`

	// ExitCode is the exit code of the command when Exited is true.
	ExitCode int32 `json:",omitempty"`
}

// Stream is the connection between ExecStreaming and the user.
type Stream interface {
	// Send sends a message to the user.
	Send(*StreamOut) error

	// Recv returns the next message from the user. It returns io.EOF when
	// the user closes the stream.
	Recv() (*StreamIn, error)
}

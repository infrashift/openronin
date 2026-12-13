// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/infrashift/openronin/client/lib/helperproc"
	"github.com/infrashift/openronin/helper/escapingfs"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/sigpipe"
)

const (
	// Name is the name of the executor helper program, and its argument 0.
	Name = "ronin-executor"

	// maxConfigBytes is the largest configuration that the helper reads.
	maxConfigBytes = 64 * 1024

	// gcPercent is the garbage collection target of the helper. The Go
	// default of 100 lets the heap grow to about 4 MB before the first
	// collection. The helper runs for each task, and its live heap is small,
	// so a lower target keeps its memory low (ADR-0015).
	gcPercent = 20

	// maxProcs is the number of threads that run Go code at the same time.
	// The helper does little work, and each extra thread costs memory.
	maxProcs = 2
)

// Config is the configuration of the executor helper. The agent writes it as
// JSON to the standard input of the helper.
type Config struct {
	// Socket is the name of the abstract Unix socket of the helper.
	Socket string

	// LogFile is the log file of the helper, in the task directory.
	LogFile string

	// LogLevel is the log level of the helper.
	LogLevel string

	// Path is the PATH of the agent. The helper starts with an empty
	// environment. It uses this value to find a task command that has no
	// directory, as the executor of Nomad 1.6.1 did.
	Path string

	// FSIsolation selects the libcontainer executor. Without it, the helper
	// uses the universal executor.
	FSIsolation bool

	// CPUTotalTicks is the CPU capacity of the node, for the CPU statistics.
	CPUTotalTicks uint64
}

// Main runs the executor helper and returns its exit code. It stops on
// SIGTERM. The task continues to run after the helper stops.
func Main() int {
	// After an agent restart, the agent does not read the standard error
	// of the helper. A write to it must not stop the helper. Do not use
	// signal.Ignore: the tasks of the helper get its ignored signals.
	sigpipe.Handle()
	debug.SetGCPercent(gcPercent)
	runtime.GOMAXPROCS(maxProcs)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()

	cfg, err := ReadConfig(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[ERROR] executor helper:", err)
		return 1
	}
	if err := Run(ctx, cfg, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "[ERROR] executor helper:", err)
		return 1
	}
	return 0
}

// ReadConfig reads the configuration from r and checks it.
func ReadConfig(r io.Reader) (*Config, error) {
	dec := json.NewDecoder(io.LimitReader(r, maxConfigBytes))
	dec.DisallowUnknownFields()
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("read the configuration: %w", err)
	}
	if cfg.Socket == "" || cfg.LogFile == "" {
		return nil, errors.New("the configuration needs a socket and a log file")
	}
	return &cfg, nil
}

// Run starts the executor of cfg, writes helperproc.ReadyLine to ready when
// the socket accepts connections, and serves calls until ctx ends.
func Run(ctx context.Context, cfg *Config, ready io.Writer) error {
	if err := os.Setenv("PATH", cfg.Path); err != nil {
		return fmt.Errorf("set PATH: %w", err)
	}
	// The log file is in the task directory, and the task can put a
	// symbolic link there. Do not write through it (CVE-2026-107347).
	f, err := escapingfs.OpenAppendNoFollow(cfg.LogFile, 0o666)
	if err != nil {
		return fmt.Errorf("open the log file: %w", err)
	}
	defer closeFile(f)
	level, err := logging.ParseLevel(cfg.LogLevel)
	if err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(logging.NewHandler(f, true, level))

	var e Executor
	if cfg.FSIsolation {
		e = NewExecutorWithIsolation(logger, cfg.CPUTotalTicks)
	} else {
		e = NewExecutor(logger, cfg.CPUTotalTicks)
	}

	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: "@" + cfg.Socket, Net: "unix"})
	if err != nil {
		return fmt.Errorf("listen on the socket: %w", err)
	}
	served := make(chan error, 1)
	go func() { served <- Serve(l, e, logger) }()
	if _, err := fmt.Fprintln(ready, helperproc.ReadyLine); err != nil {
		closeConn(l, logger)
		return fmt.Errorf("write the ready line: %w", err)
	}

	select {
	case <-ctx.Done():
		closeConn(l, logger)
		return nil
	case err := <-served:
		return err
	}
}

// closeFile closes f. The helper stops after it, so an error has no effect.
func closeFile(f *os.File) {
	if err := f.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "[DEBUG] executor helper: close the log file:", err)
	}
}

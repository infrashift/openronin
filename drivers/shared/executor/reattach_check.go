// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// executorSubcommand is the agent subcommand that runs an executor process.
const executorSubcommand = "executor"

// maxCmdlineSize is the maximum size of a command line that the check reads.
// The executor command line holds a small JSON configuration.
const maxCmdlineSize = 64 * 1024

// checkExecutorProcess returns an error when the process pid is not the
// executor that the driver started with logFile. A reattach can kill the
// process at the stored PID. After a host restart, that PID can belong to a
// different process, so the reattach must check the process first.
func checkExecutorProcess(pid int, logFile string) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid %d", pid)
	}
	f, err := os.Open(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return fmt.Errorf("cannot read the command line: %w", err)
	}
	cmdline, err := io.ReadAll(io.LimitReader(f, maxCmdlineSize))
	if closeErr := f.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("cannot read the command line: %w", err)
	}
	return checkExecutorCmdline(cmdline, logFile)
}

// checkExecutorCmdline returns an error when cmdline, the NUL-separated
// command line of a process, is not "<binary> executor <config>" with the
// log file logFile in the configuration.
func checkExecutorCmdline(cmdline []byte, logFile string) error {
	args := bytes.Split(bytes.TrimRight(cmdline, "\x00"), []byte{0})
	if len(args) != 3 || string(args[1]) != executorSubcommand {
		return errors.New("the process is not an executor")
	}
	var cfg ExecutorConfig
	if err := json.Unmarshal(args[2], &cfg); err != nil {
		return fmt.Errorf("the executor configuration is not valid: %w", err)
	}
	if cfg.LogFile != logFile {
		return errors.New("the process is the executor of a different task")
	}
	return nil
}

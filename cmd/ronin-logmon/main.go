// SPDX-License-Identifier: MPL-2.0

// Command ronin-logmon copies the stdout and stderr of one task into rotated
// log files. It is the Phase 2d prototype of a small log helper (ADR-0015).
//
// The agent gives the path of a JSON file with the log configuration as the
// only argument. The helper does not use go-plugin or gRPC. It stops when it
// gets SIGTERM or SIGINT.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	hclog "github.com/hashicorp/go-hclog"
	"github.com/hashicorp/nomad/client/logmon/tasklog"
	"github.com/hashicorp/nomad/helper/assert"
)

// maxConfigBytes is the largest configuration file that the helper reads.
const maxConfigBytes = 64 * 1024

func main() {
	logger := hclog.New(&hclog.LoggerOptions{Name: "ronin-logmon", Output: os.Stderr})
	if err := run(os.Args[1:], logger); err != nil {
		logger.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// run reads the configuration, starts the task logger and waits for a stop
// signal.
func run(args []string, logger hclog.Logger) error {
	assert.That(logger != nil, "run needs a logger")
	if len(args) != 1 {
		return errors.New("usage: ronin-logmon <config.json>")
	}
	cfg, err := readConfig(args[0])
	if err != nil {
		return err
	}

	tl, err := tasklog.NewTaskLogger(cfg, logger)
	if err != nil {
		return fmt.Errorf("start the task logger: %w", err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	sig := <-sigCh
	logger.Debug("stop signal", "signal", sig.String())
	tl.Close()
	return nil
}

// readConfig reads and checks the configuration file at path.
func readConfig(path string) (*tasklog.Config, error) {
	data, err := readLimited(path)
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigBytes {
		return nil, fmt.Errorf("the configuration is larger than %d bytes", maxConfigBytes)
	}

	var cfg tasklog.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("decode the configuration: %w", err)
	}
	if err := checkConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// readLimited reads at most maxConfigBytes+1 bytes of the file at path.
func readLimited(path string) (data []byte, err error) {
	// The agent gives the path of the configuration on the command line.
	f, err := os.Open(path) //nolint:gosec // G304: reading the file that the agent names is the purpose.
	if err != nil {
		return nil, fmt.Errorf("open the configuration: %w", err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close the configuration: %w", cerr)
		}
	}()

	data, err = io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the configuration: %w", err)
	}
	return data, nil
}

// checkConfig returns an error when a field of cfg has no usable value.
func checkConfig(cfg *tasklog.Config) error {
	switch {
	case cfg.LogDir == "":
		return errors.New("the configuration has no LogDir")
	case cfg.StdoutLogFile == "" || cfg.StderrLogFile == "":
		return errors.New("the configuration needs StdoutLogFile and StderrLogFile")
	case cfg.StdoutFifo == "" || cfg.StderrFifo == "":
		return errors.New("the configuration needs StdoutFifo and StderrFifo")
	case cfg.MaxFiles < 1 || cfg.MaxFileSizeMB < 1:
		return errors.New("MaxFiles and MaxFileSizeMB must be 1 or more")
	default:
		return nil
	}
}

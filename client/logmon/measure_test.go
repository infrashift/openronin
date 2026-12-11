// SPDX-License-Identifier: MPL-2.0

package logmon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hashicorp/nomad/helper/testlog"
	"github.com/shoenig/test/must"
)

// measureCount is the number of helper processes of each kind.
const measureCount = 10

// TestMeasure_HelperMemory compares the memory of the logmon plugin process
// with the memory of the ronin-logmon prototype (Phase 2d, ADR-0015). Both
// get the same log load: one line each 50 ms on stdout and on stderr.
//
// The test runs only when LOGMON_MEASURE_NOMAD names the agent binary and
// LOGMON_MEASURE_HELPER names the ronin-logmon binary.
func TestMeasure_HelperMemory(t *testing.T) {
	nomadBin := os.Getenv("LOGMON_MEASURE_NOMAD")
	helperBin := os.Getenv("LOGMON_MEASURE_HELPER")
	if nomadBin == "" || helperBin == "" {
		t.Skip("set LOGMON_MEASURE_NOMAD and LOGMON_MEASURE_HELPER to measure")
	}
	bin = nomadBin

	var oldPids, newPids []int
	for i := 0; i < measureCount; i++ {
		cfg := measureConfig(t)
		l, client, err := LaunchLogMon(testlog.HCLogger(t), nil)
		must.NoError(t, err)
		t.Cleanup(client.Kill)
		must.NoError(t, l.Start(cfg))
		oldPids = append(oldPids, client.ReattachConfig().Pid)
		startWriters(t, cfg)

		cfg = measureConfig(t)
		newPids = append(newPids, startHelper(t, helperBin, cfg))
		startWriters(t, cfg)
	}

	// Let the processes copy logs for a while before the measure.
	time.Sleep(15 * time.Second)
	t.Logf("nomad logmon:  %s", summarize(t, oldPids))
	t.Logf("ronin-logmon:  %s", summarize(t, newPids))
}

// measureConfig returns a log configuration in a new directory.
func measureConfig(t *testing.T) *LogConfig {
	dir := t.TempDir()
	return &LogConfig{
		LogDir:        dir,
		StdoutLogFile: "stdout",
		StderrLogFile: "stderr",
		StdoutFifo:    filepath.Join(dir, "stdout.fifo"),
		StderrFifo:    filepath.Join(dir, "stderr.fifo"),
		MaxFiles:      2,
		MaxFileSizeMB: 1,
	}
}

// startHelper starts ronin-logmon for cfg and returns its process ID.
func startHelper(t *testing.T, helperBin string, cfg *LogConfig) int {
	path := filepath.Join(cfg.LogDir, "logmon.json")
	data, err := json.Marshal(cfg)
	must.NoError(t, err)
	must.NoError(t, os.WriteFile(path, data, 0o600))

	cmd := exec.CommandContext(context.Background(), helperBin, path) //nolint:gosec // G204: the test starts the binary that its user names.
	cmd.Stderr = os.Stderr
	must.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM) //nolint:errcheck // The process can be gone already.
		_ = cmd.Wait()                          //nolint:errcheck // The exit status is not part of the measure.
	})
	return cmd.Process.Pid
}

// startWriters writes one line each 50 ms to both FIFOs of cfg until the test
// ends.
func startWriters(t *testing.T, cfg *LogConfig) {
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	for _, path := range []string{cfg.StdoutFifo, cfg.StderrFifo} {
		go func(path string) {
			f := openFIFOWriter(path)
			if f == nil {
				return
			}
			defer func() { _ = f.Close() }() //nolint:errcheck // The test ends; the data is not checked.
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()
			// semscope: allow(NASA-P10-02) The loop ends when the test closes done.
			for i := 0; ; i++ {
				select {
				case <-done:
					return
				case <-ticker.C:
					if _, err := fmt.Fprintf(f, "line %d of a measure of the log helper memory\n", i); err != nil {
						return
					}
				}
			}
		}(path)
	}
}

// openFIFOWriter opens the FIFO at path for write, and waits at most 10
// seconds for the helper to make it.
func openFIFOWriter(path string) *os.File {
	for try := 0; try < 100; try++ {
		f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // G304: the test opens the FIFO that it made.
		if err == nil {
			return f
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// summarize returns the average RSS, PSS and USS in MB and the thread count
// range of the processes.
func summarize(t *testing.T, pids []int) string {
	var rss, pss, uss float64
	minThreads, maxThreads := 1<<30, 0
	for _, pid := range pids {
		m := readRollup(t, pid)
		rss += m["Rss"]
		pss += m["Pss"]
		uss += m["Private_Clean"] + m["Private_Dirty"]
		n := threadCount(t, pid)
		if n < minThreads {
			minThreads = n
		}
		if n > maxThreads {
			maxThreads = n
		}
	}
	n := float64(len(pids)) * 1024
	return fmt.Sprintf("RSS %.1f MB, PSS %.1f MB, USS %.1f MB, threads %d to %d",
		rss/n, pss/n, uss/n, minThreads, maxThreads)
}

// readRollup returns the kB values of /proc/<pid>/smaps_rollup.
func readRollup(t *testing.T, pid int) map[string]float64 {
	f, err := os.Open(fmt.Sprintf("/proc/%d/smaps_rollup", pid)) //nolint:gosec // G304, G703: a proc file of a process that the test started.
	must.NoError(t, err)
	defer func() { _ = f.Close() }() //nolint:errcheck // A read-only proc file.
	out := map[string]float64{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 3 && fields[2] == "kB" {
			v, err := strconv.ParseFloat(fields[1], 64)
			must.NoError(t, err)
			out[strings.TrimSuffix(fields[0], ":")] = v
		}
	}
	must.NoError(t, s.Err())
	return out
}

// threadCount returns the number of threads of the process.
func threadCount(t *testing.T, pid int) int {
	entries, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	must.NoError(t, err)
	return len(entries)
}

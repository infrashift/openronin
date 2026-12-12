// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/infrashift/openronin/client/lib/helperproc"
	"github.com/infrashift/openronin/drivers/shared/executor/taskexec"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
)

// measureCount is the number of helper processes of each kind.
const measureCount = 10

// TestMeasure_HelperMemory compares the memory of two kinds of executor
// helper process (ADR-0015). The first kind is the agent binary that runs as
// the helper. The agent uses it when ronin-executor is not installed. The
// second kind is the ronin-executor program. Each helper runs one task that
// writes a line each 50 ms. Each helper also sends a sample of the resource
// usage each second, as for a task of the agent.
//
// The test runs only when EXECUTOR_MEASURE_NOMAD names the agent binary and
// EXECUTOR_MEASURE_HELPER names the ronin-executor binary.
func TestMeasure_HelperMemory(t *testing.T) {
	nomadBin := os.Getenv("EXECUTOR_MEASURE_NOMAD")
	helperBin := os.Getenv("EXECUTOR_MEASURE_HELPER")
	if nomadBin == "" || helperBin == "" {
		t.Skip("set EXECUTOR_MEASURE_NOMAD and EXECUTOR_MEASURE_HELPER to measure")
	}

	agentPids := make([]int, 0, measureCount)
	helperPids := make([]int, 0, measureCount)
	for i := 0; i < measureCount; i++ {
		agentPids = append(agentPids, measureHelper(t, nomadBin))
		helperPids = append(helperPids, measureHelper(t, helperBin))
	}

	// Let the helpers run the tasks for a while before the measure.
	time.Sleep(20 * time.Second)
	t.Logf("agent binary:    %s", summarize(t, agentPids))
	t.Logf("ronin-executor:  %s", summarize(t, helperPids))
}

// measureHelper starts the program at path as an executor helper with a
// task, and returns the process ID of the helper.
func measureHelper(t *testing.T, path string) int {
	dir := t.TempDir()
	b := make([]byte, socketIDBytes)
	_, err := rand.Read(b)
	must.NoError(t, err)
	cfg := &taskexec.Config{
		Socket:   taskexec.Name + ".measure." + hex.EncodeToString(b),
		LogFile:  filepath.Join(dir, "executor.out"),
		LogLevel: "info",
	}
	h, err := helperproc.Start(path, taskexec.Name, cfg, testlog.HCLogger(t))
	must.NoError(t, err)
	c := taskexec.NewClient(cfg.Socket, h.State().Pid)
	_, err = c.Launch(&taskexec.Command{
		Cmd:     "/bin/sh",
		Args:    []string{"-c", "while :; do echo line of a measure; sleep 0.05; done"},
		TaskDir: dir,
		Env:     []string{"PATH=/bin:/usr/bin"},
	})
	must.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := c.Stats(ctx, time.Second)
	must.NoError(t, err)
	go func() {
		// Read the samples, so the helper makes them.
		for range ch {
		}
	}()
	t.Cleanup(func() {
		cancel()
		must.NoError(t, c.Shutdown("SIGKILL", 0))
		must.NoError(t, h.Stop())
	})
	return h.State().Pid
}

// summarize returns the average RSS, PSS and USS in MB and the thread count
// range of the processes.
func summarize(t *testing.T, pids []int) string {
	var rss, pss, uss, pclean, pdirty float64
	minThreads, maxThreads := 1<<30, 0
	for _, pid := range pids {
		m := readRollup(t, pid)
		rss += m["Rss"]
		pss += m["Pss"]
		uss += m["Private_Clean"] + m["Private_Dirty"]
		pclean += m["Private_Clean"]
		pdirty += m["Private_Dirty"]
		entries, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
		must.NoError(t, err)
		if n := len(entries); n < minThreads {
			minThreads = n
		}
		if n := len(entries); n > maxThreads {
			maxThreads = n
		}
	}
	n := float64(len(pids)) * 1024
	return fmt.Sprintf("RSS %.1f MB, PSS %.1f MB, USS %.1f MB (clean %.1f, dirty %.1f), threads %d to %d",
		rss/n, pss/n, uss/n, pclean/n, pdirty/n, minThreads, maxThreads)
}

// readRollup returns the kB values of /proc/<pid>/smaps_rollup.
func readRollup(t *testing.T, pid int) map[string]float64 {
	f, err := os.Open(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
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

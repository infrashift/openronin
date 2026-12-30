// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/infrashift/openronin/helper/assert"
	"golang.org/x/sys/unix"
)

const (
	// killTries and killPause give a process 10 seconds to stop after SIGKILL.
	killTries = 100
	killPause = 100 * time.Millisecond

	procDir = "/proc"
)

// pidsOf returns the processes that have the user ID uid as their real,
// effective, saved or file system ID. It ignores a zombie, which runs no code.
func pidsOf(uid int) ([]int, error) {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil, fmt.Errorf("list the processes: %w", err)
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		status, err := os.ReadFile(filepath.Join(procDir, e.Name(), "status"))
		if err != nil {
			continue // The process stopped after the list.
		}
		if statusHasUser(status, uid) {
			out = append(out, pid)
		}
	}
	return out, nil
}

// statusHasUser reads the file status of a process. It returns true when one of
// the four user IDs is uid. A zombie has no code to run, so it does not count.
// But a process whose first thread stopped is also in the state Z, and its
// other threads continue.
func statusHasUser(status []byte, uid int) bool {
	assert.That(uid > 0, "the driver does not look for the processes of root")
	found, zombie, threads := false, false, ""
	lines := bufio.NewScanner(bytes.NewReader(status))
	for lines.Scan() {
		key, value, ok := strings.Cut(lines.Text(), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "State":
			zombie = strings.HasPrefix(value, "Z")
		case "Threads":
			threads = value
		case "Uid":
			found = slices.Contains(strings.Fields(value), strconv.Itoa(uid))
		}
	}
	return found && (!zombie || (threads != "1" && threads != "0"))
}

// killUser stops each process of the user ID uid of a VM, and waits until they
// are gone. The range of the driver has no other users.
func killUser(uid int) error {
	assert.That(uid >= firstVMUID, "the driver stops only the processes of a VM")
	for range killTries {
		pids, err := pidsOf(uid)
		if err != nil {
			return err
		}
		if len(pids) == 0 {
			return nil
		}
		for _, pid := range pids {
			if err := killIfUser(pid, uid); err != nil {
				return err
			}
		}
		time.Sleep(killPause)
	}
	return fmt.Errorf("the processes of the user ID %d do not stop", uid)
}

// killIfUser stops the process pid if it has the user ID uid. The descriptor
// keeps the identity of the process, so a new process with the same number
// gets no signal.
func killIfUser(pid, uid int) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open the process %d: %w", pid, err)
	}
	defer closeFD(fd)
	status, err := os.ReadFile(filepath.Join(procDir, strconv.Itoa(pid), "status"))
	if err != nil || !statusHasUser(status, uid) {
		return nil // The process stopped, so there is no work.
	}
	if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
		return fmt.Errorf("stop the process %d: %w", pid, err)
	}
	return nil
}

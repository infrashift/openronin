// SPDX-License-Identifier: MPL-2.0

package nsutil

import (
	"fmt"
	"os"
	"strings"

	"github.com/containernetworking/plugins/pkg/ns"

	"github.com/infrashift/openronin/helper/assert"
)

// UnprivilegedPortStart is the sysctl that sets the first port that a process
// without CAP_NET_BIND_SERVICE in the user namespace of the network namespace
// can bind.
const UnprivilegedPortStart = "net.ipv4.ip_unprivileged_port_start"

// SetSysctl writes value to the network sysctl key in the network namespace
// at nsPath. The process must have CAP_NET_ADMIN in the user namespace that
// owns the network namespace. A container in its own user namespace
// cannot write a sysctl in a network namespace that the agent made, so the
// agent must write it.
func SetSysctl(nsPath, key, value string) error {
	assert.That(nsPath != "", "the path of the network namespace must be set")
	file := sysctlFile(key)
	return ns.WithNetNSPath(nsPath, func(ns.NetNS) error {
		// /proc/sys/net shows the network namespace of the thread that opens
		// the file. WithNetNSPath locks the thread in the namespace. The file
		// exists, so the kernel ignores the mode.
		if err := os.WriteFile(file, []byte(value), 0o600); err != nil {
			return fmt.Errorf("failed to set the sysctl %s: %w", key, err)
		}
		return nil
	})
}

// ReadSysctl gives the value of the network sysctl key in the network
// namespace at nsPath, without the new line.
func ReadSysctl(nsPath, key string) (string, error) {
	assert.That(nsPath != "", "the path of the network namespace must be set")
	file := sysctlFile(key)
	var value string
	err := ns.WithNetNSPath(nsPath, func(ns.NetNS) error {
		data, err := os.ReadFile(file) //nolint:gosec // G304: sysctlFile gives a file in /proc/sys/net.
		if err != nil {
			return fmt.Errorf("failed to read the sysctl %s: %w", key, err)
		}
		value = strings.TrimSpace(string(data))
		return nil
	})
	return value, err
}

// sysctlFile gives the file of the network sysctl key in /proc/sys. The key
// is a constant of the program, so a bad key is a fault of the program.
func sysctlFile(key string) string {
	assert.That(strings.HasPrefix(key, "net."), "the sysctl must be a network sysctl")
	assert.That(!strings.ContainsAny(key, "/\\") && !strings.Contains(key, ".."), "the sysctl name must not have a path")
	return "/proc/sys/" + strings.ReplaceAll(key, ".", "/")
}

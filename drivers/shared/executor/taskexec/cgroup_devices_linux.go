// SPDX-License-Identifier: MPL-2.0

package taskexec

// This import gives the cgroup managers of libcontainer the functions that set
// the device rules. Without the import, libcontainer refuses to start each
// container that has device rules, so each task of the exec driver fails.
import _ "github.com/opencontainers/cgroups/devices"

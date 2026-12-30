// SPDX-License-Identifier: MPL-2.0

package firecracker

import (
	"os"
	"syscall"

	"github.com/infrashift/openronin/helper/assert"
)

// ownedByAgent returns true when the user of the agent owns the file.
func ownedByAgent(info os.FileInfo) bool {
	assert.That(info != nil, "the file must exist")
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

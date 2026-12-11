// SPDX-License-Identifier: MPL-2.0

package podman

import "os"

// testSELinux reports whether the tests run on a host with SELinux. The
// upstream driver had this helper in its own ci package.
func testSELinux() bool {
	return os.Getenv("CI_SELINUX") == "1"
}

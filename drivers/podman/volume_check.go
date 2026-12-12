// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"errors"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/helper/escapingfs"
)

// checkVolumeInAllocDir returns an error when the volume source src is not
// in the allocation directory after the system resolves all symbolic links.
// The driver uses it when the plugin configuration disables volumes. A task
// can make a symbolic link in the allocation directory, so a check of the
// path text only is not enough (nomad-driver-podman GH-527).
//
// A process that changes the files after the check can change the result.
// Prestart and sidecar tasks of the same group can write to the allocation
// directory, so the check does not fully stop this.
func checkVolumeInAllocDir(allocDir, src string) error {
	assert.That(allocDir != "", "the allocation directory must be set")
	escapes, err := escapingfs.ResolvesOutside(allocDir, src)
	if err != nil {
		return err
	}
	if escapes {
		return errors.New("the path is outside the allocation directory")
	}
	assert.That(!escapes, "only a path in the allocation directory passes")
	return nil
}

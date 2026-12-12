// SPDX-License-Identifier: MPL-2.0

package version

import (
	"strings"
	"testing"
)

// TestFullVersionNumber checks that the version text names OpenRonin and has
// the pre-release and the metadata parts.
func TestFullVersionNumber(t *testing.T) {
	info := &VersionInfo{Version: "0.1.0", VersionPrerelease: "dev", VersionMetadata: "202612.1"}
	got := info.FullVersionNumber(false)
	if got != "OpenRonin v0.1.0-dev+202612.1" {
		t.Fatalf("FullVersionNumber gave %q", got)
	}
}

// TestFirstVersion checks that the source has the version of the first
// OpenRonin release (ADR-0017).
func TestFirstVersion(t *testing.T) {
	if Version != "0.1.0" {
		t.Fatalf("Version is %q, want 0.1.0", Version)
	}
	if strings.Contains(GetVersion().FullVersionNumber(false), "Nomad") {
		t.Fatal("the version text names Nomad")
	}
}

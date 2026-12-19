// SPDX-License-Identifier: MPL-2.0

package version

import (
	"regexp"
	"strings"
	"testing"
)

// semverCore matches the MAJOR.MINOR.PATCH part of a SemVer 2.0.0 version.
var semverCore = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// TestFullVersionNumber checks that the version text names OpenRonin and has
// the pre-release and the metadata parts.
func TestFullVersionNumber(t *testing.T) {
	info := &VersionInfo{Version: "0.1.0", VersionPrerelease: "dev", VersionMetadata: "202612.1"}
	got := info.FullVersionNumber(false)
	if got != "OpenRonin v0.1.0-dev+202612.1" {
		t.Fatalf("FullVersionNumber gave %q", got)
	}
}

// TestVersion checks the version rules of ADR-0017. The version is a SemVer
// number. The pre-release mark is empty in a release commit and "dev" between
// releases.
func TestVersion(t *testing.T) {
	if !semverCore.MatchString(Version) {
		t.Fatalf("Version is %q, want MAJOR.MINOR.PATCH", Version)
	}
	if VersionPrerelease != "" && VersionPrerelease != "dev" {
		t.Fatalf("VersionPrerelease is %q, want \"\" or \"dev\"", VersionPrerelease)
	}
	if strings.Contains(GetVersion().FullVersionNumber(false), "Nomad") {
		t.Fatal("the version text names Nomad")
	}
}

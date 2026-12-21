// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/blockfs"
)

// oneTool finds only one program.
type oneTool struct {
	name string
}

func (o oneTool) Find(name string) (string, error) {
	if name == o.name {
		return "/sbin/" + name, nil
	}
	return "", errors.New("not found")
}

func (oneTool) Run(context.Context, string, ...string) (blockfs.Result, error) {
	return blockfs.Result{}, errors.New("the fingerprint must not run a program")
}

// TestHostVolumeFingerprint checks which backends a node shows.
func TestHostVolumeFingerprint(t *testing.T) {
	ci.Parallel(t)
	if runtime.GOOS != "linux" {
		t.Skip("images need Linux")
	}
	missing := filepath.Join(t.TempDir(), "none")
	cases := []struct {
		name  string
		uid   int
		loop  string
		image bool
	}{
		{"root", 0, t.TempDir(), true},
		{"not root", 1000, t.TempDir(), false},
		{"no loop device", 0, missing, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &HostVolumeFingerprint{logger: slog.New(slog.DiscardHandler), cmds: oneTool{"mkfs.xfs"}, uid: tc.uid, loop: tc.loop}
			var resp FingerprintResponse
			must.NoError(t, f.Fingerprint(&FingerprintRequest{}, &resp))
			must.Eq(t, "1", resp.Attributes["volume.host.directory"])
			must.Eq(t, "", resp.Attributes["volume.host.image.ext4"])
			must.Eq(t, tc.image, resp.Attributes["volume.host.image.xfs"] == "1")
		})
	}
}

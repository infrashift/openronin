// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/helper/testlog"
	structsconfig "github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

var _ ReloadableFingerprint = &CephFingerprint{}

// fakeRBD writes a shell script that prints out for "--version", and returns
// its path.
func fakeRBD(t *testing.T, out string, code int) string {
	path := filepath.Join(t.TempDir(), "rbd")
	script := "#!/bin/sh\nprintf '%s\\n' '" + out + "'\nexit " + strconv.Itoa(code) + "\n"
	must.NoError(t, os.WriteFile(path, []byte(script), 0o700)) //nolint:gosec // G306: the test runs the script.
	return path
}

func cephFingerprint(t *testing.T, sysBus string) *CephFingerprint {
	f, ok := NewCephFingerprint(testlog.Logger(t)).(*CephFingerprint)
	must.True(t, ok)
	f.sysBusRBD = sysBus
	return f
}

func cephRequest(rbdPath string) *FingerprintRequest {
	return &FingerprintRequest{Config: &config.Config{
		Ceph: &structsconfig.CephConfig{RBDPath: rbdPath, User: "ronin"},
	}}
}

// TestCephFingerprint checks the RBD node attribute.
func TestCephFingerprint(t *testing.T) {
	ci.Parallel(t)

	loaded := t.TempDir()
	rbd := fakeRBD(t, "ceph version 18.2.4 (e7ad5345525c7aa95470c26863873b581076945d) reef (stable)", 0)

	t.Run("ready", func(t *testing.T) {
		var resp FingerprintResponse
		must.NoError(t, cephFingerprint(t, loaded).Fingerprint(cephRequest(rbd), &resp))
		must.True(t, resp.Detected)
		must.Eq(t, "18.2.4", resp.Attributes[cephRBDVersionAttr])
	})

	removed := func(t *testing.T, f *CephFingerprint, req *FingerprintRequest) {
		var resp FingerprintResponse
		must.NoError(t, f.Fingerprint(req, &resp))
		must.False(t, resp.Detected)
		v, ok := resp.Attributes[cephRBDVersionAttr]
		must.True(t, ok, must.Sprint("the response must remove the attribute"))
		must.Eq(t, "", v)
	}
	t.Run("no Ceph block", func(t *testing.T) {
		removed(t, cephFingerprint(t, loaded), &FingerprintRequest{Config: &config.Config{}})
	})
	t.Run("module not loaded", func(t *testing.T) {
		removed(t, cephFingerprint(t, filepath.Join(loaded, "missing")), cephRequest(rbd))
	})
	t.Run("tool missing", func(t *testing.T) {
		removed(t, cephFingerprint(t, loaded), cephRequest(filepath.Join(loaded, "no-rbd")))
	})
	t.Run("tool fails", func(t *testing.T) {
		removed(t, cephFingerprint(t, loaded), cephRequest(fakeRBD(t, "ceph version 18.2.4", 1)))
	})
	t.Run("unknown output", func(t *testing.T) {
		removed(t, cephFingerprint(t, loaded), cephRequest(fakeRBD(t, "rbd 1.0", 0)))
	})
}

func TestParseCephVersion(t *testing.T) {
	ci.Parallel(t)

	v, err := parseCephVersion("ceph version 19.2.1 (58a7fab8be0a062d730ad7da874972fd3fba59fb) squid (stable)\n")
	must.NoError(t, err)
	must.Eq(t, "19.2.1", v)

	_, err = parseCephVersion("")
	must.Error(t, err)
	_, err = parseCephVersion("ceph version")
	must.Error(t, err)
}

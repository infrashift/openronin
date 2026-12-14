// SPDX-License-Identifier: MPL-2.0

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// cephFiles writes a ceph.conf and a keyring with the mode keyMode, and
// returns a valid Ceph block that names them.
func cephFiles(t *testing.T, keyMode os.FileMode) *CephConfig {
	dir := t.TempDir()
	conf := filepath.Join(dir, "ceph.conf")
	key := filepath.Join(dir, "ceph.client.ronin.keyring")
	must.NoError(t, os.WriteFile(conf, []byte("[global]\nmon_host = 10.0.0.1\n"), 0o600))
	must.NoError(t, os.WriteFile(key, []byte("[client.ronin]\nkey = x\n"), 0o600))
	must.NoError(t, os.Chmod(key, keyMode))
	return &CephConfig{ConfigFile: conf, User: "ronin", KeyringFile: key}
}

func TestCephConfig_WithDefaults(t *testing.T) {
	ci.Parallel(t)

	var nilConfig *CephConfig
	must.Nil(t, nilConfig.WithDefaults())
	must.NoError(t, nilConfig.Check())

	c := (&CephConfig{User: "ronin"}).WithDefaults()
	must.Eq(t, DefaultCephRBDPath, c.RBDPath)
	must.Eq(t, DefaultCephConfigFile, c.ConfigFile)

	set := (&CephConfig{RBDPath: "/opt/ceph/bin/rbd", ConfigFile: "/etc/ceph/a.conf"}).WithDefaults()
	must.Eq(t, "/opt/ceph/bin/rbd", set.RBDPath)
	must.Eq(t, "/etc/ceph/a.conf", set.ConfigFile)
}

func TestCephConfig_Check(t *testing.T) {
	ci.Parallel(t)

	must.NoError(t, cephFiles(t, 0o600).WithDefaults().Check())
	must.NoError(t, cephFiles(t, 0o640).WithDefaults().Check())

	cases := []struct {
		name     string
		mut      func(c *CephConfig)
		keyMode  os.FileMode
		expected string
	}{
		{"keyring readable by others", nil, 0o644, "other users can use the file"},
		{"relative rbd path", func(c *CephConfig) { c.RBDPath = "rbd" }, 0o600, "not an absolute path"},
		{"empty user", func(c *CephConfig) { c.User = "" }, 0o600, "Client.Ceph.User is empty"},
		{"user with prefix", func(c *CephConfig) { c.User = "client:ronin" }, 0o600, "has a character"},
		{"user is an option", func(c *CephConfig) { c.User = "-x" }, 0o600, "has a character"},
		{"long user", func(c *CephConfig) { c.User = strings.Repeat("a", 129) }, 0o600, "longer than 128"},
		{"no keyring", func(c *CephConfig) { c.KeyringFile = "" }, 0o600, "Client.Ceph.KeyringFile is empty"},
		{"missing keyring", func(c *CephConfig) { c.KeyringFile += ".gone" }, 0o600, "no such file"},
		{"keyring is a dir", func(c *CephConfig) { c.KeyringFile = t.TempDir() }, 0o600, "is not a regular file"},
		{"missing ceph.conf", func(c *CephConfig) { c.ConfigFile += ".gone" }, 0o600, "Client.Ceph.ConfigFile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cephFiles(t, tc.keyMode)
			if tc.mut != nil {
				tc.mut(c)
			}
			must.ErrorContains(t, c.WithDefaults().Check(), tc.expected)
		})
	}
}

func TestCephConfig_CopyEqual(t *testing.T) {
	ci.Parallel(t)

	c := &CephConfig{RBDPath: "/usr/bin/rbd", User: "ronin"}
	cp := c.Copy()
	must.True(t, c.Equal(cp))
	cp.User = "other"
	must.False(t, c.Equal(cp))
	must.Eq(t, "ronin", c.User)

	var nilConfig *CephConfig
	must.True(t, nilConfig.Equal(nil))
	must.False(t, nilConfig.Equal(c))
}

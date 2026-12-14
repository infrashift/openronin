// SPDX-License-Identifier: MPL-2.0

package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// The defaults of the Ceph block.
const (
	DefaultCephRBDPath    = "/usr/bin/rbd"
	DefaultCephConfigFile = "/etc/ceph/ceph.conf"
)

// cephUserMaxLen is the maximum length of a Ceph user name.
const cephUserMaxLen = 128

// CephConfig is the Ceph block of a client agent (ADR-0023). A client with
// this block can prepare RBD volumes. The rbd tool reads the keyring file
// itself, so the key does not go on a command line.
type CephConfig struct {
	// RBDPath is the absolute path of the rbd tool. The default is
	// /usr/bin/rbd.
	RBDPath string

	// ConfigFile is the path of ceph.conf, which names the monitors. The
	// default is /etc/ceph/ceph.conf.
	ConfigFile string

	// User is the Ceph user without the "client." prefix, for example
	// "ronin".
	User string

	// KeyringFile is the path of the keyring of User. Other users must not
	// be able to read the file.
	KeyringFile string
}

// Copy returns a copy of the Ceph block.
func (c *CephConfig) Copy() *CephConfig {
	if c == nil {
		return nil
	}
	nc := *c
	return &nc
}

// Equal tells if two Ceph blocks are the same.
func (c *CephConfig) Equal(o *CephConfig) bool {
	if c == nil || o == nil {
		return c == o
	}
	return *c == *o
}

// WithDefaults returns a copy of the Ceph block with the defaults of the
// fields that it does not set.
func (c *CephConfig) WithDefaults() *CephConfig {
	if c == nil {
		return nil
	}
	nc := c.Copy()
	if nc.RBDPath == "" {
		nc.RBDPath = DefaultCephRBDPath
	}
	if nc.ConfigFile == "" {
		nc.ConfigFile = DefaultCephConfigFile
	}
	return nc
}

// Check examines the fields and the files of the Ceph block. The agent calls
// it at start and at each reload. Call it on the result of WithDefaults.
func (c *CephConfig) Check() error {
	if c == nil {
		return nil
	}
	if !filepath.IsAbs(c.RBDPath) {
		return fmt.Errorf("Client.Ceph.RBDPath %q is not an absolute path", c.RBDPath)
	}
	if err := validCephUser(c.User); err != nil {
		return err
	}
	if _, err := regularFile("Client.Ceph.ConfigFile", c.ConfigFile); err != nil {
		return err
	}
	fi, err := regularFile("Client.Ceph.KeyringFile", c.KeyringFile)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o007 != 0 {
		return fmt.Errorf("Client.Ceph.KeyringFile %s: other users can use the file (mode %v); remove their access, for example with chmod 0600",
			c.KeyringFile, fi.Mode().Perm())
	}
	return nil
}

// validCephUser checks a Ceph user name: letters, digits, '.', '_' and '-',
// and not empty.
func validCephUser(user string) error {
	if user == "" {
		return fmt.Errorf("Client.Ceph.User is empty")
	}
	if len(user) > cephUserMaxLen {
		return fmt.Errorf("Client.Ceph.User is longer than %d characters", cephUserMaxLen)
	}
	for i := 0; i < len(user); i++ {
		c := user[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if alnum || i > 0 && (c == '.' || c == '_' || c == '-') {
			continue
		}
		return fmt.Errorf("Client.Ceph.User %q has a character that is not a letter, a digit, '.', '_' or '-'", user)
	}
	return nil
}

// regularFile returns the file information of path, or an error if path is
// empty or is not a regular file.
func regularFile(field, path string) (os.FileInfo, error) {
	if path == "" {
		return nil, fmt.Errorf("%s is empty", field)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s %s is not a regular file", field, path)
	}
	return fi, nil
}

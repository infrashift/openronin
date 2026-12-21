// SPDX-License-Identifier: MPL-2.0

//go:build ceph_e2e

package rbd

// This file is the test of step 7 of ADR-0023 on a real Ceph cluster. The
// normal test run does not build it. Run it as root on a host with the rbd
// kernel module, the rbd tool and a Ceph cluster:
//
//	go test -c -tags ceph_e2e -o rbd-e2e.test ./client/rbd
//	sudo RONIN_CEPH_E2E_POOL=rbd ./rbd-e2e.test -test.run TestCephE2E -test.v
//
// The test makes its own image in the pool and removes it at the end. It
// does not change other images. The fence adds a test Ceph client to the
// blocklist. Ceph removes the entry after the blocklist time (1 hour by
// default).
//
// Environment:
//
//	RONIN_CEPH_E2E_POOL  the pool of the test image (required)
//	RONIN_CEPH_USER      the Ceph user, default "admin"
//	RONIN_CEPH_KEYRING   default /etc/ceph/ceph.client.<user>.keyring
//	RONIN_CEPH_CONF      default /etc/ceph/ceph.conf
//	RONIN_CEPH_RBD       default /usr/bin/rbd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/client/blockfs"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// The limits of the end-to-end test.
const (
	e2eTimeout      = 5 * time.Minute
	e2eMapRetries   = 60
	e2eMapRetryWait = time.Second
	e2eImageSizeMB  = "64"
	e2eBlockSize    = 4096
	e2eWriteTimeout = time.Minute
)

// e2eEnv returns the value of the environment variable name, or def.
func e2eEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// e2eManager returns a manager for the cluster of the environment, or skips
// the test.
func e2eManager(t *testing.T) (m *Manager, pool string) {
	t.Helper()
	pool = os.Getenv("RONIN_CEPH_E2E_POOL")
	if pool == "" {
		t.Skip("RONIN_CEPH_E2E_POOL is not set")
	}
	if os.Geteuid() != 0 {
		t.Skip("the test must run as root")
	}
	user := e2eEnv("RONIN_CEPH_USER", "admin")
	conf := &config.CephConfig{
		User:        user,
		KeyringFile: e2eEnv("RONIN_CEPH_KEYRING", "/etc/ceph/ceph.client."+user+".keyring"),
		ConfigFile:  e2eEnv("RONIN_CEPH_CONF", config.DefaultCephConfigFile),
		RBDPath:     e2eEnv("RONIN_CEPH_RBD", config.DefaultCephRBDPath),
	}
	m = NewManager(conf, t.TempDir())
	must.NoError(t, m.conf.Check())
	return m, pool
}

// e2eRBD runs the rbd tool with the Ceph user of m. args has the arguments
// before the auth arguments, and tail has the arguments after them.
func e2eRBD(ctx context.Context, m *Manager, args []string, tail ...string) (blockfs.Result, error) {
	all := append(append(append([]string{}, args...), m.authArgs()...), tail...)
	return m.cmds.Run(ctx, m.conf.RBDPath, all...)
}

// TestCephE2E checks the open items of step 7 of ADR-0023:
//
//  1. The exit code of "rbd device map --exclusive" while a live client
//     holds the lock.
//  2. The JSON format of "rbd lock ls" of the Ceph release.
//  3. The time until the new client gets the lock after the fence.
//
// The old client maps the image with "-o noshare", so it has its own Ceph
// client instance on this host. The fence then adds only that instance to
// the blocklist.
func TestCephE2E(t *testing.T) {
	m, pool := e2eManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), e2eTimeout)
	defer cancel()

	res, err := m.cmds.Run(ctx, m.conf.RBDPath, "--version")
	must.NoError(t, err)
	t.Logf("rbd version: %s", strings.TrimSpace(res.Out))

	id := fmt.Sprintf("%s/openronin-e2e-%s", pool, uuid.Short())
	res, err = e2eRBD(ctx, m, []string{"create", "--size", e2eImageSizeMB}, id)
	must.NoError(t, err)
	must.Zero(t, res.Code, must.Sprint(res.Out))
	t.Cleanup(func() { e2eRemoveImage(t, m, id) })

	// The old client: an exclusive map with its own Ceph client instance.
	res, err = e2eRBD(ctx, m, []string{"device", "map", "--exclusive", "-o", "noshare"}, id)
	must.NoError(t, err)
	must.Zero(t, res.Code, must.Sprint(res.Out))
	oldDev := strings.TrimSpace(res.Stdout)
	t.Logf("old client mapped %s at %s", id, oldDev)
	t.Cleanup(func() { e2eUnmap(t, m, oldDev, true) })

	// Item 1: a second exclusive map while the old client is live.
	start := time.Now()
	res, err = e2eRBD(ctx, m, []string{"device", "map", "--exclusive", "-o", "noshare"}, id)
	must.NoError(t, err)
	t.Logf("ITEM 1: second exclusive map: exit code %d after %s: %s",
		res.Code, time.Since(start).Round(time.Millisecond), strings.TrimSpace(res.Out))
	if res.Code == 0 {
		e2eUnmap(t, m, strings.TrimSpace(res.Out), true)
		t.Fatal("a second exclusive map succeeded while a live client holds the lock")
	}

	// Item 2: the JSON format of "rbd lock ls", read by parseLocks.
	res, err = e2eRBD(ctx, m, []string{"lock", "ls", "--format", "json"}, id)
	must.NoError(t, err)
	must.Zero(t, res.Code, must.Sprint(res.Out))
	t.Logf("ITEM 2: rbd lock ls --format json: %s", strings.TrimSpace(res.Out))
	locks, err := parseLocks(res.Stdout)
	must.NoError(t, err)
	must.SliceNotEmpty(t, locks)
	for _, l := range locks {
		must.StrHasPrefix(t, "client.", l.Locker)
		must.NotEq(t, "", l.ID)
		t.Logf("lock %q of %s at %s", l.ID, l.Locker, l.Address)
	}

	// Item 3: the fence and the map of the new client.
	v := &Volume{Name: "e2e", ID: id, Block: true, Fence: true}
	start = time.Now()
	newDev, attempts, err := e2eFenceAndMap(ctx, m, v)
	must.NoError(t, err)
	t.Logf("ITEM 3: new client mapped %s at %s, %s after the fence, %d attempts",
		id, newDev, time.Since(start).Round(time.Millisecond), attempts)
	t.Cleanup(func() { e2eUnmap(t, m, newDev, false) })

	// The old client cannot write after the fence.
	werr := e2eWrite(oldDev)
	t.Logf("write of the old client after the fence: %v", werr)
	must.Error(t, werr)
}

// e2eWrite writes one block to dev and flushes it to the cluster. The flush
// makes sure that the error of the cluster comes back. A write that does not
// end in e2eWriteTimeout is also an error.
func e2eWrite(dev string) error {
	done := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(dev, os.O_WRONLY, 0) //nolint:gosec // G304: dev is the device of "rbd device map" of this test.
		if err != nil {
			done <- err
			return
		}
		_, werr := f.Write(make([]byte, e2eBlockSize))
		done <- errors.Join(werr, f.Sync(), f.Close())
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(e2eWriteTimeout):
		return fmt.Errorf("the write did not end in %s", e2eWriteTimeout)
	}
}

// e2eFenceAndMap breaks the locks of v one time, and then maps the image
// until the map succeeds. It returns the device and the number of map
// attempts.
func e2eFenceAndMap(ctx context.Context, m *Manager, v *Volume) (dev string, attempts int, err error) {
	dev, err = m.fenceAndMap(ctx, v)
	if err == nil {
		return dev, 1, nil
	}
	v.Fence = false
	for attempt := 2; attempt <= e2eMapRetries; attempt++ {
		select {
		case <-ctx.Done():
			return "", attempt, ctx.Err()
		case <-time.After(e2eMapRetryWait):
		}
		if dev, err = m.mapImage(ctx, v); err == nil {
			return dev, attempt, nil
		}
	}
	return "", e2eMapRetries, err
}

// e2eUnmap unmaps dev. force is for the device of the blocklisted client.
func e2eUnmap(t *testing.T, m *Manager, dev string, force bool) {
	t.Helper()
	args := []string{"device", "unmap"}
	if force {
		args = append(args, "-o", "force")
	}
	res, err := m.cmds.Run(context.Background(), m.conf.RBDPath, append(args, dev)...)
	if err != nil || res.Code != 0 {
		t.Logf("unmap %s: %v: %s", dev, err, strings.TrimSpace(res.Out))
	}
}

// e2eRemoveImage removes the test image.
func e2eRemoveImage(t *testing.T, m *Manager, id string) {
	t.Helper()
	res, err := e2eRBD(context.Background(), m, []string{"rm"}, id)
	if err != nil || res.Code != 0 {
		t.Logf("remove %s: %v: %s", id, err, strings.TrimSpace(res.Out))
	}
}

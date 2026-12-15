// SPDX-License-Identifier: MPL-2.0

package rbd

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// fakeHost is a host with a fake rbd, blkid, mkfs and mount table.
type fakeHost struct {
	mapped  map[string]string // image ID to device
	fsType  map[string]string // device to file system type
	mounts  map[string]string // target to device
	calls   []string
	mapCode int
	locks   string

	// mapWarning is output of "rbd device map" before the device.
	mapWarning string
}

func newFakeHost() *fakeHost {
	return &fakeHost{mapped: map[string]string{}, fsType: map[string]string{}, mounts: map[string]string{}}
}

func (f *fakeHost) Find(name string) (string, error) { return "/usr/sbin/" + name, nil }

func (f *fakeHost) Run(_ context.Context, path string, args ...string) (Result, error) {
	call := filepath.Base(path) + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	switch {
	case strings.HasPrefix(call, "rbd device list"):
		entries := make([]string, 0, len(f.mapped))
		for id, dev := range f.mapped {
			pool, image, _ := strings.Cut(id, "/")
			entries = append(entries, fmt.Sprintf(`{"pool":%q,"namespace":"","name":%q,"snap":"-","device":%q}`, pool, image, dev))
		}
		return Result{Out: "[" + strings.Join(entries, ",") + "]"}, nil
	case strings.HasPrefix(call, "rbd device map"):
		if f.mapCode != 0 {
			return Result{Out: "rbd: map failed: (16) Device or resource busy", Code: f.mapCode}, nil
		}
		dev := fmt.Sprintf("/dev/rbd%d", len(f.mapped))
		f.mapped[args[len(args)-1]] = dev
		return Result{Out: f.mapWarning + dev + "\n"}, nil
	case strings.HasPrefix(call, "rbd device unmap"):
		for id, dev := range f.mapped {
			if dev == args[2] {
				delete(f.mapped, id)
			}
		}
		return Result{}, nil
	case strings.HasPrefix(call, "rbd lock ls"):
		return Result{Out: f.locks}, nil
	case strings.HasPrefix(call, "rbd lock rm"):
		f.locks = "[]"
		return Result{}, nil
	case strings.HasPrefix(call, "blkid"):
		if t := f.fsType[args[len(args)-1]]; t != "" {
			return Result{Out: t + "\n"}, nil
		}
		return Result{Code: blkidNoMatch}, nil
	case strings.HasPrefix(call, "mkfs."):
		f.fsType[args[0]] = strings.TrimPrefix(filepath.Base(path), "mkfs.")
		return Result{}, nil
	}
	return Result{}, fmt.Errorf("unknown command %q", call)
}

func (f *fakeHost) Mount(device, target, _ string, _ bool) error {
	f.mounts[target] = device
	return nil
}

func (f *fakeHost) Unmount(target string) error {
	delete(f.mounts, target)
	return nil
}

func (f *fakeHost) Mounted(target string) (bool, error) {
	_, ok := f.mounts[target]
	return ok, nil
}

func (f *fakeHost) DeviceMounted(device string) (bool, error) {
	for _, d := range f.mounts {
		if d == device {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeHost) Lock(_ string) (io.Closer, error) { return io.NopCloser(nil), nil }

func testManager(t *testing.T, host *fakeHost) *Manager {
	return &Manager{
		conf:    (&config.CephConfig{User: "openronin", KeyringFile: "/etc/ceph/k"}).WithDefaults(),
		lockDir: filepath.Join(t.TempDir(), "rbd", "locks"),
		cmds:    host,
		mnt:     host,
	}
}

func TestManager_PrepareRelease(t *testing.T) {
	ci.Parallel(t)
	host := newFakeHost()
	m := testManager(t, host)
	v := &Volume{Name: "data", ID: "rbd/pg-data", Target: filepath.Join(t.TempDir(), "data"), FSType: "ext4", MakeFS: true}

	dev, err := m.Prepare(context.Background(), v)
	must.NoError(t, err)
	must.Eq(t, "/dev/rbd0", dev)
	must.Eq(t, "ext4", host.fsType[dev])
	must.Eq(t, dev, host.mounts[v.Target])
	must.SliceContains(t, host.calls,
		"rbd device map --exclusive --id openronin --keyring /etc/ceph/k -c /etc/ceph/ceph.conf rbd/pg-data")

	// A second prepare, for example after an agent restart, does not map or
	// format the image again.
	host.calls = nil
	_, err = m.Prepare(context.Background(), v)
	must.NoError(t, err)
	for _, c := range host.calls {
		must.False(t, strings.HasPrefix(c, "rbd device map") || strings.HasPrefix(c, "mkfs"), must.Sprint(c))
	}

	must.NoError(t, m.Release(context.Background(), v))
	must.MapEmpty(t, host.mounts)
	must.MapEmpty(t, host.mapped)
	_, statErr := os.Stat(v.Target)
	must.True(t, os.IsNotExist(statErr))

	// A second release does nothing.
	must.NoError(t, m.Release(context.Background(), v))
}

func TestManager_Readers(t *testing.T) {
	ci.Parallel(t)
	host := newFakeHost()
	m := testManager(t, host)
	host.fsType["/dev/rbd0"] = "xfs"
	dir := t.TempDir()
	a := &Volume{Name: "logs", ID: "rbd/logs", Target: filepath.Join(dir, "a"), ReadOnly: true, FSType: "xfs"}
	b := &Volume{Name: "logs", ID: "rbd/logs", Target: filepath.Join(dir, "b"), ReadOnly: true, FSType: "xfs"}

	_, err := m.Prepare(context.Background(), a)
	must.NoError(t, err)
	must.SliceContains(t, host.calls,
		"rbd device map --read-only --id openronin --keyring /etc/ceph/k -c /etc/ceph/ceph.conf rbd/logs")
	_, err = m.Prepare(context.Background(), b)
	must.NoError(t, err)
	must.MapLen(t, 1, host.mapped)

	// The release of a keeps the mapping, because b uses it.
	must.NoError(t, m.Release(context.Background(), a))
	must.MapLen(t, 1, host.mapped)
	must.NoError(t, m.Release(context.Background(), b))
	must.MapEmpty(t, host.mapped)
}

func TestManager_PrepareErrors(t *testing.T) {
	ci.Parallel(t)

	// An image without a file system needs make_fs.
	host := newFakeHost()
	m := testManager(t, host)
	v := &Volume{Name: "data", ID: "rbd/empty", Target: filepath.Join(t.TempDir(), "data"), FSType: "ext4"}
	_, err := m.Prepare(context.Background(), v)
	must.ErrorContains(t, err, "image rbd/empty has no file system")

	// A failed map gives the output of rbd.
	host = newFakeHost()
	host.mapCode = 16
	m = testManager(t, host)
	_, err = m.Prepare(context.Background(), v)
	must.ErrorContains(t, err, "exit code 16: rbd: map failed")
}

// TestManager_MapWarning checks that a warning of rbd before the device does
// not stop the map. Ceph 19.2.7 gives this warning when the image has a
// mapping of another Ceph client on the host (step 7 of ADR-0023).
func TestManager_MapWarning(t *testing.T) {
	ci.Parallel(t)

	host := newFakeHost()
	host.mapWarning = "rbd: warning: image already mapped as /dev/rbd7\n"
	m := testManager(t, host)
	v := &Volume{Name: "vm", ID: "rbd/vm", Target: filepath.Join(t.TempDir(), "vm"), Block: true}
	dev, err := m.Prepare(context.Background(), v)
	must.NoError(t, err)
	must.Eq(t, "/dev/rbd0", dev)

	cases := map[string]string{
		"/dev/rbd3\n":                        "/dev/rbd3",
		"rbd: warning: x\n/dev/rbd4\n\n":     "/dev/rbd4",
		"rbd: warning: x\n/dev/rbd5 extra\n": "/dev/rbd5 extra",
		"":                                   "",
	}
	for out, want := range cases {
		must.Eq(t, want, mappedDeviceLine(out))
	}
	host.mapWarning = "/dev/rbd9 is not the device\n/dev/rbd1 and more"
	_, err = m.mapImage(context.Background(), &Volume{Name: "x", ID: "rbd/x"})
	must.ErrorContains(t, err, "unknown output")
}

// TestManager_Block checks block mode: the manager maps the image and puts a
// link to the device at the target. Two readers share one mapping.
func TestManager_Block(t *testing.T) {
	ci.Parallel(t)
	host := newFakeHost()
	m := testManager(t, host)
	stateRBD := filepath.Dir(m.lockDir)
	a := &Volume{Name: "disk", ID: "rbd/vm", Block: true, ReadOnly: true, Target: filepath.Join(stateRBD, "a1", "disk")}
	b := &Volume{Name: "disk", ID: "rbd/vm", Block: true, ReadOnly: true, Target: filepath.Join(stateRBD, "a2", "disk")}

	dev, err := m.Prepare(context.Background(), a)
	must.NoError(t, err)
	must.Eq(t, "/dev/rbd0", dev)
	must.MapEmpty(t, host.mounts)
	link, err := os.Readlink(a.Target)
	must.NoError(t, err)
	must.Eq(t, dev, link)

	// A second prepare keeps the link.
	_, err = m.Prepare(context.Background(), a)
	must.NoError(t, err)
	_, err = m.Prepare(context.Background(), b)
	must.NoError(t, err)

	// The release of a keeps the mapping, because the link of b uses it.
	must.NoError(t, m.Release(context.Background(), a))
	_, err = os.Lstat(a.Target)
	must.True(t, os.IsNotExist(err))
	must.MapLen(t, 1, host.mapped)
	must.NoError(t, m.Release(context.Background(), b))
	must.MapEmpty(t, host.mapped)
}

func TestFindDevice(t *testing.T) {
	ci.Parallel(t)
	out := `[{"id":"0","pool":"rbd","namespace":"","name":"pg","snap":"-","device":"/dev/rbd0"},
{"id":"1","pool":"rbd","namespace":"","name":"pg","snap":"s1","device":"/dev/rbd1"},
{"id":"2","pool":"rbd","namespace":"ns","name":"vm","snap":"-","device":"/dev/rbd2"}]`
	dev, err := findDevice(out, "rbd/pg")
	must.NoError(t, err)
	must.Eq(t, "/dev/rbd0", dev)
	dev, err = findDevice(out, "rbd/vm")
	must.NoError(t, err)
	must.Eq(t, "", dev)
	dev, err = findDevice("", "rbd/pg")
	must.NoError(t, err)
	must.Eq(t, "", dev)
	_, err = findDevice("not json", "rbd/pg")
	must.Error(t, err)
	_, err = findDevice("[]", "nopool")
	must.Error(t, err)
}

func TestRunCommand(t *testing.T) {
	ci.Parallel(t)
	res, err := runCommand(context.Background(), "/bin/sh", "-c", "echo out; echo err >&2; exit 3")
	must.NoError(t, err)
	must.Eq(t, 3, res.Code)
	must.StrContains(t, res.Out, "out")
	must.StrContains(t, res.Out, "err")

	_, err = runCommand(context.Background(), "/does/not/exist")
	must.Error(t, err)

	_, err = findTool("does-not-exist-tool")
	must.Error(t, err)
	path, err := findTool("sh")
	must.NoError(t, err)
	must.StrHasSuffix(t, "/sh", path)
}

func TestMountPath(t *testing.T) {
	ci.Parallel(t)
	must.Eq(t, "/data/client/rbd/a1/data", MountPath("/data/client", "a1", "data"))
}

// TestManager_Fence checks that the manager breaks the lock of a lost client
// before it maps the image, and only with Fence.
func TestManager_Fence(t *testing.T) {
	ci.Parallel(t)
	host := newFakeHost()
	host.locks = `[{"id":"auto 1234","locker":"client.4155","address":"10.0.0.9:0/99"}]`
	host.fsType["/dev/rbd0"] = "ext4"
	m := testManager(t, host)
	v := &Volume{Name: "data", ID: "rbd/pg", Target: filepath.Join(t.TempDir(), "data"), FSType: "ext4", Fence: true}

	_, err := m.Prepare(context.Background(), v)
	must.NoError(t, err)
	auth := "--id openronin --keyring /etc/ceph/k -c /etc/ceph/ceph.conf"
	must.Eq(t, []string{
		"rbd device list --format json",
		"rbd lock ls --format json " + auth + " rbd/pg",
		"rbd lock rm " + auth + " rbd/pg auto 1234 client.4155",
		"rbd device map --exclusive " + auth + " rbd/pg",
	}, host.calls[:4])

	// Without Fence, the manager does not read the locks.
	host = newFakeHost()
	host.fsType["/dev/rbd0"] = "ext4"
	m = testManager(t, host)
	v.Fence = false
	_, err = m.Prepare(context.Background(), v)
	must.NoError(t, err)
	for _, c := range host.calls {
		must.False(t, strings.HasPrefix(c, "rbd lock"), must.Sprint(c))
	}
}

func TestParseLocks(t *testing.T) {
	ci.Parallel(t)
	locks, err := parseLocks(`[{"id":"auto 1","locker":"client.1","address":"a"}]`)
	must.NoError(t, err)
	must.Eq(t, []imageLock{{ID: "auto 1", Locker: "client.1", Address: "a"}}, locks)

	// The format of old Ceph releases.
	locks, err = parseLocks(`{"b":{"locker":"client.2","address":"x"},"a":{"locker":"client.1","address":"y"}}`)
	must.NoError(t, err)
	must.Eq(t, []imageLock{{ID: "a", Locker: "client.1", Address: "y"}, {ID: "b", Locker: "client.2", Address: "x"}}, locks)

	locks, err = parseLocks("")
	must.NoError(t, err)
	must.SliceEmpty(t, locks)
	_, err = parseLocks("not json")
	must.Error(t, err)
}

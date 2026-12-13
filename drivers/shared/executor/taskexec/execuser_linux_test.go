// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/opencontainers/runc/libcontainer/utils"
	"github.com/shoenig/test/must"
	"golang.org/x/sys/unix"
)

func TestIsContainerInit(t *testing.T) {
	ci.Parallel(t)

	must.True(t, isContainerInit([]string{"ronin-executor", "init"}, "3"))
	// "ronin init" has the same argument, but no init pipe of libcontainer.
	must.False(t, isContainerInit([]string{"ronin", "init"}, ""))
	must.False(t, isContainerInit([]string{"ronin-executor"}, "3"))
	must.False(t, isContainerInit([]string{"ronin", "agent"}, "3"))
}

// writeRootfs makes a root directory with etc/passwd and etc/group.
func writeRootfs(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	must.NoError(t, os.MkdirAll(filepath.Join(root, "etc"), 0o750))
	must.NoError(t, os.WriteFile(filepath.Join(root, "etc", "passwd"),
		[]byte("root:x:0:0:root:/root:/bin/sh\napp:x:1234:2345:app:/home/app:/bin/sh\n"), 0o600))
	must.NoError(t, os.WriteFile(filepath.Join(root, "etc", "group"),
		[]byte("root:x:0:\napp:x:2345:\nextra:x:3456:app\n"), 0o600))
	return root
}

func TestLookupExecUser(t *testing.T) {
	ci.Parallel(t)
	root := writeRootfs(t)

	owner, err := lookupExecUser(root, "app")
	must.NoError(t, err)
	must.Eq(t, 1234, owner.Uid)
	must.Eq(t, 2345, owner.Gid)
	must.Eq(t, []int{3456}, owner.Sgids)

	owner, err = lookupExecUser(root, "")
	must.NoError(t, err)
	must.Eq(t, 0, owner.Uid)
	must.Eq(t, 0, owner.Gid)

	owner, err = lookupExecUser(root, "4000:5000")
	must.NoError(t, err)
	must.Eq(t, 4000, owner.Uid)
	must.Eq(t, 5000, owner.Gid)

	_, err = lookupExecUser(root, "nobody-here")
	must.ErrorContains(t, err, "nobody-here")
}

func TestLookupExecUser_NoFiles(t *testing.T) {
	ci.Parallel(t)
	root := t.TempDir()

	owner, err := lookupExecUser(root, "")
	must.NoError(t, err)
	must.Eq(t, 0, owner.Uid)

	owner, err = lookupExecUser(root, "7")
	must.NoError(t, err)
	must.Eq(t, 7, owner.Uid)

	_, err = lookupExecUser(root, "app")
	must.Error(t, err)
}

// TestLookupExecUser_LinkOutOfRoot checks that a link in the task directory
// cannot make the lookup read a file out of the task directory.
func TestLookupExecUser_LinkOutOfRoot(t *testing.T) {
	ci.Parallel(t)
	outside := writeRootfs(t)
	root := t.TempDir()
	must.NoError(t, os.Symlink(filepath.Join(outside, "etc"), filepath.Join(root, "etc")))

	_, err := lookupExecUser(root, "app")
	must.Error(t, err)
}

func TestRecvFile(t *testing.T) {
	ci.Parallel(t)
	parent, child, err := utils.NewSockPair("socket")
	must.NoError(t, err)
	defer func() { must.NoError(t, parent.Close()) }()
	defer func() { must.NoError(t, child.Close()) }()

	sent, err := os.CreateTemp(t.TempDir(), "sent")
	must.NoError(t, err)
	defer func() { must.NoError(t, sent.Close()) }()
	_, err = sent.WriteString("hello")
	must.NoError(t, err)

	err = unix.Sendmsg(int(child.Fd()), []byte("console"), unix.UnixRights(int(sent.Fd())), nil, 0)
	must.NoError(t, err)

	got, err := recvFile(parent)
	must.NoError(t, err)
	defer func() { must.NoError(t, got.Close()) }()
	must.Eq(t, "console", got.Name())
	b, err := os.ReadFile(sent.Name())
	must.NoError(t, err)
	must.Eq(t, "hello", string(b))
	gotStat, err := got.Stat()
	must.NoError(t, err)
	sentStat, err := sent.Stat()
	must.NoError(t, err)
	must.True(t, os.SameFile(gotStat, sentStat))
}

func TestRecvFile_NoDescriptor(t *testing.T) {
	ci.Parallel(t)
	parent, child, err := utils.NewSockPair("socket")
	must.NoError(t, err)
	defer func() { must.NoError(t, parent.Close()) }()
	defer func() { must.NoError(t, child.Close()) }()

	err = unix.Sendmsg(int(child.Fd()), []byte("console"), nil, nil, 0)
	must.NoError(t, err)
	_, err = recvFile(parent)
	must.ErrorIs(t, err, errNoFile)
}

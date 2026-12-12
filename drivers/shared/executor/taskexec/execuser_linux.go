// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/infrashift/openronin/helper/assert"
	"github.com/moby/sys/user"
	"golang.org/x/sys/unix"
)

// recvFileError is the type of the errors of recvFile.
type recvFileError string

func (e recvFileError) Error() string { return string(e) }

// errNoFile tells that a message on the socket had no file descriptor.
const errNoFile = recvFileError("the message on the socket has no file descriptor")

// lookupExecUser returns the user, group and supplementary groups of
// userSpec. It reads etc/passwd and etc/group of rootfs, the root of the
// container. os.OpenInRoot opens them, so a symbolic link cannot point to a
// file out of rootfs. A file that does not exist is empty. An empty userSpec
// is root. libcontainer 1.1 did this lookup in the container init process.
// Later versions take numeric IDs only.
func lookupExecUser(rootfs, userSpec string) (owner *user.ExecUser, err error) {
	assert.That(rootfs != "", "lookupExecUser must have a root directory")
	passwd, err := openInRootIfExists(rootfs, "etc/passwd")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeIfOpen(passwd)) }()
	group, err := openInRootIfExists(rootfs, "etc/group")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeIfOpen(group)) }()

	defaults := &user.ExecUser{Uid: 0, Gid: 0, Home: "/"}
	owner, err = user.GetExecUser(userSpec, defaults, readerOf(passwd), readerOf(group))
	if err != nil {
		return nil, fmt.Errorf("failed to find user %q in the task directory: %w", userSpec, err)
	}
	return owner, nil
}

// openInRootIfExists opens name in dir. It returns nil and no error when the
// file does not exist.
func openInRootIfExists(dir, name string) (*os.File, error) {
	f, err := os.OpenInRoot(dir, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return f, err
}

// closeIfOpen closes f when f is not nil.
func closeIfOpen(f *os.File) error {
	if f == nil {
		return nil
	}
	return f.Close()
}

// readerOf returns f as an io.Reader, or nil when f is nil. A nil *os.File in
// an io.Reader is not a nil interface. user.GetExecUser reads such a value.
func readerOf(f *os.File) io.Reader {
	if f == nil {
		return nil
	}
	return f
}

// recvFile receives one file descriptor on the Unix socket socket and
// returns it as a file. libcontainer sends the console of a terminal this way.
func recvFile(socket *os.File) (file *os.File, err error) {
	assert.That(socket != nil, "recvFile must have a socket")
	name := make([]byte, 4096)
	oob := make([]byte, unix.CmsgSpace(4))
	n, oobn, _, _, err := unix.Recvmsg(int(socket.Fd()), name, oob, unix.MSG_CMSG_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("failed to receive a file: %w", err)
	}
	msgs, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, fmt.Errorf("failed to read the control message: %w", err)
	}
	if len(msgs) != 1 {
		return nil, errNoFile
	}
	fds, err := unix.ParseUnixRights(&msgs[0])
	if err != nil {
		return nil, fmt.Errorf("failed to read the file descriptor: %w", err)
	}
	if len(fds) != 1 {
		for _, fd := range fds {
			err = errors.Join(err, unix.Close(fd))
		}
		return nil, errors.Join(errNoFile, err)
	}
	return os.NewFile(uintptr(fds[0]), string(name[:n])), nil
}

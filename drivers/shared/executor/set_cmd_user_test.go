// SPDX-License-Identifier: MPL-2.0

package executor

import (
	"context"
	"os/exec"
	"os/user"
	"strconv"
	"testing"

	"github.com/shoenig/test/must"
)

// TestSetCmdUser_Groups makes sure that the process gets only the groups of
// the user. An old bug put a zero (the root group) in the list for each group
// of the user.
func TestSetCmdUser_Groups(t *testing.T) {
	u, err := user.Lookup("nobody")
	if err != nil {
		t.Skip("the system has no user nobody")
	}
	gidStrings, err := u.GroupIds()
	must.NoError(t, err)

	want := make([]uint32, 0, len(gidStrings))
	for _, s := range gidStrings {
		gid, err := strconv.ParseUint(s, 10, 32)
		must.NoError(t, err)
		want = append(want, uint32(gid))
	}

	cmd := exec.CommandContext(context.Background(), "true")
	must.NoError(t, setCmdUser(cmd, "nobody"))
	must.NotNil(t, cmd.SysProcAttr)
	must.NotNil(t, cmd.SysProcAttr.Credential)
	must.Eq(t, want, cmd.SysProcAttr.Credential.Groups)
	for _, gid := range cmd.SysProcAttr.Credential.Groups {
		must.NotEq(t, 0, gid, must.Sprint("the process must not get the root group"))
	}
}

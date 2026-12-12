// SPDX-License-Identifier: MPL-2.0

package command

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/command/agent"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

// TestACLTokenUpdateCommand_KeepsUnsetFields makes sure that the command
// changes only the fields that the user gives. An old bug set the type to
// "client" and Global to false when the user did not give -type or -global.
// So the server refused a change of the name of a global management token.
// With -policy, the command made a management token a client token.
func TestACLTokenUpdateCommand_KeepsUnsetFields(t *testing.T) {
	ci.Parallel(t)

	srv, _, url := testServer(t, true, func(c *agent.Config) { c.ACL.Enabled = true })
	defer srv.Shutdown()
	root := srv.RootToken
	must.NotNil(t, root)

	mgmt := mock.ACLManagementToken()
	mgmt.Global = true
	mgmt.SetHash()
	store := srv.Agent.Server().State()
	must.NoError(t, store.UpsertACLTokens(structs.MsgTypeTestSetup, 1000, []*structs.ACLToken{mgmt}))

	ui := cli.NewMockUi()
	cmd := &ACLTokenUpdateCommand{Meta: Meta{Ui: ui, flagAddress: url}}
	code := cmd.Run([]string{"-token=" + root.SecretID, "-address=" + url, "-name=renamed", mgmt.AccessorID})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	got, err := store.ACLTokenByAccessorID(nil, mgmt.AccessorID)
	must.NoError(t, err)
	must.Eq(t, "renamed", got.Name)
	must.Eq(t, structs.ACLManagementToken, got.Type)
	must.True(t, got.Global)
}

// SPDX-License-Identifier: MPL-2.0

package state

import (
	"fmt"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

func TestStateStore_AdmissionPolicies(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	all := &structs.AdmissionPolicy{Name: "all", Namespaces: []string{"*"}, EnforcementLevel: structs.AdmissionEnforcementMandatory, Policy: "x: 1"}
	apps := &structs.AdmissionPolicy{Name: "apps", Namespaces: []string{"apps"}, EnforcementLevel: structs.AdmissionEnforcementAdvisory, Policy: "x: 1"}
	must.NoError(t, s.UpsertAdmissionPolicies(structs.MsgTypeTestSetup, 10, []*structs.AdmissionPolicy{all, apps}))

	got, err := s.AdmissionPoliciesOfNamespace(nil, "apps")
	must.NoError(t, err)
	must.SliceLen(t, 2, got)
	must.Eq(t, "all", got[0].Name)
	got, err = s.AdmissionPoliciesOfNamespace(nil, "default")
	must.NoError(t, err)
	must.SliceLen(t, 1, got)

	changed := apps.Copy()
	changed.Description = "changed"
	changed.Hash = nil
	must.NoError(t, s.UpsertAdmissionPolicies(structs.MsgTypeTestSetup, 11, []*structs.AdmissionPolicy{changed}))
	out, err := s.AdmissionPolicyByName(nil, "apps")
	must.NoError(t, err)
	must.Eq(t, uint64(10), out.CreateIndex)
	must.Eq(t, uint64(11), out.ModifyIndex)
	must.NotNil(t, out.Hash)

	must.NoError(t, s.DeleteAdmissionPolicies(structs.MsgTypeTestSetup, 12, []string{"apps"}))
	must.ErrorContains(t, s.DeleteAdmissionPolicies(structs.MsgTypeTestSetup, 13, []string{"apps"}), "not found")
}

func TestStateStore_AdmissionPolicies_Maximum(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	policies := make([]*structs.AdmissionPolicy, 0, structs.MaxAdmissionPolicies)
	for i := 0; i < structs.MaxAdmissionPolicies; i++ {
		policies = append(policies, &structs.AdmissionPolicy{
			Name: fmt.Sprintf("p%d", i), Namespaces: []string{"*"},
			EnforcementLevel: structs.AdmissionEnforcementAdvisory, Policy: "x: 1",
		})
	}
	must.NoError(t, s.UpsertAdmissionPolicies(structs.MsgTypeTestSetup, 10, policies))

	extra := &structs.AdmissionPolicy{Name: "extra", Namespaces: []string{"*"}, EnforcementLevel: structs.AdmissionEnforcementAdvisory, Policy: "x: 1"}
	must.ErrorContains(t, s.UpsertAdmissionPolicies(structs.MsgTypeTestSetup, 11, []*structs.AdmissionPolicy{extra}), "maximum")

	// A change of a policy that exists does not need room.
	change := policies[0].Copy()
	change.Description = "changed"
	must.NoError(t, s.UpsertAdmissionPolicies(structs.MsgTypeTestSetup, 12, []*structs.AdmissionPolicy{change}))
}

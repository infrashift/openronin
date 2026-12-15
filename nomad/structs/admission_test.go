// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

func TestAdmissionPolicy_Check(t *testing.T) {
	ci.Parallel(t)

	ok := &AdmissionPolicy{
		Name:             "podman-only",
		Namespaces:       []string{"*", "apps"},
		EnforcementLevel: AdmissionEnforcementMandatory,
		Policy:           `Job: Type: "service"`,
	}
	must.NoError(t, ok.Check())

	bad := &AdmissionPolicy{
		Name:             "bad name",
		Namespaces:       []string{"bad ns"},
		EnforcementLevel: "soft-mandatory",
		Policy:           strings.Repeat("x", MaxAdmissionPolicyBytes+1),
	}
	err := bad.Check()
	must.ErrorContains(t, err, "invalid name")
	must.ErrorContains(t, err, "invalid namespace")
	must.ErrorContains(t, err, "enforcement level")
	must.ErrorContains(t, err, "bytes")

	empty := &AdmissionPolicy{Name: "empty", EnforcementLevel: AdmissionEnforcementAdvisory, Policy: " "}
	err = empty.Check()
	must.ErrorContains(t, err, "namespaces")
	must.ErrorContains(t, err, "empty")
}

func TestAdmissionPolicy_AppliesToAndCopy(t *testing.T) {
	ci.Parallel(t)

	p := &AdmissionPolicy{Name: "a", Namespaces: []string{"apps"}, EnforcementLevel: AdmissionEnforcementAdvisory, Policy: "x: 1"}
	must.True(t, p.AppliesTo("apps"))
	must.False(t, p.AppliesTo("default"))

	c := p.Copy()
	must.Eq(t, p.SetHash(), c.SetHash())
	c.Namespaces[0] = AdmissionAllNamespaces
	must.True(t, c.AppliesTo("default"))
	must.Eq(t, "apps", p.Namespaces[0])
	must.NotEq(t, p.SetHash(), c.SetHash())
}

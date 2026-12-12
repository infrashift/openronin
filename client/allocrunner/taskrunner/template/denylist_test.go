// SPDX-License-Identifier: MPL-2.0

package template

import (
	"testing"

	cttemplate "github.com/hashicorp/consul-template/template"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/shoenig/test/must"
)

// TestFunctionDenylist checks that the client denies the Variables
// functions with the default list, with an empty list and with a list that
// names them.
func TestFunctionDenylist(t *testing.T) {
	ci.Parallel(t)
	removed := removedFunctions()

	got := functionDenylist([]string{"plugin", "writeToFile"})
	must.SliceContainsAll(t, append([]string{"plugin", "writeToFile"}, removed...), got)

	must.SliceContainsAll(t, removed, functionDenylist(nil))
	must.SliceContainsAll(t, removed, functionDenylist([]string{}))
	must.SliceContainsAll(t, removed, functionDenylist([]string{"nomadVar"}))
}

// renderWithDenylist renders contents with consul-template and the
// denylist, and returns the output and the error.
func renderWithDenylist(t *testing.T, contents string, denylist []string) (string, error) {
	t.Helper()
	tmpl, err := cttemplate.NewTemplate(&cttemplate.NewTemplateInput{
		Contents:         contents,
		FunctionDenylist: denylist,
	})
	must.NoError(t, err)
	result, err := tmpl.Execute(&cttemplate.ExecuteInput{Brain: cttemplate.NewBrain()})
	if err != nil {
		return "", err
	}
	return string(result.Output), nil
}

// TestFunctionDenylist_HostFunctions checks that a template cannot read the
// environment of the client process, or ask the DNS of the client, with the
// sprig functions. consul-template adds the prefix "sprig_" to their names.
// The env function of consul-template reads only the task environment, so
// it stays.
func TestFunctionDenylist_HostFunctions(t *testing.T) {
	t.Setenv("RONIN_TEST_HOST_SECRET", "host-secret")

	// Without the denylist, sprig_env reads the client process environment.
	out, err := renderWithDenylist(t, `{{ sprig_env "RONIN_TEST_HOST_SECRET" }}`, nil)
	must.NoError(t, err)
	must.Eq(t, "host-secret", out)

	for _, contents := range []string{
		`{{ sprig_env "RONIN_TEST_HOST_SECRET" }}`,
		`{{ sprig_expandenv "$RONIN_TEST_HOST_SECRET" }}`,
		`{{ sprig_getHostByName "localhost" }}`,
	} {
		_, err := renderWithDenylist(t, contents, functionDenylist(nil))
		must.ErrorContains(t, err, "function is disabled", must.Sprint(contents))
	}
}

// TestFunctionDenylist_ExecuteTemplate checks that the default denylist of
// the client has executeTemplate (GH-24541). A template that calls itself
// with executeTemplate has no limit on its depth.
func TestFunctionDenylist_ExecuteTemplate(t *testing.T) {
	ci.Parallel(t)
	must.SliceContains(t, config.DefaultTemplateFunctionDenylist(), "executeTemplate")

	contents := `{{ define "loop" }}x{{ executeTemplate "loop" }}{{ end }}{{ executeTemplate "loop" }}`
	_, err := renderWithDenylist(t, contents, functionDenylist(config.DefaultTemplateFunctionDenylist()))
	must.ErrorContains(t, err, "function is disabled")

	// An operator can remove executeTemplate from the denylist.
	out, err := renderWithDenylist(t, `{{ define "a" }}ok{{ end }}{{ executeTemplate "a" }}`, functionDenylist(nil))
	must.NoError(t, err)
	must.Eq(t, "ok", out)
}

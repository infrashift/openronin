// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
	"github.com/stretchr/testify/assert"
)

func TestNamespaceApplyCommand_Implements(t *testing.T) {
	ci.Parallel(t)
	var _ cli.Command = &NamespaceApplyCommand{}
}

func TestNamespaceApplyCommand_Fails(t *testing.T) {
	ci.Parallel(t)
	ui := cli.NewMockUi()
	cmd := &NamespaceApplyCommand{Meta: Meta{Ui: ui}}

	// Fails on misuse
	if code := cmd.Run([]string{"some", "bad", "args"}); code != 1 {
		t.Fatalf("expected exit code 1, got: %d", code)
	}
	if out := ui.ErrorWriter.String(); !strings.Contains(out, commandErrorText(cmd)) {
		t.Fatalf("expected help output, got: %s", out)
	}
	ui.ErrorWriter.Reset()

	if code := cmd.Run([]string{"-address=nope"}); code != 1 {
		t.Fatalf("expected exit code 1, got: %d", code)
	}
	if out := ui.ErrorWriter.String(); !strings.Contains(out, commandErrorText(cmd)) {
		t.Fatalf("name required error, got: %s", out)
	}
	ui.ErrorWriter.Reset()
}

func TestNamespaceApplyCommand_Good(t *testing.T) {
	ci.Parallel(t)

	// Create a server
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	ui := cli.NewMockUi()
	cmd := &NamespaceApplyCommand{Meta: Meta{Ui: ui}}

	// Create a namespace
	name, desc := "foo", "bar"
	if code := cmd.Run([]string{"-address=" + url, "-description=" + desc, name}); code != 0 {
		t.Fatalf("expected exit 0, got: %d; %v", code, ui.ErrorWriter.String())
	}

	namespaces, _, err := client.Namespaces().List(nil)
	assert.Nil(t, err)
	assert.Len(t, namespaces, 2)
}

// writeSpec writes text to a file with the name in a new temporary
// directory and returns the path of the file.
func writeSpec(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	must.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	return path
}

// TestNamespaceApplyCommand_File applies CUE and JSON namespace specs
// (ADR-0035).
func TestNamespaceApplyCommand_File(t *testing.T) {
	ci.Parallel(t)

	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	ui := cli.NewMockUi()
	cmd := &NamespaceApplyCommand{Meta: Meta{Ui: ui}}

	cuePath := writeSpec(t, "ns.cue", `
Namespace: {
	Name:        "test-namespace"
	Description: "Test namespace"
	Capabilities: {
		EnabledTaskDrivers: ["exec", "raw_exec"]
		DisabledTaskDrivers: ["qemu"]
	}
	Meta: dept: "eng"
}`)
	code := cmd.Run([]string{"-address=" + url, cuePath})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))

	got, _, err := client.Namespaces().Info("test-namespace", nil)
	must.NoError(t, err)
	must.Eq(t, "Test namespace", got.Description)
	must.Eq(t, []string{"exec", "raw_exec"}, got.Capabilities.EnabledTaskDrivers)
	must.Eq(t, []string{"qemu"}, got.Capabilities.DisabledTaskDrivers)
	must.Nil(t, got.NodePoolConfiguration)
	must.Eq(t, map[string]string{"dept": "eng"}, got.Meta)

	jsonPath := writeSpec(t, "ns.json", `{"Namespace": {"Name": "json-namespace"}}`)
	code = cmd.Run([]string{"-address=" + url, jsonPath})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))
	_, _, err = client.Namespaces().Info("json-namespace", nil)
	must.NoError(t, err)
}

func TestNamespaceApplyCommand_FileErrors(t *testing.T) {
	ci.Parallel(t)

	for name, tc := range map[string]struct{ text, err string }{
		"HCL":           {text: `name = "test"`, err: "Failed to parse the namespace file"},
		"no Namespace":  {text: `Name: "test"`, err: "Name"},
		"empty":         {text: `{}`, err: "the file must have a Namespace field"},
		"unknown field": {text: `Namespace: {Name: "test", Color: "red"}`, err: "Color"},
		"wrong case":    {text: `Namespace: {name: "test"}`, err: "name"},
	} {
		t.Run(name, func(t *testing.T) {
			ui := cli.NewMockUi()
			cmd := &NamespaceApplyCommand{Meta: Meta{Ui: ui}}
			code := cmd.Run([]string{"-address=http://127.0.0.1:1", writeSpec(t, "ns.cue", tc.text)})
			must.One(t, code)
			must.StrContains(t, ui.ErrorWriter.String(), tc.err)
		})
	}
}

// TestNamespaceApplyCommand_Stdin reads the spec from stdin. Nomad 1.6.1
// panicked here, because it called IsDir on the nil FileInfo of "-". The test
// changes os.Stdin, so it does not run in parallel.
func TestNamespaceApplyCommand_Stdin(t *testing.T) {
	srv, client, url := testServer(t, true, nil)
	defer srv.Shutdown()

	in, err := os.Open(writeSpec(t, "ns.cue", `Namespace: Name: "stdin-namespace"`))
	must.NoError(t, err)
	defer func() { must.NoError(t, in.Close()) }()
	oldStdin := os.Stdin
	os.Stdin = in
	t.Cleanup(func() { os.Stdin = oldStdin })

	ui := cli.NewMockUi()
	cmd := &NamespaceApplyCommand{Meta: Meta{Ui: ui}}
	code := cmd.Run([]string{"-address=" + url, "-"})
	must.Zero(t, code, must.Sprint(ui.ErrorWriter.String()))
	_, _, err = client.Namespaces().Info("stdin-namespace", nil)
	must.NoError(t, err)
}

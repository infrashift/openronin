// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
)

// validateConfig writes the configuration text in a new directory and runs
// the command on the directory with the extra arguments.
func validateConfig(t *testing.T, text string, args ...string) (code int, errOut string) {
	t.Helper()
	dir := t.TempDir()
	if text != "" {
		must.NoError(t, os.WriteFile(filepath.Join(dir, "config.cue"), []byte(text), 0o600))
	}
	ui := cli.NewMockUi()
	cmd := &ConfigValidateCommand{Meta: Meta{Ui: ui}}
	code = cmd.Run(append(args, dir))
	return code, ui.ErrorWriter.String()
}

func TestConfigValidateCommand_FailWithEmptyDir(t *testing.T) {
	ci.Parallel(t)
	code, errOut := validateConfig(t, "")
	must.One(t, code)
	must.StrContains(t, errOut, "Must enable a server or a client")
}

func TestConfigValidateCommand_SucceedWithMinimalConfigFile(t *testing.T) {
	ci.Parallel(t)
	code, errOut := validateConfig(t, `
DataDir: "/"
Client: Enabled: true
`)
	must.Zero(t, code, must.Sprint(errOut))
}

func TestConfigValidateCommand_Tags(t *testing.T) {
	ci.Parallel(t)
	text := `
DataDir: string @tag(dir)
Client: Enabled: true
`
	code, errOut := validateConfig(t, text, "-t", "dir=/")
	must.Zero(t, code, must.Sprint(errOut))

	code, errOut = validateConfig(t, text)
	must.One(t, code)
	must.StrContains(t, errOut, "DataDir")
}

func TestConfigValidateCommand_FailOnParseBadConfigFile(t *testing.T) {
	ci.Parallel(t)
	code, errOut := validateConfig(t, `a: b`)
	must.One(t, code)
	must.StrContains(t, errOut, "Error loading the configuration")

	// An HCL file does not load.
	code, errOut = validateConfig(t, "data_dir = \"/\"\nclient {\n  enabled = true\n}\n")
	must.One(t, code)
	must.StrContains(t, errOut, "Error loading the configuration")
}

func TestConfigValidateCommand_FailOnValidateParsableConfigFile(t *testing.T) {
	ci.Parallel(t)
	code, errOut := validateConfig(t, `
DataDir: "../"
Client: Enabled: true
`)
	must.One(t, code)
	must.StrContains(t, errOut, "must be given as an absolute path")
}

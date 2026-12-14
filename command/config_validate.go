// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strings"

	agent "github.com/infrashift/openronin/command/agent"
	flaghelper "github.com/infrashift/openronin/helper/flags"
)

type ConfigValidateCommand struct {
	Meta
}

func (c *ConfigValidateCommand) Help() string {
	helpText := `
Usage: ronin config validate [-t key=value ...] <config_path> [<config_path...>]

  Validates a set of agent configuration files, without an agent. A path is
  a CUE or JSON file, or a directory. In a directory, the command reads the
  files with the extension .cue or .json in name order.

  The command unifies the files as the agent does. Two files that give
  different values to one field are an error. A partial configuration
  fails, because the command does the full agent validation. The command
  does not need an ACL token.

  Returns 0 if the configuration is valid, or 1 if there are problems.

Options:

  -t <key>=<value>
    Sets the value of a field with the attribute @tag(key) in a file, as
    the agent option -t does.
`

	return strings.TrimSpace(helpText)
}

func (c *ConfigValidateCommand) Synopsis() string {
	return "Validate config files/directories"
}

func (c *ConfigValidateCommand) Name() string { return "config validate" }

func (c *ConfigValidateCommand) Run(args []string) int {
	var tags []string
	flags := c.Meta.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.Var((*flaghelper.StringFlag)(&tags), "t", "")
	if err := flags.Parse(args); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}

	configPath := flags.Args()
	if len(configPath) < 1 {
		c.Ui.Error("Must specify at least one config file or directory")
		return 1
	}

	config, err := agent.LoadConfig(configPath, tags, agent.DefaultConfig())
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error loading the configuration: %s", err))
		return 1
	}
	cmd := agent.Command{Ui: c.Ui}
	if !cmd.IsValidConfig(config) {
		c.Ui.Error("Configuration is invalid")
		return 1
	}

	c.Ui.Output("Configuration is valid!")
	return 0
}

// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strings"

	"github.com/mitchellh/cli"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/command/asset"
)

// DefaultAdmissionPolicyInitName is the name of the example admission policy
// file when "ronin admission policy init" gets no file name (ADR-0044).
const DefaultAdmissionPolicyInitName = "admission-policy.cue"

// AdmissionCommand is the group of the admission commands.
type AdmissionCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionCommand) Help() string {
	helpText := `
Usage: ronin admission <subcommand> [options] [args]

  This command groups subcommands for the admission of jobs. An admission
  policy is a CUE text that each job of its namespaces must obey when a user
  registers or plans the job.

  Create or change a policy:

      $ ronin admission policy apply admission-policy.cue

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionCommand) Synopsis() string { return "Interact with job admission" }

// Name returns the name of the command.
func (c *AdmissionCommand) Name() string { return "admission" }

// Run shows the help.
func (c *AdmissionCommand) Run(_ []string) int { return cli.RunResultHelp }

// AdmissionPolicyCommand is the group of the admission policy commands.
type AdmissionPolicyCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyCommand) Help() string {
	helpText := `
Usage: ronin admission policy <subcommand> [options] [args]

  This command groups subcommands for the admission policies. Each command
  needs a management token if ACLs are enabled.

  Write an example policy file:

      $ ronin admission policy init

  Create or change a policy:

      $ ronin admission policy apply admission-policy.cue

  List the policies:

      $ ronin admission policy list

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyCommand) Synopsis() string { return "Interact with admission policies" }

// Name returns the name of the command.
func (c *AdmissionPolicyCommand) Name() string { return "admission policy" }

// Run shows the help.
func (c *AdmissionPolicyCommand) Run(_ []string) int { return cli.RunResultHelp }

// AdmissionPolicyApplyCommand creates or changes an admission policy.
type AdmissionPolicyApplyCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyApplyCommand) Help() string {
	helpText := `
Usage: ronin admission policy apply [options] <input>

  Apply creates or changes an admission policy. The input is the path of a
  CUE or JSON file with a top-level "AdmissionPolicy" field, or "-" for
  stdin. The servers compile the CUE text of the policy and refuse a text
  with an error.

  If ACLs are enabled, this command needs a management token.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyApplyCommand) Synopsis() string {
	return "Create or change an admission policy"
}

// Name returns the name of the command.
func (c *AdmissionPolicyApplyCommand) Name() string { return "admission policy apply" }

// AutocompleteFlags returns the flags.
func (c *AdmissionPolicyApplyCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts the policy file.
func (c *AdmissionPolicyApplyCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictOr(complete.PredictFiles("*.cue"), complete.PredictFiles("*.json"))
}

// Run reads the policy file and writes the policy.
func (c *AdmissionPolicyApplyCommand) Run(args []string) int {
	client, arg, code := clientAndOneArg(&c.Meta, c, args, "<input>")
	if client == nil {
		return code
	}
	policy, err := readAdmissionPolicy(arg)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if _, err := client.AdmissionPolicies().Register(policy, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error applying admission policy: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully applied admission policy %q!", policy.Name))
	return 0
}

// readAdmissionPolicy reads the CUE or JSON policy file at path, or stdin
// when path is "-".
func readAdmissionPolicy(path string) (*api.AdmissionPolicy, error) {
	var spec struct {
		AdmissionPolicy *api.AdmissionPolicy
	}
	if err := decodeSpecFile(path, "admission policy", &spec); err != nil {
		return nil, err
	}
	if spec.AdmissionPolicy == nil {
		return nil, fmt.Errorf("%s: the file must have an AdmissionPolicy field", path)
	}
	return spec.AdmissionPolicy, nil
}

// AdmissionPolicyDeleteCommand deletes an admission policy.
type AdmissionPolicyDeleteCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyDeleteCommand) Help() string {
	helpText := `
Usage: ronin admission policy delete [options] <name>

  Delete deletes an admission policy. If ACLs are enabled, this command
  needs a management token.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyDeleteCommand) Synopsis() string { return "Delete an admission policy" }

// Name returns the name of the command.
func (c *AdmissionPolicyDeleteCommand) Name() string { return "admission policy delete" }

// AutocompleteFlags returns the flags.
func (c *AdmissionPolicyDeleteCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *AdmissionPolicyDeleteCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run deletes the policy.
func (c *AdmissionPolicyDeleteCommand) Run(args []string) int {
	client, name, code := clientAndOneArg(&c.Meta, c, args, "<name>")
	if client == nil {
		return code
	}
	if _, err := client.AdmissionPolicies().Delete(name, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error deleting admission policy: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully deleted admission policy %q!", name))
	return 0
}

// AdmissionPolicyListCommand lists the admission policies.
type AdmissionPolicyListCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyListCommand) Help() string {
	helpText := `
Usage: ronin admission policy list [options]

  List lists the admission policies. If ACLs are enabled, this command
  needs a management token.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace) + `

List Options:

  -json
    Output the policies in JSON format.

  -t
    Format and display the policies with a Go template.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyListCommand) Synopsis() string { return "List the admission policies" }

// Name returns the name of the command.
func (c *AdmissionPolicyListCommand) Name() string { return "admission policy list" }

// AutocompleteFlags returns the flags.
func (c *AdmissionPolicyListCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{flagJSON: complete.PredictNothing, flagTemplate: complete.PredictAnything})
}

// AutocompleteArgs predicts nothing.
func (c *AdmissionPolicyListCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run lists the policies.
func (c *AdmissionPolicyListCommand) Run(args []string) int {
	var asJSON bool
	var tmpl string
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.BoolVar(&asJSON, "json", false, "")
	flags.StringVar(&tmpl, "t", "", "")
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) != 0 {
		c.Ui.Error("This command takes no arguments")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	client, err := c.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}
	policies, _, err := client.AdmissionPolicies().List(nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error listing admission policies: %s", err))
		return 1
	}
	if asJSON || tmpl != "" {
		out, err := Format(asJSON, tmpl, policies)
		if err != nil {
			c.Ui.Error(err.Error())
			return 1
		}
		c.Ui.Output(out)
		return 0
	}
	c.Ui.Output(formatAdmissionPolicies(policies))
	return 0
}

// formatAdmissionPolicies returns a table of the policies.
func formatAdmissionPolicies(policies []*api.AdmissionPolicy) string {
	if len(policies) == 0 {
		return "No admission policies found"
	}
	rows := make([]string, 0, len(policies)+1)
	rows = append(rows, "Name|Level|Namespaces|Description")
	for _, p := range policies {
		rows = append(rows, strings.Join([]string{
			p.Name, p.EnforcementLevel, strings.Join(p.Namespaces, ","), p.Description,
		}, "|"))
	}
	return formatList(rows)
}

// AdmissionPolicyInspectCommand prints an admission policy as JSON.
type AdmissionPolicyInspectCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyInspectCommand) Help() string {
	helpText := `
Usage: ronin admission policy inspect [options] <name>

  Inspect prints the admission policy as JSON. If ACLs are enabled, this
  command needs a management token.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyInspectCommand) Synopsis() string {
	return "Print an admission policy as JSON"
}

// Name returns the name of the command.
func (c *AdmissionPolicyInspectCommand) Name() string { return "admission policy inspect" }

// AutocompleteFlags returns the flags.
func (c *AdmissionPolicyInspectCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *AdmissionPolicyInspectCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run prints the policy.
func (c *AdmissionPolicyInspectCommand) Run(args []string) int {
	client, name, code := clientAndOneArg(&c.Meta, c, args, "<name>")
	if client == nil {
		return code
	}
	policy, _, err := client.AdmissionPolicies().Info(name, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading admission policy: %s", err))
		return 1
	}
	out, err := Format(true, "", policy)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	c.Ui.Output(out)
	return 0
}

// AdmissionPolicyInitCommand writes an example admission policy.
type AdmissionPolicyInitCommand struct {
	Meta
}

// Help returns the help text.
func (c *AdmissionPolicyInitCommand) Help() string {
	helpText := `
Usage: ronin admission policy init [options] [<filename>]

  Init writes an example admission policy. The file is CUE. When no file
  name is given, the command writes "admission-policy.cue".

Init Options:

  -quiet
    Do not print the success message.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *AdmissionPolicyInitCommand) Synopsis() string {
	return "Create an example admission policy file"
}

// Name returns the name of the command.
func (c *AdmissionPolicyInitCommand) Name() string { return "admission policy init" }

// AutocompleteFlags returns the flags.
func (c *AdmissionPolicyInitCommand) AutocompleteFlags() complete.Flags {
	return complete.Flags{flagQuiet: complete.PredictNothing}
}

// AutocompleteArgs predicts nothing.
func (c *AdmissionPolicyInitCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run writes the example file.
func (c *AdmissionPolicyInitCommand) Run(args []string) int {
	var quiet bool
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.BoolVar(&quiet, "quiet", false, "")
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) > 1 {
		c.Ui.Error("This command takes no arguments or one: <filename>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	fileName := DefaultAdmissionPolicyInitName
	if len(flags.Args()) == 1 {
		fileName = flags.Args()[0]
	}
	if err := writeExampleFile(fileName, asset.AdmissionPolicy); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if !quiet {
		c.Ui.Output(fmt.Sprintf("Example admission policy written to %s", fileName))
	}
	return 0
}

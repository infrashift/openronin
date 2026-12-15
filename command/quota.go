// SPDX-License-Identifier: MPL-2.0

package command

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/mitchellh/cli"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/command/asset"
)

// DefaultQuotaInitName is the name of the example quota spec file when
// "ronin quota init" gets no file name (ADR-0043).
const DefaultQuotaInitName = "quota.cue"

// The names of the flags of the fork commands. The shell uses them to
// complete a command line.
const (
	flagJSON     = "-json"
	flagTemplate = "-t"
	flagQuiet    = "-quiet"
)

// exampleFileMode is the file mode of an example file of an init command.
const exampleFileMode = 0o600

// QuotaCommand is the group of the quota commands.
type QuotaCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaCommand) Help() string {
	helpText := `
Usage: ronin quota <subcommand> [options] [args]

  This command groups subcommands for the resource quotas. A quota limits
  the CPU, the cores and the memory of the allocations of the namespaces
  that name it in their Quota field.

  Create or change a quota:

      $ ronin quota apply quota.cue

  Show the usage of a quota:

      $ ronin quota status <name>

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaCommand) Synopsis() string { return "Interact with resource quotas" }

// Name returns the name of the command.
func (c *QuotaCommand) Name() string { return "quota" }

// Run shows the help.
func (c *QuotaCommand) Run(_ []string) int { return cli.RunResultHelp }

// QuotaApplyCommand creates or changes a quota spec.
type QuotaApplyCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaApplyCommand) Help() string {
	helpText := `
Usage: ronin quota apply [options] <input>

  Apply creates or changes a quota. The input is the path of a CUE or JSON
  file with a top-level "Quota" field, or "-" for stdin.

  If ACLs are enabled, this command needs the "write" level of the quota
  ACL capability. In federated clusters, the quota is created in the
  authoritative region and copied to the other regions.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaApplyCommand) Synopsis() string { return "Create or change a quota" }

// Name returns the name of the command.
func (c *QuotaApplyCommand) Name() string { return "quota apply" }

// AutocompleteFlags returns the flags.
func (c *QuotaApplyCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts the spec file.
func (c *QuotaApplyCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictOr(complete.PredictFiles("*.cue"), complete.PredictFiles("*.json"))
}

// Run reads the spec file and writes the quota.
func (c *QuotaApplyCommand) Run(args []string) int {
	client, arg, code := clientAndOneArg(&c.Meta, c, args, "<input>")
	if client == nil {
		return code
	}
	spec, err := readQuotaSpec(arg)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if _, err := client.Quotas().Register(spec, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error applying quota: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully applied quota %q!", spec.Name))
	return 0
}

// readQuotaSpec reads the CUE or JSON quota spec file at path, or stdin
// when path is "-".
func readQuotaSpec(path string) (*api.QuotaSpec, error) {
	var spec struct {
		Quota *api.QuotaSpec
	}
	if err := decodeSpecFile(path, "quota", &spec); err != nil {
		return nil, err
	}
	if spec.Quota == nil {
		return nil, fmt.Errorf("%s: the file must have a Quota field", path)
	}
	return spec.Quota, nil
}

// helpedCommand is a command with a name and a help text.
type helpedCommand interface {
	NamedCommand
	Help() string
}

// clientAndOneArg parses the flags of a command with one argument. It
// returns a nil client and the exit code on an error.
func clientAndOneArg(m *Meta, cmd helpedCommand, args []string, argName string) (client *api.Client, arg string, code int) {
	flags := m.FlagSet(cmd.Name(), FlagSetClient)
	flags.Usage = func() { m.Ui.Output(cmd.Help()) }
	if err := flags.Parse(args); err != nil {
		return nil, "", 1
	}
	if len(flags.Args()) != 1 {
		m.Ui.Error("This command takes one argument: " + argName)
		m.Ui.Error(commandErrorText(cmd))
		return nil, "", 1
	}
	client, err := m.Client()
	if err != nil {
		m.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return nil, "", 1
	}
	return client, flags.Args()[0], 0
}

// QuotaDeleteCommand deletes a quota spec.
type QuotaDeleteCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaDeleteCommand) Help() string {
	helpText := `
Usage: ronin quota delete [options] <name>

  Delete deletes a quota. The servers refuse to delete a quota that a
  namespace names.

  If ACLs are enabled, this command needs the "write" level of the quota
  ACL capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaDeleteCommand) Synopsis() string { return "Delete a quota" }

// Name returns the name of the command.
func (c *QuotaDeleteCommand) Name() string { return "quota delete" }

// AutocompleteFlags returns the flags.
func (c *QuotaDeleteCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *QuotaDeleteCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run deletes the quota.
func (c *QuotaDeleteCommand) Run(args []string) int {
	client, name, code := clientAndOneArg(&c.Meta, c, args, "<name>")
	if client == nil {
		return code
	}
	if _, err := client.Quotas().Delete(name, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error deleting quota: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully deleted quota %q!", name))
	return 0
}

// QuotaListCommand lists the quota specs.
type QuotaListCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaListCommand) Help() string {
	helpText := `
Usage: ronin quota list [options]

  List lists the quotas.

  If ACLs are enabled, this command needs the "read" level of the quota
  ACL capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace) + `

List Options:

  -json
    Output the quotas in JSON format.

  -t
    Format and display the quotas with a Go template.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaListCommand) Synopsis() string { return "List the quotas" }

// Name returns the name of the command.
func (c *QuotaListCommand) Name() string { return "quota list" }

// AutocompleteFlags returns the flags.
func (c *QuotaListCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{flagJSON: complete.PredictNothing, flagTemplate: complete.PredictAnything})
}

// AutocompleteArgs predicts nothing.
func (c *QuotaListCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run lists the quotas.
func (c *QuotaListCommand) Run(args []string) int {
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
	specs, _, err := client.Quotas().List(nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error listing quotas: %s", err))
		return 1
	}
	if asJSON || tmpl != "" {
		out, err := Format(asJSON, tmpl, specs)
		if err != nil {
			c.Ui.Error(err.Error())
			return 1
		}
		c.Ui.Output(out)
		return 0
	}
	if len(specs) == 0 {
		c.Ui.Output("No quotas found")
		return 0
	}
	rows := make([]string, 0, len(specs)+1)
	rows = append(rows, "Name|Description")
	for _, spec := range specs {
		rows = append(rows, spec.Name+"|"+spec.Description)
	}
	c.Ui.Output(formatList(rows))
	return 0
}

// QuotaInspectCommand prints a quota spec as JSON.
type QuotaInspectCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaInspectCommand) Help() string {
	helpText := `
Usage: ronin quota inspect [options] <name>

  Inspect prints the quota spec as JSON.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaInspectCommand) Synopsis() string { return "Print a quota spec as JSON" }

// Name returns the name of the command.
func (c *QuotaInspectCommand) Name() string { return "quota inspect" }

// AutocompleteFlags returns the flags.
func (c *QuotaInspectCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *QuotaInspectCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run prints the quota.
func (c *QuotaInspectCommand) Run(args []string) int {
	client, name, code := clientAndOneArg(&c.Meta, c, args, "<name>")
	if client == nil {
		return code
	}
	spec, _, err := client.Quotas().Info(name, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading quota: %s", err))
		return 1
	}
	out, err := Format(true, "", spec)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	c.Ui.Output(out)
	return 0
}

// QuotaStatusCommand prints a quota spec and its usage.
type QuotaStatusCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaStatusCommand) Help() string {
	helpText := `
Usage: ronin quota status [options] <name>

  Status prints the quota, its namespaces, and the usage and the limit of
  each dimension in this region.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaStatusCommand) Synopsis() string { return "Show the usage of a quota" }

// Name returns the name of the command.
func (c *QuotaStatusCommand) Name() string { return "quota status" }

// AutocompleteFlags returns the flags.
func (c *QuotaStatusCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *QuotaStatusCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run prints the quota and its usage.
func (c *QuotaStatusCommand) Run(args []string) int {
	client, name, code := clientAndOneArg(&c.Meta, c, args, "<name>")
	if client == nil {
		return code
	}
	spec, _, err := client.Quotas().Info(name, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading quota: %s", err))
		return 1
	}
	usage, _, err := client.Quotas().Usage(name, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading quota usage: %s", err))
		return 1
	}
	c.Ui.Output(formatKV([]string{
		"Name|" + spec.Name,
		"Description|" + spec.Description,
		"Namespaces|" + strings.Join(usage.Namespaces, ", "),
	}))
	c.Ui.Output(c.Colorize().Color("\n[bold]Usage[reset]"))
	c.Ui.Output(formatList(quotaUsageRows(usage)))
	return 0
}

// quotaUsageRows returns a table row for each dimension of the usage.
func quotaUsageRows(usage *api.QuotaUsage) []string {
	return []string{
		"Dimension|Used|Limit",
		"CPU (MHz)|" + strconv.FormatInt(usage.Used.CPU, 10) + "|" + quotaLimitText(usage.Limit.CPU),
		"Cores|" + strconv.FormatInt(usage.Used.Cores, 10) + "|" + quotaLimitText(usage.Limit.Cores),
		"Memory (MB)|" + strconv.FormatInt(usage.Used.MemoryMB, 10) + "|" + quotaLimitText(usage.Limit.MemoryMB),
		"Memory Max (MB)|" + strconv.FormatInt(usage.Used.MemoryMaxMB, 10) + "|" + quotaLimitText(usage.Limit.MemoryMaxMB),
	}
}

// quotaLimitText returns the text of a limit value.
func quotaLimitText(limit int64) string {
	switch {
	case limit == 0:
		return "no limit"
	case limit < 0:
		return "none permitted"
	default:
		return strconv.FormatInt(limit, 10)
	}
}

// QuotaInitCommand writes an example quota spec.
type QuotaInitCommand struct {
	Meta
}

// Help returns the help text.
func (c *QuotaInitCommand) Help() string {
	helpText := `
Usage: ronin quota init [options] [<filename>]

  Init writes an example quota spec. The file is CUE. When no file name is
  given, the command writes "quota.cue".

Init Options:

  -quiet
    Do not print the success message.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *QuotaInitCommand) Synopsis() string { return "Create an example quota spec file" }

// Name returns the name of the command.
func (c *QuotaInitCommand) Name() string { return "quota init" }

// AutocompleteFlags returns the flags.
func (c *QuotaInitCommand) AutocompleteFlags() complete.Flags {
	return complete.Flags{flagQuiet: complete.PredictNothing}
}

// AutocompleteArgs predicts nothing.
func (c *QuotaInitCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run writes the example file.
func (c *QuotaInitCommand) Run(args []string) int {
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
	fileName := DefaultQuotaInitName
	if len(flags.Args()) == 1 {
		fileName = flags.Args()[0]
	}
	if err := writeExampleFile(fileName, asset.QuotaSpec); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if !quiet {
		c.Ui.Output(fmt.Sprintf("Example quota specification written to %s", fileName))
	}
	return 0
}

// writeExampleFile writes the text to a new file. It refuses to replace a
// file.
func writeExampleFile(fileName, text string) error {
	if _, err := os.Stat(fileName); err == nil {
		return fmt.Errorf("File %q already exists", fileName) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("Failed to stat %q: %w", fileName, err) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	}
	if err := os.WriteFile(fileName, []byte(text), exampleFileMode); err != nil {
		return fmt.Errorf("Failed to write %q: %w", fileName, err) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	}
	return nil
}

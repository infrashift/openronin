// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strings"

	"github.com/mitchellh/cli"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
)

// VolumeClaimCommand is the group of the claim commands.
type VolumeClaimCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeClaimCommand) Help() string {
	helpText := `
Usage: ronin volume claim <subcommand> [options] [args]

  This command groups subcommands for the sticky claims. A claim binds a
  volume request with Sticky to one dynamic host volume, so a new allocation
  gets the same data.

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeClaimCommand) Synopsis() string { return "Interact with sticky volume claims" }

// Name returns the name of the command.
func (c *VolumeClaimCommand) Name() string { return "volume claim" }

// Run shows the help.
func (c *VolumeClaimCommand) Run(_ []string) int { return cli.RunResultHelp }

// VolumeClaimListCommand lists the claims.
type VolumeClaimListCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeClaimListCommand) Help() string {
	helpText := `
Usage: ronin volume claim list [options]

  List lists the sticky claims of the namespace, with their full IDs.

  If ACLs are enabled, this command needs the "host-volume-read" capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault) + `

List Options:

  -job <id>
    List only the claims of this job.

  -volume <id>
    List only the claims on the volume with this full ID.

  -json
    Output the claims in JSON format.

  -t
    Format and display the claims with a Go template.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeClaimListCommand) Synopsis() string { return "List the sticky volume claims" }

// Name returns the name of the command.
func (c *VolumeClaimListCommand) Name() string { return "volume claim list" }

// AutocompleteFlags returns the flags.
func (c *VolumeClaimListCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient), complete.Flags{
		flagJob:      complete.PredictAnything,
		"-volume":    complete.PredictAnything,
		flagJSON:     complete.PredictNothing,
		flagTemplate: complete.PredictAnything,
	})
}

// AutocompleteArgs predicts nothing.
func (c *VolumeClaimListCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run lists the claims.
func (c *VolumeClaimListCommand) Run(args []string) int {
	var opts api.HostVolumeClaimListOptions
	var asJSON bool
	var tmpl string
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.StringVar(&opts.JobID, "job", "", "")
	flags.StringVar(&opts.VolumeID, "volume", "", "")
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
	claims, _, err := client.HostVolumes().ListClaims(opts, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error listing volume claims: %s", err))
		return 1
	}
	if asJSON || tmpl != "" {
		out, err := Format(asJSON, tmpl, claims)
		if err != nil {
			c.Ui.Error(err.Error())
			return 1
		}
		c.Ui.Output(out)
		return 0
	}
	if len(claims) == 0 {
		c.Ui.Output("No volume claims found")
		return 0
	}
	c.Ui.Output(formatList(volumeClaimRows(claims, fullId)))
	return 0
}

// VolumeClaimDeleteCommand deletes a claim.
type VolumeClaimDeleteCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeClaimDeleteCommand) Help() string {
	helpText := `
Usage: ronin volume claim delete [options] <id>

  Delete deletes a sticky claim. The volume and its data stay. The next
  allocation of the job can get a different volume, without the old data.

  If ACLs are enabled, this command needs the "host-volume-delete"
  capability for the namespace of the claim.

General Options:

  ` + generalOptionsUsage(usageOptsDefault)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeClaimDeleteCommand) Synopsis() string { return "Delete a sticky volume claim" }

// Name returns the name of the command.
func (c *VolumeClaimDeleteCommand) Name() string { return "volume claim delete" }

// AutocompleteFlags returns the flags.
func (c *VolumeClaimDeleteCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *VolumeClaimDeleteCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run deletes the claim.
func (c *VolumeClaimDeleteCommand) Run(args []string) int {
	client, id, code := clientAndOneArg(&c.Meta, c, args, "<id>")
	if client == nil {
		return code
	}
	if _, err := client.HostVolumes().DeleteClaim(id, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error deleting volume claim: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully deleted volume claim %q!", id))
	return 0
}

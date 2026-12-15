// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mitchellh/cli"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
)

// The length of a short ID in the claim list.
const rbdShortIDLength = 8

// The flag names of the claim list.
const (
	flagRBDVolume   = "-volume"
	flagRBDOrphaned = "-orphaned"
	flagRBDVerbose  = "-verbose"
)

// OperatorRBDCommand is the group of the RBD operator commands.
type OperatorRBDCommand struct {
	Meta
}

// Help returns the help text.
func (c *OperatorRBDCommand) Help() string {
	helpText := `
Usage: ronin operator rbd <subcommand> [options] [args]

  This command groups subcommands for the claims of Ceph RBD volumes. A claim
  stays until the client unmaps the image. When the allocation of a claim is
  gone, no client can release the claim, and the next allocation on the image
  waits. Fence such a claim to free the image (ADR-0045).

  List the claims that no client can release:

      $ ronin operator rbd claims -orphaned

  Fence an orphaned claim:

      $ ronin operator rbd fence 'rbd/pg-data[0]' <alloc ID>

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *OperatorRBDCommand) Synopsis() string { return "Interact with Ceph RBD claims" }

// Name returns the name of the command.
func (c *OperatorRBDCommand) Name() string { return "operator rbd" }

// Run shows the help.
func (c *OperatorRBDCommand) Run(_ []string) int { return cli.RunResultHelp }

// OperatorRBDClaimsCommand lists the RBD claims.
type OperatorRBDClaimsCommand struct {
	Meta
}

// Help returns the help text.
func (c *OperatorRBDClaimsCommand) Help() string {
	helpText := `
Usage: ronin operator rbd claims [options]

  Claims lists the claims of the Ceph RBD volumes, with the status of the
  allocation and the node of each claim. A claim is orphaned when its
  allocation does not exist, or when the allocation is terminal and its node
  is down or does not exist. Fence an orphaned claim with
  "ronin operator rbd fence".

  If ACLs are enabled, this command needs the "read" level of the operator
  ACL capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace) + `

Claims Options:

  -volume <prefix>
    Show only the claims of the volumes with an ID that starts with the
    prefix. A volume ID is "<pool>/<image>".

  -orphaned
    Show only the orphaned claims.

  -verbose
    Show the full allocation and node IDs.

  -json
    Output the claims in JSON format.

  -t
    Format and display the claims with a Go template.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *OperatorRBDClaimsCommand) Synopsis() string { return "List the Ceph RBD claims" }

// Name returns the name of the command.
func (c *OperatorRBDClaimsCommand) Name() string { return "operator rbd claims" }

// AutocompleteFlags returns the flags.
func (c *OperatorRBDClaimsCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{
			flagRBDVolume:   complete.PredictAnything,
			flagRBDOrphaned: complete.PredictNothing,
			flagRBDVerbose:  complete.PredictNothing,
			flagJSON:        complete.PredictNothing,
			flagTemplate:    complete.PredictAnything,
		})
}

// AutocompleteArgs predicts nothing.
func (c *OperatorRBDClaimsCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run lists the claims.
func (c *OperatorRBDClaimsCommand) Run(args []string) int {
	var volume, tmpl string
	var orphaned, verbose, asJSON bool
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.StringVar(&volume, "volume", "", "")
	flags.BoolVar(&orphaned, "orphaned", false, "")
	flags.BoolVar(&verbose, "verbose", false, "")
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
	claims, _, err := client.Operator().RBDClaims(volume, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error listing RBD claims: %s", err))
		return 1
	}
	if orphaned {
		claims = orphanedRBDClaims(claims)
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
		c.Ui.Output("No RBD claims found")
		return 0
	}
	c.Ui.Output(formatList(rbdClaimRows(claims, verbose)))
	return 0
}

// orphanedRBDClaims returns the orphaned claims of the list.
func orphanedRBDClaims(claims []*api.RBDClaimStub) []*api.RBDClaimStub {
	out := make([]*api.RBDClaimStub, 0, len(claims))
	for _, claim := range claims {
		if claim.Orphaned {
			out = append(out, claim)
		}
	}
	return out
}

// rbdClaimRows returns the table rows of the claims. The table shows
// "<none>" for the status of an allocation or a node that does not exist.
func rbdClaimRows(claims []*api.RBDClaimStub, verbose bool) []string {
	length := rbdShortIDLength
	if verbose {
		length = fullId
	}
	rows := make([]string, 0, len(claims)+1)
	rows = append(rows, "Volume|Alloc ID|Node ID|Mode|Alloc Status|Node Status|Lost|Orphaned")
	for _, claim := range claims {
		mode := "write"
		if claim.ReadOnly {
			mode = "read"
		}
		rows = append(rows, strings.Join([]string{
			claim.VolumeID,
			limit(claim.AllocID, length),
			limit(claim.NodeID, length),
			mode,
			claim.AllocStatus,
			claim.NodeStatus,
			strconv.FormatBool(claim.Lost),
			strconv.FormatBool(claim.Orphaned),
		}, "|"))
	}
	return rows
}

// OperatorRBDFenceCommand marks an orphaned RBD claim lost.
type OperatorRBDFenceCommand struct {
	Meta
}

// Help returns the help text.
func (c *OperatorRBDFenceCommand) Help() string {
	helpText := `
Usage: ronin operator rbd fence [options] <volume> <alloc ID>

  Fence marks an orphaned claim of a Ceph RBD volume lost (ADR-0045). Give the
  volume ID ("<pool>/<image>") and the full allocation ID, as
  "ronin operator rbd claims -orphaned -verbose" shows them.

  A lost claim does not stop a new allocation. The client of the next
  allocation on the image breaks each lock on the image. With the default
  Ceph setting, this adds the old Ceph client to the blocklist. Then the
  client maps the image and deletes the lost claim.

  The servers refuse a claim that a client can still release: an allocation
  that runs, or an allocation that stopped on a node that is not down.

  If ACLs are enabled, this command needs the "write" level of the operator
  ACL capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace)
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *OperatorRBDFenceCommand) Synopsis() string { return "Fence an orphaned Ceph RBD claim" }

// Name returns the name of the command.
func (c *OperatorRBDFenceCommand) Name() string { return "operator rbd fence" }

// AutocompleteFlags returns the flags.
func (c *OperatorRBDFenceCommand) AutocompleteFlags() complete.Flags {
	return c.Meta.AutocompleteFlags(FlagSetClient)
}

// AutocompleteArgs predicts nothing.
func (c *OperatorRBDFenceCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

// Run fences the claim.
func (c *OperatorRBDFenceCommand) Run(args []string) int {
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) != 2 {
		c.Ui.Error("This command takes two arguments: <volume> <alloc ID>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	key := api.RBDClaimKey{VolumeID: flags.Arg(0), AllocID: flags.Arg(1)}
	client, err := c.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}
	if _, err := client.Operator().RBDClaimFence([]api.RBDClaimKey{key}, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error fencing the RBD claim: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf(
		"Claim of allocation %q on %q is lost. The next allocation on the image fences the old Ceph client.",
		key.AllocID, key.VolumeID))
	return 0
}

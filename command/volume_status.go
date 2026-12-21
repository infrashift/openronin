// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
)

// VolumeStatusCommand lists the volumes or shows one volume.
type VolumeStatusCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeStatusCommand) Help() string {
	helpText := `
Usage: ronin volume status [options] [<id>]

  Status lists the dynamic host volumes of the namespace. With an ID, or the
  start of an ID, it shows one volume, its allocations and its sticky claims.

  If ACLs are enabled, this command needs the "host-volume-read" capability.

General Options:

  ` + generalOptionsUsage(usageOptsDefault) + `

Status Options:

  -node <id>
    List only the volumes of the node with this full ID.

  -name <name>
    List only the volumes with this name.

  -verbose
    Print full IDs.

  -json
    Output the volumes in JSON format.

  -t
    Format and display the volumes with a Go template.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeStatusCommand) Synopsis() string { return "List the volumes or show one volume" }

// Name returns the name of the command.
func (c *VolumeStatusCommand) Name() string { return "volume status" }

// AutocompleteFlags returns the flags.
func (c *VolumeStatusCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient), complete.Flags{
		flagNode:     complete.PredictAnything,
		flagName:     complete.PredictAnything,
		flagVerbose:  complete.PredictNothing,
		flagJSON:     complete.PredictNothing,
		flagTemplate: complete.PredictAnything,
	})
}

// AutocompleteArgs predicts nothing.
func (c *VolumeStatusCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run lists the volumes or shows one volume.
func (c *VolumeStatusCommand) Run(args []string) int {
	var opts api.HostVolumeListOptions
	var asJSON, verbose bool
	var tmpl string
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.StringVar(&opts.NodeID, "node", "", "")
	flags.StringVar(&opts.Name, "name", "", "")
	flags.BoolVar(&verbose, "verbose", false, "")
	flags.BoolVar(&asJSON, "json", false, "")
	flags.StringVar(&tmpl, "t", "", "")
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) > 1 {
		c.Ui.Error("This command takes no arguments or one: <id>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	client, err := c.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}
	view := volumeView{asJSON: asJSON, tmpl: tmpl, length: shortId}
	if verbose {
		view.length = fullId
	}
	if len(flags.Args()) == 1 {
		return c.showOne(client, opts, flags.Args()[0], view)
	}
	vols, _, err := client.HostVolumes().List(opts, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading volumes: %s", err))
		return 1
	}
	switch {
	case view.formatted():
		return c.printFormatted(view, vols)
	case len(vols) == 0:
		c.Ui.Output("No volumes found")
	default:
		c.Ui.Output(formatList(volumeRows(vols, view.length)))
	}
	return 0
}

// volumeView tells how to print the volumes.
type volumeView struct {
	asJSON bool
	tmpl   string
	length int
}

// formatted tells if the output is JSON or a Go template.
func (v volumeView) formatted() bool { return v.asJSON || v.tmpl != "" }

// printFormatted prints data as JSON or with the Go template.
func (c *VolumeStatusCommand) printFormatted(view volumeView, data any) int {
	out, err := Format(view.asJSON, view.tmpl, data)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	c.Ui.Output(out)
	return 0
}

// showOne prints the volume with the prefix. The ID does not depend on the
// namespace. The servers return only the volumes that the token can read.
func (c *VolumeStatusCommand) showOne(client *api.Client, opts api.HostVolumeListOptions, prefix string, view volumeView) int {
	vols, _, err := client.HostVolumes().List(opts, &api.QueryOptions{Prefix: prefix, Namespace: api.AllNamespacesNamespace})
	switch {
	case err != nil:
		c.Ui.Error(fmt.Sprintf("Error reading volumes: %s", err))
		return 1
	case len(vols) != 1:
		return c.notOne(prefix, vols)
	case view.formatted():
		return c.printFormatted(view, vols[0])
	}
	return c.showVolume(client, vols[0], view.length)
}

// notOne prints the error for a prefix that does not give one volume.
func (c *VolumeStatusCommand) notOne(prefix string, vols []*api.HostVolume) int {
	if len(vols) == 0 {
		c.Ui.Error(fmt.Sprintf("No volume(s) with prefix or id %q found", prefix))
		return 1
	}
	c.Ui.Error(fmt.Sprintf("Prefix matched multiple volumes\n\n%s", formatList(volumeRows(vols, fullId))))
	return 1
}

// showVolume prints one volume, its allocations and its claims.
func (c *VolumeStatusCommand) showVolume(client *api.Client, vol *api.HostVolume, length int) int {
	claims, _, err := client.HostVolumes().ListClaims(
		api.HostVolumeClaimListOptions{VolumeID: vol.ID}, &api.QueryOptions{Namespace: vol.Namespace})
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error reading volume claims: %s", err))
		return 1
	}
	rows := []string{
		"ID|" + vol.ID,
		"Name|" + vol.Name,
		"Namespace|" + vol.Namespace,
		"State|" + vol.State,
		"Node ID|" + vol.NodeID,
		"Backend|" + vol.Backend,
		"Access Mode|" + vol.AccessMode,
	}
	if vol.Path != "" {
		rows = append(rows, "Path|"+vol.Path)
	}
	if vol.SizeMB > 0 {
		rows = append(rows, "Size (MB)|"+strconv.FormatInt(vol.SizeMB, 10), "File System|"+vol.FSType)
	}
	rows = append(rows, "Created|"+formatUnixNanoTime(vol.CreateTime))
	c.Ui.Output(formatKV(rows))

	c.Ui.Output(c.Colorize().Color("\n[bold]Allocations[reset]"))
	if len(vol.AllocIDs) == 0 {
		c.Ui.Output("No allocations use the volume")
	}
	for _, id := range vol.AllocIDs {
		c.Ui.Output(limit(id, length))
	}
	if len(claims) > 0 {
		c.Ui.Output(c.Colorize().Color("\n[bold]Sticky Claims[reset]"))
		c.Ui.Output(formatList(volumeClaimRows(claims, length)))
	}
	return 0
}

// volumeRows returns the rows of the volume table.
func volumeRows(vols []*api.HostVolume, length int) []string {
	rows := make([]string, 0, len(vols)+1)
	rows = append(rows, "ID|Name|Namespace|Node ID|Backend|Access Mode|State")
	for _, vol := range vols {
		rows = append(rows, strings.Join([]string{
			limit(vol.ID, length), vol.Name, vol.Namespace, limit(vol.NodeID, length), vol.Backend, vol.AccessMode, vol.State,
		}, "|"))
	}
	return rows
}

// volumeClaimRows returns the rows of the claim table.
func volumeClaimRows(claims []*api.HostVolumeClaim, length int) []string {
	rows := make([]string, 0, len(claims)+1)
	rows = append(rows, "ID|Namespace|Allocation Name|Request|Volume|Volume ID|Last Allocation")
	for _, claim := range claims {
		rows = append(rows, strings.Join([]string{
			limit(claim.ID, length), claim.Namespace, claim.AllocName, claim.Request, claim.VolumeName,
			limit(claim.VolumeID, length), limit(claim.AllocID, length),
		}, "|"))
	}
	return rows
}

// hostVolumeIDText returns the ID of a volume of a node for a table. A static
// volume has none.
func hostVolumeIDText(id string, length int) string {
	if id == "" {
		return "<static>"
	}
	return limit(id, length)
}

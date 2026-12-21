// SPDX-License-Identifier: MPL-2.0

package command

import (
	"fmt"
	"strings"
	"time"

	"github.com/mitchellh/cli"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/command/asset"
)

const (
	// DefaultVolumeInitName is the name of the example volume spec file when
	// "ronin volume init" gets no file name (ADR-0049).
	DefaultVolumeInitName = "volume.cue"

	// The names of the flags of the volume commands. The shell uses them.
	flagVerbose = "-verbose"
	flagDetach  = "-detach"
	flagForce   = "-force"
	flagNode    = "-node"
	flagName    = "-name"
	flagJob     = "-job"

	// volumeReadyPoll is the time between two reads of a new volume, and
	// volumeReadyTries is the maximum number of reads: one minute.
	volumeReadyPoll  = 250 * time.Millisecond
	volumeReadyTries = 240
)

// VolumeCommand is the group of the volume commands.
type VolumeCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeCommand) Help() string {
	helpText := `
Usage: ronin volume <subcommand> [options] [args]

  This command groups subcommands for the dynamic host volumes. A dynamic
  host volume is a directory or an image on one node. A job uses it with a
  volume of the type "host".

  Write an example volume spec, and create the volume:

      $ ronin volume init
      $ ronin volume create volume.cue

  List the volumes, or show one volume:

      $ ronin volume status
      $ ronin volume status <id>

  Please see the individual subcommand help for detailed usage information.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeCommand) Synopsis() string { return "Interact with dynamic host volumes" }

// Name returns the name of the command.
func (c *VolumeCommand) Name() string { return "volume" }

// Run shows the help.
func (c *VolumeCommand) Run(_ []string) int { return cli.RunResultHelp }

// VolumeInitCommand writes an example volume spec.
type VolumeInitCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeInitCommand) Help() string {
	helpText := `
Usage: ronin volume init [options] [<filename>]

  Init writes an example volume spec. The file is CUE. When no file name is
  given, the command writes "volume.cue".

Init Options:

  -quiet
    Do not print the success message.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeInitCommand) Synopsis() string { return "Create an example volume spec file" }

// Name returns the name of the command.
func (c *VolumeInitCommand) Name() string { return "volume init" }

// AutocompleteFlags returns the flags.
func (c *VolumeInitCommand) AutocompleteFlags() complete.Flags {
	return complete.Flags{flagQuiet: complete.PredictNothing}
}

// AutocompleteArgs predicts nothing.
func (c *VolumeInitCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run writes the example file.
func (c *VolumeInitCommand) Run(args []string) int {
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
	fileName := DefaultVolumeInitName
	if len(flags.Args()) == 1 {
		fileName = flags.Args()[0]
	}
	if err := writeExampleFile(fileName, asset.HostVolumeSpec); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if !quiet {
		c.Ui.Output(fmt.Sprintf("Example volume specification written to %s", fileName))
	}
	return 0
}

// VolumeCreateCommand makes a new volume. With Register, it makes a volume
// from a path that exists on a node.
type VolumeCreateCommand struct {
	Meta
	Register bool
}

// Help returns the help text.
func (c *VolumeCreateCommand) Help() string {
	usage := `
Usage: ronin volume create [options] <input>

  Create makes a dynamic host volume on a node. The input is the path of a
  CUE or JSON file with a top-level "Volume" field, or "-" for stdin. If the
  spec has no NodeID, the servers select a node.

  If ACLs are enabled, this command needs the "host-volume-create"
  capability for the namespace of the volume.
`
	if c.Register {
		usage = `
Usage: ronin volume register [options] <input>

  Register makes a dynamic host volume from a directory that exists on a
  node. The input is the path of a CUE or JSON file with a top-level "Volume"
  field, or "-" for stdin. The spec must have a NodeID and a Path. The agent
  of the node must permit the path in Client.DynamicVolumes.RegisterPaths.

  If ACLs are enabled, this command needs the "host-volume-register"
  capability for the namespace of the volume. No policy level has it.
`
	}
	return strings.TrimSpace(usage) + `

General Options:

  ` + generalOptionsUsage(usageOptsDefault) + `

Volume Options:

  -detach
    Do not wait until the volume is ready.
`
}

// Synopsis returns the one-line description.
func (c *VolumeCreateCommand) Synopsis() string {
	if c.Register {
		return "Make a volume from a path that exists"
	}
	return "Create a volume"
}

// Name returns the name of the command.
func (c *VolumeCreateCommand) Name() string {
	if c.Register {
		return "volume register"
	}
	return "volume create"
}

// AutocompleteFlags returns the flags.
func (c *VolumeCreateCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{flagDetach: complete.PredictNothing})
}

// AutocompleteArgs predicts the spec file.
func (c *VolumeCreateCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictOr(complete.PredictFiles("*.cue"), complete.PredictFiles("*.json"))
}

// Run reads the spec file and makes the volume.
func (c *VolumeCreateCommand) Run(args []string) int {
	var detach bool
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.BoolVar(&detach, "detach", false, "")
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) != 1 {
		c.Ui.Error("This command takes one argument: <input>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	spec, err := readVolumeSpec(flags.Args()[0])
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	client, err := c.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}
	write := client.HostVolumes().Create
	if c.Register {
		write = client.HostVolumes().Register
	}
	vol, _, err := write(spec, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error making the volume: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Volume %q has the ID %s on the node %s", vol.Name, vol.ID, vol.NodeID))
	if detach {
		return 0
	}
	if err := waitVolumeReady(client, vol); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	c.Ui.Output("The volume is ready")
	return 0
}

// waitVolumeReady waits until the node reports the volume to the servers.
func waitVolumeReady(client *api.Client, vol *api.HostVolume) error {
	state := vol.State
	for range volumeReadyTries {
		got, _, err := client.HostVolumes().Info(vol.ID, nil)
		if err != nil {
			return fmt.Errorf("Error reading the volume: %w", err)
		}
		if state = got.State; state == api.HostVolumeStateReady {
			return nil
		}
		time.Sleep(volumeReadyPoll)
	}
	return fmt.Errorf("The volume exists, but its state is %q: read it again with \"ronin volume status %s\"", state, vol.ID) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
}

// readVolumeSpec reads the CUE or JSON volume spec file at path, or stdin
// when path is "-".
func readVolumeSpec(path string) (*api.HostVolume, error) {
	var spec struct {
		Volume *api.HostVolume
	}
	if err := decodeSpecFile(path, "volume", &spec); err != nil {
		return nil, err
	}
	if spec.Volume == nil {
		return nil, fmt.Errorf("%s: the file must have a Volume field", path)
	}
	return spec.Volume, nil
}

// VolumeDeleteCommand deletes a volume.
type VolumeDeleteCommand struct {
	Meta
}

// Help returns the help text.
func (c *VolumeDeleteCommand) Help() string {
	helpText := `
Usage: ronin volume delete [options] <id>

  Delete deletes a dynamic host volume, its sticky claims and its data. The
  data of a registered volume stays on the node. The servers refuse to delete
  a volume that an allocation uses.

  If ACLs are enabled, this command needs the "host-volume-delete"
  capability for the namespace of the volume.

General Options:

  ` + generalOptionsUsage(usageOptsDefault) + `

Delete Options:

  -force
    Delete only the record of a volume on a node that is down or gone. The
    data stays on the node.
`
	return strings.TrimSpace(helpText)
}

// Synopsis returns the one-line description.
func (c *VolumeDeleteCommand) Synopsis() string { return "Delete a volume and its data" }

// Name returns the name of the command.
func (c *VolumeDeleteCommand) Name() string { return "volume delete" }

// AutocompleteFlags returns the flags.
func (c *VolumeDeleteCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{flagForce: complete.PredictNothing})
}

// AutocompleteArgs predicts nothing.
func (c *VolumeDeleteCommand) AutocompleteArgs() complete.Predictor { return complete.PredictNothing }

// Run deletes the volume. It takes only a full ID, because a delete also
// deletes the data.
func (c *VolumeDeleteCommand) Run(args []string) int {
	var force bool
	flags := c.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.BoolVar(&force, "force", false, "")
	if err := flags.Parse(args); err != nil {
		return 1
	}
	if len(flags.Args()) != 1 || len(flags.Args()[0]) != fullId {
		c.Ui.Error("This command takes one argument: the full <id> of a volume")
		c.Ui.Error(commandErrorText(c))
		return 1
	}
	client, err := c.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}
	id := flags.Args()[0]
	if _, err := client.HostVolumes().Delete(id, force, nil); err != nil {
		c.Ui.Error(fmt.Sprintf("Error deleting volume: %s", err))
		return 1
	}
	c.Ui.Output(fmt.Sprintf("Successfully deleted volume %q!", id))
	return 0
}

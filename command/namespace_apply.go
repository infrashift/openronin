// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/infrashift/openronin/api"
	flaghelper "github.com/infrashift/openronin/helper/flags"
	"github.com/posener/complete"
)

type NamespaceApplyCommand struct {
	Meta
}

func (c *NamespaceApplyCommand) Help() string {
	helpText := `
Usage: ronin namespace apply [options] <input>

  Apply is used to create or update a namespace. The specification file
  will be read from stdin by specifying "-", otherwise a path to the file is
  expected. The file is CUE or JSON, with a top-level "Namespace" field.

  Instead of a file, you may instead pass the namespace name to create
  or update as the only argument.

  If ACLs are enabled, this command requires a management ACL token. In
  federated clusters, the namespace will be created in the authoritative region
  and will be replicated to all federated regions.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace) + `

Apply Options:

  -description
    An optional description for the namespace.
`
	return strings.TrimSpace(helpText)
}

func (c *NamespaceApplyCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{
			"-description": complete.PredictAnything,
			"-json":        complete.PredictNothing,
		})
}

func (c *NamespaceApplyCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictOr(
		NamespacePredictor(c.Meta.Client, nil),
		complete.PredictFiles("*.cue"),
		complete.PredictFiles("*.json"),
	)
}

func (c *NamespaceApplyCommand) Synopsis() string {
	return "Create or update a namespace"
}

func (c *NamespaceApplyCommand) Name() string { return "namespace apply" }

func (c *NamespaceApplyCommand) Run(args []string) int {
	var description *string

	flags := c.Meta.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.Var((flaghelper.FuncVar)(func(s string) error {
		description = &s
		return nil
	}), "description", "")

	if err := flags.Parse(args); err != nil {
		return 1
	}

	// Check that we get exactly one argument
	args = flags.Args()
	if l := len(args); l != 1 {
		c.Ui.Error("This command takes one argument: <input>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}

	file := args[0]
	var namespace *api.Namespace

	// Get the HTTP client
	client, err := c.Meta.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}

	// A path to a file, or "-" for stdin, gives a spec. Other values are a
	// namespace name.
	fromFile := file == "-"
	if fi, serr := os.Stat(file); serr == nil && !fi.IsDir() {
		fromFile = true
	}
	if fromFile && description != nil {
		c.Ui.Warn("Flags are ignored when a file is specified!")
	}
	if fromFile {
		namespace, err = readNamespaceSpec(file)
	} else {
		namespace, err = namespaceByName(client, file, description)
	}
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	_, err = client.Namespaces().Register(namespace, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error applying namespace: %s", err))
		return 1
	}

	c.Ui.Output(fmt.Sprintf("Successfully applied namespace %q!", namespace.Name))

	return 0
}

// readNamespaceSpec reads the CUE or JSON namespace spec file at path, or
// stdin when path is "-" (ADR-0035).
func readNamespaceSpec(path string) (*api.Namespace, error) {
	var spec struct {
		Namespace *api.Namespace
	}
	if err := decodeSpecFile(path, "namespace", &spec); err != nil {
		return nil, err
	}
	if spec.Namespace == nil {
		return nil, fmt.Errorf("%s: the file must have a Namespace field", path)
	}
	return spec.Namespace, nil
}

// namespaceByName returns the namespace with the name, or a new namespace
// when the name is not known. A description that is not nil replaces the
// description of the namespace.
func namespaceByName(client *api.Client, name string, description *string) (*api.Namespace, error) {
	if name == "" {
		return nil, errors.New("Namespace name required") //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	}
	namespace, _, err := client.Namespaces().Info(name, nil)
	if err != nil && !strings.Contains(err.Error(), "404") {
		return nil, fmt.Errorf("Error looking up namespace: %w", err)
	}
	if namespace == nil {
		namespace = &api.Namespace{Name: name}
	}
	if description != nil {
		namespace.Description = *description
	}
	return namespace, nil
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/internal/cueconfig"
	"github.com/posener/complete"
)

type ACLPolicyApplyCommand struct {
	Meta
}

func (c *ACLPolicyApplyCommand) Help() string {
	helpText := `
Usage: ronin acl policy apply [options] <name> <path>

  Apply is used to create or update an ACL policy. The policy is
  sourced from <path> or from stdin if path is "-". The policy file is CUE
  or JSON. The command sends the rules to the server as JSON.

  This command requires a management ACL token.

General Options:

  ` + generalOptionsUsage(usageOptsDefault|usageOptsNoNamespace) + `

Apply Options:

  -description
    Specifies a human readable description for the policy.

  -job
    Attaches the policy to the specified job. Requires that -namespace is
    also set.

  -namespace
    Attaches the policy to the specified namespace. Requires that -job is
    also set.

  -group
    Attaches the policy to the specified task group. Requires that -namespace
    and -job are also set.

  -task
    Attaches the policy to the specified task. Requires that -namespace, -job
    and -group are also set.
`
	return strings.TrimSpace(helpText)
}

func (c *ACLPolicyApplyCommand) AutocompleteFlags() complete.Flags {
	return mergeAutocompleteFlags(c.Meta.AutocompleteFlags(FlagSetClient),
		complete.Flags{})
}

func (c *ACLPolicyApplyCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictNothing
}

func (c *ACLPolicyApplyCommand) Synopsis() string {
	return "Create or update an ACL policy"
}

func (c *ACLPolicyApplyCommand) Name() string { return "acl policy apply" }

func (c *ACLPolicyApplyCommand) Run(args []string) int {
	var description string
	var jobID, group, task string // namespace is included in default flagset

	flags := c.Meta.FlagSet(c.Name(), FlagSetClient)
	flags.Usage = func() { c.Ui.Output(c.Help()) }
	flags.StringVar(&description, "description", "", "")

	flags.StringVar(&jobID, "job", "", "attach policy to job")
	flags.StringVar(&group, "group", "", "attach policy to group")
	flags.StringVar(&task, "task", "", "attach policy to task")

	if err := flags.Parse(args); err != nil {
		return 1
	}

	// Check that we got two arguments
	args = flags.Args()
	if l := len(args); l != 2 {
		c.Ui.Error("This command takes two arguments: <name> and <path>")
		c.Ui.Error(commandErrorText(c))
		return 1
	}

	// Get the policy name
	policyName := args[0]

	// Read the file contents. The file is CUE or JSON (ADR-0034).
	rules, err := readPolicyFile(args[1])
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}

	f := flags.Lookup("namespace")
	namespace := f.Value.String()

	if jobID != "" && namespace == "" {
		c.Ui.Error("-namespace is required if -job is set")
		return 1
	}
	if group != "" && jobID == "" {
		c.Ui.Error("-job is required if -group is set")
		return 1
	}
	if task != "" && group == "" {
		c.Ui.Error("-group is required if -task is set")
		return 1
	}

	// Construct the policy
	ap := &api.ACLPolicy{
		Name:        policyName,
		Description: description,
		Rules:       rules,
	}
	if namespace != "" {
		ap.JobACL = &api.JobACL{
			Namespace: namespace,
			JobID:     jobID,
			Group:     group,
			Task:      task,
		}
	}

	// Get the HTTP client
	client, err := c.Meta.Client()
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing client: %s", err))
		return 1
	}

	// Upsert the policy
	_, err = client.ACLPolicies().Upsert(ap, nil)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error writing ACL policy: %s", err))
		return 1
	}

	c.Ui.Output(fmt.Sprintf("Successfully wrote %q ACL policy!",
		policyName))
	return 0
}

// readPolicyFile reads the CUE or JSON policy file at path, or stdin when
// path is "-". It returns the rules as JSON (ADR-0034).
func readPolicyFile(path string) (rules string, err error) {
	name, r := "stdin", io.Reader(os.Stdin)
	if path != "-" {
		f, oerr := os.Open(path) //nolint:gosec // G304: the user names the policy file.
		if oerr != nil {
			return "", fmt.Errorf("Failed to read file: %w", oerr) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		name, r = path, f
	}
	src, err := readText(r, "policy")
	if err != nil {
		return "", err
	}
	data, err := cueconfig.JSON(name, []cueconfig.Text{{Name: name, Data: src}}, nil)
	if err != nil {
		return "", fmt.Errorf("Failed to parse the policy file: %w", err) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	}
	return string(data), nil
}

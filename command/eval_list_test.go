// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/stretchr/testify/assert"
)

func TestEvalList_ArgsWithoutPageToken(t *testing.T) {
	ci.Parallel(t)

	cases := []struct {
		cli      string
		expected string
	}{
		{
			cli:      "ronin eval list -page-token=abcdef",
			expected: "ronin eval list",
		},
		{
			cli:      "ronin eval list -page-token abcdef",
			expected: "ronin eval list",
		},
		{
			cli:      "ronin eval list -per-page 3 -page-token abcdef",
			expected: "ronin eval list -per-page 3",
		},
		{
			cli:      "ronin eval list -page-token abcdef -per-page 3",
			expected: "ronin eval list -per-page 3",
		},
		{
			cli:      "ronin eval list -per-page=3 -page-token abcdef",
			expected: "ronin eval list -per-page=3",
		},
		{
			cli:      "ronin eval list -verbose -page-token abcdef",
			expected: "ronin eval list -verbose",
		},
		{
			cli:      "ronin eval list -page-token abcdef -verbose",
			expected: "ronin eval list -verbose",
		},
		{
			cli:      "ronin eval list -verbose -page-token abcdef -per-page 3",
			expected: "ronin eval list -verbose -per-page 3",
		},
		{
			cli:      "ronin eval list -page-token abcdef -verbose -per-page 3",
			expected: "ronin eval list -verbose -per-page 3",
		},
	}

	for _, tc := range cases {
		args := strings.Split(tc.cli, " ")
		assert.Equal(t, tc.expected, argsWithoutPageToken(args),
			"for input: %s", tc.cli)
	}

}

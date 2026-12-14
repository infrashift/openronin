// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import (
	"fmt"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/shoenig/test/must"
)

func TestDrainConfig_Copy(t *testing.T) {
	ci.Parallel(t)

	testCases := []struct {
		name             string
		inputDrainConfig *DrainConfig
		expectedOutput   *DrainConfig
	}{
		{
			name:             "nil config",
			inputDrainConfig: nil,
			expectedOutput:   nil,
		},
		{
			name: "partial config",
			inputDrainConfig: &DrainConfig{
				Deadline:         pointer.Of("5m"),
				IgnoreSystemJobs: nil,
				Force:            nil,
			},
			expectedOutput: &DrainConfig{
				Deadline:         pointer.Of("5m"),
				IgnoreSystemJobs: nil,
				Force:            nil,
			},
		},
		{
			name: "full config",
			inputDrainConfig: &DrainConfig{
				Deadline:         pointer.Of("5m"),
				IgnoreSystemJobs: pointer.Of(false),
				Force:            pointer.Of(true),
			},
			expectedOutput: &DrainConfig{
				Deadline:         pointer.Of("5m"),
				IgnoreSystemJobs: pointer.Of(false),
				Force:            pointer.Of(true),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actualOutput := tc.inputDrainConfig.Copy()
			must.Eq(t, tc.expectedOutput, actualOutput)

			if tc.inputDrainConfig != nil {
				must.NotEq(t, fmt.Sprintf("%p", tc.inputDrainConfig), fmt.Sprintf("%p", actualOutput))
			}
		})
	}
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package testutils has a test harness and mocks for the task drivers.
package testutils

import (
	"encoding/json"

	"github.com/infrashift/openronin/helper/pluginutils/confdecode"
	"github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/drivers"
	testing "github.com/mitchellh/go-testing-interface"
	"github.com/stretchr/testify/require"
)

// DecodeTaskConfig decodes the JSON text of a task config as the task runner
// does (ADR-0033). The text decodes into the struct from NewTaskConfig of d.
// The struct then goes through msgpack into out, as the driver gets it.
func DecodeTaskConfig(t testing.T, d drivers.DriverPlugin, config string, out any) {
	t.Helper()

	var raw map[string]any
	require.NoError(t, json.Unmarshal([]byte(config), &raw))

	cfg := d.NewTaskConfig()
	require.NotNil(t, cfg)
	require.NoError(t, confdecode.Decode(raw, cfg))

	var tc drivers.TaskConfig
	require.NoError(t, tc.EncodeConcreteDriverConfig(cfg))
	require.NoError(t, tc.DecodeDriverConfig(out))
}

// DecodePluginConfig decodes the JSON text of a plugin configuration as the
// plugin loader does (ADR-0033). The text decodes into the struct from
// NewConfig of p. The struct then goes through msgpack into out, as SetConfig
// gets it.
func DecodePluginConfig(t testing.T, p base.BasePlugin, config string, out any) {
	t.Helper()

	var raw map[string]any
	require.NoError(t, json.Unmarshal([]byte(config), &raw))

	cfg := p.NewConfig()
	require.NotNil(t, cfg)
	require.NoError(t, confdecode.Decode(raw, cfg))

	var data []byte
	require.NoError(t, base.MsgPackEncode(&data, cfg))
	require.NoError(t, base.MsgPackDecode(data, out))
}

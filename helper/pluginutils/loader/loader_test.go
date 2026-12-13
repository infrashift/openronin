// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package loader

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"testing"

	version "github.com/hashicorp/go-version"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/device"
	"github.com/stretchr/testify/require"
)

var (
	// supportedApiVersions is the set of api versions that the "client" can
	// support
	supportedApiVersions = map[string][]string{
		base.PluginTypeDevice: {device.ApiVersion010},
	}
)

func TestPluginLoader_Internal(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	plugins := []string{"mock-device", "mock-device-2"}
	pluginVersions := []string{"v0.0.1", "v0.0.2"}
	pluginAPIVersions := []string{device.ApiVersion010}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugins[0],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[0], pluginVersions[0], pluginAPIVersions, true),
			},
			{
				Name:       plugins[1],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[1], pluginVersions[1], pluginAPIVersions, true),
			},
		},
	}

	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Get the catalog and assert we have the two plugins
	c := l.Catalog()
	require.Len(c, 1)
	require.Contains(c, base.PluginTypeDevice)
	detected := c[base.PluginTypeDevice]
	require.Len(detected, 2)
	sort.Slice(detected, func(i, j int) bool { return detected[i].Name < detected[j].Name })

	expected := []*base.PluginInfoResponse{
		{
			Name:              plugins[0],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[0],
			PluginApiVersions: []string{device.ApiVersion010},
		},
		{
			Name:              plugins[1],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[1],
			PluginApiVersions: []string{device.ApiVersion010},
		},
	}
	require.EqualValues(expected, detected)
}

func TestPluginLoader_Internal_ApiVersions(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	// Create two plugins
	plugins := []string{"mock-device", "mock-device-2", "mock-device-3"}
	pluginVersions := []string{"v0.0.1", "v0.0.2"}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger: logger,
		SupportedVersions: map[string][]string{
			base.PluginTypeDevice: {"0.2.0", "0.2.1", "0.3.0"},
		},
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugins[0],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[0], pluginVersions[0], []string{"v0.1.0"}, true),
			},
			{
				Name:       plugins[1],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[1], pluginVersions[1],
					[]string{"v0.1.0", "v0.2.0", "v0.2.1", "v0.2.2"}, true),
			},
			{
				Name:       plugins[2],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[2], pluginVersions[1],
					[]string{"v0.1.0", "v0.2.0", "v0.2.1", "v0.3.0"}, true),
			},
		},
	}

	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Get the catalog and assert we have the two plugins
	c := l.Catalog()
	require.Len(c, 1)
	require.Contains(c, base.PluginTypeDevice)
	detected := c[base.PluginTypeDevice]
	require.Len(detected, 2)
	sort.Slice(detected, func(i, j int) bool { return detected[i].Name < detected[j].Name })

	expected := []*base.PluginInfoResponse{
		{
			Name:              plugins[1],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[1],
			PluginApiVersions: []string{"v0.1.0", "v0.2.0", "v0.2.1", "v0.2.2"},
		},
		{
			Name:              plugins[2],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[1],
			PluginApiVersions: []string{"v0.1.0", "v0.2.0", "v0.2.1", "v0.3.0"},
		},
	}
	require.EqualValues(expected, detected)

	// Test we chose the correct versions by dispensing and checking and then
	// reattaching and checking
	p1, err := l.Dispense(plugins[1], base.PluginTypeDevice, nil, logger)
	require.NoError(err)
	defer p1.Kill()
	require.Equal("v0.2.1", p1.APIVersion())

	p2, err := l.Dispense(plugins[2], base.PluginTypeDevice, nil, logger)
	require.NoError(err)
	defer p2.Kill()
	require.Equal("v0.3.0", p2.APIVersion())
}

func TestPluginLoader_Internal_NoApiVersion(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	// Create two plugins
	plugins := []string{"mock-device"}
	pluginVersions := []string{"v0.0.1", "v0.0.2"}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugins[0],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[0], pluginVersions[0], nil, true),
			},
		},
	}

	_, err := NewPluginLoader(lconfig)
	require.Error(err)
	require.Contains(err.Error(), "no compatible API versions")
}

func TestPluginLoader_Internal_Config(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	plugins := []string{"mock-device", "mock-device-2"}
	pluginVersions := []string{"v0.0.1", "v0.0.2"}
	pluginAPIVersions := []string{device.ApiVersion010}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugins[0],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[0], pluginVersions[0], pluginAPIVersions, true),
				Config: map[string]interface{}{
					"foo": "1",
					"bar": "2",
				},
			},
			{
				Name:       plugins[1],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[1], pluginVersions[1], pluginAPIVersions, true),
				Config: map[string]interface{}{
					"foo": "3",
					"bar": "4",
				},
			},
		},
	}

	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Get the catalog and assert we have the two plugins
	c := l.Catalog()
	require.Len(c, 1)
	require.Contains(c, base.PluginTypeDevice)
	detected := c[base.PluginTypeDevice]
	require.Len(detected, 2)
	sort.Slice(detected, func(i, j int) bool { return detected[i].Name < detected[j].Name })

	expected := []*base.PluginInfoResponse{
		{
			Name:              plugins[0],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[0],
			PluginApiVersions: []string{device.ApiVersion010},
		},
		{
			Name:              plugins[1],
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersions[1],
			PluginApiVersions: []string{device.ApiVersion010},
		},
	}
	require.EqualValues(expected, detected)
}

// Tests that an external config can override the config of an internal plugin
func TestPluginLoader_Internal_ExternalConfig(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	plugin := "mock-device"
	pluginVersion := "v0.0.1"
	pluginAPIVersions := []string{device.ApiVersion010}

	id := PluginID{
		Name:       plugin,
		PluginType: base.PluginTypeDevice,
	}
	expectedConfig := map[string]interface{}{
		"foo": "2",
		"bar": "3",
	}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			id: {
				Factory: mockFactory(plugin, pluginVersion, pluginAPIVersions, true),
				Config: map[string]interface{}{
					"foo": "1",
					"bar": "2",
				},
			},
		},
		Configs: []*config.PluginConfig{
			{
				Name:   plugin,
				Config: expectedConfig,
			},
		},
	}

	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Get the catalog and assert we have the two plugins
	c := l.Catalog()
	require.Len(c, 1)
	require.Contains(c, base.PluginTypeDevice)
	detected := c[base.PluginTypeDevice]
	require.Len(detected, 1)

	expected := []*base.PluginInfoResponse{
		{
			Name:              plugin,
			Type:              base.PluginTypeDevice,
			PluginVersion:     pluginVersion,
			PluginApiVersions: []string{device.ApiVersion010},
		},
	}
	require.EqualValues(expected, detected)

	// Check the config
	loaded, ok := l.plugins[id]
	require.True(ok)
	require.EqualValues(expectedConfig, loaded.config)
}

// Pass a config but make sure it is fatal
func TestPluginLoader_Internal_Config_Bad(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	plugins := []string{"mock-device"}
	pluginVersions := []string{"v0.0.1"}
	pluginAPIVersions := []string{device.ApiVersion010}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugins[0],
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugins[0], pluginVersions[0], pluginAPIVersions, true),
				Config: map[string]interface{}{
					"foo":          "1",
					"bar":          "2",
					"non-existent": "3",
				},
			},
		},
	}

	_, err := NewPluginLoader(lconfig)
	require.Error(err)
	require.Contains(err.Error(), "non-existent: unknown key")
}

func TestPluginLoader_Dispense_Internal(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	// Create two plugins
	plugin := "mock-device"
	pluginVersion := "v0.0.1"
	pluginAPIVersions := []string{device.ApiVersion010}

	expKey := "set_config_worked"
	expNomadConfig := &base.AgentConfig{
		Driver: &base.ClientDriverConfig{
			ClientMinPort: 100,
		},
	}

	logger := testlog.Logger(t)
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{
				Name:       plugin,
				PluginType: base.PluginTypeDevice,
			}: {
				Factory: mockFactory(plugin, pluginVersion, pluginAPIVersions, true),
				Config: map[string]interface{}{
					"res_key": expKey,
				},
			},
		},
	}

	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Dispense a device plugin
	p, err := l.Dispense(plugin, base.PluginTypeDevice, expNomadConfig, logger)
	require.NoError(err)
	defer p.Kill()

	instance, ok := p.Plugin().(device.DevicePlugin)
	require.True(ok)

	res, err := instance.Reserve([]string{"fake"})
	require.NoError(err)
	require.NotNil(res)
	require.Contains(res.Envs, expKey)

	mock, ok := p.Plugin().(*mockPlugin)
	require.True(ok)
	require.Exactly(expNomadConfig, mock.nomadConfig)
	require.Equal(device.ApiVersion010, mock.negotiatedApiVersion)
}

func TestPluginLoader_Dispense_NoConfig_Internal(t *testing.T) {
	ci.Parallel(t)
	require := require.New(t)

	// Create two plugins
	plugin := "mock-device"
	pluginVersion := "v0.0.1"
	pluginAPIVersions := []string{device.ApiVersion010}

	expKey := "set_config_worked"

	logger := testlog.Logger(t)
	pid := PluginID{
		Name:       plugin,
		PluginType: base.PluginTypeDevice,
	}
	lconfig := &PluginLoaderConfig{
		Logger:            logger,
		SupportedVersions: supportedApiVersions,
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			pid: {
				Factory: mockFactory(plugin, pluginVersion, pluginAPIVersions, false),
				Config: map[string]interface{}{
					"res_key": expKey,
				},
			},
		},
	}

	_, err := NewPluginLoader(lconfig)
	require.Error(err)
	require.Contains(err.Error(), "configuration not allowed")

	// Remove the config and try again
	lconfig.InternalPlugins[pid].Factory = mockFactory(plugin, pluginVersion, pluginAPIVersions, true)
	l, err := NewPluginLoader(lconfig)
	require.NoError(err)

	// Dispense a device plugin
	p, err := l.Dispense(plugin, base.PluginTypeDevice, nil, logger)
	require.NoError(err)
	defer p.Kill()

	_, ok := p.Plugin().(device.DevicePlugin)
	require.True(ok)
}

func TestPluginLoader_ConvertVersions(t *testing.T) {
	ci.Parallel(t)

	v010 := version.Must(version.NewVersion("v0.1.0"))
	v020 := version.Must(version.NewVersion("v0.2.0"))
	v021 := version.Must(version.NewVersion("v0.2.1"))
	v030 := version.Must(version.NewVersion("v0.3.0"))

	cases := []struct {
		in  []string
		out []*version.Version
		err bool
	}{
		{
			in:  []string{"v0.1.0", "0.2.0", "v0.2.1"},
			out: []*version.Version{v021, v020, v010},
		},
		{
			in:  []string{"0.3.0", "v0.1.0", "0.2.0", "v0.2.1"},
			out: []*version.Version{v030, v021, v020, v010},
		},
		{
			in:  []string{"foo", "v0.1.0", "0.2.0", "v0.2.1"},
			err: true,
		},
	}

	for _, c := range cases {
		t.Run(strings.Join(c.in, ","), func(t *testing.T) {
			act, err := convertVersions(c.in)
			if err != nil {
				if c.err {
					return
				}
				t.Fatalf("unexpected err: %v", err)
			}
			require.Len(t, act, len(c.out))
			for i, v := range act {
				if !v.Equal(c.out[i]) {
					t.Fatalf("parsed version[%d] not equal: %v != %v", i, v, c.out[i])
				}
			}
		})
	}
}

// TestPluginLoader_UnknownPluginConfig checks that the loader refuses a plugin
// block that names no in-tree plugin. Nomad 1.6.1 ignored such a block,
// because the name could be an external plugin (ADR-0003).
func TestPluginLoader_UnknownPluginConfig(t *testing.T) {
	ci.Parallel(t)

	lconfig := &PluginLoaderConfig{
		Logger:            testlog.Logger(t),
		SupportedVersions: supportedApiVersions,
		Configs: []*config.PluginConfig{
			{Name: "mock-device", Config: map[string]interface{}{"foo": "1"}},
			{Name: "not-a-plugin", Config: map[string]interface{}{"foo": "2"}},
		},
		InternalPlugins: map[PluginID]*InternalPluginConfig{
			{Name: "mock-device", PluginType: base.PluginTypeDevice}: {
				Factory: mockFactory("mock-device", "v0.0.1", []string{device.ApiVersion010}, true),
			},
		},
	}

	_, err := NewPluginLoader(lconfig)
	require.ErrorContains(t, err, `plugin "not-a-plugin" is not an in-tree plugin`)

	lconfig.Configs = lconfig.Configs[:1]
	_, err = NewPluginLoader(lconfig)
	require.NoError(t, err)
}

// TestPluginLoader_Internal_ConfigDefaults checks that SetConfig gets the
// defaults of NewConfig, also when the agent gives no config (ADR-0033). The
// exec driver refuses an empty default_pid_mode, so the loader must decode the
// config before it dispenses the plugin.
func TestPluginLoader_Internal_ConfigDefaults(t *testing.T) {
	ci.Parallel(t)

	// newFactory returns a factory and a pointer to the last configuration
	// that SetConfig got.
	newFactory := func() (func(context.Context, *slog.Logger) interface{}, *base.TestConfig) {
		var got base.TestConfig
		return func(context.Context, *slog.Logger) interface{} {
			return &device.MockDevicePlugin{MockPlugin: &base.MockPlugin{
				PluginInfoF: base.StaticInfo(&base.PluginInfoResponse{
					Type:              base.PluginTypeDevice,
					PluginApiVersions: []string{device.ApiVersion010},
					PluginVersion:     "v0.0.1",
					Name:              "mock-device",
				}),
				NewConfigF: func() any { return &base.TestConfig{Foo: "default", Bar: 1} },
				SetConfigF: func(c *base.Config) error {
					var cfg base.TestConfig
					if err := base.MsgPackDecode(c.PluginConfig, &cfg); err != nil {
						return err
					}
					if cfg.Foo == "" {
						return errors.New("foo has no value")
					}
					got = cfg
					return nil
				},
			}}
		}, &got
	}

	for name, tc := range map[string]struct {
		config map[string]interface{}
		want   base.TestConfig
	}{
		"no config":     {config: nil, want: base.TestConfig{Foo: "default", Bar: 1}},
		"one key given": {config: map[string]interface{}{"bar": "2"}, want: base.TestConfig{Foo: "default", Bar: 2}},
	} {
		t.Run(name, func(t *testing.T) {
			factory, got := newFactory()
			pid := PluginID{Name: "mock-device", PluginType: base.PluginTypeDevice}
			_, err := NewPluginLoader(&PluginLoaderConfig{
				Logger:            testlog.Logger(t),
				SupportedVersions: supportedApiVersions,
				InternalPlugins: map[PluginID]*InternalPluginConfig{
					pid: {Factory: factory, Config: tc.config},
				},
			})
			require.NoError(t, err)
			require.Equal(t, tc.want, *got)
		})
	}
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package base

// TestConfig is a plugin configuration for tests.
type TestConfig struct {
	Foo string `codec:"foo"`
	Bar int64  `codec:"bar"`
	Baz bool   `codec:"baz"`
}

type PluginInfoFn func() (*PluginInfoResponse, error)

// NewConfigFn gives the result of MockPlugin.NewConfig.
// semscope: allow(NASA-P10-09) A mock plugin takes each method as a closure, as the other mock types do.
type NewConfigFn func() any

// SetConfigFn gives the result of MockPlugin.SetConfig.
type SetConfigFn func(*Config) error

// MockPlugin is used for testing.
// Each function can be set as a closure to make assertions about how data
// is passed through the base plugin layer.
type MockPlugin struct {
	PluginInfoF PluginInfoFn
	NewConfigF  NewConfigFn
	SetConfigF  SetConfigFn
}

func (p *MockPlugin) PluginInfo() (*PluginInfoResponse, error) { return p.PluginInfoF() }

// NewConfig calls NewConfigF.
func (p *MockPlugin) NewConfig() any { return p.NewConfigF() }

func (p *MockPlugin) SetConfig(cfg *Config) error {
	return p.SetConfigF(cfg)
}

// Below are static implementations of the base plugin functions

// StaticInfo returns the passed PluginInfoResponse with no error
func StaticInfo(out *PluginInfoResponse) PluginInfoFn {
	return func() (*PluginInfoResponse, error) {
		return out, nil
	}
}

// TestNewConfig returns a NewConfigFn that returns a new TestConfig.
func TestNewConfig() NewConfigFn {
	return func() any { return &TestConfig{} }
}

// NoopSetConfig is a noop implementation of set config
func NoopSetConfig() SetConfigFn {
	return func(_ *Config) error { return nil }
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package loader

// PluginInstance wraps an instance of an in-tree plugin.
type PluginInstance interface {
	// Kill stops the plugin. It cancels the context of the plugin.
	Kill()

	// Plugin returns the wrapped plugin instance.
	Plugin() interface{}

	// APIVersion returns the API version of the plugin that the agent uses.
	APIVersion() string
}

// internalPluginInstance wraps an internal plugin
type internalPluginInstance struct {
	instance   interface{}
	apiVersion string
	killFn     func()
}

func (p *internalPluginInstance) Kill()               { p.killFn() }
func (p *internalPluginInstance) Plugin() interface{} { return p.instance }
func (p *internalPluginInstance) APIVersion() string  { return p.apiVersion }

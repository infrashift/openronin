// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package loader

import (
	"sync"

	log "github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/plugins/base"
)

// MockCatalog is a PluginCatalog for tests.
type MockCatalog struct {
	DispenseF func(name, pluginType string, cfg *base.AgentConfig, logger log.Logger) (PluginInstance, error)
	CatalogF  func() map[string][]*base.PluginInfoResponse
}

func (m *MockCatalog) Dispense(name, pluginType string, cfg *base.AgentConfig, logger log.Logger) (PluginInstance, error) {
	return m.DispenseF(name, pluginType, cfg, logger)
}

func (m *MockCatalog) Catalog() map[string][]*base.PluginInfoResponse {
	return m.CatalogF()
}

// MockInstance is a PluginInstance for tests. It records whether a caller
// killed it.
type MockInstance struct {
	inst       interface{}
	apiVersion string

	lock   sync.Mutex
	killed bool
}

// Kill records that a caller killed the instance.
func (m *MockInstance) Kill() {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.killed = true
}

// Plugin returns the wrapped plugin.
func (m *MockInstance) Plugin() interface{} { return m.inst }

// APIVersion returns the API version that the test gave.
func (m *MockInstance) APIVersion() string { return m.apiVersion }

// Killed reports whether a caller killed the instance.
func (m *MockInstance) Killed() bool {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.killed
}

// MockBasicPlugin returns a MockInstance that returns inst as the plugin.
func MockBasicPlugin(inst interface{}, apiVersion string) *MockInstance {
	return &MockInstance{inst: inst, apiVersion: apiVersion}
}

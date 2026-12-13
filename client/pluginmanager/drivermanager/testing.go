// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

//go:build !release
// +build !release

package drivermanager

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/helper/pluginutils/catalog"
	"github.com/infrashift/openronin/helper/pluginutils/loader"
	"github.com/infrashift/openronin/helper/pluginutils/singleton"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/plugins/base"
	"github.com/infrashift/openronin/plugins/drivers"
)

type testManager struct {
	logger *slog.Logger
	loader loader.PluginCatalog
}

func TestDriverManager(t *testing.T) Manager {
	logger := logging.Named(testlog.Logger(t), "driver_mgr")
	pluginLoader := catalog.TestPluginLoader(t)
	return &testManager{
		logger: logger,
		loader: singleton.NewSingletonLoader(logger, pluginLoader),
	}
}

func (m *testManager) Run()               {}
func (m *testManager) Shutdown()          {}
func (m *testManager) PluginType() string { return base.PluginTypeDriver }

func (m *testManager) Dispense(driver string) (drivers.DriverPlugin, error) {
	instance, err := m.loader.Dispense(driver, base.PluginTypeDriver, nil, m.logger)
	if err != nil {
		return nil, err
	}

	d, ok := instance.Plugin().(drivers.DriverPlugin)
	if !ok {
		return nil, fmt.Errorf("plugin does not implement DriverPlugin interface")
	}

	return d, nil
}

func (m *testManager) RegisterEventHandler(driver, taskID string, handler EventHandler) {}
func (m *testManager) DeregisterEventHandler(driver, taskID string)                     {}

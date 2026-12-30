// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"github.com/infrashift/openronin/drivers/exec"
	"github.com/infrashift/openronin/drivers/firecracker"
	"github.com/infrashift/openronin/drivers/podman"
	"github.com/infrashift/openronin/drivers/qemu"
	"github.com/infrashift/openronin/drivers/rawexec"
)

// This file is where all builtin plugins should be registered in the catalog.
// Plugins with build restrictions should be placed in the appropriate
// register_XXX.go file.
func init() {
	RegisterDeferredConfig(rawexec.PluginID, rawexec.PluginConfig, rawexec.PluginLoader)
	Register(exec.PluginID, exec.PluginConfig)
	Register(qemu.PluginID, qemu.PluginConfig)
	Register(firecracker.PluginID, firecracker.PluginConfig)
	Register(podman.CatalogEntry())
}

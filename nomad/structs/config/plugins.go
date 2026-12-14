// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import "github.com/mitchellh/copystructure"

// PluginConfig is used to configure a plugin explicitly
type PluginConfig struct {
	Name   string
	Args   []string
	Config map[string]interface{}
}

func (p *PluginConfig) Copy() *PluginConfig {
	c := *p
	if i, err := copystructure.Copy(p.Config); err != nil {
		panic(err.Error())
	} else {
		c.Config = i.(map[string]interface{})
	}
	return &c
}

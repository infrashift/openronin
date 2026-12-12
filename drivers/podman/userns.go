// SPDX-License-Identifier: MPL-2.0

package podman

// The user namespace parser in this file is a port of nomad-driver-podman
// #481 and #511 (v0.6.4 and v0.6.5, MPL-2.0). OpenRonin split the functions
// and accepts the "private" and "container" modes, which v0.5.1 accepted.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/infrashift/openronin/drivers/podman/api"
	"github.com/infrashift/openronin/helper/assert"
)

// maxUserNSOptions is the largest number of options in an "auto" user
// namespace configuration.
const maxUserNSOptions = 64

// parseUserNSConfig parses the userns task option, in the form
// mode[:options]. It returns the namespace and, for some modes, the ID
// mappings that Podman needs.
func parseUserNSConfig(userNSConfig string) (api.Namespace, *api.IDMappingOptions, error) {
	parts := strings.SplitN(userNSConfig, ":", 2)
	mode := api.NamespaceMode(parts[0])
	config := ""
	if len(parts) == 2 {
		config = parts[1]
	}
	ns := api.Namespace{NSMode: mode, Value: config}
	assert.That(string(ns.NSMode)+config == strings.Replace(userNSConfig, ":", "", 1),
		"the namespace must keep the mode and the options")

	switch mode {
	case "", api.Host, usernsNomap, "ns", api.Private, api.FromContainer:
		return ns, nil, nil
	case usernsKeepID:
		return ns, &api.IDMappingOptions{}, nil
	case "auto":
		mappings, err := parseAutoUserNSOptions(config)
		if err != nil {
			return ns, nil, err
		}
		assert.That(mappings.AutoUserNs, "an auto user namespace must set AutoUserNs")
		return ns, mappings, nil
	default:
		return ns, nil, fmt.Errorf("unknown userns mode %q", mode)
	}
}

// parseAutoUserNSOptions parses the options of the "auto" mode, in the form
// key=value[,key=value]. applyAutoUserNSOption gives the keys.
func parseAutoUserNSOptions(config string) (*api.IDMappingOptions, error) {
	mappings := &api.IDMappingOptions{
		UIDMap:     []api.IDMap{},
		GIDMap:     []api.IDMap{},
		AutoUserNs: true,
	}
	if config == "" {
		return mappings, nil
	}
	opts := strings.Split(config, ",")
	assert.That(len(opts) > 0, "strings.Split gives one or more parts")
	if len(opts) > maxUserNSOptions {
		return nil, fmt.Errorf("userns has more than %d options", maxUserNSOptions)
	}
	for _, opt := range opts {
		key, value, found := strings.Cut(opt, "=")
		if !found {
			return nil, fmt.Errorf("invalid userns configuration: %q", opt)
		}
		if err := applyAutoUserNSOption(mappings, key, value); err != nil {
			return nil, err
		}
	}
	assert.That(mappings.AutoUserNs, "the options must not clear AutoUserNs")
	return mappings, nil
}

// applyAutoUserNSOption applies one key and value of the "auto" mode.
func applyAutoUserNSOption(mappings *api.IDMappingOptions, key, value string) error {
	assert.That(mappings != nil, "the mappings must be set")
	switch key {
	case "size":
		size, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return fmt.Errorf("invalid userns size %q: %w", value, err)
		}
		mappings.AutoUserNsOpts.Size = uint32(size)
	case "uidmapping":
		idMap, err := parseIDMapping(value)
		if err != nil {
			return fmt.Errorf("invalid uidmapping configuration %q: %w", value, err)
		}
		mappings.UIDMap = append(mappings.UIDMap, idMap)
		mappings.AutoUserNsOpts.AdditionalUIDMappings = append(mappings.AutoUserNsOpts.AdditionalUIDMappings, idMap)
	case "gidmapping":
		idMap, err := parseIDMapping(value)
		if err != nil {
			return fmt.Errorf("invalid gidmapping configuration %q: %w", value, err)
		}
		mappings.GIDMap = append(mappings.GIDMap, idMap)
		mappings.AutoUserNsOpts.AdditionalGIDMappings = append(mappings.AutoUserNsOpts.AdditionalGIDMappings, idMap)
	default:
		return fmt.Errorf("invalid userns auto option %q", key)
	}
	assert.That(len(mappings.UIDMap) == len(mappings.AutoUserNsOpts.AdditionalUIDMappings) &&
		len(mappings.GIDMap) == len(mappings.AutoUserNsOpts.AdditionalGIDMappings),
		"each mapping must be in both lists")
	return nil
}

// parseIDMapping parses an ID mapping in the form container:host:size.
func parseIDMapping(text string) (api.IDMap, error) {
	fields := strings.Split(text, ":")
	if len(fields) != 3 {
		return api.IDMap{}, fmt.Errorf("invalid ID mapping %q: use container:host:size", text)
	}
	var values [3]int
	for i := range values {
		v, err := strconv.ParseUint(fields[i], 10, 32)
		if err != nil {
			return api.IDMap{}, fmt.Errorf("invalid ID mapping %q: %w", text, err)
		}
		assert.That(v <= math.MaxUint32, "ParseUint must limit the value to 32 bits")
		values[i] = int(v)
	}
	idMap := api.IDMap{ContainerID: values[0], HostID: values[1], Size: values[2]}
	assert.That(idMap.Size >= 0, "the size must not be negative")
	return idMap, nil
}

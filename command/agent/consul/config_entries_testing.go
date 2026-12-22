// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"log/slog"
	"slices"
	"sync"

	"github.com/infrashift/openmiso/api"

	"github.com/infrashift/openronin/helper/logging"
)

var _ ConfigAPI = (*MockConfigsAPI)(nil)

type MockConfigsAPI struct {
	logger *slog.Logger

	lock  sync.Mutex
	state struct {
		error   error
		entries map[string]api.ConfigEntry
		tokens  []string
	}
}

// NewMockConfigsAPI returns a Consul configuration entry API in memory for
// tests.
func NewMockConfigsAPI(l *slog.Logger) *MockConfigsAPI {
	return &MockConfigsAPI{
		logger: logging.Named(l, "mock_miso"),
		state: struct {
			error   error
			entries map[string]api.ConfigEntry
			tokens  []string
		}{entries: make(map[string]api.ConfigEntry)},
	}
}

// Set is a mock of ConfigAPI.Set
func (m *MockConfigsAPI) Set(entry api.ConfigEntry, w *api.WriteOptions) (bool, *api.WriteMeta, error) {
	m.lock.Lock()
	defer m.lock.Unlock()

	if w != nil {
		m.state.tokens = append(m.state.tokens, w.Token)
	}
	if m.state.error != nil {
		return false, nil, m.state.error
	}

	m.state.entries[entry.GetName()] = entry

	return true, &api.WriteMeta{
		RequestTime: 1,
	}, nil
}

// SetError is a helper method for configuring an error that will be returned
// on future calls to mocked methods.
func (m *MockConfigsAPI) SetError(err error) {
	m.lock.Lock()
	defer m.lock.Unlock()

	m.state.error = err
}

// Tokens returns the token of the write options of each call of Set. An
// empty token means the token of the OpenMiso client.
func (m *MockConfigsAPI) Tokens() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.state.tokens)
}

// Entry returns the entry with the name, or nil.
func (m *MockConfigsAPI) Entry(name string) api.ConfigEntry {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.state.entries[name]
}

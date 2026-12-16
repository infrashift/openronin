// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"log/slog"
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
	}
}

// NewMockConfigsAPI returns a Consul configuration entry API in memory for
// tests.
func NewMockConfigsAPI(l *slog.Logger) *MockConfigsAPI {
	return &MockConfigsAPI{
		logger: logging.Named(l, "mock_consul"),
		state: struct {
			error   error
			entries map[string]api.ConfigEntry
		}{entries: make(map[string]api.ConfigEntry)},
	}
}

// Set is a mock of ConfigAPI.Set
func (m *MockConfigsAPI) Set(entry api.ConfigEntry, w *api.WriteOptions) (bool, *api.WriteMeta, error) {
	m.lock.Lock()
	defer m.lock.Unlock()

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

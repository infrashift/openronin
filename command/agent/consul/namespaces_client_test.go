// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"errors"
	"testing"

	"github.com/infrashift/openmiso/api"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/shoenig/test/must"
)

func TestNamespacesClient_List(t *testing.T) {
	ci.Parallel(t)

	mock := NewMockNamespaces([]string{"banana", "apple"})
	client := NewNamespacesClient(mock, testlog.Logger(t))
	must.Eq(t, []string{"apple", "banana", "default"}, client.List())
	must.Eq(t, []string{"apple", "banana", "cherry", "default"}, client.List("cherry", "", "apple"))

	// The last good answer applies while the servers do not answer.
	mock.err = errors.New("No cluster leader")
	must.Eq(t, []string{"apple", "banana", "default"}, client.List())

	// A token that cannot read the namespaces gets an empty list.
	mock.err, mock.namespaces = nil, nil
	must.Eq(t, []string{"default"}, client.List())
}

// TestServiceClient_syncWithoutServers checks that the local agent gets the
// services and that they stay there when the OpenMiso servers do not answer.
func TestServiceClient_syncWithoutServers(t *testing.T) {
	ci.Parallel(t)

	logger := testlog.Logger(t)
	agent := NewMockAgent()
	namespaces := NewNamespacesClient(&MockNamespaces{err: errors.New("No cluster leader")}, logger)
	client := NewServiceClient(agent, namespaces, logger, true)

	id := nomadTaskPrefix + "web"
	client.services[id] = &api.AgentServiceRegistration{ID: id, Name: "web", Namespace: "apple"}
	must.NoError(t, client.sync(syncNewOps))
	must.MapContainsKey(t, agent.services["apple"], id)

	// The service is not new for the second sync: it calls the agent for the
	// services and the checks of two namespaces, and registers nothing.
	before := agent.getHits()
	must.NoError(t, client.sync(syncPeriodic))
	must.Eq(t, before+4, agent.getHits())
}

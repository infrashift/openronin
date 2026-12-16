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

// defaultNamespace is the namespace that each OpenMiso cluster has.
const defaultNamespace = "default"

// NamespacesClient lists the OpenMiso namespaces.
type NamespacesClient struct {
	namespacesAPI NamespaceAPI
	logger        *slog.Logger

	lock sync.Mutex
	last []string // the names of the last good answer
}

// NewNamespacesClient returns a NamespacesClient backed by a NamespaceAPI.
func NewNamespacesClient(namespacesAPI NamespaceAPI, logger *slog.Logger) *NamespacesClient {
	return &NamespacesClient{
		namespacesAPI: namespacesAPI,
		logger:        logging.ResetNamed(logger, "consul.namespaces"),
	}
}

// List returns the sorted names of the namespaces that the token of the agent
// can read. The result always has the default namespace and the names in known.
// An empty name is the default namespace.
//
// Only the OpenMiso servers have this list, but the local agent has the
// services. When the servers do not answer, the result has the names of the last
// good answer. So the agent can continue to sync its services.
func (ns *NamespacesClient) List(known ...string) []string {
	result := append([]string{defaultNamespace}, ns.fetch()...)
	for _, name := range known {
		if name != "" {
			result = append(result, name)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

// fetch asks the servers for the names. It returns the names of the last good
// answer when the servers do not answer.
func (ns *NamespacesClient) fetch() []string {
	namespaces, _, err := ns.namespacesAPI.List(&api.QueryOptions{AllowStale: true})

	ns.lock.Lock()
	defer ns.lock.Unlock()

	if err != nil {
		ns.logger.Warn("failed to list the namespaces, the last known list applies", "error", err)
		return ns.last
	}
	names := make([]string, 0, len(namespaces))
	for _, namespace := range namespaces {
		names = append(names, namespace.Name)
	}
	ns.last = names
	return names
}

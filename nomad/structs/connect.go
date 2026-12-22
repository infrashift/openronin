// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package structs

// Kinds of the gateway configuration entries that the servers write in
// OpenMiso. The values are the kinds of the OpenMiso API.
const (
	GatewayKindIngress     = "ingress-gateway"
	GatewayKindTerminating = "terminating-gateway"
)

// GatewayConfigEntry is the configuration entry of one gateway service of a
// job. Exactly one of the fields `Ingress` and `Terminating` has a value
// (ADR-0052).
type GatewayConfigEntry struct {
	// Group is the task group of the gateway service.
	Group string

	// Namespace is the OpenMiso namespace of the group. Empty means the
	// namespace of the OpenMiso agent.
	Namespace string

	// Service is the name of the gateway service, and so of the entry.
	Service string

	Ingress     *ConsulIngressConfigEntry
	Terminating *ConsulTerminatingConfigEntry
}

// Kind returns the OpenMiso kind of the entry.
func (g *GatewayConfigEntry) Kind() string {
	if g.Ingress != nil {
		return GatewayKindIngress
	}
	return GatewayKindTerminating
}

// GatewayConfigEntries returns the configuration entry of each
// `ingress-gateway` and `terminating-gateway` service of j, in the order of
// the groups and of their services. The servers write each entry in OpenMiso
// at each register of the job.
func (j *Job) GatewayConfigEntries() []*GatewayConfigEntry {
	var out []*GatewayConfigEntry
	for _, tg := range j.TaskGroups {
		for _, service := range tg.Services {
			if !service.Connect.IsGateway() {
				continue
			}
			gateway := service.Connect.Gateway
			if gateway.Ingress == nil && gateway.Terminating == nil {
				continue
			}
			out = append(out, &GatewayConfigEntry{
				Group:       tg.Name,
				Namespace:   tg.Miso.GetNamespace(),
				Service:     service.Name,
				Ingress:     gateway.Ingress,
				Terminating: gateway.Terminating,
			})
		}
	}
	return out
}

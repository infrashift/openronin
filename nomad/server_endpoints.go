// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"net/rpc"
)

// setupForkEndpoints registers the RPC endpoints that OpenRonin adds. A
// failed registration is a defect of the program: Register fails only for
// a type without exported methods of the RPC form.
func (s *Server) setupForkEndpoints(server *rpc.Server, ctx *RPCContext) {
	endpoints := []any{
		NewQuotaEndpoint(s, ctx),
		NewAdmissionPolicyEndpoint(s, ctx),
		NewHostVolumeEndpoint(s, ctx),
		&ClientHostVolume{srv: s},
	}
	for _, endpoint := range endpoints {
		if err := server.Register(endpoint); err != nil {
			s.logger.Error("failed to register an RPC endpoint", "error", err)
		}
	}
}

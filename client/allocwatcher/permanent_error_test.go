// SPDX-License-Identifier: MPL-2.0

package allocwatcher

import (
	"context"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// deniedRPC is an RPCer that refuses each call with "Permission denied".
type deniedRPC struct {
	calls int
}

func (r *deniedRPC) RPC(string, any, any) error {
	r.calls++
	return structs.ErrPermissionDenied
}

func newDeniedRemotePrevAlloc(t *testing.T, rpc RPCer) *remotePrevAlloc {
	t.Helper()
	return &remotePrevAlloc{
		allocID:     "new",
		prevAllocID: "previous",
		nodeID:      "node",
		migrate:     true,
		config:      &config.Config{Region: "global", Node: mock.Node()},
		rpc:         rpc,
		logger:      testlog.HCLogger(t),
	}
}

// TestRemotePrevAlloc_PermanentError makes sure that the wait for a remote
// previous allocation and the data migration stop at a permanent error of
// the server. An old bug retried such an error with no end, so the new
// allocation never started.
func TestRemotePrevAlloc_PermanentError(t *testing.T) {
	ci.Parallel(t)

	for _, step := range []string{"wait", "migrate"} {
		t.Run(step, func(t *testing.T) {
			rpc := &deniedRPC{}
			p := newDeniedRemotePrevAlloc(t, rpc)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			var err error
			if step == "wait" {
				err = p.Wait(ctx)
			} else {
				err = p.Migrate(ctx, nil)
			}
			must.ErrorContains(t, err, "Permission denied")
			must.NoError(t, ctx.Err(), must.Sprint("the watcher retried a permanent error until the timeout"))
			must.Eq(t, 1, rpc.calls)
		})
	}
}

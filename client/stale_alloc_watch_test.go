// SPDX-License-Identifier: MPL-2.0

package client

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/allocrunner/interfaces"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// staleAllocServer is a fake server for watchAllocations. Its first answer
// has two allocations at index 100. Its second answer comes from a stale
// server: index 90, and the newer allocation is not in it. Later answers
// have both allocations at index 110.
type staleAllocServer struct {
	l       sync.Mutex
	calls   int
	allocs  map[string]*structs.Allocation
	minSeen []uint64
}

func (s *staleAllocServer) RPC(method string, args, reply any) error {
	s.l.Lock()
	defer s.l.Unlock()

	switch method {
	case "Node.GetClientAllocs":
		req, ok := args.(*structs.NodeSpecificRequest)
		if !ok {
			return fmt.Errorf("unexpected request type %T", args)
		}
		resp, ok := reply.(*structs.NodeClientAllocsResponse)
		if !ok {
			return fmt.Errorf("unexpected reply type %T", reply)
		}
		s.minSeen = append(s.minSeen, req.MinQueryIndex)
		s.calls++
		resp.Allocs = map[string]uint64{}
		switch s.calls {
		case 1:
			resp.Index = 100
			for id, a := range s.allocs {
				resp.Allocs[id] = a.AllocModifyIndex
			}
		case 2:
			resp.Index = 90
			for id, a := range s.allocs {
				if a.AllocModifyIndex < 90 {
					resp.Allocs[id] = a.AllocModifyIndex
				}
			}
		default:
			resp.Index = 110
			for id, a := range s.allocs {
				resp.Allocs[id] = a.AllocModifyIndex
			}
		}
		return nil
	case "Alloc.GetAllocs":
		req, ok := args.(*structs.AllocsGetRequest)
		if !ok {
			return fmt.Errorf("unexpected request type %T", args)
		}
		resp, ok := reply.(*structs.AllocsGetResponse)
		if !ok {
			return fmt.Errorf("unexpected reply type %T", reply)
		}
		for _, id := range req.AllocIDs {
			resp.Allocs = append(resp.Allocs, s.allocs[id].Copy())
		}
		resp.Index = 110
		return nil
	default:
		return fmt.Errorf("unexpected method %q", method)
	}
}

// TestClient_WatchAllocations_IgnoresStaleServer makes sure that the client
// ignores an answer from a stale server. A stale answer has an index below
// the index the client saw before, and it does not have the newer
// allocations. An old bug sent the answer to runAllocs, which then stopped
// the allocations that were not in it.
func TestClient_WatchAllocations_IgnoresStaleServer(t *testing.T) {
	ci.Parallel(t)

	older := mock.Alloc()
	older.AllocModifyIndex = 50
	newer := mock.Alloc()
	newer.AllocModifyIndex = 95
	server := &staleAllocServer{allocs: map[string]*structs.Allocation{
		older.ID: older,
		newer.ID: newer,
	}}

	c := &Client{
		config: &config.Config{
			Region:     "global",
			DevMode:    true,
			Node:       mock.Node(),
			RPCHandler: server,
		},
		logger:        hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "client", Output: hclog.DefaultOutput, Level: hclog.Debug}),
		allocs:        map[string]interfaces.AllocRunner{},
		invalidAllocs: map[string]struct{}{},
		registeredCh:  make(chan struct{}),
		shutdownCh:    make(chan struct{}),
	}
	close(c.registeredCh)
	t.Cleanup(func() { close(c.shutdownCh) })

	updates := make(chan *allocUpdates, 1)
	go c.watchAllocations(updates)

	next := func() *allocUpdates {
		select {
		case u := <-updates:
			return u
		case <-time.After(10 * time.Second):
			t.Fatal("no allocation update")
			return nil
		}
	}
	known := func(u *allocUpdates, id string) bool {
		_, pulled := u.pulled[id]
		_, filtered := u.filtered[id]
		return pulled || filtered
	}

	first := next()
	must.True(t, known(first, older.ID))
	must.True(t, known(first, newer.ID))

	second := next()
	must.True(t, known(second, newer.ID),
		must.Sprint("the client used a stale answer that does not have a running allocation"))

	server.l.Lock()
	defer server.l.Unlock()
	must.Eq(t, []uint64{0, 100, 100}, server.minSeen[:3])
}

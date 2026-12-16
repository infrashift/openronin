// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package consul

import (
	"context"
	"time"

	"github.com/infrashift/openronin/helper"
)

// waitForConsul closes done when the Consul agent answers for the first time, or
// when ctx ends. The time between two attempts increases to a limit.
func waitForConsul(ctx context.Context, client AgentAPI, done chan struct{}) {
	const (
		baseline = time.Second
		limit    = 20 * time.Second
	)

	defer close(done)

	timer, stop := helper.NewSafeTimer(limit)
	defer stop()

	_, err := client.Self()
	for pause := baseline; err != nil; pause = min(4*pause, limit) {
		timer.Reset(pause)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		_, err = client.Self()
	}
}

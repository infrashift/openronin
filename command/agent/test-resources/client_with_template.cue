// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

import "time"

Client: {
	Enabled: true
	TemplateConfig: {
		MaxStale:           5 * time.Minute
		BlockQueryWaitTime: 90 * time.Second
		Wait: {
			Min: 2 * time.Second
			Max: 1 * time.Minute
		}
		WaitBounds: {
			Min: 2 * time.Second
			Max: 1 * time.Minute
		}
		ConsulRetry: {
			Attempts:   5
			Backoff:    5 * time.Second
			MaxBackoff: 10 * time.Second
		}
		VaultRetry: {
			Attempts:   10
			Backoff:    15 * time.Second
			MaxBackoff: 20 * time.Second
		}
		NomadRetry: {
			Attempts:   15
			Backoff:    20 * time.Second
			MaxBackoff: 25 * time.Second
		}
	}
}

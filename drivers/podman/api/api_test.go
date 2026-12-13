// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"log/slog"
)

func newApi() *API {
	return NewClient(slog.Default(), DefaultClientConfig())
}

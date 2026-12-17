// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func newApi() *API {
	return NewClient(slog.Default(), DefaultClientConfig())
}

// requirePodman skips the test when the default Podman socket does not exist,
// for example on a CI runner without Podman.
func requirePodman(t *testing.T) {
	t.Helper()
	path := strings.TrimPrefix(DefaultClientConfig().SocketPath, "unix://")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("the test needs the Podman socket %s: %v", path, err)
	}
}

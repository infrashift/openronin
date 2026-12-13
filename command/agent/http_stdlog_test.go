// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/stretchr/testify/require"
)

func TestHttpServerLoggerFilters_Level_Info(t *testing.T) {
	ci.Parallel(t)

	var buf bytes.Buffer
	logger := logging.New(logging.NewHandler(&buf, false, slog.LevelInfo), "testlog")

	stdlogger := newHTTPServerLogger(logger)

	// spurious logging would be filtered out
	stdlogger.Printf("spurious logging: %v", "arg")
	require.Empty(t, buf.String())

	// panics are included
	stdlogger.Printf("panic while processing: %v", "endpoint")
	require.Contains(t, buf.String(), `level=ERROR msg="panic while processing: endpoint" logger=testlog`)

}

func TestHttpServerLoggerFilters_Level_Trace(t *testing.T) {
	ci.Parallel(t)

	var buf bytes.Buffer
	logger := logging.New(logging.NewHandler(&buf, false, logging.LevelTrace), "testlog")

	stdlogger := newHTTPServerLogger(logger)

	// spurious logging will be included as Trace level
	stdlogger.Printf("spurious logging: %v", "arg")
	require.Contains(t, buf.String(), `level=TRACE msg="spurious logging: arg" logger=testlog`)

	stdlogger.Printf("panic while processing: %v", "endpoint")
	require.Contains(t, buf.String(), `level=ERROR msg="panic while processing: endpoint" logger=testlog`)

}

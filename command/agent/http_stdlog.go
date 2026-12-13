// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"log"
	"log/slog"

	"github.com/infrashift/openronin/helper/logging"
)

func newHTTPServerLogger(logger *slog.Logger) *log.Logger {
	return log.New(&httpServerLoggerAdapter{logger}, "", 0)
}

// a logger adapter that forwards http server logs as a Trace level
// hclog log entries. Logs related to panics are forwarded with Error level.
//
// HTTP server logs are typically spurious as they represent HTTP
// client errors (e.g. TLS handshake failures).
type httpServerLoggerAdapter struct {
	logger *slog.Logger
}

func (l *httpServerLoggerAdapter) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("panic")) {
		str := string(bytes.TrimRight(data, " \t\n"))
		l.logger.Error(str)
	} else if logging.IsTrace(l.logger) {
		str := string(bytes.TrimRight(data, " \t\n"))
		logging.Trace(l.logger, str)
	}

	return len(data), nil
}

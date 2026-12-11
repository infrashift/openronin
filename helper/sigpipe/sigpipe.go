// SPDX-License-Identifier: MPL-2.0

// Package sigpipe keeps a helper process alive after a write to a broken pipe.
package sigpipe

import (
	"os"
	"os/signal"
	"syscall"
)

// Handle makes a write to a broken pipe return an EPIPE error, so the write
// does not stop the process. The Go runtime stops a process that writes to a
// broken pipe on standard output or standard error. It does not do this when
// the process receives SIGPIPE through `signal.Notify`. The executor and
// logmon processes write logs to pipes of the client. After a client restart
// these pipes have no reader.
//
// Handle does not use `signal.Ignore`, because an ignored signal stays ignored
// in a child process. Tasks must start with the default action for SIGPIPE.
func Handle() {
	// The signal package does not block when the channel is full, so no
	// code reads the channel.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
}

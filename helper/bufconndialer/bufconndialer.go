// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package bufconndialer gives an in-memory listener and a dialer for it.
// consul-template uses the dialer to connect to the Task API of the agent
// without a socket. The listener uses net.Pipe in place of the bufconn
// package of gRPC, so OpenRonin does not need the gRPC module.
package bufconndialer

import (
	"context"
	"errors"
	"net"
	"sync"
)

// BufConnWrapper implements consul-template's TransportDialer. It dials the
// in-memory listener.
type BufConnWrapper struct {
	listener *memListener
}

// New returns a new in-memory listener and a BufConnWrapper that dials it.
func New() (net.Listener, *BufConnWrapper) {
	ln := &memListener{
		conns: make(chan net.Conn),
		done:  make(chan struct{}),
	}
	return ln, &BufConnWrapper{listener: ln}
}

// Dial connects to the listener (satisfies consul-template's
// TransportDialer interface). It returns the client side of the connection.
func (bcl *BufConnWrapper) Dial(_, _ string) (net.Conn, error) {
	return bcl.listener.dial(context.Background())
}

// DialContext connects to the listener (satisfies consul-template's
// TransportDialer interface). It returns the client side of the connection.
func (bcl *BufConnWrapper) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	return bcl.listener.dial(ctx)
}

// memListener is a net.Listener for connections in memory. Each connection
// is a net.Pipe.
type memListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

// Accept waits for the next connection. It returns net.ErrClosed after
// Close.
func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

// Close stops the listener. Accept and dial return net.ErrClosed after
// Close.
func (l *memListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

// Addr returns the address of the listener.
func (l *memListener) Addr() net.Addr { return memAddr{} }

// dial makes a connection and gives its server side to Accept. It waits
// until Accept takes the connection, the listener closes or ctx stops.
func (l *memListener) dial(ctx context.Context) (net.Conn, error) {
	server, client := net.Pipe()
	select {
	case l.conns <- server:
		return client, nil
	case <-l.done:
		return nil, closePipe(server, client, net.ErrClosed)
	case <-ctx.Done():
		return nil, closePipe(server, client, ctx.Err())
	}
}

// closePipe closes the two sides of a pipe. It returns cause, joined with
// the errors of Close.
func closePipe(server, client net.Conn, cause error) error {
	return errors.Join(cause, server.Close(), client.Close())
}

// memAddr is the address of a memListener.
type memAddr struct{}

// Network returns the name of the network.
func (memAddr) Network() string { return "memory" }

// String returns the address.
func (memAddr) String() string { return "memory" }

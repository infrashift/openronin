// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package bufconndialer

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestBufConnDialer asserts that bufconndialer creates a dialer connected to a
// listener.
func TestBufConnDialer(t *testing.T) {
	listener, dialer := New()

	cleanup := make(chan struct{})
	go func() {
		defer close(cleanup)
		for {
			conn, err := listener.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}

				t.Errorf("error accepting connection: %v", err)
				return
			}

			n, err := conn.Write([]byte("ok"))
			if err != nil {
				t.Errorf("error writing to connection after %d bytes: %v", n, err)
				return
			}
			if err := conn.Close(); err != nil {
				t.Errorf("error closing connection: %v", err)
				return
			}
		}
	}()

	conn, err := dialer.Dial("anything", "goes")
	require.NoError(t, err)

	buf := make([]byte, 2)
	_, err = conn.Read(buf)
	require.NoError(t, err)
	require.Equal(t, "ok", string(buf))

	_, err = conn.Read(buf)
	require.EqualError(t, err, io.EOF.Error())

	listener.Close()
	<-cleanup
}

// TestBufConnDialer_Closed checks that dial and Accept stop after Close.
func TestBufConnDialer_Closed(t *testing.T) {
	listener, dialer := New()
	require.NoError(t, listener.Close())
	require.NoError(t, listener.Close())

	_, err := dialer.Dial("anything", "goes")
	require.ErrorIs(t, err, net.ErrClosed)
	_, err = listener.Accept()
	require.ErrorIs(t, err, net.ErrClosed)
	require.Equal(t, "memory", listener.Addr().String())
}

// TestBufConnDialer_Context checks that DialContext stops when nothing
// accepts and the context ends.
func TestBufConnDialer_Context(t *testing.T) {
	listener, dialer := New()
	defer func() { require.NoError(t, listener.Close()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := dialer.DialContext(ctx, "anything", "goes")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

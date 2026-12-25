// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/structs"
)

// TestRestoreStream_ServerError makes sure that the caller of a snapshot
// restore gets the error of the server when the server stops before it reads
// the snapshot. The input goroutine has an error at the same time, because the
// server closed the pipe. An old bug could give that error to the caller. The
// test does many tries, because the order of the two errors can change.
func TestRestoreStream_ServerError(t *testing.T) {
	ci.Parallel(t)

	agent := &HTTPServer{logger: slog.New(slog.DiscardHandler)}
	snapshot := make([]byte, 64*1024)
	handler := func(conn io.ReadWriteCloser) {
		var args structs.SnapshotRestoreRequest
		if err := codec.NewDecoder(conn, structs.MsgpackHandle).Decode(&args); err != nil {
			t.Errorf("read the request: %v", err)
		}
		if err := codec.NewEncoder(conn, structs.MsgpackHandle).Encode(&structs.SnapshotRestoreResponse{
			ErrorCode: 403,
			ErrorMsg:  "Permission denied",
		}); err != nil {
			t.Errorf("send the response: %v", err)
		}
		if err := conn.Close(); err != nil {
			t.Errorf("close the pipe: %v", err)
		}
	}

	const tries = 2000
	for range tries {
		err := agent.restoreStream(t.Context(), bytes.NewReader(snapshot), &structs.SnapshotRestoreRequest{}, handler)
		var codedErr HTTPCodedError
		must.True(t, errors.As(err, &codedErr), must.Sprintf("got %v", err))
		must.Eq(t, "Permission denied", codedErr.Error())
		must.Eq(t, 403, codedErr.Code())
	}
}

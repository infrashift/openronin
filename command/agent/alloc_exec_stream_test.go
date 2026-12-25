// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/go-msgpack/codec"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	cstructs "github.com/infrashift/openronin/client/structs"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/nomad/structs"
)

// execHandler gives an RPC handler that reads the exec request, sends res and
// closes the stream.
func execHandler(t *testing.T, res *cstructs.StreamErrWrapper) structs.StreamingRpcHandler {
	return func(pipe io.ReadWriteCloser) {
		var args cstructs.AllocExecRequest
		if err := codec.NewDecoder(pipe, structs.MsgpackHandle).Decode(&args); err != nil {
			t.Errorf("read the request: %v", err)
		}
		if err := codec.NewEncoder(pipe, structs.MsgpackHandle).Encode(res); err != nil {
			t.Errorf("send the result: %v", err)
		}
		if err := pipe.Close(); err != nil {
			t.Errorf("close the pipe: %v", err)
		}
	}
}

// execStreamConn starts a server that connects each websocket to handler, and
// returns a client connection. The client sends the end of its input at once,
// as "ronin alloc exec" does with an empty stdin.
func execStreamConn(t *testing.T, handler structs.StreamingRpcHandler) *websocket.Conn {
	t.Helper()

	agent := &HTTPServer{logger: slog.New(slog.DiscardHandler)}
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		if err = agent.execStream(r.Context(), ws, &cstructs.AllocExecRequest{}, handler); err != nil {
			t.Logf("exec stream: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	must.NoError(t, err)
	must.NoError(t, resp.Body.Close())
	must.NoError(t, conn.WriteMessage(websocket.TextMessage, []byte(`{"stdin":{"close":true}}`)))
	return conn
}

// TestExecStream_SlowClient makes sure that the client gets all the output
// when the exec stops before the client reads the output. The input goroutine
// then has an error, because the handler closed the pipe. An old bug closed
// the websocket after this error, and the client lost the output.
func TestExecStream_SlowClient(t *testing.T) {
	ci.Parallel(t)

	payload := []byte(strings.Repeat("x", 16*1024*1024))
	stopped := make(chan struct{})
	handler := execHandler(t, &cstructs.StreamErrWrapper{Payload: payload})
	conn := execStreamConn(t, func(pipe io.ReadWriteCloser) {
		defer close(stopped)
		handler(pipe)
	})

	// The payload is larger than the socket buffers, so the agent still
	// writes it when the handler stops.
	<-stopped
	time.Sleep(200 * time.Millisecond)

	_, got, err := conn.ReadMessage()
	must.NoError(t, err)
	must.Eq(t, len(payload), len(got))
	_, _, err = conn.ReadMessage()
	must.True(t, websocket.IsCloseError(err, websocket.CloseNormalClosure), must.Sprintf("got %v", err))
	must.NoError(t, conn.Close())
}

// TestExecStream_HandlerError makes sure that the client gets the error of
// the handler. The input goroutine has an error at the same time. The test
// does many tries, because the order of the two errors can change.
func TestExecStream_HandlerError(t *testing.T) {
	ci.Parallel(t)

	const tries = 300
	handler := execHandler(t, &cstructs.StreamErrWrapper{
		Error: cstructs.NewRpcError(errors.New("unknown allocation"), pointer.Of(int64(404))),
	})
	for range tries {
		conn := execStreamConn(t, handler)
		_, _, err := conn.ReadMessage()
		var closeErr *websocket.CloseError
		must.True(t, errors.As(err, &closeErr), must.Sprintf("got %v", err))
		must.Eq(t, "unknown allocation", closeErr.Text)
		must.NoError(t, conn.Close())
	}
}

// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestWriteWSClose_ConcurrentWithData makes sure that a close message does
// not panic when a different goroutine writes data at the same time. An old
// bug sent the close message of alloc exec with WriteMessage, which panics on
// a concurrent write.
func TestWriteWSClose_ConcurrentWithData(t *testing.T) {
	ci.Parallel(t)

	upgrader := websocket.Upgrader{}
	payload := []byte(strings.Repeat("x", 1024*1024))
	startRead := make(chan struct{})
	closeErr := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() {
			if wsErr := ws.Close(); wsErr != nil {
				t.Logf("close: %v", wsErr)
			}
		}()
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := 0; i < 8; i++ {
				if ws.WriteMessage(websocket.TextMessage, payload) != nil {
					return
				}
			}
		}()
		// The client does not read yet, so the data write blocks in the
		// middle of a frame. The close message comes during that write.
		time.Sleep(200 * time.Millisecond)
		go func() { closeErr <- writeWSClose(ws, websocket.CloseInternalServerErr, "error") }()
		time.Sleep(50 * time.Millisecond)
		close(startRead)
		<-done
	}))
	t.Cleanup(srv.Close)

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	must.NoError(t, err)
	must.NoError(t, resp.Body.Close())
	<-startRead
	for {
		if _, _, readErr := conn.ReadMessage(); readErr != nil {
			break
		}
	}
	must.NoError(t, conn.Close())
	must.NoError(t, <-closeErr)
}

// TestTruncateCloseText checks that the text of a close message fits in a
// control frame and stays valid UTF-8.
func TestTruncateCloseText(t *testing.T) {
	ci.Parallel(t)

	must.Eq(t, "short", truncateCloseText("short"))
	long := strings.Repeat("é", 100)
	got := truncateCloseText(long)
	must.LessEq(t, wsMaxCloseText, len(got))
	must.True(t, utf8.ValidString(got))
	must.Len(t, 125, websocket.FormatCloseMessage(1011, truncateCloseText(strings.Repeat("a", 500))))
}

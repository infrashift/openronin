// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

// wsCloseTimeout is the maximum time to send a websocket close message.
const wsCloseTimeout = 5 * time.Second

// wsMaxCloseText is the maximum size of the text in a close message. A
// control frame has a payload of 125 bytes or less, and the code uses 2.
const wsMaxCloseText = 123

// writeWSClose sends a close message with code and text on ws. A different
// goroutine can write a data message at the same time. WriteMessage panics
// on a concurrent write, but WriteControl is safe with other writes.
func writeWSClose(ws *websocket.Conn, code int, text string) error {
	msg := websocket.FormatCloseMessage(code, truncateCloseText(text))
	return ws.WriteControl(websocket.CloseMessage, msg, time.Now().Add(wsCloseTimeout))
}

// truncateCloseText cuts text to wsMaxCloseText bytes or less, at the start
// of a UTF-8 character.
func truncateCloseText(text string) string {
	if len(text) <= wsMaxCloseText {
		return text
	}
	end := wsMaxCloseText
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}

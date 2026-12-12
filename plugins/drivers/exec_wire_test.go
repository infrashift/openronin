// SPDX-License-Identifier: MPL-2.0

package drivers

import (
	"bytes"
	"testing"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/infrashift/openronin/ci"
	nstructs "github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

// TestExecStreaming_ResponseWire checks the JSON form of an exec response
// frame. The CLI and the API read these field names.
func TestExecStreaming_ResponseWire(t *testing.T) {
	ci.Parallel(t)

	var buf bytes.Buffer
	enc := codec.NewEncoder(&buf, nstructs.JsonHandle)

	msgs := []*ExecTaskStreamingResponseMsg{
		{Stdout: &ExecTaskStreamingIOOperation{Data: []byte("out")}},
		{Stderr: &ExecTaskStreamingIOOperation{Close: true}},
		{Exited: true, Result: &ExecTaskStreamingExitResult{ExitCode: 3, Signal: 9, OomKilled: true}},
	}
	for _, m := range msgs {
		must.NoError(t, enc.Encode(m))
	}
	must.Eq(t, `{"stdout":{"data":"b3V0"}}{"stderr":{"close":true}}{"exited":true,"result":{"exit_code":3,"oom_killed":true,"signal":9}}`, buf.String())
}

// TestExecStreaming_RequestWire checks that a request keeps its fields in a
// msgpack round trip with the RPC handle.
func TestExecStreaming_RequestWire(t *testing.T) {
	ci.Parallel(t)

	in := &ExecTaskStreamingRequestMsg{
		Setup:   &ExecTaskStreamingRequestSetup{TaskId: "web", Command: []string{"/bin/sh"}, Tty: true},
		TtySize: &ExecTaskStreamingRequestTerminalSize{Height: 40, Width: 120},
		Stdin:   &ExecTaskStreamingIOOperation{Data: []byte("in"), Close: true},
	}
	var buf bytes.Buffer
	must.NoError(t, codec.NewEncoder(&buf, nstructs.MsgpackHandle).Encode(in))

	// The keys are the Go field names, because the RPC handle reads only
	// the codec tags.
	for _, key := range []string{"Setup", "TtySize", "Stdin", "TaskId", "Command", "Tty", "Height", "Width", "Data", "Close"} {
		must.True(t, bytes.Contains(buf.Bytes(), []byte(key)), must.Sprintf("key %q is not in the message", key))
	}

	out := new(ExecTaskStreamingRequestMsg)
	must.NoError(t, codec.NewDecoder(&buf, nstructs.MsgpackHandle).Decode(out))
	must.Eq(t, "web", out.Setup.TaskId)
	must.Eq(t, []string{"/bin/sh"}, out.Setup.Command)
	must.True(t, out.Setup.Tty)
	must.Eq(t, int32(40), out.TtySize.Height)
	must.Eq(t, int32(120), out.TtySize.Width)
	must.Eq(t, []byte("in"), out.Stdin.Data)
	must.True(t, out.Stdin.Close)
}

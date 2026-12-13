// SPDX-License-Identifier: MPL-2.0

package drivers

// The exec messages below have the field names and the JSON names of the
// protobuf messages of Nomad 1.6.1. The RPC sends a request as msgpack with
// the Go field names. It sends a response frame as JSON with the json tags.
// The CLI and the API read these names.

// ExecTaskStreamingRequestMsg is one message from the user to an exec
// session: the setup, a new terminal size or input.
type ExecTaskStreamingRequestMsg struct {
	Setup   *ExecTaskStreamingRequestSetup        `json:"setup,omitempty"`
	TtySize *ExecTaskStreamingRequestTerminalSize `json:"tty_size,omitempty"`
	Stdin   *ExecTaskStreamingIOOperation         `json:"stdin,omitempty"`
}

// ExecTaskStreamingRequestSetup is the first message of an exec session.
type ExecTaskStreamingRequestSetup struct {
	TaskId  string   `json:"task_id,omitempty"` //nolint:revive // The wire name of Nomad 1.6.1.
	Command []string `json:"command,omitempty"`
	Tty     bool     `json:"tty,omitempty"`
}

// ExecTaskStreamingRequestTerminalSize is the size of the terminal of an
// exec session.
type ExecTaskStreamingRequestTerminalSize struct {
	Height int32 `json:"height,omitempty"`
	Width  int32 `json:"width,omitempty"`
}

// ExecTaskStreamingIOOperation is data of a stream, or the end of a stream.
type ExecTaskStreamingIOOperation struct {
	Data  []byte `json:"data,omitempty"`
	Close bool   `json:"close,omitempty"`
}

// ExecTaskStreamingResponseMsg is one message from an exec session to the
// user: output or the result.
type ExecTaskStreamingResponseMsg struct {
	Stdout *ExecTaskStreamingIOOperation `json:"stdout,omitempty"`
	Stderr *ExecTaskStreamingIOOperation `json:"stderr,omitempty"`
	Exited bool                          `json:"exited,omitempty"`
	Result *ExecTaskStreamingExitResult  `json:"result,omitempty"`
}

// ExecTaskStreamingExitResult is the exit status of the command of an exec
// session.
type ExecTaskStreamingExitResult struct {
	ExitCode  int32 `json:"exit_code,omitempty"`
	Signal    int32 `json:"signal,omitempty"`
	OomKilled bool  `json:"oom_killed,omitempty"`
}

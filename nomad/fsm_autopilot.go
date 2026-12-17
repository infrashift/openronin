// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/hashicorp/go-msgpack/codec"
	"github.com/hashicorp/raft"
)

// persistAutopilotConfig writes the autopilot configuration to the snapshot.
// Without it, a server that restores the snapshot has no configuration, and
// the leader writes the values of its agent file again. Then a change of
// `ronin operator autopilot set-config` goes back to the file value.
func (s *nomadSnapshot) persistAutopilotConfig(sink raft.SnapshotSink, encoder *codec.Encoder) error {
	_, config, err := s.snap.AutopilotConfig()
	if err != nil {
		return err
	}
	if config == nil {
		return nil
	}
	if _, err := sink.Write([]byte{byte(AutopilotConfigSnapshot)}); err != nil {
		return err
	}
	return encoder.Encode(config)
}

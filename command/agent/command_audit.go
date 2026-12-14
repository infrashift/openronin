// SPDX-License-Identifier: MPL-2.0

package agent

// checkAuditSettings returns a message when the Audit block is not correct
// (ADR-0041).
func checkAuditSettings(config *Config) string {
	if err := config.Audit.WithDefaults(config.DataDir).Check(); err != nil {
		return err.Error()
	}
	return ""
}

// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
)

// maxLineAttrs is the largest number of attributes that WriteJSONLine
// copies from one line.
const maxLineAttrs = 64

// WriteJSONLine writes one log line of a helper process to logger. A JSON
// line from a slog JSON handler keeps its level, its message and its
// attributes. The time and the logger name of the line are not copied,
// because logger adds its own. Any other line becomes an info message with
// the text of the line, for example the text of a panic.
func WriteJSONLine(logger *slog.Logger, line []byte) {
	text := strings.TrimSpace(string(line))
	if text == "" {
		return
	}
	fields := map[string]any{}
	if !strings.HasPrefix(text, "{") || json.Unmarshal([]byte(text), &fields) != nil {
		writeRecord(logger.Handler(), slog.LevelInfo, text, nil)
		return
	}
	level := slog.LevelInfo
	if name, ok := fields[slog.LevelKey].(string); ok {
		if parsed, err := ParseLevel(name); err == nil && parsed != LevelOff {
			level = parsed
		}
	}
	msg, _ := fields[slog.MessageKey].(string) //nolint:errcheck // A line with no message gets an empty message.
	writeRecord(logger.Handler(), level, msg, lineAttrs(fields))
}

// lineAttrs returns the attributes of a decoded JSON line in key order. It
// leaves out the keys that slog writes for each record.
func lineAttrs(fields map[string]any) []slog.Attr {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		switch key {
		case slog.TimeKey, slog.LevelKey, slog.MessageKey, NameKey:
			continue
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	keys = keys[:min(len(keys), maxLineAttrs)]
	attrs := make([]slog.Attr, 0, len(keys))
	for _, key := range keys {
		attrs = append(attrs, slog.Any(key, fields[key]))
	}
	return attrs
}

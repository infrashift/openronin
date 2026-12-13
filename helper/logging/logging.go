// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package logging

import (
	"errors"
	"log/slog"
)

// errNoInput is the error of the methods that read input from the user.
//
// semscope: allow(NASA-P10-06) A sentinel error must be a package value, so callers can check it with errors.Is.
var errNoInput = errors.New("this user interface writes log messages and cannot read input")

// LogUI is a cli.Ui that writes each output as a log message. It cannot read
// input, so Ask and AskSecret return an error.
type LogUI struct {
	Log *slog.Logger
}

// Ask returns an error.
func (l *LogUI) Ask(_ string) (string, error) {
	return "", errNoInput
}

// AskSecret returns an error.
func (l *LogUI) AskSecret(_ string) (string, error) {
	return "", errNoInput
}

// Output writes message at the info level.
func (l *LogUI) Output(message string) {
	l.Log.Info(message)
}

// Info writes message at the info level.
func (l *LogUI) Info(message string) {
	l.Log.Info(message)
}

// Error writes message at the error level.
func (l *LogUI) Error(message string) {
	l.Log.Error(message)
}

// Warn writes message at the warn level.
func (l *LogUI) Warn(message string) {
	l.Log.Warn(message)
}

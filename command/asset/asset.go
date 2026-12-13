// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package asset

import _ "embed"

//go:embed example.cue
var JobExample []byte

//go:embed example-short.cue
var JobExampleShort []byte

//go:embed connect.cue
var JobConnect []byte

//go:embed connect-short.cue
var JobConnectShort []byte

//go:embed pool.cue
var NodePoolSpec []byte

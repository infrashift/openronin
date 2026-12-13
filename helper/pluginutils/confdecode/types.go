// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package confdecode

import (
	"github.com/hashicorp/go-msgpack/codec"
)

// MapStrInt is a map[string]int. In msgpack it is a list of maps, as in
// Nomad 0.8, where each HCL block gave one map. Decode merges the maps.
type MapStrInt map[string]int

// CodecEncodeSelf encodes the map as a list with one map.
func (s *MapStrInt) CodecEncodeSelf(enc *codec.Encoder) {
	v := []map[string]int{*s}
	enc.MustEncode(v)
}

// CodecDecodeSelf decodes a list of maps and merges them.
func (s *MapStrInt) CodecDecodeSelf(dec *codec.Decoder) {
	ms := []map[string]int{}
	dec.MustDecode(&ms)

	r := map[string]int{}
	for _, m := range ms {
		for k, v := range m {
			r[k] = v
		}
	}
	*s = r
}

// MapStrStr is a map[string]string. In msgpack it is a list of maps, as in
// Nomad 0.8, where each HCL block gave one map. Decode merges the maps.
type MapStrStr map[string]string

// CodecEncodeSelf encodes the map as a list with one map.
func (s *MapStrStr) CodecEncodeSelf(enc *codec.Encoder) {
	v := []map[string]string{*s}
	enc.MustEncode(v)
}

// CodecDecodeSelf decodes a list of maps and merges them.
func (s *MapStrStr) CodecDecodeSelf(dec *codec.Decoder) {
	ms := []map[string]string{}
	dec.MustDecode(&ms)

	r := map[string]string{}
	for _, m := range ms {
		for k, v := range m {
			r[k] = v
		}
	}
	*s = r
}

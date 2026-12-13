// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package confdecode

import (
	"testing"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/shoenig/test/must"
)

type mapConfig struct {
	Ports  MapStrInt `codec:"ports"`
	Labels MapStrStr `codec:"labels"`
}

// TestMapTypes_Forms decodes each form of a map in a job or an older HCL
// job. The forms are one object, a list of objects with one key each, and a
// list of objects with more keys.
func TestMapTypes_Forms(t *testing.T) {
	want := mapConfig{
		Ports:  MapStrInt{"http": 80, "https": 443, "ssh": 25},
		Labels: MapStrStr{"a": "1", "b": "2", "c": "3"},
	}
	cases := map[string]string{
		"object":               `{"ports": {"http": 80, "https": 443, "ssh": 25}, "labels": {"a": "1", "b": "2", "c": "3"}}`,
		"list of map entries":  `{"ports": [{"http": 80}, {"https": 443}, {"ssh": 25}], "labels": [{"a": "1"}, {"b": "2"}, {"c": "3"}]}`,
		"list with one object": `{"ports": [{"http": 80, "https": 443, "ssh": 25}], "labels": [{"a": "1", "b": "2", "c": "3"}]}`,
		"list of objects":      `{"ports": [{"http": 80, "https": 443}, {"ssh": 25}], "labels": [{"a": "1", "b": "2"}, {"c": 3}]}`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			var out mapConfig
			must.NoError(t, Decode(fromJSON(t, src), &out))
			must.Eq(t, want, out)
		})
	}
}

// TestMapTypes_Msgpack checks the msgpack round trip from the task runner
// to the driver: a map is a list with one map.
func TestMapTypes_Msgpack(t *testing.T) {
	h := &codec.MsgpackHandle{RawToString: true}
	h.TypeInfos = codec.NewTypeInfos([]string{"codec"})

	in := mapConfig{
		Ports:  MapStrInt{"http": 80},
		Labels: MapStrStr{"a": "1"},
	}
	var buf []byte
	must.NoError(t, codec.NewEncoderBytes(&buf, h).Encode(&in))

	var out mapConfig
	must.NoError(t, codec.NewDecoderBytes(buf, h).Decode(&out))
	must.Eq(t, in, out)
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package confdecode

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-msgpack/codec"
	"github.com/shoenig/test/must"
)

type testDevice struct {
	HostPath      string `codec:"host_path"`
	ContainerPath string `codec:"container_path"`
}

type testLogging struct {
	Type   string            `codec:"type"`
	Config map[string]string `codec:"config"`
}

type testCommon struct {
	RunFor string `codec:"run_for"`
}

type testConfig struct {
	testCommon

	Image     string        `codec:"image" ronin:"required"`
	Args      []string      `codec:"args"`
	PidsLimit int64         `codec:"pids_limit"`
	Period    uint64        `codec:"period"`
	Ratio     float64       `codec:"ratio"`
	Init      bool          `codec:"init"`
	Port      int16         `codec:"port"`
	Timeout   time.Duration `codec:"timeout"`
	PortMap   MapStrInt     `codec:"port_map"`
	Labels    MapStrStr     `codec:"labels"`
	Devices   []testDevice  `codec:"devices"`
	Logging   testLogging   `codec:"logging"`
	Exec      *testCommon   `codec:"exec"`
	Any       any           `codec:"any"`
	Skipped   string        `codec:"-"`
}

// fromJSON decodes a JSON object as the API decodes a task config.
func fromJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	must.NoError(t, json.Unmarshal([]byte(s), &m))
	return m
}

func TestDecode_Values(t *testing.T) {
	src := fromJSON(t, `{
		"image": "redis:7",
		"run_for": "10s",
		"args": ["-p", 6379],
		"pids_limit": 100,
		"period": "1000",
		"ratio": "0.5",
		"init": "true",
		"port": 8080,
		"timeout": 5000000000,
		"port_map": [{"http": 80}, {"https": "443"}],
		"labels": {"team": "web", "tier": 1},
		"devices": [{"host_path": "/dev/a", "container_path": "/dev/b"}],
		"logging": [{"type": "json-file", "config": {"max-size": "10m"}}],
		"exec": {"run_for": "1s"},
		"any": ["/bin/sh", "-c"]
	}`)

	out := testConfig{PidsLimit: 7, Init: false}
	must.NoError(t, Decode(src, &out))

	must.Eq(t, testConfig{
		testCommon: testCommon{RunFor: "10s"},
		Image:      "redis:7",
		Args:       []string{"-p", "6379"},
		PidsLimit:  100,
		Period:     1000,
		Ratio:      0.5,
		Init:       true,
		Port:       8080,
		Timeout:    5 * time.Second,
		PortMap:    MapStrInt{"http": 80, "https": 443},
		Labels:     MapStrStr{"team": "web", "tier": "1"},
		Devices:    []testDevice{{HostPath: "/dev/a", ContainerPath: "/dev/b"}},
		Logging:    testLogging{Type: "json-file", Config: map[string]string{"max-size": "10m"}},
		Exec:       &testCommon{RunFor: "1s"},
		Any:        []any{"/bin/sh", "-c"},
	}, out)
}

func TestDecode_DefaultsAndNull(t *testing.T) {
	defaults := func() testConfig {
		return testConfig{
			Args:      []string{"default"},
			PidsLimit: 7,
			Init:      true,
			Logging:   testLogging{Type: "journald"},
		}
	}

	// An omitted key and a null value keep the default.
	for name, src := range map[string]string{
		"omitted": `{"image": "a"}`,
		"null": `{"image": "a", "args": null, "pids_limit": null, "init": null,
			"logging": null, "devices": null, "exec": null}`,
		"empty block list": `{"image": "a", "logging": []}`,
	} {
		t.Run(name, func(t *testing.T) {
			out := defaults()
			must.NoError(t, Decode(fromJSON(t, src), &out))
			want := defaults()
			want.Image = "a"
			must.Eq(t, want, out)
		})
	}

	// A value inside a block keeps the other defaults of the block.
	out := defaults()
	must.NoError(t, Decode(fromJSON(t, `{"image": "a", "logging": {"config": {"k": "v"}}}`), &out))
	must.Eq(t, testLogging{Type: "journald", Config: map[string]string{"k": "v"}}, out.Logging)
}

func TestDecode_Errors(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []string
	}{
		"required":         {src: `{}`, want: []string{"image: a value is required"}},
		"required null":    {src: `{"image": null}`, want: []string{"image: a value is required"}},
		"unknown":          {src: `{"image": "a", "imag": "b"}`, want: []string{"imag: unknown key"}},
		"skipped field":    {src: `{"image": "a", "Skipped": "x"}`, want: []string{"Skipped: unknown key"}},
		"nested unknown":   {src: `{"image": "a", "logging": {"typ": "x"}}`, want: []string{"logging.typ: unknown key"}},
		"list item":        {src: `{"image": "a", "devices": [{"host": "x"}]}`, want: []string{"devices[0].host: unknown key"}},
		"bool string":      {src: `{"image": "a", "init": "yes"}`, want: []string{`init: a bool is required, not the string "yes"`}},
		"bool number":      {src: `{"image": "a", "init": 1}`, want: []string{"init: a bool is required, not a number"}},
		"string list":      {src: `{"image": ["a"]}`, want: []string{"image: a string is required, not a list"}},
		"not whole":        {src: `{"image": "a", "pids_limit": 1.5}`, want: []string{"pids_limit: a whole number is required, not 1.5"}},
		"bad number":       {src: `{"image": "a", "pids_limit": "many"}`, want: []string{"pids_limit: a number is required, not a string"}},
		"range":            {src: `{"image": "a", "port": 70000}`, want: []string{"port: the number 70000 is out of range"}},
		"negative uint":    {src: `{"image": "a", "period": -1}`, want: []string{"period: a whole number of 0 or more is required, not -1"}},
		"list not list":    {src: `{"image": "a", "args": "x"}`, want: []string{"args: a list is required, not a string"}},
		"map not object":   {src: `{"image": "a", "labels": "x"}`, want: []string{"labels: an object is required, not a string"}},
		"two blocks":       {src: `{"image": "a", "logging": [{}, {}]}`, want: []string{"logging: only one object is allowed, not 2"}},
		"all errors":       {src: `{"init": "x", "zzz": 1}`, want: []string{"image: a value is required", "init: a bool", "zzz: unknown key"}},
		"number to string": {src: `{"image": "a", "exec": {"run_for": 1}}`, want: nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var out testConfig
			err := Decode(fromJSON(t, tc.src), &out)
			if tc.want == nil {
				must.NoError(t, err)
				return
			}
			must.Error(t, err)
			for _, w := range tc.want {
				must.StrContains(t, err.Error(), w)
			}
		})
	}
}

func TestDecode_Depth(t *testing.T) {
	type deep struct {
		Any any `codec:"any"`
	}
	src := map[string]any{"any": "x"}
	for i := 0; i < maxDepth+5; i++ {
		src = map[string]any{"any": src}
	}
	var out deep
	// An interface field takes the value as it is, at any depth.
	must.NoError(t, Decode(src, &out))

	type node struct {
		Next *node `codec:"next"`
	}
	var nested map[string]any
	for i := 0; i < maxDepth+5; i++ {
		nested = map[string]any{"next": nested}
	}
	var n node
	err := Decode(nested, &n)
	must.ErrorContains(t, err, "levels")
}

// TestDecode_HCLAgentBlocks decodes the shape that the HCL parser of the
// agent configuration gives: each block is a list of maps.
func TestDecode_HCLAgentBlocks(t *testing.T) {
	type gc struct {
		Container bool `codec:"container"`
	}
	type pluginConfig struct {
		GC        gc       `codec:"gc"`
		AllowCaps []string `codec:"allow_caps"`
	}
	src := map[string]any{
		"gc":         []map[string]any{{"container": false}},
		"allow_caps": []any{"chown"},
	}
	out := pluginConfig{GC: gc{Container: true}}
	must.NoError(t, Decode(src, &out))
	must.Eq(t, pluginConfig{GC: gc{Container: false}, AllowCaps: []string{"chown"}}, out)
}

// TestDecode_Msgpack decodes a task config after a msgpack round trip, as the
// client gets it from the server.
func TestDecode_Msgpack(t *testing.T) {
	h := &codec.MsgpackHandle{RawToString: true}
	h.MapType = nil

	var buf []byte
	in := map[string]any{"image": "a", "pids_limit": 5, "period": uint64(9), "labels": map[string]any{"k": "v"}}
	must.NoError(t, codec.NewEncoderBytes(&buf, h).Encode(in))

	var raw any
	must.NoError(t, codec.NewDecoder(bytes.NewReader(buf), h).Decode(&raw))
	obj, ok := toObject(raw)
	must.True(t, ok)

	var out testConfig
	must.NoError(t, Decode(obj, &out))
	must.Eq(t, "a", out.Image)
	must.Eq(t, 5, out.PidsLimit)
	must.Eq(t, 9, out.Period)
	must.Eq(t, MapStrStr{"k": "v"}, out.Labels)
}

// TestDecode_NamedNumber decodes a value of a named numeric type, as a Go
// test or the agent gives in a config map.
func TestDecode_NamedNumber(t *testing.T) {
	src := map[string]any{"image": "a", "timeout": 2 * time.Second, "pids_limit": time.Duration(5)}
	var out testConfig
	must.NoError(t, Decode(src, &out))
	must.Eq(t, 2*time.Second, out.Timeout)
	must.Eq(t, 5, out.PidsLimit)
}

func TestDecode_OutMustBeStructPointer(t *testing.T) {
	var s string
	must.Panic(t, func() { t.Log(Decode(map[string]any{}, &s)) })
	must.Panic(t, func() { t.Log(Decode(map[string]any{}, testConfig{})) })
}

// nameReplacer replaces "${NAME}" with "web".
type nameReplacer struct{}

func (nameReplacer) ReplaceEnv(s string) string {
	return strings.ReplaceAll(s, "${NAME}", "web")
}

func TestInterpolate(t *testing.T) {
	src := fromJSON(t, `{
		"image": "${NAME}:1",
		"args": ["${NAME}", 1, true, null],
		"labels": {"${NAME}": "${NAME}"},
		"logging": [{"type": "${NAME}"}]
	}`)

	out, err := Interpolate(src, nameReplacer{})
	must.NoError(t, err)
	must.Eq(t, map[string]any{
		"image":   "web:1",
		"args":    []any{"web", float64(1), true, nil},
		"labels":  map[string]any{"${NAME}": "web"},
		"logging": []any{map[string]any{"type": "web"}},
	}, out)

	// The source does not change.
	must.Eq(t, "${NAME}:1", src["image"])
	args, ok := src["args"].([]any)
	must.True(t, ok)
	must.Eq(t, "${NAME}", args[0])

	nilOut, err := Interpolate(nil, nameReplacer{})
	must.NoError(t, err)
	must.Nil(t, nilOut)
}

func TestInterpolate_Depth(t *testing.T) {
	src := map[string]any{"x": "y"}
	for i := 0; i < maxDepth+5; i++ {
		src = map[string]any{"x": src}
	}
	_, err := Interpolate(src, nameReplacer{})
	must.ErrorContains(t, err, "levels")
}

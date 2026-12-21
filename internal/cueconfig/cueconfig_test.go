// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"
)

type testPort struct {
	Label string
	Value int `json:"Value,omitempty"`
}

type testBase struct {
	Region string
}

type testTask struct {
	Name   string
	Config map[string]any
}

type testJob struct {
	testBase
	ID          string
	Priority    *int
	KillTimeout *time.Duration
	Meta        map[string]string
	Ports       map[string]testPort
	Tasks       []*testTask
	Hidden      string `json:"-"`
}

type testFile struct {
	Job *testJob
}

func decodeOne(t *testing.T, src string, tags ...string) (*testJob, error) {
	t.Helper()
	var f testFile
	err := Decode("test", []Text{{Name: "job.cue", Data: src}}, tags, &f)
	return f.Job, err
}

func TestDecode_Job(t *testing.T) {
	job, err := decodeOne(t, `
import "time"

Job: {
	ID:          "web"
	Region:      "global"
	Priority:    *50 | int
	KillTimeout: 2 * time.Second
	Meta: owner: "ops"
	Ports: http: {Label: "http", Value: 8080}
	Tasks: [{Name: "server", Config: {command: "/bin/true", args: ["-x"]}}]
}
`)
	must.NoError(t, err)
	must.Eq(t, "web", job.ID)
	must.Eq(t, "global", job.Region)
	must.Eq(t, 50, *job.Priority)
	must.Eq(t, 2*time.Second, *job.KillTimeout)
	must.Eq(t, map[string]string{"owner": "ops"}, job.Meta)
	must.Eq(t, 8080, job.Ports["http"].Value)
	must.Eq(t, "/bin/true", job.Tasks[0].Config["command"])
}

func TestDecode_JSON(t *testing.T) {
	job, err := decodeOne(t, `{"Job": {"ID": "web", "Tasks": [{"Name": "a"}]}}`)
	must.NoError(t, err)
	must.Eq(t, "web", job.ID)
	must.Eq(t, "a", job.Tasks[0].Name)
}

func TestDecode_Tags(t *testing.T) {
	src := `Job: {
	ID:       "web" @tag(id)
	Priority: *50 | int @tag(priority,type=int)
}`
	job, err := decodeOne(t, src, "id=web", "priority=70")
	must.NoError(t, err)
	must.Eq(t, 70, *job.Priority)

	_, err = decodeOne(t, src, "id=api")
	must.ErrorContains(t, err, "conflicting values")

	_, err = decodeOne(t, src, "region=eu")
	must.ErrorContains(t, err, `the tag "region" is not declared`)

	_, err = decodeOne(t, src, "priority=high")
	must.ErrorContains(t, err, `the tag "priority" must be an int`)
}

func TestDecode_Unify(t *testing.T) {
	var f testFile
	texts := []Text{
		{Name: "a.cue", Data: `Job: ID: "web"`},
		{Name: "b.cue", Data: `Job: Region: "eu"`},
	}
	must.NoError(t, Decode("test", texts, nil, &f))
	must.Eq(t, "eu", f.Job.Region)

	texts[1].Data = `Job: ID: "api"`
	err := Decode("test", texts, nil, &f)
	must.ErrorContains(t, err, "conflicting values")
	must.ErrorContains(t, err, "a.cue")
	must.ErrorContains(t, err, "b.cue")
}

func TestDecode_Names(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"case":        {src: `Job: id: "web"`, want: `unknown field "id"; use "ID"`},
		"unknown":     {src: `Job: Name: "web"`, want: `unknown field "Name"`},
		"top":         {src: `job: ID: "web"`, want: `unknown field "job"; use "Job"`},
		"map element": {src: `Job: Ports: http: label: "x"`, want: `unknown field "label"; use "Label"`},
		"list item":   {src: `Job: Tasks: [{name: "x"}]`, want: `unknown field "name"; use "Name"`},
		"embedded":    {src: `Job: region: "eu"`, want: `unknown field "region"; use "Region"`},
		"ignored":     {src: `Job: Hidden: "x"`, want: `unknown field "Hidden"`},
		"position":    {src: "Job: {\n\tid: \"web\"\n}", want: "job.cue:2:"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeOne(t, tc.src)
			must.ErrorContains(t, err, tc.want)
		})
	}
}

func TestDecode_Errors(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"syntax":       {src: `Job: `, want: "the text must be CUE or JSON"},
		"hcl":          {src: `job "web" {}`, want: "the text must be CUE or JSON"},
		"not concrete": {src: `Job: ID: string`, want: "incomplete"},
		"type":         {src: `Job: ID: 5`, want: "job.cue:1:6: Job.ID must be a string, not int"},
		"not a struct": {src: `[1, 2]`, want: "the top level must be a struct"},
		"import":       {src: "import \"example.com/x\"\nJob: ID: x.id", want: "the text must be CUE or JSON"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeOne(t, tc.src)
			must.ErrorContains(t, err, tc.want)
		})
	}
}

func TestDecode_Limits(t *testing.T) {
	big := "Job: ID: \"" + strings.Repeat("a", MaxTextBytes) + "\""
	_, err := decodeOne(t, big)
	must.ErrorContains(t, err, "the limit is")

	var f testFile
	must.ErrorContains(t, Decode("test", nil, nil, &f), "0 texts")
}

// TestDecode_TagReference asserts that a field can refer to a field with a
// tag, also to a hidden field.
func TestDecode_TagReference(t *testing.T) {
	src := `Job: {
	ID: "web-\(_env)"
	Meta: env: _env
	Region: Meta.env
}
_env: string @tag(env)`
	job, err := decodeOne(t, src, "env=prod")
	must.NoError(t, err)
	must.Eq(t, "web-prod", job.ID)
	must.Eq(t, "prod", job.Meta["env"])
	must.Eq(t, "prod", job.Region)
}

// TestDecode_AllProblems asserts that one error shows each problem of all the
// texts, in the order of the positions.
func TestDecode_AllProblems(t *testing.T) {
	texts := []Text{
		{Name: "a.cue", Data: `Job: {
	id:       "web"
	Region:   "eu"
	Priority: "high"
	Meta: owner: 7
	Tasks: [{name: "x"}, {Name: true}]
}`},
		{Name: "b.cue", Data: `Job: Region: "us"
Job: kill_timeout: 5
Job: KillTimeout: "30s"
Job: Hidden: string`},
	}
	var f testFile
	err := Decode("test", texts, nil, &f)
	must.Error(t, err)
	want := []string{
		`10 problems:`,
		`a.cue:2:2: unknown field "id"; use "ID"`,
		`Job.Region: conflicting values "us" and "eu":`,
		`a.cue:4:2: Job.Priority must be an integer, not string`,
		`a.cue:5:8: Job.Meta.owner must be a string, not int`,
		`a.cue:6:11: unknown field "name"; use "Name"`,
		`a.cue:6:24: Job.Tasks[1].Name must be a string, not bool`,
		`b.cue:2:6: unknown field "kill_timeout"; use "KillTimeout"`,
		`b.cue:3:6: Job.KillTimeout must be a duration, for example 30 * time.Second`,
		`b.cue:4:6: unknown field "Hidden"`,
		`Job.Hidden: incomplete value string:`,
	}
	rest := err.Error()
	for _, w := range want {
		_, after, found := strings.Cut(rest, w)
		must.True(t, found, must.Sprintf("%q is not in this order in:\n%s", w, err))
		rest = after
	}
	must.Nil(t, f.Job)
}

// TestDecode_SyntaxInEachText asserts that the error shows the syntax faults
// of each text.
func TestDecode_SyntaxInEachText(t *testing.T) {
	var f testFile
	texts := []Text{{Name: "a.cue", Data: "Job: {"}, {Name: "b.cue", Data: "Job: )"}, {Name: "c.cue", Data: `Job: ID: "x"`}}
	err := Decode("test", texts, nil, &f)
	must.ErrorContains(t, err, "a.cue:1:")
	must.ErrorContains(t, err, "b.cue:1:")
}

// TestDecode_MaxProblems asserts that an error has a limit.
func TestDecode_MaxProblems(t *testing.T) {
	var src strings.Builder
	for i := range maxProblems + 7 {
		fmt.Fprintf(&src, "Job: x%d: 1\n", i)
	}
	_, err := decodeOne(t, src.String())
	must.ErrorContains(t, err, "57 problems:")
	must.ErrorContains(t, err, "\n7 more problems")
	must.Eq(t, maxProblems+2, len(strings.Split(err.Error(), "\n")))
}

type testKinds struct {
	Small  int8
	Count  uint
	Ratio  float64
	Data   []byte
	Number json.Number
	Any    any
	Limit  *int
	Names  []string
}

// TestDecode_Kinds asserts that the type check accepts what encoding/json
// accepts, and refuses the rest with a position.
func TestDecode_Kinds(t *testing.T) {
	var ok testKinds
	src := `{"Small": -128, "Count": 3, "Ratio": 2, "Data": "aGk=", "Number": 1.5, "Any": [1], "Limit": null, "Names": null}`
	must.NoError(t, Decode("test", []Text{{Name: "k.json", Data: src}}, nil, &ok))
	must.Eq(t, testKinds{Small: -128, Count: 3, Ratio: 2, Data: []byte("hi"), Number: "1.5", Any: []any{float64(1)}}, ok)

	cases := map[string]string{
		`Small: 128`:   "k.cue:1:1: Small is out of the range of int8",
		`Count: -1`:    "k.cue:1:1: Count is out of the range of uint",
		`Limit: 1.5`:   "k.cue:1:1: Limit must be an integer, not float",
		`Ratio: "x"`:   "k.cue:1:1: Ratio must be a number, not string",
		`Names: "x"`:   "k.cue:1:1: Names must be a list, not string",
		`Data: [1]`:    "k.cue:1:1: Data must be a base64 string, not list",
		`Names: [[1]]`: "k.cue:1:9: Names[0] must be a string, not list",
	}
	for text, want := range cases {
		t.Run(text, func(t *testing.T) {
			var out testKinds
			err := Decode("test", []Text{{Name: "k.cue", Data: text}}, nil, &out)
			must.EqError(t, err, want)
		})
	}
}

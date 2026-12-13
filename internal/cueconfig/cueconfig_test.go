// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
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
		"type":         {src: `Job: ID: 5`, want: "cannot unmarshal number"},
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

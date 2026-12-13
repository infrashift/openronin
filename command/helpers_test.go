// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/infrashift/openronin/api"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/flatmap"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/internal/cueconfig"
	"github.com/kr/pretty"
	"github.com/mitchellh/cli"
	"github.com/shoenig/test/must"
	"github.com/stretchr/testify/require"
)

func TestHelpers_FormatKV(t *testing.T) {
	ci.Parallel(t)
	in := []string{"alpha|beta", "charlie|delta", "echo|"}
	out := formatKV(in)

	expect := "alpha   = beta\n"
	expect += "charlie = delta\n"
	expect += "echo    = <none>"

	if out != expect {
		t.Fatalf("expect: %s, got: %s", expect, out)
	}
}

func TestHelpers_FormatList(t *testing.T) {
	ci.Parallel(t)
	in := []string{"alpha|beta||delta"}
	out := formatList(in)

	expect := "alpha  beta  <none>  delta"

	if out != expect {
		t.Fatalf("expect: %s, got: %s", expect, out)
	}
}

func TestHelpers_NodeID(t *testing.T) {
	ci.Parallel(t)
	srv, _, _ := testServer(t, false, nil)
	defer srv.Shutdown()

	meta := Meta{Ui: cli.NewMockUi()}
	client, err := meta.Client()
	if err != nil {
		t.FailNow()
	}

	// This is because there is no client
	if _, err := getLocalNodeID(client); err == nil {
		t.Fatalf("getLocalNodeID() should fail")
	}
}

func TestHelpers_LineLimitReader_NoTimeLimit(t *testing.T) {
	ci.Parallel(t)
	helloString := `hello
world
this
is
a
test`

	noLines := "jskdfhjasdhfjkajkldsfdlsjkahfkjdsafa"

	cases := []struct {
		Input       string
		Output      string
		Lines       int
		SearchLimit int
	}{
		{
			Input:       helloString,
			Output:      helloString,
			Lines:       6,
			SearchLimit: 1000,
		},
		{
			Input: helloString,
			Output: `world
this
is
a
test`,
			Lines:       5,
			SearchLimit: 1000,
		},
		{
			Input:       helloString,
			Output:      `test`,
			Lines:       1,
			SearchLimit: 1000,
		},
		{
			Input:       helloString,
			Output:      "",
			Lines:       0,
			SearchLimit: 1000,
		},
		{
			Input:       helloString,
			Output:      helloString,
			Lines:       6,
			SearchLimit: 1, // Exceed the limit
		},
		{
			Input:       noLines,
			Output:      noLines,
			Lines:       10,
			SearchLimit: 1000,
		},
		{
			Input:       noLines,
			Output:      noLines,
			Lines:       10,
			SearchLimit: 2,
		},
	}

	for i, c := range cases {
		in := io.NopCloser(strings.NewReader(c.Input))
		limit := NewLineLimitReader(in, c.Lines, c.SearchLimit, 0)
		outBytes, err := io.ReadAll(limit)
		if err != nil {
			t.Fatalf("case %d failed: %v", i, err)
		}

		out := string(outBytes)
		if out != c.Output {
			t.Fatalf("case %d: got %q; want %q", i, out, c.Output)
		}
	}
}

type testReadCloser struct {
	data chan []byte
}

func (t *testReadCloser) Read(p []byte) (n int, err error) {
	select {
	case b, ok := <-t.data:
		if !ok {
			return 0, io.EOF
		}

		return copy(p, b), nil
	case <-time.After(10 * time.Millisecond):
		return 0, nil
	}
}

func (t *testReadCloser) Close() error {
	close(t.data)
	return nil
}

func TestHelpers_LineLimitReader_TimeLimit(t *testing.T) {
	ci.Parallel(t)
	// Create the test reader
	in := &testReadCloser{data: make(chan []byte)}

	// Set up the reader such that it won't hit the line/buffer limit and could
	// only terminate if it hits the time limit
	limit := NewLineLimitReader(in, 1000, 1000, 100*time.Millisecond)

	expected := []byte("hello world")

	errCh := make(chan error)
	resultCh := make(chan []byte)
	go func() {
		defer close(resultCh)
		defer close(errCh)
		outBytes, err := io.ReadAll(limit)
		if err != nil {
			errCh <- fmt.Errorf("ReadAll failed: %v", err)
			return
		}
		resultCh <- outBytes
	}()

	// Send the data
	in.data <- expected
	in.Close()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
	case outBytes := <-resultCh:
		if !reflect.DeepEqual(outBytes, expected) {
			t.Fatalf("got:%s, expected,%s", string(outBytes), string(expected))
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("did not exit by time limit")
	}
}

const (
	job1 = `import "time"

Job: {
	ID:          "job1"
	Name:        "job1"
	Type:        "service"
	Datacenters: ["dc1"]
	TaskGroups: [{
		Name:  "group1"
		Count: 1
		Tasks: [{
			Driver:    "exec"
			Name:      "task1"
			Resources: {}
		}]
		RestartPolicy: {
			Attempts: 10
			Mode:     "delay"
			Interval: 15 * time.Second
		}
	}]
}`
)

var expectedAPIJob = &api.Job{
	ID:          pointer.Of("job1"),
	Name:        pointer.Of("job1"),
	Type:        pointer.Of("service"),
	Datacenters: []string{"dc1"},
	TaskGroups: []*api.TaskGroup{
		{
			Name:  pointer.Of("group1"),
			Count: pointer.Of(1),
			RestartPolicy: &api.RestartPolicy{
				Attempts: pointer.Of(10),
				Interval: pointer.Of(15 * time.Second),
				Mode:     pointer.Of("delay"),
			},

			Tasks: []*api.Task{
				{
					Driver:    "exec",
					Name:      "task1",
					Resources: &api.Resources{},
				},
			},
		},
	},
}

// Test APIJob with local jobfile
func TestJobGetter_LocalFile(t *testing.T) {
	ci.Parallel(t)
	fh, err := os.CreateTemp("", "nomad")
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	defer os.Remove(fh.Name())
	_, err = fh.WriteString(job1)
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	j := &JobGetter{}
	_, aj, err := j.ApiJob(fh.Name())
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	if !reflect.DeepEqual(expectedAPIJob, aj) {
		eflat := flatmap.Flatten(expectedAPIJob, nil, false)
		aflat := flatmap.Flatten(aj, nil, false)
		t.Fatalf("got:\n%v\nwant:\n%v", aflat, eflat)
	}
}

// TestJobGetter_Tags asserts that the -t values set the fields with a @tag
// attribute and go in the job submission.
func TestJobGetter_Tags(t *testing.T) {
	ci.Parallel(t)
	src := `Job: {
	ID:       "web" @tag(id)
	Priority: *50 | int @tag(priority,type=int)
	Meta: env: string @tag(env)
}`
	jg := &JobGetter{testStdin: strings.NewReader(src), Tags: []string{"env=prod", "priority=70"}}
	sub, job, err := jg.Get("-")
	must.NoError(t, err)
	must.Eq(t, "web", *job.ID)
	must.Eq(t, 70, *job.Priority)
	must.Eq(t, "prod", job.Meta["env"])
	must.Eq(t, "cue", sub.Format)
	must.Eq(t, src, sub.Source)
	must.Eq(t, map[string]string{"env": "prod", "priority": "70"}, sub.Tags)

	jg = &JobGetter{testStdin: strings.NewReader(src), Tags: []string{"region=eu"}}
	_, _, err = jg.Get("-")
	must.ErrorContains(t, err, `the tag "region" is not declared`)
}

// TestJobGetter_Errors asserts the errors of job files that are not good.
func TestJobGetter_Errors(t *testing.T) {
	ci.Parallel(t)
	cases := map[string]struct {
		src  string
		want string
	}{
		"hcl":      {src: `job "web" {}`, want: "the text must be CUE or JSON"},
		"no job":   {src: `ID: "web"`, want: `unknown field "ID"`},
		"empty":    {src: `{}`, want: "the file must have a Job field"},
		"case":     {src: `Job: {id: "web"}`, want: `unknown field "id"; use "ID"`},
		"too long": {src: "Job: ID: \"" + strings.Repeat("a", cueconfig.MaxTextBytes) + "\"", want: "larger than"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			jg := &JobGetter{testStdin: strings.NewReader(tc.src)}
			_, _, err := jg.Get("-")
			must.ErrorContains(t, err, tc.want)
		})
	}
}

// TestJobGetter_JSON asserts that a JSON job file works.
func TestJobGetter_JSON(t *testing.T) {
	ci.Parallel(t)
	jg := &JobGetter{testStdin: strings.NewReader(`{"Job": {"ID": "web", "Datacenters": ["dc1"]}}`)}
	_, job, err := jg.Get("-")
	must.NoError(t, err)
	must.Eq(t, "web", *job.ID)
	must.Eq(t, []string{"dc1"}, job.Datacenters)
}

// Test StructJob with jobfile from HTTP Server
func TestJobGetter_HTTPServer(t *testing.T) {
	ci.Parallel(t)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, job1)
	})
	go http.ListenAndServe("127.0.0.1:12345", nil)

	// Wait until HTTP Server starts certainly
	time.Sleep(100 * time.Millisecond)

	j := &JobGetter{}
	_, aj, err := j.ApiJob("http://127.0.0.1:12345/")
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	if !reflect.DeepEqual(expectedAPIJob, aj) {
		for _, d := range pretty.Diff(expectedAPIJob, aj) {
			t.Log(d)
		}
		t.Fatalf("Unexpected file")
	}
}

func TestPrettyTimeDiff(t *testing.T) {
	// Grab the time and truncate to the nearest second. This allows our tests
	// to be deterministic since we don't have to worry about rounding.
	now := time.Now().Truncate(time.Second)

	test_cases := []struct {
		t1  time.Time
		t2  time.Time
		exp string
	}{
		{now, time.Unix(0, 0), ""}, // This is the upgrade path case
		{now, now.Add(-10 * time.Millisecond), "0s ago"},
		{now, now.Add(-740 * time.Second), "12m20s ago"},
		{now, now.Add(-12 * time.Minute), "12m ago"},
		{now, now.Add(-60 * time.Minute), "1h ago"},
		{now, now.Add(-80 * time.Minute), "1h20m ago"},
		{now, now.Add(-6 * time.Hour), "6h ago"},
		{now.Add(-6 * time.Hour), now, "6h from now"},
		{now, now.Add(-22165 * time.Second), "6h9m ago"},
		{now, now.Add(-100 * time.Hour), "4d4h ago"},
		{now, now.Add(-438000 * time.Minute), "10mo4d ago"},
		{now, now.Add(-20460 * time.Hour), "2y4mo ago"},
	}
	for _, tc := range test_cases {
		t.Run(tc.exp, func(t *testing.T) {
			out := prettyTimeDiff(tc.t2, tc.t1)
			if out != tc.exp {
				t.Fatalf("expected :%v but got :%v", tc.exp, out)
			}
		})
	}

	var t1 time.Time
	out := prettyTimeDiff(t1, time.Now())

	if out != "" {
		t.Fatalf("Expected empty output but got:%v", out)
	}
}

// TestUiErrorWriter asserts that writer buffers and
func TestUiErrorWriter(t *testing.T) {
	ci.Parallel(t)

	var outBuf, errBuf bytes.Buffer
	ui := &cli.BasicUi{
		Writer:      &outBuf,
		ErrorWriter: &errBuf,
	}

	w := &uiErrorWriter{ui: ui}

	inputs := []string{
		"some line\n",
		"multiple\nlines\r\nhere",
		" with  followup\nand",
		" more lines ",
		" without new line ",
		"until here\nand then",
		"some more",
	}

	partialAcc := ""
	for _, in := range inputs {
		n, err := w.Write([]byte(in))
		require.NoError(t, err)
		require.Equal(t, len(in), n)

		// assert that writer emits partial result until last new line
		partialAcc += strings.ReplaceAll(in, "\r\n", "\n")
		lastNL := strings.LastIndex(partialAcc, "\n")
		require.Equal(t, partialAcc[:lastNL+1], errBuf.String())
	}

	require.Empty(t, outBuf.String())

	// note that the \r\n got replaced by \n
	expectedErr := "some line\nmultiple\nlines\nhere with  followup\nand more lines  without new line until here\n"
	require.Equal(t, expectedErr, errBuf.String())

	// close emits the final line
	err := w.Close()
	require.NoError(t, err)

	expectedErr += "and thensome more\n"
	require.Equal(t, expectedErr, errBuf.String())
}

// TestVaultTokenFromEnv checks that the CLI reads BAO_TOKEN first and
// VAULT_TOKEN second (ADR-0026).
func TestVaultTokenFromEnv(t *testing.T) {
	t.Setenv("VAULT_TOKEN", "vault-token")
	must.Eq(t, "vault-token", vaultTokenFromEnv())

	t.Setenv("BAO_TOKEN", "bao-token")
	must.Eq(t, "bao-token", vaultTokenFromEnv())
}

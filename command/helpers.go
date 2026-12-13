// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gg "github.com/hashicorp/go-getter/v2"
	"github.com/infrashift/openronin/api"
	flaghelper "github.com/infrashift/openronin/helper/flags"
	"github.com/infrashift/openronin/internal/cueconfig"
	"github.com/kr/text"
	"github.com/mitchellh/cli"
	vaultapi "github.com/openbao/openbao/api/v2"
	"github.com/posener/complete"
	"github.com/ryanuber/columnize"
)

// maxLineLength is the maximum width of any line.
const maxLineLength int = 78

// formatKV takes a set of strings and formats them into properly
// aligned k = v pairs using the columnize library.
func formatKV(in []string) string {
	columnConf := columnize.DefaultConfig()
	columnConf.Empty = "<none>"
	columnConf.Glue = " = "
	return columnize.Format(in, columnConf)
}

// formatList takes a set of strings and formats them into properly
// aligned output, replacing any blank fields with a placeholder
// for awk-ability.
func formatList(in []string) string {
	columnConf := columnize.DefaultConfig()
	columnConf.Empty = "<none>"
	return columnize.Format(in, columnConf)
}

// formatListWithSpaces takes a set of strings and formats them into properly
// aligned output. It should be used sparingly since it doesn't replace empty
// values and hence not awk/sed friendly
func formatListWithSpaces(in []string) string {
	columnConf := columnize.DefaultConfig()
	return columnize.Format(in, columnConf)
}

// Limits the length of the string.
func limit(s string, length int) string {
	if len(s) < length {
		return s
	}

	return s[:length]
}

// indentString returns the string s padded with the given number of empty
// spaces before each line except for the first one.
func indentString(s string, pad int) string {
	prefix := strings.Repeat(" ", pad)
	return strings.Join(strings.Split(s, "\n"), fmt.Sprintf("\n%s", prefix))
}

// wrapAtLengthWithPadding wraps the given text at the maxLineLength, taking
// into account any provided left padding.
func wrapAtLengthWithPadding(s string, pad int) string {
	wrapped := text.Wrap(s, maxLineLength-pad)
	lines := strings.Split(wrapped, "\n")
	for i, line := range lines {
		lines[i] = strings.Repeat(" ", pad) + line
	}
	return strings.Join(lines, "\n")
}

// wrapAtLength wraps the given text to maxLineLength.
func wrapAtLength(s string) string {
	return wrapAtLengthWithPadding(s, 0)
}

// formatTime formats the time to string based on RFC822
func formatTime(t time.Time) string {
	if t.Unix() < 1 {
		// It's more confusing to display the UNIX epoch or a zero value than nothing
		return ""
	}
	// Return ISO_8601 time format GH-3806
	return t.Format("2006-01-02T15:04:05Z07:00")
}

// formatUnixNanoTime is a helper for formatting time for output.
func formatUnixNanoTime(nano int64) string {
	t := time.Unix(0, nano)
	return formatTime(t)
}

// formatTimeDifference takes two times and determines their duration difference
// truncating to a passed unit.
// E.g. formatTimeDifference(first=1m22s33ms, second=1m28s55ms, time.Second) -> 6s
func formatTimeDifference(first, second time.Time, d time.Duration) string {
	return second.Truncate(d).Sub(first.Truncate(d)).String()
}

// fmtInt formats v into the tail of buf.
// It returns the index where the output begins.
func fmtInt(buf []byte, v uint64) int {
	w := len(buf)
	for v > 0 {
		w--
		buf[w] = byte(v%10) + '0'
		v /= 10
	}
	return w
}

// prettyTimeDiff prints a human readable time difference.
// It uses abbreviated forms for each period - s for seconds, m for minutes, h for hours,
// d for days, mo for months, and y for years. Time difference is rounded to the nearest second,
// and the top two least granular periods are returned. For example, if the time difference
// is 10 months, 12 days, 3 hours and 2 seconds, the string "10mo12d" is returned. Zero values return the empty string
func prettyTimeDiff(first, second time.Time) string {
	// handle zero values
	if first.IsZero() || first.UnixNano() == 0 {
		return ""
	}
	// round to the nearest second
	first = first.Round(time.Second)
	second = second.Round(time.Second)

	// calculate time difference in seconds
	var d time.Duration
	messageSuffix := "ago"
	if second.Equal(first) || second.After(first) {
		d = second.Sub(first)
	} else {
		d = first.Sub(second)
		messageSuffix = "from now"
	}

	u := uint64(d.Seconds())

	var buf [32]byte
	w := len(buf)
	secs := u % 60

	// track indexes of various periods
	var indexes []int

	if secs > 0 {
		w--
		buf[w] = 's'
		// u is now seconds
		w = fmtInt(buf[:w], secs)
		indexes = append(indexes, w)
	}
	u /= 60
	// u is now minutes
	if u > 0 {
		mins := u % 60
		if mins > 0 {
			w--
			buf[w] = 'm'
			w = fmtInt(buf[:w], mins)
			indexes = append(indexes, w)
		}
		u /= 60
		// u is now hours
		if u > 0 {
			hrs := u % 24
			if hrs > 0 {
				w--
				buf[w] = 'h'
				w = fmtInt(buf[:w], hrs)
				indexes = append(indexes, w)
			}
			u /= 24
		}
		// u is now days
		if u > 0 {
			days := u % 30
			if days > 0 {
				w--
				buf[w] = 'd'
				w = fmtInt(buf[:w], days)
				indexes = append(indexes, w)
			}
			u /= 30
		}
		// u is now months
		if u > 0 {
			months := u % 12
			if months > 0 {
				w--
				buf[w] = 'o'
				w--
				buf[w] = 'm'
				w = fmtInt(buf[:w], months)
				indexes = append(indexes, w)
			}
			u /= 12
		}
		// u is now years
		if u > 0 {
			w--
			buf[w] = 'y'
			w = fmtInt(buf[:w], u)
			indexes = append(indexes, w)
		}
	}
	start := w
	end := len(buf)

	// truncate to the first two periods
	num_periods := len(indexes)
	if num_periods > 2 {
		end = indexes[num_periods-3]
	}
	if start == end { //edge case when time difference is less than a second
		return "0s " + messageSuffix
	} else {
		return string(buf[start:end]) + " " + messageSuffix
	}

}

// getLocalNodeID returns the node ID of the local Nomad Client and an error if
// it couldn't be determined or the Agent is not running in Client mode.
func getLocalNodeID(client *api.Client) (string, error) {
	info, err := client.Agent().Self()
	if err != nil {
		return "", fmt.Errorf("Error querying agent info: %s", err)
	}
	clientStats, ok := info.Stats["client"]
	if !ok {
		return "", fmt.Errorf("OpenRonin not running in client mode")
	}

	nodeID, ok := clientStats["node_id"]
	if !ok {
		return "", fmt.Errorf("Failed to determine node ID")
	}

	return nodeID, nil
}

// evalFailureStatus returns whether the evaluation has failures and a string to
// display when presenting users with whether there are failures for the eval
func evalFailureStatus(eval *api.Evaluation) (string, bool) {
	if eval == nil {
		return "", false
	}

	hasFailures := len(eval.FailedTGAllocs) != 0
	text := strconv.FormatBool(hasFailures)
	if eval.Status == "blocked" {
		text = "N/A - In Progress"
	}

	return text, hasFailures
}

// LineLimitReader wraps another reader and provides `tail -n` like behavior.
// LineLimitReader buffers up to the searchLimit and returns `-n` number of
// lines. After those lines have been returned, LineLimitReader streams the
// underlying ReadCloser
type LineLimitReader struct {
	io.ReadCloser
	lines       int
	searchLimit int

	timeLimit time.Duration
	lastRead  time.Time

	buffer     *bytes.Buffer
	bufFiled   bool
	foundLines bool
}

// NewLineLimitReader takes the ReadCloser to wrap, the number of lines to find
// searching backwards in the first searchLimit bytes. timeLimit can optionally
// be specified by passing a non-zero duration. When set, the search for the
// last n lines is aborted if no data has been read in the duration. This
// can be used to flush what is had if no extra data is being received. When
// used, the underlying reader must not block forever and must periodically
// unblock even when no data has been read.
func NewLineLimitReader(r io.ReadCloser, lines, searchLimit int, timeLimit time.Duration) *LineLimitReader {
	return &LineLimitReader{
		ReadCloser:  r,
		searchLimit: searchLimit,
		timeLimit:   timeLimit,
		lines:       lines,
		buffer:      bytes.NewBuffer(make([]byte, 0, searchLimit)),
	}
}

func (l *LineLimitReader) Read(p []byte) (n int, err error) {
	// Fill up the buffer so we can find the correct number of lines.
	if !l.bufFiled {
		b := make([]byte, len(p))
		n, err := l.ReadCloser.Read(b)
		if n > 0 {
			if _, err := l.buffer.Write(b[:n]); err != nil {
				return 0, err
			}
		}

		if err != nil {
			if err != io.EOF {
				return 0, err
			}

			l.bufFiled = true
			goto READ
		}

		if l.buffer.Len() >= l.searchLimit {
			l.bufFiled = true
			goto READ
		}

		if l.timeLimit.Nanoseconds() > 0 {
			if l.lastRead.IsZero() {
				l.lastRead = time.Now()
				return 0, nil
			}

			now := time.Now()
			if n == 0 {
				// We hit the limit
				if l.lastRead.Add(l.timeLimit).Before(now) {
					l.bufFiled = true
					goto READ
				} else {
					return 0, nil
				}
			} else {
				l.lastRead = now
			}
		}

		return 0, nil
	}

READ:
	if l.bufFiled && l.buffer.Len() != 0 {
		b := l.buffer.Bytes()

		// Find the lines
		if !l.foundLines {
			found := 0
			i := len(b) - 1
			sep := byte('\n')
			lastIndex := len(b) - 1
			for ; found < l.lines && i >= 0; i-- {
				if b[i] == sep {
					lastIndex = i

					// Skip the first one
					if i != len(b)-1 {
						found++
					}
				}
			}

			// We found them all
			if found == l.lines {
				// Clear the buffer until the last index
				l.buffer.Next(lastIndex + 1)
			}

			l.foundLines = true
		}

		// Read from the buffer
		n := copy(p, l.buffer.Next(len(p)))
		return n, nil
	}

	// Just stream from the underlying reader now
	return l.ReadCloser.Read(p)
}

// JobGetter reads a job file in CUE or JSON (ADR-0032). The file has the
// shape of the body of a job register request: a top-level Job field with
// the API JSON names.
type JobGetter struct {
	// Tags holds the values of the -t flags, in the form key=value. A tag
	// sets a field of the job file that has a @tag attribute.
	Tags flaghelper.StringFlag

	// testStdin replaces the standard input in tests.
	testStdin io.Reader
}

// formatCUE is the format of the job source in a job submission.
const formatCUE = "cue"

// ApiJob returns the job submission and the job of the job file at jpath.
func (j *JobGetter) ApiJob(jpath string) (*api.JobSubmission, *api.Job, error) {
	return j.Get(jpath)
}

// Get reads the job file at jpath and returns the job submission and the job.
// The path "-" reads the standard input. Other paths can be a URL that
// go-getter reads.
func (j *JobGetter) Get(jpath string) (*api.JobSubmission, *api.Job, error) {
	name, src, err := j.read(jpath)
	if err != nil {
		return nil, nil, err
	}
	tags, err := cueconfig.ParseTags(j.Tags)
	if err != nil {
		return nil, nil, err
	}
	job, err := decodeJob(name, src, j.Tags)
	if err != nil {
		return nil, nil, fmt.Errorf("Error parsing job file from %s:\n%w", jpath, err)
	}
	if len(tags) == 0 {
		tags = nil
	}
	sub := &api.JobSubmission{Source: src, Format: formatCUE, Tags: tags}
	return sub, job, nil
}

// decodeJob decodes the CUE or JSON text src, with the tags, into a job.
func decodeJob(name, src string, tags []string) (*api.Job, error) {
	var file struct {
		Job *api.Job
	}
	texts := []cueconfig.Text{{Name: name, Data: src}}
	if err := cueconfig.Decode(name, texts, tags, &file); err != nil {
		return nil, err
	}
	if file.Job == nil {
		return nil, fmt.Errorf("%s: the file must have a Job field", name)
	}
	return file.Job, nil
}

// read returns the name and the text of the job file at jpath.
func (j *JobGetter) read(jpath string) (name, src string, err error) {
	if jpath == "-" {
		in := j.testStdin
		if in == nil {
			in = os.Stdin
		}
		src, err = readJobText(in)
		return "stdin", src, err
	}
	if jpath == "" {
		return "", "", errors.New("a job file path is necessary")
	}
	src, err = fetchJobFile(jpath)
	return filepath.Base(jpath), src, err
}

// fetchJobFile copies the job file at jpath to a temporary file with
// go-getter, and returns its text.
func fetchJobFile(jpath string) (src string, err error) {
	tmp, err := os.CreateTemp("", "jobfile")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.Remove(tmp.Name())) }()
	if cerr := tmp.Close(); cerr != nil {
		return "", cerr
	}
	pwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	// The client knows the file, http, https, git and hg sources
	// (ADR-0029). It does not copy or write files through symlinks.
	client := &gg.Client{
		DisableSymlinks: true,
		Getters: []gg.Getter{
			new(gg.FileGetter),
			new(gg.GitGetter),
			new(gg.HgGetter),
			new(gg.HttpGetter),
		},
	}
	req := &gg.Request{
		Src:             jpath,
		Pwd:             pwd,
		Dst:             tmp.Name(),
		GetMode:         gg.ModeFile,
		DisableSymlinks: true,
	}
	if _, err = client.Get(context.Background(), req); err != nil {
		return "", fmt.Errorf("Error getting jobfile from %q: %w", jpath, err)
	}
	f, err := os.Open(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("Error opening file %q: %w", jpath, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return readJobText(f)
}

// readTextFile reads the text of the local file of the kind at path, or of
// stdin when path is "-". It returns the name of the text for errors.
func readTextFile(path, kind string) (name, src string, err error) {
	name, r := "stdin", io.Reader(os.Stdin)
	if path != "-" {
		f, oerr := os.Open(path) //nolint:gosec // G304: the user names the file.
		if oerr != nil {
			return "", "", fmt.Errorf("Failed to read file: %w", oerr) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		name, r = path, f
	}
	src, err = readText(r, kind)
	return name, src, err
}

// decodeSpecFile reads the CUE or JSON spec file of the kind at path, or
// stdin when path is "-", and decodes it into out (ADR-0035). out is a
// pointer to a struct with one top-level field, for example Namespace.
func decodeSpecFile(path, kind string, out any) error {
	name, src, err := readTextFile(path, kind)
	if err != nil {
		return err
	}
	texts := []cueconfig.Text{{Name: name, Data: src}}
	if err = cueconfig.Decode(name, texts, nil, out); err != nil {
		return fmt.Errorf("Failed to parse the %s file: %w", kind, err) //nolint:staticcheck // ST1005: the CLI prints the error as a sentence.
	}
	return nil
}

// readJobText reads the text of a job file from r. A text that is larger than
// cueconfig.MaxTextBytes is an error.
func readJobText(r io.Reader) (string, error) {
	return readText(r, "job")
}

// readText reads the text of a file of the kind from r, for example "job" or
// "policy". A text that is larger than cueconfig.MaxTextBytes is an error.
func readText(r io.Reader, kind string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, cueconfig.MaxTextBytes+1))
	if err != nil {
		return "", fmt.Errorf("Error reading the %s file: %w", kind, err)
	}
	if len(data) > cueconfig.MaxTextBytes {
		return "", fmt.Errorf("Error reading the %s file: it is larger than %d bytes", kind, cueconfig.MaxTextBytes)
	}
	return string(data), nil
}

// mergeAutocompleteFlags is used to join multiple flag completion sets.
func mergeAutocompleteFlags(flags ...complete.Flags) complete.Flags {
	merged := make(map[string]complete.Predictor, len(flags))
	for _, f := range flags {
		for k, v := range f {
			merged[k] = v
		}
	}
	return merged
}

// sanitizeUUIDPrefix is used to sanitize a UUID prefix. The returned result
// will be a truncated version of the prefix if the prefix would not be
// queryable.
func sanitizeUUIDPrefix(prefix string) string {
	hyphens := strings.Count(prefix, "-")
	length := len(prefix) - hyphens
	remainder := length % 2
	return prefix[:len(prefix)-remainder]
}

// commandErrorText is used to easily render the same messaging across commands
// when an error is printed.
func commandErrorText(cmd NamedCommand) string {
	return fmt.Sprintf("For additional help try 'ronin %s -help'", cmd.Name())
}

// uiErrorWriter is a io.Writer that wraps underlying ui.ErrorWriter().
// ui.ErrorWriter expects full lines as inputs and it emits its own line breaks.
//
// uiErrorWriter scans input for individual lines to pass to ui.ErrorWriter. If data
// doesn't contain a new line, it buffers result until next new line or writer is closed.
type uiErrorWriter struct {
	ui  cli.Ui
	buf bytes.Buffer
}

func (w *uiErrorWriter) Write(data []byte) (int, error) {
	read := 0
	for len(data) != 0 {
		a, token, err := bufio.ScanLines(data, false)
		if err != nil {
			return read, err
		}

		if a == 0 {
			r, err := w.buf.Write(data)
			return read + r, err
		}

		w.ui.Error(w.buf.String() + string(token))
		data = data[a:]
		w.buf.Reset()
		read += a
	}

	return read, nil
}

func (w *uiErrorWriter) Close() error {
	// emit what's remaining
	if w.buf.Len() != 0 {
		w.ui.Error(w.buf.String())
		w.buf.Reset()
	}
	return nil
}

func loadDataSource(data string, testStdin io.Reader) (string, error) {
	// Handle empty quoted shell parameters
	if len(data) == 0 {
		return "", nil
	}

	switch data[0] {
	case '@':
		return loadFromFile(data[1:])
	case '-':
		if len(data) > 1 {
			return data, nil
		}
		return loadFromStdin(testStdin)
	default:
		return data, nil
	}
}

func loadFromFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("Failed to read file: %v", err)
	}
	return string(data), nil
}

func loadFromStdin(testStdin io.Reader) (string, error) {
	var stdin io.Reader = os.Stdin
	if testStdin != nil {
		stdin = testStdin
	}

	var b bytes.Buffer
	if _, err := io.Copy(&b, stdin); err != nil {
		return "", fmt.Errorf("Failed to read stdin: %v", err)
	}
	return b.String(), nil
}

// vaultTokenFromEnv returns the Vault token in the environment. It reads
// BAO_TOKEN first and VAULT_TOKEN second, through the OpenBao client
// (ADR-0026).
func vaultTokenFromEnv() string {
	return vaultapi.ReadBaoVariable(vaultapi.EnvVaultToken)
}

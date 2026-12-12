// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package getter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/go-cleanhttp"
	getter "github.com/hashicorp/go-getter/v2"
)

// parameters is encoded by the Nomad client and decoded by the getter sub-process
// so it can know what to do. We use standard IO to pass configuration to achieve
// better control over input sanitization risks.
// e.g. https://www.opencve.io/cve/CVE-2022-41716
type parameters struct {
	// Config
	HTTPReadTimeout             time.Duration `json:"http_read_timeout"`
	HTTPMaxBytes                int64         `json:"http_max_bytes"`
	GitTimeout                  time.Duration `json:"git_timeout"`
	HgTimeout                   time.Duration `json:"hg_timeout"`
	DecompressionLimitFileCount int           `json:"decompression_limit_file_count"`
	DecompressionLimitSize      int64         `json:"decompression_limit_size"`
	DisableFilesystemIsolation  bool          `json:"disable_filesystem_isolation"`
	SetEnvironmentVariables     string        `json:"set_environment_variables"`

	// Artifact
	Mode        getter.Mode         `json:"artifact_mode"`
	Source      string              `json:"artifact_source"`
	Destination string              `json:"artifact_destination"`
	Headers     map[string][]string `json:"artifact_headers"`

	// Task Filesystem
	AllocDir string `json:"alloc_dir"`
	TaskDir  string `json:"task_dir"`
}

func (p *parameters) reader() io.Reader {
	b, err := json.Marshal(p)
	if err != nil {
		b = nil
	}
	return strings.NewReader(string(b))
}

func (p *parameters) read(r io.Reader) error {
	return json.NewDecoder(r).Decode(p)
}

// deadline returns an absolute deadline before the artifact download
// sub-process forcefully terminates. The default is 1/2 hour, unless one or
// more getter configurations is set higher. A 1 minute grace period is added
// so that an internal timeout has a moment to complete before the process is
// terminated via signal.
func (p *parameters) deadline() time.Duration {
	const minimum = 30 * time.Minute
	longest := max(minimum, p.HTTPReadTimeout, p.GitTimeout, p.HgTimeout)
	return longest + 1*time.Minute
}

// Equal returns whether p and o are the same.
func (p *parameters) Equal(o *parameters) bool {
	if p == nil || o == nil {
		return p == o
	}

	switch {
	case p.HTTPReadTimeout != o.HTTPReadTimeout:
		return false
	case p.HTTPMaxBytes != o.HTTPMaxBytes:
		return false
	case p.GitTimeout != o.GitTimeout:
		return false
	case p.HgTimeout != o.HgTimeout:
		return false
	case p.DecompressionLimitFileCount != o.DecompressionLimitFileCount:
		return false
	case p.DecompressionLimitSize != o.DecompressionLimitSize:
		return false
	case p.DisableFilesystemIsolation != o.DisableFilesystemIsolation:
		return false
	case p.SetEnvironmentVariables != o.SetEnvironmentVariables:
		return false
	case p.Mode != o.Mode:
		return false
	case p.Source != o.Source:
		return false
	case p.Destination != o.Destination:
		return false
	case p.TaskDir != o.TaskDir:
		return false
	case !maps.EqualFunc(p.Headers, o.Headers, slices.Equal[[]string]):
		return false
	}

	return true
}

const (
	// stop privilege escalation via setuid/setgid
	// https://github.com/hashicorp/nomad/issues/6176
	umask = fs.ModeSetuid | fs.ModeSetgid
)

// client returns the go-getter client of p. It knows the http, https, git
// and hg sources (ADR-0029).
func (p *parameters) client() *getter.Client {
	httpGetter := &getter.HttpGetter{
		Netrc:  true,
		Client: cleanhttp.DefaultClient(),
		Header: p.Headers,

		// Do not support the custom X-Terraform-Get header and
		// associated logic.
		XTerraformGetDisabled: true,

		// Disable HEAD requests as they can produce corrupt files when
		// retrying a download of a resource that has changed.
		// hashicorp/go-getter#219
		DoNotCheckHeadFirst: true,

		// Read timeout for HTTP operations. Must be long enough to
		// accommodate large/slow downloads.
		ReadTimeout: p.HTTPReadTimeout,

		// Maximum download size. Must be large enough to accommodate
		// large downloads.
		MaxBytes: p.HTTPMaxBytes,
	}

	// setup custom decompressors with file count and total size limits
	decompressors := getter.LimitedDecompressors(
		p.DecompressionLimitFileCount,
		p.DecompressionLimitSize,
	)

	return &getter.Client{
		DisableSymlinks: true,
		Decompressors:   decompressors,
		Getters: []getter.Getter{
			&getter.GitGetter{Timeout: p.GitTimeout},
			&getter.HgGetter{Timeout: p.HgTimeout},
			httpGetter,
		},
	}
}

// request returns the go-getter request that gets src to dst in mode.
func (p *parameters) request(src, dst string, mode getter.Mode) *getter.Request {
	return &getter.Request{
		Src:             src,
		Dst:             dst,
		GetMode:         mode,
		Umask:           umask,
		DisableSymlinks: true,
	}
}

// get downloads the artifact of p to the path that p gives. go-getter v2 copies a
// subdirectory of the source ("//sub") without the link check of
// CVE-2025-8959. So get downloads the whole source to a temporary directory
// in the task directory, and copySubdir copies the subdirectory.
func (p *parameters) get(ctx context.Context) (err error) {
	src, subDir := getter.SourceDirSubdir(p.Source)
	if subDir == "" {
		_, err = p.client().Get(ctx, p.request(p.Source, p.Destination, p.Mode))
		return err
	}

	tmp, err := os.MkdirTemp(p.TaskDir, ".artifact-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()

	download := filepath.Join(tmp, "src")
	if _, err = p.client().Get(ctx, p.request(src, download, getter.ModeAny)); err != nil {
		return err
	}
	return copySubdir(download, subDir, p.Destination)
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package getter

import (
	"log/slog"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/interfaces"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
)

// New creates a Sandbox with the given ArtifactConfig.
func New(ac *config.ArtifactConfig, logger *slog.Logger) *Sandbox {
	return &Sandbox{
		logger: logging.Named(logger, "artifact"),
		ac:     ac,
	}
}

// A Sandbox is used to download artifacts.
type Sandbox struct {
	logger *slog.Logger
	ac     *config.ArtifactConfig
}

func (s *Sandbox) Get(env interfaces.EnvReplacer, artifact *structs.TaskArtifact) error {
	s.logger.Debug("get", "source", artifact.GetterSource, "destination", artifact.RelativeDest)

	source, err := getURL(env, artifact)
	if err != nil {
		return err
	}

	destination, err := getDestination(env, artifact)
	if err != nil {
		return err
	}

	mode := getMode(artifact)
	headers := getHeaders(env, artifact)
	allocDir, taskDir := getWritableDirs(env)

	params := &parameters{
		// downloader configuration
		HTTPReadTimeout:             s.ac.HTTPReadTimeout,
		HTTPMaxBytes:                s.ac.HTTPMaxBytes,
		GitTimeout:                  s.ac.GitTimeout,
		HgTimeout:                   s.ac.HgTimeout,
		DecompressionLimitFileCount: s.ac.DecompressionLimitFileCount,
		DecompressionLimitSize:      s.ac.DecompressionLimitSize,
		DisableFilesystemIsolation:  s.ac.DisableFilesystemIsolation,
		SetEnvironmentVariables:     s.ac.SetEnvironmentVariables,

		// artifact configuration
		Mode:        mode,
		Source:      source,
		Destination: destination,
		Headers:     headers,

		// task filesystem
		AllocDir: allocDir,
		TaskDir:  taskDir,
	}

	if err = s.runCmd(params); err != nil {
		return err
	}
	return nil
}

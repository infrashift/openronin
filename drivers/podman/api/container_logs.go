// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/infrashift/openronin/helper/logging"
)

// ContainerLogs gets stdout and stderr logs from a container.
func (c *API) ContainerLogs(ctx context.Context, name string, since time.Time, stdout io.Writer, stderr io.Writer) error {

	c.logger.Debug("Running log stream", "container", name)
	res, err := c.GetStream(ctx, fmt.Sprintf("/v1.0.0/libpod/containers/%s/logs?follow=true&since=%d&stdout=true&stderr=true", name, since.Unix()))
	if err != nil {
		return err
	}
	// Close the body also for a bad status code (nomad-driver-podman #508).
	defer func() {
		ignoreClose(res.Body)
		c.logger.Debug("Stopped log stream", "container", name)
	}()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("cannot get logs from container, status code: %d", res.StatusCode)
	}
	buffer := make([]byte, 1024)
	// semscope: allow(NASA-P10-02) The loop ends at the end of the log stream or at an error.
	for {
		fd, l, err := DemuxHeader(res.Body, buffer)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		frame, err := DemuxFrame(res.Body, buffer, l)
		if err != nil {
			return err
		}

		c.logger.Log(ctx, logging.LevelTrace, "logger", "frame", string(frame), "fd", fd)

		switch fd {
		case 0:
			_, _ = stdout.Write(frame)
			_, _ = stdout.Write([]byte("\n"))
		case 1:
			_, _ = stdout.Write(frame)
			_, _ = stdout.Write([]byte("\n"))
		case 2:
			_, _ = stderr.Write(frame)
			_, _ = stderr.Write([]byte("\n"))
		case 3:
			return fmt.Errorf("Error from log service: %s", string(frame))
		default:
			return fmt.Errorf("Unknown log stream identifier: %d", fd)
		}
	}

}

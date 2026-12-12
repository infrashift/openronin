// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"errors"
	"fmt"
	"strings"

	"github.com/docker/distribution/reference"
	"github.com/infrashift/openronin/helper/assert"
)

// The image transports that the podman driver accepts.
const (
	transportDocker        = "docker"
	transportOCIArchive    = "oci-archive"
	transportDockerArchive = "docker-archive"
)

// imageRef is a parsed image reference. For the docker transport, name is the
// normalized reference, for example "docker.io/library/redis:latest". For an
// archive transport, path is the archive file.
type imageRef struct {
	transport string
	name      string
	path      string
}

// isShortName reports whether image is a short name: a reference without a
// registry, for example "redis" or "user/redis:7". Podman resolves a short name
// with its own configuration. The function returns false for text that is not
// an image reference.
func isShortName(image string) bool {
	assert.That(transportDocker != "", "the docker transport must have a name")
	ref, err := reference.Parse(image)
	if err != nil {
		return false
	}
	named, ok := ref.(reference.Named)
	if !ok {
		return false
	}
	assert.That(named.Name() != "", "a named reference has a name")
	// reference.Parse takes the first path part as the domain. Only a part
	// with "." or ":", or the name "localhost", is a registry.
	domain := reference.Domain(named)
	return !strings.ContainsAny(domain, ".:") && domain != "localhost"
}

// parseImage parses an image reference in the form [transport:]name. A
// reference without a known transport uses the docker transport.
func parseImage(image string) (imageRef, error) {
	assert.That(transportOCIArchive != transportDockerArchive, "the archive transports must differ")
	transport, rest, found := strings.Cut(image, ":")
	if !found {
		return parseDockerRef(image)
	}
	switch transport {
	case transportDocker:
		return parseDockerRef(strings.TrimPrefix(rest, "//"))
	case transportOCIArchive, transportDockerArchive:
		return parseArchiveRef(transport, rest)
	default:
		// The text before ":" is a registry host or an image name, for
		// example "host:5000/repo" or "repo:tag".
		ref, err := parseDockerRef(image)
		if err != nil {
			return imageRef{}, fmt.Errorf("unsupported transport %s", transport)
		}
		return ref, nil
	}
}

// parseDockerRef normalizes a docker reference and adds the "latest" tag when
// the reference has no tag and no digest.
func parseDockerRef(name string) (imageRef, error) {
	assert.That(!strings.HasPrefix(name, "//"), "parseImage must remove the \"//\" prefix")
	named, err := reference.ParseNormalizedNamed(name)
	if err != nil {
		return imageRef{}, err
	}
	named = reference.TagNameOnly(named)
	ref := imageRef{transport: transportDocker, name: named.String()}
	assert.That(ref.name != "", "a parsed docker reference has a name")
	return ref, nil
}

// parseArchiveRef parses the text after an archive transport, in the form
// path[:reference]. The driver uses only the path: Podman reads the archive.
func parseArchiveRef(transport, rest string) (imageRef, error) {
	assert.That(transport == transportOCIArchive || transport == transportDockerArchive,
		"parseArchiveRef gets an archive transport")
	path := strings.SplitN(rest, ":", 2)[0]
	if path == "" {
		return imageRef{}, errors.New("archive image reference has no path")
	}
	assert.That(!strings.Contains(path, ":"), "the path ends at the first colon")
	return imageRef{transport: transport, name: rest, path: path}, nil
}

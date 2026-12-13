// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	cleanhttp "github.com/hashicorp/go-cleanhttp"
	"github.com/infrashift/openronin/helper/assert"
)

// The EC2 fingerprint reads the instance metadata service (IMDS) with plain
// HTTP requests. The steps come from the public AWS documentation of IMDSv2.
// A PUT request to "api/token" gives a session token. Each GET request sends
// it in a header. When the PUT request fails with an HTTP status, the
// client continues with no token (IMDSv1). OpenRonin does not use the AWS SDK
// for this.

const (
	// ec2MetadataEndpoint is the default endpoint of the metadata service.
	ec2MetadataEndpoint = "http://169.254.169.254/latest"

	// ec2TokenTTLHeader is the header of the PUT request that sets the life
	// of the session token.
	ec2TokenTTLHeader = "X-aws-ec2-metadata-token-ttl-seconds" //nolint:gosec // G101: the name of an HTTP header, not a credential

	// ec2TokenHeader is the header that sends the session token.
	ec2TokenHeader = "X-aws-ec2-metadata-token" //nolint:gosec // G101: the name of an HTTP header, not a credential

	// ec2TokenTTL is the life of the session token in seconds. A fingerprint
	// takes much less time.
	ec2TokenTTL = "300"

	// ec2MaxValueBytes is the largest metadata value that the client reads.
	ec2MaxValueBytes = 64 * 1024
)

// ec2StatusError is an HTTP status other than 200 from the metadata service.
type ec2StatusError struct {
	path string
	code int
}

// Error returns the path and the status.
func (e *ec2StatusError) Error() string {
	return fmt.Sprintf("ec2 metadata %s: HTTP status %d", e.path, e.code)
}

// ec2Metadata reads values from the instance metadata service.
type ec2Metadata struct {
	endpoint string
	client   *http.Client

	// token is the session token. tokenRead is true after the first
	// request for a token.
	token     string
	tokenRead bool
}

// newEC2Metadata returns a client for the metadata service at endpoint. An
// empty endpoint is the default endpoint. Each request stops after timeout.
func newEC2Metadata(endpoint string, timeout time.Duration) *ec2Metadata {
	assert.That(timeout > 0, "the metadata timeout must be positive")
	if endpoint == "" {
		endpoint = ec2MetadataEndpoint
	}
	return &ec2Metadata{
		endpoint: strings.TrimSuffix(endpoint, "/"),
		client:   &http.Client{Timeout: timeout, Transport: cleanhttp.DefaultTransport()},
	}
}

// GetMetadata returns the value at path below "meta-data/".
func (m *ec2Metadata) GetMetadata(path string) (string, error) {
	if err := m.readToken(); err != nil {
		return "", err
	}
	req, err := m.request(http.MethodGet, "/meta-data/"+path)
	if err != nil {
		return "", err
	}
	if m.token != "" {
		req.Header.Set(ec2TokenHeader, m.token)
	}
	return m.do(req, path)
}

// readToken asks for a session token one time. An HTTP status other than
// 200 gives no token, and the client continues with IMDSv1. A connection
// error is an error.
func (m *ec2Metadata) readToken() error {
	if m.tokenRead {
		return nil
	}
	req, err := m.request(http.MethodPut, "/api/token")
	if err != nil {
		return err
	}
	req.Header.Set(ec2TokenTTLHeader, ec2TokenTTL)
	token, err := m.do(req, "api/token")
	var status *ec2StatusError
	switch {
	case errors.As(err, &status):
		m.token = ""
	case err != nil:
		return err
	default:
		m.token = strings.TrimSpace(token)
	}
	m.tokenRead = true
	return nil
}

// request makes a request for path below the endpoint. The timeout of the
// client stops the request and the read of the body.
func (m *ec2Metadata) request(method, path string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(context.Background(), method, m.endpoint+path, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("ec2 metadata request %s: %w", path, err)
	}
	return req, nil
}

// do sends req and returns the body. A status other than 200 is an
// *ec2StatusError.
func (m *ec2Metadata) do(req *http.Request, path string) (body string, err error) {
	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return "", &ec2StatusError{path: path, code: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, ec2MaxValueBytes))
	if err != nil {
		return "", fmt.Errorf("ec2 metadata %s: %w", path, err)
	}
	return string(data), nil
}

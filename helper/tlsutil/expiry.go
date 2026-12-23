// SPDX-License-Identifier: MPL-2.0

package tlsutil

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"
)

// certBlockType is the PEM block type of a certificate.
const certBlockType = "CERTIFICATE"

// CAFileExpiry returns the time when the first certificate in the CA file
// expires. It reads the same blocks as x509.CertPool.AppendCertsFromPEM: it
// ignores a block that is not a certificate.
func CAFileExpiry(path string) (time.Time, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The operator sets the path in the agent configuration.
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to read the CA file: %w", err)
	}

	var first time.Time
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != certBlockType || len(block.Headers) != 0 {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if first.IsZero() || cert.NotAfter.Before(first) {
			first = cert.NotAfter
		}
	}

	if first.IsZero() {
		return time.Time{}, fmt.Errorf("no valid certificate in the CA file %s", path)
	}
	return first, nil
}

// CertExpiry returns the time when the leaf certificate of a loaded key pair
// expires.
func CertExpiry(cert *tls.Certificate) (time.Time, error) {
	if cert == nil || len(cert.Certificate) == 0 {
		return time.Time{}, errors.New("the key pair has no certificate")
	}
	if cert.Leaf != nil {
		return cert.Leaf.NotAfter, nil
	}

	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse the certificate: %w", err)
	}
	return leaf.NotAfter, nil
}

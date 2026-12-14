// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
)

// auditEventVersion is the version of the JSON format of an audit event.
const auditEventVersion = 1

// auditEvent is one line of the audit log (ADR-0041). It has no secret: no
// token, no JWT, and no body of the request or of the response.
type auditEvent struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Stage     string         `json:"stage"`
	Timestamp time.Time      `json:"timestamp"`
	Version   int            `json:"version"`
	Auth      *auditAuth     `json:"auth,omitempty"`
	Request   auditRequest   `json:"request"`
	Response  *auditResponse `json:"response,omitempty"`
}

// auditAuth names the caller of a request. It is empty when ACLs are off.
type auditAuth struct {
	AccessorID string       `json:"accessor_id,omitempty"`
	Name       string       `json:"name,omitempty"`
	TokenType  string       `json:"token_type,omitempty"`
	Policies   []string     `json:"policies,omitempty"`
	Roles      []string     `json:"roles,omitempty"`
	Global     bool         `json:"global,omitempty"`
	Claims     *auditClaims `json:"claims,omitempty"`
	Error      string       `json:"error,omitempty"`
}

// auditClaims are the claims of a workload identity.
type auditClaims struct {
	Namespace    string `json:"namespace"`
	JobID        string `json:"job_id"`
	AllocationID string `json:"allocation_id"`
	Task         string `json:"task"`
}

// auditRequest describes the HTTP request. Endpoint is the path without the
// query.
type auditRequest struct {
	ID            string `json:"id"`
	Operation     string `json:"operation"`
	Endpoint      string `json:"endpoint"`
	Namespace     string `json:"namespace"`
	RemoteAddress string `json:"remote_address"`
	UserAgent     string `json:"user_agent,omitempty"`
}

// auditResponse is the result of the request.
type auditResponse struct {
	StatusCode int `json:"status_code"`
}

// auditUnresolved is the error of the auth part when the token does not
// resolve. The message does not repeat the token.
const auditUnresolved = "the token did not resolve"

// newAuditEvent returns the received event of a request.
func newAuditEvent(req *http.Request, auth *auditAuth) *auditEvent {
	var ns string
	parseNamespace(req, &ns)
	return &auditEvent{
		ID:        uuid.Generate(),
		Type:      auditEventType,
		Stage:     config.AuditStageReceived,
		Timestamp: time.Now().UTC(),
		Version:   auditEventVersion,
		Auth:      auth,
		Request: auditRequest{
			ID:            uuid.Generate(),
			Operation:     req.Method,
			Endpoint:      req.URL.Path,
			Namespace:     ns,
			RemoteAddress: req.RemoteAddr,
			UserAgent:     req.UserAgent(),
		},
	}
}

// completed returns the complete event of the same request.
func (e *auditEvent) completed(statusCode int) *auditEvent {
	c := *e
	c.ID = uuid.Generate()
	c.Stage = config.AuditStageComplete
	c.Timestamp = time.Now().UTC()
	c.Response = &auditResponse{StatusCode: statusCode}
	return &c
}

// auditAuthOfToken returns the auth part of an ACL token.
func auditAuthOfToken(token *structs.ACLToken) *auditAuth {
	if token == nil {
		return nil
	}
	roles := make([]string, 0, len(token.Roles))
	for _, r := range token.Roles {
		roles = append(roles, r.Name)
	}
	return &auditAuth{
		AccessorID: token.AccessorID,
		Name:       token.Name,
		TokenType:  token.Type,
		Policies:   slices.Clone(token.Policies),
		Roles:      roles,
		Global:     token.Global,
	}
}

// auditAuthOfClaims returns the auth part of a workload identity.
func auditAuthOfClaims(claims *structs.IdentityClaims) *auditAuth {
	if claims == nil {
		return nil
	}
	return &auditAuth{Claims: &auditClaims{
		Namespace:    claims.Namespace,
		JobID:        claims.JobID,
		AllocationID: claims.AllocationID,
		Task:         claims.TaskName,
	}}
}

// auditAuthOfIdentity returns the auth part of an authenticated identity.
func auditAuthOfIdentity(ident *structs.AuthenticatedIdentity, err error) *auditAuth {
	switch {
	case err != nil:
		return &auditAuth{Error: auditUnresolved}
	case ident == nil:
		return nil
	case ident.ACLToken != nil:
		return auditAuthOfToken(ident.ACLToken)
	default:
		return auditAuthOfClaims(ident.Claims)
	}
}

// isJWT tells if a bearer token has the form of a JWT: three parts with two
// dots.
func isJWT(token string) bool {
	return strings.Count(token, ".") == 2
}

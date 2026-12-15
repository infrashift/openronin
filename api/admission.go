// SPDX-License-Identifier: MPL-2.0

package api

import (
	"net/url"
)

// The levels of an admission policy. EnforcementLevel holds one.
const (
	AdmissionEnforcementMandatory = "mandatory"
	AdmissionEnforcementAdvisory  = "advisory"
)

// AdmissionPolicies is the client of the admission policy endpoints (ADR-0044
// of OpenRonin). Each call needs a management token.
type AdmissionPolicies struct {
	client *Client
}

// AdmissionPolicies returns a client of the admission policy endpoints.
func (c *Client) AdmissionPolicies() *AdmissionPolicies {
	return &AdmissionPolicies{client: c}
}

// AdmissionPolicy is a CUE policy that a job must obey when a user registers
// or plans it.
type AdmissionPolicy struct {
	Name        string
	Description string

	// Namespaces are the namespaces of the jobs that the policy checks.
	// The namespace "*" matches each namespace.
	Namespaces []string

	// EnforcementLevel is "mandatory" or "advisory".
	EnforcementLevel string

	// Policy is the CUE text. The server unifies it with {"Job": <job>}.
	Policy string

	Hash        []byte `json:",omitempty"`
	CreateIndex uint64
	ModifyIndex uint64
}

// List returns the admission policies.
func (a *AdmissionPolicies) List(q *QueryOptions) ([]*AdmissionPolicy, *QueryMeta, error) {
	var resp []*AdmissionPolicy
	qm, err := a.client.query("/v1/admission-policies", &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// Info returns one admission policy.
func (a *AdmissionPolicies) Info(name string, q *QueryOptions) (*AdmissionPolicy, *QueryMeta, error) {
	var resp AdmissionPolicy
	qm, err := a.client.query("/v1/admission-policy/"+url.PathEscape(name), &resp, q)
	if err != nil {
		return nil, nil, err
	}
	return &resp, qm, nil
}

// Register writes an admission policy.
func (a *AdmissionPolicies) Register(policy *AdmissionPolicy, w *WriteOptions) (*WriteMeta, error) {
	return a.client.put("/v1/admission-policy", policy, nil, w)
}

// Delete deletes an admission policy.
func (a *AdmissionPolicies) Delete(name string, w *WriteOptions) (*WriteMeta, error) {
	return a.client.delete("/v1/admission-policy/"+url.PathEscape(name), nil, nil, w)
}

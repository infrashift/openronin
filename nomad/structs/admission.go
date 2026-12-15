// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/crypto/blake2b"
)

// The levels of an admission policy (ADR-0044). EnforcementLevel holds one.
const (
	// AdmissionEnforcementMandatory refuses a job that does not obey the
	// policy.
	AdmissionEnforcementMandatory = "mandatory"

	// AdmissionEnforcementAdvisory gives a warning for a job that does not
	// obey the policy.
	AdmissionEnforcementAdvisory = "advisory"
)

// AdmissionAllNamespaces is the namespace of a policy that matches each
// namespace.
const AdmissionAllNamespaces = "*"

// The limits of the admission policies.
const (
	// MaxAdmissionPolicyBytes is the maximum size of the CUE text of a
	// policy.
	MaxAdmissionPolicyBytes = 64 << 10

	// MaxAdmissionPolicies is the maximum number of policies in a cluster.
	MaxAdmissionPolicies = 64

	// maxAdmissionNamespaces is the maximum number of namespaces of a
	// policy.
	maxAdmissionNamespaces = 64

	// maxAdmissionDescriptionLength is the maximum length of a
	// description.
	maxAdmissionDescriptionLength = 256
)

// AdmissionPolicy is a CUE policy that a job must obey when a user
// registers or plans it.
type AdmissionPolicy struct {
	// Name is the unique name of the policy.
	Name string

	// Description is a text for the operator.
	Description string

	// Namespaces are the namespaces of the jobs that the policy checks.
	// The namespace "*" matches each namespace.
	Namespaces []string

	// EnforcementLevel is "mandatory" or "advisory".
	EnforcementLevel string

	// Policy is the CUE text. The check unifies it with {"Job": <job>}.
	Policy string

	// Hash is the hash of the fields that the operator sets. The
	// replication to other regions compares it.
	Hash []byte

	CreateIndex uint64
	ModifyIndex uint64
}

// Check returns an error if a field of the policy is not correct. It does
// not compile the CUE text.
func (p *AdmissionPolicy) Check() error {
	var errs []error
	if !validNamespaceName.MatchString(p.Name) {
		errs = append(errs, fmt.Errorf("invalid name %q, must match regex %s", p.Name, validNamespaceName))
	}
	if len(p.Description) > maxAdmissionDescriptionLength {
		errs = append(errs, fmt.Errorf("description longer than %d", maxAdmissionDescriptionLength))
	}
	if len(p.Namespaces) == 0 || len(p.Namespaces) > maxAdmissionNamespaces {
		errs = append(errs, fmt.Errorf("must have between 1 and %d namespaces", maxAdmissionNamespaces))
	}
	for _, ns := range p.Namespaces {
		if ns != AdmissionAllNamespaces && !validNamespaceName.MatchString(ns) {
			errs = append(errs, fmt.Errorf("invalid namespace %q", ns))
		}
	}
	switch p.EnforcementLevel {
	case AdmissionEnforcementMandatory, AdmissionEnforcementAdvisory:
	default:
		errs = append(errs, fmt.Errorf("enforcement level %q is not %q or %q",
			p.EnforcementLevel, AdmissionEnforcementMandatory, AdmissionEnforcementAdvisory))
	}
	if strings.TrimSpace(p.Policy) == "" {
		errs = append(errs, errors.New("policy text is empty"))
	}
	if len(p.Policy) > MaxAdmissionPolicyBytes {
		errs = append(errs, fmt.Errorf("policy text is %d bytes, the limit is %d", len(p.Policy), MaxAdmissionPolicyBytes))
	}
	return errors.Join(errs...)
}

// AppliesTo returns whether the policy checks the jobs of the namespace.
func (p *AdmissionPolicy) AppliesTo(namespace string) bool {
	return slices.Contains(p.Namespaces, AdmissionAllNamespaces) || slices.Contains(p.Namespaces, namespace)
}

// SetHash sets and returns the hash of the fields that the operator sets.
func (p *AdmissionPolicy) SetHash() []byte {
	text := fmt.Sprintf("%q\x00%q\x00%q\x00%q\x00%q",
		p.Name, p.Description, p.Namespaces, p.EnforcementLevel, p.Policy)
	sum := blake2b.Sum256([]byte(text))
	p.Hash = sum[:]
	return p.Hash
}

// Copy returns a deep copy of the policy.
func (p *AdmissionPolicy) Copy() *AdmissionPolicy {
	if p == nil {
		return nil
	}
	c := *p
	c.Namespaces = slices.Clone(p.Namespaces)
	c.Hash = slices.Clone(p.Hash)
	return &c
}

// AdmissionPolicyUpsertRequest writes admission policies.
type AdmissionPolicyUpsertRequest struct {
	Policies []*AdmissionPolicy
	WriteRequest
}

// AdmissionPolicyDeleteRequest deletes admission policies.
type AdmissionPolicyDeleteRequest struct {
	Names []string
	WriteRequest
}

// AdmissionPolicyListRequest lists the admission policies.
type AdmissionPolicyListRequest struct {
	QueryOptions
}

// AdmissionPolicyListResponse holds the admission policies.
type AdmissionPolicyListResponse struct {
	Policies []*AdmissionPolicy
	QueryMeta
}

// AdmissionPolicySpecificRequest names one admission policy.
type AdmissionPolicySpecificRequest struct {
	Name string
	QueryOptions
}

// SingleAdmissionPolicyResponse holds one admission policy or nil.
type SingleAdmissionPolicyResponse struct {
	Policy *AdmissionPolicy
	QueryMeta
}

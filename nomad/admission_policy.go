// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/infrashift/openronin/internal/cueconfig"
	"github.com/infrashift/openronin/nomad/structs"
)

// admissionHookName is the name of the admission policy validator.
const admissionHookName = "admission-policy"

// admissionJobText is the name of the job text in a CUE error.
const admissionJobText = "job.json"

// admissionPolicyText returns the name of the text of a policy in a CUE
// error.
func admissionPolicyText(name string) string {
	return "admission-policy/" + name + ".cue"
}

// admissionCompile returns an error if the CUE text of the policy does not
// compile (ADR-0044).
func admissionCompile(policy *structs.AdmissionPolicy) error {
	texts := []cueconfig.Text{{Name: admissionPolicyText(policy.Name), Data: policy.Policy}}
	_, err := cueconfig.Unify(policy.Name, texts, nil)
	return err
}

// admissionJobJSON returns the JSON text {"Job": <job>} that the check
// unifies with each policy.
func admissionJobJSON(job *structs.Job) (string, error) {
	data, err := json.MarshalIndent(map[string]*structs.Job{"Job": job}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode the job for the admission policies: %w", err)
	}
	return string(data), nil
}

// admissionCheck unifies the policy with the job JSON. It returns the CUE
// error if the result has a conflict or a regular field without a concrete
// value.
func admissionCheck(policy *structs.AdmissionPolicy, jobJSON string) error {
	texts := []cueconfig.Text{
		{Name: admissionPolicyText(policy.Name), Data: policy.Policy},
		{Name: admissionJobText, Data: jobJSON},
	}
	v, err := cueconfig.Unify(policy.Name, texts, nil)
	if err != nil {
		return err
	}
	return cueconfig.Concrete(v)
}

// jobAdmissionPolicyHook checks a job against each admission policy of its
// namespace (ADR-0044). A mandatory policy refuses the job. An advisory
// policy gives a warning.
type jobAdmissionPolicyHook struct {
	srv *Server
}

// Name returns the name of the validator.
func (jobAdmissionPolicyHook) Name() string {
	return admissionHookName
}

// The validator returns a warning for each advisory policy and an error for
// each mandatory policy that the job does not obey.
func (h jobAdmissionPolicyHook) Validate(job *structs.Job) ([]error, error) {
	policies, err := h.srv.State().AdmissionPoliciesOfNamespace(nil, job.Namespace)
	if err != nil || len(policies) == 0 {
		return nil, err
	}
	jobJSON, err := admissionJobJSON(job)
	if err != nil {
		return nil, err
	}
	var warnings, errs []error
	for _, policy := range policies {
		cerr := admissionCheck(policy, jobJSON)
		if cerr == nil {
			continue
		}
		werr := fmt.Errorf("admission policy %q: %w", policy.Name, cerr)
		if policy.EnforcementLevel == structs.AdmissionEnforcementAdvisory {
			warnings = append(warnings, werr)
			continue
		}
		errs = append(errs, werr)
	}
	return warnings, errors.Join(errs...)
}

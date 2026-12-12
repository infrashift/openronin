// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"github.com/infrashift/openronin/nomad/structs"
)

// enforceSubmitJob checks the admission policies of the submit-job scope. The
// first result holds the policy warnings. The second result is an error that
// stops the request. OpenRonin has no admission policies yet, so the function
// always allows the job.
func (j *Job) enforceSubmitJob(_ bool, _ *structs.Job, _ *structs.ACLToken, _ *structs.Namespace) (warnings, err error) {
	return nil, nil
}

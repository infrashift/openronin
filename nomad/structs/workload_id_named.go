// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"errors"
	"fmt"
	"slices"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
)

// Limits and defaults of the named identities of a task (ADR-0038).
const (
	// WorkloadIdentityDefaultTTL is the TTL of a named identity without a
	// TTL.
	WorkloadIdentityDefaultTTL = time.Hour

	// WorkloadIdentityMinTTL is the smallest TTL of a named identity.
	WorkloadIdentityMinTTL = time.Minute

	// WorkloadIdentityMaxTTL is the largest TTL of a named identity.
	WorkloadIdentityMaxTTL = 24 * time.Hour

	// MaxTaskIdentities is the maximum number of named identities of a task.
	MaxTaskIdentities = 16

	// MaxIdentityAudiences is the maximum number of audiences of a named
	// identity.
	MaxIdentityAudiences = 16

	// maxIdentityNameLength is the maximum length of the name of an
	// identity.
	maxIdentityNameLength = 64

	// WorkloadIdentityDefaultName is the name of the default identity. A
	// named identity cannot use it.
	WorkloadIdentityDefaultName = "default"

	// WorkloadIdentityVaultName is the name of the identity that logs in to
	// Vault (ADR-0038).
	WorkloadIdentityVaultName = "vault_default"

	// WorkloadIdentityMisoName is the name of the identity that logs in to
	// OpenMiso (ADR-0046). A Connect task gets it from the servers. Another
	// task declares it to get an OpenMiso token of its own (ADR-0050).
	WorkloadIdentityMisoName = "miso_default"

	// WorkloadIdentityMisoServiceName is the name of the identity of an
	// OpenMiso service. The client registers the service with the token of
	// this identity (ADR-0050). A task cannot use the name.
	WorkloadIdentityMisoServiceName = "miso_service"

	// WorkloadIdentityMisoGatewayName is the name of the identity with which
	// a server writes the configuration entry of a gateway in OpenMiso
	// (ADR-0052). A task cannot use the name.
	WorkloadIdentityMisoGatewayName = "miso_gateway"
)

// Canonicalize sets the default TTL of a named identity.
func (wi *WorkloadIdentity) Canonicalize() {
	if wi == nil || wi.Name == "" {
		return
	}
	if wi.TTL == 0 {
		wi.TTL = WorkloadIdentityDefaultTTL
	}
}

// validateDefault checks the default identity of a task. Only a named
// identity can have a name, an audience or a TTL.
func (wi *WorkloadIdentity) validateDefault() error {
	if wi == nil {
		return nil
	}
	if wi.Name != "" || len(wi.Audience) > 0 || wi.TTL != 0 {
		return errors.New("the identity without a name cannot have a name, an audience or a TTL; use Identities")
	}
	return nil
}

// validateNamed checks a named identity.
func (wi *WorkloadIdentity) validateNamed() error {
	if wi == nil {
		return errors.New("an identity is empty")
	}
	var errs []error
	if !validIdentityName(wi.Name) {
		errs = append(errs, fmt.Errorf("identity name %q must have 1 to %d letters, digits or underscores", wi.Name, maxIdentityNameLength))
	}
	if wi.Name == WorkloadIdentityDefaultName || wi.Name == WorkloadIdentityMisoServiceName ||
		wi.Name == WorkloadIdentityMisoGatewayName {
		errs = append(errs, fmt.Errorf("identity name %q is reserved", wi.Name))
	}
	if len(wi.Audience) == 0 || len(wi.Audience) > MaxIdentityAudiences {
		errs = append(errs, fmt.Errorf("identity %q must have 1 to %d audiences", wi.Name, MaxIdentityAudiences))
	}
	if slices.Contains(wi.Audience, "") {
		errs = append(errs, fmt.Errorf("identity %q has an empty audience", wi.Name))
	}
	if wi.TTL < WorkloadIdentityMinTTL || wi.TTL > WorkloadIdentityMaxTTL {
		errs = append(errs, fmt.Errorf("identity %q must have a TTL from %s to %s", wi.Name, WorkloadIdentityMinTTL, WorkloadIdentityMaxTTL))
	}
	return errors.Join(errs...)
}

// validIdentityName tells if the name has 1 to 64 ASCII letters, digits or
// underscores. The name is part of a file name and of an environment
// variable name.
func validIdentityName(name string) bool {
	if name == "" || len(name) > maxIdentityNameLength {
		return false
	}
	for _, r := range name {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// validateIdentities checks the default identity and the named identities of
// the task.
func (t *Task) validateIdentities() error {
	errs := []error{t.Identity.validateDefault()}
	if len(t.Identities) > MaxTaskIdentities {
		errs = append(errs, fmt.Errorf("a task can have at most %d identities", MaxTaskIdentities))
	}
	seen := make(map[string]struct{}, len(t.Identities))
	for _, wi := range t.Identities {
		if err := wi.validateNamed(); err != nil {
			errs = append(errs, err)
			continue
		}
		if _, ok := seen[wi.Name]; ok {
			errs = append(errs, fmt.Errorf("identity name %q is not unique", wi.Name))
		}
		seen[wi.Name] = struct{}{}
	}
	return errors.Join(errs...)
}

// IdentityByName returns the named identity of the task with the name, or
// nil.
func (t *Task) IdentityByName(name string) *WorkloadIdentity {
	for _, wi := range t.Identities {
		if wi != nil && wi.Name == name {
			return wi
		}
	}
	return nil
}

// copyIdentities returns a deep copy of a list of named identities.
func copyIdentities(ids []*WorkloadIdentity) []*WorkloadIdentity {
	if ids == nil {
		return nil
	}
	out := make([]*WorkloadIdentity, 0, len(ids))
	for _, wi := range ids {
		out = append(out, wi.Copy())
	}
	return out
}

// ToNamedIdentityClaims returns the claims of a named identity of a task of
// the allocation. The token is valid from now until now plus the TTL of the
// identity. The subject is
// "<region>:<namespace>:<job>:<group>:<task>:<identity>".
func (a *Allocation) ToNamedIdentityClaims(job *Job, taskName string, wi *WorkloadIdentity, now time.Time) *IdentityClaims {
	claims := a.ToTaskIdentityClaims(job, taskName)
	claims.setNamed(job, a, taskName, wi, now)
	claims.setMiso(job, a.TaskGroup, taskName)
	return claims
}

// ToServiceIdentityClaims returns the claims of the identity of an OpenMiso
// service of the allocation (ADR-0050). taskName is empty for a service of the
// group. name is the name of the service after the client interpolates it. The subject
// is "<region>:<namespace>:<job>:<group>:<service>:miso_service".
func (a *Allocation) ToServiceIdentityClaims(job *Job, taskName, name string, wi *WorkloadIdentity, now time.Time) *IdentityClaims {
	claims := a.ToTaskIdentityClaims(job, taskName)
	claims.setNamed(job, a, name, wi, now)
	namespace := ""
	if job != nil {
		if tg := job.LookupTaskGroup(a.TaskGroup); tg != nil {
			namespace = tg.Miso.GetNamespace()
		}
	}
	claims.MisoService, claims.MisoNamespace = &name, &namespace
	return claims
}

// ToGatewayIdentityClaims returns the claims of the identity with which a
// server writes the configuration entry of the gateway gw of the job
// (ADR-0052). The token has no allocation, because the server writes the
// entry before it schedules the job. The token is valid from now until now
// plus the TTL of wi. The subject is
// "<region>:<namespace>:<job>:<group>:<service>:miso_gateway".
func (j *Job) ToGatewayIdentityClaims(gw *GatewayConfigEntry, wi *WorkloadIdentity, now time.Time) *IdentityClaims {
	service, namespace, kind := gw.Service, gw.Namespace, gw.Kind()
	claims := &IdentityClaims{
		Namespace:       j.Namespace,
		JobID:           j.ID,
		MisoNamespace:   &namespace,
		MisoGateway:     &service,
		MisoGatewayKind: &kind,
	}
	if j.ParentID != "" {
		claims.JobID = j.ParentID
	}
	claims.Subject = fmt.Sprintf("%s:%s:%s:%s:%s:%s",
		j.Region, j.Namespace, claims.JobID, gw.Group, service, WorkloadIdentityMisoGatewayName)
	claims.Audience = jwt.ClaimStrings(slices.Clone(wi.Audience))
	start := jwt.NewNumericDate(now.UTC())
	claims.IssuedAt = start
	claims.NotBefore = start
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(wi.TTL).UTC())
	return claims
}

// setNamed sets the subject, the audience and the times of the token of a
// named identity. part is the name of the task or of the service.
func (c *IdentityClaims) setNamed(job *Job, a *Allocation, part string, wi *WorkloadIdentity, now time.Time) {
	region := ""
	if job != nil {
		region = job.Region
	}
	c.Subject = fmt.Sprintf("%s:%s:%s:%s:%s:%s",
		region, a.Namespace, c.JobID, a.TaskGroup, part, wi.Name)
	c.Audience = jwt.ClaimStrings(slices.Clone(wi.Audience))
	start := jwt.NewNumericDate(now.UTC())
	c.IssuedAt = start
	c.NotBefore = start
	c.ExpiresAt = jwt.NewNumericDate(now.Add(wi.TTL).UTC())
}

// setMiso sets the OpenMiso claims of a task. A task that uses OpenMiso (a
// Connect task, or a task with the identity miso_default) gets the OpenMiso
// namespace of its group. A Connect task also gets its service. The values
// come from the job in the state store, so a task cannot change them.
func (c *IdentityClaims) setMiso(job *Job, group, taskName string) {
	if job == nil {
		return
	}
	tg := job.LookupTaskGroup(group)
	if tg == nil {
		return
	}
	task := tg.LookupTask(taskName)
	if task == nil {
		return
	}
	if !task.UsesConnect() && task.IdentityByName(WorkloadIdentityMisoName) == nil {
		return
	}
	service, namespace := "", tg.Miso.GetNamespace()
	if task.UsesConnect() {
		service = task.Kind.Value()
	}
	c.MisoService, c.MisoNamespace = &service, &namespace
}

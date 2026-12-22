// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
)

// TestTask_ValidateIdentities checks the rules of the default identity and
// the named identities of a task (ADR-0038).
func TestTask_ValidateIdentities(t *testing.T) {
	ci.Parallel(t)

	named := func(name string) *WorkloadIdentity {
		return &WorkloadIdentity{Name: name, Audience: []string{"openbao"}, TTL: time.Hour}
	}
	cases := []struct {
		name string
		task *Task
		err  string
	}{
		{name: "none", task: &Task{}},
		{name: "default and named", task: &Task{
			Identity:   &WorkloadIdentity{Env: true},
			Identities: []*WorkloadIdentity{named("vault_default"), named("miso")},
		}},
		{name: "default with audience", task: &Task{
			Identity: &WorkloadIdentity{Audience: []string{"x"}},
		}, err: "use Identities"},
		{name: "service identity name", task: &Task{
			Identities: []*WorkloadIdentity{named(WorkloadIdentityMisoServiceName)},
		}, err: "is reserved"},
		{name: "gateway identity name", task: &Task{
			Identities: []*WorkloadIdentity{named(WorkloadIdentityMisoGatewayName)},
		}, err: "is reserved"},
		{name: "bad name", task: &Task{
			Identities: []*WorkloadIdentity{named("a-b")},
		}, err: "letters, digits or underscores"},
		{name: "long name", task: &Task{
			Identities: []*WorkloadIdentity{named(strings.Repeat("a", 65))},
		}, err: "letters, digits or underscores"},
		{name: "reserved name", task: &Task{
			Identities: []*WorkloadIdentity{named(WorkloadIdentityDefaultName)},
		}, err: "reserved"},
		{name: "same name", task: &Task{
			Identities: []*WorkloadIdentity{named("a"), named("a")},
		}, err: "not unique"},
		{name: "no audience", task: &Task{
			Identities: []*WorkloadIdentity{{Name: "a", TTL: time.Hour}},
		}, err: "1 to 16 audiences"},
		{name: "empty audience", task: &Task{
			Identities: []*WorkloadIdentity{{Name: "a", Audience: []string{""}, TTL: time.Hour}},
		}, err: "empty audience"},
		{name: "short TTL", task: &Task{
			Identities: []*WorkloadIdentity{{Name: "a", Audience: []string{"x"}, TTL: time.Second}},
		}, err: "TTL from"},
		{name: "long TTL", task: &Task{
			Identities: []*WorkloadIdentity{{Name: "a", Audience: []string{"x"}, TTL: 48 * time.Hour}},
		}, err: "TTL from"},
		{name: "nil identity", task: &Task{
			Identities: []*WorkloadIdentity{nil},
		}, err: "empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.task.validateIdentities()
			if tc.err == "" {
				must.NoError(t, err)
				return
			}
			must.ErrorContains(t, err, tc.err)
		})
	}

	many := &Task{}
	for i := 0; i <= MaxTaskIdentities; i++ {
		many.Identities = append(many.Identities, named("n"+strings.Repeat("x", i)))
	}
	must.ErrorContains(t, many.validateIdentities(), "at most 16 identities")
}

// TestWorkloadIdentity_CanonicalizeCopy checks the default TTL and the copy
// of a named identity.
func TestWorkloadIdentity_CanonicalizeCopy(t *testing.T) {
	ci.Parallel(t)

	wi := &WorkloadIdentity{Name: "a", Audience: []string{"x"}}
	wi.Canonicalize()
	must.Eq(t, WorkloadIdentityDefaultTTL, wi.TTL)

	def := &WorkloadIdentity{File: true}
	def.Canonicalize()
	must.Zero(t, def.TTL)

	task := &Task{Name: "web", Identities: []*WorkloadIdentity{wi}}
	cp := task.Copy()
	must.True(t, cp.Identities[0].Equal(wi))
	cp.Identities[0].Audience[0] = "y"
	must.Eq(t, "x", wi.Audience[0])
	must.False(t, cp.Identities[0].Equal(wi))
	must.Eq(t, wi, task.IdentityByName("a"))
	must.Nil(t, task.IdentityByName("b"))
}

// TestTaskDiff_Identities checks the diff of the named identities of a task.
func TestTaskDiff_Identities(t *testing.T) {
	ci.Parallel(t)

	oldTask := &Task{Name: "web", Identities: []*WorkloadIdentity{
		{Name: "a", Audience: []string{"x"}, TTL: time.Hour},
		{Name: "b", Audience: []string{"x"}, TTL: time.Hour},
	}}
	newTask := &Task{Name: "web", Identities: []*WorkloadIdentity{
		{Name: "b", Audience: []string{"y"}, TTL: time.Hour},
		{Name: "c", Audience: []string{"x"}, TTL: time.Hour},
	}}
	diff, err := oldTask.Diff(newTask, false)
	must.NoError(t, err)
	must.Eq(t, DiffTypeEdited, diff.Type)
	types := make([]DiffType, 0, len(diff.Objects))
	for _, obj := range diff.Objects {
		must.Eq(t, "Identities", obj.Name)
		types = append(types, obj.Type)
	}
	must.Eq(t, []DiffType{DiffTypeDeleted, DiffTypeEdited, DiffTypeAdded}, types)

	same, err := oldTask.Diff(oldTask.Copy(), false)
	must.NoError(t, err)
	must.Eq(t, DiffTypeNone, same.Type)
}

// TestAllocation_NamedIdentityClaims_Connect checks that only the token of a
// Connect task names its service (ADR-0046).
func TestAllocation_NamedIdentityClaims_Connect(t *testing.T) {
	ci.Parallel(t)

	job := &Job{ID: "j", Region: "global", TaskGroups: []*TaskGroup{{
		Name: "g",
		Miso: &Miso{Namespace: "team-a"},
		Tasks: []*Task{
			{Name: "app"},
			{Name: "connect-proxy-web", Kind: NewTaskKind(ConnectProxyPrefix, "web")},
			{Name: "gateway", Kind: NewTaskKind(ConnectIngressPrefix, "edge")},
		},
	}}}
	alloc := &Allocation{ID: "a", JobID: "j", Namespace: "default", TaskGroup: "g", Job: job}
	wi := &WorkloadIdentity{Name: WorkloadIdentityMisoName, Audience: []string{"openmiso"}, TTL: time.Hour}

	services := map[string]string{"connect-proxy-web": "web", "gateway": "edge"}
	for task, service := range services {
		claims := alloc.ToNamedIdentityClaims(job, task, wi, time.Now())
		must.Eq(t, &service, claims.MisoService, must.Sprintf("task %q", task))
		must.Eq(t, pointer.Of("team-a"), claims.MisoNamespace, must.Sprintf("task %q", task))
	}
	for _, task := range []string{"app", "missing"} {
		claims := alloc.ToNamedIdentityClaims(job, task, wi, time.Now())
		must.Nil(t, claims.MisoService, must.Sprintf("task %q", task))
		must.Nil(t, claims.MisoNamespace, must.Sprintf("task %q", task))
	}

	must.Nil(t, alloc.ToNamedIdentityClaims(nil, "connect-proxy-web", wi, time.Now()).MisoService)
	must.Nil(t, alloc.ToTaskIdentityClaims(job, "connect-proxy-web").MisoService)
}

// TestAllocation_NamedIdentityClaims_MisoTask checks that a task that declares
// miso_default gets the OpenMiso namespace of its group, but no service
// (ADR-0050).
func TestAllocation_NamedIdentityClaims_MisoTask(t *testing.T) {
	ci.Parallel(t)

	wi := &WorkloadIdentity{Name: WorkloadIdentityMisoName, Audience: []string{"openmiso"}, TTL: time.Hour}
	job := &Job{ID: "j", Region: "global", TaskGroups: []*TaskGroup{{
		Name:  "g",
		Miso:  &Miso{Namespace: "team-a"},
		Tasks: []*Task{{Name: "app", Identities: []*WorkloadIdentity{wi}}, {Name: "other"}},
	}}}
	alloc := &Allocation{ID: "a", JobID: "j", Namespace: "default", TaskGroup: "g", Job: job}

	// The token has miso_service with an empty value, so that a selector of
	// a binding rule can tell it from a service token.
	claims := alloc.ToNamedIdentityClaims(job, "app", wi, time.Now())
	must.Eq(t, pointer.Of("team-a"), claims.MisoNamespace)
	must.Eq(t, pointer.Of(""), claims.MisoService)
	must.Eq(t, "global:default:j:g:app:miso_default", claims.Subject)
	body, err := json.Marshal(claims)
	must.NoError(t, err)
	must.StrContains(t, string(body), `"miso_service":""`)

	other := alloc.ToNamedIdentityClaims(job, "other", wi, time.Now())
	must.Nil(t, other.MisoNamespace)
	body, err = json.Marshal(other)
	must.NoError(t, err)
	must.StrNotContains(t, string(body), "miso_service")
}

// TestAllocation_ServiceIdentityClaims checks the claims of the identity of an
// OpenMiso service (ADR-0050).
func TestAllocation_ServiceIdentityClaims(t *testing.T) {
	ci.Parallel(t)

	job := &Job{ID: "j", Region: "global", TaskGroups: []*TaskGroup{{
		Name:  "g",
		Miso:  &Miso{Namespace: "team-a"},
		Tasks: []*Task{{Name: "app"}},
	}}}
	alloc := &Allocation{ID: "a", JobID: "j", Namespace: "default", TaskGroup: "g", Job: job}
	wi := &WorkloadIdentity{Name: WorkloadIdentityMisoServiceName, Audience: []string{"openmiso"}, TTL: time.Hour}
	now := time.Now()

	group := alloc.ToServiceIdentityClaims(job, "", "web", wi, now)
	must.Eq(t, pointer.Of("web"), group.MisoService)
	must.Eq(t, pointer.Of("team-a"), group.MisoNamespace)
	must.Eq(t, "", group.TaskName)
	must.Eq(t, "global:default:j:g:web:miso_service", group.Subject)
	must.Eq(t, jwt.ClaimStrings{"openmiso"}, group.Audience)
	must.Eq(t, now.Add(time.Hour).Unix(), group.ExpiresAt.Unix())

	task := alloc.ToServiceIdentityClaims(job, "app", "api", wi, now)
	must.Eq(t, "app", task.TaskName)
	must.Eq(t, pointer.Of("api"), task.MisoService)

	must.Eq(t, pointer.Of(""), alloc.ToServiceIdentityClaims(nil, "", "web", wi, now).MisoNamespace)
}

// TestJob_ToGatewayIdentityClaims checks the claims of the identity of a
// gateway entry (ADR-0052). A dispatched job uses the ID of its parent.
func TestJob_ToGatewayIdentityClaims(t *testing.T) {
	ci.Parallel(t)

	now := time.Unix(1_700_000_000, 0)
	wi := &WorkloadIdentity{Name: WorkloadIdentityMisoGatewayName, Audience: []string{"openmiso-gateways"}, TTL: 5 * time.Minute}
	job := &Job{Region: "r1", Namespace: "prod", ID: "egress/dispatch-1", ParentID: "egress"}
	gw := &GatewayConfigEntry{Group: "g", Service: "llm-egress", Terminating: new(ConsulTerminatingConfigEntry)}

	claims := job.ToGatewayIdentityClaims(gw, wi, now)
	must.Eq(t, "prod", claims.Namespace)
	must.Eq(t, "egress", claims.JobID)
	must.Eq(t, "", claims.AllocationID)
	must.Eq(t, "", claims.TaskName)
	must.Nil(t, claims.MisoService)
	must.Eq(t, "", *claims.MisoNamespace)
	must.Eq(t, "llm-egress", *claims.MisoGateway)
	must.Eq(t, GatewayKindTerminating, *claims.MisoGatewayKind)
	must.Eq(t, "r1:prod:egress:g:llm-egress:miso_gateway", claims.Subject)
	must.Eq(t, []string{"openmiso-gateways"}, []string(claims.Audience))
	must.Eq(t, now.UTC(), claims.IssuedAt.Time)
	must.Eq(t, now.Add(5*time.Minute).UTC(), claims.ExpiresAt.Time)

	// The JSON of the token always has the gateway claims.
	body, err := json.Marshal(claims)
	must.NoError(t, err)
	must.StrContains(t, string(body), `"miso_namespace":""`)
	must.StrContains(t, string(body), `"miso_gateway_kind":"terminating-gateway"`)
	must.StrNotContains(t, string(body), "miso_service")
}

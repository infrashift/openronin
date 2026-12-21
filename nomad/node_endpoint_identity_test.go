// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	msgpackrpc "github.com/hashicorp/net-rpc-msgpackrpc"
	"github.com/shoenig/test/must"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/uuid"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/infrashift/openronin/testutil"
)

// TestNodeEndpoint_SignIdentities checks that a node gets signed tokens only
// for the named identities of its own allocations (ADR-0038).
func TestNodeEndpoint_SignIdentities(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) { c.NumSchedulers = 0 })
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	node, other := mock.Node(), mock.Node()
	for _, n := range []*structs.Node{node, other} {
		reg := &structs.NodeRegisterRequest{Node: n, WriteRequest: structs.WriteRequest{Region: "global"}}
		var resp structs.NodeUpdateResponse
		must.NoError(t, msgpackrpc.CallWithCodec(codec, "Node.Register", reg, &resp))
	}

	job := mock.Job()
	task := job.TaskGroups[0].Tasks[0]
	task.Identities = []*structs.WorkloadIdentity{{Name: "bao", Audience: []string{"openbao"}, TTL: time.Hour}}
	mine, theirs, done := mock.Alloc(), mock.Alloc(), mock.Alloc()
	for _, a := range []*structs.Allocation{mine, theirs, done} {
		a.Job, a.JobID, a.NodeID = job, job.ID, node.ID
	}
	theirs.NodeID = other.ID
	done.ClientStatus = structs.AllocClientStatusComplete
	store := s1.fsm.State()
	latest, err := store.LatestIndex()
	must.NoError(t, err)
	must.NoError(t, store.UpsertJob(structs.MsgTypeTestSetup, latest, nil, job))
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, latest, []*structs.Allocation{mine, theirs, done}))

	sign := func(token string, reqs ...structs.WorkloadIdentityRequest) (*structs.IdentitySignResponse, error) {
		req := &structs.IdentitySignRequest{
			NodeID:       node.ID,
			Identities:   reqs,
			QueryOptions: structs.QueryOptions{Region: "global", AuthToken: token},
		}
		var resp structs.IdentitySignResponse
		callErr := msgpackrpc.CallWithCodec(codec, "Node.SignIdentities", req, &resp)
		return &resp, callErr
	}
	want := structs.WorkloadIdentityRequest{AllocID: mine.ID, TaskName: task.Name, IdentityName: "bao"}

	// The request needs the secret of the node and at least one identity.
	_, err = sign("wrong", want)
	must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())
	_, err = sign(node.SecretID)
	must.ErrorContains(t, err, "1 to 64 identities")

	resp, err := sign(node.SecretID,
		want,
		structs.WorkloadIdentityRequest{AllocID: mine.ID, TaskName: task.Name, IdentityName: "nope"},
		structs.WorkloadIdentityRequest{AllocID: mine.ID, TaskName: "nope", IdentityName: "bao"},
		structs.WorkloadIdentityRequest{AllocID: theirs.ID, TaskName: task.Name, IdentityName: "bao"},
		structs.WorkloadIdentityRequest{AllocID: done.ID, TaskName: task.Name, IdentityName: "bao"},
		structs.WorkloadIdentityRequest{AllocID: uuid.Generate(), TaskName: task.Name, IdentityName: "bao"},
	)
	must.NoError(t, err)
	must.SliceLen(t, 1, resp.Signed)
	reasons := map[string]string{}
	for _, r := range resp.Rejections {
		reasons[r.AllocID+"/"+r.TaskName+"/"+r.IdentityName] = r.Reason
	}
	must.MapLen(t, 5, reasons)
	must.Eq(t, structs.IdentityRejectIdentityNotFound, reasons[mine.ID+"/"+task.Name+"/nope"])
	must.Eq(t, structs.IdentityRejectTaskNotFound, reasons[mine.ID+"/nope/bao"])
	must.Eq(t, structs.IdentityRejectAllocNotFound, reasons[theirs.ID+"/"+task.Name+"/bao"])
	must.Eq(t, structs.IdentityRejectAllocTerminal, reasons[done.ID+"/"+task.Name+"/bao"])

	signed := resp.Signed[0]
	must.Eq(t, want, signed.WorkloadIdentityRequest)
	must.True(t, signed.Expiration.After(time.Now().Add(50*time.Minute)))

	// OpenRonin does not accept a token with an audience.
	_, err = s1.encrypter.VerifyClaim(signed.JWT)
	must.ErrorContains(t, err, "audience")

	// The public key checks the token. The token has the subject, the
	// audience and the expiry.
	claims := &structs.IdentityClaims{}
	_, err = jwt.ParseWithClaims(signed.JWT, claims, func(tok *jwt.Token) (any, error) {
		kid, ok := tok.Header["kid"].(string)
		must.True(t, ok)
		return s1.encrypter.PublicKey(kid)
	}, jwt.WithValidMethods([]string{structs.PublicKeyAlgorithmEdDSA}), jwt.WithAudience("openbao"))
	must.NoError(t, err)
	must.Eq(t, "global:default:"+job.ID+":"+mine.TaskGroup+":"+task.Name+":bao", claims.Subject)
	must.Eq(t, mine.ID, claims.AllocationID)
	must.Eq(t, task.Name, claims.TaskName)
	must.Eq(t, signed.Expiration.Unix(), claims.ExpiresAt.Unix())
}

// TestNodeEndpoint_SignIdentities_Service checks the identities of the
// OpenMiso services (ADR-0050). The server interpolates the names of the
// services, and signs only for a name that the job has.
func TestNodeEndpoint_SignIdentities_Service(t *testing.T) {
	ci.Parallel(t)

	s1, cleanupS1 := TestServer(t, func(c *Config) {
		c.NumSchedulers = 0
		c.ConsulConfig.DefaultIdentity = &config.MisoIdentityConfig{Audience: []string{"miso"}, TTL: 30 * time.Minute}
	})
	t.Cleanup(cleanupS1)
	codec := rpcClient(t, s1)
	testutil.WaitForLeader(t, s1.RPC)

	node := mock.Node()
	reg := &structs.NodeRegisterRequest{Node: node, WriteRequest: structs.WriteRequest{Region: "global"}}
	var regResp structs.NodeUpdateResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Node.Register", reg, &regResp))

	job := mock.Job()
	tg := job.TaskGroups[0]
	tg.Miso = &structs.Miso{Namespace: "team-a"}
	tg.Services = []*structs.Service{{Name: "${RONIN_JOB_NAME}-web", Provider: structs.ServiceProviderMiso}}
	task := tg.Tasks[0]
	task.Services = []*structs.Service{{Name: "api-${RONIN_TASK_NAME}", Provider: structs.ServiceProviderMiso}}
	alloc := mock.Alloc()
	alloc.Job, alloc.JobID, alloc.NodeID = job, job.ID, node.ID
	store := s1.fsm.State()
	latest, err := store.LatestIndex()
	must.NoError(t, err)
	must.NoError(t, store.UpsertJob(structs.MsgTypeTestSetup, latest, nil, job))
	must.NoError(t, store.UpsertAllocs(structs.MsgTypeTestSetup, latest, []*structs.Allocation{alloc}))

	service := func(taskName, name, identity string) structs.WorkloadIdentityRequest {
		return structs.WorkloadIdentityRequest{AllocID: alloc.ID, TaskName: taskName, IdentityName: identity, ServiceName: name}
	}
	groupName := job.Name + "-web"
	taskName := "api-" + task.Name
	req := &structs.IdentitySignRequest{
		NodeID: node.ID,
		Identities: []structs.WorkloadIdentityRequest{
			service("", groupName, structs.WorkloadIdentityMisoServiceName),
			service(task.Name, taskName, structs.WorkloadIdentityMisoServiceName),
			service("", "${RONIN_JOB_NAME}-web", structs.WorkloadIdentityMisoServiceName),
			service("", taskName, structs.WorkloadIdentityMisoServiceName),
			service("nope", taskName, structs.WorkloadIdentityMisoServiceName),
			service("", groupName, structs.WorkloadIdentityMisoName),
		},
		QueryOptions: structs.QueryOptions{Region: "global", AuthToken: node.SecretID},
	}
	var resp structs.IdentitySignResponse
	must.NoError(t, msgpackrpc.CallWithCodec(codec, "Node.SignIdentities", req, &resp))
	must.SliceLen(t, 2, resp.Signed)

	reasons := map[string]string{}
	for _, r := range resp.Rejections {
		reasons[r.TaskName+"/"+r.ServiceName+"/"+r.IdentityName] = r.Reason
	}
	must.Eq(t, map[string]string{
		"/${RONIN_JOB_NAME}-web/miso_service": structs.IdentityRejectServiceNotFound,
		"/" + taskName + "/miso_service":      structs.IdentityRejectServiceNotFound,
		"nope/" + taskName + "/miso_service":  structs.IdentityRejectTaskNotFound,
		"/" + groupName + "/miso_default":     structs.IdentityRejectIdentityNotFound,
	}, reasons)

	for i, want := range []struct{ task, service string }{{"", groupName}, {task.Name, taskName}} {
		signed := resp.Signed[i]
		claims := &structs.IdentityClaims{}
		_, err = jwt.ParseWithClaims(signed.JWT, claims, func(tok *jwt.Token) (any, error) {
			kid, ok := tok.Header["kid"].(string)
			must.True(t, ok)
			return s1.encrypter.PublicKey(kid)
		}, jwt.WithValidMethods([]string{structs.PublicKeyAlgorithmEdDSA}), jwt.WithAudience("miso"))
		must.NoError(t, err)
		must.Eq(t, &want.service, claims.MisoService)
		must.Eq(t, pointer.Of("team-a"), claims.MisoNamespace)
		must.Eq(t, want.task, claims.TaskName)
		must.Eq(t, "global:default:"+job.ID+":"+tg.Name+":"+want.service+":miso_service", claims.Subject)
		must.True(t, signed.Expiration.Before(time.Now().Add(31*time.Minute)))
	}
}

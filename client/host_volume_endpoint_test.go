// SPDX-License-Identifier: MPL-2.0

package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/nomad"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/testutil"
)

// hostVolumeCluster is one server and one client with ACLs on.
type hostVolumeCluster struct {
	t      *testing.T
	server *nomad.Server
	client *Client
	root   string
	dir    string
	index  uint64
}

// newHostVolumeCluster starts a server and a client. The client permits a
// register of the paths in registerPath.
func newHostVolumeCluster(t *testing.T, registerPath string) *hostVolumeCluster {
	s1, addr, root, cleanupS1 := testACLServer(t, func(c *nomad.Config) { c.Region = "global" })
	t.Cleanup(cleanupS1)
	testutil.WaitForLeader(t, s1.RPC)
	dir := filepath.Join(t.TempDir(), "volumes")
	c1, cleanup := TestClient(t, func(c *config.Config) {
		c.Servers = []string{addr}
		c.ACLEnabled = true
		c.HostVolumesDir = dir
		c.HostVolumeRegisterPaths = []string{registerPath}
		c.HostVolumes = map[string]*structs.ClientHostVolumeConfig{"static": {Name: "static", Path: t.TempDir()}}
	})
	t.Cleanup(func() { must.NoError(t, cleanup()) })
	cl := &hostVolumeCluster{t: t, server: s1, client: c1, root: root.SecretID, dir: dir, index: 1000}
	cl.eventually("the node has a connection", func() error {
		node, err := s1.State().NodeByID(nil, c1.NodeID())
		if err != nil {
			return err
		}
		if node == nil || node.Status != structs.NodeStatusReady || node.Attributes[structs.HostVolumeAttrDirectory] == "" {
			return errors.New("node is not ready")
		}
		var resp structs.NodeMetaResponse
		req := &structs.NodeSpecificRequest{NodeID: node.ID, QueryOptions: structs.QueryOptions{Region: "global", AuthToken: root.SecretID}}
		return s1.RPC("NodeMeta.Read", req, &resp)
	})
	return cl
}

// eventually waits until check returns no error.
func (c *hostVolumeCluster) eventually(what string, check func() error) {
	c.t.Helper()
	must.Wait(c.t, wait.InitialSuccess(wait.ErrorFunc(check),
		wait.Timeout(60*time.Second), wait.Gap(50*time.Millisecond)), must.Sprint(what))
}

// token makes a token with the capabilities in the namespace.
func (c *hostVolumeCluster) token(namespace string, capabilities ...string) string {
	c.index += 10
	return mock.CreatePolicyAndToken(c.t, c.server.State(), c.index, fmt.Sprintf("p%d", c.index),
		mock.NamespacePolicy(namespace, "", capabilities)).SecretID
}

// namespace makes a namespace.
func (c *hostVolumeCluster) namespace(name string) {
	c.index += 10
	must.NoError(c.t, c.server.State().UpsertNamespaces(c.index, []*structs.Namespace{{Name: name}}))
}

func (c *hostVolumeCluster) write(token string) structs.WriteRequest {
	return structs.WriteRequest{Region: "global", AuthToken: token}
}

func (c *hostVolumeCluster) query(token, namespace string) structs.QueryOptions {
	return structs.QueryOptions{Region: "global", AuthToken: token, Namespace: namespace}
}

// create sends a create or a register request.
func (c *hostVolumeCluster) create(token string, vol *structs.HostVolume) (*structs.HostVolumeStub, error) {
	method := "HostVolume.Create"
	if vol.Path != "" {
		method = "HostVolume.Register"
	}
	var resp structs.HostVolumeCreateResponse
	err := c.server.RPC(method, &structs.HostVolumeCreateRequest{Volume: vol, WriteRequest: c.write(token)}, &resp)
	return resp.Volume, err
}

// ready waits until the servers know that the volume is ready.
func (c *hostVolumeCluster) ready(id string) {
	c.t.Helper()
	c.eventually("the volume is ready", func() error {
		var resp structs.HostVolumeGetResponse
		if err := c.server.RPC("HostVolume.Get", &structs.HostVolumeGetRequest{VolumeID: id, QueryOptions: c.query(c.root, "")}, &resp); err != nil {
			return err
		}
		if resp.Volume == nil || resp.Volume.State != structs.HostVolumeStateReady {
			return fmt.Errorf("volume is %v", resp.Volume)
		}
		return nil
	})
}

func (c *hostVolumeCluster) delete(token, id string, force bool) error {
	var resp structs.HostVolumeDeleteResponse
	return c.server.RPC("HostVolume.Delete", &structs.HostVolumeDeleteRequest{VolumeID: id, Force: force, WriteRequest: c.write(token)}, &resp)
}

// list returns the IDs of the volumes that the token can see.
func (c *hostVolumeCluster) list(token, namespace string) ([]string, error) {
	var resp structs.HostVolumeListResponse
	err := c.server.RPC("HostVolume.List", &structs.HostVolumeListRequest{QueryOptions: c.query(token, namespace)}, &resp)
	ids := make([]string, 0, len(resp.Volumes))
	for _, v := range resp.Volumes {
		ids = append(ids, v.ID)
	}
	return ids, err
}

// run registers the job and waits for one allocation that runs, with an ID
// that is not old.
func (c *hostVolumeCluster) run(job *structs.Job, old string) *structs.Allocation {
	c.t.Helper()
	var resp structs.JobRegisterResponse
	write := c.write(c.root)
	write.Namespace = job.Namespace
	must.NoError(c.t, c.server.RPC("Job.Register", &structs.JobRegisterRequest{Job: job, WriteRequest: write}, &resp))
	var found *structs.Allocation
	c.eventually("the job runs", func() error {
		allocs, err := c.server.State().AllocsByJob(nil, job.Namespace, job.ID, true)
		if err != nil {
			return err
		}
		for _, a := range allocs {
			if a.ID != old && a.ClientStatus == structs.AllocClientStatusRunning && !a.TerminalStatus() {
				found = a
				return nil
			}
		}
		return fmt.Errorf("no new allocation of %d runs", len(allocs))
	})
	return found
}

// stop stops the job and waits until its allocations stopped.
func (c *hostVolumeCluster) stop(job *structs.Job, purge bool) {
	c.t.Helper()
	var resp structs.JobDeregisterResponse
	write := c.write(c.root)
	write.Namespace = job.Namespace
	must.NoError(c.t, c.server.RPC("Job.Deregister", &structs.JobDeregisterRequest{JobID: job.ID, Purge: purge, WriteRequest: write}, &resp))
	c.eventually("the job stops", func() error {
		allocs, err := c.server.State().AllocsByJob(nil, job.Namespace, job.ID, true)
		if err != nil {
			return err
		}
		for _, a := range allocs {
			if !a.ClientTerminalStatus() {
				return fmt.Errorf("allocation %s has the status %s", a.ID, a.ClientStatus)
			}
		}
		return nil
	})
}

// mockDriverVolumeJob returns a job for the mock driver that writes a volume.
func mockDriverVolumeJob(source string, sticky bool) *structs.Job {
	job := mock.HostVolumeJob(source, sticky)
	tg := job.TaskGroups[0]
	job.Constraints, tg.Constraints, tg.Networks, tg.Services = nil, nil, nil, nil
	tg.Update, tg.Migrate = nil, nil
	tg.Tasks[0].Services = nil
	tg.Tasks[0].Driver = "mock_driver"
	tg.Tasks[0].Config = map[string]any{"run_for": "600s"}
	return job
}

// TestClient_HostVolume_Life checks a volume from its create to its delete,
// with a sticky job, through a server and a client.
func TestClient_HostVolume_Life(t *testing.T) {
	ci.Parallel(t)
	c := newHostVolumeCluster(t, "/none")
	node := c.client.NodeID()

	vol, err := c.create(c.root, &structs.HostVolume{Name: "data"})
	must.NoError(t, err)
	must.Eq(t, node, vol.NodeID)
	c.ready(vol.ID)
	must.DirExists(t, filepath.Join(c.dir, vol.ID))
	must.MapLen(t, 2, c.client.Node().HostVolumes)

	_, err = c.create(c.root, &structs.HostVolume{Name: "data"})
	must.ErrorContains(t, err, "the node has a host volume with the name")
	_, err = c.create(c.root, &structs.HostVolume{Name: "data", NodeID: node})
	must.ErrorContains(t, err, "has a host volume with the name")
	_, err = c.create(c.root, &structs.HostVolume{Name: "static"})
	must.ErrorContains(t, err, "static host volume")

	// A reload of the static volumes keeps the dynamic volume.
	must.NoError(t, c.client.reloadHostVolumes(nil))
	must.MapContainsKey(t, c.client.Node().HostVolumes, "data")
	must.ErrorContains(t, c.client.reloadHostVolumes(map[string]*structs.ClientHostVolumeConfig{
		"data": {Name: "data", Path: t.TempDir()},
	}), "dynamic host volume with the name")

	job := mockDriverVolumeJob("data", true)
	first := c.run(job, "")
	must.Eq(t, map[string]string{"data": vol.ID}, first.HostVolumeIDs)
	must.ErrorContains(t, c.delete(c.root, vol.ID, false), "uses the host volume")
	must.ErrorContains(t, c.delete(c.root, vol.ID, true), "forced delete is only for a node that is down")

	// The new allocation of an update starts on the same volume. It waits
	// for the end of the old writer.
	update := job.Copy()
	update.TaskGroups[0].Tasks[0].Env = map[string]string{"NEW": "1"}
	second := c.run(update, first.ID)
	must.Eq(t, vol.ID, second.HostVolumeIDs["data"])
	claims, err := c.server.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Len(t, 1, claims)
	must.Eq(t, second.ID, claims[0].AllocID)

	c.stop(job, true)
	claims, err = c.server.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	must.SliceEmpty(t, claims)
	c.eventually("the client permits the delete", func() error { return c.delete(c.root, vol.ID, false) })
	must.DirNotExists(t, filepath.Join(c.dir, vol.ID))
	ids, err := c.list(c.root, "*")
	must.NoError(t, err)
	must.SliceEmpty(t, ids)
}

// TestClient_HostVolume_Blocked checks that a blocked job starts after the
// create of its volume, and after the end of a writer.
func TestClient_HostVolume_Blocked(t *testing.T) {
	ci.Parallel(t)
	c := newHostVolumeCluster(t, "/none")
	job := mockDriverVolumeJob("data", false)
	var resp structs.JobRegisterResponse
	write := c.write(c.root)
	write.Namespace = job.Namespace
	must.NoError(t, c.server.RPC("Job.Register", &structs.JobRegisterRequest{Job: job, WriteRequest: write}, &resp))
	c.eventually("the evaluation is blocked", func() error {
		evals, err := c.server.State().EvalsByJob(nil, job.Namespace, job.ID)
		if err != nil {
			return err
		}
		for _, e := range evals {
			if e.Status == structs.EvalStatusBlocked {
				return nil
			}
		}
		return errors.New("no blocked evaluation")
	})

	_, err := c.create(c.root, &structs.HostVolume{Name: "data"})
	must.NoError(t, err)
	running := func(j *structs.Job) func() error {
		return func() error {
			allocs, err := c.server.State().AllocsByJob(nil, j.Namespace, j.ID, true)
			if err != nil {
				return err
			}
			if len(allocs) == 0 || allocs[0].ClientStatus != structs.AllocClientStatusRunning {
				return errors.New("the job does not run")
			}
			return nil
		}
	}
	c.eventually("the job starts after the create", running(job))

	second := mockDriverVolumeJob("data", false)
	must.NoError(t, c.server.RPC("Job.Register", &structs.JobRegisterRequest{Job: second, WriteRequest: write}, &resp))
	c.stop(job, false)
	c.eventually("the second job starts after the first", running(second))
}

// TestClient_HostVolume_Register checks the two gates of a register: the
// capability, and the paths of the client.
func TestClient_HostVolume_Register(t *testing.T) {
	ci.Parallel(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	must.NoError(t, err)
	allowed, secret := filepath.Join(root, "allowed"), filepath.Join(root, "secret")
	must.NoError(t, os.MkdirAll(filepath.Join(allowed, "db"), 0o750))
	must.NoError(t, os.Mkdir(secret, 0o750))
	must.NoError(t, os.Symlink(secret, filepath.Join(allowed, "link")))
	c := newHostVolumeCluster(t, allowed)
	node := c.client.NodeID()

	request := func(path string) *structs.HostVolume {
		return &structs.HostVolume{Name: "db", NodeID: node, Path: path}
	}
	writer := c.token("default", acl.NamespaceCapabilityHostVolumeCreate)
	_, err = c.create(writer, request(filepath.Join(allowed, "db")))
	must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())

	// The backend of a create request cannot name a path.
	var resp structs.HostVolumeCreateResponse
	err = c.server.RPC("HostVolume.Create", &structs.HostVolumeCreateRequest{
		Volume:       &structs.HostVolume{Name: "db", NodeID: node, Backend: structs.HostVolumeBackendPath, Path: secret},
		WriteRequest: c.write(writer),
	}, &resp)
	must.ErrorContains(t, err, "use register")

	registrar := c.token("default", acl.NamespaceCapabilityHostVolumeRegister)
	for _, path := range []string{secret, filepath.Join(allowed, "link")} {
		_, err = c.create(registrar, request(path))
		must.ErrorContains(t, err, "RegisterPaths")
	}
	ids, err := c.list(c.root, "*")
	must.NoError(t, err)
	must.SliceEmpty(t, ids)

	vol, err := c.create(registrar, request(filepath.Join(allowed, "db")))
	must.NoError(t, err)
	c.ready(vol.ID)
	must.NoError(t, c.delete(c.root, vol.ID, false))
	must.DirExists(t, filepath.Join(allowed, "db"))
}

// TestClient_HostVolume_Namespaces checks that a token of one namespace cannot
// see or change the volumes and the claims of a different namespace. It has
// the cases of the public bulletins CVE-2026-14896 and CVE-2026-102260.
func TestClient_HostVolume_Namespaces(t *testing.T) {
	ci.Parallel(t)
	c := newHostVolumeCluster(t, "/none")
	c.namespace("other")
	mine, err := c.create(c.root, &structs.HostVolume{Name: "mine"})
	must.NoError(t, err)
	theirs, err := c.create(c.root, &structs.HostVolume{Name: "theirs", Namespace: "other"})
	must.NoError(t, err)
	c.ready(mine.ID)
	c.ready(theirs.ID)
	job := mockDriverVolumeJob("theirs", true)
	job.Namespace = "other"
	c.run(job, "")
	claims, err := c.server.State().HostVolumeClaims(nil)
	must.NoError(t, err)
	must.Len(t, 1, claims)

	token := c.token("default", acl.NamespaceCapabilityHostVolumeRead,
		acl.NamespaceCapabilityHostVolumeCreate, acl.NamespaceCapabilityHostVolumeDelete)
	ids, err := c.list(token, "*")
	must.NoError(t, err)
	must.Eq(t, []string{mine.ID}, ids)
	_, err = c.list(token, "other")
	must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())

	// The namespace of the request does not change the result.
	var get structs.HostVolumeGetResponse
	must.NoError(t, c.server.RPC("HostVolume.Get", &structs.HostVolumeGetRequest{VolumeID: theirs.ID, QueryOptions: c.query(token, "default")}, &get))
	must.Nil(t, get.Volume)
	must.ErrorContains(t, c.delete(token, theirs.ID, false), "does not exist")
	_, err = c.create(token, &structs.HostVolume{Name: "new", Namespace: "other"})
	must.ErrorContains(t, err, structs.ErrPermissionDenied.Error())

	var list structs.HostVolumeClaimListResponse
	must.NoError(t, c.server.RPC("HostVolume.ListClaims", &structs.HostVolumeClaimListRequest{QueryOptions: c.query(token, "*")}, &list))
	must.SliceEmpty(t, list.Claims)
	must.NoError(t, c.server.RPC("HostVolume.ListClaims", &structs.HostVolumeClaimListRequest{QueryOptions: c.query(c.root, "*")}, &list))
	must.Len(t, 1, list.Claims)
	deleteClaim := func(token string) error {
		var resp structs.GenericResponse
		write := c.write(token)
		write.Namespace = "default"
		return c.server.RPC("HostVolume.DeleteClaim", &structs.HostVolumeClaimDeleteRequest{ClaimID: claims[0].ID, WriteRequest: write}, &resp)
	}
	must.ErrorContains(t, deleteClaim(token), "does not exist")
	must.ErrorContains(t, deleteClaim(c.token("other", acl.NamespaceCapabilityHostVolumeRead)), structs.ErrPermissionDenied.Error())
	must.NoError(t, deleteClaim(c.token("other", acl.NamespaceCapabilityHostVolumeDelete)))

	// A direct call of the client endpoint cannot delete a volume, or send a
	// false record.
	direct := func(method, token, id string) error {
		var resp structs.ClientHostVolumeResponse
		return c.server.RPC(method, &structs.ClientHostVolumeRequest{
			VolumeID: id, Volume: &structs.HostVolume{ID: id, Name: "theirs", Namespace: "default"}, QueryOptions: c.query(token, "default"),
		}, &resp)
	}
	must.ErrorContains(t, direct("ClientHostVolume.Delete", token, theirs.ID), "does not exist")
	must.ErrorContains(t, direct("ClientHostVolume.Create", token, theirs.ID), "does not exist")
	must.ErrorContains(t, direct("ClientHostVolume.Delete", token, mine.ID), "does not agree with the request")
	must.ErrorContains(t, direct("ClientHostVolume.Create", token, "../../etc"), "does not exist")
	must.MapLen(t, 3, c.client.Node().HostVolumes)
}

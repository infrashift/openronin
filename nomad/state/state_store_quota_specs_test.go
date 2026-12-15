// SPDX-License-Identifier: MPL-2.0

package state

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/shoenig/test/must"
)

func TestStateStore_QuotaSpecs(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	spec := &structs.QuotaSpec{Name: "apps", Limit: &structs.QuotaLimit{CPU: 1000}}
	must.NoError(t, s.UpsertQuotaSpecs(structs.MsgTypeTestSetup, 10, []*structs.QuotaSpec{spec}))
	got, err := s.QuotaSpecByName(nil, "apps")
	must.NoError(t, err)
	must.Eq(t, uint64(10), got.CreateIndex)
	must.NotNil(t, got.Hash)

	changed := &structs.QuotaSpec{Name: "apps", Limit: &structs.QuotaLimit{CPU: 2000}}
	must.NoError(t, s.UpsertQuotaSpecs(structs.MsgTypeTestSetup, 11, []*structs.QuotaSpec{changed}))
	got, err = s.QuotaSpecByName(nil, "apps")
	must.NoError(t, err)
	must.Eq(t, uint64(10), got.CreateIndex)
	must.Eq(t, uint64(11), got.ModifyIndex)
	index, err := s.Index(TableQuotaSpecs)
	must.NoError(t, err)
	must.Eq(t, uint64(11), index)

	// A namespace cannot name a quota that does not exist.
	ns := mock.Namespace()
	ns.Quota = "unknown"
	must.ErrorContains(t, s.UpsertNamespaces(12, []*structs.Namespace{ns}), "non-existent quota")

	// The state store refuses to delete a quota that a namespace names.
	ns = ns.Copy()
	ns.Quota = "apps"
	must.NoError(t, s.UpsertNamespaces(13, []*structs.Namespace{ns}))
	must.ErrorContains(t, s.DeleteQuotaSpecs(structs.MsgTypeTestSetup, 14, []string{"apps"}), "in use by namespaces")
	must.ErrorContains(t, s.DeleteQuotaSpecs(structs.MsgTypeTestSetup, 14, []string{"other"}), "not found")

	ns = ns.Copy()
	ns.Quota = ""
	must.NoError(t, s.UpsertNamespaces(15, []*structs.Namespace{ns}))
	must.NoError(t, s.DeleteQuotaSpecs(structs.MsgTypeTestSetup, 16, []string{"apps"}))
	got, err = s.QuotaSpecByName(nil, "apps")
	must.NoError(t, err)
	must.Nil(t, got)
}

func TestStateStore_QuotaState(t *testing.T) {
	ci.Parallel(t)
	s := testStateStore(t)

	spec := &structs.QuotaSpec{Name: "apps", Limit: &structs.QuotaLimit{CPU: 1000}}
	must.NoError(t, s.UpsertQuotaSpecs(structs.MsgTypeTestSetup, 10, []*structs.QuotaSpec{spec}))
	nsA, nsB, nsFree := mock.Namespace(), mock.Namespace(), mock.Namespace()
	nsA.Quota, nsB.Quota = "apps", "apps"
	must.NoError(t, s.UpsertNamespaces(11, []*structs.Namespace{nsA, nsB, nsFree}))

	running := mock.Alloc()
	running.Namespace = nsA.Name
	other := mock.Alloc()
	other.Namespace = nsB.Name
	stopped := mock.Alloc()
	stopped.Namespace = nsA.Name
	stopped.DesiredStatus = structs.AllocDesiredStatusStop
	free := mock.Alloc()
	free.Namespace = nsFree.Name
	allocs := []*structs.Allocation{running, other, stopped, free}
	must.NoError(t, s.UpsertAllocs(structs.MsgTypeTestSetup, 12, allocs))

	quota, err := s.QuotaStateOfNamespace(nil, nsB.Name)
	must.NoError(t, err)
	must.Eq(t, "apps", quota.Spec.Name)
	must.SliceLen(t, 2, quota.Namespaces)
	must.MapLen(t, 2, quota.Allocs)
	must.MapContainsKeys(t, quota.Allocs, []string{running.ID, other.ID})
	must.Eq(t, int64(1000), quota.Used.CPU)
	must.Eq(t, int64(512), quota.Used.MemoryMB)

	byName, err := s.QuotaStateByName(nil, "apps")
	must.NoError(t, err)
	must.Eq(t, quota.Used, byName.Used)

	none, err := s.QuotaStateOfNamespace(nil, nsFree.Name)
	must.NoError(t, err)
	must.Nil(t, none)
	missing, err := s.QuotaStateByName(nil, "missing")
	must.NoError(t, err)
	must.Nil(t, missing)
}

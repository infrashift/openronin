// SPDX-License-Identifier: MPL-2.0

package api

import (
	"net/url"
)

// Quotas is the client of the quota endpoints (ADR-0043 of OpenRonin).
type Quotas struct {
	client *Client
}

// Quotas returns a client of the quota endpoints.
func (c *Client) Quotas() *Quotas {
	return &Quotas{client: c}
}

// QuotaSpec is a resource quota. A namespace names it in its Quota field.
type QuotaSpec struct {
	Name        string
	Description string
	Limit       *QuotaLimit
	Hash        []byte `json:",omitempty"`
	CreateIndex uint64
	ModifyIndex uint64
}

// QuotaLimit holds a value for each dimension of a quota. In a limit, 0
// gives no limit and -1 permits no use.
type QuotaLimit struct {
	// CPU is the CPU in MHz of the tasks that do not reserve cores.
	CPU int64

	// Cores is the number of reserved cores.
	Cores int64

	// MemoryMB is the memory of the tasks in MB.
	MemoryMB int64

	// MemoryMaxMB is the maximum memory of the tasks in MB.
	MemoryMaxMB int64
}

// QuotaUsage is the usage of a quota in one region.
type QuotaUsage struct {
	Name       string
	Namespaces []string
	Used       QuotaLimit
	Limit      QuotaLimit
}

// List returns the quota specs.
func (q *Quotas) List(qo *QueryOptions) ([]*QuotaSpec, *QueryMeta, error) {
	var resp []*QuotaSpec
	qm, err := q.client.query("/v1/quotas", &resp, qo)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// Info returns one quota spec.
func (q *Quotas) Info(name string, qo *QueryOptions) (*QuotaSpec, *QueryMeta, error) {
	var resp QuotaSpec
	qm, err := q.client.query("/v1/quota/"+url.PathEscape(name), &resp, qo)
	if err != nil {
		return nil, nil, err
	}
	return &resp, qm, nil
}

// Register writes a quota spec.
func (q *Quotas) Register(spec *QuotaSpec, wo *WriteOptions) (*WriteMeta, error) {
	return q.client.put("/v1/quota", spec, nil, wo)
}

// Delete deletes a quota spec.
func (q *Quotas) Delete(name string, wo *WriteOptions) (*WriteMeta, error) {
	return q.client.delete("/v1/quota/"+url.PathEscape(name), nil, nil, wo)
}

// ListUsage returns the usage of each quota.
func (q *Quotas) ListUsage(qo *QueryOptions) ([]*QuotaUsage, *QueryMeta, error) {
	var resp []*QuotaUsage
	qm, err := q.client.query("/v1/quota-usages", &resp, qo)
	if err != nil {
		return nil, nil, err
	}
	return resp, qm, nil
}

// Usage returns the usage of one quota.
func (q *Quotas) Usage(name string, qo *QueryOptions) (*QuotaUsage, *QueryMeta, error) {
	var resp QuotaUsage
	qm, err := q.client.query("/v1/quota/usage/"+url.PathEscape(name), &resp, qo)
	if err != nil {
		return nil, nil, err
	}
	return &resp, qm, nil
}

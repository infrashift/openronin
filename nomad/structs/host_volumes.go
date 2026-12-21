// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The backends of a dynamic host volume (ADR-0049). A request names one of
// these values. The client never makes a path or a command from the value.
const (
	// HostVolumeBackendDirectory is a directory that the client makes.
	HostVolumeBackendDirectory = "directory"

	// HostVolumeBackendImage is a file system of a fixed size in a file.
	HostVolumeBackendImage = "image"

	// HostVolumeBackendPath is a path that exists on the node. Only a
	// register request makes such a volume.
	HostVolumeBackendPath = "path"
)

// The access modes of a dynamic host volume.
const (
	HostVolumeSingleWriter = "single-writer"
	HostVolumeMultiWriter  = "multi-writer"
	HostVolumeReaderOnly   = "reader-only"
)

// The states of a dynamic host volume. The server finds the state when it
// reads the volume, and does not store it.
const (
	HostVolumeStateReady       = "ready"
	HostVolumeStatePending     = "pending"
	HostVolumeStateUnavailable = "unavailable"
	HostVolumeStateDeleting    = "deleting"
)

const (
	// hostVolumeNameMaxLen is the maximum length of a volume name. The name
	// rules of the ACL policies have the same limit.
	hostVolumeNameMaxLen = 128

	// hostVolumeDefaultMode is the mode of a new volume directory.
	hostVolumeDefaultMode = "0700"

	// hostVolumeModeMax is the highest permitted mode of a directory. It has
	// no setuid bit. The setgid bit and the sticky bit are correct on a
	// directory.
	hostVolumeModeMax = 0o3777

	// hostVolumeMaxID is the highest user ID and group ID. The next value
	// has a special function in the kernel.
	hostVolumeMaxID = 1<<32 - 2

	// The minimum size of an image, for each file system type.
	hostVolumeMinSizeExt4MB = 16
	hostVolumeMinSizeXFSMB  = 300

	// hostVolumeMaxSizeMB is the maximum size of an image: 64 TiB.
	hostVolumeMaxSizeMB = 64 << 20

	// MaxHostVolumeConstraints is the maximum number of constraints in one
	// volume request.
	MaxHostVolumeConstraints = 32
)

// The node attributes that tell which backends the client can use.
const (
	HostVolumeAttrDirectory = "volume.host.directory"
	HostVolumeAttrImage     = "volume.host.image."
)

// HostVolume is a dynamic host volume: a volume that a user makes with the
// API on one node (ADR-0049).
type HostVolume struct {
	ID        string
	Name      string
	Namespace string

	// NodeID is the node that holds the volume. In a create request, it can
	// be empty. Then the server selects a node in NodePool that agrees with
	// Constraints.
	NodeID      string
	NodePool    string
	Constraints []*Constraint

	Backend    string
	AccessMode string

	// Path is the path of a registered volume on the node.
	Path string

	// SizeMB and FSType are for the image backend.
	SizeMB int64
	FSType string

	// Mode, UID and GID are the permissions of a new volume directory.
	Mode string
	UID  int64
	GID  int64

	// This is true from the start of a delete. No new allocation can use
	// such a volume.
	Deleting bool

	CreateTime  int64
	CreateIndex uint64
	ModifyIndex uint64
}

// Copy returns a copy of the volume.
func (v *HostVolume) Copy() *HostVolume {
	if v == nil {
		return nil
	}
	nv := *v
	nv.Constraints = CopySliceConstraints(v.Constraints)
	return &nv
}

// GetNamespace returns the namespace of the volume.
func (v *HostVolume) GetNamespace() string {
	if v == nil {
		return ""
	}
	return v.Namespace
}

// Canonicalize sets the defaults of a create or register request.
func (v *HostVolume) Canonicalize() {
	if v.Namespace == "" {
		v.Namespace = DefaultNamespace
	}
	if v.AccessMode == "" {
		v.AccessMode = HostVolumeSingleWriter
	}
	if v.Backend == HostVolumeBackendPath {
		return
	}
	if v.Backend == "" {
		v.Backend = HostVolumeBackendDirectory
	}
	if v.NodeID == "" && v.NodePool == "" {
		v.NodePool = NodePoolDefault
	}
	if v.Mode == "" {
		v.Mode = hostVolumeDefaultMode
	}
	if v.Backend == HostVolumeBackendImage && v.FSType == "" {
		v.FSType = RBDFSTypeExt4
	}
}

// Check returns an error for each field of a create or register request that
// is not correct.
func (v *HostVolume) Check() error {
	var errs []error
	if !ValidHostVolumeName(v.Name) {
		errs = append(errs, fmt.Errorf(
			"invalid volume name %q: use 1 to %d letters, digits and '-', with an optional index such as [0]",
			v.Name, hostVolumeNameMaxLen))
	}
	switch v.AccessMode {
	case HostVolumeSingleWriter, HostVolumeMultiWriter, HostVolumeReaderOnly:
	default:
		errs = append(errs, fmt.Errorf("invalid access mode %q: use %q, %q or %q",
			v.AccessMode, HostVolumeSingleWriter, HostVolumeMultiWriter, HostVolumeReaderOnly))
	}
	switch v.Backend {
	case HostVolumeBackendPath:
		errs = append(errs, v.checkPath()...)
	case HostVolumeBackendDirectory, HostVolumeBackendImage:
		errs = append(errs, v.checkCreate()...)
	default:
		errs = append(errs, fmt.Errorf("invalid backend %q: use %q or %q",
			v.Backend, HostVolumeBackendDirectory, HostVolumeBackendImage))
	}
	return errors.Join(errs...)
}

// checkPath returns the errors of a register request.
func (v *HostVolume) checkPath() []error {
	var errs []error
	if !filepath.IsAbs(v.Path) || filepath.Clean(v.Path) != v.Path || v.Path == "/" {
		errs = append(errs, fmt.Errorf("invalid path %q: use a clean absolute path below /", v.Path))
	}
	if v.NodeID == "" {
		errs = append(errs, errors.New("a registered volume must have a NodeID"))
	}
	if v.SizeMB != 0 || v.FSType != "" || v.Mode != "" || v.UID != 0 || v.GID != 0 {
		errs = append(errs, errors.New("a registered volume cannot have SizeMB, FSType, Mode, UID or GID"))
	}
	if v.NodePool != "" || len(v.Constraints) > 0 {
		errs = append(errs, errors.New("a registered volume cannot have NodePool or Constraints"))
	}
	return errs
}

// checkCreate returns the errors of a create request.
func (v *HostVolume) checkCreate() []error {
	var errs []error
	if v.Path != "" {
		errs = append(errs, errors.New("a new volume cannot have a Path: use register for a path that exists"))
	}
	if _, err := v.FileMode(); err != nil {
		errs = append(errs, err)
	}
	if v.UID < 0 || v.UID > hostVolumeMaxID || v.GID < 0 || v.GID > hostVolumeMaxID {
		errs = append(errs, fmt.Errorf("UID and GID must be between 0 and %d", int64(hostVolumeMaxID)))
	}
	if len(v.Constraints) > MaxHostVolumeConstraints {
		errs = append(errs, fmt.Errorf("a volume can have at most %d constraints", MaxHostVolumeConstraints))
	}
	for i, c := range v.Constraints {
		if c == nil {
			errs = append(errs, fmt.Errorf("constraint %d is empty", i+1))
		} else if err := c.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("constraint %d: %w", i+1, err))
		} else if c.Operand == ConstraintDistinctHosts || c.Operand == ConstraintDistinctProperty {
			errs = append(errs, fmt.Errorf("constraint %d: a volume cannot use %s", i+1, c.Operand))
		}
	}
	return append(errs, v.checkSize()...)
}

// checkSize returns the errors of the size and the file system type.
func (v *HostVolume) checkSize() []error {
	if v.Backend != HostVolumeBackendImage {
		if v.SizeMB != 0 || v.FSType != "" {
			return []error{fmt.Errorf("SizeMB and FSType need the backend %q", HostVolumeBackendImage)}
		}
		return nil
	}
	minimum := int64(hostVolumeMinSizeExt4MB)
	switch v.FSType {
	case RBDFSTypeExt4:
	case RBDFSTypeXFS:
		minimum = hostVolumeMinSizeXFSMB
	default:
		return []error{fmt.Errorf("invalid FSType %q: use %q or %q", v.FSType, RBDFSTypeExt4, RBDFSTypeXFS)}
	}
	if v.SizeMB < minimum || v.SizeMB > hostVolumeMaxSizeMB {
		return []error{fmt.Errorf("SizeMB must be between %d and %d for %s", minimum, hostVolumeMaxSizeMB, v.FSType)}
	}
	return nil
}

// FileMode returns the permission bits of the volume directory.
func (v *HostVolume) FileMode() (uint32, error) {
	mode, err := strconv.ParseUint(v.Mode, 8, 32)
	if err != nil || mode > hostVolumeModeMax {
		return 0, fmt.Errorf("invalid mode %q: use an octal number of at most %#o", v.Mode, hostVolumeModeMax)
	}
	return uint32(mode), nil
}

// BackendAttr returns the node attribute that the backend of the volume
// needs.
func (v *HostVolume) BackendAttr() string {
	if v.Backend == HostVolumeBackendImage {
		return HostVolumeAttrImage + v.FSType
	}
	return HostVolumeAttrDirectory
}

// ValidHostVolumeName tells if name can be the name of a dynamic host
// volume: letters, digits and '-', with an optional index such as [0]. A
// PerAlloc request adds the index. A host_volume rule of an ACL policy can
// name each such volume without its index.
func ValidHostVolumeName(name string) bool {
	base := name
	if open := strings.IndexByte(name, '['); open >= 0 {
		index, ok := strings.CutSuffix(name[open+1:], "]")
		n, err := strconv.ParseUint(index, 10, 31)
		if !ok || err != nil || strconv.FormatUint(n, 10) != index {
			return false
		}
		base = name[:open]
	}
	if base == "" || len(base) > hostVolumeNameMaxLen {
		return false
	}
	for i := 0; i < len(base); i++ {
		c := base[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && c != '-' {
			return false
		}
	}
	return true
}

// State returns the state of the volume. node is nil when the node does not
// exist.
func (v *HostVolume) State(node *Node) string {
	switch {
	case v.Deleting:
		return HostVolumeStateDeleting
	case node == nil || node.Status == NodeStatusDown || node.Status == NodeStatusDisconnected:
		return HostVolumeStateUnavailable
	case node.HasHostVolume(v.Name, v.ID):
		return HostVolumeStateReady
	}
	return HostVolumeStatePending
}

// HasHostVolume tells if the client of the node reported the dynamic volume.
func (n *Node) HasHostVolume(name, id string) bool {
	nv, ok := n.HostVolumes[name]
	return ok && nv != nil && nv.ID == id && id != ""
}

// HostVolumeStub is a volume with its state and the allocations that use it.
type HostVolumeStub struct {
	*HostVolume
	State    string
	AllocIDs []string
}

// HostVolumeClaim binds one volume request of one allocation name to one
// volume (ADR-0049). A request with Sticky makes the claim. The claim stays
// when the allocation stops, so the next allocation with the name gets the
// same data.
type HostVolumeClaim struct {
	// ID is a function of the job, the allocation name and the request. So
	// each server calculates the same value.
	ID string

	Namespace  string
	JobID      string
	TaskGroup  string
	AllocName  string
	Request    string
	VolumeID   string
	VolumeName string
	ReadOnly   bool

	// AllocID is the last allocation that used the claim.
	AllocID string

	CreateIndex uint64
	ModifyIndex uint64
}

// Copy returns a copy of the claim.
func (c *HostVolumeClaim) Copy() *HostVolumeClaim {
	if c == nil {
		return nil
	}
	nc := *c
	return &nc
}

// GetNamespace returns the namespace of the claim.
func (c *HostVolumeClaim) GetNamespace() string {
	if c == nil {
		return ""
	}
	return c.Namespace
}

// HostVolumeClaimID returns the ID of a claim, in the form of a UUID.
func HostVolumeClaimID(namespace, jobID, allocName, request string) string {
	key := ""
	for _, part := range [...]string{namespace, jobID, allocName, request} {
		// The length keeps two different lists of parts different.
		key += strconv.Itoa(len(part)) + ":" + part
	}
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

// HostVolumeUpsertRequest is the Raft request that writes one volume.
type HostVolumeUpsertRequest struct {
	Volume *HostVolume
	WriteRequest
}

// HostVolumeMarkRequest is the Raft request that starts the delete of a
// volume. The state store refuses it while an allocation uses the volume.
type HostVolumeMarkRequest struct {
	VolumeID string
	WriteRequest
}

// HostVolumeRemoveRequest is the Raft request that deletes the record of a
// volume and its claims.
type HostVolumeRemoveRequest struct {
	VolumeID string
	WriteRequest
}

// HostVolumeClaimRemoveRequest is the Raft request that deletes one claim.
// The evaluation lets the scheduler place the job again.
type HostVolumeClaimRemoveRequest struct {
	ClaimID string
	Evals   []*Evaluation
	WriteRequest
}

// HostVolumeCreateRequest is the RPC request that makes or registers one
// volume.
type HostVolumeCreateRequest struct {
	Volume *HostVolume
	WriteRequest
}

// HostVolumeCreateResponse holds the volume with its ID and its node.
type HostVolumeCreateResponse struct {
	Volume *HostVolumeStub
	WriteMeta
}

// HostVolumeDeleteRequest is the RPC request that deletes one volume. With
// Force, the server does not call the client. The data stays on the node.
type HostVolumeDeleteRequest struct {
	VolumeID string
	Force    bool
	WriteRequest
}

// HostVolumeDeleteResponse is the answer to a delete.
type HostVolumeDeleteResponse struct {
	WriteMeta
}

// HostVolumeGetRequest asks for one volume.
type HostVolumeGetRequest struct {
	VolumeID string
	QueryOptions
}

// HostVolumeGetResponse holds one volume, or nil if it does not exist.
type HostVolumeGetResponse struct {
	Volume *HostVolumeStub
	QueryMeta
}

// HostVolumeListRequest asks for the volumes of a namespace.
// QueryOptions.Prefix is a prefix of the ID.
type HostVolumeListRequest struct {
	NodeID string
	Name   string
	QueryOptions
}

// HostVolumeListResponse holds the volumes.
type HostVolumeListResponse struct {
	Volumes []*HostVolumeStub
	QueryMeta
}

// HostVolumeClaimListRequest asks for the claims of a namespace.
// QueryOptions.Prefix is a prefix of the ID.
type HostVolumeClaimListRequest struct {
	JobID    string
	VolumeID string
	QueryOptions
}

// HostVolumeClaimListResponse holds the claims.
type HostVolumeClaimListResponse struct {
	Claims []*HostVolumeClaim
	QueryMeta
}

// HostVolumeClaimDeleteRequest is the RPC request that deletes one claim.
type HostVolumeClaimDeleteRequest struct {
	ClaimID string
	WriteRequest
}

// ClientHostVolumeRequest asks the client of a node to make or to delete a
// volume. The caller gives only the ID. Each server that handles the request
// sets Volume from its own state, so a user cannot send a false record.
type ClientHostVolumeRequest struct {
	VolumeID string

	// Index is the Raft index of the last change of the record. A server
	// waits until its state has this index.
	Index uint64

	Volume *HostVolume

	// AllowStale stops an endless forward between the leader and the server
	// that has the connection of the node.
	QueryOptions
}

// ClientHostVolumeResponse is the answer of the client. Error is the reason
// why the client refused the request. The client then changed nothing. An
// error of the RPC itself does not tell what the client did.
type ClientHostVolumeResponse struct {
	Error string
}

// checkSticky returns the errors of a request with Sticky.
func (v *VolumeRequest) checkSticky(jobType string, canaries int) []error {
	if !v.Sticky {
		return nil
	}
	var errs []error
	if v.Type != VolumeTypeHost {
		errs = append(errs, fmt.Errorf("only a volume of type %q can be sticky", VolumeTypeHost))
	}
	if jobType != JobTypeService {
		errs = append(errs, fmt.Errorf("a sticky volume needs a job of type %q", JobTypeService))
	}
	if canaries > 0 {
		errs = append(errs, errors.New("a sticky volume cannot be used with canaries"))
	}
	return errs
}

// usesHostVolume tells how alloc uses the volume. job is the job of the
// allocation when the allocation has none: a plan has the job one time.
func (a *Allocation) usesHostVolume(volumeID string, job *Job) (uses, writes bool) {
	if a.Job != nil {
		job = a.Job
	}
	for name, id := range a.HostVolumeIDs {
		if id != volumeID {
			continue
		}
		uses = true
		var req *VolumeRequest
		if job != nil {
			if tg := job.LookupTaskGroup(a.TaskGroup); tg != nil {
				req = tg.Volumes[name]
			}
		}
		// Without the request, the safe answer is a writer.
		writes = writes || req == nil || !req.ReadOnly
	}
	return uses, writes
}

// UsesHostVolume tells if the allocation uses the dynamic host volume.
func (a *Allocation) UsesHostVolume(volumeID string) bool {
	for _, id := range a.HostVolumeIDs {
		if id == volumeID {
			return true
		}
	}
	return false
}

// NewHostVolumeClaims returns the claims of the sticky requests of alloc.
func NewHostVolumeClaims(alloc *Allocation) []*HostVolumeClaim {
	if alloc == nil || alloc.Job == nil || len(alloc.HostVolumeIDs) == 0 {
		return nil
	}
	tg := alloc.Job.LookupTaskGroup(alloc.TaskGroup)
	if tg == nil {
		return nil
	}
	var claims []*HostVolumeClaim
	for name, req := range tg.Volumes {
		id := alloc.HostVolumeIDs[name]
		if id == "" || req.Type != VolumeTypeHost || !req.Sticky {
			continue
		}
		claims = append(claims, &HostVolumeClaim{
			ID:         HostVolumeClaimID(alloc.Namespace, alloc.JobID, alloc.Name, name),
			Namespace:  alloc.Namespace,
			JobID:      alloc.JobID,
			TaskGroup:  alloc.TaskGroup,
			AllocName:  alloc.Name,
			Request:    name,
			VolumeID:   id,
			VolumeName: req.VolumeID(alloc.Name),
			ReadOnly:   req.ReadOnly,
			AllocID:    alloc.ID,
		})
	}
	// The map has no order, and each server must do the same writes.
	slices.SortFunc(claims, func(a, b *HostVolumeClaim) int { return strings.Compare(a.ID, b.ID) })
	return claims
}

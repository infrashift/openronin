// SPDX-License-Identifier: MPL-2.0

package acl

import (
	"fmt"
	"strings"

	iradix "github.com/hashicorp/go-immutable-radix/v2"
)

// rbdVolumeNameMaxLen is the maximum length of the name of an RBD volume
// rule: a pool name and an image name of 128 characters, and the "/".
const rbdVolumeNameMaxLen = 257

// validRBDVolume tells if name can be the name of an RBD volume rule: letters,
// digits, '.', '_', '-', '/' and the wildcard '*'.
func validRBDVolume(name string) bool {
	if name == "" || len(name) > rbdVolumeNameMaxLen {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && !strings.ContainsRune("._-/*", rune(c)) {
			return false
		}
	}
	return true
}

// RBDVolumePolicy is the policy of the Ceph RBD images that match a name
// (ADR-0048). The name is "pool/image" and can have wildcards. An image name
// is global, so the rule does not depend on a namespace. The capabilities are
// the capabilities of a host volume.
type RBDVolumePolicy struct {
	Name         string
	Policy       string
	Capabilities []string
}

// check returns an error if the rule is not correct. If it is correct, check
// adds the capabilities of the policy level to the rule.
func (r *RBDVolumePolicy) check() error {
	if !validRBDVolume(r.Name) {
		return fmt.Errorf("invalid rbd volume name '%s'", r.Name)
	}
	for _, c := range r.Capabilities {
		if !isHostVolumeCapabilityValid(c) {
			return fmt.Errorf("invalid rbd volume capability '%s' for '%s'", c, r.Name)
		}
	}
	if r.Policy == "" {
		return nil
	}
	// The levels "list" and "scale" give no capability, so a rule with one of
	// them has no effect. An error is better than a rule with no effect.
	expanded := expandHostVolumePolicy(r.Policy)
	if len(expanded) == 0 {
		return fmt.Errorf("invalid rbd volume policy '%s' for '%s'", r.Policy, r.Name)
	}
	r.Capabilities = append(r.Capabilities, expanded...)
	return nil
}

// volumeRules collects the capabilities of the volume rules of one type. The
// rules with a wildcard are in their own tree.
type volumeRules struct {
	exact    *iradix.Txn[capabilitySet]
	wildcard *iradix.Txn[capabilitySet]
}

// newVolumeRules returns an empty set of volume rules.
func newVolumeRules() volumeRules {
	return volumeRules{
		exact:    iradix.New[capabilitySet]().Txn(),
		wildcard: iradix.New[capabilitySet]().Txn(),
	}
}

// add adds the capabilities to the rule name. The capability "deny" removes
// all other capabilities of the name.
func (v volumeRules) add(name string, granted []string) {
	txn := v.exact
	if strings.Contains(name, "*") {
		txn = v.wildcard
	}
	set, ok := txn.Get([]byte(name))
	if !ok {
		set = make(capabilitySet)
		txn.Insert([]byte(name), set)
	}
	if set.Check(HostVolumeCapabilityDeny) {
		return
	}
	for _, c := range granted {
		if c == HostVolumeCapabilityDeny {
			set.Clear()
			set.Set(HostVolumeCapabilityDeny)
			return
		}
		set.Set(c)
	}
}

// AllowRBDVolumeOperation tells if the token can do the operation op on the
// RBD image with the ID "pool/image". Without a rule that matches, only a
// management token can use an image.
func (a *ACL) AllowRBDVolumeOperation(id, op string) bool {
	if a.management {
		return true
	}
	set, ok := a.rbdVolumes.Get([]byte(id))
	if !ok {
		set, ok = a.findClosestMatchingGlob(a.wildcardRBDVolumes, id)
	}
	return ok && set.Check(op)
}

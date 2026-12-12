// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"reflect"
	"testing"
	"time"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// setNonZero sets the field v to a value that is not its zero value. It
// supports the kinds of the fields of ACLAuthMethodConfig.
func setNonZero(t *testing.T, name string, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.String:
		v.SetString("changed-" + name)
	case reflect.Slice:
		v.Set(reflect.ValueOf([]string{"changed-" + name}))
	case reflect.Map:
		v.Set(reflect.ValueOf(map[string]string{"changed": name}))
	case reflect.Int64:
		v.SetInt(int64(17 * time.Second))
	default:
		t.Fatalf("field %s has the kind %s: add it to setNonZero", name, v.Kind())
	}
}

// TestACLAuthMethod_SetHash_AllConfigFields makes sure that each field of the
// auth method configuration changes the hash. The state store does not
// write an update with the same hash. An old bug left eight fields out of
// the hash, so the server dropped changes to them.
func TestACLAuthMethod_SetHash_AllConfigFields(t *testing.T) {
	ci.Parallel(t)

	typ := reflect.TypeOf(ACLAuthMethodConfig{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		t.Run(field.Name, func(t *testing.T) {
			base := &ACLAuthMethod{Name: "m", Type: ACLAuthMethodTypeOIDC, Config: &ACLAuthMethodConfig{}}
			changed := &ACLAuthMethod{Name: "m", Type: ACLAuthMethodTypeOIDC, Config: &ACLAuthMethodConfig{}}
			setNonZero(t, field.Name, reflect.ValueOf(changed.Config).Elem().Field(i))
			must.NotEq(t, base.SetHash(), changed.SetHash())
		})
	}
}

// TestACLAuthMethod_SetHash_MapOrder makes sure that the hash does not
// depend on the order of map keys.
func TestACLAuthMethod_SetHash_MapOrder(t *testing.T) {
	ci.Parallel(t)

	claims := map[string]string{}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		claims[k] = "value-" + k
	}
	method := &ACLAuthMethod{Name: "m", Config: &ACLAuthMethodConfig{ClaimMappings: claims}}
	first := method.SetHash()
	for i := 0; i < 20; i++ {
		must.Eq(t, first, method.SetHash())
	}
}

// TestACLAuthMethod_SetHash_FieldBoundaries makes sure that two lists with
// the same characters in different items give different hashes.
func TestACLAuthMethod_SetHash_FieldBoundaries(t *testing.T) {
	ci.Parallel(t)

	a := &ACLAuthMethod{Name: "m", Config: &ACLAuthMethodConfig{BoundAudiences: []string{"ab", "c"}}}
	b := &ACLAuthMethod{Name: "m", Config: &ACLAuthMethodConfig{BoundAudiences: []string{"a", "bc"}}}
	must.NotEq(t, a.SetHash(), b.SetHash())
}

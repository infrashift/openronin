// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
	"encoding/json"
	"reflect"
	"time"

	"cuelang.org/go/cue"
)

// checkKind adds a problem when encoding/json cannot decode the value v into
// the Go type t. It does not look into a struct, a map or a list. A null
// value and a value that has another problem are correct here.
func checkKind(v cue.Value, t reflect.Type, p *problems) {
	d := v
	if def, ok := v.Default(); ok {
		d = def
	}
	kind := d.Kind()
	if kind == cue.BottomKind || kind == cue.NullKind || t == reflect.TypeFor[json.Number]() {
		return
	}
	want, name := goKind(t)
	if want == cue.TopKind {
		return
	}
	if kind&want == 0 {
		p.add(v.Pos(), "%s must be %s, not %s", v.Path(), name, kind)
		return
	}
	if !fits(d, t) {
		p.add(v.Pos(), "%s is out of the range of %s", v.Path(), t.Kind())
	}
}

// goKind returns the CUE kinds that decode into the Go type t, and their name
// for an error. It returns cue.TopKind when each kind is possible.
func goKind(t reflect.Type) (want cue.Kind, name string) {
	if t == reflect.TypeFor[time.Duration]() {
		return cue.IntKind, `a duration, for example 30 * time.Second with import "time"`
	}
	switch {
	case t.Kind() == reflect.String:
		return cue.StringKind, "a string"
	case t.Kind() == reflect.Bool:
		return cue.BoolKind, "a bool"
	case isInt(t) || isUint(t):
		return cue.IntKind, "an integer"
	case t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64:
		return cue.NumberKind, "a number"
	case t.Kind() == reflect.Struct || t.Kind() == reflect.Map:
		return cue.StructKind, "a struct"
	case t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8:
		return cue.StringKind, "a base64 string"
	case t.Kind() == reflect.Slice || t.Kind() == reflect.Array:
		return cue.ListKind, "a list"
	default:
		return cue.TopKind, ""
	}
}

// isInt reports whether t is a signed integer type.
func isInt(t reflect.Type) bool {
	return t.Kind() >= reflect.Int && t.Kind() <= reflect.Int64
}

// isUint reports whether t is an unsigned integer type.
func isUint(t reflect.Type) bool {
	return t.Kind() >= reflect.Uint && t.Kind() <= reflect.Uint64
}

// fits reports whether the integer v is in the range of the type t. It is
// true for each type that is not an integer type.
func fits(v cue.Value, t reflect.Type) bool {
	switch {
	case isInt(t):
		i, err := v.Int64()
		return err == nil && !reflect.Zero(t).OverflowInt(i)
	case isUint(t):
		u, err := v.Uint64()
		return err == nil && !reflect.Zero(t).OverflowUint(u)
	default:
		return true
	}
}

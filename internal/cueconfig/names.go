// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"cuelang.org/go/cue"
)

// maxNodes is the maximum count of values that checkNames visits.
const maxNodes = 1 << 20

// node is a CUE value and the Go type that it decodes into.
type node struct {
	v cue.Value
	t reflect.Type
}

// checkNames compares each field name of v with the JSON names of the Go
// type of out. encoding/json ignores the case of names, so "id" fills the
// field "ID". checkNames refuses such a name, so each text
// uses the names of the API JSON. It uses a stack, not recursion.
func checkNames(v cue.Value, out any) error {
	stack := []node{{v: v, t: reflect.TypeOf(out)}}
	for n := 0; len(stack) > 0; n++ {
		if n >= maxNodes {
			return fmt.Errorf("the value has more than %d parts", maxNodes)
		}
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		next, err := children(top)
		if err != nil {
			return err
		}
		stack = append(stack, next...)
	}
	return nil
}

// children returns the parts of the value of nd that checkNames must also
// check.
func children(nd node) ([]node, error) {
	t := nd.t
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if decodesItself(t) {
		return nil, nil
	}
	switch t.Kind() {
	case reflect.Struct:
		return structChildren(nd.v, t)
	case reflect.Map:
		return elemChildren(nd.v, t.Elem(), cue.StructKind)
	case reflect.Slice, reflect.Array:
		return elemChildren(nd.v, t.Elem(), cue.ListKind)
	default:
		return nil, nil
	}
}

// decodesItself reports whether values of t decode with their own method.
func decodesItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
		p.Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

// structChildren checks the field names of v against the struct type t.
func structChildren(v cue.Value, t reflect.Type) ([]node, error) {
	if v.IncompleteKind() != cue.StructKind {
		return nil, nil
	}
	fields := jsonFields(t)
	it, err := v.Fields()
	if err != nil {
		return nil, err
	}
	var out []node
	for it.Next() {
		label := it.Selector().Unquoted()
		ft, ok := fields[label]
		if !ok {
			return nil, unknownField(it.Value(), label, fields)
		}
		out = append(out, node{v: it.Value(), t: ft})
	}
	return out, nil
}

// unknownField returns the error for the field label, which the struct does
// not have. When a name differs only in case, the error gives that name.
func unknownField(v cue.Value, label string, fields map[string]reflect.Type) error {
	for name := range fields {
		if strings.EqualFold(name, label) {
			return fmt.Errorf("%s: unknown field %q; use %q", v.Pos(), label, name)
		}
	}
	return fmt.Errorf("%s: unknown field %q", v.Pos(), label)
}

// elemChildren returns each element of v with the type elem. kind is the
// CUE kind that holds the elements.
func elemChildren(v cue.Value, elem reflect.Type, kind cue.Kind) ([]node, error) {
	if v.IncompleteKind() != kind {
		return nil, nil
	}
	var out []node
	if kind == cue.StructKind {
		it, err := v.Fields()
		if err != nil {
			return nil, err
		}
		for it.Next() {
			out = append(out, node{v: it.Value(), t: elem})
		}
		return out, nil
	}
	it, err := v.List()
	if err != nil {
		return nil, err
	}
	for it.Next() {
		out = append(out, node{v: it.Value(), t: elem})
	}
	return out, nil
}

// jsonFields returns the JSON name and the type of each field of the struct
// type t. It also adds the fields of each embedded struct with no JSON name.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	queue := []reflect.Type{t}
	for i := 0; i < len(queue) && i < maxNodes; i++ {
		st := queue[i]
		for j := range st.NumField() {
			sf := st.Field(j)
			addField(out, &queue, &sf)
		}
	}
	return out
}

// addField adds the JSON name of the struct field f to out. An embedded
// struct with no JSON name goes on the queue, so its fields come next.
func addField(out map[string]reflect.Type, queue *[]reflect.Type, f *reflect.StructField) {
	tag := f.Tag.Get("json")
	name := tag
	if i := strings.IndexByte(tag, ','); i >= 0 {
		name = tag[:i]
	}
	if name == "-" && !strings.HasPrefix(tag, "-,") {
		return
	}
	if f.Anonymous && name == "" {
		et := f.Type
		if et.Kind() == reflect.Pointer {
			et = et.Elem()
		}
		if et.Kind() == reflect.Struct {
			*queue = append(*queue, et)
			return
		}
	}
	if !f.IsExported() {
		return
	}
	if name == "" {
		name = f.Name
	}
	if _, dup := out[name]; !dup {
		out[name] = f.Type
	}
}

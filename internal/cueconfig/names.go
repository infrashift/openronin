// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
	"encoding"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"cuelang.org/go/cue"
)

// maxNodes is the maximum count of values that checkFields visits.
const maxNodes = 1 << 20

// node is a CUE value and the Go type that it decodes into.
type node struct {
	v cue.Value
	t reflect.Type
}

// checkFields compares v with the Go type of out. It adds a problem for each
// unknown field name and for each value of a wrong type. encoding/json ignores
// the case of names, so "id" fills the field "ID". checkFields refuses such a
// name, so each text uses the names of the API JSON. It uses a stack, not
// recursion.
func checkFields(v cue.Value, out any, p *problems) error {
	stack := []node{{v: v, t: reflect.TypeOf(out)}}
	for n := 0; len(stack) > 0; n++ {
		if n >= maxNodes {
			return fmt.Errorf("the value has more than %d parts", maxNodes)
		}
		top := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], children(top, p)...)
	}
	return nil
}

// children checks the value of nd, and returns its parts that checkFields
// must also check.
func children(nd node, p *problems) []node {
	t := nd.t
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if decodesItself(t) {
		return nil
	}
	checkKind(nd.v, t, p)
	switch t.Kind() {
	case reflect.Struct:
		return structChildren(nd.v, t, p)
	case reflect.Map:
		return mapChildren(nd.v, t.Elem())
	case reflect.Slice, reflect.Array:
		return listChildren(nd.v, t.Elem())
	default:
		return nil
	}
}

// decodesItself reports whether values of t decode with their own method.
func decodesItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
		p.Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

// structChildren checks the field names of v against the struct type t. A
// value that has no fields gives no parts.
func structChildren(v cue.Value, t reflect.Type, p *problems) []node {
	it, err := v.Fields()
	if err != nil {
		return nil
	}
	fields := jsonFields(t)
	var out []node
	for it.Next() {
		label := it.Selector().Unquoted()
		if ft, ok := fields[label]; ok {
			out = append(out, node{v: it.Value(), t: ft})
			continue
		}
		if name := similarField(label, fields); name != "" {
			p.add(it.Value().Pos(), "unknown field %q; use %q", label, name)
			continue
		}
		p.add(it.Value().Pos(), "unknown field %q", label)
	}
	return out
}

// similarField returns the name in fields that differs from label only in
// case or in underscores, for example DataDir for data_dir. It returns "" if
// there is none.
func similarField(label string, fields map[string]reflect.Type) string {
	plain := strings.ReplaceAll(label, "_", "")
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if strings.EqualFold(name, plain) {
			return name
		}
	}
	return ""
}

// mapChildren returns each field of v with the type elem.
func mapChildren(v cue.Value, elem reflect.Type) []node {
	it, err := v.Fields()
	if err != nil {
		return nil
	}
	var out []node
	for it.Next() {
		out = append(out, node{v: it.Value(), t: elem})
	}
	return out
}

// listChildren returns each item of the list v with the type elem.
func listChildren(v cue.Value, elem reflect.Type) []node {
	it, err := v.List()
	if err != nil {
		return nil
	}
	var out []node
	for it.Next() {
		out = append(out, node{v: it.Value(), t: elem})
	}
	return out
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

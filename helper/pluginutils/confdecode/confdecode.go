// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

// Package confdecode decodes the configuration of a plugin and the config of
// a task into the Go struct of a driver (ADR-0033). The struct is the schema:
// the "codec" tags give the names, and a field with the tag
// `ronin:"required"` must have a value. Decode refuses an unknown key.
package confdecode

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/infrashift/openronin/helper/assert"
)

// maxDepth is the maximum depth of nested values. A configuration is a small
// tree, so a deeper value is an error.
const maxDepth = 32

// maxNodes is the maximum count of values that Decode and Interpolate visit.
const maxNodes = 1 << 20

// maxFields is the maximum count of struct types that structFields visits
// through embedded structs.
const maxFields = 1 << 10

// field is one key of a struct: the name from the "codec" tag and the index
// path of the Go field, through embedded structs.
type field struct {
	name     string
	index    []int
	required bool
}

// item is one value that Decode must put into dst. When mapDst is valid, the
// item is not a value: it copies the decoded entries into mapDst. A child
// item of a map entry runs before it, because the stack is last in, first
// out.
type item struct {
	dst   reflect.Value
	v     any
	path  string
	depth int

	mapDst  reflect.Value
	entries []mapEntry
}

// mapEntry is one decoded entry of a map, which waits for the copy into the
// map.
type mapEntry struct {
	key  reflect.Value
	elem reflect.Value
}

// Decode decodes src into the struct that out points to. A key that is not in
// src, or that has a null value, keeps the value that out already has. So the
// caller sets the defaults in out before the call. Decode returns all the
// errors that it finds, each with the path of its key.
func Decode(src map[string]any, out any) error {
	rv := reflect.ValueOf(out)
	assert.That(rv.Kind() == reflect.Pointer && !rv.IsNil() && rv.Elem().Kind() == reflect.Struct,
		"confdecode: out must be a non-nil pointer to a struct")

	d := &decoder{}
	d.stack = append(d.stack, item{dst: rv.Elem(), v: src})
	for n := 0; len(d.stack) > 0; n++ {
		if n >= maxNodes {
			return fmt.Errorf("config: the value has more than %d parts", maxNodes)
		}
		top := d.stack[len(d.stack)-1]
		d.stack = d.stack[:len(d.stack)-1]
		d.step(&top)
	}
	return errors.Join(d.errs...)
}

// decoder holds the work stack and the errors of one Decode call.
type decoder struct {
	stack []item
	errs  []error
}

func (d *decoder) fail(path, format string, args ...any) {
	if path == "" {
		path = "config"
	}
	d.errs = append(d.errs, fmt.Errorf("%s: %s", path, fmt.Sprintf(format, args...)))
}

func (d *decoder) push(dst reflect.Value, v any, path string, depth int) {
	d.stack = append(d.stack, item{dst: dst, v: v, path: path, depth: depth})
}

// step decodes one item. A value with parts pushes one item for each part.
func (d *decoder) step(it *item) {
	if it.mapDst.IsValid() {
		for _, e := range it.entries {
			it.mapDst.SetMapIndex(e.key, e.elem)
		}
		return
	}
	if it.v == nil {
		return
	}
	if it.depth > maxDepth {
		d.fail(it.path, "the value has more than %d levels", maxDepth)
		return
	}

	dst := it.dst
	switch dst.Kind() {
	case reflect.Interface:
		rv := reflect.ValueOf(it.v)
		if !rv.Type().AssignableTo(dst.Type()) {
			d.fail(it.path, "cannot use %s", kindName(it.v))
			return
		}
		dst.Set(rv)
	case reflect.Pointer:
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}
		d.push(dst.Elem(), it.v, it.path, it.depth+1)
	case reflect.Slice:
		d.decodeSlice(it)
	case reflect.Map:
		d.decodeMap(it)
	case reflect.Struct:
		d.decodeBlock(it)
	default:
		if err := setScalar(dst, it.v); err != nil {
			d.fail(it.path, "%v", err)
		}
	}
}

// decodeStruct pushes one item for each key of the object src.
func (d *decoder) decodeStruct(dst reflect.Value, src map[string]any, path string, depth int) {
	fields := structFields(dst.Type())
	byName := make(map[string]field, len(fields))
	for _, f := range fields {
		byName[f.name] = f
	}

	for _, key := range sortedKeys(src) {
		f, ok := byName[key]
		if !ok {
			d.fail(join(path, key), "unknown key")
			continue
		}
		d.push(dst.FieldByIndex(f.index), src[key], join(path, key), depth+1)
	}

	for _, f := range fields {
		if f.required && src[f.name] == nil {
			d.fail(join(path, f.name), "a value is required")
		}
	}
}

// decodeSlice decodes a list into a new slice, so a list replaces a default
// list.
func (d *decoder) decodeSlice(it *item) {
	rv := reflect.ValueOf(it.v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		d.fail(it.path, "a list is required, not %s", kindName(it.v))
		return
	}
	out := reflect.MakeSlice(it.dst.Type(), rv.Len(), rv.Len())
	it.dst.Set(out)
	for i := 0; i < rv.Len(); i++ {
		d.push(out.Index(i), rv.Index(i).Interface(), fmt.Sprintf("%s[%d]", it.path, i), it.depth+1)
	}
}

// decodeMap decodes an object, or a list of objects, into a new map. The
// objects of a list merge: an HCL block that occurs again gives one more
// object. A map element is not addressable, so each element decodes into a
// new value, and a later item copies the values into the map.
func (d *decoder) decodeMap(it *item) {
	mt := it.dst.Type()
	if mt.Key().Kind() != reflect.String {
		d.fail(it.path, "the field type %s is not supported", mt)
		return
	}
	objs, ok := objectList(it.v)
	if !ok {
		d.fail(it.path, "an object is required, not %s", kindName(it.v))
		return
	}
	out := reflect.MakeMap(mt)
	it.dst.Set(out)

	commit := item{mapDst: out}
	var children []item
	for _, obj := range objs {
		for _, key := range sortedKeys(obj) {
			elem := reflect.New(mt.Elem()).Elem()
			commit.entries = append(commit.entries, mapEntry{key: reflect.ValueOf(key).Convert(mt.Key()), elem: elem})
			children = append(children, item{dst: elem, v: obj[key], path: join(it.path, key), depth: it.depth + 1})
		}
	}
	d.stack = append(d.stack, commit)
	d.stack = append(d.stack, children...)
}

// decodeBlock decodes an object into a struct. A list with one object is
// also an object, because an HCL block of the agent configuration gives such
// a list. An empty list keeps the defaults.
func (d *decoder) decodeBlock(it *item) {
	objs, ok := objectList(it.v)
	if !ok {
		d.fail(it.path, "an object is required, not %s", kindName(it.v))
		return
	}
	if len(objs) > 1 {
		d.fail(it.path, "only one object is allowed, not %d", len(objs))
		return
	}
	for _, obj := range objs {
		d.decodeStruct(it.dst, obj, it.path, it.depth)
	}
}

// setScalar puts the string, bool or number v into dst. It converts the
// values as HCL did.
func setScalar(dst reflect.Value, v any) error {
	switch dst.Kind() {
	case reflect.String:
		return setString(dst, v)
	case reflect.Bool:
		return setBool(dst, v)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return setInt(dst, v)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return setUint(dst, v)
	case reflect.Float32, reflect.Float64:
		return setFloat(dst, v)
	default:
		return fmt.Errorf("the field type %s is not supported", dst.Type())
	}
}

func setString(dst reflect.Value, v any) error {
	switch x := v.(type) {
	case string:
		dst.SetString(x)
	case bool:
		dst.SetString(strconv.FormatBool(x))
	default:
		n, ok := toNumber(v)
		if !ok {
			return fmt.Errorf("a string is required, not %s", kindName(v))
		}
		dst.SetString(n.String())
	}
	return nil
}

func setBool(dst reflect.Value, v any) error {
	switch x := v.(type) {
	case bool:
		dst.SetBool(x)
		return nil
	case string:
		// HCL converts only these two strings to a bool.
		if x != "true" && x != "false" {
			return fmt.Errorf("a bool is required, not the string %q", x)
		}
		dst.SetBool(x == "true")
		return nil
	default:
		return fmt.Errorf("a bool is required, not %s", kindName(v))
	}
}

func setInt(dst reflect.Value, v any) error {
	n, ok := toNumberOrString(v)
	if !ok {
		return fmt.Errorf("a number is required, not %s", kindName(v))
	}
	i, err := n.int64()
	if err != nil {
		return err
	}
	if dst.OverflowInt(i) {
		return fmt.Errorf("the number %d is out of range", i)
	}
	dst.SetInt(i)
	return nil
}

func setUint(dst reflect.Value, v any) error {
	n, ok := toNumberOrString(v)
	if !ok {
		return fmt.Errorf("a number is required, not %s", kindName(v))
	}
	u, err := n.uint64()
	if err != nil {
		return err
	}
	if dst.OverflowUint(u) {
		return fmt.Errorf("the number %d is out of range", u)
	}
	dst.SetUint(u)
	return nil
}

func setFloat(dst reflect.Value, v any) error {
	n, ok := toNumberOrString(v)
	if !ok {
		return fmt.Errorf("a number is required, not %s", kindName(v))
	}
	f := n.float64()
	if dst.OverflowFloat(f) {
		return fmt.Errorf("the number %v is out of range", f)
	}
	dst.SetFloat(f)
	return nil
}

// objectList returns v as a list of objects. v is an object or a list of
// objects. The second result is false for other values.
func objectList(v any) ([]map[string]any, bool) {
	if obj, ok := toObject(v); ok {
		return []map[string]any{obj}, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	objs := make([]map[string]any, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		obj, ok := toObject(rv.Index(i).Interface())
		if !ok {
			return nil, false
		}
		objs = append(objs, obj)
	}
	return objs, true
}

// toObject returns v as a map with string keys. msgpack and HCL give maps
// with different Go types, so the function reads any map with string keys.
func toObject(v any) (map[string]any, bool) {
	if obj, ok := v.(map[string]any); ok {
		return obj, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Map {
		return nil, false
	}
	obj := make(map[string]any, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		key, ok := iter.Key().Interface().(string)
		if !ok {
			return nil, false
		}
		obj[key] = iter.Value().Interface()
	}
	return obj, true
}

// embedded is a struct type that structFields must read, with the index path
// of the field that holds it.
type embedded struct {
	t     reflect.Type
	index []int
}

// structFields returns the keys of the struct type t. It follows the rules
// of the codec package. An embedded struct without a tag gives its own keys.
// A field without a tag uses its Go name. The tag "-" skips a field. It uses
// a queue, not recursion.
func structFields(t reflect.Type) []field {
	var fields []field
	queue := []embedded{{t: t}}
	for i := 0; i < len(queue) && i < maxFields; i++ {
		st := queue[i]
		for j := 0; j < st.t.NumField(); j++ {
			sf := st.t.Field(j)
			index := append(append([]int{}, st.index...), j)
			name := tagName(sf.Tag.Get("codec"))
			switch {
			case name == "-":
			case sf.Anonymous && name == "" && sf.Type.Kind() == reflect.Struct:
				queue = append(queue, embedded{t: sf.Type, index: index})
			case !sf.IsExported():
			default:
				if name == "" {
					name = sf.Name
				}
				fields = append(fields, field{
					name:     name,
					index:    index,
					required: sf.Tag.Get("ronin") == "required",
				})
			}
		}
	}
	return fields
}

// tagName returns the name part of a "codec" tag, before the first comma.
func tagName(tag string) string {
	if i := strings.IndexByte(tag, ','); i >= 0 {
		return tag[:i]
	}
	return tag
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// kindName names the kind of a value for an error message.
func kindName(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case bool:
		return "a bool"
	}
	if _, ok := toNumber(v); ok {
		return "a number"
	}
	if v == nil {
		return "null"
	}
	kind := reflect.ValueOf(v).Kind()
	if kind == reflect.Slice || kind == reflect.Array {
		return "a list"
	}
	if kind == reflect.Map {
		return "an object"
	}
	return fmt.Sprintf("a value of type %T", v)
}

// number is a numeric value from msgpack, JSON or HCL. The kind tells which
// value is valid: a signed integer, an unsigned integer or a float.
type number struct {
	kind byte // 'i', 'u' or 'f'
	i    int64
	u    uint64
	f    float64
}

func toNumber(v any) (number, bool) {
	switch x := v.(type) {
	case int:
		return number{kind: 'i', i: int64(x)}, true
	case int8:
		return number{kind: 'i', i: int64(x)}, true
	case int16:
		return number{kind: 'i', i: int64(x)}, true
	case int32:
		return number{kind: 'i', i: int64(x)}, true
	case int64:
		return number{kind: 'i', i: x}, true
	case uint:
		return number{kind: 'u', u: uint64(x)}, true
	case uint8:
		return number{kind: 'u', u: uint64(x)}, true
	case uint16:
		return number{kind: 'u', u: uint64(x)}, true
	case uint32:
		return number{kind: 'u', u: uint64(x)}, true
	case uint64:
		return number{kind: 'u', u: x}, true
	case float32:
		return number{kind: 'f', f: float64(x)}, true
	case float64:
		return number{kind: 'f', f: x}, true
	case nil:
		return number{}, false
	}
	return namedNumber(reflect.ValueOf(v))
}

// namedNumber reads a value of a named numeric type, for example a
// time.Duration in a config that Go code makes.
func namedNumber(rv reflect.Value) (number, bool) {
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return number{kind: 'i', i: rv.Int()}, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return number{kind: 'u', u: rv.Uint()}, true
	case reflect.Float32, reflect.Float64:
		return number{kind: 'f', f: rv.Float()}, true
	default:
		return number{}, false
	}
}

// toNumberOrString reads a number, or a string that holds a number. The
// client fills in a "${...}" value as a string. So a number field accepts
// the string form, as HCL did.
func toNumberOrString(v any) (number, bool) {
	s, ok := v.(string)
	if !ok {
		return toNumber(v)
	}
	s = strings.TrimSpace(s)
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return number{kind: 'i', i: i}, true
	}
	if u, err := strconv.ParseUint(s, 10, 64); err == nil {
		return number{kind: 'u', u: u}, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return number{kind: 'f', f: f}, true
	}
	return number{}, false
}

func (n number) String() string {
	switch n.kind {
	case 'i':
		return strconv.FormatInt(n.i, 10)
	case 'u':
		return strconv.FormatUint(n.u, 10)
	}
	return strconv.FormatFloat(n.f, 'f', -1, 64)
}

func (n number) int64() (int64, error) {
	switch n.kind {
	case 'i':
		return n.i, nil
	case 'u':
		if n.u > math.MaxInt64 {
			return 0, fmt.Errorf("the number %d is out of range", n.u)
		}
		return int64(n.u), nil
	}
	if n.f != math.Trunc(n.f) || n.f < math.MinInt64 || n.f >= math.MaxInt64 {
		return 0, fmt.Errorf("a whole number is required, not %v", n.f)
	}
	return int64(n.f), nil
}

func (n number) uint64() (uint64, error) {
	switch n.kind {
	case 'i':
		if n.i < 0 {
			return 0, fmt.Errorf("a number of 0 or more is required, not %d", n.i)
		}
		return uint64(n.i), nil
	case 'u':
		return n.u, nil
	}
	if n.f != math.Trunc(n.f) || n.f < 0 || n.f >= math.MaxUint64 {
		return 0, fmt.Errorf("a whole number of 0 or more is required, not %v", n.f)
	}
	return uint64(n.f), nil
}

func (n number) float64() float64 {
	switch n.kind {
	case 'i':
		return float64(n.i)
	case 'u':
		return float64(n.u)
	}
	return n.f
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package confdecode

import (
	"fmt"
	"reflect"
)

// Replacer changes a string value of a config. *taskenv.TaskEnv is a
// Replacer: it fills in each "${...}" from the task environment.
type Replacer interface {
	ReplaceEnv(string) string
}

// copyItem is one value that Interpolate must copy. The copy goes into the
// key of toMap, or into the index of toList.
type copyItem struct {
	v      any
	depth  int
	toMap  map[string]any
	key    string
	toList []any
	index  int
}

// Interpolate returns a copy of src in which r changed each string value.
// The client uses it to fill in each "${...}" of a task config (ADR-0033).
// Map keys do not change. src does not change, because it is part of the job
// of the allocation. Interpolate uses a stack, not recursion.
func Interpolate(src map[string]any, r Replacer) (map[string]any, error) {
	if src == nil {
		return nil, nil
	}
	out := make(map[string]any, len(src))
	var stack []copyItem
	for k, v := range src {
		stack = append(stack, copyItem{v: v, depth: 1, toMap: out, key: k})
	}

	for n := 0; len(stack) > 0; n++ {
		if n >= maxNodes {
			return nil, fmt.Errorf("config: the value has more than %d parts", maxNodes)
		}
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if it.depth > maxDepth {
			return nil, fmt.Errorf("config: the value has more than %d levels", maxDepth)
		}

		v, children, err := copyValue(&it, r)
		if err != nil {
			return nil, err
		}
		if it.toMap != nil {
			it.toMap[it.key] = v
		} else {
			it.toList[it.index] = v
		}
		stack = append(stack, children...)
	}
	return out, nil
}

// copyValue returns the copy of it.v. For an object or a list, the copy is a
// new, empty container, and the children fill it later.
func copyValue(it *copyItem, r Replacer) (any, []copyItem, error) {
	if s, ok := it.v.(string); ok {
		return r.ReplaceEnv(s), nil, nil
	}
	if it.v == nil {
		return nil, nil, nil
	}

	rv := reflect.ValueOf(it.v)
	kind := rv.Kind()
	if kind == reflect.Map {
		obj, ok := toObject(it.v)
		if !ok {
			return nil, nil, fmt.Errorf("config: an object key is not a string")
		}
		m := make(map[string]any, len(obj))
		children := make([]copyItem, 0, len(obj))
		for k, elem := range obj {
			children = append(children, copyItem{v: elem, depth: it.depth + 1, toMap: m, key: k})
		}
		return m, children, nil
	}
	if kind == reflect.Slice || kind == reflect.Array {
		l := make([]any, rv.Len())
		children := make([]copyItem, 0, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			children = append(children, copyItem{v: rv.Index(i).Interface(), depth: it.depth + 1, toList: l, index: i})
		}
		return l, children, nil
	}
	// A number or a bool does not change.
	return it.v, nil, nil
}

// SPDX-License-Identifier: MPL-2.0

// Package cueconfig reads CUE text into Go structs. CUE also reads JSON, so
// one reader accepts both. The field names of the text are the JSON names of
// the struct, with the same case. No layer changes the names.
package cueconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/parser"
)

// Text is a named CUE or JSON text.
type Text struct {
	Name string
	Data string
}

// maxTexts is the maximum count of texts that Unify unifies.
const maxTexts = 256

// MaxTextBytes is the maximum size of one text.
const MaxTextBytes = 4 << 20

// Unify compiles each text, sets the value of each field with a @tag
// attribute from tags, and unifies the values. A tag has the form key=value.
// Two texts that give different values to one field are a conflict, and the
// error gives the position in each text. No text overrides another. A tag
// that no text declares is an error. A text can import the CUE standard
// library, for example "time".
func Unify(name string, texts []Text, tags []string) (cue.Value, error) {
	if len(texts) == 0 || len(texts) > maxTexts {
		return cue.Value{}, fmt.Errorf("%s: %d texts; use 1 to %d", name, len(texts), maxTexts)
	}
	values, err := ParseTags(tags)
	if err != nil {
		return cue.Value{}, err
	}
	ctx := cuecontext.New()
	var v cue.Value
	used := map[string]bool{}
	for i, t := range texts {
		tv, err := build(ctx, t, values, used)
		if err != nil {
			return cue.Value{}, err
		}
		if i == 0 {
			v = tv
			continue
		}
		v = v.Unify(tv)
	}
	for k := range values {
		if !used[k] {
			return cue.Value{}, fmt.Errorf("the tag %q is not declared in the text", k)
		}
	}
	return v, nil
}

// build compiles the text t and applies the tags in values.
func build(ctx *cue.Context, t Text, values map[string]string, used map[string]bool) (cue.Value, error) {
	if len(t.Data) > MaxTextBytes {
		return cue.Value{}, fmt.Errorf("%s: %d bytes; the limit is %d", t.Name, len(t.Data), MaxTextBytes)
	}
	f, err := parser.ParseFile(t.Name, t.Data, parser.ParseComments)
	if err != nil {
		return cue.Value{}, fmt.Errorf("the text must be CUE or JSON: %s", details(err))
	}
	if err = applyTags(f, values, used); err != nil {
		return cue.Value{}, fmt.Errorf("%s: %w", t.Name, err)
	}
	v := ctx.BuildFile(f)
	if err = v.Err(); err != nil {
		return cue.Value{}, fmt.Errorf("the text must be CUE or JSON: %s", details(err))
	}
	return v, nil
}

// Decode unifies the texts with the tags, as Unify does, and decodes the
// result into out, which must be a pointer to a struct. Each value must be
// concrete. A field name must be the JSON name of a field of the struct, with
// the same case. A default (*x | y) applies when no text gives a value.
func Decode(name string, texts []Text, tags []string, out any) error {
	v, err := Unify(name, texts, tags)
	if err != nil {
		return err
	}
	return DecodeValue(name, v, out)
}

// DecodeValue decodes the CUE value v into out, as Decode does.
func DecodeValue(name string, v cue.Value, out any) error {
	if err := v.Validate(cue.Concrete(true)); err != nil {
		return errors.New(details(err))
	}
	if v.IncompleteKind() != cue.StructKind {
		return fmt.Errorf("%s: the top level must be a struct, not %s", name, v.IncompleteKind())
	}
	if err := checkNames(v, out); err != nil {
		return err
	}
	data, err := v.MarshalJSON()
	if err != nil {
		return fmt.Errorf("%s: %s", name, details(err))
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// JSON unifies the texts with the tags, as Unify does, and returns the JSON
// text of the result. Each value must be concrete, and the top level must be a
// struct. The receiver of the JSON checks the field names.
func JSON(name string, texts []Text, tags []string) ([]byte, error) {
	v, err := Unify(name, texts, tags)
	if err != nil {
		return nil, err
	}
	if err = v.Validate(cue.Concrete(true)); err != nil {
		return nil, errors.New(details(err))
	}
	if v.IncompleteKind() != cue.StructKind {
		return nil, fmt.Errorf("%s: the top level must be a struct, not %s", name, v.IncompleteKind())
	}
	data, err := v.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("%s: %s", name, details(err))
	}
	return data, nil
}

// Concrete returns an error if v has a conflict or a regular field without a
// concrete value. The error gives the position of each part.
func Concrete(v cue.Value) error {
	if err := v.Validate(cue.Concrete(true)); err != nil {
		return errors.New(details(err))
	}
	return nil
}

// details returns the text of a CUE error with the position of each part.
func details(err error) string {
	return strings.TrimSpace(cueerrors.Details(err, nil))
}

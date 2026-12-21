// SPDX-License-Identifier: MPL-2.0

package cueconfig

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/token"
)

// maxProblems is the maximum count of problems that one error shows.
const maxProblems = 50

// problem is one fault in the texts, with its position. The text also has
// the position.
type problem struct {
	pos  token.Pos
	text string
}

// problems collects the faults of the texts, so that one error shows all of
// them.
type problems struct {
	list []problem
}

// add adds the fault at pos.
func (p *problems) add(pos token.Pos, format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if pos.IsValid() {
		text = pos.String() + ": " + text
	}
	p.list = append(p.list, problem{pos: pos, text: text})
}

// addCUE adds each part of the CUE error err. A conflict has no position of
// its own, so it gets the first position of its values.
func (p *problems) addCUE(err error) {
	for _, e := range cueerrors.Errors(err) {
		one := problem{pos: e.Position(), text: details(e)}
		if all := cueerrors.Positions(e); !one.pos.IsValid() && len(all) > 0 {
			one.pos = all[0]
		}
		p.list = append(p.list, one)
	}
}

// err returns one error with the faults in the order of their positions, or
// nil when there is no fault.
func (p *problems) err() error {
	if len(p.list) == 0 {
		return nil
	}
	slices.SortStableFunc(p.list, func(a, b problem) int { return a.pos.Compare(b.pos) })
	texts := make([]string, 0, len(p.list))
	for _, one := range p.list {
		texts = append(texts, one.text)
	}
	texts = slices.Compact(texts)
	if len(texts) == 1 {
		return errors.New(texts[0])
	}
	head := fmt.Sprintf("%d problems:", len(texts))
	if more := len(texts) - maxProblems; more > 0 {
		texts = append(texts[:maxProblems], fmt.Sprintf("%d more problems", more))
	}
	return errors.New(head + "\n" + strings.Join(texts, "\n"))
}

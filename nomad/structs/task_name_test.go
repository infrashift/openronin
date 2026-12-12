// SPDX-License-Identifier: MPL-2.0

package structs

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestTask_Validate_ReservedNames checks that a task cannot have a name that
// is also a directory of the allocation (GH-27001, issue 26999). The client
// makes the directory of a task with filepath.Join(allocDir, name):
//
//   - "alloc" is the shared directory of the allocation, so each other task
//     could read and write the files of the task.
//   - "." is the allocation directory itself.
//   - ".." is the directory of all allocations on the node.
func TestTask_Validate_ReservedNames(t *testing.T) {
	ci.Parallel(t)
	tg := &TaskGroup{Name: "g"}

	for _, name := range []string{"alloc", ".", ".."} {
		task := &Task{Name: name, Driver: "raw_exec", Resources: DefaultResources(), LogConfig: DefaultLogConfig()}
		err := task.Validate(JobTypeService, tg)
		must.ErrorContains(t, err, "reserved", must.Sprintf("task name %q", name))
	}

	// Names that only look like these names stay valid.
	for _, name := range []string{"alloc2", "my-alloc", "...", ".hidden"} {
		task := &Task{Name: name, Driver: "raw_exec", Resources: DefaultResources(), LogConfig: DefaultLogConfig()}
		err := task.Validate(JobTypeService, tg)
		if err != nil {
			must.StrNotContains(t, err.Error(), "reserved", must.Sprintf("task name %q", name))
		}
	}
}

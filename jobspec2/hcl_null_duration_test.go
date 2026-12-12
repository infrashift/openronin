// SPDX-License-Identifier: MPL-2.0

package jobspec2

import (
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/shoenig/test/must"
)

// TestParse_NullDuration makes sure that a duration with a null value does
// not crash the parser. An old bug read the string of the null value and
// panicked. A null duration is the same as a duration that is not set.
func TestParse_NullDuration(t *testing.T) {
	ci.Parallel(t)

	hcl := `
variable "timeout" {
  type    = string
  default = null
}

job "example" {
  group "web" {
    task "app" {
      driver       = "raw_exec"
      kill_timeout = var.timeout
      config {
        command = "/bin/true"
      }
    }
  }
}
`
	job, err := ParseWithConfig(&ParseConfig{
		Path:    "input.hcl",
		Body:    []byte(hcl),
		AllowFS: false,
		Strict:  true,
	})
	must.NoError(t, err)
	must.Nil(t, job.TaskGroups[0].Tasks[0].KillTimeout)
}

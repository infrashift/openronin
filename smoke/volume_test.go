// SPDX-License-Identifier: MPL-2.0

package smoke

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// volumeJob writes a value in the volume one time. After that, each new
// allocation prints the value of the first allocation.
const volumeJob = `
Job: {
	ID: "db"
	TaskGroups: [{
		Name: "g"
		Volumes: data: {Type: "host", Source: "db", Sticky: true}
		Tasks: [{
			Name:   "write"
			Driver: "raw_exec"
			Env: RELEASE: string @tag(release)
			Config: {
				command: "/bin/sh"
				args: ["-c", "test -s '%[1]s' || echo first-$RELEASE > '%[1]s'; echo $RELEASE reads $(cat '%[1]s'); exec sleep 600"]
			}
		}]
	}]
}`

// TestSmoke_HostVolume makes a dynamic host volume with the CLI and runs a
// sticky job on it (ADR-0049). A new allocation of the job reads the data of
// the first allocation.
func TestSmoke_HostVolume(t *testing.T) {
	requireSmoke(t)
	a := startAgent(t)
	run := func(ok bool, args ...string) string {
		t.Helper()
		out, err := a.ronin(t, a.token, args...)
		must.Eq(t, ok, err == nil, must.Sprint(out))
		return out
	}

	spec := a.writeFile(t, "volume.cue", fmt.Sprintf(`Volume: {Name: "db", UID: %d, GID: %d}`, os.Getuid(), os.Getgid()))
	must.StrContains(t, run(true, "volume", "create", spec), "The volume is ready")
	vols, _, err := a.client.HostVolumes().List(api.HostVolumeListOptions{Name: "db"}, nil)
	must.NoError(t, err)
	must.Len(t, 1, vols)
	id := vols[0].ID
	node, _, err := a.client.Nodes().Info(vols[0].NodeID, nil)
	must.NoError(t, err)

	// The driver raw_exec does not mount volumes, so the job uses the path.
	job := a.writeFile(t, "db.cue", fmt.Sprintf(volumeJob, node.HostVolumes["db"].Path+"/value"))
	for _, release := range []string{"one", "two"} {
		run(true, "job", "run", "-detach", "-t", "release="+release, job)
		waitFor(t, "release "+release, func() error {
			allocs, _, err := a.client.Jobs().Allocations("db", false, nil)
			if err != nil {
				return err
			}
			for _, alloc := range allocs {
				if alloc.ClientStatus != "running" {
					continue
				}
				out, logErr := a.ronin(t, a.token, "alloc", "logs", alloc.ID, "write")
				if logErr == nil && strings.TrimSpace(out) == release+" reads first-one" {
					return nil
				}
			}
			return fmt.Errorf("no allocation of %d has the output", len(allocs))
		})
	}
	must.StrContains(t, run(true, "volume", "status", id), "db.g[0]")
	must.StrContains(t, run(false, "volume", "delete", id), "uses the host volume")

	run(true, "job", "stop", "-detach", "-purge", "db")
	must.StrContains(t, run(true, "volume", "claim", "list"), "No volume claims found")
	waitFor(t, "volume delete", func() error {
		out, err := a.ronin(t, a.token, "volume", "delete", id)
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	})
	must.DirNotExists(t, node.HostVolumes["db"].Path)
}

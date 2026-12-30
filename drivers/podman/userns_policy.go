// SPDX-License-Identifier: MPL-2.0

package podman

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/infrashift/openronin/drivers/podman/api"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/plugins/drivers"
	spec "github.com/opencontainers/runtime-spec/specs-go"
)

const (
	// defaultUserNS is the default value of the default_userns plugin
	// option. Rootful Podman then gives each container its own range of user
	// and group IDs (ADR-0024).
	defaultUserNS = "auto"

	// subIDUser is the user whose ranges in /etc/subuid and /etc/subgid
	// rootful Podman uses for "auto" user namespaces.
	subIDUser = "containers"

	// subUIDFile and subGIDFile are the files with the subordinate ID ranges.
	subUIDFile = "/etc/subuid"
	subGIDFile = "/etc/subgid"

	// maxSubIDBytes is the largest part of a subordinate ID file that the
	// driver reads.
	maxSubIDBytes = 1 << 20

	// maxSubIDLines is the largest number of lines that the driver reads in
	// a subordinate ID file.
	maxSubIDLines = 4096

	// pingSysctl is the last part of the name of the sysctl that
	// containers.conf sets by default in each container.
	pingSysctl = "ping_group_range"

	// idmapOption is the mount option of an ID-mapped mount.
	idmapOption = "idmap"

	// bindMount is the type of a bind mount.
	bindMount = "bind"

	// usernsKeepID and usernsNomap are the userns modes that work only with
	// rootless Podman.
	usernsKeepID = "keep-id"
	usernsNomap  = "nomap"
)

// usernsMode returns the mode part of a userns value. For "auto:size=65536"
// it returns "auto".
func usernsMode(userns string) string {
	if i := strings.IndexByte(userns, ':'); i >= 0 {
		return userns[:i]
	}
	return userns
}

// rootlessOnly returns true for a userns mode that works only with rootless
// Podman.
func rootlessOnly(mode string) bool {
	return mode == usernsKeepID || mode == usernsNomap
}

// validateDefaultUserNS checks the default_userns plugin option. The driver
// uses the option only with rootful Podman, so the rootless modes are not
// permitted.
func validateDefaultUserNS(value string) error {
	if _, _, err := parseUserNSConfig(value); err != nil {
		return fmt.Errorf("default_userns: %w", err)
	}
	if rootlessOnly(usernsMode(value)) {
		return fmt.Errorf("default_userns: %q works only with rootless Podman", usernsMode(value))
	}
	return nil
}

// resolveUserNS returns the userns value of a task (ADR-0024).
//
// With rootless Podman, it returns the task option. With rootful Podman, a
// task without a userns option gets the default_userns plugin option. In the
// host user namespace, root in the container is root on the host. The modes
// "ns" and "container" can join that namespace, and a mapping can select each
// ID of the host. So a task can use them only when the plugin allows
// privileged containers.
func resolveUserNS(cfg *PluginConfig, task *TaskConfig, rootless bool) (string, error) {
	assert.That(cfg != nil && task != nil, "the configurations must be set")
	if rootless {
		return task.UserNS, nil
	}
	if task.UserNS == "" {
		if cfg.DefaultUserNS == "" {
			return defaultUserNS, nil
		}
		return cfg.DefaultUserNS, nil
	}
	mode := usernsMode(task.UserNS)
	if rootlessOnly(mode) {
		return "", fmt.Errorf("userns %q works only with rootless Podman", mode)
	}
	if _, _, err := parseUserNSConfig(task.UserNS); err != nil {
		return "", fmt.Errorf("failed to parse userns configuration: %w", err)
	}
	if !cfg.AllowPrivileged && !ownIDRange(task.UserNS) {
		return "", fmt.Errorf("%s: userns = %q", msgPrivilegedDisabled, task.UserNS)
	}
	assert.That(task.UserNS != "", "a task value must be set here")
	return task.UserNS, nil
}

// ownIDRange returns true when Podman selects an ID range that only this
// container has: "auto" with no option other than the size.
func ownIDRange(userns string) bool {
	if userns == defaultUserNS {
		return true
	}
	size, ok := strings.CutPrefix(userns, defaultUserNS+":size=")
	return ok && !strings.Contains(size, ",")
}

// needsIDMap returns true when the binds of a task need the idmap option.
// An "auto" user namespace maps the IDs of the container to a range on the
// host. Without the option, the files of the host have the wrong owner.
func needsIDMap(userns string) bool {
	return usernsMode(userns) == "auto"
}

// addIDMapOptions adds the idmap option to the binds of the task directories
// and of the host volumes. The files in them then have the same owner in the
// container as on the host.
func addIDMapOptions(mounts []spec.Mount, task *drivers.TaskConfig) {
	assert.That(task != nil, "the task must be set")
	dirs := task.TaskDir()
	sources := map[string]bool{
		dirs.SharedAllocDir: true,
		dirs.LocalDir:       true,
		dirs.SecretsDir:     true,
	}
	for _, m := range task.Mounts {
		sources[m.HostPath] = true
	}
	for i := range mounts {
		if mounts[i].Type != bindMount || !sources[mounts[i].Source] || hasOption(mounts[i].Options, idmapOption) {
			continue
		}
		mounts[i].Options = append(mounts[i].Options, idmapOption)
	}
}

// hasOption returns true when options has option.
func hasOption(options []string, option string) bool {
	for _, o := range options {
		if o == option {
			return true
		}
	}
	return false
}

// checkSubIDRanges returns an error when the subordinate ID files do not have
// a range for the containers user. Rootful Podman needs both ranges to make
// an "auto" user namespace.
func checkSubIDRanges(uidFile, gidFile string) error {
	for _, path := range [...]string{uidFile, gidFile} {
		ok, err := hasSubIDRange(path, subIDUser)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if !ok {
			return fmt.Errorf("userns \"auto\" needs a range for the user %q in %s", subIDUser, path)
		}
	}
	return nil
}

// hasSubIDRange returns true when the subordinate ID file at path has a line
// for user. A file that does not exist has no ranges.
func hasSubIDRange(path, user string) (found bool, err error) {
	f, err := os.Open(path) //nolint:gosec // G304: the path is /etc/subuid, /etc/subgid or a test file.
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	s := bufio.NewScanner(io.LimitReader(f, maxSubIDBytes))
	for n := 0; n < maxSubIDLines && s.Scan(); n++ {
		name, _, ok := strings.Cut(s.Text(), ":")
		if ok && name == user {
			return true, nil
		}
	}
	return false, s.Err()
}

// checkRootlessNetwork refuses a task in the network namespace of its group
// on rootless Podman. Rootless Podman cannot join a namespace that the root
// client made, so bridge networks and Consul Connect do not work (ADR-0024).
func checkRootlessNetwork(rootless bool, task *drivers.TaskConfig) error {
	assert.That(task != nil, "the task must be set")
	if rootless && task.NetworkIsolation != nil && task.NetworkIsolation.Path != "" {
		return errors.New("rootless Podman cannot join the network namespace of the group: use rootful Podman for a bridge network")
	}
	return nil
}

// explainStartError adds the fix to the error of a container that cannot write
// the ping sysctl. Podman sets the default_sysctls of containers.conf in each
// container. A container in an "auto" user namespace cannot write a network
// sysctl in the network namespace of its group, because the agent made that
// namespace. The Podman API cannot remove a default sysctl (ADR-0024).
func explainStartError(err error) error {
	assert.That(err != nil, "the error must be set")
	if !strings.Contains(err.Error(), pingSysctl) {
		return err
	}
	return fmt.Errorf("the node is not ready for tasks in a bridge network: set default_sysctls = [] in the [containers] table of containers.conf and restart the Podman service: %w", err)
}

// taskUserNS is the user namespace of a task.
type taskUserNS struct {
	// value is the userns value. It is empty when Podman uses its default.
	value string

	// ns is the parsed namespace.
	ns api.Namespace

	// mappings are the ID mappings that some modes need.
	mappings *api.IDMappingOptions
}

// resolveTaskUserNS returns the user namespace of a task. It parses the
// value first, then it checks that the node can make the namespace.
func (d *Driver) resolveTaskUserNS(task *TaskConfig, rootless bool) (*taskUserNS, error) {
	value, err := resolveUserNS(d.config, task, rootless)
	if err != nil {
		return nil, err
	}
	result := &taskUserNS{value: value}
	if value == "" {
		return result, nil
	}
	result.ns, result.mappings, err = parseUserNSConfig(value)
	if err != nil {
		return nil, fmt.Errorf("failed to parse userns configuration: %w", err)
	}
	if !rootless && needsIDMap(value) {
		if err := checkSubIDRanges(subUIDFile, subGIDFile); err != nil {
			return nil, err
		}
	}
	return result, nil
}

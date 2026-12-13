// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package taskexec

import (
	"os"

	"github.com/opencontainers/runc/libcontainer"
	_ "github.com/opencontainers/runc/libcontainer/nsenter"
)

// libcontainerInit is argument 1 of the container init process. libcontainer
// starts the init process from a sealed copy of /proc/self/exe with this
// argument.
const libcontainerInit = "init"

// libcontainerInitPipe is the environment variable that libcontainer sets
// for the container init process.
const libcontainerInitPipe = "_LIBCONTAINER_INITPIPE"

// isContainerInit tells if args and initPipe, the value of
// libcontainerInitPipe, are those of the container init process. The
// "ronin init" command has the same argument, so libcontainer must also give
// the init pipe.
func isContainerInit(args []string, initPipe string) bool {
	return len(args) > 1 && args[1] == libcontainerInit && initPipe != ""
}

// init runs before main in each binary that links this package. When the
// process is the container init process, libcontainer.Init sets up the
// isolation and limits of the container and then runs the task process. It
// does not return.
//
//nolint:gochecknoinits // libcontainer must start its init process before main.
func init() {
	if isContainerInit(os.Args, os.Getenv(libcontainerInitPipe)) {
		libcontainer.Init()
	}
}

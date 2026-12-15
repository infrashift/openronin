// SPDX-License-Identifier: MPL-2.0

// Package smoke is the local smoke suite of OpenRonin. It runs the ronin
// binary as a dev agent and runs the CLI against it. The tests run only when
// RONIN_SMOKE=1. Use "zmake smoke".
package smoke

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/infrashift/openronin/api"
	"github.com/shoenig/test/must"
)

// waitTries is the maximum number of polls of a wait loop. A poll waits for
// pollInterval.
const (
	waitTries    = 240
	pollInterval = 250 * time.Millisecond
)

// agent is a dev agent with ACLs. It runs until the test ends.
type agent struct {
	addr   string
	client *api.Client
	token  string
	dir    string
}

// requireSmoke skips the test unless RONIN_SMOKE=1.
func requireSmoke(t *testing.T) {
	t.Helper()
	if os.Getenv("RONIN_SMOKE") != "1" {
		t.Skip("set RONIN_SMOKE=1 or use zmake smoke")
	}
}

// roninBin returns the path of the ronin binary: RONIN_BIN, or bin/ronin of
// the repository.
func roninBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("RONIN_BIN"); p != "" {
		return p
	}
	p, err := filepath.Abs(filepath.Join("..", "bin", "ronin"))
	must.NoError(t, err)
	_, err = os.Stat(p)
	must.NoError(t, err, must.Sprint("build the binary with zmake dev, or set RONIN_BIN"))
	return p
}

// freePort returns a TCP port on 127.0.0.1 that is free now.
func freePort(t *testing.T) int {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	must.NoError(t, err)
	addr, ok := l.Addr().(*net.TCPAddr)
	must.True(t, ok)
	must.NoError(t, l.Close())
	return addr.Port
}

// waitFor calls check until it returns nil, at most waitTries times.
func waitFor(t *testing.T, what string, check func() error) {
	t.Helper()
	var err error
	for range waitTries {
		if err = check(); err == nil {
			return
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("timeout: %s: %v", what, err)
}

// agentOptions are the settings of a dev agent that differ between tests.
type agentOptions struct {
	// devFlag is "-dev" or "-dev-connect".
	devFlag string

	// config is CUE text at the end of the agent configuration.
	config string

	// driver is the driver that must be healthy before the test continues.
	driver string
}

// startAgent starts a dev agent with ACLs and raw_exec.
func startAgent(t *testing.T) *agent {
	t.Helper()
	return startAgentWith(t, agentOptions{
		devFlag: "-dev",
		config:  `Plugins: [{Name: "raw_exec", Config: enabled: true}]`,
		driver:  "raw_exec",
	})
}

// startAgentWith starts a dev agent with ACLs, bootstraps the ACLs and waits
// for a ready node with a healthy driver.
func startAgentWith(t *testing.T, opts agentOptions) *agent {
	t.Helper()
	dir := t.TempDir()
	http, rpc, serf := freePort(t), freePort(t), freePort(t)
	// The ports come from -t tags, so the test also covers the tags of the
	// agent configuration (ADR-0021).
	cfg := filepath.Join(dir, "agent.cue")
	must.NoError(t, os.WriteFile(cfg, []byte(`
BindAddr: "127.0.0.1"
Ports: {
	HTTP: int @tag(http,type=int)
	RPC:  int @tag(rpc,type=int)
	Serf: int @tag(serf,type=int)
}
ACL: Enabled: true
`+opts.config+"\n"), 0o600))

	logFile, err := os.Create(filepath.Join(dir, "agent.log")) //nolint:gosec // G304: a file in the test directory.
	must.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, roninBin(t), "agent", opts.devFlag, "-config", cfg, //nolint:gosec // G204: the test gives fixed arguments.
		"-t", fmt.Sprintf("http=%d", http), "-t", fmt.Sprintf("rpc=%d", rpc), "-t", fmt.Sprintf("serf=%d", serf))
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 20 * time.Second
	must.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		// The agent stops on SIGINT, so Wait gives the exit status of a
		// signal. The test logs it only.
		if werr := cmd.Wait(); werr != nil {
			t.Logf("agent stopped: %v", werr)
		}
		must.NoError(t, logFile.Close())
		if t.Failed() {
			if out, rerr := os.ReadFile(logFile.Name()); rerr == nil {
				t.Logf("agent log (last 4 KiB):\n%s", tail(out, 4096))
			}
		}
	})

	a := &agent{addr: fmt.Sprintf("http://127.0.0.1:%d", http), dir: dir}
	conf := api.DefaultConfig()
	conf.Address = a.addr
	a.client, err = api.NewClient(conf)
	must.NoError(t, err)

	waitFor(t, "agent leader", func() error {
		_, err := a.client.Status().Leader()
		return err
	})
	var boot *api.ACLToken
	waitFor(t, "ACL bootstrap", func() error {
		var err error
		boot, _, err = a.client.ACLTokens().Bootstrap(nil)
		return err
	})
	a.token = boot.SecretID
	a.client.SetSecretID(a.token)
	waitFor(t, "ready node with "+opts.driver, func() error { return a.nodeReady(opts.driver) })
	return a
}

// nodeReady returns nil when a node is ready and its driver is healthy.
func (a *agent) nodeReady(driver string) error {
	nodes, _, err := a.client.Nodes().List(nil)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		if d, ok := n.Drivers[driver]; ok && n.Status == "ready" && d.Healthy {
			return nil
		}
	}
	return errors.New("no ready node with a healthy driver " + driver)
}

// ronin runs the CLI with the address of the agent and the token. An empty
// token runs the CLI without a token.
func (a *agent) ronin(t *testing.T, token string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), roninBin(t), args...) //nolint:gosec // G204: the test gives the arguments.
	cmd.Env = append(os.Environ(), "RONIN_ADDR="+a.addr, "RONIN_TOKEN="+token)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// writeFile writes text to the file name in the directory of the agent.
func (a *agent) writeFile(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(a.dir, name)
	must.NoError(t, os.WriteFile(p, []byte(strings.TrimSpace(text)+"\n"), 0o600))
	return p
}

// tail returns the last n bytes of b.
func tail(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return b[len(b)-n:]
}

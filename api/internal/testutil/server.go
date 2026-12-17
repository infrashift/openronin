// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package testutil

// TestServer is a test helper. It uses a fork/exec model to create
// a test Nomad server instance in the background and initialize it
// with some data and/or services. The test server can then be used
// to run a unit test, and offers an easy API to tear itself down
// when the test has completed. The only prerequisite is to have a nomad
// binary available on the $PATH.
//
// This package does not use Nomad's official API client. This is
// because we use TestServer to test the API client, which would
// otherwise cause an import cycle.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/hashicorp/go-cleanhttp"
	"github.com/infrashift/openronin/api/internal/testutil/discover"
	testing "github.com/mitchellh/go-testing-interface"
	"github.com/shoenig/test/must"
)

// TestServerConfig is the main server configuration struct.
// The agent reads it as a JSON file. A zero value has omitempty, so that it
// does not replace a default, for example the client of -dev.
type TestServerConfig struct {
	NodeName       string        `json:"NodeName,omitempty"`
	DataDir        string        `json:"DataDir,omitempty"`
	Region         string        `json:"Region,omitempty"`
	LogLevel       string        `json:"LogLevel,omitempty"`
	Miso           *Miso         `json:"Miso,omitempty"`
	AdvertiseAddrs *Advertise    `json:"AdvertiseAddrs,omitempty"`
	Ports          *PortsConfig  `json:"Ports,omitempty"`
	Server         *ServerConfig `json:"Server,omitempty"`
	Client         *ClientConfig `json:"Client,omitempty"`
	Vault          *VaultConfig  `json:"Vault,omitempty"`
	ACL            *ACLConfig    `json:"ACL,omitempty"`
	Telemetry      *Telemetry    `json:"Telemetry,omitempty"`
	DevMode        bool          `json:"-"`
	Stdout, Stderr io.Writer     `json:"-"`
}

// Consul is used to configure the communication with Consul
type Miso struct {
	Address string `json:"Addr,omitempty"`
	Auth    string `json:"Auth,omitempty"`
	Token   string `json:"Token,omitempty"`
}

// Advertise is used to configure the addresses to advertise
type Advertise struct {
	HTTP string `json:"HTTP,omitempty"`
	RPC  string `json:"RPC,omitempty"`
	Serf string `json:"Serf,omitempty"`
}

// PortsConfig is used to configure the network ports we use.
type PortsConfig struct {
	HTTP int `json:"HTTP,omitempty"`
	RPC  int `json:"RPC,omitempty"`
	Serf int `json:"Serf,omitempty"`
}

// ServerConfig is used to configure the nomad server.
type ServerConfig struct {
	Enabled         bool `json:"Enabled,omitempty"`
	BootstrapExpect int  `json:"BootstrapExpect,omitempty"`
	RaftProtocol    int  `json:"RaftProtocol,omitempty"`
}

// ClientConfig is used to configure the client
type ClientConfig struct {
	Enabled bool              `json:"Enabled,omitempty"`
	Options map[string]string `json:"Options,omitempty"`
}

// VaultConfig is used to configure Vault
type VaultConfig struct {
	Enabled bool `json:"Enabled,omitempty"`
}

// ACLConfig is used to configure ACLs
type ACLConfig struct {
	Enabled bool `json:"Enabled,omitempty"`
}

// Telemetry is used to configure the Nomad telemetry setup.
type Telemetry struct {
	PrometheusMetrics bool `json:"PrometheusMetrics,omitempty"`
}

// ServerConfigCallback is a function interface which can be
// passed to NewTestServerConfig to modify the server config.
type ServerConfigCallback func(c *TestServerConfig)

// defaultServerConfig returns a new TestServerConfig struct pre-populated with
// usable config for running as server.
func defaultServerConfig(t testing.T) *TestServerConfig {
	ports := PortAllocator.Grab(3)

	logLevel := "ERROR"
	if envLogLevel := os.Getenv("RONIN_TEST_LOG_LEVEL"); envLogLevel != "" {
		logLevel = envLogLevel
	}

	return &TestServerConfig{
		NodeName: fmt.Sprintf("node-%d", ports[0]),
		LogLevel: logLevel,
		Ports: &PortsConfig{
			HTTP: ports[0],
			RPC:  ports[1],
			Serf: ports[2],
		},
		Server: &ServerConfig{
			Enabled:         true,
			BootstrapExpect: 1,
		},
		Client: &ClientConfig{
			Enabled: false,
		},
		Vault: &VaultConfig{
			Enabled: false,
		},
		ACL: &ACLConfig{
			Enabled: false,
		},
	}
}

// TestServer is the main server wrapper struct.
type TestServer struct {
	cmd     *exec.Cmd
	exited  chan struct{} // closes when the agent process stops
	exitErr error         // the result of Wait; read it only after exited closes
	Config  *TestServerConfig
	t       testing.T

	HTTPAddr   string
	SerfAddr   string
	HTTPClient *http.Client
}

// startAttempts is the number of times NewTestServer starts the agent. The
// port allocator gives free ports, but another process can take a port before
// the agent binds it. Then the agent stops, and a new start with new ports
// can work.
const startAttempts = 3

// readyTimeout is the time that the agent has to become ready.
const readyTimeout = 10 * time.Second

// NewTestServer creates a new TestServer, and makes a call to
// an optional callback function to modify the configuration.
func NewTestServer(t testing.T, cb ServerConfigCallback) *TestServer {
	path, err := discover.NomadExecutable()
	if err != nil {
		t.Skipf("nomad not found, skipping: %v", err)
	}

	// Check that we are actually running nomad
	_, err = exec.Command(path, "-version").CombinedOutput()
	must.NoError(t, err)

	for attempt := 1; attempt <= startAttempts; attempt++ {
		server := startTestServer(t, path, cb)
		err = server.waitReady()
		if err == nil {
			return server
		}
		server.Stop()
		t.Logf("the test agent did not start (attempt %d of %d): %v", attempt, startAttempts, err)
	}
	t.Fatalf("the test agent did not start after %d attempts: %v", startAttempts, err)
	return nil
}

// writeServerConfig makes a data directory and writes a configuration with new
// ports into it. It gives the configuration and the path of its file.
func writeServerConfig(t testing.T, cb ServerConfigCallback) (*TestServerConfig, string) {
	dataDir, err := os.MkdirTemp("", "nomad")
	must.NoError(t, err)

	configFile, err := os.CreateTemp(dataDir, "nomad")
	must.NoError(t, err)

	nomadConfig := defaultServerConfig(t)
	nomadConfig.DataDir = dataDir

	if cb != nil {
		cb(nomadConfig)
	}

	if nomadConfig.DevMode {
		if nomadConfig.Client.Options == nil {
			nomadConfig.Client.Options = map[string]string{}
		}
		nomadConfig.Client.Options["test.tighten_network_timeouts"] = "true"
	}

	configContent, err := json.Marshal(nomadConfig)
	must.NoError(t, err)

	_, err = configFile.Write(configContent)
	must.NoError(t, err)
	must.NoError(t, configFile.Sync())
	must.NoError(t, configFile.Close())
	return nomadConfig, configFile.Name()
}

// startTestServer writes a configuration with new ports and starts the agent.
// It does not wait for the agent.
func startTestServer(t testing.T, path string, cb ServerConfigCallback) *TestServer {
	nomadConfig, configPath := writeServerConfig(t, cb)
	args := []string{"agent", "-config", configPath}
	if nomadConfig.DevMode {
		args = append(args, "-dev")
	}

	stdout := io.Writer(os.Stdout)
	if nomadConfig.Stdout != nil {
		stdout = nomadConfig.Stdout
	}

	stderr := io.Writer(os.Stderr)
	if nomadConfig.Stderr != nil {
		stderr = nomadConfig.Stderr
	}

	// Start the server
	cmd := exec.Command(path, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	// Pdeathsig stops the agent when the test binary stops, also when a
	// timeout kills the binary. Without it, the agent does not stop, and it
	// joins the clusters of later tests.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	must.NoError(t, cmd.Start())

	client := cleanhttp.DefaultClient()
	client.Timeout = 10 * time.Second

	server := &TestServer{
		Config: nomadConfig,
		cmd:    cmd,
		exited: make(chan struct{}),
		t:      t,

		HTTPAddr:   fmt.Sprintf("127.0.0.1:%d", nomadConfig.Ports.HTTP),
		SerfAddr:   fmt.Sprintf("127.0.0.1:%d", nomadConfig.Ports.Serf),
		HTTPClient: client,
	}
	// Only this goroutine calls Wait. Stop and waitReady use the channel.
	go func() {
		defer close(server.exited)
		server.exitErr = cmd.Wait()
	}()
	return server
}

// probe is a check that the agent is ready.
type probe int

const (
	probeAPI    probe = iota // the HTTP API answers
	probeLeader              // the server knows its leader
	probeClient              // the client of a dev agent gives the nodes
)

// String gives the name of the probe for the error messages.
func (p probe) String() string {
	switch p {
	case probeLeader:
		return "leader"
	case probeClient:
		return "client (node)"
	default:
		return "api"
	}
}

// ready runs the probe one time.
func (s *TestServer) ready(p probe) error {
	switch p {
	case probeLeader:
		return s.leaderReady()
	case probeClient:
		return s.clientReady()
	default:
		return s.apiReady()
	}
}

// closeBody closes the body of a response, and logs an error.
func (s *TestServer) closeBody(resp *http.Response) {
	if err := resp.Body.Close(); err != nil {
		s.t.Logf("failed to close the response body: %v", err)
	}
}

// waitReady waits until the agent is ready. A server waits for a leader, and
// a dev agent also waits for its client. The result is an error when the
// agent stops or when the time ends.
func (s *TestServer) waitReady() error {
	var err error
	if s.Config.Server.Enabled && s.Config.Server.BootstrapExpect != 0 {
		err = s.waitFor(probeLeader)
	} else {
		err = s.waitFor(probeAPI)
	}
	if err == nil && s.Config.DevMode {
		err = s.waitFor(probeClient)
	}
	return err
}

// waitFor runs the probe until it gives no error. It stops when the agent
// process stops or when readyTimeout ends.
func (s *TestServer) waitFor(p probe) error {
	deadline := time.NewTimer(readyTimeout)
	defer deadline.Stop()
	gap := time.NewTicker(250 * time.Millisecond)
	defer gap.Stop()

	err := s.ready(p)
	for err != nil {
		select {
		case <-s.exited:
			return fmt.Errorf("the agent stopped (%v) while the test waited for %s: %w", s.exitErr, p, err)
		case <-deadline.C:
			return fmt.Errorf("failed to wait for %s: %w", p, err)
		case <-gap.C:
			err = s.ready(p)
		}
	}
	return nil
}

// Stop stops the test Nomad server, and removes the Nomad data
// directory once we are done.
func (s *TestServer) Stop() {
	defer func() { _ = os.RemoveAll(s.Config.DataDir) }()

	select {
	case <-s.exited:
		return
	default:
	}

	// kill and wait gracefully
	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		s.t.Logf("failed to interrupt the process: %v", err)
	}

	select {
	case <-s.exited:
		return
	case <-time.After(5 * time.Second):
		s.t.Logf("timed out waiting for process to gracefully terminate")
	}

	if err := s.cmd.Process.Kill(); err != nil {
		s.t.Logf("failed to kill process: %v", err)
	}

	select {
	case <-s.exited:
	case <-time.After(5 * time.Second):
		s.t.Logf("timed out waiting for process to be killed")
	}
}

// apiReady tells if the agent HTTP endpoint answers. Then the agent has
// started, but it can have no leader yet.
func (s *TestServer) apiReady() error {
	resp, err := s.HTTPClient.Get(s.url("/v1/metrics"))
	if err != nil {
		return fmt.Errorf("failed to get metrics: %w", err)
	}
	defer s.closeBody(resp)
	if err = s.requireOK(resp); err != nil {
		return fmt.Errorf("metrics response is not ok: %w", err)
	}
	return nil
}

// leaderReady tells if the server knows its leader.
func (s *TestServer) leaderReady() error {
	// This endpoint does not have restricted access.
	resp, err := s.HTTPClient.Get(s.url("/v1/status/leader"))
	if err != nil {
		return fmt.Errorf("failed to get leader: %w", err)
	}
	defer s.closeBody(resp)
	if err = s.requireOK(resp); err != nil {
		return fmt.Errorf("leader response is not ok: %w", err)
	}
	return nil
}

// clientReady tells if the client of a dev agent gives the list of nodes.
func (s *TestServer) clientReady() error {
	resp, err := s.HTTPClient.Get(s.url("/v1/nodes"))
	if err != nil {
		return fmt.Errorf("failed to get nodes: %w", err)
	}
	defer s.closeBody(resp)
	if err = s.requireOK(resp); err != nil {
		return fmt.Errorf("nodes response not ok: %w", err)
	}
	var decoded []struct {
		ID     string
		Status string
	}
	if err = json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return fmt.Errorf("failed to decode nodes response: %w", err)
	}
	return nil
}

// url is a helper function which takes a relative URL and
// makes it into a proper URL against the local Nomad server.
func (s *TestServer) url(path string) string {
	return fmt.Sprintf("http://%s%s", s.HTTPAddr, path)
}

// requireOK checks the HTTP response code and ensures it is acceptable.
func (s *TestServer) requireOK(resp *http.Response) error {
	if resp.StatusCode != 200 {
		return fmt.Errorf("bad status code: %d", resp.StatusCode)
	}
	return nil
}

// put performs a new HTTP PUT request.
func (s *TestServer) put(path string, body io.Reader) *http.Response {
	req, err := http.NewRequest("PUT", s.url(path), body)
	must.NoError(s.t, err)

	resp, err := s.HTTPClient.Do(req)
	must.NoError(s.t, err)

	if err = s.requireOK(resp); err != nil {
		_ = resp.Body.Close()
		must.NoError(s.t, err)
	}
	return resp
}

// get performs a new HTTP GET request.
func (s *TestServer) get(path string) *http.Response {
	resp, err := s.HTTPClient.Get(s.url(path))
	must.NoError(s.t, err)

	if err = s.requireOK(resp); err != nil {
		_ = resp.Body.Close()
		must.NoError(s.t, err)
	}
	return resp
}

// encodePayload returns a new io.Reader wrapping the encoded contents
// of the payload, suitable for passing directly to a new request.
func (s *TestServer) encodePayload(payload any) io.Reader {
	var encoded bytes.Buffer
	err := json.NewEncoder(&encoded).Encode(payload)
	must.NoError(s.t, err)
	return &encoded
}

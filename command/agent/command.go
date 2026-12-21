// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	metrics "github.com/hashicorp/go-metrics"
	"github.com/hashicorp/go-metrics/circonus"
	"github.com/hashicorp/go-metrics/datadog"
	"github.com/hashicorp/go-metrics/prometheus"
	gsyslog "github.com/hashicorp/go-syslog"
	"github.com/infrashift/openronin/helper"
	flaghelper "github.com/infrashift/openronin/helper/flags"
	gatedwriter "github.com/infrashift/openronin/helper/gated-writer"
	"github.com/infrashift/openronin/helper/logging"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/version"
	"github.com/mitchellh/cli"
	"github.com/posener/complete"
)

// gracefulTimeout controls how long we wait before forcefully terminating
const gracefulTimeout = 5 * time.Second

// Command is a Command implementation that runs a Nomad agent.
// The command will not end unless a shutdown message is sent on the
// ShutdownCh. If two messages are sent on the ShutdownCh it will forcibly
// exit.
type Command struct {
	Version    *version.VersionInfo
	Ui         cli.Ui
	ShutdownCh <-chan struct{}

	args           []string
	agent          *Agent
	httpServers    []*HTTPServer
	logLevel       *slog.LevelVar
	retryJoinErrCh chan struct{}

	// printOnly is true for the flag that prints the configuration and
	// stops the command.
	printOnly bool
}

// readConfig parses the flags and loads the configuration files (ADR-0021).
// The files are the only source of the settings. It returns nil after it
// shows an error.
func (c *Command) readConfig() *Config {
	var configPath, tags []string
	var devMode, devConnectMode bool

	flags := flag.NewFlagSet("agent", flag.ContinueOnError)
	flags.Usage = func() { c.Ui.Error(c.Help()) }
	flags.BoolVar(&devMode, "dev", false, "")
	flags.BoolVar(&devConnectMode, "dev-connect", false, "")
	flags.Var((*flaghelper.StringFlag)(&configPath), "config", "")
	flags.Var((*flaghelper.StringFlag)(&tags), "t", "")
	flags.BoolVar(&c.printOnly, "validate", false, "")
	if err := flags.Parse(c.args); err != nil {
		return nil
	}
	if flags.NArg() > 0 {
		c.Ui.Error(fmt.Sprintf("This command takes no arguments, not %q. Put the settings in a file of -config.", flags.Args()))
		return nil
	}

	dev, err := newDevModeConfig(devMode, devConnectMode)
	if err != nil {
		c.Ui.Error(err.Error())
		return nil
	}
	base := DefaultConfig()
	if dev != nil {
		base = DevConfig(dev)
	}
	config, err := LoadConfig(configPath, tags, base)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error loading the configuration: %s", err))
		return nil
	}
	if config.Client == nil {
		config.Client = &ClientConfig{}
	}
	if config.Server == nil {
		config.Server = &ServerConfig{}
	}

	config.Version = c.Version

	// Normalize binds, ports, addresses, and advertise
	if err := config.normalizeAddrs(); err != nil {
		c.Ui.Error(err.Error())
		return nil
	}

	config.Server.DefaultSchedulerConfig.Canonicalize()

	if !c.IsValidConfig(config) {
		return nil
	}

	return config
}

// IsValidConfig shows each warning about config, and returns false after it
// shows the first error.
func (c *Command) IsValidConfig(config *Config) bool {
	if msg := c.configProblem(config); msg != "" {
		c.Ui.Error(msg)
		return false
	}
	if !config.DevMode && config.Server.Enabled && config.Server.BootstrapExpect == 1 {
		c.Ui.Error("WARNING: Bootstrap mode enabled! Potentially unsafe operation.")
	}
	if !config.DevMode && config.Server.Enabled && config.Server.BootstrapExpect%2 == 0 {
		c.Ui.Error("WARNING: Number of bootstrap servers should ideally be set to an odd number.")
	}
	return true
}

// configProblem returns the message of the first problem of config, or an
// empty string. It does the checks in a fixed order.
func (c *Command) configProblem(config *Config) string {
	if msg := checkRoleAndNames(config); msg != "" {
		return msg
	}
	if msg := c.checkTLSAndKey(config); msg != "" {
		return msg
	}
	if msg := checkDirs(config); msg != "" {
		return msg
	}
	if msg := checkClientSettings(config); msg != "" {
		return msg
	}
	if msg := checkClientPorts(config); msg != "" {
		return msg
	}
	if msg := checkAuditSettings(config); msg != "" {
		return msg
	}
	return checkDataDir(config)
}

// checkRoleAndNames checks that the agent is a server or a client, and the
// characters of the region and the datacenter.
func checkRoleAndNames(config *Config) string {
	if !config.Server.Enabled && !config.Client.Enabled {
		return "Must enable a server or a client: set Server.Enabled or Client.Enabled, or use -dev."
	}
	if strings.ContainsAny(config.Region, "\000") {
		return "Region contains invalid characters"
	}
	if strings.ContainsAny(config.Datacenter, "\000*") {
		return "Datacenter contains invalid characters (null or '*')"
	}
	if err := config.Server.DefaultSchedulerConfig.Validate(); err != nil {
		return err.Error()
	}
	return ""
}

// checkTLSAndKey shows the TLS warnings and checks the gossip encryption key.
func (c *Command) checkTLSAndKey(config *Config) string {
	if config.TLSConfig != nil && !config.TLSConfig.IsEmpty() {
		if err := config.TLSConfig.SetChecksum(); err != nil {
			c.Ui.Error(fmt.Sprintf("WARNING: Error when parsing TLS configuration: %v", err))
		}
	}
	if !config.DevMode && (config.TLSConfig == nil ||
		!config.TLSConfig.EnableHTTP || !config.TLSConfig.EnableRPC) {
		c.Ui.Error("WARNING: mTLS is not configured - OpenRonin is not secure without mTLS!")
	}
	if config.Server.EncryptKey == "" {
		return ""
	}
	if _, err := config.Server.EncryptBytes(); err != nil {
		return fmt.Sprintf("Invalid encryption key: %v", err)
	}
	keyfile := filepath.Join(config.DataDir, serfKeyring)
	if _, err := os.Stat(keyfile); err == nil {
		c.Ui.Warn("WARNING: keyring exists but Server.EncryptKey is set, using keyring")
	}
	return ""
}

// checkDirs checks that each directory is an absolute path.
func checkDirs(config *Config) string {
	dirs := []struct{ name, dir string }{
		{"DataDir", config.DataDir},
		{"Client.AllocDir", config.Client.AllocDir},
		{"Client.StateDir", config.Client.StateDir},
	}
	for _, d := range dirs {
		if d.dir != "" && !filepath.IsAbs(d.dir) {
			return fmt.Sprintf("%s must be given as an absolute path: got %v", d.name, d.dir)
		}
	}
	return ""
}

// checkClientSettings checks the meta keys, the node pool and the storage
// and artifact settings of the client.
func checkClientSettings(config *Config) string {
	if config.Client.Enabled {
		for k := range config.Client.Meta {
			if !helper.IsValidInterpVariable(k) {
				return fmt.Sprintf("Invalid Client.Meta key: %v", k)
			}
		}
	}
	// Check the node pool name now. Otherwise the agent starts, but the
	// client cannot register.
	if pool := config.Client.NodePool; pool != "" {
		if err := structs.ValidateNodePoolName(pool); err != nil {
			return fmt.Sprintf("Invalid node pool: %v", err)
		}
		if pool == structs.NodePoolAll {
			return fmt.Sprintf("Invalid node pool: node is not allowed to register in node pool %q", structs.NodePoolAll)
		}
	}
	if msg := checkClientStorage(config); msg != "" {
		return msg
	}
	if err := config.Client.Artifact.Validate(); err != nil {
		return fmt.Sprintf("Client.Artifact is invalid: %v", err)
	}
	return ""
}

// checkClientStorage checks the host volumes and the Ceph block of the
// client.
func checkClientStorage(config *Config) string {
	for _, volumeConfig := range config.Client.HostVolumes {
		if volumeConfig.Path == "" {
			return "Missing Path in Client.HostVolumes"
		}
		if volumeConfig.ID != "" {
			return "Client.HostVolumes cannot have an ID"
		}
	}
	if err := config.Client.DynamicVolumes.check(); err != nil {
		return err.Error()
	}
	if err := config.Client.Ceph.WithDefaults().Check(); err != nil {
		return err.Error()
	}
	return ""
}

// checkClientPorts checks the dynamic port range and the reserved ports.
func checkClientPorts(config *Config) string {
	lo, hi := config.Client.MinDynamicPort, config.Client.MaxDynamicPort
	if lo < 0 || lo > structs.MaxValidPort {
		return fmt.Sprintf("Invalid dynamic port range: Client.MinDynamicPort=%d", lo)
	}
	if hi < 0 || hi > structs.MaxValidPort {
		return fmt.Sprintf("Invalid dynamic port range: Client.MaxDynamicPort=%d", hi)
	}
	if lo > hi {
		return fmt.Sprintf("Invalid dynamic port range: Client.MinDynamicPort=%d and Client.MaxDynamicPort=%d", lo, hi)
	}
	if config.Client.Reserved == nil {
		// DefaultConfig always sets it.
		return "Client.Reserved must be initialized. Please report a bug."
	}
	if ports := config.Client.Reserved.ReservedPorts; ports != "" {
		if _, err := structs.ParsePortRanges(ports); err != nil {
			return fmt.Sprintf("Client.Reserved.ReservedPorts %q invalid: %v", ports, err)
		}
	}
	for _, hn := range config.Client.HostNetworks {
		if _, err := structs.ParsePortRanges(hn.ReservedPorts); err != nil {
			return fmt.Sprintf("Client.HostNetworks[%q].ReservedPorts %q invalid: %v", hn.Name, hn.ReservedPorts, err)
		}
	}
	return ""
}

// checkDataDir checks that the agent has the directories it needs, and the
// bootstrap setting. With -dev, the agent keeps its data in memory.
func checkDataDir(config *Config) string {
	if config.DevMode {
		return ""
	}
	if config.Server.Enabled && config.DataDir == "" {
		return "Must specify DataDir in the configuration"
	}
	// A client needs DataDir, or both Client.AllocDir and Client.StateDir.
	if config.Client.Enabled && config.DataDir == "" &&
		(config.Client.AllocDir == "" || config.Client.StateDir == "") {
		return "Must specify Client.StateDir and Client.AllocDir if DataDir is not set."
	}
	if !config.Server.Enabled && config.Server.BootstrapExpect > 0 {
		return "Bootstrap requires server mode to be enabled"
	}
	return ""
}

// agentLogs holds the log outputs of the agent.
type agentLogs struct {
	// level is the level of all outputs. A reload changes it.
	level *slog.LevelVar

	// gate holds the console output until the agent starts.
	gate *gatedwriter.Writer

	// sinks are the monitor streams.
	sinks *logging.Sinks

	// handler writes to the console, syslog, the log file and the sinks.
	handler slog.Handler
}

// setupLoggers makes the log outputs of the agent from config.
func setupLoggers(ui cli.Ui, conf *Config) (*agentLogs, error) {
	level, err := logging.ParseLevel(conf.LogLevel)
	if err != nil {
		return nil, err
	}
	logs := &agentLogs{
		level: &slog.LevelVar{},
		gate:  &gatedwriter.Writer{Writer: &cli.UiWriter{Ui: ui}},
		sinks: logging.NewSinks(),
	}
	logs.level.Set(level)
	handlers := []slog.Handler{logging.NewHandler(logs.gate, conf.LogJson, logs.level), logs.sinks}

	if conf.EnableSyslog && level != logging.LevelOff {
		ui.Output(fmt.Sprintf("Config enable_syslog is `true` with log_level=%v", conf.LogLevel))
		l, err := gsyslog.NewLogger(gsyslog.LOG_NOTICE, conf.SyslogFacility, "ronin")
		if err != nil {
			return nil, fmt.Errorf("syslog setup failed: %w", err)
		}
		handlers = append(handlers, newSyslogHandler(l, conf.LogJson, logs.level))
	}

	if conf.LogFile != "" {
		file, err := newLogFile(conf)
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, logging.NewHandler(file, conf.LogJson, logs.level))
	}

	logs.handler = slog.NewMultiHandler(handlers...)
	return logs, nil
}

// newLogFile returns the rotated log file of config.
func newLogFile(conf *Config) (*logFile, error) {
	dir, fileName := filepath.Split(conf.LogFile)

	// A path with no file name gets the default file name.
	if fileName == "" {
		fileName = "ronin.log"
	}

	// The default rotation period is 24 hours.
	logRotateDuration := 24 * time.Hour
	if conf.LogRotateDuration != "" {
		duration, err := time.ParseDuration(conf.LogRotateDuration)
		if err != nil {
			return nil, fmt.Errorf("failed to parse log rotation duration: %w", err)
		}
		logRotateDuration = duration
	}

	return &logFile{
		fileName: fileName,
		logPath:  dir,
		duration: logRotateDuration,
		MaxBytes: conf.LogRotateBytes,
		MaxFiles: conf.LogRotateMaxFiles,
	}, nil
}

// setupAgent is used to start the agent and various interfaces
func (c *Command) setupAgent(conf *Config, logger *slog.Logger, logSinks *logging.Sinks, logOutput io.Writer, inmem *metrics.InmemSink) error {
	c.Ui.Output("Starting OpenRonin agent...")

	agent, err := NewAgent(conf, logger, logSinks, logOutput, inmem)
	if err != nil {
		// log the error as well, so it appears at the end
		logger.Error("error starting agent", "error", err)
		c.Ui.Error(fmt.Sprintf("Error starting agent: %s", err))
		return err
	}
	c.agent = agent

	// Setup the HTTP server
	httpServers, err := NewHTTPServers(agent, conf)
	if err != nil {
		agent.Shutdown()
		c.Ui.Error(fmt.Sprintf("Error starting http server: %s", err))
		return err
	}
	c.httpServers = httpServers

	return nil
}

func (c *Command) AutocompleteFlags() complete.Flags {
	return map[string]complete.Predictor{
		"-config":      complete.PredictOr(complete.PredictFiles("*.cue"), complete.PredictFiles("*.json")),
		"-dev":         complete.PredictNothing,
		"-dev-connect": complete.PredictNothing,
		"-t":           complete.PredictAnything,
		"-validate":    complete.PredictNothing,
	}
}

func (c *Command) AutocompleteArgs() complete.Predictor {
	return nil
}

func (c *Command) Run(args []string) int {
	rawUI := c.Ui
	c.Ui = &cli.PrefixedUi{
		OutputPrefix: "==> ",
		InfoPrefix:   "    ",
		ErrorPrefix:  "==> ",
		Ui:           c.Ui,
	}

	// Parse our configs
	c.args = args
	config := c.readConfig()
	if config == nil {
		return 1
	}
	if c.printOnly {
		return printConfig(rawUI, config)
	}

	// reset UI to prevent prefixed json output
	if config.LogJson {
		c.Ui = &cli.BasicUi{
			Reader:      os.Stdin,
			Writer:      os.Stdout,
			ErrorWriter: os.Stderr,
		}
	}

	// Setup the log outputs
	logs, err := setupLoggers(c.Ui, config)
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	c.logLevel = logs.level
	logGate := logs.gate
	logger := logging.New(logs.handler, "agent")

	// Send the messages of the 'log' package to the agent logger. These
	// usually come from external dependencies. Writers that raft and
	// memberlist get go to the same place.
	logOutput := logging.StandardWriter(logger, logging.StdOptions{
		InferLevels:   true,
		WithTimestamp: true,
	})
	log.SetOutput(logOutput)
	log.SetPrefix("")
	log.SetFlags(0)

	// Swap out UI implementation if json logging is enabled
	if config.LogJson {
		c.Ui = &logging.LogUI{Log: logger}
		// Don't buffer json logs because they aren't reordered anyway.
		logGate.Flush()
	}

	// Log config files
	if len(config.Files) > 0 {
		c.Ui.Output(fmt.Sprintf("Loaded configuration from %s", strings.Join(config.Files, ", ")))
	} else {
		c.Ui.Output("No configuration files loaded")
	}

	// Remove MISO_* from the environment before the agent makes a Consul
	// client or starts a task (ADR-0021).
	removedEnv, err := clearMisoEnv()
	if err != nil {
		c.Ui.Error(err.Error())
		return 1
	}
	if len(removedEnv) > 0 {
		logger.Warn("removed OpenMiso variables from the agent environment; set them in the agent files",
			"names", removedEnv)
	}

	// Initialize the telemetry
	inmem, err := c.setupTelemetry(config)
	if err != nil {
		c.Ui.Error(fmt.Sprintf("Error initializing telemetry: %s", err))
		return 1
	}

	// Create the agent
	if err := c.setupAgent(config, logger, logs.sinks, logOutput, inmem); err != nil {
		logGate.Flush()
		return 1
	}

	defer func() {
		c.agent.Shutdown()

		// Shutdown the http server at the end, to ease debugging if
		// the agent takes long to shutdown
		if len(c.httpServers) > 0 {
			for _, srv := range c.httpServers {
				srv.Shutdown()
			}
		}
	}()

	// Join startup nodes if specified
	if err := c.startupJoin(config); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}

	// Compile agent information for output later
	info := make(map[string]string)
	info["version"] = config.Version.VersionNumber()
	info["client"] = strconv.FormatBool(config.Client.Enabled)
	info["log level"] = config.LogLevel
	info["server"] = strconv.FormatBool(config.Server.Enabled)
	info["region"] = fmt.Sprintf("%s (DC: %s)", config.Region, config.Datacenter)
	info["bind addrs"] = c.getBindAddrSynopsis()
	info["advertise addrs"] = c.getAdvertiseAddrSynopsis()
	if config.Server.Enabled {
		serverConfig, err := c.agent.serverConfig()
		if err == nil {
			info["node id"] = serverConfig.NodeID
		}
	}

	// Sort the keys for output
	infoKeys := make([]string, 0, len(info))
	for key := range info {
		infoKeys = append(infoKeys, key)
	}
	sort.Strings(infoKeys)

	// Agent configuration output
	padding := 18
	c.Ui.Output("OpenRonin agent configuration:\n")
	for _, k := range infoKeys {
		c.Ui.Info(fmt.Sprintf(
			"%s%s: %s",
			strings.Repeat(" ", padding-len(k)),
			strings.Title(k),
			info[k]))
	}
	c.Ui.Output("")

	// Output the header that the server has started
	c.Ui.Output("OpenRonin agent started! Log data will stream in below:\n")

	// Enable log streaming
	logGate.Flush()

	// Start retry join process
	if err := c.handleRetryJoin(config); err != nil {
		c.Ui.Error(err.Error())
		return 1
	}

	// Wait for exit
	return c.handleSignals()
}

// handleRetryJoin is used to start retry joining if it is configured.
func (c *Command) handleRetryJoin(config *Config) error {
	c.retryJoinErrCh = make(chan struct{})

	if config.Server.Enabled &&
		config.Server.ServerJoin != nil &&
		len(config.Server.ServerJoin.RetryJoin) != 0 {

		joiner := retryJoiner{
			discover:      newJoinDiscover(),
			errCh:         c.retryJoinErrCh,
			logger:        logging.Named(c.agent.logger, "joiner"),
			serverJoin:    c.agent.server.Join,
			serverEnabled: true,
		}

		if err := joiner.Validate(config); err != nil {
			return err
		}

		go joiner.RetryJoin(config.Server.ServerJoin)
	}

	if config.Client.Enabled &&
		config.Client.ServerJoin != nil &&
		len(config.Client.ServerJoin.RetryJoin) != 0 {
		joiner := retryJoiner{
			discover:      newJoinDiscover(),
			errCh:         c.retryJoinErrCh,
			logger:        logging.Named(c.agent.logger, "joiner"),
			clientJoin:    c.agent.client.SetServers,
			clientEnabled: true,
		}

		if err := joiner.Validate(config); err != nil {
			return err
		}

		go joiner.RetryJoin(config.Client.ServerJoin)
	}

	return nil
}

// handleSignals blocks until we get an exit-causing signal
func (c *Command) handleSignals() int {
	signalCh := make(chan os.Signal, 4)
	signal.Notify(signalCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGPIPE)

	// Wait for a signal
WAIT:
	var sig os.Signal
	select {
	case s := <-signalCh:
		sig = s
	case <-c.ShutdownCh:
		sig = os.Interrupt
	case <-c.retryJoinErrCh:
		return 1
	}

	// Skip any SIGPIPE signal and don't try to log it (See issues #1798, #3554)
	if sig == syscall.SIGPIPE {
		goto WAIT
	}

	c.Ui.Output(fmt.Sprintf("Caught signal: %v", sig))

	// Check if this is a SIGHUP
	if sig == syscall.SIGHUP {
		c.handleReload()
		goto WAIT
	}

	// Check if we should do a graceful leave
	graceful := false
	if sig == os.Interrupt && c.agent.GetConfig().LeaveOnInt {
		graceful = true
	} else if sig == syscall.SIGTERM && c.agent.GetConfig().LeaveOnTerm {
		graceful = true
	}

	// Bail fast if not doing a graceful leave
	if !graceful {
		return 1
	}

	// Attempt a graceful leave
	gracefulCh := make(chan struct{})
	c.Ui.Output("Gracefully shutting down agent...")
	go func() {
		if err := c.agent.Leave(); err != nil {
			c.Ui.Error(fmt.Sprintf("Error: %s", err))
			return
		}
		close(gracefulCh)
	}()

	// Wait for leave or another signal
	select {
	case <-signalCh:
		return 1
	case <-time.After(gracefulTimeout):
		return 1
	case <-gracefulCh:
		return 0
	}
}

// reloadHTTPServer shuts down the existing HTTP server and restarts it. This
// is helpful when reloading the agent configuration.
func (c *Command) reloadHTTPServer() error {
	c.agent.logger.Info("reloading HTTP server with new TLS configuration")

	for _, srv := range c.httpServers {
		srv.Shutdown()
	}

	httpServers, err := NewHTTPServers(c.agent, c.agent.config)
	if err != nil {
		return err
	}
	c.httpServers = httpServers

	return nil
}

// handleReload is invoked when we should reload our configs, e.g. SIGHUP
func (c *Command) handleReload() {
	c.Ui.Output("Reloading configuration...")
	newConf := c.readConfig()
	if newConf == nil {
		c.Ui.Error("Failed to reload configs")
		return
	}

	// Change the log level
	if level, err := logging.ParseLevel(newConf.LogLevel); err == nil {
		c.logLevel.Set(level)
	} else {
		c.Ui.Error(err.Error())

		// Keep the current log level
		newConf.LogLevel = c.agent.GetConfig().LogLevel
	}

	shouldReloadAgent, shouldReloadHTTP := c.agent.ShouldReload(newConf)
	if shouldReloadAgent {
		c.agent.logger.Debug("starting reload of agent config")
		err := c.agent.Reload(newConf)
		if err != nil {
			c.agent.logger.Error("failed to reload the config", "error", err)
			return
		}
	}

	if s := c.agent.Server(); s != nil {
		c.agent.logger.Debug("starting reload of server config")
		sconf, err := convertServerConfig(newConf)
		if err != nil {
			c.agent.logger.Error("failed to convert server config", "error", err)
			return
		}

		// Finalize the config to get the agent objects injected in
		c.agent.finalizeServerConfig(sconf)

		// Reload the config
		if err := s.Reload(sconf); err != nil {
			c.agent.logger.Error("reloading server config failed", "error", err)
			return
		}
	}

	if client := c.agent.Client(); client != nil {
		c.agent.logger.Debug("starting reload of client config")
		clientConfig, err := convertClientConfig(newConf)
		if err != nil {
			c.agent.logger.Error("failed to convert client config", "error", err)
			return
		}

		// Finalize the config to get the agent objects injected in
		if err := c.agent.finalizeClientConfig(clientConfig); err != nil {
			c.agent.logger.Error("failed to finalize client config", "error", err)
			return
		}

		if err := client.Reload(clientConfig); err != nil {
			c.agent.logger.Error("reloading client config failed", "error", err)
			return
		}
	}

	// reload HTTP server after we have reloaded both client and server, in case
	// we error in either of the above cases. For example, reloading the http
	// server to a TLS connection could succeed, while reloading the server's rpc
	// connections could fail.
	if shouldReloadHTTP {
		err := c.reloadHTTPServer()
		if err != nil {
			c.agent.httpLogger.Error("reloading config failed", "error", err)
			return
		}
	}
}

// setupTelemetry is used ot setup the telemetry sub-systems
func (c *Command) setupTelemetry(config *Config) (*metrics.InmemSink, error) {
	/* Setup telemetry
	Aggregate on 10 second intervals for 1 minute. Expose the
	metrics over stderr when there is a SIGUSR1 received.
	*/
	inm := metrics.NewInmemSink(10*time.Second, time.Minute)
	metrics.DefaultInmemSignal(inm)

	var telConfig *Telemetry
	if config.Telemetry == nil {
		telConfig = &Telemetry{}
	} else {
		telConfig = config.Telemetry
	}

	metricsConf := metrics.DefaultConfig("ronin")
	metricsConf.EnableHostname = !telConfig.DisableHostname

	// Prefer the hostname as a label.
	metricsConf.EnableHostnameLabel = !telConfig.DisableHostname

	if telConfig.UseNodeName {
		metricsConf.HostName = config.NodeName
		metricsConf.EnableHostname = true
	}

	allowedPrefixes, blockedPrefixes, err := telConfig.PrefixFilters()
	if err != nil {
		return inm, err
	}

	metricsConf.AllowedPrefixes = allowedPrefixes
	metricsConf.BlockedPrefixes = blockedPrefixes

	if telConfig.FilterDefault != nil {
		metricsConf.FilterDefault = *telConfig.FilterDefault
	}

	// Configure the statsite sink
	var fanout metrics.FanoutSink
	if telConfig.StatsiteAddr != "" {
		sink, err := metrics.NewStatsiteSink(telConfig.StatsiteAddr)
		if err != nil {
			return inm, err
		}
		fanout = append(fanout, sink)
	}

	// Configure the statsd sink
	if telConfig.StatsdAddr != "" {
		sink, err := metrics.NewStatsdSink(telConfig.StatsdAddr)
		if err != nil {
			return inm, err
		}
		fanout = append(fanout, sink)
	}

	// Configure the prometheus sink
	if telConfig.PrometheusMetrics {
		promSink, err := prometheus.NewPrometheusSink()
		if err != nil {
			return inm, err
		}
		fanout = append(fanout, promSink)
	}

	// Configure the datadog sink
	if telConfig.DataDogAddr != "" {
		sink, err := datadog.NewDogStatsdSink(telConfig.DataDogAddr, config.NodeName)
		if err != nil {
			return inm, err
		}
		sink.SetTags(telConfig.DataDogTags)
		fanout = append(fanout, sink)
	}

	// Configure the Circonus sink
	if telConfig.CirconusAPIToken != "" || telConfig.CirconusCheckSubmissionURL != "" {
		cfg := &circonus.Config{}
		cfg.Interval = telConfig.CirconusSubmissionInterval
		cfg.CheckManager.API.TokenKey = telConfig.CirconusAPIToken
		cfg.CheckManager.API.TokenApp = telConfig.CirconusAPIApp
		cfg.CheckManager.API.URL = telConfig.CirconusAPIURL
		cfg.CheckManager.Check.SubmissionURL = telConfig.CirconusCheckSubmissionURL
		cfg.CheckManager.Check.ID = telConfig.CirconusCheckID
		cfg.CheckManager.Check.ForceMetricActivation = telConfig.CirconusCheckForceMetricActivation
		cfg.CheckManager.Check.InstanceID = telConfig.CirconusCheckInstanceID
		cfg.CheckManager.Check.SearchTag = telConfig.CirconusCheckSearchTag
		cfg.CheckManager.Check.Tags = telConfig.CirconusCheckTags
		cfg.CheckManager.Check.DisplayName = telConfig.CirconusCheckDisplayName
		cfg.CheckManager.Broker.ID = telConfig.CirconusBrokerID
		cfg.CheckManager.Broker.SelectTag = telConfig.CirconusBrokerSelectTag

		if cfg.CheckManager.Check.DisplayName == "" {
			cfg.CheckManager.Check.DisplayName = "OpenRonin"
		}

		if cfg.CheckManager.API.TokenApp == "" {
			cfg.CheckManager.API.TokenApp = "ronin"
		}

		if cfg.CheckManager.Check.SearchTag == "" {
			cfg.CheckManager.Check.SearchTag = "service:ronin"
		}

		sink, err := circonus.NewCirconusSink(cfg)
		if err != nil {
			return inm, err
		}
		sink.Start()
		fanout = append(fanout, sink)
	}

	// Initialize the global sink
	if len(fanout) > 0 {
		fanout = append(fanout, inm)
		metrics.NewGlobal(metricsConf, fanout)
	} else {
		metricsConf.EnableHostname = false
		metrics.NewGlobal(metricsConf, inm)
	}

	return inm, nil
}

func (c *Command) startupJoin(config *Config) error {
	// Nothing to do
	if !config.Server.Enabled {
		return nil
	}

	if config.Server.ServerJoin == nil || len(config.Server.ServerJoin.StartJoin) == 0 {
		return nil
	}
	joining := config.Server.ServerJoin.StartJoin

	c.Ui.Output("Joining cluster...")
	n, err := c.agent.server.Join(joining)
	if err != nil {
		return err
	}

	c.Ui.Output(fmt.Sprintf("Join completed. Synced with %d initial agents", n))
	return nil
}

// getBindAddrSynopsis returns a string that describes the addresses the agent
// is bound to.
func (c *Command) getBindAddrSynopsis() string {
	if c == nil || c.agent == nil || c.agent.config == nil || c.agent.config.normalizedAddrs == nil {
		return ""
	}

	b := new(strings.Builder)
	fmt.Fprintf(b, "HTTP: %s", c.agent.config.normalizedAddrs.HTTP)

	if c.agent.server != nil {
		if c.agent.config.normalizedAddrs.RPC != "" {
			fmt.Fprintf(b, "; RPC: %s", c.agent.config.normalizedAddrs.RPC)
		}
		if c.agent.config.normalizedAddrs.Serf != "" {
			fmt.Fprintf(b, "; Serf: %s", c.agent.config.normalizedAddrs.Serf)
		}
	}

	return b.String()
}

// getAdvertiseAddrSynopsis returns a string that describes the addresses the agent
// is advertising.
func (c *Command) getAdvertiseAddrSynopsis() string {
	if c == nil || c.agent == nil || c.agent.config == nil || c.agent.config.AdvertiseAddrs == nil {
		return ""
	}

	b := new(strings.Builder)
	fmt.Fprintf(b, "HTTP: %s", c.agent.config.AdvertiseAddrs.HTTP)

	if c.agent.server != nil {
		if c.agent.config.AdvertiseAddrs.RPC != "" {
			fmt.Fprintf(b, "; RPC: %s", c.agent.config.AdvertiseAddrs.RPC)
		}
		if c.agent.config.AdvertiseAddrs.Serf != "" {
			fmt.Fprintf(b, "; Serf: %s", c.agent.config.AdvertiseAddrs.Serf)
		}
	}

	return b.String()
}

func (c *Command) Synopsis() string {
	return "Runs an OpenRonin agent"
}

// printConfig prints the configuration without the secrets as JSON. The ui
// must not add a prefix, so that the output is valid JSON.
func printConfig(ui cli.Ui, config *Config) int {
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(config.Redacted()); err != nil {
		ui.Error(fmt.Sprintf("Error encoding the configuration: %s", err))
		return 1
	}
	ui.Output(strings.TrimSuffix(out.String(), "\n"))
	return 0
}

func (c *Command) Help() string {
	helpText := `
Usage: ronin agent [options]

  Starts the OpenRonin agent and runs until an interrupt is received.
  The agent can be a client, a server, or both.

  The configuration comes only from CUE or JSON files. A field name in a
  file is the Go name of the field, for example:

    DataDir: "/var/lib/ronin"
    Server: {Enabled: true, BootstrapExpect: 3}

  Two files that give different values to one field are an error. No flag
  and no environment variable changes a setting. A value that a file does
  not give comes from the default configuration.

Options:

  -config=<path>
    A CUE or JSON file, or a directory. In a directory, the agent reads the
    files with the extension .cue or .json in name order. You can give
    this option more than one time.

  -t <key>=<value>
    Sets the value of a field with the attribute @tag(key) in a file. A tag
    that no file declares is an error. You can give this option more than
    one time.

  -dev
    Starts the agent in development mode: a server and a client on
    127.0.0.1, with the data in memory. The files can change the settings
    of development mode.

  -dev-connect
    Starts the agent in development mode with OpenMiso Connect. It needs
    root and an OpenMiso binary in the PATH.

  -validate
    Prints the configuration as JSON, without the secrets, and stops.
`
	return strings.TrimSpace(helpText)
}

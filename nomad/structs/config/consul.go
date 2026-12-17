// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/go-secure-stdlib/listenerutil"
	consul "github.com/infrashift/openmiso/api"
	"github.com/infrashift/openronin/helper/pointer"
)

// ConsulConfig contains the configuration information necessary to
// communicate with a Consul Agent in order to:
//
// - Register services and their checks with Consul
//
//   - Bootstrap this Nomad Client with the list of Nomad Servers registered
//     with Consul
//
//   - Establish how this Nomad Client will resolve Envoy Connect Sidecar
//     images.
//
// Both the Agent and the executor need to be able to import ConsulConfig.
type ConsulConfig struct {
	// ServerServiceName is the name of the service that Nomad uses to register
	// servers with Consul
	ServerServiceName string

	// ServerHTTPCheckName is the name of the health check that Nomad uses
	// to register the server HTTP health check with Consul
	ServerHTTPCheckName string

	// ServerSerfCheckName is the name of the health check that Nomad uses
	// to register the server Serf health check with Consul
	ServerSerfCheckName string

	// ServerRPCCheckName is the name of the health check that Nomad uses
	// to register the server RPC health check with Consul
	ServerRPCCheckName string

	// ClientServiceName is the name of the service that Nomad uses to register
	// clients with Consul
	ClientServiceName string

	// ClientHTTPCheckName is the name of the health check that Nomad uses
	// to register the client HTTP health check with Consul
	ClientHTTPCheckName string

	// Tags are optional service tags that get registered with the service
	// in Consul
	Tags []string

	// AutoAdvertise determines if this Nomad Agent will advertise its
	// services via Consul.  When true, Nomad Agent will register
	// services with Consul.
	AutoAdvertise *bool

	// ChecksUseAdvertise specifies that Consul checks should use advertise
	// address instead of bind address
	ChecksUseAdvertise *bool

	// Addr is the HTTP endpoint address of the local Consul agent
	//
	// Uses Consul's default and env var.
	Addr string

	// GRPCAddr is the gRPC endpoint address of the local Consul agent
	GRPCAddr string

	// Timeout is used by Consul HTTP Client
	Timeout time.Duration

	// Token is used to provide a per-request ACL token. This options overrides
	// the agent's default token
	Token string

	// TokenFile is the path of a file that holds the token. The agent reads
	// it at start and at each reload, and sets Token (ADR-0021).
	TokenFile string

	// AllowUnauthenticated allows users to submit jobs requiring Consul
	// Service Identity tokens without providing a Consul token proving they
	// have access to such policies.
	AllowUnauthenticated *bool

	// Auth is the information to use for http access to Consul agent
	Auth string

	// EnableSSL sets the transport scheme to talk to the Consul agent as https
	//
	// Uses Consul's default and env var.
	EnableSSL *bool

	// ShareSSL enables Consul Connect Native applications to use the TLS
	// configuration of the Nomad Client for establishing connections to Consul.
	//
	// Does not include sharing of ACL tokens.
	ShareSSL *bool

	// VerifySSL enables or disables SSL verification when the transport scheme
	// for the consul api client is https
	//
	// Uses Consul's default and env var.
	VerifySSL *bool

	// GRPCCAFile is the path to the ca certificate used for Consul gRPC communication.
	//
	// Uses Consul's default and env var.
	GRPCCAFile string

	// CAFile is the path to the ca certificate used for Consul communication.
	//
	// Uses Consul's default and env var.
	CAFile string

	// CertFile is the path to the certificate for Consul communication
	CertFile string

	// KeyFile is the path to the private key for Consul communication
	KeyFile string

	// ServerAutoJoin enables Nomad servers to find peers by querying Consul and
	// joining them
	ServerAutoJoin *bool

	// ClientAutoJoin enables Nomad servers to find addresses of Nomad servers
	// and register with them
	ClientAutoJoin *bool

	// Namespace sets the Consul namespace used for all calls against the
	// Consul API. If this is unset, then Nomad does not specify a consul namespace.
	Namespace string

	// DefaultIdentity is the audience and the TTL of the identity
	// miso_default. The servers add this identity to each Connect task
	// (ADR-0046).
	DefaultIdentity *MisoIdentityConfig

	// JWTAuthMethod is the name of the jwt auth method in OpenMiso. A client
	// logs in to it for a Connect task. The default is
	// DefaultMisoJWTAuthMethod.
	JWTAuthMethod string
}

// consulAPIBase returns the defaults of the OpenMiso API client. The client does
// not read the MISO_* environment variables: the agent takes its settings only
// from its files (ADR-0021).
func consulAPIBase() *consul.Config {
	base := consul.NewConfig()
	base.Address = "localhost:8500"
	return base
}

// DefaultConsulConfig returns the defaults of the agent `Consul`
// configuration. It does not read the MISO_* environment variables.
func DefaultConsulConfig() *ConsulConfig {
	def := consulAPIBase()
	return &ConsulConfig{
		ServerServiceName:    "ronin",
		ServerHTTPCheckName:  "OpenRonin Server HTTP Check",
		ServerSerfCheckName:  "OpenRonin Server Serf Check",
		ServerRPCCheckName:   "OpenRonin Server RPC Check",
		ClientServiceName:    "ronin-client",
		ClientHTTPCheckName:  "OpenRonin Client HTTP Check",
		AutoAdvertise:        pointer.Of(true),
		ChecksUseAdvertise:   pointer.Of(false),
		ServerAutoJoin:       pointer.Of(true),
		ClientAutoJoin:       pointer.Of(true),
		AllowUnauthenticated: pointer.Of(true),
		Timeout:              5 * time.Second,

		// From Consul api package defaults
		Addr:      def.Address,
		EnableSSL: pointer.Of(def.Scheme == "https"),
		VerifySSL: pointer.Of(!def.TLSConfig.InsecureSkipVerify),
		CAFile:    def.TLSConfig.CAFile,
		Namespace: def.Namespace,
	}
}

// AllowsUnauthenticated returns whether the config allows unauthenticated
// creation of Consul Service Identity tokens for Consul Connect enabled Tasks.
//
// If allow_unauthenticated is false, the operator must provide a token on
// job submission (i.e. -miso-token or $MISO_HTTP_TOKEN).
func (c *ConsulConfig) AllowsUnauthenticated() bool {
	return c.AllowUnauthenticated != nil && *c.AllowUnauthenticated
}

// ApiConfig returns a usable Consul config that can be passed directly to
// hashicorp/consul/api.  NOTE: datacenter is not set
func (c *ConsulConfig) ApiConfig() (*consul.Config, error) {
	config := consulAPIBase()
	if c.Addr != "" {
		ipStr, err := listenerutil.ParseSingleIPTemplate(c.Addr)
		if err != nil {
			return nil, fmt.Errorf("unable to parse address template %q: %v", c.Addr, err)
		}
		config.Address = ipStr
	}
	if c.Token != "" {
		config.Token = c.Token
	}
	if c.Timeout != 0 {
		// Create a custom Client to set the timeout
		if config.HttpClient == nil {
			config.HttpClient = &http.Client{}
		}
		config.HttpClient.Timeout = c.Timeout
		config.HttpClient.Transport = config.Transport
	}
	if c.Auth != "" {
		var username, password string
		if strings.Contains(c.Auth, ":") {
			split := strings.SplitN(c.Auth, ":", 2)
			username = split[0]
			password = split[1]
		} else {
			username = c.Auth
		}

		config.HttpAuth = &consul.HttpBasicAuth{
			Username: username,
			Password: password,
		}
	}
	if c.EnableSSL != nil && *c.EnableSSL {
		config.Scheme = "https"
		config.TLSConfig = consul.TLSConfig{
			Address:  config.Address,
			CAFile:   c.CAFile,
			CertFile: c.CertFile,
			KeyFile:  c.KeyFile,
		}
		if c.VerifySSL != nil {
			config.TLSConfig.InsecureSkipVerify = !*c.VerifySSL
		}
		tlsConfig, err := consul.SetupTLSConfig(&config.TLSConfig)
		if err != nil {
			return nil, err
		}
		config.Transport.TLSClientConfig = tlsConfig
	}
	if c.Namespace != "" {
		config.Namespace = c.Namespace
	}
	return config, nil
}

// Copy returns a copy of this Consul config.
func (c *ConsulConfig) Copy() *ConsulConfig {
	if c == nil {
		return nil
	}

	nc := new(ConsulConfig)
	*nc = *c

	// Copy the bools
	if nc.AutoAdvertise != nil {
		nc.AutoAdvertise = pointer.Of(*nc.AutoAdvertise)
	}
	if nc.ChecksUseAdvertise != nil {
		nc.ChecksUseAdvertise = pointer.Of(*nc.ChecksUseAdvertise)
	}
	if nc.EnableSSL != nil {
		nc.EnableSSL = pointer.Of(*nc.EnableSSL)
	}
	if nc.VerifySSL != nil {
		nc.VerifySSL = pointer.Of(*nc.VerifySSL)
	}
	if nc.ShareSSL != nil {
		nc.ShareSSL = pointer.Of(*nc.ShareSSL)
	}
	if nc.ServerAutoJoin != nil {
		nc.ServerAutoJoin = pointer.Of(*nc.ServerAutoJoin)
	}
	if nc.ClientAutoJoin != nil {
		nc.ClientAutoJoin = pointer.Of(*nc.ClientAutoJoin)
	}
	if nc.AllowUnauthenticated != nil {
		nc.AllowUnauthenticated = pointer.Of(*nc.AllowUnauthenticated)
	}
	nc.DefaultIdentity = c.DefaultIdentity.Copy()

	return nc
}

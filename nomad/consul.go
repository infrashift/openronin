// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package nomad

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/hashicorp/go-metrics"
	"github.com/infrashift/openmiso/api"
	misologin "github.com/infrashift/openronin/client/consul"
	"github.com/infrashift/openronin/command/agent/consul"
	"github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"golang.org/x/time/rate"
)

// metricMiso is the second part of the name of each OpenMiso metric.
const metricMiso = "miso"

const (
	// configEntriesRequestRateLimit is the maximum number of requests per second
	// Nomad will make against Consul for operations on global Configuration Entry
	// objects.
	configEntriesRequestRateLimit rate.Limit = 10
)

// ConsulConfigsAPI writes the configuration entries of the gateways of a job
// in OpenMiso.
//
// Nomad will only perform write operations on Consul Ingress/Terminating Gateway
// Configuration Entries. Removing the entries is not yet safe, given that multiple
// Nomad clusters may be writing to the same config entries, which are global in
// the Consul scope. There was a Meta field introduced which Nomad can leverage
// in the future, when Consul no longer supports versions that do not contain the
// field. The Meta field would be used to track which Nomad "owns" the CE.
// https://github.com/hashicorp/nomad/issues/8971
type ConsulConfigsAPI interface {
	// SetGatewayCE writes the configuration entry of the gateway gw of the
	// job in OpenMiso. It overwrites the previous entry. With a gateway
	// login, it writes the entry with the token of the identity of the
	// gateway (ADR-0052).
	SetGatewayCE(ctx context.Context, job *structs.Job, gw *structs.GatewayConfigEntry) error

	// Stop is used to stop additional creations of Configuration Entries. Intended to
	// be used on Nomad Server shutdown.
	Stop()
}

// GatewayLogin is how a server logs in to OpenMiso to write the
// configuration entry of a gateway (ADR-0052). The agent token of the server
// does not need mesh:write. The binding rules of the auth method decide which
// jobs can write gateway entries.
type GatewayLogin struct {
	// Login logs in to the gateway auth method.
	Login misologin.LoginAPI

	// Signer signs the claims of the identity of a gateway.
	Signer ClaimsSigner

	// Identity is the audience and the TTL of the identity.
	Identity *config.MisoIdentityConfig

	// Method is the name of the auth method. The errors show it.
	Method string
}

// ClaimsSigner signs identity claims and returns the JWT and the ID of the
// key. The Encrypter of the server is a ClaimsSigner.
type ClaimsSigner interface {
	SignClaims(claims *structs.IdentityClaims) (string, string, error)
}

// The keys of the metadata of a gateway login. OpenMiso writes them in the
// description of the token.
const (
	gatewayMetaNamespace = "namespace"
	gatewayMetaJob       = "job"
	gatewayMetaGateway   = "gateway"
)

// gatewayLogoutTimeout is the maximum time of the logout of a gateway token.
// The logout has its own context, so it also runs when the request stops.
const gatewayLogoutTimeout = 10 * time.Second

type consulConfigsAPI struct {
	// configsClient is the API subset of the real Consul client we need for
	// managing Configuration Entries.
	configsClient consul.ConfigAPI

	// login logs in for each entry. Nil means that OpenMiso has no ACLs:
	// then the server writes with the token of its OpenMiso client.
	login *GatewayLogin

	// limiter is used to rate limit requests to Consul
	limiter *rate.Limiter

	// logger is used to log messages
	logger *slog.Logger

	// lock protects the stopped flag, which prevents use of the consul configs API
	// client after shutdown.
	lock    sync.Mutex
	stopped bool
}

// NewConsulConfigsAPI returns the Consul configuration entry API of the
// server. It limits the rate of requests to Consul. With a login, it writes
// each entry with the token of the identity of the gateway (ADR-0052).
func NewConsulConfigsAPI(configsClient consul.ConfigAPI, login *GatewayLogin, logger *slog.Logger) *consulConfigsAPI {
	return &consulConfigsAPI{
		configsClient: configsClient,
		login:         login,
		limiter:       rate.NewLimiter(configEntriesRequestRateLimit, int(configEntriesRequestRateLimit)),
		logger:        logger,
	}
}

func (c *consulConfigsAPI) Stop() {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.stopped = true
}

func (c *consulConfigsAPI) SetGatewayCE(ctx context.Context, job *structs.Job, gw *structs.GatewayConfigEntry) error {
	assert.That(job != nil && gw != nil, "a gateway entry needs the job and the gateway")
	assert.That(gw.Service != "", "a gateway entry needs the name of the service")
	assert.That((gw.Ingress == nil) != (gw.Terminating == nil), "a gateway entry has exactly one kind")

	var entry api.ConfigEntry
	if gw.Ingress != nil {
		entry = convertIngressCE(gw.Namespace, gw.Service, gw.Ingress)
	} else {
		entry = convertTerminatingCE(gw.Namespace, gw.Service, gw.Terminating)
	}
	if err := c.setCE(ctx, job, gw, entry); err != nil {
		namespace := gw.Namespace
		if namespace == "" {
			namespace = structs.DefaultNamespace
		}
		return fmt.Errorf("failed to write the %s config entry %q in the OpenMiso namespace %q: %w",
			gw.Kind(), gw.Service, namespace, err)
	}
	return nil
}

// setCE will set the Configuration Entry of any type Consul supports.
func (c *consulConfigsAPI) setCE(ctx context.Context, job *structs.Job, gw *structs.GatewayConfigEntry, entry api.ConfigEntry) error {
	defer metrics.MeasureSince([]string{fsmMetricRoot, metricMiso, "create_config_entry"}, time.Now())

	// make sure the background deletion goroutine has not been stopped
	c.lock.Lock()
	stopped := c.stopped
	c.lock.Unlock()

	if stopped {
		return errors.New("client stopped and may not longer create config entries")
	}

	// ensure we are under our wait limit
	if err := c.limiter.Wait(ctx); err != nil {
		return err
	}

	opts := &api.WriteOptions{Namespace: entry.GetNamespace()}
	if c.login != nil {
		secret, err := c.loginGateway(ctx, job, gw)
		if err != nil {
			return err
		}
		defer c.logoutGateway(ctx, secret, gw)
		opts.Token = secret
	}
	_, _, err := c.configsClient.Set(entry, opts.WithContext(ctx))
	return err
}

// loginGateway logs in to the gateway auth method with the identity of the
// gateway, and returns the secret of the token (ADR-0052).
func (c *consulConfigsAPI) loginGateway(ctx context.Context, job *structs.Job, gw *structs.GatewayConfigEntry) (string, error) {
	wi := &structs.WorkloadIdentity{
		Name:     structs.WorkloadIdentityMisoGatewayName,
		Audience: c.login.Identity.Audience,
		TTL:      c.login.Identity.TTL,
	}
	jwt, _, err := c.login.Signer.SignClaims(job.ToGatewayIdentityClaims(gw, wi, time.Now()))
	if err != nil {
		return "", fmt.Errorf("failed to sign the identity of the gateway: %w", err)
	}
	meta := map[string]string{gatewayMetaNamespace: job.Namespace, gatewayMetaJob: job.ID, gatewayMetaGateway: gw.Service}
	token, err := c.login.Login.Login(ctx, jwt, meta)
	if err == nil {
		return token.SecretID, nil
	}
	if structs.IsRecoverable(err) {
		return "", err
	}
	return "", fmt.Errorf("%w; a binding rule of the auth method %q must give the jobs of the namespace %q a role with mesh:write (ADR-0052)",
		err, c.login.Method, job.Namespace)
}

// logoutGateway logs out the token of a gateway. A failure only makes a
// warning: the MaxTokenTTL of the auth method limits the life of the token.
// The logout does not stop when ctx stops.
func (c *consulConfigsAPI) logoutGateway(ctx context.Context, secret string, gw *structs.GatewayConfigEntry) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayLogoutTimeout)
	defer cancel()
	if err := c.login.Login.Logout(ctx, secret); err != nil {
		c.logger.Warn("failed to log out the OpenMiso token of a gateway entry", "gateway", gw.Service, "error", err)
	}
}

func convertIngressCE(namespace, service string, entry *structs.ConsulIngressConfigEntry) api.ConfigEntry {
	var listeners []api.IngressListener = nil
	for _, listener := range entry.Listeners {
		var services []api.IngressService = nil
		for _, s := range listener.Services {
			services = append(services, api.IngressService{
				Name:  s.Name,
				Hosts: slices.Clone(s.Hosts),
			})
		}
		listeners = append(listeners, api.IngressListener{
			Port:     listener.Port,
			Protocol: listener.Protocol,
			Services: services,
		})
	}

	tls := api.GatewayTLSConfig{}
	if entry.TLS != nil {
		tls.Enabled = entry.TLS.Enabled
		tls.TLSMinVersion = entry.TLS.TLSMinVersion
		tls.TLSMaxVersion = entry.TLS.TLSMaxVersion
		tls.CipherSuites = slices.Clone(entry.TLS.CipherSuites)
	}

	return &api.IngressGatewayConfigEntry{
		Namespace: namespace,
		Kind:      api.IngressGateway,
		Name:      service,
		TLS:       tls,
		Listeners: listeners,
	}
}

func convertTerminatingCE(namespace, service string, entry *structs.ConsulTerminatingConfigEntry) api.ConfigEntry {
	var linked []api.LinkedService = nil
	for _, s := range entry.Services {
		linked = append(linked, api.LinkedService{
			Name:     s.Name,
			CAFile:   s.CAFile,
			CertFile: s.CertFile,
			KeyFile:  s.KeyFile,
			SNI:      s.SNI,
		})
	}
	return &api.TerminatingGatewayConfigEntry{
		Namespace: namespace,
		Kind:      api.TerminatingGateway,
		Name:      service,
		Services:  linked,
	}
}

// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package config

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"testing"

	sockaddr "github.com/hashicorp/go-sockaddr"
	consulapi "github.com/infrashift/openmiso/api"
	"github.com/infrashift/openronin/ci"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if os.Getenv("RONIN_ENV_TEST") != "1" {
		os.Exit(m.Run())
	}

	// Encode the default config as json to stdout for testing env var
	// handling.
	if err := json.NewEncoder(os.Stdout).Encode(DefaultConsulConfig()); err != nil {
		fmt.Fprintf(os.Stderr, "error encoding config: %v", err)
		os.Exit(2)
	}

	os.Exit(0)
}

// TestConsulConfig_Defaults checks that the defaults, without the address, are
// the defaults of the OpenMiso API client.
func TestConsulConfig_Defaults(t *testing.T) {
	ci.Parallel(t)

	nomadDef := DefaultConsulConfig()
	consulDef := consulapi.NewConfig()

	require.Equal(t, "localhost:8500", nomadDef.Addr)
	require.Equal(t, consulDef.Scheme == "https", *nomadDef.EnableSSL)
	require.Equal(t, !consulDef.TLSConfig.InsecureSkipVerify, *nomadDef.VerifySSL)
	require.Equal(t, consulDef.TLSConfig.CAFile, nomadDef.CAFile)
}

// TestConsulConfig_Exec asserts Consul defaults use env vars when they are
// set by forking a subprocess.
// TestConsulConfig_Exec runs the defaults in a new process with the MISO_*
// environment, and checks that the environment has no effect (ADR-0021).
func TestConsulConfig_Exec(t *testing.T) {
	ci.Parallel(t)

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("error finding test binary: %v", err)
	}

	cmd := exec.Command(self)
	cmd.Env = []string{
		"RONIN_ENV_TEST=1",
		"MISO_CACERT=cacert",
		"MISO_HTTP_ADDR=addr",
		"MISO_HTTP_SSL=1",
		"MISO_HTTP_SSL_VERIFY=0",
	}

	out, err := cmd.Output()
	if err != nil {
		if eerr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("exit error code %d; output:\n%s", eerr.ExitCode(), string(eerr.Stderr))
		}
		t.Fatalf("error running command %q: %v", self, err)
	}

	conf := ConsulConfig{}
	require.NoError(t, json.Unmarshal(out, &conf))
	assert.Empty(t, conf.CAFile)
	assert.Equal(t, "localhost:8500", conf.Addr)
	require.NotNil(t, conf.EnableSSL)
	assert.False(t, *conf.EnableSSL)
	require.NotNil(t, conf.VerifySSL)
	assert.True(t, *conf.VerifySSL)
}

func TestConsulConfig_IpTemplateParse(t *testing.T) {
	ci.Parallel(t)

	privateIp, err := sockaddr.GetPrivateIP()
	require.NoError(t, err)

	testCases := []struct {
		name        string
		tmpl        string
		expectedOut string
		expectErr   bool
	}{
		{name: "string address keeps working", tmpl: "10.0.1.0:8500", expectedOut: "10.0.1.0:8500", expectErr: false},
		{name: "single ip sock-addr template", tmpl: "{{ GetPrivateIP }}:8500", expectedOut: privateIp + ":8500", expectErr: false},
		{name: "multi ip sock-addr template", tmpl: "10.0.1.0 10.0.1.1:8500", expectedOut: "", expectErr: true},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			ci.Parallel(t)
			conf := ConsulConfig{
				Addr: tc.tmpl,
			}
			out, err := conf.ApiConfig()

			if tc.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expectedOut, out.Address)
		})
	}
}

// TestConsulConfig_NoEnvironment checks that the MISO_* environment does not
// change the defaults or the API configuration of the agent (ADR-0021). The
// test sets the environment, so it cannot run in parallel.
func TestConsulConfig_NoEnvironment(t *testing.T) {
	t.Setenv("MISO_HTTP_ADDR", "https://10.9.9.9:8501")
	t.Setenv("MISO_HTTP_SSL", "true")
	t.Setenv("MISO_HTTP_SSL_VERIFY", "false")
	t.Setenv("MISO_CACERT", "/env/ca.pem")
	t.Setenv("MISO_NAMESPACE", "env-ns")
	t.Setenv("MISO_HTTP_TOKEN", "env-token")

	def := DefaultConsulConfig()
	require.Equal(t, "localhost:8500", def.Addr)
	require.False(t, *def.EnableSSL)
	require.True(t, *def.VerifySSL)
	require.Empty(t, def.CAFile)
	require.Empty(t, def.Namespace)

	api, err := def.ApiConfig()
	require.NoError(t, err)
	require.Equal(t, "localhost:8500", api.Address)
	require.Equal(t, "http", api.Scheme)
	require.Empty(t, api.Token)
	require.Empty(t, api.Namespace)
	require.Empty(t, api.TLSConfig.CAFile)
}

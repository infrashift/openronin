// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrashift/openronin/ci"
	"github.com/infrashift/openronin/helper/pointer"
	"github.com/infrashift/openronin/helper/testlog"
	"github.com/infrashift/openronin/nomad/mock"
	"github.com/infrashift/openronin/nomad/structs"
	"github.com/infrashift/openronin/nomad/structs/config"
	"github.com/shoenig/test/must"
)

// readAuditLog returns the events of an audit log file.
func readAuditLog(t *testing.T, path string) []*auditEvent {
	t.Helper()
	f, err := os.Open(filepath.Clean(path))
	must.NoError(t, err)
	defer func() { must.NoError(t, f.Close()) }()
	var events []*auditEvent
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ev := new(auditEvent)
		must.NoError(t, json.Unmarshal(sc.Bytes(), ev), must.Sprint(sc.Text()))
		events = append(events, ev)
	}
	must.NoError(t, sc.Err())
	return events
}

func testAuditConfig(path, delivery string, filters ...*config.AuditFilter) *config.AuditConfig {
	return &config.AuditConfig{
		Enabled: pointer.Of(true),
		Sinks:   []*config.AuditSink{{Name: "s", Path: path, DeliveryGuarantee: delivery}},
		Filters: filters,
	}
}

func testAuditEvent(method, path string) *auditEvent {
	req := httptest.NewRequestWithContext(context.Background(), method, path+"?namespace=web", http.NoBody)
	req.RemoteAddr = "192.0.2.7:4321"
	req.Header.Set("User-Agent", "audit-test")
	return newAuditEvent(req, &auditAuth{AccessorID: "a1", Name: "ops"})
}

// TestAuditLog_Events checks the JSON lines, the file mode and the two
// stages of one request (ADR-0041).
func TestAuditLog_Events(t *testing.T) {
	ci.Parallel(t)

	path := filepath.Join(t.TempDir(), "audit", "audit.log")
	l := newAuditLog(testlog.Logger(t))
	must.False(t, l.Enabled())
	must.NoError(t, l.apply(testAuditConfig(path, ""), ""))
	t.Cleanup(func() { must.NoError(t, l.shutdown()) })
	must.True(t, l.Enabled())
	must.True(t, l.DeliveryEnforced())

	info, err := os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o600), info.Mode().Perm())

	ev := testAuditEvent(http.MethodPost, "/v1/jobs")
	must.NoError(t, l.Event(t.Context(), auditEventType, ev))
	must.NoError(t, l.Event(t.Context(), auditEventType, ev.completed(http.StatusForbidden)))
	must.Error(t, l.Event(t.Context(), "other", ev))
	must.Error(t, l.Event(t.Context(), auditEventType, "text"))

	events := readAuditLog(t, path)
	must.Len(t, 2, events)
	recv, done := events[0], events[1]
	must.Eq(t, config.AuditStageReceived, recv.Stage)
	must.Eq(t, config.AuditStageComplete, done.Stage)
	must.Eq(t, recv.Request.ID, done.Request.ID)
	must.NotEq(t, recv.ID, done.ID)
	must.Eq(t, "POST", recv.Request.Operation)
	must.Eq(t, "/v1/jobs", recv.Request.Endpoint)
	must.Eq(t, "web", recv.Request.Namespace)
	must.Eq(t, "192.0.2.7:4321", recv.Request.RemoteAddress)
	must.Eq(t, "audit-test", recv.Request.UserAgent)
	must.Eq(t, "a1", recv.Auth.AccessorID)
	must.Nil(t, recv.Response)
	must.Eq(t, http.StatusForbidden, done.Response.StatusCode)
	must.Eq(t, auditEventVersion, done.Version)

	// Reopen closes the file. The next event makes a new file.
	must.NoError(t, os.Rename(path, path+".old"))
	must.NoError(t, l.Reopen())
	must.NoError(t, l.Event(t.Context(), auditEventType, ev))
	must.Len(t, 1, readAuditLog(t, path))

	// An apply that is off stops the events.
	must.NoError(t, l.apply(&config.AuditConfig{}, ""))
	must.False(t, l.Enabled())
	must.NoError(t, l.Event(t.Context(), auditEventType, ev))
	must.Len(t, 1, readAuditLog(t, path))

	// A bad configuration does not change the audit log.
	must.Error(t, l.apply(testAuditConfig("audit.log", ""), ""))
	must.False(t, l.Enabled())
}

// TestAuditLog_Filters checks that a filter removes the events that match
// each of its lists.
func TestAuditLog_Filters(t *testing.T) {
	ci.Parallel(t)

	path := filepath.Join(t.TempDir(), "audit.log")
	l := newAuditLog(testlog.Logger(t))
	must.NoError(t, l.apply(testAuditConfig(path, "",
		&config.AuditFilter{Name: "metrics", Endpoints: []string{"/v1/metrics"}},
		&config.AuditFilter{
			Name: "reads", Endpoints: []string{"/v1/agent/*"},
			Stages: []string{config.AuditStageReceived}, Operations: []string{http.MethodGet},
		},
	), ""))
	t.Cleanup(func() { must.NoError(t, l.shutdown()) })

	write := func(method, endpoint string, complete bool) {
		ev := testAuditEvent(method, endpoint)
		if complete {
			ev = ev.completed(http.StatusOK)
		}
		must.NoError(t, l.Event(t.Context(), auditEventType, ev))
	}
	write(http.MethodGet, "/v1/metrics", false)       // removed by "metrics"
	write(http.MethodPut, "/v1/metrics", true)        // removed by "metrics"
	write(http.MethodGet, "/v1/agent/self", false)    // removed by "reads"
	write(http.MethodGet, "/v1/agent/self", true)     // kept: other stage
	write(http.MethodPut, "/v1/agent/join", false)    // kept: other operation
	write(http.MethodGet, "/v1/agents", false)        // kept: other path
	write(http.MethodGet, "/v1/metrics/extra", false) // kept: not equal
	events := readAuditLog(t, path)
	must.Len(t, 4, events)
	must.Eq(t, "/v1/agent/self", events[0].Request.Endpoint)
	must.Eq(t, config.AuditStageComplete, events[0].Stage)
	must.Eq(t, "/v1/metrics/extra", events[3].Request.Endpoint)
}

// TestAuditLog_Delivery checks the delivery guarantees: an "enforced" sink
// returns the error, and a "best-effort" sink does not.
func TestAuditLog_Delivery(t *testing.T) {
	ci.Parallel(t)

	for _, delivery := range []string{config.AuditDeliveryEnforced, config.AuditDeliveryBestEffort} {
		t.Run(delivery, func(t *testing.T) {
			dir := t.TempDir()
			l := newAuditLog(testlog.Logger(t))
			must.NoError(t, l.apply(testAuditConfig(filepath.Join(dir, "audit.log"), delivery), ""))
			t.Cleanup(func() { must.NoError(t, l.shutdown()) })

			// A closed file makes the next write fail.
			f := l.sinks[0].file
			must.NoError(t, f.FileInfo.Close())
			err := l.Event(t.Context(), auditEventType, testAuditEvent(http.MethodGet, "/v1/jobs"))
			if delivery == config.AuditDeliveryEnforced {
				must.ErrorContains(t, err, `sink "s"`)
				return
			}
			must.NoError(t, err)
		})
	}
}

// TestAuditLog_SetEnabled checks that SetEnabled has no effect without
// sinks.
func TestAuditLog_SetEnabled(t *testing.T) {
	ci.Parallel(t)

	l := newAuditLog(testlog.Logger(t))
	l.SetEnabled(true)
	must.False(t, l.Enabled())
	must.False(t, l.DeliveryEnforced())
	must.NoError(t, l.Reopen())

	path := filepath.Join(t.TempDir(), "audit.log")
	must.NoError(t, l.apply(testAuditConfig(path, config.AuditDeliveryBestEffort), ""))
	t.Cleanup(func() { must.NoError(t, l.shutdown()) })
	must.False(t, l.DeliveryEnforced())
	l.SetEnabled(false)
	must.False(t, l.Enabled())
	l.SetEnabled(true)
	must.True(t, l.Enabled())
	must.False(t, strings.Contains(path, "\n"))
}

// TestAuditAuth_Identity checks the auth part of each kind of identity. It
// never has the secret ID.
func TestAuditAuth_Identity(t *testing.T) {
	ci.Parallel(t)

	acl := mock.ACLToken()
	acl.Roles = []*structs.ACLTokenRoleLink{{ID: "r1", Name: "dev"}}
	a := auditAuthOfIdentity(&structs.AuthenticatedIdentity{ACLToken: acl}, nil)
	must.Eq(t, acl.AccessorID, a.AccessorID)
	must.Eq(t, acl.Name, a.Name)
	must.Eq(t, acl.Type, a.TokenType)
	must.Eq(t, acl.Policies, a.Policies)
	must.Eq(t, []string{"dev"}, a.Roles)
	line, err := json.Marshal(a)
	must.NoError(t, err)
	must.StrNotContains(t, string(line), acl.SecretID)

	claims := &structs.IdentityClaims{Namespace: "web", JobID: "api", AllocationID: "a1", TaskName: "app"}
	a = auditAuthOfIdentity(&structs.AuthenticatedIdentity{Claims: claims}, nil)
	must.Eq(t, &auditClaims{Namespace: "web", JobID: "api", AllocationID: "a1", Task: "app"}, a.Claims)

	must.Eq(t, auditUnresolved, auditAuthOfIdentity(nil, structs.ErrTokenNotFound).Error)
	must.Nil(t, auditAuthOfIdentity(nil, nil))
	must.Nil(t, auditAuthOfToken(nil))
	must.Nil(t, auditAuthOfClaims(nil))

	must.True(t, isJWT("aaa.bbb.ccc"))
	must.False(t, isJWT("8f0b1d0e-5d5c-4b52-9a51-1c3b6a2b0c11"))
}

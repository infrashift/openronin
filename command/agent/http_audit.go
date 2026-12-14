// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"net/http"

	"github.com/infrashift/openronin/nomad"
)

// auditWriteFailed is the message to the caller when an "enforced" sink
// fails. The agent log has the cause.
const auditWriteFailed = "the agent cannot write the audit log"

// auditHandler wraps the passed handlerFn. It writes the received event
// before the handler runs, and the complete event after it (ADR-0041).
func (s *HTTPServer) auditHandler(h handlerFn) handlerFn {
	return func(resp http.ResponseWriter, req *http.Request) (any, error) {
		ev, err := s.auditReceived(req)
		if err != nil {
			return nil, err
		}
		obj, herr := h(resp, req)
		if err := s.auditComplete(req, ev, auditStatusOf(herr)); err != nil {
			return nil, err
		}
		return obj, herr
	}
}

// auditNonJSONHandler wraps the passed handlerByteFn like auditHandler.
func (s *HTTPServer) auditNonJSONHandler(h handlerByteFn) handlerByteFn {
	return func(resp http.ResponseWriter, req *http.Request) ([]byte, error) {
		ev, err := s.auditReceived(req)
		if err != nil {
			return nil, err
		}
		obj, herr := h(resp, req)
		if err := s.auditComplete(req, ev, auditStatusOf(herr)); err != nil {
			return nil, err
		}
		return obj, herr
	}
}

// auditHTTPHandler wraps the passed http.Handler like auditHandler. The
// response is already sent when the complete event fails, so the failure
// goes only to the agent log.
func (s *HTTPServer) auditHTTPHandler(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ev, err := s.auditReceived(req)
		if err != nil {
			http.Error(w, auditWriteFailed, http.StatusInternalServerError)
			return
		}
		rec := &auditStatusWriter{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(rec, req)
		if err := s.auditComplete(req, ev, rec.status); err != nil {
			s.logger.Error("audit log write failed after the response", "error", err)
		}
	})
}

// auditReceived writes the received event of a request. It returns nil and
// no error when the audit log is off.
func (s *HTTPServer) auditReceived(req *http.Request) (*auditEvent, error) {
	if s.eventAuditor == nil || !s.eventAuditor.Enabled() {
		return nil, nil
	}
	ev := newAuditEvent(req, s.auditAuth(req))
	if err := s.eventAuditor.Event(req.Context(), auditEventType, ev); err != nil {
		s.logger.Error("audit log write failed", "stage", ev.Stage, "request_id", ev.Request.ID, "error", err)
		return nil, CodedError(http.StatusInternalServerError, auditWriteFailed)
	}
	return ev, nil
}

// auditComplete writes the complete event of a request.
func (s *HTTPServer) auditComplete(req *http.Request, ev *auditEvent, status int) error {
	if ev == nil {
		return nil
	}
	done := ev.completed(status)
	// The complete event must go to the log also when the caller went away.
	ctx := context.WithoutCancel(req.Context())
	if err := s.eventAuditor.Event(ctx, auditEventType, done); err != nil {
		s.logger.Error("audit log write failed", "stage", done.Stage, "request_id", done.Request.ID, "error", err)
		return CodedError(http.StatusInternalServerError, auditWriteFailed)
	}
	return nil
}

// auditAuth names the caller of a request. A server agent resolves the token
// from its state; a client agent uses its cache. It returns nil when ACLs
// are off.
func (s *HTTPServer) auditAuth(req *http.Request) *auditAuth {
	if conf := s.agent.GetConfig(); conf == nil || conf.ACL == nil || !conf.ACL.Enabled {
		return nil
	}
	var secret string
	s.parseToken(req, &secret)
	if srv := s.agent.Server(); srv != nil {
		return auditAuthOnServer(srv, secret)
	}
	if c := s.agent.Client(); c != nil {
		return auditAuthOfIdentity(c.ResolveIdentity(secret))
	}
	return nil
}

// auditAuthOnServer resolves a token or a workload identity from the state
// of the server.
func auditAuthOnServer(srv *nomad.Server, secret string) *auditAuth {
	if isJWT(secret) {
		claims, err := srv.VerifyClaim(secret)
		if err != nil {
			return &auditAuth{Error: auditUnresolved}
		}
		return auditAuthOfClaims(claims)
	}
	token, err := srv.ResolveSecretToken(secret)
	if err != nil {
		return &auditAuth{Error: auditUnresolved}
	}
	return auditAuthOfToken(token)
}

// auditStatusOf returns the status code that wrap sends for the result of a
// handler.
func auditStatusOf(err error) int {
	if err == nil {
		return http.StatusOK
	}
	// errCodeFromHandler gives code 0 and no message only for a nil error.
	code, msg := errCodeFromHandler(err)
	if code == 0 && msg == "" {
		return http.StatusInternalServerError
	}
	return code
}

// auditStatusWriter keeps the status code of a response.
type auditStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *auditStatusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

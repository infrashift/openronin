// SPDX-License-Identifier: MPL-2.0

package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/infrashift/openronin/client/config"
	"github.com/infrashift/openronin/client/taskenv"
	"github.com/infrashift/openronin/helper/users"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// identityRetryWait is the time between two tries to get the tokens of
	// the named identities.
	identityRetryWait = 5 * time.Second

	// identityPrestartTries is the maximum number of tries to get the tokens
	// before the task starts.
	identityPrestartTries = 6

	// namedIdentityEnvHook is the name of the environment set of the named
	// identities in the task environment builder.
	namedIdentityEnvHook = "named_identities"

	// namedIdentityFileExt is the extension of the token file of a named
	// identity in the secrets directory.
	namedIdentityFileExt = ".jwt"
)

// identityRejectedError tells that the servers did not sign a named
// identity. Another try gives the same result.
type identityRejectedError struct {
	name   string
	reason string
}

func (e *identityRejectedError) Error() string {
	return fmt.Sprintf("the servers did not sign identity %q: %s", e.name, e.reason)
}

// isIdentityRejected tells if the error tells that the servers did not sign
// an identity.
func isIdentityRejected(err error) bool {
	var rejected *identityRejectedError
	return errors.As(err, &rejected)
}

// identitySigner gets the signed tokens of the named identities of a task
// from the servers (ADR-0038).
type identitySigner struct {
	rpc     config.RPCer
	node    *structs.Node
	region  string
	allocID string
	task    string
}

// newIdentitySigner returns a signer for the task, or nil without an RPC
// client or a node.
func newIdentitySigner(rpc config.RPCer, conf *config.Config, allocID, task string) *identitySigner {
	if rpc == nil || conf == nil || conf.Node == nil {
		return nil
	}
	return &identitySigner{rpc: rpc, node: conf.Node, region: conf.Region, allocID: allocID, task: task}
}

// Sign returns the signed tokens of the named identities by name. When the
// servers do not sign an identity, the error is an identityRejectedError.
func (s *identitySigner) Sign(names []string) (map[string]*structs.SignedWorkloadIdentity, error) {
	reqs := make([]structs.WorkloadIdentityRequest, 0, len(names))
	for _, name := range names {
		reqs = append(reqs, structs.WorkloadIdentityRequest{AllocID: s.allocID, TaskName: s.task, IdentityName: name})
	}
	req := &structs.IdentitySignRequest{
		NodeID:     s.node.ID,
		Identities: reqs,
		QueryOptions: structs.QueryOptions{
			Region:     s.region,
			AuthToken:  s.node.SecretID,
			AllowStale: true,
		},
	}
	var resp structs.IdentitySignResponse
	if err := s.rpc.RPC("Node.SignIdentities", req, &resp); err != nil {
		return nil, fmt.Errorf("failed to sign identities: %w", err)
	}
	if len(resp.Rejections) > 0 {
		r := resp.Rejections[0]
		return nil, &identityRejectedError{name: r.IdentityName, reason: r.Reason}
	}
	out := make(map[string]*structs.SignedWorkloadIdentity, len(resp.Signed))
	for _, signed := range resp.Signed {
		out[signed.IdentityName] = signed
	}
	if len(out) != len(names) {
		return nil, fmt.Errorf("got %d of %d identities", len(out), len(names))
	}
	return out, nil
}

// identityNames returns the names of the identities.
func identityNames(ids []*structs.WorkloadIdentity) []string {
	names := make([]string, 0, len(ids))
	for _, wi := range ids {
		names = append(names, wi.Name)
	}
	return names
}

// namedIdentityEnv returns the environment variables of the named identities
// with Env set: RONIN_TOKEN_<name>.
func namedIdentityEnv(ids []*structs.WorkloadIdentity, tokens map[string]*structs.SignedWorkloadIdentity) map[string]string {
	env := make(map[string]string, len(ids))
	for _, wi := range ids {
		if signed := tokens[wi.Name]; wi.Env && signed != nil {
			env[taskenv.WorkloadToken+"_"+wi.Name] = signed.JWT
		}
	}
	return env
}

// namedIdentityPath returns the path of the token file of the named identity.
func namedIdentityPath(secretsDir, name string) string {
	return filepath.Join(secretsDir, name+namedIdentityFileExt)
}

// nextIdentityRenewal returns the time until the client must get new tokens:
// one third of the TTL before the first token expires.
func nextIdentityRenewal(ids []*structs.WorkloadIdentity, tokens map[string]*structs.SignedWorkloadIdentity, now time.Time) time.Duration {
	next := time.Duration(-1)
	for _, wi := range ids {
		signed := tokens[wi.Name]
		if signed == nil {
			return 0
		}
		wait := signed.Expiration.Add(-wi.TTL / 3).Sub(now)
		if next < 0 || wait < next {
			next = wait
		}
	}
	return max(next, 0)
}

// signNamed gets the tokens of the named identities of the task. It tries
// again after an error, but not when the servers do not sign an identity.
func (h *identityHook) signNamed(ctx context.Context, tries int) (map[string]*structs.SignedWorkloadIdentity, error) {
	if h.signer == nil {
		return nil, errors.New("the client cannot sign identities: it has no server connection")
	}
	names := identityNames(h.tr.task.Identities)
	var err error
	for try := 0; try < tries && ctx.Err() == nil; try++ {
		var tokens map[string]*structs.SignedWorkloadIdentity
		tokens, err = h.signer.Sign(names)
		if err == nil {
			return tokens, nil
		}
		if isIdentityRejected(err) {
			return nil, err
		}
		h.logger.Warn("failed to get identity tokens", "error", err)
		if !sleepContext(ctx, identityRetryWait) {
			break
		}
	}
	return nil, errors.Join(err, ctx.Err())
}

// applyNamed writes the token files of the named identities with File set
// and sets the environment of the identities with Env set.
func (h *identityHook) applyNamed(tokens map[string]*structs.SignedWorkloadIdentity) error {
	ids := h.tr.task.Identities
	for _, wi := range ids {
		signed := tokens[wi.Name]
		if !wi.File || signed == nil {
			continue
		}
		path := namedIdentityPath(h.tokenDir, wi.Name)
		if err := users.WriteFileFor(path, []byte(signed.JWT), h.tr.task.User); err != nil {
			return fmt.Errorf("failed to write identity %q: %w", wi.Name, err)
		}
	}
	h.tr.envBuilder.SetHookEnv(namedIdentityEnvHook, namedIdentityEnv(ids, tokens))
	h.namedLock.Lock()
	h.named = tokens
	h.namedLock.Unlock()
	return nil
}

// startNamed gets the tokens of the named identities before the task starts,
// and starts the renewal once.
func (h *identityHook) startNamed(ctx context.Context) error {
	if len(h.tr.task.Identities) == 0 {
		return nil
	}
	tokens, err := h.signNamed(ctx, identityPrestartTries)
	if err != nil {
		return err
	}
	if err := h.applyNamed(tokens); err != nil {
		return err
	}
	h.namedLock.Lock()
	defer h.namedLock.Unlock()
	if h.renewCancel == nil {
		renewCtx, cancel := context.WithCancel(h.tr.shutdownCtx)
		h.renewCancel = cancel
		go h.renewNamed(renewCtx) //nolint:contextcheck // The renewal outlives the prestart context. The task runner context and Stop end it.
	}
	return nil
}

// renewNamed gets new tokens before the old tokens expire, until the hook
// stops. A task reads a new token from its file. Its environment keeps the
// first token.
func (h *identityHook) renewNamed(ctx context.Context) {
	ids := h.tr.task.Identities
	for ctx.Err() == nil {
		h.namedLock.Lock()
		wait := nextIdentityRenewal(ids, h.named, time.Now())
		h.namedLock.Unlock()
		if !sleepContext(ctx, wait) {
			return
		}
		tokens, err := h.signNamed(ctx, 1)
		if isIdentityRejected(err) {
			h.logger.Info("stopped the renewal of identity tokens", "reason", err)
			return
		}
		if err == nil {
			err = h.applyNamed(tokens)
		}
		if err != nil {
			h.logger.Warn("failed to renew identity tokens", "error", err)
			if !sleepContext(ctx, identityRetryWait) {
				return
			}
		}
	}
}

// stopNamed stops the renewal of the named identities.
func (h *identityHook) stopNamed() {
	h.namedLock.Lock()
	defer h.namedLock.Unlock()
	if h.renewCancel != nil {
		h.renewCancel()
	}
}

// namedToken returns the current token of the named identity, or "".
func (h *identityHook) namedToken(name string) string {
	h.namedLock.Lock()
	defer h.namedLock.Unlock()
	if signed := h.named[name]; signed != nil {
		return signed.JWT
	}
	return ""
}

// sleepContext waits for the time or the end of the context. It tells if
// the time passed.
func sleepContext(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package agentsessions

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"golang.org/x/sync/errgroup"
)

// Session secrets (ADR098). Values live only in OpenBao (s.ModelKeys, the
// same SecretKV as the BYO model key): one path per workspace agent secret so
// List yields names without reading values, and one document per session for
// its inline secrets. Postgres holds names only. No value is ever returned,
// logged or put in an error.
const (
	maxWorkspaceAgentSecrets = 50
	maxSessionSecrets        = 20
	maxSecretValueBytes      = 32 << 10
	maxSessionSecretBytes    = 128 << 10

	agentSecretValueField = "value"
	// AgentSecretAuditTarget is the audit target of a workspace agent secret
	// write, like ModelKeyAuditTarget for the model key.
	AgentSecretAuditTarget = "agent-secret"
	// secretNamesEnv names the injected secrets for the driver, which scrubs
	// their values from every published part (ADR098 D6).
	secretNamesEnv = "BEX_AGENT_SECRET_NAMES"
)

var secretNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// The platform owns these: a secret with one of them would reroute the
// model, override the driver's run env or break the sandbox (ADR098 D3).
var (
	reservedSecretPrefixes = []string{"BEX_", "ANTHROPIC_", "OPENAI_", "CLAUDE_", "CODEX_", "GEMINI_", "MUSE_", "META_", "OPENSANDBOX_", "GIT_"}
	reservedSecretNames    = []string{
		"GOOGLE_API_KEY", "GOOGLE_GEMINI_BASE_URL", "PATH", "HOME", "USER", "SHELL", "PWD", "TERM", "LANG", "HOSTNAME",
		"NODE_OPTIONS", "LD_PRELOAD", "LD_LIBRARY_PATH", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "SSL_CERT_FILE",
	}
)

// SecretInput is one inline session secret (Devin's session_secrets). The
// value is write-only: no response ever carries it.
type SecretInput struct {
	Name  string `json:"name" jsonschema:"the env var name the agent reads: [A-Za-z_][A-Za-z0-9_]* (at most 128), not a platform-reserved name such as BEX_* or PATH"`
	Value string `json:"value" jsonschema:"the secret value, 1 B to 32 KiB; write-only, redacted from the transcript"`
}

// AgentSecret is a workspace agent secret as every read shows it: its name
// and scope (w9/m385, ADR098 D9), never its value.
type AgentSecret struct {
	Name string `json:"name"`
	// Scope is which sessions receive the secret without naming it:
	// workspace (every session), repo (sessions on Repo) or explicit (only
	// sessions that name it in secretNames).
	Scope string `json:"scope"`
	Repo  string `json:"repo,omitempty"`
}

// AgentSecretInput is a create, rotate or rescope of one workspace agent
// secret, each field nil when the caller left it out. A nil Value keeps the
// stored value (a scope-only update of an existing secret); a nil Scope keeps
// the stored scope, or gives a new secret workspace scope (Devin's
// organization secrets). A field sent empty is judged like any other value
// (w34-routine/605).
type AgentSecretInput struct {
	Value *string
	Scope *string
	Repo  *string
}

// SecretScopeStore persists workspace agent secret scopes (ADR098 D9).
// *store.PGStore satisfies it; nil (store off) ⇒ every secret is explicit.
type SecretScopeStore interface {
	ListAgentSecretScopes(ctx context.Context, workspaceID string) ([]store.AgentSecretScope, error)
	UpsertAgentSecretScope(ctx context.Context, workspaceID string, in store.AgentSecretScope) error
	DeleteAgentSecretScope(ctx context.Context, workspaceID, name string) error
}

// appliedSourceInline marks an applied secret whose value came from the
// session's own inline document; the other sources are the scope constants.
const appliedSourceInline = "inline"

// AgentSecretList is the workspace's agent secrets: names and scopes.
type AgentSecretList struct {
	OwnerID string        `json:"ownerId"`
	Secrets []AgentSecret `json:"secrets"`
}

func workspaceSecretsPath(workspaceID string) string {
	return "agent-sessions/" + workspaceID + "/secrets"
}

func workspaceSecretPath(workspaceID, name string) string {
	return workspaceSecretsPath(workspaceID) + "/" + name
}

func sessionSecretsPath(workspaceID, sessionID string) string {
	return "agent-sessions/" + workspaceID + "/sessions/" + sessionID + "/secrets"
}

func validateSecretName(field, name string) error {
	if !secretNamePattern.MatchString(name) {
		return core.NewBadRequestError("AGENT_SECRET_NAME_INVALID",
			"a secret name must be an env var name: a letter or _ then letters, digits or _ (at most 128)", map[string]any{"field": field})
	}
	upper := strings.ToUpper(name)
	if slices.Contains(reservedSecretNames, upper) || slices.ContainsFunc(reservedSecretPrefixes, func(p string) bool { return strings.HasPrefix(upper, p) }) {
		return core.NewBadRequestError("AGENT_SECRET_NAME_RESERVED",
			"the platform sets this env var, so a secret cannot use the name", map[string]any{"field": field})
	}
	return nil
}

func validateSecretValue(field, value string) error {
	if value == "" || len(value) > maxSecretValueBytes || !core.ValidEnvValue(value) {
		return core.NewBadRequestError("AGENT_SECRET_VALUE_INVALID",
			fmt.Sprintf("a secret value must be 1 B to %d KiB with no NUL byte", maxSecretValueBytes>>10), map[string]any{"field": field, "maxBytes": maxSecretValueBytes})
	}
	return nil
}

func errSecretScopeInvalid(field, msg string) error {
	return core.NewBadRequestError("AGENT_SECRET_SCOPE_INVALID", msg, map[string]any{"field": field})
}

// requestedSecretScope validates the scope a write asks for; nil when it asks
// for none. A repo scope names its repository as owner/name, lowercased like
// a session's repo so the two compare equal; no other scope names one. A repo
// sent with no scope is refused even when blank: it would be ignored, and a
// new secret meant for one repository would reach every session.
func requestedSecretScope(name string, scope, repo *string) (*store.AgentSecretScope, error) {
	if scope == nil {
		if repo != nil {
			return nil, errSecretScopeInvalid("repo", "only a repo scope names a repository")
		}
		return nil, nil
	}
	named := ""
	if repo != nil {
		named = *repo
	}
	switch *scope {
	case store.AgentSecretScopeWorkspace, store.AgentSecretScopeExplicit:
		if strings.TrimSpace(named) != "" {
			return nil, errSecretScopeInvalid("repo", "only a repo scope names a repository")
		}
		return &store.AgentSecretScope{Name: name, Scope: *scope}, nil
	case store.AgentSecretScopeRepo:
		normalized, err := agentsession.NormalizeRepository(named)
		if err != nil {
			return nil, errSecretScopeInvalid("repo", "a repo scope names its repository as owner/name")
		}
		return &store.AgentSecretScope{Name: name, Scope: *scope, Repo: normalized}, nil
	default:
		return nil, errSecretScopeInvalid("scope", `a secret's scope is "workspace", "repo" or "explicit"`)
	}
}

func secretLimitError(msg string, limit int) error {
	return core.NewBadRequestError("AGENT_SECRET_LIMIT_EXCEEDED", msg, map[string]any{"limit": limit})
}

const codeSecretNotFound = "AGENT_SECRET_NOT_FOUND"

// errSecretNotFound answers the kind of thing the name should have named,
// never the name (w22/m1214).
func errSecretNotFound() error {
	return core.NewNotFoundError(codeSecretNotFound, "no workspace agent secret has this name", nil)
}

func errSecretsUnavailable() error {
	return core.NewUnavailableError("AGENT_SECRETS_UNAVAILABLE", "agent secrets need the secret store, which this deployment does not configure", nil)
}

// secretStoreFailure hides the backend's error (it can name a path) behind
// the dependency-unavailable shape; the log line carries the cause only.
func secretStoreFailure(op, workspaceID string, err error) error {
	return core.HideCause(core.NewAgentSessionDependencyUnavailableError(), fmt.Errorf("agent secrets %s (workspace=%s): %w", op, workspaceID, err))
}

// AgentSecrets lists the workspace's agent secrets by name. Developers may
// list (they choose what to attach); values are never read.
func (s *Service) AgentSecrets(ctx context.Context, ownerID string) (AgentSecretList, error) {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanCreate, ownerID)
	if err != nil {
		return AgentSecretList{}, err
	}
	if s.ModelKeys == nil {
		return AgentSecretList{}, errSecretsUnavailable()
	}
	names, err := s.workspaceSecretNames(ctx, workspaceID)
	if err != nil {
		return AgentSecretList{}, err
	}
	scopes, err := s.secretScopes(ctx, workspaceID)
	if err != nil {
		return AgentSecretList{}, err
	}
	out := AgentSecretList{OwnerID: workspaceID, Secrets: make([]AgentSecret, 0, len(names))}
	for _, name := range names {
		out.Secrets = append(out.Secrets, secretView(name, scopes))
	}
	return out, nil
}

// secretScopes reads the workspace's scope rows by name; with no scope store
// every secret is explicit.
func (s *Service) secretScopes(ctx context.Context, workspaceID string) (map[string]store.AgentSecretScope, error) {
	out := map[string]store.AgentSecretScope{}
	if s.SecretScopes == nil {
		return out, nil
	}
	rows, err := s.SecretScopes.ListAgentSecretScopes(ctx, workspaceID)
	if err != nil {
		return nil, core.HideCause(core.NewAgentSessionDependencyUnavailableError(), err)
	}
	for _, row := range rows {
		out[row.Name] = row
	}
	return out, nil
}

// storedScope is a secret's scope row; no row means explicit, the behavior
// every secret had before scopes.
func storedScope(name string, scopes map[string]store.AgentSecretScope) store.AgentSecretScope {
	if row, ok := scopes[name]; ok {
		return row
	}
	return store.AgentSecretScope{Name: name, Scope: store.AgentSecretScopeExplicit}
}

func secretView(name string, scopes map[string]store.AgentSecretScope) AgentSecret {
	row := storedScope(name, scopes)
	return AgentSecret{Name: name, Scope: row.Scope, Repo: row.Repo}
}

// SetAgentSecret creates, rotates or rescopes a workspace agent secret
// (admins only). Sessions read the new value and scope from their next
// dispatch.
func (s *Service) SetAgentSecret(ctx context.Context, ownerID, name string, in AgentSecretInput) (AgentSecret, error) {
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, ownerID, AgentSecretAuditTarget)
	if err != nil {
		return AgentSecret{}, err
	}
	if err := validateSecretName("name", name); err != nil {
		return AgentSecret{}, err
	}
	if in.Value != nil {
		if err := validateSecretValue("value", *in.Value); err != nil {
			return AgentSecret{}, err
		}
	}
	requested, err := requestedSecretScope(name, in.Scope, in.Repo)
	if err != nil {
		return AgentSecret{}, err
	}
	if s.ModelKeys == nil || (requested != nil && requested.Scope != store.AgentSecretScopeExplicit && s.SecretScopes == nil) {
		return AgentSecret{}, errSecretsUnavailable()
	}
	names, err := s.workspaceSecretNames(ctx, workspaceID)
	if err != nil {
		return AgentSecret{}, err
	}
	exists := slices.Contains(names, name)
	// A scope with no value rescopes an existing secret (ADR098 D9), so a
	// name the workspace has no secret for is not found, as delete says.
	if !exists && in.Value == nil && in.Scope != nil {
		return AgentSecret{}, errSecretNotFound()
	}
	if !exists && len(names) >= maxWorkspaceAgentSecrets {
		return AgentSecret{}, secretLimitError(fmt.Sprintf("a workspace holds at most %d agent secrets", maxWorkspaceAgentSecrets), maxWorkspaceAgentSecrets)
	}
	if !exists && in.Value == nil {
		return AgentSecret{}, validateSecretValue("value", "")
	}
	scopes, err := s.secretScopes(ctx, workspaceID)
	if err != nil {
		return AgentSecret{}, err
	}
	// A row left by a deleted secret of the same name is not the new
	// secret's: only scopes of secrets that still exist count.
	for row := range scopes {
		if !slices.Contains(names, row) {
			delete(scopes, row)
		}
	}
	stored := storedScope(name, scopes)
	next := stored
	switch {
	case s.SecretScopes == nil:
		next = store.AgentSecretScope{Name: name, Scope: store.AgentSecretScopeExplicit}
	case requested != nil:
		next = *requested
	case !exists:
		next = store.AgentSecretScope{Name: name, Scope: store.AgentSecretScopeWorkspace}
	}
	if in.Value != nil || !exists || widens(stored, next) {
		if err := s.checkScopedTotal(ctx, workspaceID, scopes, next, in.Value); err != nil {
			return AgentSecret{}, err
		}
	}
	if in.Value != nil {
		if err := s.ModelKeys.Put(ctx, workspaceSecretPath(workspaceID, name), map[string]string{agentSecretValueField: *in.Value}); err != nil {
			return AgentSecret{}, secretStoreFailure("write", workspaceID, err)
		}
	}
	// The value is written first: if the scope write then fails, a new
	// secret reads explicit (no row), the narrower behavior.
	if s.SecretScopes != nil && (!exists || next != stored) {
		if err := s.SecretScopes.UpsertAgentSecretScope(ctx, workspaceID, next); err != nil {
			return AgentSecret{}, core.HideCause(core.NewAgentSessionDependencyUnavailableError(), err)
		}
	}
	// A repository secret set, rotated, rescoped or deleted rebuilds each
	// affected repository's environment, as Devin's does (ADR111 D3);
	// workspace secrets do not.
	if exists && stored.Scope == store.AgentSecretScopeRepo &&
		(next.Scope != store.AgentSecretScopeRepo || next.Repo != stored.Repo) {
		s.triggerBuild(ctx, workspaceID, stored.Repo, buildTriggerSecretChanged)
	}
	if next.Scope == store.AgentSecretScopeRepo && (in.Value != nil || next != stored) {
		s.triggerBuild(ctx, workspaceID, next.Repo, buildTriggerSecretChanged)
	}
	return AgentSecret{Name: name, Scope: next.Scope, Repo: next.Repo}, nil
}

// widens reports whether moving a secret from one scope to another can add
// sessions that receive it: explicit → anything scoped, or a repo scope →
// workspace or another repository.
func widens(from, to store.AgentSecretScope) bool {
	switch from.Scope {
	case store.AgentSecretScopeExplicit:
		return to.Scope != store.AgentSecretScopeExplicit
	case store.AgentSecretScopeRepo:
		return to.Scope == store.AgentSecretScopeWorkspace || (to.Scope == store.AgentSecretScopeRepo && to.Repo != from.Repo)
	default:
		return false
	}
}

// checkScopedTotal refuses a scope that would push the secrets some session
// receives without naming them past the session total (ADR098 D3): the
// workspace-scoped values plus one repository's repo-scoped values, with
// next's stored value replaced by value unless that is nil. Only the totals
// next can change are read: a repo scope bounds its own repository; a
// workspace scope bounds the largest one.
func (s *Service) checkScopedTotal(ctx context.Context, workspaceID string, scopes map[string]store.AgentSecretScope, next store.AgentSecretScope, value *string) error {
	if next.Scope == store.AgentSecretScopeExplicit {
		return nil
	}
	rows := maps.Clone(scopes)
	rows[next.Name] = next
	counts := func(row store.AgentSecretScope) bool {
		return row.Scope == store.AgentSecretScopeWorkspace ||
			(row.Scope == store.AgentSecretScopeRepo && (next.Scope == store.AgentSecretScopeWorkspace || row.Repo == next.Repo))
	}
	var names []string
	for name, row := range rows {
		if counts(row) && (name != next.Name || value == nil) {
			names = append(names, name)
		}
	}
	values, err := s.workspaceSecretValues(ctx, workspaceID, names)
	if err != nil {
		return err
	}
	if value != nil {
		values[next.Name] = *value
	}
	workspaceTotal, repoTotals := 0, map[string]int{}
	for name, row := range rows {
		switch {
		case !counts(row):
		case row.Scope == store.AgentSecretScopeWorkspace:
			workspaceTotal += len(values[name])
		default:
			repoTotals[row.Repo] += len(values[name])
		}
	}
	largest := 0
	for _, total := range repoTotals {
		largest = max(largest, total)
	}
	if workspaceTotal+largest > maxSessionSecretBytes {
		return secretLimitError(fmt.Sprintf("the secrets a session receives by scope total at most %d KiB", maxSessionSecretBytes>>10), maxSessionSecretBytes)
	}
	return nil
}

// DeleteAgentSecret removes a workspace agent secret (admins only). A session
// still referencing it fails its next dispatch AGENT_SESSION_SECRET_UNAVAILABLE.
func (s *Service) DeleteAgentSecret(ctx context.Context, ownerID, name string) error {
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, ownerID, AgentSecretAuditTarget)
	if err != nil {
		return err
	}
	if err := validateSecretName("name", name); err != nil {
		return err
	}
	if s.ModelKeys == nil {
		return errSecretsUnavailable()
	}
	names, err := s.workspaceSecretNames(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !slices.Contains(names, name) {
		return errSecretNotFound()
	}
	// Which repository to rebuild is read before the scope row goes. A failed
	// read costs only that rebuild: it never stops a secret being revoked.
	var stored store.AgentSecretScope
	if s.buildsEnabled() {
		scopes, err := s.secretScopes(ctx, workspaceID)
		if err != nil {
			log.Printf("agent secrets: scope read failed before delete (workspace=%s name=%s): %v", workspaceID, name, err)
		}
		stored = storedScope(name, scopes)
	}
	if err := s.ModelKeys.Delete(ctx, workspaceSecretPath(workspaceID, name)); err != nil {
		return secretStoreFailure("delete", workspaceID, err)
	}
	// A row left behind is harmless: no value backs it, so no dispatch
	// applies it, and a new secret of the same name starts from the default.
	if s.SecretScopes != nil {
		if err := s.SecretScopes.DeleteAgentSecretScope(ctx, workspaceID, name); err != nil {
			log.Printf("agent secrets: scope row delete failed (workspace=%s name=%s): %v", workspaceID, name, err)
		}
	}
	if stored.Scope == store.AgentSecretScopeRepo {
		s.triggerBuild(ctx, workspaceID, stored.Repo, buildTriggerSecretChanged)
	}
	return nil
}

func (s *Service) workspaceSecretNames(ctx context.Context, workspaceID string) ([]string, error) {
	names, err := s.ModelKeys.List(ctx, workspaceSecretsPath(workspaceID))
	if err != nil {
		return nil, secretStoreFailure("list", workspaceID, err)
	}
	slices.Sort(names)
	return names, nil
}

// sessionSecrets is a validated attach request: the union of names the
// session ends up with and the inline values to store for it.
type sessionSecrets struct {
	names  []string
	inline map[string]string
}

func (a sessionSecrets) changed(prior []string) bool { return !slices.Equal(a.names, prior) }

// validateSecretInput checks one request's shape before anything is read:
// names, values and duplicates. Cheap, so it runs before authorization-heavy
// work and before any secret-store call.
func validateSecretInput(refs []string, inline []SecretInput) error {
	if len(refs)+len(inline) > maxSessionSecrets {
		return secretLimitError(fmt.Sprintf("a session takes at most %d secrets", maxSessionSecrets), maxSessionSecrets)
	}
	seen := map[string]bool{}
	for _, name := range refs {
		if err := validateSecretName("secretNames", name); err != nil {
			return err
		}
	}
	for i, in := range inline {
		if err := validateSecretName("secrets.name", in.Name); err != nil {
			return err
		}
		if err := validateSecretValue("secrets.value", in.Value); err != nil {
			return err
		}
		if seen[in.Name] {
			return core.NewBadRequestError("AGENT_SECRET_DUPLICATE", "an inline secret name appears twice", map[string]any{"field": "secrets", "index": i})
		}
		seen[in.Name] = true
	}
	return nil
}

// attachSecrets resolves an attach request against the session's prior names
// and inline document: every reference must exist, and the union must stay
// within the session limits (ADR098 D3). It reads workspace values only to
// size them.
func (s *Service) attachSecrets(ctx context.Context, workspaceID string, prior []string, priorInline map[string]string, in SessionSecretsInput) (sessionSecrets, error) {
	out := sessionSecrets{names: slices.Clone(prior), inline: maps.Clone(priorInline)}
	if len(in.SecretNames) == 0 && len(in.Secrets) == 0 {
		return out, nil
	}
	if s.ModelKeys == nil {
		return sessionSecrets{}, errSecretsUnavailable()
	}
	if out.inline == nil {
		out.inline = map[string]string{}
	}
	for _, secret := range in.Secrets {
		out.inline[secret.Name] = secret.Value
	}
	// The same union the idempotency digest records, so the two cannot drift.
	out.names = secretNamesOf(SessionSecretsInput{SecretNames: append(slices.Clone(prior), in.SecretNames...), Secrets: in.Secrets})
	if len(out.names) > maxSessionSecrets {
		return sessionSecrets{}, secretLimitError(fmt.Sprintf("a session takes at most %d secrets", maxSessionSecrets), maxSessionSecrets)
	}
	var stored []string
	if len(in.SecretNames) > 0 || len(prior) > 0 {
		var err error
		if stored, err = s.workspaceSecretNames(ctx, workspaceID); err != nil {
			return sessionSecrets{}, err
		}
	}
	for i, name := range in.SecretNames {
		if _, ok := out.inline[name]; !ok && !slices.Contains(stored, name) {
			return sessionSecrets{}, core.NewNotFoundError(codeSecretNotFound, "no workspace agent secret has this name",
				map[string]any{"field": "secretNames", "index": i})
		}
	}
	total := 0
	var referenced []string
	for _, name := range out.names {
		if value, ok := out.inline[name]; ok {
			total += len(value)
		} else if slices.Contains(stored, name) {
			referenced = append(referenced, name) // a name deleted since attach is the dispatch's to report
		}
	}
	values, err := s.workspaceSecretValues(ctx, workspaceID, referenced)
	if err != nil {
		return sessionSecrets{}, err
	}
	for _, value := range values {
		total += len(value)
	}
	if total > maxSessionSecretBytes {
		return sessionSecrets{}, secretLimitError(fmt.Sprintf("a session's secret values total at most %d KiB", maxSessionSecretBytes>>10), maxSessionSecretBytes)
	}
	return out, nil
}

// secretReadConcurrency bounds the parallel OpenBao reads of one attach,
// dispatch or scope check: a dispatch reads its named secrets plus every
// scoped one, up to maxWorkspaceAgentSecrets.
const secretReadConcurrency = 10

// workspaceSecretValues reads the named workspace secrets concurrently. A
// missing one reads as "".
func (s *Service) workspaceSecretValues(ctx context.Context, workspaceID string, names []string) (map[string]string, error) {
	values := make([]string, len(names))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(secretReadConcurrency)
	for i, name := range names {
		g.Go(func() error {
			data, err := s.ModelKeys.Get(gctx, workspaceSecretPath(workspaceID, name))
			if err != nil {
				return secretStoreFailure("read", workspaceID, err)
			}
			values[i] = data[agentSecretValueField]
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(names))
	for i, name := range names {
		out[name] = values[i]
	}
	return out, nil
}

// sessionInline reads the session's inline secret document and, when the
// store supports compare-and-set, its version (0 when absent).
func (s *Service) sessionInline(ctx context.Context, record store.AgentSession) (map[string]string, uint64, error) {
	path := sessionSecretsPath(record.WorkspaceID, record.ID)
	if versioned, ok := s.ModelKeys.(core.VersionedSecretKV); ok {
		snapshot, err := versioned.GetVersioned(ctx, path)
		if err != nil {
			return nil, 0, secretStoreFailure("read", record.WorkspaceID, err)
		}
		return snapshot.Data, snapshot.Version, nil
	}
	data, err := s.ModelKeys.Get(ctx, path)
	if err != nil {
		return nil, 0, secretStoreFailure("read", record.WorkspaceID, err)
	}
	return data, 0, nil
}

// putSessionInline writes the session's inline document. On a versioned store
// it is a compare-and-set against the version read, so a concurrent steer
// cannot drop the values another one wrote; Create passes 0 (create-only).
func (s *Service) putSessionInline(ctx context.Context, record store.AgentSession, inline map[string]string, version uint64) error {
	path := sessionSecretsPath(record.WorkspaceID, record.ID)
	var err error
	if versioned, ok := s.ModelKeys.(core.VersionedSecretKV); ok {
		_, err = versioned.PutCAS(ctx, path, inline, version)
		if errors.Is(err, core.ErrConflict) {
			return core.NewConflictError("AGENT_SESSION_CONFLICT", "agent session conflicts with existing state", nil)
		}
	} else {
		err = s.ModelKeys.Put(ctx, path, inline)
	}
	if err != nil {
		return secretStoreFailure("write", record.WorkspaceID, err)
	}
	return nil
}

// deleteSessionSecrets removes the session's inline document (ADR098 D7).
// Best effort after the row is gone: a failure is logged without the value.
func (s *Service) deleteSessionSecrets(ctx context.Context, record store.AgentSession) {
	if s.ModelKeys == nil {
		return
	}
	if err := s.ModelKeys.Delete(ctx, sessionSecretsPath(record.WorkspaceID, record.ID)); err != nil {
		log.Printf("agent secrets: session document delete failed (session=%s): %v", record.ID, err)
	}
}

var errSessionSecretUnavailable = errors.New("agent session secret unavailable")

var secretUnavailableFailure = store.AgentSessionFailure{
	Reason: "a secret attached to the session is no longer available",
	Code:   "AGENT_SESSION_SECRET_UNAVAILABLE",
}

// withSessionSecrets resolves the secrets a dispatch applies into its env
// (ADR098 D5, D9): the names the session attached (the inline value wins,
// else the workspace secret's), plus, except for a review session, every
// workspace-scoped secret and every secret scoped to the session's
// repository. It returns what applied, with
// each name's source; the error never carries a value.
func (s *Service) withSessionSecrets(ctx context.Context, record store.AgentSession, env map[string]string) (map[string]string, []store.AppliedSecret, error) {
	if record.IsForkReview() {
		return env, nil, nil // no secret ever, named or scoped
	}
	var inline map[string]string
	if len(record.SecretNames) > 0 && s.ModelKeys != nil {
		var err error
		if inline, _, err = s.sessionInline(ctx, record); err != nil {
			return nil, nil, err
		}
	}
	// A session that reviews a pull request (ADR047 D11) gets only the
	// secrets a person names in a message to it. A scoped one could be a
	// token that pushes, which the review may not do, and it reads text
	// anyone who can comment on the pull request wrote.
	var scoped []store.AgentSecretScope
	if !record.IsReview() {
		var err error
		if scoped, err = s.scopedSecretsFor(ctx, record.WorkspaceID, record.Repo, record.SecretNames); err != nil {
			return nil, nil, err
		}
	}
	return s.withSecrets(ctx, record.WorkspaceID, record.SecretNames, scoped, inline, env)
}

// resultSecrets lists the secrets a submitted result is redacted of: those a
// dispatch would apply now, resolved as withSessionSecrets resolves them, in
// its order, then any other that the session's latest dispatch applied, which
// a rescope or a delete since leaves in the sandbox. Both are read because a
// failed recordAppliedSecrets write leaves AppliedSecrets short. A name with
// no value left is skipped. A session with neither makes no secret read.
func (s *Service) resultSecrets(ctx context.Context, record store.AgentSession) ([]secretValue, error) {
	env, applied, err := s.withSessionSecrets(ctx, record, nil)
	if err != nil {
		return nil, err
	}
	out := make([]secretValue, 0, len(applied))
	for _, secret := range applied {
		out = append(out, secretValue{name: secret.Name, value: env[secret.Name]})
	}
	var earlier []string
	for _, secret := range record.AppliedSecrets {
		if _, ok := env[secret.Name]; !ok {
			earlier = append(earlier, secret.Name)
		}
	}
	if len(earlier) == 0 {
		return out, nil
	}
	if s.ModelKeys == nil {
		return nil, errSessionSecretUnavailable
	}
	values, err := s.workspaceSecretValues(ctx, record.WorkspaceID, earlier)
	if err != nil {
		return nil, err
	}
	for _, name := range earlier {
		if values[name] != "" {
			out = append(out, secretValue{name: name, value: values[name]})
		}
	}
	return out, nil
}

// withSecrets resolves secrets into env: each attached name (its inline value
// wins, else the workspace secret's), plus every scoped secret given
// (scopedSecretsFor). An attached name that resolves to nothing fails
// rather than running the agent without it; a scoped secret deleted since its
// row was read is simply not applied. Every applied name joins the driver's
// scrub list. A repository environment build applies the scoped secrets only
// (ADR111 D6).
func (s *Service) withSecrets(ctx context.Context, workspaceID string, attached []string, scoped []store.AgentSecretScope, inline, env map[string]string) (map[string]string, []store.AppliedSecret, error) {
	if len(attached) == 0 && len(scoped) == 0 {
		return env, nil, nil
	}
	if s.ModelKeys == nil {
		return nil, nil, errSessionSecretUnavailable
	}
	var referenced []string
	for _, name := range attached {
		if _, ok := inline[name]; !ok {
			referenced = append(referenced, name)
		}
	}
	for _, row := range scoped {
		referenced = append(referenced, row.Name)
	}
	workspace, err := s.workspaceSecretValues(ctx, workspaceID, referenced)
	if err != nil {
		return nil, nil, err
	}
	out := withEnv(env, secretNamesEnv, "")
	applied := make([]store.AppliedSecret, 0, len(attached)+len(scoped))
	names := make([]string, 0, cap(applied))
	add := func(name, value, source string) {
		out[name] = value
		names = append(names, name)
		applied = append(applied, store.AppliedSecret{Name: name, Source: source})
	}
	for _, name := range attached {
		value, ok := inline[name]
		source := appliedSourceInline
		if !ok {
			value, source = workspace[name], store.AgentSecretScopeExplicit
		}
		if value == "" {
			log.Printf("agent-session dispatch: attached secret missing (workspace=%s name=%s)", workspaceID, name)
			return nil, nil, errSessionSecretUnavailable
		}
		add(name, value, source)
	}
	for _, row := range scoped {
		if value := workspace[row.Name]; value != "" {
			add(row.Name, value, row.Scope)
		}
	}
	out[secretNamesEnv] = strings.Join(names, ",")
	return out, applied, nil
}

// scopedSecretsFor lists the scoped secrets that reach a session on repo
// without being named: every workspace-scoped one and every one scoped to
// repo, leaving out names attached by name (their own source wins).
func (s *Service) scopedSecretsFor(ctx context.Context, workspaceID, repo string, attached []string) ([]store.AgentSecretScope, error) {
	if s.SecretScopes == nil || s.ModelKeys == nil {
		return nil, nil
	}
	rows, err := s.SecretScopes.ListAgentSecretScopes(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var out []store.AgentSecretScope
	for _, row := range rows {
		if slices.Contains(attached, row.Name) {
			continue
		}
		if row.Scope == store.AgentSecretScopeWorkspace || (row.Scope == store.AgentSecretScopeRepo && repo != "" && row.Repo == repo) {
			out = append(out, row)
		}
	}
	return out, nil
}

// recordAppliedSecrets keeps the session view's appliedSecrets current. It is
// informational, so a failed write is logged and the dispatch goes on.
func (s *Service) recordAppliedSecrets(ctx context.Context, record store.AgentSession, applied []store.AppliedSecret) {
	if slices.Equal(record.AppliedSecrets, applied) {
		return
	}
	if err := s.Store.SetAgentSessionAppliedSecrets(ctx, record.ID, applied); err != nil {
		log.Printf("agent-session dispatch: applied secrets not recorded (session=%s): %v", record.ID, err)
	}
}

// attachSteerSecrets stores a steer's inline secrets and returns the session's
// new name union for BeginAgentSessionTurn to record with the turn (ADR098
// D1), or nil when the names do not change. Names are only ever added, and a
// refused turn attaches none: values a refused steer wrote stay outside the
// recorded names, so no dispatch reads them and the next steer drops them.
func (s *Service) attachSteerSecrets(ctx context.Context, record store.AgentSession, in SessionSecretsInput) ([]string, error) {
	if len(in.SecretNames) == 0 && len(in.Secrets) == 0 {
		return nil, nil
	}
	if s.ModelKeys == nil {
		return nil, errSecretsUnavailable()
	}
	// The prior inline document is read even for a references-only steer:
	// its values count toward the session total and resolve its names.
	doc, version, err := s.sessionInline(ctx, record)
	if err != nil {
		return nil, err
	}
	prior := map[string]string{}
	for name, value := range doc {
		if slices.Contains(record.SecretNames, name) {
			prior[name] = value
		}
	}
	attached, err := s.attachSecrets(ctx, record.WorkspaceID, record.SecretNames, prior, in)
	if err != nil {
		return nil, err
	}
	if len(in.Secrets) > 0 {
		if err := s.putSessionInline(ctx, record, attached.inline, version); err != nil {
			return nil, err
		}
	}
	if !attached.changed(record.SecretNames) {
		return nil, nil
	}
	return attached.names, nil
}

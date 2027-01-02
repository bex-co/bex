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

package agentsession

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	AuditVerbMintCredential  = "agentsessions.MintCredential"
	AuditVerbProxyCredential = "agentsessions.ProxyCredential"
	// AuditVerbMintGitHubReadCredential records each read-only GitHub API
	// credential the gateway's `gh` route asks for (w10/m513).
	AuditVerbMintGitHubReadCredential = "agentsessions.MintGitHubReadCredential"
	// AuditVerbMintGitHubWriteCredential records each credential of an
	// admitted `gh` write (w10/m522), allowed or denied, with its repository.
	AuditVerbMintGitHubWriteCredential = "agentsessions.MintGitHubWriteCredential"
)

const (
	// GitHubAPIProxySegment is the fifth path segment that turns a Git proxy
	// URL (ProxyRepositoryURL) into the session's read-only GitHub API route:
	// <repo URL>/github-api/<GitHub REST path> or /github-api/graphql. The
	// in-sandbox `gh` reaches it through the driver's local socket (w10/m513).
	GitHubAPIProxySegment = "github-api"
	// InternalGitHubReadMintPath lives only on bex-api's cluster-internal
	// :8091 listener, beside InternalMintPath, under the same gateway-only HMAC
	// secret and a kind of its own, as the model mint is.
	InternalGitHubReadMintPath = "/v1/agent-session-github-read-credentials"
	// InternalGitHubWriteMintPath is the credential verb of one admitted `gh`
	// write (w10/m522), beside the read verb under the same HMAC secret
	// and a kind of its own.
	InternalGitHubWriteMintPath = "/v1/agent-session-github-write-credentials"
)

type GitHubClient interface {
	MintSessionInstallationToken(context.Context, int64, string) (github.InstallationToken, error)
	// MintRepositoryReadToken is the clone credential of a repository
	// environment build (ADR111) and of a session that reviews a pull request
	// (ADR047 D11): contents read-only.
	MintRepositoryReadToken(context.Context, int64, string) (github.InstallationToken, error)
	// MintRepositoryAPIReadToken is a session's `gh` route credential
	// (w10/m513): read-only Actions, checks, statuses, pull requests and
	// contents of the one repository.
	MintRepositoryAPIReadToken(context.Context, int64, string) (github.InstallationToken, error)
	// MintRepositoryAPIWriteToken is the credential of one admitted `gh`
	// write (w10/m522): those reads plus pull requests, issues and Actions
	// write of the one repository, never contents or workflows.
	MintRepositoryAPIWriteToken(context.Context, int64, string) (github.InstallationToken, error)
}

type ConnectionStore interface {
	// GetGitConnectionByOwner resolves the workspace's connection for a repo's
	// GitHub account (ADR078 §4). A workspace may hold several installations, so
	// the session token must be minted from the one that owns the target repo.
	GetGitConnectionByOwner(ctx context.Context, workspaceID, accountLogin string) (store.GitConnection, error)
}

// SessionStore reads the durable agent-session lifecycle record. Mint consults
// it to refuse a credential for a session that is no longer active (codex F12).
type SessionStore interface {
	GetAgentSession(context.Context, string) (store.AgentSession, error)
}

// SSHLoginStore reads whether a person's SSH login into a session is open:
// the ssh_sessions rows the gateway writes, read as the idle close reads
// them (ADR054 D6). *store.PGStore satisfies it.
type SSHLoginStore interface {
	AgentSessionSSHActivity(ctx context.Context, resourceID string, freshSince time.Time) (hasFreshOpen bool, lastEnded *time.Time, err error)
}

// SSHLoginCap is how long an SSH login into a session sandbox can last: the
// gateway's session cap (BEX_SSH_SESSION_TIMEOUT's default). An open
// ssh_sessions row older than that is one a crashed gateway replica never
// closed, so neither the idle close nor the Git mint counts it.
const SSHLoginCap = 4 * time.Hour

// credentialMintPhases are the phases a turn starts or runs in, deliberately a
// fail-closed allowlist shared by every verb a sandbox calls. A terminal row's
// old pod can still exist (idle grace, failed teardown); a denylist would make
// every future phase credential-eligible by default. Outside them a sandbox
// gets only what startingEditorCaller and finishedGitCaller name.
var credentialMintPhases = map[string]bool{
	"creating": true, "running": true, "redispatching": true,
}

// CurrentSandboxCaller binds a gateway-resolved Pod to the exact durable
// sandbox generation. OpenSandbox names the session pod <sandbox_id>-0; a stale
// pod from a failed teardown carries the same session labels but a different
// immutable sandbox id after a redispatch. PodUID remains mandatory as the
// gateway's Kubernetes-derived identity, while the durable generation match is
// made through the current sandbox id.
//
// Exported so the ADR095 share verb, served outside this package, applies the
// same rule as every other gateway verb.
func CurrentSandboxCaller(session store.AgentSession, workspace, podName, podUID string) bool {
	return credentialMintPhases[session.Phase] && boundPod(session.WorkspaceID, session.SandboxID, workspace, podName, podUID)
}

// startingEditorCaller admits the sandbox resume is starting for a person's
// editor (ADR054 D8) to the Git mint and the egress grant, and to no other
// verb: it runs no turn, and its driver checks the session branch out and, on
// the full network tier, fetches that branch's Python through the egress proxy.
// An archived session's gets neither, as no start binds to it and no terminal
// of it pushes.
func startingEditorCaller(session store.AgentSession, workspace, podName, podUID string) bool {
	return session.Phase == "resuming" && session.ArchivedAt == nil && session.EditorSandbox() &&
		boundPod(session.WorkspaceID, session.SandboxID, workspace, podName, podUID)
}

// finishedGitCaller admits the Git mint, and only it, to a finished,
// unarchived session's sandbox where a person may be at its terminal (ADR054
// D8 § Pushing from it), as a Devin machine's terminal pushes whenever the
// machine is awake: the sandbox resume started or kept for the editor of a
// member who may still start turns (w6/168), or the sandbox a person's SSH
// login into the session holds open, a finished turn's own in its idle window
// included (w6/175). With neither, a finished turn's sandbox is refused, and
// every other verb stays on the live-phase allowlist.
func (m *Minter) finishedGitCaller(ctx context.Context, session store.AgentSession, req MintRequest) (bool, error) {
	if (session.Phase != "completed" && session.Phase != "failed") || session.ArchivedAt != nil ||
		!boundPod(session.WorkspaceID, session.SandboxID, req.Workspace, req.PodName, req.PodUID) {
		return false, nil
	}
	if session.EditorSandbox() && session.EditorOpenedBy != "" {
		return true, nil
	}
	if m.Logins == nil {
		return false, nil
	}
	open, _, err := m.Logins.AgentSessionSSHActivity(ctx, session.ID, m.now().Add(-SSHLoginCap))
	return open, err
}

// boundPod reports whether the gateway-resolved Pod is the sandbox a durable
// principal (a session, a build) records, in its workspace: OpenSandbox names
// a sandbox's Pod <sandbox_id>-0, and the Pod UID is the gateway's
// Kubernetes-derived identity.
func boundPod(principalWorkspace, sandboxID, workspace, podName, podUID string) bool {
	return principalWorkspace == workspace && sandboxID != "" && podUID != "" && podName == sandboxID+"-0"
}

// sessionRepository is the one repository session acts on, once req names it
// and the session's own branch. The durable record is the authority: the Pod
// labels the gateway checked must name the very same two.
func sessionRepository(session store.AgentSession, req MintRequest) (string, error) {
	if err := ValidateBranch(req.Branch); err != nil {
		return "", err
	}
	repository, err := NormalizeRepository(session.Repo)
	requested, reqErr := NormalizeRepository(req.Repository)
	if err != nil || reqErr != nil || requested != repository || req.Branch != session.Branch {
		return "", ErrForbidden
	}
	return repository, nil
}

// Minter is bex-api's internal-only credential verb. It trusts only a request
// authenticated by Handler's HMAC and still rechecks branch/repository policy.
type Minter struct {
	GitHub      GitHubClient
	Connections ConnectionStore
	Sessions    SessionStore
	// Builds authorizes a repository environment build's clone (ADR111); nil
	// refuses every build principal.
	Builds BuildStore
	// Environments reads the workspace's GitHub CLI setting for the `gh`
	// route's mints (w10/m524); nil refuses them.
	Environments EnvironmentStore
	// Automations reads the `gh` binding of the automation that started a
	// session's tree (w10/m561); nil reads every automation as binding
	// nothing.
	Automations AutomationStore
	// Logins admits the Git mint to a finished turn's sandbox while a
	// person's SSH login into the session is open (w6/175); nil admits none.
	Logins SSHLoginStore
	Audit  core.AuditSink
	// Metrics counts the tokens handed out, minted or reused; nil counts
	// nothing.
	Metrics *MintMetrics
	Now     func() time.Time

	tokensOnce sync.Once
	tokens     *core.TTLCache[github.InstallationToken]
}

// tokenReuseMargin is how much of its hour a GitHub token must have left for
// the Minter to hand it out again (w22/133). The gateway injects a credential
// on one Git or GitHub request and GitHub authenticates that request when it
// starts, so ten minutes covers the request and any clock skew.
const tokenReuseMargin = 10 * time.Minute

// issued is the GitHub tokens this replica minted, each kept until its reuse
// margin, so a principal's next request of the same grant gets the same token
// instead of a new GitHub round trip (w22/133): a session asks again for each
// Git operation, and GitHub took 0.25 to 1 s to mint each one from
// production. installationToken reads it only after every per-request check,
// so a reused token goes only where a new one would, and reaches the same
// repository with the same permissions.
func (m *Minter) issued() *core.TTLCache[github.InstallationToken] {
	m.tokensOnce.Do(func() { m.tokens = &core.TTLCache[github.InstallationToken]{Now: m.now} })
	return m.tokens
}

// tokenGrant is one permission set a mint asks GitHub for: its name keys a
// reused token, and mint asks GitHub for a new one.
type tokenGrant struct {
	name string
	mint func(context.Context, int64, string) (github.InstallationToken, error)
}

// The grant names, also the `grant` label of MintMetrics.
const (
	grantGitWrite    = "git_write"
	grantGitRead     = "git_read"
	grantGitHubRead  = "github_read"
	grantGitHubWrite = "github_write"
)

func (m *Minter) Mint(ctx context.Context, req MintRequest) (MintResponse, error) {
	return m.mint(ctx, req, mintGit)
}

// MintGitHubRead is the credential of a repo session's read-only GitHub API
// route (w10/m513): the same Pod, lifecycle and branch checks as Mint, then a
// token that can only read the session's one repository. A repository
// environment build has no `gh` route and gets none, and a session whose
// binding chain has `gh` off gets ErrGitHubCLIOff naming the level (w10/m524,
// w10/m561).
func (m *Minter) MintGitHubRead(ctx context.Context, req MintRequest) (MintResponse, error) {
	return m.mint(ctx, req, mintGitHubRead)
}

// MintGitHubWrite is the credential of one write the gateway's `gh` route
// admitted (w10/m522): MintGitHubRead's checks, then a token that can also
// comment, review, label, open issues and re-run CI on the one repository,
// and never change its code or refs.
func (m *Minter) MintGitHubWrite(ctx context.Context, req MintRequest) (MintResponse, error) {
	return m.mint(ctx, req, mintGitHubWrite)
}

// mintKind is which credential a mint verb issues.
type mintKind int

const (
	mintGit mintKind = iota
	mintGitHubRead
	mintGitHubWrite
)

func (k mintKind) auditVerb() string {
	switch k {
	case mintGitHubRead:
		return AuditVerbMintGitHubReadCredential
	case mintGitHubWrite:
		return AuditVerbMintGitHubWriteCredential
	}
	return AuditVerbMintCredential
}

// grant is the kind's GitHub permission set.
func (k mintKind) grant(gh GitHubClient) tokenGrant {
	switch k {
	case mintGitHubRead:
		return tokenGrant{grantGitHubRead, gh.MintRepositoryAPIReadToken}
	case mintGitHubWrite:
		return tokenGrant{grantGitHubWrite, gh.MintRepositoryAPIWriteToken}
	}
	return tokenGrant{grantGitWrite, gh.MintSessionInstallationToken}
}

// gitReadGrant is the contents-read clone credential of a review session and
// a repository environment build.
func gitReadGrant(gh GitHubClient) tokenGrant {
	return tokenGrant{grantGitRead, gh.MintRepositoryReadToken}
}

func (m *Minter) mint(ctx context.Context, req MintRequest, kind mintKind) (response MintResponse, err error) {
	verb := kind.auditVerb()
	// Record both successful issuance and a refused mint. The event schema has no
	// arbitrary payload: target is the session id and targetName is the verified
	// non-secret repository identity; malformed input records an empty targetName
	// so raw attacker-controlled text, token, and branch never enter audit_events.
	auditRepository := ""
	defer func() {
		outcome := core.AuditAllowed
		if err != nil {
			outcome = core.AuditDenied
			// Log the failure reason (the token is never in the error) — the mint
			// was previously silent, which hid a GitHub-permission failure behind an
			// opaque 502 during the w3/m43 live E2E. Never logs the token.
			log.Printf("agent-session credential mint denied (session=%s repo=%s): %v", req.SessionID, auditRepository, err)
		}
		core.RecordAuditEvent(ctx, m.Audit, core.AuditEvent{
			Caller: req.PodName, CallerMethod: "sandbox", Verb: verb,
			Resource: core.WorkspaceObject(req.Workspace), Target: principalTarget(req.SessionID),
			TargetName: auditRepository, Outcome: outcome, At: m.now(),
		})
	}()
	repository, normalizeErr := NormalizeRepository(req.Repository)
	if normalizeErr != nil {
		return MintResponse{}, normalizeErr
	}
	req.Repository = repository
	auditRepository = repository

	if m.GitHub == nil || m.Connections == nil {
		return MintResponse{}, fmt.Errorf("agent credentials unavailable")
	}
	if req.Workspace == "" || req.SessionID == "" || req.PodName == "" || req.PodUID == "" {
		return MintResponse{}, fmt.Errorf("%w: incomplete verified identity", ErrInvalidRequest)
	}
	if IsBuildPrincipal(req.SessionID) {
		if kind != mintGit {
			return MintResponse{}, ErrForbidden
		}
		return m.mintBuild(ctx, req)
	}
	// Bind the mint to the session's CURRENT lifecycle, not just the requesting
	// pod's immutable identity (codex F12). A terminal session keeps its sandbox
	// pod through the ADR054 grace window, so pod-identity checks alone would let
	// a retained or compromised pod mint a fresh one-hour contents:write token
	// after the task was completed, failed, or canceled. Fail closed unless the
	// durable record is still active, in this workspace, and holds a live sandbox,
	// or the Git mint's caller is a sandbox starting for an editor or a finished
	// session's sandbox a person may be at.
	if m.Sessions == nil {
		return MintResponse{}, fmt.Errorf("agent credentials unavailable")
	}
	session, sessErr := m.Sessions.GetAgentSession(ctx, req.SessionID)
	if sessErr != nil {
		if errors.Is(sessErr, store.ErrNotFound) {
			return MintResponse{}, ErrForbidden
		}
		return MintResponse{}, sessErr
	}
	admitted := CurrentSandboxCaller(session, req.Workspace, req.PodName, req.PodUID) ||
		kind == mintGit && startingEditorCaller(session, req.Workspace, req.PodName, req.PodUID)
	if !admitted && kind == mintGit {
		if admitted, err = m.finishedGitCaller(ctx, session, req); err != nil {
			return MintResponse{}, err
		}
	}
	if !admitted {
		return MintResponse{}, ErrForbidden
	}
	if _, err := sessionRepository(session, req); err != nil {
		return MintResponse{}, err
	}
	if session.IsForkReview() {
		return m.mintForkReview(ctx, req, kind)
	}
	if kind != mintGit {
		if err := m.githubCLIAllowed(ctx, session); err != nil {
			return MintResponse{}, err
		}
	}
	grant := kind.grant(m.GitHub)
	if session.IsReview() {
		// A session that reviews a pull request changes nothing on GitHub
		// but the review its own verb posts (ADR047 D11), whatever its agent
		// is told: its Git credential can only read, so GitHub refuses every
		// push, and no `gh` write gets a credential at all.
		switch kind {
		case mintGit:
			grant = gitReadGrant(m.GitHub)
		case mintGitHubWrite:
			return MintResponse{}, fmt.Errorf("%w: a session that reviews a pull request makes no gh writes", ErrForbidden)
		}
	}
	return m.installationToken(ctx, req.SessionID, req.Workspace, repository, grant)
}

// mintForkReview answers a session that reviews a fork's pull request (ADR047
// D11), whose agent reads a stranger's code: Git gets no credential, so GitHub
// serves it only what anyone can read and refuses it the moment the repository
// stops being public, and `gh` gets nothing, reads included, because a
// repository token always reads more than the public does (its collaborators,
// for one). The workspace must still have the repository's account connected.
func (m *Minter) mintForkReview(ctx context.Context, req MintRequest, kind mintKind) (MintResponse, error) {
	if kind != mintGit {
		return MintResponse{}, fmt.Errorf("%w: a session that reviews a fork's pull request has no gh", ErrForbidden)
	}
	if _, err := m.connection(ctx, req.Workspace, req.Repository); err != nil {
		return MintResponse{}, err
	}
	return MintResponse{Anonymous: true}, nil
}

// githubCLIAllowed refuses the `gh` route's credentials with a
// GitHubCLIOffError naming the level whose binding turned `gh` off for
// session (w10/m524, w10/m561). The environment row, the session's tree and
// its automation are read on every call, so a running session's next `gh`
// call is refused once an admin saves the setting or someone edits the
// automation. A workspace with no row has the defaults, on. The Git mint
// never asks: pushes to the session branch keep working.
func (m *Minter) githubCLIAllowed(ctx context.Context, session store.AgentSession) error {
	if m.Environments == nil {
		return fmt.Errorf("agent credentials unavailable")
	}
	env, err := m.Environments.GetAgentEnvironment(ctx, session.WorkspaceID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		env = store.AgentEnvironment{WorkspaceID: session.WorkspaceID}
	case err != nil:
		return err
	}
	level, err := ResolveGitHubCLI(ctx, m.Sessions, m.Automations, env, session)
	if err != nil {
		return err
	}
	if level != "" {
		return GitHubCLIOff(level)
	}
	return nil
}

// mintBuild is a repository environment build's clone credential (ADR111): a
// contents-read token for the build's own repository, minted only for the
// running build's builder, on the build branch its proxy URL carries.
func (m *Minter) mintBuild(ctx context.Context, req MintRequest) (MintResponse, error) {
	build, err := currentBuilder(ctx, m.Builds, req.SessionID, req.Workspace, req.PodName, req.PodUID)
	if err != nil {
		return MintResponse{}, err
	}
	if req.Repository != build.Repo || req.Branch != BuildBranch(build.ID) {
		return MintResponse{}, ErrForbidden
	}
	return m.installationToken(ctx, req.SessionID, req.Workspace, req.Repository, gitReadGrant(m.GitHub))
}

// installationToken hands principal a grant token for repository from the
// workspace connection that owns its account: the one this replica minted for
// the same principal, grant, installation and repository while it has its
// reuse margin left, or a new one.
func (m *Minter) installationToken(ctx context.Context, principal, workspace, repository string, grant tokenGrant) (MintResponse, error) {
	_, name, _ := strings.Cut(repository, "/")
	connection, err := m.connection(ctx, workspace, repository)
	if err != nil {
		return MintResponse{}, err
	}
	// A token is reused only for what it was minted for: one principal (a
	// session or a build), one permission set, from one installation, for one
	// repository.
	key := strings.Join([]string{principal, grant.name, strconv.FormatInt(connection.InstallationID, 10), repository}, "\x00")
	token, reused := m.issued().Get(key)
	if !reused {
		token, err = grant.mint(ctx, connection.InstallationID, name)
		if err != nil {
			return MintResponse{}, err
		}
		if token.Token == "" || token.ExpiresAt.IsZero() {
			return MintResponse{}, fmt.Errorf("github returned an incomplete installation token")
		}
		m.issued().Put(key, token, token.ExpiresAt.Add(-tokenReuseMargin))
	}
	m.Metrics.observe(grant.name, reused)
	return MintResponse{Username: "x-access-token", Token: token.Token, ExpiresAt: token.ExpiresAt.UTC().Format(time.RFC3339)}, nil
}

// connection is the workspace's Git connection that owns repository's account
// (ADR078 §4). A no-match — the repo's owner is not one of the workspace's
// connected accounts — is a forbidden mint, exactly as the old owner-equality
// check was.
func (m *Minter) connection(ctx context.Context, workspace, repository string) (store.GitConnection, error) {
	owner, _, _ := strings.Cut(repository, "/")
	connection, err := m.Connections.GetGitConnectionByOwner(ctx, workspace, owner)
	if errors.Is(err, store.ErrNotFound) {
		return store.GitConnection{}, ErrForbidden
	}
	return connection, err
}

// MintMetrics counts the GitHub tokens the Minter hands out, by grant and by
// whether this replica minted the token for the request or reused one it had
// minted (w22/133). The labels are closed sets.
type MintMetrics struct {
	tokens *prometheus.CounterVec
}

// NewMintMetrics registers bex_agent_session_github_tokens_total with every
// series at zero.
func NewMintMetrics(registerer prometheus.Registerer) *MintMetrics {
	m := &MintMetrics{tokens: prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "bex", Subsystem: "agent_session", Name: "github_tokens_total",
		Help: "GitHub tokens handed to agent sessions and repository environment builds, by grant and by whether this replica minted the token for the request or reused one it had minted.",
	}, []string{"grant", "source"})}
	for _, grant := range []string{grantGitWrite, grantGitRead, grantGitHubRead, grantGitHubWrite} {
		for _, source := range []string{"minted", "reused"} {
			m.tokens.WithLabelValues(grant, source)
		}
	}
	registerer.MustRegister(m.tokens)
	return m
}

func (m *MintMetrics) observe(grant string, reused bool) {
	if m == nil {
		return
	}
	source := "minted"
	if reused {
		source = "reused"
	}
	m.tokens.WithLabelValues(grant, source).Inc()
}

// principalTarget is the audit target of a gateway principal: a session, or a
// repository environment build.
func principalTarget(principal string) string {
	if IsBuildPrincipal(principal) {
		return RepoEnvironmentBuildAuditTarget + ":" + principal
	}
	return "agent-session:" + principal
}

func (m *Minter) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

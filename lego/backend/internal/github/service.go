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

package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"golang.org/x/sync/singleflight"
)

// ConnectionStore is the Service's seam to the control-plane store — the narrow
// slice of Store it needs. *store.PGStore satisfies it; a fake backs the tests.
// nil => the control-plane store is off (BEX_CP_DB_URI unset) and every verb
// reports core.ErrGitHubUnavailable.
type ConnectionStore interface {
	// BindGitConnection atomically enforces BOTH quotas — the workspace's
	// connection fan-in and the installation's workspace fan-out (ADR078 §2) —
	// while inserting or refreshing one binding.
	BindGitConnection(ctx context.Context, c store.GitConnection, maxConnections, maxWorkspaces int) (store.GitConnection, error)
	GetGitConnection(ctx context.Context, workspaceID string) (store.GitConnection, error)
	// ListGitConnections returns a workspace's full connection set, oldest first
	// (ADR078) — the multi-account aggregate the repo picker and list surface read.
	ListGitConnections(ctx context.Context, workspaceID string) ([]store.GitConnection, error)
	// GetGitConnectionByOwner resolves the connection whose account login matches a
	// repo's owner — the exact installation to mint that repo's token from (ADR078 §4).
	GetGitConnectionByOwner(ctx context.Context, workspaceID, accountLogin string) (store.GitConnection, error)
	// GitConnectionsByInstallation resolves every workspace that has proved a
	// binding for an installation (ADR078 §2, N:N). The push webhook's reverse
	// lookup; empty means act on nothing (§4a).
	GitConnectionsByInstallation(ctx context.Context, installationID int64) ([]store.GitConnection, error)
	// CountGitConnections backs the per-workspace connection quota (ADR078 §2).
	CountGitConnections(ctx context.Context, workspaceID string) (int, error)
	DeleteGitConnection(ctx context.Context, workspaceID string, installationID int64) error
	// The subject-bound, single-use connect transaction (w1/m67 F3): the record
	// that ties "who started this flow" to "who came back from GitHub".
	CreateGitHubConnectTransaction(ctx context.Context, t store.GitHubConnectTransaction) error
	ConsumeGitHubConnectTransaction(ctx context.Context, nonce string) (store.GitHubConnectTransaction, error)
	// The deferred claim selector (ADR078 §3a): an ambiguous claim's already-proved
	// candidate set, held single-use for the few minutes the human needs to choose.
	CreateGitHubClaimSelection(ctx context.Context, sel store.GitHubClaimSelection) error
	GetGitHubClaimSelection(ctx context.Context, id string) (store.GitHubClaimSelection, error)
	ConsumeGitHubClaimSelection(ctx context.Context, id string) (store.GitHubClaimSelection, error)
}

// APIClient is the GitHub REST surface the Service uses — *Client in production,
// a fake in tests. nil => the GitHub App is unconfigured (BEX_GITHUB_APP_* unset)
// and every verb reports core.ErrGitHubUnavailable.
type APIClient interface {
	InstallURL() string
	GetInstallation(ctx context.Context, installationID int64) (Installation, error)
	ListRepos(ctx context.Context, installationID int64) ([]Repo, error)
	ListBranches(ctx context.Context, installationID int64, owner, repo string) ([]string, error)
	ListRepoTree(ctx context.Context, token, owner, repo, path, ref string) ([]RepoTreeEntry, error)
	MintInstallationToken(ctx context.Context, installationID int64) (InstallationToken, error)
	// MintRepositoryReadToken is for agentsession.RepoAccess, which NewServer
	// gives this same client.
	MintRepositoryReadToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error)
	LookupRepo(ctx context.Context, token, owner, repo string) (Repo, bool, error)
	GetCommit(ctx context.Context, token, owner, repo, ref string) (Commit, error)
	ListCommits(ctx context.Context, token, owner, repo, branch string, n int) ([]Commit, error)
	AdvertisedCommit(ctx context.Context, token, owner, repo, ref string) (string, error)
	AdvertisedBranchesNamed(ctx context.Context, token, owner, repo string, names []string) ([]string, error)
	GetFileContents(ctx context.Context, token, owner, repo, path, ref string) (FileContents, error)
	GetRepoCommitSHA(ctx context.Context, token, owner, repo, branch string) (string, error)
	GetBranch(ctx context.Context, token, owner, repo, branch string) (string, error)
	MintChecksToken(ctx context.Context, installationID int64) (InstallationToken, bool, error)
	ListCheckRuns(ctx context.Context, token, owner, repo, sha string) ([]CheckRun, error)
	Compare(ctx context.Context, token, owner, repo, base, head string) (Comparison, error)
}

// InstallationVerifier proves the user completing a browser flow actually
// administers the installation being bound (F2), and powers the ADR078 §3a claim
// flow for already-installed accounts. Implemented by *Client when the App's
// OAuth credentials are configured; nil => connect/claim starts refuse up front
// (§7) and the callback fails closed. Kept an interface so the fake in tests can
// drive accept/reject.
type InstallationVerifier interface {
	VerifyInstallationAdmin(ctx context.Context, code string, installationID int64) (bool, error)
	// AuthorizeURL is the app's OAuth user-authorization endpoint — the claim
	// flow's start, the one GitHub flow that always preserves `state` (§3a).
	AuthorizeURL() string
	// ClaimableInstallations resolves the claim callback's missing installation
	// id: this app's installations the code's user ADMINISTERS.
	ClaimableInstallations(ctx context.Context, code string) ([]Installation, error)
}

// Service manages a workspace's GitHub App connection and lists its repos over
// the injected client + store. Both seams must be present; either nil => 503.
type Service struct {
	*core.Base
	GitHub APIClient       // nil => GitHub App unconfigured
	Store  ConnectionStore // nil => control-plane store off
	// Verifier proves installation administration on the browser connect callback
	// (F2). nil => not configured; the unique-binding gate still applies.
	Verifier InstallationVerifier
	// StateSecret signs the short-lived workspace credential carried through the
	// browser install redirect. Production reuses BEX_GITHUB_APP_PRIVATE_KEY's
	// PEM bytes, so no second platform secret or replica-local state is needed.
	StateSecret []byte
	// DashboardURL is BEX_DASHBOARD_URL — where the install callback redirects
	// the browser after success or with a bounded failure code. Empty => the
	// callback returns JSON instead of redirecting.
	DashboardURL string
	// MaxConnections caps how many GitHub installations ONE workspace may connect
	// (BEX_MAX_GIT_CONNECTIONS_PER_WORKSPACE, ADR078 §2; default 10, 0 disables).
	// Bounds one tenant's connection fan-in — and therefore the per-connection
	// GitHub round trips ListRepos makes.
	MaxConnections int
	// MaxWorkspacesPerInstallation is MaxConnections' mirror under N:N
	// (BEX_MAX_WORKSPACES_PER_GIT_INSTALLATION, ADR078 §2; default 10, 0
	// disables): how many workspaces ONE installation may serve, which is also
	// how wide a single push delivery can fan out (§4a).
	MaxWorkspacesPerInstallation int
	runtimeDetectionOnce         sync.Once
	runtimeDetectionCache        *core.TTLCache[RuntimeDetection]
	runtimeDetectionFlight       singleflight.Group
	// Public-repo commit resolution uses the anonymous GitHub API when no
	// installation exists, and smart HTTP for other public HTTPS Git hosts.
	// Both paths memoize burst successes and longer misses; GitHub's anonymous
	// quota is 60 req/h/IP (publicCommitCacheTTL).
	publicCommitOnce   sync.Once
	publicCommitCache  *core.TTLCache[cachedPublicCommit]
	publicCommitFlight singleflight.Group
	// recentCommitsCache holds a branch's commit list for the commit picker
	// (w2/m861) for recentCommitsTTL.
	recentCommitsCache core.TTLCache[[]store.CommitInfo]
	// repoEmptyCache holds whether a repository has no commits for
	// repoEmptyTTL (w4/m995).
	repoEmptyCache core.TTLCache[bool]
	// Test-only transport seam; production always uses the anonymous SSRF-guarded client.
	publicGitHTTPClient *http.Client
}

// cachedPublicCommit is one (repo, ref) resolve outcome. ok=false is a
// negative cache entry (404/403/outage) so private and missing look identical
// and do not burn the anonymous quota on every deploy open.
type cachedPublicCommit struct {
	info store.CommitInfo
	ok   bool
	// notFound is GitHub's "no such commit" for a public repository
	// (noSuchCommit), cached only briefly (publicCommitNotFoundTTL). On a
	// "git-head:" entry it is a host's answer that no public Git repository
	// is there (publicGitDefaultBranch).
	notFound bool
	// branch is a "git-head:" entry's default branch: the one a public Git
	// advertisement's HEAD names, "" when it names none.
	branch string
}

const (
	maxGitHubInventoryFanout   = 4
	runtimeDetectionCacheTTL   = 30 * time.Second
	runtimeDetectionUnknownTTL = 5 * time.Second
	repoTreeProbeTimeout       = 5 * time.Second
	// Public commit resolve (w4/m108 t004): short TTLs under GitHub's
	// unauthenticated 60 req/h/IP budget; a hung call must not delay deploy open.
	// A resolved tip pins the build, so a hit lasts only a burst of
	// lookups, such as a Blueprint's services built from one repository: a
	// longer memo built a commit from before the latest push (w5/152). A miss,
	// including a lookup the rate limit refused, leaves the build unpinned, on
	// the branch, and may last longer.
	publicCommitCacheTTL = 10 * time.Second
	publicCommitMissTTL  = 2 * time.Minute
	// publicCommitNotFoundTTL keeps a retried mistyped SHA from spending the
	// anonymous quota, while a commit pushed just after the refusal resolves
	// within half a minute (w8/280).
	publicCommitNotFoundTTL    = 30 * time.Second
	publicCommitResolveTimeout = 5 * time.Second
	// recentCommitsTTL lets a commit picker reopened at once skip the read,
	// while a push shows in the list seconds later (w2/m861).
	recentCommitsTTL = 10 * time.Second
	// repoEmptyTTL keeps the service pages' empty-repository read from
	// spending the anonymous quota on every poll, while a first push clears
	// the notice within seconds (w4/m995).
	repoEmptyTTL          = 10 * time.Second
	repoEmptyAnonymousTTL = 5 * time.Minute
)

// Connection is the neutral connection view every adapter renders. InstallURL is
// always populated (the connect CTA the human clicks); the rest are set only
// when Connected.
type Connection struct {
	Connected      bool   `json:"connected"`
	AccountLogin   string `json:"accountLogin,omitempty"`
	InstallationID int64  `json:"installationId,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	InstallURL     string `json:"installUrl"`
}

// configured reports whether both the GitHub App and the store are wired.
func (s *Service) configured() bool { return s.GitHub != nil && s.Store != nil }

// workspaceID is the store key for the caller's connection: the caller's tenant
// when the resolver finds one, else the single-workspace default.
// installURL is the app's install URL, or "" when the app is unconfigured.
func (s *Service) installURL() string {
	if s.GitHub == nil {
		return ""
	}
	return s.GitHub.InstallURL()
}

// CodeSessionRequired is the coded 403 returned when a non-browser-session
// caller (an API key, OAuth token, or background identity) invokes one of the
// browser-only GitHub connect, claim, or claim-selection verbs.
const CodeSessionRequired = "GIT_SESSION_REQUIRED"

// browserSession is core.RequireBrowserSession with GitHub's refusal. GitHub's
// OAuth/install callback arrives as a top-level browser GET carrying only the
// SameSite=Lax Kratos session cookie, and consumeCallbackProofs checks
// txn.Subject == caller, so any transaction or claim selection bound to an API
// key's Hydra client UUID (or a non-session caller) can never complete.
func browserSession(ctx context.Context) (core.Identity, error) {
	return core.RequireBrowserSession(ctx, CodeSessionRequired, "connecting GitHub requires a signed-in browser session")
}

// StartConnect returns the current connection state plus the install URL the
// admin clicks to install the app (and grant repos). Admin-only — connecting a
// workspace's GitHub is an admin action even though the record lands at the
// callback. ownerID ("" => the caller's default workspace, w6/m18) names the
// workspace to check/connect, membership-checked via core.WithWorkspace like
// every other explicit-target verb. The returned install URL carries that
// resolved workspace in a short-lived signed state credential, so GitHub's
// identity-less callback can safely record against the same workspace.
func (s *Service) StartConnect(ctx context.Context, ownerID string) (Connection, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return Connection{}, err
	}
	caller, err := browserSession(ctx)
	if err != nil {
		return Connection{}, err
	}
	if !s.configured() {
		return Connection{}, core.ErrGitHubUnavailable
	}
	// ADR078 §7: fail at start, not at the callback. With no verifier every
	// binding is guaranteed to 503 AFTER the user walks the whole GitHub flow —
	// refuse before minting a transaction for an unfinishable attempt.
	if err := s.verifierPreflight(); err != nil {
		return Connection{}, err
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	// Record WHO is starting this flow (w1/m67 F3). Without it the install URL is
	// a portable bearer credential for "bind an installation to this workspace":
	// an attacker could hand its own URL to a victim GitHub org admin, whose
	// genuine installation would then land in the attacker's workspace.
	installURL, err := s.statefulInstallURL(ctx, workspaceID, caller.Subject)
	if err != nil {
		return Connection{}, err
	}
	// The install URL is the only bindable (stateful) URL bex produces — it starts
	// a NEW connect, so it is what "Connect another account" uses too (ADR078 §3).
	// The returned Connected flag reflects whether the workspace already holds any
	// connection, but the URL always adds one.
	rows, err := s.Store.ListGitConnections(ctx, workspaceID)
	if err != nil {
		return Connection{}, err
	}
	if len(rows) == 0 {
		return Connection{Connected: false, InstallURL: installURL}, nil
	}
	conn := s.connectedView(rows[0])
	conn.InstallURL = installURL
	return conn, nil
}

// connectFromCallback is the sole installation-binding path, and it now requires
// THREE proofs that all name the same attempt (w1/m67 F3):
//
//  1. the signed state, carrying an opaque nonce;
//  2. a server-side transaction row for that nonce, atomically consumed here, that
//     records the bex subject and workspace the flow started with; and
//  3. the GitHub user OAuth code, proving the browser principal administers the
//     installation.
//
// Before (3) was tied to (2) by a shared subject, proofs (1) and (3) belonged to
// unrelated principals and were individually portable: an attacker's signed
// install URL, completed by a victim GitHub admin, bound the victim's
// installation to the attacker's workspace. The caller is the signed-in browser
// session ctx carries; it must equal the transaction's initiator. GitHub
// authorization codes are single-use, and the nonce now is too.
func (s *Service) connectFromCallback(ctx context.Context, nonce string, installationID int64, code string) (Connection, error) {
	txn, err := s.consumeCallbackProofs(ctx, nonce, code)
	if err != nil {
		return Connection{}, err
	}
	ok, err := s.Verifier.VerifyInstallationAdmin(ctx, code, installationID)
	if err != nil {
		return Connection{}, mapGitHubErr(err)
	}
	if !ok {
		return Connection{}, fmt.Errorf("%w: could not verify you administer this GitHub installation", core.ErrForbidden)
	}
	return s.connectWithWorkspace(ctx, txn.TenantID, installationID)
}

// consumeCallbackProofs is the shared, order-sensitive proof prologue of BOTH
// callback branches (install and claim) — one copy so a future fix to any proof
// cannot silently miss the other path:
//
//  1. configured + verifier guards (fail closed);
//  2. code and caller presence — the callback is a top-level GET navigation, so
//     the Lax-scoped bex session cookie does travel with it; no signed-in
//     browser session means we cannot know who is completing the flow and must
//     refuse (an API key or OAuth token cannot finish a browser flow);
//  3. atomic nonce consumption FIRST — single-use whatever happens next, so a
//     failed or probed callback cannot be retried against a different target;
//  4. initiator == caller (w1/m67 F3);
//  5. fresh can_manage on the transaction's workspace, decided for the caller
//     itself — the callback can arrive minutes after StartConnect/StartClaim,
//     and a demotion or a change to the workspace's login requirements inside
//     that window must not still bind (codex round-15 #3). Authz nil still
//     allows (local/dev).
//
// The caller keeps only its installation-resolution tail (verify the browser-
// supplied id for install; resolve server-side for claim).
func (s *Service) consumeCallbackProofs(ctx context.Context, nonce, code string) (store.GitHubConnectTransaction, error) {
	if !s.configured() || s.Verifier == nil {
		return store.GitHubConnectTransaction{}, core.ErrGitHubUnavailable
	}
	if strings.TrimSpace(code) == "" {
		return store.GitHubConnectTransaction{}, fmt.Errorf("%w: GitHub user authorization code is required", core.ErrBadRequest)
	}
	caller, err := core.RequireBrowserSession(ctx, CodeSessionRequired, "sign in to bex before completing the GitHub connection")
	if err != nil {
		return store.GitHubConnectTransaction{}, err
	}
	txn, err := s.Store.ConsumeGitHubConnectTransaction(ctx, nonce)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.GitHubConnectTransaction{}, fmt.Errorf("%w: this GitHub connect link has expired or was already used; start again from bex", core.ErrForbidden)
		}
		return store.GitHubConnectTransaction{}, err
	}
	if txn.Subject != caller.Subject {
		return store.GitHubConnectTransaction{}, fmt.Errorf("%w: this GitHub connect link was started by a different bex user", core.ErrForbidden)
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(txn.TenantID)); err != nil {
		return store.GitHubConnectTransaction{}, err
	}
	return txn, nil
}

// Claim is StartClaim's result: the GitHub OAuth authorize URL that starts the
// ADR078 §3a claim flow for an already-installed account.
type Claim struct {
	ClaimURL string `json:"claimUrl"`
}

// claimSelectionTTL bounds how long an ambiguous claim's proved candidate set
// stays offered. Short: the human is mid-flow, sitting in front of the picker.
const claimSelectionTTL = 5 * time.Minute

// Bounded claim-callback failures (ADR078 §3a) — mapped to fixed git_error codes
// in rest.go; the messages are safe for the JSON (no-dashboard) mode.
//
// Both messages were rewritten for N:N (w2/m162). The old no-claimable copy said
// "install the bex GitHub App on the account first", which after §2 is advice for
// a state that can no longer arise from being bound elsewhere — the App is
// installed; the claim just found nothing this user administers. The old
// ambiguity copy told the user to uninstall the extras; the remedy is now to pick
// one, and errAmbiguousClaim survives only for the case where the selection could
// not be recorded at all.
var (
	errNoClaimableInstallation = fmt.Errorf("%w: no GitHub account you administer was found; check that you authorized the right GitHub user, or install the bex GitHub App on the account first", core.ErrBadRequest)
	errAmbiguousClaim          = fmt.Errorf("%w: several GitHub accounts you administer were found and the choice could not be recorded; start the claim again", core.ErrBadRequest)
	errClaimSelectionGone      = fmt.Errorf("%w: this GitHub account choice has expired or was already used; start the claim again", core.ErrForbidden)
)

// claimSelectionRequiredError is not a failure — it is the ambiguous branch
// SUCCEEDING into a deferred choice. It carries the selection id so the callback
// can redirect the browser to the picker instead of a dead-end error code.
type claimSelectionRequiredError struct{ SelectionID string }

func (e *claimSelectionRequiredError) Error() string {
	return "github claim: several administered installations; selection " + e.SelectionID + " is pending"
}

// verifierPreflight is ADR078 §7: connect/claim starts refuse immediately when
// the installation-admin verifier is unconfigured, because the callback would
// fail closed anyway — after the user completed the whole GitHub round trip.
func (s *Service) verifierPreflight() error {
	if s.Verifier == nil {
		return fmt.Errorf("%w: GitHub App OAuth verification is not configured (BEX_GITHUB_APP_CLIENT_ID/BEX_GITHUB_APP_CLIENT_SECRET); ask your platform operator", core.ErrGitHubUnavailable)
	}
	return nil
}

// ClaimOptions are StartClaim's optional start-time choices. Both ride the
// server-side transaction row, never the signed state (w1/m67 F3).
type ClaimOptions struct {
	// InstallationID (0 = unspecified) is the start-time selector (ADR078 §3a):
	// it NARROWS the candidate set the callback proves. It is not trusted as an
	// input — an installation the authorizing GitHub user does not administer
	// never becomes a candidate no matter what is named here.
	InstallationID int64
	// Chooser is the single connect entry (ADR078 §3b, w1/m526): the callback
	// always hands the proved set to the account chooser — zero, one or several
	// candidates — and never binds on its own. Off, a sole candidate binds as
	// §3a describes, so existing claimGit clients are unchanged.
	Chooser bool
}

// StartClaim begins the ADR078 §3a claim flow: bind an installation that ALREADY
// exists on GitHub (the direct-install case) to ownerID's workspace ("" => the
// caller's default). GitHub strips the signed state from the install URL for
// already-installed accounts, so the claim rides the OAuth user-authorization
// flow instead — the one flow that always preserves state — and the callback
// resolves the installation server-side from the authorizing user's admin set.
// Admin-only, same transaction record as StartConnect (w1/m67 F3).
// authorizeStartClaim is StartClaim's head for the REST adapter, which must
// judge the installationId/chooser query arguments before calling the verb:
// it authorizes can_manage in the named workspace first, so an unauthorized
// caller reads the authz refusal, never a 400 naming which argument was
// wrong. The deferred audit keeps an allowed head silent — StartClaim's
// Authorize records the one row — while a denial is written at once under
// the verb's own name.
func (s *Service) authorizeStartClaim(ctx context.Context, ownerID string) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "github.StartClaim", core.RelCanManage); err != nil {
		return ctx, err
	}
	if _, err := browserSession(ctx); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func (s *Service) StartClaim(ctx context.Context, ownerID string, opts ClaimOptions) (Claim, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return Claim{}, err
	}
	caller, err := browserSession(ctx)
	if err != nil {
		return Claim{}, err
	}
	if !s.configured() {
		return Claim{}, core.ErrGitHubUnavailable
	}
	if err := s.verifierPreflight(); err != nil {
		return Claim{}, err
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	token, err := s.mintConnectState(ctx, workspaceID, caller.Subject, opts)
	if err != nil {
		return Claim{}, err
	}
	return Claim{ClaimURL: s.Verifier.AuthorizeURL() + "&state=" + url.QueryEscape(token)}, nil
}

// claimFromCallback is the claim flow's callback half: it arrives with code +
// state and NO installation_id (that absence is what selects this branch), runs
// the identical proof sequence as connectFromCallback — consume the single-use
// nonce, match the initiator, fresh can_manage — and then resolves the
// installation server-side from this app's installations the code's user
// ADMINISTERS.
//
// ADR078 §3a (2026-09-16): the old "and not already bound to ANY workspace"
// filter is GONE. Under N:N (§2) being bound elsewhere no longer disqualifies an
// installation, because this callback carries a full, independent proof that the
// human administers it — so the previous behaviour (drop it, then report
// "install the App first") was both wrong and actively misleading. What survives
// is scoped to this transaction's own workspace: a binding this workspace
// already holds stays a candidate, making a repeated claim idempotent.
//
// A start-time installation id NARROWS the proved set and can never add to it.
// Ambiguity is no longer a dead end: the proved set is handed to the human as a
// single-use selection (errClaimSelectionRequired) rather than discarded.
//
// In chooser mode every proved set goes to the chooser (see ClaimOptions).
func (s *Service) claimFromCallback(ctx context.Context, nonce, code string) (Connection, error) {
	txn, err := s.consumeCallbackProofs(ctx, nonce, code)
	if err != nil {
		return Connection{}, err
	}
	admined, err := s.Verifier.ClaimableInstallations(ctx, code)
	if err != nil {
		return Connection{}, mapGitHubErr(err)
	}
	candidates := make([]Installation, 0, len(admined))
	for _, inst := range admined {
		// The client-supplied id intersects the server-proved set; it is never a
		// source of candidates, only a filter over them.
		if txn.InstallationID > 0 && inst.ID != txn.InstallationID {
			continue
		}
		candidates = append(candidates, inst)
	}
	if txn.Chooser {
		return Connection{}, s.offerClaimSelection(ctx, txn, candidates)
	}
	switch len(candidates) {
	case 0:
		return Connection{}, errNoClaimableInstallation
	case 1:
		return s.connectWithWorkspace(ctx, txn.TenantID, candidates[0].ID)
	default:
		return Connection{}, s.offerClaimSelection(ctx, txn, candidates)
	}
}

// offerClaimSelection persists an ambiguous claim's ALREADY-PROVED candidate set
// and returns the sentinel that routes the browser to the picker (ADR078 §3a).
//
// The dashboard cannot know any installation id before the OAuth round trip — the
// set is only discoverable with the user token minted from the single-use code —
// so discarding it here is what made ambiguity unresolvable. Every proof has
// already run for every member: state, nonce, initiator, fresh can_manage, and
// VerifyInstallationAdmin. The row is a memo of that, not a substitute for it:
// subject-bound, workspace-bound, single-use, short-lived, and closed to ids
// outside the set. The OAuth code is spent and deliberately not stored.
//
// A failure to persist degrades to the ordinary bounded ambiguity error rather
// than inventing a binding.
func (s *Service) offerClaimSelection(ctx context.Context, txn store.GitHubConnectTransaction, candidates []Installation) error {
	selectionID := id.New(id.GitClaimSelection)
	rows := make([]store.GitHubClaimCandidate, 0, len(candidates))
	for _, inst := range candidates {
		rows = append(rows, store.GitHubClaimCandidate{InstallationID: inst.ID, AccountLogin: inst.AccountLogin})
	}
	if err := s.Store.CreateGitHubClaimSelection(ctx, store.GitHubClaimSelection{
		ID:          selectionID,
		WorkspaceID: txn.TenantID,
		Subject:     txn.Subject,
		Candidates:  rows,
		ExpiresAt:   s.Now().Add(claimSelectionTTL),
	}); err != nil {
		log.Printf("github claim: could not record selection for workspace %s: %v", txn.TenantID, err)
		if len(candidates) > 1 {
			return errAmbiguousClaim
		}
		// A chooser-mode set of zero or one: nothing was ambiguous, the choice
		// just could not be recorded, so say neither "several" nor "none".
		return fmt.Errorf("github claim: record selection: %w", err)
	}
	return &claimSelectionRequiredError{SelectionID: selectionID}
}

// ClaimCandidate is one option the picker renders.
type ClaimCandidate struct {
	InstallationID int64  `json:"installationId"`
	AccountLogin   string `json:"accountLogin"`
	// Connected reports that this installation is already bound to the
	// selection's workspace (ADR078 §3b): the chooser marks it rather than
	// offering it as a new bind. Computed on read from the workspace's own
	// bindings; it grants nothing, and selecting it stays idempotent.
	Connected bool `json:"connected"`
}

// ClaimSelection is the picker's view of an outstanding ambiguous claim.
type ClaimSelection struct {
	ID         string           `json:"id"`
	Candidates []ClaimCandidate `json:"candidates"`
	ExpiresAt  string           `json:"expiresAt"`
}

// GetClaimSelection renders an outstanding selection for the picker WITHOUT
// consuming it. Admin-gated on ownerID's workspace — or, with no ownerID, on the
// workspace the selection itself was started for (w4/m172, scopeSelection) — and
// subject-matched on top: a selection id is a name, not a capability, so it
// reveals its candidates only to the bex user who started the claim, inside the
// workspace that claim was for. Unknown, expired, foreign-workspace and
// foreign-subject selections are all refused identically.
func (s *Service) GetClaimSelection(ctx context.Context, ownerID, selectionID string) (ClaimSelection, error) {
	ctx, err := s.scopeSelection(ctx, ownerID, selectionID)
	if err != nil {
		return ClaimSelection{}, err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return ClaimSelection{}, err
	}
	caller, err := browserSession(ctx)
	if err != nil {
		return ClaimSelection{}, err
	}
	sel, err := s.loadSelection(ctx, caller.Subject, selectionID)
	if err != nil {
		return ClaimSelection{}, err
	}
	out := ClaimSelection{
		ID:        sel.ID,
		ExpiresAt: sel.ExpiresAt.UTC().Format(time.RFC3339),
		// Empty-but-non-nil: candidates is a declared array, and `append` onto a
		// nil slice leaves it nil ⇒ `null` on the wire (w4/m116/t006).
		Candidates: make([]ClaimCandidate, 0, len(sel.Candidates)),
	}
	bound, err := s.Store.ListGitConnections(ctx, sel.WorkspaceID)
	if err != nil {
		return ClaimSelection{}, err
	}
	connected := make(map[int64]bool, len(bound))
	for _, row := range bound {
		connected[row.InstallationID] = true
	}
	for _, c := range sel.Candidates {
		out.Candidates = append(out.Candidates, ClaimCandidate{
			InstallationID: c.InstallationID,
			AccountLogin:   c.AccountLogin,
			Connected:      connected[c.InstallationID],
		})
	}
	return out, nil
}

// SelectClaim completes an ambiguous claim by binding one installation the
// callback already proved. Admin-gated on ownerID's workspace, or with no
// ownerID on the selection's own workspace (w4/m172, scopeSelection).
//
// SECURITY: this grants nothing the callback had not established. can_manage is
// re-checked NOW rather than inherited from the callback (a demotion inside the
// selection window must not still bind), the presenting subject must equal the
// initiator, the selection's workspace must be the authorized one, and the
// installation must be a member of the stored set — so the client chooses among
// proved options and can never introduce a new one. Every one of those checks
// runs on a PEEK; only once all pass is the selection consumed atomically (so a
// replay finds nothing). A refused call — wrong workspace, wrong subject, no
// can_manage, out-of-set choice — therefore never spends the caller's pending
// choice (w4/m172: consuming first let a call routed to the wrong workspace
// destroy the selection and then report it gone).
// authorizeSelectClaim is SelectClaim's head for the REST adapter, which
// must judge installationId's presence before calling the verb: it routes
// the selection's workspace and authorizes can_manage first, in the verb's
// own order, so an unauthorized caller reads the authz refusal, never the
// argument's 400. The deferred audit keeps an allowed head silent —
// SelectClaim's Authorize records the one row — while a denial is written
// at once under the verb's own name. Routing only peeks (scopeSelection),
// so a refused head never spends the pending choice.
func (s *Service) authorizeSelectClaim(ctx context.Context, ownerID, selectionID string) (context.Context, error) {
	ctx, err := s.scopeSelection(ctx, ownerID, selectionID)
	if err != nil {
		return ctx, err
	}
	if err := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "github.SelectClaim", core.RelCanManage); err != nil {
		return ctx, err
	}
	if _, err := browserSession(ctx); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func (s *Service) SelectClaim(ctx context.Context, ownerID, selectionID string, installationID int64) (Connection, error) {
	ctx, err := s.scopeSelection(ctx, ownerID, selectionID)
	if err != nil {
		return Connection{}, err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return Connection{}, err
	}
	caller, err := browserSession(ctx)
	if err != nil {
		return Connection{}, err
	}
	sel, err := s.loadSelection(ctx, caller.Subject, selectionID)
	if err != nil {
		return Connection{}, err
	}
	if !selectionOffers(sel, installationID) {
		return Connection{}, fmt.Errorf("%w: that GitHub account is not one of this claim's options", core.ErrBadRequest)
	}
	spent, err := s.Store.ConsumeGitHubClaimSelection(ctx, selectionID)
	if errors.Is(err, store.ErrNotFound) {
		return Connection{}, errClaimSelectionGone // a concurrent select won the race
	}
	if err != nil {
		return Connection{}, err
	}
	// The consumed row is the authority for the bind: re-hold it to the checks
	// the peek passed, so nothing between peek and consume can widen the grant.
	if spent.Subject != sel.Subject || spent.WorkspaceID != sel.WorkspaceID || !selectionOffers(spent, installationID) {
		return Connection{}, errClaimSelectionGone
	}
	return s.connectWithWorkspace(ctx, spent.WorkspaceID, installationID)
}

// selectionOffers reports whether installationID is one of sel's proved options.
func selectionOffers(sel store.GitHubClaimSelection, installationID int64) bool {
	for _, c := range sel.Candidates {
		if c.InstallationID == installationID {
			return true
		}
	}
	return false
}

// scopeSelection picks the workspace a selection verb acts in (w4/m172): an
// explicit ownerID as before, else the workspace the selection was started for —
// so a claim begun in a non-default workspace completes without ?ownerId=. Only
// the initiating subject's own selection routes; any other (unknown, expired,
// foreign subject) stays on the default path, where loadSelection refuses it
// with the same errClaimSelectionGone; so does one in a workspace the caller
// has left (ScopeByVisibleID). Peek only: routing never consumes.
func (s *Service) scopeSelection(ctx context.Context, ownerID, selectionID string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.configured() {
		owner = func(ctx context.Context) ([]string, error) {
			ident, err := browserSession(ctx)
			if err != nil {
				return nil, nil
			}
			sel, err := s.Store.GetGitHubClaimSelection(ctx, selectionID)
			if err != nil {
				return store.OwnerWorkspaces("", err)
			}
			if sel.Subject != ident.Subject {
				return nil, nil
			}
			return []string{sel.WorkspaceID}, nil
		}
	}
	// A selection is the caller's own short-lived row: one in a workspace they
	// have left is out of their sight and reads as gone, like an expired one.
	return s.ScopeByVisibleID(ctx, ownerID, owner)
}

// loadSelection is the shared guard of both selection verbs — one copy so the
// read and the write cannot drift on who may see a pending choice. It only
// PEEKS; SelectClaim consumes afterwards, once every check has passed. Unknown,
// expired, foreign-subject and foreign-workspace all collapse to one
// indistinguishable refusal, so a selection id cannot be probed.
func (s *Service) loadSelection(ctx context.Context, caller, selectionID string) (store.GitHubClaimSelection, error) {
	if !s.configured() {
		return store.GitHubClaimSelection{}, core.ErrGitHubUnavailable
	}
	sel, err := s.Store.GetGitHubClaimSelection(ctx, selectionID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.GitHubClaimSelection{}, errClaimSelectionGone
		}
		return store.GitHubClaimSelection{}, err
	}
	if sel.Subject != caller || sel.WorkspaceID != s.WorkspaceOrDefault(ctx) {
		return store.GitHubClaimSelection{}, errClaimSelectionGone
	}
	return sel, nil
}

// connectWithWorkspace records a connection for the workspace authenticated by
// a verified state credential. It deliberately is not an exported service verb:
// it has no caller Identity to authorize, and must only be called by the callback
// after the initiator, installation-admin, and current can_manage proofs succeed.
func (s *Service) connectWithWorkspace(ctx context.Context, workspaceID string, installationID int64) (Connection, error) {
	if !s.configured() {
		return Connection{}, core.ErrGitHubUnavailable
	}
	if workspaceID == "" || installationID <= 0 {
		return Connection{}, core.ErrBadRequest
	}
	inst, err := s.GitHub.GetInstallation(ctx, installationID)
	if err != nil {
		return Connection{}, mapGitHubErr(err)
	}
	// SECURITY: the same-pair reconnect exemption, BOTH quota admissions, and the
	// insert are one store transaction. A standalone count here lets two callbacks
	// at limit-1 both pass and exceed the configured bound.
	row, err := s.Store.BindGitConnection(ctx, store.GitConnection{
		WorkspaceID:    workspaceID,
		InstallationID: installationID,
		AccountLogin:   inst.AccountLogin,
	}, s.MaxConnections, s.MaxWorkspacesPerInstallation)
	if err != nil {
		var limit *store.GitConnectionLimitError
		if errors.As(err, &limit) {
			return Connection{}, core.NewConflictError("GIT_CONNECTION_LIMIT",
				fmt.Sprintf("workspace already has %d connected GitHub installations (limit %d); disconnect one or raise the limit", limit.Count, limit.Limit),
				map[string]any{"count": limit.Count, "limit": limit.Limit})
		}
		// The mirror cap (ADR078 §2): how many workspaces one installation serves,
		// which is also how wide a single push delivery can fan out (§4a).
		var wsLimit *store.GitInstallationWorkspaceLimitError
		if errors.As(err, &wsLimit) {
			return Connection{}, core.NewConflictError("GIT_INSTALLATION_WORKSPACE_LIMIT",
				fmt.Sprintf("this GitHub account already serves %d workspaces (limit %d); disconnect it from one or raise the limit", wsLimit.Count, wsLimit.Limit),
				map[string]any{"count": wsLimit.Count, "limit": wsLimit.Limit})
		}
		return Connection{}, err
	}
	return s.connectedView(row), nil
}

// GetConnection returns ownerID's connection status ("" => the caller's default
// workspace, w6/m18) from the workspace's oldest connection (ADR078): agent
// sessions read it for their GitHub readiness. "Not connected" is a valid
// state, not an error, and (ADR078 §3) carries NO install URL: the bare, stateless URL is no longer
// advertised as a connect CTA — only the connectGit mutation mints a bindable
// (stateful) one. A connected row keeps its install URL as a "configure grants on
// GitHub" deep link. Member read.
func (s *Service) GetConnection(ctx context.Context, ownerID string) (Connection, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return Connection{}, err
	}
	if !s.configured() {
		return Connection{}, core.ErrGitHubUnavailable
	}
	row, err := s.Store.GetGitConnection(ctx, s.WorkspaceOrDefault(ctx))
	if errors.Is(err, store.ErrNotFound) {
		return Connection{Connected: false}, nil
	}
	if err != nil {
		return Connection{}, err
	}
	return s.connectedView(row), nil
}

// ListConnections returns every GitHub installation ownerID's workspace has
// connected ("" => the caller's default workspace), oldest first — the
// multi-account surface (ADR078 §5). An empty slice (never an error) means no
// connection; the caller starts one through the connectGit mutation. Each row's
// InstallURL is the bare "configure grants on GitHub" deep link. Member read.
func (s *Service) ListConnections(ctx context.Context, ownerID string) ([]Connection, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	if !s.configured() {
		return nil, core.ErrGitHubUnavailable
	}
	rows, err := s.Store.ListGitConnections(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.connectedView(row))
	}
	return out, nil
}

// Disconnect removes one of ownerID's connections. installationID names the
// exact connection to remove; with no ownerID it acts in the workspace that
// connection is bound in (w4/m172, scopeInstallation) rather than the caller's
// default, so a member of several workspaces disconnects any of theirs by id.
// 0 targets the sole connection of ownerID's workspace ("" => the caller's
// default, w6/m18), as disconnectGit without an installationId asks, and is
// refused with ErrConflict when the workspace holds several — an ambiguous "disconnect" must not silently
// pick one. Idempotent: disconnecting when not connected is a no-op success, and
// an installation bound only in workspaces the caller is not a member of answers
// that SAME no-op (deleting nothing), so the verb is no existence oracle.
// Admin-only.
// authorizeDisconnect is Disconnect's head for the REST adapter, which must
// judge the path installationId before calling the verb: it scopes the
// workspace and authorizes can_manage first, in the verb's own order, so an
// unauthorized caller reads the authz refusal, never the id's 400. The
// deferred audit keeps an allowed head silent — Disconnect's Authorize
// records the one row — while a denial is written at once under the verb's
// own name. A garbled id reaches the head as 0 (the verb's own
// sole-connection form), so with no ownerID it scopes the caller's default
// workspace — the only workspace an unparseable id can name.
func (s *Service) authorizeDisconnect(ctx context.Context, ownerID string, installationID int64) (context.Context, error) {
	ctx, err := s.scopeInstallation(ctx, ownerID, installationID)
	if err != nil {
		return ctx, err
	}
	if err := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "github.Disconnect", core.RelCanManage); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func (s *Service) Disconnect(ctx context.Context, ownerID string, installationID int64) error {
	ctx, err := s.scopeInstallation(ctx, ownerID, installationID)
	if err != nil {
		return err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return err
	}
	if !s.configured() {
		return core.ErrGitHubUnavailable
	}
	workspace := s.WorkspaceOrDefault(ctx)
	if installationID <= 0 {
		rows, err := s.Store.ListGitConnections(ctx, workspace)
		if err != nil {
			return err
		}
		switch len(rows) {
		case 0:
			return nil // idempotent no-op
		case 1:
			installationID = rows[0].InstallationID
		default:
			return fmt.Errorf("%w: this workspace has multiple GitHub connections; specify which installation to disconnect", core.ErrConflict)
		}
	}
	err = s.Store.DeleteGitConnection(ctx, workspace, installationID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// scopeInstallation picks the workspace a by-installation verb acts in
// (w4/m172). An installation may be bound in several workspaces (ADR078 §2,
// N:N); core.Base.ScopeByVisibleID chooses among the bindings the caller can
// see. A GitHub installation id is not a bex id but GitHub's enumerable
// integer, so bindings only in foreign workspaces stay unrouted: the default
// path then finds nothing, exactly as for an installation bound nowhere — the
// idempotent no-op rather than ADR072's typed-id 403.
func (s *Service) scopeInstallation(ctx context.Context, ownerID string, installationID int64) (context.Context, error) {
	var owner core.ResourceOwner
	if s.configured() && installationID > 0 {
		owner = func(ctx context.Context) ([]string, error) {
			rows, err := s.Store.GitConnectionsByInstallation(ctx, installationID)
			if err != nil {
				return nil, err
			}
			workspaces := make([]string, 0, len(rows))
			for _, row := range rows {
				workspaces = append(workspaces, row.WorkspaceID)
			}
			return workspaces, nil
		}
	}
	return s.ScopeByVisibleID(ctx, ownerID, owner)
}

// repoReadRelation gates every read of GitHub data through the workspace's
// installations for a repository the caller names or lists: the repository
// list, a repository's branches, its tree and the runtime read from it. Those
// reach private repositories no service here deploys, so they need the role
// that can use the answer, the one that creates or repoints a service or
// starts an agent session (developer and up), not the viewer who may only
// look at what the workspace already runs. Until 2026-11-22 they were member
// reads, and a viewer could list every private repository of every connected
// account. Connection status (GetConnection, ListConnections) stays a member
// read: it names accounts, not repositories.
const repoReadRelation = core.RelCanCreate

// ListRepos returns the repositories across ALL of ownerID's connected
// installations ("" => the caller's default workspace, w6/m18; private included),
// each annotated with the GitHub account it came from so the picker can group by
// account (ADR078 §4). With no connection the list is empty (not an error). One
// GitHub round trip per connection, run through a fixed worker pool; a single
// connection's failure degrades that account's slice (logged) rather than
// failing the whole list.
//
// Developer and up (repoReadRelation): the list names every private repository
// the workspace's installations grant, deployed here or not.
func (s *Service) ListRepos(ctx context.Context, ownerID string) ([]Repo, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, repoReadRelation); err != nil {
		return nil, err
	}
	if !s.configured() {
		return nil, core.ErrGitHubUnavailable
	}
	rows, err := s.Store.ListGitConnections(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	perConn := make([][]Repo, len(rows))
	errs := make([]error, len(rows))
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := min(maxGitHubInventoryFanout, len(rows))
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if err := ctx.Err(); err != nil {
					errs[i] = err
					continue
				}
				row := rows[i]
				repos, err := s.GitHub.ListRepos(ctx, row.InstallationID)
				if err != nil {
					errs[i] = mapGitHubErr(err)
					continue
				}
				for j := range repos {
					repos[j].AccountLogin = row.AccountLogin
					repos[j].InstallationID = row.InstallationID
				}
				perConn[i] = repos
			}
		}()
	}
	for i := range rows {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	// A dead/permission-changed installation must not blank out the OTHER
	// accounts' repos: when at least one connection returned repos, degrade the
	// failed ones (logged) and serve what we have. But if EVERY connection failed
	// (the single-connection GitHub-outage case included), surface the error
	// rather than a misleading empty list — this keeps a one-connection workspace
	// byte-identical to the pre-ADR078 behavior.
	failed, total := 0, 0
	var firstErr error
	for i, e := range errs {
		if e != nil {
			failed++
			if firstErr == nil {
				firstErr = e
			}
			log.Printf("github ListRepos: connection account=%s failed: %v", rows[i].AccountLogin, e)
			continue
		}
		total += len(perConn[i])
	}
	// len(rows) > 0 guards the zero-connection case: with no rows, failed == 0 ==
	// len(rows) would otherwise read as "all failed" and return a nil error+slice.
	if len(rows) > 0 && failed == len(rows) {
		return nil, firstErr
	}
	out := make([]Repo, 0, total)
	for _, repos := range perConn {
		out = append(out, repos...)
	}
	return out, nil
}

// ListBranches returns the branch names of repoURL for ownerID's connected
// installation ("" => the caller's default workspace). It degrades to an empty
// list — never an error — for a non-github.com repo, no connection, or a repo
// the installation can't see, so the dashboard falls back to free-text branch
// entry (w5/m54). Developer and up, like ListRepos.
func (s *Service) ListBranches(ctx context.Context, ownerID, repoURL string) ([]string, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, repoReadRelation); err != nil {
		return nil, err
	}
	if !s.configured() {
		return nil, core.ErrGitHubUnavailable
	}
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return []string{}, nil // non-GitHub repo => free-text fallback
	}
	row, err := s.Store.GetGitConnectionByOwner(ctx, s.WorkspaceOrDefault(ctx), owner)
	if errors.Is(err, store.ErrNotFound) {
		return []string{}, nil // no connection for this repo's account => free-text fallback
	}
	if err != nil {
		return nil, err
	}
	branches, err := s.GitHub.ListBranches(ctx, row.InstallationID, owner, repo)
	if err != nil {
		return nil, mapGitHubErr(err)
	}
	if branches == nil {
		branches = []string{}
	}
	return branches, nil
}

// RepoTreeProbe is the typed result of the best-effort repository listing used
// by runtime detection: every file of the directory in a connected repository,
// and of a public one no connection covers only the runtime manifests, the
// names bex asks about (publicRepoManifests). Unknown is deliberately data, not
// an error: a missing directory, empty repository, rate limit, or GitHub outage
// must leave the create wizard on its existing manual runtime selection path.
type RepoTreeProbe struct {
	Entries []RepoTreeEntry
	Unknown bool
}

type repoTreeTarget struct {
	workspaceID string
	owner       string // of a github.com repository, as repo is
	repo        string
	elsewhere   publicBlueprintSource // a gitlab.com or bitbucket.org repository's, else zero
	branch      string                // "" is the repository's default branch
	rootDir     string
}

func (t repoTreeTarget) cacheKey() string {
	return strings.Join([]string{t.workspaceID, t.repository(), t.branch, t.rootDir}, "\x00")
}

// repository names the target's repository with its host.
func (t repoTreeTarget) repository() string {
	if t.elsewhere.host != "" {
		return t.elsewhere.host + "/" + t.elsewhere.path
	}
	return "github.com/" + t.owner + "/" + t.repo
}

func (s *Service) repoTreeTarget(ctx context.Context, repoURL, branch, rootDir string) (repoTreeTarget, bool, error) {
	rootDir = store.NormalizeRootDir(strings.TrimSpace(rootDir))
	if problem := store.RootDirProblem(rootDir); problem != "" {
		return repoTreeTarget{}, false, fmt.Errorf("%w: rootDir %s", core.ErrBadRequest, problem)
	}
	branch = strings.TrimSpace(branch)
	if branch != "" && !core.ValidGitRefName(branch) {
		return repoTreeTarget{}, false, nil
	}
	target := repoTreeTarget{workspaceID: s.WorkspaceOrDefault(ctx), branch: branch, rootDir: rootDir}
	var ok bool
	if target.owner, target.repo, ok = githubOwnerRepo(repoURL); ok {
		return target, true, nil
	}
	var err error
	target.elsewhere, err = parsePublicBlueprintSource(repoURL)
	return target, err == nil, nil // any other host is never asked
}

// ProbeRepoTree returns the immediate files at rootDir on branch ("" for the
// default one) of a github.com repository: through ownerID's connection for its
// account, else as anyone reads a public one (RepoTreeProbe). A gitlab.com or
// bitbucket.org repository is read the second way only. Developer and up, like
// ListRepos and ListBranches. Expected probe failures collapse to Unknown
// so transport adapters never need to understand GitHub's rate-limit or
// contents dialect, and a private repository no connection covers answers as a
// missing one does.
func (s *Service) ProbeRepoTree(ctx context.Context, ownerID, repoURL, branch, rootDir string) (RepoTreeProbe, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, repoReadRelation); err != nil {
		return RepoTreeProbe{}, err
	}
	target, ok, err := s.repoTreeTarget(ctx, repoURL, branch, rootDir)
	if err != nil {
		return RepoTreeProbe{}, err
	}
	if !ok {
		return RepoTreeProbe{Unknown: true}, nil
	}
	return s.probeRepoTree(ctx, target)
}

func (s *Service) probeRepoTree(ctx context.Context, target repoTreeTarget) (RepoTreeProbe, error) {
	ctx, cancel := context.WithTimeout(ctx, repoTreeProbeTimeout)
	defer cancel()
	if target.elsewhere.host == "" && s.configured() {
		row, err := s.Store.GetGitConnectionByOwner(ctx, target.workspaceID, target.owner)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return RepoTreeProbe{}, err
		}
		if err == nil {
			entries, err := s.connectedRepoTree(ctx, row.InstallationID, target)
			if err == nil {
				return probeOfFiles(entries), nil
			}
			if !repoReadRefused(err) {
				return RepoTreeProbe{Unknown: true}, nil
			}
		}
	}
	return probeOfFiles(s.publicRepoManifests(ctx, target)), nil
}

func (s *Service) connectedRepoTree(ctx context.Context, installationID int64, target repoTreeTarget) ([]RepoTreeEntry, error) {
	tok, err := s.GitHub.MintInstallationToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	return s.GitHub.ListRepoTree(ctx, tok.Token, target.owner, target.repo, target.rootDir, target.branch)
}

// repoReadRefused reports whether err is GitHub's answer that an installation
// cannot read a repository: its grant leaves it out, or the installation is
// gone. The repository may still be public. A rate limit or an outage says
// nothing about it.
func repoReadRefused(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.RateLimited {
		return false
	}
	switch apiErr.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return true
	}
	return false
}

func probeOfFiles(entries []RepoTreeEntry) RepoTreeProbe {
	files := make([]RepoTreeEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Type == "file" && entry.Name != "" {
			files = append(files, entry)
		}
	}
	if len(files) == 0 {
		return RepoTreeProbe{Unknown: true}
	}
	return RepoTreeProbe{Entries: files}
}

// githubOwnerRepo extracts owner + repo when repoURL is a real github.com origin.
// ok=false for anything else, so the caller degrades to free-text branch entry
// (ListBranches) or a public/anonymous clone with no token (cloneToken).
//
// SECURITY (w1/m65 F1, hardened): this is an ORIGIN-VALIDATION control, not a
// string-comparison key, so it must not reuse core.CanonicalRepo, which drops
// what decides an origin (the scheme, userinfo) and keeps any path. It parses
// the URL structurally: an HTTPS URL must have Hostname exactly github.com, no
// userinfo, the default port and a path of exactly owner/repo, each a name
// GitHub can have (splitOwnerRepo); a GitHub SSH
// spelling is matched against its fixed prefix
// (appv1alpha1.GitHubSSHRepoPrefixes) and checked as the URL every operator
// fetch plane fetches in its place, appv1alpha1.GitHubHTTPSRepo (w8/130), so it
// mints exactly like HTTPS. Any other non-HTTPS URL never mints. Every read
// that picks the GitHub API over a host's public Git asks it too (onGitHub).
func githubOwnerRepo(repoURL string) (owner, repo string, ok bool) {
	s := appv1alpha1.GitHubHTTPSRepo(strings.TrimSpace(repoURL))
	if !strings.Contains(s, "://") {
		return "", "", false
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", false
	}
	switch {
	case !strings.EqualFold(u.Scheme, "https"):
		return "", "", false
	case u.User != nil: // no userinfo — reject the `x@github.com` / `github.com@evil` tricks
		return "", "", false
	case !strings.EqualFold(u.Hostname(), "github.com"):
		return "", "", false
	case u.Port() != "": // only the default HTTPS port
		return "", "", false
	case u.RawQuery != "" || u.Fragment != "":
		return "", "", false
	}
	return splitOwnerRepo(u.EscapedPath())
}

// installationResolver adapts Service to apps.InstallationResolver. Like
// tokenSource, it is a SEPARATE type (not a Service method) on purpose: the git
// push webhook authenticates by HMAC signature, not an Authorize call, so
// exposing this as an exported Service verb would (rightly) trip
// TestAuthzGuardsEveryVerb. The adapter keeps that trust boundary explicit.
type installationResolver struct{ s *Service }

// WorkspacesForInstallation resolves every workspace that has PROVED a binding
// for a GitHub App installation id, so the git push webhook can confine an
// app-signed delivery to exactly that set (codex #7, ADR057 round-6 #9, restated
// for N:N in ADR078 §4a).
//
// An EMPTY result — no bindings, or the control-plane store is off — means the
// webhook acts on nothing. It must never be read as "unscoped": that is the
// fail-closed property, and it is unchanged by N:N, which alters only how many
// non-empty scopes there can be.
//
// This is the ONLY place an installation resolves to workspaces. Every other
// consumer runs the opposite direction (workspace → its connections), which is
// why the N:N blast radius is this function and its one caller.
//
// The workspaces come oldest connection first (GitConnectionsByInstallation's
// order): a `/bex` takeover starts its session in the first one the
// commenter qualifies in, so the choice is deterministic.
func (r installationResolver) WorkspacesForInstallation(ctx context.Context, installationID int64) ([]string, error) {
	if r.s.Store == nil {
		return nil, nil
	}
	conns, err := r.s.Store.GitConnectionsByInstallation(ctx, installationID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(conns))
	for _, c := range conns {
		if c.WorkspaceID != "" {
			out = append(out, c.WorkspaceID)
		}
	}
	return out, nil
}

// InstallationResolver returns the webhook's installation→workspace seam (wired
// onto apps.GitWebhook in the composition root, codex #7).
func (s *Service) InstallationResolver() installationResolver { return installationResolver{s} }

// splitOwnerRepo reduces an escaped repo path ("/owner/repo.git",
// "owner/%61pp") to its owner and repository, lowercased, and answers ok only
// when both are names GitHub can have: ASCII letters, digits, '.', '_' and '-',
// never empty, "." or "..". Every GitHub API call that writes the two into its
// URL relies on that.
//
// The order holds the rule: split before decoding, so an escaped '/' separates
// nothing; check the characters before lowercasing, so no other spelling (a
// Unicode letter whose lowercase is ASCII) becomes a different name.
func splitOwnerRepo(escapedPath string) (owner, repo string, ok bool) {
	parts := strings.Split(strings.Trim(escapedPath, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	for i, part := range parts {
		name, err := url.PathUnescape(part)
		if err != nil || strings.IndexFunc(name, notGitHubNameChar) >= 0 {
			return "", "", false
		}
		name = strings.ToLower(name)
		if i == 1 {
			name = strings.TrimSuffix(name, ".git")
		}
		if name == "" || name == "." || name == ".." {
			return "", "", false
		}
		parts[i] = name
	}
	return parts[0], parts[1], true
}

// notGitHubNameChar reports a rune GitHub allows in no owner or repository name.
func notGitHubNameChar(r rune) bool {
	return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-')
}

// CloneGrant is the deploy clone-access verdict for one repository (w6/224):
//   - Granted: Token is a fresh installation token for the clone.
//   - NoAccess: the repository is on github.com and the workspace holds a
//     GitHub connection whose installations do not cover it — Render logs its
//     lost-access notice before cloning anonymously.
//   - Both false: GitHub is off, the repository is not on github.com, or the
//     workspace has no GitHub connection (plain public clone).
type CloneGrant struct {
	Public   bool
	Token    string
	Granted  bool
	NoAccess bool
}

// tokenSource adapts the Service to apps' CloneTokenSource seam. It exists as a
// separate type (not a Service method) on purpose: cloneToken authenticates via
// the deploy path's own authorization, not an Authorize call, so exposing it as
// an exported Service verb would (rightly) trip TestAuthzGuardsEveryVerb. The
// adapter keeps that trust boundary explicit — the same reason the git webhook's
// redeploy is unexported.
type tokenSource struct{ s *Service }

// CloneToken satisfies apps.CloneTokenSource.
func (t tokenSource) CloneToken(ctx context.Context, workspaceID, repoURL string) (CloneGrant, error) {
	return t.s.cloneGrant(ctx, workspaceID, repoURL)
}

// RepoGranted satisfies apps.CloneTokenSource's read-path half: whether the repo
// belongs to the workspace's connection, with no token handed back. It is
// cloneToken with the credential dropped — literally the same call, so the
// deliverability the product REPORTS can never disagree with what a real deploy
// trigger DOES (w6/m99).
func (t tokenSource) RepoGranted(ctx context.Context, workspaceID, repoURL string) (bool, error) {
	_, granted, err := t.s.cloneToken(ctx, workspaceID, repoURL)
	return granted, err
}

// ErrRepoNotGranted refuses a GitHub repository the workspace's connections do
// not grant and no anonymous read can see: one that is missing, or private.
var ErrRepoNotGranted = core.NewBadRequestError(CodeRepositoryNotAccessible,
	"repository is not accessible through this workspace's GitHub connections or as public Git; connect its owner and grant repository access, or use a public repository", nil)

// ValidateRepo checks a source before any App or clone Secret is changed, and
// returns the default branch GitHub reported in that same read (w8/m76), as
// reported — the caller decides whether it needs a usable one. An unconnected
// GitHub repo is usable only when GitHub serves it anonymously. "" with a nil
// error means no opinion (GitHub unconfigured, or a host that did not answer).
// A repository on another Git host is read as public Git, as its clone will
// be (publicGitDefaultBranch, w8/343).
//
// repoID is GitHub's numeric id for the repository when the workspace's GitHub
// App installation grants it (w10/m490): the id its pushes are matched by.
// 0 for a repository read anonymously, whose pushes never reach bex signed.
func (t tokenSource) ValidateRepo(ctx context.Context, workspaceID, repoURL string) (defaultBranch string, repoID int64, err error) {
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		defaultBranch, err = t.s.publicGitDefaultBranch(ctx, repoURL)
		return defaultBranch, 0, err
	}
	if !t.s.configured() {
		return "", 0, nil
	}
	_, meta, granted, _, err := t.s.grantedRepo(ctx, workspaceID, repoURL)
	if err != nil {
		var coded *core.CodedError
		if errors.As(err, &coded) {
			return "", 0, coded
		}
		return "", 0, fmt.Errorf("checking repository access: %w", err)
	}
	if granted {
		return meta.DefaultBranch, meta.ID, nil
	}
	// Read public GitHub repositories over Git smart-HTTP first so creates do
	// not share api.github.com's 60 req/h/IP anonymous REST budget across every
	// workspace (w6/185). Anonymous LookupRepo stays as the fallback when
	// smart-HTTP gives no definitive answer (timeout, 5xx, rate limit).
	head := t.s.lookupPublicGitHead(ctx, githubPublicAdvertisementURL(owner, repo))
	switch {
	case head.ok:
		return head.branch, 0, nil
	case head.notFound:
		return "", 0, ErrRepoNotGranted
	}
	meta, public, err := t.s.GitHub.LookupRepo(ctx, "", owner, repo)
	if err != nil {
		return "", 0, classifyRepoCheckError(err, false)
	}
	if !public {
		return "", 0, ErrRepoNotGranted
	}
	return meta.DefaultBranch, 0, nil
}

// GrantedRepo reads repoURL through the workspace's GitHub App installation
// for its owner, as a deploy's clone token does (grantedRepo), and returns the
// repository GitHub answered: its id and its current full name, which differ
// from the URL's after a rename because GitHub follows the old name
// (w10/m490). ok=false when no connection grants it.
func (t tokenSource) GrantedRepo(ctx context.Context, workspaceID, repoURL string) (Repo, bool, error) {
	_, meta, granted, _, err := t.s.grantedRepo(ctx, workspaceID, repoURL)
	return meta, granted, err
}

// DeployTokenSource returns the deploy path's clone-token seam (wired onto
// apps.Service in the composition root).
func (s *Service) DeployTokenSource() tokenSource { return tokenSource{s} }

// cloneToken returns a fresh installation token to clone repoURL, if that repo
// belongs to the workspace's GitHub connection. NOT authz-gated — the caller
// (Create/redeploy) has already authorized its own verb, and the webhook
// redeploy carries no identity.
//
//   - ok=false, nil err: GitHub off, no connection, or the repo isn't in the
//     grant — the caller keeps today's public-clone behavior.
//   - non-nil err: a GitHub failure — the caller must fail the deploy, never
//     silently public-clone what might be a private repo.
//
// The read path's grant test is this same call, via RepoGranted (w6/m99): a
// second grant-check implementation would be free to drift from what a deploy
// actually does, which is the gap that let the product claim GitHub-app
// delivery for a repo the installation never granted.
func (s *Service) cloneToken(ctx context.Context, workspaceID, repoURL string) (string, bool, error) {
	token, _, granted, _, err := s.grantedRepo(ctx, workspaceID, repoURL)
	return token, granted, err
}

// cloneGrant is cloneToken plus Render's uncovered-repository verdict (w6/224):
// when repoURL is a github.com repository not covered by any installation of
// workspaceID, NoAccess is true iff workspaceID holds at least one GitHub
// connection. Reuses grantedRepo's owner-connection lookup so a connected owner
// whose installation omits the repository makes no second store read.
func (s *Service) cloneGrant(ctx context.Context, workspaceID, repoURL string) (CloneGrant, error) {
	token, repo, granted, ownerConnected, err := s.grantedRepo(ctx, workspaceID, repoURL)
	if err != nil {
		return CloneGrant{}, err
	}
	if granted {
		return CloneGrant{Token: token, Granted: true, Public: !repo.Private}, nil
	}
	if ownerConnected {
		return CloneGrant{NoAccess: true}, nil
	}
	if !s.configured() {
		return CloneGrant{}, nil
	}
	if _, _, ok := githubOwnerRepo(repoURL); !ok {
		return CloneGrant{}, nil
	}
	n, err := s.Store.CountGitConnections(ctx, workspaceID)
	if err != nil {
		return CloneGrant{}, err
	}
	return CloneGrant{NoAccess: n > 0}, nil
}

// grantedRepo is cloneToken plus the repository metadata the grant check
// already fetched, so ValidateRepo learns the default branch without a second
// GitHub read (w8/m76), and whether workspaceID already holds a connection for
// repoURL's owner, so cloneGrant avoids a second store read on a grant miss.
func (s *Service) grantedRepo(ctx context.Context, workspaceID, repoURL string) (string, Repo, bool, bool, error) {
	if !s.configured() {
		return "", Repo{}, false, false, nil
	}
	// SECURITY (w1/m65 F1, hardened): bind the token to a structurally verified
	// github.com origin, not just an owner/repo path suffix. The minted
	// installation token flows into a Secret the operator's build Job hands to
	// git's credential helper, which sends it to whatever host the App's repo URL
	// names. githubOwnerRepo parses the URL with net/url and requires Hostname
	// exactly github.com with no userinfo and the default port, so a crafted host
	// (`https://evil.example/@github.com/org/repo`, `x@github.com`, a subdomain,
	// or a non-default port) never mints a token: the build then clones
	// anonymously and no credential reaches the attacker origin. The build's
	// credential helper is independently host-bound (answers only for github.com)
	// as defense in depth.
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return "", Repo{}, false, false, nil // not a github.com owner/repo URL — nothing to match against
	}
	// Resolve the workspace's connection for THIS repo's account (ADR078 §4): a
	// workspace may hold several installations, and the token must come from the
	// one that owns the repo — never account A's token for account B's repo.
	row, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if errors.Is(err, store.ErrNotFound) {
		return "", Repo{}, false, false, nil
	}
	if err != nil {
		return "", Repo{}, false, false, err
	}
	// Mint once, then ask whether the installation can see this one repo — a
	// single GET, versus paginating the whole installation repo list. An
	// installation token can only reach granted repos, so a 404 means "not in
	// the grant" (LookupRepo reports ok=false, no error).
	tok, err := s.GitHub.MintInstallationToken(ctx, row.InstallationID)
	if err != nil {
		return "", Repo{}, false, true, classifyRepoCheckError(err, true)
	}
	meta, inGrant, err := s.GitHub.LookupRepo(ctx, tok.Token, owner, repo)
	if err != nil {
		return "", Repo{}, false, true, classifyRepoCheckError(err, true)
	}
	if !inGrant {
		return "", Repo{}, false, true, nil
	}
	return tok.Token, meta, true, true, nil
}

// checksSource adapts the Service to apps' ChecksSource seam (w1/m181), the
// tokenSource precedent: the deploy path authorizes its own verb, so these
// reads are not exported Service verbs.
type checksSource struct{ s *Service }

// DeployChecksSource returns the checksPass seam (wired onto apps.Service in
// the composition root).
func (s *Service) DeployChecksSource() checksSource { return checksSource{s} }

// ChecksPermitted reports whether repoURL belongs to the workspace's GitHub
// connection, that installation granted Checks: read, and it receives Check
// suite events — without them a checksPass service would wait silently. Not
// connected, not a github.com repository, or GitHub unconfigured all answer
// false.
func (t checksSource) ChecksPermitted(ctx context.Context, workspaceID, repoURL string) (bool, error) {
	_, permitted, err := t.s.checksToken(ctx, workspaceID, repoURL)
	if err != nil || !permitted {
		return false, err
	}
	owner, _, _ := githubOwnerRepo(repoURL)
	row, err := t.s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if err != nil {
		return false, err
	}
	inst, err := t.s.GitHub.GetInstallation(ctx, row.InstallationID)
	if err != nil {
		return false, err
	}
	return slices.Contains(inst.Events, "check_suite"), nil
}

// CommitCheckRuns lists sha's latest check runs through the connection that
// owns repoURL. A connection without Checks: read is an error here: the
// caller only asks for a service that already passed ChecksPermitted.
func (t checksSource) CommitCheckRuns(ctx context.Context, workspaceID, repoURL, sha string) ([]CheckRun, error) {
	token, permitted, err := t.s.checksToken(ctx, workspaceID, repoURL)
	if err != nil {
		return nil, err
	}
	if !permitted {
		return nil, fmt.Errorf("github: %s cannot read checks: grant the GitHub App Checks: read", repoURL)
	}
	owner, repo, _ := githubOwnerRepo(repoURL)
	return t.s.GitHub.ListCheckRuns(ctx, token, owner, repo, sha)
}

// checksToken mints a checks-scoped token from the connection that owns
// repoURL's account (ADR078 §4, the grantedRepo rule).
func (s *Service) checksToken(ctx context.Context, workspaceID, repoURL string) (string, bool, error) {
	if !s.configured() {
		return "", false, nil
	}
	owner, _, ok := githubOwnerRepo(repoURL)
	if !ok {
		return "", false, nil
	}
	row, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if errors.Is(err, store.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	tok, permitted, err := s.GitHub.MintChecksToken(ctx, row.InstallationID)
	if err != nil || !permitted {
		return "", false, err
	}
	return tok.Token, true, nil
}

// commitSource adapts the Service to the deploys/apps CommitResolver seam
// (w9/001), the tokenSource precedent: resolveCommit authenticates via the
// deploy path's own authorization rather than an Authorize call, so exposing
// it as an exported Service verb would (rightly) trip TestAuthzGuardsEveryVerb.
type commitSource struct{ s *Service }

// ResolveCommit satisfies deploys.CommitResolver and apps.CommitResolver.
func (t commitSource) ResolveCommit(ctx context.Context, workspaceID, repoURL, ref string) (store.CommitInfo, bool, error) {
	return t.s.resolveCommit(ctx, workspaceID, repoURL, ref)
}

// CommitContains satisfies apps.CommitAncestry (w2/m1205).
func (t commitSource) CommitContains(ctx context.Context, workspaceID, repoURL, commit, ancestor string) (bool, error) {
	return t.s.commitContains(ctx, workspaceID, repoURL, commit, ancestor)
}

// RepoEmpty satisfies deploys' and apps' repository-emptiness seam (w4/m995).
func (t commitSource) RepoEmpty(ctx context.Context, workspaceID, repoURL string) (bool, error) {
	return t.s.repoEmpty(ctx, workspaceID, repoURL)
}

// RecentCommits satisfies apps.CommitLister: apps authorizes the service the
// list is read for.
func (t commitSource) RecentCommits(ctx context.Context, workspaceID, repoURL, branch string, n int) ([]store.CommitInfo, error) {
	return t.s.recentCommits(ctx, workspaceID, repoURL, branch, n)
}

// DeployCommitSource returns the deploy path's commit-resolution seam (wired
// onto deploys.Service and apps.Service in the composition root).
func (s *Service) DeployCommitSource() commitSource { return commitSource{s} }

// recentCommits lists branch's newest n commits, newest first, for Render's
// Deploy a specific commit picker (w2/m861): through the workspace's
// connection for the repository's account, else anonymously, which reads a
// public GitHub repository. A repository on another host answers
// core.ErrRepoCommitsUnlistable, and a branch with no history an empty list.
// A list is kept recentCommitsTTL, so a picker reopened at once reads nothing
// and a push shows seconds later; a failure is not kept.
func (s *Service) recentCommits(ctx context.Context, workspaceID, repoURL, branch string, n int) ([]store.CommitInfo, error) {
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok || !s.configured() {
		return nil, core.ErrRepoCommitsUnlistable
	}
	key := strings.Join([]string{workspaceID, strings.ToLower(owner + "/" + repo), branch, strconv.Itoa(n)}, "\x00")
	return s.recentCommitsCache.Load(ctx, key, recentCommitsTTL, func(ctx context.Context) ([]store.CommitInfo, error) {
		token, err := s.connectionToken(ctx, workspaceID, owner)
		if err != nil {
			return nil, err
		}
		commits, err := s.GitHub.ListCommits(ctx, token, owner, repo, branch, n)
		if errors.Is(err, ErrNoBranchCommits) {
			// GitHub answers 404 for a branch it lacks and for a repository it
			// does not show: only the first is an empty list.
			_, visible, err := s.GitHub.LookupRepo(ctx, token, owner, repo)
			if err != nil {
				return nil, err
			}
			if !visible {
				return nil, fmt.Errorf("%w: GitHub does not show %s/%s to bex", core.ErrBadRequest, owner, repo)
			}
			return []store.CommitInfo{}, nil
		}
		if err != nil {
			return nil, err
		}
		out := make([]store.CommitInfo, 0, len(commits))
		for _, c := range commits {
			out = append(out, store.CommitInfo{Hash: c.SHA, Message: c.Message, AuthorAt: c.AuthorAt})
		}
		return out, nil
	})
}

// repoEmpty reports whether a GitHub repository has no commits, which GitHub
// answers with a 409 on its commit list (Render's `isGithubRepoEmpty`,
// w4/m995), through the workspace's connection for the repository's account or
// anonymously. A repository on another host, GitHub unconfigured, a repository
// bex cannot see and every failed read answer false with the error: the caller
// opens the deploy as it always has. Only a page's read (core.RepoEmptyPageRead)
// is kept, for repoEmptyTTL; a deploy's and a create's read is always fresh.
func (s *Service) repoEmpty(ctx context.Context, workspaceID, repoURL string) (bool, error) {
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok || !s.configured() {
		return false, nil
	}
	read := func(ctx context.Context) (bool, error) {
		token, err := s.connectionToken(ctx, workspaceID, owner)
		if err != nil {
			return false, err
		}
		_, err = s.GitHub.ListCommits(ctx, token, owner, repo, "", 1)
		switch {
		case errors.Is(err, ErrEmptyRepository):
			return true, nil
		case errors.Is(err, ErrNoBranchCommits):
			return false, nil
		}
		return false, err
	}
	if !core.RepoEmptyPageRead(ctx) {
		return read(ctx)
	}
	// A read without a connection spends GitHub's anonymous quota (60/h per
	// IP, shared with every public lookup), so it is kept longer.
	ttl := repoEmptyTTL
	if _, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner); errors.Is(err, store.ErrNotFound) {
		ttl = repoEmptyAnonymousTTL
	}
	key := strings.Join([]string{workspaceID, strings.ToLower(owner + "/" + repo)}, "\x00")
	return s.repoEmptyCache.Load(ctx, key, ttl, read)
}

// commitContains reports whether commit is ancestor or has it in its history
// (w2/m1205). Both are SHAs, so the answer cannot change under the caller as
// a branch would. GitHub's compare of ancestor...commit, read through the
// workspace's connection for the repository's account, answers "ahead" or
// "identical" when it does and "behind" or "diverged" when it does not. Any
// other outcome is an error, meaning bex cannot say: GitHub unconfigured, a
// repository off GitHub or with no connection, a commit GitHub does not show
// (404), a rate limit or a timeout.
func (s *Service) commitContains(ctx context.Context, workspaceID, repoURL, commit, ancestor string) (bool, error) {
	if !s.configured() {
		return false, core.ErrGitHubUnavailable
	}
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return false, fmt.Errorf("github: %s is not a GitHub repository", repoURL)
	}
	row, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if err != nil {
		return false, fmt.Errorf("github: connection for %s: %w", owner, err)
	}
	tok, err := s.GitHub.MintInstallationToken(ctx, row.InstallationID)
	if err != nil {
		return false, err
	}
	cmp, err := s.GitHub.Compare(ctx, tok.Token, owner, repo, ancestor, commit)
	if err != nil {
		return false, err
	}
	switch cmp.Status {
	case "ahead", "identical":
		return true, nil
	case "behind", "diverged":
		return false, nil
	}
	return false, fmt.Errorf("github: compare answered status %q", cmp.Status)
}

// pushFiles adapts Service to apps.PushFileLister (w2/m1206). Like
// installationResolver it is a separate type, not a Service verb: the git push
// webhook's signature, not an Authorize call, authorizes the read, which goes
// through the installation the signed delivery names.
type pushFiles struct{ s *Service }

// PushFiles returns the git push webhook's changed-files seam (w2/m1206).
func (s *Service) PushFiles() pushFiles { return pushFiles{s} }

// ChangedFiles lists the files that differ from the merge base of base and
// head to head in repoURL, a renamed file under both its names: GitHub's
// compare of base...head, both SHAs, read through installationID. An error
// means bex cannot list them all: GitHub unconfigured, a repository off
// GitHub, a commit GitHub does not show, a failed request, or a list GitHub
// may have cut at its 300-file limit.
func (t pushFiles) ChangedFiles(ctx context.Context, installationID int64, repoURL, base, head string) ([]string, error) {
	if t.s.GitHub == nil {
		return nil, core.ErrGitHubUnavailable
	}
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return nil, fmt.Errorf("github: %s is not a GitHub repository", repoURL)
	}
	tok, err := t.s.GitHub.MintInstallationToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	cmp, err := t.s.GitHub.Compare(ctx, tok.Token, owner, repo, base, head)
	if err != nil {
		return nil, err
	}
	if cmp.FilesCut {
		return nil, errors.New("github: compare listed as many files as it lists at most")
	}
	return cmp.Files, nil
}

// connectionToken mints an installation token from workspaceID's connection
// for owner's account (ADR078 §4), or answers "" when it has none: the
// anonymous API then reads a public repository.
func (s *Service) connectionToken(ctx context.Context, workspaceID, owner string) (string, error) {
	row, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	tok, err := s.GitHub.MintInstallationToken(ctx, row.InstallationID)
	return tok.Token, err
}

// resolveCommit resolves ref (a branch, tag, or SHA) to the exact commit it
// points at — the provenance a deploy row is stamped with at open time
// (w9/001, extended w4/m108 t004). NOT authz-gated: the caller (a deploy
// trigger) has already authorized its own verb.
//
// On GitHub, a branch or tag pins the commit its Git advertisement names, the
// one a clone fetches (advertisedTip, w32/120), and the API reads that
// commit's message and author time, through the installation or anonymously.
// The API resolves the ref itself only when the advertisement does not name
// it. Other public HTTPS hosts use anonymous smart-HTTP discovery (w8/209),
// including when the GitHub App is disabled. Both public paths cache
// successes briefly and collapse every failure to a miss; metadata lookup
// never distinguishes a private repo from a missing one.
//
// store.ErrCommitNotFound is GitHub's answer that the repository has no such
// commit (noSuchCommit), on either GitHub path, or GitLab's or Bitbucket's
// (w8/345); a deploy of a commit the caller named is refused for it (w8/280).
// Any other non-nil error is an
// installation-path GitHub failure, which callers treat like ok=false:
// provenance is never worth failing a deploy over.
func (s *Service) resolveCommit(ctx context.Context, workspaceID, repoURL, ref string) (store.CommitInfo, bool, error) {
	if ref == "" {
		return store.CommitInfo{}, false, nil
	}
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return s.resolvePublicGitCommit(ctx, repoURL, ref)
	}
	if !s.configured() {
		return store.CommitInfo{}, false, nil
	}
	row, err := s.Store.GetGitConnectionByOwner(ctx, workspaceID, owner)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.CommitInfo{}, false, err
	}
	if errors.Is(err, store.ErrNotFound) {
		return s.resolvePublicCommit(ctx, repoURL, ref)
	}
	tok, err := s.GitHub.MintInstallationToken(ctx, row.InstallationID)
	if err != nil {
		return store.CommitInfo{}, false, err
	}
	if info, ok := s.advertisedTip(ctx, tok.Token, owner, repo, ref); ok {
		return info, true, nil
	}
	c, err := s.GitHub.GetCommit(ctx, tok.Token, owner, repo, ref)
	if err != nil {
		// 404 = repo not in the grant: nothing to resolve.
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == 404 {
			return store.CommitInfo{}, false, nil
		}
		if noSuchCommit(err) {
			return store.CommitInfo{}, false, store.ErrCommitNotFound
		}
		return store.CommitInfo{}, false, err
	}
	return store.CommitInfo{Hash: c.SHA, Message: c.Message, AuthorAt: c.AuthorAt}, true, nil
}

// advertisedTip pins a branch or tag to the commit the repository's Git
// advertisement names, the one `git fetch origin <ref>` gets, and then reads
// that commit's message and author time. GitHub's REST commits/{branch} read
// lagged a push by up to ten minutes, answered non-monotonically, and its
// stale tip went live as the "latest commit" (w32/120). A read of one SHA
// cannot change which commit is built: when it fails, as a replica that has
// not seen the push yet does, the build still pins the advertised commit,
// with no message. ok=false: a full SHA (immutable, read as asked), or an
// advertisement that does not name ref, which the caller resolves through the
// API as before.
func (s *Service) advertisedTip(ctx context.Context, token, owner, repo, ref string) (store.CommitInfo, bool) {
	if validCommitSHA(ref) {
		return store.CommitInfo{}, false
	}
	sha, err := s.GitHub.AdvertisedCommit(ctx, token, owner, repo, ref)
	if err != nil {
		log.Printf("github: %s/%s@%s resolves through the REST API: %v", owner, repo, ref, err)
	}
	if !validCommitSHA(sha) {
		return store.CommitInfo{}, false
	}
	info := store.CommitInfo{Hash: sha}
	if c, err := s.GitHub.GetCommit(ctx, token, owner, repo, sha); err == nil && strings.EqualFold(c.SHA, sha) {
		info.Message, info.AuthorAt = c.Message, c.AuthorAt
	}
	return info, true
}

// noSuchCommit is GitHub's answer that a repository has no commit for a ref:
// 422 "No commit found for SHA: <ref>", for a SHA and a branch name alike.
// Its other 422s (a diff too large to generate, a validation failure) say
// nothing about whether the commit exists.
func noSuchCommit(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity &&
		strings.Contains(apiErr.Body, "No commit found")
}

func (s *Service) publicCommitMemo() *core.TTLCache[cachedPublicCommit] {
	s.publicCommitOnce.Do(func() {
		s.publicCommitCache = core.NewTTLCache[cachedPublicCommit]()
	})
	return s.publicCommitCache
}

// memoPublicCommit is the public lookups' cache: one read per key in flight,
// bounded by publicCommitResolveTimeout, its answer kept for the TTL it names.
// The answer serves every caller of the key, in any workspace, so the read does
// not end with the caller that started it.
func (s *Service) memoPublicCommit(ctx context.Context, key string, read func(context.Context) (cachedPublicCommit, time.Duration)) cachedPublicCommit {
	if cached, hit := s.publicCommitMemo().Get(key); hit {
		return cached
	}
	value, _, _ := s.publicCommitFlight.Do(key, func() (any, error) {
		if cached, hit := s.publicCommitMemo().Get(key); hit {
			return cached, nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publicCommitResolveTimeout)
		defer cancel()
		entry, ttl := read(ctx)
		s.publicCommitMemo().Put(key, entry, time.Now().Add(ttl))
		return entry, nil
	})
	entry, _ := value.(cachedPublicCommit)
	return entry
}

// resolvePublicCommit is the no-installation path for Public Git URL services:
// unauthenticated GitHub commit lookup, cached per (owner/repo, ref), bounded
// by a short timeout. Every failure is ok=false, never a fabricated partial
// commit, except GitHub's "no such commit" (store.ErrCommitNotFound).
func (s *Service) resolvePublicCommit(ctx context.Context, repoURL, ref string) (store.CommitInfo, bool, error) {
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		return store.CommitInfo{}, false, nil
	}
	key := strings.ToLower(owner) + "/" + strings.ToLower(repo) + "@" + ref
	return publicCommitAnswer(s.memoPublicCommit(ctx, key, func(ctx context.Context) (cachedPublicCommit, time.Duration) {
		if info, ok := s.advertisedTip(ctx, "", owner, repo, ref); ok {
			return cachedPublicCommit{info: info, ok: true}, publicCommitCacheTTL
		}
		c, err := s.GitHub.GetCommit(ctx, "", owner, repo, ref)
		// Collapse every failure — including 404 vs 403 — into a miss so this
		// path cannot distinguish private from missing (no existence oracle).
		// GitHub says "no such commit" only for a repository it shows
		// anonymously, so that answer reveals nothing a stranger cannot ask:
		// it is kept apart (w8/280).
		switch {
		case err == nil && c.SHA != "":
			return cachedPublicCommit{
				info: store.CommitInfo{Hash: c.SHA, Message: c.Message, AuthorAt: c.AuthorAt},
				ok:   true,
			}, publicCommitCacheTTL
		case noSuchCommit(err):
			return cachedPublicCommit{notFound: true}, publicCommitNotFoundTTL
		}
		return cachedPublicCommit{}, publicCommitMissTTL
	}))
}

func publicCommitAnswer(entry cachedPublicCommit) (store.CommitInfo, bool, error) {
	if entry.notFound {
		return store.CommitInfo{}, false, store.ErrCommitNotFound
	}
	return entry.info, entry.ok, nil
}

func (s *Service) connectedView(c store.GitConnection) Connection {
	return Connection{
		Connected:      true,
		AccountLogin:   c.AccountLogin,
		InstallationID: c.InstallationID,
		CreatedAt:      c.CreatedAt.UTC().Format(time.RFC3339),
		InstallURL:     s.installURL(),
	}
}

// blueprintFetcher adapts Service to the apps.BlueprintFetcher seam (w2/m62).
// Not an exported verb — only the deploy path logic calls it, not end-users.
type blueprintFetcher struct{ s *Service }

// ResolveBlueprintCommit pins branch to its immutable HEAD commit before any
// manifest bytes are read, so branch movement cannot mix revisions (w8/m36
// t002). A lookup failure or an empty/malformed commit ID is an actionable
// error — provenance is never fabricated from a blob SHA.
func (f blueprintFetcher) ResolveBlueprintCommit(ctx context.Context, workspaceID, repoURL, branch string) (string, error) {
	return f.s.resolveBlueprintCommit(ctx, workspaceID, repoURL, branch)
}

// FetchBlueprintFileAtCommit reads the blueprint file at an already-resolved
// immutable commit (see ResolveBlueprintCommit). The commit is re-validated so
// a caller can never smuggle a branch name or garbage into sync provenance.
func (f blueprintFetcher) FetchBlueprintFileAtCommit(ctx context.Context, workspaceID, repoURL, commitSHA, filePath string) (string, error) {
	return f.s.fetchBlueprintFileAtCommit(ctx, workspaceID, repoURL, commitSHA, filePath)
}

// BlueprintFileFetcher returns the blueprint-file-fetch seam wired in the
// composition root onto apps.Service.
func (s *Service) BlueprintFileFetcher() blueprintFetcher { return blueprintFetcher{s} }

// blueprintToken mints the workspace installation token for a repo owner, or
// "" for the anonymous public-repo path. Shared by commit resolution and
// content fetch so private and public repositories use the same revision
// contract (w8/m36 t002).
func (s *Service) blueprintToken(ctx context.Context, workspaceID, owner string) (string, error) {
	var token string
	if s.configured() {
		var err error
		if token, err = s.connectionToken(ctx, workspaceID, owner); err != nil {
			return "", err
		}
	}
	if token == "" {
		// Anonymous fetch for public repos — re-use the client's base URL.
		if s.GitHub == nil {
			return "", fmt.Errorf("%w: GitHub App not configured; cannot fetch blueprint file", core.ErrBadRequest)
		}
	}
	return token, nil
}

// ErrNotOwnerRepoURL refuses a Blueprint repository URL that names no
// owner/repo. It states the rule and never the URL, whose userinfo or path
// can hold a token pasted into the wrong field (ADR006, w34-routine/484).
var ErrNotOwnerRepoURL = fmt.Errorf("%w: repo must be an owner/repo URL", core.ErrBadRequest)

// ErrBranchNotFound and ErrRepoNotFoundOrNoAccess name which half of a
// blueprint commit lookup failed. GitHub answers 404 for a missing branch and
// for a repository the installation cannot see, and the status alone cannot
// tell them apart — so callers that want to say "check the branch name" rather
// than "check the repository" need this, and guessing from message text is not
// a contract (w2/m97 t001).
//
// The two are distinguished by the upstream response BODY, which stays
// internal: it is read here to pick a sentinel and is never interpolated into
// any error that reaches a client (w6/005). A private repository and a missing
// repository are deliberately one sentinel — GitHub makes them
// indistinguishable on purpose, and so must bex.
var (
	ErrBranchNotFound         = errors.New("blueprint branch not found")
	ErrRepoNotFoundOrNoAccess = errors.New("blueprint repository not found or not accessible")
)

func (s *Service) resolveBlueprintCommit(ctx context.Context, workspaceID, repoURL, branch string) (string, error) {
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		// Another host's repository is read from that host (w8/344), never
		// from github.com under the same owner/repo.
		src, err := parsePublicBlueprintSource(repoURL)
		if err != nil {
			return "", err
		}
		return s.resolvePublicBlueprintCommit(ctx, src, branch)
	}
	token, err := s.blueprintToken(ctx, workspaceID, owner)
	if err != nil {
		return "", err
	}
	if token == "" {
		// Public GitHub repositories resolve their branch over Git smart-HTTP
		// first so Blueprint creates do not consume api.github.com's 60 req/h/IP
		// anonymous REST budget (w6/185). Anonymous GetRepoCommitSHA remains the
		// fallback for oversized advertisements (non-HEAD branch) or transient
		// smart-HTTP failures.
		src := publicBlueprintSource{host: "github.com", advertisement: githubPublicAdvertisementURL(owner, repo)}
		sha, gitErr := s.resolvePublicBlueprintCommit(ctx, src, branch)
		if gitErr == nil || errors.Is(gitErr, ErrRepoNotFoundOrNoAccess) || errors.Is(gitErr, ErrBranchNotFound) {
			return sha, gitErr
		}
		log.Printf("github: blueprint branch %s/%s@%s falling back to REST API after git transport failed: %v", owner, repo, branch, gitErr)
	} else if validPublicGitRef(branch) {
		// A connected repository pins the branch from the advertisement its
		// clone reads too: the REST branch read can lag a push (w32/120).
		sha, err := s.GitHub.AdvertisedCommit(ctx, token, owner, repo, "refs/heads/"+branch)
		if validCommitSHA(sha) {
			return sha, nil
		}
		if err != nil {
			log.Printf("github: blueprint branch %s/%s@%s resolves through the REST API: %v", owner, repo, branch, err)
		}
	}
	sha, err := s.GitHub.GetRepoCommitSHA(ctx, token, owner, repo, branch)
	if err != nil {
		return "", classifyBlueprintCommitLookup(err)
	}
	if !validCommitSHA(sha) {
		return "", fmt.Errorf("github: branch %q returned an empty or malformed commit id", branch)
	}
	return sha, nil
}

func (s *Service) fetchBlueprintFileAtCommit(ctx context.Context, workspaceID, repoURL, commitSHA, filePath string) (string, error) {
	if !validCommitSHA(commitSHA) {
		return "", fmt.Errorf("github: refusing to fetch blueprint file at an empty or malformed commit id")
	}
	owner, repo, ok := githubOwnerRepo(repoURL)
	if !ok {
		src, err := parsePublicBlueprintSource(repoURL)
		if err != nil {
			return "", err
		}
		return s.readPublicBlueprintFile(ctx, src, commitSHA, filePath)
	}
	token, err := s.blueprintToken(ctx, workspaceID, owner)
	if err != nil {
		return "", err
	}
	if token == "" {
		// Public GitHub Blueprint files read from GitHub's raw CDN at the
		// pinned commit first (5,000 req/h/IP) instead of consuming
		// api.github.com's 60 req/h/IP anonymous REST budget (w6/185).
		// Anonymous GetFileContents stays as the fallback when the raw CDN
		// cannot answer.
		contents, rawErr := s.readPublicRawFile(ctx, owner, repo, commitSHA, filePath)
		var apiErr *APIError
		if rawErr == nil || errors.Is(rawErr, ErrFileTooLarge) || (errors.As(rawErr, &apiErr) && apiErr.Status == http.StatusNotFound) {
			return contents, rawErr
		}
		log.Printf("github: blueprint file %s/%s@%s falling back to REST API after raw CDN failed: %v", owner, repo, commitSHA, rawErr)
	}
	// GitHub's contents endpoint accepts a commit as the ref parameter, so the
	// bytes read here are exactly the resolved revision — never a moved tip.
	fc, err := s.GitHub.GetFileContents(ctx, token, owner, repo, filePath, commitSHA)
	if err != nil {
		return "", err
	}
	return fc.Contents, nil
}

// rawContentBaseURL serves a public repo's files by commit or ref.
const rawContentBaseURL = "https://raw.githubusercontent.com"

func rawContentURL(owner, repo, ref, filePath string) string {
	return rawContentBaseURL + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/" + escapeRepoPath(ref) + "/" + escapeRepoPath(filePath)
}

// readPublicRawFile reads one file of a public repo at a commit from GitHub's
// raw CDN, through the anonymous SSRF-guarded client, with the blueprint size
// limit. A 404 answers as the contents API's not-found does.
func (s *Service) readPublicRawFile(ctx context.Context, owner, repo, commitSHA, filePath string) (string, error) {
	status, body, err := getRawBlueprintFile(ctx, s.anonymousGitClient(publicGitRedirect), rawContentURL(owner, repo, commitSHA, filePath))
	switch {
	case err != nil:
		return "", fmt.Errorf("github: raw file: %w", err)
	case status == http.StatusNotFound:
		return "", fmt.Errorf("github: file %q not found at ref %q: %w", filePath, commitSHA, &APIError{Status: status})
	case status != http.StatusOK:
		return "", &APIError{Status: status}
	case len(body) > maxBlueprintFileBytes:
		return "", fmt.Errorf("%w: file %q at ref %q", ErrFileTooLarge, filePath, commitSHA)
	}
	return string(body), nil
}

// getRawBlueprintFile GETs one raw file: its status and at most
// maxBlueprintFileBytes+1 bytes of its body, so a caller can tell an
// oversized file. A non-nil error is a host that gave no complete answer.
func getRawBlueprintFile(ctx context.Context, client *http.Client, target string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBlueprintFileBytes+1))
	return resp.StatusCode, body, err
}

// escapeRepoPath escapes each segment of a repository path, keeping its slashes.
func escapeRepoPath(p string) string {
	segments := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return strings.Join(segments, "/")
}

// mapGitHubErr turns a GitHub client error into a clean bex error: a 4xx (e.g. a
// forged/unknown installation) is caller error → ErrBadRequest; anything else
// (5xx, network) is surfaced as-is so it never masquerades as success.
func mapGitHubErr(err error) error {
	if errors.Is(err, errInventoryBound) {
		return core.NewBadRequestError(
			"GITHUB_INVENTORY_LIMIT",
			"GitHub repository or branch inventory exceeds the per-request safety limit; narrow the connected installation or repository and retry",
			nil,
		)
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 {
		return core.ErrBadRequest
	}
	return err
}

// classifyBlueprintCommitLookup labels a branch-info 404 as branch-missing or
// repo-missing, leaving every other failure exactly as it was. GitHub answers
// `{"message":"Branch not found"}` when the repository resolved but the ref did
// not, and a bare `Not Found` when it did not resolve the repository at all.
func classifyBlueprintCommitLookup(err error) error {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		return err
	}
	if strings.Contains(strings.ToLower(apiErr.Body), "branch not found") {
		return fmt.Errorf("%w: %w", ErrBranchNotFound, err)
	}
	return fmt.Errorf("%w: %w", ErrRepoNotFoundOrNoAccess, err)
}

// Codes for a repository check GitHub refused or could not answer (w4/528).
const (
	CodeGitHubRateLimited  = "GITHUB_RATE_LIMITED"
	CodeGitHubUnavailable  = "GITHUB_UNAVAILABLE"
	CodeGitHubAccessDenied = "GITHUB_ACCESS_DENIED"
)

// CodeRepositoryNotAccessible is the code of ErrRepoNotGranted and
// ErrNotPublicGit, by which a form marks its repository field
// (w3-routine/401). As their sentences, it does not say whether the repository
// is missing or private.
const CodeRepositoryNotAccessible = "REPOSITORY_NOT_ACCESSIBLE"

// classifyRepoCheckError turns a GitHub failure while checking a repository
// into a coded bex error, as APIError's contract asks, instead of an
// unclassified 500 (w4/528). A rate limit or an outage is a 503 the caller
// can retry; an installation GitHub no longer authorizes is a 400 naming the
// fix (installation is false for the anonymous public-repo lookup, where a
// refusal names no app of ours). The wording matches the Blueprint fetch classifier (w2/m97), and no
// upstream text reaches the client (w6/005).
func classifyRepoCheckError(err error, installation bool) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.RateLimited:
			var params map[string]any
			if apiErr.RetryAfter > 0 {
				params = map[string]any{"retryAfterSeconds": apiErr.RetryAfter}
			}
			return core.NewUnavailableError(CodeGitHubRateLimited,
				"GitHub is rate-limiting bex right now. Try again in a few minutes.", params)
		case installation && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden):
			return core.NewBadRequestError(CodeGitHubAccessDenied,
				"bex's GitHub app is not authorized to read this repository. Re-check the installation and its repository access.", nil)
		}
	}
	log.Printf("github: repository check failed: %v", err)
	return core.NewUnavailableError(CodeGitHubUnavailable,
		"Could not reach GitHub to check the repository. Try again in a few minutes.", nil)
}

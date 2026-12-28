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

package apps

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"golang.org/x/sync/semaphore"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// webhook.go closes the push-to-deploy loop (roadmap item 2): a git host's push
// webhook, authenticated by a shared-secret HMAC-SHA256 signature (GitHub /
// Gitea's X-Hub-Signature-256), redeploys every App built from the pushed repo
// and branch. It is the one caller of the unauthorized redeploy — the signature
// check is the authorization, since a git-host callback carries no OpenFGA
// identity — so it lives outside the api package's auth gate (server.go mounts
// it directly, ahead of the /v1/ auth wildcard).

// GitWebhook is the HMAC-verified push endpoint. It accepts two independent
// HMAC keys: Secret (the shared BEX_WEBHOOK_SECRET, manual per-repo webhooks) and
// GitHubSecret (BEX_GITHUB_WEBHOOK_SECRET, the GitHub App's app-wide webhook, so
// installed repos redeploy with zero per-repo config — docs/ADR026-github-integration.md).
// A delivery is accepted if it verifies under EITHER key; the endpoint 503s only
// when BOTH are empty (never accept unsigned pushes).
type GitWebhook struct {
	Svc          *Service
	Secret       string
	GitHubSecret string
	// Installations resolves a GitHub App installation id to the workspace that
	// owns it (the unique installation→workspace binding, w1/m65 F2). When set, a
	// GitHub-App-signed delivery is CONFINED to that workspace's Apps (codex #7): a
	// forged app-signed event can then reach only the installation's own
	// workspace, not another tenant's. Nil ⇒ app-signed deliveries fail closed
	// in multitenant operation (round-6 #9) and stay global single-tenant; a
	// manual-key delivery is always a global match — the manual secret is a
	// single operator-configured key with no per-repo binding (per-workspace
	// manual secrets are the follow-up).
	Installations InstallationResolver
	// Multitenant, when true, rejects the shared manual secret (BEX_WEBHOOK_SECRET)
	// because it carries no per-workspace binding and would authorize cross-tenant
	// deployment mutations (codex #4). The GitHub App key is unaffected — its
	// deliveries are confined via Installations. Set when the control-plane store
	// is active (BEX_CP_DB_URI set), i.e. genuine multitenant operation.
	Multitenant bool
	// Replays durably claims each processed delivery body so the exact signed
	// bytes can never be replayed (codex round-8 #9) — the HMAC authenticates
	// bytes, not freshness, and X-GitHub-Delivery is unsigned. Nil (store-less
	// single-tenant operation) keeps the prior replayable behavior: there is
	// nothing durable to claim with.
	Replays WebhookReplayGuard
	// PRFeedback receives the PR feedback that steers agent sessions
	// (ADR047 D11): comments, inline review comments, reviews and completed
	// check suites, and the `/bex` comments that start a session.
	// Nil drops them.
	PRFeedback PRFeedbackSink
	// PRStates applies pull_request deliveries to the state of agent-session
	// pull requests (w9/m386). Nil drops them; the reconciler still reads
	// every state from GitHub.
	PRStates PRStateSink
	// inbox queues each verified delivery that does work, so the handler
	// answers 202 within GitHub's 10 s and RunInbox processes it out of band,
	// retrying a 5xx outcome (w3/m248). Nil (store-less operation) processes
	// every delivery inside the request, as before. Set by UseInbox.
	inbox GitWebhookInbox
	// wake nudges this replica's RunInbox right after an enqueue.
	wake chan struct{}
	// PushFiles lists the files of the commits a force push dropped, so the
	// Root Directory and Build Filters judge what it really changed
	// (w2/m1206). Nil, or a delivery the GitHub App did not sign, deploys a
	// force push its listed files alone would ignore.
	PushFiles PushFileLister
	// bodies is the byte budget large bodies share, read by the handler and
	// loaded by the inbox worker (webhook_body.go). bodyBudgetBytes sizes it
	// for a test; 0 is webhookBodyBudget.
	bodiesOnce      sync.Once
	bodies          *semaphore.Weighted
	bodyBudgetBytes int64
}

// largeBodyBudget is the budget of bodies over smallWebhookBody.
func (h *GitWebhook) largeBodyBudget() *semaphore.Weighted {
	h.bodiesOnce.Do(func() { h.bodies = semaphore.NewWeighted(cmp.Or(h.bodyBudgetBytes, webhookBodyBudget)) })
	return h.bodies
}

// PRStateSink applies one GitHub App pull_request delivery to the sessions in
// workspaceIDs (implemented by agentsessions.PRStates).
type PRStateSink interface {
	HandlePullRequestEvent(ctx context.Context, body []byte, workspaceIDs []string) error
}

// PRFeedbackSink queues feedback on agent-session pull requests, or starts a
// session for a `/bex` comment, from one GitHub App delivery confined to
// workspaceIDs (implemented by agentsessions.PRFeedback).
type PRFeedbackSink interface {
	HandlePRFeedback(ctx context.Context, event string, body []byte, workspaceIDs []string) (queued int, err error)
}

// WebhookReplayGuard is the durable replay ledger the mutating git-webhook
// deliveries claim before acting. Implemented by *store.PGStore.
type WebhookReplayGuard interface {
	ClaimGitWebhookDelivery(ctx context.Context, claim store.GitWebhookReplayClaim) (bool, error)
	ReleaseGitWebhookDelivery(ctx context.Context, claim store.GitWebhookReplayClaim) error
}

// InstallationResolver maps a GitHub App installation id to every workspace that
// has PROVED a binding for it (ADR078 §2 — the model is N:N since w2/m162).
// Implemented in the composition root over the git-connection store.
//
// An empty slice means no workspace has bound the installation. It never means
// "unscoped" — see scopesFor.
type InstallationResolver interface {
	WorkspacesForInstallation(ctx context.Context, installationID int64) (workspaceIDs []string, err error)
}

// configured reports whether at least one HMAC key is set.
func (h *GitWebhook) configured() bool { return h.Secret != "" || h.GitHubSecret != "" }

// verifiedKey identifies which configured HMAC key accepted a delivery.
type verifiedKey int

const (
	keyNone      verifiedKey = iota // no configured key matched
	keyManual                       // the shared manual secret (BEX_WEBHOOK_SECRET)
	keyGitHubApp                    // the GitHub App's app-wide secret (BEX_GITHUB_WEBHOOK_SECRET)
)

// verifyKey reports which configured key accepted the signature (keyNone if
// neither). Each validSignature call is constant-time (hmac.Equal) and both
// configured keys are always evaluated with no early return, so a remote timing
// analysis can't distinguish WHICH key matched — only that at least one did
// (w6/004). The identity is used server-side to CONFINE a GitHub App delivery to
// its installation's workspace (codex #7); it is never exposed to the caller.
func (h *GitWebhook) verifyKey(sig string, body []byte) verifiedKey {
	manual := h.Secret != "" && validSignature(h.Secret, sig, body)
	ghApp := h.GitHubSecret != "" && validSignature(h.GitHubSecret, sig, body)
	switch {
	case manual:
		return keyManual
	case ghApp:
		return keyGitHubApp
	default:
		return keyNone
	}
}

// scopesFor returns the workspaces an accepted delivery is confined to, and
// whether to act at all. Only the GitHub App key is confined: its payload carries
// a verifiable installation id, and the delivery may reach only workspaces that
// PROVED a binding for that installation.
//
// THE FAIL-CLOSED INVARIANT (codex #7, ADR057 round-6 #9, restated for N:N in
// ADR078 §4a). The property those reviews bought is NOT "the lookup returns one
// workspace" — that was a function signature. It is:
//
//   - an app-signed delivery reaches only proved workspaces, and
//   - an unresolvable one acts on NOTHING rather than degrading into the manual
//     key's deliberately global scope.
//
// So proceed=false (never an empty scope list with proceed=true) is how every
// unresolvable case exits in multitenant operation: unknown or unbound
// installation, absent installation id, unwired resolver, and lookup error
// alike. N:N changes only how many non-empty scopes there can be.
//
// A returned []string{""} would be a global match and must never occur: empty
// workspace ids are dropped by the resolver, and a wholly empty result fails
// closed here.
func (h *GitWebhook) scopesFor(ctx context.Context, key verifiedKey, installationID int64) (scopes []string, proceed bool) {
	if key != keyGitHubApp {
		// Manual key → one global scope (multitenant already rejects it at verify).
		return []string{""}, true
	}
	if h.Installations == nil || installationID == 0 {
		// Resolver unwired or the payload carries no installation id. Global
		// matching is only safe when a single workspace exists: in multitenant
		// operation the empty scope would scan and mutate every workspace's
		// Apps, so a partial configuration (GitHub webhook secret + store but
		// no GitHub service) must fail closed, not fall back to the manual
		// key's intentionally global scope (codex-security round-6 #9).
		if h.Multitenant {
			return nil, false
		}
		return []string{""}, true
	}
	workspaces, err := h.Installations.WorkspacesForInstallation(ctx, installationID)
	if err != nil {
		return nil, false // fail closed: a lookup error acts on nothing
	}
	scopes = make([]string, 0, len(workspaces))
	for _, ws := range workspaces {
		if ws != "" { // an empty id here would silently mean "global"
			scopes = append(scopes, ws)
		}
	}
	if len(scopes) == 0 {
		return nil, false // fail closed: an unknown/unbound installation acts on nothing
	}
	return scopes, true
}

// pushEvent is the slice of a GitHub/Gitea push payload the webhook needs: which
// ref moved, which repository it belongs to (matched against App.spec.repo),
// which files each pushed commit touched (matched against App.spec.rootDir
// and App.spec.buildFilter, monorepo support) — GitHub and Gitea both carry
// added/removed/modified paths per commit in this shape — and the head commit,
// which becomes the deploy row's provenance without a round trip to the git host.
// gitRepository is the repository block every git event carries; urls lists
// its addresses, any of which an App's spec.repo may name.
type gitRepository struct {
	// ID is GitHub's numeric repository id, which survives a rename or a
	// transfer (w10/m490). Gitea sends its own ids here, so only a GitHub
	// App-signed delivery's id is matched (tracks).
	ID       int64  `json:"id"`
	CloneURL string `json:"clone_url"`
	SSHURL   string `json:"ssh_url"`
	HTMLURL  string `json:"html_url"`
	URL      string `json:"url"`
}

func (r gitRepository) urls() []string { return []string{r.CloneURL, r.SSHURL, r.HTMLURL, r.URL} }

// tracks reports whether a service or Blueprint that stores storedRepo, and
// storedID as GitHub's id for it (0 when unknown), builds from this
// repository. byID is true for a GitHub App-signed delivery, whose repository
// id GitHub signed: a row that knows its id then matches by the id alone,
// whatever URL it stored, so a renamed or transferred repository keeps
// deploying, and a new repository created under an old name does not
// (w10/m490). Every other row, and a manual or Gitea delivery, matches by URL.
func (r gitRepository) tracks(storedRepo string, storedID int64, byID bool) bool {
	if byID && r.ID != 0 && storedID != 0 {
		return storedID == r.ID
	}
	return repoURLsMatch(storedRepo, r.urls()...)
}

type pushEvent struct {
	Ref   string `json:"ref"` // e.g. refs/heads/main
	After string `json:"after"`
	// Before is the branch's commit before the push, all zeros for a new
	// branch; Forced marks a force push, whose commits leave out the ones it
	// dropped (w2/m1206).
	Before      string `json:"before"`
	Forced      bool   `json:"forced"`
	Deleted     bool   `json:"deleted"`  // true when this push deleted the branch (git push --delete)
	RefType     string `json:"ref_type"` // push payloads never carry one; its presence marks a delete/create-shaped body
	DeliveryKey string `json:"-"`
	// Installation.ID is the GitHub App installation that delivered this event —
	// bound to exactly one workspace (w1/m65 F2), which confines an app-signed
	// delivery to that workspace's Apps (codex #7). Absent (0) for a manual/Gitea
	// push webhook.
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository gitRepository `json:"repository"`
	HeadCommit struct {
		ID        string `json:"id"`
		URL       string `json:"url"`
		Message   string `json:"message"`
		Timestamp string `json:"timestamp"` // ISO 8601, both hosts
	} `json:"head_commit"`
	Commits []struct {
		Added    []string `json:"added"`
		Removed  []string `json:"removed"`
		Modified []string `json:"modified"`
	} `json:"commits"`
}

// deleteEvent is the slice of GitHub's `delete` webhook payload the webhook needs
// (w7/m66): a branch (or tag) was deleted through the UI or API. GitHub delivers
// git-push deletions as a `push` with deleted=true (handled in ServeHTTP) and
// UI/API deletions as this separate `delete` event — a distinct type the app must
// also subscribe to (docs/ADR026-github-integration.md). ref is the plain branch
// name here, not a refs/heads/ ref.
type deleteEvent struct {
	Ref     string `json:"ref"`
	RefType string `json:"ref_type"` // "branch" | "tag"; only branch deletions matter
	// Installation.ID confines an app-signed branch-delete to its workspace, the
	// same as pushEvent (codex #7).
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository gitRepository `json:"repository"`
}

// commitInfo lifts the payload's head commit into the deploy row's provenance
// shape. Best-effort like every CommitInfo source: an absent head_commit (or an
// unparseable timestamp) degrades field-by-field, never fails the redeploy.
func (ev pushEvent) commitInfo() store.CommitInfo {
	if !validGitObjectID(ev.After) || isZeroSHA(ev.After) {
		return store.CommitInfo{}
	}
	return newCommitInfo(ev.After, ev.HeadCommit.Message, ev.HeadCommit.Timestamp)
}

// newCommitInfo is a deploy row's provenance from a git event's head commit;
// an unparsable timestamp is left out, as every CommitInfo source does. The
// message is bounded as the host reads bound it (core.BoundText): a NUL in the
// payload's head_commit.message decodes as a NUL rune, which the
// deploys.commit_message text column refuses (SQLSTATE 22021).
func newCommitInfo(sha, message, timestamp string) store.CommitInfo {
	info := store.CommitInfo{Hash: sha, Message: core.BoundText(message, len(message))}
	if at, err := time.Parse(time.RFC3339, timestamp); err == nil {
		utc := at.UTC()
		info.AuthorAt = &utc
	}
	return info
}

// changedPaths flattens the added/removed/modified paths across every commit
// in the push.
func (ev pushEvent) changedPaths() []string {
	var paths []string
	for _, c := range ev.Commits {
		paths = append(paths, c.Added...)
		paths = append(paths, c.Removed...)
		paths = append(paths, c.Modified...)
	}
	return paths
}

// slowDeliveryLog is how long a push delivery may take before its per-step
// timings are logged (w3/m248): GitHub gives up after 10 s, and bex-api cannot
// write a response after its 30 s WriteTimeout. Behind the inbox the line
// names a slow worker run, not a slow acknowledgement.
const slowDeliveryLog = 5 * time.Second

// deliveryTrace records how long each step of a push delivery took, so a slow
// or hung delivery names the step that held it.
type deliveryTrace struct {
	start, last time.Time
	steps       []string
}

func newDeliveryTrace() *deliveryTrace {
	now := time.Now()
	return &deliveryTrace{start: now, last: now}
}

func (t *deliveryTrace) mark(step string) {
	now := time.Now()
	t.steps = append(t.steps, fmt.Sprintf("%s=%s", step, now.Sub(t.last).Round(time.Millisecond)))
	t.last = now
}

// logIfSlow logs the trace when it has run for at least threshold. format and
// args name what was slow.
func (t *deliveryTrace) logIfSlow(ctx context.Context, threshold time.Duration, format string, args ...any) {
	total := time.Since(t.start)
	if total < threshold {
		return
	}
	log.Printf("webhook: slow %s total=%s ctxErr=%v steps=[%s]",
		fmt.Sprintf(format, args...), total.Round(time.Millisecond), ctx.Err(), strings.Join(t.steps, " "))
}

// slowAcknowledgementLog is how long a verified delivery's answer may take
// before the steps of answering it are logged (w3/m248): admission, the body
// arriving, verify (the signature and the queue-or-answer decision, CPU only),
// then store (the inbox insert) or inline (the work, when the delivery is
// answered in the request). Production answers in tens of milliseconds, and
// GitHub gives a delivery 10 s.
const slowAcknowledgementLog = time.Second

type deliveryArrivalKey struct{}

// StampDeliveryArrival notes when a delivery reached bex-api. Mounted outside
// the webhook's rate limiter, it lets a slow acknowledgement report the time
// spent before the handler ran.
func StampDeliveryArrival(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deliveryArrivalKey{}, time.Now())))
	})
}

// newAcknowledgementTrace times the answer to a delivery. With an arrival
// stamp its first step is admission: everything between the stamp and the
// handler.
func newAcknowledgementTrace(ctx context.Context) *deliveryTrace {
	t := newDeliveryTrace()
	if arrived, ok := ctx.Value(deliveryArrivalKey{}).(time.Time); ok {
		t.start, t.last = arrived, arrived
		t.mark("admission")
	}
	return t
}

// prFeedbackEvent is what the prefilter reads of a feedback delivery.
type prFeedbackEvent struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	CheckSuite struct {
		Conclusion string `json:"conclusion"`
	} `json:"check_suite"`
	Issue struct {
		State       string          `json:"state"`
		PullRequest json.RawMessage `json:"pull_request"`
	} `json:"issue"`
	PullRequest struct {
		State string `json:"state"`
	} `json:"pull_request"`
	Comment struct {
		Body string `json:"body"`
		User struct {
			Type string `json:"type"`
		} `json:"user"`
	} `json:"comment"`
}

// worthALookup drops, before any workspace lookup, the deliveries that can
// neither steer nor start a session. Check suites arrive for every commit of
// every installed repository and only a failed one steers. A comment must be
// new, a person's, and on an open pull request; an inline comment, whose
// review is delivered as well, matters only as a `/bex` command.
func (ev prFeedbackEvent) worthALookup(event string) bool {
	switch event {
	case "check_suite":
		return ev.Action == "completed" && (ev.CheckSuite.Conclusion == "failure" || ev.CheckSuite.Conclusion == "timed_out")
	case "issue_comment":
		onPullRequest := len(ev.Issue.PullRequest) > 0 && string(ev.Issue.PullRequest) != "null"
		return ev.Action == "created" && ev.Comment.User.Type == "User" && onPullRequest && ev.Issue.State == "open"
	case "pull_request_review_comment":
		_, command := github.BexCommand(ev.Comment.Body)
		return ev.Action == "created" && ev.Comment.User.Type == "User" && ev.PullRequest.State == "open" && command
	case "pull_request":
		return prStateActions[ev.Action]
	}
	return true
}

// prStateActions are the pull_request actions that can change a pull
// request's state; synchronize, labeled, edited and the rest are dropped
// before any workspace lookup.
var prStateActions = map[string]bool{"opened": true, "closed": true, "reopened": true, "ready_for_review": true, "converted_to_draft": true}

// deliveryScopes resolves a GitHub App delivery worth acting on to the
// workspaces its installation is bound to. Anything else acts on nothing:
// only the App's signed installation id says whose session it is.
func (h *GitWebhook) deliveryScopes(ctx context.Context, event string, body []byte, key verifiedKey) ([]string, bool) {
	installation, ok := prFeedbackInstallation(event, body, key)
	if !ok {
		return nil, false
	}
	scopes, proceed := h.scopesFor(ctx, key, installation)
	if !proceed || slices.Contains(scopes, "") {
		return nil, false
	}
	return scopes, true
}

// prFeedbackInstallation is deliveryScopes' check before any lookup: a GitHub
// App delivery worth acting on, and the installation it names.
func prFeedbackInstallation(event string, body []byte, key verifiedKey) (int64, bool) {
	if key != keyGitHubApp {
		return 0, false
	}
	var ev prFeedbackEvent
	if json.Unmarshal(body, &ev) != nil || ev.Installation.ID == 0 || !ev.worthALookup(event) {
		return 0, false
	}
	return ev.Installation.ID, true
}

// forwardPRFeedback hands a GitHub App delivery to the PR feedback sink,
// confined to the workspaces its installation is bound to. Anything else is
// dropped: only the App's signed installation id says whose session it is.
func (h *GitWebhook) forwardPRFeedback(ctx context.Context, event string, body []byte, key verifiedKey) (int, error) {
	if h.PRFeedback == nil {
		return 0, nil
	}
	scopes, ok := h.deliveryScopes(ctx, event, body, key)
	if !ok {
		return 0, nil
	}
	return h.PRFeedback.HandlePRFeedback(ctx, event, body, scopes)
}

// forwardPRState hands a GitHub App pull_request delivery to the state sink,
// confined like forwardPRFeedback to the installation's workspaces.
func (h *GitWebhook) forwardPRState(ctx context.Context, body []byte, key verifiedKey) error {
	if h.PRStates == nil {
		return nil
	}
	scopes, ok := h.deliveryScopes(ctx, "pull_request", body, key)
	if !ok {
		return nil
	}
	return h.PRStates.HandlePullRequestEvent(ctx, body, scopes)
}

// ServeHTTP verifies the signature, resolves the pushed repo+branch to matching
// Apps, and redeploys each. An absent/mismatched signature is 401 with no action.
// With the inbox wired, a verified delivery that does work is answered 202 once
// stored, and the redeploys happen in the worker.
func (h *GitWebhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		core.WriteErrStatus(w, http.StatusServiceUnavailable, "git webhook not configured (BEX_WEBHOOK_SECRET / BEX_GITHUB_WEBHOOK_SECRET unset)")
		return
	}
	trace := newAcknowledgementTrace(r.Context())
	body, release, err := readWebhookBody(r.Body, r.ContentLength, h.largeBodyBudget())
	defer release()
	trace.mark("body")
	switch {
	case errors.Is(err, errWebhookBodyTooLarge):
		core.WriteErrStatus(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", MaxWebhookBody))
		return
	case errors.Is(err, errWebhookBodyNoRoom):
		core.WriteErrStatus(w, http.StatusServiceUnavailable, "too many large deliveries at once; redeliver this webhook")
		return
	case err != nil:
		core.WriteErrStatus(w, http.StatusBadRequest, "cannot read body")
		return
	}
	key := h.verifyKey(r.Header.Get("X-Hub-Signature-256"), body)
	if key == keyNone {
		core.WriteErrStatus(w, http.StatusUnauthorized, "invalid or missing signature")
		return
	}
	// codex #4: in multitenant mode the shared manual secret (BEX_WEBHOOK_SECRET)
	// has no per-workspace binding — any holder can name another tenant's repo and
	// trigger deployments across all workspaces. Fail closed: only the GitHub App
	// key (confined via Installations) is accepted when Multitenant is true.
	if h.Multitenant && key == keyManual {
		core.WriteErrStatus(w, http.StatusForbidden, "manual webhook key disabled in multitenant mode; use the GitHub App webhook")
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	delivery := deliveryKey(r.Header.Get("X-GitHub-Delivery"), body)
	// w3/m248: a delivery that does work is stored and acknowledged at once,
	// and the inbox worker processes it (webhook_inbox.go). The rest answer
	// here without a lookup, as does everything when no store is wired.
	queue := h.inbox != nil && h.queueable(event, key, body)
	trace.mark("verify")
	if queue {
		h.enqueue(r.Context(), w, event, key, delivery, body)
		trace.mark("store")
	} else {
		h.serveDelivery(r.Context(), w, event, key, body, delivery)
		trace.mark("inline")
	}
	trace.logIfSlow(r.Context(), slowAcknowledgementLog, "acknowledgement of %s delivery %s (%d bytes)", eventName(event), delivery, len(body))
}

// serveDelivery runs one verified delivery and writes its outcome: inline for the
// request, or into the inbox worker's recorder, where a 5xx is a retry.
func (h *GitWebhook) serveDelivery(ctx context.Context, w http.ResponseWriter, event string, key verifiedKey, body []byte, delivery string) {
	// The GitHub App's one app-wide webhook also delivers lifecycle events
	// (ping on setup, installation/installation_repositories on grant changes).
	// They're validly signed, so don't 401 them — just no-op with 200. A branch
	// deletion arrives as its own `delete` event (w7/m66); an absent event header
	// (Gitea, or a manual GitHub push webhook) is treated as a push, preserving
	// the pre-App behavior byte-for-byte.
	if event == "delete" {
		h.serveDelete(ctx, w, body, key, delivery)
		return
	}
	if event == "issue_comment" || event == "pull_request_review" || event == "pull_request_review_comment" {
		queued, err := h.forwardPRFeedback(ctx, event, body, key)
		if err != nil {
			log.Printf("webhook: %s feedback: %v", event, err)
			core.WriteErrStatus(w, http.StatusBadGateway, "feedback could not be queued")
			return
		}
		core.WriteJSON(w, http.StatusOK, map[string]int{"queued": queued})
		return
	}
	if event == "pull_request" {
		if err := h.forwardPRState(ctx, body, key); err != nil {
			log.Printf("webhook: pull_request state: %v", err)
		}
		core.WriteJSON(w, http.StatusOK, map[string]string{"accepted": event})
		return
	}
	if event == "check_suite" {
		if _, err := h.forwardPRFeedback(ctx, event, body, key); err != nil {
			log.Printf("webhook: check_suite feedback: %v", err)
		}
		h.serveCheckSuite(ctx, w, body, key)
		return
	}
	if event != "" && event != "push" {
		core.WriteJSON(w, http.StatusOK, map[string]string{"ignored": event})
		return
	}
	h.servePush(ctx, w, body, key, delivery)
}

// servePush resolves a push to the Apps and Blueprints tracking its
// repository and branch, claims it per workspace, and redeploys them.
func (h *GitWebhook) servePush(ctx context.Context, w http.ResponseWriter, body []byte, key verifiedKey, delivery string) {
	var ev pushEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		core.WriteErrStatus(w, http.StatusBadRequest, "malformed push payload")
		return
	}
	// codex-security round 12, finding 10: the signature authenticates the body
	// but NOT the X-GitHub-Event header, so a captured signed delete/create/
	// ping body replayed with the header stripped (or set to "push") used to
	// reach this parser, where a delete payload unmarshals into a plausible
	// pushEvent (short ref, empty after) and could redeploy — while consuming
	// the replay claim the legitimate event would need. Bind the body to one
	// grammar: a real push (GitHub and Gitea alike) carries a full refs/…
	// ref and never a ref_type; anything else is rejected BEFORE any scope
	// resolution or claim.
	if !isPushShapedBody(&ev) {
		core.WriteErrStatus(w, http.StatusBadRequest, "payload shape does not match a push event")
		return
	}
	if !validGitObjectID(ev.After) {
		core.WriteErrStatus(w, http.StatusBadRequest, "push payload has an invalid after object id")
		return
	}
	ev.DeliveryKey = delivery
	trace := newDeliveryTrace()
	defer trace.logIfSlow(ctx, slowDeliveryLog, "delivery %s", ev.DeliveryKey)
	branch := strings.TrimPrefix(ev.Ref, "refs/heads/")
	// codex #7 / ADR078 §4a: confine a GitHub-App-signed delivery to the
	// workspaces that PROVED a binding for its installation. proceed=false ⇒
	// validly signed but unresolvable ⇒ act on nothing, never a global match.
	scopes, proceed := h.scopesFor(ctx, key, ev.Installation.ID)
	trace.mark("scopes")
	if !proceed {
		core.WriteJSON(w, http.StatusOK, map[string]any{"redeployed": []string{}})
		return
	}
	// Only GitHub signs the repository id it sends (w10/m490).
	byID := key == keyGitHubApp
	// Branch-delete carries no commit — Apps only (disable auto-deploy). Skip
	// Blueprint discovery/enqueue entirely (w8/m38).
	branchDeleted := ev.Deleted || isZeroSHA(ev.After)

	changes := newPushChanges(ev, key, h.PushFiles)
	claims := &deliveryClaims{h: h}
	redeployed, deleted := []string{}, []string{}
	anyFresh, anyWork := false, false

	for _, scope := range scopes {
		candidates, err := h.repoCandidates(ctx, ev.Repository, byID, scope)
		trace.mark("candidates")
		if err != nil {
			claims.release(ctx)
			core.WriteErr(w, err)
			return
		}

		var blueprintTargets []store.Blueprint
		if branchDeleted {
			candidates = branchCandidates(candidates, branch)
		} else {
			blueprintTargets, err = h.blueprintAutoSyncTargets(ctx, branch, scope, ev.Repository, byID, changes)
			trace.mark("blueprintTargets")
			if err != nil {
				claims.release(ctx)
				core.WriteErr(w, err)
				return
			}
		}
		// A valid delivery for a repository/branch this workspace does not track
		// must not allocate a permanent replay row: there is no mutation to
		// deduplicate, and a later App/Blueprint creation should still be allowed
		// to consume a redelivery.
		if len(candidates) == 0 && len(blueprintTargets) == 0 {
			continue
		}
		anyWork = true

		// codex round-8 #9: claim the exact signed bytes for THIS scope before its
		// mutation branch. A scope that already processed them is skipped, not an
		// abort — another workspace's delivery still has work to do.
		fresh, err := claims.claim(ctx, key, replayScope(key, scope, ev.Installation.ID), body)
		trace.mark("claim")
		if err != nil {
			claims.release(ctx)
			writeClaimErr(w, err)
			return
		}
		if !fresh {
			continue
		}
		anyFresh = true
		// Learn the repository id of rows that matched by URL, and move rows
		// that matched by id to the repository's current URL, before anything
		// below reads their repo (w10/m490).
		if byID {
			h.followRepository(ctx, ev.Repository, candidates, blueprintTargets)
			trace.mark("followRepository")
		}

		if branchDeleted {
			deleted = append(deleted, h.recordBranchDeletedCandidates(ctx, candidates, branch, ev.DeliveryKey)...)
			continue
		}
		// Check acceptance can fail on a storage or authoritative-source read.
		// Fail before any ordinary redeploy in this scope, and release its replay
		// claim so the sender can redeliver the failed request safely.
		err = h.prepareCheckedPush(ctx, ev, changes, branch, candidates)
		trace.mark("checkedPush")
		if err != nil {
			log.Printf("webhook: accept checked push: %v", err)
			claims.release(ctx)
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "failed to accept checked commit; redeliver this webhook")
			return
		}
		// Durable Blueprint intents before acknowledgment (w8/m38): enqueue first
		// so a failure returns 5xx (claims released → redelivery is safe) without
		// having already mutated Apps. Successful inserts survive an API restart.
		err = h.enqueueBlueprintAutoSyncIntents(ctx, key, body, ev.After, blueprintTargets)
		trace.mark("blueprintIntents")
		if err != nil {
			claims.release(ctx)
			core.WriteErrStatus(w, http.StatusInternalServerError, "failed to persist blueprint auto-sync intent")
			return
		}
		scopeRedeployed, _, err := h.redeployCandidates(ctx, ev, changes, branch, candidates)
		trace.mark(fmt.Sprintf("redeploy(%d)", len(candidates)))
		redeployed = append(redeployed, scopeRedeployed...)
		if err != nil {
			// A redeploy the worker could not finish is a retry, not a
			// completed delivery: the git host already has its 202, and
			// answering 200 would lose the push for the failed apps until
			// the next one. Release the scope's claim so the retry re-runs
			// it; apps already running the pushed commit are skipped, never
			// re-bumped (w3/m248). Without an inbox the git host sees the
			// answer, where a 5xx redelivers into a second bump of the apps
			// that already went — keep the 200 with the partial list there.
			if h.inbox != nil {
				claims.release(ctx)
				core.WriteErrStatus(w, http.StatusServiceUnavailable, "could not redeploy; retrying this delivery")
				return
			}
		}
		// Earlier completed scopes must retain their claims if a later one fails.
		claims.taken = nil
	}

	if branchDeleted {
		if anyWork && !anyFresh {
			core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": []string{}, "replayed": true})
			return
		}
		core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": deleted})
		return
	}
	// `replayed` stays exactly as it was for one scope: every scope that had work
	// had already processed these bytes, so nothing fresh happened.
	if anyWork && !anyFresh {
		core.WriteJSON(w, http.StatusOK, map[string]any{"redeployed": []string{}, "replayed": true})
		return
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"redeployed": redeployed})
}

// serveDelete handles GitHub's `delete` event — a UI/API branch (or tag)
// deletion. Only branch deletions produce a branch_deleted event; a tag deletion
// is a signed no-op.
func (h *GitWebhook) serveDelete(ctx context.Context, w http.ResponseWriter, body []byte, key verifiedKey, delivery string) {
	var ev deleteEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		core.WriteErrStatus(w, http.StatusBadRequest, "malformed delete payload")
		return
	}
	if ev.RefType != "branch" || strings.HasPrefix(ev.Ref, "refs/") {
		// ref_type must name a branch, and GitHub's delete payload carries the
		// bare branch name — a refs/-prefixed ref is a push-shaped body replayed
		// under the delete header (round 12, finding 10), a signed no-op.
		core.WriteJSON(w, http.StatusOK, map[string]string{"ignored": "delete " + ev.RefType})
		return
	}
	// codex #7 / ADR078 §4a: confine an app-signed delete to the workspaces that
	// proved a binding for its installation.
	scopes, proceed := h.scopesFor(ctx, key, ev.Installation.ID)
	if !proceed {
		core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": []string{}})
		return
	}
	branch := strings.TrimPrefix(ev.Ref, "refs/heads/")
	if branch == "" {
		core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": []string{}})
		return
	}
	claims := &deliveryClaims{h: h}
	deleted := []string{}
	anyFresh, anyWork := false, false
	for _, scope := range scopes {
		candidates, err := h.repoCandidates(ctx, ev.Repository, key == keyGitHubApp, scope)
		if err != nil {
			claims.release(ctx)
			core.WriteErr(w, err)
			return
		}
		candidates = branchCandidates(candidates, branch)
		if len(candidates) == 0 {
			continue
		}
		anyWork = true
		// codex round-8 #9: branch-delete handling mutates Apps (facts +
		// autoDeploy-off patches), so it claims the delivery like the push path.
		fresh, err := claims.claim(ctx, key, replayScope(key, scope, ev.Installation.ID), body)
		if err != nil {
			claims.release(ctx)
			writeClaimErr(w, err)
			return
		}
		if !fresh {
			continue
		}
		anyFresh = true
		deleted = append(deleted, h.recordBranchDeletedCandidates(ctx, candidates, branch, delivery)...)
	}
	if anyWork && !anyFresh {
		core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": []string{}, "replayed": true})
		return
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"branchDeleted": deleted})
}

// deliveryKey is the delivery's stable identity for fact idempotency: GitHub's
// X-GitHub-Delivery header, or a body hash for a host (Gitea) that omits it.
func deliveryKey(header string, body []byte) string {
	if header != "" {
		return header
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

// replayDigest is a mutating delivery's durable identity: the verified key class
// plus the exact signed bytes. The delivery HEADER is deliberately excluded —
// it is unsigned, so keying on it would let a replay change headers and slip
// past (codex round-8 #9). Two installations pushing byte-identical bodies
// cannot collide in practice (the payload embeds installation.id and repo
// URLs), and the key byte keeps a manual-key and an app-key acceptance of the
// same bytes distinct.
func replayDigest(key verifiedKey, body []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte{byte(key)})
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// scopedReplayDigest is the replay ledger's digest for one claim scope. The
// ledger's primary key is the digest ALONE (kept for pre-0104 rolling-upgrade
// compatibility), so under N:N fan-out (ADR078 §4a) the byte digest would let
// the first workspace's claim swallow every later workspace's: one push, one
// deploy. A workspace scope is therefore
// folded into the digest. The single-tenant fallback scopes keep the plain
// byte digest, so their existing claims still recognize a redelivery.
func scopedReplayDigest(key verifiedKey, scope string, body []byte) string {
	if !strings.HasPrefix(scope, workspaceReplayScopePrefix) {
		return replayDigest(key, body)
	}
	h := sha256.New()
	_, _ = h.Write([]byte{byte(key)})
	_, _ = h.Write([]byte(scope))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

const workspaceReplayScopePrefix = "workspace:"

// replayScope attributes each claim to the tenant that can cause it. In
// multitenant operation scope is the installation-bound workspace. The
// fallbacks exist only for the supported single-tenant configurations.
func replayScope(key verifiedKey, workspace string, installationID int64) string {
	if workspace != "" {
		return workspaceReplayScopePrefix + workspace
	}
	if key == keyGitHubApp && installationID != 0 {
		return "github-installation:" + strconv.FormatInt(installationID, 10)
	}
	if key == keyGitHubApp {
		return "github:single-tenant"
	}
	return "manual:single-tenant"
}

func (h *GitWebhook) replayClaim(key verifiedKey, scope string, body []byte) store.GitWebhookReplayClaim {
	keyClass, secret := storeKeyClass(key), h.Secret
	if key == keyGitHubApp {
		secret = h.GitHubSecret
	}
	return store.GitWebhookReplayClaim{
		Scope:    scope,
		KeyClass: keyClass,
		Epoch:    store.GitWebhookSigningEpoch(keyClass, secret),
		Digest:   scopedReplayDigest(key, scope, body),
	}
}

// deliveryClaims tracks the replay claims one delivery took across its fan-out
// (ADR078 §4a). Each workspace scope claims independently — its digest folds in
// the scope (scopedReplayDigest), because the ledger is unique on the digest
// alone — so one workspace's processing can neither swallow nor be swallowed by
// another's, and a redelivery is still refused per workspace.
//
// release() returns EVERY claim taken, and is called only when the delivery
// answers 5xx: the git host will redeliver, and that retry must not be swallowed
// by claims whose work never happened (codex round-8 #9). A delivery that
// completed — even with per-app failures, which this handler deliberately
// 200-swallows — keeps its claims: that IS the processed state.
type deliveryClaims struct {
	h     *GitWebhook
	taken []store.GitWebhookReplayClaim
}

// claim durably claims the signed body for one scope before that scope's
// mutation branch runs. fresh=false means these exact bytes were already
// processed for this scope; the caller skips it rather than aborting the others.
func (d *deliveryClaims) claim(ctx context.Context, key verifiedKey, scope string, body []byte) (fresh bool, err error) {
	if d.h.Replays == nil {
		return true, nil
	}
	c := d.h.replayClaim(key, scope, body)
	fresh, err = d.h.Replays.ClaimGitWebhookDelivery(ctx, c)
	if err != nil || !fresh {
		return fresh, err
	}
	d.taken = append(d.taken, c)
	return true, nil
}

func (d *deliveryClaims) release(ctx context.Context) {
	if d.h.Replays == nil || len(d.taken) == 0 {
		return
	}
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	for _, c := range d.taken {
		_ = d.h.Replays.ReleaseGitWebhookDelivery(releaseCtx, c)
	}
}

// writeClaimErr maps a claim failure onto its response: capacity and retired
// epochs are 503 (retryable), anything else the error's own status.
func writeClaimErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrGitWebhookReplayCapacity) || errors.Is(err, store.ErrGitWebhookReplayEpochRetired) {
		core.WriteErrStatus(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	core.WriteErr(w, err)
}

// isZeroSHA reports whether sha is git's all-zero object id, which a push
// carries in `after` when it deletes the branch. Empty is not a delete.
func isZeroSHA(sha string) bool {
	return validGitObjectID(sha) && strings.Trim(sha, "0") == ""
}

func validGitObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// isPushShapedBody reports whether the decoded body carries the mutually
// exclusive invariants of a push payload: a full refs/… ref (GitHub and Gitea
// both send refs/heads/<branch>, never the bare name) and no ref_type (the
// field that marks delete/create/tag payloads). This is what prevents an
// unsigned event-header swap from reinterpreting one signed grammar as
// another (codex-security round 12, finding 10).
func isPushShapedBody(ev *pushEvent) bool {
	return ev.RefType == "" && strings.HasPrefix(ev.Ref, "refs/")
}

// blueprintAutoSyncTargets discovers connected Blueprints independently of
// App candidates (w8/m38): auto_sync + branch + installation scope, then the
// repository match (gitRepository.tracks), then whether the push changed the
// Blueprint's file (pushChanges.blueprintChanged).
func (h *GitWebhook) blueprintAutoSyncTargets(ctx context.Context, branch, scope string, repo gitRepository, byID bool, changes *pushChanges) ([]store.Blueprint, error) {
	if h.Svc == nil || h.Svc.Blueprints == nil {
		return nil, nil
	}
	listed, err := h.Svc.Blueprints.ListAutoSyncBlueprints(ctx, branch, scope)
	if err != nil {
		return nil, err
	}
	out := make([]store.Blueprint, 0, len(listed))
	for _, b := range listed {
		if !repo.tracks(b.Repo, b.GitHubRepoID, byID) {
			continue
		}
		if !changes.blueprintChanged(ctx, h.Svc.GitFetcher, b) {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

// blueprintManifestPathChanged reports whether the Blueprint's configured
// manifest path is among the push's changed files. Empty/incomplete path
// evidence fails open (do not suppress a real change — w8/m38 t002).
func blueprintManifestPathChanged(bpPath string, changed []string) bool {
	if len(changed) == 0 {
		return true
	}
	want := path.Clean(autoSyncPath(bpPath))
	for _, p := range changed {
		if path.Clean(p) == want {
			return true
		}
	}
	return false
}

// autoSyncPath is the file a Blueprint auto-syncs from: its stored path, or
// render.yaml when it stores none.
func autoSyncPath(bpPath string) string {
	if bpPath == "" {
		return CanonicalBlueprintFilename
	}
	return bpPath
}

// enqueueBlueprintAutoSyncIntents persists one intent per selected Blueprint
// before the webhook acknowledges success. A store failure fails the delivery
// (5xx) so GitHub retries; the replay claim is released by finishClaim.
func (h *GitWebhook) enqueueBlueprintAutoSyncIntents(ctx context.Context, key verifiedKey, body []byte, commitSHA string, targets []store.Blueprint) error {
	if len(targets) == 0 || h.Svc == nil || h.Svc.Blueprints == nil {
		return nil
	}
	digest := replayDigest(key, body)
	for _, b := range targets {
		_, err := h.Svc.Blueprints.EnqueueBlueprintAutoSyncIntent(ctx, store.BlueprintAutoSyncIntent{
			TenantID:       b.TenantID,
			BlueprintID:    b.ID,
			DeliveryDigest: digest,
			CommitSHA:      commitSHA,
			Path:           autoSyncPath(b.Path),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// repoCandidates resolves the non-mutating repository/workspace match before a
// replay claim is allocated. This keeps unrelated valid pushes out of the
// durable ledger and supplies a stable candidate snapshot to the mutation pass.
// byID matches by GitHub's repository id where the App carries one
// (gitRepository.tracks). Both ordinary services and git-backed Build Source
// carriers match (ADR097 § Git-push auto-builds, w2/m610); image-backed Build
// Sources are excluded, and branch-delete / checksPass paths exclude carriers.
func (h *GitWebhook) repoCandidates(ctx context.Context, repo gitRepository, byID bool, scope string) ([]appv1alpha1.App, error) {
	var list appv1alpha1.AppList
	if err := h.Svc.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	candidates := make([]appv1alpha1.App, 0)
	for i := range list.Items {
		a := &list.Items[i]
		if core.IsBuildSource(a) && a.Spec.Image != "" {
			continue
		}
		if scope != "" && a.Labels[core.LabelTenant] != scope {
			continue
		}
		if a.Spec.Repo == "" || !repo.tracks(a.Spec.Repo, core.GitHubRepoID(a), byID) {
			continue
		}
		candidates = append(candidates, *a)
	}
	return candidates, nil
}

// branchCandidates filters repo candidates for branch-deletion handling. Build
// Source carriers are excluded: Render exposes no autoDeploy toggle on Build
// Sources, so deleting a branch must neither disable auto-builds nor emit
// service-only branch_deleted facts (ADR097 § Git-push auto-builds).
func branchCandidates(candidates []appv1alpha1.App, branch string) []appv1alpha1.App {
	matched := make([]appv1alpha1.App, 0, len(candidates))
	for i := range candidates {
		if core.IsBuildSource(&candidates[i]) {
			continue
		}
		if branchMatches(candidates[i].Spec.Branch, branch) {
			matched = append(matched, candidates[i])
		}
	}
	return matched
}

// recordBranchDeletedCandidates records a branch_deleted event for every App
// among candidates, those tracking the deleted branch on the pushed repository,
// and disables its auto-deploy — the branch it built from is gone, so Render
// (and bex) stop auto-deploying it. It reads/writes through the raw client: the
// HMAC signature already authorized this call. Returns the affected service
// names.
func (h *GitWebhook) recordBranchDeletedCandidates(ctx context.Context, candidates []appv1alpha1.App, branch, deliveryKey string) []string {
	affected := []string{}
	for i := range candidates {
		a := &candidates[i]
		if core.IsBuildSource(a) {
			continue
		}
		h.recordBranchDeletedFact(ctx, a, branch, deliveryKey)
		if a.Spec.AutoDeploy {
			if err := h.disableAutoDeploy(ctx, a); err != nil {
				log.Printf("webhook: disable auto-deploy for %s after branch delete: %v", a.Name, err)
			}
		}
		affected = append(affected, a.Name)
	}
	return affected
}

// recordBranchDeletedFact appends the closed branch_deleted fact — the deleted
// branch name in branch_from, no commit, no value. Idempotent by delivery+app.
func (h *GitWebhook) recordBranchDeletedFact(ctx context.Context, app *appv1alpha1.App, branch, deliveryKey string) {
	if core.IsBuildSource(app) || h.Svc.EventFacts == nil {
		return
	}
	appID := managedAppID(app)
	if appID == "" {
		return
	}
	fact := store.ServiceEventFact{
		SourceKey:  fmt.Sprintf("git:%s:%s:branch_deleted", deliveryKey, appID),
		AppID:      appID,
		Type:       store.EventFactBranchDeleted,
		At:         h.Svc.Now().UTC(),
		BranchFrom: branch,
	}
	if _, err := h.Svc.EventFacts.InsertServiceEventFact(ctx, fact); err != nil {
		log.Printf("events: record branch delete for %s: %v", appID, err)
	}
}

// disableAutoDeploy clears spec.autoDeploy on the App — a direct CR patch, the
// same field SetAutoDeploy owns (not projection-owned, so it survives resync).
func (h *GitWebhook) disableAutoDeploy(ctx context.Context, app *appv1alpha1.App) error {
	patch := client.MergeFrom(app.DeepCopy())
	app.Spec.AutoDeploy = false
	core.SetAutoDeployDisabledReason(app, "")
	clearCheckedPending(app)
	return h.Svc.Client.Patch(ctx, app, patch)
}

// prepareCheckedPush persists every eligible checked acceptance before this
// workspace's ordinary deployment mutations. Failed intake is not acknowledged.
func (h *GitWebhook) prepareCheckedPush(ctx context.Context, ev pushEvent, changes *pushChanges, branch string, candidates []appv1alpha1.App) error {
	for i := range candidates {
		a := &candidates[i]
		if !checksGated(a.Spec) || !branchMatches(a.Spec.Branch, branch) || changes.ignoredReason(ctx, &a.Spec, ev.HeadCommit.Message) != "" {
			continue
		}
		if err := h.Svc.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
			continue
		}
		if err := h.awaitChecks(ctx, a, ev.commitInfo()); err != nil {
			return err
		}
	}
	return nil
}

// redeployCandidates redeploys those of candidates, the Apps whose spec.repo
// matches the pushed repository, whose tracked branch matches the pushed ref.
// It reads/writes through the raw client (not the authorized List/verbs): the
// HMAC signature already authorized this call. It also returns a set of tenant
// IDs whose Apps share this repo (used for blueprint auto-sync post-response).
func (h *GitWebhook) redeployCandidates(ctx context.Context, ev pushEvent, changes *pushChanges, branch string, candidates []appv1alpha1.App) (redeployed []string, tenants map[string]struct{}, err error) {
	redeployed = []string{}
	tenants = map[string]struct{}{}
	for i := range candidates {
		a := &candidates[i]
		// Collect tenant IDs for all apps sharing this repo (for blueprint auto-sync).
		if t := a.Labels[core.LabelTenant]; t != "" {
			tenants[t] = struct{}{}
		}
		// autoDeploy gates push-triggered redeploys on services (Render's
		// autoDeploy: no). Git-backed Build Sources have no user-facing
		// autoDeploy toggle on Render: matching pushes always rebuild the
		// carrier, and each linked service's own autoDeploy governs fan-out
		// (ADR097 § Git-push auto-builds).
		if rollout.RequireAutoDeploy(a) != nil {
			continue
		}
		if !branchMatches(a.Spec.Branch, branch) {
			continue
		}
		// Behind the inbox a retry re-runs the whole scope after its claim
		// was released: an app already running the pushed commit keeps it,
		// never re-bumped (lost-never-doubled). Spec.BuildCommit is the
		// last source deploy's commit (redeployFetched stamps it on every
		// bump); a first attempt only meets it on a redelivery the replay
		// ledger already skips. A rollback's temporary image override means
		// the app is not on that commit even when BuildCommit names it, so
		// an override still rebuilds. Without an inbox every pass is a
		// first attempt — a redelivery the git host sent again — so the
		// check stays off there and the behavior is byte-for-byte what it
		// was.
		if h.inbox != nil && ev.After != "" && a.Spec.Image == "" && a.Spec.BuildCommit == ev.After {
			continue
		}
		if reason := changes.ignoredReason(ctx, &a.Spec, ev.HeadCommit.Message); reason != "" {
			h.recordCommitIgnored(ctx, a, ev, reason)
			continue
		}
		// codex #6: enforce the billing lifecycle gate on push-triggered
		// redeploys — a delinquent workspace must not keep triggering builds via
		// git push. Best-effort like other per-app failures: log and skip rather
		// than 5xx (which would cause retries and generation churn).
		if err := h.Svc.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
			log.Printf("webhook: skip redeploy %s: billing enforced: %v", a.Name, err)
			continue
		}
		// checksPass (w1/m181): the push names the commit to deploy once its
		// GitHub checks pass (serveCheckSuite). Checks that already passed — a
		// commit CI checked on another branch before this fast-forward — deploy
		// it now, since no further suite will complete for it. checksGated
		// excludes Build Source carriers.
		if checksGated(a.Spec) {
			if h.deployIfChecksPass(ctx, a, ev.commitInfo()) {
				redeployed = append(redeployed, a.Name)
			}
			continue
		}
		_, rerr := h.Svc.redeployFetched(ctx, a, ev.commitInfo())
		if errors.Is(rerr, rollout.ErrAutoDeployOff) {
			continue
		}
		if rerr != nil {
			// Log here and keep processing the remaining candidates so one
			// failing app never starves healthy siblings (and the inbox-less
			// path keeps returning 200 with every healthy app redeployed).
			// The caller decides the verdict on the first error: behind the
			// inbox a 5xx retries the delivery (the git host already has its
			// 202, and the retry skips apps already on this commit above
			// instead of re-bumping them); without an inbox the git host sees
			// the answer, where a 5xx redelivers into a second bump of the
			// apps that already went — each retry stamps a new
			// spec.restartedAt, incrementing the CR generation and triggering
			// a full rebuild (the generation churn that can fill the Zot
			// registry volume) — so that path keeps the 200 with the partial
			// list instead.
			log.Printf("webhook: redeploy %s: %v", a.Name, rerr)
			if err == nil {
				err = fmt.Errorf("redeploy %s: %w", a.Name, rerr)
			}
			continue
		}
		redeployed = append(redeployed, a.Name)
	}
	return redeployed, tenants, err
}

// commitIgnoredReason is the auto-deploy decision for one service and one push
// on its tracked branch: "" deploys it, anything else is the commit_ignored
// reason. A skip phrase in the head commit's message wins; then the changed
// paths decide (pathsIgnoredReason).
func commitIgnoredReason(spec *appv1alpha1.AppSpec, message string, paths []string) string {
	if commitHasSkipPhrase(message) {
		return store.EventReasonSkipPhrase
	}
	return pathsIgnoredReason(spec.RootDir, spec.BuildFilter, paths)
}

// skipPhrases are Render's (render.com/docs/deploys § Skipping an auto-deploy,
// read 2026-11-16): "[skip render]" or "[render skip]", where "render" may be
// replaced with "deploy" or "cd". The page says nothing about letter case;
// bex matches any case.
var skipPhrases = []string{"[skip render]", "[render skip]", "[skip deploy]", "[deploy skip]", "[skip cd]", "[cd skip]"}

func commitHasSkipPhrase(message string) bool {
	message = strings.ToLower(message)
	for _, phrase := range skipPhrases {
		if strings.Contains(message, phrase) {
			return true
		}
	}
	return false
}

func (h *GitWebhook) recordCommitIgnored(ctx context.Context, app *appv1alpha1.App, ev pushEvent, reason string) {
	if core.IsBuildSource(app) || h.Svc.EventFacts == nil {
		return
	}
	appID := managedAppID(app)
	if appID == "" {
		return
	}
	commitID := ev.HeadCommit.ID
	if commitID == "" {
		commitID = ev.After
	}
	commitURL := ev.HeadCommit.URL
	if commitURL != "" && !core.ValidAbsoluteHTTPURL(commitURL) {
		commitURL = ""
	}
	fact := store.ServiceEventFact{
		SourceKey: fmt.Sprintf("git:%s:%s:ignored", ev.DeliveryKey, appID),
		AppID:     appID, Type: store.EventFactCommitIgnored, At: h.Svc.Now().UTC(),
		ReasonCode: reason, CommitID: commitID, CommitURL: commitURL,
	}
	if _, err := h.Svc.EventFacts.InsertServiceEventFact(ctx, fact); err != nil {
		log.Printf("events: record ignored commit for %s: %v", appID, err)
	}
}

// repoURLsMatch reports whether specRepo names any of the given repository URL
// forms, each canonicalized so an https clone URL matches a ".git"-suffixed spec.
// Shared by the push and delete paths (gitRepository.tracks) and the
// repository-identity reads.
func repoURLsMatch(specRepo string, urls ...string) bool {
	want := core.CanonicalRepo(specRepo)
	if want == "" {
		return false
	}
	for _, u := range urls {
		if u != "" && core.CanonicalRepo(u) == want {
			return true
		}
	}
	return false
}

// branchMatches reports whether an App tracking specBranch should redeploy for a
// push to branch. An empty spec.branch tracks "main" (the CR default).
func branchMatches(specBranch, branch string) bool {
	if specBranch == "" {
		specBranch = appv1alpha1.DefaultBranch
	}
	return branch == "" || specBranch == branch
}

// pathsIgnoredReason decides a push by its changed files, as Render's
// monorepo-support page does for a service's Root Directory (App.spec.rootDir)
// and Build Filters (App.spec.buildFilter); every cell, with the sentence it
// rests on, is in docs/render-artifacts/auto-deploy-filters.md. A changed file
// triggers a deploy when no ignored path matches it ("ignoring a path takes
// precedence over including it") and either included paths are set and one
// matches it, wherever it lies ("your build filters can include paths from
// other directories in your repo"), or none are set and it lies under the Root
// Directory. The push deploys ("") when any changed file triggers, or when the
// payload carries no changed paths at all, since there is nothing to filter
// on. Otherwise the reason is root_directory when no included paths are set
// and no changed file lies under the Root Directory, and build_filter
// otherwise. Globs are repository-root-relative.
func pathsIgnoredReason(rootDir string, bf *appv1alpha1.BuildFilterSpec, paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	var included, ignored []string
	if bf != nil {
		included, ignored = bf.Paths, bf.IgnoredPaths
	}
	anyUnderRoot := false
	for _, p := range paths {
		p = strings.TrimPrefix(p, "/")
		var candidate bool
		if len(included) > 0 {
			candidate = matchesAnyGlob(included, p)
		} else {
			candidate = underRootDir(rootDir, p)
			anyUnderRoot = anyUnderRoot || candidate
		}
		if candidate && !matchesAnyGlob(ignored, p) {
			return ""
		}
	}
	if len(included) == 0 && !anyUnderRoot {
		return store.EventReasonRootDirectory
	}
	return store.EventReasonBuildFilter
}

// underRootDir reports whether the repository-relative path lies under rootDir.
// An empty rootDir is the repository root, which holds every path.
func underRootDir(rootDir, path string) bool {
	dir := strings.Trim(rootDir, "/")
	return dir == "" || path == dir || strings.HasPrefix(path, dir+"/")
}

// matchesAnyGlob reports whether path matches any of the doublestar glob patterns
// (Render's dialect: *, **, ?, and [class] wildcards, "/"-separated). A malformed
// pattern — which the API layer rejects on write (store.ValidGlob) — simply never
// matches here, so a bad hand-applied CR can't wedge the webhook.
func matchesAnyGlob(globs []string, path string) bool {
	for _, g := range globs {
		if ok, err := doublestar.Match(strings.TrimPrefix(g, "/"), path); err == nil && ok {
			return true
		}
	}
	return false
}

// validSignature verifies a "sha256=<hex>" header against the HMAC-SHA256 of
// body under secret, in constant time. Anything malformed is a mismatch.
func validSignature(secret, header string, body []byte) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got, err := hex.DecodeString(header[len(prefix):])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

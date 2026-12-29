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

// Package agentsessions owns the tenant-facing lifecycle of cloud coding-agent
// sessions from ADR047 D3. It records intent in the control plane, delegates
// sandbox mechanism to internal/sandbox, and only mints an attach ticket: the
// isolated gateway remains the sole session ingress.
package agentsessions

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	PhaseCreating      = "creating"
	PhaseRunning       = "running"
	PhaseResuming      = "resuming"
	PhaseRedispatching = "redispatching"
	PhaseCompleted     = "completed"
	PhaseFailed        = "failed"
	PhaseCanceling     = "canceling"
	PhaseCanceled      = "canceled"
)

// Session states (ADR094 D7): a coarse, derived answer to "is it done?" that a
// client reads instead of decoding Phase. Phase stays the lifecycle field.
const (
	StateWorking    = "working"
	StateNeedsInput = "needs_input" // reserved and never emitted (.pm/DO_NOT_DO.md #APPROVAL-MODE)
	StateSucceeded  = "succeeded"
	StateFailed     = "failed"
	StateCanceled   = "canceled"
)

// stateOf maps a lifecycle phase to its coarse state. An unknown phase reads as
// working: a client keeps waiting rather than treating it as finished.
func stateOf(phase string) string {
	switch phase {
	case PhaseCompleted:
		return StateSucceeded
	case PhaseFailed:
		return StateFailed
	case PhaseCanceled:
		return StateCanceled
	default:
		return StateWorking
	}
}

// phasesOfState lists the phases a state covers (the inverse of stateOf);
// ok is false for a name that is not a state. needs_input covers no phase yet.
func phasesOfState(state string) ([]string, bool) {
	switch state {
	case StateWorking:
		return []string{PhaseCreating, PhaseRunning, PhaseResuming, PhaseRedispatching, PhaseCanceling}, true
	case StateNeedsInput:
		return nil, true
	case StateSucceeded:
		return []string{PhaseCompleted}, true
	case StateFailed:
		return []string{PhaseFailed}, true
	case StateCanceled:
		return []string{PhaseCanceled}, true
	}
	return nil, false
}

// steerable reports whether a follow-up message is accepted now: the turn has
// ended (completed or failed), the session is not canceled, it is not
// archived, and it does not review a fork's pull request, which takes one turn
// (errForkReviewOneTurn). It mirrors the refusals in Steer.
func steerable(record store.AgentSession) bool {
	return record.ArchivedAt == nil && !record.IsForkReview() && (record.Phase == PhaseCompleted || record.Phase == PhaseFailed)
}

// Delivery mode records how a turn's sandbox was obtained (ADR047 D8 phase 1):
// resume of the existing sandbox, or a re-dispatch onto a fresh sandbox+clone.
const (
	DeliveryResume     = "resume"
	DeliveryRedispatch = "redispatch"
)

// Driver turn states written to the sandbox status file
// (lego/agent-image/driver/src/session.mjs); the Completer switches on these.
const (
	driverStateRunning     = "running"
	driverStateSucceeded   = "succeeded"
	driverStateInterrupted = "interrupted" // a person stopped the turn (ADR047 D12)
	driverStateFailed      = "failed"
	// driverStateReady is the only status of a sandbox resume started for an
	// editor (ADR054 D8): its checkout is ready, and it runs no turn.
	driverStateReady = "ready"
)

// AgentConfig is the stable cross-surface driver contract. Agent selects the
// installed ACP adapter, Model is passed to that driver, Task is the initial
// fire-and-forget prompt, and Template selects a platform-registered agent
// sandbox image (never an arbitrary image supplied by a tenant). GitHubCLI
// is the session's own `gh` binding (w10/m561), which only a workspace admin
// names (w10/044): nil inherits the workspace's, false turns `gh` off for the
// session, and true (never under a mandatory off) turns it on. Set at create
// only.
type AgentConfig struct {
	Agent         string `json:"agent" jsonschema:"the coding agent to run: the id of one of agents in get_agent_session_capabilities, such as claude"`
	Model         string `json:"model,omitempty" jsonschema:"the model the agent runs, by id: on the platform model route one of the agent's models in get_agent_session_capabilities; default the workspace's default model"`
	ModelEndpoint string `json:"modelEndpoint,omitempty" jsonschema:"omit it: each agent has one registered model endpoint, and any other is refused"`
	Task          string `json:"task" jsonschema:"what the agent is to do, as its first prompt: at most 100,000 bytes"`
	Template      string `json:"template,omitempty" jsonschema:"the sandbox template to run on, one of templates in get_agent_session_capabilities (agent, with 2 CPUs and 4 GB, or a larger one); default the workspace's defaultTemplate"`
	GitHubCLI     *bool  `json:"githubCli,omitempty" jsonschema:"this session's gh binding, which only a workspace admin may name (AGENT_SESSION_GITHUB_CLI_LOCKED, reason admin_required): omit to inherit the workspace's GitHub CLI setting; false turns gh off for this session; true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory). A child session can only turn gh off. A workspace admin changes it later with update_agent_session on /mcp"`
}

// AgentProfile is a selectable, secret-free agent option for the phone composer
// (w11/m6 t001): the short ACP-adapter selector plus a human label. Model
// endpoints, templates, and egress destinations never appear here — those stay
// desktop configuration.
type AgentProfile struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// ModelKeyReady is whether this profile can reach its model in the
	// workspace: through the platform route (the claude profile on a routed
	// workspace) or the workspace's own model key. A profile that is not ready
	// is refused at create with AGENT_SESSION_MODEL_KEY_REQUIRED.
	ModelKeyReady bool `json:"modelKeyReady"`
	// Model is the model a session of this profile runs when it names none
	// (w10/m516): the workspace default while it is offered, else the platform catalog's first
	// model or the profile's fixed one. Nil when the provider's own default
	// runs (the workspace's own key and no workspace default).
	Model *string `json:"model"`
	// Models are the models a session of this profile may name: the platform
	// route's catalog models the workspace's admins left on for the claude
	// profile (w10/m527), the one fixed model of a profile
	// that runs only it (muse, deepseek). Empty where any model id the
	// workspace's own provider serves is accepted.
	Models []string `json:"models"`
}

// GitHubReadinessView is the mobile-safe slice of a workspace's GitHub App
// connection: whether a draft PR can be opened, the connected account login for
// display, and — when NOT connected — the desktop install URL to remediate.
// Installation ids and tokens never cross this projection.
type GitHubReadinessView struct {
	Connected    bool   `json:"connected"`
	AccountLogin string `json:"accountLogin,omitempty"`
	InstallURL   string `json:"installUrl,omitempty"`
}

// Capabilities is the composer/readiness projection (w11/m6 t001). It reveals
// what a client needs to compose and gate a session — selectable agent
// profiles, the agent sandbox templates a session may name (w10/m519: their
// names and sizes, never an image or an internal sandbox template) and
// readiness booleans — and deliberately carries none of the raw AgentConfig
// secret surface (model endpoint, egress) nor any credential. Enabled is false
// when the feature is not wired; Ready folds the two provisioning gates
// (GitHub App + BYO model key) so the composer can present a single submit
// affordance with desktop-configuration callouts for whatever is missing.
// TemplateOffer is the agent environment's (Environment).
type Capabilities struct {
	Enabled       bool                `json:"enabled"`
	GitHub        GitHubReadinessView `json:"github"`
	ModelKeyReady bool                `json:"modelKeyReady"`
	Agents        []AgentProfile      `json:"agents"`
	Ready         bool                `json:"ready"`
	Attachments   AttachmentLimits    `json:"attachments"`
	// SSHEnabled says sessions here can be opened in an editor over SSH
	// (ADR054): a session's sshAddress appears unless it is canceled or
	// archived, and connecting to it wakes a sandbox that closed (D9), as
	// resume does (D8).
	SSHEnabled bool `json:"sshEnabled"`
	// TerminalEnabled says a session's page can open a shell in its sandbox
	// from the browser (w10/m615, ADR054 D10): createAgentSessionShellSession
	// mints a Terminal ticket for every session that is neither canceled nor
	// archived, starting a sandbox that closed, as resume does.
	TerminalEnabled bool `json:"terminalEnabled"`
	TemplateOffer
}

// agentProfiles is the fixed, secret-free presentation metadata for the
// operator-owned release-locked agent profile manifest. Tests require
// exact membership parity so an uninstalled adapter cannot be advertised.
func agentProfiles() []AgentProfile {
	return []AgentProfile{
		{ID: "claude", Label: "Claude Code"},
		{ID: "codex", Label: "Codex"},
		{ID: "gemini", Label: "Gemini"},
		{ID: "muse", Label: "Muse Code"},
		{ID: "deepseek", Label: "DeepSeek Harness"},
	}
}

type CreateRequest struct {
	OwnerID         string      `json:"ownerId,omitempty"`
	ResumeSessionID *string     `json:"resumeSessionId,omitempty" jsonschema:"wake this session (ags-…) instead of creating one: a sandbox that closed starts again, and no agent turn runs; the rest of the request is then ignored. An empty value is refused"`
	Repo            *string     `json:"repo,omitempty" jsonschema:"the GitHub repository to work on, as owner/name, which the workspace must have connected (AGENT_SESSION_REPO_NOT_CONNECTED otherwise); omit it for a session with no repository, branch or pull request. An empty value is refused"`
	Branch          string      `json:"branch,omitempty" jsonschema:"the branch to push to, which must start with bex-agent/ and have at most 255 characters; default bex-agent/<the session's id>. Ignored without repo"`
	AgentConfig     AgentConfig `json:"agentConfig,omitempty" jsonschema:"which agent runs, its task, and optionally its model and sandbox; required unless resumeSessionId is sent"`
	EgressAllowlist []string    `json:"egressAllowlist,omitempty" jsonschema:"hosts to reach besides the ones the workspace's network tier allows (get_agent_environment on /mcp reads the tier): exact public hostnames, with no scheme, port, path or wildcard; at most 32, the workspace's customHosts included. A follow-up message names its own"`
	// IdempotencyKey makes a create safe to retry (ADR094 D4): the same key and
	// request within 24 h returns the first session (created=false); the same key
	// with a different request is a 409. 1-128 printable ASCII.
	IdempotencyKey *string `json:"idempotencyKey,omitempty" jsonschema:"makes a retried create harmless: for 24 hours the same key and request return the session the first attempt created, and the key with another request is refused (AGENT_SESSION_IDEMPOTENCY_KEY_REUSED). 1-128 printable ASCII characters, no spaces; an empty value is refused"`
	// AutomationID is the automation that fires this create (ADR101 D5). Only
	// the scheduler sets it; no client surface decodes it.
	AutomationID string `json:"-"`
	// Title is the display title (default: the task's first line); Tags are up to
	// 20 filter and cost-attribution labels, each [a-z0-9:_-]{1,64} (ADR094 D3).
	Title string   `json:"title,omitempty" jsonschema:"the session's display title, at most 200 characters; default the task's first line"`
	Tags  []string `json:"tags,omitempty" jsonschema:"labels list_agent_sessions can filter by: at most 20, each [a-z0-9:_-]{1,64}"`
	// AttachmentIDs are uploads to attach to the first turn (ADR095 D3).
	AttachmentIDs []string `json:"attachmentIds,omitempty" jsonschema:"files to give the turn, by attachment id (att-…, from upload_agent_attachment): at most 10, each once"`
	// OutputSchema makes the first turn's result machine-readable (ADR094 D5):
	// a JSON Schema object of at most 64 KiB with no external $ref, Draft 7 as on
	// Devin unless it declares or needs 2020-12 (compileOutputSchema). The
	// agent submits a result that validates against it; outcome.result carries
	// the last valid final one. OutputRequired (default true when a schema is
	// set) fails the turn STRUCTURED_OUTPUT_MISSING if it ends without one.
	OutputSchema   map[string]any `json:"outputSchema,omitempty" jsonschema:"a JSON Schema object (at most 64 KiB, no external $ref) the turn's result must satisfy, read as Draft 7 unless its $schema or a 2020-12-only keyword makes it 2020-12; read the result from outcome.result"`
	OutputRequired *bool          `json:"outputRequired,omitempty" jsonschema:"default true when outputSchema is set: a turn that ends without a final valid result fails STRUCTURED_OUTPUT_MISSING"`
	// MaxSpendUSD is a per-session ceiling on the platform model's customer
	// price in USD (ADR094 D8), under the workspace's monthly cap: once the
	// session has spent it, its next model request is refused
	// AGENT_MODEL_SPEND_CAP_REACHED (scope session) and the turn fails. Only a
	// session on the platform model route is metered; any other session is
	// refused 400 AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE rather than left
	// unbounded.
	SessionSecretsInput
	// Skills are workspace skills the first turn must use (ADR099 D4), at
	// most 5: Devin's playbook_id.
	Skills []SkillInvocation `json:"skills,omitempty" jsonschema:"workspace skills (list_agent_skills) this turn must follow, at most 5, each with optional arguments for $ARGUMENTS"`
	// ParentSessionID makes this session a child of an existing, active
	// session of the same workspace (ADR102): the caller needs can_operate on
	// the parent, the child's spend counts against the parent's ceiling, and it
	// inherits (and may narrow) the parent's secrets.
	ParentSessionID *string  `json:"parentSessionId,omitempty" jsonschema:"start this session as a child of the active session with this id (same workspace; you need to be able to operate it; an empty value is refused): at most 3 levels deep and 5 live children per parent. The child's spend counts against the parent's maxSpendUSD ceiling and may not exceed what is left of it; the child inherits the parent's secrets, and secretNames may only narrow them (inline secrets are refused)"`
	MaxSpendUSD     *float64 `json:"maxSpendUSD,omitempty" jsonschema:"a ceiling on this session's platform model spend in USD (more than 0, at most 100000); the turn fails AGENT_MODEL_SPEND_CAP_REACHED with scope session once reached. Needs the platform model route; a session on the workspace's own model key is refused AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE"`
	// Takeover makes the session take over an existing pull request. Only the
	// PR intake sets it, for a `/bex` comment; no client surface decodes it.
	Takeover *PRTakeover `json:"-"`
	// Review makes the session review a pull request and change nothing. Only
	// the internal PR intake sets it; no surface reads it.
	Review *PRReview `json:"-"`
	// platformKey marks an IdempotencyKey bex minted itself (a spawn, a
	// takeover, a review or an automation run), which may use the namespaces a client
	// key may not.
	platformKey bool
	// startedBy is the member the first turn works for when that is not the
	// session's creator: the one the spawning agent's own turn works for
	// (Service.turnStarter). No surface reads it.
	startedBy string
	// invalid is an argument the GraphQL adapter could not read (an
	// outputSchema that is no JSON object), refused once the caller is
	// authorized, so a caller with no access reads that refusal
	// (w34-routine/389).
	invalid error
}

// parent is the session to start this one under, "" for none.
func (req *CreateRequest) parent() string {
	return strings.TrimSpace(deref(req.ParentSessionID))
}

// deref is an optional argument's text, "" for one left out.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// optional is deref's inverse: s as an optional argument, left out for "".
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// SteerRequest is a follow-up prompt turn on an existing session (ADR047 D8
// phase 1). The BYO model key is sourced from OpenBao (ADR047 D7), never the
// request, so no secret rides this input.
type SteerRequest struct {
	SessionID string `json:"-"`
	Prompt    string `json:"prompt,omitempty"`
	// IdempotencyKey makes a retried send harmless (ADR047 D12): the same key
	// and request return what the first attempt did, the turn it started or
	// the message it queued, another request with it is refused. Optional,
	// 1-128 printable ASCII characters, unique per session.
	IdempotencyKey *string `json:"idempotencyKey,omitempty"`
	// mode and queuedMessageID are set by this package's own callers, never
	// by a client. queuedMessageID names the queued message the dispatcher is
	// delivering: the turn starts although messages are pending (it is the
	// head of them), is refused while a turn runs, and records the message
	// delivered in the transaction that starts it.
	mode            steerMode
	queuedMessageID string
	// startedBy is CreateRequest's, for a message a parent's agent sends its
	// child; "" is the caller.
	startedBy string
	// invalid is CreateRequest's: an argument the GraphQL adapter could not
	// read, refused once the caller is authorized.
	invalid         error
	EgressAllowlist []string `json:"egressAllowlist,omitempty"`
	// AttachmentIDs are uploads to attach to this turn (ADR095 D3).
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
	// OutputSchema and OutputRequired are this turn's structured-output contract
	// (ADR094 D5), exactly as on CreateRequest; a turn without a schema is free-form.
	OutputSchema   map[string]any `json:"outputSchema,omitempty"`
	OutputRequired *bool          `json:"outputRequired,omitempty"`
	SessionSecretsInput
	// Skills are workspace skills this turn must use (ADR099 D4).
	Skills []SkillInvocation `json:"skills,omitempty"`
	// Model switches the session's model from the turn this message starts
	// (w10/m516, Devin's agent selector): a queued message switches it when
	// it is delivered. Empty keeps the session's model.
	Model string `json:"model,omitempty"`
}

// steerMode says what Steer does with a message that cannot start a turn now.
type steerMode int

const (
	// steerQueues is every client's: a message sent while a turn runs, or
	// behind messages already queued, is queued (ADR047 D12).
	steerQueues steerMode = iota
	// steerYields is PR feedback (ADR047 D11): it is never queued, and is
	// refused while a turn runs or a person's messages are queued, so theirs
	// go first.
	steerYields
)

// SessionSecretsInput attaches secrets to a session (ADR098 D1), Devin's
// secret_ids and session_secrets: references to workspace agent secrets and
// inline values for this session only. Both reach the agent as env vars from
// the next dispatch; values are write-only and redacted from the transcript.
type SessionSecretsInput struct {
	SecretNames []string      `json:"secretNames,omitempty" jsonschema:"names of workspace agent secrets (list_agent_secrets) to expose to the agent as env vars of the same name"`
	Secrets     []SecretInput `json:"secrets,omitempty" jsonschema:"inline secrets for this session only, deleted with it; an inline name wins over a workspace secret of the same name. At most 20 secrets per session in total"`
}

// View is byte-for-byte the same domain shape projected by REST, GraphQL, and
// MCP. Ticket/URL/ExpiresAt are present only on create/resume/steer; list/get
// never mint ambient attach authority.
type View struct {
	ID          string      `json:"id"`
	OwnerID     string      `json:"ownerId"`
	Repo        string      `json:"repo"`
	Branch      string      `json:"branch"`
	Title       string      `json:"title,omitempty"`
	Tags        []string    `json:"tags,omitempty"`
	AgentConfig AgentConfig `json:"agentConfig"`
	SandboxID   string      `json:"sandboxId,omitempty"`
	Phase       string      `json:"phase"`
	// State is the coarse derived state (ADR094 D7): working, needs_input,
	// succeeded, failed or canceled. Steerable says a follow-up message is
	// accepted now, so a finished-but-open session is never ambiguous.
	State     string `json:"state"`
	Steerable bool   `json:"steerable"`
	// ForkReview marks a session that reviews a fork's pull request (ADR047
	// D11): it runs one turn, takes no message, and its sandbox opens for
	// nobody.
	ForkReview bool `json:"forkReview,omitempty"`
	// WaitingFor says what a working session waits for before its turn can
	// start: "sandbox_capacity" while no sandbox machine has room for it
	// (ADR047 § w10/m497); absent otherwise. WaitingSince is when it began.
	WaitingFor   string     `json:"waitingFor,omitempty"`
	WaitingSince *time.Time `json:"waitingSince,omitempty"`
	// MaxSpendUSD is the session's maxSpendUSD ceiling as a decimal string, or
	// absent when it has none (ADR094 D8).
	MaxSpendUSD string `json:"maxSpendUSD,omitempty"`
	// SecretNames are the names of the secrets attached to the session
	// (ADR098); a value is never returned.
	SecretNames []string `json:"secretNames,omitempty"`
	// AppliedSecrets are the secrets the latest dispatch applied, each with
	// its source: inline, explicit (named), repo or workspace (ADR098 D9).
	// Names only, never a value.
	AppliedSecrets []AppliedSecret `json:"appliedSecrets"`
	// EnvironmentBuildID is the repository environment build the latest turn's
	// sandbox booted from (ADR111 D4); absent when it ran the setup steps.
	EnvironmentBuildID string `json:"environmentBuildId,omitempty"`
	// AutomationID is the agent automation that started the session (ADR101
	// D5); absent for a session started by a person or client.
	AutomationID string `json:"automationId,omitempty"`
	// CreatedBy is the subject that started the session (w7/m296, Devin's
	// user_id): a member's identity id, or a machine API key's client id.
	// An automation's sessions carry the automation creator and a child
	// session its parent's creator: the person whose authority it runs with
	// (ADR101 D4, ADR102 D9). Absent on rows from before it was recorded.
	CreatedBy string `json:"createdBy,omitempty"`
	// ParentSessionID, RootSessionID and Depth are the ADR102 lineage: the
	// session that spawned this one (absent on a top-level session), the top
	// of its tree and its distance from it.
	ParentSessionID string `json:"parentSessionId,omitempty"`
	RootSessionID   string `json:"rootSessionId,omitempty"`
	Depth           int    `json:"depth,omitempty"`
	// ChildCount includes settled direct children on single-session reads.
	// Lists, trees and mutation responses do not compute this count.
	ChildCount int    `json:"childCount"`
	Status     string `json:"status"`
	HeadSHA    string `json:"headSha,omitempty"`
	PRURL      string `json:"prUrl,omitempty"`
	PRNumber   int    `json:"prNumber,omitempty"`
	// PRState is the pull request's state as bex last read it from GitHub:
	// open (a draft too), merged or closed (Devin's pr_state); absent until
	// first read. PRStateAt is when it last changed.
	PRState   string     `json:"prState,omitempty"`
	PRStateAt *time.Time `json:"prStateAt,omitempty"`
	// PRAutoMerge is the GitHub auto-merge armed on the open pull request as
	// bex last read it, with who armed it and when, as Devin Review's merge
	// bar shows it; absent when none is. PRMergeQueued is set while it is in
	// its base branch's merge queue. Both clear once it is merged or closed
	// (w10/047).
	PRAutoMerge   *PRAutoMerge `json:"prAutoMerge,omitempty"`
	PRMergeQueued bool         `json:"prMergeQueued,omitempty"`
	Turns         int          `json:"turns,omitempty"`
	DeliveryMode  string       `json:"deliveryMode,omitempty"`
	// DeliveryNote is the driver's plain-language account of what a completed
	// turn left undelivered (ADR090): uncommitted changes, unpushed commits, or
	// a pushed branch with no pull request. The work stays in the sandbox only
	// until it is closed after the idle TTL. Empty when the agent delivered.
	DeliveryNote string `json:"deliveryNote,omitempty"`
	// Queued is the message a steer queued instead of running (ADR047 D12);
	// absent on every other answer. PendingMessages is how many messages wait
	// to run next, set on single-session reads, steer answers and lists.
	// QueuedMessages lists them, next first, on a single-session read.
	Queued          *QueuedMessage  `json:"queuedMessage,omitempty"`
	PendingMessages int             `json:"pendingMessages,omitempty"`
	QueuedMessages  []QueuedMessage `json:"queuedMessages,omitempty"`
	FailureReason   string          `json:"failureReason,omitempty"`
	// FailureReasonCode is a stable code for the failure's cause when a client
	// acts on it: SANDBOX_CAPACITY_LIMIT for a dispatch refused at the
	// workspace's sandbox limit (w5/m132). Clients decide by it, never by the
	// sentence's wording.
	FailureReasonCode string `json:"failureReasonCode,omitempty"`
	// FailureCause is what caused the failure: beside SANDBOX_START_FAILED,
	// pool_full, image_pull, runtime, quota or unknown (ADR047 § w10/m497);
	// beside a model provider's failure, its status (http_503) or rate_limited
	// (w9/m1195); beside AGENT_SESSION_TURN_LIMIT_REACHED, the limit the turn
	// ended on (turnLimitCauses). Empty beside any other code.
	FailureCause string     `json:"failureCause,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	CanceledAt   *time.Time `json:"canceledAt,omitempty"`
	// SSHAddress is the Render-shaped `ags-<xid>@<BEX_SSH_HOST>` an editor uses to
	// open the session's sandbox over SSH (ADR054 D5 — "Open in Zed"). Present
	// when BEX_SSH_HOST is configured and the session is neither canceled nor
	// archived: a login opens a sandbox that is up, waits for one that is
	// starting, and wakes a closed one (ADR054 D9, w10/m597), so a surfaced
	// address always connects; empty otherwise. It carries no credential — auth
	// is the caller's own SSH key.
	SSHAddress string `json:"sshAddress,omitempty"`
	Ticket     string `json:"ticket,omitempty"`
	// URL is the phase-2 raw-ACP WebSocket gateway origin (BEX_AGENT_SESSION_GATEWAY_URL)
	// — not where a client GETs the phase-1 SSE conversation stream. StreamURL is
	// that: the exact `<APIPublicURL>/v1/agent-sessions/<id>/stream` a caller
	// connects to for phase 1 (ADR047 D9), so clients stop deriving it themselves
	// (w3/013). Empty when BEX_API_PUBLIC_URL is unset — same graceful-degradation
	// shape as the deploy-hook URLs that field already drives.
	URL       string     `json:"url,omitempty"`
	StreamURL string     `json:"streamUrl,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// ArchivedAt marks the session archived (ADR065 D1): out of the working set,
	// mutation verbs refused, reads always allowed. Nil ⇒ in the working set.
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	// Created is set on create responses only: true for a new session, false
	// when an idempotent retry returned the session its key already named.
	Created *bool `json:"created,omitempty"`
	// Outcome is the compact result an LLM reads instead of the transcript
	// (ADR094 D7). Summary is filled only by the single-session read.
	Outcome *Outcome `json:"outcome,omitempty"`
	// TurnOrigins say which turns PR feedback started (ADR047 D11): a review,
	// a comment or a failed CI run. Only a single-session read carries them.
	TurnOrigins []TurnOrigin `json:"turnOrigins,omitempty"`

	// listQueue lists the pending messages on demand: set by a single-session
	// read that counted them only.
	listQueue     func(context.Context) []QueuedMessage
	loadPending   func() int
	loadOrigins   func() []TurnOrigin
	countChildren func() (int, error)
}

// Outcome is the compact account of where a session stands (ADR094 D7): its
// state, whether it accepts a message, the latest turn's final answer, and
// what it delivered: the PR and the files it shared, and the validated
// structured result. cost arrives with a later milestone and stays absent until then.
type Outcome struct {
	State     string `json:"state"`
	Steerable bool   `json:"steerable"`
	Turn      int    `json:"turn"`
	// Summary is the final assistant text of the latest completed turn, clipped
	// to maxOutcomeSummaryChars head-and-tail. Empty until a turn completes.
	Summary           string       `json:"summary,omitempty"`
	PullRequest       *PullRequest `json:"pullRequest,omitempty"`
	DeliveryNote      string       `json:"deliveryNote,omitempty"`
	FailureReasonCode string       `json:"failureReasonCode,omitempty"`
	// Files are the files the agent shared (share_file) in the same turn as
	// Summary (ADR095 D11). Fetch one with get_agent_attachment / …/content.
	// Like Summary it is computed only on the single-session read and wait, so
	// a list page omits it rather than reporting "no files".
	Files []TurnAttachment `json:"files,omitempty"`
	// Result is the current turn's last valid final submission against its
	// outputSchema (ADR094 D5), or absent: the turn had no schema, has not
	// submitted a final result yet, or ended without one. Like Summary it is
	// computed only on the single-session read and wait. A non-final (partial)
	// result is on the transcript turn, not here.
	Result any `json:"result,omitempty"`
	// Cost is what the session's platform-route model requests and its
	// sandbox compute cost so far (ADR094 D7); absent when it has neither.
	// Computed only on the single-session read, wait and webhook.
	Cost *Cost `json:"cost,omitempty"`

	// Only GraphQL single-session reads defer these fields to their resolvers.
	loadSummary func() string
	loadFiles   func() []TurnAttachment
	loadResult  func() any
	loadCost    func() *Cost
}

// Cost is what one session has cost so far, as decimal strings to the
// micro-dollar ("0.42", "0.001234"), never floats. Like Devin's single
// per-session consumption figure, TotalUSD is the one number to compare with
// the bill; the parts say where it went (ADR094 D7, w9/m178).
type Cost struct {
	// ModelUSD is the session's total agent_model_cost_microusd (ADR091).
	ModelUSD string `json:"modelUSD"`
	// ComputeUSD is what the bill charges for the session's sandboxes: the
	// weighted sandbox_compute_seconds of the hours before
	// estimatedCost.agentSandboxUsageBilledFrom, and the used CPU and
	// allocated memory from it (w6/m566), each at its billed rate. Sandboxes
	// reaped before attribution shipped (migration 0206) are not counted.
	ComputeUSD string `json:"computeUSD"`
	// TotalUSD is ModelUSD + ComputeUSD.
	TotalUSD string `json:"totalUSD"`
}

// PRAutoMerge is GitHub auto-merge armed on a session's pull request: its
// merge method (merge, squash or rebase), and the GitHub login that armed it
// and when, each absent when GitHub does not say (w10/047).
type PRAutoMerge struct {
	Method    string     `json:"method"`
	EnabledBy string     `json:"enabledBy,omitempty"`
	EnabledAt *time.Time `json:"enabledAt,omitempty"`
}

// PullRequest is the PR the agent opened for the session (ADR090).
type PullRequest struct {
	URL     string `json:"url"`
	Number  int    `json:"number,omitempty"`
	HeadSHA string `json:"headSha,omitempty"`
	// State is open, merged or closed once read (Devin's pr_state).
	State string `json:"state,omitempty"`
}

// Archived-filter wire vocabulary for the session list (ADR065 D3). Empty and
// ArchivedFalse both mean the default working set (archived excluded).
const (
	ArchivedFalse = "false"
	ArchivedTrue  = "true"
	ArchivedAll   = "all"
)

// List page bounds (ADR065 D3). Agent sessions are a bex extension (no Render
// twin), and the dashboard's working-set poll wants a fuller default page than
// Render's public 20/100 contract — so the bounds are local, not core's.
const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// ListRequest is the cross-surface session-list contract (ADR065 D3): the
// archived membership selector (default: unarchived — the working set), the
// phase/repo/created filters, and Render-idiom keyset pagination (Cursor is the
// prior page's last item id; a shorter/empty page signals the end). It is
// never wire-decoded — each adapter builds it field-by-field.
type ListRequest struct {
	OwnerID  string
	Archived string
	Phases   []string
	// States filters by the coarse derived state (ADR094 D7); it expands to the
	// phases it covers and intersects with Phases when both are given. Tag keeps
	// sessions carrying that tag (ADR094 D3).
	States []string
	Tag    string
	Repo   string
	// AutomationID keeps the sessions one automation started (ADR101 D5);
	// ParentSessionID keeps the direct children of one session (ADR102). Both
	// must be ids of their kind, or the list is a 400 AGENT_SESSION_FILTER_INVALID.
	AutomationID    string
	ParentSessionID string
	// Mine keeps the sessions the caller started (Devin's sidebar default);
	// CreatedBy keeps the sessions any of these subjects started (Devin v3
	// user_ids). Given together, the caller joins the set (w7/m296).
	Mine      bool
	CreatedBy []string
	// PRStates keeps the sessions whose pull request is open, merged or
	// closed (Devin's pr_state).
	PRStates []string
	// QueryParams is set by REST, whose phase, state and prState are
	// repeatable query parameters where GraphQL and MCP take the lists phases,
	// states and prStates: a refusal names the one the call sent.
	QueryParams   bool
	CreatedBefore time.Time
	CreatedAfter  time.Time
	Cursor        string
	Limit         int
}

// TranscriptPart is one durable conversation part in the poll-shaped transcript
// read (ADR065 D2). Part is the stored payload, surfaced raw — valid JSON from
// both writers (the gateway tee and the Completer harvest). Under the ADR051
// item model it is a completed item: a UIMessage `text` / `reasoning` /
// `dynamic-tool` part (a clipped tool output carries `truncated: true` and the
// `[bex: N chars clipped]` marker, plus `fullOutput: true` when its complete
// text is readable through ToolOutput), a data snapshot, or a standalone chunk
// (`start`, `finish`, …). The stream replay expands each item back into the
// standard chunks; rows from before the item model are still single chunks.
// Partial marks an item the live stream ended inside of: the harvest may
// later complete it, re-inserting the complete copy under a NEW seq with the
// same (Turn, PartIndex) — a poller merges by that identity, and renders parts
// in (Turn, PartIndex) order.
type TranscriptPart struct {
	Seq       int64           `json:"seq"`
	PartIndex int64           `json:"partIndex"`
	Turn      int             `json:"turn"`
	Part      json.RawMessage `json:"part"`
	Partial   bool            `json:"partial,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
}

// ToolOutput is one tool call's complete outputs (w10/m18), keyed by field:
// "output", "errorText", or "terminal:<terminalId>" ("terminal" without an
// id). Each is at most 1 MiB; a longer one ends in
// "[bex: full output capped at 1 MiB, N chars omitted]".
type ToolOutput struct {
	SessionID  string            `json:"sessionId"`
	Turn       int               `json:"turn"`
	ToolCallID string            `json:"toolCallId"`
	Outputs    map[string]string `json:"outputs"`
}

// TranscriptTurn is the role-correct user side of a durable conversation turn,
// plus the honest completeness result for its assistant transcript.
type TranscriptTurn struct {
	Turn                int        `json:"turn"`
	Prompt              string     `json:"prompt"`
	DeliveryMode        string     `json:"deliveryMode"`
	TranscriptComplete  bool       `json:"transcriptComplete"`
	TranscriptTruncated bool       `json:"transcriptTruncated"`
	TruncationReason    string     `json:"truncationReason,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	CompletedAt         *time.Time `json:"completedAt,omitempty"`
	// Interrupted says a person stopped the turn before it ended on its own
	// (ADR047 D12).
	Interrupted bool `json:"interrupted"`
	// Retention says what became of the work the turn's sandbox held
	// undelivered (its disk, ADR047 D12, w22/m413, w10/m491): one of the
	// Retention* values, "none" for every turn that kept nothing and owed
	// nothing. RetainedUntil is when a "kept" disk expires;
	// RetentionLostReason is why a "lost" one was, one of the
	// RetentionLostReason* values, absent when the reason is not one of them.
	// RetentionCause is what ended the sandbox (RetentionCause*), and
	// UnpushedCommits and UncommittedChanges are what was at stake, absent when
	// unknown; all three are absent when the retention is "none".
	Retention           string     `json:"retention"`
	RetainedUntil       *time.Time `json:"retainedUntil,omitempty"`
	RetentionLostReason string     `json:"retentionLostReason,omitempty"`
	RetentionCause      string     `json:"retentionCause,omitempty"`
	UnpushedCommits     *int       `json:"unpushedCommits,omitempty"`
	UncommittedChanges  *bool      `json:"uncommittedChanges,omitempty"`
	// StartNote is set on a turn that started from a fresh checkout although
	// the turn before it left work undelivered: the sentence its delivery note
	// begins with, saying that work could not be restored or was lost.
	StartNote string `json:"startNote,omitempty"`
	// Attachments are the files this turn attached (ADR095 D3); never null.
	Attachments []TurnAttachment `json:"attachments"`
	// OutputSchema is the JSON Schema the turn was accepted with (ADR094 D5),
	// absent for a free-form turn. Result is the agent's last valid submission,
	// readable while the turn runs; ResultFinal says it declared that one final
	// (only a final result becomes outcome.result).
	OutputSchema   any  `json:"outputSchema,omitempty"`
	OutputRequired bool `json:"outputRequired,omitempty"`
	Result         any  `json:"result,omitempty"`
	ResultFinal    bool `json:"resultFinal,omitempty"`
	// Skills are the workspace skills this turn invoked (ADR099 D4); never null.
	Skills []SkillInvocation `json:"skills"`
}

// TurnAttachment is one file of a turn: an input it attached, or a file the
// agent shared in it (Outcome.Files).
type TurnAttachment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
}

// TranscriptPage is one seq-keyset page of a session's transcript. Clients page
// by echoing NextAfterSeq as afterSeq; an empty Parts signals the end.
type TranscriptPage struct {
	Parts        []TranscriptPart `json:"parts"`
	Turns        []TranscriptTurn `json:"turns"`
	NextAfterSeq int64            `json:"nextAfterSeq"`
}

// AppliedSecret is one secret a session's latest turn received and why.
type AppliedSecret struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// queued is the session's pending messages: those already listed, or listed
// now by a read that counted them only.
func (v View) queued(ctx context.Context) []QueuedMessage {
	if v.QueuedMessages == nil && v.listQueue != nil {
		return v.listQueue(ctx)
	}
	return v.QueuedMessages
}

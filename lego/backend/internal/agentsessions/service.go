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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/drivergrant"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const ticketTTL = 90 * time.Second

type Store interface {
	CreateAgentSession(context.Context, store.AgentSession) (store.AgentSession, error)
	ListAgentDispatchesDue(context.Context, time.Time) ([]store.AgentDispatch, error)
	AbandonAgentDispatch(context.Context, store.AgentDispatch, time.Time, store.AgentSessionFailure) (store.TerminalTurnFact, error)
	DeferAgentDispatchCleanup(context.Context, store.AgentDispatch, time.Time) error
	// MarkAgentDispatchWaiting keeps a dispatch waiting for room on the
	// sandbox pool alive (ADR047 § w10/m497) and stores its input;
	// ResumeAgentDispatchWait claims a waiting dispatch whose replica stopped,
	// for another to carry on its wait (w10/022).
	MarkAgentDispatchWaiting(ctx context.Context, d store.AgentDispatch, now, next time.Time, spec []byte) (time.Time, bool, error)
	ResumeAgentDispatchWait(ctx context.Context, d store.AgentDispatch, next time.Time) ([]byte, error)
	GetAgentSession(context.Context, string) (store.AgentSession, error)
	// SetAgentSessionAppliedSecrets records the names (and sources) the
	// latest dispatch applied (ADR098 D9).
	SetAgentSessionAppliedSecrets(context.Context, string, []store.AppliedSecret) error
	ListAgentSessions(context.Context, string, store.AgentSessionListQuery) ([]store.AgentSession, error)
	ListAgentSessionsByPhases(context.Context, []string) ([]store.AgentSession, error)
	SetAgentSessionLifecycle(context.Context, string, string, string, string, bool) (store.AgentSession, error)
	// Resume's editor sandbox (ADR054 D8): a finished session with none goes
	// to resuming, binds the sandbox the start made, and settles back to its
	// finished phase with it; one whose sandbox is still up keeps it. One whose
	// sandbox is closing begins with that sandbox's id. Both name the member
	// the sandbox is opened for. The bind and the settle name the start
	// (AgentSession.EditorStarts), and change nothing once it is over.
	BeginAgentSessionEditorStart(ctx context.Context, id, closing, openedBy string) (store.AgentSession, error)
	BindAgentSessionEditorSandbox(ctx context.Context, id string, start int, sandboxID string) (store.AgentSession, error)
	SettleAgentSessionEditorStart(ctx context.Context, id string, start int) (store.AgentSession, error)
	KeepAgentSessionSandboxForEditor(ctx context.Context, id, sandboxID, openedBy string) (store.AgentSession, error)
	// SetAgentSessionCanceled terminalizes Cancel with a CAS + turn timing fact.
	SetAgentSessionCanceled(context.Context, string) (store.AgentSession, store.TerminalTurnFact, error)
	// Archive (ADR065 D1): the orthogonal list-state flag; never touches phase.
	SetAgentSessionArchived(context.Context, string, bool) (store.AgentSession, error)
	ReplaceAgentSessionTags(context.Context, string, []string) (store.AgentSession, error)
	// SetAgentSessionGitHubCLI sets or removes (nil) the session's own `gh`
	// binding (w10/m599); an archived session comes back unchanged.
	SetAgentSessionGitHubCLI(context.Context, string, *bool) (store.AgentSession, error)
	BeginAgentSessionTurn(context.Context, string, string, string, string, string, store.AgentAttachmentBinding, store.AgentTurnOutput, []string, []store.TurnSkill, *string, string) (store.AgentSession, error)
	// RecordAgentSessionResult stores the structured result submitted for the
	// session's current turn (ADR094 D5); false when the turn takes none.
	RecordAgentSessionResult(ctx context.Context, sessionID string, turn int, result json.RawMessage, final bool) (bool, error)
	// RedactAgentSessionResult writes back the redacted copy of a result a
	// read found stored unredacted (storedResult), unless the row changed.
	RedactAgentSessionResult(ctx context.Context, sessionID string, turn int, stored, redacted json.RawMessage) error
	RecordAgentSessionDispatch(context.Context, string, string, string, string, string, int) (store.AgentSession, error)
	FinalizeAgentSession(ctx context.Context, id string, turn int, phase, headSHA, deliveryNote, failureReason string) (store.AgentSession, store.TerminalTurnFact, error)
	// StampAgentSessionFailureCode sets the stable failureReasonCode, and its
	// failureCause if it has one, on a session just failed with exactly that
	// reason.
	StampAgentSessionFailureCode(ctx context.Context, id, reason, code, cause string) error
	// AgentSessionModelFailures are the provider's 5xx and 429 statuses the
	// model proxy reported for the turn (w9/m1195).
	AgentSessionModelFailures(ctx context.Context, sessionID string, turn int) ([]int, error)
	// EndMemberAgentTurns ends as failed the turn of every session in the
	// workspace that is starting or running for one of starters.
	EndMemberAgentTurns(ctx context.Context, workspaceID string, starters []string, failure store.AgentSessionFailure) ([]store.EndedAgentTurn, error)
	// EndMemberAgentEditors ends the members' open shells in the workspace's
	// session sandboxes, and the editor sandboxes opened for them.
	EndMemberAgentEditors(ctx context.Context, workspaceID string, members []string) ([]string, error)
	DeleteAgentSession(context.Context, string) error
	// Parent and child sessions (ADR102): a whole tree, the descendant check,
	// the sessions a cancel must cancel, the recorded cancel cause, and the
	// spend headroom of a session's tree.
	CountAgentSessionChildren(ctx context.Context, workspaceID, parentID string) (int, error)
	AgentSessionSubtree(ctx context.Context, workspaceID, rootID string) ([]store.AgentSession, error)
	IsAgentSessionDescendant(ctx context.Context, workspaceID, ancestorID, sessionID string) (bool, error)
	ListUnfinishedAgentSessionDescendants(ctx context.Context, workspaceID, sessionID string) ([]store.AgentSession, error)
	SetAgentSessionCancelCause(ctx context.Context, id, reason, code string) error
	AgentSessionCeilingHeadroom(ctx context.Context, workspaceID, sessionID string) (headroom int64, bounded bool, err error)
	// Deferred-teardown reaping (ADR054 D6, generalized by w2/m67 / w10/m15):
	// the Completer defers a finished session's sandbox teardown while an editor
	// SSH session is open AND for the idle grace after the last
	// interaction. AgentSessionSSHActivity returns both signals: whether a fresh
	// still-open editor session pins the sandbox, and the last SSH disconnect time
	// (feeding the idle clock alongside the session's turn-end).
	AgentSessionSSHActivity(ctx context.Context, resourceID string, freshSince time.Time) (hasFreshOpen bool, lastEnded *time.Time, err error)
	// ListTerminalAgentSessionsWithSandbox returns terminal rows still holding a
	// sandbox whose sandbox_reap_after is due (nil or <= now). `now` drives the
	// backoff gate — there is no updated_at recency window (w5/m99 t002).
	ListTerminalAgentSessionsWithSandbox(ctx context.Context, now time.Time) ([]store.AgentSession, error)
	ScheduleAgentSessionSandboxReap(ctx context.Context, id string, now time.Time) error
	ClearAgentSessionSandbox(ctx context.Context, id, sandboxID string) error
	ListPreviousSandboxTeardownsDue(ctx context.Context, now time.Time) ([]store.AgentDispatch, error)
	ClearPreviousSandboxTeardown(ctx context.Context, sessionID string, turn int) error
	DeferPreviousSandboxTeardown(ctx context.Context, sessionID string, turn int, next time.Time) error
	HoldAgentSessionSandbox(ctx context.Context, sessionID string, turn int, sandboxID string, failure store.AgentSessionFailure, now time.Time) (store.TerminalTurnFact, error)
	// ListSandboxTenantKeys enumerates workspaces that have an OpenSandbox
	// tenant key so inventory reconcile can list every live sandbox (w5/m99).
	ListSandboxTenantKeys(ctx context.Context) ([]store.SandboxTenantKey, error)
	// CountActiveAgentSessions counts the workspace's active sessions: with
	// WithSandbox, the ADR059 D6 live-sandbox cap's working set; by agent,
	// the trust tier's concurrent platform-model sessions (ADR091 D10.1).
	CountActiveAgentSessions(ctx context.Context, workspaceID string, c store.AgentSessionCount) (int, error)
	// Transcript persistence (ADR051): the Completer harvests the driver's log
	// at completion, folds it into items and merges them here (idempotent by
	// session+turn+item index; a partial tee item is replaced by its complete copy).
	MergeAgentSessionTranscriptItems(ctx context.Context, sessionID string, m store.TranscriptItemMerge) (store.TranscriptMergeResult, error)
	AgentSessionTurns(ctx context.Context, sessionID string) ([]store.AgentSessionTurn, error)
	// AgentSessionTurnStart is when a turn started, ErrNotFound when it has
	// no row.
	AgentSessionTurnStart(ctx context.Context, sessionID string, turn int) (time.Time, error)
	// AgentSessionTurnStarter is the member a turn works for: the session's
	// creator when the turn names nobody, "" when neither does.
	AgentSessionTurnStarter(ctx context.Context, sessionID string, turn int) (string, error)
	AgentSessionOutcomeTurns(ctx context.Context, sessionID string, current int) (latest int, result json.RawMessage, redacted bool, err error)
	// AgentSessionTurnsWithRetention is the turns as the API shows them: a
	// stopped turn whose disk is being saved reads "saving" (ADR047 D12). The
	// SSH gateway's database role cannot read what derives it, so it calls
	// AgentSessionTurns instead.
	AgentSessionTurnsWithRetention(ctx context.Context, sessionID string) ([]store.AgentSessionTurn, error)
	// The session bound to an idempotency key within its window, with the digest
	// of the request it was created from (ADR094 D4); store.ErrNotFound when none.
	FindAgentSessionByIdempotencyKey(ctx context.Context, workspaceID, key string) (store.AgentSession, string, error)
	CompleteAgentSessionTurn(ctx context.Context, sessionID string, turn int, complete, truncated bool, reason string) error
	// MarkAgentSessionTurnHarvestFailed records a failed harvest on a turn no
	// harvest has recorded a verdict on yet.
	MarkAgentSessionTurnHarvestFailed(ctx context.Context, sessionID string, turn int, reason string) error
	// ClaimAgentSessionLiveHarvest takes the session's running-turn harvest
	// for lease unless another replica holds it at now (w4/677).
	ClaimAgentSessionLiveHarvest(ctx context.Context, sessionID string, now time.Time, lease time.Duration) (bool, error)
	// RequestAgentSessionTurnInterrupt records, before the stop is sent to the
	// sandbox, that a person asked to stop the turn; the Completer believes
	// the sandbox's `interrupted` status only for a turn with one (ADR047 D12).
	RequestAgentSessionTurnInterrupt(ctx context.Context, sessionID string, turn int) error
	// MarkAgentSessionTurnInterrupted records that a person stopped the turn
	// (ADR047 D12).
	MarkAgentSessionTurnInterrupted(ctx context.Context, sessionID string, turn int) error
	AgentSessionTranscriptBytes(ctx context.Context, sessionID string) (int64, error)
	// Last complete items of one turn, newest first (ADR094 D7 outcome summary).
	AgentSessionTurnTail(ctx context.Context, sessionID string, turn int, maxBytes int64, limit int) ([]store.AgentSessionTranscriptPart, error)
	// Transcript read (ADR065 D2): the poll-shaped seq-keyset page backing the
	// REST/GraphQL/MCP transcript verb (byte budget + row limit bound one page).
	AgentSessionTranscript(ctx context.Context, sessionID string, afterSeq int64, maxBytes int64, limit int) ([]store.AgentSessionTranscriptPart, error)
	// Ordered transcript read (UI part order) for continuity re-priming.
	AgentSessionTranscriptReplay(ctx context.Context, sessionID string, after store.TranscriptPosition, maxBytes int64, limit int) ([]store.AgentSessionTranscriptPart, error)
	// One tool call's full outputs by field (w10/m18), behind the clipped
	// inline item.
	AgentSessionToolOutputs(ctx context.Context, sessionID string, turn int, toolCallID string) (map[string]string, error)
}

// TupleWriter establishes the resource-parent edge in OpenFGA. The production
// checker implements it directly; keeping the seam here makes the domain tests
// prove that persistence alone is never treated as authorization.
type TupleWriter interface {
	GrantAgentSessionWorkspace(context.Context, string, string) error
}

type SandboxLifecycle interface {
	CleanupAgentDispatches(context.Context, []store.AgentDispatch) error
	ReconcileWorkspaceInventory(ctx context.Context, workspaceID, apiKey string, now time.Time, lookup sandbox.SessionClaimLookup) (sandbox.InventoryCounts, error)
	CreateAgentSessionSandbox(ctx context.Context, spec sandbox.AgentSessionSandbox) (sandbox.Sandbox, error)
	EnterAgentSessionPhase(ctx context.Context, workspaceID, sessionID, sandboxID, modelEndpoint string, egress sessionegress.Egress) error
	CancelAgentSessionSandbox(context.Context, string, string, string) error
	// AgentSessionSandboxUp reports whether the sandbox runs or is on its way
	// up; an error means the runtime cannot say.
	AgentSessionSandboxUp(ctx context.Context, workspaceID, sessionID, sandboxID string) (bool, error)
	ReadSessionStatus(ctx context.Context, workspaceID, sessionID, sandboxID string) (string, error)
	// ReadSessionTranscript streams the driver's per-part session log
	// (JSONL) line by line over the same pods/exec boundary as
	// ReadSessionStatus, so the Completer can persist the conversation before
	// teardown (ADR051) without holding the whole log (w4/677). Each line is
	// valid only during its call; it returns the log's size.
	ReadSessionTranscript(ctx context.Context, workspaceID, sessionID, sandboxID string, line func([]byte)) (int64, error)
	// InterruptSessionTurn asks the driver in the sandbox to end turn, and
	// only that turn (ADR047 D12), through the same boundary.
	InterruptSessionTurn(ctx context.Context, workspaceID, sessionID, sandboxID string, turn int) error
	// AgentTemplates lists the templates agentConfig.template can name,
	// smallest first.
	AgentTemplates() []sandbox.AgentTemplate
}

// modelKeySecretPath delegates to the one shared definition in the agentsession
// contract (ADR047 D7), shared by readiness and the ADR062 model-credential mint
// so they cannot drift on where the BYO key lives. Pass only the workspace the
// verb authorized: that, not the id, keeps one workspace out of another's path.
// Workspace admins set and clear the key through the agent environment's
// write-only modelApiKey / clearModelApiKey (writeModelKey), which also records
// the model_key_set_at flag that route decisions read.
func modelKeySecretPath(workspaceID string) string {
	return agentsession.ModelKeySecretPath(workspaceID)
}

type Service struct {
	*core.Base
	// WaitPoll is wait_agent_sessions' safety re-read interval (default 2 s);
	// notifications wake waiters sooner. Tests shorten it.
	WaitPoll     time.Duration
	busOnce      sync.Once
	stateBus     *stateBus
	Store        Store
	Tuples       TupleWriter
	Sandbox      SandboxLifecycle
	TicketSecret []byte
	GatewayURL   string
	// APIPublicURL (BEX_API_PUBLIC_URL) is the externally reachable API origin
	// (e.g. https://api.bex.co) this Service builds View.StreamURL from.
	// Empty => View.StreamURL is omitted (w3/013).
	APIPublicURL string
	// SSHHost, when set (BEX_SSH_HOST, same activation gates as ADR035), is the
	// public SSH gateway hostname projected onto View.SSHAddress as
	// `ags-<xid>@<host>` for the "Open in Zed" affordance (ADR054 D5). Empty =>
	// no address is surfaced and the feature is invisible (byte-identical default).
	SSHHost string
	// ShellTicketSecret and ShellWSURL wire the session page's Terminal
	// (w10/m615, ADR054 D10) over the Browser Web Shell (ADR035): the HMAC key
	// shared only with the gateway (BEX_SHELL_TICKET_SECRET) and the gateway's
	// browser-reachable WebSocket (BEX_SHELL_WS_URL). Either empty =>
	// CreateShellSession answers ErrShellUnavailable and no session offers a
	// Terminal. bex-api mints the ticket but never gains pods/exec.
	ShellTicketSecret []byte
	ShellWSURL        string
	// GitProxyURL is the trusted in-cluster smart-HTTP origin. Empty uses the
	// gateway default; the derived repository URL carries no credential.
	GitProxyURL string
	// ModelProxyURL (BEX_AGENT_MODEL_PROXY_URL) routes agent model
	// traffic through the gateway's credential-injecting proxy (ADR062): the
	// sandbox receives only a placeholder + this per-session base URL, and the real
	// BYO key is injected on the gateway→vendor hop. It is mandatory: an empty
	// value disables agent-session create/steer rather than placing the
	// reusable key in an untrusted sandbox environment.
	ModelProxyURL string
	// EgressProxyURL (BEX_AGENT_EGRESS_PROXY_URL) is the gateway egress proxy
	// origin full-tier sandboxes use (w10/m19); empty uses
	// defaultEgressProxyURL.
	EgressProxyURL string
	// ModelKeys supplies key-readiness for Capabilities. The gateway-only
	// ModelMinter reads the same store lazily for each provider exchange; session
	// creation never reads or receives the reusable credential.
	ModelKeys core.SecretKV
	// ModelKeyChanged, when set, is told after this process sets or clears a
	// workspace's model key: it drops the model mint's cached route status
	// (ModelMinter.ForgetSpend), so this replica's next mint follows the new
	// key at once; other replicas follow within the cache's 20s TTL.
	ModelKeyChanged func(workspaceID string)
	// GitHub, when set, supplies the workspace's GitHub App connection readiness
	// for the mobile Capabilities projection (w11/m6 t001). nil => GitHub is
	// reported not-connected with no install URL (the projection never fabricates
	// readiness). *github.Service satisfies it; only the already-safe Connection
	// projection is consumed, never installation tokens/ids.
	GitHub GitHubReadiness
	// Repos answers whether the workspace's connections reach a repository,
	// before a session or an automation on it is accepted (repo_access.go).
	// nil (no GitHub App) accepts every one.
	Repos RepoAccess
	// MaxLiveSandboxes caps the concurrent live agent-session sandboxes one
	// workspace may hold (ADR059 D6 / w2/m67, BEX_AGENT_MAX_LIVE_SANDBOXES_PER_
	// WORKSPACE). A create/steer/resume that would exceed it is refused with
	// AGENT_SESSION_LIVE_LIMIT rather than silently queued. 0 => uncapped
	// (byte-identical to before this field existed).
	MaxLiveSandboxes int
	// TurnTimeout bounds one agent turn inside the sandbox (w5/m80 t002,
	// BEX_AGENT_TURN_TIMEOUT). It is injected as BEX_AGENT_TURN_TIMEOUT_MS so a
	// turn that never converges — a hung model call or an infinite tool loop —
	// is bounded here, not by the driver's own fallback. <= 0 ⇒ the 30m
	// defaultTurnTimeout; there is deliberately no "disable" (removing the bound
	// is the failure mode this fixes). It is the hard ceiling over
	// TurnIdleTimeout, capped at the sandbox's own lifetime (turnCeiling).
	TurnTimeout time.Duration
	// TurnIdleTimeout bounds how long one turn may make no progress
	// (BEX_AGENT_TURN_IDLE_TIMEOUT): the driver fails a turn once no ACP update
	// or prompt has happened, and the agent's commands have been idle, for
	// this long. It is injected as
	// BEX_AGENT_TURN_IDLE_TIMEOUT_MS; <= 0 ⇒ defaultTurnIdleTimeout; never
	// above the ceiling.
	TurnIdleTimeout time.Duration
	// ToolCallTimeout bounds how long one running tool call may pause the idle
	// clock (BEX_AGENT_TOOL_CALL_TIMEOUT), injected as
	// BEX_AGENT_TOOL_CALL_TIMEOUT_MS; <= 0 ⇒ defaultToolCallTimeout; never
	// above the ceiling.
	ToolCallTimeout time.Duration
	// Metrics records sandbox provisioning latency (w5/m81 t002). It is the same
	// *CompletionMetrics the Completer holds, so lifecycle timing shares one
	// registration; nil ⇒ no observation (byte-identical to before).
	Metrics *CompletionMetrics
	// SandboxMetrics counts durable teardown failures from the accept path
	// (steer). nil ⇒ no observation.
	SandboxMetrics *sandbox.Metrics
	// Environments stores the per-workspace agent environment (w10/m17):
	// network tier, custom hosts, default model. nil (store off) ⇒ every
	// workspace has the defaults and updates are unavailable.
	Environments EnvironmentStore
	// Spend reads the agent-model spend controls (ADR091 D5, D10.1): the
	// trust tier's concurrent-session limit at admission and the spend cap
	// fields of the environment view, from Sheet (nil ⇒ pricing.Default).
	// nil Spend (store off) ⇒ no tier limit and no spend fields.
	Spend SpendStore
	// SpendCharging reports whether the mint's threshold charger is wired
	// (the agent-model meter is released): without it no charge is due, the
	// tier ceiling binds, and the view must not promise one (ADR091 D10.2a).
	SpendCharging bool
	Sheet         *pricing.Sheet
	// MetaRouteMaxSessions caps live sessions of the platform-only profiles
	// across every workspace, because one bex-owned Meta key carries them all
	// within Meta's per-key rate limit (ADR108); 0 ⇒ DefaultMetaRouteMaxSessions.
	MetaRouteMaxSessions int
	// ModelCosts reads a session's platform-route model cost per turn
	// (ADR091 D6). nil (store off) ⇒ every session reads zero cost.
	ModelCosts ModelCostStore
	// Compute reads the sandbox compute attributed to a session (w9/m178).
	// nil (store off) ⇒ outcome.cost carries model cost only.
	Compute ComputeStore
	// RegistryHosts is the package-registry catalog session policies render
	// (sessionegress.Manager.RegistryDomains), reported by the environment
	// for display. Empty ⇒ the built-in catalog.
	RegistryHosts []string
	// Attachments and AttachmentRows are the ADR095 attachment bucket and
	// table. Either nil ⇒ every attachment verb answers
	// AGENT_ATTACHMENTS_UNAVAILABLE and turns cannot attach files.
	Attachments    AttachmentObjects
	AttachmentRows AttachmentStore
	// AttachmentCopier puts a dispatch's input files into its sandbox; nil ⇒
	// attachments are unavailable too. Skills are copied the same way.
	AttachmentCopier AttachmentCopier
	// RepoEnvs is the ADR109 repository environments table. nil ⇒ every
	// environment verb answers AGENT_REPO_ENVIRONMENTS_UNAVAILABLE and
	// dispatches carry none.
	RepoEnvs RepoEnvironmentStore
	// RepoBuilds and Builders are the ADR111 repository environment builds:
	// their table and the sandbox side of a build. Either nil ⇒ no build runs
	// and every session runs its setup steps (phase 1).
	RepoBuilds RepoEnvironmentBuildStore
	Builders   BuildSandboxes
	// SecretScopes stores workspace agent secret scopes and each dispatch's
	// applied secrets (w9/m385, ADR098 D9). nil ⇒ every secret is explicit.
	SecretScopes SecretScopeStore
	// Skills is the ADR099 workspace skills table. nil ⇒ every skill verb
	// answers AGENT_SKILLS_UNAVAILABLE and dispatches deliver none.
	Skills SkillStore
	// UserIDs maps stored human subjects (skill UpdatedBy / version CreatedBy)
	// to their public usr-… Render aliases (ADR020, w34-routine/096). Optional;
	// nil leaves stored subjects unmapped in unit tests.
	UserIDs core.UserIDLookup
	// Automations is the ADR101 agent automations table. nil => every
	// automation verb answers AGENT_AUTOMATIONS_UNAVAILABLE.
	Automations AutomationStore
	// Feedback reads the PR feedback that started steering turns (ADR047
	// D11) for a session read's turnOrigins; nil leaves them out.
	Feedback FeedbackReader
	// Queue is the durable queue of messages sent while a turn runs (ADR047
	// D12). nil (store off) answers such a message with the in-flight
	// refusal and offers no queue verbs.
	Queue QueueStore
	// Retention keeps a turn's disk, which the session's next turn continues
	// from (ADR047 D12, w22/m413, w10/m491). The Completer holds the same
	// pointer. nil starts every turn from a fresh sandbox.
	Retention *Retention
	// Completer saves the disk of the turn a message replaces, when its
	// checkout holds undelivered work, before the dispatch tears that sandbox
	// down (w10/m491). nil keeps only what a Stop, a failure or the idle close
	// already kept.
	Completer *Completer
	// Stops tells the Completer which sessions a person just asked to stop, so
	// it settles them in seconds (the Completer holds the same pointer). nil
	// leaves Stop to the ordinary Completer tick.
	Stops *StopSignal
	// QueueMetrics is the queue dispatcher's series, set beside Metrics and
	// read by the dispatcher main starts; nil observes nothing.
	QueueMetrics *QueueMetrics
	// dispatchRunner runs the slow background provisioning half of create/steer/
	// resume (w2/m64). Left nil in production => a detached goroutine, so the
	// mutation returns before the sandbox exists; tests inject a synchronous (or
	// gated) runner so the async lifecycle is deterministic without sleeps.
	dispatchRunner func(func())
}

// admitDispatch is the ONE admission gate every verb that provisions fresh
// sandbox compute (Create, Steer) runs, in a fixed order: the
// ADR075 D7 (w6/m42) bound-payment-method marker — checked synchronously at
// admission because the dispatch-time check inside the sandbox lifecycle fires
// in a background goroutine where no 402 can reach the caller — then the
// codex #6 billing lifecycle gate (a delinquent/enforced workspace must not
// provision new compute), then the ADR059 D6 live-sandbox cap so a longer
// idle grace can't let one workspace exhaust the pool. One helper so a new
// dispatch path cannot wire only part of the trio — the same drift class
// core.Base.RequirePlanBilling exists to close for the resource creates.
func (s *Service) admitDispatch(ctx context.Context, workspaceID string) error {
	if err := s.RequirePaymentMethod(ctx, workspaceID); err != nil {
		return err
	}
	if err := s.RequireBillingMutation(ctx, workspaceID); err != nil {
		return err
	}
	return s.enforceLiveSandboxCap(ctx, workspaceID)
}

// enforceLiveSandboxCap refuses a create/steer/resume that would push the
// workspace past MaxLiveSandboxes concurrent live sandboxes (ADR059 D6). It is a
// best-effort pre-check (no lock): the dispatch CAS and the reconcile loop bound
// any small overshoot from a race. 0 => uncapped. A store error is surfaced (the
// caller fails closed) rather than silently allowing an unbounded fan-out.
func (s *Service) enforceLiveSandboxCap(ctx context.Context, workspaceID string) error {
	if s.MaxLiveSandboxes <= 0 {
		return nil
	}
	n, err := s.Store.CountActiveAgentSessions(ctx, workspaceID, store.AgentSessionCount{WithSandbox: true})
	if err != nil {
		return mapStoreError("", err)
	}
	if n >= s.MaxLiveSandboxes {
		return core.NewConflictError(codeLiveLimit,
			fmt.Sprintf("this workspace already has %d live agent-session sandboxes (limit %d); stop or cancel an idle session before starting another", n, s.MaxLiveSandboxes),
			map[string]any{"live": n, "limit": s.MaxLiveSandboxes})
	}
	return nil
}

// dispatchTimeout bounds one background provisioning attempt (sandbox create +
// egress phase, or a resume) so a hung mechanism call can never leak its
// goroutine forever. Generous: a cold image pull + pod schedule takes minutes.
const dispatchTimeout = 15 * time.Minute

// runBackground executes the slow provisioning half detached from the request.
// Production spawns a goroutine (the mutation has already returned); tests inject
// dispatchRunner to run it synchronously (or gate it) for deterministic asserts.
func (s *Service) runBackground(fn func()) {
	if s.dispatchRunner != nil {
		s.dispatchRunner(fn)
		return
	}
	go fn()
}

// detach runs fn on a context that outlives the request — values preserved so
// audit/tracing survive, cancellation dropped so writing the HTTP response does
// not abort provisioning — under a hard provisioning ceiling.
//
// The ceiling is a timer rather than a context deadline so that a dispatch
// waiting for room on the sandbox pool, and only that one, can restart it once
// per create (restartDispatchCeiling, ADR047 § w10/m497).
func (s *Service) detach(ctx context.Context, fn func(context.Context)) {
	bg := context.WithoutCancel(ctx)
	s.runBackground(func() {
		ctx, cancel := context.WithCancelCause(bg)
		defer cancel(nil)
		ceiling := time.AfterFunc(dispatchTimeout, func() { cancel(context.DeadlineExceeded) })
		defer ceiling.Stop()
		fn(context.WithValue(ctx, dispatchCeilingKey{}, ceiling))
	})
}

// GitHubReadiness yields a workspace's GitHub App connection as the neutral,
// already-secret-free github.Connection (connected flag + account login +
// install URL). It is the readiness source for the mobile Capabilities verb.
type GitHubReadiness interface {
	GetConnection(ctx context.Context, ownerID string) (github.Connection, error)
}

// modelAPIKey reads only the workspace readiness signal for Capabilities. A
// missing path returns "" (core.SecretKV.Get's documented not-found behavior),
// while a genuine OpenBao failure fails the readiness call instead of falsely
// reporting that configuration is merely absent. The value never enters create
// or a sandbox Pod; the gateway's minter reads it only during a provider exchange.
func (s *Service) modelAPIKey(ctx context.Context, workspaceID string) (string, error) {
	if s.ModelKeys == nil {
		return "", nil
	}
	data, err := s.ModelKeys.Get(ctx, modelKeySecretPath(workspaceID))
	if err != nil {
		log.Printf("agent-session capabilities: read model-key readiness failed (workspace=%s): %v", workspaceID, err)
		return "", core.NewAgentSessionDependencyUnavailableError()
	}
	return data[sandbox.ModelAPIKeyEnvVar], nil
}

// requireModelCredential refuses a turn whose agent has no model credential:
// the platform route serves only the claude profile, so any other profile on a
// workspace without its own key would start, sit in a sandbox and fail minutes
// later on the model proxy. Devin likewise refuses to start without a usable
// model. The refusal names the agent and where to set the key.
func (s *Service) requireModelCredential(ctx context.Context, workspaceID, agent string, env store.AgentEnvironment) error {
	if profile, _ := agentsession.LookupAgentProfile(agent); profile.PlatformOnly {
		if agentsession.PlatformRouteServes(agent) {
			return nil
		}
		return core.NewBadRequestError(AgentUnavailableCode,
			fmt.Sprintf("the %s agent is not available in this workspace", agent),
			map[string]any{"field": "agentConfig.agent", "agent": agent})
	}
	if env.ModelKeySet() || agentsession.PlatformRouteServes(agent) || s.ModelKeys == nil {
		return nil
	}
	// An unreadable key store defers to the model proxy, which reads the key
	// at request time: an OpenBao outage must not strand a create. So does a
	// deployment without the store, whose own refusals name that cause.
	if key, err := s.modelAPIKey(ctx, workspaceID); err != nil || key != "" {
		return nil
	}
	return core.NewBadRequestError(ModelKeyRequiredCode,
		fmt.Sprintf("the %s agent needs this workspace's own model API key, which is not set; add one in Settings → Agents, or choose an agent this workspace can already run", agent),
		map[string]any{"field": "agentConfig.agent", "agent": agent})
}

func (s *Service) enabled() bool {
	return s.Store != nil && s.Tuples != nil && s.Sandbox != nil
}

func (s *Service) modelProxyEnabled() bool { return s.modelProxyBaseURL() != "" }

func (s *Service) ticketEnabled() bool {
	return len(s.TicketSecret) > 0 && strings.TrimSpace(s.GatewayURL) != ""
}

func sessionObject(id string) string { return agentsession.SessionObject(id) }

func validateSessionID(value string) error {
	kind, ok := ids.KindOf(value)
	if !ok || kind != ids.AgentSession {
		return core.NewBadRequestError("AGENT_SESSION_ID_INVALID", "invalid agent session id", nil)
	}
	return nil
}

// blankRepo refuses a repository that was sent and is blank. Read as left out,
// it started a session with nothing to work on, and an automation one on every
// fire (w34-routine/622).
func blankRepo(field string, repo *string) error {
	return core.CodedBlankArgument(repo, "AGENT_SESSION_INPUT_INVALID", field,
		field+" must name the repository to work on; leave it out for a session with no repository")
}

func validateCreate(req *CreateRequest) error {
	if strings.TrimSpace(req.AgentConfig.Agent) == "" || strings.TrimSpace(req.AgentConfig.Task) == "" {
		return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "agentConfig.agent and agentConfig.task are required", nil)
	}
	agent := strings.ToLower(strings.TrimSpace(req.AgentConfig.Agent))
	if _, ok := agentsession.LookupAgentProfile(agent); !ok {
		return core.NewBadRequestError("AGENT_SESSION_AGENT_INVALID", "agentConfig.agent must name a supported agent profile", map[string]any{"field": "agentConfig.agent"})
	}
	req.AgentConfig.Agent = agent
	// The stored initial prompt is the trimmed task, so the config carries
	// it trimmed too: an idempotent retry that only respells the task's
	// surrounding whitespace digests as the first send did.
	req.AgentConfig.Task = strings.TrimSpace(req.AgentConfig.Task)
	if err := validateTitleAndTags(req); err != nil {
		return err
	}
	if err := blankRepo("repo", req.Repo); err != nil {
		return err
	}
	repo := deref(req.Repo)
	if len(repo) > 2048 || len(req.Branch) > 255 || len(req.AgentConfig.Agent) > 128 || len(req.AgentConfig.Model) > 255 || len(req.AgentConfig.ModelEndpoint) > 2048 || len(req.AgentConfig.Task) > 100_000 || len(req.AgentConfig.Template) > 128 {
		return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "agent session input exceeds its size limit", nil)
	}
	// The model reaches the sandbox env (ANTHROPIC_MODEL), so it must be a
	// plain model id.
	req.AgentConfig.Model = strings.TrimSpace(req.AgentConfig.Model)
	// RegisteredModelEndpoint accepts the endpoint trimmed of surrounding
	// whitespace and trailing slashes, so the config carries that spelling
	// too: an idempotent retry that only respells the endpoint digests as
	// the first send did (as the trimmed task above, ADR094 D4).
	req.AgentConfig.ModelEndpoint = strings.TrimRight(strings.TrimSpace(req.AgentConfig.ModelEndpoint), "/")
	if err := checkModelID("agentConfig.model", req.AgentConfig.Model); err != nil {
		return err
	}
	// Repo-less (chat-only) mode: with no repository the session just runs the
	// agent against the prompt in an empty sandbox — no clone, no branch, and no
	// PR delivery (driverEnv sets BEX_AGENT_DELIVER=0, and a turn that pushes
	// nothing completes as an honest no-op). A branch is meaningless here.
	if repo == "" {
		if req.Takeover != nil || req.Review != nil {
			return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "a pull request takeover or review needs its repository", map[string]any{"field": "repo"})
		}
		req.Branch = ""
		return nil
	}
	repository, err := agentsession.NormalizeRepository(repo)
	if err != nil {
		return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "repo must identify a GitHub owner/repository", map[string]any{"field": "repo"})
	}
	branch := strings.TrimSpace(req.Branch)
	// An omitted branch is picked by the store as bex-agent/<ags-id> (ADR094 D3).
	if branch != "" {
		if err := agentsession.ValidateBranch(branch); err != nil {
			return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "branch must start with bex-agent/", map[string]any{"field": "branch"})
		}
	}
	if req.Takeover != nil {
		if err := req.Takeover.validate(); err != nil {
			return err
		}
	}
	if req.Review != nil {
		if err := req.Review.validate(); err != nil {
			return err
		}
	}
	req.Repo = &repository
	req.Branch = branch
	return nil
}

// validateCreateInput is the request-shape half of Create's validation, run
// before anything is read or admitted: required fields, repo and branch,
// attachments, secrets, skills and the structured-output schema. Automation
// templates (ADR101 D5) run the same checks on save. It normalizes req in
// place and returns the parsed output contract.
func (s *Service) validateCreateInput(req *CreateRequest) (store.AgentTurnOutput, error) {
	if err := validateCreate(req); err != nil {
		return store.AgentTurnOutput{}, err
	}
	if err := s.validateTemplate(&req.AgentConfig); err != nil {
		return store.AgentTurnOutput{}, err
	}
	if err := s.validateAttachmentIDs(req.AttachmentIDs); err != nil {
		return store.AgentTurnOutput{}, err
	}
	if err := validateSecretInput(req.SecretNames, req.Secrets); err != nil {
		return store.AgentTurnOutput{}, err
	}
	if err := validateSkillInvocations(req.Skills); err != nil {
		return store.AgentTurnOutput{}, err
	}
	return parseTurnOutput(req.OutputSchema, req.OutputRequired)
}

// validateTemplate refuses an agentConfig.template the platform does not
// register, at create rather than when the sandbox starts (w10/017). Empty
// takes the workspace's default template (resolveCreateModel).
func (s *Service) validateTemplate(config *AgentConfig) error {
	config.Template = strings.TrimSpace(config.Template)
	if config.Template == "" || s.Sandbox == nil {
		return nil
	}
	if templates := s.agentTemplates(); !hasTemplate(templates, config.Template) {
		return templateRefusal("AGENT_SESSION_INPUT_INVALID", "agentConfig.template", templates)
	}
	return nil
}

// resolveCreateModel is the workspace-dependent half: the agent environment
// (w10/m17) supplies the network tier's hosts, the default model and the
// default sandbox template (w10/m519), the request's explicit fields still
// win, and the agent must have a model credential. It sets req's model, model
// endpoint and template and returns the environment and the effective egress
// allowlist. Shared with the automation save-time validation, which stores
// none of what it resolves, so a run takes the defaults in force when it
// fires.
func (s *Service) resolveCreateModel(ctx context.Context, workspaceID string, req *CreateRequest) (store.AgentEnvironment, []string, error) {
	env, err := s.workspaceEnvironment(ctx, workspaceID)
	if err != nil {
		return env, nil, err
	}
	if req.Review.fork() {
		// Whatever the workspace opened its own sessions to (ADR047 D11).
		env.NetworkTier, env.CustomHosts, req.EgressAllowlist = NetworkTierRegistries, nil, nil
	}
	if !agentEnabled(env, req.AgentConfig.Agent) {
		return env, nil, core.NewBadRequestError(AgentDisabledCode,
			fmt.Sprintf("the %s agent is turned off in this workspace; a workspace admin can turn it on in Settings → Agents", req.AgentConfig.Agent),
			map[string]any{"field": "agentConfig.agent", "agent": req.AgentConfig.Agent})
	}
	if err := s.requireModelCredential(ctx, workspaceID, req.AgentConfig.Agent, env); err != nil {
		return env, nil, err
	}
	if req.AgentConfig.Model, err = sessionModel(req.AgentConfig, env, true); err != nil {
		return env, nil, err
	}
	modelEndpoint, egressAllowlist, err := createEgress(req.AgentConfig, effectiveHosts(env), req.EgressAllowlist, env.ModelKeySet())
	if err != nil {
		return env, nil, err
	}
	req.AgentConfig.ModelEndpoint = modelEndpoint
	// Recorded on the session, so its read reports the template it runs on
	// and a later change of the default leaves it alone.
	if req.AgentConfig.Template == "" {
		req.AgentConfig.Template = sessionTemplate(env, s.agentTemplates())
	}
	return env, egressAllowlist, nil
}

// Create starts a new session or resumes ResumeSessionID. New sessions check
// can_operate on the named workspace before persistence; resume checks the
// first-class agent_session object directly, avoiding a caller-default-workspace
// gate that could disagree with the resource's own parent tuple.
//
// Accept fast, provision async (w2/m64): everything cheap and fail-fast —
// authorization, input validation, egress derivation, the durable row, and the
// OpenFGA parent tuple — runs synchronously, then the
// caller returns immediately in the creating phase. The slow sandbox provisioning
// (pod schedule + image pull, tens of seconds) runs in the background so the
// dashboard can navigate to the session and render progress instead of blocking
// the submit. No attach ticket is minted here — there is no sandbox to bind one
// to yet; the client mints lazily via AttachTicket once a sandbox exists.
func (s *Service) Create(ctx context.Context, req CreateRequest) (View, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	// A blank id is refused below, once the caller is authorized. Read as left
	// out, it started a new session where the caller meant to wake one, or one
	// outside the ceiling of the parent it meant (w34-routine/619).
	blankResume := core.CodedBlankArgument(req.ResumeSessionID, "AGENT_SESSION_INPUT_INVALID", "resumeSessionId",
		"resumeSessionId must name the session to wake; leave it out to start a new one")
	if req.ResumeSessionID != nil && blankResume == nil {
		return s.Resume(ctx, *req.ResumeSessionID)
	}
	if req.AgentConfig.GitHubCLI != nil {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyWorkspaceSettingsManage); err != nil {
			return View{}, err
		}
	}
	// SECURITY: a new session provisions a sandbox that runs attacker-chosen tasks
	// against repo content and may use the workspace's provider credential through
	// the operation-scoped proxy, so creation is can_create (developer and up), not
	// the lifecycle can_operate relation.
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return View{}, err
	}
	if err := cmp.Or(req.invalid, blankResume,
		core.CodedBlankArgument(req.ParentSessionID, "AGENT_SESSION_INPUT_INVALID", "parentSessionId",
			"parentSessionId must name the session to start this one under; leave it out to start one with no parent")); err != nil {
		return View{}, err
	}
	if !s.enabled() || !s.modelProxyEnabled() || !s.ticketEnabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	output, err := s.validateCreateInput(&req)
	if err != nil {
		return View{}, err
	}
	workspaceID, ok := s.Tenant(ctx)
	if !ok {
		return View{}, core.ErrForbidden
	}
	// A child needs can_operate on its parent as well (ADR102 D5), checked
	// before anything about the parent is read or an idempotent replay returns.
	parentID := req.parent()
	if parentID != "" {
		if err := s.authorizeParent(ctx, parentID); err != nil {
			return View{}, err
		}
	}
	// Idempotent create (ADR094 D4): a retry with the same key replays the first
	// session before anything is admitted, provisioned or billed.
	idemKey, idemHash, err := idempotencyOf(workspaceID, req, output)
	if err != nil {
		return View{}, err
	}
	if idemKey != "" {
		if view, found, err := s.replayCreate(ctx, workspaceID, idemKey, idemHash); err != nil || found {
			return view, err
		}
	}
	env, egressAllowlist, err := s.resolveCreateModel(ctx, workspaceID, &req)
	if err != nil {
		return View{}, err
	}
	if err := s.refuseGitHubCLIBinding(ctx, workspaceID, nil, req.AgentConfig.GitHubCLI, CodeSessionGitHubCLILocked, sessionGitHubCLIField); err != nil {
		return View{}, err
	}
	// The ceiling parse is a pure function of the requested amount and the
	// environment resolved above (metered or not), so its refusals answer on
	// their own merits before the admission gate a valid create meets, as
	// jobs.Create's no-deploy refusal does.
	ceiling, err := parseSessionCeiling(req.MaxSpendUSD, agentsession.PlatformRouteMeters(req.AgentConfig.Agent, env.ModelKeySet()))
	if err != nil {
		return View{}, err
	}
	if err := s.requireRepoConnected(ctx, workspaceID, deref(req.Repo)); err != nil {
		return View{}, err
	}
	if err := s.admitDispatch(ctx, workspaceID); err != nil {
		return View{}, err
	}
	admission, err := s.trustAdmissionFor(ctx, workspaceID, req.AgentConfig.Agent, env.ModelKeySet())
	if err != nil {
		return View{}, err
	}
	if err := s.enforceMetaRouteCapacity(ctx, req.AgentConfig.Agent, ""); err != nil {
		return View{}, err
	}
	var parent *childContext
	if parentID != "" {
		if parent, err = s.resolveParent(ctx, workspaceID, req); err != nil {
			return View{}, err
		}
		if err := parent.capCeiling(req.MaxSpendUSD, ceiling); err != nil {
			return View{}, err
		}
		req.SessionSecretsInput = parent.secrets
	}
	secrets, err := s.attachSecrets(ctx, workspaceID, nil, nil, req.SessionSecretsInput)
	if err != nil {
		return View{}, err
	}
	skills, err := s.resolveSkillInvocations(ctx, workspaceID, req.Skills)
	if err != nil {
		return View{}, err
	}
	config, err := json.Marshal(req.AgentConfig)
	if err != nil {
		return View{}, err
	}
	// The first turn's `gh`, resolved as its mints will be (w10/m561): the
	// session's own binding, its parent's tree and its automation.
	githubCLIOff, err := s.githubCLIOffLevel(ctx, store.AgentSession{
		WorkspaceID: workspaceID, Repo: deref(req.Repo), AgentConfig: config, ParentSessionID: parentID, AutomationID: req.AutomationID,
	}, env)
	if err != nil {
		return View{}, err
	}
	caller, err := s.actingSubject(ctx, false)
	if err != nil {
		return View{}, err
	}
	row := store.AgentSession{
		WorkspaceID:   workspaceID,
		Repo:          deref(req.Repo),
		Branch:        req.Branch,
		AgentConfig:   config,
		InitialPrompt: strings.TrimSpace(req.AgentConfig.Task),
		Title:         req.Title, Tags: req.Tags,
		MaxSpendMicroUSD: ceiling, SecretNames: secrets.names,
		IdempotencyKey: idemKey, IdempotencyHash: idemHash,
		AutomationID: req.AutomationID, ParentSessionID: parentID,
		CreatedBy: caller,
		InitialAttachments: store.AgentAttachmentBinding{
			IDs: req.AttachmentIDs, Caller: caller,
		},
		InitialOutput:  output,
		InitialSkills:  skills,
		AdmissionLimit: admission.limit, AdmissionCount: admission.count,
	}
	req.Takeover.apply(&row)
	req.Review.apply(&row)
	record, err := s.Store.CreateAgentSession(ctx, row)
	if errors.Is(err, store.ErrAgentSessionAdmissionLimit) {
		return View{}, admission.refusal(admission.limit)
	}
	if lineageErr := lineageRefusal(parentID, err); lineageErr != nil {
		return View{}, lineageErr
	}
	if errors.Is(err, store.ErrAgentSessionIdempotencyKey) {
		// Lost the race for the key to a concurrent identical create.
		view, found, replayErr := s.replayCreate(ctx, workspaceID, idemKey, idemHash)
		if replayErr != nil || found {
			return view, replayErr
		}
		return View{}, core.NewConflictError("AGENT_SESSION_CONFLICT", "agent session conflicts with existing state", nil)
	}
	if err != nil {
		return View{}, mapStoreError(record.ID, mapAttachmentError(err))
	}
	// Inline values need the session id, so they are stored only now, before
	// the grant: a failed write removes the row while nothing references it.
	if len(secrets.inline) > 0 {
		if err := s.putSessionInline(ctx, record, secrets.inline, 0); err != nil {
			_ = s.Store.DeleteAgentSession(ctx, record.ID)
			return View{}, err
		}
	}
	// The row is not a reachable resource until this edge exists. If OpenFGA is
	// unavailable, compensate the row (and its inline document) and refuse
	// before any sandbox is started.
	if err := s.Tuples.GrantAgentSessionWorkspace(ctx, record.ID, workspaceID); err != nil {
		_ = s.Store.DeleteAgentSession(ctx, record.ID)
		if len(secrets.inline) > 0 {
			s.deleteSessionSecrets(ctx, record)
		}
		log.Printf("agent-session create: establish authorization failed (session=%s workspace=%s): %v", record.ID, workspaceID, err)
		return View{}, core.NewAgentSessionDependencyUnavailableError()
	}
	// The session is now a reachable resource. Recorded only here, past every
	// compensating delete above and never on a replay, which returned earlier
	// (ADR113 D7).
	s.ObserveProductActivity(ctx, core.ProductActivity{WorkspaceID: workspaceID, ResourceID: record.ID, ResourceType: "agent_session", EventType: "created"})
	modelAPIKey := agentsession.ModelKeyPlaceholder(record.ID)
	spec := dispatchSpec{
		template:      strings.TrimSpace(req.AgentConfig.Template),
		modelEndpoint: req.AgentConfig.ModelEndpoint,
		modelAPIKey:   modelAPIKey,
		egress:        sessionEgress(env, egressAllowlist),
		env:           s.withOutputEnv(s.withNetworkEnv(s.driverEnv(req.AgentConfig, record, env, githubCLIOff), env.NetworkTier, record.WorkspaceID, record.ID), record, output),
		turn:          record.Turns,
	}
	s.detach(ctx, func(ctx context.Context) { s.runDispatch(ctx, record, spec) })
	view, err := s.toView(ctx, record)
	if err != nil {
		return View{}, err
	}
	created := true
	view.Created = &created
	return view, nil
}

// dispatchSpec is the immutable provisioning input a background turn carries from
// its accepting verb (Create/Steer) through the run*/dispatch chain — the model
// endpoint/placeholder, egress allowlist, driver env, sandbox template, and delivery mode.
type dispatchSpec struct {
	template          string
	modelEndpoint     string
	modelAPIKey       string
	egress            sessionegress.Egress
	env               map[string]string
	delivery          string
	turn              int
	previousSandboxID string
	// task carries agentConfig.Task into the background dispatch so
	// continuityEnv (its transcript read stays OFF the accept path) can
	// re-deliver it on the rung-3 shape (w5/m84).
	task string
	// previousFailure is what the turn before this one failed with. The begin
	// clears it from the session, and the fresh agent has no other word of it.
	previousFailure string
	// retained is the stopped turn's retained image this dispatch has claimed
	// and boots its sandbox from (ADR047 D12); nil starts a fresh sandbox.
	retained *store.AgentRetainedImage
	// saved is this spec as stored while the dispatch waits for a sandbox
	// machine (savedSpec), taken when the dispatch starts, before any secret
	// joins env. resumed is set on a dispatch carrying on the wait of a
	// replica that stopped (w10/022).
	saved   []byte
	resumed bool
	// editor is the sandbox resume starts for a person's editor (ADR054 D8):
	// one create, which does not wait for room on the pool, and no turn.
	editor bool
}

// runDispatch executes the slow sandbox-provisioning half of a create/steer turn
// in the background and logs its outcome — it never returns to a caller. dispatch
// owns the session's failure bookkeeping and the cancel-race convergence.
func (s *Service) runDispatch(ctx context.Context, record store.AgentSession, spec dispatchSpec) {
	if _, err := s.dispatch(ctx, record, spec); err != nil {
		log.Printf("agent-session dispatch: background provisioning ended (session=%s delivery=%q): %v", record.ID, spec.delivery, err)
	}
}

// dispatch starts (or re-starts) the session's sandbox, transitions it into the
// agent egress phase, and records the new turn. On any failure it marks the
// session failed (without clobbering a concurrent cancel) and returns the error;
// a store failure after the sandbox is up best-effort terminates it (a sandbox
// without a durable binding is unmanageable). Shared by the initial Create and by
// Steer's re-dispatch so their rollback semantics stay in lock-step.
func (s *Service) dispatch(ctx context.Context, record store.AgentSession, spec dispatchSpec) (store.AgentSession, error) {
	ws := record.WorkspaceID
	spec.saved = spec.save()
	// The stopped turn's retained disk, when this dispatch claimed it, is not
	// spent until the turn is bound to the sandbox that booted from it: a
	// dispatch that ends before that, however early, lets it go, so a later
	// message can use it. Registered first, before any early return.
	claimed := spec.retained
	letGo := func() {
		if claimed != nil {
			s.Retention.unclaim(s.Now, record, claimed.ID)
			claimed = nil
		}
	}
	defer letGo()
	// CreateAgentSessionSandbox blocks until the pod is Running with an IP (or
	// fails/times out), so its wall-clock is the provisioning latency the user
	// waits through after the fast create-accept (w5/m81 t002).
	// Every dispatch is a new sandbox (ADR059), from a clean image or the kept
	// disk, so each one receives all of the session's input files (ADR095 D4).
	// The driver waits for this dispatch's copy, by its marker, before its
	// turn, so the copy below cannot race the agent.
	marker := newCopyMarker()
	currentTurn := s.turnLoader(ctx, record.ID, spec.turn)
	inputs, current, err := s.dispatchAttachments(ctx, record.ID, currentTurn)
	if err != nil {
		log.Printf("agent-session dispatch: list attachments failed (session=%s): %v", record.ID, err)
		return s.failDispatch(ctx, record, spec.turn, attachmentListFailure, err)
	}
	if len(inputs) > 0 {
		spec.env = withAttachmentManifest(spec.env, marker, current, inputs)
	}
	// Skills are snapshotted per dispatch too (ADR099 D5): an edit applies
	// from the next turn.
	skills, err := s.dispatchSkills(ctx, record, currentTurn)
	if err != nil {
		log.Printf("agent-session dispatch: list skills failed (session=%s): %v", record.ID, err)
		failure := skillListFailure
		if errors.Is(err, errSkillExpansion) {
			failure = skillTooLargeFailure
		}
		return s.failDispatch(ctx, record, spec.turn, failure, err)
	}
	if len(skills) > 0 {
		spec.env = withSkillManifest(spec.env, marker, skills)
	}
	// Secrets are resolved per dispatch (ADR098 D5), so a rotated workspace
	// secret applies from the next turn and a deleted one fails it.
	// Scoped secrets (ADR098 D9) are listed per dispatch as well, so a new
	// workspace secret reaches the next turn of every session.
	var applied []store.AppliedSecret
	if spec.env, applied, err = s.withSessionSecrets(ctx, record, spec.env); err != nil {
		failure := store.AgentSessionFailure{Reason: "the session's secrets could not be read"}
		if errors.Is(err, errSessionSecretUnavailable) {
			failure = secretUnavailableFailure
		}
		return s.failDispatch(ctx, record, spec.turn, failure, err)
	}
	var repoEnv store.AgentRepoEnvironment
	if spec.env, repoEnv, err = s.withRepoEnvironment(ctx, record, spec.env); err != nil {
		log.Printf("agent-session dispatch: read repository environment failed (session=%s): %v", record.ID, err)
		return s.failDispatch(ctx, record, spec.turn, repoEnvironmentReadFailure, err)
	}
	s.recordAppliedSecrets(ctx, record, applied)
	provisionStart := time.Now()
	boot, err := s.bootSandbox(ctx, record, spec, repoEnv)
	sb, image, retained := boot.Sandbox, boot.image, boot.retained
	// A wait for room on the pool is its own series (sandbox_wait_seconds);
	// the provision is the rest.
	provisioned := time.Since(provisionStart) - boot.waited
	if err != nil {
		s.Metrics.observeProvision(provisionFailed, provisioned)
		// Log the underlying reason: dispatch failures were previously invisible
		// (the row records only "sandbox create failed" and the 500 body is
		// unreadable cross-origin), which hid a real create failure during the
		// w3/m43 live E2E. Never logs the model placeholder or any env value.
		log.Printf("agent-session dispatch: sandbox create failed (session=%s repo=%s): %v", record.ID, record.Repo, err)
		// Record a plan-limit refusal with its code so the dashboard can offer an
		// upgrade action instead of a dead-end retry (the common local / free-tier
		// failure: too many live sandboxes for the workspace's quota).
		failure := store.AgentSessionFailure{Reason: "sandbox create failed"}
		switch {
		case errors.Is(err, errWaitEnded):
			// Only an archived session is still unsettled to take it; a
			// canceled or newer one keeps its own state.
			failure = archivedWhileWaiting
		case sandbox.IsCapacityLimit(err):
			failure = store.AgentSessionFailure{Reason: sandbox.CapacityFailureReason, Code: sandbox.CodeSandboxCapacityLimit}
		case sandbox.IsStartFailure(err):
			// The start's cause and its words (ADR047 § w10/m497).
			cause := sandbox.StartCauseOf(err)
			failure = store.AgentSessionFailure{Reason: sandbox.StartFailureWords(cause, waitedOf(err)), Code: sandbox.CodeSandboxStartFailed, Cause: string(cause)}
		}
		// Before the session stops waiting for a machine, which is what held
		// the disk once the claim's lease had passed.
		letGo()
		s.abandonDispatch(ctx, record, spec.turn, failure)
		s.settleDispatchTurn(ctx, record.ID, spec.turn, "sandbox provisioning failed")
		return store.AgentSession{}, err
	}
	s.Metrics.observeProvision(provisionRunning, provisioned)
	s.recordEnvironmentBuild(ctx, record, buildOf(image, retained))
	s.firstUseBuild(ctx, record, image, retained)
	if err := s.copyAttachments(ctx, ws, record.ID, sb.ID, marker, inputs); err != nil {
		log.Printf("agent-session dispatch: attachment copy failed (session=%s): %v", record.ID, err)
		return s.failDispatch(ctx, record, spec.turn, copyFailure(attachmentCopyFailure, attachmentsRoot, err), err)
	}
	if err := s.copySkills(ctx, ws, record.ID, sb.ID, marker, skills); err != nil {
		log.Printf("agent-session dispatch: skill copy failed (session=%s): %v", record.ID, err)
		return s.failDispatch(ctx, record, spec.turn, copyFailure(skillCopyFailure, skillsRoot, err), err)
	}
	if err := s.Sandbox.EnterAgentSessionPhase(ctx, ws, record.ID, sb.ID, spec.modelEndpoint, spec.egress); err != nil {
		log.Printf("agent-session dispatch: egress phase transition failed (session=%s): %v", record.ID, err)
		s.abandonDispatch(ctx, record, spec.turn, store.AgentSessionFailure{Reason: "egress phase transition failed"})
		s.settleDispatchTurn(ctx, record.ID, spec.turn, "sandbox egress transition failed")
		return store.AgentSession{}, err
	}
	phase := PhaseCreating
	if sb.Status == sandbox.StatusRunning {
		phase = PhaseRunning
	}
	// The CAS in RecordAgentSessionDispatch (see its doc) rejects a session a
	// concurrent Cancel already took terminal, returning ErrNotFound; we then tear
	// the just-created sandbox back down rather than orphan it.
	boundRecord, err := s.Store.RecordAgentSessionDispatch(ctx, record.ID, sb.ID, phase, string(sb.Status), spec.delivery, spec.turn)
	if err != nil {
		s.abandonDispatch(ctx, record, spec.turn, store.AgentSessionFailure{Reason: "sandbox dispatch record failed"})
		s.settleDispatchTurn(ctx, record.ID, spec.turn, "sandbox dispatch record failed")
		return store.AgentSession{}, mapStoreError(record.ID, err)
	}
	claimed = nil
	if spec.delivery == DeliveryRedispatch {
		// A turn is now running in a sandbox: the disk it booted from is
		// spent, and any other retained image of the session is stale.
		s.Retention.finish(ctx, s.Now, record, retained)
	}
	return boundRecord, nil
}

// bootedSandbox is a dispatch's sandbox, the image it booted from, and the
// retained disk among them: nil when it started fresh, even if the dispatch
// claimed one.
type bootedSandbox struct {
	sandbox.Sandbox
	image    sandbox.AgentImage
	retained *store.AgentRetainedImage
	// waited is how long the dispatch waited for room on the sandbox pool,
	// set whether or not the sandbox started.
	waited time.Duration
}

// createSessionSandbox creates the dispatch's sandbox from image with env.
// poolFull is called once if the create sees its pod waiting for room; repeat
// is sandbox.AgentSessionSandbox.Repeat.
func (s *Service) createSessionSandbox(ctx context.Context, record store.AgentSession, spec dispatchSpec, image sandbox.AgentImage, env map[string]string, repeat bool, poolFull func()) (sandbox.Sandbox, error) {
	return s.Sandbox.CreateAgentSessionSandbox(ctx, sandbox.AgentSessionSandbox{
		WorkspaceID: record.WorkspaceID, Template: spec.template, SessionID: record.ID, Repository: record.Repo, Branch: record.Branch,
		ModelEndpoint: spec.modelEndpoint, ModelAPIKey: spec.modelAPIKey, Egress: spec.egress, DriverEnv: env, Image: image,
		PoolFull: poolFull, Repeat: repeat,
	})
}

// bootSandbox creates the dispatch's sandbox: from the retained disk it
// claimed, else from a fresh image (ADR047 D12). Either waits while the pool
// has no room (createWaitingForRoom). A sandbox that cannot start from the
// disk, for any reason but the capacity limit, a full pool or a runtime that
// did not serve its creates, which a fresh one meets as well, is retried once
// from a fresh sandbox, which never fails
// the turn for the optimization, and the turn says so in its note. The disk
// is then released as unusable. If the fresh sandbox does not start either,
// the disk was not at fault: it stays claimed, and the dispatch lets it go.
func (s *Service) bootSandbox(ctx context.Context, record store.AgentSession, spec dispatchSpec, repoEnv store.AgentRepoEnvironment) (bootedSandbox, error) {
	image, env := s.dispatchImage(ctx, repoEnv, spec)
	sb, waited, err := s.createWaitingForRoom(ctx, record, spec, image, env)
	if err == nil || spec.retained == nil || sandbox.IsCapacityLimit(err) || sandbox.IsPoolFull(err) || sandbox.IsTransientCreateFailure(err) || errors.Is(err, errWaitEnded) || ctx.Err() != nil {
		return bootedSandbox{Sandbox: sb, image: image, retained: spec.retained, waited: waited}, err
	}
	log.Printf("agent-session dispatch: sandbox from the retained disk failed, retrying fresh (session=%s image=%s): %v", record.ID, spec.retained.ID, err)
	retained := spec.retained
	spec.retained = nil
	// The failed attempt's sandbox, if one was created, carries this turn's
	// label: end it before its replacement starts.
	attempt := store.AgentDispatch{SessionID: record.ID, WorkspaceID: record.WorkspaceID, Turn: spec.turn}
	if cleanupErr := s.Sandbox.CleanupAgentDispatches(ctx, []store.AgentDispatch{attempt}); cleanupErr != nil {
		log.Printf("agent-session dispatch: end the failed attempt's sandbox failed (session=%s): %v", record.ID, cleanupErr)
	}
	note := notRestoredNote(retained.Turn)
	spec.env = withEnv(spec.env, envCheckoutNote, note)
	image, env = s.dispatchImage(ctx, repoEnv, spec)
	sb, again, err := s.createWaitingForRoom(ctx, record, spec, image, env)
	if err != nil {
		return bootedSandbox{waited: waited + again}, err
	}
	s.Retention.refuse(ctx, s.Now, record, retained.ID, store.RetainedReleaseUnusable)
	if noteErr := s.Retention.Store.SetAgentSessionTurnStartNote(ctx, record.ID, spec.turn, note); noteErr != nil {
		log.Printf("agent-session dispatch: record the fresh start failed (session=%s): %v", record.ID, noteErr)
	}
	return bootedSandbox{Sandbox: sb, image: image, waited: waited + again}, nil
}

// dispatchImage is the image a dispatch's sandbox boots from and the driver
// env it is created with: the retained disk the dispatch claimed, else the
// repository environment's prebuilt image, else the template's own.
func (s *Service) dispatchImage(ctx context.Context, repoEnv store.AgentRepoEnvironment, spec dispatchSpec) (sandbox.AgentImage, map[string]string) {
	if spec.retained != nil {
		return sandbox.AgentImage{ID: spec.retained.ID, Digest: spec.retained.ImageDigest}, spec.env
	}
	image := s.prebuiltImage(ctx, repoEnv, spec.template)
	if image.ID == "" {
		return image, spec.env
	}
	return image, withEnv(spec.env, prebuiltEnv, image.ID)
}

// buildOf is the repository environment build a dispatch booted from, for the
// session view's environmentBuildId: none when the sandbox booted from a
// retained disk, which is no build's image.
func buildOf(image sandbox.AgentImage, retained *store.AgentRetainedImage) string {
	if retained != nil {
		return ""
	}
	return image.ID
}

// failDispatch abandons a dispatch for failure and settles its turn with the
// same reason.
func (s *Service) failDispatch(ctx context.Context, record store.AgentSession, turn int, failure store.AgentSessionFailure, err error) (store.AgentSession, error) {
	s.abandonDispatch(ctx, record, turn, failure)
	s.settleDispatchTurn(ctx, record.ID, turn, failure.Reason)
	return store.AgentSession{}, err
}

func (s *Service) settleDispatchTurn(ctx context.Context, sessionID string, turn int, reason string) {
	if turn <= 0 {
		return
	}
	if err := s.Store.CompleteAgentSessionTurn(ctx, sessionID, turn, false, false, reason); err != nil {
		log.Printf("agent-session dispatch: turn completeness write failed (session=%s turn=%d): %v", sessionID, turn, err)
	}
}

// Capabilities projects the workspace's agent-composer readiness (w11/m6
// t001): which agent profiles and agent sandbox templates (w10/m519) are
// selectable and whether GitHub and a BYO model key are provisioned — never
// model endpoints, template images, egress, installation ids, or credentials.
// It authorizes against the target workspace first (cross-workspace callers
// are denied like every other verb). When the
// feature is not wired it returns Enabled:false with empty readiness rather than
// an error, so the phone can render a desktop-configuration callout; an unready
// GitHub App carries its install URL as the remediation, not a phone-editable
// secret. Ready folds both provisioning gates into a single submit signal.
func (s *Service) Capabilities(ctx context.Context, ownerID string) (Capabilities, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanOperate); err != nil {
		return Capabilities{}, err
	}
	caps := Capabilities{Enabled: s.enabled() && s.modelProxyEnabled() && s.ticketEnabled(), Attachments: s.attachmentLimits()}
	caps.SSHEnabled = caps.Enabled && s.sshHost() != ""
	caps.TerminalEnabled = caps.Enabled && s.terminalEnabled()
	if !caps.Enabled {
		// An unwired deployment advertises NO profiles (the phone renders a
		// configuration callout off Enabled:false) — but "none" is an empty
		// array, not `null`. agents is a declared array on REST and already
		// non-nullable on GraphQL, so the zero Capabilities was the one shape
		// that disagreed with both (w4/m116/t006). Templates likewise.
		caps.Agents = []AgentProfile{}
		caps.TemplateOffer = TemplateOffer{DefaultTemplate: sandbox.DefaultAgentTemplate, Templates: []SandboxTemplate{}}
		return caps, nil
	}
	workspaceID, ok := s.Tenant(ctx)
	if !ok {
		return Capabilities{}, core.ErrForbidden
	}
	// A workspace on the platform model route (ADR090) is ready through the
	// platform key or, once it set its own, through that. Any other workspace
	// is ready through its recorded key flag, else its key in OpenBao, read
	// alongside the GitHub readiness. The route serves only the claude
	// profile, so each profile reports its own readiness: the others need the
	// workspace's key even on a routed workspace.
	var ownKey bool
	var env store.AgentEnvironment
	var connection github.Connection
	var group errgroup.Group
	routed := agentsession.PlatformModelKeyReady(false)
	group.Go(func() error {
		// The environment decides which agents are offered (w7/m392), so its
		// read fails the call. The workspace has its own key per the recorded
		// flag, else (a key stored before the flag existed) the key in OpenBao.
		var err error
		if env, err = s.workspaceEnvironment(ctx, workspaceID); err != nil || env.ModelKeySet() {
			ownKey = err == nil
			return err
		}
		key, err := s.modelAPIKey(ctx, workspaceID)
		ownKey = key != ""
		if err != nil && routed {
			// The routed profile is ready without the key store; only the
			// others' readiness is unknown, and reported as not ready.
			return nil
		}
		return err
	})
	if s.GitHub != nil {
		group.Go(func() error {
			var err error
			connection, err = s.GitHub.GetConnection(ctx, workspaceID)
			if err != nil {
				log.Printf("agent-session capabilities: read GitHub readiness failed (workspace=%s): %v", workspaceID, err)
				return core.NewAgentSessionDependencyUnavailableError()
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return Capabilities{}, err
	}
	// Only the agents the workspace's admins left on that it can also run.
	caps.Agents = slices.DeleteFunc(agentProfiles(), func(profile AgentProfile) bool {
		return !agentEnabled(env, profile.ID) || !agentsession.ProfileServed(profile.ID)
	})
	caps.ModelKeyReady = ownKey || routed
	caps.TemplateOffer = s.templateOffer(env)
	for i := range caps.Agents {
		// A platform-only agent is listed only where its route serves it, so the
		// workspace key never decides its readiness.
		caps.Agents[i].ModelKeyReady = ownKey || agentsession.PlatformRouteServes(caps.Agents[i].ID)
		caps.Agents[i].Model, caps.Agents[i].Models = agentModels(caps.Agents[i].ID, env)
	}
	if s.GitHub != nil {
		caps.GitHub = GitHubReadinessView{
			Connected:    connection.Connected,
			AccountLogin: connection.AccountLogin,
			InstallURL:   connection.InstallURL,
		}
	}
	caps.Ready = caps.GitHub.Connected && caps.ModelKeyReady
	return caps, nil
}

// filterPhases, filterStates and filterPRStates (Devin's pr_state) are the
// values the list's filters take, as a refusal lists them. The state filter
// also takes StateNeedsInput, which is reserved and matches no session, so no
// surface offers it.
var (
	filterPhases = []string{
		PhaseCreating, PhaseRunning, PhaseResuming, PhaseRedispatching,
		PhaseCompleted, PhaseFailed, PhaseCanceling, PhaseCanceled,
	}
	filterStates   = []string{StateWorking, StateSucceeded, StateFailed, StateCanceled}
	filterPRStates = []string{store.PRStateOpen, store.PRStateMerged, store.PRStateClosed}
)

// refuseFilter refuses entry index of a filter outside its values, under the
// name the call sent it as: GraphQL and MCP take a list (`phases[0] must be
// one of …`), REST a repeatable query parameter (`phase must be one of …`).
func (req *ListRequest) refuseFilter(list, param string, index int, values []string) error {
	name, params := fmt.Sprintf("%s[%d]", list, index), map[string]any{"field": list, "index": index}
	if req.QueryParams {
		name, params = param, map[string]any{"field": param}
	}
	return core.NewBadRequestError("AGENT_SESSION_FILTER_INVALID", name+" must be one of "+strings.Join(values, "|"), params)
}

// normalizeLimit applies the shared page-bound policy of the ADR065 reads:
// omitted (0) takes the default, negative is the coded 400 (never a silent
// default page), oversized clamps to max. Kept local rather than on core's
// clampers, which deliberately don't reject negatives.
func normalizeLimit(limit, def, max int) (int, error) {
	switch {
	case limit == 0:
		return def, nil
	case limit < 0:
		return 0, core.NewBadRequestError("AGENT_SESSION_FILTER_INVALID",
			"limit must be a positive integer", map[string]any{"limit": limit})
	case limit > max:
		return max, nil
	}
	return limit, nil
}

// normalizePageLimit applies the REJECT-policy page bounds for lists whose
// omitted limit (0) takes def, negative is core.ErrLimitNotPositive (matching
// REST core.QueryLimit and GraphQL), and oversized clamps to max.
func normalizePageLimit(limit, def, max int) (int, error) {
	if limit < 0 {
		return 0, core.ErrLimitNotPositive
	}
	if limit == 0 {
		return def, nil
	}
	return min(limit, max), nil
}

// maxCreatedByFilter caps the createdBy list filter (Devin v3 user_ids).
const maxCreatedByFilter = 20

// storeQuery validates the wire filters and normalizes the page bounds into the
// store's typed query. Nothing accepted is ignored: an unknown archived value
// or phase is a named 400, never a silent full (or empty) list.
func (req *ListRequest) storeQuery() (store.AgentSessionListQuery, error) {
	q := store.AgentSessionListQuery{
		Repo:            strings.TrimSpace(req.Repo),
		AutomationID:    strings.TrimSpace(req.AutomationID),
		ParentSessionID: strings.TrimSpace(req.ParentSessionID),
		CreatedBefore:   req.CreatedBefore,
		CreatedAfter:    req.CreatedAfter,
		Cursor:          strings.TrimSpace(req.Cursor),
	}
	if err := core.ValidateBoundOrder("createdAfter", req.CreatedAfter, "createdBefore", req.CreatedBefore); err != nil {
		return store.AgentSessionListQuery{}, err
	}
	switch req.Archived {
	case "", ArchivedFalse:
		q.Archived = store.ArchivedExclude
	case ArchivedTrue:
		q.Archived = store.ArchivedOnly
	case ArchivedAll:
		q.Archived = store.ArchivedInclude
	default:
		return store.AgentSessionListQuery{}, core.NewBadRequestError("AGENT_SESSION_FILTER_INVALID",
			"archived must be one of false|true|all", map[string]any{"field": "archived"})
	}
	for i, phase := range req.Phases {
		if !slices.Contains(filterPhases, phase) {
			return store.AgentSessionListQuery{}, req.refuseFilter("phases", "phase", i, filterPhases)
		}
	}
	q.Phases = req.Phases
	if len(req.States) > 0 {
		fromStates := []string{}
		for i, state := range req.States {
			phases, ok := phasesOfState(state)
			if !ok {
				return store.AgentSessionListQuery{}, req.refuseFilter("states", "state", i, filterStates)
			}
			fromStates = append(fromStates, phases...)
		}
		if len(req.Phases) > 0 {
			fromStates = slices.DeleteFunc(fromStates, func(p string) bool { return !slices.Contains(req.Phases, p) })
		}
		if len(fromStates) == 0 {
			fromStates = []string{""} // matches no session: a state with no phase yet (needs_input) lists nothing
		}
		q.Phases = fromStates
	}
	q.Tag = strings.TrimSpace(req.Tag)
	for i, state := range req.PRStates {
		if state = strings.TrimSpace(state); !slices.Contains(filterPRStates, state) {
			return store.AgentSessionListQuery{}, req.refuseFilter("prStates", "prState", i, filterPRStates)
		}
		q.PRStates = core.AppendListValue(q.PRStates, state)
	}
	for _, subject := range req.CreatedBy {
		if q.CreatedBy = core.AppendListValue(q.CreatedBy, subject); len(q.CreatedBy) > maxCreatedByFilter {
			return store.AgentSessionListQuery{}, core.NewBadRequestError("AGENT_SESSION_FILTER_INVALID",
				fmt.Sprintf("at most %d createdBy values", maxCreatedByFilter), nil)
		}
	}
	if err := validateLineageFilters(q); err != nil {
		return store.AgentSessionListQuery{}, err
	}
	limit, err := normalizeLimit(req.Limit, defaultListLimit, maxListLimit)
	if err != nil {
		return store.AgentSessionListQuery{}, err
	}
	q.Limit = limit
	return q, nil
}

// List returns one filtered page of the workspace's sessions (ADR065 D3),
// newest first. The default request is the unarchived working set, one page of
// defaultListLimit; the prior unbounded full-history read no longer exists. The
// next page's cursor is the returned page's last item id (Render's idiom: a
// shorter or empty page signals the end), and List returns it when more
// sessions match, empty on the last page.
func (s *Service) List(ctx context.Context, req ListRequest) ([]View, string, error) {
	ctx, err := s.authorizeList(ctx, req.OwnerID)
	if err != nil {
		return nil, "", err
	}
	return s.listFetched(ctx, req)
}

// authorizeList is List's head: it binds the named workspace and authorizes
// the list's read there. Adapters run it before judging filter arguments so
// an unauthorized caller reads the authz refusal, never a 400 naming which
// argument was wrong. The As seam keeps the agentsessions.List audit verb the
// s.List call recorded instead of the closure's frame.
func (s *Service) authorizeList(ctx context.Context, ownerID string) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(ctx, "agentsessions.List", core.RelCanOperate); err != nil {
		return nil, err
	}
	return ctx, nil
}

// listFetched is List for a workspace the caller already authorized
// (authorizeList): the enabled check, the filter, and the rows, without the
// gate.
func (s *Service) listFetched(ctx context.Context, req ListRequest) ([]View, string, error) {
	if !s.enabled() {
		return nil, "", core.ErrAgentSessionsUnavailable
	}
	query, err := req.storeQuery()
	if err != nil {
		return nil, "", err
	}
	if query.CreatedBy, err = s.resolveCreatedBy(ctx, query.CreatedBy); err != nil {
		return nil, "", err
	}
	if req.Mine {
		subject, err := s.actingSubject(ctx, false)
		if err != nil {
			return nil, "", err
		}
		if subject == "" {
			return nil, "", core.ErrForbidden
		}
		query.CreatedBy = core.AppendListValue(query.CreatedBy, subject)
	}
	workspaceID, ok := s.Tenant(ctx)
	if !ok {
		return nil, "", core.ErrForbidden
	}
	limit := query.Limit
	query.Limit++ // the one past the page says whether another follows
	rows, err := s.Store.ListAgentSessions(ctx, workspaceID, query)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[limit-1].ID
	}
	out, err := s.toViews(ctx, rows)
	if err != nil {
		return nil, "", err
	}
	s.fillPendingMessages(ctx, out)
	return out, next, nil
}

// errArchived is the coded refusal every mutation verb returns on an archived
// session (ADR065 D1): identical across REST/GraphQL/MCP, matching Devin's
// "archived sessions can be viewed but not modified or resumed". Unarchive
// (and Cancel, the safety verb) stay allowed.
func errArchived(phase string) error {
	return core.NewConflictError(codeArchived,
		"agent session is archived; unarchive it before modifying it", map[string]any{"phase": phase})
}

// errNotSteerable is the refusal of a canceled (or canceling) session, which
// takes no more messages and has no turn to stop.
func errNotSteerable(phase string) error {
	return core.NewConflictError(codeNotSteerable, "a canceled agent session cannot be steered", map[string]any{"phase": phase})
}

// errForkReviewOneTurn refuses every message to a session that reviews a
// fork's pull request, and every start of its sandbox after the review (ADR047
// D11): a person's message could tell an agent that has read a stranger's code
// something private, and the review it can post is public.
func errForkReviewOneTurn(phase string) error {
	return core.NewConflictError(codeForkReview,
		"this session reviews a fork's pull request, so it runs one review and takes no messages; comment `/bex review` on the pull request to start another", map[string]any{"phase": phase})
}

const (
	codeArchived     = "AGENT_SESSION_ARCHIVED"
	codeNotSteerable = "AGENT_SESSION_NOT_STEERABLE"
	codeForkReview   = "AGENT_SESSION_FORK_REVIEW"
)

// Archive puts a session out of the working set (ADR065 D1). It is idempotent,
// allowed in any phase, and never touches the lifecycle — but it zeroes the
// idle grace: an archived session's still-live sandbox is reclaimed
// at the Completer's next tick (an in-flight turn is NOT canceled; the turn
// finishes and delivers, then the sandbox is reclaimed immediately).
func (s *Service) Archive(ctx context.Context, sessionID string) (View, error) {
	return s.setArchived(ctx, sessionID, true)
}

// Unarchive returns an archived session to the working set, re-enabling the
// mutation verbs. It provisions nothing — the next Steer does.
func (s *Service) Unarchive(ctx context.Context, sessionID string) (View, error) {
	return s.setArchived(ctx, sessionID, false)
}

func (s *Service) setArchived(ctx context.Context, sessionID string, archived bool) (View, error) {
	if _, _, err := s.authorizeSession(ctx, core.RelCanOperate, sessionID); err != nil {
		return View{}, err
	}
	if !s.enabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	if err := validateSessionID(sessionID); err != nil {
		return View{}, err
	}
	record, err := s.Store.SetAgentSessionArchived(ctx, sessionID, archived)
	if err != nil {
		return View{}, mapStoreError(sessionID, err)
	}
	if archived {
		// Archiving released the stopped turn's retained disk with the same
		// write; delete the image now instead of at the next sweep.
		s.Retention.purge(ctx, s.Now(), sessionID)
	}
	return s.toView(ctx, record)
}

// ReplaceTags replaces a session's whole tag set (w7/m296), Devin v3's
// PUT …/tags "Replace all tags on a session": the same tag rules as create,
// and [] clears them. Like every other mutation verb it is refused on an
// archived session (ADR065 D1).
func (s *Service) ReplaceTags(ctx context.Context, sessionID string, tags []string) (View, error) {
	if _, _, err := s.authorizeSession(ctx, core.RelCanOperate, sessionID); err != nil {
		return View{}, err
	}
	if !s.enabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	if err := validateSessionID(sessionID); err != nil {
		return View{}, err
	}
	tags, err := normalizeTags(tags)
	if err != nil {
		return View{}, err
	}
	record, err := s.Store.ReplaceAgentSessionTags(ctx, sessionID, tags)
	if err != nil {
		return View{}, mapStoreError(sessionID, err)
	}
	if record.ArchivedAt != nil {
		return View{}, errArchived(record.Phase)
	}
	return s.toView(ctx, record)
}

// finishedPhase reports a session past all live work: terminal (completed/
// failed/canceled). Two ADR065 verbs key off it — Delete accepts
// only finished sessions (a live one must Cancel first; deliberately no
// archive/cancel escape hatch on a destructive verb), and a pod-less finished
// session's history is replayable via a replay-only read ticket (D2).
func finishedPhase(phase string) bool {
	switch phase {
	case PhaseCompleted, PhaseFailed, PhaseCanceled:
		return true
	}
	return false
}

// Delete hard-deletes a session (ADR065 D4): the row and its cascading
// transcript. It asks can_create, as deleting any other resource does. It is
// the one destructive agent-session verb, so the irreversible sink is gated by
// a FRESH (uncached) re-authorization per the ADR061 #8 / ADR063 #7 seam. A
// terminal session still holding its idle-grace sandbox is torn down first so
// the reaper (which works off the row) can never be left with an orphaned pod.
// The session's OpenFGA parent tuple is left behind as an accepted orphan: ids
// are never re-minted, and every verb 404s at the store fetch, so the dangling
// tuple grants access to nothing.
func (s *Service) Delete(ctx context.Context, sessionID string) error {
	record, loaded, err := s.authorizeSession(ctx, core.RelCanCreate, sessionID)
	if err != nil {
		return err
	}
	if !s.enabled() {
		return core.ErrAgentSessionsUnavailable
	}
	if !loaded {
		if err := validateSessionID(sessionID); err != nil {
			return err
		}
		record, err = s.Store.GetAgentSession(ctx, sessionID)
		if err != nil {
			return mapStoreError(sessionID, err)
		}
	}
	if !finishedPhase(record.Phase) {
		return core.NewConflictError("AGENT_SESSION_NOT_DELETABLE",
			"agent session is live; cancel it before deleting", map[string]any{"phase": record.Phase})
	}
	// Fresh re-check immediately before the destructive sink: a membership
	// revoked within the positive-cache TTL must not ride a stale allow into an
	// irreversible delete. The preceding AuthorizeOn already audited the verb.
	if err := s.AuthorizeFreshOn(ctx, core.RelCanCreate, sessionObject(sessionID)); err != nil {
		return err
	}
	if record.SandboxID != "" {
		if err := s.Sandbox.CancelAgentSessionSandbox(ctx, record.WorkspaceID, record.ID, record.SandboxID); err != nil {
			return err // retryable: never delete the row while its pod may survive
		}
	}
	// The stopped turn's retained disk lives in the registry and its handle
	// with the session row: delete the image first, so the row never goes
	// while the registry may still hold one.
	if err := s.Retention.deleteSessionImages(ctx, s.Now, record); err != nil {
		return err
	}
	if err := s.Store.DeleteAgentSession(ctx, sessionID); err != nil {
		return mapStoreError(sessionID, err)
	}
	s.deleteSessionSecrets(ctx, record) // ADR098 D7: inline secrets go with the session
	return nil
}

// transcriptPageBytes bounds one transcript page's payload (ADR065 D2) — the
// gateway replay's page budget, reused so a poll-shaped read can never
// materialize the full 64 MiB session quota in one response.
const transcriptPageBytes = 4 << 20

// transcript part-count page bounds (ADR065 D2).
const (
	defaultTranscriptLimit = 200
	maxTranscriptLimit     = 1000
)

// Transcript returns one seq-keyset page of a session's durable conversation
// (ADR065 D2) — the poll-shaped REST/GraphQL/MCP twin of the gateway stream
// replay, readable for live, terminal, and archived sessions alike (viewable is
// the point of the archive). Parts are the stored items, verbatim, in seq
// (write) order: a harvest that completes a partial item re-inserts it under a
// fresh seq with the same (turn, partIndex), which supersedes the partial.
func (s *Service) Transcript(ctx context.Context, sessionID string, afterSeq int64, limit int) (TranscriptPage, error) {
	if err := s.authorizeTranscript(ctx, sessionID); err != nil {
		return TranscriptPage{}, err
	}
	return s.transcriptFetched(ctx, sessionID, afterSeq, limit, true)
}

// authorizeTranscript is Transcript's head: it authorizes the session read.
// Adapters run it before judging afterSeq/limit so an unauthorized caller
// reads the authz refusal, never a 400 naming which argument was wrong. The
// As seam keeps the agentsessions.Transcript audit verb the s.Transcript
// call recorded instead of the closure's frame.
func (s *Service) authorizeTranscript(ctx context.Context, sessionID string) error {
	return s.authorizeSessionAs(ctx, "agentsessions.Transcript", core.RelCanOperate, sessionID)
}

// transcriptFetched is Transcript for a session the caller already
// authorized (authorizeTranscript): the enabled check, the page bounds, and
// the parts, without the gate.
func (s *Service) transcriptFetched(ctx context.Context, sessionID string, afterSeq int64, limit int, readParts bool) (TranscriptPage, error) {
	if !s.enabled() {
		return TranscriptPage{}, core.ErrAgentSessionsUnavailable
	}
	if err := validateSessionID(sessionID); err != nil {
		return TranscriptPage{}, err
	}
	limit, err := normalizeLimit(limit, defaultTranscriptLimit, maxTranscriptLimit)
	if err != nil {
		return TranscriptPage{}, err
	}
	if afterSeq < -1 {
		afterSeq = -1
	}
	// A GraphQL turns-only read has no need for either payloads or the
	// pagination cursor. It still checks session existence below.
	var parts []store.AgentSessionTranscriptPart
	if readParts {
		parts, err = s.Store.AgentSessionTranscript(ctx, sessionID, afterSeq, transcriptPageBytes, limit)
		if err != nil {
			return TranscriptPage{}, err
		}
	}
	turnRows, err := s.Store.AgentSessionTurnsWithRetention(ctx, sessionID)
	if err != nil {
		return TranscriptPage{}, err
	}
	// Both parts and turns reference the session. Only a completely empty
	// answer needs the row to distinguish no transcript yet from a 404, and
	// only a result stored unredacted needs it to be redacted (storedResult).
	var record store.AgentSession
	if len(parts) == 0 && len(turnRows) == 0 || slices.ContainsFunc(turnRows, func(t store.AgentSessionTurn) bool { return len(t.Result) > 0 && !t.ResultRedacted }) {
		if record, err = s.Store.GetAgentSession(ctx, sessionID); err != nil {
			return TranscriptPage{}, mapStoreError(sessionID, err)
		}
	}
	page := TranscriptPage{
		Parts:        make([]TranscriptPart, 0, len(parts)),
		Turns:        make([]TranscriptTurn, 0, len(turnRows)),
		NextAfterSeq: afterSeq,
	}
	now := s.Now()
	for _, turn := range turnRows {
		retention := turnRetention(turn, now)
		page.Turns = append(page.Turns, TranscriptTurn{
			Turn: turn.Turn, Prompt: turn.Prompt, DeliveryMode: turn.DeliveryMode,
			TranscriptComplete:  turn.TranscriptComplete,
			TranscriptTruncated: turn.TranscriptTruncated,
			TruncationReason:    turn.TruncationReason, CreatedAt: turn.CreatedAt,
			CompletedAt: turn.CompletedAt, Attachments: turnAttachments(turn.Attachments),
			OutputSchema: jsonValue(turn.OutputSchema), OutputRequired: turn.OutputRequired,
			Result: s.storedResult(ctx, record, turn.Turn, turn.Result, turn.ResultRedacted), ResultFinal: turn.ResultFinal,
			Skills: turnSkills(turn.Skills), Interrupted: turn.Interrupted,
			Retention: retention.State, RetainedUntil: retention.Until,
			RetentionLostReason: retention.LostReason, RetentionCause: retention.Cause,
			UnpushedCommits: retention.UnpushedCommits, UncommittedChanges: retention.Uncommitted, StartNote: turn.StartNote,
		})
	}
	for _, p := range parts {
		part := json.RawMessage(p.Part)
		if !json.Valid(part) {
			// Defensive: both writers store valid JSON, but a raw payload must
			// never be able to corrupt the response envelope.
			quoted, _ := json.Marshal(string(p.Part))
			part = quoted
		}
		page.Parts = append(page.Parts, TranscriptPart{Seq: p.Seq, PartIndex: p.PartIndex, Turn: p.Turn, Part: part, Partial: p.Partial, CreatedAt: p.CreatedAt})
		page.NextAfterSeq = p.Seq
	}
	return page, nil
}

// maxToolCallIDLength bounds the toolCallId a full-output read accepts (the
// column's own CHECK).
const maxToolCallIDLength = 512

// ToolOutput returns one tool call's complete outputs, stored out of line
// when the transcript item clipped them (ADR051 amendment 2026-10-27,
// w10/m18): the item says so with `fullOutput: true`. Same authorization as
// Transcript (a session viewer; another workspace's session is not found).
// No stored copy — an output under the cap, one clipped before full copies
// were kept, or one over the session's full-output cap — answers the typed
// AGENT_SESSION_TOOL_OUTPUT_NOT_FOUND.
func (s *Service) ToolOutput(ctx context.Context, sessionID string, turn int, toolCallID string) (ToolOutput, error) {
	if err := s.authorizeToolOutput(ctx, sessionID); err != nil {
		return ToolOutput{}, err
	}
	return s.toolOutputFetched(ctx, sessionID, turn, toolCallID)
}

// authorizeToolOutput is ToolOutput's head: it authorizes the session read.
// Adapters run it before judging the turn argument so an unauthorized caller
// reads the authz refusal, never the turn's 400. The As seam keeps the
// agentsessions.ToolOutput audit verb the s.ToolOutput call recorded.
func (s *Service) authorizeToolOutput(ctx context.Context, sessionID string) error {
	return s.authorizeSessionAs(ctx, "agentsessions.ToolOutput", core.RelCanOperate, sessionID)
}

// toolOutputFetched is ToolOutput for a session the caller already
// authorized (authorizeToolOutput), without the gate.
func (s *Service) toolOutputFetched(ctx context.Context, sessionID string, turn int, toolCallID string) (ToolOutput, error) {
	if !s.enabled() {
		return ToolOutput{}, core.ErrAgentSessionsUnavailable
	}
	if err := validateSessionID(sessionID); err != nil {
		return ToolOutput{}, err
	}
	if turn < 0 {
		return ToolOutput{}, core.NewBadRequestError("AGENT_SESSION_TURN_INVALID", "turn must be a non-negative integer", map[string]any{"turn": turn})
	}
	if toolCallID == "" || len(toolCallID) > maxToolCallIDLength {
		return ToolOutput{}, core.NewBadRequestError("AGENT_SESSION_TOOL_CALL_ID_INVALID", "toolCallId is required (at most 512 bytes)", nil)
	}
	outputs, err := s.Store.AgentSessionToolOutputs(ctx, sessionID, turn, toolCallID)
	if err != nil {
		return ToolOutput{}, err
	}
	if len(outputs) == 0 {
		if _, err := s.Store.GetAgentSession(ctx, sessionID); err != nil {
			return ToolOutput{}, mapStoreError(sessionID, err)
		}
		return ToolOutput{}, core.NewNotFoundError("AGENT_SESSION_TOOL_OUTPUT_NOT_FOUND", "no full output is stored for this tool call",
			map[string]any{"id": sessionID, "turn": turn})
	}
	return ToolOutput{SessionID: sessionID, Turn: turn, ToolCallID: toolCallID, Outputs: outputs}, nil
}

func sessionNotInNamedWorkspace(id string) error {
	return core.NewNotInNamedWorkspaceError("AGENT_SESSION_NOT_FOUND", "agent session not found", map[string]any{"id": id})
}

// sessionOwnerLookup returns the owning-workspace lookup AuthorizeOnScoped runs
// when ctx explicitly names a workspace, along with the loaded session row
// (when found). Invalid session IDs skip the store query so authorization
// always runs before input validation.
func (s *Service) sessionOwnerLookup(sessionID string) (func(context.Context) (string, error), *store.AgentSession, *bool) {
	var record store.AgentSession
	var loaded bool
	if s.Store == nil {
		return nil, &record, &loaded
	}
	return func(ctx context.Context) (string, error) {
		if validateSessionID(sessionID) != nil {
			return "", nil
		}
		row, err := s.Store.GetAgentSession(ctx, sessionID)
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		}
		if err != nil {
			return "", mapStoreError(sessionID, err)
		}
		record, loaded = row, true
		return row.WorkspaceID, nil
	}, &record, &loaded
}

// authorizeSession authorizes relation on sessionID, honoring any workspace
// explicitly named in ctx (ADR072's by-id matrix, w34-routine/162). When ctx
// named a workspace and the session was loaded to verify ownership, loaded is
// true so callers can reuse record without a second store read.
func (s *Service) authorizeSession(ctx context.Context, relation, sessionID string) (store.AgentSession, bool, error) {
	owner, record, loaded := s.sessionOwnerLookup(sessionID)
	err := s.AuthorizeOnScoped(ctx, relation, sessionObject(sessionID), owner, sessionNotInNamedWorkspace(sessionID))
	return *record, *loaded, err
}

// authorizeSessionAs is authorizeSession with an explicit audit verb for
// authorize-first adapter heads.
func (s *Service) authorizeSessionAs(ctx context.Context, verb, relation, sessionID string) error {
	owner, _, _ := s.sessionOwnerLookup(sessionID)
	return s.AuthorizeOnScopedAs(ctx, verb, relation, sessionObject(sessionID), owner, sessionNotInNamedWorkspace(sessionID))
}

// operableRecord authorizes relation on the session and loads it: the prefix
// of every verb that reads or changes a session on the caller's own authority.
// The named object is authorized before it is validated or fetched, so
// unauthorized and cross-workspace probes are a tuple denial, never a DB
// existence oracle.
func (s *Service) operableRecord(ctx context.Context, relation, sessionID string) (store.AgentSession, error) {
	record, loaded, err := s.authorizeSession(ctx, relation, sessionID)
	if err != nil {
		return store.AgentSession{}, err
	}
	if !s.enabled() {
		return store.AgentSession{}, core.ErrAgentSessionsUnavailable
	}
	if !loaded {
		if err := validateSessionID(sessionID); err != nil {
			return store.AgentSession{}, err
		}
		record, err = s.Store.GetAgentSession(ctx, sessionID)
		if err != nil {
			return store.AgentSession{}, mapStoreError(sessionID, err)
		}
	}
	return record, nil
}

func (s *Service) sessionView(ctx context.Context, sessionID string) (View, store.AgentSession, error) {
	record, err := s.operableRecord(ctx, core.RelCanOperate, sessionID)
	if err != nil {
		return View{}, store.AgentSession{}, err
	}
	view, err := s.toView(ctx, record)
	return view, record, err
}

func (s *Service) Get(ctx context.Context, sessionID string) (View, error) {
	view, record, err := s.sessionView(ctx, sessionID)
	if err != nil {
		return View{}, err
	}
	view.ChildCount, err = s.Store.CountAgentSessionChildren(ctx, record.WorkspaceID, record.ID)
	if err != nil {
		return View{}, err
	}
	// The summary and shared files cost reads, so only the single-session read
	// pays them; list pages carry the outcome without them.
	s.fillOutcome(ctx, record, view.Outcome)
	view.TurnOrigins = s.turnOrigins(ctx, record.ID)
	// One count; the messages themselves are listed by the surfaces that
	// return them (fillQueue, View.queued).
	s.fillQueueCount(ctx, &view)
	return view, nil
}

func (s *Service) Cancel(ctx context.Context, sessionID string) (View, error) {
	record, err := s.operableRecord(ctx, core.RelCanOperate, sessionID)
	if err != nil {
		return View{}, err
	}
	if record.Phase == PhaseCanceled {
		return s.toView(ctx, record) // idempotent public cancel
	}
	record, err = s.cancelTree(ctx, record, true)
	if err != nil {
		return View{}, err
	}
	return s.toView(ctx, record)
}

// finishCancel takes a canceling session to canceled: its sandbox is torn
// down (a failure leaves it canceling so a retry converges), then the row is
// terminalized. A concurrent finisher that got there first is not an error.
func (s *Service) finishCancel(ctx context.Context, record store.AgentSession) (store.AgentSession, error) {
	if record.SandboxID != "" {
		if err := s.Sandbox.CancelAgentSessionSandbox(ctx, record.WorkspaceID, record.ID, record.SandboxID); err != nil {
			return store.AgentSession{}, err
		}
	}
	canceled, fact, err := s.Store.SetAgentSessionCanceled(ctx, record.ID)
	if errors.Is(err, store.ErrNotFound) {
		current, err := s.Store.GetAgentSession(ctx, record.ID)
		if err != nil {
			return store.AgentSession{}, mapStoreError(record.ID, err)
		}
		return current, nil
	}
	if err != nil {
		return store.AgentSession{}, mapStoreError(record.ID, err)
	}
	s.Metrics.observeTerminalTurn(turnOutcomeCanceled, fact)
	// Canceling released the stopped turn's retained disk with the same write;
	// delete the image now instead of at the next sweep.
	s.Retention.purge(ctx, s.Now(), record.ID)
	return canceled, nil
}

func agentCommand(agent string) string {
	return agentsession.AgentProfileCommand(agent)
}

// defaultCredentialURL is the trusted in-cluster Git smart-HTTP proxy origin the
// sandbox clones from (BEX_AGENT_REPO_URL). It MUST be the fully-qualified
// `.svc.cluster.local` name, not the short `.svc` form: the sandbox's phase-split
// egress (ADR047 D5) applies a Cilium L7 DNS filter that allows resolving ONLY the
// exact FQDN (internal/sessionegress `credentialGatewayHost`). Under that filter a
// short-name lookup never reaches the allowed expansion and returns EAI_AGAIN, so
// the clone fails before the gateway is ever contacted (verified live in the
// tenant sandbox: FQDN resolves + connects on :8082, `.svc` fails DNS).
const defaultCredentialURL = "http://bex-ssh-gateway.bex-system.svc.cluster.local:8082"

// The driver env naming the repository and its Git proxy remote, which a
// session's sandbox and a build's builder both read.
const (
	envRepoURL    = "BEX_AGENT_REPO_URL"
	envRepository = "BEX_AGENT_REPOSITORY"
)

// envGitHubCLI is "0" in a session's driver env when its binding chain has
// gh off (w10/m524, w10/m561), and envGitHubCLILevel names the level that
// did (agentsession.GitHubCLILevel); an older driver ignores the level and
// keeps the workspace's words.
const (
	envGitHubCLI      = "BEX_AGENT_GITHUB_CLI"
	envGitHubCLILevel = "BEX_AGENT_GITHUB_CLI_LEVEL"
)

func (s *Service) gitProxyURL() string {
	if strings.TrimSpace(s.GitProxyURL) != "" {
		return s.GitProxyURL
	}
	return defaultCredentialURL
}

// envCreatedAt is when the session (or snapshot build) was created, RFC 3339:
// it picks Render's dated default Python, as a service's creation time does
// for a native build (w4/m544, lego/backend/cmd/agent-toolchain). The BEX_
// prefix is reserved, so no secret can replace it (validateSecretName).
const envCreatedAt = "BEX_AGENT_SESSION_CREATED_AT"

// withCreatedAt sets envCreatedAt; an unknown time sets nothing, which keeps
// the legacy default.
func withCreatedAt(env map[string]string, created time.Time) {
	if !created.IsZero() {
		env[envCreatedAt] = created.UTC().Format(time.RFC3339)
	}
}

// driverTurn is the turn number the driver is started with (BEX_AGENT_TURN),
// which the interrupt sentinel must name to end that turn.
func driverTurn(record store.AgentSession) int { return max(1, record.Turns) }

// driverEnv renders the non-secret environment the sandbox driver reads to run
// one headless delivery turn (lego/agent-image/driver). The BYO model key never
// enters this map or the sandbox; a session-bound placeholder is paired with the
// mandatory gateway base URL. The Git remote is a non-secret, Pod-bound proxy URL;
// the raw GitHub token is minted and consumed only by the gateway. The
// driver-grant value is likewise only an Ed25519 public verification key.
// workspaceEnv is the workspace's agent environment row at dispatch, and
// githubCLIOff the level that turned the session's `gh` off then
// (githubCLIOffLevel), "" when it has `gh`.
func (s *Service) driverEnv(config AgentConfig, record store.AgentSession, workspaceEnv store.AgentEnvironment, githubCLIOff agentsession.GitHubCLILevel) map[string]string {
	namespace := store.SandboxNamespace(record.WorkspaceID)
	// Repo-less (chat-only) sessions carry no clone URL and never deliver: the
	// driver runs the agent against the prompt in an empty /workspace and the
	// completer records an honest no-op. With a repo, the sandbox clones through
	// the gateway Git proxy and delivers a pull request (ADR047 D2/D4).
	repoURL, deliver := "", "0"
	if strings.TrimSpace(record.Repo) != "" {
		repoURL, _ = agentsession.ProxyRepositoryURL(s.gitProxyURL(), namespace, record.ID, record.Repo, record.Branch)
		deliver = "1"
	}
	env := map[string]string{
		"BEX_AGENT_PROFILE":          config.Agent,
		"BEX_AGENT_COMMAND":          agentCommand(config.Agent),
		"BEX_AGENT_PROMPT":           config.Task,
		"BEX_AGENT_BRANCH":           record.Branch,
		envRepoURL:                   repoURL,
		"BEX_AGENT_DELIVER":          deliver,
		"BEX_AGENT_EXIT_AFTER_TURN":  "0",
		"BEX_SANDBOX_NAMESPACE":      namespace,
		"BEX_AGENT_SESSION_ID":       record.ID,
		envRepository:                record.Repo,
		"BEX_AGENT_GRANT_PUBLIC_KEY": s.driverGrantPublicKey(),
		"BEX_AGENT_TURN":             fmt.Sprintf("%d", driverTurn(record)),
	}
	withCreatedAt(env, record.CreatedAt)
	// A steering turn re-dispatches a fresh sandbox: name the PR earlier turns
	// opened so the agent updates it for the whole branch and the driver's
	// delivery check does not mistake it for missing (ADR090 D5). Its state
	// too, since the verb opens a new one once it is merged or closed
	// (w10/052); an unread state is left out, which the driver reads as open.
	if deliver == "1" && record.PRURL != "" {
		env["BEX_AGENT_PR_URL"] = record.PRURL
		env["BEX_AGENT_PR_NUMBER"] = fmt.Sprintf("%d", record.PRNumber)
		if record.PRState != "" {
			env["BEX_AGENT_PR_STATE"] = record.PRState
		}
	}
	// A takeover's branch starts from the head of the pull request it took
	// over, and its overlay explains that the PR verb, not the push, brings
	// that pull request up to date.
	if deliver == "1" && record.IsTakeover() {
		env[envPRTakeover] = "1"
		env[envBaseBranch] = record.TakeoverHeadRef
	}
	// A review's checkout starts from that head too, or for a fork's pull
	// request from its base branch, and its overlay and tools are only those
	// of a review. An older driver, which does not know the variable, still
	// cannot change anything: the platform refuses it.
	if deliver == "1" && record.IsReview() {
		env[envBaseBranch] = record.ReviewCheckoutRef
		env[envReviewPRNumber] = strconv.Itoa(record.ReviewPR)
	}
	// A fork's change is fetched by the commit that was checked and never
	// checked out: the checkout, whose instructions and settings the agent
	// reads, is the pull request's base branch.
	if record.IsForkReview() {
		env[envReviewCommit] = record.ReviewForkSHA
	}
	// w10/m524, w10/m561: a session whose binding chain has gh off gets no
	// gh configuration in the sandbox, and the overlay names the level;
	// absent means on, so a driver never loses gh to an older bex-api. The
	// github-api mints refuse it either way, and refuse every fork review.
	switch {
	case record.IsForkReview():
		env[envGitHubCLI] = "0"
	case deliver == "1" && githubCLIOff != "":
		env[envGitHubCLI] = "0"
		env[envGitHubCLILevel] = string(githubCLIOff)
	}
	// ADR095 D6: every session may hand the user files through its Pod-bound
	// share URL once the attachments store exists; repo-less sessions too. A
	// review of a fork's pull request may not (ShareFile).
	if s.attachmentsEnabled() && !record.IsForkReview() {
		if url, err := agentsession.ShareFileURL(s.gitProxyURL(), namespace, record.ID); err == nil {
			env["BEX_AGENT_SHARE_URL"] = url
		}
	}
	// ADR102 D9: a session that can still spawn gets its Pod-bound spawn URL.
	s.withSpawnEnv(env, record)
	if base := s.modelProxyBaseURL(); base != "" {
		// The per-session model base URL carries no credential; the driver appends
		// the per-provider path suffix and points the agent at it (ADR062 D5).
		if url, err := agentsession.ModelProxyURL(base, namespace, record.ID); err == nil {
			env["BEX_AGENT_MODEL_PROXY_URL"] = url
		}
	}
	// Bound one turn (w5/m80 t002), so a hung model call or a runaway tool loop
	// does not hold the sandbox for its whole lifetime.
	// Always inject a positive millisecond bound; <= 0 ⇒ the 30m default. It is
	// the ceiling; the idle bound, and the tool-call cap on pausing it, are what
	// end a hung turn.
	env["BEX_AGENT_TURN_TIMEOUT_MS"] = fmt.Sprintf("%d", s.turnTimeout().Milliseconds())
	env["BEX_AGENT_TURN_IDLE_TIMEOUT_MS"] = fmt.Sprintf("%d", s.turnIdleTimeout().Milliseconds())
	env["BEX_AGENT_TOOL_CALL_TIMEOUT_MS"] = fmt.Sprintf("%d", s.toolCallTimeout().Milliseconds())
	// The session's model (agentConfig.model, else the workspace default) for
	// the claude profile, whose CLI reads ANTHROPIC_MODEL. Other profiles keep
	// their release default.
	if config.Model != "" && agentsession.PinnedAgent(config.Agent) {
		env["ANTHROPIC_MODEL"] = config.Model
	}
	// Model route (ADR090, dev or platform): the model id
	// Claude Code must ask the OpenRouter endpoint for, the one the mint pins
	// for this session. It overrides the line above.
	for name, value := range agentsession.ModelRouteEnv(config.Agent, config.Model, workspaceEnv.ModelKeySet()) {
		env[name] = value
	}
	return env
}

// defaultTurnTimeout bounds one agent turn when BEX_AGENT_TURN_TIMEOUT is unset.
// Production raises it to 4h (lego/operator/config/prod), since real coding
// turns passed 30 minutes; the idle bound below ends a stuck one sooner.
const defaultTurnTimeout = 30 * time.Minute

// defaultTurnIdleTimeout is how long a turn may make no progress when
// BEX_AGENT_TURN_IDLE_TIMEOUT is unset.
const defaultTurnIdleTimeout = 30 * time.Minute

// defaultToolCallTimeout is how long one tool call may pause the idle clock
// when BEX_AGENT_TOOL_CALL_TIMEOUT is unset: a long build or test suite fits,
// a hung tool does not hold the turn until the ceiling.
const defaultToolCallTimeout = 2 * time.Hour

// turnCeiling is one turn's hard wall-clock bound for a configured value:
// <= 0 ⇒ defaultTurnTimeout, and never past an agent sandbox's lifetime,
// which would cut the turn first with a worse reason.
func turnCeiling(configured time.Duration) time.Duration {
	if configured <= 0 {
		return defaultTurnTimeout
	}
	return min(configured, sandbox.DefaultLifetime)
}

// boundUnderCeiling is configured (or def when <= 0), at most ceiling.
func boundUnderCeiling(configured, def, ceiling time.Duration) time.Duration {
	if configured <= 0 {
		configured = def
	}
	return min(configured, ceiling)
}

func (s *Service) turnTimeout() time.Duration { return turnCeiling(s.TurnTimeout) }

func (s *Service) turnIdleTimeout() time.Duration {
	return boundUnderCeiling(s.TurnIdleTimeout, defaultTurnIdleTimeout, s.turnTimeout())
}

func (s *Service) toolCallTimeout() time.Duration {
	return boundUnderCeiling(s.ToolCallTimeout, defaultToolCallTimeout, s.turnTimeout())
}

// defaultEgressProxyURL is the gateway egress proxy origin a full-tier
// sandbox's HTTPS_PROXY names (w10/m19). Like defaultCredentialURL it must be
// the fully-qualified name: the session's DNS filter admits only that name.
const defaultEgressProxyURL = "http://bex-ssh-gateway.bex-system.svc.cluster.local:8085"

func (s *Service) egressProxyURL() string {
	if strings.TrimSpace(s.EgressProxyURL) != "" {
		return strings.TrimSpace(s.EgressProxyURL)
	}
	return defaultEgressProxyURL
}

// withNetworkEnv adds the network-tier env to a driver env. Every session
// learns its tier (BEX_AGENT_NETWORK_TIER, read by the driver overlay). A
// full-tier session also gets the proxy variables in both spellings, which
// curl, npm, pip, Go, git (libcurl) and Claude Code honour, and NO_PROXY for
// the gateway and loopback, so Git and model traffic keep their dedicated
// Pod-bound proxies and local servers stay local, plus the same proxy as JVM
// properties for Java tools. The proxy claim names the sandbox's principal:
// its session, or a repository environment build.
func (s *Service) withNetworkEnv(env map[string]string, tier, workspaceID, principal string) map[string]string {
	if tier == "" {
		tier = NetworkTierRegistries
	}
	env["BEX_AGENT_NETWORK_TIER"] = tier
	if tier != NetworkTierFull {
		return env
	}
	proxy, err := agentsession.EgressProxyURL(s.egressProxyURL(), store.SandboxNamespace(workspaceID), principal)
	if err != nil {
		// A malformed BEX_AGENT_EGRESS_PROXY_URL leaves the sandbox without
		// internet but still fully confined; startup validation rejects it.
		log.Printf("agent-session dispatch: egress proxy URL invalid (principal=%s): %v", principal, err)
		return env
	}
	noProxy := []string{"localhost", "127.0.0.1", "::1"}
	for _, raw := range []string{s.gitProxyURL(), s.modelProxyBaseURL(), s.egressProxyURL()} {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" && !slices.Contains(noProxy, u.Hostname()) {
			noProxy = append(noProxy, u.Hostname())
		}
	}
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		env[name] = proxy
	}
	env["NO_PROXY"] = strings.Join(noProxy, ",")
	env["no_proxy"] = env["NO_PROXY"]
	env[envJavaProxyOptions] = javaProxyOptions(proxy, noProxy)
	return env
}

// envJavaProxyOptions carries a full-tier sandbox's egress proxy as JVM
// system properties (w10/032). The JVM reads no HTTPS_PROXY, and Maven's
// transport reads only settings proxies, so the image puts these in front of
// JAVA_TOOL_OPTIONS in every shell and /etc/mavenrc gives each `mvn` global
// settings naming the same proxy (lego/agent-image/mavenrc).
const envJavaProxyOptions = "BEX_AGENT_JAVA_PROXY_OPTIONS"

// javaProxyOptions renders the proxy URL withNetworkEnv built as JVM system
// properties. The session claim is the proxy user and password, which Gradle,
// its wrapper and Maven answer the gateway's Basic challenge with; the JDK
// sends Basic on a CONNECT tunnel only once
// jdk.http.auth.tunneling.disabledSchemes is cleared. http.nonProxyHosts keeps
// the JDK's own loopback default and adds NO_PROXY's gateway hosts, so Git,
// model and local traffic stay direct as they do for curl.
func javaProxyOptions(proxy string, noProxy []string) string {
	u, err := url.Parse(proxy)
	if err != nil {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	user := u.User.Username()
	password, _ := u.User.Password()
	nonProxy := []string{"localhost", "127.*", "[::1]", "0.0.0.0", "[::0]"}
	for _, host := range noProxy {
		if host != "127.0.0.1" && host != "::1" && !slices.Contains(nonProxy, host) {
			nonProxy = append(nonProxy, host)
		}
	}
	var options []string
	for _, scheme := range []string{"http", "https"} {
		options = append(options,
			"-D"+scheme+".proxyHost="+u.Hostname(),
			"-D"+scheme+".proxyPort="+port,
			"-D"+scheme+".proxyUser="+user,
			"-D"+scheme+".proxyPassword="+password)
	}
	options = append(options, "-Dhttp.nonProxyHosts="+strings.Join(nonProxy, "|"), "-Djdk.http.auth.tunneling.disabledSchemes=")
	return strings.Join(options, " ")
}

// modelProxyBaseURL is the internal gateway model-proxy origin (BEX_AGENT_MODEL_
// PROXY_URL). Agent-session mutation verbs fail closed when it is empty.
func (s *Service) modelProxyBaseURL() string { return strings.TrimSpace(s.ModelProxyURL) }

// modelCredential returns what lands in the sandbox pod's BEX_AGENT_MODEL_API_KEY
// env: always a session-bound placeholder. The real key stays on the gateway;
// there is deliberately no direct-key fallback.
func (s *Service) modelCredential(_ context.Context, _, sessionID string) (string, error) {
	if s.modelProxyBaseURL() == "" {
		return "", core.ErrAgentSessionsUnavailable
	}
	return agentsession.ModelKeyPlaceholder(sessionID), nil
}

func (s *Service) driverGrantPublicKey() string {
	key, _ := drivergrant.PublicKey(s.TicketSecret) // Enabled() already requires a non-empty secret.
	return key
}

// codeTurnInFlight refuses a steer while a turn is running: the answer when
// there is no queue, and to the internal callers that must not queue.
const codeTurnInFlight = "AGENT_SESSION_TURN_IN_FLIGHT"

func errTurnInFlight(phase string) error {
	return core.NewConflictError(codeTurnInFlight, "a turn is already running; wait for it to finish before steering", map[string]any{"phase": phase})
}

// validatePrompt trims a steering prompt and refuses one that is empty or over
// 100 KB.
func validatePrompt(prompt string) (string, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len(prompt) > 100_000 {
		return "", core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "prompt is required", map[string]any{"field": "prompt"})
	}
	return prompt, nil
}

// Steer runs a follow-up prompt turn on an existing session (ADR047 D8 phase 1,
// ADR047 D8 phase 1). In phase 1 a new prompt cannot ride the original sandbox — its
// prompt env is fixed at creation and there is no live attach yet — so steering
// re-dispatches a fresh sandbox that re-clones the same bex-agent/* branch and
// runs the new prompt; the Completer then updates the same pull request. The
// delivery mode is recorded on the row.
func (s *Service) Steer(ctx context.Context, req SteerRequest) (View, error) {
	// SECURITY: steering dispatches a fresh attacker-directed task with provider
	// access through the credential proxy and caller-supplied egress. Gate on the
	// same can_create relation as Create, against the session's own parent tuple.
	record, loaded, err := s.authorizeSession(ctx, core.RelCanCreate, req.SessionID)
	if err != nil {
		return View{}, err
	}
	if req.invalid != nil {
		return View{}, req.invalid
	}
	if !s.enabled() || !s.modelProxyEnabled() || !s.ticketEnabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	prompt, output, err := s.validateSteerRequest(req, loaded)
	if err != nil {
		return View{}, err
	}
	if record, err = s.loadSteerableSession(ctx, req, record, loaded); err != nil {
		return View{}, err
	}
	// A message that switches the model (w10/m516) is refused now when the
	// session could not run that model, before it queues or starts anything.
	if req.queuedMessageID == "" {
		if req.Model, err = s.steerModel(ctx, record, req.Model); err != nil {
			return View{}, err
		}
	}
	// The dispatcher delivering a queued message (queuedMessageID) is itself
	// the head of the queue, so it is never queued behind it, and its message
	// carries any key.
	canQueue := s.Queue != nil && req.queuedMessageID == ""
	key := deref(req.IdempotencyKey)
	keyHash, replay, done, err := s.replayKeyedSteer(ctx, record, req, prompt, output, canQueue, key)
	if done {
		return replay, err
	}
	if view, done, err := s.queueSteerIfWaiting(ctx, record, req, canQueue, keyHash); done {
		return view, err
	}
	if err := s.admitDispatch(ctx, record.WorkspaceID); err != nil {
		return View{}, err
	}
	config, err := decodeAgentConfig(record)
	if err != nil {
		return View{}, err
	}
	// Every dispatch re-resolves the workspace environment, so a tier or host
	// change, the model source (sessionModel, createEgress) and the models its
	// admins turned off (w10/m527) apply from the session's next turn. The
	// default model does not: create stored the resolved model in the
	// session's config, so only new sessions pick up a changed default, unless
	// the stored model is turned off and the session falls back to it.
	workspaceEnv, err := s.workspaceEnvironment(ctx, record.WorkspaceID)
	if err != nil {
		return View{}, err
	}
	if err := s.requireModelCredential(ctx, record.WorkspaceID, config.Agent, workspaceEnv); err != nil {
		return View{}, err
	}
	if err := s.enforceTrustConcurrency(ctx, record.WorkspaceID, record.ID, config.Agent, workspaceEnv.ModelKeySet()); err != nil {
		return View{}, err
	}
	if err := s.enforceMetaRouteCapacity(ctx, config.Agent, record.ID); err != nil {
		return View{}, err
	}
	// The turn's `gh` is resolved now too (w10/m561), so an edit of the
	// session's automation or of the environment applies from this turn.
	githubCLIOff, err := s.githubCLIOffLevel(ctx, record, workspaceEnv)
	if err != nil {
		return View{}, err
	}
	// The message's model, when it names one, is the session's from this turn
	// on (Devin's agent selector). A queued message whose model left the
	// catalog or was turned off while it waited runs the fallback instead of
	// failing. The turn records the model only when it changes.
	storedModel := config.Model
	explicit := req.Model != "" && req.queuedMessageID == ""
	if req.Model != "" {
		config.Model = req.Model
	}
	if config.Model, err = sessionModel(config, workspaceEnv, explicit); err != nil {
		return View{}, err
	}
	var turnModel *string
	if config.Model != storedModel {
		turnModel = &config.Model
	}
	modelEndpoint, egressAllowlist, err := createEgress(config, effectiveHosts(workspaceEnv), req.EgressAllowlist, workspaceEnv.ModelKeySet())
	if err != nil {
		return View{}, err
	}
	config.ModelEndpoint = modelEndpoint
	// Resolve the session-bound placeholder before flipping the phase so a
	// configuration error cannot strand the session in redispatching. The real
	// BYO key remains in OpenBao and is minted only to the gateway (ADR062).
	modelAPIKey, err := s.modelCredential(ctx, record.WorkspaceID, record.ID)
	if err != nil {
		return View{}, err
	}
	skills, err := s.resolveSkillInvocations(ctx, record.WorkspaceID, req.Skills)
	if err != nil {
		return View{}, err
	}
	secretNames, err := s.attachSteerSecrets(ctx, record, req.SessionSecretsInput)
	if err != nil {
		return View{}, err
	}
	previousSandboxID := record.SandboxID
	previousFailure := ""
	if record.Phase == PhaseFailed {
		previousFailure = record.FailureReason
	}
	sender, err := s.actingSubject(ctx, false)
	if err != nil {
		return View{}, err
	}
	attachmentCaller := sender
	if req.queuedMessageID != "" {
		attachmentCaller = core.SubjectFrom(ctx)
	}
	binding := store.AgentAttachmentBinding{IDs: req.AttachmentIDs, Caller: attachmentCaller}
	var begun store.AgentSession
	switch {
	case req.queuedMessageID != "":
		// The same transaction that starts the turn marks the message
		// delivered, so it starts one turn however often it is attempted. It
		// refuses a message edited since its claim: the author is the claim's.
		begun, err = s.Queue.BeginQueuedAgentSessionTurn(ctx, req.queuedMessageID, core.SubjectFrom(ctx), record.ID, prompt, DeliveryRedispatch, PhaseRedispatching, "redispatching", binding, output, secretNames, skills, turnModel, sender)
	case keyHash != "":
		// The key and its digest are recorded with the turn, so a retry finds it.
		begun, err = s.Queue.BeginKeyedAgentSessionTurn(ctx, key, keyHash, record.ID, prompt, DeliveryRedispatch, PhaseRedispatching, "redispatching", binding, output, secretNames, skills, turnModel, sender)
	default:
		begun, err = s.Store.BeginAgentSessionTurn(ctx, record.ID, prompt, DeliveryRedispatch, PhaseRedispatching, "redispatching", binding, output, secretNames, skills, turnModel, sender)
	}
	// A send under the same key may have won the race: this one is its retry.
	if view, done, replayErr := s.replayOnKeyUsed(ctx, record, key, keyHash, err); done {
		return view, replayErr
	}
	if errors.Is(err, store.ErrAgentSessionTurnState) && canQueue && req.mode == steerQueues {
		// A turn started between the read and the write: queue behind it.
		return s.enqueueSteer(ctx, record, req, keyHash)
	}
	if err != nil {
		return View{}, mapStoreError(record.ID, mapAttachmentError(err))
	}
	record = begun
	env := s.withOutputEnv(s.withNetworkEnv(s.driverEnv(config, record, workspaceEnv, githubCLIOff), workspaceEnv.NetworkTier, record.WorkspaceID, record.ID), record, output)
	env["BEX_AGENT_PROMPT"] = prompt // the steering prompt overrides the original task
	spec := dispatchSpec{
		template:          strings.TrimSpace(config.Template),
		modelEndpoint:     modelEndpoint,
		modelAPIKey:       modelAPIKey,
		egress:            sessionEgress(workspaceEnv, egressAllowlist),
		env:               env,
		delivery:          DeliveryRedispatch,
		turn:              record.Turns,
		previousSandboxID: previousSandboxID,
		task:              config.Task,
		previousFailure:   previousFailure,
	}
	// Accept fast: tear the previous turn's sandbox down and re-dispatch a fresh
	// one in the background. In phase 1 a new prompt can't ride the old sandbox
	// (its prompt env is fixed at creation, no live attach yet — ADR047 D8), so the
	// client sees redispatching immediately and the new turn streams once it
	// attaches; the Completer updates the same pull request.
	s.detach(ctx, func(ctx context.Context) { s.runSteerDispatch(ctx, record, spec) })
	return s.toView(ctx, record)
}

// validateSteerRequest checks a steer request's own fields and returns its
// trimmed prompt and parsed output.
func (s *Service) validateSteerRequest(req SteerRequest, loaded bool) (string, store.AgentTurnOutput, error) {
	if !loaded {
		if err := validateSessionID(req.SessionID); err != nil {
			return "", store.AgentTurnOutput{}, err
		}
	}
	prompt, err := validatePrompt(req.Prompt)
	if err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	if err := checkIdempotencyKey(req.IdempotencyKey, false); err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	if err := s.validateAttachmentIDs(req.AttachmentIDs); err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	if err := validateSecretInput(req.SecretNames, req.Secrets); err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	if err := validateSkillInvocations(req.Skills); err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	// The egress allowlist's own shape is pure validation, judged here with
	// the other sent fields: a send that queues records its key before
	// dispatch, and dispatch's createEgress can only refuse an allowlist
	// ExtraDestinations already refuses, so leaving it there queued a message
	// no dispatch could start and burned its key on the way. The merged
	// allowlist (workspace hosts included) is still judged at dispatch.
	if _, err := sessionegress.ExtraDestinations(req.EgressAllowlist); err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	output, err := parseTurnOutput(req.OutputSchema, req.OutputRequired)
	if err != nil {
		return "", store.AgentTurnOutput{}, err
	}
	return prompt, output, nil
}

// loadSteerableSession reads the session when authorization did not, and
// refuses one that cannot be steered.
func (s *Service) loadSteerableSession(ctx context.Context, req SteerRequest, record store.AgentSession, loaded bool) (store.AgentSession, error) {
	var err error
	if !loaded {
		record, err = s.Store.GetAgentSession(ctx, req.SessionID)
		if err != nil {
			return store.AgentSession{}, mapStoreError(req.SessionID, err)
		}
	}
	if record.ArchivedAt != nil {
		return store.AgentSession{}, errArchived(record.Phase) // ADR065 D1: unarchive first
	}
	if record.IsForkReview() {
		return store.AgentSession{}, errForkReviewOneTurn(record.Phase)
	}
	if record.Phase == PhaseCanceled || record.Phase == PhaseCanceling {
		return store.AgentSession{}, errNotSteerable(record.Phase)
	}
	return record, nil
}

// replayKeyedSteer answers a retried keyed send with what its first attempt
// did, and returns the key's request digest. done reports the send was
// answered, by that replay or by a refusal.
func (s *Service) replayKeyedSteer(ctx context.Context, record store.AgentSession, req SteerRequest, prompt string, output store.AgentTurnOutput, canQueue bool, key string) (string, View, bool, error) {
	// A retried keyed send returns what its first attempt did, before anything
	// decides whether this one queues or starts (ADR047 D12): the turn it
	// started or the message it queued, in whatever state that is now.
	keyHash := ""
	if canQueue && key != "" {
		var err error
		if keyHash, err = steerRequestHash(prompt, req, output); err != nil {
			return "", View{}, true, err
		}
		if view, replayed, err := s.replaySteer(ctx, record, key, keyHash); replayed || err != nil {
			return "", view, true, err
		}
	}
	return keyHash, View{}, false, nil
}

// queueSteerIfWaiting queues a send that cannot start a turn now, or refuses
// it while a turn runs when it may not queue. done reports the send was
// answered, queued or refused.
func (s *Service) queueSteerIfWaiting(ctx context.Context, record store.AgentSession, req SteerRequest, canQueue bool, keyHash string) (View, bool, error) {
	inFlight := liveSandboxPhase(record.Phase)
	if canQueue {
		// A message that cannot start a turn now is queued (ADR047 D12): a
		// turn is running, or earlier messages wait their turn first. While a
		// turn runs the count decides nothing, so only an idle session reads it.
		waiting := inFlight
		if !inFlight {
			pending, err := s.Queue.CountQueuedAgentMessages(ctx, record.ID)
			if err != nil {
				return View{}, true, err
			}
			waiting = pending > 0
		}
		if waiting {
			if req.mode == steerYields {
				return View{}, true, errTurnInFlight(record.Phase)
			}
			view, err := s.enqueueSteer(ctx, record, req, keyHash)
			return view, true, err
		}
	} else if inFlight {
		return View{}, true, errTurnInFlight(record.Phase)
	}
	return View{}, false, nil
}

// runSteerDispatch tears the previous turn's sandbox down (idempotent) then
// re-dispatches a fresh one for the steering prompt, in the background.
func (s *Service) runSteerDispatch(ctx context.Context, record store.AgentSession, spec dispatchSpec) {
	// The previous sandbox still stands: when its checkout holds work the turn
	// did not deliver, save its disk before it is torn down (ADR047 D12,
	// w10/m491). The session reads redispatching meanwhile.
	//
	// A turn kept its disk (ADR047 D12): wait for its save, which also reads
	// the transcript the continuity below primes the agent from, and claim the
	// image to boot from. This comes before the previous sandbox is torn
	// down, since the save is pausing that very sandbox. A disk that could not
	// be saved stays in that sandbox, and this turn does not start: a fresh
	// one would end the only copy of the work. Nor does it start when it cannot
	// be told whether a disk is kept.
	var err error
	if s.Completer != nil && spec.previousSandboxID != "" && spec.turn > 1 {
		prev := record
		prev.Turns, prev.SandboxID = spec.turn-1, spec.previousSandboxID
		stop := s.keepDispatchIntent(ctx, record.ID, spec.turn)
		var held bool
		spec.retained, held, err = s.Completer.continueFrom(ctx, prev, record, spec.template)
		stop()
		if held && s.holdDispatch(ctx, record, spec) {
			return
		}
	} else {
		spec.retained, err = s.Retention.claim(ctx, s.Now, record, spec.template)
	}
	if err != nil {
		// Whether a disk is kept is not known, so nothing starts without it.
		log.Printf("agent-session steer: the turn does not start: what is kept for it could not be read (session=%s turn=%d): %v", record.ID, spec.turn, err)
		_, _ = s.failDispatch(ctx, record, spec.turn, keptUnreadFailure, err)
		return
	}
	// Tell the agent where its checkout comes from, and, when the previous
	// turn's undelivered work was lost, the user too (the turn's start note).
	if note := s.checkoutNote(ctx, record.ID, spec); note != "" {
		spec.env[envCheckoutNote] = note
		if spec.retained == nil && s.Retention.active() {
			if err := s.Retention.Store.SetAgentSessionTurnStartNote(ctx, record.ID, spec.turn, note); err != nil {
				log.Printf("agent-session steer: record the start note failed (session=%s): %v", record.ID, err)
			}
		}
	}
	// A redispatch crosses a sandbox-generation boundary: prime the blank agent
	// from the durable transcript (ADR047 D3 ladder, w5/m84). Off the accept path
	// by design — the transcript read is background work.
	s.continuityEnv(ctx, spec.env, record, spec.task, spec.previousFailure)
	if spec.previousSandboxID != "" {
		d := store.AgentDispatch{SessionID: record.ID, WorkspaceID: record.WorkspaceID, Turn: spec.turn, PreviousSandboxID: spec.previousSandboxID}
		if err := s.Sandbox.CleanupAgentDispatches(ctx, []store.AgentDispatch{d}); err != nil {
			log.Printf("agent-session steer: teardown of previous sandbox failed (session=%s sandbox=%s): %v", record.ID, spec.previousSandboxID, err)
			s.SandboxMetrics.ObserveTeardownFailure(sandbox.TeardownReasonPreviousSandbox)
			_ = s.Store.DeferPreviousSandboxTeardown(ctx, record.ID, spec.turn, time.Now().Add(time.Minute))
			// Continue provisioning the new turn — the durable intent + inventory
			// reconcile retry the predecessor. Never abandon the steer because the
			// old sandbox resisted one terminate attempt.
		} else {
			_ = s.Store.ClearPreviousSandboxTeardown(ctx, record.ID, spec.turn)
		}
	}
	s.runDispatch(ctx, record, spec)
}

// keepDispatchIntent keeps a dispatch that waits for the previous turn's save
// from being taken for one whose replica died, which recovery abandons
// (Completer.recoverDispatches), until the returned stop is called.
func (s *Service) keepDispatchIntent(ctx context.Context, sessionID string, turn int) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	go core.Heartbeat(ctx, "agent-session dispatch "+sessionID, retentionIntentLease/3, cancel, func(ctx context.Context) (bool, error) {
		return true, s.Store.DeferPreviousSandboxTeardown(ctx, sessionID, turn, time.Now().Add(retentionIntentLease))
	})
	return cancel
}

// holdDispatch settles a turn that did not start because the previous turn's
// work is still only in its sandbox: the turn fails, saying so, and the
// session keeps that sandbox, whose disk the Completer goes on trying to save
// and the next message starts from. It returns false when the session moved on
// (a cancel, an archive), whose own path ends the dispatch.
func (s *Service) holdDispatch(ctx context.Context, record store.AgentSession, spec dispatchSpec) bool {
	fact, err := s.Store.HoldAgentSessionSandbox(ctx, record.ID, spec.turn, spec.previousSandboxID, heldSandboxFailure, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		// The intent stands, so recovery holds the turn in a while; the
		// previous sandbox must not be ended here.
		log.Printf("agent-session dispatch: hold the previous sandbox failed (session=%s turn=%d): %v", record.ID, spec.turn, err)
		return true
	}
	s.Metrics.observeDispatchFailed(fact)
	return true
}

// heldSandboxFailure is what a turn that did not start says when the work
// before it could not be saved yet.
var heldSandboxFailure = store.AgentSessionFailure{
	Reason: "The previous turn's changes could not be saved yet, so this message was not started. They are safe in that turn's sandbox, and saving them is tried again. Send the message again in a few minutes.",
}

// keptUnreadFailure is what a turn that did not start says when the database
// did not answer whether work is kept for it.
var keptUnreadFailure = store.AgentSessionFailure{
	Reason: "bex could not read whether changes from an earlier turn are kept, so this message was not started. Anything that was kept still is. Send the message again in a few minutes.",
}

// AttachTicket mints a fresh attach ticket for an already-started session
// without changing its lifecycle (ADR047 D9 target API shape). It closes the
// reconnect gap: create/resume/steer mint at dispatch time, but a page reload
// or a stream drop on a running session — or opening a terminal session's
// transcript replay — needs a ticket too, and those verbs don't fire again. The
// ticket carries the same 90s TTL + single-use nonce + subject/session/pod/
// namespace claims, so the gateway authorizes reattach and terminal replay
// identically to a first connect. A reaped terminal session (empty
// sandbox id) mints a replay-only read ticket instead (ADR065 D2); only a
// session still provisioning its first sandbox has nothing to attach to.
func (s *Service) AttachTicket(ctx context.Context, sessionID, action string) (View, error) {
	// Determine required authorization based on requested action
	var relation string
	if action == agentsessionticket.ActionTurn {
		relation = core.RelCanCreate // Developer-only for live turns
	} else {
		relation = core.RelCanOperate // Contributors can read transcripts
	}

	record, loaded, err := s.authorizeSession(ctx, relation, sessionID)
	if err != nil {
		return View{}, err
	}
	if !s.enabled() || !s.ticketEnabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	if !loaded {
		if err := validateSessionID(sessionID); err != nil {
			return View{}, err
		}
	}
	// Each surface reads an action left out as read, and REST a blank one
	// too; GraphQL's blank one is refused here, as MCP's enum refuses it
	// (w7/m1092).
	if action != agentsessionticket.ActionRead && action != agentsessionticket.ActionTurn {
		return View{}, fmt.Errorf("%w: invalid action: must be 'read' or 'turn'", core.ErrBadRequest)
	}
	if !loaded {
		record, err = s.Store.GetAgentSession(ctx, sessionID)
		if err != nil {
			return View{}, mapStoreError(sessionID, err)
		}
	}
	if record.SandboxID == "" {
		// ADR065 D2: a reaped terminal session (its sandbox gone)
		// mints a REPLAY-ONLY read ticket with an empty pod claim — the gateway
		// serves the durable-transcript replay and never dials. This is what makes
		// "archived sessions can still be viewed" true after the idle grace. Only
		// the genuinely unattachable window (provisioning/pre-dispatch, live
		// phases with no sandbox yet) keeps the retryable refusal.
		if action == agentsessionticket.ActionRead && finishedPhase(record.Phase) {
			return s.withTicket(ctx, record, action)
		}
		return View{}, core.NewConflictError(core.CodeAgentSessionNotAttachable,
			"agent session has not started a sandbox yet", map[string]any{"phase": record.Phase})
	}
	// round-5 finding 13: a live-turn ticket must be gated on the same lifecycle
	// state as Create/Steer. A terminal or canceling session keeps its
	// sandbox reachable through the ADR054 editor grace window, so a nonempty
	// SandboxID alone would let a developer run un-metered, off-lifecycle model
	// turns on a "finished" session. Read tickets (transcript replay of a terminal
	// session) are intentionally exempt — that is the feature.
	if action == agentsessionticket.ActionTurn {
		if record.ArchivedAt != nil {
			return View{}, errArchived(record.Phase) // ADR065 D1: no turns while archived
		}
		if !liveSandboxPhase(record.Phase) {
			return View{}, core.NewConflictError("AGENT_SESSION_NOT_LIVE",
				"agent session is not accepting live turns", map[string]any{"phase": record.Phase})
		}
		// w5/m71: the gateway POST path cannot transactionally persist a prompt
		// with the control-plane lifecycle and turn counter. Refuse it rather than
		// accept work that disappears on refresh; follow-ups use Steer after the
		// current turn settles. The refusal is unconditional — no turn ticket is
		// ever minted here — so it answers on its own merits without consulting
		// the billing mutation gate a mintable request would meet, as Create's
		// ceiling refusals do (#501): an enforced workspace hears to steer, not
		// the billing refusal. The lifecycle checks above already keep a
		// finished session's retained sandbox from running off-lifecycle turns.
		return View{}, core.NewConflictError("AGENT_SESSION_LIVE_TURN_UNAVAILABLE",
			"wait for the current turn to finish, then steer the session", map[string]any{"phase": record.Phase})
	}
	return s.withTicket(ctx, record, action)
}

// AttachKeyAction is what a bex API key's attach ticket names (w9/125): the
// action every attach-ticket mint needs (the api package's apiActions),
// which the gateway then holds the attach to for as long as it streams.
const AttachKeyAction = core.KeyAgentsManage

func (s *Service) withTicket(ctx context.Context, record store.AgentSession, action string) (View, error) {
	identity, ok := core.IdentityFrom(ctx)
	if !ok || identity.Subject == "" {
		return View{}, core.ErrForbidden
	}
	now := s.Now()
	expires := now.Add(ticketTTL)
	claims := agentsessionticket.Claims{
		Subject: identity.Subject, SessionID: record.ID, SandboxID: record.SandboxID,
		Pod: record.SandboxID + "-0", Workspace: record.WorkspaceID,
		Namespace: record.WorkspaceID + "-sandbox", Action: action, Turn: record.Turns,
		KeyAction: core.KeyStreamAction(ctx, AttachKeyAction),
		IssuedAt:  now.Unix(), ExpiresAt: expires.Unix(),
	}
	if record.SandboxID == "" || (action == agentsessionticket.ActionRead && finishedPhase(record.Phase)) {
		// Replay-only ticket: no pod to bind, so the gateway serves the durable
		// transcript replay and closes with [DONE] rather than dialing the driver.
		// Two cases collapse here: a reaped session whose sandbox is gone (ADR065
		// D2), AND a finished (completed/failed) session whose sandbox is still in
		// its idle-grace window. A finished turn has nothing live to splice, so a
		// pod-bound read would hold the SSE open on keep-alives and the AI-SDK
		// client would read it as a turn perpetually in progress (composer stuck
		// "Sending…"); replay-only + [DONE] lets the conversation settle so a
		// follow-up Steer can start the next turn. The pod triple is all-or-nothing
		// (agentsessionticket.Verify), so SandboxID is cleared with Pod/Namespace.
		claims.SandboxID, claims.Pod, claims.Namespace = "", "", ""
	}
	ticket, err := agentsessionticket.Mint(s.TicketSecret, claims)
	if err != nil {
		return View{}, err
	}
	view, err := s.toView(ctx, record)
	if err != nil {
		return View{}, err
	}
	view.Ticket, view.URL, view.ExpiresAt = ticket, s.GatewayURL, &expires
	if s.APIPublicURL != "" {
		view.StreamURL = fmt.Sprintf("%s/v1/agent-sessions/%s/stream",
			strings.TrimRight(s.APIPublicURL, "/"), record.ID)
	}
	return view, nil
}

// decodeAgentConfig is the one place the persisted config JSON is parsed.
func decodeAgentConfig(record store.AgentSession) (AgentConfig, error) {
	var config AgentConfig
	if err := json.Unmarshal(record.AgentConfig, &config); err != nil {
		return AgentConfig{}, fmt.Errorf("decode persisted agent config: %w", err)
	}
	return config, nil
}

// toView projects a stored session to its cross-surface View and enriches it
// with the SSH address (ADR054 D5). Every verb that returns a View routes
// through it, so REST, GraphQL, and MCP surface sshAddress identically.
func (s *Service) toView(ctx context.Context, record store.AgentSession) (View, error) {
	views, err := s.toViews(ctx, []store.AgentSession{record})
	if err != nil {
		return View{}, err
	}
	return views[0], nil
}

// toViews is toView for a page: the creators of every row are named in one
// lookup, as usr- ids (w9/m1018).
func (s *Service) toViews(ctx context.Context, records []store.AgentSession) ([]View, error) {
	views := make([]View, 0, len(records))
	creators := make([]*string, 0, len(records))
	for _, record := range records {
		view, err := viewOf(record)
		if err != nil {
			return nil, err
		}
		view.SSHAddress = s.sshAddress(record)
		views = append(views, view)
	}
	for i := range views {
		creators = append(creators, &views[i].CreatedBy)
	}
	if err := s.namePeople(ctx, creators...); err != nil {
		return nil, err
	}
	return views, nil
}

// sshAddress returns `ags-<xid>@<BEX_SSH_HOST>` when an editor's SSH login
// gets a shell: a valid public host is configured AND the session's sandbox
// is up, starting, or closed and woken by the login (sshReachable, w10/m597),
// as Devin offers SSH into a sleeping session. A canceled or archived
// session, or a review of a fork's pull request, has no address, so a surfaced
// one never dangles.
func (s *Service) sshAddress(record store.AgentSession) string {
	host := s.sshHost()
	if host == "" || !sshReachable(record) {
		return ""
	}
	return record.ID + "@" + host
}

// sshHost is the public SSH host editors reach sandboxes on (BEX_SSH_HOST),
// "" when none or not a valid DNS name: then no session offers an editor.
func (s *Service) sshHost() string {
	return core.AdvertisedSSHHost(s.SSHHost)
}

// prAutoMergeOf is the view of a recorded auto-merge, nil for none.
func prAutoMergeOf(armed *store.PRAutoMerge) *PRAutoMerge {
	if armed == nil {
		return nil
	}
	return &PRAutoMerge{Method: armed.Method, EnabledBy: armed.EnabledBy, EnabledAt: armed.EnabledAt}
}

func viewOf(record store.AgentSession) (View, error) {
	config, err := decodeAgentConfig(record)
	if err != nil {
		return View{}, err
	}
	// A session created before its template was recorded (w10/m519) ran, and
	// runs its next turn, on the platform default.
	config.Template = cmp.Or(config.Template, sandbox.DefaultAgentTemplate)
	view := View{ID: record.ID, OwnerID: record.WorkspaceID, Repo: record.Repo, Branch: record.Branch, Title: record.Title, Tags: record.Tags,
		AgentConfig: config, SandboxID: record.SandboxID, Phase: record.Phase, Status: record.Status,
		State: stateOf(record.Phase), Steerable: steerable(record), ForkReview: record.IsForkReview(),
		Outcome: outcomeOf(record),
		HeadSHA: record.HeadSHA, PRURL: record.PRURL, PRNumber: record.PRNumber, PRState: record.PRState, PRStateAt: record.PRStateAt,
		PRAutoMerge: prAutoMergeOf(record.PRAutoMerge), PRMergeQueued: record.PRMergeQueued,
		Turns: record.Turns, DeliveryMode: record.DeliveryMode, DeliveryNote: record.DeliveryNote,
		FailureReason: record.FailureReason, FailureReasonCode: record.FailureReasonCode,
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, CanceledAt: record.CanceledAt,
		ArchivedAt: record.ArchivedAt, SecretNames: record.SecretNames, AppliedSecrets: appliedSecretsOf(record.AppliedSecrets), EnvironmentBuildID: record.EnvironmentBuildID, AutomationID: record.AutomationID, CreatedBy: record.CreatedBy,
		ParentSessionID: record.ParentSessionID, RootSessionID: record.RootSessionID, Depth: record.Depth}
	view.WaitingFor, view.WaitingSince, view.FailureCause = startState(record.Phase, record.SandboxID, record.SandboxWaitSince, record.FailureReasonCode, record.FailureCause)
	if record.MaxSpendMicroUSD != nil {
		view.MaxSpendUSD = pricing.MicroUSDDecimal(*record.MaxSpendMicroUSD)
	}
	return view, nil
}

func appliedSecretsOf(rows []store.AppliedSecret) []AppliedSecret {
	out := make([]AppliedSecret, 0, len(rows))
	for _, row := range rows {
		out = append(out, AppliedSecret{Name: row.Name, Source: row.Source})
	}
	return out
}

func mapStoreError(id string, err error) error {
	if errors.Is(err, store.ErrAgentSessionPullRequestOwned) {
		// A takeover create or unarchive while another live session works on
		// the pull request: one live session per pull request.
		var params map[string]any
		if id != "" {
			params = map[string]any{"id": id}
		}
		return core.NewConflictError(codePullRequestOwned, "another live session already works on this pull request", params)
	}
	if errors.Is(err, store.ErrAgentSessionBranchInUse) {
		return core.NewConflictError(BranchInUseCode,
			"another session is already working on this branch; send that session a message, or name another bex-agent/ branch",
			map[string]any{"field": "branch"})
	}
	if errors.Is(err, store.ErrAgentSessionPromptQuota) {
		return core.NewConflictError(codePromptQuota, "agent session prompt history has reached its byte limit", map[string]any{"id": id, "maxBytes": store.MaxAgentSessionPromptBytes})
	}
	if errors.Is(err, store.ErrQueuedMessageNotPending) {
		return core.NewConflictError(codeQueuedMessageGone, "the message was already dispatched, dropped or is being dispatched now, so it can no longer be changed",
			map[string]any{"sessionId": id})
	}
	if errors.Is(err, store.ErrQueuedMessageChanged) {
		return core.NewConflictError(codeQueuedMessageChanged, "the message was edited after it was claimed for dispatch; it is claimed again and runs as it now reads",
			map[string]any{"sessionId": id})
	}
	if errors.Is(err, store.ErrAgentSessionTurnState) {
		return core.NewConflictError(codeTurnInFlight, "a turn is already running; wait for it to finish before steering", map[string]any{"id": id})
	}
	if errors.Is(err, store.ErrNotFound) {
		return core.NewNotFoundError("AGENT_SESSION_NOT_FOUND", "agent session not found", map[string]any{"id": id})
	}
	if errors.Is(err, store.ErrConflict) {
		return core.NewConflictError("AGENT_SESSION_CONFLICT", "agent session conflicts with existing state", map[string]any{"id": id})
	}
	return err
}

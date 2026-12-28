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

package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	pushtransport "github.com/bex-co/bex/lego/backend/internal/notifications/push"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	// A property of the feed, not of this worker: store.FeedCommitLag explains
	// why a tailer must read behind now, and every tailer shares it.
	pushDispatchLag     = store.FeedCommitLag
	pushDispatchBatch   = 200
	pushSendBatch       = 50
	pushSendConcurrency = 8
	pushClaimLease      = time.Minute
	// Also a property of the feed, shared with every other tailer of it:
	// store.DefaultFeedPark explains the write-amplification trade.
	pushParkInterval        = store.DefaultFeedPark
	pushDefaultPollInterval = 2 * time.Second
	pushMinimumPollInterval = 100 * time.Millisecond
	pushMaximumPollInterval = time.Minute
	pushSchema              = "bex.notification.v1"
	pushMaxAttempts         = 8
	pushReceiptDelay        = 15 * time.Minute
	pushReceiptWindow       = 24 * time.Hour
	pushRetention           = 90 * 24 * time.Hour
	pushSweepInterval       = time.Hour
	// A pass over the browsers' sessions runs each pushSessionPassInterval and
	// asks Kratos about at most pushSessionPassBatch of them, each at most once
	// per pushSessionAskInterval. With more sessions than that allows, each is
	// asked less often and Kratos gets no more requests.
	pushSessionPassInterval = time.Minute
	pushSessionPassBatch    = 50
	pushSessionAskInterval  = 15 * time.Minute
	// pushSessionAskTimeout bounds one batch of questions to Kratos, whether a
	// pass's or a batch of deliveries', so that a slow Kratos cannot hold up
	// the worker's next tick.
	pushSessionAskTimeout = 5 * time.Second
	// pushSessionRetryDelay is how long a browser's delivery waits when Kratos
	// could not say whether its session was revoked.
	pushSessionRetryDelay = time.Minute
)

// PushWorkerStore is the durable projection and queue seam. *store.PGStore
// satisfies it; tests use an in-memory transactional fake.
type PushWorkerStore interface {
	ListPushRecipients(context.Context) ([]store.PushRecipient, error)
	EnsurePushWatermark(context.Context, time.Time) (time.Time, string, error)
	ListWebhookEvents(context.Context, time.Time, string, time.Time, []string, []string, int) ([]store.WebhookEventRow, error)
	// AlertFactMessages reads why an evicted instance was evicted (w10/m780) and
	// how a failed one's process exited (w3-routine/289).
	AlertFactMessages(context.Context, []store.WebhookEventRow) (map[string]string, error)
	ListTerminalAgentSessionsForPush(context.Context, time.Time) ([]store.EndedAgentSession, error)
	ListPausedAutomationsForPush(context.Context, time.Time) ([]store.AgentAutomation, error)
	EnqueuePushNotifications(context.Context, []store.PushNotificationBatchItem, time.Time, string) error
	ClaimDuePushDeliveries(context.Context, time.Time, time.Time, int) ([]store.DuePushDelivery, error)
	AcceptPushDelivery(context.Context, store.DuePushDelivery, string, time.Time, time.Time) (bool, error)
	CompletePushDelivery(context.Context, store.DuePushDelivery, time.Time) (bool, error)
	ReleasePushDelivery(context.Context, store.DuePushDelivery, time.Time) (bool, error)
	RecordPushSendFailure(context.Context, store.DuePushDelivery, string, time.Time, time.Time, bool) (bool, error)
	ClaimDuePushReceipts(context.Context, time.Time, time.Time, int) ([]store.DuePushDelivery, error)
	RecordPushReceipt(context.Context, store.DuePushDelivery, string, time.Time, time.Time, bool, bool, bool) (bool, error)
	RevokeExactPushSubscription(context.Context, store.DuePushDelivery) (bool, error)
	PushDeliveryStats(context.Context) (store.PushQueueStats, error)
	SweepPushRetention(context.Context, time.Time, time.Time) (store.PushSweepResult, error)
	ClaimWebPushSessions(context.Context, time.Time, time.Time, int) ([]store.WebPushSession, error)
	RecordWebPushSession(context.Context, store.WebPushSession, time.Time) error
	RevokeWebPushSession(context.Context, string) (int64, error)
}

// BrowserSessions asks Kratos, the only judge of a session, about the one a
// browser registered under: whether it is active and when it expires.
// core.ErrNotFound means that Kratos no longer has it.
type BrowserSessions interface {
	BrowserSession(ctx context.Context, id string) (active bool, expiresAt time.Time, err error)
}

// PushEnvelopeData is the entire provider-visible custom data envelope. Do not
// add arbitrary event facts here; mobile fetches details through authenticated
// APIs after following Route.
type PushEnvelopeData struct {
	Schema         string `json:"schema"`
	NotificationID string `json:"notificationId"`
	Event          string `json:"event"`
	Route          string `json:"route"`
	Subject        string `json:"subject"`
	WorkspaceID    string `json:"workspaceId"`
	SessionID      string `json:"sessionId"`
}

// PushSendRequest is the narrow adapter seam for the provider transport.
// Token is a delivery capability and cannot enter JSON. Title/body and the
// four exact Data fields are the only provider-visible content.
type PushSendRequest struct {
	Provider string
	Platform string
	Token    string `json:"-"`
	P256dh   string `json:"-"`
	Auth     string `json:"-"`
	Title    string
	Body     string
	Urgency  string
	Data     PushEnvelopeData
}

// PushSender submits one provider message and returns its acceptance ticket.
// Receipt polling, retry policy, and stale-token pruning belong to t006.
type PushSender interface {
	Send(context.Context, PushSendRequest) (ticketID string, err error)
}

type PushReceiptChecker interface {
	CheckReceipts(context.Context, []string) (map[string]pushtransport.Receipt, error)
}

type PushEvidence struct{ Operation, Result, ErrorCode string }
type PushEvidenceRecorder interface {
	RecordPushEvidence(context.Context, PushEvidence)
}

// ErrPushSenderFailed is deliberately detail-free so a provider error can
// never reflect a device token into worker logs.
var ErrPushSenderFailed = errors.New("push sender failed")

// PushWorker tails the existing composed event feed into each member's inbox
// and sends already-committed queue rows. Sender nil (no transport configured)
// only writes and sweeps the inbox: it queues nothing, so turning push on later
// does not send what is long past.
type PushWorker struct {
	Store        PushWorkerStore
	Sender       PushSender
	Receipts     PushReceiptChecker
	Metrics      *PushMetrics
	Evidence     PushEvidenceRecorder
	Clock        func() time.Time
	PollInterval time.Duration
	// Tick is an optional test scheduler. Production leaves it nil and Run owns
	// a bounded ticker derived from PollInterval.
	Tick <-chan time.Time
	// Owners and Policy apply a service's notification level to its pushes
	// (w3/m271): the service's notificationsToSend, else the workspace policy,
	// drops a push the level does not send before any member's push policy is
	// evaluated. Owners nil leaves the level out of push entirely; Policy nil
	// treats every service as following the workspace.
	Owners OwnerPolicyLookup
	Policy ServiceNotificationPolicy
	// Sessions ends a browser's alerts once its session was revoked
	// (settleBrowserSession). Nil (BEX_KRATOS_ADMIN_URL unset) asks nothing, and only
	// a sign-out in the browser itself ends them.
	Sessions BrowserSessions

	// cursor is this worker's cached position in the composed feed, loaded once
	// and advanced by every committed page (store.FeedCursor).
	cursor          store.FeedCursor
	lastSweep       time.Time
	lastSessionPass time.Time
	// agentSessions and automationPauses are the workspace-keyed projections'
	// positions (terminal sessions by EndedAt, platform pauses by paused_at).
	agentSessions    projectionCursor
	automationPauses projectionCursor
}

// projectionCursor is a workspace-keyed projection's position: the newest
// occurrence instant already projected to push, and the source keys sitting
// at exactly that instant. Projected rows stay in the 6h scan window, so
// without it every tick (2s) re-fans-out and re-enqueues the same rows for six
// hours — ~10k redundant write transactions per row, each a batch of INSERTs
// that only ON CONFLICT DO NOTHING saves from being duplicates.
//
// The boundary set is what makes the skip exact rather than merely cheap: a
// bare timestamp forces a choice between re-projecting the newest instant
// forever (no saving) and skipping not-newer rows (losing one that commits
// after this tick's read but shares that instant). Naming the keys already
// projected at the boundary rules out both. It holds one entry in the ordinary
// case — only rows sharing the exact newest timestamp.
type projectionCursor struct {
	at       time.Time
	boundary map[string]bool
}

// since is the scan's lower bound: the window start, or the cursor when it is
// newer (rows at the cursor instant are re-read for the boundary check).
func (c projectionCursor) since(windowStart time.Time) time.Time {
	if c.at.After(windowStart) {
		return c.at
	}
	return windowStart
}

// projectionPass is one tick over a projection's rows in occurrence order.
type projectionPass struct {
	prev, next projectionCursor
}

func (c projectionCursor) pass() *projectionPass {
	return &projectionPass{prev: c, next: projectionCursor{at: c.at, boundary: map[string]bool{}}}
}

// observe records a row and reports whether it is new to the projection:
// anything strictly older than the cursor, and the keys recorded at the cursor
// instant itself, were already projected.
func (p *projectionPass) observe(at time.Time, key string) bool {
	if at.After(p.next.at) {
		p.next = projectionCursor{at: at, boundary: map[string]bool{}}
	}
	if at.Equal(p.next.at) {
		p.next.boundary[key] = true
	}
	return !at.Before(p.prev.at) && !(at.Equal(p.prev.at) && p.prev.boundary[key])
}

// commitProjection enqueues a pass's batch and only then advances its cursor,
// so a failed enqueue is retried. It passes the CURRENT feed watermark: the
// monotonic guard makes the cursor UPDATE a no-op while the notification
// inserts commit (deduped by source_event_key).
func (w *PushWorker) commitProjection(ctx context.Context, batch []store.PushNotificationBatchItem, cursor *projectionCursor, pass *projectionPass) error {
	if len(batch) > 0 {
		watermarkAt, watermarkKey := w.cursor.Position()
		if err := w.Store.EnqueuePushNotifications(ctx, batch, watermarkAt, watermarkKey); err != nil {
			return err
		}
	}
	*cursor = pass.next
	return nil
}

func (w *PushWorker) pollInterval() time.Duration {
	interval := w.PollInterval
	if interval == 0 {
		return pushDefaultPollInterval
	}
	if interval < pushMinimumPollInterval {
		return pushMinimumPollInterval
	}
	if interval > pushMaximumPollInterval {
		return pushMaximumPollInterval
	}
	return interval
}

// Run polls until cancellation. Delivery errors are deliberately swallowed:
// rows remain durable/retryable and the next tick resumes. Provider details
// are already redacted before they reach this boundary.
func (w *PushWorker) Run(ctx context.Context) {
	const name = "notifications: push worker"
	if w.Tick != nil {
		core.PollTicks(ctx, name, w.Tick, w.RunOnce)
		return
	}
	core.Poll(ctx, name, w.pollInterval(), w.RunOnce)
}

func (w *PushWorker) now() time.Time {
	if w.Clock != nil {
		return w.Clock()
	}
	return time.Now()
}

// RunOnce projects first and sends second, so no provider call can occur until
// logical notifications, device deliveries, and the feed cursor are committed.
//
// The rest of the pass runs even when a projection failed: the failing feed
// page keeps its cursor, so nothing is lost, and what is sent was committed by
// an earlier pass (w21/m336).
func (w *PushWorker) RunOnce(ctx context.Context) error {
	if w.Store == nil {
		return errors.New("push worker store is required")
	}
	members, err := w.Store.ListPushRecipients(ctx)
	if err != nil {
		return fmt.Errorf("list push recipients: %w", err)
	}
	var eventsErr, sessionsErr, pausesErr error
	if len(members) > 0 {
		// Built once per tick: both dispatchers evaluate the SAME recipients, and
		// the build recompiles every member's stored policy (and evidences the
		// invalid ones), so doing it per dispatcher doubled that work and
		// double-counted the invalid-policy metric.
		byTenant, tenants := w.buildPushRecipients(ctx, members)
		if err := w.dispatch(ctx, byTenant, tenants); err != nil {
			eventsErr = fmt.Errorf("project push events: %w", err)
		}
		if err := w.dispatchAgentSessions(ctx, byTenant); err != nil {
			sessionsErr = fmt.Errorf("project agent-session push events: %w", err)
		}
		if err := w.dispatchAutomationPauses(ctx, byTenant); err != nil {
			pausesErr = fmt.Errorf("project automation pause push events: %w", err)
		}
	}
	if w.Sender == nil && w.Receipts == nil {
		w.Metrics.SetEnabled(false)
		return errors.Join(eventsErr, sessionsErr, pausesErr, w.sweep(ctx))
	}
	w.Metrics.SetEnabled(true)
	var sendErr error
	if w.Sender != nil {
		sendErr = w.send(ctx)
	}
	err = errors.Join(eventsErr, sessionsErr, pausesErr, sendErr, w.checkReceipts(ctx), w.checkBrowserSessions(ctx), w.sweep(ctx))
	if stats, statsErr := w.Store.PushDeliveryStats(ctx); statsErr == nil {
		w.Metrics.SetQueue(stats)
	}
	return err
}

type pushRecipient struct {
	subject  string
	role     DeliveryWorkspaceRole
	joinedAt time.Time
	policy   DeliveryPolicy
	devices  []store.PushRecipient
}

// agentPushWindow bounds the terminal-agent-session scan: a session that goes
// terminal is pushed within this window; re-scanning within it is idempotent via
// the notification's source_event_key ON CONFLICT.
const agentPushWindow = 6 * time.Hour

// buildPushRecipients groups the members' rows into per-tenant, per-subject
// recipients with a validated role + policy — the shared input both the feed
// dispatch and the agent-session dispatch evaluate against. Expo devices and
// web-push browsers are the same recipient after Evaluate; there is no second
// policy model. Invalid role/policy rows are dropped (and evidenced) and never
// delivered.
func (w *PushWorker) buildPushRecipients(ctx context.Context, members []store.PushRecipient) (map[string]map[string]*pushRecipient, []string) {
	byTenant := make(map[string]map[string]*pushRecipient)
	invalidRecipients := make(map[string]bool)
	for _, member := range members {
		recipientKey := member.TenantID + "\x00" + member.Subject
		if invalidRecipients[recipientKey] {
			continue
		}
		bySubject := byTenant[member.TenantID]
		if bySubject == nil {
			bySubject = make(map[string]*pushRecipient)
			byTenant[member.TenantID] = bySubject
		}
		recipient := bySubject[member.Subject]
		if recipient == nil {
			// A recipient whose stored role or policy no longer parses is dropped
			// rather than delivered to under a guessed policy.
			markInvalid := func(code string) {
				invalidRecipients[recipientKey] = true
				delete(bySubject, member.Subject)
				w.evidence(ctx, "policy", "invalid", code)
				w.Metrics.Operation("policy", "invalid")
			}
			role, ok := deliveryWorkspaceRole(member.Role)
			if !ok {
				markInvalid("invalid_role")
				continue
			}
			policy, err := storedPushDeliveryPolicy(member.PushPolicy)
			if err != nil {
				markInvalid("invalid_policy")
				continue
			}
			recipient = &pushRecipient{subject: member.Subject, role: role, joinedAt: member.JoinedAt, policy: policy}
			bySubject[member.Subject] = recipient
		}
		if member.DeviceID != "" && w.Sender != nil {
			recipient.devices = append(recipient.devices, member)
		}
	}
	tenants := make([]string, 0, len(byTenant))
	for tenantID, recipients := range byTenant {
		if len(recipients) == 0 {
			continue
		}
		tenants = append(tenants, tenantID)
	}
	sort.Strings(tenants)
	return byTenant, tenants
}

// projectedPush is the channel-agnostic content of one push, produced by each
// source's projector (projectPushEvent for the app feed, projectAgentSessionPush
// for terminal agent sessions) and consumed by fanOutPush.
type projectedPush struct {
	event   string
	title   string
	body    string
	urgency string
}

// newProjectedPush is the only way a projection names its push, so its urgency
// is always pushEventUrgency's — the value the settings read publishes.
func newProjectedPush(event DeliveryEvent, title, body string) projectedPush {
	return projectedPush{event: string(event), title: title, body: body, urgency: string(pushEventUrgency[event])}
}

// pushEventUrgency is the urgency each selectable push event is delivered at.
// The projections read it through newProjectedPush and pushEventUrgencies
// publishes it, so the settings panel can mark a selection that the effective
// minimum urgency drops (w4/m231). agent_needs_decision has no producer
// (unsentPushEvents); its row is the agent family's.
var pushEventUrgency = map[DeliveryEvent]DeliveryUrgency{
	DeliveryEventDeployStarted:         DeliveryUrgencyRoutine,
	DeliveryEventDeploySucceeded:       DeliveryUrgencyRoutine,
	DeliveryEventDeployFailed:          DeliveryUrgencyImportant,
	DeliveryEventServerFailed:          DeliveryUrgencyCritical,
	DeliveryEventServerAvailable:       DeliveryUrgencyImportant,
	DeliveryEventServiceSuspended:      DeliveryUrgencyRoutine,
	DeliveryEventServiceResumed:        DeliveryUrgencyRoutine,
	DeliveryEventCronFailed:            DeliveryUrgencyImportant,
	DeliveryEventAgentNeedsDecision:    DeliveryUrgencyImportant,
	DeliveryEventAgentPRReady:          DeliveryUrgencyImportant,
	DeliveryEventAgentFailed:           DeliveryUrgencyImportant,
	DeliveryEventAgentAutomationPaused: DeliveryUrgencyImportant,
	DeliveryEventPostgresUnavailable:   DeliveryUrgencyCritical,
	DeliveryEventPostgresAvailable:     DeliveryUrgencyImportant,
	DeliveryEventKeyValueUnhealthy:     DeliveryUrgencyCritical,
	DeliveryEventKeyValueAvailable:     DeliveryUrgencyImportant,
	DeliveryEventPostgresBackupFailed:  DeliveryUrgencyImportant,
	DeliveryEventPostgresRestoreFailed: DeliveryUrgencyImportant,
	DeliveryEventPostgresUpgradeFailed: DeliveryUrgencyImportant,
}

// unsentPushEvents are the selectable events no producer emits:
// agent_needs_decision stays reserved, because cloud agent sessions never
// pause for a person (.pm/DO_NOT_DO.md #APPROVAL-MODE). The panel labels
// them rather than hiding them, so a saved selection is kept (w4/349).
var unsentPushEvents = map[DeliveryEvent]bool{DeliveryEventAgentNeedsDecision: true}

// PushEventUrgencyView is one selectable push event, the urgency it is
// delivered at, and whether anything sends it yet.
type PushEventUrgencyView struct {
	Event   DeliveryEvent   `json:"event"`
	Urgency DeliveryUrgency `json:"urgency"`
	Sent    bool            `json:"sent"`
}

// pushEventUrgencies is pushEventUrgency in the settings' event order, the
// list REST GET /v1/notification-settings/push/event-urgencies and GraphQL
// pushEventUrgencies serve.
var pushEventUrgencies = func() []PushEventUrgencyView {
	out := make([]PushEventUrgencyView, 0, len(orderedDeliveryEvents))
	for _, event := range orderedDeliveryEvents {
		out = append(out, PushEventUrgencyView{Event: event, Urgency: pushEventUrgency[event], Sent: !unsentPushEvents[event]})
	}
	return out
}()

// pushTarget is the per-event half of a fan-out: everything that differs
// between the app-keyed feed dispatch and the workspace-keyed agent-session
// projection. The recipient evaluation and device filtering around it are
// identical, which is what fanOutPush shares.
type pushTarget struct {
	workspaceID string
	sourceKey   string
	// serviceID scopes the policy evaluation to one service; empty for agent
	// sessions, which have no App (w11/m6 t005).
	serviceID    string
	resourceKind string
	resourceID   string
	deepLink     string
	occurredAt   time.Time
	projected    projectedPush
}

// fanOutPush evaluates one event against every recipient in its workspace and
// appends the resulting batch items. A recipient contributes nothing when the
// event occurred before they joined the workspace or when their policy drops it.
// Otherwise they get the inbox row, with a delivery for each device registered
// before the event occurred — a device may not receive pushes for what happened
// before it existed. Without such a device the row stands alone.
func fanOutPush(
	batch []store.PushNotificationBatchItem,
	evaluator DeliveryPolicyEvaluator,
	recipients map[string]*pushRecipient,
	target pushTarget,
) ([]store.PushNotificationBatchItem, error) {
	for _, recipient := range recipients {
		if target.occurredAt.Before(recipient.joinedAt) {
			continue
		}
		// Destination eligibility is derived from the event INSIDE the shared
		// fan-out (ADR087, w6/m137) so no dispatcher — current or future — can
		// forget it: an agent event never reaches a viewer/billing recipient,
		// however their preferences are set. Roles come from the current
		// membership join, never from the event.
		decision, err := evaluator.Evaluate(recipient.policy, DeliveryInput{
			Channel: DeliveryChannelPush, Event: DeliveryEvent(target.projected.event),
			Urgency: DeliveryUrgency(target.projected.urgency), WorkspaceID: target.workspaceID,
			EventWorkspaceID: target.workspaceID, Subject: recipient.subject,
			WorkspaceRole: recipient.role, ServiceID: target.serviceID,
			EligibleRoles: destinationEligibleRoles(DeliveryEvent(target.projected.event)),
		})
		if err != nil {
			return nil, fmt.Errorf("evaluate stored push policy: %w", err)
		}
		if decision.Disposition == DeliveryDrop {
			continue
		}
		if decision.Disposition != DeliverySend && decision.Disposition != DeliveryDefer {
			return nil, fmt.Errorf("evaluate stored push policy: unknown disposition %q", decision.Disposition)
		}
		deviceIDs := make([]string, 0, len(recipient.devices))
		for _, device := range recipient.devices {
			if !target.occurredAt.Before(device.CreatedAt) {
				deviceIDs = append(deviceIDs, device.DeviceID)
			}
		}
		notification := store.PushNotification{
			TenantID: target.workspaceID, Subject: recipient.subject,
			SourceEventKey: target.sourceKey,
			EventID:        ids.Derive(ids.Event, target.workspaceID, recipient.subject, target.sourceKey),
			EventType:      target.projected.event, Title: target.projected.title, Body: target.projected.body,
			Urgency: target.projected.urgency, ResourceKind: target.resourceKind, ResourceID: target.resourceID,
			DeepLink: target.deepLink, OccurredAt: target.occurredAt, DeliverAt: decision.DeliverAt,
		}
		if err := store.ValidatePushNotification(notification); err != nil {
			// A single bad projection is quarantined by omission. The caller still
			// commits the feed watermark, so it cannot poison every tenant's push
			// worker; the source event remains available in its authoritative store.
			log.Printf("push: dropping invalid projected notification source=%q subject=%q: %v", target.sourceKey, recipient.subject, err)
			continue
		}
		batch = append(batch, store.PushNotificationBatchItem{
			Notification: notification,
			DeviceIDs:    deviceIDs,
		})
	}
	return batch, nil
}

// projectAgentSessionPush maps a terminal agent session to its push. A completed
// session that opened a draft PR is "PR ready"; a completed one without a PR and
// a failed one surface as a failure needing attention. Lock-screen text stays
// GENERIC (ADR087, w6/m137): no repository name, PR number, prompt, or log
// excerpt — an OS-rendered notification can neither be recalled nor
// access-checked at display time, so the authorized detail is fetched only
// after opening the deep link. The closed routing envelope carries the
// session id; nothing else identifies the work.
func projectAgentSessionPush(s store.AgentSession) (projectedPush, bool) {
	switch s.Phase {
	case "completed":
		if s.PRURL != "" {
			return newProjectedPush(DeliveryEventAgentPRReady, "Draft PR ready", "An agent session opened a draft pull request."), true
		}
		return newProjectedPush(DeliveryEventAgentFailed, "Agent session ended", "An agent session ended without a pull request."), true
	case "failed":
		return newProjectedPush(DeliveryEventAgentFailed, "Agent session failed", "An agent session failed."), true
	default:
		return projectedPush{}, false
	}
}

// dispatchAgentSessions is the agent-terminal projection (w11/m6 t005) alongside
// the app-keyed feed dispatch: agent sessions are workspace-keyed with no App,
// so they can't ride the webhook-events feed. It scans recent terminal sessions,
// evaluates the SAME recipients/policy, and enqueues a session-deep-linked push
// deduped by (session, phase). It never advances the feed watermark.
func (w *PushWorker) dispatchAgentSessions(ctx context.Context, byTenant map[string]map[string]*pushRecipient) error {
	if !w.cursor.Loaded() {
		return nil // the feed dispatch anchors the watermark first
	}
	if len(byTenant) == 0 {
		return nil
	}
	sessions, err := w.Store.ListTerminalAgentSessionsForPush(ctx, w.agentSessions.since(w.now().Add(-agentPushWindow)))
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		return nil
	}
	decisionTime := w.now()
	evaluator := DeliveryPolicyEvaluator{Now: func() time.Time { return decisionTime }}
	batch := make([]store.PushNotificationBatchItem, 0)
	pass := w.agentSessions.pass()
	for _, session := range sessions {
		recipients, ok := byTenant[session.WorkspaceID]
		if !ok {
			continue
		}
		sourceKey := "agent:" + session.ID + ":" + session.Phase
		if !pass.observe(session.EndedAt, sourceKey) {
			continue
		}
		projected, ok := projectAgentSessionPush(session.AgentSession)
		if !ok {
			continue
		}
		batch, err = fanOutPush(batch, evaluator, recipients, pushTarget{
			workspaceID:  session.WorkspaceID,
			sourceKey:    sourceKey,
			resourceKind: resourceKindAgentSession, resourceID: session.ID,
			deepLink: "/sessions/" + session.ID, occurredAt: session.EndedAt, projected: projected,
		})
		if err != nil {
			return err
		}
	}
	return w.commitProjection(ctx, batch, &w.agentSessions, pass)
}

// projectAutomationPausePush is the push for a platform auto-pause. Like the
// agent-session pushes its lock-screen text stays generic (ADR087): no
// automation name or reason, which the deep link shows after sign-in.
func projectAutomationPausePush() projectedPush {
	return newProjectedPush(DeliveryEventAgentAutomationPaused, "Automation paused",
		"An agent automation was paused and will not run until it is resumed.")
}

// dispatchAutomationPauses projects a platform auto-pause of an agent
// automation (w9/m343, ADR101 D7) to its creator alone: the automation runs as
// that member, so the pause is theirs to resolve. Deduped by (automation,
// paused_at).
func (w *PushWorker) dispatchAutomationPauses(ctx context.Context, byTenant map[string]map[string]*pushRecipient) error {
	if !w.cursor.Loaded() || len(byTenant) == 0 {
		return nil
	}
	paused, err := w.Store.ListPausedAutomationsForPush(ctx, w.automationPauses.since(w.now().Add(-agentPushWindow)))
	if err != nil || len(paused) == 0 {
		return err
	}
	decisionTime := w.now()
	evaluator := DeliveryPolicyEvaluator{Now: func() time.Time { return decisionTime }}
	batch := make([]store.PushNotificationBatchItem, 0)
	pass := w.automationPauses.pass()
	for _, a := range paused {
		recipients, ok := byTenant[a.WorkspaceID]
		if a.PausedAt == nil || !ok {
			continue
		}
		pausedAt := *a.PausedAt
		sourceKey := "automation:" + a.ID + ":paused:" + strconv.FormatInt(pausedAt.UnixMicro(), 10)
		if !pass.observe(pausedAt, sourceKey) {
			continue
		}
		creator, ok := recipients[a.CreatedBy]
		if !ok {
			continue
		}
		batch, err = fanOutPush(batch, evaluator, map[string]*pushRecipient{a.CreatedBy: creator}, pushTarget{
			workspaceID: a.WorkspaceID, sourceKey: sourceKey,
			resourceKind: resourceKindAgentAutomation, resourceID: a.ID,
			deepLink: "/automations/" + a.ID, occurredAt: pausedAt,
			projected: projectAutomationPausePush(),
		})
		if err != nil {
			return err
		}
	}
	return w.commitProjection(ctx, batch, &w.automationPauses, pass)
}

func (w *PushWorker) dispatch(ctx context.Context, byTenant map[string]map[string]*pushRecipient, tenants []string) error {
	until := w.now().Add(-pushDispatchLag)
	if err := w.cursor.Load(ctx, w.Store.EnsurePushWatermark, until); err != nil {
		return err
	}

	if len(tenants) == 0 {
		return nil
	}

	return store.TailFeed(ctx, &w.cursor, store.FeedPass[store.PushNotificationBatchItem]{
		Until: until,
		// The cursor can stand still for long (a server that had no worker, or no
		// recipient). What the inbox would no longer hold is not written.
		Floor: until.Add(-pushRetention),
		// No verbs => the feed's audit arms drop out entirely, which is what push
		// wants: projectPushEvent handles deploy and fact sources only.
		Verbs:   []string{},
		Tenants: tenants,
		Limit:   pushDispatchBatch,
		Park:    pushParkInterval,
		List:    w.Store.ListWebhookEvents,
		Commit:  w.Store.EnqueuePushNotifications,
		Project: func(ctx context.Context, rows []store.WebhookEventRow) ([]store.PushNotificationBatchItem, error) {
			return w.fanOutPage(ctx, rows, byTenant)
		},
	})
}

// fanOutPage turns one page of the feed into queue rows: each row is resolved to
// its service, projected onto the push vocabulary, and evaluated against every
// recipient's policy. One decision time is read per page so a policy window
// (quiet hours) cannot shift underneath a single page's evaluations.
func (w *PushWorker) fanOutPage(ctx context.Context, rows []store.WebhookEventRow, byTenant map[string]map[string]*pushRecipient) ([]store.PushNotificationBatchItem, error) {
	batch := make([]store.PushNotificationBatchItem, 0)
	decisionTime := w.now()
	evaluator := DeliveryPolicyEvaluator{Now: func() time.Time { return decisionTime }}
	levels := pushLevels{worker: w, owners: ownerPolicyCache{lookup: w.Owners}, services: map[string]string{}}
	reasons, err := w.failureReasons(ctx, rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		// The feed query already carries the app id and the fact status, so
		// neither costs a per-row round trip. It also means an app deleted
		// between the read and a resolve can no longer poison the whole pass.
		serviceID := row.AppID
		factStatus := ""
		if row.Source == store.EventSourceFact && row.FactType == string(store.EventFactCronRunEnded) {
			factStatus = row.Status
		}
		projected, ok := projectPushEvent(row, serviceID, factStatus)
		if !ok {
			continue
		}
		if reason := reasons[row.Key]; reason != "" {
			projected.body += " " + reason
		}
		target := pushTarget{
			workspaceID: row.TenantID, sourceKey: row.Key, serviceID: serviceID,
			resourceKind: "service", resourceID: serviceID,
			deepLink: "/services/" + serviceID, occurredAt: row.At, projected: projected,
		}
		if route, ok := datastorePushRouteFor(DeliveryEvent(projected.event)); ok {
			// A datastore fact has no App: the feed carries the datastore's own
			// dpg-/red- id in ServiceID, and there is nothing for a service
			// override (keyed by srv- id) to match, so the policy is evaluated
			// workspace-wide.
			target.serviceID = ""
			target.resourceKind, target.resourceID = route.kind, row.ServiceID
			target.deepLink = route.deepLinkPrefix + row.ServiceID
		} else {
			sent, levelErr := levels.admits(ctx, row.TenantID, serviceID, DeliveryEvent(projected.event))
			if levelErr != nil {
				return nil, levelErr
			}
			if !sent {
				continue
			}
		}
		batch, err = fanOutPush(batch, evaluator, byTenant[row.TenantID], target)
		if err != nil {
			return nil, err
		}
	}
	return batch, nil
}

// failureReasons reads, by feed key, why each instance on the page that was
// evicted (w10/m780) or whose process exited (w3-routine/289) failed, which its
// push names after saying so. A page with neither reads nothing.
func (w *PushWorker) failureReasons(ctx context.Context, rows []store.WebhookEventRow) (map[string]string, error) {
	var failed []store.WebhookEventRow
	for _, row := range rows {
		if row.Source == store.EventSourceFact && (store.IsEvictionFact(row.Key) || store.IsExitFailure(row)) {
			failed = append(failed, row)
		}
	}
	if len(failed) == 0 {
		return nil, nil
	}
	return w.Store.AlertFactMessages(ctx, failed)
}

// pushLevels applies each service's notification level to one feed page,
// reading each service's override and each workspace's policy once.
type pushLevels struct {
	worker   *PushWorker
	owners   ownerPolicyCache
	services map[string]string
}

// admits reports whether the service's level (its override, else the
// workspace policy) sends a push of event. The workspace's emailEnabled does
// not apply: it names the email destination only.
func (l *pushLevels) admits(ctx context.Context, tenantID, serviceID string, event DeliveryEvent) (bool, error) {
	if l.worker.Owners == nil {
		return true, nil
	}
	key := tenantID + "/" + serviceID
	service, ok := l.services[key]
	if !ok && l.worker.Policy != nil {
		var err error
		if service, err = l.worker.Policy(ctx, tenantID, serviceID); err != nil {
			return false, fmt.Errorf("resolve notification policy for %s: %w", serviceID, err)
		}
		l.services[key] = service
	}
	owner, err := l.owners.get(ctx, tenantID)
	if err != nil {
		return false, err
	}
	level, _ := effectiveLevel(service, owner)
	return levelAdmits(level, pushEventLevel(event)), nil
}

// pushEventLevel is a service push's Render tier: a failed deploy, an
// unavailable service, a failed cron run and a suspension (a crash-loop
// suspension is a failure on Render) are failures; a deploy starting or going
// live, a recovery and a resume are sent only at "all".
func pushEventLevel(event DeliveryEvent) notifyLevel {
	switch event {
	case DeliveryEventDeployFailed, DeliveryEventServerFailed, DeliveryEventCronFailed, DeliveryEventServiceSuspended:
		return levelFailure
	}
	return levelAll
}

func storedPushDeliveryPolicy(raw json.RawMessage) (DeliveryPolicy, error) {
	view := clonePushSettings(defaultPushSettings)
	if len(raw) != 0 {
		view = PushSettingsView{}
		if err := json.Unmarshal(raw, &view); err != nil {
			return DeliveryPolicy{}, fmt.Errorf("decode stored push policy")
		}
		upgradeStoredPushPolicy(&view)
	}
	normalized, err := normalizePushSettings(view)
	if err != nil {
		return DeliveryPolicy{}, fmt.Errorf("normalize stored push policy: %w", err)
	}
	policy, err := normalized.deliveryPolicy()
	if err != nil {
		return DeliveryPolicy{}, fmt.Errorf("compile stored push policy: %w", err)
	}
	return policy, nil
}

func deliveryWorkspaceRole(role string) (DeliveryWorkspaceRole, bool) {
	switch role {
	case string(DeliveryRoleViewer):
		return DeliveryRoleViewer, true
	case string(DeliveryRoleContributor):
		return DeliveryRoleContributor, true
	case string(DeliveryRoleDeveloper):
		return DeliveryRoleDeveloper, true
	case string(DeliveryRoleAdmin):
		return DeliveryRoleAdmin, true
	case string(DeliveryRoleBilling):
		return DeliveryRoleBilling, true
	default:
		return "", false
	}
}

func projectPushEvent(row store.WebhookEventRow, serviceID, factStatus string) (projectedPush, bool) {
	serviceName := row.ServiceName
	if serviceName == "" {
		serviceName = serviceID
	}
	switch row.Source {
	case store.EventSourceDeploy:
		if row.Phase == store.EventPhaseStarted {
			return newProjectedPush(DeliveryEventDeployStarted, "Deploy started", serviceName+" deploy started."), true
		}
		if row.Phase != store.EventPhaseEnded {
			return projectedPush{}, false
		}
		switch row.Status {
		case store.DeployLive:
			return newProjectedPush(DeliveryEventDeploySucceeded, "Deploy succeeded", serviceName+" is live."), true
		case store.DeployBuildFailed, store.DeployPreDeployFailed, store.DeployUpdateFailed:
			return newProjectedPush(DeliveryEventDeployFailed, "Deploy failed", serviceName+" deploy failed."), true
		default:
			return projectedPush{}, false
		}
	case store.EventSourceFact:
		switch row.FactType {
		case string(store.EventFactServerFailed):
			// An evicted instance says so (w10/m780); fanOutPage adds why.
			if store.IsEvictionFact(row.Key) {
				return newProjectedPush(DeliveryEventServerFailed, "Service unavailable", serviceName+" lost an instance to an eviction."), true
			}
			// The platform restarted one instance for its failing health
			// check (w5/m816); the service itself may still be serving.
			if store.IsHealthCheckRestartFact(row.Key) {
				return newProjectedPush(DeliveryEventServerFailed, "Service unavailable", serviceName+" restarted an instance that failed its health check."), true
			}
			if row.ReasonCode == store.EventReasonDiskRestoreFailed {
				return newProjectedPush(DeliveryEventServerFailed, "Service unavailable", serviceName+" is stopped because restoring its disk failed."), true
			}
			return newProjectedPush(DeliveryEventServerFailed, "Service unavailable", serviceName+" is unavailable."), true
		// A node failure is the same outage to the owner, so it shares the
		// server_failed push category (and its saved preference); the copy
		// says the machine, not the app, went away (w5/m142).
		case string(store.EventFactServerHardwareFailure):
			return newProjectedPush(DeliveryEventServerFailed, "Service unavailable", serviceName+" lost an instance to a hardware failure."), true
		case string(store.EventFactServerAvailable):
			return newProjectedPush(DeliveryEventServerAvailable, "Service recovered", serviceName+" recovered."), true
		case string(store.EventFactServiceSuspended):
			return newProjectedPush(DeliveryEventServiceSuspended, "Service suspended", serviceName+" was suspended."), true
		case string(store.EventFactServiceResumed):
			return newProjectedPush(DeliveryEventServiceResumed, "Service resumed", serviceName+" resumed."), true
		// service_hibernated / service_woken are deliberately absent (w6/m47):
		// a free-tier service sleeping and waking on its idle timeout is the
		// designed behavior, not news, and pushing it would page the owner on
		// every idle cycle. Splitting them out of the suspended/resumed pair is
		// precisely what makes the two pushes above trustworthy — they now fire
		// only for a real, user-initiated suspend or resume. Both remain visible
		// in the Events feed and subscribable as webhooks.

		// A cron run's failure is cron_job_run_ended (w7/m66). This used to read
		// job_run_ended, the retired one-off jobs surface, so a real cron failure
		// never pushed while a one-off job's did, titled "Cron job failed" (w2/m252).
		case string(store.EventFactCronRunEnded):
			if factStatus != store.EventStatusFailed {
				return projectedPush{}, false
			}
			if row.ReasonCode == store.EventReasonEvicted {
				return newProjectedPush(DeliveryEventCronFailed, "Cron job failed", serviceName+" cron run was evicted."), true
			}
			return newProjectedPush(DeliveryEventCronFailed, "Cron job failed", serviceName+" cron job failed."), true

		// The successful backup/restore/upgrade facts and
		// postgres_upgrade_started are deliberately absent: a nightly backup
		// that worked is bookkeeping, not a page. They stay in the Events feed
		// and remain subscribable as webhooks. Unlike
		// service_hibernated/service_woken, though, the facts below are never
		// excluded — an unreachable datastore is real downtime.
		case string(store.DatastoreFactPostgresUnavailable):
			return newProjectedPush(DeliveryEventPostgresUnavailable, "Database unavailable", serviceName+" is unavailable."), true
		case string(store.DatastoreFactPostgresAvailable):
			return newProjectedPush(DeliveryEventPostgresAvailable, "Database recovered", serviceName+" recovered."), true
		case string(store.DatastoreFactKeyValueUnhealthy):
			return newProjectedPush(DeliveryEventKeyValueUnhealthy, "Key Value unhealthy", serviceName+" is unhealthy."), true
		case string(store.DatastoreFactKeyValueAvailable):
			return newProjectedPush(DeliveryEventKeyValueAvailable, "Key Value recovered", serviceName+" recovered."), true
		// One "backup failed" push category covers every way a database's
		// backups can fail (w5/m141): a failed export, a failed nightly
		// checkpoint, and WAL no longer archiving, so a saved preference keeps
		// covering the nightly failure it covered before the rename.
		case string(store.DatastoreFactPostgresBackupFailed):
			return newProjectedPush(DeliveryEventPostgresBackupFailed, "Export failed", serviceName+" export failed."), true
		case string(store.DatastoreFactPostgresPITRCheckpointFailed):
			return newProjectedPush(DeliveryEventPostgresBackupFailed, "Backup failed", serviceName+" backup failed."), true
		case string(store.DatastoreFactPostgresWALArchiveFailed):
			return newProjectedPush(DeliveryEventPostgresBackupFailed, "Backups failing", serviceName+" stopped archiving WAL; point-in-time recovery is not advancing."), true
		case string(store.DatastoreFactPostgresRestoreFailed):
			return newProjectedPush(DeliveryEventPostgresRestoreFailed, "Restore failed", serviceName+" restore failed."), true
		case string(store.DatastoreFactPostgresUpgradeFailed):
			return newProjectedPush(DeliveryEventPostgresUpgradeFailed, "Upgrade failed", serviceName+" major version upgrade failed."), true
		}
	}
	return projectedPush{}, false
}

// datastorePushRouteFor is the notifications-side half of store's
// pushEventRules: which resource a datastore push names and where its deep
// link points. Keeping the two in step is what lets a projection be admitted
// by ValidatePushNotification instead of quarantined at enqueue.
type datastorePushRoute struct{ kind, deepLinkPrefix string }

func datastorePushRouteFor(event DeliveryEvent) (datastorePushRoute, bool) {
	switch event {
	case DeliveryEventPostgresUnavailable, DeliveryEventPostgresAvailable,
		DeliveryEventPostgresBackupFailed, DeliveryEventPostgresRestoreFailed,
		DeliveryEventPostgresUpgradeFailed:
		return datastorePushRoute{kind: "database", deepLinkPrefix: "/databases/"}, true
	case DeliveryEventKeyValueUnhealthy, DeliveryEventKeyValueAvailable:
		return datastorePushRoute{kind: "keyValue", deepLinkPrefix: "/key-values/"}, true
	default:
		return datastorePushRoute{}, false
	}
}

func (w *PushWorker) send(ctx context.Context) error {
	now := w.now()
	deliveries, err := w.Store.ClaimDuePushDeliveries(ctx, now, now.Add(pushClaimLease), pushSendBatch)
	if err != nil {
		return err
	}
	asks := func(d store.DuePushDelivery) bool { return w.Sessions != nil && d.BrowserSession.ID != "" }
	var sessions []store.WebPushSession
	for _, delivery := range deliveries {
		if asks(delivery) {
			sessions = append(sessions, delivery.BrowserSession)
		}
	}
	// Asked once for the batch. Only its browsers wait for the answer, and
	// they hold no send slot meanwhile.
	settled := sync.OnceValues(func() (map[string]bool, error) { return w.settleBrowserSessions(ctx, sessions) })
	failures := make(chan error, len(deliveries)*2)
	sem := make(chan struct{}, pushSendConcurrency)
	var wg sync.WaitGroup
	for _, delivery := range deliveries {
		delivery := delivery
		wg.Add(1)
		go func() {
			defer wg.Done()
			if asks(delivery) {
				revoked, _ := settled()
				if send, err := w.sessionAllows(ctx, delivery, revoked); !send {
					failures <- err
					return
				}
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			for _, err := range w.sendDelivery(ctx, delivery) {
				if err != nil {
					failures <- err
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	var joined []error
	for err := range failures {
		joined = append(joined, err)
	}
	_, askErr := settled()
	return errors.Join(append(joined, askErr)...)
}

func (w *PushWorker) sendDelivery(ctx context.Context, delivery store.DuePushDelivery) []error {
	if !pushSenderSupports(w.Sender, delivery.Provider) {
		_, _ = w.Store.ReleasePushDelivery(ctx, delivery, w.now())
		return nil
	}
	// Send-time destination re-check (destination_policy.go): the claim query
	// joined the recipient's CURRENT role (MemberRole; "" = membership gone),
	// so a row enqueued or deferred before a downgrade drops here without a
	// send. An unreachable membership store fails the claim itself — nothing
	// is sent, never widened.
	if eligible := destinationEligibleRoles(DeliveryEvent(delivery.EventType)); eligible != nil {
		role, ok := deliveryWorkspaceRole(delivery.MemberRole)
		if !ok || !roleEligible(role, eligible) {
			if _, err := w.Store.CompletePushDelivery(ctx, delivery, w.now()); err != nil {
				return []error{err}
			}
			w.evidence(ctx, "send", "dropped", string(DeliveryReasonRoleIneligible))
			w.Metrics.Operation("send", "dropped")
			return nil
		}
	}
	ticketID, sendErr := w.Sender.Send(ctx, PushSendRequest{
		Provider: delivery.Provider, Platform: delivery.Platform, Token: delivery.Token,
		P256dh: delivery.P256dh, Auth: delivery.Auth,
		Title: delivery.Title, Body: delivery.Body, Urgency: delivery.Urgency,
		Data: PushEnvelopeData{
			Schema: pushSchema, NotificationID: delivery.EventID,
			Event: delivery.EventType, Route: delivery.DeepLink,
			Subject: delivery.Subject, WorkspaceID: delivery.TenantID, SessionID: delivery.SessionID,
		},
	})
	if sendErr != nil {
		return []error{w.recordSendFailure(ctx, delivery, sendErr), ErrPushSenderFailed}
	}
	acceptedAt := w.now()
	if delivery.Provider == pushtransport.ProviderWebPush {
		completed, completeErr := w.Store.CompletePushDelivery(ctx, delivery, acceptedAt)
		if completeErr != nil {
			return []error{completeErr}
		}
		var failures []error
		if !completed {
			failures = append(failures, errors.New("push delivery lease changed before completion"))
		}
		w.Metrics.Operation("send", "accepted")
		w.Metrics.Transport("webpush", "delivered")
		w.Metrics.Succeeded(acceptedAt)
		return failures
	}
	accepted, acceptErr := w.Store.AcceptPushDelivery(ctx, delivery, ticketID, acceptedAt, acceptedAt.Add(pushReceiptDelay))
	if acceptErr != nil {
		return []error{acceptErr}
	}
	var failures []error
	if !accepted {
		failures = append(failures, errors.New("push delivery lease changed before acceptance"))
	}
	w.Metrics.Operation("send", "accepted")
	w.Metrics.Transport("expo", "accepted")
	w.Metrics.Succeeded(acceptedAt)
	return failures
}

// sessionAllows reports whether a browser's delivery may be sent, by what
// settleBrowserSessions answered for its batch. When nothing is known of its
// session, the delivery goes back to wait. A revoked session's was closed with
// the browser's others, unless the browser has signed in again since the claim:
// that one is claimed again after its lease.
func (w *PushWorker) sessionAllows(ctx context.Context, delivery store.DuePushDelivery, revoked map[string]bool) (bool, error) {
	ended, known := revoked[delivery.BrowserSession.ID]
	if known {
		return !ended, nil
	}
	_, err := w.Store.ReleasePushDelivery(ctx, delivery, w.now().Add(pushSessionRetryDelay))
	w.Metrics.Operation("send", "deferred")
	return false, err
}

// settleBrowserSessions settles each of sessions once and returns, by id, whether it
// was revoked. It stops at the first failure, since Kratos would likely fail
// the rest too: a session missing from the answer is one nothing is known of,
// whose browser stays registered and is sent nothing.
func (w *PushWorker) settleBrowserSessions(ctx context.Context, sessions []store.WebPushSession) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, pushSessionAskTimeout)
	defer cancel()
	revoked := make(map[string]bool, len(sessions))
	for _, session := range sessions {
		if _, done := revoked[session.ID]; done {
			continue
		}
		ended, err := w.settleBrowserSession(ctx, session)
		if err != nil {
			return revoked, err
		}
		revoked[session.ID] = ended
	}
	return revoked, nil
}

// settleBrowserSession asks Kratos whether the session a browser registered under was
// revoked, and if so revokes every registration made under it. A session that
// only expired leaves them on: its person did not end it. The two are told
// apart by the expiry, still ahead for a revoked session, so the answer can
// only be had until then, and checkBrowserSessions asks between sends.
func (w *PushWorker) settleBrowserSession(ctx context.Context, session store.WebPushSession) (revoked bool, err error) {
	active, expiresAt, err := w.Sessions.BrowserSession(ctx, session.ID)
	if errors.Is(err, core.ErrNotFound) {
		// Deleted: while it was live if the expiry Kratos last gave is ahead.
		active, expiresAt = false, session.ExpiresAt
	} else if err != nil {
		return false, fmt.Errorf("read a browser's session: %w", err)
	}
	now := w.now()
	if !active && expiresAt.After(now) {
		browsers, err := w.Store.RevokeWebPushSession(ctx, session.ID)
		if err != nil {
			return false, err
		}
		if browsers > 0 {
			w.evidence(ctx, "prune", "session_revoked", "")
			w.Metrics.Operation("prune", "session_revoked")
		}
		return true, nil
	}
	if expiresAt.Equal(session.ExpiresAt) && expiresAt.After(now) {
		return false, nil
	}
	return false, w.Store.RecordWebPushSession(ctx, store.WebPushSession{ID: session.ID, ExpiresAt: expiresAt}, now)
}

// checkBrowserSessions settles the sessions of browsers that had nothing to send,
// within the bounds above. Those a failure left unsettled are asked about again
// after pushSessionAskInterval.
func (w *PushWorker) checkBrowserSessions(ctx context.Context) error {
	now := w.now()
	if w.Sessions == nil || !w.lastSessionPass.IsZero() && now.Sub(w.lastSessionPass) < pushSessionPassInterval {
		return nil
	}
	sessions, err := w.Store.ClaimWebPushSessions(ctx, now, now.Add(-pushSessionAskInterval), pushSessionPassBatch)
	if err != nil {
		return err
	}
	w.lastSessionPass = now
	_, err = w.settleBrowserSessions(ctx, sessions)
	return err
}

func pushRetryDelay(attempt int) time.Duration {
	d := 30 * time.Second
	for i := 1; i < attempt && d < time.Hour; i++ {
		d *= 2
	}
	if d > time.Hour {
		return time.Hour
	}
	return d
}
func boundedRetryAfter(v, fallback time.Duration) time.Duration {
	if v <= 0 {
		return fallback
	}
	if v > time.Hour {
		return time.Hour
	}
	return v
}

// classifyPushError maps the provider errors that mean "this destination is
// permanently unusable" onto their metric code, whether the delivery is
// terminal, and whether the subscription should be pruned. An unrecognized
// error returns an empty code so each caller applies its own transient default
// — the send path additionally distinguishes rate-limited from transient.
func classifyPushError(err error) (code string, terminal, prune bool) {
	var invalid *pushtransport.InvalidTokenError
	var payload *pushtransport.PayloadError
	var permanent *pushtransport.PermanentError
	switch {
	case errors.As(err, &invalid):
		return "invalid_token", true, true
	case errors.As(err, &payload):
		return "payload", true, false
	case errors.As(err, &permanent):
		return "permanent", true, false
	}
	return "", false, false
}

// prune revokes the exact destination behind a delivery that a provider has
// declared permanently unusable, and records the evidence + metric once.
func (w *PushWorker) prune(ctx context.Context, d store.DuePushDelivery, code string) {
	_, _ = w.Store.RevokeExactPushSubscription(ctx, d)
	w.evidence(ctx, "prune", "invalid_token", code)
	w.Metrics.Operation("prune", "invalid_token")
}

func (w *PushWorker) recordSendFailure(ctx context.Context, d store.DuePushDelivery, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		_, releaseErr := w.Store.ReleasePushDelivery(ctx, d, w.now())
		return releaseErr
	}
	delay := pushRetryDelay(d.AttemptCount + 1)
	code, terminal, prune := classifyPushError(err)
	if code == "" {
		code = "transient"
		var limited *pushtransport.RateLimitedError
		var transient *pushtransport.TransientError
		switch {
		case errors.As(err, &limited):
			code = "rate_limited"
			delay = boundedRetryAfter(limited.RetryAfter, delay)
		case errors.As(err, &transient):
			code = "transient"
		}
	}
	if d.AttemptCount+1 >= pushMaxAttempts {
		terminal = true
	}
	now := w.now()
	_, storeErr := w.Store.RecordPushSendFailure(ctx, d, code, now, now.Add(delay), terminal)
	if prune {
		w.prune(ctx, d, code)
	}
	result := "retry"
	if terminal {
		result = "terminal"
		w.evidence(ctx, "send", result, code)
	}
	w.Metrics.Operation("send", result)
	return storeErr
}

func (w *PushWorker) checkReceipts(ctx context.Context) error {
	if w.Receipts == nil {
		return nil
	}
	now := w.now()
	due, err := w.Store.ClaimDuePushReceipts(ctx, now, now.Add(pushClaimLease), pushSendBatch)
	if err != nil {
		return err
	}
	if len(due) == 0 {
		return nil
	}
	ids := make([]string, 0, len(due))
	for _, d := range due {
		ids = append(ids, d.ProviderTicketID)
	}
	receipts, checkErr := w.Receipts.CheckReceipts(ctx, ids)
	var failures []error
	if errors.Is(checkErr, context.Canceled) || errors.Is(checkErr, context.DeadlineExceeded) {
		// The bounded claim lease recovers these receipt rows. Avoid converting
		// cancellation into a provider failure or ambiguous outcome.
		return checkErr
	}
	for _, d := range due {
		ambiguous := d.AcceptedAt != nil && !now.Before(d.AcceptedAt.Add(pushReceiptWindow))
		// A receipt we could not resolve this pass is rescheduled, metered as
		// "ambiguous" once its acceptance window has closed and the outcome can
		// no longer be settled, and as a plain retry until then.
		reschedule := func(code, outcome string) {
			_, e := w.Store.RecordPushReceipt(ctx, d, code, now, now.Add(pushReceiptDelay), false, false, ambiguous)
			failures = append(failures, e)
			if ambiguous {
				outcome = "ambiguous"
			}
			w.Metrics.Operation("receipt", outcome)
		}
		if checkErr != nil {
			reschedule("receipt_transient", "retry")
			continue
		}
		r, found := receipts[d.ProviderTicketID]
		if !found {
			reschedule("receipt_pending", "pending")
			continue
		}
		if r.Err == nil {
			_, e := w.Store.RecordPushReceipt(ctx, d, "", now, now, true, false, false)
			failures = append(failures, e)
			w.Metrics.Operation("receipt", "delivered")
			w.Metrics.Succeeded(now)
			continue
		}
		code, failed, prune := classifyPushError(r.Err)
		if code == "" {
			code = "receipt_transient"
		}
		_, e := w.Store.RecordPushReceipt(ctx, d, code, now, now.Add(pushReceiptDelay), false, failed, !failed && ambiguous)
		failures = append(failures, e)
		result := "retry"
		if failed {
			result = "failed"
		} else if ambiguous {
			result = "ambiguous"
		}
		w.Metrics.Operation("receipt", result)
		if prune {
			w.prune(ctx, d, code)
		}
	}
	return errors.Join(failures...)
}

func (w *PushWorker) sweep(ctx context.Context) error {
	now := w.now()
	if !w.lastSweep.IsZero() && now.Sub(w.lastSweep) < pushSweepInterval {
		return nil
	}
	_, err := w.Store.SweepPushRetention(ctx, now.Add(-pushRetention), now.Add(-pushRetention))
	if err == nil {
		w.lastSweep = now
		w.Metrics.Operation("sweep", "success")
	}
	return err
}
func (w *PushWorker) evidence(ctx context.Context, op, result, code string) {
	if w.Evidence != nil {
		w.Evidence.RecordPushEvidence(ctx, PushEvidence{Operation: op, Result: result, ErrorCode: code})
	}
}

func pushSenderSupports(sender PushSender, provider string) bool {
	type supporter interface{ Supports(string) bool }
	if s, ok := sender.(supporter); ok {
		return s.Supports(provider)
	}
	return provider == pushtransport.ProviderExpo
}

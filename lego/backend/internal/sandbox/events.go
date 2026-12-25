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

package sandbox

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A sandbox's event timeline (w1/m658), as Render's sandbox details drawer
// reads it through `sandboxEvents`: its lifecycle transitions, the commands
// and file transfers run in it, and the snapshots taken of it, newest first.
// docs/render-artifacts/sandbox-groups.md § The dashboard records Render's
// shape and what bex can report.

// LifecycleStore keeps each sandbox's lifecycle events; *store.PGStore
// implements it.
type LifecycleStore interface {
	RecordSandboxLifecycleEvent(ctx context.Context, e store.SandboxLifecycleEvent) error
	SandboxLifecycleEvents(ctx context.Context, workspaceID, sandboxID string) ([]store.SandboxLifecycleEvent, error)
	SandboxLatestLifecycleEvents(ctx context.Context, workspaceID, sandboxID string) ([]store.SandboxLifecycleEvent, error)
	SandboxStartEvents(ctx context.Context, workspaceID string, sandboxIDs []string) ([]store.SandboxLifecycleEvent, error)
	ExpireSandboxLifecycleEvents(ctx context.Context, now time.Time) error
}

// Render's SandboxLifecycleEventType.
const (
	LifecycleCreated    = "CREATED"
	LifecycleReady      = "READY"
	LifecycleSuspending = "SUSPENDING"
	LifecycleSuspended  = "SUSPENDED"
	LifecycleResuming   = "RESUMING"
	LifecycleTerminated = "TERMINATED"
	LifecycleErrored    = "ERRORED"
)

// phaseLifecycle is the event a lifecycle verb records when the provider
// accepts it. Suspension and resume complete when the new phase is observed.
var phaseLifecycle = map[Status]string{
	StatusSuspended:  LifecycleSuspending,
	StatusResuming:   LifecycleResuming,
	StatusTerminated: LifecycleTerminated,
}

// lifecycleLabels are the English labels Render's events carry. The dashboard
// words each type itself, in the reader's language.
var lifecycleLabels = map[string]string{
	LifecycleCreated:    "Created",
	LifecycleReady:      "Ready",
	LifecycleSuspending: "Suspending",
	LifecycleSuspended:  "Suspended",
	LifecycleResuming:   "Resuming",
	LifecycleTerminated: "Terminated",
	LifecycleErrored:    "Errored",
}

// Render's lifecycle triggers: what made a transition (Render's bundle of
// 2026-12-24, docs/render-artifacts/sandbox-groups.md § Lifecycle events).
// bex records neither GROUP_SUSPENDED nor WORKSPACE_SUSPENDED.
const (
	// TriggerManual is a transition a caller asked for: a create or an
	// explicit suspend, resume or terminate.
	TriggerManual = "MANUAL"
	// TriggerConnection is a resume a command, a file transfer or a request
	// to a public URL started.
	TriggerConnection  = "CONNECTION"
	TriggerIdleTimeout = "IDLE_TIMEOUT"
	TriggerSystem      = "SYSTEM"
)

// Render's lifecycle sources: the surface the request that made a transition
// came through.
const (
	SourceSDK       = "SDK"
	SourceCLI       = "CLI"
	SourceAPI       = "API"
	SourceDashboard = "DASHBOARD"
	// SourceSSH is a native SSH login's (`ssh <sandbox-id>@ssh.bex.co`,
	// w8-routine/m991): Render's drawer reads "Requested via SSH".
	SourceSSH = "SSH"
)

// lifecycleCause is what made a transition (Render's trigger) and the
// surface of the request that made it (Render's source), "" when no request
// did.
type lifecycleCause struct {
	trigger, source string
}

var (
	systemCause = lifecycleCause{trigger: TriggerSystem}
	idleCause   = lifecycleCause{trigger: TriggerIdleTimeout}
)

// requested reports whether a caller's request made the transition, so the
// event is attributed to the caller.
func (c lifecycleCause) requested() bool {
	return c.trigger == TriggerManual || c.trigger == TriggerConnection
}

// sdkUserAgents are the User-Agent prefixes of Render's SDKs.
var sdkUserAgents = []string{"render-sdk", "render-python", "render-typescript", "renderinc-sdk"}

// lifecycleSource is the surface the request in ctx came through
// (core.ProductSurface), as Render's sources name it: an MCP call is API's
// (SDK's by its user agent), and a request bex does not class among them (a
// Blueprint, an automation, a public URL) has none. A native SSH login comes
// over the gateway's internal resolve verb, which no product surface classes,
// as the owner of the key it authenticated with (core.MethodSSH): it is
// SSH's. A web shell's ticket (core.MethodShell) has none: the mint's own
// request (createSandboxShellSession) resumed its sandbox, through its
// surface.
func lifecycleSource(ctx context.Context) string {
	if identity, ok := core.IdentityFrom(ctx); ok && identity.Method == core.MethodSSH {
		return SourceSSH
	}
	switch core.ProductSurface(ctx) {
	case core.SurfaceDashboard:
		return SourceDashboard
	case core.SurfaceCLI:
		return SourceCLI
	case core.SurfaceAPI, core.SurfaceMCP:
		if origin, ok := core.RequestOriginFrom(ctx); ok {
			agent := strings.ToLower(origin.UserAgent)
			if slices.ContainsFunc(sdkUserAgents, func(p string) bool { return strings.HasPrefix(agent, p) }) {
				return SourceSDK
			}
		}
		return SourceAPI
	default:
		return ""
	}
}

// manualCause is the cause of a transition the request in ctx asked for:
// MANUAL through its source, or SYSTEM when no request with a source made it
// (a sweep, or a create a Blueprint or an automation started).
func manualCause(ctx context.Context) lifecycleCause {
	if source := lifecycleSource(ctx); source != "" {
		return lifecycleCause{trigger: TriggerManual, source: source}
	}
	return systemCause
}

// legacySurfaceTriggers are the surfaces bex recorded as an event's trigger
// until w8-routine/m992 moved them to its source.
var legacySurfaceTriggers = []string{SourceSDK, SourceCLI, SourceAPI, SourceDashboard}

// storedCause is a stored event's trigger and source. An event written before
// w8-routine/m992, or by a replica that still runs that code until a roll
// ends, kept its request's surface as its trigger and has no source: it reads
// as MANUAL through that surface, whatever its lifecycle type. The timeline
// and Sandbox.trigger both read an event's cause here.
func storedCause(e store.SandboxLifecycleEvent) lifecycleCause {
	if e.Source == "" && slices.Contains(legacySurfaceTriggers, e.Trigger) {
		return lifecycleCause{trigger: TriggerManual, source: e.Trigger}
	}
	return lifecycleCause{trigger: e.Trigger, source: e.Source}
}

// lifecycleEventWriteTimeout bounds an event write, which never fails the verb.
const lifecycleEventWriteTimeout = 5 * time.Second

// recordLifecycle records one transition of a sandbox, now. Best effort, like
// the record writes: a failed write only leaves the event out of the timeline.
func (s *Service) recordLifecycle(ctx context.Context, ws, sandboxID, lifecycleType string, cause lifecycleCause) {
	s.recordLifecycleAt(ctx, ws, sandboxID, lifecycleType, cause, s.Now())
}

// recordLifecycleAt records one transition at a time. A transition a caller's
// request made is attributed to the caller, except a READY, which only
// completes one.
func (s *Service) recordLifecycleAt(ctx context.Context, ws, sandboxID, lifecycleType string, cause lifecycleCause, at time.Time) {
	if s.Lifecycle == nil {
		return
	}
	e := store.SandboxLifecycleEvent{WorkspaceID: ws, SandboxID: sandboxID, LifecycleType: lifecycleType, Trigger: cause.trigger, Source: cause.source, At: at}
	if lifecycleType != LifecycleReady && cause.requested() {
		s.attributeLifecycle(ctx, &e)
	}
	s.writeLifecycle(ctx, e)
}

// recordCreated records a created sandbox's created event, with who started
// it, and its ready event when it already runs. A create that answers before
// its sandbox runs records ready when it settles (settleCreated).
func (s *Service) recordCreated(ctx context.Context, ws string, box Sandbox) {
	if s.Lifecycle == nil {
		return
	}
	cause := manualCause(ctx)
	created := store.SandboxLifecycleEvent{WorkspaceID: ws, SandboxID: box.ID, LifecycleType: LifecycleCreated, Trigger: cause.trigger, Source: cause.source, At: s.Now()}
	if box.CreatedAt != nil {
		created.At = *box.CreatedAt
	}
	s.attributeLifecycle(ctx, &created)
	s.writeLifecycle(ctx, created)
	if box.Status == StatusRunning {
		s.recordLifecycle(ctx, ws, box.ID, LifecycleReady, cause)
	}
}

func (s *Service) attributeLifecycle(ctx context.Context, e *store.SandboxLifecycleEvent) {
	identity, ok := core.IdentityFrom(ctx)
	if !ok {
		return
	}
	if !identity.IsAPIKey() {
		e.ActorSubject = identity.Subject
		if e.LifecycleType == LifecycleCreated {
			e.UserEmail = identity.Email
		}
		return
	}
	if creator, isKey, _ := s.KeyCreator(ctx); isKey {
		e.ActorSubject, e.APIKeyID = creator, identity.KeyClientID()
	}
}

func (s *Service) writeLifecycle(ctx context.Context, e store.SandboxLifecycleEvent) {
	if s.Lifecycle == nil || e.SandboxID == "" {
		return
	}
	e.At = e.At.UTC()
	if e.ID == "" {
		e.ID = ids.Derive(ids.Event, e.SandboxID, e.LifecycleType, strconv.FormatInt(e.At.UnixNano(), 10))
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lifecycleEventWriteTimeout)
	defer cancel()
	if err := s.Lifecycle.RecordSandboxLifecycleEvent(writeCtx, e); err != nil {
		log.Printf("sandbox: record %s event of %s: %v", e.LifecycleType, e.SandboxID, err)
	}
}

// completionPhase matches a settled provider status with the request that
// starts it. The marks are written before each provider verb.
func completionPhase(raw osSandbox) (requested, completed string, mark *time.Time) {
	switch mapOpenSandboxStatus(raw.Status.State) {
	case StatusRunning:
		return LifecycleResuming, LifecycleReady, metadataTime(raw.Metadata[metadataResumedAt])
	case StatusSuspended:
		return LifecycleSuspending, LifecycleSuspended, metadataTime(raw.Metadata[metadataSuspendedAt])
	default:
		return "", "", nil
	}
}

// settleLifecycle records a transition's completion once across API replicas,
// dated when the provider says the sandbox reached its state. Without such a
// time (an unpatched server answers its creation time, which UnmarshalJSON
// drops), or with one from before the request, it is dated when bex first
// saw completion, which the idle sweep's interval can delay.
func (s *Service) settleLifecycle(ctx context.Context, raw osSandbox, stored []store.SandboxLifecycleEvent) bool {
	requested, completed, mark := completionPhase(raw)
	if mark == nil || len(stored) == 0 || mark.Unix() < stored[0].At.Unix() {
		return false
	}
	// A completed transition and the next requested one can share their
	// timestamp. Look at all events at that instant before pairing.
	i := slices.IndexFunc(stored, func(e store.SandboxLifecycleEvent) bool {
		return e.At.Equal(stored[0].At) && e.LifecycleType == requested
	})
	if i < 0 {
		return false
	}
	start := stored[i]
	id := ids.Derive(ids.Event, start.ID, completed)
	if slices.ContainsFunc(stored, func(e store.SandboxLifecycleEvent) bool { return e.ID == id }) {
		return false
	}
	event := start
	event.ID = id
	event.LifecycleType = completed
	event.TransitionStartedAt = &start.At
	event.Resumed = requested == LifecycleResuming
	event.At = s.Now()
	// Kubernetes dates conditions to the second, so a transition that
	// completed within its request's second can read just before it.
	if at := raw.transitionAt(); at != nil && at.Unix() >= start.At.Unix() && at.Before(event.At) {
		event.At = *at
	}
	if event.At.Before(start.At) {
		event.At = start.At
	}
	s.writeLifecycle(ctx, event)
	return true
}

func (s *Service) observeLifecycle(ctx context.Context, ws string, raw osSandbox) {
	if s.Lifecycle == nil || !idleTracked(raw) {
		return
	}
	if _, _, mark := completionPhase(raw); mark == nil {
		return
	}
	stored, err := s.Lifecycle.SandboxLatestLifecycleEvents(ctx, ws, canonicalID(raw))
	if err == nil {
		s.settleLifecycle(ctx, raw, stored)
	}
}

// Render's SandboxEventOutcome.
const (
	OutcomeSuccess    = "SUCCESS"
	OutcomeError      = "ERROR"
	OutcomeInProgress = "IN_PROGRESS"
)

// Event kinds, Render's three SandboxEvent implementations.
const (
	EventKindLifecycle = "lifecycle"
	EventKindExecution = "execution"
	EventKindSnapshot  = "snapshot"
)

// Event is one entry of a sandbox's timeline. Kind says which of the
// kind-specific parts is set.
type Event struct {
	Kind      string
	ID        string
	Timestamp time.Time
	Outcome   string
	Label     string
	// Lifecycle events.
	LifecycleType   string
	Trigger         string
	Source          string
	UserEmail       string
	User            *core.UserRef
	APIKeyID        string
	CreationSource  string
	DurationSeconds *float64
	Resumed         bool
	// Execution and snapshot events.
	Execution *Execution
	Snapshot  *Snapshot
}

// EventPage is one page of a timeline, newest first.
type EventPage struct {
	HasMore bool
	Events  []Event
}

// Render's default and largest page of events.
const (
	defaultEventPage = 50
	maxEventPage     = 100
)

// newestEventFirst orders a timeline as Render's drawer does: newest first,
// and by id, descending, between events of the same instant.
func newestEventFirst(a, b Event) int {
	if c := b.Timestamp.Compare(a.Timestamp); c != 0 {
		return c
	}
	return strings.Compare(b.ID, a.ID)
}

// beforeCursor reports whether e comes after the cursor (before, beforeID)
// in timeline order, so belongs to the page that follows it.
func beforeCursor(e Event, before *time.Time, beforeID string) bool {
	if before == nil {
		return true
	}
	if c := e.Timestamp.Compare(*before); c != 0 {
		return c < 0
	}
	return beforeID != "" && e.ID < beforeID
}

// ListEvents is a sandbox's timeline, newest first, one page after the
// cursor: the events older than before, or as old with a smaller id than
// beforeID. A sandbox of another workspace is not found.
func (s *Service) ListEvents(ctx context.Context, sandboxID string, before *time.Time, beforeID string, limit int) (EventPage, error) {
	ctx, box, live, err := s.eventsTargetAs(ctx, sandboxID)
	if err != nil {
		return EventPage{}, err
	}
	return s.listEventsFetched(ctx, box, live, before, beforeID, limit)
}

// eventsTargetAs resolves a sandbox for its timeline under the
// sandbox.ListEvents verb.
func (s *Service) eventsTargetAs(ctx context.Context, sandboxID string) (context.Context, Sandbox, *osSandbox, error) {
	ctx, err := s.scopeSandbox(ctx, "", sandboxID)
	if err != nil {
		return ctx, Sandbox{}, nil, err
	}
	box, live, err := s.getLiveAs(ctx, sandboxID, "sandbox.ListEvents")
	return ctx, box, live, err
}

// listEventsFetched is ListEvents past its sandbox resolution: the GraphQL
// adapter resolves first (naming the sandbox.ListEvents verb) so a denied
// caller reads the refusal, never the `before` argument's 400.
func (s *Service) listEventsFetched(ctx context.Context, box Sandbox, live *osSandbox, before *time.Time, beforeID string, limit int) (EventPage, error) {
	ws := s.WorkspaceOrDefault(ctx)
	if s.Executions != nil {
		// As a history read does (w1/228): a command whose stream ended
		// without its exit reads as the registry has it, not as stored.
		s.closeStaleExecutions(ctx, historyTarget{workspace: ws, sandboxID: box.ID, live: live})
	}
	if limit <= 0 {
		limit = defaultEventPage
	}
	limit = min(limit, maxEventPage)
	events, err := s.lifecycleEvents(ctx, ws, box, live)
	if err != nil {
		return EventPage{}, err
	}
	executions, err := s.executionEvents(ctx, ws, box.ID, before, limit+1)
	if err != nil {
		return EventPage{}, err
	}
	snapshots, err := s.snapshotEvents(ctx, ws, box)
	if err != nil {
		return EventPage{}, err
	}
	events = slices.Concat(events, executions, snapshots)
	events = slices.DeleteFunc(events, func(e Event) bool { return !beforeCursor(e, before, beforeID) })
	slices.SortFunc(events, newestEventFirst)
	page := EventPage{HasMore: len(events) > limit}
	page.Events = events[:min(limit, len(events))]
	s.resolveLifecyclePeople(ctx, page.Events)
	return page, nil
}

// resolveLifecyclePeople fills in who caused each event. A scoped API key without
// View workspace members, or whose grant cannot be read, gets no user, userEmail
// or apiKeyId (w1/m874).
func (s *Service) resolveLifecyclePeople(ctx context.Context, events []Event) {
	if !slices.ContainsFunc(events, func(e Event) bool {
		return e.User != nil || e.UserEmail != "" || e.APIKeyID != ""
	}) {
		return
	}
	granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceMembers)
	if err != nil || !granted {
		for i := range events {
			events[i].User, events[i].UserEmail, events[i].APIKeyID = nil, "", ""
		}
		return
	}
	var refs []*core.UserRef
	for i := range events {
		if events[i].User != nil {
			refs = append(refs, events[i].User)
		}
	}
	if len(refs) == 0 {
		return
	}
	core.ResolveUserRefs(ctx, s.Emails, s.UserIDs, refs)
	for i := range events {
		e := &events[i]
		if e.User != nil && (e.User.Email == "" || ids.UserStorageID(e.User.ID) == e.User.ID) {
			e.User = nil
		}
	}
}

// lifecycleEvents are the sandbox's recorded transitions, with its creation
// and its end read from the sandbox itself when no event records them (a
// sandbox created before events were, or ended by a sweep).
func (s *Service) lifecycleEvents(ctx context.Context, ws string, box Sandbox, live *osSandbox) ([]Event, error) {
	var stored []store.SandboxLifecycleEvent
	if s.Lifecycle != nil {
		var err error
		if stored, err = s.Lifecycle.SandboxLifecycleEvents(ctx, ws, box.ID); err != nil {
			return nil, err
		}
		if live != nil && idleTracked(*live) && s.settleLifecycle(ctx, *live, stored) {
			// Read the committed timestamp even if a concurrent observer won.
			if settled, err := s.Lifecycle.SandboxLifecycleEvents(ctx, ws, box.ID); err == nil {
				stored = settled
			}
		}
	}
	var createdAt *time.Time
	var hasTerminated bool
	for _, e := range stored {
		switch e.LifecycleType {
		case LifecycleCreated:
			if createdAt == nil || e.At.Before(*createdAt) {
				at := e.At
				createdAt = &at
			}
		case LifecycleTerminated:
			hasTerminated = true
		}
	}
	if createdAt == nil && box.CreatedAt != nil {
		createdAt = box.CreatedAt
		stored = append(stored, store.SandboxLifecycleEvent{SandboxID: box.ID, LifecycleType: LifecycleCreated, At: *createdAt})
	}
	if box.Status == StatusTerminated && box.TerminatedAt != nil && !hasTerminated {
		stored = append(stored, store.SandboxLifecycleEvent{SandboxID: box.ID, LifecycleType: LifecycleTerminated, Trigger: TriggerSystem, At: *box.TerminatedAt})
	}
	out := make([]Event, 0, len(stored))
	for _, e := range stored {
		id := cmp.Or(e.ID, ids.Derive(ids.Event, box.ID, e.LifecycleType))
		cause := storedCause(e)
		event := Event{
			Kind: EventKindLifecycle, ID: id, Timestamp: e.At.UTC(), Outcome: OutcomeSuccess,
			Label: lifecycleLabels[e.LifecycleType], LifecycleType: e.LifecycleType, Trigger: cause.trigger, Source: cause.source,
			UserEmail: e.UserEmail, APIKeyID: e.APIKeyID,
		}
		if e.ActorSubject != "" {
			event.User = &core.UserRef{ID: e.ActorSubject}
		}
		if e.LifecycleType == LifecycleCreated {
			event.CreationSource = box.Image
		}
		if e.Resumed {
			event.Resumed, event.Label = true, "Resumed"
		}
		startedAt := e.TransitionStartedAt
		if startedAt == nil && e.LifecycleType == LifecycleReady && !e.Resumed {
			startedAt = createdAt
		}
		if startedAt != nil && !e.At.Before(*startedAt) {
			seconds := e.At.Sub(*startedAt).Seconds()
			event.DurationSeconds = &seconds
		}
		out = append(out, event)
	}
	return out, nil
}

// executionTimeline is the execution read a timeline page needs;
// *store.PGStore implements it.
type executionTimeline interface {
	SandboxExecutionsUntil(ctx context.Context, workspaceID, sandboxID string, until *time.Time, limit int) ([]store.SandboxExecution, error)
}

// executionEvents are the newest executions that started at or before
// before, enough to fill a page.
func (s *Service) executionEvents(ctx context.Context, ws, sandboxID string, before *time.Time, limit int) ([]Event, error) {
	timeline, ok := s.Executions.(executionTimeline)
	if !ok {
		return nil, nil
	}
	// The cursor's own instant may hold events already shown, so read past it.
	rows, err := timeline.SandboxExecutionsUntil(ctx, ws, sandboxID, before, limit+maxEventPage)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		ex := Execution{ID: r.ID, SandboxID: r.SandboxID, Type: r.Type, Operation: r.Operation, Command: r.Command, StartedAt: r.StartedAt, StoppedAt: r.StoppedAt, ExitCode: r.ExitCode}
		out = append(out, Event{Kind: EventKindExecution, ID: r.ID, Timestamp: r.StartedAt.UTC(), Outcome: executionOutcome(ex), Label: executionLabel(ex), Execution: &ex})
	}
	return out, nil
}

// executionOutcome is a command's outcome: its exit code once it has one, in
// progress until it stops, and an error for a command stopped with none (its
// sandbox ended under it). A file transfer that stopped succeeded.
func executionOutcome(e Execution) string {
	switch {
	case e.ExitCode != nil && *e.ExitCode == 0:
		return OutcomeSuccess
	case e.ExitCode != nil:
		return OutcomeError
	case e.StoppedAt == nil:
		return OutcomeInProgress
	case e.Type == "runs":
		return OutcomeError
	default:
		return OutcomeSuccess
	}
}

// executionLabel is an execution's English label: its command, or the path a
// transfer moved.
func executionLabel(e Execution) string {
	if e.Command != "" {
		return e.Command
	}
	return e.Operation
}

// snapshotEvents are the snapshots taken of the sandbox that are still kept.
func (s *Service) snapshotEvents(ctx context.Context, ws string, box Sandbox) ([]Event, error) {
	if s.Snapshots == nil || s.Snapshots.Store == nil || box.SandboxGroupID == "" {
		return nil, nil
	}
	rows, err := s.Snapshots.Store.SandboxSnapshots(ctx, ws, box.SandboxGroupID, "", nil, s.Now())
	if err != nil {
		return nil, store.MapError(err)
	}
	var out []Event
	for _, row := range rows {
		if row.SourceSandboxID != box.ID {
			continue
		}
		snap := snapshotView(row)
		out = append(out, Event{Kind: EventKindSnapshot, ID: snap.ID, Timestamp: snap.RequestedAt.UTC(), Outcome: snapshotOutcome(snap.Status), Label: "Snapshot", Snapshot: &snap})
	}
	return out, nil
}

func snapshotOutcome(status string) string {
	switch status {
	case store.SandboxSnapshotAvailable:
		return OutcomeSuccess
	case store.SandboxSnapshotFailed:
		return OutcomeError
	default:
		return OutcomeInProgress
	}
}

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
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A Blueprint sync's own page (w3/m678, docs/render-artifacts/blueprint-pages.md
// § A sync's page): every sync records the commit message and the actions it
// planned, the dashboard reads one sync with its actions, their states and its
// errors, and every sync link bex-api emits opens that page.

// blueprintCommitMessage is sha's message on repo's host, "" when the host
// cannot say: provenance for a sync's card, never a reason to fail the sync,
// as a deploy's commit message is (resolveDeployCommit).
func (s *Service) blueprintCommitMessage(ctx context.Context, tenantID, repo, sha string) string {
	if sha == "" {
		return ""
	}
	return s.resolveDeployCommit(ctx, tenantID, repo, sha).Message
}

// blueprintSyncPlanRecorder is the store seam an admitted sync records its
// planned actions through; *store.PGStore satisfies it.
type blueprintSyncPlanRecorder interface {
	RecordBlueprintSyncPlan(ctx context.Context, runID string, actions json.RawMessage) error
}

// recordBlueprintSyncPlan stores the actions an admitted run planned, before
// it applies them, so its page lists them while it runs and after. A planned
// sync keeps the actions it was approved with. A failure to record is logged,
// not returned: the apply it describes goes on.
func (s *Service) recordBlueprintSyncPlan(ctx context.Context, runID string, actions []BlueprintPlanAction) {
	recorder, ok := s.Blueprints.(blueprintSyncPlanRecorder)
	if !ok || runID == "" {
		return
	}
	if actions == nil {
		actions = []BlueprintPlanAction{}
	}
	raw, err := json.Marshal(actions)
	if err == nil {
		err = recorder.RecordBlueprintSyncPlan(ctx, runID, raw)
	}
	if err != nil {
		log.Printf("blueprint sync %s: recording its planned actions failed: %v", runID, err)
	}
}

// blueprintSyncDashboardURL is the page of sync syncID of Blueprint
// blueprintID, either id in either spelling.
func (s *Service) blueprintSyncDashboardURL(blueprintID, syncID string) string {
	return s.Metadata.BlueprintSyncDashboardURL(ids.BlueprintPublicID(blueprintID), ids.BlueprintSyncPublicID(syncID))
}

// blueprintSyncActionStateRecorder is the store seam an applying sync records
// each planned action's outcome through; *store.PGStore satisfies it.
type blueprintSyncActionStateRecorder interface {
	RecordBlueprintSyncActionStates(ctx context.Context, runID string, states json.RawMessage) error
}

type blueprintSyncActionTrackerKey struct{}

// withBlueprintSyncActionTracker attaches tracker to ctx for deployParsedStack
// and its apply helpers.
func withBlueprintSyncActionTracker(ctx context.Context, tracker *blueprintSyncActionTracker) context.Context {
	if tracker == nil {
		return ctx
	}
	return context.WithValue(ctx, blueprintSyncActionTrackerKey{}, tracker)
}

func blueprintSyncActionTrackerFrom(ctx context.Context) *blueprintSyncActionTracker {
	tracker, _ := ctx.Value(blueprintSyncActionTrackerKey{}).(*blueprintSyncActionTracker)
	return tracker
}

// blueprintSyncActionTracker records each planned action's state as
// deployParsedStack applies it (w3/136): initially "created" (planned),
// "running" while applying, "success" once applied, or "error" with the
// failure reason when applying it fails, leaving unreached actions "created".
type blueprintSyncActionTracker struct {
	recorder blueprintSyncActionStateRecorder
	runID    string
	actions  []BlueprintPlanAction
	states   []BlueprintSyncActionState
	flushed  bool
}

func (s *Service) newBlueprintSyncActionTracker(runID string, actions []BlueprintPlanAction) *blueprintSyncActionTracker {
	if runID == "" || len(actions) == 0 {
		return nil
	}
	recorder, ok := s.Blueprints.(blueprintSyncActionStateRecorder)
	if !ok {
		return nil
	}
	states := make([]BlueprintSyncActionState, len(actions))
	for i := range states {
		states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateCreated}
	}
	return &blueprintSyncActionTracker{
		recorder: recorder,
		runID:    runID,
		actions:  actions,
		states:   states,
	}
}

func (t *blueprintSyncActionTracker) indexOf(kind BlueprintResourceKind, name string) int {
	if t == nil {
		return -1
	}
	for i, a := range t.actions {
		if a.Operation == BlueprintPlanDetach {
			continue
		}
		if a.Kind == kind && a.Name == name {
			return i
		}
	}
	return -1
}

func (t *blueprintSyncActionTracker) indexOfEnvironment(pointer, name string) int {
	if t == nil {
		return -1
	}
	if pointer != "" {
		for i, a := range t.actions {
			if a.Kind == BlueprintResourceEnvironment && a.SourcePath == pointer {
				return i
			}
		}
	}
	return t.indexOf(BlueprintResourceEnvironment, name)
}

func (t *blueprintSyncActionTracker) envGroupMoveOnly(name string) bool {
	i := t.indexOf(BlueprintResourceEnvVarGroup, name)
	if i < 0 {
		return false
	}
	a := t.actions[i]
	return a.Operation == BlueprintPlanUpdate && len(a.ChangedFields) == 1 && a.ChangedFields[0].Path == "environment"
}

func (t *blueprintSyncActionTracker) flush(ctx context.Context) {
	if t == nil {
		return
	}
	raw, err := json.Marshal(t.states)
	if err == nil {
		err = t.recorder.RecordBlueprintSyncActionStates(context.WithoutCancel(ctx), t.runID, raw)
	}
	if err != nil {
		log.Printf("blueprint sync %s: recording action states failed: %v", t.runID, err)
		return
	}
	t.flushed = true
}

func (t *blueprintSyncActionTracker) start(ctx context.Context, kind BlueprintResourceKind, name string) {
	i := t.indexOf(kind, name)
	if i < 0 {
		return
	}
	t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateRunning}
	t.flush(ctx)
}

func (t *blueprintSyncActionTracker) succeed(ctx context.Context, kind BlueprintResourceKind, name string) {
	i := t.indexOf(kind, name)
	if i < 0 {
		return
	}
	t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateSuccess}
	t.flush(ctx)
}

func (t *blueprintSyncActionTracker) fail(ctx context.Context, kind BlueprintResourceKind, name string, err error) {
	if err == nil {
		return
	}
	i := t.indexOf(kind, name)
	if i < 0 {
		return
	}
	t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateError, Message: publicSyncError(err)}
	t.flush(ctx)
}

func (t *blueprintSyncActionTracker) startEnvironments(ctx context.Context) {
	if t == nil {
		return
	}
	changed := false
	for i, a := range t.actions {
		if a.Kind == BlueprintResourceEnvironment {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateRunning}
			changed = true
		}
	}
	if changed {
		t.flush(ctx)
	}
}

// succeedEnvironments marks the environments applied, but for those the sync
// comes back to when all else is written: they are planned until then
// (startHeldEnvironments).
func (t *blueprintSyncActionTracker) succeedEnvironments(ctx context.Context, held []heldControls) {
	if t == nil {
		return
	}
	later := t.heldEnvironments(held)
	changed := false
	for i, a := range t.actions {
		if a.Kind == BlueprintResourceEnvironment {
			state := store.BlueprintSyncStateSuccess
			if later[i] {
				state = store.BlueprintSyncStateCreated
			}
			t.states[i] = BlueprintSyncActionState{State: state}
			changed = true
		}
	}
	if changed {
		t.flush(ctx)
	}
}

// startHeldEnvironments marks the environments in held as being applied. What
// ends the sync ends them too (finish).
func (t *blueprintSyncActionTracker) startHeldEnvironments(ctx context.Context, held []heldControls) {
	if t == nil {
		return
	}
	later := t.heldEnvironments(held)
	for i := range later {
		t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateRunning}
	}
	if len(later) > 0 {
		t.flush(ctx)
	}
}

// heldEnvironments are the actions of the environments in held, by index.
func (t *blueprintSyncActionTracker) heldEnvironments(held []heldControls) map[int]bool {
	indexes := make(map[int]bool, len(held))
	for _, h := range held {
		if i := t.indexOfEnvironment(h.grouping.pointer, h.grouping.environmentName); i >= 0 {
			indexes[i] = true
		}
	}
	return indexes
}

func (t *blueprintSyncActionTracker) failEnvironment(ctx context.Context, pointer, name string, err error) {
	if t == nil || err == nil {
		return
	}
	// Groupings apply in one transaction: any other environment rolls back to
	// planned ("created") while the one that failed carries the reason.
	failedIdx := t.indexOfEnvironment(pointer, name)
	changed := false
	for i, a := range t.actions {
		if a.Kind != BlueprintResourceEnvironment {
			continue
		}
		if i == failedIdx {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateError, Message: publicSyncError(err)}
		} else {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateCreated}
		}
		changed = true
	}
	if changed {
		t.flush(ctx)
	}
}

func (t *blueprintSyncActionTracker) resetEnvironments(ctx context.Context) {
	if t == nil {
		return
	}
	changed := false
	for i, a := range t.actions {
		if a.Kind == BlueprintResourceEnvironment && t.states[i].State == store.BlueprintSyncStateRunning {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateCreated}
			changed = true
		}
	}
	if changed {
		t.flush(ctx)
	}
}

func (t *blueprintSyncActionTracker) finish(ctx context.Context, applyErr error) {
	if t == nil {
		return
	}
	if applyErr == nil {
		for i := range t.states {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateSuccess}
		}
		t.flush(ctx)
		return
	}
	dirty := false
	for i := range t.states {
		if t.states[i].State == store.BlueprintSyncStateRunning {
			t.states[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateError, Message: publicSyncError(applyErr)}
			dirty = true
		}
	}
	if dirty || !t.flushed {
		t.flush(ctx)
	}
}

// BlueprintSyncActionState is one planned action's state and optional failure
// reason, Render's actionStates entry (w3/136). State is "" only for a failed
// sync recorded before per-action outcomes were stored (migration 0357).
type BlueprintSyncActionState struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// BlueprintSyncDetail is one sync as its page draws it, Render's
// iacExecution: the sync, the actions it planned with a state each, its
// errors and, while it waits for approval, the sync:false values approving it
// needs. bex GraphQL only.
type BlueprintSyncDetail struct {
	// The sync's own fields, BlueprintSyncView's, kept flat so the wire-time
	// invariant (gqlutil's TestNoTimeReachesAStringField) resolves each.
	ID            string
	CommitID      string
	CommitMessage string
	State         string
	StartedAt     string
	CompletedAt   *string
	ErrorMessage  *string
	Note          string
	FailureReason string
	// ActionsRecorded is false for a sync recorded before every sync kept its
	// actions (migration 0353), which the page says instead of claiming the
	// sync changed nothing.
	ActionsRecorded bool
	Actions         []BlueprintPlanAction
	ActionStates    []BlueprintSyncActionState
	Errors          []BlueprintNotice
	// Warnings are what the plan of a planned sync warned about, for a reader
	// who may read the file (GetBlueprintSync).
	Warnings              []BlueprintNotice
	RequiredManualEnvVars []ManualEnvVar
	DashboardURL          string
	// Regions are the Render regions the file of a planned sync names, as
	// recorded when it was planned; empty for a sync nobody planned first.
	Regions []string
}

// GetBlueprintSync reads one sync of a Blueprint by id (either spelling),
// authorized as the Blueprint's sync history is. A sync of another Blueprint
// is not found, and so is a planned sync that no longer waits for approval:
// one a newer plan replaced, or one planned BlueprintPlanApprovalWindow ago
// that the sweep has not deleted yet. Render's approve takes the newest
// `created` sync and deletes one not approved within 24 hours, so only the
// plan approve would apply opens with Approve; the Syncs list and approve
// already pass over the others (w34-routine/245).
func (s *Service) GetBlueprintSync(ctx context.Context, bpID, ownerID, syncID string) (BlueprintSyncDetail, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanView, bpID, ownerID)
	if err != nil {
		return BlueprintSyncDetail{}, err
	}
	plans, err := s.blueprintPlans()
	if err != nil {
		return BlueprintSyncDetail{}, err
	}
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, s.resolveTenantID(ctx))
	if err != nil {
		return BlueprintSyncDetail{}, store.MapError(err)
	}
	p, err := s.visibleBlueprintSync(ctx, plans, b.ID, syncID)
	if err != nil {
		return BlueprintSyncDetail{}, err
	}
	detail, err := s.blueprintSyncDetail(b, p)
	s.filterStoredServiceEnv(ctx, detail.Actions)
	// A warning can name a variable, as the file does.
	if len(detail.Warnings) > 0 && !s.canReadManifest(ctx) {
		detail.Warnings = []BlueprintNotice{}
	}
	return detail, err
}

// visibleBlueprintSync is shared with watch admission. It checks the
// scoped Blueprint and the approval window before projecting any actions.
func (s *Service) visibleBlueprintSync(ctx context.Context, plans blueprintPlanStore, bpID, syncID string) (store.PlannedBlueprintSync, error) {
	syncID = strings.TrimSpace(syncID)
	if syncID == "" {
		return store.PlannedBlueprintSync{}, fmt.Errorf("%w: syncId is required", core.ErrBadRequest)
	}
	p, err := plans.BlueprintPlannedSync(ctx, bpID, ids.BlueprintSyncStorageID(syncID))
	if err != nil {
		return store.PlannedBlueprintSync{}, store.MapError(err)
	}
	if p.State == store.BlueprintSyncStateCreated {
		waiting, err := waitingPlan(ctx, plans, bpID, s.Now())
		if err != nil {
			return store.PlannedBlueprintSync{}, err
		}
		if waiting == nil || waiting.ID != p.ID {
			return store.PlannedBlueprintSync{}, core.NotFound("Blueprint sync")
		}
	}
	return p, nil
}

func (s *Service) blueprintSyncDetail(b store.Blueprint, p store.PlannedBlueprintSync) (BlueprintSyncDetail, error) {
	actions, required, err := plannedSyncRecord(b, p)
	if err != nil {
		return BlueprintSyncDetail{}, err
	}
	if actions == nil {
		actions = []BlueprintPlanAction{}
	}
	v := toBlueprintSyncView(p.BlueprintSync)
	d := BlueprintSyncDetail{
		ID: v.ID, CommitID: v.CommitID, CommitMessage: v.CommitMessage, State: v.State,
		StartedAt: v.StartedAt, CompletedAt: v.CompletedAt, ErrorMessage: v.ErrorMessage, Note: v.Note,
		FailureReason:         v.FailureReason,
		ActionsRecorded:       len(p.PlanActions) > 0,
		Actions:               actions,
		ActionStates:          make([]BlueprintSyncActionState, len(actions)),
		RequiredManualEnvVars: required,
		DashboardURL:          s.blueprintSyncDashboardURL(b.ID, p.ID),
		Regions:               p.Regions,
	}
	var recorded []BlueprintSyncActionState
	if len(p.ActionStates) > 0 {
		if err := json.Unmarshal(p.ActionStates, &recorded); err != nil {
			return BlueprintSyncDetail{}, fmt.Errorf("read sync %s's action states: %w", d.ID, err)
		}
	}
	if len(recorded) == len(actions) && len(actions) > 0 {
		d.ActionStates = normalizeBlueprintSyncActionStates(recorded, p.State, p.ErrorMessage)
	} else {
		state := blueprintSyncActionState(p.State)
		for i := range d.ActionStates {
			d.ActionStates[i] = state
		}
	}
	d.Errors, d.Warnings, err = blueprintSyncNotices(p)
	if err != nil {
		return BlueprintSyncDetail{}, fmt.Errorf("read sync %s's notices: %w", d.ID, err)
	}
	return d, nil
}

// normalizeBlueprintSyncActionStates keeps a settled sync's stored per-action
// states consistent with its terminal state (e.g., if a process died mid-action
// leaving an entry "running" before recovery marked the sync "error").
func normalizeBlueprintSyncActionStates(recorded []BlueprintSyncActionState, syncState string, syncErr *string) []BlueprintSyncActionState {
	out := slices.Clone(recorded)
	switch syncState {
	case store.BlueprintSyncStateSuccess:
		for i := range out {
			out[i] = BlueprintSyncActionState{State: store.BlueprintSyncStateSuccess}
		}
	case store.BlueprintSyncStateError:
		for i := range out {
			if out[i].State == store.BlueprintSyncStateRunning {
				out[i].State = store.BlueprintSyncStateError
				if out[i].Message == "" && syncErr != nil {
					out[i].Message = *syncErr
				}
			}
		}
	}
	return out
}

// blueprintSyncActionState is each planned action's state for a sync in
// state: the sync's own while it waits, runs or has succeeded, unknown once
// it failed.
func blueprintSyncActionState(state string) BlueprintSyncActionState {
	switch state {
	case store.BlueprintSyncStateCreated, store.BlueprintSyncStateRunning, store.BlueprintSyncStateSuccess:
		return BlueprintSyncActionState{State: state}
	default:
		return BlueprintSyncActionState{}
	}
}

// blueprintSyncNotices are a sync's errors and warnings as located lists. Its
// errors are its notices of severity error, else the one message a failed sync
// recorded. A warning the sync then failed on (a new worker on Free) is its
// error alone.
func blueprintSyncNotices(p store.PlannedBlueprintSync) (errs, warnings []BlueprintNotice, err error) {
	var notices []BlueprintNotice
	if len(p.Notices) > 0 {
		if err = json.Unmarshal(p.Notices, &notices); err != nil {
			return nil, nil, err
		}
	}
	errs = core.Filter(notices, func(n BlueprintNotice) bool { return n.Severity == "error" })
	warnings = core.Filter(notices, func(n BlueprintNotice) bool {
		return n.Severity == "warning" && !slices.ContainsFunc(errs, func(e BlueprintNotice) bool { return e.Message == n.Message })
	})
	if len(errs) == 0 && p.ErrorMessage != nil && *p.ErrorMessage != "" {
		errs = []BlueprintNotice{{Severity: "error", Message: *p.ErrorMessage}}
	}
	return errs, warnings, nil
}

// waitingBlueprintPlan is the plan of Blueprint bpID (its storage id, in a
// scoped ctx) still waiting for approval, or nil.
func (s *Service) waitingBlueprintPlan(ctx context.Context, bpID string) (*store.BlueprintSync, error) {
	plans, err := s.blueprintPlans()
	if err != nil {
		return nil, err
	}
	p, err := waitingPlan(ctx, plans, bpID, s.Now())
	if err != nil || p == nil {
		return nil, err
	}
	return &p.BlueprintSync, nil
}

// withWaitingPlan places the waiting plan among a first page of syncs, newest
// first, and keeps the page at limit. A plan older than a full page's oldest
// sync is on no page.
func withWaitingPlan(views []BlueprintSyncView, waiting BlueprintSyncView, limit int) []BlueprintSyncView {
	at := slices.IndexFunc(views, func(v BlueprintSyncView) bool {
		return v.StartedAt < waiting.StartedAt || (v.StartedAt == waiting.StartedAt && v.ID < waiting.ID)
	})
	if at < 0 {
		if len(views) >= limit {
			return views
		}
		at = len(views)
	}
	out := slices.Insert(slices.Clone(views), at, waiting)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

var blueprintSyncActionStateGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintSyncActionState",
	Fields: graphql.Fields{
		"state":   gqlutil.StrField(func(a BlueprintSyncActionState) any { return a.State }),
		"message": gqlutil.StrField(func(a BlueprintSyncActionState) any { return a.Message }),
	},
})

// blueprintSyncDetailGQLType is one sync for its dashboard page, Render's
// iacExecution (w3/m678): a BlueprintSync's fields and the page's own.
var blueprintSyncDetailGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintSyncDetail",
	Fields: graphql.Fields{
		"id":            gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.ID }),
		"commitId":      gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.CommitID }),
		"commitMessage": gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.CommitMessage }),
		"state":         gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.State }),
		"startedAt":     gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.StartedAt }),
		"completedAt":   gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.CompletedAt }),
		"errorMessage":  gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.ErrorMessage }),
		"note":          gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.Note }),
		"failureReason": gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.FailureReason }),
		// actionsRecorded is false for a sync recorded before every sync kept
		// its actions.
		"actionsRecorded": gqlutil.BoolField(func(d BlueprintSyncDetail) any { return d.ActionsRecorded }),
		"actions":         gqlutil.Typed(graphql.NewList(blueprintPlanActionGQLType), func(d BlueprintSyncDetail) any { return d.Actions }),
		// actionStates is parallel to actions, as Render's is to its plan's.
		"actionStates": gqlutil.Typed(graphql.NewList(blueprintSyncActionStateGQLType), func(d BlueprintSyncDetail) any { return d.ActionStates }),
		"errors":       gqlutil.Typed(graphql.NewList(blueprintNoticeGQLType), func(d BlueprintSyncDetail) any { return d.Errors }),
		"warnings":     gqlutil.Typed(graphql.NewList(blueprintNoticeGQLType), func(d BlueprintSyncDetail) any { return d.Warnings }),
		"requiredManualEnvVars": gqlutil.Typed(graphql.NewList(manualEnvVarGQLType),
			func(d BlueprintSyncDetail) any { return d.RequiredManualEnvVars }),
		"dashboardUrl": gqlutil.StrField(func(d BlueprintSyncDetail) any { return d.DashboardURL }),
		"regions":      blueprintRegionsField(func(d BlueprintSyncDetail) []string { return d.Regions }),
	},
})

// blueprintSyncGQLQueryFields is the sync page's read, `blueprintSync`.
func (s *Service) blueprintSyncGQLQueryFields() graphql.Fields {
	return graphql.Fields{
		"blueprintSync": &graphql.Field{
			Type: blueprintSyncDetailGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"syncId":  gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetBlueprintSync(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"), p.Args["syncId"].(string))
			},
		},
	}
}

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
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Blueprint onboarding (w2/m256; Render CLI v2.35 `render ea
// blueprints create | plan | approve`): creating a Blueprint plans its first
// sync without applying it, a sync can be re-planned at the branch head, and
// approving applies the newest planned sync — with the values of the
// sync:false env vars it creates. A Blueprint stays `created`, and auto-sync
// does not run, until a sync is approved — or until a plan finds nothing to
// change, which needs no approval (w2/m256 t014).

// Render's planning outcomes.
const (
	PlanningPlanned   = "planned"
	PlanningNoChanges = "no_changes"
	PlanningFailed    = "failed"
)

// blueprintPlanStore is the persistence onboarding needs; *store.PGStore
// satisfies it.
type blueprintPlanStore interface {
	CreatePlannedBlueprint(ctx context.Context, b store.Blueprint) (store.Blueprint, error)
	UndoPlannedBlueprintCreate(ctx context.Context, created store.Blueprint) error
	BlueprintNameTaken(ctx context.Context, tenantID, name, exceptID string) (bool, error)
	InsertPlannedBlueprintSync(ctx context.Context, p store.PlannedBlueprintSync) (store.PlannedBlueprintSync, error)
	LatestBlueprintPlan(ctx context.Context, blueprintID string, now time.Time) (store.PlannedBlueprintSync, error)
	BlueprintPlannedSync(ctx context.Context, blueprintID, syncID string) (store.PlannedBlueprintSync, error)
	SettleNoChangesPlan(ctx context.Context, blueprintID, tenantID, manifest string) (store.Blueprint, error)
}

// RenderBlueprintSource is Render's createBlueprintRequest.source.
type RenderBlueprintSource struct {
	Repo   string  `json:"repo"`
	Branch *string `json:"branch,omitempty"`
	Path   *string `json:"path,omitempty"`
}

// RenderCreateBlueprintRequest is Render's createBlueprintRequest.
type RenderCreateBlueprintRequest struct {
	Name              string                `json:"name"`
	OwnerID           string                `json:"ownerId"`
	Source            RenderBlueprintSource `json:"source"`
	AutoSync          *bool                 `json:"autoSync,omitempty"`
	ExistingResources *string               `json:"existingResources,omitempty"`
	// invalid is GraphQL's branch or path sent blank (blankBlueprintSource),
	// refused once the caller is authorized, as MCP's create_blueprint
	// refuses it (w7/m1092).
	invalid error
}

// BlueprintNotice is Render's planning error or warning.
type BlueprintNotice struct {
	Severity string  `json:"severity"`
	Message  string  `json:"message"`
	Path     *string `json:"path,omitempty"`
	Line     *int    `json:"line,omitempty"`
	Column   *int    `json:"column,omitempty"`
}

// ManualEnvVar names one sync:false value a sync needs; Value is set only on
// an approval's supplied values.
type ManualEnvVar struct {
	ServiceType string  `json:"serviceType"`
	ServiceName string  `json:"serviceName"`
	Key         string  `json:"key"`
	Value       *string `json:"value,omitempty"`
	// LeaveUnset approves without a value on purpose: the variable is not
	// created. Only GraphQL takes it, for the dashboard's form. Render's REST
	// and MCP contracts, which bex serves, need a value on every entry.
	LeaveUnset bool `json:"-"`
}

// BlueprintCommitRef is Render's commitRef.
type BlueprintCommitRef struct {
	ID string `json:"id"`
}

// SyncWithPlan is Render's persisted planning attempt.
type SyncWithPlan struct {
	ID                    string             `json:"id"`
	Commit                BlueprintCommitRef `json:"commit"`
	CommitID              string             `json:"-"`
	RawPlanJSON           *string            `json:"-"`
	State                 string             `json:"state"`
	StartedAt             *time.Time         `json:"startedAt,omitempty"`
	CompletedAt           *time.Time         `json:"completedAt,omitempty"`
	DashboardURL          string             `json:"dashboardUrl"`
	RawPlan               any                `json:"rawPlan"`
	RequiredManualEnvVars []ManualEnvVar     `json:"requiredManualEnvVars"`
	// Actions are rawPlan's actions, typed for bex's own GraphQL.
	Actions []BlueprintPlanAction `json:"-"`
	// Regions are the Render regions the planned file's resources name
	// (blueprintFileRegions). GraphQL only: Render's sync answers none.
	Regions []string `json:"-"`
}

// BlueprintPlanResult is Render's createBlueprintSyncResponse; the create
// response adds the Blueprint.
type BlueprintPlanResult struct {
	Blueprint       *renderBlueprint  `json:"blueprint,omitempty"`
	PlanningOutcome string            `json:"planningOutcome"`
	Notices         []BlueprintNotice `json:"notices"`
	Sync            *SyncWithPlan     `json:"sync"`
}

// ApprovedSync is Render's approvedSync.
type ApprovedSync struct {
	ID           string             `json:"id"`
	Commit       BlueprintCommitRef `json:"commit"`
	CommitID     string             `json:"-"`
	State        string             `json:"state"`
	DashboardURL string             `json:"dashboardUrl"`
	StartedAt    *time.Time         `json:"startedAt,omitempty"`
	CompletedAt  *time.Time         `json:"completedAt,omitempty"`
}

func (s *Service) blueprintPlans() (blueprintPlanStore, error) {
	if s.Blueprints == nil {
		return nil, ErrBlueprintsUnavailable
	}
	plans, ok := s.Blueprints.(blueprintPlanStore)
	if !ok {
		return nil, ErrBlueprintsUnavailable
	}
	return plans, nil
}

// CreatePlannedBlueprint is Render's create: it saves the Blueprint in the
// created status and plans its first sync. A planning failure still saves the
// Blueprint (with an error sync when the file was read).
func (s *Service) CreatePlannedBlueprint(ctx context.Context, req RenderCreateBlueprintRequest) (BlueprintPlanResult, error) {
	if req.OwnerID != "" {
		ctx = core.WithWorkspace(ctx, req.OwnerID)
	}
	// The create's one row is written once the Blueprint is saved, naming it;
	// a create refused by validation, a taken name or a failed fetch records
	// none (w4/m321).
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return BlueprintPlanResult{}, err
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsManage, core.KeyGitView); err != nil {
		return BlueprintPlanResult{}, err
	}
	if req.invalid != nil {
		return BlueprintPlanResult{}, req.invalid
	}
	plans, err := s.blueprintPlans()
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	req.Name, err = core.TrimmedLabel(req.Name)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	req.Source.Repo = strings.TrimSpace(req.Source.Repo)
	switch {
	case req.Name == "":
		return BlueprintPlanResult{}, fmt.Errorf("%w: name is required", core.ErrBadRequest)
	case req.Source.Repo == "":
		return BlueprintPlanResult{}, fmt.Errorf("%w: source.repo is required", core.ErrBadRequest)
	case !store.ValidRepo(req.Source.Repo):
		return BlueprintPlanResult{}, fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
	}
	mode := store.BlueprintExistingAdopt
	if sent := req.ExistingResources; sent != nil {
		// A field that is sent must name a mode: "" is not one here.
		var err error
		if mode, err = blueprintExistingResourcesMode(*sent); err != nil || *sent == "" {
			return BlueprintPlanResult{}, errBlueprintExistingResourcesMode
		}
	}
	if s.GitFetcher == nil {
		return BlueprintPlanResult{}, ErrBlueprintFetchUnavailable
	}
	tenantID := s.resolveTenantID(ctx)
	if taken, err := plans.BlueprintNameTaken(ctx, tenantID, req.Name, ""); err != nil {
		return BlueprintPlanResult{}, err
	} else if taken {
		return BlueprintPlanResult{}, errBlueprintNameTaken(req.Name)
	}
	branch := ""
	if req.Source.Branch != nil {
		branch = strings.TrimSpace(*req.Source.Branch)
	}
	// Render reads the repository's default branch, as the legacy create does
	// since w4/532 (w5/181); main only when no GitHub lookup is available.
	if branch == "" {
		resolved, err := s.blueprintBranch(ctx, tenantID, req.Source.Repo, "")
		switch {
		case err == nil:
			branch = resolved
		case errors.Is(err, errBlueprintBranchRequired):
			branch = DefaultBlueprintBranch
		default:
			return BlueprintPlanResult{}, blueprintBranchError(err, req.Source.Repo)
		}
	}
	path := ""
	if req.Source.Path != nil {
		path = *req.Source.Path
	}
	contents, commitSHA, discoveredPath, err := discoverBlueprintFile(ctx, s.GitFetcher, tenantID, req.Source.Repo, branch, path)
	if err != nil {
		return BlueprintPlanResult{}, blueprintCreateFetchError(err, req.Source.Repo)
	}
	if err := s.requireBlueprintManifestViewGrants(ctx, contents, ""); err != nil {
		return BlueprintPlanResult{}, err
	}
	autoSync := true
	if req.AutoSync != nil {
		autoSync = *req.AutoSync
	}
	// Auto-sync runs only on pushes bex receives, so a repo whose pushes can't
	// reach bex is created without it, as the legacy create is (w10/m375
	// t003). A create that asks for auto-sync, by true or by the default, is
	// answered with a warning rather than refused: the pinned CLI sends
	// autoSync: true on every create (w32/069, w34-routine/575).
	warnAutoSyncOff := autoSync && s.repoPushesUnreachable(ctx, tenantID, req.Source.Repo)
	if warnAutoSyncOff {
		autoSync = false
	}
	// Always a new Blueprint with its own id (w8/m153; Render: "You can create
	// multiple Blueprints from a single YAML file. Each Blueprint creates and
	// manages a completely independent set of resources."). Whether its
	// resources are its own is the plan's and the approval's question, which
	// the resource claims answer; the source says nothing about it.
	b, err := plans.CreatePlannedBlueprint(ctx, store.Blueprint{
		TenantID: tenantID, Name: req.Name, Repo: req.Source.Repo, Branch: branch, Path: discoveredPath,
		AutoSync: autoSync, ExistingResources: mode,
	})
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	created := b
	result, err := s.planBlueprintSync(ctx, plans, &b, contents, commitSHA)
	if err != nil {
		// The create is all-or-nothing: a plan that could not be made (not
		// one that found problems in the file, which is recorded) leaves no
		// row behind (w2/m256 t014).
		if undoErr := plans.UndoPlannedBlueprintCreate(context.WithoutCancel(ctx), created); undoErr != nil {
			return BlueprintPlanResult{}, errors.Join(err, fmt.Errorf("undo the Blueprint create: %w", undoErr))
		}
		return BlueprintPlanResult{}, err
	}
	bp := toRenderBlueprint(toBlueprintView(b))
	s.RecordAllowedWrite(ctx, "apps.CreatePlannedBlueprint", core.RelCanCreate, cmp.Or(b.TenantID, core.DefaultTenant),
		core.BlueprintTarget(ids.BlueprintPublicID(b.ID)), b.Name)
	result.Blueprint = &bp
	if warnAutoSyncOff {
		result.Notices = append(result.Notices, BlueprintNotice{Severity: "warning", Message: autoSyncOffNotice})
	}
	return result, nil
}

// DefaultBlueprintBranch is the branch a create without source.branch reads
// when the repository's default branch cannot be looked up (no GitHub
// service, or a host GitHub has no opinion on).
const DefaultBlueprintBranch = "main"

// PlanBlueprint plans a sync of an existing Blueprint at its branch head.
// Render's answer carries no Blueprint (CreateBlueprintSyncResponse).
func (s *Service) PlanBlueprint(ctx context.Context, bpID, ownerID string) (BlueprintPlanResult, error) {
	res, _, err := s.planStoredBlueprint(ctx, bpID, ownerID)
	return res, err
}

// planStoredBlueprint is PlanBlueprint with the Blueprint as the plan left
// it: a plan with no changes settles a created one (planBlueprintSync).
func (s *Service) planStoredBlueprint(ctx context.Context, bpID, ownerID string) (BlueprintPlanResult, store.Blueprint, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanCreate, bpID, ownerID)
	if err != nil {
		return BlueprintPlanResult{}, store.Blueprint{}, err
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsManage, core.KeyGitView); err != nil {
		return BlueprintPlanResult{}, store.Blueprint{}, err
	}
	plans, err := s.blueprintPlans()
	if err != nil {
		return BlueprintPlanResult{}, store.Blueprint{}, err
	}
	tenantID := s.resolveTenantID(ctx)
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID)
	if err != nil {
		return BlueprintPlanResult{}, store.Blueprint{}, store.MapError(err)
	}
	if b.Repo == "" {
		return BlueprintPlanResult{}, b, fmt.Errorf("%w: planning a sync requires a Git-backed Blueprint", core.ErrBadRequest)
	}
	if s.GitFetcher == nil {
		return BlueprintPlanResult{}, b, ErrBlueprintFetchUnavailable
	}
	contents, commitSHA, _, fetchErr := discoverBlueprintFile(ctx, s.GitFetcher, tenantID, b.Repo, b.Branch, b.Path)
	if fetchErr != nil {
		reason, message := classifyBlueprintFetchError(fetchErr, b.Repo)
		res, err := s.recordFailedPlan(ctx, plans, b, commitSHA, []BlueprintNotice{{Severity: "error", Message: message}}, reason)
		return res, b, err
	}
	res, err := s.planBlueprintSync(ctx, plans, &b, contents, commitSHA)
	return res, b, err
}

// planBlueprintSync validates manifest against the resources the workspace has
// now — never against an earlier sync, so a defined resource deleted since is
// planned as a create, as on Render — and persists the outcome: a planned sync
// awaiting approval, an error sync carrying the validation notices, or, when
// no resource would change, no sync at all: a `created` Blueprint is in sync
// (*b is updated to match), so a manual sync or auto-sync can run it from then
// on (w2/m256 t014), and a plan still waiting for approval stays the newest,
// which approval applies, as on Render (w32/073).
func (s *Service) planBlueprintSync(ctx context.Context, plans blueprintPlanStore, b *store.Blueprint, manifest, commitSHA string) (BlueprintPlanResult, error) {
	validation, err := s.validateBlueprintManifest(ctx, b.Repo, b.Branch, manifest, *b, nil)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	if !validation.Valid {
		notices := make([]BlueprintNotice, 0, len(validation.Errors))
		owners := map[string]string{}
		for _, e := range validation.Errors {
			message := e.Error
			if e.conflict != nil {
				message = s.plannedOwnershipNotice(ctx, *e.conflict, owners)
			}
			notices = append(notices, blueprintNotice("error", message, e))
		}
		return s.recordFailedPlan(ctx, plans, *b, commitSHA, notices, "")
	}
	// Only a plan against the workspace's current resources can say what
	// would change; a structural plan (state unreadable) cannot.
	if validation.Plan == nil || validation.Plan.Mode != "current_state" {
		return BlueprintPlanResult{}, core.NewUnavailableError("BLUEPRINT_PLAN_UNAVAILABLE",
			"the workspace's current resources could not be read, so the sync cannot be planned; try again", nil)
	}
	actions := validation.Plan.Actions
	// A claim made before claims recorded ids learns its datastore's here,
	// whether or not the sync changes anything (w33/m959).
	if err := s.recordPlannedDatastoreIDs(ctx, *b, actions); err != nil {
		return BlueprintPlanResult{}, err
	}
	if !planChangesAnything(actions) {
		if b.Status == store.BlueprintStatusCreated {
			// Leaving created makes the name an approved Blueprint's, which
			// approval would have checked.
			if taken, err := plans.BlueprintNameTaken(ctx, b.TenantID, b.Name, b.ID); err != nil {
				return BlueprintPlanResult{}, err
			} else if taken {
				return BlueprintPlanResult{}, errBlueprintNameTakenAtApproval(b.Name)
			}
		}
		settled, err := plans.SettleNoChangesPlan(ctx, b.ID, b.TenantID, manifest)
		if err != nil {
			return BlueprintPlanResult{}, store.MapError(err)
		}
		*b = settled
		return BlueprintPlanResult{PlanningOutcome: PlanningNoChanges, Notices: blueprintWarningNotices(validation)}, nil
	}
	required := validation.Plan.RequiredManualEnvVars
	rawRequired, err := json.Marshal(required)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	rawActions, err := json.Marshal(actions)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	// The sync's page lists the warnings until and after it is approved.
	warnings := blueprintWarningNotices(validation)
	rawWarnings, err := json.Marshal(warnings)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	now := s.Now().UTC()
	planned, err := plans.InsertPlannedBlueprintSync(ctx, store.PlannedBlueprintSync{
		BlueprintSync: store.BlueprintSync{BlueprintID: b.ID, CommitID: commitSHA, State: store.BlueprintSyncStateCreated, StartedAt: now,
			CommitMessage: s.blueprintCommitMessage(ctx, b.TenantID, b.Repo, commitSHA)},
		Path: b.Path, Branch: b.Branch, RequiredManualEnvVars: rawRequired, PlanActions: rawActions, Regions: validation.Plan.Regions,
		Notices: rawWarnings,
	})
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	return BlueprintPlanResult{PlanningOutcome: PlanningPlanned, Notices: warnings, Sync: s.syncWithPlan(*b, planned, actions, required)}, nil
}

// blueprintWarningNotices are a valid plan's warnings as Render's notices.
func blueprintWarningNotices(v BlueprintValidation) []BlueprintNotice {
	notices := make([]BlueprintNotice, 0, len(v.warnings))
	for _, w := range v.warnings {
		notices = append(notices, blueprintNotice("warning", w.Error, w))
	}
	return notices
}

// blueprintNotice is Render's notice for a located validation entry.
func blueprintNotice(severity, message string, e BlueprintValidationError) BlueprintNotice {
	return BlueprintNotice{Severity: severity, Message: message, Path: e.Path, Line: e.Line, Column: e.Column}
}

// recordFailedPlan persists a planning failure as an error sync.
func (s *Service) recordFailedPlan(ctx context.Context, plans blueprintPlanStore, b store.Blueprint, commitSHA string, notices []BlueprintNotice, reason BlueprintPreviewReason) (BlueprintPlanResult, error) {
	messages := make([]string, 0, len(notices))
	for _, n := range notices {
		messages = append(messages, n.Message)
	}
	summary := "planning failed: " + strings.Join(messages, "; ")
	// The sync's page lists each notice where the file has it (w3/m678).
	rawNotices, err := json.Marshal(notices)
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	now := s.Now().UTC()
	failed, err := plans.InsertPlannedBlueprintSync(ctx, store.PlannedBlueprintSync{
		BlueprintSync: store.BlueprintSync{BlueprintID: b.ID, CommitID: commitSHA, State: store.BlueprintSyncStateError,
			StartedAt: now, CompletedAt: &now, ErrorMessage: &summary,
			CommitMessage: s.blueprintCommitMessage(ctx, b.TenantID, b.Repo, commitSHA),
			FailureReason: string(reason)},
		Path: b.Path, Branch: b.Branch, Notices: rawNotices,
	})
	if err != nil {
		return BlueprintPlanResult{}, err
	}
	return BlueprintPlanResult{PlanningOutcome: PlanningFailed, Notices: notices, Sync: s.syncWithPlan(b, failed, nil, []ManualEnvVar{})}, nil
}

// planChangesAnything reports whether approving the plan would change a
// resource, or bring an existing one under the Blueprint: a plan of
// associations alone waits for approval like any other (w36/m950).
func planChangesAnything(actions []BlueprintPlanAction) bool {
	return slices.ContainsFunc(actions, func(a BlueprintPlanAction) bool {
		switch a.Operation {
		case BlueprintPlanCreate, BlueprintPlanUpdate, BlueprintPlanDetach, BlueprintPlanAssociate:
			return true
		}
		return false
	})
}

// requiredManualEnvVarsFromStack lists the sync:false values without a manifest
// value on services and build sources in parsed. When actions is non-nil
// (state-aware plan), only resources the plan creates are included (an existing
// service or build source keeps the value it already has); when actions is nil
// (structural validation), every service and build source in parsed is
// included. Each entry names the resource as the Blueprint declares it
// (including any create_new suffix), not its normalized resource slug
// (w6/193, w6/195, w36/m837).
func requiredManualEnvVarsFromStack(parsed parsedStack, actions []BlueprintPlanAction) []ManualEnvVar {
	var createdServices map[string]bool
	var createdBuildSources map[string]bool
	if actions != nil {
		createdServices = make(map[string]bool, len(actions))
		createdBuildSources = make(map[string]bool, len(actions))
		for _, a := range actions {
			if a.Operation != BlueprintPlanCreate {
				continue
			}
			switch a.Kind {
			case BlueprintResourceService:
				createdServices[a.Name] = true
			case BlueprintResourceBuildSource:
				createdBuildSources[a.Name] = true
			}
		}
	}
	out := []ManualEnvVar{}
	for _, bs := range parsed.buildSources {
		if createdBuildSources != nil && !createdBuildSources[bs.name] {
			continue
		}
		for _, key := range bs.svc.promptKeys {
			out = append(out, ManualEnvVar{ServiceType: "buildSource", ServiceName: bs.name, Key: key})
		}
	}
	for _, svc := range parsed.services {
		if createdServices != nil && !createdServices[svc.req.Name] {
			continue
		}
		for _, key := range svc.promptKeys {
			out = append(out, ManualEnvVar{ServiceType: manualEnvVarServiceType(svc.req.Type), ServiceName: svc.typedName(), Key: key})
		}
	}
	return out
}

// manualEnvVarServiceType is Render's manualEnvVarTargetType for a service type.
func manualEnvVarServiceType(serviceType string) string {
	switch effectiveType(serviceType) {
	case appv1alpha1.TypePrivateService:
		return "pserv"
	case appv1alpha1.TypeBackgroundWorker:
		return "worker"
	case appv1alpha1.TypeCronJob:
		return "cron"
	default:
		return "web"
	}
}

func (s *Service) syncWithPlan(b store.Blueprint, p store.PlannedBlueprintSync, actions []BlueprintPlanAction, required []ManualEnvVar) *SyncWithPlan {
	started := p.StartedAt
	var rawPlan any
	if actions != nil {
		rawPlan = map[string]any{"actions": actions}
	}
	return &SyncWithPlan{
		ID: ids.BlueprintSyncPublicID(p.ID), Commit: BlueprintCommitRef{ID: p.CommitID}, CommitID: p.CommitID, RawPlanJSON: rawPlanJSON(rawPlan), State: p.State,
		StartedAt: &started, CompletedAt: p.CompletedAt,
		// Render: "Link to this Sync in the Render Dashboard" (w3/m678).
		DashboardURL: s.blueprintSyncDashboardURL(b.ID, p.ID),
		RawPlan:      rawPlan, RequiredManualEnvVars: required, Actions: actions, Regions: p.Regions,
	}
}

// PlannedSync is the Blueprint's newest planning attempt while it still waits
// for approval — the plan and the manual env vars approval must supply — or
// nil when there is nothing to approve (w2/m256 t012: the dashboard shows it
// with its Approve control). A plan not approved within
// store.BlueprintPlanApprovalWindow is deleted, as on Render, so it is never
// the answer (w32/075).
func (s *Service) PlannedSync(ctx context.Context, bpID, ownerID string) (*SyncWithPlan, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanView, bpID, ownerID)
	if err != nil {
		return nil, err
	}
	plans, err := s.blueprintPlans()
	if err != nil {
		return nil, err
	}
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, s.resolveTenantID(ctx))
	if err != nil {
		return nil, store.MapError(err)
	}
	p, err := waitingPlan(ctx, plans, b.ID, s.Now())
	if err != nil || p == nil {
		return nil, err
	}
	actions, required, err := plannedSyncRecord(b, *p)
	if err != nil {
		return nil, err
	}
	s.filterStoredServiceEnv(ctx, actions)
	return s.syncWithPlan(b, *p, actions, required), nil
}

// waitingPlan is the newest planning attempt of Blueprint blueprintID while
// it still waits for approval, or nil when none waits.
func waitingPlan(ctx context.Context, plans blueprintPlanStore, blueprintID string, now time.Time) (*store.PlannedBlueprintSync, error) {
	p, err := plans.LatestBlueprintPlan(ctx, blueprintID, now)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, store.MapError(err)
	}
	if p.State != store.BlueprintSyncStateCreated {
		return nil, nil
	}
	return &p, nil
}

// plannedSyncRecord decodes the actions a sync recorded (nil when it recorded
// none) and the manual env vars approving it needs.
func plannedSyncRecord(b store.Blueprint, p store.PlannedBlueprintSync) ([]BlueprintPlanAction, []ManualEnvVar, error) {
	var actions []BlueprintPlanAction
	if len(p.PlanActions) > 0 {
		if err := json.Unmarshal(p.PlanActions, &actions); err != nil {
			return nil, nil, fmt.Errorf("read sync %s's actions: %w", ids.BlueprintSyncPublicID(p.ID), err)
		}
	}
	required := []ManualEnvVar{}
	// A plan saved before the Blueprint's whole file was applied, by a push for
	// one, can still list prompts. Show and accept answers only until then.
	if !blueprintUpdate(b) && p.State == store.BlueprintSyncStateCreated && len(p.RequiredManualEnvVars) > 0 {
		if err := json.Unmarshal(p.RequiredManualEnvVars, &required); err != nil {
			return nil, nil, fmt.Errorf("read sync %s's manual env vars: %w", ids.BlueprintSyncPublicID(p.ID), err)
		}
	}
	return actions, required, nil
}

// ApproveBlueprint applies the Blueprint's newest planned sync, with the
// sync:false values it requires. A newest sync that failed planning, or that
// was already applied, cannot be approved, and neither can a Blueprint whose
// newest plan found no changes with no plan waiting. A plan that finds no
// changes saves no sync, so a plan waiting from before it is still the newest
// and is what approval applies, as Render's does (w32/073). So is a plan made
// before an update changed the Blueprint's path or branch: it applies from the
// source it was planned at (w32/074). A plan not approved within 24 hours is
// deleted, as Render's is ("A planned Sync that is not approved within 24 hours
// will be automatically deleted", the pinned CLI's CreateBlueprintSync), so
// approval answers as if it had never been made: the attempt before it
// decides, and with none the Blueprint has nothing to approve (w32/075).
//
// planned, when set, is the sync id of the plan the caller reviewed: approval
// is refused unless it is still the newest planned sync, so a re-plan another
// developer made meanwhile is never what gets applied (w5/m384, round 24).
func (s *Service) ApproveBlueprint(ctx context.Context, bpID, ownerID, planned string, supplied []ManualEnvVar) (ApprovedSync, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanCreate, bpID, ownerID)
	if err != nil {
		return ApprovedSync{}, err
	}
	plans, err := s.blueprintPlans()
	if err != nil {
		return ApprovedSync{}, err
	}
	tenantID := s.resolveTenantID(ctx)
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID)
	if err != nil {
		return ApprovedSync{}, store.MapError(err)
	}
	if taken, err := plans.BlueprintNameTaken(ctx, tenantID, b.Name, b.ID); err != nil {
		return ApprovedSync{}, err
	} else if taken {
		return ApprovedSync{}, errBlueprintNameTakenAtApproval(b.Name)
	}
	latest, err := plans.LatestBlueprintPlan(ctx, b.ID, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		if b.NoChangesPlannedAt != nil {
			return ApprovedSync{}, errNoChangesToApprove()
		}
		return ApprovedSync{}, core.NewConflictError("BLUEPRINT_NOTHING_TO_APPROVE",
			"this Blueprint has no planned sync (a plan not approved within 24 hours is deleted); plan one first", nil)
	}
	if err != nil {
		return ApprovedSync{}, err
	}
	syncID := ids.BlueprintSyncPublicID(latest.ID)
	switch {
	case latest.State == store.BlueprintSyncStateCreated:
		// A waiting plan is approved even when a no-changes plan came after
		// it: that plan saved no sync, so this one is still the newest, and
		// the pinned CLI tells the user approve applies it (w32/073).
	case b.NoChangesPlannedAt != nil && latest.CreatedAt.Before(*b.NoChangesPlannedAt):
		// The newest plan found no changes and wrote no sync, so the attempt
		// before it (failed, superseded or applied) is not what approval
		// answers for (w32/071).
		return ApprovedSync{}, errNoChangesToApprove()
	case latest.State == store.BlueprintSyncStateError && len(latest.PlanActions) > 0:
		// A plan that was approved (or superseded) and then failed: there is
		// nothing left to approve, and the next plan is the way forward.
		return ApprovedSync{}, core.NewConflictError("BLUEPRINT_NOTHING_TO_APPROVE",
			fmt.Sprintf("the newest sync %s is no longer awaiting approval (%s); plan a new sync first", syncID, planErrorSummary(latest)), map[string]any{"syncId": syncID})
	case latest.State == store.BlueprintSyncStateError:
		return ApprovedSync{}, core.NewConflictError("BLUEPRINT_SYNC_PLANNING_FAILED",
			fmt.Sprintf("the newest sync %s failed planning and cannot be approved; fix the Blueprint file and re-plan", syncID), map[string]any{"syncId": syncID})
	default:
		return ApprovedSync{}, core.NewConflictError("BLUEPRINT_NOTHING_TO_APPROVE",
			fmt.Sprintf("the newest sync %s is %s, not awaiting approval; plan a new sync first", syncID, latest.State), map[string]any{"syncId": syncID})
	}
	// Checked once the newest plan is known to be approvable, so a failed or
	// settled newest plan answers as such. Either spelling of a sync id names
	// the same run (ids package); details.syncId stays the newest sync, as in
	// every other approve refusal. The reviewed id is repeated back only when
	// it is a sync id: any other string may be a secret put in the wrong
	// field (w34-routine/448).
	if planned = strings.TrimSpace(planned); planned != "" && ids.BlueprintSyncStorageID(planned) != latest.ID {
		reviewed, params := "the reviewed sync", map[string]any{"syncId": syncID}
		if ids.Is(ids.BlueprintSync, ids.BlueprintSyncStorageID(planned)) {
			public := ids.BlueprintSyncPublicID(planned)
			reviewed, params["reviewedSyncId"] = "sync "+public, public
		}
		return ApprovedSync{}, core.NewConflictError("BLUEPRINT_PLAN_CHANGED",
			fmt.Sprintf("%s is no longer this Blueprint's newest plan (%s is); review the newest plan, then approve it", reviewed, syncID), params)
	}
	approvedActions, required, err := plannedSyncRecord(b, latest)
	if err != nil {
		return ApprovedSync{}, err
	}
	values, err := approvalEnvVarValues(required, supplied)
	if err != nil {
		return ApprovedSync{}, err
	}
	if _, err := s.runSync(ctx, b, "", "", &ReviewedBlueprintSource{
		Repo: b.Repo, Path: latest.Path, Branch: latest.Branch, CommitID: latest.CommitID, PlannedRunID: latest.ID, EnvVarValues: values, plannedActions: approvedActions,
	}, nil); err != nil {
		return ApprovedSync{}, err
	}
	applied, err := plans.BlueprintPlannedSync(ctx, b.ID, latest.ID)
	if err != nil {
		return ApprovedSync{}, err
	}
	started := applied.StartedAt
	return ApprovedSync{
		ID: ids.BlueprintSyncPublicID(applied.ID), Commit: BlueprintCommitRef{ID: applied.CommitID}, CommitID: applied.CommitID, State: applied.State,
		// Render: "Link to the sync in the Render Dashboard" (w3/m678).
		DashboardURL: s.blueprintSyncDashboardURL(b.ID, applied.ID), StartedAt: &started, CompletedAt: applied.CompletedAt,
	}, nil
}

// approveBlueprintAsSent is ApproveBlueprint for the adapters, with syncID as
// the caller sent it. A blank one names no plan, and read as left out it would
// approve whichever is newest, so it is refused (w34-routine/572).
func (s *Service) approveBlueprintAsSent(ctx context.Context, bpID, ownerID string, syncID *string, supplied []ManualEnvVar) (ApprovedSync, error) {
	if err := s.refuseOnceAuthorized(ctx, "apps.ApproveBlueprint", bpID, ownerID,
		core.BlankArgument(syncID, "syncId must name the plan that was reviewed; leave it out to approve the newest plan")); err != nil {
		return ApprovedSync{}, err
	}
	return s.ApproveBlueprint(ctx, bpID, ownerID, derefString(syncID), supplied)
}

// errNoChangesToApprove refuses approving a Blueprint whose newest plan found
// no changes. No sync is pending, so it names none.
func errNoChangesToApprove() error {
	return core.NewConflictError("BLUEPRINT_NOTHING_TO_APPROVE",
		"the newest plan of this Blueprint found no changes; there is nothing to approve", nil)
}

// errBlueprintNameTaken refuses a create under a name another approved
// Blueprint in the workspace has (Render: unique among approved Blueprints).
func errBlueprintNameTaken(name string) error {
	return core.NewConflictError("BLUEPRINT_NAME_TAKEN",
		fmt.Sprintf("a Blueprint named %q already exists in this workspace", name), map[string]any{"name": name})
}

// errBlueprintNameTakenAtApproval refuses taking a Blueprint out of `created`
// under a name another approved Blueprint in the workspace has since taken.
func errBlueprintNameTakenAtApproval(name string) error {
	return core.NewConflictError("BLUEPRINT_NAME_TAKEN",
		fmt.Sprintf("another Blueprint named %q was approved in this workspace; rename this one before approving", name), map[string]any{"name": name})
}

// planErrorSummary is a failed planned sync's recorded reason, or "failed".
func planErrorSummary(p store.PlannedBlueprintSync) string {
	if p.ErrorMessage != nil && *p.ErrorMessage != "" {
		return *p.ErrorMessage
	}
	return "failed"
}

// approvalEnvVarValues checks the supplied manual env vars against the plan's
// required ones — every required one given a value or left unset on purpose,
// nothing unknown — and keys the values for the apply.
func approvalEnvVarValues(required, supplied []ManualEnvVar) (map[string]string, error) {
	if err := refuseUnknownManualEnvVars(required, supplied, "an environment variable this sync requires"); err != nil {
		return nil, err
	}
	leftUnset := map[string]bool{}
	for i, v := range supplied {
		if v.LeaveUnset && v.Value != nil {
			return nil, fmt.Errorf("%w: manualEnvVars[%d] has both value and leaveUnset; send one", core.ErrBadRequest, i)
		}
		leftUnset[manualEnvVarValueKey(v)] = v.LeaveUnset
	}
	values := manualEnvVarValues(supplied)
	var missing []string
	for _, r := range unansweredManualEnvVars(required, values) {
		if leftUnset[manualEnvVarValueKey(r)] {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s %q key %q", r.ServiceType, r.ServiceName, r.Key))
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, core.NewBadRequestError("BLUEPRINT_MANUAL_ENV_VARS_MISSING",
			"approving this sync requires values for: "+strings.Join(missing, ", "), map[string]any{"missing": missing})
	}
	return values, nil
}

// refuseUnknownManualEnvVars refuses a supplied manual env var that is not one
// of required, which known describes, or that repeats an earlier one. It names
// the entry by its index: a caller's string is never repeated back, as a value
// misplaced into serviceName or key may be a secret (w34-routine/439).
func refuseUnknownManualEnvVars(required, supplied []ManualEnvVar, known string) error {
	id := func(v ManualEnvVar) [3]string { return [3]string{v.ServiceType, v.ServiceName, v.Key} }
	want := map[[3]string]bool{}
	for _, r := range required {
		want[id(r)] = true
	}
	seen := map[[3]string]int{}
	for i, v := range supplied {
		k := id(v)
		if !want[k] {
			return core.NewBadRequestError("BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN",
				fmt.Sprintf("manualEnvVars[%d] is not %s", i, known), nil)
		}
		if j, ok := seen[k]; ok {
			return fmt.Errorf("%w: manualEnvVars[%d] duplicates manualEnvVars[%d] for the same resource and key", core.ErrBadRequest, i, j)
		}
		seen[k] = i
	}
	return nil
}

// manualEnvVarValueKey is v's DeployRequest.EnvVarValues key. A service is
// keyed by the name its file gives it (w6/518).
func manualEnvVarValueKey(v ManualEnvVar) string {
	if v.ServiceType == "buildSource" {
		return BlueprintBuildSourceEnvVarValueKey(v.ServiceName, v.Key)
	}
	return BlueprintServiceEnvVarValueKey(v.ServiceName, v.Key)
}

// manualEnvVarValues keys the supplied values as DeployRequest.EnvVarValues
// takes them. An entry without a value supplies none.
func manualEnvVarValues(supplied []ManualEnvVar) map[string]string {
	values := map[string]string{}
	for _, v := range supplied {
		if v.Value != nil {
			values[manualEnvVarValueKey(v)] = *v.Value
		}
	}
	return values
}

// unansweredManualEnvVars are the entries of required that values, keyed by
// manualEnvVarValueKey, has no value for. An empty string is a value.
func unansweredManualEnvVars(required []ManualEnvVar, values map[string]string) []ManualEnvVar {
	return core.Filter(required, func(v ManualEnvVar) bool {
		_, answered := values[manualEnvVarValueKey(v)]
		return !answered
	})
}

// unsetManualEnvVars are the sync: false variables that a sync of st created a
// service or build source without, given values. actions are what it planned. One
// that failed created only some of them, so the workspace says which: the next
// plan asks for the rest. Of a workspace that cannot be read it names none.
func (s *Service) unsetManualEnvVars(ctx context.Context, st parsedStack, actions []BlueprintPlanAction, values map[string]string, failed bool) []ManualEnvVar {
	unset := unansweredManualEnvVars(requiredManualEnvVarsFromStack(st, actions), values)
	if len(unset) == 0 || !failed {
		return unset
	}
	ctx = context.WithoutCancel(ctx) // the failure may be the caller's going away
	snap := s.newWorkspaceSnapshot(ctx)
	services, err := snap.services(ctx)
	if err != nil {
		return nil
	}
	sources, err := snap.buildSources(ctx)
	if err != nil {
		return nil
	}
	st.services = core.Filter(st.services, func(svc parsedService) bool { return services[svc.req.Name] != nil })
	st.buildSources = core.Filter(st.buildSources, func(b parsedBuildSource) bool { return sources[b.name] != nil })
	return unansweredManualEnvVars(requiredManualEnvVarsFromStack(st, actions), values)
}

// unsetManualEnvVarsNote names the variables a service or build source was
// created without, never a value, "" for none.
func unsetManualEnvVarsNote(unset []ManualEnvVar) string {
	if len(unset) == 0 {
		return ""
	}
	names := make([]string, len(unset))
	for i, v := range unset {
		resource := strconv.Quote(v.ServiceName)
		if v.ServiceType == "buildSource" { // a service can have its name
			resource = "build source " + resource
		}
		names[i] = v.Key + " of " + resource
	}
	return "Created without a value, so set it: " + strings.Join(names, ", ")
}

var blueprintNoticeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintNotice",
	Fields: graphql.Fields{
		"severity": gqlutil.StrField(func(n BlueprintNotice) any { return n.Severity }),
		"message":  gqlutil.StrField(func(n BlueprintNotice) any { return n.Message }),
		"path":     gqlutil.StrField(func(n BlueprintNotice) any { return n.Path }),
		"line":     gqlutil.IntField(func(n BlueprintNotice) any { return n.Line }),
		"column":   gqlutil.IntField(func(n BlueprintNotice) any { return n.Column }),
	},
})

var manualEnvVarGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintManualEnvVar",
	Fields: graphql.Fields{
		"serviceType": gqlutil.StrField(func(v ManualEnvVar) any { return v.ServiceType }),
		"serviceName": gqlutil.StrField(func(v ManualEnvVar) any { return v.ServiceName }),
		"key":         gqlutil.StrField(func(v ManualEnvVar) any { return v.Key }),
	},
})

var manualEnvVarInputGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BlueprintManualEnvVarInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"serviceType": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"serviceName": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"key":         &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"value":       &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "The variable's value. An empty string sets an empty variable."},
		"leaveUnset":  &graphql.InputObjectFieldConfig{Type: graphql.Boolean, Description: "true approves without a value: the variable is not created, as for a field left blank on Create Blueprint. Refused beside value."},
	},
})

var syncWithPlanGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPlannedSync",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(s SyncWithPlan) any { return s.ID }),
		"commitId":     gqlutil.StrField(func(s SyncWithPlan) any { return s.CommitID }),
		"state":        gqlutil.StrField(func(s SyncWithPlan) any { return s.State }),
		"startedAt":    gqlutil.TimeField(func(s SyncWithPlan) any { return s.StartedAt }),
		"completedAt":  gqlutil.TimeField(func(s SyncWithPlan) any { return s.CompletedAt }),
		"dashboardUrl": gqlutil.StrField(func(s SyncWithPlan) any { return s.DashboardURL }),
		// rawPlan is Render's unstable plan output, JSON-encoded.
		"rawPlan": gqlutil.StrField(func(s SyncWithPlan) any { return s.RawPlanJSON }),
		"requiredManualEnvVars": gqlutil.Typed(graphql.NewList(manualEnvVarGQLType),
			func(s SyncWithPlan) any { return s.RequiredManualEnvVars }),
		"actions": gqlutil.Typed(graphql.NewList(blueprintPlanActionGQLType), func(s SyncWithPlan) any { return s.Actions }),
		"regions": blueprintRegionsField(func(s SyncWithPlan) []string { return s.Regions }),
	},
})

var blueprintPlanResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPlanResult",
	Fields: graphql.Fields{
		"blueprint":       gqlutil.Typed(blueprintGQLType, func(r BlueprintPlanResult) any { return planResultBlueprint(r) }),
		"planningOutcome": gqlutil.StrField(func(r BlueprintPlanResult) any { return r.PlanningOutcome }),
		"notices":         gqlutil.Typed(graphql.NewList(blueprintNoticeGQLType), func(r BlueprintPlanResult) any { return r.Notices }),
		"sync":            gqlutil.Typed(syncWithPlanGQLType, func(r BlueprintPlanResult) any { return plannedSyncValue(r.Sync) }),
	},
})

var approvedSyncGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintApprovedSync",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(a ApprovedSync) any { return a.ID }),
		"commitId":     gqlutil.StrField(func(a ApprovedSync) any { return a.CommitID }),
		"state":        gqlutil.StrField(func(a ApprovedSync) any { return a.State }),
		"dashboardUrl": gqlutil.StrField(func(a ApprovedSync) any { return a.DashboardURL }),
		"startedAt":    gqlutil.TimeField(func(a ApprovedSync) any { return a.StartedAt }),
		"completedAt":  gqlutil.TimeField(func(a ApprovedSync) any { return a.CompletedAt }),
	},
})

// plannedSyncValue is p as the value its GraphQL fields read, nil for none.
func plannedSyncValue(p *SyncWithPlan) any {
	if p == nil {
		return nil
	}
	return *p
}

func rawPlanJSON(plan any) *string {
	if plan == nil {
		return nil
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return nil
	}
	out := string(raw)
	return &out
}

// planResultBlueprint is the create result's Blueprint as a BlueprintView, nil
// on a plan of an existing Blueprint.
func planResultBlueprint(r BlueprintPlanResult) any {
	if r.Blueprint == nil {
		return nil
	}
	b := r.Blueprint
	return BlueprintView{ID: b.ID, Name: b.Name, OwnerID: b.OwnerID, Repo: b.Repo, Branch: b.Branch, Path: b.Path,
		AutoSync: b.AutoSync, Status: b.Status, LastSync: b.LastSync}
}

// onboardingGraphQLMutations are createPlannedBlueprint, planBlueprintSync and
// approveBlueprint — the REST onboarding verbs as bex GraphQL extensions.
func (s *Service) onboardingGraphQLMutations() graphql.Fields {
	return graphql.Fields{
		"createPlannedBlueprint": &graphql.Field{
			Type: blueprintPlanResultGQLType,
			Args: graphql.FieldConfigArgument{
				"name":              gqlutil.ReqArg(graphql.String),
				"repo":              gqlutil.ReqArg(graphql.String),
				"branch":            gqlutil.Arg(graphql.String),
				"path":              gqlutil.Arg(graphql.String),
				"ownerId":           gqlutil.Arg(graphql.String),
				"autoSync":          gqlutil.Arg(graphql.Boolean),
				"existingResources": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				req := RenderCreateBlueprintRequest{Name: p.Args["name"].(string), OwnerID: gqlutil.Str(p.Args, "ownerId"),
					Source: RenderBlueprintSource{Repo: p.Args["repo"].(string)}}
				if v, ok := p.Args["branch"].(string); ok {
					req.Source.Branch = &v
				}
				if v, ok := p.Args["path"].(string); ok {
					req.Source.Path = &v
				}
				req.invalid = blankBlueprintSource(nil, req.Source.Branch, req.Source.Path)
				if v, ok := p.Args["autoSync"].(bool); ok {
					req.AutoSync = &v
				}
				if v, ok := p.Args["existingResources"].(string); ok {
					req.ExistingResources = &v
				}
				return s.CreatePlannedBlueprint(p.Context, req)
			},
		},
		"planBlueprintSync": &graphql.Field{
			Type: blueprintPlanResultGQLType,
			Args: graphql.FieldConfigArgument{"id": gqlutil.ReqArg(graphql.String), "ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.PlanBlueprint(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"))
			},
		},
		"approveBlueprint": &graphql.Field{
			Type: approvedSyncGQLType,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String),
				"ownerId":       gqlutil.Arg(graphql.String),
				"manualEnvVars": gqlutil.Arg(graphql.NewList(manualEnvVarInputGQLType)),
				"syncId":        gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var supplied []ManualEnvVar
				if list, ok := p.Args["manualEnvVars"].([]any); ok {
					for _, item := range list {
						m, _ := item.(map[string]any)
						leaveUnset, _ := m["leaveUnset"].(bool)
						v := ManualEnvVar{ServiceType: gqlutil.Str(m, "serviceType"), ServiceName: gqlutil.Str(m, "serviceName"), Key: gqlutil.Str(m, "key"), LeaveUnset: leaveUnset}
						if value, ok := m["value"].(string); ok {
							v.Value = &value
						}
						supplied = append(supplied, v)
					}
				}
				return s.approveBlueprintAsSent(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"), gqlutil.StrPtr(p.Args, "syncId"), supplied)
			},
		},
	}
}

// Render's Blueprint MCP tools (w5/m283; render-oss/render-mcp-server #205,
// #218, #221, #222, #224, #230): create_blueprint plans the first sync without
// applying it, plan_blueprint re-plans, approve_blueprint applies, and
// get_blueprint/update_blueprint read and edit settings. Upstream's tools wrap
// Render's REST onboarding routes, so bex's run the same verbs REST does.

type createBlueprintArgs struct {
	RepoURL           string  `json:"repoUrl" jsonschema:"Repository URL starting with https:// or ssh://, without a query string or fragment. SSH URLs are converted to HTTPS. Specify the branch separately with branch."`
	Branch            *string `json:"branch,omitempty" jsonschema:"Branch containing the Blueprint file (default: the repository's default branch)."`
	Path              *string `json:"path,omitempty" jsonschema:"Blueprint file path relative to the repository root (default render.yaml)."`
	Name              *string `json:"name,omitempty" jsonschema:"Blueprint name (default: the repository name without the .git suffix)."`
	AutoSync          *bool   `json:"autoSync,omitempty" jsonschema:"Automatically apply later pushes to the branch after the first sync is approved (default true). Off, with a warning in notices, for a repository whose pushes bex does not receive, such as one outside the workspace's GitHub connection."`
	ExistingResources *string `json:"existingResources,omitempty" jsonschema:"create_new (default) creates a separate set of resources whose names carry a Blueprint-specific suffix, leaving existing resources unchanged; adopt brings matching existing resources under this Blueprint and updates them to match the file."`
}

type blueprintIDArgs struct {
	BlueprintID string `json:"blueprintId" jsonschema:"The Blueprint ID (exs-…, or the legacy blp-…). Use the Blueprint ID rather than a sync ID."`
}

// ManualEnvVarServiceTypes is Render's ManualEnvVarTargetTypeValues()
// (render-oss/render-mcp-server pkg/client/blueprints/values_gen.go) minus
// "workflow" (Render Workflows are a recorded .pm/DO_NOT_DO.md non-goal).
var ManualEnvVarServiceTypes = []string{"web", "pserv", "worker", "cron", "buildSource"}

// suppliedManualEnvVar is one approve_blueprint.manualEnvVars input item
// (render-oss/render-mcp-server pkg/blueprint/tools.go:331-341): all four
// fields are required non-null strings (empty string "" is allowed for Value).
// Kept distinct from response ManualEnvVar, whose Value is *string with
// omitempty for requiredManualEnvVars.
type suppliedManualEnvVar struct {
	ServiceType string `json:"serviceType" jsonschema:"The resource type from requiredManualEnvVars (web, pserv, worker, cron, or buildSource)."`
	ServiceName string `json:"serviceName" jsonschema:"The resource name from requiredManualEnvVars."`
	Key         string `json:"key" jsonschema:"The environment variable key from requiredManualEnvVars."`
	Value       string `json:"value" jsonschema:"The user-provided value for the environment variable."`
}

// manualEnvVarFields are a manualEnvVars entry's fields, in the order Render's
// MCP server reads them.
var manualEnvVarFields = []string{"serviceType", "serviceName", "key", "value"}

// ManualEnvVarsRefusal is the sentence the pinned Render MCP server's
// approve_blueprint answers for manualEnvVars, or false when it takes them
// (render-oss/render-mcp-server@b9c331b pkg/blueprint/approve.go:21-76). It
// reads the entries in order and refuses the first with an unsupported field,
// a field that is missing or not a string, an empty field other than value, a
// serviceType it does not know, or the resource and key of an earlier entry.
// The sentence names indexes, never a supplied field name or value (w9/m797,
// w34-routine/528). The api package answers it for an argument the input
// schema refuses; approve_blueprint's handler for one the schema lets through:
// an empty serviceName or key, or a repeated entry.
func ManualEnvVarsRefusal(raw json.RawMessage) (string, bool) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(raw, &rawItems); err != nil || rawItems == nil {
		return "parameter manualEnvVars is not a valid array", true
	}
	entries := make([]map[string]json.RawMessage, len(rawItems))
	for i, item := range rawItems {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil || m == nil {
			return "parameter manualEnvVars is not of expected type", true
		}
		entries[i] = m
	}
	seen := map[[3]string]int{}
	for i, entry := range entries {
		for field := range entry {
			if !slices.Contains(manualEnvVarFields, field) {
				return fmt.Sprintf("manualEnvVars[%d] contains an unsupported field; use %s", i, strings.Join(manualEnvVarFields, ", ")), true
			}
		}
		fields := map[string]string{}
		for _, field := range manualEnvVarFields {
			var v any
			var s string
			var ok bool
			if rawVal, present := entry[field]; present && json.Unmarshal(rawVal, &v) == nil {
				s, ok = v.(string)
			}
			if !ok {
				return fmt.Sprintf("manualEnvVars[%d].%s is required and must be a string", i, field), true
			}
			if field != "value" && s == "" {
				return fmt.Sprintf("manualEnvVars[%d].%s cannot be empty", i, field), true
			}
			fields[field] = s
		}
		if !slices.Contains(ManualEnvVarServiceTypes, fields["serviceType"]) {
			return fmt.Sprintf("manualEnvVars[%d].serviceType must be one of: %s", i, strings.Join(ManualEnvVarServiceTypes, ", ")), true
		}
		target := [3]string{fields["serviceType"], fields["serviceName"], fields["key"]}
		if j, ok := seen[target]; ok {
			return fmt.Sprintf("manualEnvVars[%d] duplicates manualEnvVars[%d] for the same resource and key", i, j), true
		}
		seen[target] = i
	}
	return "", false
}

type approveBlueprintArgs struct {
	BlueprintID   string                 `json:"blueprintId" jsonschema:"The Blueprint ID (exs-…, or the legacy blp-…). Use the Blueprint ID, not a sync ID."`
	ManualEnvVars []suppliedManualEnvVar `json:"manualEnvVars,omitempty" jsonschema:"Values for the environment variables listed in sync.requiredManualEnvVars: {serviceType, serviceName, key, value}."`
	SyncID        *string                `json:"syncId,omitempty" jsonschema:"The sync.id of the plan the user reviewed. Pass it: approval is refused if another plan has replaced it since. An empty value is refused: without it, whichever plan is newest is approved. A bex extension."`
}

// supplied is approve_blueprint's manualEnvVars as ApproveBlueprint takes
// them. The input schema lets an empty serviceName or key, and a repeated
// entry, through; Render's handler refuses them before it calls the API
// (w34-routine/528).
func (in approveBlueprintArgs) supplied() ([]ManualEnvVar, error) {
	supplied := toManualEnvVars(in.ManualEnvVars)
	return supplied, checkManualEnvVars(supplied)
}

// toManualEnvVars is a tool's manualEnvVars argument as the service takes it.
func toManualEnvVars(in []suppliedManualEnvVar) []ManualEnvVar {
	supplied := make([]ManualEnvVar, len(in))
	for i, v := range in {
		supplied[i] = ManualEnvVar{ServiceType: v.ServiceType, ServiceName: v.ServiceName, Key: v.Key, Value: &v.Value}
	}
	return supplied
}

// checkManualEnvVars refuses supplied entries in ManualEnvVarsRefusal's words.
func checkManualEnvVars(supplied []ManualEnvVar) error {
	raw, err := json.Marshal(supplied)
	if err != nil {
		return err
	}
	if sentence, refused := ManualEnvVarsRefusal(raw); refused {
		return core.BadRequestSentence(sentence)
	}
	return nil
}

type updateBlueprintArgs struct {
	BlueprintID string  `json:"blueprintId" jsonschema:"The Blueprint ID (exs-…, or the legacy blp-…). Use the Blueprint ID rather than a sync ID."`
	Name        *string `json:"name,omitempty" jsonschema:"The Blueprint's new name. Omit to keep the current name."`
	Branch      *string `json:"branch,omitempty" jsonschema:"The Git branch the Blueprint file is read from. A different branch also creates a plan. Omit to keep the current branch."`
	Path        *string `json:"path,omitempty" jsonschema:"The Blueprint file's new path relative to the repository root. A different path also creates a plan. Omit to keep the current path."`
	AutoSync    *bool   `json:"autoSync,omitempty" jsonschema:"true enables automatic syncing on later Git pushes, false disables it. Omit to keep the current value."`
}

// updateBlueprintResult is upstream's update_blueprint response: the
// Blueprint, plus the plan a branch or path change creates. planningOutcome
// and error both null means planning was skipped.
type updateBlueprintResult struct {
	Blueprint       renderBlueprint        `json:"blueprint"`
	PlanningOutcome *string                `json:"planningOutcome"`
	Sync            *SyncWithPlan          `json:"sync"`
	Notices         []BlueprintNotice      `json:"notices"`
	Error           *updateBlueprintFailed `json:"error"`
}

type updateBlueprintFailed struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

// toBlueprintDetail is Render's by-id Blueprint: the view plus its resources,
// an empty array rather than null when it manages none.
func toBlueprintDetail(v BlueprintView) blueprintDetail {
	detail := blueprintDetail{BlueprintView: v, Resources: v.Resources}
	if detail.Resources == nil {
		detail.Resources = []BlueprintResource{}
	}
	return detail
}

func toRenderBlueprint(v BlueprintView) renderBlueprint {
	return renderBlueprint{ID: v.ID, Name: v.Name, OwnerID: v.OwnerID, Status: v.Status,
		AutoSync: v.AutoSync, Repo: v.Repo, Branch: v.Branch, Path: v.Path, LastSync: v.LastSync}
}

// parseBlueprintRepoURL is upstream's repoUrl rule: https:// or ssh:// only,
// no query or fragment, a repository name present; an ssh:// URL becomes its
// https:// form. It returns the URL and the default Blueprint name. Each
// refusal is upstream's sentence alone (pkg/blueprint/repourl.go, w5/207).
func parseBlueprintRepoURL(raw string) (string, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "ssh") {
		return "", "", core.BadRequestSentence("repoUrl must be an HTTPS or SSH repository URL starting with https:// or ssh://")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", "", core.BadRequestSentence("repoUrl must be a repository URL without a query or fragment; specify the branch with branch")
	}
	if u.User != nil {
		_, hasPassword := u.User.Password()
		if u.Scheme == "https" || hasPassword || u.User.Username() != "git" {
			return "", "", fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
		}
	}
	u.Path = strings.TrimRight(u.Path, "/")
	name := repoName(u.Path)
	if name == "" || name == "." || name == "/" {
		return "", "", core.BadRequestSentence("repoUrl must include a repository name")
	}
	if u.Scheme == "ssh" {
		u.Scheme, u.Host, u.User = "https", u.Hostname(), nil
	}
	return u.String(), name, nil
}

// blankSetting is core.BlankArgument with upstream's sentence alone (w5/207).
func blankSetting(v *string, refusal string) error {
	if v != nil && strings.TrimSpace(*v) == "" {
		return core.BadRequestSentence(refusal)
	}
	return nil
}

// blankBlueprintSource refuses a Blueprint name, branch or path sent blank,
// in upstream's order and words (pkg/blueprint/tools.go
// validateCreateBlueprintParams): MCP's create_blueprint before anything
// else, as upstream does, and GraphQL's createBlueprint and
// createPlannedBlueprint once the caller is authorized (w7/m1092).
func blankBlueprintSource(name, branch, path *string) error {
	for _, c := range []struct {
		v       *string
		refusal string
	}{
		{name, "name cannot be empty; omit it to use the repository name"},
		{branch, "branch cannot be empty; omit it to use the repository's default branch"},
		{path, "path cannot be empty; omit it to use render.yaml"},
	} {
		if err := blankSetting(c.v, c.refusal); err != nil {
			return err
		}
	}
	return nil
}

// source is create_blueprint's repository and Blueprint name, after
// upstream's checks of repoUrl and of a blank name, branch or path, in its
// order (pkg/blueprint/tools.go validateCreateBlueprintParams).
func (in createBlueprintArgs) source() (repo, name string, err error) {
	repo, name, err = parseBlueprintRepoURL(in.RepoURL)
	if err != nil {
		return "", "", err
	}
	if err := blankBlueprintSource(in.Name, in.Branch, in.Path); err != nil {
		return "", "", err
	}
	if in.Name != nil {
		name = *in.Name
	}
	return repo, name, nil
}

func (s *Service) createBlueprintTool(ctx context.Context, in createBlueprintArgs) (BlueprintPlanResult, error) {
	repo, name, err := in.source()
	if err != nil {
		if owner := core.NamedWorkspace(ctx); owner != "" {
			ctx = core.WithWorkspace(ctx, owner)
		}
		if authErr := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "apps.CreatePlannedBlueprint", core.RelCanCreate); authErr != nil {
			return BlueprintPlanResult{}, authErr
		}
		if grantErr := s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsManage, core.KeyGitView); grantErr != nil {
			return BlueprintPlanResult{}, grantErr
		}
		return BlueprintPlanResult{}, err
	}
	mode := store.BlueprintExistingCreateNew
	if in.ExistingResources != nil {
		mode = *in.ExistingResources
	}
	return s.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: name, OwnerID: core.NamedWorkspace(ctx),
		Source: RenderBlueprintSource{Repo: repo, Branch: in.Branch, Path: in.Path}, AutoSync: in.AutoSync, ExistingResources: &mode})
}

// blueprintUpdateNoOpNotice matches render-oss/render-mcp-server
// pkg/blueprint/tools.go:180 when update_blueprint receives only settings the
// Blueprint already has.
const blueprintUpdateNoOpNotice = "The Blueprint already has the supplied settings. No update was needed, and planning was skipped."

// parseMCPBlueprintID trims raw and enforces Render's exs- prefix (accepting
// bex's legacy blp- alias) before any Blueprint lookup, matching pinned
// render-oss/render-mcp-server pkg/blueprint/id.go (w9/m801, w31/516). When the
// ID is invalid, workspace authorization for relation runs first so an
// unauthorized caller receives 403 FORBIDDEN (with a denied audit row) rather
// than a 400 ahead of authorization.
func (s *Service) parseMCPBlueprintID(ctx context.Context, verb, relation, raw string) (string, error) {
	bpID, err := mcpBlueprintID(raw)
	if err == nil {
		return bpID, nil
	}
	if owner := core.NamedWorkspace(ctx); owner != "" {
		ctx = core.WithWorkspace(ctx, owner)
	}
	if authErr := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), verb, relation); authErr != nil {
		return "", authErr
	}
	return "", err
}

// mcpBlueprintID is raw trimmed, refused unless it is a Blueprint ID. Alone,
// it is the check of a call that names no workspace (mcputil.AddTool), which
// Render's handler makes before it reads the workspace and with no check of
// the caller first (w37/m971).
func mcpBlueprintID(raw string) (string, error) {
	bpID := strings.TrimSpace(raw)
	if strings.HasPrefix(bpID, "exs-") || strings.HasPrefix(bpID, "blp-") {
		return bpID, nil
	}
	return "", core.BadRequestSentence("blueprintId must be a Blueprint ID starting with exs-")
}

func checkMCPBlueprintID(in blueprintIDArgs) error {
	_, err := mcpBlueprintID(in.BlueprintID)
	return err
}

// checkSettings is update_blueprint's check of its settings, after the
// Blueprint ID: none blank, and at least one supplied.
func (in updateBlueprintArgs) checkSettings() error {
	for _, c := range []struct {
		field string
		v     *string
	}{{"name", in.Name}, {"branch", in.Branch}, {"path", in.Path}} {
		if err := blankSetting(c.v, "The "+c.field+" setting cannot be empty or contain only whitespace. Omit it to keep its current value."); err != nil {
			return err
		}
	}
	if in.Name == nil && in.Branch == nil && in.Path == nil && in.AutoSync == nil {
		return core.BadRequestSentence("Provide at least one of name, branch, path, or autoSync.")
	}
	return nil
}

// BlueprintNotRetrieved is err, from update_blueprint's lookup of its
// Blueprint, as Render's handler words it (render-mcp-server
// pkg/blueprint/tools.go updateBlueprint).
func BlueprintNotRetrieved(err error) error {
	return fmt.Errorf("The Blueprint could not be retrieved: %w. This call did not update it or start planning.", err)
}

// updateLookupError is err, from update_blueprint's lookup of bpID, with a 404
// in Render's words.
func updateLookupError(err error, bpID string) error {
	if !errors.Is(err, core.ErrNotFound) {
		return err
	}
	return BlueprintNotRetrieved(mcputil.RelayedMissing(err, mcputil.MissingByID(bpID)))
}

func (s *Service) updateBlueprintTool(ctx context.Context, in updateBlueprintArgs) (*mcp.CallToolResult, updateBlueprintResult, error) {
	bpID, err := s.parseMCPBlueprintID(ctx, AuditVerbUpdateBlueprint, core.RelCanCreate, in.BlueprintID)
	if err != nil {
		return nil, updateBlueprintResult{}, err
	}
	// The edit right is checked even when nothing changes: a no-op answer must
	// not tell a read-only member the update succeeded. This check's row is
	// the call's one row, an edit's and a no-op's alike (w37/m947).
	owner := core.NamedWorkspace(ctx)
	// Named, not derived: the tool's closure is the caller, and its name
	// ("apps.registerOnboardingMCP.func5") would be the verb recorded.
	scoped, storageID, err := s.blueprintScopeAs(ctx, AuditVerbUpdateBlueprint, core.RelCanCreate, bpID, owner)
	if err != nil {
		return nil, updateBlueprintResult{}, updateLookupError(err, bpID)
	}
	tenantID := s.resolveTenantID(scoped)
	stored, err := s.Blueprints.GetBlueprint(scoped, storageID, tenantID)
	if err != nil {
		return nil, updateBlueprintResult{}, updateLookupError(store.MapError(err), bpID)
	}
	if err := in.checkSettings(); err != nil {
		return nil, updateBlueprintResult{}, err
	}
	if in.Path != nil {
		clean, err := approvedBlueprintPath(*in.Path)
		if err != nil {
			return nil, updateBlueprintResult{}, err
		}
		in.Path = &clean
	}
	var trimmedName string
	if in.Name != nil {
		trimmedName, err = core.TrimmedLabel(*in.Name)
		if err != nil {
			return nil, updateBlueprintResult{}, err
		}
	}
	current := toBlueprintView(stored)
	branchChanged := in.Branch != nil && strings.TrimSpace(*in.Branch) != current.Branch
	pathChanged := in.Path != nil && *in.Path != current.Path
	changed := branchChanged || pathChanged ||
		(in.Name != nil && trimmedName != current.Name) || (in.AutoSync != nil && *in.AutoSync != current.AutoSync)
	out := updateBlueprintResult{Blueprint: toRenderBlueprint(current), Notices: []BlueprintNotice{}}
	if !changed {
		return mcputil.WithWarning(out, blueprintUpdateNoOpNotice), out, nil
	}
	updated, err := s.updateLoadedBlueprint(scoped, tenantID, storageID, stored, UpdateBlueprintRequest{
		Name: in.Name, AutoSync: in.AutoSync, Path: in.Path, Branch: in.Branch})
	if err != nil {
		return nil, updateBlueprintResult{}, err
	}
	out.Blueprint = toRenderBlueprint(toBlueprintView(updated))
	if branchChanged || pathChanged {
		// An unexported helper names no audit verb of its own: the plan
		// records PlanBlueprint's.
		plan, planned, err := s.planStoredBlueprint(core.WithAuditVerb(ctx, "apps.PlanBlueprint"), bpID, owner)
		if err != nil {
			out.Error = &updateBlueprintFailed{Stage: "planning", Message: fmt.Sprintf(
				"The Blueprint was updated, but no planning result is available: %v. Review the error before calling plan_blueprint again. Do not approve changes based on this response.", core.MCPError(err))}
			return nil, out, nil
		}
		// A plan with no changes settles a created Blueprint, so the answer
		// reads it as get_blueprint does next (w36/m952).
		out.Blueprint = toRenderBlueprint(toBlueprintView(planned))
		out.PlanningOutcome, out.Sync, out.Notices = &plan.PlanningOutcome, plan.Sync, plan.Notices
	}
	return nil, out, nil
}

// planningGuidance is upstream's next-step guidance for a planning outcome.
const planningGuidance = "Read planningOutcome to determine the next step: failed — inspect the errors in notices, fix and push the Blueprint file, then call plan_blueprint again (never approve a failed plan); no_changes — nothing to apply, do not call approve_blueprint; planned — sync holds the proposed changes: summarize them for the user (or share sync.dashboardUrl) and call approve_blueprint only after the user authorizes applying them."

// registerOnboardingMCP registers Render's five Blueprint tools.
func (s *Service) registerOnboardingMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_blueprint",
		Title:       "Create Blueprint",
		Description: "Create a Blueprint from a Blueprint YAML file in a public repository or one reachable through the workspace's GitHub connection, and plan its first sync. Resource changes are applied only after approval with approve_blueprint; after the first approval, later pushes deploy automatically when autoSync is enabled. All Blueprint changes are read from the remote repository: push local changes first. Returns {blueprint, planningOutcome, sync, notices}. " + planningGuidance,
		InputSchema: mcputil.InputSchema[createBlueprintArgs](
			mcputil.PropEnum("existingResources", store.BlueprintExistingAdopt, store.BlueprintExistingCreateNew),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createBlueprintArgs) (*mcp.CallToolResult, BlueprintPlanResult, error) {
		res, err := s.createBlueprintTool(ctx, in)
		return nil, res, withRepoAccessHint(err)
	}, func(in createBlueprintArgs) error { _, _, err := in.source(); return err })
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_blueprint",
		Title:       "Get Blueprint details",
		Description: "Retrieve a Blueprint's settings and status, with the IDs of the resources it manages (the REST GET /v1/blueprints/{blueprintId} object). The status stays \"created\" until the first sync is approved. Do not use the status alone to judge service health or whether infrastructure matches the file; use plan_blueprint for that. This tool creates no plan and applies nothing.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in blueprintIDArgs) (*mcp.CallToolResult, blueprintDetail, error) {
		bpID, err := s.parseMCPBlueprintID(ctx, "apps.GetBlueprintByID", core.RelCanView, in.BlueprintID)
		if err != nil {
			return nil, blueprintDetail{}, err
		}
		v, err := s.GetBlueprintByID(ctx, bpID, core.NamedWorkspace(ctx))
		if err != nil {
			return nil, blueprintDetail{}, mcputil.RelayedMissing(err, mcputil.MissingByID(bpID))
		}
		return nil, toBlueprintDetail(v), nil
	}, checkMCPBlueprintID)
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "plan_blueprint",
		Title:       "Plan Blueprint sync",
		Description: "Preview infrastructure changes for an existing Blueprint using its configured branch and Blueprint file path; push local changes first. Planning applies nothing: review the plan with the user before calling approve_blueprint, even when auto-sync is enabled. Returns {planningOutcome, sync, notices}. " + planningGuidance,
		Annotations: mcputil.NonDestructiveAnnotations(false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in blueprintIDArgs) (*mcp.CallToolResult, BlueprintPlanResult, error) {
		bpID, err := s.parseMCPBlueprintID(ctx, "apps.PlanBlueprint", core.RelCanCreate, in.BlueprintID)
		if err != nil {
			return nil, BlueprintPlanResult{}, err
		}
		res, err := s.PlanBlueprint(ctx, bpID, core.NamedWorkspace(ctx))
		return nil, res, mcputil.RelayedMissingKind(err, "blueprint", mcputil.MissingByID(bpID))
	}, checkMCPBlueprintID)
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "approve_blueprint",
		Title:       "Approve Blueprint sync",
		Description: "Approve and apply the Blueprint's newest planned sync after confirming that planning succeeded; approval can update existing resources. Call it only after the user authorizes applying the reviewed plan. Supply a user-provided value in manualEnvVars for every entry in sync.requiredManualEnvVars; never invent a value (they appear as plaintext in the agent context — the user can instead approve through POST /v1/blueprints/{blueprintId}/approve or the dashboard). Pass the reviewed plan's sync.id as syncId, so a plan that replaced it meanwhile is refused rather than applied. Refused when the newest sync failed planning or is not awaiting approval. A planned sync not approved within 24 hours is deleted; call plan_blueprint again. Returns the approved sync, before its deployments finish.",
		InputSchema: mcputil.InputSchema[approveBlueprintArgs](
			mcputil.PropItemEnum("manualEnvVars", "serviceType", ManualEnvVarServiceTypes...),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in approveBlueprintArgs) (*mcp.CallToolResult, ApprovedSync, error) {
		bpID, err := s.parseMCPBlueprintID(ctx, "apps.ApproveBlueprint", core.RelCanCreate, in.BlueprintID)
		if err != nil {
			return nil, ApprovedSync{}, err
		}
		supplied, err := in.supplied()
		if err != nil {
			return nil, ApprovedSync{}, err
		}
		res, err := s.approveBlueprintAsSent(ctx, bpID, core.NamedWorkspace(ctx), in.SyncID, supplied)
		return nil, res, mcputil.RelayedMissingKind(err, "blueprint", mcputil.MissingByID(bpID))
	}, func(in approveBlueprintArgs) error {
		if _, err := mcpBlueprintID(in.BlueprintID); err != nil {
			return err
		}
		_, err := in.supplied()
		return err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_blueprint",
		Title:       "Update Blueprint",
		Description: "Update a Blueprint's name, Git branch, Blueprint file path, or auto-sync setting; omitted settings keep their values, and blank values are refused. If every supplied value already matches, the Blueprint is returned unchanged and no plan is created. Changing the branch or path also creates a plan (from the remote repository: push first); changing only the name or auto-sync does not. Returns {blueprint, planningOutcome, sync, notices, error}: planningOutcome and error both null means planning was skipped; a non-null error means the Blueprint was updated but no plan is available. " + planningGuidance,
		InputSchema: mcputil.InputSchema[updateBlueprintArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateBlueprintArgs) (*mcp.CallToolResult, updateBlueprintResult, error) {
		return s.updateBlueprintTool(ctx, in)
	}, func(in updateBlueprintArgs) error {
		if _, err := mcpBlueprintID(in.BlueprintID); err != nil {
			return err
		}
		return in.checkSettings()
	})
}

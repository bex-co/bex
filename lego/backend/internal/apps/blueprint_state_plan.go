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
	"errors"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintActionPlan returns an authorized current-state plan when the
// complete non-secret state needed to make one is available. An absent env
// group is a create; an existing one is an update only when the apply would
// write one of its variables, which the plan learns without reading the
// values out (planEnvGroupVars).
//
// It first turns st's copies as current state does (currentStateCopyProblems),
// so the plan a create or a sync records names a copy the apply reads live,
// as validate's does (w4/778). The turn's refusals are left to
// validateBlueprintServices, which every validation and apply runs.
func (s *Service) blueprintActionPlan(ctx context.Context, ir BlueprintIR, st parsedStack, blueprintID string, snap *workspaceSnapshot) (BlueprintPlan, bool, error) {
	if s.Client == nil || (len(st.envGroups) > 0 && s.EnvGroups == nil) {
		if err := checkBlueprintDatabaseCreates(st); err != nil {
			return BlueprintPlan{}, false, err
		}
		if err := checkBlueprintKeyValueCreates(st); err != nil {
			return BlueprintPlan{}, false, err
		}
		return BlueprintPlan{}, false, checkBlueprintEnvGroupCreates(st)
	}
	// A Postgres or Key Value this Blueprint manages is read by its claim's
	// id under its declared name, renamed outside the file or not, so it
	// plans the update that renames it back, never a second create (w33/m959).
	if err := snap.followBlueprintDatastores(ctx, blueprintID, st); err != nil {
		return BlueprintPlan{}, false, err
	}
	if len(st.services) > 0 {
		services, err := snap.services(ctx)
		if err != nil {
			return BlueprintPlan{}, false, err
		}
		if _, err := s.currentStateCopyProblems(ctx, st, services); err != nil {
			return BlueprintPlan{}, false, err
		}
	}
	resolver, err := newBlueprintActionResolver(ctx, s, st, snap)
	if err != nil {
		return BlueprintPlan{}, false, err
	}
	resolver.blueprintID = blueprintID
	if err := resolver.followRenamedEnvGroups(ctx, blueprintID); err != nil {
		return BlueprintPlan{}, false, err
	}
	plan, err := PlanBlueprintIR(ctx, ir, resolver)
	if err != nil {
		return BlueprintPlan{}, false, err
	}
	if err := resolver.planGroupRedeploys(ctx, plan.Actions); err != nil {
		return BlueprintPlan{}, false, err
	}
	if err := resolver.refuseStackMaintenancePages(ctx); err != nil {
		return BlueprintPlan{}, false, err
	}
	if err := resolver.refuseMisscopedGroupLinks(ctx); err != nil {
		return BlueprintPlan{}, false, err
	}
	if err := resolver.refuseHalfMoves(ctx, plan.Actions); err != nil {
		return BlueprintPlan{}, false, err
	}
	// The apply writes the environments before any resource placed in them.
	environments, err := resolver.planEnvironments(ctx)
	if err != nil {
		return BlueprintPlan{}, false, err
	}
	plan.Actions = append(environments, plan.Actions...)
	detached, err := s.blueprintDetachments(ctx, s.resolveTenantID(ctx), blueprintID, st, func() (*blueprintActionResolver, error) { return resolver, nil })
	if err != nil {
		return BlueprintPlan{}, false, err
	}
	for _, resource := range detached {
		plan.Actions = append(plan.Actions, blueprintDetachAction(resource))
	}
	return plan, true, nil
}

// blueprintDetachAction is a plan's action for a resource the manifest no
// longer names: the plan shows it, and a sync records it (w3/m678).
func blueprintDetachAction(resource blueprintDetachment) BlueprintPlanAction {
	action := BlueprintPlanAction{Operation: BlueprintPlanDetach, Kind: resource.kind, Name: resource.Name, ResourceID: resource.ID,
		Message: "Stops being managed by this blueprint; continues running and may incur charges."}
	if resource.kind == BlueprintResourceService {
		action.ServiceType = effectiveType(resource.Type)
	}
	return action
}

type blueprintActionResolver struct {
	services        map[string]*appv1alpha1.App
	servicesLoaded  bool
	databases       map[string]*appv1alpha1.Database
	databasesLoaded bool
	keyValues       map[string]*appv1alpha1.KeyValue
	keyValuesLoaded bool
	envGroups       map[string]string
	envGroupsLive   map[string]string
	envGroupsLoaded bool
	// envGroupRenames are the declared groups this Blueprint applied that
	// were renamed outside the file since: each resolves to its claimed group,
	// which the sync renames back (w8/382).
	envGroupRenames map[string]blueprintEnvGroupRename
	// buildSources are the workspace's build source carriers by name; links
	// resolves each service's buildSource name (nil: one the apply creates).
	buildSources map[string]*appv1alpha1.App
	links        map[string]*appv1alpha1.App
	parsed       parsedStack
	// service resolves a source switch's branch as the apply does (w8/m80).
	service *Service
	// snap reads the workspace's projects and environments for the moves.
	snap *workspaceSnapshot
	// freeDatabaseRefusals refuses, by declared name, each database the file
	// creates on free or moves onto it that the workspace's one free slot
	// cannot take, judged on the whole file (blueprintFreeDatabaseRefusals).
	freeDatabaseRefusals map[string]error
	// freeKeyValueRefusals is the databases' rule's Key Value twin: each
	// store the file creates on free or moves onto it that the workspace's
	// one free store slot cannot take, judged on the whole file
	// (blueprintFreeKeyValueRefusals).
	freeKeyValueRefusals map[string]error
	// blueprintID is the Blueprint the plan is for, "" for one not created
	// yet; owners and envGroupClaims, read once, say which existing
	// resources it already manages (associates).
	blueprintID    string
	owners         map[store.BlueprintResourceKey]string
	envGroupClaims map[string]string
	ownersLoaded   bool
	// envReaders memoizes readsEnvValues, keyed by buildSource.
	envReaders map[bool]bool
	// latestCommits memoizes latestCommit.
	latestCommits map[string]string
	// exit is the apply's environment exit guard, loaded once a move needs it
	// (refuseEnvironmentExit).
	exit core.EnvironmentExitGuard
	// finals is the App the sync leaves each declared service as, a create's
	// approximated from its declaration (refuseStackMaintenancePages).
	finals map[string]*appv1alpha1.App
	// groupVarWrites are the existing groups whose variables the plan lists
	// as written, by declared name, each mapped to whether the plan read the
	// group's values to know it (planEnvGroupVars). ownDeploys are the
	// existing services whose own entry opens a deploy, which a changed
	// group's roll skips (planGroupRedeploys).
	groupVarWrites map[string]bool
	ownDeploys     map[string]bool
}

// readsEnvValues reports whether the plan's caller may read the values it
// compares a file's env literals with: a service's under canReadManifest's
// rule, a build source's under its own key grant (canReadEnvValues). Asked
// once per plan for each kind.
func (r *blueprintActionResolver) readsEnvValues(ctx context.Context, buildSource bool) bool {
	if r.service == nil || r.service.Base == nil {
		return true
	}
	if reads, asked := r.envReaders[buildSource]; asked {
		return reads
	}
	reads := r.service.canReadEnvValues(ctx, buildSource)
	if r.envReaders == nil {
		r.envReaders = map[bool]bool{}
	}
	r.envReaders[buildSource] = reads
	return reads
}

// envValuesUnread names, on an existing service's or build source's action,
// the declared literals a plan whose caller may not read the stored values
// lists as changed (maskedEnvLiterals): whether each matches is itself a fact
// about the value (w34-routine/219).
func envValuesUnread(literals map[string]string) string {
	names := core.SortedKeys(literals)
	if len(names) == 1 {
		return "may change environment variable " + names[0] + " (this plan cannot read its value)"
	}
	return "may change environment variables " + strings.Join(names, ", ") + " (this plan cannot read their values)"
}

// maskedEnvLiterals is env with the plain value of each variable named in
// literals blanked, for a plan whose caller may not read the values: the
// file's literal and the stored value then compare alike whether or not they
// match, so a right and a wrong guess plan the same (w34-routine/219). Which
// names are present, and every reference, still compare as before. env is
// never written.
func maskedEnvLiterals(env []appv1alpha1.EnvVar, literals map[string]string) []appv1alpha1.EnvVar {
	masked := slices.Clone(env)
	for i := range masked {
		if _, literal := literals[masked[i].Name]; literal && masked[i].ValueFrom == nil {
			masked[i].Value = ""
		}
	}
	return masked
}

func newBlueprintActionResolver(ctx context.Context, s *Service, parsed parsedStack, snap *workspaceSnapshot) (*blueprintActionResolver, error) {
	resolver := &blueprintActionResolver{
		services:  map[string]*appv1alpha1.App{},
		databases: map[string]*appv1alpha1.Database{},
		keyValues: map[string]*appv1alpha1.KeyValue{},
		envGroups: map[string]string{},
		parsed:    parsed,
		service:   s,
		snap:      snap,
	}
	if len(parsed.envGroups) > 0 {
		groups, err := s.EnvGroups.GroupIDsByName(ctx)
		if err != nil {
			return nil, err
		}
		resolver.envGroups = maps.Clone(groups)
		resolver.envGroupsLive = groups
		resolver.envGroupsLoaded = true
	}
	if len(parsed.services) > 0 || parsed.linksBuildSources() || parsed.referencesServices() {
		if _, err := resolver.liveServices(ctx); err != nil {
			return nil, err
		}
	}
	if parsed.linksBuildSources() || len(parsed.buildSources) > 0 {
		var err error
		if resolver.buildSources, err = snap.buildSources(ctx); err != nil {
			return nil, err
		}
		if resolver.links, err = blueprintBuildSourceLinks(parsed, resolver.buildSources); err != nil {
			return nil, err
		}
	}
	if len(parsed.databases) > 0 || parsed.referencesDatabases() {
		if _, err := resolver.liveDatabases(ctx); err != nil {
			return nil, err
		}
	}
	if len(parsed.databases) > 0 {
		freeSlots, err := snap.freeDatabaseSlots(ctx)
		if err != nil {
			return nil, err
		}
		resolver.freeDatabaseRefusals = blueprintFreeDatabaseRefusals(parsed.databases, func(name string) *appv1alpha1.Database {
			return resolver.databases[name]
		}, freeSlots)
	}
	if len(parsed.keyValues) > 0 || parsed.referencesKeyValues() {
		if _, err := resolver.liveKeyValues(ctx); err != nil {
			return nil, err
		}
	}
	if len(parsed.keyValues) > 0 {
		freeKeyValueSlots, err := snap.freeKeyValueSlots(ctx)
		if err != nil {
			return nil, err
		}
		resolver.freeKeyValueRefusals = blueprintFreeKeyValueRefusals(parsed.keyValues, func(name string) *appv1alpha1.KeyValue {
			return resolver.keyValues[name]
		}, freeKeyValueSlots)
	}
	return resolver, nil
}

func (r *blueprintActionResolver) liveServices(ctx context.Context) (map[string]*appv1alpha1.App, error) {
	if r.servicesLoaded {
		return r.services, nil
	}
	if r.snap == nil {
		return r.services, nil
	}
	services, err := r.snap.services(ctx)
	if err != nil {
		return nil, err
	}
	r.services = services
	r.servicesLoaded = true
	return r.services, nil
}

func (r *blueprintActionResolver) liveDatabases(ctx context.Context) (map[string]*appv1alpha1.Database, error) {
	if r.databasesLoaded {
		return r.databases, nil
	}
	if r.snap == nil {
		return r.databases, nil
	}
	databases, err := r.snap.databases(ctx)
	if err != nil {
		return nil, err
	}
	tenantID, scoped := r.service.Tenant(ctx)
	for i := range databases.Items {
		database := &databases.Items[i]
		if scoped && database.Labels[core.LabelTenant] != tenantID {
			continue
		}
		if _, duplicate := r.databases[database.Spec.Name]; duplicate {
			return nil, fmt.Errorf("%w: database name %q is already used more than once in this workspace", core.ErrConflict, database.Spec.Name)
		}
		r.databases[database.Spec.Name] = database
	}
	r.databasesLoaded = true
	return r.databases, nil
}

func (r *blueprintActionResolver) liveKeyValues(ctx context.Context) (map[string]*appv1alpha1.KeyValue, error) {
	if r.keyValuesLoaded {
		return r.keyValues, nil
	}
	if r.snap == nil {
		return r.keyValues, nil
	}
	keyValues, err := r.snap.keyValues(ctx)
	if err != nil {
		return nil, err
	}
	tenantID, scoped := r.service.Tenant(ctx)
	for i := range keyValues.Items {
		keyValue := &keyValues.Items[i]
		if scoped && keyValue.Labels[core.LabelTenant] != tenantID {
			continue
		}
		if _, duplicate := r.keyValues[keyValue.Spec.Name]; duplicate {
			return nil, fmt.Errorf("%w: key-value name %q is already used more than once in this workspace", core.ErrConflict, keyValue.Spec.Name)
		}
		r.keyValues[keyValue.Spec.Name] = keyValue
	}
	r.keyValuesLoaded = true
	return r.keyValues, nil
}

// liveDatastoreName is the name the Postgres or Key Value id has now, and
// whether it exists in the acting workspace.
func (r *blueprintActionResolver) liveDatastoreName(ctx context.Context, kind store.BlueprintClaimKind, id string) (string, bool, error) {
	if kind == store.BlueprintClaimDatabase {
		databases, err := r.liveDatabases(ctx)
		if err != nil {
			return "", false, err
		}
		for _, database := range databases {
			if database.Name == id {
				return r.snap.liveDatastoreName(kind, id, database.Spec.Name), true, nil
			}
		}
		return "", false, nil
	}
	keyValues, err := r.liveKeyValues(ctx)
	if err != nil {
		return "", false, err
	}
	for _, keyValue := range keyValues {
		if keyValue.Name == id {
			return r.snap.liveDatastoreName(kind, id, keyValue.Spec.Name), true, nil
		}
	}
	return "", false, nil
}

// followRenamedEnvGroups resolves each declared group that blueprintID applied
// and someone renamed since to that group, as the apply does.
func (r *blueprintActionResolver) followRenamedEnvGroups(ctx context.Context, blueprintID string) error {
	renames, err := r.service.renamedBlueprintEnvGroups(ctx, blueprintID, r.parsed.envGroups, r.envGroups)
	if err != nil {
		return err
	}
	for name, renamed := range renames {
		r.envGroups[name] = renamed.id
	}
	r.envGroupRenames = renames
	return nil
}

// liveEnvGroups returns the acting workspace's current env groups as live
// name → id, untouched by followRenamedEnvGroups' declared-name aliases.
func (r *blueprintActionResolver) liveEnvGroups(ctx context.Context) (map[string]string, error) {
	if r.envGroupsLoaded {
		return r.envGroupsLive, nil
	}
	if len(r.envGroups) > 0 {
		return r.envGroups, nil
	}
	if r.service == nil || r.service.EnvGroups == nil {
		return nil, nil
	}
	groups, err := r.service.EnvGroups.GroupIDsByName(ctx)
	if err != nil {
		return nil, err
	}
	r.envGroupsLive = groups
	r.envGroupsLoaded = true
	return groups, nil
}

// liveEnvGroupName is the name the group declared as name has now.
func (r *blueprintActionResolver) liveEnvGroupName(name string) string {
	if renamed, ok := r.envGroupRenames[name]; ok {
		return renamed.current
	}
	return name
}

// liveBuildSources lazily loads the acting workspace's build source carriers
// by live display name when a manifest drops its last buildSources entry.
func (r *blueprintActionResolver) liveBuildSources(ctx context.Context) (map[string]*appv1alpha1.App, error) {
	if r.buildSources == nil && r.snap != nil {
		bs, err := r.snap.buildSources(ctx)
		if err != nil {
			return nil, err
		}
		r.buildSources = bs
	}
	return r.buildSources, nil
}

func (r *blueprintActionResolver) ResolveBlueprintResource(ctx context.Context, kind BlueprintResourceKind, name string) (BlueprintCurrentResource, bool, error) {
	switch kind {
	case BlueprintResourceService:
		services, err := r.liveServices(ctx)
		if err != nil {
			return BlueprintCurrentResource{}, false, err
		}
		app, ok := services[name]
		if !ok {
			return BlueprintCurrentResource{}, false, nil
		}
		id := store.ManagedAppID(app.Labels)
		if id == "" {
			id = app.Name
		}
		return BlueprintCurrentResource{ID: id}, true, nil
	case BlueprintResourcePostgres:
		databases, err := r.liveDatabases(ctx)
		if err != nil {
			return BlueprintCurrentResource{}, false, err
		}
		database, ok := databases[name]
		if !ok {
			return BlueprintCurrentResource{}, false, nil
		}
		return BlueprintCurrentResource{ID: database.Name}, true, nil
	case BlueprintResourceKeyValue:
		keyValues, err := r.liveKeyValues(ctx)
		if err != nil {
			return BlueprintCurrentResource{}, false, err
		}
		keyValue, ok := keyValues[name]
		if !ok {
			return BlueprintCurrentResource{}, false, nil
		}
		return BlueprintCurrentResource{ID: keyValue.Name}, true, nil
	case BlueprintResourceEnvVarGroup:
		groupID, ok := r.envGroups[name]
		return BlueprintCurrentResource{ID: groupID}, ok, nil
	case BlueprintResourceBuildSource:
		bs, err := r.liveBuildSources(ctx)
		if err != nil {
			return BlueprintCurrentResource{}, false, err
		}
		carrier, ok := bs[name]
		if !ok {
			return BlueprintCurrentResource{}, false, nil
		}
		return BlueprintCurrentResource{ID: core.AppPublicID(carrier)}, true, nil
	default:
		return BlueprintCurrentResource{}, false, nil
	}
}

// checkBlueprintServicePlanGates runs the plan admission a Blueprint's service
// write meets on every create and update, in the plan, validate
// (validateBlueprintService) and the apply (applyStackService) alike: the
// Scale-workspace inbound-rules gate, the merged-plan gate on Free's limits
// below, the Pro-workspace autoscaling gate, and the Free instance hours a
// new Free web service needs (w4/m725). Each degrades open where its input
// is missing, exactly as the write path does, so the verdicts agree there
// too. current is the existing App, nil on create: a re-sent rule, an
// unchanged policy on an eligible plan or a service already on Free stays
// allowed. fields is the file's declared service fields, so the count gate judges the merged outcome
// (a field the file omits keeps the live value) rather than the
// create-equivalent want alone.
func (s *Service) checkBlueprintServicePlanGates(ctx context.Context, want appv1alpha1.AppSpec, current *appv1alpha1.App, fields map[string]BlueprintField) error {
	tenantID := s.resolveTenantID(ctx)
	if err := s.requireServiceInboundRules(ctx, tenantID, want, current); err != nil {
		return err
	}
	if err := checkBlueprintKeptPlanGate(want, current, fields); err != nil {
		return err
	}
	if err := s.requireAutoscalingPlan(ctx, tenantID, want.Autoscaling, current, "scaling"); err != nil {
		return err
	}
	return s.requireFreeHoursLeft(ctx, tenantID, want, current)
}

// blueprintKeptTier is the compute tier a declared service runs on after the
// apply: the one its entry declares, or, when the entry leaves plan out, the
// one an existing service keeps (Render: "Render retains the current compute
// plan for an existing service"). declared is the tier the entry's spec
// reads, the create default when plan is omitted; current is nil for a
// service the apply creates.
func blueprintKeptTier(declared string, current *appv1alpha1.App, fields map[string]BlueprintField) string {
	if _, planned := fields["plan"]; planned || current == nil {
		return declared
	}
	return current.Spec.Tier
}

// checkBlueprintKeptPlanGate judges each plan-gated field a Blueprint update
// declares (the instance count, the scaling block, the pre-deploy command and
// Maintenance Mode) against the service's merged target plan: the file's
// declared plan, or current.Spec.Tier when the file omits plan.
//
// The create-equivalent want alone cannot judge an update: an omitted plan
// reads as the paid default there, so a file that omits plan while setting
// numInstances > 1, scaling, a preDeployCommand or maintenanceMode on an
// existing free service bypassed specFromCreate's free-plan checks and stored
// an over-cap count, active autoscaling, a paid-only command or a paid-only
// maintenance page on Free (w5/m931). Each is refused with the sentence an
// explicit plan: free gets, so its error lands on the same field. Unlike
// save-only PATCH/Scale/SetAutoscaling (w6/m795), a Blueprint sync deploys
// spec changes (AnnotationReleaseGeneration + recordRelease), so
// upgrading plan: free -> starter together with numInstances or scaling in
// one render.yaml commit stays allowed while the operator's clampReplicas and
// autoscalingEnabled keep holding Free via App.RunningTier() until the paid
// release serves. A create (current nil, judged by specFromCreate already)
// and updates that declare none of these fields skip this gate.
func checkBlueprintKeptPlanGate(want appv1alpha1.AppSpec, current *appv1alpha1.App, fields map[string]BlueprintField) error {
	if current == nil {
		return nil
	}
	declared := func(name string) bool {
		_, ok := fields[name]
		return ok
	}
	tier := blueprintKeptTier(want.Tier, current, fields)
	if declared("numInstances") {
		if err := checkInstanceCap("numInstances", tier, want.Replicas); err != nil {
			return err
		}
	}
	if declared("scaling") && autoscalingOn(want.Autoscaling) && !core.PaidPlan(tier) {
		return fmt.Errorf("%w: autoscaling requires a paid compute plan", core.ErrBadRequest)
	}
	if declared("preDeployCommand") {
		if err := checkPreDeployPlan(tier, want.PreDeployCommand); err != nil {
			return err
		}
	}
	if declared("maintenanceMode") && want.MaintenanceMode != nil {
		mode := maintenanceModeView(want.MaintenanceMode)
		if err := validateMaintenanceEligibility(effectiveType(want.Type), tier, &mode); err != nil {
			return err
		}
	}
	return nil
}

// PlanBlueprintResource plans one declaration against what exists now. An
// existing resource no Blueprint manages yet is associated with this one, as
// Render's plan captures it ("Associate <type> <name> with this Blueprint"):
// on its own when nothing else changes, beside the update when something does
// (w36/m950).
func (r *blueprintActionResolver) PlanBlueprintResource(ctx context.Context, resource BlueprintResourceIR, current BlueprintCurrentResource, exists bool) (BlueprintPlanAction, error) {
	action, err := r.planBlueprintResource(ctx, resource, current, exists)
	if err != nil || !exists || (action.Operation != BlueprintPlanNoop && action.Operation != BlueprintPlanUpdate) {
		return action, err
	}
	associates, err := r.associates(ctx, resource.Kind, resource.Name)
	if err != nil || !associates {
		return action, err
	}
	if action.Operation == BlueprintPlanNoop {
		action.Operation = BlueprintPlanAssociate
	} else {
		action.Associate = true
	}
	return action, nil
}

// associates reports whether applying the plan brings the existing resource
// kind/name under this Blueprint: no Blueprint manages it
// (blueprintResourceOwner) until the apply's stamp (stampBlueprintOwnership).
// One another Blueprint manages is the ownership check's to refuse, not this
// plan's to associate. Env groups are not exclusive (blueprint_env_group_claims), so a
// group is associated whenever this Blueprint has not applied it. Without a
// Blueprint store nothing can manage a resource, so nothing is associated.
func (r *blueprintActionResolver) associates(ctx context.Context, kind BlueprintResourceKind, name string) (bool, error) {
	if r.service == nil || r.service.Blueprints == nil {
		return false, nil
	}
	if !r.ownersLoaded {
		tenantID := r.service.blueprintTenantID(ctx)
		if r.snap != nil && r.snap.tenantID != "" {
			tenantID = r.snap.tenantID
		}
		r.owners = r.service.blueprintResourceOwners(ctx, tenantID)
		if r.blueprintID != "" && len(r.parsed.envGroups) > 0 {
			claims, err := r.service.Blueprints.BlueprintEnvGroupClaims(ctx, tenantID, r.blueprintID)
			if err != nil {
				return false, fmt.Errorf("reading the Blueprint's env group claims: %w", err)
			}
			r.envGroupClaims = claims
		}
		r.ownersLoaded = true
	}
	var claimKind store.BlueprintClaimKind
	var labels map[string]string
	switch kind {
	case BlueprintResourceEnvVarGroup:
		claimed, ok := r.envGroupClaims[name]
		return !ok || claimed != r.envGroups[name], nil
	case BlueprintResourceService:
		claimKind = store.BlueprintClaimService
		if app := r.services[name]; app != nil {
			labels = app.Labels
		}
	case BlueprintResourcePostgres:
		claimKind = store.BlueprintClaimDatabase
		if database := r.databases[name]; database != nil {
			labels = database.Labels
		}
	case BlueprintResourceKeyValue:
		claimKind = store.BlueprintClaimKeyValue
		if keyValue := r.keyValues[name]; keyValue != nil {
			labels = keyValue.Labels
		}
	case BlueprintResourceBuildSource:
		claimKind = store.BlueprintClaimBuildSource
		if carrier := r.buildSources[name]; carrier != nil {
			labels = carrier.Labels
		}
	default:
		return false, nil
	}
	return blueprintResourceOwner(r.owners, r.blueprintID, claimKind, name, labels[core.LabelBlueprint]) == "", nil
}

//nolint:gocyclo // one judgment per resource kind and action; w22/m1210 dropped its split, which closes no gap by itself
func (r *blueprintActionResolver) planBlueprintResource(ctx context.Context, resource BlueprintResourceIR, current BlueprintCurrentResource, exists bool) (BlueprintPlanAction, error) {
	action := BlueprintPlanAction{Kind: resource.Kind, Name: resource.Name, SourcePath: resource.SourcePath, ResourceID: current.ID}
	if !exists {
		if resource.Kind == BlueprintResourcePostgres {
			db, ok := parsedBlueprintDatabase(r.parsed, resource.Name)
			if !ok {
				return BlueprintPlanAction{}, fmt.Errorf("compiled database is missing")
			}
			if err := postgres.CheckNewDatabase(db.spec); err != nil {
				return BlueprintPlanAction{}, blueprintDatabaseResourceError(resource.Name, blueprintDatabaseAdmissionConflict(err, db.fields))
			}
			if err := r.freeDatabaseRefusals[resource.Name]; err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
			}
			action.Plan = cmp.Or(db.spec.Plan, "free")
		}
		if resource.Kind == BlueprintResourceEnvVarGroup {
			group, ok := parsedBlueprintEnvGroup(r.parsed, resource.Name)
			if !ok {
				return BlueprintPlanAction{}, fmt.Errorf("compiled env group is missing")
			}
			if err := checkNewEnvGroupQuota(group); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
			}
		}
		if resource.Kind == BlueprintResourceKeyValue {
			kv, ok := parsedBlueprintKeyValue(r.parsed, resource.Name)
			if !ok {
				return BlueprintPlanAction{}, fmt.Errorf("compiled key value is missing")
			}
			// Paused tiers and durable persistence on a new in-memory Free
			// store are refused here as the apply refuses them (applyKeyValue /
			// planStackKeyValue): without this the plan shows a create the sync
			// only refuses after writing sibling resources. Downgrades and
			// external access are update-only judgments on both sides, so a
			// create judges neither here either.
			if err := checkNewKeyValue(kv); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
			}
			// A free create meets the one-free rule the move onto free
			// meets, judged on the workspace the whole file leaves.
			if err := r.freeKeyValueRefusals[resource.Name]; err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
			}
			action.Plan = cmp.Or(kv.spec.Plan, "free")
		}
		// A create the apply would refuse for a paid-tier feature is a plan
		// refusal, not a create: validate and the apply run these gates on
		// every service write (validateBlueprintService, applyStackService).
		// A spec that does not build is left to those stages, which report
		// the spec error; the gates below need the built spec to judge.
		if resource.Kind == BlueprintResourceService {
			if svc, ok := parsedBlueprintService(r.parsed, resource.Name); ok {
				if r.service != nil {
					if want, err := blueprintReadSpec(ctx, svc.req); err == nil {
						if err := r.service.checkBlueprintServicePlanGates(ctx, want, nil, nil); err != nil {
							return BlueprintPlanAction{}, blueprintServiceResourceError(resource, err)
						}
						// The hosts it claims, under the name the create
						// will give it.
						if tenantID := r.service.resolveTenantID(ctx); tenantID != "" {
							created := &appv1alpha1.App{Spec: want}
							created.Name, created.Namespace = core.CRName(tenantID, resource.Name), r.service.AppNamespace(tenantID)
							r.plannedFinal(resource.Name, created)
						}
					}
				}
				svcType := effectiveType(svc.req.Type)
				action.DisplayName = svc.displayName
				action.ServiceType = svcType
				action.Plan = effectiveBlueprintServicePlan(svcType, svc.req.Plan)
				action.BuildSource = svc.req.blueprintBuildSource
				if len(svc.generatedCopies) > 0 {
					action.Message = generatedCopyMessage(svc.generatedCopies)
				}
			}
		}
		action.Operation = BlueprintPlanCreate
		return action, nil
	}
	switch resource.Kind {
	case BlueprintResourceBuildSource:
		return r.planBlueprintBuildSource(ctx, resource, action)
	case BlueprintResourceService:
		svc, ok := parsedBlueprintService(r.parsed, resource.Name)
		if !ok {
			return BlueprintPlanAction{}, fmt.Errorf("compiled service is missing")
		}
		if err := refuseServiceTypeChange(r.services[resource.Name].Spec.Type, svc.req.Type); err != nil {
			return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
		}
		var refsPending bool
		var err error
		if svc.req, refsPending, err = r.withPlannedRefs(svc); err != nil {
			return BlueprintPlanAction{}, err
		}
		want, err := blueprintReadSpec(ctx, withCurrentSettings(svc.req, r.services[resource.Name]))
		if err != nil {
			return BlueprintPlanAction{}, err
		}
		action.DisplayName = svc.displayName
		action.ServiceType = effectiveType(want.Type)
		want.BuildSource = desiredBuildSourceLink(svc, r.links)
		// The sync refuses a paid-tier feature the workspace plan does not
		// include, as validate and the apply do (validateBlueprintService,
		// applyStackService run the same gates on the same spec): a plan
		// that promised the change would approve what the apply refuses.
		if r.service != nil {
			if err := r.service.checkBlueprintServicePlanGates(ctx, want, r.services[resource.Name], svc.fields); err != nil {
				return BlueprintPlanAction{}, blueprintServiceResourceError(resource, err)
			}
		}
		// The sync checks an existing service's link to a workspace build
		// source as PATCH buildSourceId does (blueprintServiceLink), so the
		// plan refuses what the sync would. A source this file declares was
		// checked at parse against its declared runtime (w3/069).
		if carrier := r.links[svc.req.blueprintBuildSource]; carrier != nil && r.service != nil {
			if _, declared := parsedBlueprintBuildSource(r.parsed, svc.req.blueprintBuildSource); !declared {
				req := svc.req
				req.BuildSourceID = core.AppPublicID(carrier)
				if _, err := r.service.blueprintServiceLink(ctx, req, svc.fields, r.services[resource.Name]); err != nil {
					return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
				}
			}
		}
		// The sync's own hook reconciliation, so a completed legacy hook does
		// not plan a change the apply never makes (w8/m63).
		initialDeployHookState(svc.req, r.services[resource.Name], &want)
		if err := r.service.resolveBlueprintSwitchBranch(ctx, svc.req, svc.fields, r.services[resource.Name], &want); err != nil {
			return BlueprintPlanAction{}, err
		}
		// served is the live spec as the plan compares against it, the whole
		// apply and each field's probe alike. Pending domain claims — and their
		// auto-paired redirect metadata — are configured domains the serving
		// spec does not carry yet (w4/411, w22/m830): compare against the full
		// configured set so repeat plans report noop across pending, half-
		// verified, and verified states while redirect changes still plan an update.
		served := r.services[resource.Name].Spec
		if r.service != nil {
			var err error
			served, err = r.service.configuredDomainSpec(ctx, r.services[resource.Name])
			if err != nil {
				return BlueprintPlanAction{}, err
			}
			r.service.pruneUnpairableSiblings(&want, r.service.ownPlatformHost(r.services[resource.Name]))
		}
		// A caller who may not read the service's values compares no literal
		// with them: both sides are masked, and every declared literal is
		// listed as a possible change below (w34-routine/219).
		current := r.services[resource.Name]
		recordChanged, released := blueprintEnvRecordChange(current, svc.ownedEnvNames())
		_, declaresEnv := svc.fields["envVars"]
		readable := true
		if declaresEnv || recordChanged {
			verbCtx, ref := stackServiceTarget(ctx, current)
			readable = r.readsEnvValues(ctx, false) && r.service.canReadServiceEnvKeys(verbCtx, ref)
		}
		writes := plannedEnvWrite{unread: !readable}
		masked := len(svc.req.blueprintLiterals) > 0 && !readable
		if masked {
			served.Env = maskedEnvLiterals(served.Env, svc.req.blueprintLiterals)
			want.Env = maskedEnvLiterals(want.Env, svc.req.blueprintLiterals)
		} else if readable {
			writes.held, err = r.service.dropStoreHeldEnv(ctx, current, &want, svc.req.blueprintLiterals, svc.fields)
			if err != nil {
				return BlueprintPlanAction{}, err
			}
		}
		probe := *served.DeepCopy()
		changed, err := ApplyBlueprintServiceSpec(&probe, want, svc.fields)
		if err != nil {
			return BlueprintPlanAction{}, blueprintServiceResourceError(resource, err)
		}
		if changed {
			action.Operation = BlueprintPlanUpdate
			// The probes run over the applied set, as the build-source plan
			// does: x-bex.builder is lifted onto svc.fields and never a
			// top-level resource field, so probing the raw set could move
			// the strategy without naming the builder.
			action.ChangedFields = blueprintPlanFieldChanges(blueprintServiceProbePaths(svc.fields), func(name string) (bool, error) {
				probe := *served.DeepCopy()
				return probeBlueprintServiceSpec(&probe, want, svc.fields, name)
			})
			enrichServiceFieldChanges(action.ChangedFields, served, probe,
				currentBuildSourceDisplayName(served, r.buildSources), svc.req.blueprintBuildSource, svc.registryCredentialName)
		}
		// A copy of a sibling's generated value lands in the store, which the
		// plan does not read: like a group's write-only values, it is a
		// possible update, named but never valued (w1/m175).
		if len(svc.generatedCopies) > 0 {
			addChangedFields(&action, "envVars")
			action.Message = generatedCopyMessage(svc.generatedCopies)
		}
		if refsPending {
			addChangedFields(&action, "envVars")
		}
		if masked {
			addChangedFields(&action, "envVars")
			appendPlanMessage(&action, envValuesUnread(svc.req.blueprintLiterals))
		}
		changes := BlueprintEnvChanges{Partial: !readable || refsPending || len(svc.generatedCopies) > 0}
		if readable && declaresEnv && changed {
			changes.compareSpec(served.Env, probe.Env)
		}
		if err := r.planEnvWrites(ctx, svc, current, &writes, changes.Created); err != nil {
			return BlueprintPlanAction{}, err
		}
		writes.addTo(&action, "envVars")
		// The spec keeps a literal the file stopped declaring (Render keeps
		// the variable), so only the sync's record of what the file declares
		// changes: the plan offers that, or the variable stays the
		// Blueprint's for good (w33/m960). It rolls nothing.
		if recordChanged {
			addChangedFields(&action, "envVars")
			if readable && len(released) > 0 {
				changes.Released = released
				appendPlanMessage(&action, pluralPhrase("stops managing environment variable", "stops managing environment variables", released)+", kept on the service")
			}
		}
		if readable {
			changes.includeWrites(writes)
		}
		for i, field := range action.ChangedFields {
			if field.Path == "envVars" {
				action.ChangedFields[i].EnvChanges = &changes
			}
		}
		storeWrite := len(svc.generatedCopies) > 0 || refsPending || masked || len(writes.keys) > 0
		rolls := storeWrite || len(writes.links) > 0 || (changed && appv1alpha1.SpecRollsRelease(current.Spec, probe))
		// A deploy the sync opens runs what the spec names, replacing an image
		// or a build the service's release selected; the spec diff cannot see
		// that selection (spec.releaseConfig), so name it (w4/m418,
		// w34-routine/644), nor the commit someone rolled back to or chose
		// (w34-routine/650, w34-routine/651).
		// A new group link alone opens one that reruns what the service runs
		// (envgroups' selectSavedBuild), and a suspended service deploys
		// nothing.
		if r.service != nil && !current.Spec.Suspended && r.service.syncDeploysSpec(current, served, probe, storeWrite) {
			if r.ownDeploys == nil {
				r.ownDeploys = map[string]bool{}
			}
			r.ownDeploys[resource.Name] = true
			if err := r.planReplacedRelease(ctx, &action, current, probe); err != nil {
				return BlueprintPlanAction{}, err
			}
		}
		// The update's own refusals (updateStackServiceIntent,
		// patchChangedStackService, SeedEnvVars), judged here on the spec the
		// sync leaves, so a sync refuses them before its first write rather
		// than at the service's write, after the stack's earlier resources
		// (w22/m1210). Whether the variables change is what the plan shows its
		// caller: one who may not read the values has every declared literal
		// count as a change, so a right and a wrong guess are refused alike.
		// The registry credential is judged only on a change that deploys, as
		// the apply judges it.
		final := current.DeepCopy()
		final.Spec = probe
		r.plannedFinal(resource.Name, final)
		if r.service != nil {
			envChanged := masked || refsPending || len(svc.generatedCopies) > 0 || writes.any() ||
				(readable && declaresEnv && changed && !reflect.DeepEqual(served.Env, probe.Env))
			err := r.service.requireUnprotectedStackChange(ctx, current, final, envChanged)
			if err == nil && changed {
				err = r.service.checkStackRegistryCredential(ctx, current, final)
			}
			// A seed only adds keys: with none pending there is nothing to
			// fit. A literal seed is asked anyway, since the store may lack a
			// key the service's spec holds.
			if err == nil && (writes.unread || len(writes.keys) > 0 || len(svc.seedLiterals) > 0) {
				err = r.service.previewStackSeeds(ctx, current, svc)
			}
			if err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
			}
		}
		if err := r.planMoves(ctx, &action, svc.grouping, svc.ungrouped, true, r.services[resource.Name].Labels); err != nil {
			return BlueprintPlanAction{}, err
		}
		if err := r.refuseServiceMoveFromLinkedGroups(ctx, svc); err != nil {
			return BlueprintPlanAction{}, err
		}
		if action.Operation == BlueprintPlanUpdate {
			action.sheds = r.service != nil && !r.service.serviceDunningHolds(current, served, probe, rolls)
			return action, nil
		}
	case BlueprintResourcePostgres:
		database, ok := parsedBlueprintDatabase(r.parsed, resource.Name)
		if !ok {
			return BlueprintPlanAction{}, fmt.Errorf("compiled database is missing")
		}
		probe := r.databases[resource.Name].DeepCopy()
		live := r.databases[resource.Name]
		now := r.service.Now()
		changed, err := ApplyBlueprintDatabaseSpec(probe, database.spec, database.fields, now)
		if err != nil {
			if rfErr := postgres.RefuseRecoveryFailed(live); rfErr != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourcePostgres, name: resource.Name, err: rfErr}}
			}
			return BlueprintPlanAction{}, blueprintDatabaseResourceError(resource.Name, err)
		}
		// A move onto the free plan meets the one-free rule the create meets,
		// judged on the workspace the whole file leaves: the apply checks it
		// again before its write, and the API's plan change checks it too.
		if err := r.freeDatabaseRefusals[resource.Name]; err != nil {
			return BlueprintPlanAction{}, blueprintResourceErrors{{kind: resource.Kind, name: resource.Name, err: err}}
		}
		if changed {
			action.Operation = BlueprintPlanUpdate
			action.ChangedFields = blueprintPlanFieldChanges(maps.Keys(resource.Fields), func(name string) (bool, error) {
				return ApplyBlueprintDatabaseSpec(live.DeepCopy(), database.spec, oneField(database.fields, name), now)
			})
			enrichDatabaseFieldChanges(action.ChangedFields, live, probe)
		}
		r.planDatastoreRenameBack(&action, store.BlueprintClaimDatabase)
		if err := r.planMoves(ctx, &action, database.grouping, database.ungrouped, false, live.Labels); err != nil {
			return BlueprintPlanAction{}, err
		}
		if action.Operation == BlueprintPlanUpdate {
			if err := postgres.RefuseRecoveryFailed(live); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourcePostgres, name: resource.Name, err: err}}
			}
			// A non-Admin's change to a protected database's access is
			// refused here as the apply refuses it, before its first write
			// (w22/m1210).
			if r.service != nil {
				if err := r.service.requireStackDatastoreAccess(ctx, live.Labels[core.LabelEnvironment],
					datastoreAccess{live.Spec.IPAllowList, live.Spec.Public}, datastoreAccess{probe.Spec.IPAllowList, probe.Spec.Public}, func() error {
						return r.service.AuthorizeDatabaseFresh(ctx, core.RelCanManage, live)
					}); err != nil {
					return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourcePostgres, name: resource.Name, err: err}}
				}
			}
			action.sheds = !postgres.DunningHolds(live, probe.Spec)
			return action, nil
		}
	case BlueprintResourceKeyValue:
		keyValue, ok := parsedBlueprintKeyValue(r.parsed, resource.Name)
		if !ok {
			return BlueprintPlanAction{}, fmt.Errorf("compiled key value is missing")
		}
		live := r.keyValues[resource.Name]
		probe := live.Spec
		if ApplyBlueprintKeyValueSpec(&probe, keyValue.spec, keyValue.fields) {
			if err := keyvalue.RefuseBlueprintExternalAccessRestart(live, probe.Public); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
			}
			if err := keyvalue.ErrPlanDowngrade(probe.Plan, live.Spec.Plan); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
			}
			// A plan change onto a paused tier is refused in the plan too, as
			// the apply refuses it; re-declaring the store's own paused plan
			// (probe.Plan == live.Spec.Plan) stays allowed.
			if err := keyvalue.ErrPausedPlan(probe.Plan, live.Spec.Plan); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
			}
			// A durable mode on a store that stays in memory is refused in the
			// plan too, as the sync refuses it (w4/m726).
			if err := settleBlueprintKeyValue(live, &probe, keyValue.fields); err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
			}
			// A move onto the free plan meets the one-free rule the create
			// meets, checked after ErrPlanDowngrade as the apply and patch plan
			// change do (w5/m856).
			if err := r.freeKeyValueRefusals[resource.Name]; err != nil {
				return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
			}
			if r.service != nil {
				if err := r.service.requireStackDatastoreAccess(ctx, live.Labels[core.LabelEnvironment],
					datastoreAccess{live.Spec.IPAllowList, live.Spec.Public}, datastoreAccess{probe.IPAllowList, probe.Public}, func() error {
						return r.service.AuthorizeKeyValueFresh(ctx, core.RelCanManage, live)
					}); err != nil {
					return BlueprintPlanAction{}, blueprintResourceErrors{{kind: BlueprintResourceKeyValue, name: resource.Name, err: err}}
				}
			}
			action.Operation = BlueprintPlanUpdate
			liveSpec := live.Spec
			action.ChangedFields = blueprintPlanFieldChanges(maps.Keys(resource.Fields), func(name string) (bool, error) {
				probe := *liveSpec.DeepCopy()
				return ApplyBlueprintKeyValueSpec(&probe, keyValue.spec, oneField(keyValue.fields, name)), nil
			})
			enrichKeyValueFieldChanges(action.ChangedFields, liveSpec, probe)
			// An in-memory store's upgrade sets the paid default the file
			// does not name, and the plan says so (w4/m726).
			if probe.PersistenceMode != liveSpec.PersistenceMode {
				setChangedField(&action, BlueprintFieldChange{Path: "persistenceMode", From: liveSpec.PersistenceMode, To: probe.PersistenceMode})
			}
		}
		r.planDatastoreRenameBack(&action, store.BlueprintClaimKeyValue)
		if err := r.planMoves(ctx, &action, keyValue.grouping, keyValue.ungrouped, false, live.Labels); err != nil {
			return BlueprintPlanAction{}, err
		}
		if action.Operation == BlueprintPlanUpdate {
			// A plan change meets the plan gate, which holds every move
			// under enforcement; the settings meet the PATCH's rule.
			action.sheds = probe.Plan == live.Spec.Plan && !keyvalue.DunningHolds(live.Spec, probe)
			return action, nil
		}
	case BlueprintResourceEnvVarGroup:
		// A group matched by its name keeps it. One renamed outside the file
		// was matched by this Blueprint's claim, and the sync names it back.
		if liveName := r.liveEnvGroupName(resource.Name); liveName != resource.Name {
			setChangedField(&action, BlueprintFieldChange{Path: "name", From: liveName, To: resource.Name})
		}
		if err := r.planEnvGroupVars(ctx, &action, resource.Name); err != nil {
			return BlueprintPlanAction{}, err
		}
		if err := r.planEnvGroupMove(ctx, &action, resource.Name); err != nil {
			return BlueprintPlanAction{}, err
		}
		if action.Operation == BlueprintPlanUpdate {
			return action, nil
		}
	}
	action.Operation = BlueprintPlanNoop
	return action, nil
}

// planDatastoreRenameBack names the rename back of a datastore its claim
// followed through a rename outside the file: the sync gives it the declared
// name again (w33/m959).
func (r *blueprintActionResolver) planDatastoreRenameBack(action *BlueprintPlanAction, kind store.BlueprintClaimKind) {
	if live, renamed := r.snap.renamedDatastore(kind, action.Name); renamed {
		setChangedField(action, BlueprintFieldChange{Path: "name", From: live, To: action.Name})
	}
}

// withPlannedRefs is svc's request with its references resolved as the apply
// writes them (resolveServiceRefs), against the datastores and services that
// exist now, so the envVars probe compares them with the live service. Until
// w8/300 the probe saw only the file's literals: a sync that added
// DATABASE_URL, or pointed it at another database, planned no change to it.
// pending reports a reference to a resource this file declares and this sync
// creates: it cannot resolve before that create, and the service cannot hold
// it yet, so it is a change. A reference to nothing is the apply's error.
func (r *blueprintActionResolver) withPlannedRefs(svc parsedService) (req CreateRequest, pending bool, err error) {
	if len(svc.databaseRefs)+len(svc.kvRefs)+len(svc.hostRefs) == 0 {
		return svc.req, false, nil
	}
	// Defer only references whose target is being created. Other keys
	// can still be compared now. The parsed service belongs to the apply too.
	svc.databaseRefs = slices.DeleteFunc(slices.Clone(svc.databaseRefs), func(ref bexEnvVar) bool {
		name := ref.FromDatabase.Name
		if r.databases[name] != nil {
			return false
		}
		_, declared := parsedBlueprintDatabase(r.parsed, name)
		pending = pending || declared
		return declared
	})
	svc.kvRefs = slices.DeleteFunc(slices.Clone(svc.kvRefs), func(ref bexEnvVar) bool {
		name := ref.FromService.Name
		if r.keyValues[name] != nil {
			return false
		}
		_, declared := parsedBlueprintKeyValue(r.parsed, name)
		pending = pending || declared
		return declared
	})
	dbRefs := make(map[string]databaseRef, len(r.databases))
	for name, database := range r.databases {
		dbRefs[name] = databaseRefOf(database)
	}
	kvCRNames := make(map[string]string, len(r.keyValues))
	for name, keyValue := range r.keyValues {
		kvCRNames[name] = keyValue.Name
	}
	svc.req.Env = slices.Clone(svc.req.Env)
	// A forward host reference names a sibling this sync creates (an unknown
	// target is refused by hostReferenceProblems before the plan).
	later, err := resolveServiceRefs(&svc, dbRefs, kvCRNames, func(name string) *appv1alpha1.App { return r.services[name] }, r.service.BaseDomain)
	if err != nil {
		return CreateRequest{}, false, err
	}
	return svc.req, pending || len(later) > 0, nil
}

// compareSpec uses the same merged spec as the field probe. A variable
// new to the spec may already be set through the dashboard. includeWrites
// checks those candidates against the same names the seeder consults.
func (c *BlueprintEnvChanges) compareSpec(before, after []appv1alpha1.EnvVar) {
	live := make(map[string]appv1alpha1.EnvVar, len(before))
	for _, v := range before {
		live[v.Name] = v
	}
	for _, v := range after {
		if was, ok := live[v.Name]; !ok {
			c.Created = append(c.Created, v.Name)
		} else if !reflect.DeepEqual(was, v) {
			c.Updated = append(c.Updated, v.Name)
		}
	}
}

func (c *BlueprintEnvChanges) includeWrites(w plannedEnvWrite) {
	c.AddedGroups = w.links
	if w.unread {
		c.Partial = true
		c.Created = nil
	} else {
		c.Created = slices.DeleteFunc(c.Created, func(name string) bool {
			if w.held[name] {
				c.Updated = append(c.Updated, name)
				return true
			}
			return false
		})
		c.Created = append(c.Created, w.keys...)
	}
	slices.Sort(c.Created)
	c.Created = slices.Compact(c.Created)
	slices.Sort(c.Updated)
	c.Updated = slices.Compact(c.Updated)
}

// plannedEnvWrite is what the apply writes into an existing service's or build
// source's environment beside its spec, as Render's plan names it: each
// fromGroup link it does not have yet ("Add environment group <eg> to ...",
// LinkEnvGroup), and each generateValue or sync: false key it does not hold
// ("Create environment variable with key <key> for ...", SeedEnvVars, which
// seeds once). unread is set when the plan may not read which keys the
// resource holds: keys then lists every declared one, as a possible change.
type plannedEnvWrite struct {
	links, keys []string
	held        map[string]bool
	unread      bool
}

func (w plannedEnvWrite) any() bool { return len(w.links)+len(w.keys) > 0 }

// addTo lists path changed on action and names the writes, keys only, after
// any message it already has.
func (w plannedEnvWrite) addTo(action *BlueprintPlanAction, path string) {
	if !w.any() {
		return
	}
	addChangedFields(action, path)
	if len(w.links) > 0 {
		appendPlanMessage(action, pluralPhrase("adds environment group", "adds environment groups", w.links))
	}
	switch {
	case w.unread && len(w.keys) > 0:
		appendPlanMessage(action, "creates whichever of "+strings.Join(w.keys, ", ")+" it does not hold (this plan cannot read its variable names)")
	case len(w.keys) > 0:
		appendPlanMessage(action, pluralPhrase("creates environment variable", "creates environment variables", w.keys))
	}
}

// appendPlanMessage adds message to action's, after "; " when it has one.
func appendPlanMessage(action *BlueprintPlanAction, message string) {
	if action.Message != "" {
		message = action.Message + "; " + message
	}
	action.Message = message
}

func pluralPhrase(one, many string, names []string) string {
	if len(names) == 1 {
		return one + " " + names[0]
	}
	return many + " " + strings.Join(names, ", ")
}

// planEnvWrites checks decl against live, its existing
// service or build source carrier. A key is judged by its
// presence alone, never its value (w34-routine/219). A caller refused the
// names (a scoped key without the env grant, a Viewer, a non-Admin in a
// protected environment) learns nothing from them: every declared key is
// listed, whatever the resource holds (w36/m921), as planEnvGroupVars lists a
// group it cannot read; so is one when no name source is wired.
func (r *blueprintActionResolver) planEnvWrites(ctx context.Context, decl parsedService, live *appv1alpha1.App, w *plannedEnvWrite, newSpecKeys []string) error {
	if live == nil || r.service == nil {
		return nil
	}
	verbCtx, ref := stackServiceTarget(ctx, live)
	if len(decl.groupLinks) > 0 && r.service.EnvGroups != nil {
		linked, err := r.service.EnvGroups.LinkedGroupNames(verbCtx, live)
		if err != nil {
			return err
		}
		for _, name := range decl.groupLinks {
			if !slices.Contains(linked, r.liveEnvGroupName(name)) && !slices.Contains(w.links, name) {
				w.links = append(w.links, name)
			}
		}
	}
	declared := slices.Concat(decl.seedGenerates, slices.Collect(maps.Keys(decl.seedLiterals)))
	if len(declared) == 0 && len(newSpecKeys) == 0 {
		return nil
	}
	slices.Sort(declared)
	declared = slices.Compact(declared)
	// Literal comparison may already have supplied the effective names.
	if w.held == nil && !w.unread && r.service.EnvNames != nil {
		names, err := r.service.EnvNames.ListEnvVarNames(verbCtx, ref)
		// A lookup needed solely for display must not prevent planning.
		if err != nil && len(declared) > 0 && !errors.Is(err, core.ErrForbidden) {
			return err
		}
		if err == nil {
			w.held = make(map[string]bool, len(names))
			for _, name := range names {
				w.held[name] = true
			}
		}
	}
	w.unread = w.held == nil
	for _, key := range declared {
		if !w.held[key] {
			w.keys = append(w.keys, key)
		}
	}
	return nil
}

// blueprintEnvRecordChange reports whether a sync's record of the variables
// the file declares with a value of their own (stampBlueprintEnv, from
// owned) changes which of live's variables read as the Blueprint's, and which
// of them it releases: each then lists and edits as an ordinary variable,
// keeping its value, as Render keeps one the file leaves out. An App no sync
// recorded a declaration for reads every spec.Env variable as declared
// (secrets.declaredByBlueprint), so recording the same names changes nothing.
// An App no Blueprint manages yet is associated (PlanBlueprintResource),
// which writes the record with the label.
func blueprintEnvRecordChange(live *appv1alpha1.App, owned []string) (bool, []string) {
	if live == nil || live.Labels[core.LabelBlueprint] == "" {
		return false, nil
	}
	var declared []string
	if have, recorded := live.Annotations[core.AnnotationBlueprintEnv]; recorded {
		if have == strings.Join(owned, ",") {
			return false, nil
		}
		declared = strings.Split(have, ",")
	} else {
		for _, e := range live.Spec.Env {
			if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef != nil {
				declared = append(declared, e.Name)
			}
		}
	}
	declared = slices.DeleteFunc(declared, func(name string) bool { return !core.ValidEnvKey(name) })
	slices.Sort(declared)
	declared = slices.Compact(declared)
	if slices.Equal(declared, owned) {
		return false, nil
	}
	released := slices.DeleteFunc(declared, func(name string) bool { return slices.Contains(owned, name) })
	return true, released
}

// planMoves adds to an existing resource's action the placement its apply
// changes (blueprintPlacements.moves): a move into another project or
// environment, or out of every one, and a service's network isolation, are an
// update (w9/094), so a Blueprint whose syncs wait for approval offers them
// and its approval applies them. Without the grouping store a resource
// declared in a grouping is not compared: its apply is refused
// (applyBlueprintGroupings).
func (r *blueprintActionResolver) planMoves(ctx context.Context, action *BlueprintPlanAction, grouping string, ungrouped, isolation bool, labels map[string]string) error {
	var placements blueprintPlacements
	needGroupings := grouping != "" || (ungrouped && labels[core.LabelEnvironment] != "")
	if needGroupings {
		if _, scoped := r.service.Tenant(ctx); r.service.BlueprintGroups != nil && scoped {
			var err error
			if placements, err = r.service.blueprintEnvironmentPlacements(ctx, r.snap, r.parsed.groupings); err != nil {
				return err
			}
		} else if grouping != "" {
			return nil
		}
	}
	moves := placements.moves(grouping, ungrouped, isolation, labels)
	if len(moves) == 0 {
		return nil
	}
	if slices.Contains(moves, "environment") {
		if err := r.refuseEnvironmentExit(ctx, action, labels[core.LabelEnvironment]); err != nil {
			return err
		}
	}
	fromEnv := placements.envLabels[labels[core.LabelEnvironment]]
	toEnv := blueprintPlacementDisplayName(grouping, ungrouped)
	for _, path := range moves {
		switch path {
		case "environment":
			setChangedField(action, BlueprintFieldChange{Path: "environment", From: fromEnv, To: toEnv})
		case "networkIsolation":
			wasIsolated := core.HasNetworkIsolation(labels)
			target := placements.targets[grouping]
			setChangedField(action, BlueprintFieldChange{
				Path: "networkIsolation",
				From: isolationLabel(wasIsolated),
				To:   isolationLabel(target.isolated),
			})
		default:
			addChangedFields(action, path)
		}
	}
	return nil
}

// envGroupValuesUnread is an existing group's update message when the plan
// cannot compare the declared variables with the group's values.
const envGroupValuesUnread = "This plan cannot read the group's values, so its variables are listed as changed; a sync writes only those that differ."

// planEnvGroupVars lists envVars for an existing group when the apply would
// write one of its declared variables: EnvGroupWritesOwed runs
// ApplyEnvGroup's own diff, so an unchanged group plans no change (w8/376).
// Until then every existing group planned as an update of its declared
// fields, and approving that plan wrote nothing. When the plan cannot tell,
// because the seam is not wired or the caller may not read the group's
// values, envVars is listed with envGroupValuesUnread: a write the plan
// cannot rule out must not pass as no change, and a viewer's plan must not
// reveal whether a declared value matches the stored one.
func (r *blueprintActionResolver) planEnvGroupVars(ctx context.Context, action *BlueprintPlanAction, name string) error {
	group, ok := parsedBlueprintEnvGroup(r.parsed, name)
	if !ok {
		return fmt.Errorf("compiled env group is missing")
	}
	owed, known := true, false
	if writesOwed := r.service.EnvGroupWritesOwed; writesOwed != nil {
		var err error
		owed, err = writesOwed(ctx, r.liveEnvGroupName(group.name), group.literals, group.generates)
		switch {
		case errors.Is(err, core.ErrForbidden):
			// A protected environment's group is an Admin's to write, and its
			// values are an Admin's to read: a non-Admin's declared variables
			// are refused whether or not they differ, so a right and a wrong
			// guess are refused alike, before the sync's first write rather
			// than at the group's (w22/m1210). A push's own sync is exempt.
			if blueprintRefusalCode(err) == core.ProtectedPlacementCode && !core.BlueprintSync(ctx) && len(group.literals)+len(group.generates) > 0 {
				return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: group.name, err: err}}
			}
			owed = true
		case blueprintManifestProblem(err):
			// A write the apply refuses as the file's problem: a bad key, or
			// variables past the group's limits once merged with the ones it
			// keeps.
			return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: group.name, err: err}}
		case err != nil:
			return err
		default:
			known = true
		}
	}
	if owed {
		addChangedFields(action, "envVars")
		if r.groupVarWrites == nil {
			r.groupVarWrites = map[string]bool{}
		}
		r.groupVarWrites[name] = known
	}
	if !known {
		action.Message = envGroupValuesUnread
	}
	return nil
}

// planGroupRedeploys names in actions each deploy that the roll of a group
// whose variables the sync writes opens (ApplyEnvGroup's roll, run by
// rollStackEnvGroups once the service writes are done), as the
// EnvGroupRollTargets seam judges them. A declared service it deploys
// becomes an update that says so; one this file does not declare is named
// on the group's own entry. A service whose own entry opens a deploy is left
// as it is: the roll skips it, and its release reads the group's new values
// (w4/633). The redeploys of a group whose values the plan cannot read are
// only possible, as its write is. Until then a sync that changed a group's
// variables redeployed services its plan listed as unchanged (w7/115).
func (r *blueprintActionResolver) planGroupRedeploys(ctx context.Context, actions []BlueprintPlanAction) error {
	if len(r.groupVarWrites) == 0 || r.service == nil || r.service.EnvGroupRollTargets == nil {
		return nil
	}
	services, err := r.liveServices(ctx)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(services)) // public id -> service name
	for name, app := range services {
		names[core.AppPublicID(app)] = name
	}
	entry := func(kind BlueprintResourceKind, name string) int {
		return slices.IndexFunc(actions, func(a BlueprintPlanAction) bool {
			return a.Kind == kind && a.Name == name && a.Operation != BlueprintPlanDetach
		})
	}
	read, unread := map[int][]string{}, map[int][]string{} // groups, by service entry
	for _, group := range slices.Sorted(maps.Keys(r.groupVarWrites)) {
		ids, err := r.service.EnvGroupRollTargets(ctx, r.liveEnvGroupName(group))
		if err != nil {
			return err
		}
		known := r.groupVarWrites[group]
		var undeclared []string
		for _, id := range ids {
			name := cmp.Or(names[id], id)
			switch i := entry(BlueprintResourceService, name); {
			case i < 0:
				undeclared = append(undeclared, name)
			case r.ownDeploys[name]: // the roll skips it
			case known:
				read[i] = append(read[i], group)
			default:
				unread[i] = append(unread[i], group)
			}
		}
		if i := entry(BlueprintResourceEnvVarGroup, group); i >= 0 && len(undeclared) > 0 {
			linked := pluralPhrase("linked service", "linked services", undeclared)
			if known {
				appendPlanMessage(&actions[i], "redeploys "+linked)
			} else {
				actions[i].Message += " A change redeploys " + linked + "."
			}
		}
	}
	for i := range actions {
		if len(read[i])+len(unread[i]) == 0 {
			continue
		}
		action := &actions[i]
		if action.Operation != BlueprintPlanUpdate {
			action.Associate = action.Operation == BlueprintPlanAssociate
			action.Operation = BlueprintPlanUpdate
		}
		action.sheds = false // a deploy meets the dunning gate (serviceDunningHolds)
		if groups := read[i]; len(groups) > 0 {
			appendPlanMessage(action, "redeploys to take the new variables of "+pluralPhrase("environment group", "environment groups", groups))
		}
		if groups := unread[i]; len(groups) > 0 {
			appendPlanMessage(action, "may redeploy, if the variables of "+pluralPhrase("environment group", "environment groups", groups)+" change (this plan cannot read them)")
		}
	}
	return nil
}

// planEnvGroupMove names the environment move the apply makes for an existing
// group declared under a projects[].environments[] nesting, or under
// ungrouped.envVarGroups (applyStackEnvGroups' SetGroupEnvironment), as
// planMoves does for the kinds the regroup moves. A group declared at the top
// level keeps its scope, so nothing is named; a grouping the apply has yet to
// create is always a move, and an ungrouped group already at workspace scope
// never is. The group's current environment comes from the EnvGroupPlacements
// seam; when it is unavailable the move is named, as a move the plan cannot
// prove absent must not pass as a value-only update.
func (r *blueprintActionResolver) planEnvGroupMove(ctx context.Context, action *BlueprintPlanAction, name string) error {
	group, ok := parsedBlueprintEnvGroup(r.parsed, name)
	if !ok || (group.grouping == "" && !group.ungrouped) {
		return nil
	}
	if r.service == nil {
		return nil
	}
	if _, scoped := r.service.Tenant(ctx); r.service.BlueprintGroups == nil || !scoped {
		return nil
	}
	placements, err := r.service.blueprintEnvironmentPlacements(ctx, r.snap, r.parsed.groupings)
	if err != nil {
		return err
	}
	current, unknown := "", true
	if r.service.EnvGroupPlacements != nil {
		byName, err := r.service.EnvGroupPlacements(ctx)
		if err != nil {
			return err
		}
		current, unknown = byName[r.liveEnvGroupName(name)], false
	}
	if !unknown && envMoveToken(group.grouping, group.ungrouped, placements.targets, "") == envMoveToken("", false, placements.targets, current) {
		return nil // stays put
	}
	if err := r.refuseEnvironmentExit(ctx, action, current); err != nil {
		return err
	}
	// A move the apply would refuse for stranded links is refused here with
	// the same code and guidance, judged on the workspace the file leaves:
	// the apply moves services before groups (applyStackEnvGroupMoves runs
	// after the service writes), so a linked service the file moves along
	// reads in its target environment by the time the group moves, and only
	// a service still sitting elsewhere strands it. Without this the plan
	// names an "environment" update the sync then fails.
	if err := r.refuseStrandedEnvGroupMove(ctx, name, group, placements, current); err != nil {
		return err
	}
	setChangedField(action, BlueprintFieldChange{
		Path: "environment",
		From: placements.envLabels[current],
		To:   blueprintPlacementDisplayName(group.grouping, group.ungrouped),
	})
	return nil
}

// refuseEnvironmentExit refuses, at action's resource, a move out of
// environmentID that the apply's exit guard refuses (environments'
// loadExitGuard, w4/m232): leaving a protected environment is its workspace
// Admins'. The plan asks the guard the writers ask, so a refused exit is
// refused before the sync's first write rather than at the resource's, after
// the stack's earlier resources (w22/m1210). A push's move out of a protected
// environment is left to requireStackReach, which every apply asks before its
// first write too and which says what an Admin does.
func (r *blueprintActionResolver) refuseEnvironmentExit(ctx context.Context, action *BlueprintPlanAction, environmentID string) error {
	if environmentID == "" || r.service == nil {
		return nil
	}
	if r.exit == nil {
		exit, err := r.service.ExitGuards.Load(ctx, r.service.resolveTenantID(ctx))
		if err != nil {
			return err
		}
		r.exit = exit
	}
	err := r.exit(environmentID)
	if err == nil || core.BlueprintSync(ctx) && blueprintRefusalCode(err) == core.ProtectedPlacementCode {
		return nil
	}
	return blueprintResourceErrors{{kind: action.Kind, name: action.Name, err: err}}
}

// plannedFinal records final as the App the sync leaves service as.
func (r *blueprintActionResolver) plannedFinal(service string, final *appv1alpha1.App) {
	if r.finals == nil {
		r.finals = map[string]*appv1alpha1.App{}
	}
	r.finals[service] = final
}

// envMoveToken is where the apply leaves a resource with the declaration's
// placement: an existing environment by id, a grouping the apply has yet to
// create by name (its id is minted at apply time), or no environment. Two
// resources share an environment after the apply exactly when their tokens
// match.
func envMoveToken(grouping string, ungrouped bool, targets map[string]groupingTarget, currentEnv string) string {
	if grouping != "" {
		if id := targets[grouping].environmentID; id != "" {
			return "env\x00" + id
		}
		return "new\x00" + grouping
	}
	if ungrouped {
		return "none"
	}
	// Declared at the top level, or absent from the file: stays where it is.
	if currentEnv == "" {
		return "none"
	}
	return "env\x00" + currentEnv
}

// storedServiceEnvironment is the control-plane environment read the apply's
// scoping guards judge a linked service by (envgroups, hook-wired in
// production): the store's row first, the App label when the store holds no
// record. A resolver without it (nil seam, fakes) judges by the label, as the
// unwired apply does.
type storedServiceEnvironment interface {
	StoredServiceEnvironment(ctx context.Context, app *appv1alpha1.App) (string, error)
}

// storedEnvironment is app's environment as the apply's guards judge it
// (storedServiceEnvironment), "" for none.
func (r *blueprintActionResolver) storedEnvironment(ctx context.Context, app *appv1alpha1.App) (string, error) {
	return r.service.storedEnvironment(ctx, app)
}

func (s *Service) storedEnvironment(ctx context.Context, app *appv1alpha1.App) (string, error) {
	if app == nil {
		return "", nil
	}
	if se, ok := s.EnvGroups.(storedServiceEnvironment); ok {
		return se.StoredServiceEnvironment(ctx, app)
	}
	return app.Labels[core.LabelEnvironment], nil
}

// refuseServiceMoveFromLinkedGroups refuses the plan of a service the file
// moves out of its environment while an env group scoped there links it and
// the file leaves the group there, as the apply refuses it
// (linkedEnvGroupHold). Render's server refuses that move on every path
// (w1/191), and its dashboard lists the refusal among the errors of a
// Blueprint sync action (w1/248). A group the file moves out too is judged by
// its own move (refuseStrandedEnvGroupMove). The links that hold are the
// service's stored ones, each judged on the stored environments, as the apply
// judges them: a link the file adds lands after the move. Without the group
// placements the move is planned, and the apply still guards it.
func (r *blueprintActionResolver) refuseServiceMoveFromLinkedGroups(ctx context.Context, svc parsedService) error {
	live := r.services[svc.req.Name]
	if live == nil || (svc.grouping == "" && !svc.ungrouped) || r.service == nil || r.service.EnvGroupPlacements == nil {
		return nil
	}
	if _, scoped := r.service.Tenant(ctx); r.service.BlueprintGroups == nil || !scoped {
		return nil
	}
	refs, _ := rollout.EffectiveGroupSecrets(live)
	if len(refs) == 0 {
		return nil
	}
	current, err := r.storedEnvironment(ctx, live)
	if err != nil || current == "" {
		return err
	}
	current = ids.EnvironmentStorageID(current)
	placements, err := r.service.blueprintEnvironmentPlacements(ctx, r.snap, r.parsed.groupings)
	if err != nil {
		return err
	}
	from := envMoveToken("", false, placements.targets, current)
	if envMoveToken(svc.grouping, svc.ungrouped, placements.targets, current) == from {
		return nil
	}
	if err := r.service.RequireMissingKeyGrants(ctx, core.KeyEnvGroupsView); err != nil {
		return err
	}
	groups, err := r.liveEnvGroups(ctx)
	if err != nil {
		return err
	}
	groupEnvironments, err := r.service.EnvGroupPlacements(ctx)
	if err != nil {
		return err
	}
	// Where the file leaves each group it declares: one declared at the top
	// level keeps its environment, one declared ungrouped leaves it. A
	// declared group with no live group of its name may be one renamed
	// outside the file that a plan read without the Blueprint's claims cannot
	// follow (w8/382), so a link to a group the file does not name is then
	// left to the apply, which renames it back first.
	leftIn := make(map[string]string, len(r.parsed.envGroups))
	renamesUnknown := false
	for _, group := range r.parsed.envGroups {
		name := r.liveEnvGroupName(group.name)
		if _, exists := groups[name]; !exists {
			renamesUnknown = true
		}
		leftIn[name] = from
		if group.grouping != "" || group.ungrouped {
			leftIn[name] = envMoveToken(group.grouping, group.ungrouped, placements.targets, "")
		}
	}
	var holding []string
	for name, gid := range groups {
		if ids.EnvironmentStorageID(groupEnvironments[name]) != current || !slices.Contains(refs, gid+"-env") {
			continue
		}
		token, declared := leftIn[name]
		if !declared && !renamesUnknown {
			token = from // not in the file: it stays where it is
		}
		if token != from {
			continue
		}
		holding = append(holding, strconv.Quote(name))
	}
	if len(holding) == 0 {
		return nil
	}
	slices.Sort(holding)
	noun, verb, pronoun := "env group", "stays", "it"
	if len(holding) > 1 {
		noun, verb, pronoun = "env groups", "stay", "them"
	}
	return blueprintResourceErrors{{kind: BlueprintResourceService, name: svc.req.Name, err: core.NewBadRequestError(
		core.CodeServiceMoveLinkedEnvGroups,
		fmt.Sprintf("cannot move service out of environment with linked env groups: the linked %s %s %s in %s; unlink %s from the service first",
			noun, strings.Join(holding, ", "), verb, placements.envLabels[current], pronoun),
		nil,
	)}}
}

// refuseStrandedEnvGroupMove refuses the plan of a group whose move into its
// declared grouping would strand a linked service or build-source carrier
// outside it, as the apply's validateLinkedServiceEnvironments refuses it. A
// linked service the file leaves in current, the group's environment now (""
// for workspace scope or unknown), holds the group there: the apply refuses
// that first, with Render's own refusal (w1/191), and so does the plan. A
// move to workspace scope (ungrouped) strands no link, but is held the same.
// Service links are additive at apply (an existing source keeps its current
// links and appends newly declared ones), so the stranded set is the current
// links plus the file's new fromGroup links, each judged on the environment
// the file leaves it in. A carrier never has an environment, so any carrier
// link strands a move into an environment. Every linked service is judged by
// the stored environment, not the App label the store reconciler has yet to
// re-stamp, so the plan refuses exactly what the apply refuses. When a link
// read is unavailable the move is still named: a move the plan cannot prove
// stranded must not pass as no change, and the apply still guards it.
func (r *blueprintActionResolver) refuseStrandedEnvGroupMove(ctx context.Context, name string, group parsedEnvGroup, placements blueprintPlacements, current string) error {
	target := envMoveToken(group.grouping, group.ungrouped, placements.targets, "")
	byService := make(map[string]parsedService, len(r.parsed.services))
	for _, svc := range r.parsed.services {
		byService[svc.req.Name] = svc
	}
	var stranded, holding []string
	from := envMoveToken("", false, placements.targets, current)
	addStranded := func(manifestName, token string) {
		// Workspace scope never strands a link.
		if target != "none" && token != target && !slices.Contains(stranded, manifestName) {
			stranded = append(stranded, manifestName)
		}
		if current != "" && token == from && !slices.Contains(holding, manifestName) {
			holding = append(holding, manifestName)
		}
	}
	// The file's new fromGroup links land before the group moves.
	for _, svc := range r.parsed.services {
		if !slices.Contains(svc.groupLinks, name) {
			continue
		}
		var current string
		if live := r.services[svc.req.Name]; live != nil {
			var err error
			if current, err = r.storedEnvironment(ctx, live); err != nil {
				return err
			}
		}
		addStranded(svc.req.Name, envMoveToken(svc.grouping, svc.ungrouped, placements.targets, current))
	}
	// A build source's new fromGroup links strand the same way: its carrier
	// never has an environment, so any link it declares to a group moving
	// into an environment strands the move. A carrier the file leaves alone
	// is judged by its current (absent) environment, as the stored scan does.
	if len(r.parsed.buildSources) > 0 {
		if carriers, err := r.carrierApps(ctx); err == nil {
			for _, b := range r.parsed.buildSources {
				if !slices.Contains(b.svc.groupLinks, name) {
					continue
				}
				var current string
				if live := carriers[b.name]; live != nil {
					var err error
					if current, err = r.storedEnvironment(ctx, live); err != nil {
						return err
					}
				}
				addStranded(b.name, envMoveToken("", false, placements.targets, current))
			}
		}
	}
	// The stored links, each judged on the environment the file leaves it in.
	gid := r.envGroups[r.liveEnvGroupName(name)]
	if gid != "" {
		ref := gid + "-env"
		linked := func(app *appv1alpha1.App) bool {
			refs, _ := rollout.EffectiveGroupSecrets(app)
			return slices.Contains(refs, ref)
		}
		if allowServices, err := r.service.KeyGrantAllows(ctx, core.KeyServicesView); err != nil {
			return err
		} else if allowServices {
			services, err := r.liveServices(ctx)
			if err != nil {
				return err
			}
			for manifestName, live := range services {
				if !linked(live) {
					continue
				}
				current, err := r.storedEnvironment(ctx, live)
				if err != nil {
					return err
				}
				token := envMoveToken("", false, placements.targets, current)
				if ps, ok := byService[manifestName]; ok {
					token = envMoveToken(ps.grouping, ps.ungrouped, placements.targets, current)
				}
				addStranded(manifestName, token)
			}
		}
		if allowBuildSources, err := r.service.KeyGrantAllows(ctx, core.KeyBuildSourcesView); err != nil {
			return err
		} else if allowBuildSources {
			if carriers, err := r.carrierApps(ctx); err == nil {
				for carrierName, carrier := range carriers {
					if linked(carrier) {
						current, err := r.storedEnvironment(ctx, carrier)
						if err != nil {
							return err
						}
						addStranded(carrierName, envMoveToken("", false, placements.targets, current))
					}
				}
			}
		}
	}
	if len(stranded) == 0 && len(holding) == 0 {
		return nil
	}
	named := func(names []string) (string, string) {
		slices.Sort(names)
		quoted := make([]string, len(names))
		for i, s := range names {
			quoted[i] = strconv.Quote(s)
		}
		if len(names) == 1 {
			return "service", quoted[0]
		}
		return "services", strings.Join(quoted, ", ")
	}
	// BadRequest, as every plan-side refusal: validate locates
	// blueprintResourceErrors through the BadRequest chain, while the code
	// stays the apply's so callers match one refusal on both sides.
	if len(holding) > 0 {
		noun, list := named(holding)
		verb, pronoun := "stays", "it"
		if len(holding) > 1 {
			verb, pronoun = "stay", "them"
		}
		return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: name, err: core.NewBadRequestError(
			core.CodeEnvGroupMoveLinkedServices,
			fmt.Sprintf("cannot move env group out of environment with linked services: the linked %s %s %s in %s; unlink %s from the group first", noun, list, verb, placements.envLabels[current], pronoun),
			nil,
		)}}
	}
	noun, list := named(stranded)
	project, environment, _ := strings.Cut(group.grouping, "\x00")
	return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: name, err: core.NewBadRequestError(
		core.CodeEnvGroupMoveIncompatibleServices,
		fmt.Sprintf("cannot move into environment %q with linked %s %s outside it: move them into the same environment first", project+"/"+environment, noun, list),
		nil,
	)}}
}

// refuseMisscopedGroupLinks refuses each fromGroup link the file declares,
// from a service or a build source, to an env group scoped to an environment
// the linker is not in once the apply is done, as the apply's link refuses it
// with Render's ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH: "a group scoped to an
// environment links only that environment's services" (validate passed such a
// file, and the apply wrote its projects, environments, groups and services
// before the link failed, w34-routine/299). A group the file creates is judged
// where the file places it, an existing one where it stays: a group the file
// moves is its move's to judge (refuseStrandedEnvGroupMove), and a name no
// group has is the existence check's (preflightBlueprintEnv). A carrier never
// has an environment. It reads where groups are, never their values; without
// the group placements the link is left to the apply's guard.
func (r *blueprintActionResolver) refuseMisscopedGroupLinks(ctx context.Context) error {
	if r.service == nil || r.service.EnvGroupPlacements == nil {
		return nil
	}
	if !slices.ContainsFunc(r.parsed.envDeclarations(), func(d parsedService) bool { return len(d.groupLinks) > 0 }) {
		return nil
	}
	if _, scoped := r.service.Tenant(ctx); r.service.BlueprintGroups == nil || !scoped {
		return nil
	}
	placements, err := r.service.blueprintEnvironmentPlacements(ctx, r.snap, r.parsed.groupings)
	if err != nil {
		return err
	}
	groupEnvironments, err := r.service.EnvGroupPlacements(ctx)
	if err != nil {
		return err
	}
	// groupToken is where the apply leaves the group the file links as name,
	// "" when this check does not judge it.
	groupToken := func(name string) string {
		current, placed := groupEnvironments[r.liveEnvGroupName(name)]
		current = ids.EnvironmentStorageID(current)
		stays := envMoveToken("", false, placements.targets, current)
		group, declared := parsedBlueprintEnvGroup(r.parsed, name)
		if !declared {
			if !placed {
				return ""
			}
			return stays
		}
		token := envMoveToken(group.grouping, group.ungrouped, placements.targets, current)
		if _, exists := r.envGroups[name]; exists && token != stays {
			return "" // moved by the file
		}
		return token
	}
	var refused blueprintResourceErrors
	check := func(kind BlueprintResourceKind, linker string, links []string, live *appv1alpha1.App, grouping string, ungrouped bool) error {
		var current string
		if live != nil {
			var err error
			if current, err = r.storedEnvironment(ctx, live); err != nil {
				return err
			}
		}
		token := envMoveToken(grouping, ungrouped, placements.targets, ids.EnvironmentStorageID(current))
		for _, g := range links {
			if group := groupToken(g); group != "" && group != "none" && group != token {
				refused = append(refused, blueprintResourceError{kind: kind, name: linker, err: &fromGroupEntryError{group: g, err: core.NewBadRequestError(
					"ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH",
					fmt.Sprintf("linking env group %q to %q: linked services must have the same Environment scope as the environment group", g, linker),
					nil,
				)}})
			}
		}
		return nil
	}
	for _, svc := range r.parsed.services {
		if len(svc.groupLinks) == 0 {
			continue
		}
		if err := check(BlueprintResourceService, svc.req.Name, svc.groupLinks, r.services[svc.req.Name], svc.grouping, svc.ungrouped); err != nil {
			return err
		}
	}
	for _, b := range r.parsed.buildSources {
		if len(b.svc.groupLinks) == 0 {
			continue
		}
		carriers, err := r.carrierApps(ctx)
		if err != nil {
			return err
		}
		if err := check(BlueprintResourceBuildSource, b.name, b.svc.groupLinks, carriers[b.name], "", false); err != nil {
			return err
		}
	}
	if len(refused) > 0 {
		return refused
	}
	return nil
}

// fromGroupEntryError ties a refusal to the envVars entry whose fromGroup
// names group, where validation locates it.
type fromGroupEntryError struct {
	group string
	err   error
}

func (e *fromGroupEntryError) Error() string { return e.err.Error() }
func (e *fromGroupEntryError) Unwrap() error { return e.err }

// carrierApps is the workspace's build-source carriers by name for the link
// scan: the resolver loads them only when the file declares or links build
// sources, but a pre-existing carrier link strands a group move all the same.
// A read failure degrades to the service scan, as EnvGroupWritesOwed does.
func (r *blueprintActionResolver) carrierApps(ctx context.Context) (map[string]*appv1alpha1.App, error) {
	if r.buildSources != nil {
		return r.buildSources, nil
	}
	if r.snap == nil {
		return nil, nil
	}
	return r.snap.buildSources(ctx)
}

// planEnvironments lists each projects[].environments[] entry the apply writes
// (applyBlueprintGroupingsWith): a create when its project has no environment
// of that name yet, and an update listing the settings of its own
// (permissions.protection, networking.isolation) the file changes. An
// unchanged environment is not listed, so an unchanged file's plan stays as
// it was. Until w9/095 the plan listed none, so a change to those settings
// alone planned no_changes, and a Blueprint whose syncs wait for approval
// never applied it. Without the grouping store nothing is listed: the apply
// refuses a grouped file.
func (r *blueprintActionResolver) planEnvironments(ctx context.Context) ([]BlueprintPlanAction, error) {
	groupings := r.parsed.groupings
	if len(groupings) == 0 {
		return nil, nil
	}
	if _, scoped := r.service.Tenant(ctx); r.service.BlueprintGroups == nil || !scoped {
		return nil, nil
	}
	placements, err := r.service.blueprintEnvironmentPlacements(ctx, r.snap, groupings)
	if err != nil {
		return nil, err
	}
	var actions []BlueprintPlanAction
	for _, g := range groupings {
		target := placements.targets[blueprintGroupingKey(g.projectName, g.environmentName)]
		action := BlueprintPlanAction{
			Operation:  BlueprintPlanCreate,
			Kind:       BlueprintResourceEnvironment,
			Name:       g.environmentName,
			Project:    g.projectName,
			SourcePath: g.pointer,
		}
		if target.environmentID != "" {
			if len(target.changed) == 0 {
				continue
			}
			action.ResourceID = ids.EnvironmentPublicID(target.environmentID)
			for _, path := range target.changed {
				switch path {
				case "networking.isolation":
					setChangedField(&action, BlueprintFieldChange{
						Path: path,
						From: isolationLabel(target.wasIsolated),
						To:   isolationLabel(target.isolated),
					})
				case "permissions.protection":
					setChangedField(&action, BlueprintFieldChange{
						Path: path,
						From: protectionLabel(target.wasProtected),
						To:   protectionLabel(target.desiredProtected),
					})
				default:
					addChangedFields(&action, path)
				}
			}
		}
		actions = append(actions, action)
	}
	return actions, nil
}

// addChangedFields makes action an update that lists paths, each once, in
// path order.
func addChangedFields(action *BlueprintPlanAction, paths ...string) {
	action.Operation = BlueprintPlanUpdate
	for _, path := range paths {
		if !slices.ContainsFunc(action.ChangedFields, func(c BlueprintFieldChange) bool { return c.Path == path }) {
			action.ChangedFields = append(action.ChangedFields, BlueprintFieldChange{Path: path})
		}
	}
	sort.Slice(action.ChangedFields, func(i, j int) bool { return action.ChangedFields[i].Path < action.ChangedFields[j].Path })
}

// setChangedField adds or updates one changed-field entry (with its safe
// non-secret From/To values) on action and keeps ChangedFields in path order.
func setChangedField(action *BlueprintPlanAction, change BlueprintFieldChange) {
	change.setDisplayValues(change.From, change.To)
	action.Operation = BlueprintPlanUpdate
	if idx := slices.IndexFunc(action.ChangedFields, func(c BlueprintFieldChange) bool { return c.Path == change.Path }); idx >= 0 {
		action.ChangedFields[idx] = change
	} else {
		action.ChangedFields = append(action.ChangedFields, change)
	}
	sort.Slice(action.ChangedFields, func(i, j int) bool { return action.ChangedFields[i].Path < action.ChangedFields[j].Path })
}

func parsedBlueprintService(st parsedStack, name string) (parsedService, bool) {
	for _, service := range st.services {
		if service.req.Name == name {
			return service, true
		}
	}
	return parsedService{}, false
}

func parsedBlueprintDatabase(st parsedStack, name string) (parsedDatabase, bool) {
	for _, database := range st.databases {
		if database.name == name {
			return database, true
		}
	}
	return parsedDatabase{}, false
}

func parsedBlueprintKeyValue(st parsedStack, name string) (parsedKeyValue, bool) {
	for _, keyValue := range st.keyValues {
		if keyValue.name == name {
			return keyValue, true
		}
	}
	return parsedKeyValue{}, false
}

func parsedBlueprintEnvGroup(st parsedStack, name string) (parsedEnvGroup, bool) {
	for _, group := range st.envGroups {
		if group.name == name {
			return group, true
		}
	}
	return parsedEnvGroup{}, false
}

// blueprintPlanFieldChanges reports which of a manifest's declared fields
// actually differ from the live resource — not, as it did until w4/m124, every
// field the manifest happens to declare.
//
// The old behavior made the plan unreadable in the way that matters: two
// key-value manifests differing in `maxmemoryPolicy` produced byte-identical
// output, and a service manifest reported all ten of its declared paths
// whatever the difference was. A field list that does not depend on the diff is
// not a diff.
//
// It is computed by applying each path ALONE to a copy of the live spec and
// asking whether the spec moved, so the answer comes from the very appliers a
// real sync would run. A diff derived any other way can disagree with what
// apply does, which is the failure this whole milestone is about. A service
// also probes the paths it omits, each judged beside the fields it declares
// (probeBlueprintServiceSpec).
//
// applyOne returns whether applying just `name` changed the resource.
func blueprintPlanFieldChanges(paths iter.Seq[string], applyOne func(name string) (bool, error)) []BlueprintFieldChange {
	changes := []BlueprintFieldChange{}
	for name := range paths {
		changed, err := applyOne(name)
		if err != nil {
			// A field that cannot be applied in isolation is reported rather
			// than dropped: the plan must not claim a resource is unaffected by
			// something it could not evaluate.
			changes = append(changes, BlueprintFieldChange{Path: name})
			continue
		}
		if changed {
			changes = append(changes, BlueprintFieldChange{Path: name})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes
}

// blueprintServiceProbePaths are the paths a service plan probes: each declared
// field, and each service field the file omits, since an omission can change a
// service too — an omitted buildFilter clears, an image service takes the
// Blueprint's repo, and an omitted buildSource unlinks the service — and is
// then listed under the path it omits, once.
func blueprintServiceProbePaths(declared map[string]BlueprintField) iter.Seq[string] {
	return func(yield func(string) bool) {
		for name := range declared {
			if !yield(name) {
				return
			}
		}
		// buildSource is no policy row: a service keeps a link the file stops
		// naming while it has no source of its own, so the omission is not a
		// value the file owns. But an entry that inherits the Blueprint's repo
		// does have one, and the apply unlinks the service and points it there;
		// the change belongs to the path the file dropped. Left unprobed, that
		// sync planned an update naming nothing.
		if _, ok := declared["buildSource"]; !ok && !yield("buildSource") {
			return
		}
		for _, policy := range BlueprintServiceFieldPolicies {
			if _, ok := declared[policy.Name]; !ok && !yield(policy.Name) {
				return
			}
		}
	}
}

// oneField narrows a declared field set to a single entry, so an applier can be
// run in isolation.
func oneField(fields map[string]BlueprintField, name string) map[string]BlueprintField {
	if f, ok := fields[name]; ok {
		return map[string]BlueprintField{name: f}
	}
	return nil
}

// syncDeploysSpec reports whether a sync moving service a from served, its spec
// with every domain it configured, to next opens a deploy, by the decision
// patchChangedStackService makes (stackSyncDeploys). storeWrites says the sync
// writes variables to the service's store, which the plan's spec does not
// show. A custom domain the sync adds waits for its verification, so it is no
// change here; one it removes is.
func (s *Service) syncDeploysSpec(a *appv1alpha1.App, served, next appv1alpha1.AppSpec, storeWrites bool) bool {
	domains := s.customDomainHosts(a, &next)
	if slices.ContainsFunc(s.customDomainHosts(a, &a.Spec), func(host string) bool { return !slices.Contains(domains, host) }) {
		return true
	}
	next.Host, next.Hosts, next.HostRedirects = served.Host, served.Hosts, served.HostRedirects
	return stackSyncDeploys(served, next, storeWrites)
}

// planReplacedRelease names on action what the deploy a sync opens replaces
// when the settings current saved do not name it: an image deploy's or a
// rollback's image with the one next declares, a build of the build source,
// which a rollback brought back, with the one the link names, or a commit
// someone rolled back to or chose with the branch's latest, unless it is the
// latest. A source the sync changes is its own entry.
func (r *blueprintActionResolver) planReplacedRelease(ctx context.Context, action *BlueprintPlanAction, current *appv1alpha1.App, next appv1alpha1.AppSpec) error {
	image, rolling, err := r.service.rollouts().ReplacedImage(ctx, current)
	if err != nil {
		return err
	}
	if image != "" && next.Image != "" && !store.SameImageRef(image, next.Image) {
		planReplacement(action, BlueprintFieldChange{Path: "image", From: store.PublicImageRef(image), To: store.PublicImageRef(next.Image)}, rolling)
	}
	if !ptr.Equal(current.Spec.BuildSource, next.BuildSource) {
		return nil
	}
	build, linked, rolling, err := r.service.rollouts().ReplacedBuild(ctx, current)
	if err != nil {
		return err
	}
	if build != "" {
		planReplacement(action, BlueprintFieldChange{Path: "build", From: build, To: linked}, rolling)
	}
	branch := cmp.Or(next.Branch, appv1alpha1.DefaultBranch)
	if next.Repo == "" || blueprintRepoSwitch(current.Spec, next) || branch != cmp.Or(current.Spec.Branch, appv1alpha1.DefaultBranch) {
		return nil
	}
	commit, rolling, err := r.service.rollouts().ReplacedCommit(ctx, current)
	if err != nil || commit == "" || commit == r.latestCommit(ctx, current, next.Repo, branch) {
		return err
	}
	planReplacement(action, BlueprintFieldChange{Path: "commit", From: commit, To: branch}, rolling)
	return nil
}

// latestCommit is the commit a sync of service a builds from repo's branch, read
// once per plan for the services that share it, or "" when the host does not
// say.
func (r *blueprintActionResolver) latestCommit(ctx context.Context, a *appv1alpha1.App, repo, branch string) string {
	key := repo + "#" + branch
	commit, read := r.latestCommits[key]
	if !read {
		commit = r.service.resolveDeployCommit(ctx, r.service.AppWorkspace(ctx, a), repo, branch).Hash
		if r.latestCommits == nil {
			r.latestCommits = map[string]string{}
		}
		r.latestCommits[key] = commit
	}
	return commit
}

func planReplacement(action *BlueprintPlanAction, change BlueprintFieldChange, rolling bool) {
	setChangedField(action, change)
	appendPlanMessage(action, replacedMessage(change, rolling))
}

// replacedMessage says what change, an entry of planReplacedRelease, replaces:
// the image, build or commit a service runs, or the deploy in progress is
// rolling out. It is "" for an entry of any other field.
func replacedMessage(change BlueprintFieldChange, rolling bool) string {
	from, to := change.From, change.To
	switch change.Path {
	case "image":
		to = "the declared " + to
	case "build":
	case "commit":
		from, to = core.ShortCommitID(from), "the latest commit on "+to
	default:
		return ""
	}
	if rolling {
		return fmt.Sprintf("replaces the %s %s, which is still rolling out, with %s", change.Path, from, to)
	}
	return fmt.Sprintf("replaces the running %s %s with %s", change.Path, from, to)
}

// generatedCopyMessage names a service's copies of generated values for the
// plan, keys only.
func generatedCopyMessage(copies []generatedCopy) string {
	parts := make([]string, 0, len(copies))
	for _, c := range copies {
		what := "generated " + c.sourceKey
		if c.live {
			what = c.sourceKey
		}
		parts = append(parts, fmt.Sprintf("%s from %s's %s", c.key, c.source, what))
	}
	return "copies at apply: " + strings.Join(parts, ", ")
}

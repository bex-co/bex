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

// blueprint_generate.go: Render's "Generate Blueprint" for bex (w8/m22 +
// w4/040) — serialize selected live resources back into a render.yaml the
// platform's own validator accepts. The emit set is exactly what the ADR049
// capability registry marks translated/equivalent; no variable VALUE appears
// (every service env var emits `sync: false` name-only, as Render's does
// (w4/m741), and a link to a selected env group emits fromGroup; selected env
// groups emit root envVarGroups with generateValue keys). Every generated
// manifest is self-checked through the real compiler+parser before it is
// returned.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvNameSource lists a service's mutable-store env var NAMES — never values
// (*secrets.Service satisfies it, w8/m22). nil ⇒ mutable-store vars are
// omitted from generated manifests.
type EnvNameSource interface {
	ListEnvVarNames(ctx context.Context, service string) ([]string, error)
}

// EnvGroupExportSource returns an env group's display name and env-var key
// names for Blueprint generation (w4/040) — never values. *envgroups.Service
// satisfies it. nil ⇒ env-group selection / fromGroup linkage are omitted.
type EnvGroupExportSource interface {
	ExportEnvGroup(ctx context.Context, gid string) (name string, keys []string, err error)
}

// GenerateBlueprintRequest selects the resources to export.
type GenerateBlueprintRequest struct {
	OwnerID     string
	ServiceIDs  []string
	PostgresIDs []string
	KeyValueIDs []string
	EnvGroupIDs []string
}

// GenerateBlueprintResult is the generated manifest plus the filename the
// dashboard offers for download.
type GenerateBlueprintResult struct {
	Manifest string `json:"manifest"`
	Filename string `json:"filename"`
}

// exportedRegistryCredential is the render.yaml reference to a's bound
// registry credential, by the name the parse resolves back to it. It is nil
// when the export cannot carry one that would sync:
//   - nothing is bound, or the binding is explicitly to none, which render.yaml
//     cannot spell;
//   - the binding no longer applies (a Dockerfile build since moved to a native
//     runtime keeps it), which a create from the file would refuse;
//   - the credential is gone, which also covers a failed name lookup, since
//     ResolveCredentialNames reports none;
//   - its name is shared. Names are not unique (an unnamed credential is named
//     for its host), and the parse refuses an ambiguous one.
func (s *Service) exportedRegistryCredential(ctx context.Context, a *appv1alpha1.App) (map[string]any, error) {
	id := a.Spec.RegistryCredentialID
	if id == nil || *id == "" {
		return nil, nil
	}
	if applies, err := s.registryCredentialApplies(a); !applies || err != nil {
		return nil, nil
	}
	workspace := s.AppWorkspace(ctx, a)
	name := s.RegistryCreds.ResolveCredentialNames(ctx, workspace, []string{*id})[*id]
	if name == "" {
		return nil, nil
	}
	back, found, err := s.RegistryCreds.FindCredentialIDByName(ctx, workspace, name)
	switch {
	case errors.Is(err, core.ErrBadRequest): // the name is ambiguous
		return nil, nil
	case err != nil:
		return nil, err
	case !found || back != *id:
		return nil, nil
	}
	return map[string]any{"fromRegistryCreds": map[string]any{"name": name}}, nil
}

var blueprintPlanReplacer = strings.NewReplacer("-", " ", "_", " ")

// blueprintPlanSpelling maps a bex compute or Key Value tier id to
// render.yaml's plan enum spelling (multi-word plans use spaces there:
// "pro plus", "pro max", "pro ultra").
func blueprintPlanSpelling(tier string) string {
	return blueprintPlanReplacer.Replace(tier)
}

// blueprintTypeSpelling reverses normalizeType to render.yaml's short forms.
var blueprintTypeSpelling = map[string]string{
	appv1alpha1.TypeWebService:       "web",
	appv1alpha1.TypePrivateService:   "pserv",
	appv1alpha1.TypeBackgroundWorker: "worker",
	appv1alpha1.TypeCronJob:          "cron",
	appv1alpha1.TypeStaticSite:       "web", // + runtime: static
}

// GenerateBlueprint exports the selected resources as a render.yaml manifest.
// Requires can_view_sensitive on each resource (env wiring is sensitive
// metadata, though no secret value is ever read or emitted).
func (s *Service) GenerateBlueprint(ctx context.Context, req GenerateBlueprintRequest) (GenerateBlueprintResult, error) {
	if req.OwnerID != "" {
		ctx = core.WithWorkspace(ctx, req.OwnerID)
	}
	// Workspace-level gate first (the guard sweep's contract); each selected
	// resource is then authorized against ITS OWN workspace below. The
	// two-gate shape means a caller must hold can_view_sensitive in their
	// resolved workspace AND on each resource — acceptable here because the
	// dashboard scopes a selection to one ownerId.
	if err := s.Authorize(ctx, core.RelCanViewSensitive); err != nil {
		return GenerateBlueprintResult{}, err
	}
	if err := s.requireGenerateBlueprintKeyGrants(ctx, req); err != nil {
		return GenerateBlueprintResult{}, err
	}
	if len(req.ServiceIDs)+len(req.PostgresIDs)+len(req.KeyValueIDs)+len(req.EnvGroupIDs) == 0 {
		return GenerateBlueprintResult{}, fmt.Errorf("%w: select at least one resource to generate a Blueprint from", core.ErrBadRequest)
	}

	// A selection that names a resource twice, by a repeated id or a service's
	// name beside its id, exports it once, where it first appears: a second
	// entry of the same name is a file no sync accepts (w36/007). emitted holds
	// the id of each entry in the order the file declares it.
	var emitted generatedIDs
	seen := map[string]bool{}
	firstSeen := func(obj client.Object) bool {
		key := fmt.Sprintf("%T %s", obj, client.ObjectKeyFromObject(obj))
		first := !seen[key]
		seen[key] = true
		return first
	}
	var databases []*appv1alpha1.Database
	for i, id := range req.PostgresIDs {
		target, err := s.authorizePostgresTarget(ctx, core.RelCanViewSensitive, id)
		if err != nil {
			return GenerateBlueprintResult{}, core.AtEntry("postgresIds", i, err)
		}
		if target.replica != nil {
			// A replica has no entry of its own: its primary's readReplicas
			// declares it, so it exports only beside its primary.
			if !slices.Contains(req.PostgresIDs, target.db.Name) {
				return GenerateBlueprintResult{}, core.AtEntry("postgresIds", i, postgres.ReplicaPrimaryOnlyError(target.db.Name, target.id))
			}
			continue
		}
		if firstSeen(target.db) {
			databases = append(databases, target.db)
		}
	}
	var keyValues []*appv1alpha1.KeyValue
	for i, id := range req.KeyValueIDs {
		kv, err := s.AuthorizeKeyValue(ctx, core.RelCanViewSensitive, id)
		if err == nil {
			// Deleting is absent, as a service is through AuthorizeApp (w8/366).
			err = core.NotFoundIfDeleting(kv)
		}
		if err != nil {
			return GenerateBlueprintResult{}, core.AtEntry("keyValueIds", i, err)
		}
		if firstSeen(kv) {
			keyValues = append(keyValues, kv)
		}
	}

	// Selected env groups: explicit EnvGroupIDs only (same contract as
	// postgresIds/keyValueIds — never auto-include links from services).
	selectedGroups := map[string]exportedEnvGroup{} // gid → export
	groupCache := map[string]exportedEnvGroup{}     // gid → export (selected + unselected resolve)
	if s.EnvGroupExport != nil {
		for i, gid := range req.EnvGroupIDs {
			if _, ok := selectedGroups[gid]; ok {
				continue
			}
			eg, err := s.resolveEnvGroupExport(ctx, gid, groupCache)
			if err != nil {
				return GenerateBlueprintResult{}, core.AtEntry("envGroupIds", i, err)
			}
			selectedGroups[gid] = eg
			emitted.envGroups = append(emitted.envGroups, gid)
		}
	} else if len(req.EnvGroupIDs) > 0 {
		return GenerateBlueprintResult{}, fmt.Errorf("%w: environment groups are unavailable", core.ErrSecretsUnavailable)
	}

	var services []map[string]any
	// The build sources the selected services link, exported beside them so
	// the file is complete (ADR097 § Blueprints).
	carriers, carriersByID := map[string]*appv1alpha1.App{}, map[string]*appv1alpha1.App{}
	for i, id := range req.ServiceIDs {
		a, err := s.AuthorizeApp(ctx, core.RelCanViewSensitive, id)
		if err == nil {
			err = s.requireUnprotected(ctx, a, core.VerbEnvironmentVariables)
		}
		if err != nil {
			return GenerateBlueprintResult{}, core.AtEntry("serviceIds", i, err)
		}
		if !firstSeen(a) {
			continue
		}
		var carrier *appv1alpha1.App
		if id := core.BuildSourceIDOf(a); id != "" {
			if err := s.RequireMissingKeyGrants(ctx, core.KeyBuildSourcesView, core.KeyBuildSourcesEnv); err != nil {
				return GenerateBlueprintResult{}, err
			}
			carrier = carriersByID[id]
			if carrier == nil {
				if _, carrier, err = s.buildSourceApp(ctx, core.RelCanViewSensitive, id); err != nil {
					return GenerateBlueprintResult{}, err
				}
				carriersByID[id] = carrier
			}
		}
		entry, err := s.generateServiceEntry(ctx, a, carrier, selectedGroups, groupCache)
		if err != nil {
			return GenerateBlueprintResult{}, err
		}
		services = append(services, entry)
		emitted.services = append(emitted.services, core.AppPublicID(a))
		if carrier != nil {
			entry["buildSource"] = buildSourceName(carrier)
			carriers[buildSourceName(carrier)] = carrier
		}
	}
	for _, kv := range keyValues {
		entry := generateKeyValueEntry(kv)
		entry["region"] = resourcemeta.ResourceRegion(kv)
		services = append(services, entry)
		emitted.services = append(emitted.services, kv.Name)
	}

	doc := map[string]any{}
	if len(services) > 0 {
		doc["services"] = services
	}
	if len(carriers) > 0 {
		// An unscoped build source goes at the root; a project-scoped one under
		// its project's buildSources, the only place a sync accepts it (ADR097
		// Blueprints §2, w9/m180 t004).
		var root []map[string]any
		scoped := map[string][]map[string]any{}
		projectNames := map[string]string{} // scope project id -> name
		for _, name := range slices.Sorted(maps.Keys(carriers)) {
			entry, err := s.generateBuildSourceEntry(ctx, carriers[name], selectedGroups, groupCache)
			if err != nil {
				return GenerateBlueprintResult{}, err
			}
			project, err := s.buildSourceProjectName(ctx, carriers[name], projectNames)
			if err != nil {
				return GenerateBlueprintResult{}, err
			}
			if project == "" {
				root = append(root, entry)
			} else {
				scoped[project] = append(scoped[project], entry)
			}
		}
		if len(root) > 0 {
			doc["buildSources"] = root
		}
		if len(scoped) > 0 {
			var projects []map[string]any
			for _, name := range slices.Sorted(maps.Keys(scoped)) {
				projects = append(projects, map[string]any{"name": name, "buildSources": scoped[name]})
			}
			doc["projects"] = projects
		}
	}
	if len(databases) > 0 {
		var out []map[string]any
		for _, d := range databases {
			entry := generateDatabaseEntry(d)
			entry["region"] = resourcemeta.ResourceRegion(d)
			out = append(out, entry)
			emitted.databases = append(emitted.databases, d.Name)
		}
		doc["databases"] = out
	}
	if len(emitted.envGroups) > 0 {
		var out []map[string]any
		for _, gid := range emitted.envGroups {
			out = append(out, generateEnvGroupEntry(selectedGroups[gid]))
		}
		doc["envVarGroups"] = out
	}

	raw, err := yaml.Marshal(doc)
	if err != nil {
		return GenerateBlueprintResult{}, fmt.Errorf("encoding generated Blueprint: %w", err)
	}
	manifest := string(raw)

	// Self-check: a generated manifest the platform's own validator rejects
	// is a generator bug, never a user error — fail loudly.
	source, ir, problems, err := s.compileBlueprint(ctx, manifest, "")
	if err != nil {
		return GenerateBlueprintResult{}, err
	}
	if len(problems) > 0 {
		return GenerateBlueprintResult{}, generateSelfCheckError(problems[0].Message, emitted.at(problems[0].Path))
	}
	if _, err := parseCompiledStack(blueprintParseOverrides{}, source, ir); err != nil {
		return GenerateBlueprintResult{}, generateSelfCheckError(err.Error(), "")
	}
	return GenerateBlueprintResult{Manifest: manifest, Filename: CanonicalBlueprintFilename}, nil
}

// generateSelfCheckError reports a generated manifest the platform's own
// validator rejected. It is a bex bug, never the caller's input, but it used to
// surface as a bare "internal error" with no hint of which service blocked the
// export (w4/193): a coded, value-free 503 names the resource instead, and the
// message keeps the validator's own finding (a schema path and property).
func generateSelfCheckError(problem, resourceID string) error {
	msg := "bex could not export this selection as a Blueprint"
	if resourceID != "" {
		msg = fmt.Sprintf("bex could not export %s as a Blueprint", resourceID)
	}
	return core.NewUnavailableError("BLUEPRINT_GENERATE_FAILED",
		fmt.Sprintf("%s: the generated manifest failed its own validation (%s); this is a bex bug, please report it", msg, problem),
		map[string]any{"resourceId": resourceID})
}

// generatedIDs are the canonical ids of the resources a generated manifest
// declares, each list in its root key's order: services holds the services,
// then the Key Values.
type generatedIDs struct{ services, databases, envGroups []string }

var generatedResourcePath = regexp.MustCompile(`^#?/(services|databases|envVarGroups)/(\d+)`)

// at maps a validation path in the generated manifest back to the id of the
// resource it names, or "" for a path no selected resource owns.
func (g generatedIDs) at(path string) string {
	m := generatedResourcePath.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	ids := map[string][]string{"services": g.services, "databases": g.databases, "envVarGroups": g.envGroups}[m[1]]
	if i, err := strconv.Atoi(m[2]); err == nil && i < len(ids) {
		return ids[i]
	}
	return ""
}

// exportedEnvGroup is the Blueprint-facing projection of one env group.
type exportedEnvGroup struct {
	name string
	keys []string
}

// requireGenerateBlueprintKeyGrants enforces scoped API-key grants for the
// selected resource families ahead of resource lookups (w34-routine/064):
// blueprints.view always; services.view + services.env.view for ServiceIDs;
// postgres.view for PostgresIDs; keyvalue.view for KeyValueIDs; and
// envgroups.view for EnvGroupIDs. Linked build sources, project-scoped build
// sources, and unselected linked env groups are checked when encountered.
func (s *Service) requireGenerateBlueprintKeyGrants(ctx context.Context, req GenerateBlueprintRequest) error {
	needed := []core.KeyAction{core.KeyBlueprintsView}
	if len(req.ServiceIDs) > 0 {
		needed = append(needed, core.KeyServicesView, core.KeyServicesEnv)
	}
	if len(req.PostgresIDs) > 0 {
		needed = append(needed, core.KeyPostgresView)
	}
	if len(req.KeyValueIDs) > 0 {
		needed = append(needed, core.KeyKeyValueView)
	}
	if len(req.EnvGroupIDs) > 0 {
		needed = append(needed, core.KeyEnvGroupsView)
	}
	return s.RequireMissingKeyGrants(ctx, needed...)
}

func (s *Service) resolveEnvGroupExport(ctx context.Context, gid string, cache map[string]exportedEnvGroup) (exportedEnvGroup, error) {
	if eg, ok := cache[gid]; ok {
		return eg, nil
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyEnvGroupsView); err != nil {
		return exportedEnvGroup{}, err
	}
	name, keys, err := s.EnvGroupExport.ExportEnvGroup(ctx, gid)
	if err != nil {
		return exportedEnvGroup{}, err
	}
	eg := exportedEnvGroup{name: name, keys: keys}
	cache[gid] = eg
	return eg, nil
}

func generateEnvGroupEntry(eg exportedEnvGroup) map[string]any {
	vars := make([]map[string]any, 0, len(eg.keys))
	for _, key := range eg.keys {
		// generateValue (not empty literals): re-apply to an existing group
		// keeps live values; a fresh workspace mints secrets once. Emitting
		// empty value: would wipe on ApplyEnvGroup.
		vars = append(vars, map[string]any{"key": key, "generateValue": true})
	}
	return map[string]any{"name": eg.name, "envVars": vars}
}

func (s *Service) generateServiceEntry(ctx context.Context, a, carrier *appv1alpha1.App, selectedGroups map[string]exportedEnvGroup, groupCache map[string]exportedEnvGroup) (map[string]any, error) {
	svcType := effectiveType(a.Spec.Type)
	entry := map[string]any{
		// The manifest-facing PUBLIC name, never the tenant-prefixed CR object
		// name: a store-managed App's a.Name is CRName(tenant, name), which
		// overruns ValidResourceName's 30-char cap (so the create boundary
		// validateBlueprint runs would reject the file this exporter tells the
		// user to commit) and writes the workspace's tenant id into that repo.
		// core.AppPublicName reads LabelServiceName, falling back to a.Name
		// only for the legacy hand-applied App that has no such label (its
		// object name IS the public name). Datastore entries already emit
		// Spec.Name; this aligns services with them. (w6/m114)
		"name": core.AppPublicName(a),
		"type": blueprintTypeSpelling[svcType],
	}
	static := svcType == appv1alpha1.TypeStaticSite
	if !static {
		entry["region"] = resourcemeta.ResourceRegion(a)
	}

	// A linked service takes its whole source and build configuration from
	// its build source; GenerateBlueprint names it (ADR097 § Blueprints).
	if a.Spec.BuildSource == nil {
		if err := s.generateServiceSource(ctx, a, entry, svcType); err != nil {
			return nil, err
		}
	}
	if a.Spec.StartCommand != "" && !static {
		entry[blueprintCommandField(a.Spec, carrier)] = a.Spec.StartCommand
	}
	if err := s.generateServiceEntryPlan(a, entry, svcType, static); err != nil {
		return nil, err
	}
	if svcType == appv1alpha1.TypeCronJob {
		entry["schedule"] = a.Spec.Schedule
		// A cron's command override lives in Spec.Command (the PATCH path).
		if a.Spec.Command != "" {
			entry[blueprintCommandField(a.Spec, carrier)] = a.Spec.Command
		}
	}
	if a.Spec.HealthCheckPath != "" && svcType == appv1alpha1.TypeWebService {
		entry["healthCheckPath"] = a.Spec.HealthCheckPath
	}
	generateServiceEntryStaticSite(a, entry, static)
	// ShutdownDelaySeconds is none for a disk service: Render's validator
	// refuses the field beside a disk, so the export would not re-import.
	if delay := a.Spec.ShutdownDelaySeconds(); delay != nil {
		entry["maxShutdownDelaySeconds"] = *delay
	}
	generateServiceEntryMaintenanceMode(a, entry, svcType)
	if disk := serviceDiskView(a.Spec.Disk); disk != nil {
		entry["disk"] = disk
	}
	// A blocked service exports `ipAllowList: []`, which blocks again on
	// apply; an open one exports no field, which keeps whatever rules a
	// service has (w8/m157).
	if entries := a.Spec.EffectiveIPAllowListEntries(); core.ServiceBlocksAll(entries) {
		entry["ipAllowList"] = []map[string]any{}
	} else if len(entries) > 0 {
		entry["ipAllowList"] = allowListEntries(entries)
	}
	if a.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled {
		entry["renderSubdomainPolicy"] = appv1alpha1.SubdomainPolicyDisabled
	}
	generateServiceEntryScaling(a, entry)
	// The primary custom domain lives in Spec.Host; Spec.Hosts carries only
	// the additional ones — emit the union or a single-domain service loses
	// its domain entirely. Pending claims join the union (w4/411): Render's
	// domains: lists every configured domain, verified or not.
	domains, err := s.exportedDomains(ctx, a)
	if err != nil {
		return nil, err
	}
	if len(domains) > 0 {
		entry["domains"] = domains
	}
	// Auto-Deploy defaults on for a service built from Git or from a build
	// source (normalizeCreateDefaults), so its off must be written; a build
	// source link clears the service's own repo (w36/007).
	if !a.Spec.AutoDeploy && (a.Spec.Repo != "" || a.Spec.BuildSource != nil) {
		entry["autoDeployTrigger"] = "off"
	} else if a.Spec.AutoDeploy && a.Spec.AutoDeployTrigger == checksPassTrigger {
		entry["autoDeployTrigger"] = checksPassTrigger
	}
	if a.Spec.PreDeployCommand != "" && !static && svcType != appv1alpha1.TypeCronJob {
		entry["preDeployCommand"] = a.Spec.PreDeployCommand
	}

	envVars, err := s.generateEnvVars(ctx, a, selectedGroups, groupCache)
	if err != nil {
		return nil, err
	}
	portEnv, err := generatedPortEnv(a, envVars, selectedGroups)
	if err != nil {
		return nil, err
	}
	if portEnv != nil {
		envVars = append(envVars, portEnv)
	}
	if len(envVars) > 0 {
		entry["envVars"] = envVars
	}
	return entry, nil
}

// generateServiceEntryPlan writes a service's plan onto its exported entry,
// refusing a free plan its paid-only type cannot declare.
func (s *Service) generateServiceEntryPlan(a *appv1alpha1.App, entry map[string]any, svcType string, static bool) error {
	// A legacy free service of a paid-only type keeps running, but no valid
	// Blueprint can declare it: name it and the remedy instead of exporting a
	// file its own validation refuses (w8/048).
	if paidOnlyServiceType(svcType) && a.Spec.Tier != "" && !core.PaidPlan(a.Spec.Tier) {
		return core.NewBadRequestError("BLUEPRINT_GENERATE_PAID_PLAN_REQUIRED",
			fmt.Sprintf("service %q: %s; change its plan before exporting it", core.DisplayedAppName(a), freePlanForTypeMessage(svcType)),
			map[string]any{"resourceId": s.view(a).ID})
	}
	// Always written: an omitted plan now means Render's paid default (w1/122),
	// so a generated file must say free when the service is free.
	if !static && a.Spec.Tier != "" {
		plan := blueprintPlanSpelling(a.Spec.Tier)
		if svcType == appv1alpha1.TypeCronJob && (plan == "pro max" || plan == "pro ultra") {
			// cronPlan names these two rungs by their instance sizes.
			plan = tiers.ComputeSpecID(strings.ReplaceAll(plan, " ", "-"))
		}
		entry["plan"] = plan
	}
	return nil
}

// generateServiceEntryStaticSite writes a static site's publish path, routes
// and headers onto its exported entry.
func generateServiceEntryStaticSite(a *appv1alpha1.App, entry map[string]any, static bool) {
	if static && a.Spec.PublishPath != "" {
		entry["staticPublishPath"] = a.Spec.PublishPath
	}
	if routes := staticRouteViews(a.Spec.Routes); static && len(routes) > 0 {
		entry["routes"] = routes
	}
	if headers := staticHeaderViews(a.Spec.Headers); static && len(headers) > 0 {
		entry["headers"] = headers
	}
}

// generateServiceEntryMaintenanceMode writes a service's maintenance mode
// block onto its exported entry when its plan can declare one.
func generateServiceEntryMaintenanceMode(a *appv1alpha1.App, entry map[string]any, svcType string) {
	// A Free web service can hold a custom page URL saved before the move to
	// Free refused one (w5/m931). Its plan cannot declare it, so the export
	// leaves maintenanceMode out, which a re-apply reads as keeping the live
	// setting; the service read still reports it. Render's generator writes
	// only the keys that are set, `uri` alone for a page saved with
	// maintenance off, and no block when neither is, so a cleared service
	// exports as a never-set one does (w5/216).
	if m := a.Spec.MaintenanceMode; m != nil && (m.Enabled || m.URI != "") {
		if view := maintenanceModeView(m); validateMaintenanceEligibility(svcType, a.Spec.Tier, &view) == nil {
			block := map[string]any{}
			if view.Enabled {
				block["enabled"] = true
			}
			if view.URI != "" {
				block["uri"] = view.URI
			}
			entry["maintenanceMode"] = block
		}
	}
}

// generateServiceEntryScaling writes a service's autoscaling block, or else
// its instance count above one, onto its exported entry.
func generateServiceEntryScaling(a *appv1alpha1.App, entry map[string]any) {
	switch {
	case a.Spec.Autoscaling != nil && a.Spec.Autoscaling.Enabled:
		scaling := map[string]any{
			"minInstances": a.Spec.Autoscaling.MinReplicas,
			"maxInstances": a.Spec.Autoscaling.MaxReplicas,
		}
		if a.Spec.Autoscaling.TargetCPUPercent != nil {
			scaling["targetCPUPercent"] = *a.Spec.Autoscaling.TargetCPUPercent
		}
		if a.Spec.Autoscaling.TargetMemoryPercent != nil {
			scaling["targetMemoryPercent"] = *a.Spec.Autoscaling.TargetMemoryPercent
		}
		entry["scaling"] = scaling
	case a.Spec.Replicas > 1:
		entry["numInstances"] = a.Spec.Replicas
	}
}

// buildSourceGitFields are the exported service fields a build source's git
// block carries, under the same names.
var buildSourceGitFields = []string{"repo", "branch", "runtime", "buildCommand", "buildFilter", "rootDir",
	"dockerContext", "dockerfilePath", "registryCredential"}

// generateBuildSourceEntry exports a build source carrier: its source fields
// as the service export writes them, under git (or image), and its build-time
// env vars in every form a service's export uses (generateEnvVars): literals,
// datastore references, sync: false for a stored value, and fromGroup for a
// selected linked env group (ADR097 Blueprints §4, w9/m180 t004).
func (s *Service) generateBuildSourceEntry(ctx context.Context, carrier *appv1alpha1.App, selectedGroups map[string]exportedEnvGroup, groupCache map[string]exportedEnvGroup) (map[string]any, error) {
	source := map[string]any{}
	if err := s.generateServiceSource(ctx, carrier, source, appv1alpha1.TypeBackgroundWorker); err != nil {
		return nil, err
	}
	entry := map[string]any{"name": buildSourceName(carrier)}
	if image, ok := source["image"]; ok {
		entry["image"] = image
		return entry, nil
	}
	git := map[string]any{}
	for _, name := range buildSourceGitFields {
		if value, ok := source[name]; ok {
			git[name] = value
		}
	}
	if region := resourcemeta.ResourceRegion(carrier); region != "" {
		git["region"] = region
	}
	env, err := s.generateEnvVars(core.WithBuildSources(ctx), carrier, selectedGroups, groupCache)
	if err != nil {
		return nil, err
	}
	if len(env) > 0 {
		git["envVars"] = env
	}
	entry["git"] = git
	return entry, nil
}

// buildSourceProjectName is the name of the project a carrier is scoped to,
// "" for an unscoped one; names caches it by project id across one export.
func (s *Service) buildSourceProjectName(ctx context.Context, carrier *appv1alpha1.App, names map[string]string) (string, error) {
	scope, err := s.buildSourceScope(ctx, carrier)
	if err != nil || scope == "" {
		return "", err
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyProjectsView); err != nil {
		return "", err
	}
	if name, ok := names[scope]; ok {
		return name, nil
	}
	getter, ok := s.Store.(interface {
		GetProject(ctx context.Context, id string) (store.Project, error)
	})
	if !ok {
		return "", fmt.Errorf("%w: build source %s is scoped to project %s, which cannot be read without the control plane", core.ErrUnavailable, core.AppPublicID(carrier), scope)
	}
	p, err := getter.GetProject(ctx, scope)
	if err != nil {
		return "", err
	}
	names[scope] = p.Name
	return p.Name, nil
}

// generateServiceSource writes an App's own source and build fields onto its
// exported entry.
func (s *Service) generateServiceSource(ctx context.Context, a *appv1alpha1.App, entry map[string]any, svcType string) error {
	static := svcType == appv1alpha1.TypeStaticSite
	// The read surfaces' runtime (core.EffectiveRuntime), not the raw spec field:
	// a Dockerfile build commonly leaves spec.runtime empty and says so through
	// spec.builder, and render.yaml requires a runtime, so emitting only the
	// raw field failed the self-check for an ordinary git service (w4/193).
	runtime := core.EffectiveRuntime(a.Spec, svcType)
	builder := exportedBuilder(a.Spec)
	// A bound registry credential exports by name (w5/089): on image.creds for
	// a prebuilt image, as Render spells it, else on registryCredential.
	creds, err := s.exportedRegistryCredential(ctx, a)
	if err != nil {
		return err
	}
	switch {
	case a.Spec.Image != "":
		entry["runtime"] = "image"
		image := map[string]any{"url": a.Spec.Image}
		if creds != nil {
			image["creds"] = creds
		}
		entry["image"] = image
	case static:
		entry["runtime"] = "static"
	case runtime != "":
		entry["runtime"] = runtime
	case builder == buildBuildpack:
		entry["runtime"] = blueprintBuildpackRuntime
	}
	if builder != "" {
		entry["x-bex"] = map[string]any{"builder": builder}
	}
	if creds != nil && a.Spec.Image == "" {
		entry["registryCredential"] = creds
	}
	if a.Spec.Repo != "" {
		entry["repo"] = store.RedactRepoURL(a.Spec.Repo)
		// Every selected branch is exported, main included: to Render (and to
		// a direct create, w8/m76) an omitted branch means the repository's
		// default, so dropping an explicit main would re-create a
		// master-default repo's service on master.
		if a.Spec.Branch != "" {
			entry["branch"] = a.Spec.Branch
		}
	}
	// A switch from Git to a prebuilt image keeps the Git settings on the App
	// for a switch back, but an image entry may not declare them
	// (prebuiltImageSourceFields): the export's own check would refuse the
	// manifest (w4/288).
	if a.Spec.Image == "" {
		if a.Spec.RootDir != "" {
			entry["rootDir"] = a.Spec.RootDir
		}
		if filter := buildFilterView(a.Spec.BuildFilter); filter != nil {
			entry["buildFilter"] = filter
		}
	}
	// Only a Dockerfile build reads these, and create refuses them elsewhere
	// (w5/090) and on every static site, whose render.yaml entry has no Docker
	// fields (w33/m972): a service created before that holds one exports
	// without it, and a sync of the file keeps the stored value.
	if !static && buildStrategy(a.Spec) == buildDockerfile {
		if a.Spec.DockerfilePath != "" {
			entry["dockerfilePath"] = a.Spec.DockerfilePath
		}
		// rootDir-relative, as render.yaml reads it (w8/m128).
		if context := wireDockerContext(a.Spec.RootDir, a.Spec.DockerContext); context != "." {
			entry["dockerContext"] = context
		}
	}
	// Only a native build runs a build command, and render.yaml refuses one
	// beside any other runtime: a Dockerfile or buildpack build's would fail
	// the export's own check.
	if a.Spec.BuildCommand != "" && nativeBuild(buildStrategy(a.Spec)) {
		entry["buildCommand"] = a.Spec.BuildCommand
	}
	return nil
}

// generateEnvVars names each of an App's variables for export, as Render's
// Generate Blueprint does: "The generated render.yaml file does not include
// environment variable values ... the generated file sets sync: false for all
// environment variables" (https://render.com/docs/infrastructure-as-code,
// w4/m741). spec.Env's literals and references and the mutable store's names
// (the EnvNames seam) each emit `key` + `sync: false`, so no value, and no
// reference that would write one, ever leaves the service. A file planned
// against the services it came from changes nothing: a sync applies no
// `sync: false` value to a service that exists. Linked env groups
// (Spec.EnvFromSecrets) emit fromGroup when selected, else degrade each group
// key to sync:false. No secret value is ever read.
func (s *Service) generateEnvVars(ctx context.Context, a *appv1alpha1.App, selectedGroups map[string]exportedEnvGroup, groupCache map[string]exportedEnvGroup) ([]map[string]any, error) {
	var out []map[string]any
	seen := map[string]bool{}
	for _, env := range a.Spec.Env {
		if env.Name == "" || seen[env.Name] {
			continue
		}
		seen[env.Name] = true
		out = append(out, map[string]any{"key": env.Name, "sync": false})
	}
	if s.EnvNames != nil {
		names, err := s.EnvNames.ListEnvVarNames(ctx, a.Name)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, map[string]any{"key": name, "sync": false})
		}
	}
	if s.EnvGroupExport != nil {
		// The links the owner asked for, including ones staged until the next
		// release: a build source's group link is staged until its next build
		// (w2/m254), and an Auto-Deploy-off service's until its next deploy, so
		// Spec.EnvFromSecrets alone dropped them (w9/m180 production check).
		linked, _ := rollout.EffectiveGroupSecrets(a)
		for _, secret := range linked {
			gid, ok := envGroupIDFromSecret(secret)
			if !ok {
				continue
			}
			if eg, selected := selectedGroups[gid]; selected {
				out = append(out, map[string]any{"fromGroup": eg.name})
				continue
			}
			// Unselected linked group: expand keys as sync:false (no dangling
			// fromGroup). Authz denial fails closed; missing group is skipped.
			eg, err := s.resolveEnvGroupExport(ctx, gid, groupCache)
			if err != nil {
				if errors.Is(err, core.ErrNotFound) {
					continue
				}
				return nil, err
			}
			for _, key := range eg.keys {
				if key == "" || seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, map[string]any{"key": key, "sync": false})
			}
		}
	}
	return out, nil
}

// envGroupIDFromSecret reverses envgroups.envSecretName (<gid>-env).
func envGroupIDFromSecret(secret string) (string, bool) {
	if !strings.HasSuffix(secret, "-env") {
		return "", false
	}
	gid := strings.TrimSuffix(secret, "-env")
	if !strings.HasPrefix(gid, "evg-") {
		return "", false
	}
	return gid, true
}

// exportedBuilder is the x-bex.builder an export carries: the builder its
// runtime cannot spell. That is a buildpack build, and a static site built
// from its Dockerfile, since render.yaml spells every static site runtime:
// static. A prebuilt image builds nothing, and every other builder follows
// from the runtime the export writes.
func exportedBuilder(spec appv1alpha1.AppSpec) string {
	switch {
	case spec.Image != "":
		return ""
	case spec.Builder == buildBuildpack:
		return buildBuildpack
	case spec.Type == appv1alpha1.TypeStaticSite && (spec.Builder == buildDockerfile || strings.EqualFold(spec.Runtime, "docker")):
		return buildDockerfile
	}
	return ""
}

// appDomains is the primary custom domain plus the additional ones.
func appDomains(a *appv1alpha1.App) []string { return blueprintDomainList(a.Spec) }

// exportedDomains returns the service's declared custom domains (verified and
// pending claims alike, w4/411), omitting auto-paired redirecting siblings
// whose canonical host is present in the same set (w22/m830). Including an
// auto-paired sibling in `domains:` would turn it into an explicit dual
// declaration on re-sync and drop its redirect; omitting it lets the exported
// manifest re-plan as noop and re-create the exact same redirect pair.
func (s *Service) exportedDomains(ctx context.Context, a *appv1alpha1.App) ([]string, error) {
	spec, err := s.configuredDomainSpec(ctx, a)
	if err != nil {
		return nil, err
	}
	all := blueprintDomainList(spec)
	if len(all) == 0 {
		return nil, nil
	}
	present := make(map[string]bool, len(all))
	for _, host := range all {
		present[host] = true
	}
	out := make([]string, 0, len(all))
	for _, host := range all {
		if target := effectiveHostRedirect(spec, host); target != "" && present[target] {
			continue
		}
		out = append(out, host)
	}
	return out, nil
}

// generatedPortEnv is the PORT a generated manifest names for a service that
// keeps a stored port (w4/411): render.yaml has no port, so without one the
// copy serves on its image's port or on 10000 instead. It carries no value, as
// no generated variable does (w4/m741): a create from the file asks for it. A
// PORT the service or a linked group already sets exports as every variable
// does, and decides the port, so a stored reserved port is refused only
// without one.
func generatedPortEnv(a *appv1alpha1.App, envVars []map[string]any, groups map[string]exportedEnvGroup) (map[string]any, error) {
	switch effectiveType(a.Spec.Type) {
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
	default:
		return nil, nil
	}
	if !hasStoredPort(a.Spec) || namesPORT(envVars, groups) {
		return nil, nil
	}
	if a.Spec.InternallyAddressable() && appv1alpha1.IsReservedImagePort(a.Spec.Port) {
		return nil, core.NewBadRequestError("BLUEPRINT_GENERATE_RESERVED_PORT",
			fmt.Sprintf("service %q has configured port %d, which is reserved; set its PORT environment variable to the port it listens on before exporting it", core.DisplayedAppName(a), a.Spec.Port),
			map[string]any{"resourceId": core.AppPublicID(a), "port": a.Spec.Port})
	}
	return map[string]any{"key": "PORT", "sync": false}, nil
}

// namesPORT reports whether exported env vars set PORT, by key or through a
// fromGroup link to one of groups.
func namesPORT(envVars []map[string]any, groups map[string]exportedEnvGroup) bool {
	return slices.ContainsFunc(envVars, func(entry map[string]any) bool {
		if entry["key"] == "PORT" {
			return true
		}
		for _, group := range groups {
			if entry["fromGroup"] == group.name && slices.Contains(group.keys, "PORT") {
				return true
			}
		}
		return false
	})
}

// blueprintDomainList flattens a spec's two host fields into the one list a
// manifest's `domains:` carries. The exporter writes it and the planner
// compares against it, so the flattening lives in one place: an exporter and a
// planner that disagree about this shape is precisely how an exported manifest
// stopped describing its own source (w4/m124).
func blueprintDomainList(spec appv1alpha1.AppSpec) []string {
	out := make([]string, 0, len(spec.Hosts)+1)
	if spec.Host != "" {
		out = append(out, spec.Host)
	}
	return append(out, spec.Hosts...)
}

func generateDatabaseEntry(d *appv1alpha1.Database) map[string]any {
	entry := map[string]any{"name": d.Spec.Name}
	if d.Spec.Plan != "" {
		entry["plan"] = d.Spec.Plan
	}
	// Left out only when a new database without a diskSizeGB gets this size
	// anyway, on bex and on Render (w3-routine/294), or cannot have it: a
	// grandfathered Free database above the fixed 1 GB.
	plan := cmp.Or(d.Spec.Plan, blueprintDatabaseDefaultPlan)
	if size := postgres.DatabaseStorageHighWater(d); size != tiers.Postgres.Resolve(plan).BlueprintStorageGB && size <= tiers.Postgres.MaxStorageGB(plan) {
		entry["diskSizeGB"] = size
	}
	if version := cmp.Or(d.Spec.Version, d.Status.CurrentVersion); version != "" {
		entry["postgresMajorVersion"] = version
	}
	// HA on a plan that cannot offer it (a database enabled before w8/m43) is
	// left out rather than exported as a field validate refuses; an omitted
	// highAvailability preserves the live setting on sync.
	if d.Spec.HighAvailability && postgres.CheckHighAvailabilityPlan(d.Spec.Plan) == nil {
		entry["highAvailability"] = map[string]any{"enabled": true}
	}
	// Omit grandfathered settings that a new database on this tier cannot
	// accept. An omitted field preserves the existing setting on sync.
	if tier, ok := tiers.Postgres.ByID(d.Spec.Plan); ok {
		if d.Spec.Pooler && tier.SupportsConnectionPooling() {
			entry["connectionPool"] = "pgbouncer"
		}
		if d.Spec.DiskAutoscaling && tier.SupportsDiskAutoscaling() {
			entry["storageAutoscalingEnabled"] = true
		}
	}
	if len(d.Spec.ReadReplicas) > 0 {
		var replicas []map[string]any
		for _, r := range d.Spec.ReadReplicas {
			replicas = append(replicas, map[string]any{"name": r.Name})
		}
		entry["readReplicas"] = replicas
	}
	if d.Spec.DatabaseName != "" {
		entry["databaseName"] = d.Spec.DatabaseName
	}
	if d.Spec.DatabaseUser != "" {
		entry["user"] = d.Spec.DatabaseUser
	}
	entry["ipAllowList"] = datastoreAllowListEntries(d.Spec.Public, d.Spec.IPAllowList)
	return entry
}

func generateKeyValueEntry(kv *appv1alpha1.KeyValue) map[string]any {
	entry := map[string]any{
		"name":        kv.Spec.Name,
		"type":        "keyvalue",
		"ipAllowList": datastoreAllowListEntries(kv.Spec.Public, kv.Spec.IPAllowList),
	}
	// Always written: an omitted Key Value plan means Render's 256mb (starter)
	// default (w33/m436), so a generated file must say free when the store is
	// free. An empty spec plan is the CRD's own default, free.
	plan := tiers.Valkey.CanonicalID(kv.Spec.Plan)
	if plan == "" {
		plan = tiers.Valkey.Default().ID
	}
	entry["plan"] = blueprintPlanSpelling(plan)
	if kv.Spec.MaxmemoryPolicy != "" {
		entry["maxmemoryPolicy"] = kv.Spec.MaxmemoryPolicy
	}
	if kv.Spec.PersistenceMode != "" {
		entry["persistenceMode"] = kv.Spec.PersistenceMode
	}
	return entry
}

// Render has no separate public toggle, so export effective access, as every
// read reports it (core.EffectiveAllowList). Inactive rules on private
// datastores cannot be retained.
func datastoreAllowListEntries(public bool, entries []appv1alpha1.IPAllowEntry) []map[string]any {
	return allowListEntries(core.AllowListToSpec(core.EffectiveAllowList(public, entries)))
}

// allowListEntries spells allow-list rules as render.yaml's ipAllowList.
func allowListEntries(entries []appv1alpha1.IPAllowEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		entry := map[string]any{"source": e.CIDR}
		if e.Description != "" {
			entry["description"] = e.Description
		}
		out = append(out, entry)
	}
	return out
}

// blueprintCommandField is how render.yaml spells a service's command: a
// container's (readsDockerCommand) is dockerCommand, a native runtime's is
// startCommand (w5/080). A service linked to carrier, its build source, takes
// the spelling the link's command rule takes: startCommand from a native
// source, dockerCommand from a Docker or image one (w3/069).
func blueprintCommandField(spec appv1alpha1.AppSpec, carrier *appv1alpha1.App) string {
	docker := spec.BuildSource == nil && readsDockerCommand(buildStrategy(spec))
	if carrier != nil {
		docker = !buildSourceNative(carrier.Spec)
	}
	if docker {
		return "dockerCommand"
	}
	return "startCommand"
}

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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderenv"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// initialDeployHookAnnotation persists the blueprint-declared initialDeployHook
	// command on the App CR so reads can echo it back. CR-annotation-only: the
	// operator need not know about it, keeping the feature CRD-neutral.
	initialDeployHookAnnotation = "bex.co/initial-deploy-hook"
	// initialDeployHookRanAnnotation is set to "true" once the hook has run to
	// success. Its presence gates subsequent blueprint syncs so the hook never
	// reruns (w2/m45), and the operator reads it as a completion marker beside
	// status.initialDeployHookCompleted (w33/m435).
	initialDeployHookRanAnnotation = appv1alpha1.AnnotationInitialDeployHookRan
)

// deployAuthorityKey carries the Blueprint DeployRequest on the apply context
// so per-resource sinks (applyDatabase / applyKeyValue / applyBlueprintCreate)
// can re-assert execution without widening every helper signature (w8/m39).
type deployAuthorityKey struct{}

// blueprintDeploysKey carries the services a Blueprint apply has opened a
// deploy for, by public id, so the env-group rolls that follow its service
// writes skip them: their new release already reads the groups' new values,
// and a second roll would cancel it (w4/633).
type blueprintDeploysKey struct{}

func withBlueprintDeploys(ctx context.Context) (context.Context, map[string]bool) {
	deployed := map[string]bool{}
	return context.WithValue(ctx, blueprintDeploysKey{}, deployed), deployed
}

func noteBlueprintDeploy(ctx context.Context, a *appv1alpha1.App) {
	if deployed, ok := ctx.Value(blueprintDeploysKey{}).(map[string]bool); ok {
		deployed[core.AppPublicID(a)] = true
	}
}

func withDeployAuthority(ctx context.Context, req DeployRequest) context.Context {
	// Carry BlueprintID (and Confirm) for resource claims even when generation
	// is zero — mid-apply execution asserts still require generation+runID
	// (requireBlueprintExecution), but ownership claims need the identity on
	// every Blueprint apply path (w8/m40).
	if req.BlueprintID == "" {
		return ctx
	}
	return context.WithValue(ctx, deployAuthorityKey{}, req)
}

func requireDeployAuthority(ctx context.Context, s *Service) error {
	req, ok := ctx.Value(deployAuthorityKey{}).(DeployRequest)
	if !ok {
		return nil
	}
	return s.requireBlueprintExecution(ctx, req)
}

// deploy.go is the deploy-from-chat mapper (pillar 4): it turns a repo + a
// Render Blueprint-shaped render.yaml into a stack of CreateRequests + Database specs and
// rides Core.Create, so "deploy this repo (web + worker + postgres)" is one agent
// call — no bespoke deploy endpoint (t001 amended 2026-07-08; multi-service form
// w1/m24). The single-service field mapping mirrors scripts/app-apply.sh, the
// reference render.yaml → CR projection.
//
// A render.yaml carries the Render Blueprint shape: top-level `services:` +
// `databases:` + `envVarGroups:`. All validation is all-or-nothing: one invalid entry rejects
// the whole apply with a per-entry error before any resource is written (w1/m24
// DoD), a new background worker on Free apart (freeWorkerRefusal). Re-applying an
// unchanged file is a per-resource idempotent no-op — no spurious restarts, no new
// deploy records.
//
// Blueprint field completeness (w1/m35): the five render.yaml env forms bex once
// rejected now work — `envVarGroups:` blocks materialize env groups (create/update
// by name), a service's `{fromGroup: <name>}` links a group's vars, `sync: false`
// and `generateValue` seed the mutable env-vars store SEED-ONCE (so a later sync
// never clobbers a dashboard edit or re-mints a secret), and
// `fromService.envVarKey` copies a sibling service's declared var by value. The
// env-groups + env-vars work rides the existing feature services through two
// narrow seams (EnvGroupApplier, EnvSeeder), engaged only when a manifest uses
// those forms.

// DeployRequest is the deploy-from-chat input: a git repo plus its render.yaml
// (render.yaml-shaped manifest). Repo/Branch, when set, override the manifest's
// per-service repo/branch — an agent that already knows the checkout it is
// deploying need not duplicate it in the file — unless ContainingSource is set.
type DeployRequest struct {
	// OwnerID is the workspace to deploy INTO — the same optional, membership-checked
	// `ownerId` contract Create has (w6/m14). Empty means the caller's default
	// workspace. Deploy creates a service, so an MCP call's explicit workspaceId
	// must land its deploy there, not in whichever workspace the caller happens
	// to resolve to.
	OwnerID string
	// BlueprintID is the Git-connected Blueprint this apply runs FOR (runSync /
	// CreateBlueprint); it drives ownership stamping and the cross-blueprint
	// conflict preflight (w8/m23). Empty = a non-blueprint deploy: no stamping,
	// no ownership enforcement (manual resources adopt freely, unchanged).
	BlueprintID string
	// BlueprintGeneration is the admitted execution generation the apply runs
	// under (w8/m37 t003 + w8/m39). Zero = unguarded (direct deploy, legacy
	// paths): stamping and mid-apply asserts are skipped. Non-zero = every
	// mutation family re-asserts this generation still owns active_run_id, and
	// the ownership stamp lands only while that claim holds.
	BlueprintGeneration int64
	// BlueprintRunID is the admitted sync run id paired with BlueprintGeneration
	// (w8/m39). Empty with a non-zero generation is treated as unguarded so
	// legacy callers without a run claim do not spuriously assert.
	BlueprintRunID string
	Repo           string
	Branch         string
	// ContainingSource marks Repo/Branch as the source of the Blueprint that
	// contains Manifest (Blueprint preview, create and sync) rather than a
	// direct deploy's explicit target: a service's declared repo and branch
	// win, and Repo/Branch are only Render's default for omitted ones (w8/m78).
	ContainingSource bool
	Manifest         string
	// EnvVarValues supplies sync:false values collected by an interactive
	// Blueprint create flow. They are never included in a validation plan or an
	// App spec; apply seeds them once into the mutable env store.
	EnvVarValues map[string]string
	// ManualEnvVars are a direct deploy's values for the sync: false variables
	// Manifest leaves without one, as an approval takes them. DeployStack keys
	// them into EnvVarValues (w34-routine/634).
	ManualEnvVars []ManualEnvVar
	// resourceSuffix is the create_new suffix of the Blueprint the manifest
	// belongs to (w2/m261); empty for adopt and for direct deploys.
	resourceSuffix string
	// One-step create can receive answers before the copy names are known.
	acceptDeclaredServicePrompts bool
	blueprintUpdate              bool // a later sync, even for resources it creates
	// plannedActions is the admitted sync's stored plan_actions slice, so
	// deployParsedStack records action_states parallel to it (w3/136).
	plannedActions []BlueprintPlanAction
	// currentActions is the current-state plan the caller made for this
	// apply, whose creates deployParsedStack previews before its first write
	// (refuseStackCreates); nil when the caller previewed them itself.
	currentActions []BlueprintPlanAction
	// Confirm is the takeover phrase (BlueprintTakeoverConfirmation) that moves
	// a resource another Blueprint manages to the one being applied. An apply
	// with no Blueprint ignores it, and a protected environment asks for no
	// phrase (w8/187).
	Confirm string
	// invalid is a repo or branch a direct deploy was sent blank (of), refused
	// once the caller is authorized.
	invalid error
}

// of adds the repository and branch a direct deploy sent. Read as left out, a
// blank one deployed the Blueprint file's, or the default branch, and not what
// the caller asked for (w34-routine/622).
func (req DeployRequest) of(repo, branch *string) DeployRequest {
	req.Repo, req.Branch = derefString(repo), derefString(branch)
	req.invalid = cmp.Or(
		core.BlankArgument(repo, "repo must name the repository to deploy; leave it out to deploy the one in bexYaml"),
		core.BlankArgument(branch, "branch must name the branch to deploy; leave it out to deploy the one in bexYaml"))
	return req
}

// EnvGroupApplier is the blueprint apply path's seam onto the env-groups feature
// (*envgroups.Service satisfies it structurally): materialize a render.yaml's
// envVarGroups: by name and link them to services via fromGroup, and link the
// create form's chosen groups as a new service is written (w4/731). Kept to the
// narrow read/apply methods those flows need so apps never imports envgroups.
type EnvGroupApplier interface {
	// WithInitialEnvGroups prepares ordered refs and membership around first
	// creation. complete publishes durable creation only after links commit.
	WithInitialEnvGroups(ctx context.Context, names []string, a *appv1alpha1.App, create, complete func() error) error
	// WithInitialEnvGroupIDs is WithInitialEnvGroups for groups named by id,
	// the create form's Linked Environment Groups (CreateRequest.EnvGroupIDs).
	WithInitialEnvGroupIDs(ctx context.Context, ids []string, a *appv1alpha1.App, create, complete func() error) error
	// CheckInitialEnvGroupIDs refuses, writing nothing, what
	// WithInitialEnvGroupIDs would refuse before its first write.
	CheckInitialEnvGroupIDs(ctx context.Context, ids []string, a *appv1alpha1.App) error
	// GroupNames returns every existing env group's name, for pre-flighting an
	// unknown fromGroup reference before any write (all-or-nothing).
	GroupNames(ctx context.Context) ([]string, error)
	// GroupIDsByName returns the acting workspace's non-secret env-group
	// identity map. Blueprint reads use it for resources[] and current-state
	// plans without crossing the env-group package boundary or reading values.
	GroupIDsByName(ctx context.Context) (map[string]string, error)
	// ApplyEnvGroup upserts a group by name (create if absent, reconcile its vars);
	// literals re-sync to their value, generates mint once. Idempotent. A
	// change returns the roll it owes the group's linked services, run once
	// the apply's service writes are done (deployed: the services the apply
	// already deployed, by public id); nil when nothing is owed (w4/633).
	// entry is what a write into a protected environment places first, nil for
	// nothing. A group it holds (EnvGroupEntry.Hold) stays held until
	// ReleaseEnvGroups.
	ApplyEnvGroup(ctx context.Context, name string, literals map[string]string, generates []string, entry *core.EnvGroupEntry) (roll func(ctx context.Context, deployed map[string]bool) error, err error)
	// HoldEnvGroup holds the named group, whose variables the sync does not
	// write, if its values are an Admin's now. A group that does not exist is
	// left out.
	HoldEnvGroup(ctx context.Context, name string, hold core.EnvGroupHold) error
	// ReleaseEnvGroups ends, at the end of a sync of blueprintID, what its syncs
	// hold of the groups in names and of those that link one of services.
	// finished says that everything the sync writes has landed: a hold that no
	// place or link has taken over stays otherwise.
	ReleaseEnvGroups(ctx context.Context, blueprintID string, names, services []string, finished bool) error
	// LinkedGroupNames is the names of the groups an existing App already links,
	// in its link order (w8/m64). Group identity only; no values are read.
	LinkedGroupNames(ctx context.Context, a *appv1alpha1.App) ([]string, error)
	// GroupEnvValue reads the named group's variable for a Blueprint copy of
	// it, with the reveal's own checks; ok is false when the group does not
	// set it (w4/m742).
	GroupEnvValue(ctx context.Context, name, key string) (value string, ok bool, err error)
	// LinkEnvGroup links the named group to a service. Idempotent (an already-linked
	// service is not re-patched, so a re-apply doesn't roll the pod). Under
	// rollout.WithSaveOnly the link waits for the release the caller is about
	// to stamp instead of deploying itself (w36/035).
	LinkEnvGroup(ctx context.Context, name, service string) error
	// UnlinkEnvGroup takes such a waiting link back, when the caller stamped no
	// release. Idempotent.
	UnlinkEnvGroup(ctx context.Context, name, service string) error
	// SetGroupEnvironment assigns the named group to an environment, or to
	// workspace scope for "". Called after ApplyEnvGroup, which may have placed
	// it already, when a Blueprint env group is declared under a
	// projects[].environments[] nesting, or under ungrouped.envVarGroups.
	// Idempotent when already assigned.
	SetGroupEnvironment(ctx context.Context, name, environmentID string) error
}

// EnvSeeder is the blueprint apply path's seam onto the env-vars feature
// (*secrets.Service satisfies it structurally): seed a service's sync:false +
// generateValue vars into the mutable env store SEED-ONCE. companion, the sync's
// change of the same service, shares the App patch that carries a new seed, and
// runs alone when there is none (w34-routine/571).
type EnvSeeder interface {
	SeedEnvVars(ctx context.Context, service string, literals map[string]string, generates []string, companion ...core.EnvCopyApply) error
}

// EnvCopier writes a service's fromService.envVarKey copies of its siblings'
// generateValue vars into its mutable env store: the value exists only after
// the apply mints it, and as a secret it never rides spec.Env (w1/m175).
// Reading a source is a sensitive reveal, authorized as one; a copy already
// equal to its source writes nothing and rolls nothing. CopiedEnvValues only
// reads the sources; WriteEnvCopies writes values the apply read itself
// (a live copy, w4/m742) the same way, with the seeds of a service that has
// both, in one store write.
type EnvCopier interface {
	CopiedEnvValues(ctx context.Context, copies []core.EnvVarCopy) (map[string]string, error)
	WriteEnvCopies(ctx context.Context, to string, values map[string]string, seeds core.EnvSeeds, companion ...core.EnvCopyApply) error
}

// BlueprintGroupingStore is the narrow store seam used by Render's canonical
// projects[].environments[] Blueprint vocabulary. The apply path resolves or
// creates groups by name, then threads the resulting environment id through the
// same resource-create paths as REST/GraphQL/MCP.
// BlueprintGroupingStore is the store surface the grouping apply loop writes
// through — an alias of store.GroupingStore so the same loop runs against the
// pool-backed store and RunGroupingTx's transaction-scoped facade (w8/m20).
type BlueprintGroupingStore = store.GroupingStore

// BlueprintGroupingTxRunner runs a grouping apply atomically: every grouping
// row written inside fn commits together or rolls back together (w8/m20 t001
// — a mid-loop failure must not persist a partial set). *store.PGStore
// satisfies it; a Service without it applies groupings non-transactionally
// (test fakes, legacy wiring).
type BlueprintGroupingTxRunner interface {
	RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error
}

// EnvironmentAssigner is the narrow store seam the Blueprint apply path uses to
// record a service's project/environment assignment on its store row; a Store
// without it makes an environment-changing apply ErrWorkspacesUnavailable.
type EnvironmentAssigner interface {
	// SetAppEnvironment assigns the row; exit vets the environment it leaves
	// under the row lock (w4/m232). It writes only a placement the row does
	// not already hold, and returns the move it made, nil when it made none
	// (w9/093).
	SetAppEnvironment(ctx context.Context, appID, projectID, environmentID string, exit core.EnvironmentExitGuard) (*core.ServiceMove, error)
}

// StackResult is the set of resources one stack deploy created (or converged):
// env groups first (fromGroup links need them), then databases (dependents
// reference them via fromDatabase), then services. Datastores and services are
// individually pollable via their status. Every resource kind the validation
// plan can act on is reported back (w6/064) — envGroups is a bex
// name choice: Render's public API declares no blueprint apply-result shape
// (its sync object carries only id/commit/state), so the field follows the
// GET /v1/env-groups vocabulary. REST and MCP answer it as renderStack, whose
// services are Render's service object.
type StackResult struct {
	Services  []AppView
	Databases []StackDatabaseView
	KeyValues []StackKeyValueView
	EnvGroups []StackEnvGroupView
	// BuildSources are the build sources the Blueprint declares (ADR097 §
	// Blueprints).
	BuildSources []StackBuildSourceView
	// RequiredManualEnvVars are the sync: false variables of the services and
	// build sources the apply created that it was given no value for, as the
	// plan lists them. They are unset (w34-routine/634). A sync has them only
	// until the Blueprint's whole file has been applied once (blueprintUpdate).
	RequiredManualEnvVars []ManualEnvVar
}

// StackDatabaseView is the minimal managed-Postgres projection a stack deploy
// returns — enough for an agent to poll (stable id + name + status). The full Render-shaped
// postgres object (connection info, replicas) is the postgres feature's
// get_postgres / GET /v1/postgres/{id} surface; a stack deploy does not duplicate it.
type StackDatabaseView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // postgres.ServedStatus, as get_postgres answers it

	ref databaseRef
}

// databaseRef is what a fromDatabase reference resolves to: the Database's
// resource id and the Secret currently carrying its default credential
// (CNPG's "-app", or the default credential's own Secret once a credential
// rotation has been applied). Each credential has its own Secret, so every
// rotation changes the name a reference resolves to and the next sync plans
// and applies it (w8-routine/440).
type databaseRef struct{ id, secret string }

func databaseRefOf(d *appv1alpha1.Database) databaseRef {
	return databaseRef{id: d.Name, secret: d.CurrentConnectionSecretName()}
}

type StackKeyValueView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // keyvalue.ServedStatus, as get_key_value answers it
}

// StackEnvGroupView is the minimal env-group projection a stack deploy returns
// — stable id + name, the StackDatabaseView precedent minus the status a group
// (applied synchronously, nothing to poll) does not have. Full contents remain
// the env-groups feature's GET /v1/env-groups/{envGroupId} surface.
type StackEnvGroupView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StackBuildSourceView is an applied build source: its bds- id and name.
type StackBuildSourceView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// --- manifest shape (render.yaml Blueprint vocabulary) ---

// bexManifest is the legacy Go type used to adapt compiler-validated render.yaml
// source. Services may be declared under
// the Blueprint key `services:`; databases live under `databases:`; env groups under
// `envVarGroups:` (materialized by name at apply, w1/m35).
type bexManifest struct {
	Services     []bexService     `json:"services"`     // Blueprint services list
	Databases    []bexDatabase    `json:"databases"`    // Blueprint databases list
	EnvVarGroups []bexEnvGroup    `json:"envVarGroups"` // Blueprint env-groups list
	BuildSources []bexBuildSource `json:"buildSources"` // Blueprint build sources (ADR097 § Blueprints)
	Projects     []bexProject     `json:"projects"`
	Ungrouped    *bexResources    `json:"ungrouped"`
}

type bexResources struct {
	Services     []bexService     `json:"services"`
	Databases    []bexDatabase    `json:"databases"`
	EnvVarGroups []bexEnvGroup    `json:"envVarGroups"`
	BuildSources []bexBuildSource `json:"buildSources"`
}

type bexProject struct {
	Name         string           `json:"name"`
	Environments []bexEnvironment `json:"environments"`
	BuildSources []bexBuildSource `json:"buildSources"`
}

type bexEnvironment struct {
	bexResources
	Name        string                    `json:"name"`
	Networking  bexEnvironmentNetworking  `json:"networking"`
	Permissions bexEnvironmentPermissions `json:"permissions"`
}

type bexEnvironmentNetworking struct {
	Isolation string `json:"isolation"`
}

type bexEnvironmentPermissions struct {
	Protection string `json:"protection"`
}

// bexEnvGroup is one entry in envVarGroups: a named, reusable set of env vars a
// service links via `{fromGroup: <name>}`. Per Render, a group var is a literal
// ({key,value}) or a `generateValue: true` — a group may NOT reference services or
// other groups (no fromService/fromDatabase/fromGroup) and may NOT carry
// `sync: false` (Render ignores such a var); bex rejects those with a clear
// per-entry error rather than silently dropping the variable.
type bexEnvGroup struct {
	Name    string      `json:"name"`
	EnvVars []bexEnvVar `json:"envVars"`
}

// bexService is one entry in services:. It accepts Render Blueprint field names
// (plan, numInstances, type, runtime, domains, staticPublishPath, …).
// Fields bex does not honor are parsed elsewhere or rejected with a clear error
// (see the "Blueprint / render.yaml IaC" row in
// docs/ADR018/deployment-sources-iac.md for the field-by-field map).
type bexService struct {
	Name    string `json:"name"`
	Type    string `json:"type"`    // render.yaml short type: web|pserv|worker|cron (empty=web); runtime:static => static_site
	Runtime string `json:"runtime"` // render.yaml runtime; "static" selects static_site, "image" => prebuilt
	Plan    string `json:"plan"`    // render.yaml plan (Render spelling)
	// Region is the Render region the entry names: the schema enum has refused
	// anything else, and a new resource records it, or frankfurt when it names
	// none, with the data center it maps to and reads it back
	// (resourcemeta.StampRegion; ADR049 D7, w9/105, ADR128).
	Region string    `json:"region"`
	Repo   string    `json:"repo"`
	Branch string    `json:"branch"`
	Image  *bexImage `json:"image,omitempty"` // render.yaml image: {url}
	// Builder is deliberately retained only to issue a migration error. New
	// Blueprint build strategies live under x-bex.builder so an official Render
	// field can never be mistaken for a bex extension.
	Builder string        `json:"builder"`
	XBex    *bexExtension `json:"x-bex,omitempty"`
	// BuildSource links the service to a build source by name, which then
	// provides all its source and build configuration (ADR097 § Blueprints).
	BuildSource string `json:"buildSource"`
	// RegistryCredential is render.yaml's service-level private-registry
	// credential reference (w8/m19 t005).
	RegistryCredential *bexRegistryCredentialRef `json:"registryCredential"`
	RootDir            string                    `json:"rootDir"`
	// BuildFilter is render.yaml's Build Filters (paths/ignoredPaths globs) — the
	// same {paths, ignoredPaths} shape every surface uses (BuildFilterView).
	BuildFilter             *BuildFilterView    `json:"buildFilter"`
	BuildCommand            string              `json:"buildCommand"`
	StartCommand            string              `json:"startCommand"`
	DockerCommand           string              `json:"dockerCommand"`
	DockerfilePath          string              `json:"dockerfilePath"` // Render's Dockerfile Path, relative to rootDir; docker runtime only
	DockerContext           string              `json:"dockerContext"`  // Render's Docker build context dir, relative to rootDir (w8/m128)
	Routes                  []StaticRouteView   `json:"routes"`
	Headers                 []StaticHeaderView  `json:"headers"`
	NumInstances            int32               `json:"numInstances"` // render.yaml manual instance count
	HealthCheckPath         string              `json:"healthCheckPath"`
	Domains                 []string            `json:"domains"`
	Domain                  string              `json:"domain"`                  // deprecated single-domain spelling
	Schedule                string              `json:"schedule"`                // cron expression, required when type is cron
	MaxShutdownDelaySeconds *int32              `json:"maxShutdownDelaySeconds"` // Render's graceful SIGTERM window (1-300; default 30)
	PreDeployCommand        string              `json:"preDeployCommand"`        // render.yaml Pre-Deploy Command (spec.preDeployCommand)
	InitialDeployHook       string              `json:"initialDeployHook"`       // render.yaml one-time command, run after the first successful deploy (w2/m45, w33/m435)
	Scaling                 *bexScaling         `json:"scaling"`                 // render.yaml autoscaling block (w2/m49)
	MaintenanceMode         *bexMaintenanceMode `json:"maintenanceMode"`         // Render: paid web services only; uri optional
	AutoDeploy              *bool               `json:"autoDeploy"`              // deprecated render.yaml bool; nil => default
	AutoDeployTrigger       string              `json:"autoDeployTrigger"`       // render.yaml: commit|checksPass|off
	RenderSubdomainPolicy   string              `json:"renderSubdomainPolicy"`
	StaticPublishPath       string              `json:"staticPublishPath"` // render.yaml static-site publish dir
	EnvVars                 []bexEnvVar         `json:"envVars"`
	IPAllowList             []bexIPEntry        `json:"ipAllowList"`
	// Disk is render.yaml's per-service persistent disk (ADR082 D7). Absent
	// PRESERVES an existing disk rather than detaching it: Blueprint sync never
	// deletes a resource a file stopped mentioning, and silently destroying a
	// volume would be the most expensive possible reading of an omission.
	Disk                *bexDisk `json:"disk"`
	MaxmemoryPolicy     string   `json:"maxmemoryPolicy"`
	PersistenceMode     string   `json:"persistenceMode"`
	PreviewPlan         string   `json:"previewPlan"`
	PullRequestPreviews *bool    `json:"pullRequestPreviewsEnabled"`
	// Neither field exists in Render's Blueprint service schema. Keeping them
	// explicit lets bex reject the common create-body/Blueprint mix-up by name
	// instead of silently dropping it.
	EnvironmentID string            `json:"environmentId"`
	SecretFiles   []secretFileInput `json:"secretFiles"`
}

// bexDisk is render.yaml's `disk` block, field-for-field.
type bexDisk struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	// SizeGB is optional in Render's schema and defaults to 10 for a new disk;
	// an existing one keeps its size (blueprintOmitsDiskSize).
	SizeGB *int32 `json:"sizeGB"`
}

type bexMaintenanceMode struct {
	Enabled bool   `json:"enabled"`
	URI     string `json:"uri"`
}

// bexScaling is render.yaml's `scaling:` block — Render's autoscaling config at
// Blueprint create time (w2/m49). Mirrors Render's minInstances/maxInstances/
// targetCPUPercent/targetMemoryPercent fields; at least one target is required
// when the block is present (validated in specFromCreate via SetAutoscalingRequest).
type bexScaling struct {
	MinInstances        int32  `json:"minInstances"`
	MaxInstances        int32  `json:"maxInstances"`
	TargetCPUPercent    *int32 `json:"targetCPUPercent"`
	TargetMemoryPercent *int32 `json:"targetMemoryPercent"`
}

// bexImage is render.yaml's `image: {url, creds}` — bex honors just the url.
type bexImage struct {
	URL   string                    `json:"url"`
	Creds *bexRegistryCredentialRef `json:"creds"`
}

type bexExtension struct {
	Builder string `json:"builder"`
}

// bexRegistryCredentialRef is render.yaml's registryCredential / image.creds
// shape: a by-name reference to a registry credential already configured in
// the workspace (the /v1/registrycredentials objects). The name resolves to a
// credential id at validate/apply time (w8/m19 t005).
type bexRegistryCredentialRef struct {
	FromRegistryCreds bexFromRegistryCreds `json:"fromRegistryCreds"`
}

type bexFromRegistryCreds struct {
	Name string `json:"name"`
}

// bexDatabase is one entry in databases:. Field names follow render.yaml; bex
// honors plan/diskSizeGB/postgresMajorVersion/ipAllowList/readReplicas/
// highAvailability/storageAutoscalingEnabled/connectionPool plus the create-time
// physical databaseName/user. Region is accepted like every other surface
// (ADR049 D7, w8/152): the schema enum has already refused anything that is
// not a Render region, and a new database reads the
// region back (resourcemeta.StampRegion, w9/105).
type bexDatabase struct {
	Name                      string                            `json:"name"`
	Region                    string                            `json:"region"`
	DatabaseName              string                            `json:"databaseName"`
	User                      string                            `json:"user"`
	Plan                      string                            `json:"plan"`
	DiskSizeGB                int32                             `json:"diskSizeGB"`
	StorageAutoscalingEnabled *bool                             `json:"storageAutoscalingEnabled"`
	ConnectionPool            string                            `json:"connectionPool"`
	PostgresMajorVersion      string                            `json:"postgresMajorVersion"`
	IPAllowList               []bexIPEntry                      `json:"ipAllowList"`
	ReadReplicas              []appv1alpha1.DatabaseReadReplica `json:"readReplicas"`
	HighAvailability          *bexHA                            `json:"highAvailability"`
	EnvironmentID             string                            `json:"environmentId"`
}

// bexIPEntry is one CIDR in render.yaml's ipAllowList: [{source, description}].
type bexIPEntry struct {
	Source      string `json:"source"`
	Description string `json:"description"`
}

// bexHA is render.yaml's highAvailability: {enabled}.
type bexHA struct {
	Enabled bool `json:"enabled"`
}

// bexEnvVar is one envVars entry. The forms bex honors (w1/m35 closed the last
// gaps): a literal {key,value} → a plain spec.Env var (re-synced each apply);
// {fromDatabase} → a secretRef into the DB's connection Secret; {fromService}
// with a property (host/port/hostport) → a literal, or with envVarKey → a copy of
// a sibling service's declared var; {generateValue: true} → a server-minted secret
// seeded once; {key, sync:false} → a literal seeded once into the mutable env
// store; and a KEYLESS {fromGroup: <name>} → links every var of the named env
// group. sync:false and generateValue land in the mutable env-vars store (not
// spec.Env), so a later dashboard edit wins and a re-sync never overwrites them.
type bexEnvVar struct {
	Key           string      `json:"key"`
	Value         string      `json:"value"`
	GenerateValue bool        `json:"generateValue"`
	Sync          *bool       `json:"sync"`
	FromDatabase  *bexFromRef `json:"fromDatabase"`
	FromService   *bexFromRef `json:"fromService"`
	FromGroup     string      `json:"fromGroup"`
	// valueSet records a declared value, so an explicit "" is a literal
	// rather than an omission (w8/092, ADR049 D5).
	valueSet bool
}

// hasValue reports whether the entry declares a literal value, empty or not.
func (e bexEnvVar) hasValue() bool {
	return e.valueSet || e.Value != ""
}

// UnmarshalJSON accepts a number for value, which the pinned schema allows
// (envVarFromKeyValue.value is string|number). The compiler has already parsed
// it to an int64/float64, so the process gets Go's JSON text for that number
// (47, 47.5, 1e3 → 1000; magnitudes ≥ 1e21 keep exponent form). Taking the raw
// text means integers never round-trip through float64. Strings, omission and
// null keep the plain string decode.
func (e *bexEnvVar) UnmarshalJSON(data []byte) error {
	type plain bexEnvVar
	var raw struct {
		plain
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*e = bexEnvVar(raw.plain)
	value := bytes.TrimSpace(raw.Value)
	e.valueSet = len(value) > 0 && !bytes.Equal(value, []byte("null"))
	switch {
	case !e.valueSet:
	case value[0] == '-' || (value[0] >= '0' && value[0] <= '9'):
		e.Value = string(value)
	default:
		return json.Unmarshal(value, &e.Value)
	}
	return nil
}

// bexFromRef is the fromDatabase / fromService target. property is the
// connectionString/host/port/... to pull; envVarKey references another env var
// (fromService only) — resolved by resolveRef, which copies the sibling
// service's declared value at parse time.
type bexFromRef struct {
	Name      string `json:"name"`
	Type      string `json:"type"`      // fromService: the referenced service's type
	Property  string `json:"property"`  // connectionString|host|port|user|password|database|hostport
	EnvVarKey string `json:"envVarKey"` // fromService alternate: copy another env var
}

// --- the parsed stack (validated, env fully resolved) ---

// parsedStack is the all-or-nothing-validated projection of a render.yaml: an
// ordered env-group, database, then service set, ready to apply. Same-file
// cross-resource references are validated here; the ones whose value depends
// on an applied resource (fromDatabase secret names, fromService host slugs)
// are carried as deferred refs and resolved during apply.
type parsedStack struct {
	envGroups    []parsedEnvGroup
	services     []parsedService
	databases    []parsedDatabase
	keyValues    []parsedKeyValue
	buildSources []parsedBuildSource
	groupings    []parsedGrouping
	// sourceProjects are the projects that declare build sources but no
	// environment: the apply creates them for their build sources' scope.
	sourceProjects []string
	// source and ir are the file the stack was read from (located).
	source *BlueprintSource
	ir     BlueprintIR
}

// located are refusals of st's resources, each where the file has it.
func (st parsedStack) located(refused blueprintResourceErrors) []BlueprintValidationError {
	return blueprintResourceValidationErrors(st.source, st.ir, refused)
}

type parsedGrouping struct {
	projectName             string
	environmentName         string
	networkIsolationEnabled bool
	protectedStatus         string
	// protectionSpecified / isolationSpecified record whether the manifest's
	// permissions.protection / networking.isolation block was present at all.
	// Absence must PRESERVE an existing environment's current value, not force it
	// disabled: writing absence as a negative assertion let a Blueprint that never
	// mentions protection silently downgrade a protected/isolated environment
	// (round-21 finding 1). Carried like a service field's presence flag so the
	// apply can tell "leave unchanged" from "explicitly disable".
	protectionSpecified bool
	isolationSpecified  bool
	// pointer is the environment's authored JSON pointer
	// (#/projects/<i>/environments/<j>), where validation locates its plan
	// refusals (w8/m138 t013).
	pointer string
}

// desiredIsolation is the network isolation the apply persists for an
// environment that has current: the manifest's value when its
// networking.isolation block is present, else current unchanged (round-21
// finding 1). Validation and apply share it so they cannot drift.
func (g parsedGrouping) desiredIsolation(current bool) bool {
	if g.isolationSpecified {
		return g.networkIsolationEnabled
	}
	return current
}

// declaresControls reports whether the file sets the environment's protection
// or isolation; one that does neither changes neither (controls).
func (g parsedGrouping) declaresControls() bool {
	return g.protectionSpecified || g.isolationSpecified
}

// environmentControls are an environment's own settings a Blueprint declares:
// its permissions.protection and networking.isolation.
type environmentControls struct {
	protectedStatus string
	isolated        bool
}

// controls are the settings the apply leaves current with: each one the file
// declares, and current's own where the file omits it (round-21 finding 1).
func (g parsedGrouping) controls(current store.Environment) environmentControls {
	c := environmentControls{protectedStatus: current.ProtectedStatus, isolated: g.desiredIsolation(current.NetworkIsolationEnabled)}
	if g.protectionSpecified {
		c.protectedStatus = g.protectedStatus
	}
	return c
}

// protected reports whether c protects the environment.
func (c environmentControls) protected() bool {
	return c.protectedStatus == core.ProtectedStatusProtected
}

func (c environmentControls) protectionChanged(current store.Environment) bool {
	return cmp.Or(c.protectedStatus, core.ProtectedStatusUnprotected) != cmp.Or(current.ProtectedStatus, core.ProtectedStatusUnprotected)
}

func (c environmentControls) isolationChanged(current store.Environment) bool {
	return c.isolated != current.NetworkIsolationEnabled
}

// changed names, by their render.yaml paths, the settings c holds that
// current does not. The apply writes the environment when any differs, and
// the plan lists the same paths (w9/095).
func (c environmentControls) changed(current store.Environment) []string {
	var paths []string
	if c.isolationChanged(current) {
		paths = append(paths, "networking.isolation")
	}
	if c.protectionChanged(current) {
		paths = append(paths, "permissions.protection")
	}
	return paths
}

// patches are the writes that give current c: first what restricts more than
// current does, and last what restricts less (heldControls). They name only the
// settings that change, so one another call changed since current was read is
// kept (w34-routine/632): the other control, and the environment's IP rules,
// which Render's Blueprint schema does not declare.
func (c environmentControls) patches(current store.Environment) (first, last store.EnvironmentACLPatch) {
	of := func(restricts bool) *store.EnvironmentACLPatch {
		if restricts {
			return &first
		}
		return &last
	}
	if c.protectionChanged(current) {
		of(c.protected()).ProtectedStatus = &c.protectedStatus
	}
	if c.isolationChanged(current) {
		of(c.isolated).NetworkIsolationEnabled = &c.isolated
	}
	return first, last
}

// parsedEnvGroup is a validated envVarGroups[] entry: literal vars keyed to their
// value, plus the keys whose value the apply mints (generateValue). grouping is set
// when the group is declared under a projects[].environments[] nesting and carries
// the blueprintGroupingKey used to look up the environment ID after apply.
type parsedEnvGroup struct {
	name      string
	literals  map[string]string
	generates []string
	grouping  string
	// ungrouped is a group declared under `ungrouped.envVarGroups`, which
	// the apply takes out of its environment (w34-routine/317); a top-level
	// group keeps its scope.
	ungrouped bool
	// ignored are the sync:false entries, which Render ignores in a group
	// (w8/293), each as its located notice; a sync leaves those keys as they
	// are.
	ignored []error
}

// parsedService is a service ready to apply plus the blueprint env work deferred
// to apply time: fromGroup links, and the sync:false/generateValue vars seeded
// once into the mutable env store (never spec.Env, so a dashboard edit wins).
type parsedService struct {
	req CreateRequest
	// displayName is the entry's name as typed when req.Name, its resource
	// name, is another ("" otherwise): the label a service the apply creates
	// takes (w5/m150).
	displayName   string
	fields        map[string]BlueprintField
	databaseRefs  []bexEnvVar       // resolved after database IDs are known
	kvRefs        []bexEnvVar       // resolved after keyvalue CR names are known
	hostRefs      []hostRef         // fromService host/hostport/port — resolved at apply from the target's slug and serving port
	serviceDeps   []string          // declared sibling names referenced via fromService (host/hostport/port/envVarKey), deduplicated
	groupLinks    []string          // fromGroup names, linked as a create or a deploying update writes the service, or after any other update
	seedLiterals  map[string]string // sync:false literals, seeded once
	seedGenerates []string          // generateValue keys, minted + seeded once
	promptKeys    []string          // sync:false keys without a manifest value
	// env is the classified declaration the copy index was built from, and
	// stateCopies the envVarKey copies whose value depends on that service's
	// current links or seeds (w8/m64).
	env         serviceEnv
	stateCopies []stateCopy
	// generatedCopies are the envVarKey copies of a sibling's generateValue,
	// written into this service's store once the source is minted: with the
	// first write of a service the apply creates, after it otherwise (w1/m175).
	generatedCopies []generatedCopy
	// registryCredentialName is the declared fromRegistryCreds name (service
	// registryCredential or image.creds), resolved to a credential id by
	// resolveBlueprintRegistryCredentials before validate/apply (w8/m19 t005).
	registryCredentialName string
	grouping               string
	ungrouped              bool
}

// seeded reports whether the apply seeds a variable into the service's store.
func (p parsedService) seeded() bool { return len(p.seedLiterals)+len(p.seedGenerates) > 0 }

// mintSeeds is what the apply seeds into the service's store: its sync:false
// literals, and a value it mints for each generateValue key.
func (p parsedService) mintSeeds() (core.EnvSeeds, error) {
	generated, err := core.GenerateValues(p.seedGenerates)
	if err != nil {
		return core.EnvSeeds{}, fmt.Errorf("seeding env for %q: %w", p.req.Name, err)
	}
	return core.EnvSeeds{Literals: p.seedLiterals, Generated: generated}, nil
}

// ownedEnvNames are the env var names the service's manifest declares with a
// value of its own, sorted: its literals and its fromDatabase/fromService
// references, which a sync writes to spec.Env. sync:false, generateValue and
// fromGroup entries live in the mutable store or a group and are not listed.
func (p parsedService) ownedEnvNames() []string {
	var names []string
	for _, e := range p.req.Env {
		names = append(names, e.Name)
	}
	names = slices.AppendSeq(names, maps.Keys(p.env.literals))
	for _, r := range p.env.refVars {
		names = append(names, r.Key)
	}
	for _, r := range p.databaseRefs {
		names = append(names, r.Key)
	}
	for _, r := range p.kvRefs {
		names = append(names, r.Key)
	}
	for _, r := range p.hostRefs {
		names = append(names, r.key)
	}
	names = slices.DeleteFunc(names, func(name string) bool { return name == "" })
	slices.Sort(names)
	return slices.Compact(names)
}

// hostRef is a deferred fromService host/hostport/port reference: the env key,
// the sibling render.yaml name it targets, and the property. The hostname is
// the sibling's slug, minted at create (docs/ADR041-service-addresses.md D3),
// or a static site's public hostname (takesStaticHost). The port is resolved
// at sync, with one-time discovery for a new image (w33/m1145). refType and
// index are the authored fromService.type and envVars entry, which check and
// locate a reference to an existing workspace App (hostReferenceProblems).
type hostRef struct {
	key      string
	target   string
	property string
	refType  string
	index    int
}

// platformVarForType reports whether a service of appType has the platform
// variable at all; the git variables depend on the service's repo, which a
// copy of an image service's leaves empty, as on Render.
func platformVarForType(name, appType string) bool {
	probe := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appType, Expose: true, Repo: "https://example.invalid/o/r"}}
	_, ok := renderenv.Value(probe, name, "example.invalid")
	return ok
}

// carriesPort reports whether the reference's value includes the target's port.
func (ref hostRef) carriesPort() bool {
	return ref.property != serviceRefPropertyHost && !strings.HasPrefix(ref.property, platformEnvRefProperty)
}

// serviceRefPort is the port a Blueprint fromService port/hostport reference
// resolves to for target (w6/188, ADR089 § Port slice decisions item 4):
//   - for a configured (non-image-port) service: target.ServingPort();
//   - for an image-port service: the promoted ServingNetwork.PrimaryPort once
//     served, else an explicitly configured port (PORT env or configured mode),
//     else Render's default 10000 (matching Render's create response, w9/104,
//     and InternalAddress).
//
// pending is true only for the fallback while the first image is unserved.
// An unpromoted first-deploy ImageNetwork candidate is never propagated before
// promotion: a service like render-examples/redis (FROM redis:6-alpine EXPOSE
// 6379, listening on redis.conf port 10000) or RabbitMQ (EXPOSE 4369 before
// HTTP selection finds 15672) would otherwise flap consumers onto an unserved
// declared port.
func serviceRefPort(target *appv1alpha1.App) (port int32, pending bool) {
	if !target.Spec.HasImagePorts() {
		if target.Status.EnvPort == 0 && target.Status.ActiveRevision == "" {
			if port := provisionalEnvPort(target, createSeed{}); port > 0 {
				return port, false
			}
		}
		return target.ServingPort(), false
	}
	if target.Status.ServingNetwork != nil {
		return target.Status.ServingNetwork.PrimaryPort, false
	}
	if port, ok := target.ConfiguredImagePort(); ok && port > 0 {
		return port, false
	}
	// Before the operator reconciles a newly created App and stamps
	// Status.EnvPort, a literal PORT on Spec.Env already names the port it
	// will select (as materializeNewApp reports via provisionalEnvPort).
	if port := provisionalEnvPort(target, createSeed{}); port > 0 {
		return port, false
	}
	return appv1alpha1.DefaultPort, target.Status.ActiveRevision == ""
}

// env materializes the reference from target's slug and serviceRefPort, or from
// a platform variable (a static site's host is its RENDER_EXTERNAL_HOSTNAME).
// ok is false only for a platform variable the target lacks (such as a git
// variable on an image service). A port or hostport reference always resolves
// (using Render's default 10000 before an image-port target serves its first
// release, w6/188, w9/104), so a consumer's first deploy never gets an empty
// value.
func (ref hostRef) env(target *appv1alpha1.App, baseDomain string) (appv1alpha1.EnvVar, bool) {
	name, platform := strings.CutPrefix(ref.property, platformEnvRefProperty)
	if !platform && takesStaticHost(target.Spec.Type, ref.property) {
		name, platform = renderenv.ExternalHostname, true
	}
	if platform {
		value, ok := renderenv.Value(target, name, baseDomain)
		return appv1alpha1.EnvVar{Name: ref.key, Value: value}, ok
	}
	port, _ := serviceRefPort(target)
	return appv1alpha1.EnvVar{Name: ref.key, Value: ref.addressValue(target, port)}, true
}

func (ref hostRef) addressValue(target *appv1alpha1.App, port int32) string {
	slug := target.Spec.PlatformSubdomain(target.Name)
	switch ref.property {
	case serviceRefPropertyHostPort:
		return fmt.Sprintf("%s:%d", slug, port)
	case serviceRefPropertyPort:
		return strconv.Itoa(int(port))
	}
	return slug
}

type parsedDatabase struct {
	name string
	// region is the entry's Render region, recorded on a new database only.
	region    string
	spec      appv1alpha1.DatabaseSpec
	fields    map[string]BlueprintField
	grouping  string
	ungrouped bool
}

type parsedKeyValue struct {
	name string
	// region is the entry's Render region, recorded on a new store only.
	region    string
	spec      appv1alpha1.KeyValueSpec
	fields    map[string]BlueprintField
	grouping  string
	ungrouped bool
}

func blueprintGroupingKey(projectName, environmentName string) string {
	return projectName + "\x00" + environmentName
}

const (
	// Database property names from render.yaml fromDatabase references
	dbPropertyConnectionString     = "connectionString"
	dbPropertyConnectionPoolString = "connectionPoolString"
	dbPropertyHost                 = "host"
	dbPropertyPort                 = "port"
	dbPropertyUser                 = "user"
	dbPropertyPassword             = "password"
	dbPropertyDatabase             = "database"

	// Service reference property names from render.yaml fromService references
	serviceRefPropertyHost     = "host"
	serviceRefPropertyPort     = "port"
	serviceRefPropertyHostPort = "hostport"

	// platformEnvRefProperty prefixes a hostRef that copies one of a sibling's
	// Render platform variables (renderenv) through fromService.envVarKey.
	platformEnvRefProperty = "renderenv:"
)

// dbPropertyKey maps a render.yaml fromDatabase property to the key in the CNPG
// "<stable-id>-app" connection Secret (the Secret vocabulary
// docs/ADR009-postgresql-management.md documents: username, password, dbname,
// host, port, uri).
var dbPropertyKey = map[string]string{
	dbPropertyConnectionString:     "uri",
	dbPropertyConnectionPoolString: "uri",
	dbPropertyHost:                 "host",
	dbPropertyPort:                 "port",
	dbPropertyUser:                 "username",
	dbPropertyPassword:             "password",
	dbPropertyDatabase:             "dbname",
}

// serviceRefProperty is the set of fromService properties bex honors for a
// web/private service (host/port/hostport), and for a static site its host
// alone (takesStaticHost). All three resolve at apply to literal env values
// (hostRef): the sibling's slug — the hostname the operator's slug-named
// Service makes resolvable in-cluster (docs/ADR041-service-addresses.md D3,
// w9/m57) — and its serving port (w6/m148).
var serviceRefProperty = map[string]bool{
	serviceRefPropertyHost: true, serviceRefPropertyPort: true, serviceRefPropertyHostPort: true,
}

// kvPropertyKey maps a render.yaml fromService (type:keyvalue/redis) property to
// the key in the keyvalue credentials Secret (the operator writes uri/host/port/
// password/username; docs/ADR021-keyvalue-management.md).
// kvManifestProperties is the Key Value property list validation recommends:
// the ones the pinned render.yaml schema accepts. password stays in
// kvPropertyKey for the resolver only; the schema refuses it (w8/098).
const kvManifestProperties = "connectionString, host, or port"

var kvPropertyKey = map[string]string{
	"connectionString": "uri",
	"host":             "host",
	"port":             "port",
	"password":         "password",
}

// DeployStack applies a whole render.yaml in one call: databases first (dependents
// reference them via fromDatabase), then services, each as an idempotent upsert.
// Compilation and current-state admission run before any write — one invalid
// entry rejects the whole apply with a per-entry error, nothing partially created.
// The one exception is a new background worker on Free: the apply writes the rest
// and fails there, as Render's sync does (freeWorkerStop), and its error names
// what it created.
func (s *Service) DeployStack(ctx context.Context, req DeployRequest) (StackResult, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return StackResult{}, err
	}
	if strings.TrimSpace(req.Manifest) == "" {
		return StackResult{}, fmt.Errorf("%w: bexYaml: must not be blank", core.ErrBadRequest)
	}
	if req.invalid != nil {
		return StackResult{}, req.invalid
	}
	if len(req.ManualEnvVars) > 0 {
		if err := checkManualEnvVars(req.ManualEnvVars); err != nil {
			return StackResult{}, err
		}
		req.EnvVarValues = manualEnvVarValues(req.ManualEnvVars)
	}
	req.Repo = strings.TrimSpace(req.Repo)
	if req.Repo != "" && !store.ValidRepo(req.Repo) {
		return StackResult{}, fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
	}
	return s.deployStack(ctx, req)
}

// deployStack is the unauthorized core; DeployStack authorizes once before
// parsing and applying the stack.
func (s *Service) deployStack(ctx context.Context, req DeployRequest) (StackResult, error) {
	// A deploy with repo is its Blueprint's, which finds its services as a sync
	// of that Blueprint does.
	manager := ""
	if req.Repo != "" {
		var err error
		if manager, err = s.deployRegistration(ctx, req); err != nil {
			return StackResult{}, err
		}
	}
	snap := s.newWorkspaceSnapshot(ctx)
	st, ir, err := s.compileStack(ctx, req, manager, snap)
	if err != nil {
		return StackResult{}, err
	}
	if err := s.requireBlueprintBuildSourceKeyGrants(ctx, st); err != nil {
		return StackResult{}, err
	}
	plan, _, err := s.blueprintActionPlan(ctx, ir, st, "", snap)
	if err != nil {
		return StackResult{}, err
	}
	req.currentActions = plan.Actions
	res, err := s.deployParsedStack(ctx, req, st, snap)
	var stopped *stoppedApplyError
	if errors.As(err, &stopped) {
		st = stopped.stop.written(st)
	}
	res.RequiredManualEnvVars = unansweredManualEnvVars(requiredManualEnvVarsFromStack(st, plan.Actions), req.EnvVarValues)
	if stopped != nil {
		stopped.unset = res.RequiredManualEnvVars
	}
	return res, answerStoppedApply(err)
}

// listWorkspaceDatabases fetches the workspace-scoped Database snapshot the
// Blueprint flows share (deployParsedStack, the existing-reference resolver,
// and the action-plan resolver). Mid-cutover twins (the live `<ws>` CR and its
// stale shared-namespace copy, same metadata.name) are collapsed here so every
// consumer — including the duplicate-display-name guards — sees one CR per id.
func (s *Service) listWorkspaceDatabases(ctx context.Context, tenantID string) (*appv1alpha1.DatabaseList, error) {
	list := &appv1alpha1.DatabaseList{}
	if err := s.Client.List(ctx, list, s.DatastoreListOptions(tenantID)...); err != nil {
		return nil, err
	}
	list.Items = core.DedupDatabaseTwins(list.Items)
	return list, nil
}

// listWorkspaceKeyValues is listWorkspaceDatabases' KeyValue twin.
func (s *Service) listWorkspaceKeyValues(ctx context.Context, tenantID string) (*appv1alpha1.KeyValueList, error) {
	list := &appv1alpha1.KeyValueList{}
	if err := s.Client.List(ctx, list, s.DatastoreListOptions(tenantID)...); err != nil {
		return nil, err
	}
	list.Items = core.DedupKeyValueTwins(list.Items)
	return list, nil
}

// deployParsedStack applies the exact validated stack produced by compileStack.
// It is deliberately separate from deployStack for flows (Blueprint create and
// sync) that must preflight before recording state, then apply that same result.
//
// Orchestration sequence (all-or-nothing, with dependencies, but for a file with
// a new background worker on Free: step 7 then leaves out the workers and the
// services that wait for a new one, every later step runs for what was written,
// and the apply ends in the workers' refusal, w8-routine/m1000):
// 1. Validate service specs (URL ownership, maintenance mode)
// 2. Read the workspace's Apps and datastores through the request's snapshot
// 3. Refuse another Blueprint's resources, then gate on payment method (paid plans)
// 4. Resolve cross-references to existing resources (by name → id/CR name)
// 5. Preflight env-groups, env-vars and protected placement (w3/m281)
// 6. Apply groupings (projects, environments), an environment's stricter settings among them — asserts Blueprint execution first
// 7. Apply env-groups → datastores → services (each family re-asserts); changed groups roll their linked services last (w4/633)
// 8. Patch the services a fromService reference cycle left unresolved (deferred host slugs)
// 9. Auto-register Blueprint row (enables subsequent sync operations)
// 10. Stamp ownership only while the admitted (generation, run) claim still holds
// 11. Release the env groups held for their links (releaseStackGroups) and apply the environment settings held until all of that was written (applyHeldControls)
func (s *Service) deployParsedStack(ctx context.Context, req DeployRequest, st parsedStack, snap *workspaceSnapshot) (res StackResult, err error) {
	// Every resource created below inherits the Blueprint attribution (w5/m97).
	// Keyed on the request rather than set by each caller because this is the
	// one function all three Blueprint paths funnel through — initial create,
	// manual sync, and the webhook auto-sync worker, which is not an HTTP
	// request at all. A direct DeployStack of a render.yaml carries no
	// BlueprintID and correctly keeps the surface it arrived on.
	if req.BlueprintID != "" {
		ctx = core.WithBlueprintApply(ctx)
		// A changed service's redeploy names the sync that opened it, the
		// deploy page's "Synced from" (w1/m659).
		ctx = store.WithBlueprintSync(ctx, req.BlueprintID, req.BlueprintRunID)
	}
	tracker := s.newBlueprintSyncActionTracker(req.BlueprintRunID, req.plannedActions)
	ctx = withBlueprintSyncActionTracker(ctx, tracker)
	defer func() {
		tracker.finish(ctx, err)
	}()
	// One index of the platform's host claims serves the preflight and every
	// service the apply writes, each of which records its claims in it.
	ctx = withHostClaimScope(ctx)
	// Every resource the apply creates is born inside the workspace's inbound
	// IP rules (w9/m388): read them once for the whole stack.
	ctx, err = s.withStackWorkspaceIPLayer(ctx)
	if err != nil {
		return StackResult{}, err
	}
	if err := s.requireBlueprintBuildSourceKeyGrants(ctx, st); err != nil {
		return StackResult{}, err
	}
	ctx, pre, err := s.deployParsedStackPreflight(ctx, req, st, snap)
	if err != nil {
		return StackResult{}, err
	}
	dbRefs, kvCRNames := pre.dbRefs, pre.kvCRNames
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return StackResult{}, err
	}
	ctx = withDeployAuthority(ctx, req)
	assignments, held, err := s.applyBlueprintGroupings(ctx, st.groupings)
	if err != nil {
		return StackResult{}, err
	}
	if err := s.applyBlueprintSourceProjects(ctx, st.sourceProjects, assignments); err != nil {
		return StackResult{}, err
	}
	// req.Confirm rides the context from here on — applyCreate's protection
	// guard (requireUnprotected) reads it via core.ConfirmFrom, the same
	// context seam Delete/Suspend's REST/GraphQL/MCP adapters use.
	ctx = core.WithConfirm(ctx, req.Confirm)
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	// A changed group owes its linked services a deploy. It is rolled after
	// the service writes, skipping each service they deployed, so a service
	// changed by both gets one deploy (w4/633). It runs even when a later
	// step fails: the group's values are already written.
	ctx, deployed := withBlueprintDeploys(ctx)
	// A service that leaves an environment is judged by where the sync
	// leaves the groups that link it (linkedEnvGroupHold).
	groupMoves := stackEnvGroupMoves(st.envGroups, assignments)
	ctx = withBlueprintGroupMoves(ctx, groupMoves)
	groupHolds, err := s.stackHeldGroups(ctx, st, pre.manager, assignments, snap)
	if err != nil {
		return res, err
	}
	rolls, err := s.applyStackEnvGroups(ctx, st, pre.envGroupRenames, assignments, groupHolds, snap, &res)
	// Each service as its own write left it, by manifest name.
	serviceApps := make(map[string]*appv1alpha1.App, len(st.services))
	written := false // set at the end alone: a panic runs the deferred steps too
	var stopped *stoppedApplyError
	defer func() { // the last to run: the sync's error once all else has landed
		if err == nil && stopped != nil {
			s.recordStoppedSync(ctx, st, stopped)
			err = stopped
		}
	}()
	defer func() {
		if rollErr := rollStackEnvGroups(context.WithoutCancel(ctx), rolls, deployed); err == nil {
			err = rollErr
		}
		if err = s.endStackHolds(ctx, groupHolds, held, pre.stop, written, err); err != nil {
			return
		}
		if len(rolls) > 0 {
			snap.forget() // a roll writes after the stamp read the workspace
		} else if snap.serviceMap == nil && !st.linksEnvGroups() {
			return // no Blueprint's stamp listed the Apps again, and no link changed a view
		}
		s.readBackStackServices(ctx, pre.stop.written(st), snap, serviceApps, res.Services)
	}()
	if err != nil {
		return res, err
	}
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	if err := s.applyStackDatastores(ctx, st, assignments, snap, dbRefs, kvCRNames, &res); err != nil {
		return res, err
	}
	// Links to a group the sync takes out of an environment land after the
	// move: a link judges the group's environment at link time, so linking
	// before the move refuses a sync the plan approved for its end state.
	// A release or build that needs such a group makes the move first when it
	// can (moveGroupsForRelease). Services and build-source carriers collect
	// the other links below; the moves flush them.
	leaving, err := s.leavingGroupNames(ctx, groupMoves)
	if err != nil {
		return res, err
	}
	var groupLinks []deferredGroupLink
	if len(st.buildSources) > 0 || st.linksBuildSources() {
		if err := s.requireBlueprintExecution(ctx, req); err != nil {
			return res, err
		}
		carriers, err := s.applyStackBuildSources(ctx, st, assignments, snap, dbRefs, kvCRNames, leaving, &groupLinks, &res)
		if err != nil {
			return res, err
		}
		links, err := blueprintBuildSourceLinks(st, carriers)
		if err != nil {
			return res, err
		}
		st.resolveBuildSourceIDs(links)
	}
	// The apply resolves each declared service as the plan did (w5/m133).
	appsByName, err := snap.services(ctx)
	if err != nil {
		return res, err
	}
	// The stop-mark assessment's siblings beside services: the sweeper marks
	// carriers too. From the snapshot's shared listing, so no extra read.
	carriers, err := snap.carriers(ctx)
	if err != nil {
		return res, err
	}
	// Sibling slugs for fromService host/hostport refs (ADR041 D3): a target
	// that already exists resolves before its referrer is written — no spec
	// churn — and the apply creates a new target before its referrer
	// (referencedFirst, w8/306). A reference cycle's back edge resolves from
	// the sibling's predicted slug, and the post-create patch pass below
	// re-applies only a value the created sibling resolves differently (w8/316).
	// Keep the plan's snapshot for existing targets. A later apply pass can
	// see a new PORT or a promotion before we record the first port, but
	// discovery must use the same snapshot as the consumer's literal.
	lookupTarget := func(target string) *appv1alpha1.App {
		if app := appsByName[target]; app != nil {
			return app
		}
		return serviceApps[target] // nil: a sibling this first apply has not created yet
	}
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	deferred, err := s.applyStackServices(ctx, pre.stop.written(st), appsByName, carriers, assignments, dbRefs, kvCRNames, serviceApps, lookupTarget, leaving, &groupLinks, &res)
	if err != nil {
		return res, err
	}
	pre.stop.fail(ctx)
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	if err := s.patchDeferredStackServices(ctx, deferred, lookupTarget); err != nil {
		return res, err
	}
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	// The groups move now that every linked service reads in its target
	// environment (applyStackEnvGroups).
	if err := s.applyStackEnvGroupMoves(ctx, groupMoves); err != nil {
		return res, err
	}
	// Links the sync held for a moving group land now that the guard reads
	// the group's target environment: the end state the plan approved.
	if err := s.applyDeferredGroupLinks(groupLinks); err != nil {
		return res, err
	}
	if err := s.recordInitialPorts(ctx, st, serviceApps, lookupTarget); err != nil {
		return res, err
	}
	applied := st.appliedIDs(dbRefs, kvCRNames, res.BuildSources, serviceApps)
	if pre.stop != nil {
		stopped = pre.stop.stopped(req, applied, res.EnvGroups)
	}
	// Auto-register a blueprint row when called with a repo (w2/m15): lets
	// list_blueprints surface it and sync_blueprint re-apply it later without
	// the caller needing to register it separately. Blueprint sync/create
	// already admitted the row — skip the unfenced upsert on those paths. The
	// Blueprint it registers owns what the deploy wrote, as any Blueprint
	// owns what it applied, so the stamp below claims and labels it and its
	// read lists it (w36/m950, w34-routine/310). A deploy that failed registers
	// none, and one that ended early (stopped) is one.
	if req.Repo != "" && req.BlueprintID == "" && stopped == nil {
		req.BlueprintID = s.upsertBlueprint(ctx, req)
	}
	if err := s.requireBlueprintExecution(ctx, req); err != nil {
		return res, err
	}
	if err := s.stampBlueprintOwnership(ctx, req.BlueprintID, req.BlueprintGeneration, req.BlueprintRunID, st, applied, stopped == nil, snap); err != nil {
		return res, err
	}
	written = true
	return res, nil
}

// parsedStackPreflight is what deployParsedStackPreflight resolved for the
// apply.
type parsedStackPreflight struct {
	manager         string
	dbRefs          map[string]databaseRef
	kvCRNames       map[string]string
	envGroupRenames map[string]blueprintEnvGroupRename
	// stop is where the apply ends early, nil when it writes the whole file.
	stop *freeWorkerStop
}

// deployParsedStackPreflight runs deployParsedStack's refusals before any
// write, in its order. It resolves the registry credentials st names, in place.
// A create and a sync run it before they record anything too, so that a refused
// one leaves no Blueprint and no stored file.
func (s *Service) deployParsedStackPreflight(ctx context.Context, req DeployRequest, st parsedStack, snap *workspaceSnapshot) (context.Context, parsedStackPreflight, error) {
	// A Postgres or Key Value this Blueprint manages and someone renamed
	// outside the file is the one the apply renames back and updates, never a
	// second create (w33/m959). A taken declared name is refused here, before
	// any write.
	if err := snap.followBlueprintDatastores(ctx, req.BlueprintID, st); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.resolveBlueprintRegistryCredentials(ctx, &st); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.validateBlueprintServices(core.WithRequestMemo(ctx), st, snap); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.preflightBlueprintOwnership(ctx, req, st, snap); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	// A deploy with repo registers a Blueprint that owns what it wrote
	// (deployParsedStack's upsertBlueprint), so a resource another Blueprint
	// manages is refused before any write, as a sync refuses it (w36/m950).
	manager := req.BlueprintID
	if req.Repo != "" && req.BlueprintID == "" {
		registered, err := s.deployRegistration(ctx, req)
		if err != nil {
			return ctx, parsedStackPreflight{}, err
		}
		if err := s.refuseUnconfirmedTakeover(ctx, registered, req.Confirm, st, snap); err != nil {
			return ctx, parsedStackPreflight{}, err
		}
		manager = registered
	}
	if err := s.validateBlueprintBuildSources(ctx, st, snap); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.requireStackBilling(ctx, st, snap, req.currentActions); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	dbRefs, kvCRNames, err := s.resolveExistingBlueprintReferences(ctx, st, snap)
	if err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.requireStackReach(ctx, st, manager, req.BlueprintID != "" || req.Repo != "", snap); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	existingServices, err := snap.services(ctx)
	if err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if refused := hostReferenceProblems(st, existingServices); len(refused) > 0 {
		return ctx, parsedStackPreflight{}, refused
	}
	// Pre-flight the env-groups + env-vars seams BEFORE any write (all-or-nothing):
	// a manifest that uses envVarGroups/fromGroup or sync:false/generateValue but
	// whose backing store isn't wired is rejected here, as is an unknown fromGroup
	// name — so nothing is partially created.
	if err := s.preflightBlueprintEnv(ctx, st); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	// A copy of what a service runs with reads it as the caller, so a caller
	// who may not is refused here, before any write, not at the copy (w4/m742).
	if refused, err := s.liveCopyProblems(ctx, st, existingServices, true); err != nil {
		return ctx, parsedStackPreflight{}, err
	} else if len(refused) > 0 {
		return ctx, parsedStackPreflight{}, refused
	}
	// A group this Blueprint applied and someone renamed since is the one the
	// apply renames back and updates, never a second copy (w8/382). A taken
	// declared name is refused here, before any write.
	envGroupRenames, err := s.renamedBlueprintEnvGroups(ctx, req.BlueprintID, st.envGroups, nil)
	if err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	// Creating in, or moving into or out of, a protected environment needs an
	// Admin (w3/m281) — refused here, before the groupings' first write. The
	// gate reads a renamed group by its live name, or it would mistake the
	// move for a create and miss the protected environment it leaves.
	ctx, err = s.requireBlueprintPlacement(ctx, st, snap, envGroupRenames)
	if err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	// A create validate refuses (a name another service holds, the count
	// cap, admission) is refused here as validate words it, not by its own
	// create after deployParsedStack wrote the groupings, groups, datastores
	// and build sources (w34-routine/300).
	if err := s.refuseStackCreates(ctx, st, req.currentActions, snap); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	if err := s.requireCopyDeployGrant(ctx, st, existingServices); err != nil {
		return ctx, parsedStackPreflight{}, err
	}
	return ctx, parsedStackPreflight{manager: manager, dbRefs: dbRefs, kvCRNames: kvCRNames, envGroupRenames: envGroupRenames,
		stop: st.freeWorkerStop(existingServices)}, nil
}

// rollStackEnvGroups runs every roll the changed groups owe their services, and
// answers the first that failed.
func rollStackEnvGroups(ctx context.Context, rolls []func(context.Context, map[string]bool) error, deployed map[string]bool) (failed error) {
	for _, roll := range rolls {
		if err := roll(ctx, deployed); err != nil && failed == nil {
			failed = err
		}
	}
	return failed
}

// linksEnvGroups reports whether a declared service names a fromGroup group.
func (st parsedStack) linksEnvGroups() bool {
	return slices.ContainsFunc(st.services, func(svc parsedService) bool { return len(svc.groupLinks) > 0 })
}

// readBackStackServices answers each declared service as the finished apply
// left it. The apply takes a service's view when it writes the spec, and
// links it to its env groups, seeds its variables, resolves its forward
// references and rolls its changed groups afterwards, so that view named the
// links from before the sync (w34-routine/566).
//
// What only the create knows stays: the deploy it opened, and the port a
// literal PORT selects while the operator has yet to record one. Every write
// has landed by now, so a failed read keeps the views the writes gave and
// never fails the apply.
func (s *Service) readBackStackServices(ctx context.Context, st parsedStack, snap *workspaceSnapshot, written map[string]*appv1alpha1.App, views []AppView) {
	if len(st.services) == 0 {
		return
	}
	live, err := snap.services(ctx)
	if err != nil {
		log.Printf("blueprint: answering services as first written, reading them back failed: %v", err)
		return
	}
	for i, svc := range st.services {
		app := live[svc.req.Name]
		if app == nil {
			continue
		}
		if first := written[svc.req.Name]; first != nil && app.Status.EnvPort == 0 && app.Status.ActiveRevision == "" {
			app = app.DeepCopy()
			app.Status.EnvPort = first.Status.EnvPort
		}
		deployID := views[i].LatestDeployID
		views[i] = s.view(app)
		views[i].LatestDeployID = deployID
	}
}

// envGroupMove is an applied env group's deferred environment assignment,
// placed after the services linked to it are; an empty environmentID is
// workspace scope (ungrouped.envVarGroups).
type envGroupMove struct {
	name          string
	environmentID string
}

// deferredGroupLink is a fromGroup link the apply holds until its group has
// left its environment (leavingGroupNames): the link guard judges the group's
// environment at link time, so linking before the move refuses a sync the plan
// approved for its end state. A move the apply refuses still refuses — the held
// links never run — so the plan keeps refusing exactly what the apply refuses.
// One a later release of the service made meanwhile is made already.
type deferredGroupLink struct {
	ctx     context.Context       // the linked service's workspace-scoped verb ctx
	kind    BlueprintResourceKind // BlueprintResourceService or BlueprintResourceBuildSource
	group   string                // env group name, as LinkEnvGroup reads it
	service string                // manifest name, for errors
	ref     string                // LinkEnvGroup target
}

// blueprintGroupMovesKey carries a sync's env group moves, name → target
// environment, to each service's environment change, which runs before them, and
// to the release that makes one early (moveGroupsForRelease).
type blueprintGroupMovesKey struct{}

func withBlueprintGroupMoves(ctx context.Context, moves []envGroupMove) context.Context {
	targets := make(map[string]string, len(moves))
	for _, m := range moves {
		targets[m.name] = m.environmentID
	}
	return context.WithValue(ctx, blueprintGroupMovesKey{}, targets)
}

func blueprintGroupMoves(ctx context.Context) map[string]string {
	moves, _ := ctx.Value(blueprintGroupMovesKey{}).(map[string]string)
	return moves
}

// leavingGroupNames is the set of groups a sync takes out of the environment
// they are in, whose new links wait for applyStackEnvGroupMoves. A group already
// where the file places it, or in no environment yet, links any service the
// sync has placed there, so its links go with the service's own write and its
// release has the group (w36/035). Without the group placements every declared
// placement is taken for such a move.
func (s *Service) leavingGroupNames(ctx context.Context, moves []envGroupMove) (map[string]bool, error) {
	if len(moves) == 0 {
		return nil, nil
	}
	var placements map[string]string
	if s.EnvGroupPlacements != nil {
		var err error
		if placements, err = s.EnvGroupPlacements(ctx); err != nil {
			return nil, err
		}
	}
	leaving := make(map[string]bool, len(moves))
	for _, m := range moves {
		current := id.EnvironmentStorageID(placements[m.name])
		if s.EnvGroupPlacements == nil || (current != "" && current != id.EnvironmentStorageID(m.environmentID)) {
			leaving[m.name] = true
		}
	}
	return leaving, nil
}

// stackGroupLinks are the fromGroup groups of one service or build source: now
// holds those linked with its own write, later those linked once they have left
// their environment (applyDeferredGroupLinks), or with its write if they can
// leave by then (moveGroupsForRelease).
type stackGroupLinks struct {
	now, later []string
	made       bool // the sync has linked an existing service to now
}

func splitGroupLinks(refs []string, leaving map[string]bool) *stackGroupLinks {
	links := &stackGroupLinks{}
	for _, ref := range refs {
		if leaving[ref] {
			links.later = append(links.later, ref)
		} else {
			links.now = append(links.now, ref)
		}
	}
	return links
}

// after are the groups the sync links once the update has landed.
func (l *stackGroupLinks) after() []string {
	switch {
	case l == nil:
		return nil
	case l.made:
		return l.later
	}
	return slices.Concat(l.now, l.later)
}

// linkStackGroups makes links.now on app, an existing service or build source
// declared as name, unless the sync already did. Each link authorizes the read of its group's
// values and judges the service's environment.
func (s *Service) linkStackGroups(ctx context.Context, name string, app *appv1alpha1.App, links *stackGroupLinks) error {
	if links == nil || links.made {
		return nil
	}
	verbCtx, ref := stackServiceTarget(ctx, app)
	for _, g := range links.now {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		if err := s.EnvGroups.LinkEnvGroup(verbCtx, g, ref); err != nil {
			return fmt.Errorf("linking env group %q to %q: %w", g, name, err)
		}
	}
	links.made = true
	return nil
}

// linkGroupsForRelease is linkStackGroups for a caller about to stamp a release
// on live: the links wait for that release, which takes them
// (rollout.PrepareGroupRefsForRelease), so the sync opens one deploy and it has
// the groups (w36/035), those it can move first among them. It leaves live as
// last read.
func (s *Service) linkGroupsForRelease(ctx context.Context, name string, live *appv1alpha1.App, links *stackGroupLinks) error {
	if links == nil || links.made {
		return nil
	}
	if err := s.moveGroupsForRelease(ctx, live, links); err != nil {
		return err
	}
	if len(links.now) == 0 {
		return nil
	}
	if err := s.linkStackGroups(rollout.WithSaveOnly(ctx), name, live, links); err != nil {
		return err
	}
	return core.RereadApp(ctx, s.Client, live)
}

// groupsToJoin are the groups among names that app, nil for one the sync is
// about to create, does not link yet.
func (s *Service) groupsToJoin(ctx context.Context, app *appv1alpha1.App, names []string) ([]string, error) {
	if app == nil || len(names) == 0 {
		return names, nil
	}
	linked, err := s.EnvGroups.LinkedGroupNames(ctx, app)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(names), func(g string) bool { return slices.Contains(linked, g) }), nil
}

// moveGroupsForRelease moves the groups in links.later that app does not link
// yet to where the sync places them, ahead of applyStackEnvGroupMoves, so the
// release or build about to start has them (w36/036). Each is the group's own
// move, with every check it has, and the group is linked only once it has
// landed. One that a linked service still holds, which the sync may have yet to
// place, stays in links.later. So does one app has already, which needs no move
// for the release: app reaches the new environment before that group does. app
// is nil for one the sync is about to create.
func (s *Service) moveGroupsForRelease(ctx context.Context, app *appv1alpha1.App, links *stackGroupLinks) error {
	joins, err := s.groupsToJoin(ctx, app, links.later)
	if err != nil {
		return err
	}
	moves, tracker := blueprintGroupMoves(ctx), blueprintSyncActionTrackerFrom(ctx)
	var held []string
	for _, g := range links.later {
		environmentID, moving := moves[g]
		if !moving || !slices.Contains(joins, g) {
			held = append(held, g)
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		err := s.moveStackEnvGroup(ctx, g, environmentID)
		switch code := blueprintRefusalCode(err); {
		case err == nil:
			tracker.succeed(ctx, BlueprintResourceEnvVarGroup, g)
			links.now = append(links.now, g)
		case code == core.CodeEnvGroupMoveLinkedServices, code == core.CodeEnvGroupMoveIncompatibleServices:
			held = append(held, g)
		default:
			tracker.fail(ctx, BlueprintResourceEnvVarGroup, g, err)
			return err
		}
	}
	links.later = held
	return nil
}

// groupLinkersLast is order with each service that the sync adds to a group
// leaving its environment moved to the end. The group cannot leave while a
// service it links sits there, so the services that move with it are placed
// first, and the release of the one it is added to can have it
// (moveGroupsForRelease). A service keeps its place when the order decides more
// than that: a new one a sibling refers to (referencedFirst), and one with
// domains or a maintenance page in the file, or a page it keeps, which are
// judged against the hosts the earlier writes left (recordHostClaims).
func (s *Service) groupLinkersLast(ctx context.Context, order []parsedService, existing map[string]*appv1alpha1.App, leaving map[string]bool) ([]parsedService, error) {
	var first, last []parsedService
	for _, svc := range order {
		app := existing[svc.req.Name]
		joins, err := s.groupsToJoin(ctx, app, splitGroupLinks(svc.groupLinks, leaving).later)
		if err != nil {
			return nil, err
		}
		referred := app == nil && slices.ContainsFunc(order, func(sibling parsedService) bool {
			return slices.Contains(sibling.serviceDeps, svc.req.Name)
		})
		_, page := svc.fields["maintenanceMode"]
		page = page || app != nil && app.Spec.MaintenanceMode != nil
		if len(joins) > 0 && !referred && !page && !declaresBlueprintDomains(svc.fields) {
			last = append(last, svc)
		} else {
			first = append(first, svc)
		}
	}
	return append(first, last...), nil
}

// applyDeferredGroupLinks lands the fromGroup links the sync held for a
// group that left its environment, now that the guard reads the one it moved to.
func (s *Service) applyDeferredGroupLinks(deferred []deferredGroupLink) error {
	for _, d := range deferred {
		if err := requireDeployAuthority(d.ctx, s); err != nil {
			return err
		}
		if err := s.EnvGroups.LinkEnvGroup(d.ctx, d.group, d.ref); err != nil {
			err = fmt.Errorf("linking env group %q to %q: %w", d.group, d.service, err)
			blueprintSyncActionTrackerFrom(d.ctx).fail(d.ctx, d.kind, d.service, err)
			return err
		}
	}
	return nil
}

// renameStackEnvGroupsBack gives every group renamed outside the file its
// declared name, before any group is applied: a service that one group's
// variables wait for may link the others too.
func (s *Service) renameStackEnvGroupsBack(ctx context.Context, envGroups []parsedEnvGroup, renames map[string]blueprintEnvGroupRename) error {
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, g := range envGroups {
		renamed, ok := renames[g.name]
		if !ok {
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		if !tracker.envGroupMoveOnly(g.name) {
			tracker.start(ctx, BlueprintResourceEnvVarGroup, g.name)
		}
		if err := s.renameBlueprintEnvGroupBack(ctx, g.name, renamed); err != nil {
			tracker.fail(ctx, BlueprintResourceEnvVarGroup, g.name, err)
			return err
		}
	}
	return nil
}

// stackEnvGroupMoves is where the sync places each declared group: its
// environment, or workspace scope, after the linked services that leave with it,
// for an ungrouped one (applyStackEnvGroupMoves). A group declared at the top
// level keeps its scope.
func stackEnvGroupMoves(envGroups []parsedEnvGroup, assignments map[string]core.EnvironmentAssignment) []envGroupMove {
	var moves []envGroupMove
	for _, g := range envGroups {
		switch {
		case g.grouping != "":
			if assignment := assignments[g.grouping]; assignment.ID != "" {
				moves = append(moves, envGroupMove{name: g.name, environmentID: assignment.ID})
			}
		case g.ungrouped:
			moves = append(moves, envGroupMove{name: g.name})
		}
	}
	return moves
}

// applyStackEnvGroups applies the stack's env groups, appending each applied
// group's id+name view onto res (the applyStackDatastores contract, w6/064).
// Env groups first: a service's fromGroup links one, which needs the group (and
// its projection Secret) to exist before the service is patched. The group's
// own move into its environment waits for applyStackEnvGroupMoves, after the
// services are placed: Render's scoping rule refuses a group move while a
// linked service sits elsewhere, so moving the group first strands a sync
// that moves both — the plan it approved promised the move. Variables written
// for a protected environment go after what makes them an Admin's
// (stackGroupEntry), and a group the file only links is held for the links to
// come too (heldGroups).
func (s *Service) applyStackEnvGroups(ctx context.Context, st parsedStack, renames map[string]blueprintEnvGroupRename, assignments map[string]core.EnvironmentAssignment, held heldGroups, snap *workspaceSnapshot, res *StackResult) (rolls []func(context.Context, map[string]bool) error, err error) {
	for _, name := range slices.Sorted(maps.Keys(held.environments)) {
		if _, declared := parsedBlueprintEnvGroup(st, name); declared {
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return nil, err
		}
		if err := s.EnvGroups.HoldEnvGroup(ctx, name, held.hold(name)); err != nil {
			return nil, fmt.Errorf("holding env group %q: %w", name, err)
		}
	}
	envGroups := st.envGroups
	if len(envGroups) == 0 {
		return nil, nil // nothing declared — and the EnvGroups seam may not be wired
	}
	tracker := blueprintSyncActionTrackerFrom(ctx)
	if err := s.renameStackEnvGroupsBack(ctx, envGroups, renames); err != nil {
		return nil, err
	}
	entering, err := s.stackServicesEntering(ctx, st, assignments, snap)
	if err != nil {
		return nil, err
	}
	for _, g := range envGroups {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return rolls, err
		}
		moveOnly := tracker.envGroupMoveOnly(g.name)
		if !moveOnly {
			tracker.start(ctx, BlueprintResourceEnvVarGroup, g.name)
		}
		entry, err := s.stackGroupEntry(ctx, g, assignments, entering, held)
		var roll func(context.Context, map[string]bool) error
		if err == nil {
			roll, err = s.EnvGroups.ApplyEnvGroup(ctx, g.name, g.literals, g.generates, entry)
		}
		if err != nil {
			err = blueprintResourceError{kind: BlueprintResourceEnvVarGroup, name: g.name, err: err}
			tracker.fail(ctx, BlueprintResourceEnvVarGroup, g.name, err)
			return rolls, err
		}
		if roll != nil {
			rolls = append(rolls, roll)
		}
		if !moveOnly {
			tracker.succeed(ctx, BlueprintResourceEnvVarGroup, g.name)
		}
	}
	// One identity read after the loop: ApplyEnvGroup mints an id for a group it
	// creates but reports only error, so the ids exist to read only once every
	// declared group has been applied.
	ids, err := s.EnvGroups.GroupIDsByName(ctx)
	if err != nil {
		return rolls, fmt.Errorf("resolving applied env group ids: %w", err)
	}
	for _, g := range envGroups {
		res.EnvGroups = append(res.EnvGroups, StackEnvGroupView{ID: ids[g.name], Name: g.name})
	}
	return rolls, nil
}

// applyStackEnvGroupMoves places each applied env group in its declared
// environment, after the services (and build sources) are placed: a linked
// service the sync moves along reads in its target environment by now, so
// Render's scoping rule no longer strands the group's move. A service the
// sync leaves elsewhere still refuses the move, as it must — the plan named
// it, the services did not follow, and the error tells which to move next.
// For a group a release (moveGroupsForRelease) or its own variables
// (stackGroupEntry) moved already it changes nothing.
func (s *Service) applyStackEnvGroupMoves(ctx context.Context, moves []envGroupMove) error {
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, m := range moves {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		if tracker.envGroupMoveOnly(m.name) {
			tracker.start(ctx, BlueprintResourceEnvVarGroup, m.name)
		}
		if err := s.moveStackEnvGroup(ctx, m.name, m.environmentID); err != nil {
			tracker.fail(ctx, BlueprintResourceEnvVarGroup, m.name, err)
			return err
		}
		tracker.succeed(ctx, BlueprintResourceEnvVarGroup, m.name)
	}
	return nil
}

func (s *Service) moveStackEnvGroup(ctx context.Context, name, environmentID string) error {
	err := s.EnvGroups.SetGroupEnvironment(ctx, name, environmentID)
	switch {
	case err == nil:
		return nil
	case environmentID == "":
		return fmt.Errorf("moving env group %q out of its environment: %w", name, err)
	}
	return fmt.Errorf("assigning env group %q to environment: %w", name, err)
}

// applyStackDatastores upserts the stack's databases and key values, appending
// each applied view onto res and recording its name → ID/CR-name for the
// service reference resolution that follows. Databases next: a service's
// fromDatabase env points (via secretRef) at the CNPG "<stable-id>-app"
// Secret, which only exists once the Database converges — applying the
// dependent first would leave it Pending on a missing Secret anyway, but
// applying the DB first starts its provisioning immediately.
func (s *Service) applyStackDatastores(ctx context.Context, st parsedStack, assignments map[string]core.EnvironmentAssignment, snap *workspaceSnapshot, dbRefs map[string]databaseRef, kvCRNames map[string]string, res *StackResult) error {
	// The compiler refuses a name repeated within a kind (as Render does), and
	// each loop looks up only its own kind, so no lookup below targets a CR
	// this loop has just created.
	if err := s.applyStackDatabases(ctx, st.databases, assignments, snap, dbRefs, res); err != nil {
		return err
	}
	return s.applyStackKeyValues(ctx, st.keyValues, assignments, snap, kvCRNames, res)
}

// applyStackKeyValues upserts the stack's key values in
// blueprintKeyValueApplyOrder (each one the sync moves off the free plan
// first), appending each applied view onto res in file order.
func (s *Service) applyStackKeyValues(ctx context.Context, declared []parsedKeyValue, assignments map[string]core.EnvironmentAssignment, snap *workspaceSnapshot, kvCRNames map[string]string, res *StackResult) error {
	if len(declared) == 0 {
		return nil
	}
	keyValues, err := snap.keyValues(ctx)
	if err != nil {
		return err
	}
	if err := snap.renameDatastoresBack(ctx, store.BlueprintClaimKeyValue); err != nil {
		return err
	}
	tenantID, scoped := s.Tenant(ctx)
	order := blueprintKeyValueApplyOrder(declared, func(name string) *appv1alpha1.KeyValue {
		existing, _ := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, name)
		return existing
	})
	applied := make([]*StackKeyValueView, len(declared))
	defer func() {
		for _, v := range applied {
			if v != nil {
				res.KeyValues = append(res.KeyValues, *v)
			}
		}
	}()
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, i := range order {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		kv := declared[i]
		tracker.start(ctx, BlueprintResourceKeyValue, kv.name)
		v, err := s.applyKeyValue(ctx, kv, assignments[kv.grouping], keyValues.Items)
		if err != nil {
			tracker.fail(ctx, BlueprintResourceKeyValue, kv.name, err)
			return err
		}
		tracker.succeed(ctx, BlueprintResourceKeyValue, kv.name)
		applied[i] = &v
		kvCRNames[kv.name] = v.ID // CR name = Secret name (kv.Status.SecretName = kv.Name)
	}
	return nil
}

// applyStackDatabases upserts the stack's databases in blueprintDatabaseApplyOrder
// (each one the sync moves off the free plan first), appending each applied
// view onto res in file order.
func (s *Service) applyStackDatabases(ctx context.Context, declared []parsedDatabase, assignments map[string]core.EnvironmentAssignment, snap *workspaceSnapshot, dbRefs map[string]databaseRef, res *StackResult) error {
	if len(declared) == 0 {
		return nil
	}
	databases, err := snap.databases(ctx)
	if err != nil {
		return err
	}
	if err := snap.renameDatastoresBack(ctx, store.BlueprintClaimDatabase); err != nil {
		return err
	}
	tenantID, scoped := s.Tenant(ctx)
	order := blueprintDatabaseApplyOrder(declared, func(name string) *appv1alpha1.Database {
		existing, _ := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, name)
		return existing
	})
	applied := make([]*StackDatabaseView, len(declared))
	defer func() {
		for _, v := range applied {
			if v != nil {
				res.Databases = append(res.Databases, *v)
			}
		}
	}()
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, i := range order {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		db := declared[i]
		tracker.start(ctx, BlueprintResourcePostgres, db.name)
		v, err := s.applyDatabase(ctx, db, assignments[db.grouping], databases.Items)
		if err != nil {
			tracker.fail(ctx, BlueprintResourcePostgres, db.name, err)
			return err
		}
		tracker.succeed(ctx, BlueprintResourcePostgres, db.name)
		applied[i] = &v
		dbRefs[db.name] = v.ref
	}
	return nil
}

// deferredService is a service whose host refs pointed at a not-yet-created
// sibling on this first apply; checked against the created siblings after the
// first-pass create loop, and patched where a value differs.
type deferredService struct {
	req    CreateRequest
	fields map[string]BlueprintField
	refs   []hostRef
	app    *appv1alpha1.App // what the first pass wrote
	// provisional is each ref's value the first pass wrote from the sibling's
	// predicted slug (provisionalTarget), by env key.
	provisional map[string]string
}

// envServiceUpdate is an existing service's update that shares its release with
// the variables the sync writes into the service's env store.
type envServiceUpdate struct {
	deferredService
	seeds core.EnvSeeds // written with the service's copies
	view  AppView       // what the update left, as app
}

// envCompanion is u as the companion of an env-store write: it applies the
// service's settings and group links, with the write's variables in their App
// patch. When the settings deploy nothing, the write opens the deploy, which
// takes the links.
func (s *Service) envCompanion(ctx context.Context, u *envServiceUpdate, appsByName map[string]*appv1alpha1.App, carriers []*appv1alpha1.App) core.EnvCopyApply {
	ctx = core.WithAuditVerb(ctx, core.CurrentVerb(ctx))
	return func(edit func(*appv1alpha1.App) error) (bool, error) {
		carried, err := carryStoreEnv(u.req, edit, func(req CreateRequest) error {
			var err error
			u.view, u.app, err = s.applyStackService(ctx, req, u.fields, appsByName, carriers)
			return err
		})
		if err != nil {
			return carried, err
		}
		if edit != nil && !carried && managedAppID(u.app) != "" {
			return false, s.linkGroupsForRelease(ctx, u.req.Name, u.app, u.req.groupLinks)
		}
		return carried, s.linkStackGroups(ctx, u.req.Name, u.app, u.req.groupLinks)
	}
}

// carryStoreEnv runs update on req with edit, the variables of an env-store
// write, in the App patch of the release it stamps, and reports whether that
// patch landed with them.
func carryStoreEnv(req CreateRequest, edit func(*appv1alpha1.App) error, update func(CreateRequest) error) (bool, error) {
	carried := false
	if edit != nil {
		req.applyCopiedEnv, req.copiedEnvCommitted = edit, &carried
	}
	err := update(req)
	return carried, err
}

// writeStoreEnv runs write, an env-store write of app, with update, the rest of
// the sync's change of app, as its companion when there is one. It notes the
// deploy the write opened itself, so the roll of a group the sync changed skips
// app as it skips a service whose settings deployed it (noteBlueprintDeploy).
// A refusal of the write names it as doing; the update's own reads as it does
// without a write.
func writeStoreEnv(ctx context.Context, app *appv1alpha1.App, doing string, update core.EnvCopyApply, write func(ctx context.Context, ref string, companion ...core.EnvCopyApply) error) error {
	refused := false
	var companion []core.EnvCopyApply
	if update != nil {
		companion = append(companion, func(edit func(*appv1alpha1.App) error) (bool, error) {
			carried, err := update(edit)
			refused = err != nil
			return carried, err
		})
	}
	verbCtx, ref := stackServiceTarget(ctx, app)
	verbCtx, opened := rollout.WithOpenedDeploy(verbCtx)
	err := write(verbCtx, ref, companion...)
	if opened().ID != "" {
		noteBlueprintDeploy(ctx, app)
	}
	if err != nil && !refused {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return err
}

// seedStackService seeds svc's sync:false and generateValue variables into app
// once, in one release with update, the rest of the sync's change of app.
func (s *Service) seedStackService(ctx context.Context, svc parsedService, app *appv1alpha1.App, doing string, update core.EnvCopyApply) error {
	return writeStoreEnv(ctx, app, doing, update, func(ctx context.Context, ref string, companion ...core.EnvCopyApply) error {
		return s.EnvSeeder.SeedEnvVars(ctx, ref, svc.seedLiterals, svc.seedGenerates, companion...)
	})
}

// pendingSeeds are the seeds of the stack's existing services whose own write is
// still to come, by name, each minted once: a service written before one of them
// that copies a seed takes the value the other is about to be seeded with.
type pendingSeeds map[string]core.EnvSeeds

// of is svc's pending seeds, minted at the first call.
func (p pendingSeeds) of(svc parsedService) (core.EnvSeeds, error) {
	if seeds, minted := p[svc.req.Name]; minted {
		return seeds, nil
	}
	seeds, err := svc.mintSeeds()
	if err == nil {
		p[svc.req.Name] = seeds
	}
	return seeds, err
}

// generatedCopyValues reads copies, one service's copies of its siblings'
// generated and sync:false values, from the siblings' stores (refs), keyed by
// the service's key. A value its sibling's store does not hold yet is the
// sibling's pending seed.
func (s *Service) generatedCopyValues(ctx context.Context, copies []generatedCopy, refs map[string]string, pending pendingSeeds) (map[string]string, error) {
	values := map[string]string{}
	if len(copies) == 0 {
		return values, nil
	}
	reads := make([]core.EnvVarCopy, 0, len(copies))
	for _, c := range copies {
		read := core.EnvVarCopy{From: refs[c.source], FromKey: c.sourceKey, ToKey: c.key, Optional: c.optional}
		if value, seeded := pending[c.source].Values()[c.sourceKey]; seeded {
			values[c.key], read.Optional = value, true
		}
		reads = append(reads, read)
	}
	stored, err := s.EnvCopier.CopiedEnvValues(ctx, reads)
	maps.Copy(values, stored)
	return values, err
}

// takeAddedCopies gives svc, a service the apply is about to create, its copies
// of the keys the apply adds to existing siblings (apps), which firstEnv lacks.
// A sibling that had its turn (written) holds the value in its store. One svc is
// written before is given the same pending seed at its own write: it waits for
// copies of its own or for a group to move (groupLinkersLast), or a service
// written earlier references svc.
func (s *Service) takeAddedCopies(ctx context.Context, st parsedStack, svc parsedService, firstEnv map[string]map[string]string, apps, written map[string]*appv1alpha1.App, pending pendingSeeds) error {
	if s.CreateSecrets == nil {
		return nil // the copy pass writes them
	}
	first := firstEnv[svc.req.Name]
	var copies []generatedCopy
	refs := map[string]string{}
	for _, c := range svc.generatedCopies {
		source := apps[c.source]
		if _, taken := first[c.key]; taken || c.live || source == nil {
			continue
		}
		if written[c.source] == nil {
			declared, _ := parsedBlueprintService(st, c.source)
			if _, err := pending.of(declared); err != nil {
				return err
			}
		}
		copies = append(copies, c)
		ctx, refs[c.source] = stackServiceTarget(ctx, source)
	}
	if len(copies) == 0 {
		return nil
	}
	values, err := s.generatedCopyValues(ctx, copies, refs, pending)
	if err != nil {
		return fmt.Errorf("copying generated values into %q: %w", svc.req.Name, err)
	}
	maps.Copy(values, first)
	firstEnv[svc.req.Name] = values
	return nil
}

// copiesToWrite sorts the copies svc did not take with its first write by where
// the copy pass finds the value: in the source's store (stored), in what the
// source runs with (live), or in the first environment the apply gave a source
// it created (given, by svc's key).
func (s *Service) copiesToWrite(svc parsedService, firstEnv map[string]map[string]string, apps map[string]*appv1alpha1.App) (stored, live []generatedCopy, given map[string]string) {
	given = map[string]string{}
	for _, c := range svc.generatedCopies {
		if _, held := firstEnv[svc.req.Name][c.key]; held {
			continue
		}
		value, first := firstEnv[c.source][c.sourceKey]
		switch {
		case c.live:
			live = append(live, c)
		case first:
			given[c.key] = value
		case c.optional && s.CreateSecrets != nil && apps[c.source] == nil:
			// The user has not answered the created source's variable.
		default:
			stored = append(stored, c)
		}
	}
	return stored, live, given
}

// writeStackCopies writes values, svc's copies, into app's store, in one
// release with u, the update an existing service held for them, and its seeds.
func (s *Service) writeStackCopies(ctx context.Context, svc parsedService, app *appv1alpha1.App, values map[string]string, u *envServiceUpdate, appsByName map[string]*appv1alpha1.App, carriers []*appv1alpha1.App) error {
	var seeds core.EnvSeeds
	var update core.EnvCopyApply
	if u != nil {
		seeds, update = u.seeds, s.envCompanion(ctx, u, appsByName, carriers)
	} else if len(values) == 0 {
		return nil
	}
	doing := fmt.Sprintf("copying values into %q", svc.req.Name)
	if len(values) == 0 {
		doing = fmt.Sprintf("seeding env for %q", svc.req.Name)
	}
	return writeStoreEnv(ctx, app, doing, update, func(ctx context.Context, ref string, companion ...core.EnvCopyApply) error {
		return s.EnvCopier.WriteEnvCopies(ctx, ref, values, seeds, companion...)
	})
}

// applyStackServices is the first service pass: each stack service is applied
// with every already-resolvable reference on its env and its applied view
// appended onto res; the services whose host refs were forward references are
// returned for the post-create patch pass.
func (s *Service) applyStackServices(ctx context.Context, st parsedStack, appsByName map[string]*appv1alpha1.App, carriers []*appv1alpha1.App, assignments map[string]core.EnvironmentAssignment, dbRefs map[string]databaseRef, kvCRNames map[string]string, serviceApps map[string]*appv1alpha1.App, lookupTarget func(string) *appv1alpha1.App, leaving map[string]bool, groupLinks *[]deferredGroupLink, res *StackResult) ([]deferredService, error) {
	var deferred []deferredService
	refs := make(map[string]string, len(st.services)) // each applied service's stackServiceRef
	held := make(map[string]*envServiceUpdate)
	pending := pendingSeeds{}
	// Live copies read after every group the apply writes exists.
	var groupIDs map[string]string
	if st.copiesLive() {
		var err error
		if groupIDs, err = s.liveCopyGroupIDs(ctx); err != nil {
			return nil, err
		}
	}
	firstEnv, err := s.createdServicesSeedEnv(ctx, st, appsByName, groupIDs)
	if err != nil {
		return nil, err
	}
	tracker := blueprintSyncActionTrackerFrom(ctx)
	ctx = core.WithAuditVerb(ctx, core.CurrentVerb(ctx)) // for the closures below
	acyclicDeps := acyclicServiceDeps(st.services)
	views := make(map[string]AppView, len(st.services))
	order, err := s.groupLinkersLast(ctx, referencedFirst(st.services, appsByName), appsByName, leaving)
	if err != nil {
		return nil, err
	}
	for _, svc := range order {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return nil, err
		}
		tracker.start(ctx, BlueprintResourceService, svc.req.Name)
		// deployParsedStack resolves every link before this pass, so an
		// unresolved one here would create a service with no source.
		if svc.req.blueprintBuildSource != "" && svc.req.BuildSourceID == "" {
			err := fmt.Errorf("blueprint apply: service %q: buildSource %q is unresolved", svc.req.Name, svc.req.blueprintBuildSource)
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		laterRefs, err := resolveServiceRefs(&svc, dbRefs, kvCRNames, lookupTarget, s.BaseDomain)
		if err != nil {
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		provisional := resolveProvisionalRefs(&svc, laterRefs, st, s.BaseDomain)
		assignment := assignments[svc.grouping]
		if assignment.ID != "" {
			svc.req.EnvironmentID = assignment.ID
			svc.req.EnvironmentSpecified = true
		} else if svc.ungrouped {
			svc.req.EnvironmentSpecified = true
		}
		links := splitGroupLinks(svc.groupLinks, leaving)
		created := appsByName[svc.req.Name] == nil
		if created { // its first deploy starts as it is written
			// A free-form Blueprint name becomes the new service's label
			// (w5/m150), once: a later rename in the dashboard sticks.
			svc.req.label = svc.displayName
			err := s.takeAddedCopies(ctx, st, svc, firstEnv, appsByName, serviceApps, pending)
			if err == nil {
				err = s.moveGroupsForRelease(ctx, nil, links)
			}
			if err != nil {
				tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
				return nil, err
			}
		}
		svc.req.initialEnvGroups, svc.req.groupLinks = links.now, links
		svc.req.initialSeedEnv = firstEnv[svc.req.Name]
		svc.req.waitForServices = waitForServiceCRNames(acyclicDeps[svc.req.Name], lookupTarget)
		seeding := fmt.Sprintf("seeding env for %q", svc.req.Name)
		var v AppView
		app := appsByName[svc.req.Name]
		switch {
		case app != nil && len(svc.generatedCopies) > 0:
			// The sources may still need a create or seed. Hold the consumer's
			// settings and its own seeds until the copied values can join the
			// same App patch.
			u := &envServiceUpdate{deferredService: deferredService{req: svc.req, fields: svc.fields, refs: laterRefs, app: app, provisional: provisional}}
			u.seeds, err = pending.of(svc)
			held[svc.req.Name], v = u, s.view(app)
		case app != nil && svc.seeded():
			u := &envServiceUpdate{deferredService: deferredService{req: svc.req, fields: svc.fields, app: app}}
			err = s.moveStackService(ctx, svc, app, assignment, func() error {
				if seeds, taken := pending[svc.req.Name]; taken {
					u.seeds = seeds
					return s.writeStackCopies(ctx, svc, app, nil, u, appsByName, carriers)
				}
				return s.seedStackService(ctx, svc, app, seeding, s.envCompanion(ctx, u, appsByName, carriers))
			})
			delete(pending, svc.req.Name)
			v, app = u.view, u.app
		default:
			err = s.moveStackService(ctx, svc, app, assignment, func() error {
				var err error
				v, app, err = s.applyStackService(ctx, svc.req, svc.fields, appsByName, carriers)
				return err
			})
		}
		if err != nil {
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		verbCtx, ref := stackServiceTarget(ctx, app)
		refs[svc.req.Name] = ref
		serviceApps[svc.req.Name] = app
		waits := held[svc.req.Name] != nil
		if len(laterRefs) > 0 && !waits {
			deferred = append(deferred, deferredService{req: svc.req, fields: svc.fields, refs: laterRefs, app: app, provisional: provisional})
		}
		// A service the apply created linked its fromGroup groups as it was
		// written (initialEnvGroups), and one its update deployed linked them
		// for that release (patchChangedStackService). Any other links them
		// here, which is idempotent (w5/143), or, when its update joins its
		// seeds or waits for its copies, with that update. A group that leaves
		// its environment is linked after its move.
		for _, g := range links.later {
			*groupLinks = append(*groupLinks, deferredGroupLink{ctx: verbCtx, kind: BlueprintResourceService, group: g, service: svc.req.Name, ref: ref})
		}
		if !created && !waits {
			if err := s.linkStackGroups(ctx, svc.req.Name, app, links); err != nil {
				tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
				return nil, err
			}
		}
		// A create without the create seeder seeds after its write.
		if created && s.CreateSecrets == nil && svc.seeded() {
			if err := requireDeployAuthority(ctx, s); err != nil {
				return nil, err
			}
			if err := s.seedStackService(ctx, svc, app, seeding, nil); err != nil {
				tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
				return nil, err
			}
		}
		if !waits {
			tracker.succeed(ctx, BlueprintResourceService, svc.req.Name)
		}
		views[svc.req.Name] = v
	}
	// Every service now exists and every generateValue is minted, whatever
	// order the file declared them in: copy each generated source value into
	// its consumers, each after the consumers it copies from (w1/m175). A copy
	// a created consumer took with its first write is not read again, nor is
	// the value the apply gave a source it created (firstEnv).
	for _, svc := range referencedFirst(st.services, nil) {
		if len(svc.generatedCopies) == 0 {
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return nil, err
		}
		copies, liveCopies, given := s.copiesToWrite(svc, firstEnv, appsByName)
		live, err := s.liveCopyValues(ctx, st, svc.req.Name, liveCopies, appsByName, groupIDs)
		if err != nil {
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		app, u := serviceApps[svc.req.Name], held[svc.req.Name]
		verbCtx, _ := stackServiceTarget(ctx, app)
		values, err := s.generatedCopyValues(verbCtx, copies, refs, pending)
		if err != nil {
			err = fmt.Errorf("copying generated values into %q: %w", svc.req.Name, err)
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		maps.Copy(values, live)
		maps.Copy(values, given)
		if u != nil {
			if _, err := s.resolveDeferredStackService(&u.deferredService, lookupTarget); err != nil {
				tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
				return nil, err
			}
		}
		if u != nil {
			svc.req = u.req // with the place the first pass resolved
		}
		if err := s.moveStackService(ctx, svc, app, assignments[svc.grouping], func() error {
			return s.writeStackCopies(ctx, svc, app, values, u, appsByName, carriers)
		}); err != nil {
			tracker.fail(ctx, BlueprintResourceService, svc.req.Name, err)
			return nil, err
		}
		if u != nil {
			views[svc.req.Name], serviceApps[svc.req.Name] = u.view, u.app
			delete(held, svc.req.Name)
			delete(pending, svc.req.Name)
			tracker.succeed(ctx, BlueprintResourceService, svc.req.Name)
		}
	}
	for _, svc := range st.services {
		res.Services = append(res.Services, views[svc.req.Name])
	}
	return deferred, nil
}

// referencedFirst orders services so each comes after the declared siblings
// this apply creates that its fromService references name, and otherwise keeps
// file order. A sibling's slug is minted at its create, so a service written
// before it took the reference only in the second pass
// (patchDeferredStackServices), whose re-apply opened a second deploy that
// canceled the new service's first (w8/306). Ordering all acyclic fromService
// targets first (host/hostport/port and envVarKey) also ensures every target's
// CR name is known when the consumer's AnnotationWaitForServices is stamped on
// its first write (w6/189). A target that already exists resolves in any order,
// so a re-sync keeps file order, which a domain handed between services relies
// on (the apply's host-claim index). A reference cycle's back edges resolve
// from the sibling's predicted slug (resolveProvisionalRefs, w8/316).
//
// A service the apply creates that copies an existing sibling's generated value
// comes after the services that keep their place, so the sibling's store holds a
// value this apply adds to it, and a refused one creates no service that runs
// with it (w34-routine/580). Moving a create later is safe where moving an update
// is not: a new service has no domain to give up. One that something earlier
// references still comes before that.
func referencedFirst(services []parsedService, existing map[string]*appv1alpha1.App) []parsedService {
	index := make(map[string]int, len(services))
	for i, svc := range services {
		index[svc.req.Name] = i
	}
	visited := make([]bool, len(services))
	ordered := make([]parsedService, 0, len(services))
	var visit func(i int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		visited[i] = true
		for _, ref := range services[i].hostRefs {
			if j, ok := index[ref.target]; ok && existing[ref.target] == nil {
				visit(j)
			}
		}
		for _, dep := range services[i].serviceDeps {
			if j, ok := index[dep]; ok && existing[dep] == nil {
				visit(j)
			}
		}
		ordered = append(ordered, services[i])
	}
	for i, svc := range services {
		if existing[svc.req.Name] != nil || !slices.ContainsFunc(svc.generatedCopies, func(c generatedCopy) bool {
			return !c.live && existing[c.source] != nil
		}) {
			visit(i)
		}
	}
	for i := range services {
		visit(i)
	}
	return ordered
}

// acyclicServiceDeps returns, for each declared service in services, the
// same-sync services it references via fromService that cannot reach it back
// through fromService edges (w6/189). Excluding edges inside any cycle keeps
// the wait graph a DAG so mutually referencing services never deadlock on
// their first deploy, while preserving waits on shared downstream targets.
func acyclicServiceDeps(services []parsedService) map[string][]string {
	graph := make(map[string][]string, len(services))
	for _, svc := range services {
		if len(svc.serviceDeps) > 0 {
			graph[svc.req.Name] = svc.serviceDeps
		}
	}
	reaches := func(start, goal string) bool {
		if start == goal {
			return true
		}
		seen := map[string]bool{start: true}
		queue := []string{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range graph[cur] {
				if next == goal {
					return true
				}
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
		return false
	}
	out := make(map[string][]string, len(graph))
	for _, svc := range services {
		var deps []string
		for _, target := range svc.serviceDeps {
			if !reaches(target, svc.req.Name) {
				deps = append(deps, target)
			}
		}
		if len(deps) > 0 {
			out[svc.req.Name] = deps
		}
	}
	return out
}

// waitForServiceCRNames resolves a service's acyclic same-sync dependencies to
// their App CR names. Every declared dependency is recorded on every
// spec-changing sync so the annotation tracks the current manifest: adding a
// dependency keeps the earlier ones still being waited on, and the caller
// clears the annotation once none remain (w6/189). The operator skips any
// that have already served. Unchanged re-syncs stay no-ops because the caller
// only writes the annotation when the spec changed.
func waitForServiceCRNames(deps []string, lookupTarget func(string) *appv1alpha1.App) []string {
	if len(deps) == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]struct{}, len(deps))
	for _, dep := range deps {
		target := lookupTarget(dep)
		if target == nil || target.Name == "" {
			continue
		}
		if _, dup := seen[target.Name]; dup {
			continue
		}
		seen[target.Name] = struct{}{}
		out = append(out, target.Name)
	}
	return out
}

// patchDeferredStackServices is the second pass: every service now exists,
// every slug is known — patch the services whose host refs were forward
// references (first apply only). A service whose provisional values all match
// what its created siblings resolve to is left alone, so its first deploy is
// its only one (w8/316).
func (s *Service) patchDeferredStackServices(ctx context.Context, deferred []deferredService, lookupTarget func(string) *appv1alpha1.App) error {
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, d := range deferred {
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		changed, err := s.resolveDeferredStackService(&d, lookupTarget)
		if err != nil {
			tracker.fail(ctx, BlueprintResourceService, d.req.Name, err)
			return err
		}
		if !changed {
			continue
		}
		// The first pass wrote this service, so it is re-applied to that App.
		// The first pass recorded its setting changes, if any.
		d.req.referencePass = true
		if _, _, err := s.applyStackService(ctx, d.req, d.fields, map[string]*appv1alpha1.App{d.req.Name: d.app}, nil); err != nil {
			tracker.fail(ctx, BlueprintResourceService, d.req.Name, err)
			return err
		}
	}
	return nil
}

func (s *Service) resolveDeferredStackService(d *deferredService, lookupTarget func(string) *appv1alpha1.App) (bool, error) {
	changed := false
	for _, ref := range d.refs {
		target := lookupTarget(ref.target)
		if target == nil { // unreachable: deployParsedStack refused unknown targets before any write
			return false, fmt.Errorf("blueprint apply: service %q: fromService target %q has no address after the create pass", d.req.Name, ref.target)
		}
		value, written := d.provisional[ref.key]
		env, ok := ref.env(target, s.BaseDomain)
		if !ok && strings.HasPrefix(ref.property, platformEnvRefProperty) {
			// A copied platform variable the created sibling lacks (a
			// git variable on a repo-less service) copies as empty, as
			// on Render, like the first pass materializes it (w4/m742).
			env = appv1alpha1.EnvVar{Name: ref.key}
			ok = true
		}
		switch {
		case !ok && written:
			d.req.Env = slices.DeleteFunc(slices.Clone(d.req.Env), func(e appv1alpha1.EnvVar) bool { return e.Name == ref.key })
			changed = true
		case ok && (!written || value != env.Value):
			d.req.Env = mergeBlueprintEnv(d.req.Env, []appv1alpha1.EnvVar{env})
			changed = true
		}
	}
	return changed, nil
}

// resolveProvisionalRefs writes each forward host/port/hostport ref (a sibling
// this apply has not created yet) onto svc's env from provisionalTarget, so a
// reference cycle's back edge reaches the first deploy without an extra
// redeploy (w8/316, w6/188). Only RENDER_SERVICE_ID waits for the post-create
// pass, because the sibling's create mints its id.
func resolveProvisionalRefs(svc *parsedService, refs []hostRef, st parsedStack, baseDomain string) map[string]string {
	var written map[string]string
	for _, ref := range refs {
		if ref.property == platformEnvRefProperty+renderenv.ServiceID {
			continue
		}
		sibling, ok := parsedBlueprintService(st, ref.target)
		if !ok {
			continue
		}
		target, ok := provisionalTarget(sibling)
		if !ok {
			continue
		}
		if env, ok := ref.env(target, baseDomain); ok {
			svc.req.Env = mergeBlueprintEnv(svc.req.Env, []appv1alpha1.EnvVar{env})
			if written == nil {
				written = map[string]string{}
			}
			written[ref.key] = env.Value
		}
	}
	return written
}

// provisionalTarget is the App a sibling this apply has not created yet will
// be, as far as a host/port/hostport reference reads it: its desired spec under
// the slug its create mints first, the bare name (store.CreateApp), with any
// literal PORT env var recorded in Status.EnvPort as materializeNewApp does.
// Any other slug (a suffix minted because a service holds or ever held the
// name, or a store-less create's CR name) makes the post-create pass correct
// the value.
func provisionalTarget(svc parsedService) (*appv1alpha1.App, bool) {
	spec, err := specFromCreate(svc.req)
	if err != nil {
		return nil, false
	}
	spec.Subdomain = svc.req.Name
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: svc.req.Name}, Spec: spec}
	a.Status.EnvPort = provisionalEnvPort(a, createSeed{env: svc.seedLiterals})
	return a, true
}

// resolveServiceRefs is one stack service's reference-resolution prelude: the
// resolved database/key-value env vars and every already-resolvable host ref
// are appended onto svc.req.Env; the forward host refs (sibling not created
// yet) are returned for the post-create patch pass.
func resolveServiceRefs(svc *parsedService, dbRefs map[string]databaseRef, kvCRNames map[string]string, lookupTarget func(string) *appv1alpha1.App, baseDomain string) ([]hostRef, error) {
	for _, ref := range svc.databaseRefs {
		ev, err := resolveDatabaseRef(ref, dbRefs)
		if err != nil {
			return nil, fmt.Errorf("%w: service %q: %v", core.ErrBadRequest, svc.req.Name, err)
		}
		svc.req.Env = append(svc.req.Env, ev)
	}
	for _, ref := range svc.kvRefs {
		ev, err := resolveKeyValueRef(ref, kvCRNames)
		if err != nil {
			return nil, fmt.Errorf("%w: service %q: %v", core.ErrBadRequest, svc.req.Name, err)
		}
		svc.req.Env = append(svc.req.Env, ev)
	}
	var laterRefs []hostRef
	for _, ref := range svc.hostRefs {
		target := lookupTarget(ref.target)
		if target == nil {
			laterRefs = append(laterRefs, ref) // forward ref — sibling not created yet
			continue
		}
		env, ok := ref.env(target, baseDomain)
		if !ok && strings.HasPrefix(ref.property, platformEnvRefProperty) {
			// A copied platform variable the target instance lacks (a
			// git variable on a repo-less service) copies as empty, as
			// on Render: the validation passed it by type, so the apply
			// materializes the key rather than dropping it (w4/m742).
			// A host reference with no address still drops, as pinned
			// for a subdomain-disabled static site (w8/303).
			env = appv1alpha1.EnvVar{Name: ref.key}
			ok = true
		}
		if ok {
			svc.req.Env = append(svc.req.Env, env)
		}
	}
	return laterRefs, nil
}

// resolveExistingBlueprintReferences resolves the datastore cross-declaration
// lookups: a database or Key Value target not declared in this Blueprint may be
// named only when it resolves uniquely inside the caller's workspace. It runs
// before group or resource writes and yields only CR/Secret identities, never a
// credential value. An undeclared service target is checked by
// hostReferenceProblems, and an envVarKey copy of one reads its value as the
// caller (liveCopyProblems, w4/m742). snap lists a datastore kind only when a
// lookup needs it.
func (s *Service) resolveExistingBlueprintReferences(ctx context.Context, st parsedStack, snap *workspaceSnapshot) (map[string]databaseRef, map[string]string, error) {
	dbRefs := make(map[string]databaseRef, len(st.databases))
	keyValueIDs := make(map[string]string, len(st.keyValues))
	neededDatabases, neededKeyValues := undeclaredBlueprintRefs(st)
	if len(neededDatabases) == 0 && len(neededKeyValues) == 0 {
		return dbRefs, keyValueIDs, nil
	}

	tenantID, scoped := s.Tenant(ctx)
	// Every unresolvable reference is reported, databases then Key Values,
	// each sorted by name (w8/051): apply's single message is deterministic
	// and validate can locate every one. A cluster read failure still stops.
	refused, err := s.resolveUndeclaredDatabases(ctx, st, neededDatabases, snap, tenantID, scoped, dbRefs)
	if err != nil {
		return nil, nil, err
	}
	refusedKV, err := s.resolveUndeclaredKeyValues(ctx, neededKeyValues, snap, tenantID, scoped, keyValueIDs)
	if err != nil {
		return nil, nil, err
	}
	if refused = append(refused, refusedKV...); len(refused) > 0 {
		return nil, nil, refused
	}
	return dbRefs, keyValueIDs, nil
}

// requireReadableDatastoreRefs refuses, before any write, an interactive
// apply that wires an existing Postgres's or Key Value's connection into a
// service or build source (fromDatabase, or fromService to a Key Value) when
// blueprintID does not manage that datastore, unless the caller may read its
// credentials: the datastore's uncached can_view_sensitive (which a delegated
// token holds only with bex.sensitive), a scoped key's
// postgres.credentials.view or keyvalue.connection.view, and in a protected
// environment the Admin role. The variable the apply writes is the connection
// string, so wiring it reads it; Render's key tables give those reads rows of
// their own, and its role table keeps a protected environment's connection
// strings to Admins (w34-routine/346).
//
// A datastore blueprintID manages keeps its references, or every scoped-key
// re-sync of a web service beside its database would break; one the apply
// creates is the caller's own. The file in the Blueprint's Git source keeps
// all of them, as Render's Blueprint exception has it (withGitFile). A file
// the caller supplies keeps only the ones its services and build sources
// already hold (readsAnew): a new reader is asked as for any other datastore.
// A Blueprint's own Git-triggered sync has no caller to ask: requireStackReach
// holds it to what the Blueprint manages or already uses. Validation does not
// run this check: it is a can_view verb, and fromGroup's check is left to the
// apply too (ADR024).
func (s *Service) requireReadableDatastoreRefs(ctx context.Context, st parsedStack, blueprintID string, snap *workspaceSnapshot) error {
	databaseReaders, keyValueReaders := map[string][]datastoreReader{}, map[string][]datastoreReader{}
	for _, service := range st.envDeclarations() {
		for _, ref := range service.databaseRefs {
			if ref.FromDatabase != nil {
				databaseReaders[ref.FromDatabase.Name] = append(databaseReaders[ref.FromDatabase.Name], datastoreReader{service, dbPropertyKey[ref.FromDatabase.Property]})
			}
		}
		for _, ref := range service.kvRefs {
			if ref.FromService != nil {
				keyValueReaders[ref.FromService.Name] = append(keyValueReaders[ref.FromService.Name], datastoreReader{service, kvPropertyKey[ref.FromService.Property]})
			}
		}
	}
	tenantID, scoped := s.Tenant(ctx)
	var reads []datastoreRead
	if len(databaseReaders) > 0 {
		databases, err := snap.databases(ctx)
		if err != nil {
			return err
		}
		for _, name := range slices.Sorted(maps.Keys(databaseReaders)) {
			if d, _ := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, name); d != nil {
				reads = append(reads, datastoreRead{kind: store.BlueprintClaimDatabase, name: name, labels: d.Labels, action: core.KeyPostgresCredentials,
					readers: databaseReaders[name],
					secret: func(secret string) bool {
						id, ok := appv1alpha1.DatabaseIDFromSecretName(secret)
						return ok && id == d.Name
					},
					authorize: func(relation string) error { return s.AuthorizeDatabaseFresh(ctx, relation, d) }})
			}
		}
	}
	if len(keyValueReaders) > 0 {
		keyValues, err := snap.keyValues(ctx)
		if err != nil {
			return err
		}
		for _, name := range slices.Sorted(maps.Keys(keyValueReaders)) {
			if kv, _ := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, name); kv != nil {
				reads = append(reads, datastoreRead{kind: store.BlueprintClaimKeyValue, name: name, labels: kv.Labels, action: core.KeyKeyValueConnection,
					readers:   keyValueReaders[name],
					secret:    func(secret string) bool { return secret == kv.Name }, // a Key Value's Secret has its name
					authorize: func(relation string) error { return s.AuthorizeKeyValueFresh(ctx, relation, kv) }})
			}
		}
	}
	if blueprintID != "" && len(reads) > 0 {
		owners, _ := snap.claimOwners(ctx) // unread, the CR labels decide
		asked := reads[:0]
		for _, r := range reads {
			if blueprintResourceOwner(owners, blueprintID, r.kind, r.name, r.labels[core.LabelBlueprint]) == blueprintID {
				if gitFile(ctx) {
					continue
				}
				anew, err := r.readsAnew(ctx, snap)
				if err != nil {
					return err
				}
				if !anew {
					continue
				}
			}
			asked = append(asked, r)
		}
		reads = asked
	}
	var actions []core.KeyAction
	for _, r := range reads {
		if !slices.Contains(actions, r.action) {
			actions = append(actions, r.action)
		}
	}
	if len(actions) > 0 {
		if err := s.RequireKeyGrant(ctx, actions...); err != nil {
			return err
		}
	}
	for _, r := range reads {
		if err := r.authorize(core.RelCanViewSensitive); err != nil {
			return err
		}
		if err := core.RequireEnvironmentAdmin(ctx, s.environmentProtectionStore(), r.labels[core.LabelEnvironment], core.VerbViewCredentials, func() error {
			return r.authorize(core.RelCanManage)
		}); err != nil {
			return err
		}
	}
	return nil
}

// datastoreRead is one existing Postgres or Key Value an apply would wire:
// its claim key, labels, the key action that reads its connection, the
// services and build sources of the file that wire it, which of a Secret's
// names are its own, and its own uncached relation check.
type datastoreRead struct {
	kind      store.BlueprintClaimKind
	name      string
	labels    map[string]string
	action    core.KeyAction
	readers   []datastoreReader
	secret    func(name string) bool
	authorize func(relation string) error
}

// datastoreReader is a service or build source of the file that wires a
// datastore, and the key of its connection Secret that it reads.
type datastoreReader struct {
	svc parsedService
	key string
}

// readsAnew reports whether a reader of r wires more of it than the live
// service or build source of its name holds: a service that holds r's
// connection string or password keeps every reference to r, one that holds
// only its address keeps the address, and one that holds none of it, or does
// not exist yet, keeps nothing. The file is no evidence of what is held.
func (r datastoreRead) readsAnew(ctx context.Context, snap *workspaceSnapshot) (bool, error) {
	for _, reader := range r.readers {
		live, err := snap.live(ctx, reader.svc)
		if err != nil {
			return false, err
		}
		var holds, credential bool
		if live != nil {
			for _, e := range live.Spec.Env {
				if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil && r.secret(e.ValueFrom.SecretKeyRef.Name) {
					holds = true
					credential = credential || credentialSecretKeys[e.ValueFrom.SecretKeyRef.Key]
				}
			}
		}
		if !credential && (!holds || credentialSecretKeys[reader.key]) {
			return true, nil
		}
	}
	return false, nil
}

// undeclaredBlueprintRefs collects the database and Key Value display names the
// stack's services reference but the stack itself does not declare — the only
// names allowed to resolve against pre-existing workspace resources.
func undeclaredBlueprintRefs(st parsedStack) (databases, keyValues map[string]bool) {
	declaredDatabases := make(map[string]bool, len(st.databases))
	declaredKeyValues := make(map[string]bool, len(st.keyValues))
	for _, database := range st.databases {
		declaredDatabases[database.name] = true
	}
	for _, keyValue := range st.keyValues {
		declaredKeyValues[keyValue.name] = true
	}

	databases = map[string]bool{}
	keyValues = map[string]bool{}
	for _, service := range st.envDeclarations() {
		for _, ref := range service.databaseRefs {
			if ref.FromDatabase != nil && !declaredDatabases[ref.FromDatabase.Name] {
				databases[ref.FromDatabase.Name] = true
			}
		}
		for _, ref := range service.kvRefs {
			if ref.FromService != nil && !declaredKeyValues[ref.FromService.Name] {
				keyValues[ref.FromService.Name] = true
			}
		}
	}
	return databases, keyValues
}

// resolveUndeclaredDatabases records each needed database name's CR identity in
// out, read from the request's snapshot. Every name
// that matches no database, or more than one, is refused (sorted by name); err
// is only a failed workspace read.
func (s *Service) resolveUndeclaredDatabases(ctx context.Context, st parsedStack, needed map[string]bool, snap *workspaceSnapshot, tenantID string, scoped bool, out map[string]databaseRef) (blueprintResourceErrors, error) {
	if len(needed) == 0 {
		return nil, nil
	}
	databases, err := snap.databases(ctx)
	if err != nil {
		return nil, err
	}
	var refused blueprintResourceErrors
	for _, name := range slices.Sorted(maps.Keys(needed)) {
		found, duplicate := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, name)
		switch {
		case duplicate:
			refused = append(refused, blueprintResourceError{kind: BlueprintResourcePostgres, name: name,
				err: fmt.Errorf("%w: fromDatabase reference %q is ambiguous in this workspace", core.ErrConflict, name)})
		case found == nil:
			refused = append(refused, blueprintResourceError{kind: BlueprintResourcePostgres, name: name,
				err: fmt.Errorf("%w: fromDatabase references unknown database %q in this workspace", core.ErrBadRequest, name)})
		default:
			if service, ok := poolerRefWithoutPooler(st, name, found); ok {
				refused = append(refused, blueprintResourceError{kind: BlueprintResourceService, name: service,
					err: poolerRequiredError(service, name)})
				continue
			}
			out[name] = databaseRefOf(found)
		}
	}
	return refused, nil
}

// poolerRefWithoutPooler names the first service that asks the named database
// for its connectionPoolString when that database has no pooler.
func poolerRefWithoutPooler(st parsedStack, name string, found *appv1alpha1.Database) (string, bool) {
	if found.Spec.Pooler {
		return "", false
	}
	for _, service := range st.services {
		for _, ref := range service.databaseRefs {
			if ref.FromDatabase != nil && ref.FromDatabase.Name == name && ref.FromDatabase.Property == dbPropertyConnectionPoolString {
				return service.req.Name, true
			}
		}
	}
	return "", false
}

// resolveUndeclaredKeyValues is resolveUndeclaredDatabases' Key Value twin.
func (s *Service) resolveUndeclaredKeyValues(ctx context.Context, needed map[string]bool, snap *workspaceSnapshot, tenantID string, scoped bool, out map[string]string) (blueprintResourceErrors, error) {
	if len(needed) == 0 {
		return nil, nil
	}
	keyValues, err := snap.keyValues(ctx)
	if err != nil {
		return nil, err
	}
	var refused blueprintResourceErrors
	for _, name := range slices.Sorted(maps.Keys(needed)) {
		found, duplicate := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, name)
		switch {
		case duplicate:
			refused = append(refused, blueprintResourceError{kind: BlueprintResourceKeyValue, name: name,
				err: fmt.Errorf("%w: fromService Key Value reference %q is ambiguous in this workspace", core.ErrConflict, name)})
		case found == nil:
			refused = append(refused, blueprintResourceError{kind: BlueprintResourceKeyValue, name: name,
				err: fmt.Errorf("%w: fromService references unknown Key Value %q in this workspace", core.ErrBadRequest, name)})
		default:
			out[name] = found.Name
		}
	}
	return refused, nil
}

// uniqueDatabaseByDisplayName resolves a Blueprint display name against a
// fetched Database snapshot: the single item whose Spec.Name matches (scoped
// to tenantID when scoped), or duplicate=true when a second item also matches
// — each caller owns the error wording for its surface, and an ambiguous name
// only errors when it is actually looked up.
func uniqueDatabaseByDisplayName(items []appv1alpha1.Database, scoped bool, tenantID, name string) (found *appv1alpha1.Database, duplicate bool) {
	return uniqueMatching(items, func(candidate *appv1alpha1.Database) bool {
		return (!scoped || candidate.Labels[core.LabelTenant] == tenantID) && candidate.Spec.Name == name
	})
}

// uniqueKeyValueByDisplayName is uniqueDatabaseByDisplayName's KeyValue twin.
func uniqueKeyValueByDisplayName(items []appv1alpha1.KeyValue, scoped bool, tenantID, name string) (found *appv1alpha1.KeyValue, duplicate bool) {
	return uniqueMatching(items, func(candidate *appv1alpha1.KeyValue) bool {
		return (!scoped || candidate.Labels[core.LabelTenant] == tenantID) && candidate.Spec.Name == name
	})
}

func uniqueMatching[T any](items []T, match func(*T) bool) (found *T, duplicate bool) {
	for index := range items {
		candidate := &items[index]
		if !match(candidate) {
			continue
		}
		if found != nil {
			return nil, true
		}
		found = candidate
	}
	return found, false
}

// requireStackBilling runs the interactive create paths' billing gate over a
// whole stack, through the same core seam (RequireBillingFor): a bound payment
// method when any resource is on a paid plan (ADR046) — or for every stack
// when PaymentAllPlans widens the gate (ADR075 D7) — and, under dunning
// enforcement, only a stack that adds nothing billed (stackShedsOnly, judged
// on actions, the stack's current-state plan; nil when the caller has none).
// It derives only the stack's paid intent; the policy is core's, so the
// Blueprint path cannot drift from the create paths. Every stack apply
// (deployParsedStack) and preflight (Blueprint create/sync) shares it. An
// existing resource whose entry omits plan is judged on the plan the apply
// keeps (stackAtKeptSettings, w33/006), read through snap. Custom domains past
// the plan's allowance ask too (requireStackDomainPayment).
func (s *Service) requireStackBilling(ctx context.Context, st parsedStack, snap *workspaceSnapshot, actions []BlueprintPlanAction) error {
	kept, err := s.stackAtKeptSettings(ctx, st, snap)
	if err != nil {
		return err
	}
	tenantID, _ := s.Tenant(ctx)
	if err := s.RequireBillingFor(ctx, tenantID, stackHasPaidPlan(kept)); err != nil {
		// RequireBillingFor asks for the payment method before dunning, so
		// an enforcement refusal is the only one a shedding stack outlives.
		if !errors.Is(err, core.ErrBillingEnforced) {
			return err
		}
		if !stackShedsOnly(actions) {
			return err
		}
	}
	return s.requireStackDomainPayment(ctx, tenantID, st, snap)
}

// stackShedsOnly reports whether a stack's current-state plan adds nothing
// billed, the one apply dunning enforcement lets through (w5/229, w5/230):
// every resource it declares is unchanged or associated, every one it no
// longer declares is detached, and every Postgres, Key Value or service it
// changes passes the rule that kind's API meets under enforcement, as the
// planner judged it (BlueprintPlanAction.sheds): postgres.DunningHolds,
// keyvalue.DunningHolds with no plan change, serviceDunningHolds. A create,
// or a change to an environment, an environment group or a build source,
// keeps the whole stack refused, as does a caller with no plan.
func stackShedsOnly(actions []BlueprintPlanAction) bool {
	if actions == nil {
		return false
	}
	for _, action := range actions {
		switch action.Operation {
		case BlueprintPlanNoop, BlueprintPlanAssociate, BlueprintPlanDetach:
		case BlueprintPlanUpdate:
			if !action.sheds {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// serviceDunningHolds reports whether a sync moving service a from served to
// next makes a change its API refuses under dunning enforcement (w5/230). A
// sync rolls the release a change makes at once, and every deploy meets the
// gate, so a change that rolls holds, a plan change in either direction
// included (the tier is release identity, and requirePlanGates holds both). So do
// more instances (Scale), a custom domain the service does not serve (the
// domain add) and any disk change (AddDisk, UpdateDisk). The plan refuses
// autoscaling turned on or changed before this (checkBlueprintServicePlanGates).
// Fewer instances, a removed domain and a setting the API saves under
// enforcement stay open.
func (s *Service) serviceDunningHolds(a *appv1alpha1.App, served, next appv1alpha1.AppSpec, rolls bool) bool {
	domains := s.customDomainHosts(a, &served)
	return rolls || max(next.Replicas, 1) > max(served.Replicas, 1) ||
		slices.ContainsFunc(s.customDomainHosts(a, &next), func(host string) bool { return !slices.Contains(domains, host) }) ||
		!reflect.DeepEqual(served.Disk, next.Disk)
}

// requireStackDomainPayment is the add verb's custom-domain payment gate
// (requireNewDomainsPayment) over a whole stack, asked once before the apply
// writes anything (w33/024). A domain a service declares counts unless it is a
// www/apex partner bex adds or some service of the stack already holds it as
// a counted domain, so a re-sync adds nothing and a domain moved between two
// of its services is not new. A service whose entry declares domains has its
// set replaced, which releases the verified counted domains it no longer
// declares; one that declares none keeps its own. Hosts the manifest cannot
// name are left to validation.
func (s *Service) requireStackDomainPayment(ctx context.Context, tenantID string, st parsedStack, snap *workspaceSnapshot) error {
	if !s.CustomDomainMeter {
		return nil
	}
	declared := map[string]bool{}
	var declaring []string
	for _, svc := range st.services {
		if !declaresBlueprintDomains(svc.fields) {
			continue
		}
		declaring = append(declaring, svc.req.Name)
		hosts, err := canonicalHosts(svc.req.Hosts)
		if err != nil {
			continue
		}
		for _, host := range hosts {
			declared[host] = true
		}
	}
	if len(declared) == 0 {
		return nil
	}
	services, err := snap.services(ctx)
	if err != nil {
		return err
	}
	held := map[string]bool{} // counted claims the declaring services hold: host -> verified
	for _, name := range declaring {
		current := services[name]
		if current == nil {
			continue
		}
		// Its own platform host is no claim (claimDeclarations).
		delete(declared, s.ownPlatformHost(current))
		claims, appID, managed := s.managedDomainClaims(current)
		if !managed {
			continue
		}
		rows, err := claims.ListDomainClaims(ctx, appID)
		if err != nil {
			return fmt.Errorf("list domain claims: %w", err)
		}
		for _, row := range rows {
			if row.RedirectForName == "" {
				held[row.Host] = row.ClaimState == "verified"
			}
		}
	}
	added, released := 0, 0
	for host := range declared {
		if _, ok := held[host]; !ok {
			added++
		}
	}
	for host, verified := range held {
		if verified && !declared[host] {
			released++
		}
	}
	return s.requireNewDomainsPayment(ctx, tenantID, added, released)
}

func stackHasPaidPlan(st parsedStack) bool {
	for _, service := range st.services {
		// Type-aware resolution: a plan-less background worker provisions at
		// the paid default (w6/025), so it must trip the payment-method gate.
		tier, err := resolveTierForType(effectiveType(service.req.Type), service.req.Plan)
		if err == nil && core.PaidPlan(tier) {
			return true
		}
	}
	for _, database := range st.databases {
		if core.PaidPlan(database.spec.Plan) {
			return true
		}
	}
	for _, keyValue := range st.keyValues {
		if core.PaidPlan(keyValue.spec.Plan) {
			return true
		}
	}
	return false
}

// blueprintRegistryCredentialName extracts the by-name registry-credential
// reference a services[] entry declares — the service-level registryCredential
// or image.creds; both name the same workspace object, so declaring different
// names in the two places is a contradiction, not a choice.
func blueprintRegistryCredentialName(a bexService) (string, error) {
	var svcName, imgName string
	if a.RegistryCredential != nil {
		svcName = strings.TrimSpace(a.RegistryCredential.FromRegistryCreds.Name)
		if svcName == "" {
			return "", fmt.Errorf("%w: service %q registryCredential.fromRegistryCreds.name is required", core.ErrBadRequest, a.Name)
		}
	}
	if a.Image != nil && a.Image.Creds != nil {
		imgName = strings.TrimSpace(a.Image.Creds.FromRegistryCreds.Name)
		if imgName == "" {
			return "", fmt.Errorf("%w: service %q image.creds.fromRegistryCreds.name is required", core.ErrBadRequest, a.Name)
		}
	}
	if svcName != "" && imgName != "" && svcName != imgName {
		return "", fmt.Errorf("%w: service %q declares different registry credentials on registryCredential (%q) and image.creds (%q)", core.ErrBadRequest, a.Name, svcName, imgName)
	}
	if svcName != "" {
		return svcName, nil
	}
	return imgName, nil
}

// resolveBlueprintRegistryCredentials binds each declared fromRegistryCreds
// name to the workspace credential's id (the same binding Render's dashboard
// performs when a Blueprint references workspace registry credentials). An
// unknown name fails before any write; a declared reference with the
// registry-credential feature unwired fails closed rather than deploying a
// private image without its credential.
func (s *Service) resolveBlueprintRegistryCredentials(ctx context.Context, st *parsedStack) error {
	resolved := map[string]string{} // name → id, one lookup per distinct name per stack
	type declaration struct {
		noun string
		svc  *parsedService
	}
	declarations := make([]declaration, 0, len(st.services)+len(st.buildSources))
	for i := range st.services {
		declarations = append(declarations, declaration{"service", &st.services[i]})
	}
	for i := range st.buildSources {
		declarations = append(declarations, declaration{"build source", &st.buildSources[i].svc})
	}
	for _, d := range declarations {
		name := d.svc.registryCredentialName
		if name == "" {
			continue
		}
		if s.RegistryCreds == nil {
			return fmt.Errorf("%w: %s %q: registry credentials are not configured on this deployment", core.ErrBadRequest, d.noun, d.svc.req.Name)
		}
		id, hit := resolved[name]
		if !hit {
			var found bool
			var err error
			id, found, err = s.RegistryCreds.FindCredentialIDByName(ctx, s.WorkspaceOrDefault(ctx), name)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("%w: %s %q: registry credential %q not found in this workspace", core.ErrBadRequest, d.noun, d.svc.req.Name, name)
			}
			resolved[name] = id
		}
		credentialID := id
		d.svc.req.RegistryCredentialID = &credentialID
	}
	return nil
}

// validateBlueprintServices runs the ordinary create boundary over every
// parsed service before deployStack writes groupings or resources. URL
// ownership needs the configured base domain, so it lives here rather than in
// the context-free YAML parser and is shared by ValidateBlueprint. The Free plan
// of a new background worker is not among its problems (freeWorkerRefusal).
func (s *Service) validateBlueprintServices(ctx context.Context, st parsedStack, snap *workspaceSnapshot) error {
	if len(st.services) == 0 {
		return nil
	}
	// A duplicate name in the workspace is the workspace's problem, not any one
	// declared service's.
	appsByName, err := snap.services(ctx)
	if err != nil {
		return err
	}
	problems, err := s.currentStateCopyProblems(ctx, st, appsByName)
	if err != nil {
		return err
	}
	live, err := s.liveCopyProblems(ctx, st, appsByName, false)
	if err != nil {
		return err
	}
	problems = append(problems, live...)
	for _, svc := range st.services {
		err := s.validateBlueprintService(ctx, withoutFreeWorkerPlan(svc, appsByName[svc.req.Name]), appsByName)
		if err == nil {
			continue
		}
		// A host another site already serves is a manifest problem too (w8/055);
		// the aggregate unwraps to its first error, so apply keeps the 409.
		if !blueprintManifestProblem(err) {
			return fmt.Errorf("service %q: %w", svc.req.Name, err) // not a manifest problem; nothing to aggregate
		}
		problems = append(problems, blueprintResourceError{kind: BlueprintResourceService, name: svc.req.Name, err: err})
	}
	overDomains, err := s.stackDomainQuotaProblem(ctx, st, appsByName, problems)
	if err != nil {
		return err
	}
	problems = append(problems, overDomains...)
	if len(problems) == 0 {
		return nil
	}
	return problems
}

// stackDomainQuotaProblem is the workspace's custom-domain limit
// (checkWorkspaceDomainQuotaForApp) judged over the whole file: each service
// is judged at its own write against the claims the earlier writes left, so
// two services that each fit alone, and not together, passed validate and
// the apply wrote the first before refusing the second (w22/m1210). It walks
// the services in the apply's order, each one that declares domains moving
// the count from its stored claims to the hosts it declares, and refuses the
// first past the limit that its own check did not already refuse.
func (s *Service) stackDomainQuotaProblem(ctx context.Context, st parsedStack, appsByName map[string]*appv1alpha1.App, refused blueprintResourceErrors) (blueprintResourceErrors, error) {
	counter, ok := s.Store.(workspaceDomainCounter)
	tenantID := s.resolveTenantID(ctx)
	if s.MaxCustomDomainsPerWorkspace <= 0 || !ok || tenantID == "" {
		return nil, nil
	}
	count, counted := 0, false
	for _, svc := range referencedFirst(st.services, appsByName) {
		current := appsByName[svc.req.Name]
		if current != nil && !declaresBlueprintDomains(svc.fields) {
			continue // it keeps the domains it has
		}
		desired, err := blueprintReadSpec(ctx, withCurrentSettings(svc.req, current))
		if err != nil {
			continue // the service's own checks report it
		}
		probe := &appv1alpha1.App{Spec: desired}
		if current != nil {
			probe = current.DeepCopy()
			probe.Spec = desired
		}
		s.pruneUnpairableSiblings(&probe.Spec, s.ownPlatformHost(current))
		held, err := s.heldDomainClaims(ctx, current)
		if err != nil {
			return nil, err
		}
		if claimedHostCount(probe) == held {
			continue
		}
		if !counted {
			if count, err = counter.CountWorkspaceDomainClaims(ctx, tenantID); err != nil {
				return nil, fmt.Errorf("count workspace domain claims: %w", err)
			}
			counted = true
		}
		if count += claimedHostCount(probe) - held; count <= s.MaxCustomDomainsPerWorkspace {
			continue
		}
		if refused.refuses(BlueprintResourceService, svc.req.Name) {
			return nil, nil
		}
		return blueprintResourceErrors{{kind: BlueprintResourceService, name: svc.req.Name,
			err: errCustomDomainLimit("this workspace", count, s.MaxCustomDomainsPerWorkspace)}}, nil
	}
	return nil, nil
}

// currentStateCopyProblems re-derives each seed- or group-derived envVarKey
// copy whose source service already exists (w8/m64). The parse-time index
// assumes a first create; an existing source keeps its current links and
// appends newly declared ones (LinkEnvGroup), and keeps an edited seed
// (seed-once). A copy whose value the file still gives takes it, in place.
// Any other is a live copy, read at apply from what the source runs with
// (w4/m742, w4/774), which liveCopyProblems checks before any write: a seed,
// which may have been edited since; a value from a group the file does not
// declare, or that two of its groups set; and one its own store sets over the
// group. A live copy another declaration of the consumer's key would shadow
// is refused at the consumer's entry.
func (s *Service) currentStateCopyProblems(ctx context.Context, st parsedStack, appsByName map[string]*appv1alpha1.App) (blueprintResourceErrors, error) {
	sources := make(map[string]parsedService, len(st.services))
	for _, svc := range st.services {
		sources[svc.req.Name] = svc
	}
	states := map[string]*existingSourceEnv{}
	var problems blueprintResourceErrors
	for i := range st.services {
		consumer := &st.services[i]
		for _, c := range consumer.stateCopies {
			existing, source := appsByName[c.source], sources[c.source]
			if existing == nil || source.req.Name == "" {
				continue // a first create (or a source already refused): the parse-time value stands
			}
			state := states[c.source]
			if state == nil {
				state = &existingSourceEnv{source: source, app: existing}
				states[c.source] = state
			}
			value, given, err := s.fileGivenValue(ctx, state, c.sourceKey, st.envGroups)
			if err != nil {
				return nil, err
			}
			if !given {
				if err := liveStateCopy(consumer, c); err != nil {
					problems = append(problems, blueprintResourceError{kind: BlueprintResourceService, name: consumer.req.Name, err: atEnvEntry(c.index, err)})
				}
				continue
			}
			for j := range consumer.req.Env {
				if consumer.req.Env[j].Name == c.key && consumer.req.Env[j].ValueFrom == nil {
					consumer.req.Env[j].Value = value
				}
			}
		}
	}
	return problems, nil
}

// existingSourceEnv is what currentStateCopyProblems has read of one existing
// source, each part once.
type existingSourceEnv struct {
	source parsedService
	app    *appv1alpha1.App
	// known is the source's env once the apply is done, as far as the file
	// gives it (knownServiceEnv over its current and declared links).
	known map[string]knownValue
	// own is the names its own env store holds, read once a group value
	// needs them; ownRefused, that the caller may not read them.
	own                 []string
	ownRead, ownRefused bool
}

// fileGivenValue is key's value on an existing source once the apply is done,
// when the file gives it: not a sync:false seed (seeded once, so it may have
// been edited since), set by exactly one of its links (its current ones, then
// those the file declares, LinkEnvGroup), all of them groups the file
// declares, and not set over that group by its own store, which projects
// after its groups (w8/m64 t007). Names only: no value is read here. A
// caller refused those names (a scoped key without services_env: read, a
// Viewer, a non-Admin in a protected environment) learns nothing from them:
// the copy is left to the apply to read live, so validation answers the same
// whatever the store holds, and the apply's strict liveCopyProblems refuses
// the caller before any write (w36/m921).
func (s *Service) fileGivenValue(ctx context.Context, state *existingSourceEnv, key string, groups []parsedEnvGroup) (string, bool, error) {
	if _, seeded := state.source.env.seedLiterals[key]; seeded {
		return "", false, nil
	}
	if state.known == nil {
		var links []string
		if s.EnvGroups != nil {
			current, err := s.EnvGroups.LinkedGroupNames(ctx, state.app)
			if err != nil {
				return "", false, err
			}
			links = current
		}
		se := state.source.env
		se.groupLinks = append(slices.Clone(links), se.groupLinks...)
		state.known, _ = knownServiceEnv(se, groups)
	}
	v, ok := state.known[key]
	if !ok {
		return "", false, nil
	}
	if v.group != "" && s.EnvNames != nil {
		if !state.ownRead {
			names, err := s.EnvNames.ListEnvVarNames(ctx, state.app.Name)
			if err != nil && !errors.Is(err, core.ErrForbidden) {
				return "", false, err
			}
			state.own, state.ownRefused, state.ownRead = names, err != nil, true
		}
		if state.ownRefused || slices.Contains(state.own, key) {
			return "", false, nil
		}
	}
	return v.value, true, nil
}

// liveStateCopy turns c into a live copy on consumer (addStoreCopy): the
// apply writes what the source runs with into its store, so its spec literal
// goes.
func liveStateCopy(consumer *parsedService, c stateCopy) error {
	if slices.ContainsFunc(consumer.generatedCopies, func(g generatedCopy) bool { return g.key == c.key }) {
		return nil // an earlier check of the same stack already turned it
	}
	r := envRef{bexEnvVar: bexEnvVar{Key: c.key, FromService: &bexFromRef{Name: c.source, EnvVarKey: c.sourceKey}}, index: c.index}
	if err := addStoreCopy(consumer, r, generatedCopy{live: true}); err != nil {
		return err
	}
	consumer.req.Env = slices.DeleteFunc(consumer.req.Env, func(e appv1alpha1.EnvVar) bool { return e.Name == c.key && e.ValueFrom == nil })
	return nil
}

func (s *Service) validateBlueprintService(ctx context.Context, svc parsedService, appsByName map[string]*appv1alpha1.App) error {
	if current := appsByName[svc.req.Name]; current != nil {
		if err := refuseServiceTypeChange(current.Spec.Type, svc.req.Type); err != nil {
			return err
		}
	}
	desired, err := blueprintReadSpec(ctx, withCurrentSettings(svc.req, appsByName[svc.req.Name]))
	if err != nil {
		return inBlueprintPlans(err)
	}
	if err := s.validateNewSpecMaintenanceMode(ctx, svc.req.Name, desired); err != nil {
		return err
	}
	if err := s.checkBlueprintServicePlanGates(ctx, desired, appsByName[svc.req.Name], svc.fields); err != nil {
		return err
	}
	if err := s.previewBlueprintHosts(ctx, svc.req.Name, desired, appsByName[svc.req.Name], svc.fields); err != nil {
		return err
	}
	return s.previewBlueprintChecksPass(ctx, svc, desired, appsByName[svc.req.Name])
}

// previewBlueprintChecksPass runs, read-only, the checksPass gate the sync
// runs on an existing service the file turns it on for
// (patchChangedStackService), which refused a repository bex cannot read
// checks on only after the stack's earlier writes (w34-routine/282). A new
// service's is its create's plan's (planNewApp), which validate and the
// apply's preflight preview; current is nil for one.
func (s *Service) previewBlueprintChecksPass(ctx context.Context, svc parsedService, desired appv1alpha1.AppSpec, current *appv1alpha1.App) error {
	if current == nil || checksGated(current.Spec) {
		return nil
	}
	probe := current.DeepCopy()
	if _, err := ApplyBlueprintServiceSpec(&probe.Spec, desired, svc.fields); err != nil || !checksGated(probe.Spec) {
		return nil // a field the apply refuses is the plan's to report
	}
	return s.requireChecksPermitted(ctx, probe)
}

// previewBlueprintHosts runs the custom-domain gate apply enforces (reserved
// platform hosts, caps, cross-workspace collisions) read-only over a declared
// service's hosts, so validate and the pre-sync preview refuse what apply
// will (w8/055). An existing service is checked as itself — its CR name and
// immutable slug — so a re-sync re-stating its own hosts, including its own
// `<slug>.<base>`, is not self-refused; a new one exempts nothing under the
// base domain, as a create dry run does (w8/045). current is the existing
// service the apply will update, nil for a new one (w5/m133).
func (s *Service) previewBlueprintHosts(ctx context.Context, name string, desired appv1alpha1.AppSpec, current *appv1alpha1.App, fields map[string]BlueprintField) error {
	probe := &appv1alpha1.App{Spec: desired}
	probe.Name = name
	existing := false
	if current != nil {
		// Its identity (srv- id label, UID) is what the collision sweep skips.
		probe = current.DeepCopy()
		probe.Spec = desired
		probe.Spec.Subdomain = current.Spec.Subdomain
		existing = true
	} else if tenantID := s.resolveTenantID(ctx); tenantID != "" {
		probe.Name = core.CRName(tenantID, name)
		probe.Namespace = s.AppNamespace(tenantID)
		probe.Labels = map[string]string{core.LabelTenant: tenantID}
	}
	if desired.Host != "" || len(desired.Hosts) != 0 {
		if err := s.checkHostsClaimable(ctx, probe, true, existing); err != nil {
			return err
		}
		if err := s.checkPendingDomainClaims(ctx, probe, current); err != nil {
			return err
		}
	}
	if !existing {
		return s.checkDeclaredServingDomain(probe)
	}
	if !changesBlueprintDomains(fields) {
		return nil
	}
	probe.Spec = *current.Spec.DeepCopy()
	if _, err := applyBlueprintServiceSpec(&probe.Spec, desired, fields); err != nil {
		return fmt.Errorf("%w: %w", core.ErrBadRequest, err)
	}
	s.pruneUnpairableSiblings(&probe.Spec, s.ownPlatformHost(current))
	// Declared domains are the service's domains after the apply; otherwise it
	// keeps the ones it has, a managed service's pending claims included.
	if declaresBlueprintDomains(fields) {
		return s.checkDeclaredServingDomain(probe)
	}
	return s.checkServingDomain(ctx, probe)
}

// checkPendingDomainClaims is planNewApp's DomainHostsClaimed read for the
// Blueprint validate path: the hosts the apply's ReplaceDomainClaims will
// write — the declaration set, auto-paired siblings included — read against
// durable claims. checkHostsClaimable's index above reads serving spec, which
// never carries a pending claim (projectDomainClaims), so without this a
// manifest declaring a host (or its www/apex partner) another app holds
// pending validates clean and fails at apply. The service's own rows are
// excluded, so a re-sync re-stating its hosts is not self-refused.
func (s *Service) checkPendingDomainClaims(ctx context.Context, probe *appv1alpha1.App, current *appv1alpha1.App) error {
	if s.Store == nil {
		return nil // storeless: no durable claims to consult
	}
	declarations := s.claimDeclarations(probe)
	hosts := make([]string, 0, len(declarations))
	for _, declaration := range declarations {
		hosts = append(hosts, declaration.Host)
	}
	if len(hosts) == 0 {
		return nil
	}
	self := ""
	if current != nil {
		self = managedAppID(current)
	}
	claimed, err := s.Store.DomainHostsClaimedExcept(ctx, hosts, self)
	if err != nil {
		return errClaimServiceDomains(err)
	}
	if len(claimed) > 0 {
		// Names the caller's own host, as the host gate does, so a Blueprint
		// refusal locates it at its domains entry (w8/055).
		return fmt.Errorf("%w: %q", errDomainInUse(), claimed[0])
	}
	return nil
}

// blueprintResourceError ties a semantic-stage refusal to the declaration that
// caused it, so validation can report a located entry per resource. It is the
// one place a refusal is worded, for validation and every apply alike: err may
// leave the resource unnamed and carry its class at any depth
// (w34-routine/630).
type blueprintResourceError struct {
	kind BlueprintResourceKind
	name string
	err  error
}

// Error is the refusal's sentence behind its class, which a coded refusal
// leaves to its code (ADR006).
func (e blueprintResourceError) Error() string {
	if blueprintRefusalCode(e.err) == "" {
		for _, class := range []error{core.ErrBadRequest, core.ErrConflict} {
			if errors.Is(e.err, class) {
				return class.Error() + ": " + e.sentence()
			}
		}
	}
	return e.sentence()
}

func (e blueprintResourceError) Unwrap() error { return e.err }

// sentence is the refusal as validation answers it: the resource named once,
// and no class.
func (e blueprintResourceError) sentence() string {
	reason := e.reason()
	if e.name == "" || strings.Contains(reason, strconv.Quote(e.name)) {
		return reason
	}
	return fmt.Sprintf("%s %q: %s", blueprintKindNoun(e.kind), e.name, reason)
}

// reason is what err says, in the manifest's field names.
func (e blueprintResourceError) reason() string {
	return blueprintManifestCreateMessage(blueprintValidationMessage(e.err))
}

// blueprintResourceErrors is every independent per-resource refusal, in
// parse order. As an error it reads and unwraps as the first, so apply
// reports exactly what it did when these checks stopped at the first failure;
// validation expands the whole list (ADR049: every independently actionable
// error it can safely discover).
type blueprintResourceErrors []blueprintResourceError

func (e blueprintResourceErrors) Error() string { return e[0].Error() }
func (e blueprintResourceErrors) Unwrap() error { return e[0] }

// refuses reports whether e already refuses the resource of kind named name.
func (e blueprintResourceErrors) refuses(kind BlueprintResourceKind, name string) bool {
	return slices.ContainsFunc(e, func(r blueprintResourceError) bool { return r.kind == kind && r.name == name })
}

// applyBlueprintGroupings resolves or creates the Project/Environment rows
// named by the canonical Render Blueprint nesting. It runs after the stateless
// parse/preflight gate and before resource writes, so every newborn resource
// receives the real environment id through its normal create path. Everything
// the file changes is authorized here; the settings it returns as held are the
// caller's to apply once the resources are written (applyHeldControls).
func (s *Service) applyBlueprintGroupings(ctx context.Context, groupings []parsedGrouping) (map[string]core.EnvironmentAssignment, []heldControls, error) {
	if len(groupings) == 0 {
		return map[string]core.EnvironmentAssignment{}, nil, nil
	}
	if s.BlueprintGroups == nil {
		return nil, nil, core.ErrWorkspacesUnavailable
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok {
		return nil, nil, core.ErrWorkspacesUnavailable
	}
	var out appliedGroupings
	var failed *parsedGrouping
	var err error
	tracker := blueprintSyncActionTrackerFrom(ctx)
	tracker.startEnvironments(ctx)
	// Authorized once for the workspace, where no transaction is open: the check
	// reads and records through the store's pool.
	manage := func() error { return s.AuthorizeOn(ctx, core.RelCanManage, core.WorkspaceObject(tenantID)) }
	// The credential class the environment API asks of the same settings, on a
	// new environment too. It is asked here for the same reason, and refuses
	// only a grouping that changes one.
	var class error
	if slices.ContainsFunc(groupings, parsedGrouping.declaresControls) {
		class = s.AuthorizeExportClass(ctx)
	}
	// manage is a closure, which names no verb: hand it the verb this apply
	// records under (SyncBlueprint, ApproveBlueprint, the auto-sync worker's)
	// instead of "apps.applyBlueprintGroupings.func1" (w21/093).
	ctx = core.WithAuditVerb(ctx, core.CurrentVerb(ctx))
	if s.BlueprintGroupsTx != nil {
		// One transaction for the whole grouping set: a mid-loop failure
		// (store error, quota refusal, cancellation) rolls back every row
		// from this sync instead of persisting a partial set (w8/m20 t001).
		apply := func(managed func() error) error {
			return s.BlueprintGroupsTx.RunGroupingTx(ctx, func(groups store.GroupingStore) error {
				var applyErr error
				out, failed, applyErr = s.applyBlueprintGroupingsWith(ctx, groups, tenantID, groupings, class, managed)
				return applyErr
			})
		}
		err = apply(func() error { return errGroupingsNeedManage })
		if errors.Is(err, errGroupingsNeedManage) {
			if err = manage(); err == nil {
				err = apply(func() error { return nil })
			}
		}
	} else {
		out, failed, err = s.applyBlueprintGroupingsWith(ctx, s.BlueprintGroups, tenantID, groupings, class, manage)
	}
	if err != nil {
		if failed != nil {
			tracker.failEnvironment(ctx, failed.pointer, failed.environmentName, err)
		} else {
			tracker.resetEnvironments(ctx)
		}
		return nil, nil, err
	}
	s.emitGroupingAudits(ctx, tenantID, out.audits)
	// A declared isolation must hold before the sync's resources land in it
	// (w4/m342), also when an earlier sync saved it and then failed to enforce it
	// (w34-routine/633).
	if slices.ContainsFunc(groupings, func(g parsedGrouping) bool { return g.isolationSpecified }) {
		if err := s.EnforceEnvironmentIsolation(ctx, tenantID); err != nil {
			return nil, nil, err
		}
	}
	tracker.succeedEnvironments(ctx, out.held)
	return out.assignments, out.held, nil
}

// appliedGroupings is what applyBlueprintGroupingsWith wrote, and the settings
// it left for later.
type appliedGroupings struct {
	assignments map[string]core.EnvironmentAssignment // by blueprintGroupingKey
	audits      []groupingAuditEntry
	held        []heldControls
}

// heldControls are the settings a file declares for an environment that are
// less strict than the ones it has. Who may read or reach what the environment
// holds follows from its settings, so a sync that changes both keeps the
// stricter ones in force until everything it writes has landed: it applies the
// others first and these last (w36/064). A sync that fails or stops before that
// leaves the stricter ones, and the next one finds the same difference.
type heldControls struct {
	grouping    parsedGrouping
	environment store.Environment // as the sync's first write left it
	patch       store.EnvironmentACLPatch
}

// applyHeldControls gives each environment in held what its file declares, the
// last write of a sync. The caller's Admin role was checked before the first
// write; it is asked again, since the sync may have taken a while.
func (s *Service) applyHeldControls(ctx context.Context, held []heldControls) (err error) {
	if len(held) == 0 {
		return nil
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok {
		return core.ErrWorkspacesUnavailable
	}
	tracker := blueprintSyncActionTrackerFrom(ctx)
	tracker.startHeldEnvironments(ctx, held)
	if err := requireDeployAuthority(ctx, s); err != nil {
		return err
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(tenantID)); err != nil {
		return err
	}
	var audits []groupingAuditEntry
	apply := func(groups store.GroupingStore) error {
		audits = nil
		for _, h := range held {
			before, after, err := groups.UpdateEnvironmentACL(ctx, h.environment.ID, h.patch)
			if errors.Is(err, store.ErrNotFound) {
				continue // deleted since
			}
			if err != nil {
				return fmt.Errorf("applying Blueprint environment %q controls: %w", h.grouping.environmentName, err)
			}
			audits = append(audits, environmentControlAudits(before, after)...)
		}
		return nil
	}
	if s.BlueprintGroupsTx != nil {
		err = s.BlueprintGroupsTx.RunGroupingTx(ctx, apply)
	} else {
		err = apply(s.BlueprintGroups)
	}
	if err != nil {
		return err
	}
	s.emitGroupingAudits(ctx, tenantID, audits)
	if err := s.enforceHeldIsolation(ctx, tenantID, held); err != nil {
		return err
	}
	tracker.succeedEnvironments(ctx, nil)
	return nil
}

// enforceHeldIsolation puts the end of an environment's network isolation into
// effect, on its members too: the sync wrote those it declares while the
// isolation held.
func (s *Service) enforceHeldIsolation(ctx context.Context, tenantID string, held []heldControls) error {
	ended := slices.DeleteFunc(slices.Clone(held), func(h heldControls) bool { return h.patch.NetworkIsolationEnabled == nil })
	if len(ended) == 0 {
		return nil
	}
	if err := s.EnforceEnvironmentIsolation(ctx, tenantID); err != nil {
		return err
	}
	settler, ok := s.Environments.(core.EnvironmentSettler)
	if !ok {
		return nil
	}
	for _, h := range ended {
		if err := settler.SettleMember(ctx, "", h.environment.ID, true, h.environment.MemberRules().IPLayer); err != nil {
			return err
		}
	}
	return nil
}

// errGroupingsNeedManage ends a grouping transaction that found a change only an
// administrator may make, before the caller's can_manage was checked.
var errGroupingsNeedManage = errors.New("applying these Blueprint environments needs can_manage")

// groupingAuditEntry is one grouping mutation collected during the apply loop
// and recorded post-commit (w8/m20 t003) — audit rows must never describe a
// rolled-back transaction.
type groupingAuditEntry struct {
	verb, relation, target, name string
}

// projectAudit and environmentAudit record a project or environment a
// Blueprint creates, or its disconnect reclaims, under the verb the project or
// environment API records for the same action (w37/012), so it reads as
// Render's CreateProjectEvent, CreateEnvironmentEvent, DeleteEnvironmentEvent
// or DeleteProjectEvent by its prj- or evm- id and name, as a project created
// or deleted over the API does (w37/m949).
func projectAudit(verb string, p store.Project) groupingAuditEntry {
	return groupingAuditEntry{verb: verb, relation: core.RelCanCreate, target: core.ProjectTarget(p.ID), name: p.Name}
}

func environmentAudit(verb string, e store.Environment) groupingAuditEntry {
	return groupingAuditEntry{verb: verb, relation: core.RelCanCreate, target: core.EnvironmentTarget(id.EnvironmentPublicID(e.ID)), name: e.Name}
}

// environmentControlAudits are the records of a sync's change of an existing
// environment's settings from before to after, one for each that differs.
func environmentControlAudits(before, after store.Environment) []groupingAuditEntry {
	changed := environmentControls{protectedStatus: after.ProtectedStatus, isolated: after.NetworkIsolationEnabled}
	var audits []groupingAuditEntry
	if changed.protectionChanged(before) {
		audits = append(audits, environmentControlAudit(core.AuditVerbSetEnvironmentProtection, after))
	}
	if changed.isolationChanged(before) {
		audits = append(audits, environmentControlAudit(core.AuditVerbSetEnvironmentIsolation, after))
	}
	return audits
}

// environmentControlAudit records a Blueprint sync's change to an existing
// environment's protection or network isolation under the verb the environment
// API records for the same setting (w37/029, mirroring
// environments.Service.applyACL), so it reads as Render's
// ChangeEnvironmentProtectionEvent or UpdateEnvironmentIsolatedEvent by the
// environment's evm- id and name.
func environmentControlAudit(verb string, e store.Environment) groupingAuditEntry {
	entry := environmentAudit(verb, e)
	entry.relation = core.RelCanManage
	return entry
}

// emitGroupingAudits records the sync's grouping mutations in the audit log.
// Audit-log-only (not the per-service events feed): groupings are
// workspace-scoped. Blueprint-driven grouping writes previously bypassed
// audit entirely (w1/049 #5).
func (s *Service) emitGroupingAudits(ctx context.Context, tenantID string, audits []groupingAuditEntry) {
	for _, entry := range audits {
		s.RecordAllowedWrite(ctx, entry.verb, entry.relation, tenantID, entry.target, entry.name)
	}
}

// blueprintGroupingQuota refuses a grouping apply that would push the
// workspace's durable project or environment count past MaxGroupings — an
// abuse bound (BEX_MAX_BLUEPRINT_GROUPINGS, default 1000), not a plan tier;
// 0 disables. One coded refusal shared verbatim by REST/GraphQL/MCP.
func (s *Service) blueprintGroupingQuota(projects, environments int) error {
	if s.MaxGroupings > 0 && (projects > s.MaxGroupings || environments > s.MaxGroupings) {
		return core.NewConflictError("BLUEPRINT_GROUPING_LIMIT",
			fmt.Sprintf("applying this Blueprint would give the workspace %d projects and %d environments (limit %d each); remove unused groupings or raise the limit", projects, environments, s.MaxGroupings),
			map[string]any{"projects": projects, "environments": environments, "limit": s.MaxGroupings})
	}
	return nil
}

// applyBlueprintGroupingsWith is applyBlueprintGroupings through groups, which may
// be a transaction: it reads through groups alone. class is the refusal of a
// caller whose credential may not set an environment's protection or isolation,
// nil for any other; manage answers whether the caller may change an existing
// environment's.
func (s *Service) applyBlueprintGroupingsWith(ctx context.Context, groups BlueprintGroupingStore, tenantID string, groupings []parsedGrouping, class error, manage func() error) (appliedGroupings, *parsedGrouping, error) {
	out := appliedGroupings{assignments: make(map[string]core.EnvironmentAssignment, len(groupings))}
	projectCount, environmentCount, err := groups.CountWorkspaceGroupings(ctx, tenantID)
	if err != nil {
		return appliedGroupings{}, nil, fmt.Errorf("counting Blueprint groupings: %w", err)
	}
	// Where no plan applies it is "", which limits nothing.
	plan, _, err := s.WorkspacePlanFrom(ctx, groups, tenantID)
	if err != nil {
		return appliedGroupings{}, nil, err
	}
	projects, err := groups.ListProjects(ctx, tenantID)
	if err != nil {
		return appliedGroupings{}, nil, fmt.Errorf("listing Blueprint projects: %w", err)
	}
	byName := make(map[string]store.Project, len(projects))
	for _, project := range projects {
		byName[project.Name] = project
	}
	// One ListEnvironments per project for the whole loop: groupings under the
	// same project share the memoized slice, extended in place after each
	// CreateEnvironment so a later grouping still sees the new row.
	environmentsByProject := map[string][]store.Environment{}
	for i := range groupings {
		grouping := groupings[i]
		fail := func(err error) (appliedGroupings, *parsedGrouping, error) {
			return appliedGroupings{}, &groupings[i], err
		}
		project, exists := byName[grouping.projectName]
		if !exists {
			if err := s.blueprintGroupingQuota(projectCount+1, environmentCount); err != nil {
				return fail(err)
			}
			project, err = groups.CreateProject(ctx, tenantID, grouping.projectName)
			if err != nil {
				return fail(fmt.Errorf("creating Blueprint project %q: %w", grouping.projectName, err))
			}
			projectCount++
			byName[grouping.projectName] = project
			out.audits = append(out.audits, projectAudit("projects.CreateWithEnvironments", project))
		}
		environments, listed := environmentsByProject[project.ID]
		if !listed {
			environments, err = groups.ListEnvironments(ctx, project.ID)
			if err != nil {
				return fail(fmt.Errorf("listing Blueprint environments for project %q: %w", grouping.projectName, err))
			}
			environmentsByProject[project.ID] = environments
		}
		var environment store.Environment
		for _, candidate := range environments {
			if candidate.Name == grouping.environmentName {
				environment = candidate
				break
			}
		}
		created := false
		if environment.ID == "" {
			if err := s.blueprintGroupingQuota(projectCount, environmentCount+1); err != nil {
				return fail(err)
			}
			if err := core.EnvironmentCapacityRefusal(plan, len(environmentsByProject[project.ID])); err != nil {
				return fail(fmt.Errorf("creating Blueprint environment %q: %w", grouping.environmentName, err))
			}
			environment, err = groups.CreateEnvironment(ctx, project.ID, tenantID, grouping.environmentName)
			if err != nil {
				return fail(fmt.Errorf("creating Blueprint environment %q: %w", grouping.environmentName, err))
			}
			environmentCount++
			created = true
			environmentsByProject[project.ID] = append(environmentsByProject[project.ID], environment)
			out.audits = append(out.audits, environmentAudit("environments.Create", environment))
		}
		// An omitted permissions/networking block PRESERVES the environment's
		// current protected status / isolation rather than forcing it disabled
		// (round-21 finding 1): both are optional in Render's schema, so writing
		// absence as unprotected/isolation-off let a Blueprint that never mentions
		// protection silently downgrade an existing environment — and clearing the
		// network-isolation label makes the operator delete the App's ingress and
		// egress NetworkPolicy. The value persisted, not the possibly-absent
		// manifest declaration, drives the App's network-isolation label below.
		// The plan compares the same controls, so it lists every change this
		// applies (w9/095).
		desired := grouping.controls(environment)
		if err := core.EnvironmentProtectionRefusal(plan, desired.protected(), environment.ProtectedStatus == core.ProtectedStatusProtected); err != nil {
			return fail(fmt.Errorf("applying Blueprint environment %q controls: %w", grouping.environmentName, err))
		}
		if err := core.NetworkIsolationRefusal(plan, desired.isolated, environment.NetworkIsolationEnabled); err != nil {
			return fail(fmt.Errorf("applying Blueprint environment %q controls: %w", grouping.environmentName, err))
		}
		aclChanged := len(desired.changed(environment)) > 0
		// Protection and network isolation, the only access settings a Blueprint
		// declares, are admin-classified (deploy/gitops/authz/model.fga:
		// can_manage), enforced on the imperative path by environments.Service
		// against the environment's own workspace. This declarative applier reached the store seam under only
		// the can_create the sync verb checks — and under NO authorization at all
		// on the push-webhook auto-sync path — so an actual change to an EXISTING
		// environment's must clear the same can_manage gate (round-21
		// finding 1). A newly created environment is exempt: establishing its
		// initial (default or more-restrictive) state is within the create
		// authority already held, and there is no prior control to downgrade.
		// The credential class is asked of both, as environments.Service's
		// create and SetACL ask it.
		if aclChanged && class != nil {
			return fail(class)
		}
		if aclChanged && !created {
			if err := manage(); err != nil {
				return fail(err)
			}
		}
		// An unchanged re-sync writes nothing (w8/m20 t003), and a setting less
		// strict than the environment's waits (heldControls).
		first, last := desired.patches(environment)
		if first != (store.EnvironmentACLPatch{}) {
			before, after, err := groups.UpdateEnvironmentACL(ctx, environment.ID, first)
			if err != nil {
				return fail(fmt.Errorf("applying Blueprint environment %q controls: %w", grouping.environmentName, err))
			}
			environment = after
			// A new environment's creation is the one event of its controls.
			if !created {
				out.audits = append(out.audits, environmentControlAudits(before, after)...)
			}
		}
		if last != (store.EnvironmentACLPatch{}) {
			out.held = append(out.held, heldControls{grouping: grouping, environment: environment, patch: last})
		}
		out.assignments[blueprintGroupingKey(grouping.projectName, grouping.environmentName)] = core.EnvironmentAssignment{
			ID:                      environment.ID,
			ProjectID:               project.ID,
			WorkspaceID:             tenantID,
			NetworkIsolationEnabled: environment.NetworkIsolationEnabled,
			IPAllowList:             environment.IPAllowList,
		}
	}
	return out, nil, nil
}

// preflightBlueprintEnv validates the blueprint's env-groups + env-vars needs
// against the wired seams before any resource is written, preserving the
// all-or-nothing contract: a manifest that uses envVarGroups/fromGroup needs the
// env-groups seam; one using sync:false/generateValue needs the env-seeder seam;
// and every fromGroup name must resolve to a group declared in-file OR
// pre-existing in the workspace. Any failure here means nothing was created.
func (s *Service) preflightBlueprintEnv(ctx context.Context, st parsedStack) error {
	declared := make(map[string]bool, len(st.envGroups))
	for _, g := range st.envGroups {
		declared[g.name] = true
	}
	usesGroups := len(st.envGroups) > 0
	usesSeed, usesCopy := false, false
	var groupLinks []string
	for _, svc := range st.envDeclarations() {
		if len(svc.groupLinks) > 0 {
			usesGroups = true
			groupLinks = append(groupLinks, svc.groupLinks...)
		}
		if len(svc.seedLiterals) > 0 || len(svc.seedGenerates) > 0 {
			usesSeed = true
		}
		if len(svc.generatedCopies) > 0 {
			usesCopy = true
		}
	}
	if usesGroups && s.EnvGroups == nil {
		return fmt.Errorf("%w: render.yaml uses envVarGroups/fromGroup but env groups are unavailable (OpenBao not configured)", core.ErrBadRequest)
	}
	if usesSeed && s.EnvSeeder == nil {
		return fmt.Errorf("%w: render.yaml uses sync:false/generateValue but the env-vars store is unavailable (OpenBao not configured)", core.ErrBadRequest)
	}
	if usesCopy && s.EnvCopier == nil {
		return fmt.Errorf("%w: render.yaml copies a value into the env-vars store with fromService.envVarKey but the store is unavailable (OpenBao not configured)", core.ErrBadRequest)
	}
	// Copying reads the source's value, a sensitive reveal: refuse a caller who
	// cannot make it before any service is written, not after every one is.
	if usesCopy {
		if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
			return err
		}
	}
	if len(groupLinks) == 0 {
		return nil
	}
	// A fromGroup link makes every referenced group value available to workload
	// code. Gate that materialization before any Blueprint resource is written;
	// checking only in LinkEnvGroup is too late for a re-apply that first replaces
	// the code of an App which is already linked. GroupNames and LinkEnvGroup are
	// both constrained to this acting workspace, so this is the target group's
	// workspace and the later sink-adjacent check reasserts it from stored metadata.
	if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
		return err
	}
	if err := s.RequireKeyGrant(ctx, core.KeyEnvGroupsValues); err != nil {
		return err
	}
	// A fromGroup target must exist: declared in-file, or already in the workspace.
	existing, err := s.EnvGroups.GroupNames(ctx)
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(existing)+len(declared))
	for _, n := range existing {
		known[n] = true
	}
	for n := range declared {
		known[n] = true
	}
	for _, ref := range groupLinks {
		if !known[ref] {
			return fmt.Errorf("%w: fromGroup references unknown env group %q (declare it under envVarGroups: or create it first)", core.ErrBadRequest, ref)
		}
	}
	return nil
}

// compileStack parses + fully validates + env-resolves a render.yaml into the
// ordered resource set, with no writes — the all-or-nothing gate and the single
// strict source-to-apply preparation boundary. It reads the workspace's
// services alone, through snap, to name each one the file declares as Blueprint
// blueprintID finds it (compileBlueprintIn). Every per-entry problem is
// reported with the offending name so the caller can list it; the whole parse
// fails on the first error (w1/m24 DoD: nothing half-created). It returns both
// views so callers needing resource inventory never recompile a manifest that
// has already passed the canonical compiler.
func (s *Service) compileStack(ctx context.Context, req DeployRequest, blueprintID string, snap *workspaceSnapshot) (parsedStack, BlueprintIR, error) {
	source, ir, problems, err := s.compileBlueprintIn(ctx, req.Manifest, req.resourceSuffix, blueprintID, snap)
	if err != nil {
		return parsedStack{}, BlueprintIR{}, err
	}
	if len(problems) > 0 {
		return parsedStack{}, BlueprintIR{}, blueprintSourceProblemsError(problems)
	}
	var declaredNames map[string]string
	if req.acceptDeclaredServicePrompts {
		declaredNames = make(map[string]string, len(source.declaredServiceNames))
		for copyName, name := range source.declaredServiceNames {
			declaredNames[source.services.resource(copyName)] = name
		}
	}
	st, err := parseCompiledStack(blueprintParseOverrides{
		repo: req.Repo, branch: req.Branch, containing: req.ContainingSource,
		envVarValues: req.EnvVarValues, declaredServiceNames: declaredNames, blueprintUpdate: req.blueprintUpdate,
	}, source, ir)
	if err != nil {
		return parsedStack{}, BlueprintIR{}, err
	}
	if err := refuseUnknownManualEnvVars(requiredManualEnvVarsFromStack(st, nil), req.ManualEnvVars, "a sync: false variable that bexYaml leaves without a value"); err != nil {
		return parsedStack{}, BlueprintIR{}, err
	}
	if err := validateBlueprintEnvVarValues(st, req.EnvVarValues, declaredNames, source.services); err != nil {
		return parsedStack{}, BlueprintIR{}, err
	}
	return st, ir, nil
}

// validateBlueprintEnvVarValues rejects values that do not name a sync:false
// prompt before any write. parseService has already attached matching values to
// its seed-once work; validation deliberately never reports the supplied values.
func validateBlueprintEnvVarValues(st parsedStack, values map[string]string, declaredNames map[string]string, names blueprintServiceNames) error {
	if len(values) == 0 {
		return nil
	}
	type promptMatch struct {
		target        string
		kind          BlueprintResourceKind
		declaredAlias bool
	}
	matched := make(map[string]promptMatch, len(values))
	mark := func(kind BlueprintResourceKind, target, declared string, keys []string) error {
		for _, key := range keys {
			candidates := blueprintEnvVarCandidates(kind, target, declared, key, names)
			var targetValue, declaredValue *string
			for _, candidate := range candidates {
				value, ok := values[candidate.key]
				if !ok {
					continue
				}
				previous, seen := matched[candidate.key]
				if seen && (candidate.declaredAlias || previous.declaredAlias) && (previous.target != target || previous.kind != kind) {
					return fmt.Errorf("%w: envVarValues key %q matches multiple Blueprint prompts", core.ErrBadRequest, strings.ReplaceAll(candidate.key, "\x00", "/"))
				}
				matched[candidate.key] = promptMatch{target: target, kind: kind, declaredAlias: candidate.declaredAlias}
				switch {
				case candidate.declaredAlias && declaredValue == nil:
					declaredValue = &value
				case !candidate.declaredAlias && candidate.key != key && targetValue == nil:
					targetValue = &value
				}
			}
			if targetValue != nil && declaredValue != nil && *targetValue != *declaredValue {
				return fmt.Errorf("%w: conflicting envVarValues for Blueprint service %q prompt %q", core.ErrBadRequest, declared, key)
			}
		}
		return nil
	}
	for _, svc := range st.services {
		if err := mark(BlueprintResourceService, svc.req.Name, declaredNames[svc.req.Name], svc.promptKeys); err != nil {
			return err
		}
	}
	for _, bs := range st.buildSources {
		if err := mark(BlueprintResourceBuildSource, bs.name, "", bs.svc.promptKeys); err != nil {
			return err
		}
	}
	for key := range values {
		if _, ok := matched[key]; !ok {
			return fmt.Errorf("%w: envVarValues contains %q, which is not a sync:false Blueprint prompt", core.ErrBadRequest, strings.ReplaceAll(key, "\x00", "/"))
		}
	}
	return nil
}

type blueprintParseOverrides struct {
	repo                 string
	branch               string
	containing           bool // DeployRequest.ContainingSource
	envVarValues         map[string]string
	resourceKind         BlueprintResourceKind
	declaredServiceNames map[string]string
	serviceNames         blueprintServiceNames // parseCompiledStack sets it from its source
	blueprintUpdate      bool
}

// BlueprintEnvVarValueKey qualifies a sync:false value with the Blueprint
// resource it answers (Render's manual env vars are per resource, w2/m256). A
// kind-qualified key wins over a resource-qualified key, which wins over a bare
// key answering every prompt.
func BlueprintEnvVarValueKey(service, key string) string { return service + "\x00" + key }

// BlueprintServiceEnvVarValueKey qualifies a sync:false value specifically for
// a service so it cannot collide with a same-named build source (w36/m837).
func BlueprintServiceEnvVarValueKey(service, key string) string {
	return string(BlueprintResourceService) + "\x00" + service + "\x00" + key
}

// BlueprintBuildSourceEnvVarValueKey qualifies a sync:false value specifically
// for a build source so it cannot collide with a same-named service (w36/m837).
func BlueprintBuildSourceEnvVarValueKey(buildSource, key string) string {
	return string(BlueprintResourceBuildSource) + "\x00" + buildSource + "\x00" + key
}

type blueprintPromptKey struct {
	key           string
	declaredAlias bool
}

// blueprintEnvVarCandidates returns the same ordered keys for prompt lookup
// and validation. Both scoped forms of the managed name precede declaration
// aliases and the bare key. A service's managed name is the one its entry has,
// which every surface names a prompt by (requiredManualEnvVarsFromStack), and
// then its resource name, unless that is another entry's name (w6/518).
func blueprintEnvVarCandidates(kind BlueprintResourceKind, target, declared, key string, names blueprintServiceNames) []blueprintPromptKey {
	if kind == BlueprintResourceBuildSource {
		candidates := []blueprintPromptKey{
			{key: BlueprintBuildSourceEnvVarValueKey(target, key)},
			{key: BlueprintEnvVarValueKey(target, key)},
		}
		if slug := blueprintResourceSlug(target); slug != target {
			candidates = append(candidates, blueprintPromptKey{key: BlueprintEnvVarValueKey(slug, key)})
		}
		return append(candidates, blueprintPromptKey{key: key})
	}
	var candidates []blueprintPromptKey
	typed := cmp.Or(names.typed[target], target)
	for _, name := range slices.Compact([]string{typed, target}) {
		if name != typed && names.declared[name] != "" {
			continue
		}
		candidates = append(candidates,
			blueprintPromptKey{key: BlueprintServiceEnvVarValueKey(name, key)},
			blueprintPromptKey{key: BlueprintEnvVarValueKey(name, key)})
	}
	if declared != "" && declared != target {
		candidates = append(candidates,
			blueprintPromptKey{key: BlueprintServiceEnvVarValueKey(declared, key), declaredAlias: true},
			blueprintPromptKey{key: BlueprintEnvVarValueKey(declared, key), declaredAlias: true})
		if slug := blueprintResourceSlug(declared); slug != target && slug != declared {
			candidates = append(candidates,
				blueprintPromptKey{key: BlueprintServiceEnvVarValueKey(slug, key), declaredAlias: true},
				blueprintPromptKey{key: BlueprintEnvVarValueKey(slug, key), declaredAlias: true})
		}
	}
	return append(candidates, blueprintPromptKey{key: key})
}

func (o blueprintParseOverrides) envVarValue(target, key string) (string, bool) {
	for _, candidate := range blueprintEnvVarCandidates(o.resourceKind, target, o.declaredServiceNames[target], key, o.serviceNames) {
		if v, ok := o.envVarValues[candidate.key]; ok {
			return v, true
		}
	}
	return "", false
}

// serviceSource resolves one Git-built declaration's repo and branch. A
// containing Blueprint's branch fills an omitted one only while the entry
// builds the Blueprint's own repo: a branch names a ref of one repository, and
// Render gives another repo's omitted branch that repo's default (w8/m78).
func (o blueprintParseOverrides) serviceSource(a bexService) (repo, branch string) {
	repo, branch = a.Repo, a.Branch
	if a.Image != nil {
		return repo, branch
	}
	if !o.containing {
		if o.repo != "" {
			repo = o.repo
		}
		if o.branch != "" {
			branch = o.branch
		}
		return repo, branch
	}
	if repo == "" {
		repo = o.repo
	}
	if branch == "" && core.CanonicalRepo(repo) == core.CanonicalRepo(o.repo) {
		branch = o.branch
	}
	return repo, branch
}

// validateUniqueName trims, validates non-empty, and checks for duplicates.
func validateUniqueName(raw, entityType string, seen map[string]bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: %s is missing its name", core.ErrBadRequest, entityType)
	}
	if seen[trimmed] {
		return "", fmt.Errorf("%w: duplicate %s name %q", core.ErrBadRequest, entityType, trimmed)
	}
	seen[trimmed] = true
	return trimmed, nil
}

// poolerRequiredError is the shared wording for a connectionPoolString
// reference to a database without connectionPool: pgbouncer, so the
// parse-time and resolve-time checks can't drift.
func poolerRequiredError(service, database string) error {
	return fmt.Errorf("%w: service %q: %v", core.ErrBadRequest, service, poolerRequirement(database))
}

func poolerRequirement(database string) error {
	return fmt.Errorf("fromDatabase connectionPoolString requires database %q connectionPool: pgbouncer", database)
}

// envRefError names the referencing env entry in a parse-time reference
// refusal, so validation locates envVars["KEY"] instead of guessing a service
// field from words in the message (w8/100).
func envRefError(service, key string, err error) error {
	return fmt.Errorf("%w: service %q: envVars[%q]: %v", core.ErrBadRequest, service, key, err)
}

// decl wraps one manifest declaration with where it was declared: a
// project/environment grouping key, or the legacy top-level "ungrouped" list.
type decl[T any] struct {
	value     T
	grouping  string
	ungrouped bool
}

func appendDecls[T any](decls []decl[T], values []T, ungrouped bool) []decl[T] {
	for _, value := range values {
		decls = append(decls, decl[T]{value: value, ungrouped: ungrouped})
	}
	return decls
}

// mergeDecls seeds one manifest section's decl list: the grouped (top-level)
// declarations first, then the legacy `ungrouped:` extras, marked ungrouped
// only when the section distinguishes them. Services, databases and env groups
// do: Render's `ungrouped` "removes it from its current environment", while a
// root-level definition keeps its environment (render.com/docs/blueprint-spec).
func mergeDecls[T any](grouped, extra []T, markUngrouped bool) []decl[T] {
	decls := make([]decl[T], 0, len(grouped)+len(extra))
	decls = appendDecls(decls, grouped, false)
	return appendDecls(decls, extra, markUngrouped)
}

// isKeyValueType reports whether a manifest service type names the key-value
// flavor (Render accepts both spellings).
func isKeyValueType(t string) bool {
	return t == "keyvalue" || t == "redis"
}

// validateEnabledDisabled checks a manifest tri-state toggle ("", enabled,
// disabled); what names the field in the error.
func validateEnabledDisabled(value, what string) error {
	if value != "" && value != "enabled" && value != "disabled" {
		return fmt.Errorf("%w: %s must be enabled or disabled", core.ErrBadRequest, what)
	}
	return nil
}

// manifestAllowEntries validates and maps one manifest ipAllowList; noun and
// name identify the resource in errors.
func manifestAllowEntries(entries []bexIPEntry, noun, name string) ([]core.IPAllowListEntry, error) {
	var allow []core.IPAllowListEntry
	for _, e := range entries {
		if strings.TrimSpace(e.Source) == "" {
			return nil, fmt.Errorf("%w: %s %q has an ipAllowList entry without a source", core.ErrBadRequest, noun, name)
		}
		allow = append(allow, core.IPAllowListEntry{CIDRBlock: blueprintSourceCIDR(e.Source), Description: e.Description})
	}
	if err := core.ValidateAllowList(allow); err != nil {
		return nil, fmt.Errorf("%w: %s %q ipAllowList: %v", core.ErrBadRequest, noun, name, err)
	}
	if entries != nil {
		// `ipAllowList: []` is a list the manifest wrote, not an omitted field.
		allow = core.ProvidedAllowList(allow)
	}
	return allow, nil
}

// blueprintSourceCIDR is Render's Blueprint `source` ("the IP address or CIDR
// block") as a CIDR: a bare address is its single-host prefix, /32 or /128
// (w8/142), so every later parser sees canonical CIDRs. Anything else is left
// for ValidateAllowList to judge.
func blueprintSourceCIDR(source string) string {
	addr, err := netip.ParseAddr(source)
	if err != nil || addr.Zone() != "" {
		return source
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()).String()
}

// parseCompiledStack is the typed adapter boundary after the one strict
// Blueprint compiler pass. Callers that already own a compiled source/IR (such
// as validation) use this directly so no later helper can parse the submitted
// YAML again with different semantics.
func parseCompiledStack(overrides blueprintParseOverrides, source *BlueprintSource, ir BlueprintIR) (parsedStack, error) {
	overrides.serviceNames = source.services
	fieldsByResource := blueprintFieldsByResource(ir)
	m, err := decodeCompiledBlueprintManifest(source)
	if err != nil {
		return parsedStack{}, err
	}
	var ungrouped bexResources
	if m.Ungrouped != nil {
		ungrouped = *m.Ungrouped
	}
	services := mergeDecls(m.Services, ungrouped.Services, true)
	databases := mergeDecls(m.Databases, ungrouped.Databases, true)
	envGroups := mergeDecls(m.EnvVarGroups, ungrouped.EnvVarGroups, true)
	services, databases, envGroups, groupings, err := flattenProjectDecls(m.Projects, services, databases, envGroups)
	if err != nil {
		return parsedStack{}, err
	}
	buildSources := mergeDecls(m.BuildSources, ungrouped.BuildSources, false)
	var sourceProjects []string
	for _, project := range m.Projects {
		for _, b := range project.BuildSources {
			buildSources = append(buildSources, decl[bexBuildSource]{value: b, grouping: strings.TrimSpace(project.Name)})
		}
		if len(project.BuildSources) > 0 && len(project.Environments) == 0 {
			sourceProjects = append(sourceProjects, strings.TrimSpace(project.Name))
		}
	}
	st := parsedStack{groupings: groupings, sourceProjects: sourceProjects, source: source, ir: ir}
	if len(services) == 0 && len(databases) == 0 && len(envGroups) == 0 && len(buildSources) == 0 {
		return parsedStack{}, fmt.Errorf("%w: render.yaml must define at least one service, database, env group, build source, or project environment resource", core.ErrBadRequest)
	}

	var problems blueprintResourceErrors
	// Build sources (ADR097 § Blueprints): each is the build-only service its
	// carrier is; the grouping slot carries a project entry's project name.
	for _, b := range buildSources {
		name := strings.TrimSpace(b.value.Name)
		pb, err := parseBuildSource(overrides, b.value, b.grouping, fieldsByResource[BlueprintResourceBuildSource][name])
		if err != nil {
			problems = append(problems, blueprintResourceError{kind: BlueprintResourceBuildSource, name: name, err: err})
			continue
		}
		st.buildSources = append(st.buildSources, pb)
	}
	// Env groups first; a service's fromGroup links one. Names arrive unique
	// within each kind: the compiler refuses a repeat
	// (BLUEPRINT_DUPLICATE_RESOURCE) and, as on Render, lets a database, a
	// Key Value and a service share one (w1/126).
	for _, egDecl := range envGroups {
		pg, err := parseEnvGroup(egDecl.value)
		if err != nil {
			problems = append(problems, blueprintResourceError{kind: BlueprintResourceEnvVarGroup, name: egDecl.value.Name, err: err})
			continue
		}
		pg.grouping = egDecl.grouping
		pg.ungrouped = egDecl.ungrouped
		st.envGroups = append(st.envGroups, pg)
	}

	// Databases next into the stack and the index fromDatabase resolves against.
	idx := newStackIndex(len(services), len(databases))
	for _, d := range databases {
		decl := d.value
		ds, err := parseDatabase(decl)
		if err != nil {
			problems = append(problems, blueprintResourceError{kind: BlueprintResourcePostgres, name: decl.Name, err: err})
			continue
		}
		idx.databaseNames[ds.name] = true
		idx.databasePoolers[ds.name] = ds.spec.Pooler
		ds.grouping = d.grouping
		ds.ungrouped = d.ungrouped
		ds.fields = fieldsByResource[BlueprintResourcePostgres][ds.name]
		st.databases = append(st.databases, ds)
	}

	// Services: build each CreateRequest, collecting the literal env now and
	// deferring reference resolution until all names are known (a fromService may
	// reference a service declared later).
	type pending struct {
		svc     parsedService
		refVars []envRef // fromDatabase / fromService — resolved in pass 2
	}
	pendings := make([]pending, 0, len(services))
	for _, a := range services {
		decl := a.value
		if !isKeyValueType(a.value.Type) {
			decl.Name = source.services.resource(decl.Name)
		}
		if isKeyValueType(a.value.Type) {
			kv, err := parseKeyValue(decl)
			if err != nil {
				problems = append(problems, blueprintResourceError{kind: BlueprintResourceKeyValue, name: decl.Name, err: err})
				continue
			}
			kv.grouping = a.grouping
			kv.ungrouped = a.ungrouped
			kv.fields = fieldsByResource[BlueprintResourceKeyValue][kv.name]
			st.keyValues = append(st.keyValues, kv)
			continue
		}
		err := core.CheckTypedName("name", a.value.Name)
		displayName := ""
		if a.value.Name != decl.Name {
			displayName = a.value.Name
		}
		var req CreateRequest
		var se serviceEnv
		if err == nil {
			req, se, err = parseService(overrides, decl)
		}
		var credName string
		if err == nil {
			credName, err = blueprintRegistryCredentialName(a.value)
		}
		if err != nil {
			problems = append(problems, blueprintResourceError{kind: BlueprintResourceService, name: decl.Name, err: source.namingIgnoredKeys(ir, decl.Name, err)})
			continue
		}
		pendings = append(pendings, pending{
			svc:     parsedService{req: req, displayName: displayName, fields: blueprintServiceFields(fieldsByResource[BlueprintResourceService][req.Name]), groupLinks: se.groupLinks, seedLiterals: se.seedLiterals, seedGenerates: se.seedGenerates, promptKeys: se.promptKeys, env: se, registryCredentialName: credName, grouping: a.grouping, ungrouped: a.ungrouped},
			refVars: se.refVars,
		})
		idx.serviceKnownEnv[req.Name], idx.serviceGenerated[req.Name] = knownServiceEnv(se, st.envGroups)
		idx.servicePrompts[req.Name] = promptOnly(se)
		idx.serviceTypes[req.Name] = req.Type
		idx.serviceRefVars[req.Name] = se.refVars
		idx.refVarTotal += len(se.refVars)
		if req.Type == appv1alpha1.TypeWebService || req.Type == appv1alpha1.TypePrivateService {
			idx.addressableServices[req.Name] = true
		}
	}

	if len(problems) > 0 {
		// Pass 2 resolves references across declarations, so with one already
		// refused it could only add cascades ("unknown service"). Return the
		// services that did parse, unresolved, so validation can still run
		// their own per-service checks; apply stops on the error.
		for _, p := range pendings {
			st.services = append(st.services, p.svc)
		}
		return st, problems
	}

	// Pass 2: classify each pending service's deferred references now that
	// every name, port, and known-env is available.
	for i := range st.buildSources {
		b := &st.buildSources[i]
		for j := range b.refVars {
			source.services.nameServiceRef(&b.refVars[j].bexEnvVar)
		}
		svc, err := idx.classifyRefs(b.svc, b.refVars)
		if err != nil {
			return parsedStack{}, blueprintResourceErrors{{kind: BlueprintResourceBuildSource, name: b.name, err: err}}
		}
		b.svc = svc
	}
	// Every service's references are named by resource before any is classified:
	// a copy of a sibling's reference takes the sibling's entry as it stands.
	for _, p := range pendings {
		for i := range p.refVars {
			source.services.nameServiceRef(&p.refVars[i].bexEnvVar)
		}
	}
	for _, p := range pendings {
		if b, ok := parsedBlueprintBuildSource(st, p.svc.req.blueprintBuildSource); ok {
			if err := checkDeclaredBuildSourceLink(p.svc, b); err != nil {
				return parsedStack{}, blueprintResourceErrors{{kind: BlueprintResourceService, name: p.svc.req.Name, err: err}}
			}
		}
		svc, err := idx.classifyRefs(p.svc, p.refVars)
		if err != nil {
			// Attributed to its service so validation can locate the env entry.
			return parsedStack{}, blueprintResourceErrors{{kind: BlueprintResourceService, name: p.svc.req.Name, err: err}}
		}
		st.services = append(st.services, svc)
	}
	return st, nil
}

// flattenProjectDecls walks Render's canonical projects[].environments[]
// nesting (validating names and the tri-state toggles) and flattens each
// environment's services/databases/env groups into the section decl lists,
// tagged with their grouping key, plus one parsedGrouping per environment.
func flattenProjectDecls(projects []bexProject, services []decl[bexService], databases []decl[bexDatabase], envGroups []decl[bexEnvGroup]) ([]decl[bexService], []decl[bexDatabase], []decl[bexEnvGroup], []parsedGrouping, error) {
	var groupings []parsedGrouping
	projectNames := map[string]bool{}
	for projectIndex, project := range projects {
		projectName, err := validateUniqueName(project.Name, "projects entry", projectNames)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		environmentNames := map[string]bool{}
		for environmentIndex, environment := range project.Environments {
			environmentName, err := validateUniqueName(environment.Name, fmt.Sprintf("project %q environment", projectName), environmentNames)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			if err := validateEnabledDisabled(environment.Networking.Isolation, fmt.Sprintf("project %q environment %q networking.isolation", projectName, environmentName)); err != nil {
				return nil, nil, nil, nil, err
			}
			if err := validateEnabledDisabled(environment.Permissions.Protection, fmt.Sprintf("project %q environment %q permissions.protection", projectName, environmentName)); err != nil {
				return nil, nil, nil, nil, err
			}
			grouping := blueprintGroupingKey(projectName, environmentName)
			for _, eg := range environment.EnvVarGroups {
				envGroups = append(envGroups, decl[bexEnvGroup]{value: eg, grouping: grouping})
			}
			protectedStatus := core.ProtectedStatusUnprotected
			if environment.Permissions.Protection == "enabled" {
				protectedStatus = core.ProtectedStatusProtected
			}
			groupings = append(groupings, parsedGrouping{
				projectName:             projectName,
				environmentName:         environmentName,
				networkIsolationEnabled: environment.Networking.Isolation == "enabled",
				protectedStatus:         protectedStatus,
				protectionSpecified:     environment.Permissions.Protection != "",
				isolationSpecified:      environment.Networking.Isolation != "",
				pointer:                 fmt.Sprintf("#/projects/%d/environments/%d", projectIndex, environmentIndex),
			})
			for _, service := range environment.Services {
				services = append(services, decl[bexService]{value: service, grouping: grouping})
			}
			for _, database := range environment.Databases {
				databases = append(databases, decl[bexDatabase]{value: database, grouping: grouping})
			}
		}
	}
	return services, databases, envGroups, groupings, nil
}

// stackIndex is the cross-declaration lookup state parseCompiledStack's pass 1
// builds and pass 2's reference classification (classifyRefs) consumes.
type stackIndex struct {
	// databaseNames marks the databases declared in this stack;
	// databasePoolers records whether each declares connectionPool: pgbouncer.
	databaseNames   map[string]bool
	databasePoolers map[string]bool
	// addressableServices: the services that expose a k8s Service (web/private
	// only — workers, cron jobs and static sites have no Service, so a
	// fromService reference to them has no DNS name to resolve). Their ports are
	// read at apply, from the applied App (w6/m148).
	addressableServices map[string]bool
	// serviceKnownEnv: name -> the statically-known env of that service (its
	// linked in-file groups' literals under its own literals and sync:false
	// seeds, knownServiceEnv), the resolvable target set for a
	// fromService.envVarKey copy (a from*/generateValue var has no parse-time value).
	serviceKnownEnv map[string]map[string]knownValue
	// serviceGenerated: name -> the keys that service's process gets from its
	// own generateValue (knownServiceEnv), which an envVarKey copy takes at
	// apply rather than at parse (w1/m175).
	serviceGenerated map[string]map[string]bool
	// servicePrompts: name -> the sync:false keys that service's own store
	// holds once the user answers them, which an envVarKey copy also takes
	// at apply (w5/170).
	servicePrompts map[string]map[string]bool
	// serviceTypes: name -> the App type each declared service resolved to, so
	// a fromService reference's own type can be checked against it (w8/096).
	serviceTypes map[string]string
	// serviceRefVars: name -> that service's fromDatabase/fromService
	// entries. A sibling's envVarKey copy of one takes the same reference,
	// so it resolves to the value the service runs with (w4/m742).
	serviceRefVars map[string][]envRef
	// mirrorDepth counts the copies classifyRef is following through
	// siblings' references; refVarTotal, every declared reference, bounds an
	// acyclic chain of them, so a cycle is refused, not followed.
	mirrorDepth, refVarTotal int
}

// serviceRefTypes are the fromService.type values that name each App type:
// blueprintTypeSpelling's export spelling, plus the schema's static, since
// Render declares a static site as type web (runtime static).
var serviceRefTypes = map[string][]string{
	appv1alpha1.TypeWebService:       {"web"},
	appv1alpha1.TypeStaticSite:       {"web", "static"},
	appv1alpha1.TypePrivateService:   {"pserv"},
	appv1alpha1.TypeBackgroundWorker: {"worker"},
	appv1alpha1.TypeCronJob:          {"cron"},
}

func newStackIndex(serviceCount, databaseCount int) *stackIndex {
	return &stackIndex{
		databaseNames:       make(map[string]bool, databaseCount),
		databasePoolers:     make(map[string]bool, databaseCount),
		addressableServices: make(map[string]bool, serviceCount),
		serviceKnownEnv:     make(map[string]map[string]knownValue, serviceCount),
		serviceGenerated:    make(map[string]map[string]bool, serviceCount),
		servicePrompts:      make(map[string]map[string]bool, serviceCount),
		serviceTypes:        make(map[string]string, serviceCount),
		serviceRefVars:      make(map[string][]envRef, serviceCount),
	}
}

// classifyRefs resolves one service's deferred reference env vars now that
// every name, port, and known-env is available. Database references are
// validated here but retained until apply: only then do we know the immutable
// dpg-... id that names the CNPG Secret.
func (idx *stackIndex) classifyRefs(svc parsedService, refVars []envRef) (parsedService, error) {
	for _, r := range refVars {
		if err := idx.classifyRef(&svc, r); err != nil {
			// The authored entry, not the first one sharing its key (w8/100).
			return parsedService{}, atEnvEntry(r.index, err)
		}
	}
	return svc, nil
}

// classifyRef files one deferred reference onto svc, or refuses it.
func (idx *stackIndex) classifyRef(svc *parsedService, r envRef) error {
	// Every branch below re-derives the same FromService shape, so bind it
	// once: ref is nil exactly when this is not a fromService reference.
	ref := r.FromService
	if r.FromDatabase != nil {
		missingPooler := idx.databaseNames[r.FromDatabase.Name] && r.FromDatabase.Property == dbPropertyConnectionPoolString && !idx.databasePoolers[r.FromDatabase.Name]
		if missingPooler {
			return envRefError(svc.req.Name, r.Key, poolerRequirement(r.FromDatabase.Name))
		}
		svc.databaseRefs = append(svc.databaseRefs, r.bexEnvVar)
		return nil
	}
	if ref != nil && isKeyValueType(ref.Type) {
		svc.kvRefs = append(svc.kvRefs, r.bexEnvVar)
		return nil
	}
	// Render's spec lets every fromService form (host, port, hostport,
	// envVarKey) name a service the file does not declare, provided it
	// exists in the workspace (w4/m742). Such a reference is checked against
	// that service before any write (hostReferenceProblems,
	// liveCopyProblems) and resolved from it at apply. serviceTypes holds
	// every declared service and nothing else, so a same-named database or
	// Key Value never satisfies a service reference.
	declaredService := ref != nil && idx.serviceTypes[ref.Name] != ""
	// A supplied type must describe the declared target, or a reference
	// meant for a worker silently resolves against a web service (w8/096).
	if declaredService {
		if err := serviceRefTypeError(svc.req.Name, r.Key, ref.Type, ref.Name, idx.serviceTypes[ref.Name]); err != nil {
			return err
		}
	}
	recordDep := func() {
		if declaredService && ref.Name != svc.req.Name && !slices.Contains(svc.serviceDeps, ref.Name) {
			svc.serviceDeps = append(svc.serviceDeps, ref.Name)
		}
	}
	// host, hostport and port all name a declared sibling's network address,
	// which only web/private services have; a worker, cron job or static
	// site has no port to resolve (it would become "0"/"<slug>:0", w8/081).
	// A static site's host is the exception: its public hostname (w8/303).
	// An undeclared target gets the same checks against the existing
	// workspace App (hostReferenceProblems). The plan does not matter: a free
	// web service's host and hostport resolve like a paid one's, as Render
	// syncs them (render-examples/preview-environment, w8-routine/473), though
	// the address receives no private traffic (ADR022).
	//
	// They name the sibling's slug (minted at create, w4/m19) and its serving
	// port (known only once it exists, and for an image-port private service
	// only after its first build), so resolution is deferred to apply like
	// databaseRefs above (w6/m148).
	namesNetworkAddress := ref != nil && ref.EnvVarKey == "" && serviceRefProperty[ref.Property]
	if namesNetworkAddress {
		if targetType := idx.serviceTypes[ref.Name]; declaredService && !idx.addressableServices[ref.Name] && !takesStaticHost(targetType, ref.Property) {
			if targetType == appv1alpha1.TypeStaticSite {
				return serviceRefStaticPort(svc.req.Name, r.Key, ref.Property, ref.Name)
			}
			return serviceRefUnaddressable(svc.req.Name, r.Key, ref.Property, ref.Name)
		}
		svc.hostRefs = append(svc.hostRefs, hostRef{
			key: r.Key, target: ref.Name, property: ref.Property,
			refType: ref.Type, index: r.index,
		})
		recordDep()
		return nil
	}
	if ref == nil || ref.EnvVarKey == "" {
		return envRefError(svc.req.Name, r.Key, fmt.Errorf("unsupported env reference"))
	}
	if !declaredService {
		return classifyExistingCopy(svc, r)
	}
	// A sibling's variable that is itself a reference (fromDatabase, or a
	// fromService address or copy) is the value that reference resolves to,
	// which is what the sibling runs with: references win over its literals,
	// seeds and groups (knownServiceEnv). The copy takes the same reference,
	// as if this service declared it (w4/m742).
	if source, ok := lastRefVar(idx.serviceRefVars[ref.Name], ref.EnvVarKey); ok {
		return idx.classifyMirroredRef(svc, r, source)
	}
	// A copy of one of a sibling's Render platform variables (its
	// RENDER_EXTERNAL_HOSTNAME, say) resolves at apply from the sibling's App,
	// as Render's templates expect (w5/m148). A variable the sibling defines
	// itself is copied as written instead. The four RENDER_ names Render's
	// Blueprint spec excludes are refused, from a sibling as from the service
	// itself (w6/212).
	if renderenv.IsPlatformName(ref.EnvVarKey) {
		if _, defined := idx.serviceKnownEnv[ref.Name][ref.EnvVarKey]; !defined && !idx.serviceGenerated[ref.Name][ref.EnvVarKey] {
			if renderenv.ExcludedFromBlueprintReferences(ref.EnvVarKey) {
				return excludedRefError(svc.req.Name, r.Key, ref.Name, ref.EnvVarKey)
			}
			if !platformVarForType(ref.EnvVarKey, idx.serviceTypes[ref.Name]) {
				return envRefError(svc.req.Name, r.Key, fmt.Errorf("copies %s's %s, which a %s does not have", ref.Name, ref.EnvVarKey, idx.serviceTypes[ref.Name]))
			}
			svc.hostRefs = append(svc.hostRefs, hostRef{
				key: r.Key, target: ref.Name, property: platformEnvRefProperty + ref.EnvVarKey,
				refType: ref.Type, index: r.index,
			})
			recordDep()
			return nil
		}
	}
	// A copy of a sibling's generated value has no parse-time value: the apply
	// mints the source, then writes the same value into this service's store,
	// on every sync, as Render re-copies (w1/m175). A sibling's sync:false
	// value is copied the same way once the user has answered it (w5/170).
	prompt := idx.servicePrompts[ref.Name][ref.EnvVarKey]
	if idx.serviceGenerated[ref.Name][ref.EnvVarKey] || prompt {
		if err := addStoreCopy(svc, r, generatedCopy{optional: prompt}); err != nil {
			return err
		}
		recordDep()
		return nil
	}
	// A service can have its own value outside the file, including an
	// explicit WEB_CONCURRENCY. Check the store and linked groups before
	// rejecting an absent default. A seed also defers to a stored value.
	v, known := idx.serviceKnownEnv[ref.Name][ref.EnvVarKey]
	if !known || v.seed {
		if err := addStoreCopy(svc, r, generatedCopy{live: true}); err != nil {
			return err
		}
		recordDep()
		return nil
	}
	if v.group != "" {
		svc.stateCopies = append(svc.stateCopies, stateCopy{key: r.Key, index: r.index, source: ref.Name, sourceKey: ref.EnvVarKey})
	}
	svc.req.Env = append(svc.req.Env, appv1alpha1.EnvVar{Name: r.Key, Value: v.value})
	recordDep()
	return nil
}

// lastRefVar is the reference refs declare for key, the last one when it
// repeats: a reference is appended to spec.Env in entry order, so the last
// is what the process sees.
func lastRefVar(refs []envRef, key string) (envRef, bool) {
	for i := len(refs) - 1; i >= 0; i-- {
		if refs[i].Key == key {
			return refs[i], true
		}
	}
	return envRef{}, false
}

// classifyMirroredRef classifies the sibling reference source as r's own: the
// copy's key and authored entry, the sibling's reference. A chain of such
// copies is followed to its end; one that comes back on itself is refused.
func (idx *stackIndex) classifyMirroredRef(svc *parsedService, r envRef, source envRef) error {
	if idx.mirrorDepth > idx.refVarTotal {
		return envRefError(svc.req.Name, r.Key, fmt.Errorf("fromService.envVarKey copies %s's %s, whose references copy each other in a cycle", r.FromService.Name, r.FromService.EnvVarKey))
	}
	idx.mirrorDepth++
	defer func() { idx.mirrorDepth-- }()
	mirrored := envRef{bexEnvVar: source.bexEnvVar, index: r.index}
	mirrored.Key = r.Key
	return idx.classifyRef(svc, mirrored)
}

// classifyExistingCopy files an envVarKey copy of a service the file does not
// declare. Render's spec lets it name any existing workspace service. One of
// its Render platform variables resolves from that App at apply, as a
// sibling's does (hostRef, checked by hostReferenceProblems); any other
// variable is read at apply from what the service runs with, into this
// service's store (liveCopyProblems checks it first) (w4/m742).
func classifyExistingCopy(svc *parsedService, r envRef) error {
	ref := r.FromService
	if renderenv.IsPlatformName(ref.EnvVarKey) {
		if renderenv.ExcludedFromBlueprintReferences(ref.EnvVarKey) {
			return excludedRefError(svc.req.Name, r.Key, ref.Name, ref.EnvVarKey)
		}
		svc.hostRefs = append(svc.hostRefs, hostRef{
			key: r.Key, target: ref.Name, property: platformEnvRefProperty + ref.EnvVarKey,
			refType: ref.Type, index: r.index,
		})
		return nil
	}
	return addStoreCopy(svc, r, generatedCopy{live: true})
}

// addStoreCopy files r as a copy into svc's store, the value written at apply
// (generatedCopy). Any other declaration of the key would shadow the store
// (container env wins), so the copy must be the only one.
func addStoreCopy(svc *parsedService, r envRef, c generatedCopy) error {
	ref := r.FromService
	if declaredElsewhere(svc.env, r) {
		what := "generated " + ref.EnvVarKey
		if c.live {
			what = ref.EnvVarKey + " at apply"
		}
		return envRefError(svc.req.Name, r.Key, fmt.Errorf("copies %s's %s, so it must be the only declaration of %s", ref.Name, what, r.Key))
	}
	c.key, c.source, c.sourceKey, c.refType, c.index = r.Key, ref.Name, ref.EnvVarKey, ref.Type, r.index
	svc.generatedCopies = append(svc.generatedCopies, c)
	svc.req.storeEnvKeys = append(svc.req.storeEnvKeys, r.Key)
	return nil
}

// decodeCompiledBlueprintManifest is a temporary typed-adapter boundary for
// the existing create request mappers. It never reparses the submitted YAML:
// source.Value is the strict compiler's JSON-compatible AST, so the only
// remaining decode cannot reintroduce aliases, duplicate keys, implicit YAML
// scalars, or ignored source fields.
func decodeCompiledBlueprintManifest(source *BlueprintSource) (bexManifest, error) {
	if source == nil {
		return bexManifest{}, fmt.Errorf("%w: Blueprint source is required", core.ErrBadRequest)
	}
	canonicalJSON, err := json.Marshal(source.Value)
	if err != nil {
		return bexManifest{}, fmt.Errorf("%w: encode compiled Blueprint: %v", core.ErrBadRequest, err)
	}
	var manifest bexManifest
	if err := json.Unmarshal(canonicalJSON, &manifest); err != nil {
		return bexManifest{}, fmt.Errorf("%w: decode compiled Blueprint: %v", core.ErrBadRequest, err)
	}
	return manifest, nil
}

func blueprintFieldsByResource(ir BlueprintIR) map[BlueprintResourceKind]map[string]map[string]BlueprintField {
	byKind := make(map[BlueprintResourceKind]map[string]map[string]BlueprintField)
	for _, resource := range ir.Resources {
		byName := byKind[resource.Kind]
		if byName == nil {
			byName = map[string]map[string]BlueprintField{}
			byKind[resource.Kind] = byName
		}
		byName[resource.Name] = resource.Fields
	}
	return byKind
}

// blueprintServiceFields maps the local extension's build strategy onto the
// AppSpec field it controls while retaining the source field's presence. The
// compiler has already constrained x-bex.builder to the extension vocabulary.
func blueprintServiceFields(fields map[string]BlueprintField) map[string]BlueprintField {
	if fields == nil {
		return nil
	}
	result := maps.Clone(fields)
	if extension, ok := fields["x-bex"]; ok {
		if values, ok := extension.Value.(map[string]any); ok {
			if _, declared := values["builder"]; declared {
				result["builder"] = extension
			}
		}
	}
	return result
}

// parseEnvGroup validates one envVarGroups[] entry and classifies its vars into
// literals + generateValue keys. Per Render, a group var may be only a literal or
// a generateValue: a group cannot reference services/groups (fromService/
// fromDatabase/fromGroup), each rejected with a clear per-entry error. A
// sync:false entry is ignored, as Render documents ("If you do this, Render
// ignores the environment variable"), and reported by its index (w8/293).
func parseEnvGroup(g bexEnvGroup) (parsedEnvGroup, error) {
	name, err := core.TrimmedLabel(g.Name)
	if err != nil {
		return parsedEnvGroup{}, err
	}
	if name == "" {
		return parsedEnvGroup{}, fmt.Errorf("%w: an envVarGroups entry is missing its name", core.ErrBadRequest)
	}
	pg := parsedEnvGroup{name: name, literals: map[string]string{}}
	for i, e := range g.EnvVars {
		if e.Key == "" {
			return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q has an env var without a key", core.ErrBadRequest, name))
		}
		if !core.ValidEnvKey(e.Key) {
			return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q envVars[%q]: invalid environment variable name (%s)",
				core.ErrBadRequest, name, e.Key, core.EnvKeyRule))
		}
		switch {
		case e.FromGroup != "", e.FromDatabase != nil, e.FromService != nil:
			return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q envVars[%q]: a group cannot reference services or other groups", core.ErrBadRequest, name, e.Key))
		case e.GenerateValue:
			if e.hasValue() {
				return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q envVars[%q]: sets both value and generateValue", core.ErrBadRequest, name, e.Key))
			}
			pg.generates = append(pg.generates, e.Key)
		case e.Sync != nil && !*e.Sync: // after generateValue, as a service's parse orders them
			pg.ignored = append(pg.ignored, atEnvEntry(i, fmt.Errorf("env group %q envVars[%q]: sync: false is ignored in an environment group; add this value to the group after the Blueprint is applied", name, e.Key)))
		default:
			if !core.ValidEnvValue(e.Value) {
				return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q envVars[%q]: %s",
					core.ErrBadRequest, name, e.Key, core.EnvValueSentence(e.Key)))
			}
			if err := core.CheckEnvValue(e.Key, e.Value); err != nil {
				return parsedEnvGroup{}, atEnvEntry(i, fmt.Errorf("%w: env group %q envVars[%q]: %s", core.ErrBadRequest, name, e.Key, err))
			}
			pg.literals[e.Key] = e.Value
		}
	}
	return pg, nil
}

// envEntryError is a parse refusal of one envVars entry, carrying its index so
// validation locates that entry even when an earlier one shares its key
// (w8/100).
type envEntryError struct {
	index int
	err   error
}

func (e *envEntryError) Error() string { return e.err.Error() }
func (e *envEntryError) Unwrap() error { return e.err }

func atEnvEntry(index int, err error) error { return &envEntryError{index: index, err: err} }

// knownServiceEnv is a service's parse-time-known env as its process sees it,
// the set a sibling's fromService.envVarKey copy resolves against (w8/099,
// w8/102). Precedence follows the runtime: linked in-file groups, then the
// service's own literals and seeds, then its references. A value with no
// parse-time content (a generated value, an unanswered prompt, a reference)
// masks what it overrides, and a link to a group not declared in the file
// makes group keys unknowable. So does a key two linked groups set: the most
// recently created group wins (ADR013 § Precedence, w4/m355), which only the
// apply knows, so the copy reads it then (generatedCopy.live, w4/m742).
// generated is the set of keys the process gets from the service's own
// generateValue, decided by the same precedence: a value the copy can take
// only after the apply mints it (w1/m175).
// promptOnly is the service's sync:false keys that nothing else in its own
// entries defines: the value lives only in its store.
func promptOnly(se serviceEnv) map[string]bool {
	out := map[string]bool{}
	for _, k := range se.promptKeys {
		if _, literal := se.literals[k]; !literal {
			out[k] = true
		}
	}
	return out
}

func knownServiceEnv(se serviceEnv, groups []parsedEnvGroup) (known map[string]knownValue, generated map[string]bool) {
	byName := make(map[string]parsedEnvGroup, len(groups))
	for _, g := range groups {
		byName[g.name] = g
	}
	known = map[string]knownValue{}
	generated = map[string]bool{}
	seen := map[string]bool{}
	setBy := map[string]int{} // how many linked groups set each key
	for _, link := range se.groupLinks {
		if seen[link] {
			continue // a repeat link is the first one, as the initial composer keeps it
		}
		seen[link] = true
		g, declared := byName[link] // raw, as preflight and LinkEnvGroup read it
		if !declared {
			known = map[string]knownValue{}
			break
		}
		for k, v := range g.literals {
			known[k] = knownValue{value: v, group: g.name}
			setBy[k]++
		}
		for _, k := range g.generates {
			delete(known, k)
			setBy[k]++
		}
	}
	for k, n := range setBy {
		if n > 1 {
			delete(known, k)
		}
	}
	for _, k := range se.seedGenerates {
		delete(known, k)
		generated[k] = true
	}
	for _, k := range se.promptKeys {
		delete(known, k)
	}
	// The service's own store (seeds, answered prompts) projects after its
	// groups; its manifest literals are container env and win over both, in
	// either entry order (w8/m64 t008).
	for k, v := range se.seedLiterals {
		known[k] = knownValue{value: v, seed: true}
		delete(generated, k)
	}
	for k, v := range se.literals {
		known[k] = knownValue{value: v}
		delete(generated, k)
	}
	// A reference resolves after every literal and is appended after them in
	// spec.Env, so it wins at runtime: a same-key literal, in either entry
	// order, is not the value the process sees and must not be copied (w8/102).
	for _, r := range se.refVars {
		delete(known, r.Key)
		delete(generated, r.Key)
	}
	return known, generated
}

// serviceRefTypeError refuses a supplied fromService.type that does not name
// the target's App type — a declared sibling's (w8/096) or an existing
// workspace App's (w8/m74) — so a reference meant for a worker never silently
// resolves against a web service.
func serviceRefTypeError(service, key, refType, target, targetType string) error {
	if slices.Contains(serviceRefTypes[targetType], refType) {
		return nil
	}
	return fmt.Errorf("%w: service %q: envVars[%q] fromService.type %q does not match %q (want type %s)",
		core.ErrBadRequest, service, key, refType, target, strings.Join(serviceRefTypes[targetType], " or "))
}

// excludedRefError refuses a fromService.envVarKey copy of one of the five
// default variables Render's Blueprint spec excludes from references
// (renderenv.ExcludedFromBlueprintReferences).
func excludedRefError(service, key, target, name string) error {
	return envRefError(service, key, fmt.Errorf("copies %s's %s, which Render's Blueprint spec excludes from references", target, name))
}

// serviceRefUnaddressable refuses a network-address reference to a target with
// no Service: only web/private services are addressable (ADR041 D1, w8/081).
func serviceRefUnaddressable(service, key, property, target string) error {
	return fmt.Errorf("%w: service %q: envVars[%q] fromService %s references %q which has no network address (only web/private services are addressable)", core.ErrBadRequest, service, key, property, target)
}

// takesStaticHost reports whether a fromService reference of property to a
// target of targetType is a static site's host. A static site has no private
// address, but Render's own movie-context-provider template takes its host
// and builds the site's public URL from it, so it resolves to the site's
// RENDER_EXTERNAL_HOSTNAME (w8/303). The full hostname, not the bare slug:
// the template appends .onrender.com to a value without a dot. Its port and
// hostport stay refused (serviceRefStaticPort).
func takesStaticHost(targetType, property string) bool {
	return targetType == appv1alpha1.TypeStaticSite && property == serviceRefPropertyHost
}

// serviceRefStaticPort refuses a static site's port or hostport: a static site
// has no port, and only its host (its public hostname) can be referenced.
func serviceRefStaticPort(service, key, property, target string) error {
	return fmt.Errorf("%w: service %q: envVars[%q] fromService %s references static site %q, which has no network address or port (only its host, its public hostname, can be referenced)", core.ErrBadRequest, service, key, property, target)
}

// knownValue is one plainly-known source value and where it comes from: the
// service's own literal, a sync:false seed (seeded once, so an existing
// service may have edited it) or a linked group's literal.
type knownValue struct {
	value string
	seed  bool
	group string
}

// declaredElsewhere reports whether a service declares r's key in any entry
// besides r.
func declaredElsewhere(se serviceEnv, r envRef) bool {
	_, literal := se.literals[r.Key]
	_, seed := se.seedLiterals[r.Key]
	if literal || seed || slices.Contains(se.seedGenerates, r.Key) || slices.Contains(se.promptKeys, r.Key) {
		return true
	}
	return slices.ContainsFunc(se.refVars, func(other envRef) bool { return other.Key == r.Key && other.index != r.index })
}

// generatedCopy is an envVarKey copy of a sibling's generateValue: key on the
// consumer takes sourceKey's value from source once the apply has minted it.
type generatedCopy struct {
	key, source, sourceKey string
	// optional: the source is a sync:false value the user may not have
	// answered yet, so a missing one is skipped rather than refused.
	optional bool
	// live: the value is the one the source runs with, read at apply — its
	// own variables, then its linked groups, the most recently created first
	// — because the file does not give it: the source is an existing service
	// the file does not declare, or a declared sibling whose variable comes
	// from a group or was set outside the file (w4/m742), or an existing
	// sibling's seed or own override (currentStateCopyProblems, w4/774).
	live bool
	// refType and index are the authored fromService.type and envVars entry,
	// which check and locate a live copy (liveCopyProblems).
	refType string
	index   int
}

// stateCopy is an envVarKey copy whose value came from a seed or a linked
// group: for a source that already exists, its current links, an edited seed
// or its own store decide the effective value, which the stateful checks
// re-derive or leave to the apply to read (currentStateCopyProblems, w8/m64).
type stateCopy struct {
	key, source, sourceKey string
	index                  int // the authored envVars entry, for locating a refusal
}

// envRef is a deferred fromDatabase/fromService entry with its authored
// envVars index, which locates a pass-2 refusal even when an earlier entry
// shares its key (w8/100).
type envRef struct {
	bexEnvVar
	index int
}

// serviceEnv is the classified env of one service entry: plain literals ride
// req.Env directly; the rest is deferred to apply time or resolved in pass 2.
type serviceEnv struct {
	refVars       []envRef          // fromDatabase / fromService — resolved once every name is known
	groupLinks    []string          // fromGroup names, linked as a create or a deploying update writes the service, or after any other update
	seedLiterals  map[string]string // sync:false literals, seeded once into the mutable env store
	seedGenerates []string          // generateValue keys, minted + seeded once
	promptKeys    []string          // sync:false keys with no manifest value
	literals      map[string]string // plain manifest literals (spec.Env), which win over the store at runtime
}

// parseService maps one services[] entry onto a CreateRequest plus its
// classified env (serviceEnv).
// Structural validation (type, schedule, plan, private+domains) happens here.
func parseService(overrides blueprintParseOverrides, a bexService) (CreateRequest, serviceEnv, error) {
	if err := validateManifestServiceFields(a); err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	repo, branch := overrides.serviceSource(a)
	if a.BuildSource != "" {
		// The build source provides the source; the Blueprint's repo is not
		// this service's (ADR097 § Blueprints).
		repo, branch = "", ""
	}
	svcType, err := manifestType(a.Type, a.Runtime)
	if err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	if err := validateManifestIngressFields(a, svcType); err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	hosts := a.Domains
	if len(hosts) == 0 && a.Domain != "" {
		hosts = []string{a.Domain}
	}

	plan, maintenanceMode, err := manifestPlanAndMaintenance(a)
	if err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	replicas := a.NumInstances
	image := ""
	if a.Image != nil && a.Image.URL != "" {
		image = a.Image.URL
	}
	publish := a.StaticPublishPath
	runtime := a.Runtime
	if strings.EqualFold(runtime, "static") {
		runtime = "" // static is represented by the service type, not an App runtime
	}
	builder := extensionBuilder(a.XBex)
	if builder == buildBuildpack && strings.EqualFold(runtime, blueprintBuildpackRuntime) {
		runtime = "" // the schema's required runtime; buildpacks select the build
	}
	startCommand, autoDeploy, checksPass, err := manifestStartAndAutoDeploy(a)
	if err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	// Render: autoDeployTrigger "has no effect for services that deploy a
	// prebuilt Docker image" (blueprint-spec), so an image entry's value is
	// dropped and the service keeps its default, no Auto-Deploy (w8/405).
	if image != "" {
		autoDeploy, checksPass = nil, nil
	}
	healthCheckPath := a.HealthCheckPath
	if blueprintDropsHealthCheckPath(svcType) {
		healthCheckPath = ""
	}

	literal, se, err := classifyServiceEnv(overrides, a)
	if err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}
	allowList, err := manifestAllowEntries(a.IPAllowList, "service", a.Name)
	if err != nil {
		return CreateRequest{}, serviceEnv{}, err
	}

	return CreateRequest{
		Name:                    a.Name,
		Region:                  a.Region,
		Type:                    svcType,
		Schedule:                a.Schedule,
		Repo:                    repo,
		Image:                   image,
		Branch:                  branch,
		Builder:                 builder,
		Runtime:                 runtime,
		BuildCommand:            a.BuildCommand,
		StartCommand:            startCommand,
		RootDir:                 store.NormalizeRootDir(repoRootRelative(a.RootDir)),
		BuildFilter:             a.BuildFilter,
		DockerfilePath:          repoRootRelative(a.DockerfilePath),
		DockerContext:           repoRootRelative(a.DockerContext),
		Port:                    0,
		Replicas:                replicas,
		Plan:                    plan,
		HealthCheckPath:         healthCheckPath,
		Disk:                    blueprintDisk(a.Disk),
		Env:                     literal,
		Hosts:                   hosts,
		AutoDeploy:              autoDeploy,
		AutoDeployChecksPass:    checksPass,
		PreDeployCommand:        a.PreDeployCommand,
		InitialDeployHook:       commandText(a.InitialDeployHook),
		MaintenanceMode:         maintenanceMode,
		PublishPath:             publish,
		MaxShutdownDelaySeconds: a.MaxShutdownDelaySeconds,
		Autoscaling:             scalingToAutoscalingRequest(a.Scaling),
		IPAllowList:             allowList,
		SubdomainPolicy:         a.RenderSubdomainPolicy,
		Routes:                  a.Routes,
		Headers:                 a.Headers,
		blueprintBuildSource:    strings.TrimSpace(a.BuildSource),
		startIsDockerCommand:    a.DockerCommand != "",
		blueprintLiterals:       se.literals,
	}, se, nil
}

// blueprintDropsHealthCheckPath reports a type whose Blueprint healthCheckPath
// has no effect. Render's schema accepts the field on every server service, but
// "Private services only support default TCP checks" and a worker has no health
// check (render.com/docs/health-checks), so the parse drops a pserv's or a
// worker's path and a sync leaves the one stored before w8/406 alone. A cron
// job's or static site's schema has no such field.
func blueprintDropsHealthCheckPath(svcType string) bool {
	return svcType == appv1alpha1.TypePrivateService || svcType == appv1alpha1.TypeBackgroundWorker
}

// validateManifestServiceFields rejects a services[] entry with no name or
// with a manifest field bex does not accept (environmentId, secretFiles,
// builder, image.creds, maxShutdownDelaySeconds beside a disk), each with a
// manifest-shaped message.
func validateManifestServiceFields(a bexService) error {
	if a.Name == "" {
		return fmt.Errorf("%w: a service entry is missing its name", core.ErrBadRequest)
	}
	if a.EnvironmentID != "" {
		return fmt.Errorf("%w: service %q uses environmentId, which is a create-API field, not a Render Blueprint field; nest the service under projects[].environments[].services instead", core.ErrBadRequest, a.Name)
	}
	if len(a.SecretFiles) > 0 {
		return fmt.Errorf("%w: service %q uses secretFiles, which Render's Blueprint schema does not support; use createService secretFiles or the secret-files API", core.ErrBadRequest, a.Name)
	}
	if a.Builder != "" {
		return fmt.Errorf("%w: service %q uses retired Blueprint field builder; move it to x-bex.builder", core.ErrBadRequest, a.Name)
	}
	// Render's validator refuses the field beside a disk at any value, 30
	// included, at services[i].maxShutdownDelaySeconds (w6/m548 t001).
	if a.Disk != nil && a.MaxShutdownDelaySeconds != nil {
		return fmt.Errorf("%w: service %q: %s", core.ErrBadRequest, a.Name, diskShutdownDelayRefusal)
	}
	return nil
}

// validateManifestIngressFields rejects the fields tied to ingress on a
// services[] entry whose type cannot carry them. Only a web service is exposed;
// private/worker/cron/static have no ingress, so a manifest that lists domains
// for one is a mistake worth catching here with a manifest-shaped message.
// Scaling is not among them: Render's scaling fields apply to background
// workers too (render.com/docs/blueprint-spec, w4/m695).
func validateManifestIngressFields(a bexService, svcType string) error {
	hasIngress := appv1alpha1.TypePubliclyRoutable(svcType)
	if !hasIngress && (len(a.Domains) > 0 || a.Domain != "") {
		return fmt.Errorf("%w: %s has no ingress and cannot list domains", core.ErrBadRequest, a.Name)
	}
	if a.RenderSubdomainPolicy != "" && !hasIngress {
		return fmt.Errorf("%w: service %q renderSubdomainPolicy applies only to web services and static sites", core.ErrBadRequest, a.Name)
	}
	if len(a.IPAllowList) > 0 && !hasIngress {
		return fmt.Errorf("%w: service %q ipAllowList applies only to web services and static sites", core.ErrBadRequest, a.Name)
	}
	return nil
}

// manifestPlanAndMaintenance resolves one services[] entry's plan and optional
// maintenance-mode block (URI validated here).
func manifestPlanAndMaintenance(a bexService) (string, *MaintenanceModeView, error) {
	plan := a.Plan
	// Render Blueprints default a service carrying this paid-only field to a
	// paid starter plan when no plan is declared.
	if plan == "" && a.MaintenanceMode != nil {
		plan = "starter"
	}
	var maintenanceMode *MaintenanceModeView
	if a.MaintenanceMode != nil {
		maintenanceMode = &MaintenanceModeView{
			Enabled: a.MaintenanceMode.Enabled,
			URI:     a.MaintenanceMode.URI,
		}
		if _, err := parseMaintenanceURI(maintenanceMode.URI); err != nil {
			return "", nil, fmt.Errorf("%w: service %q maintenanceMode.uri: %v", core.ErrBadRequest, a.Name, err)
		}
	}
	return plan, maintenanceMode, nil
}

// manifestStartAndAutoDeploy resolves one services[] entry's effective start
// command and its auto-deploy setting (autoDeployTrigger wins over the
// deprecated autoDeploy bool). dockerCommand stands in for startCommand where
// the build runs a container command (w5/080). Elsewhere a create ignores it
// as inert, and a Blueprint refuses it as it does its other inert fields: on a
// buildpack build too, which declares runtime docker (w5/102). Beside
// buildSource the service declares no runtime: the link judges it against the
// build source's (buildSourceStartRule, w3/069).
func manifestStartAndAutoDeploy(a bexService) (string, *bool, *bool, error) {
	startCommand := a.StartCommand
	if a.DockerCommand != "" {
		if a.BuildSource == "" && !blueprintReadsDockerCommand(a.Runtime, extensionBuilder(a.XBex)) {
			return "", nil, nil, fmt.Errorf("%w: service %q dockerCommand requires a Dockerfile build or a prebuilt image; a native or buildpack build takes startCommand", core.ErrBadRequest, a.Name)
		}
		if startCommand != "" {
			return "", nil, nil, fmt.Errorf("%w: service %q cannot set both dockerCommand and startCommand", core.ErrBadRequest, a.Name)
		}
		startCommand = a.DockerCommand
	}

	// Render's Blueprint spec: "If you include both, autoDeployTrigger takes
	// precedence", unlike its API, which refuses both (errAutoDeployBoth).
	autoDeploy := a.AutoDeploy
	var checksPass *bool
	if a.AutoDeployTrigger != "" {
		var err error
		autoDeploy, checksPass, err = parseTrigger(a.AutoDeployTrigger)
		if err != nil {
			return "", nil, nil, fmt.Errorf("service %q: %w", a.Name, err)
		}
	}
	return startCommand, autoDeploy, checksPass, nil
}

// classifyServiceEnv classifies each env var of one services[] entry
// (all-or-nothing: a bad form rejects the whole apply). A keyless {fromGroup}
// links a whole group. Plain literals (sync unset/true) ride spec.Env and
// re-sync each apply. sync:false + generateValue seed the mutable env store
// once — never spec.Env — so a dashboard edit wins and a later sync neither
// overwrites nor re-mints. fromDatabase/fromService are resolved in pass 2 once
// every name is known.
func classifyServiceEnv(overrides blueprintParseOverrides, a bexService) ([]appv1alpha1.EnvVar, serviceEnv, error) {
	se := serviceEnv{seedLiterals: map[string]string{}, literals: map[string]string{}}
	literal := make([]appv1alpha1.EnvVar, 0, len(a.EnvVars))
	for i, e := range a.EnvVars {
		if e.FromGroup != "" {
			if err := validateGroupLink(e); err != nil {
				return nil, serviceEnv{}, atEnvEntry(i, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			}
			se.groupLinks = append(se.groupLinks, e.FromGroup)
			continue
		}
		if err := validateKeyedEnv(e); err != nil {
			return nil, serviceEnv{}, atEnvEntry(i, fmt.Errorf("%w: envVars[%q]: %v", core.ErrBadRequest, e.Key, err))
		}
		// A malformed key is refused here, before any seed or CR write. The
		// message carries the location the way every neighbouring Blueprint
		// parse error does — the validation surface renders the error string,
		// not a code.
		if !core.ValidEnvKey(e.Key) {
			return nil, serviceEnv{}, atEnvEntry(i, fmt.Errorf("%w: envVars[%q]: invalid environment variable name (%s)",
				core.ErrBadRequest, e.Key, core.EnvKeyRule))
		}
		// Render ignores manual entries on updates. Exclude them before
		// resolving seeds and sibling copies, including on new resources.
		// References and generateValue keep their existing precedence.
		manual := e.Sync != nil && !*e.Sync && !e.GenerateValue && e.FromDatabase == nil && e.FromService == nil
		if overrides.blueprintUpdate && manual {
			continue
		}
		// The value this entry stores: its literal, or the prompt answer a
		// sync:false key without one seeds.
		value := e.Value
		if manual && !e.hasValue() {
			value, _ = overrides.envVarValue(a.Name, e.Key)
		}
		if !core.ValidEnvValue(value) {
			return nil, serviceEnv{}, atEnvEntry(i, fmt.Errorf("%w: envVars[%q]: %s",
				core.ErrBadRequest, e.Key, core.EnvValueSentence(e.Key)))
		}
		// A sync:false key without an answer yet is checked when the prompt is
		// answered; only a value in hand is judged here.
		if value != "" {
			if err := core.CheckEnvValue(e.Key, value); err != nil {
				return nil, serviceEnv{}, atEnvEntry(i, fmt.Errorf("%w: envVars[%q]: %s", core.ErrBadRequest, e.Key, err))
			}
		}
		switch {
		case e.FromDatabase != nil, e.FromService != nil:
			se.refVars = append(se.refVars, envRef{bexEnvVar: e, index: i})
		case e.GenerateValue:
			se.seedGenerates = append(se.seedGenerates, e.Key)
		case manual:
			// A literal seeds immediately; an omitted value is a create-time prompt
			// that DeployRequest.EnvVarValues may seed exactly once.
			if e.hasValue() {
				se.seedLiterals[e.Key] = e.Value
			} else {
				se.promptKeys = append(se.promptKeys, e.Key)
				if value, ok := overrides.envVarValue(a.Name, e.Key); ok {
					se.seedLiterals[e.Key] = value
				}
			}
		default:
			literal = append(literal, appv1alpha1.EnvVar{Name: e.Key, Value: e.Value})
			se.literals[e.Key] = e.Value
		}
	}
	if len(literal) == 0 {
		literal = nil
	}
	if len(se.seedLiterals) == 0 {
		se.seedLiterals = nil
	}
	return literal, se, nil
}

// scalingToAutoscalingRequest converts a render.yaml scaling block into the
// SetAutoscalingRequest that specFromCreate passes to spec.autoscaling.
// nil scaling (absent block) returns nil (no autoscaling on the new service).
func scalingToAutoscalingRequest(s *bexScaling) *SetAutoscalingRequest {
	if s == nil {
		return nil
	}
	return &SetAutoscalingRequest{
		MinInstances:        s.MinInstances,
		MaxInstances:        s.MaxInstances,
		TargetCPUPercent:    s.TargetCPUPercent,
		TargetMemoryPercent: s.TargetMemoryPercent,
	}
}

func extensionBuilder(extension *bexExtension) string {
	if extension == nil {
		return ""
	}
	return extension.Builder
}

// The plans a Blueprint datastore entry without `plan` creates on, Render's
// Blueprint defaults on bex's catalog: Postgres basic-256mb, Key Value 256mb
// (starter). A plan-less service's default is resolveTierForType's.
const (
	blueprintDatabaseDefaultPlan = "basic-256mb"
	blueprintKeyValueDefaultPlan = "starter"
)

// parseDatabase maps one databases[] entry onto a DatabaseSpec. Any name but an
// empty one is taken (core.CheckTypedName); plan and ipAllowList are validated
// against the bex catalog.
func parseDatabase(d bexDatabase) (parsedDatabase, error) {
	if d.Name == "" {
		return parsedDatabase{}, fmt.Errorf("%w: a database entry is missing its name", core.ErrBadRequest)
	}
	if d.EnvironmentID != "" {
		return parsedDatabase{}, fmt.Errorf("%w: database %q uses environmentId, which is a create-API field, not a Render Blueprint field; nest the database under projects[].environments[].databases instead", core.ErrBadRequest, d.Name)
	}
	if d.DatabaseName != "" {
		if err := postgres.ValidateDatabaseIdentifier("databaseName", d.DatabaseName); err != nil {
			return parsedDatabase{}, fmt.Errorf("database %q: %w", d.Name, err)
		}
	}
	if d.User != "" {
		if err := postgres.ValidateRoleIdentifier("user", d.User); err != nil {
			return parsedDatabase{}, fmt.Errorf("database %q: %w", d.Name, err)
		}
	}
	plan := d.Plan
	// Render's current Blueprint default is a paid basic-256mb instance. This
	// is intentionally a create default; a presence-aware sync leaves an
	// existing database plan unchanged when plan is omitted.
	if plan == "" {
		plan = blueprintDatabaseDefaultPlan
	}
	plan = tiers.Postgres.CanonicalID(plan)
	tier, ok := tiers.Postgres.ByID(plan)
	if !ok {
		return parsedDatabase{}, fmt.Errorf("%w: database %q plan %q is not available on bex; choose one of %s", core.ErrBadRequest, d.Name, plan, strings.Join(tiers.Postgres.IDs(), "|"))
	}
	allow, err := parseBlueprintIPAllowList("database", d.Name, d.IPAllowList)
	if err != nil {
		return parsedDatabase{}, err
	}
	// Render: an omitted Blueprint ipAllowList "allows all IPs for a new
	// database (all connections require valid credentials)"; an explicit []
	// blocks external connections. Same dual-stack default as REST create
	// (w8/157). A sync that omits the field preserves the saved list.
	if d.IPAllowList == nil {
		allow = core.AllowListToSpec(core.UnrestrictedAllowList())
	}
	for _, r := range d.ReadReplicas {
		if r.Name == "" {
			return parsedDatabase{}, fmt.Errorf("%w: database %q has a readReplica without a name", core.ErrBadRequest, d.Name)
		}
	}
	ha := d.HighAvailability != nil && d.HighAvailability.Enabled
	// Judge a declared plan only: a sync that omits plan keeps the live plan,
	// so the create default cannot judge an update — enabling HA on a capable
	// kept plan must not be refused in the default's name. Creates judge the
	// default at their own admission (CheckNewDatabase); updates judge the
	// kept plan in ApplyBlueprintDatabaseSpec.
	if ha && d.Plan != "" {
		if err := postgres.CheckHighAvailabilityPlan(plan); err != nil {
			return parsedDatabase{}, fmt.Errorf("%w: database %q highAvailability: %s", core.ErrBadRequest, d.Name, err.Error())
		}
	}
	if d.ConnectionPool != "" && d.ConnectionPool != "none" && d.ConnectionPool != "pgbouncer" {
		return parsedDatabase{}, fmt.Errorf("%w: database %q connectionPool must be pgbouncer or none", core.ErrBadRequest, d.Name)
	}
	diskAutoscaling := d.StorageAutoscalingEnabled != nil && *d.StorageAutoscalingEnabled
	// Render: "For a new database, Render sets the disk size based on plan",
	// and "For an existing database, Render retains the current disk size"
	// (blueprint-spec § diskSizeGB). Like the plan's, this is a create default:
	// ApplyBlueprintDatabaseSpec reads the size only from an entry that
	// declares one, so a sync never grows a database to it (w3-routine/294).
	storageGB := cmp.Or(d.DiskSizeGB, tier.BlueprintStorageGB)
	spec := appv1alpha1.DatabaseSpec{
		Name:             d.Name,
		DatabaseName:     d.DatabaseName,
		DatabaseUser:     d.User,
		Plan:             plan,
		Version:          d.PostgresMajorVersion,
		StorageGB:        storageGB,
		DiskAutoscaling:  diskAutoscaling,
		Pooler:           d.ConnectionPool == "pgbouncer",
		Public:           len(allow) > 0,
		IPAllowList:      allow,
		ReadReplicas:     d.ReadReplicas,
		HighAvailability: ha,
	}
	return parsedDatabase{name: d.Name, region: d.Region, spec: spec}, nil
}

func parseKeyValue(k bexService) (parsedKeyValue, error) {
	if k.Name == "" {
		return parsedKeyValue{}, fmt.Errorf("%w: a key-value service entry is missing its name", core.ErrBadRequest)
	}
	if k.EnvironmentID != "" {
		return parsedKeyValue{}, fmt.Errorf("%w: key-value %q uses environmentId, which is a create-API field, not a Render Blueprint field; nest it under projects[].environments[].services instead", core.ErrBadRequest, k.Name)
	}
	if len(k.SecretFiles) > 0 {
		return parsedKeyValue{}, fmt.Errorf("%w: key-value %q uses secretFiles, which Render's Blueprint schema does not support", core.ErrBadRequest, k.Name)
	}
	// Render's Key Value size IDs (256mb, 1g) name bex's starter/standard
	// rungs exactly; the direct API already accepts them (w8/011), and the
	// re-pinned Blueprint schema now spells new-instance plans this way.
	// "Render uses 256mb for a new Key Value instance" when plan is omitted
	// (blueprint-spec § plan, read 2026-11-16; w33/m436), so a plan-less entry
	// creates on starter rather than the CRD's free default. Like
	// parseDatabase's, this is a create default: the presence-aware sync
	// (ApplyBlueprintKeyValueSpec) leaves an existing store's plan unchanged.
	if k.Plan == "" {
		k.Plan = blueprintKeyValueDefaultPlan
	}
	k.Plan = tiers.Valkey.CanonicalID(k.Plan)
	if _, ok := tiers.Valkey.ByID(k.Plan); !ok {
		return parsedKeyValue{}, fmt.Errorf("%w: key-value %q plan %q is not a bex Key Value plan (one of %s)", core.ErrBadRequest, k.Name, k.Plan, strings.Join(tiers.Valkey.SelectableIDs(), "|"))
	}
	allow, err := parseBlueprintIPAllowList("key-value", k.Name, k.IPAllowList)
	if err != nil {
		return parsedKeyValue{}, err
	}
	if allow == nil {
		// A KeyValue spec carries a non-nil empty list for zero entries — the
		// shape blueprintKeyValueSpecChanged's DeepEqual idempotency compares
		// against, unlike parseDatabase's nil.
		allow = []appv1alpha1.IPAllowEntry{}
	}
	validMaxmemory := map[string]bool{
		"noeviction": true, "allkeys-lru": true, "allkeys-lfu": true,
		"volatile-lru": true, "volatile-lfu": true, "allkeys-random": true,
		"volatile-random": true, "volatile-ttl": true,
	}
	if k.MaxmemoryPolicy != "" && !validMaxmemory[k.MaxmemoryPolicy] {
		return parsedKeyValue{}, fmt.Errorf("%w: key-value %q maxmemoryPolicy %q is invalid", core.ErrBadRequest, k.Name, k.MaxmemoryPolicy)
	}
	if k.PersistenceMode != "" && k.PersistenceMode != "journal-snapshot" && k.PersistenceMode != "snapshot" && k.PersistenceMode != "off" {
		return parsedKeyValue{}, fmt.Errorf("%w: key-value %q persistenceMode %q is invalid", core.ErrBadRequest, k.Name, k.PersistenceMode)
	}
	return parsedKeyValue{name: k.Name, region: k.Region, spec: appv1alpha1.KeyValueSpec{
		Name:            k.Name,
		Plan:            k.Plan,
		Public:          len(allow) > 0,
		IPAllowList:     allow,
		MaxmemoryPolicy: k.MaxmemoryPolicy,
		PersistenceMode: k.PersistenceMode,
	}}, nil
}

// parseBlueprintIPAllowList validates one databases[]/key-value ipAllowList
// entry list and projects it onto the CR entry type; label ("database" or
// "key-value") keys the per-entry error wording. Zero entries yield nil — the
// parseKeyValue call site restores its non-nil empty slice.
func parseBlueprintIPAllowList(label, name string, entries []bexIPEntry) ([]appv1alpha1.IPAllowEntry, error) {
	allow, err := manifestAllowEntries(entries, label, name)
	if err != nil {
		return nil, err
	}
	return core.AllowListToSpec(allow), nil
}

// validateGroupLink checks a keyless {fromGroup: <name>} entry: it links a whole
// group and carries no other field. Its target's existence is pre-flighted in
// deployStack (declared in-file OR pre-existing in the workspace).
func validateGroupLink(e bexEnvVar) error {
	if e.Key != "" || e.hasValue() || e.GenerateValue || e.Sync != nil || e.FromDatabase != nil || e.FromService != nil {
		return fmt.Errorf("fromGroup %q must be the only field on its envVars entry (it links the whole group)", e.FromGroup)
	}
	return nil
}

// validateKeyedEnv validates one keyed env var (every form but the keyless
// fromGroup). It enforces Render's field rules: a key is required; value +
// generateValue is a contradiction; generateValue can't combine with a reference;
// a fromService takes EITHER a property (host/port/hostport) OR an envVarKey, not
// both; a fromDatabase property must map onto the CNPG Secret vocabulary.
func validateKeyedEnv(e bexEnvVar) error {
	if e.Key == "" {
		return fmt.Errorf("an envVars entry is missing its key")
	}
	if e.GenerateValue {
		if e.hasValue() {
			return fmt.Errorf("sets both value and generateValue — pick one")
		}
		if e.FromDatabase != nil || e.FromService != nil {
			return fmt.Errorf("generateValue cannot be combined with fromDatabase/fromService")
		}
	}
	if e.FromService != nil {
		ref := e.FromService
		switch {
		// Key Value first: it resolves a connection property, never a copied
		// variable, so an envVarKey there became an empty Secret key (w8/098).
		case isKeyValueType(ref.Type):
			if ref.EnvVarKey != "" {
				return fmt.Errorf("fromService keyvalue takes a property (%s), not envVarKey", kvManifestProperties)
			}
			if ref.Property == "" {
				return fmt.Errorf("fromService keyvalue needs a property (%s)", kvManifestProperties)
			}
			if _, ok := kvPropertyKey[ref.Property]; !ok {
				return fmt.Errorf("fromService keyvalue property %q is not supported (want %s)", ref.Property, kvManifestProperties)
			}
		case ref.EnvVarKey != "":
			if ref.Property != "" {
				return fmt.Errorf("fromService sets both envVarKey and property — pick one")
			}
		case ref.Property == "":
			return fmt.Errorf("fromService needs a property (host, port, hostport) or an envVarKey")
		case !serviceRefProperty[ref.Property]:
			return fmt.Errorf("fromService property %q is not supported (want host, port, or hostport)", ref.Property)
		}
	}
	if e.FromDatabase != nil {
		if _, ok := dbPropertyKey[e.FromDatabase.Property]; !ok {
			return fmt.Errorf("fromDatabase property %q is not supported (want connectionString, host, port, user, password, or database)", e.FromDatabase.Property)
		}
	}
	return nil
}

// resolveDatabaseRef turns a validated fromDatabase entry into a Secret ref
// after applyDatabase has resolved the display name to an immutable resource id.
// Credentials remain indirect so rotation never writes plaintext into an App.
//
// The Secret is the database's current default credential, so a Blueprint
// sync after a credential rotation re-points the service at the new default,
// as Render's "update their value on the next Blueprint sync" (w5/m265). A
// property no credential changes (host, port, database) reads CNPG's Secret,
// so a rotation re-points only the variables whose value it changes.
func resolveDatabaseRef(e bexEnvVar, dbRefs map[string]databaseRef) (appv1alpha1.EnvVar, error) {
	ref := e.FromDatabase
	if ref == nil {
		return appv1alpha1.EnvVar{}, fmt.Errorf("not a database reference")
	}
	db := dbRefs[ref.Name]
	if db.id == "" {
		return appv1alpha1.EnvVar{}, fmt.Errorf("fromDatabase references unresolved database %q", ref.Name)
	}
	secretName := db.secret
	switch ref.Property {
	case dbPropertyConnectionPoolString:
		secretName = appv1alpha1.PoolerConnectionSecretName(db.id, db.secret)
	case dbPropertyHost, dbPropertyPort, dbPropertyDatabase:
		secretName = appv1alpha1.ApplicationSecretName(db.id)
	}
	return appv1alpha1.EnvVar{
		Name: e.Key,
		ValueFrom: &appv1alpha1.EnvVarSource{
			SecretKeyRef: &appv1alpha1.SecretKeySelector{
				Name: secretName,
				Key:  dbPropertyKey[ref.Property],
			},
		},
	}, nil
}

// resolveKeyValueRef turns a validated fromService (type:keyvalue/redis) entry
// into a SecretKeyRef pointing at the key-value credentials Secret. kvCRNames
// maps display name → CR name; the operator names the Secret after the CR
// (kv.Status.SecretName = kv.Name, docs/ADR021-keyvalue-management.md).
func resolveKeyValueRef(e bexEnvVar, kvCRNames map[string]string) (appv1alpha1.EnvVar, error) {
	ref := e.FromService
	if ref == nil {
		return appv1alpha1.EnvVar{}, fmt.Errorf("not a keyvalue reference")
	}
	crName := kvCRNames[ref.Name]
	if crName == "" {
		return appv1alpha1.EnvVar{}, fmt.Errorf("fromService references unresolved key value %q", ref.Name)
	}
	key, ok := kvPropertyKey[ref.Property]
	if !ok || key == "" {
		return appv1alpha1.EnvVar{}, fmt.Errorf("fromService keyvalue %q needs a supported property, not %q", ref.Name, ref.Property)
	}
	return appv1alpha1.EnvVar{
		Name: e.Key,
		ValueFrom: &appv1alpha1.EnvVarSource{
			SecretKeyRef: &appv1alpha1.SecretKeySelector{
				Name: crName,
				Key:  key,
			},
		},
	}, nil
}

// manifestType maps a render.yaml-style service type (+ optional runtime) to the
// App serviceType. Empty/web => web_service; private and Render's "pserv" =>
// private_service; worker => background_worker; cron => cron_job. A web service
// with runtime "static" => static_site (render.yaml models static sites as
// type:web+runtime:static). An unknown type is rejected with a clear message.
func manifestType(t, runtime string) (string, error) {
	switch t {
	case "", "web", "web_service":
		if strings.EqualFold(runtime, "static") {
			return appv1alpha1.TypeStaticSite, nil
		}
		return appv1alpha1.TypeWebService, nil
	case "private", "pserv", "private_service":
		return appv1alpha1.TypePrivateService, nil
	case "worker", "background_worker":
		return appv1alpha1.TypeBackgroundWorker, nil
	case "cron", "cron_job":
		return appv1alpha1.TypeCronJob, nil
	case "static", "static_site":
		return appv1alpha1.TypeStaticSite, nil
	default:
		return "", fmt.Errorf("%w: unknown service type %q (want web, pserv, worker, or cron)", core.ErrBadRequest, t)
	}
}

// applyStackService is the stack path's idempotent service upsert: create when
// absent, else re-apply the request's owned fields and — unlike the
// interactive Create path — only bump restartedAt (and open a deploy record)
// when something actually changed. An unchanged re-apply is a true no-op: zero
// spec diff, zero new deploy records, no clone-token churn (w1/m24 DoD). A
// compiled Blueprint service retains source-field presence (fields), so an
// omitted field can preserve an existing value (except buildFilter, whose
// documented omission semantics clear it).
//
// appsByName is the workspace's Apps keyed by resource name
// (workspaceSnapshot.services), the resolution the plan used, so the service
// it updates is the one the plan named, never another workspace's (w5/m133).
// carriers is the workspace's build-source carriers
// (workspaceSnapshot.carriers): the stop-mark assessment's siblings beside
// services, since the sweeper marks carriers too. It returns the App it wrote,
// which the stack's next by-name verbs address through stackServiceTarget.
func (s *Service) applyStackService(ctx context.Context, req CreateRequest, fields map[string]BlueprintField, appsByName map[string]*appv1alpha1.App, carriers []*appv1alpha1.App) (AppView, *appv1alpha1.App, error) {
	if err := s.claimBlueprintResourceName(ctx, store.BlueprintClaimService, req.Name); err != nil {
		return AppView{}, nil, err
	}
	desired, err := specFromCreate(withCurrentSettings(req, appsByName[req.Name]))
	if err != nil {
		return AppView{}, nil, err
	}
	existing, err := s.currentStackService(ctx, appsByName[req.Name])
	if err != nil {
		return AppView{}, nil, err
	}
	if existing != nil && req.BuildSourceID != "" {
		if desired.BuildSource, err = s.blueprintServiceLink(ctx, req, fields, existing); err != nil {
			return AppView{}, nil, err
		}
	}
	if err := s.checkBlueprintServicePlanGates(ctx, desired, existing, fields); err != nil {
		return AppView{}, nil, err
	}
	if existing == nil {
		// A service born into a stopped month carries the stop from birth,
		// assessed here from the apply's shared listing so the write adds no
		// read per created service. The siblings are services and carriers
		// alike: the sweeper marks carriers too, and a carrier can be the
		// only marked App.
		if req.buildMinutesStop == nil {
			siblings := make([]*appv1alpha1.App, 0, len(appsByName)+len(carriers))
			for _, sib := range appsByName {
				siblings = append(siblings, sib)
			}
			siblings = append(siblings, carriers...)
			stop := inheritedBuildMinutesStop(siblings, appv1alpha1.BuildMinutesMonth(s.Now()))
			req.buildMinutesStop = &stop
		}
		return s.createFromStack(ctx, req, desired)
	}
	var v AppView
	if autoscalingOn(desired.Autoscaling) {
		tenantID := existing.Labels[core.LabelTenant]
		err = core.WithTenantAdvisoryLock(ctx, s.Workspace, tenantID, func(ctx context.Context) error {
			if err := core.RereadApp(ctx, s.Client, existing); err != nil {
				return err
			}
			if existing.Labels[core.LabelTenant] != tenantID {
				return core.ErrServiceReplaced
			}
			if err := s.requireAutoscalingPlan(ctx, tenantID, desired.Autoscaling, existing, "scaling"); err != nil {
				return err
			}
			var err error
			v, err = s.updateStackService(ctx, req, fields, desired, existing)
			return err
		})
	} else {
		v, err = s.updateStackService(ctx, req, fields, desired, existing)
	}
	if err == nil {
		// Out of the lock above, since this may wait. Also when the sync changed
		// nothing: the one before may have moved the service and failed here.
		err = core.SettleEnvironmentMember(ctx, s.Environments, existing, existing.Spec.EnvironmentIPAllowList)
	}
	return v, existing, err
}

// resolveBlueprintBranch gives a Git entry with no branch of its own, an
// independent repo's omitted branch that serviceSource leaves empty, that
// repository's default, as Render's Blueprint spec does (w8/m80). It runs
// before the plan's first write, so the App, the canonical row, the first
// deploy's commit and the build ref all read the resolved branch; a lookup
// failure refuses the service, as a direct create's does (w8/m76).
func (s *Service) resolveBlueprintBranch(ctx context.Context, tenantID string, req CreateRequest, spec *appv1alpha1.AppSpec) error {
	if req.Branch != "" || spec.Repo == "" || s.GitHub == nil {
		return nil
	}
	// One validation or preview asks once per repository, however many of
	// its services build it.
	reported, err := core.Memoized(ctx, "repoDefaultBranch:"+tenantID+"\x00"+core.CanonicalRepo(spec.Repo), func() (string, error) {
		branch, _, err := s.GitHub.ValidateRepo(ctx, tenantID, spec.Repo)
		return branch, err
	})
	if err != nil {
		return err
	}
	return useRepositoryDefaultBranch(spec, reported)
}

// resolveBlueprintSwitchBranch is resolveBlueprintBranch for an existing
// service: only an update that moves it to another repository builds the
// entry's branch (applyBlueprintRepo), so only that asks GitHub. A re-sync on
// the same repository keeps the service's branch and reads nothing.
func (s *Service) resolveBlueprintSwitchBranch(ctx context.Context, req CreateRequest, fields map[string]BlueprintField, current *appv1alpha1.App, want *appv1alpha1.AppSpec) error {
	if req.Branch != "" || s.GitHub == nil || !blueprintRepoSwitch(current.Spec, *want) {
		return nil
	}
	probe := *current.Spec.DeepCopy()
	if _, err := applyBlueprintServiceSpec(&probe, *want, fields); err != nil || !blueprintRepoSwitch(current.Spec, probe) {
		return nil // the apply reports a refusal itself
	}
	return s.resolveBlueprintBranch(ctx, s.AppWorkspace(ctx, current), req, want)
}

func changesBlueprintDomains(fields map[string]BlueprintField) bool {
	_, setsPolicy := fields["renderSubdomainPolicy"]
	return setsPolicy || declaresBlueprintDomains(fields)
}

func declaresBlueprintDomains(fields map[string]BlueprintField) bool {
	_, setsDomains := fields["domains"]
	_, setsDomain := fields["domain"]
	return fields == nil || setsDomains || setsDomain
}

// dropStoreHeldEnv leaves out of want.Env each declared plain literal the
// service already runs with from its env store (w8-routine/439). A variable
// set through the dashboard, CLI, API or MCP lives in the store, while a sync
// writes the file's literals to spec.Env, so an existing service the file
// described exactly planned an envVars update, and approving it rebuilt and
// redeployed the service with the values it had. A literal spec.Env carries is
// left to the merge, which compares it there and wins at runtime, as before.
//
// The plan's probe and the sync's apply both call it, so the plan names what
// the sync writes; the sync still records the name as declared
// (stampBlueprintEnv), so it reads as the Blueprint's wherever its value lives.
// When the store cannot say for this caller (EnvStoreHeld unwired, no store, a
// caller who may not read the values), every literal stays a change, as before.
// When it reads the store it returns the effective names for the planner.
func (s *Service) dropStoreHeldEnv(ctx context.Context, current *appv1alpha1.App, want *appv1alpha1.AppSpec, literals map[string]string, fields map[string]BlueprintField) (map[string]bool, error) {
	if _, declared := fields["envVars"]; s == nil || s.EnvStoreHeld == nil || current == nil || !declared {
		return nil, nil
	}
	candidates := map[string]string{}
	for _, item := range want.Env {
		if value, literal := literals[item.Name]; literal && item.ValueFrom == nil && item.Value == value &&
			!slices.ContainsFunc(current.Spec.Env, func(live appv1alpha1.EnvVar) bool { return live.Name == item.Name }) {
			candidates[item.Name] = value
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	verbCtx, ref := stackServiceTarget(ctx, current)
	if core.IsBuildSource(current) {
		verbCtx = core.WithBuildSources(verbCtx)
	}
	held, names, err := s.EnvStoreHeld(verbCtx, ref, candidates)
	switch {
	case errors.Is(err, core.ErrForbidden), errors.Is(err, core.ErrSecretsUnavailable):
		return nil, nil
	case err != nil:
		return nil, err
	}
	if len(held) == 0 {
		return names, nil
	}
	// A clone: want.Env can share its array with the request's Env, whose
	// names the sync still records as declared.
	want.Env = slices.DeleteFunc(slices.Clone(want.Env), func(item appv1alpha1.EnvVar) bool {
		return held[item.Name] && item.ValueFrom == nil
	})
	return names, nil
}

// updateStackService re-applies a stack service to its existing App.
func (s *Service) updateStackService(ctx context.Context, req CreateRequest, fields map[string]BlueprintField, desired appv1alpha1.AppSpec, existing *appv1alpha1.App) (AppView, error) {
	if !changesBlueprintDomains(fields) {
		return s.updateStackServiceIntent(ctx, req, fields, desired, existing, false)
	}
	var view AppView
	err := s.withServingDomainLock(ctx, existing, func(ctx context.Context, fresh *appv1alpha1.App) error {
		var err error
		view, err = s.updateStackServiceIntent(ctx, req, fields, desired, fresh, true)
		return err
	})
	return view, err
}

func (s *Service) updateStackServiceIntent(ctx context.Context, req CreateRequest, fields map[string]BlueprintField, desired appv1alpha1.AppSpec, existing *appv1alpha1.App, checkDomains bool) (AppView, error) {
	// Per update, not per stack: a protection answer must not outlive a move
	// this apply makes. The host index is the apply's (withHostClaimScope).
	ctx = core.WithRequestMemo(ctx)
	if err := refuseServiceTypeChange(existing.Spec.Type, desired.Type); err != nil {
		return AppView{}, blueprintResourceError{kind: BlueprintResourceService, name: req.Name, err: err}
	}
	if err := s.resolveBlueprintSwitchBranch(ctx, req, fields, existing, &desired); err != nil {
		return AppView{}, err
	}
	if _, err := s.dropStoreHeldEnv(ctx, existing, &desired, req.blueprintLiterals, fields); err != nil {
		return AppView{}, err
	}
	markHookRan, initialHookChanged := initialDeployHookState(req, existing, &desired)
	final := existing.DeepCopy()
	specChanged, err := applyBlueprintServiceSpec(&final.Spec, desired, fields)
	if err != nil {
		return AppView{}, blueprintServiceResourceError(BlueprintResourceIR{Kind: BlueprintResourceService, Name: req.Name}, err)
	}
	if final.Spec.AutoDeploy != existing.Spec.AutoDeploy || final.Spec.AutoDeployTrigger != existing.Spec.AutoDeployTrigger {
		// A Blueprint that changes auto-deploy by hand ends a rollback's switch-off.
		core.SetAutoDeployDisabledReason(final, "")
	}
	s.pruneUnpairableSiblings(&final.Spec, s.ownPlatformHost(existing))
	// Keep the current container binding until the copy writer has projected
	// its replacement. The copy writer removes the binding in that patch.
	if fields == nil && len(req.storeEnvKeys) != 0 {
		retained := slices.DeleteFunc(slices.Clone(existing.Spec.Env), func(entry appv1alpha1.EnvVar) bool {
			return !slices.Contains(req.storeEnvKeys, entry.Name)
		})
		final.Spec.Env = mergeBlueprintEnv(retained, final.Spec.Env)
		specChanged = !reflect.DeepEqual(existing.Spec, final.Spec)
	}
	domainsChanged := !sameSpecDomains(existing.Spec, final.Spec)
	domainsDeclared := declaresBlueprintDomains(fields)
	// A pending declaration is intentionally absent from serving spec. Compare
	// the Blueprint's declaration set to durable claims before deciding a repeat
	// sync changed anything; otherwise every re-apply would spuriously require a
	// protected-environment confirmation and open a deploy. Also reconcile when
	// domains is explicitly declared (e.g. clearing pending claims with domains: []).
	var domainClaims []store.Domain
	if domainsChanged || domainsDeclared || (checkDomains && final.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled) {
		if claims, appID, ok := s.managedDomainClaims(existing); ok {
			rows, claimErr := claims.ListDomainClaims(ctx, appID)
			if claimErr != nil {
				return AppView{}, claimErr
			}
			declarations := s.claimDeclarations(final)
			if (!domainsChanged && !domainsDeclared) || sameDomainDeclarations(rows, declarations) {
				applyVerifiedDomainClaims(&final.Spec, rows)
				domainsChanged = false
				specChanged = !reflect.DeepEqual(existing.Spec, final.Spec)
			} else {
				domainsChanged = true
			}
			domainClaims = rows
		}
	}
	if checkDomains {
		var err error
		if domainsChanged {
			err = s.checkDeclaredServingDomain(final)
		} else {
			err = s.checkServingDomain(ctx, final)
		}
		if err != nil {
			return AppView{}, err
		}
	}
	if err := s.checkStackMaintenanceMode(ctx, existing, final); err != nil {
		return AppView{}, err
	}
	assignment, environmentChanged, err := s.stackEnvironmentChange(ctx, req, existing)
	if err != nil {
		return AppView{}, err
	}
	// Idempotent update: short-circuit when both create-owned spec and explicit
	// Blueprint grouping already match and no ran-once annotation needs writing.
	if !specChanged && !domainsChanged && !environmentChanged && !markHookRan && !initialHookChanged {
		return s.view(existing), nil
	}
	// The plan ran these on the spec it previewed, before the apply's first
	// write (w22/m1210); they run again here, on the App as it is now.
	envChanged := !reflect.DeepEqual(existing.Spec.Env, final.Spec.Env) || len(req.storeEnvKeys) > 0
	if err := s.requireUnprotectedStackChange(ctx, existing, final, envChanged); err != nil {
		return AppView{}, err
	}
	return s.patchChangedStackService(ctx, req, existing, final, stackChanges{
		specChanged:        specChanged,
		environmentChanged: environmentChanged,
		markHookRan:        markHookRan,
		initialHookChanged: initialHookChanged,
		assignment:         assignment,
		domainsChanged:     domainsChanged,
		keepsDiskSize:      blueprintOmitsDiskSize(fields),
		domainClaims:       domainClaims,
	})
}

// checkStackMaintenanceMode judges the maintenance page final keeps or
// declares, as a create judges a declared one: a page on a host the update
// gives the service itself, or another service, is refused. A service already
// on Free keeps a page URL it stored before the rule; a paid service the sync
// moves to Free does not (w5/m931). The plan runs it on the spec it previews,
// so a kept page a sync refuses is refused before the sync's first write
// (w22/m1210).
func (s *Service) checkStackMaintenanceMode(ctx context.Context, existing, final *appv1alpha1.App) error {
	if final.Spec.MaintenanceMode == nil {
		return nil
	}
	nextMode := maintenanceModeView(final.Spec.MaintenanceMode)
	if !nextMode.Enabled && !core.PaidPlan(existing.Spec.Tier) &&
		maintenanceModeView(existing.Spec.MaintenanceMode) == nextMode {
		return nil
	}
	return s.validateMaintenanceMode(ctx, final, nextMode)
}

// requireUnprotectedStackChange is Render's protected-environment Admin rule
// for an update of an existing service: its environment variables, its
// maintenance toggle and its inbound IP rules are an Admin's to change
// (w31/220). Automated push auto-sync workers marked with
// core.WithBlueprintSync keep Render's render.yaml exception
// (docs/ADR032-environments.md). The plan runs it before the apply's first
// write and the apply again before its own (w22/m1210).
func (s *Service) requireUnprotectedStackChange(ctx context.Context, existing, final *appv1alpha1.App, envChanged bool) error {
	if core.BlueprintSync(ctx) {
		return nil
	}
	if envChanged {
		if err := s.requireUnprotected(ctx, existing, core.VerbEnvironmentVariables); err != nil {
			return err
		}
	}
	if maintenanceModeView(existing.Spec.MaintenanceMode).Enabled != maintenanceModeView(final.Spec.MaintenanceMode).Enabled {
		if err := s.requireUnprotected(ctx, existing, core.VerbToggleMaintenanceMode); err != nil {
			return err
		}
	}
	if !slices.Equal(existing.Spec.EffectiveIPAllowListEntries(), final.Spec.EffectiveIPAllowListEntries()) {
		return s.requireUnprotected(ctx, existing, core.VerbChangeAccessControl)
	}
	return nil
}

// checkStackRegistryCredential is the registry credential check a changed
// service's redeploy runs as it materializes its pull Secret
// (patchChangedStackService), read-only: an image change that keeps a
// credential for another registry host is refused before the apply's first
// write (w22/m1210). A suspended service's change deploys nothing, and a
// maintenance-only change deploys nothing either.
func (s *Service) checkStackRegistryCredential(ctx context.Context, existing, final *appv1alpha1.App) error {
	if final.Spec.RegistryCredentialID == nil || existing.Spec.Suspended || serviceSpecChangedOnlyByMaintenance(existing.Spec, final.Spec) {
		return nil
	}
	return s.validateExternalRegistryCredential(ctx, final)
}

// currentStackService reads listed, a declared service's App, afresh: services
// holds a shared listing, and the apply patches what it reads. nil means the
// stack creates the service, as when it was deleted since the listing.
func (s *Service) currentStackService(ctx context.Context, listed *appv1alpha1.App) (*appv1alpha1.App, error) {
	if listed == nil {
		return nil, nil
	}
	var app appv1alpha1.App
	if err := s.Client.Get(ctx, client.ObjectKeyFromObject(listed), &app); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	return &app, nil
}

// createFromStack is the stack upsert's create-when-absent half: planStackApp's
// plan, then the interactive create's write tail — the store row and first
// deploy record when the store is on, a clone secret for a private repo, and
// the CR — so the stack path creates services identically to the interactive
// create (w1/m24). A label another service is shown as leaves the resource name
// showing, never a half-applied sync.
func (s *Service) createFromStack(ctx context.Context, req CreateRequest, desired appv1alpha1.AppSpec) (AppView, *appv1alpha1.App, error) {
	v, app, err := s.createStackApp(ctx, req, *desired.DeepCopy())
	if req.label != "" && refusesServiceName(err, req.label) {
		log.Printf("blueprint: service %s keeps its resource name as its label: %v", req.Name, err)
		req.label, desired.DisplayName = "", ""
		return s.createStackApp(ctx, req, desired)
	}
	return v, app, err
}

// createStackApp is one attempt of createFromStack, refused when req.label is
// taken.
func (s *Service) createStackApp(ctx context.Context, req CreateRequest, desired appv1alpha1.AppSpec) (AppView, *appv1alpha1.App, error) {
	// Per create, as an interactive create's: the host index is the apply's
	// (withHostClaimScope).
	ctx = core.WithRequestMemo(ctx)
	plan, err := s.planStackApp(ctx, req, desired)
	if err != nil {
		return AppView{}, nil, err
	}
	v, err := s.materializeNewApp(ctx, req, plan.app, plan.tenantID, plan.environment, plan.seed)
	if err == nil {
		recordHostClaims(ctx, plan.app)
	}
	return v, plan.app, err
}

// createdServicesSeedEnv is the env-store content each service the apply
// creates gets with its first write, as a direct create's env does (w8/296):
// its sync:false literals, its freshly minted generateValue keys, and its
// copies of a sibling's such values or of what a source runs with (live). A
// seed or a copy written after the first write would open a second deploy that
// supersedes the first. A service that exists is left to the seed-once pass. A
// copy of a key this apply adds to an existing sibling has no value yet: the
// create takes it when its turn comes (takeAddedCopies). Without the create
// seeder nothing is written at create.
func (s *Service) createdServicesSeedEnv(ctx context.Context, st parsedStack, appsByName map[string]*appv1alpha1.App, groupIDs map[string]string) (map[string]map[string]string, error) {
	if s.CreateSecrets == nil {
		return nil, nil
	}
	services := st.services
	env := map[string]map[string]string{}
	for _, svc := range services {
		if appsByName[svc.req.Name] != nil || !svc.seeded() {
			continue
		}
		seeds, err := svc.mintSeeds()
		if err != nil {
			return nil, err
		}
		env[svc.req.Name] = seeds.Values()
	}
	// A copy's source key is a generateValue or sync:false key, never another
	// copy, so the order of this pass does not matter.
	for _, svc := range services {
		if appsByName[svc.req.Name] != nil {
			continue
		}
		// A live copy's sources all exist now (liveCopyValues).
		live, err := s.liveCopyValues(ctx, st, svc.req.Name, svc.generatedCopies, appsByName, groupIDs)
		if err != nil {
			return nil, err
		}
		for key, value := range live {
			if env[svc.req.Name] == nil {
				env[svc.req.Name] = map[string]string{}
			}
			env[svc.req.Name][key] = value
		}
		for _, c := range svc.generatedCopies {
			if c.live {
				continue
			}
			value, ok := env[c.source][c.sourceKey]
			if source := appsByName[c.source]; source != nil {
				if err := requireDeployAuthority(ctx, s); err != nil {
					return nil, err
				}
				// The existing sibling may not hold the value yet (a key this
				// apply adds to it), so every read here is optional.
				sourceCtx, ref := stackServiceTarget(ctx, source)
				values, err := s.EnvCopier.CopiedEnvValues(sourceCtx, []core.EnvVarCopy{{From: ref, FromKey: c.sourceKey, ToKey: c.key, Optional: true}})
				if err != nil {
					return nil, fmt.Errorf("copying generated values into %q: %w", svc.req.Name, err)
				}
				value, ok = values[c.key]
			}
			if !ok {
				continue
			}
			if env[svc.req.Name] == nil {
				env[svc.req.Name] = map[string]string{}
			}
			env[svc.req.Name][c.key] = value
		}
	}
	return env, nil
}

// stackServiceRef names an App a stack apply wrote for the by-name verbs it
// calls next (env-group link, env seeding, maintenance mode): its public id,
// which no displayed name or other workspace's service can shadow (w5/m133).
// An App without a service-name label keeps its object name, which is also the
// name its secrets path is keyed by.
func stackServiceRef(app *appv1alpha1.App) string {
	if app.Labels[core.LabelServiceName] == "" {
		return app.Name
	}
	return core.AppPublicID(app)
}

// stackServiceTarget is stackServiceRef with ctx scoped to the App's own
// workspace. An App going by its object name is otherwise resolved through the
// names displayed in every workspace the caller belongs to, when the deploy
// names none, so another workspace's service displayed under that name took
// the verb's write: its env-group link, seeds or maintenance mode (w5/144).
func stackServiceTarget(ctx context.Context, app *appv1alpha1.App) (context.Context, string) {
	return core.WithWorkspace(ctx, app.Labels[core.LabelTenant]), stackServiceRef(app)
}

// stackEnvironmentChange probes the environment half of a stack re-apply:
// whether the request's explicit grouping differs from the existing service's
// environment/project/isolation labels, or an earlier sync left its row behind
// them. An unspecified environment reports no change.
func (s *Service) stackEnvironmentChange(ctx context.Context, req CreateRequest, existing *appv1alpha1.App) (core.EnvironmentAssignment, bool, error) {
	if !req.EnvironmentSpecified {
		return core.EnvironmentAssignment{}, false, nil
	}
	tenantID := existing.Labels[core.LabelTenant]
	// A service the re-apply leaves in its environment places nothing; one it
	// moves in passes the protected placement gate (w3/m281).
	resolve := core.ResolveEnvironmentForCreate
	if current := existing.Labels[core.LabelEnvironment]; current != "" && current == id.EnvironmentStorageID(req.EnvironmentID) {
		resolve = core.ResolveEnvironmentMembership
	}
	assignment, err := resolve(ctx, s.Environments, req.EnvironmentID, tenantID)
	if err != nil {
		return core.EnvironmentAssignment{}, false, err
	}
	diff := diffPlacement(existing.Labels, assignment)
	if diff.moved() || diff.isolation {
		return assignment, true, nil
	}
	if _, marked := existing.Annotations[core.AnnotServiceMove]; !marked {
		return assignment, false, nil
	}
	// A move whose App write landed and whose row did not follow is finished.
	from, err := s.storedEnvironment(ctx, existing)
	return assignment, from != assignment.ID, err
}

// placementDiff is how the placement a resource's labels hold differs from an
// assignment: its environment, its project, and the network-isolation label a
// service carries in an isolated environment. A Blueprint apply regroups a
// resource on it, and its plan lists the same differences (w9/094).
type placementDiff struct{ environment, project, isolation bool }

func diffPlacement(labels map[string]string, assignment core.EnvironmentAssignment) placementDiff {
	isolation := ""
	if assignment.NetworkIsolationEnabled {
		isolation = assignment.ID
	}
	return placementDiff{
		environment: labels[core.LabelEnvironment] != assignment.ID,
		project:     labels[core.LabelProject] != assignment.ProjectID,
		isolation:   labels[core.LabelNetworkIsolation] != isolation,
	}
}

// moved reports a move into another environment or project, or out of one.
func (d placementDiff) moved() bool { return d.environment || d.project }

// stackChanges is what updateStackService's change probes computed about an
// existing service: which halves changed and the resolved environment
// assignment to apply.
type stackChanges struct {
	specChanged        bool
	environmentChanged bool
	markHookRan        bool
	initialHookChanged bool
	assignment         core.EnvironmentAssignment
	domainsChanged     bool
	// keepsDiskSize says the entry's disk names no size (blueprintOmitsDiskSize).
	keepsDiskSize bool
	// domainClaims are a managed App's domain claims as the probe read them,
	// the hosts a domain replacement changes from.
	domainClaims []store.Domain
}

// stackSyncDeploys is whether a Blueprint sync that moves a service's spec from
// before to after opens a deploy, the one decision the sync and its plan both
// make (patchChangedStackService, syncDeploysSpec). Any change does, one the
// running release takes in place (auto-deploy, the instance count) included,
// except maintenance mode alone. So do variables the sync writes for the
// service that its spec does not show (storeWrites): the release reads them.
func stackSyncDeploys(before, after appv1alpha1.AppSpec, storeWrites bool) bool {
	return storeWrites || !reflect.DeepEqual(before, after) && !serviceSpecChangedOnlyByMaintenance(before, after)
}

// patchChangedStackService stages and patches an existing service the stack
// apply changed: a maintenance-only spec change delegates to
// ConfigureMaintenanceMode; everything else lands in one merge patch, with the
// deploy record, clone Secret, and restartedAt bump reserved for a
// deploy-worthy spec change.
func (s *Service) patchChangedStackService(ctx context.Context, req CreateRequest, existing, final *appv1alpha1.App, changes stackChanges) (AppView, error) {
	if err := s.settleStackChange(ctx, existing, final, changes); err != nil {
		return AppView{}, err
	}
	maintenanceOnly := !reflect.DeepEqual(existing.Spec, final.Spec) && serviceSpecChangedOnlyByMaintenance(existing.Spec, final.Spec)
	if maintenanceOnly && !changes.environmentChanged {
		verbCtx, ref := stackServiceTarget(ctx, existing)
		return s.ConfigureMaintenanceMode(verbCtx, ref, maintenanceModeView(final.Spec.MaintenanceMode))
	}
	maintenanceChanged := !reflect.DeepEqual(existing.Spec.MaintenanceMode, final.Spec.MaintenanceMode)
	// Variables the sync wrote to the service's store go with its move too: in a
	// write of their own, the service would reach its new environment without them.
	deploySpecChanged := stackSyncDeploys(existing.Spec, final.Spec, changes.environmentChanged && req.applyCopiedEnv != nil)
	// A Blueprint sync or deploy that changes the service's settings records
	// each change as its own setter does (w9/091, w9/092): a managed App's
	// row-owned settings once persistBlueprintIntent's rows change, everything
	// else, from the spec before, once the patch below lands. The
	// forward-reference pass only adds references.
	var settingsBefore *appv1alpha1.AppSpec
	if deploySpecChanged && !req.referencePass {
		settingsBefore = existing.Spec.DeepCopy()
	}
	// A suspended service deploys nothing (w4/m234): a sync that changes it
	// persists the intent and spec and writes the pending-source hold, like
	// every other release-rolling writer since m234, instead of stamping a
	// release and filing a deploy row the reconciler would only close as
	// canceled ("Canceled when the service was suspended"). Resume keeps the
	// prior release serving; the next deploy rolls the saved change (w4/366).
	hold := deploySpecChanged && existing.Spec.Suspended
	// So does one still waiting for its repository's first commit; a sync that
	// gives it a source with something to deploy ends that wait (w4/m995).
	if _, waiting := existing.Annotations[appv1alpha1.AnnotationRepoEmpty]; waiting && deploySpecChanged && !hold {
		hold = core.AppRepoEmpty(ctx, s.Commits, s.AppWorkspace(ctx, existing), final)
	}
	// Behind a deploy the operator has not adopted yet, the sync's release
	// waits for that adoption and then pends behind it, rather than replacing
	// it (Render's Wait, w8/390).
	lister, _ := s.Store.(rollout.DeployLister)
	waitUntil := time.Now().Add(rollout.DefaultAdoptionWait)
	awaitAhead := func(a *appv1alpha1.App) error {
		return rollout.AwaitAdoption(ctx, s.Client, lister, a, time.Until(waitUntil))
	}
	if deploySpecChanged && !hold {
		if err := awaitAhead(existing); err != nil {
			return AppView{}, err
		}
	}
	repoLeft := deploySpecChanged && s.leaveFormerRepo(ctx, existing, final)
	if deploySpecChanged && (final.Spec.Repo != existing.Spec.Repo || final.Spec.Branch != existing.Spec.Branch) {
		// As any source save (applySourceChange): a pinned commit belongs to the
		// source it was resolved from (w5/138).
		final.Spec.BuildCommit = ""
	}
	read := existing.DeepCopy()
	if deploySpecChanged {
		if req.applyCopiedEnv != nil {
			if err := req.applyCopiedEnv(final); err != nil {
				return AppView{}, err
			}
		}
		if err := s.persistBlueprintIntent(ctx, existing, final, changes.keepsDiskSize); err != nil {
			return AppView{}, fmt.Errorf("update source of truth: %w", err)
		}
	}
	// final is the change on the App as the sync read it. The marker above
	// answered with the live App, which the write below applies the change to.
	live := existing.DeepCopy()
	read.DeepCopyInto(existing)
	if deploySpecChanged {
		// Before the write below mints a clone credential, which reads the id
		// as a grant the service has held to the repository it now builds.
		if repoLeft {
			core.SetGitHubRepoID(existing, core.GitHubRepoID(final))
		}
		adoptStackSpec(existing, final.Spec, req.waitForServices)
	}
	if changes.initialHookChanged {
		metav1.SetMetaDataAnnotation(&existing.ObjectMeta, initialDeployHookAnnotation, req.InitialDeployHook)
	}
	// The patch below carries the service's new place with its settings, and
	// its row follows (stackServiceMove).
	var move *stackServiceMove
	if changes.environmentChanged {
		var err error
		if move, err = s.stampStackServiceMove(ctx, existing, changes.assignment); err != nil {
			return AppView{}, err
		}
	}
	// Mark the initialDeployHook as ran so subsequent syncs skip it (w2/m45).
	if changes.markHookRan {
		metav1.SetMetaDataAnnotation(&existing.ObjectMeta, initialDeployHookRanAnnotation, "true")
	}
	resourcemeta.Touch(existing, s.Now())
	deployed := false
	if deploySpecChanged {
		// The link guard judges the service where the sync places it, which its
		// row does not say yet. One with no row links after the write below.
		if !hold && (move == nil || move.managed) {
			linkCtx := ctx
			if move != nil {
				linkCtx = core.WithServicePlacement(ctx, managedAppID(existing), changes.assignment.ID)
			}
			if err := s.linkGroupsForRelease(linkCtx, req.Name, live, req.groupLinks); err != nil {
				return AppView{}, err
			}
		}
		var err error
		if deployed, err = s.patchStackSpec(ctx, live, read, existing, req.groupLinks.after(), hold, awaitAhead); err != nil {
			return AppView{}, err
		}
		*existing = *live
	} else if err := s.Client.Patch(ctx, existing, client.MergeFrom(read)); err != nil {
		return AppView{}, err
	}
	if req.copiedEnvCommitted != nil && deploySpecChanged {
		*req.copiedEnvCommitted = true
	}
	if move != nil {
		if err := s.finishStackServiceMove(ctx, existing, move); err != nil {
			return AppView{}, err
		}
	}
	if repoLeft && read.Spec.CloneSecret != "" && existing.Spec.CloneSecret == "" {
		if err := s.deleteCloneSecret(ctx, existing.Namespace, existing.Name); err != nil {
			log.Printf("apps: clear clone secret for %s after a Blueprint source change: %v", existing.Name, err)
		}
	}
	if deployed {
		noteBlueprintDeploy(ctx, existing)
	}
	recordHostClaims(ctx, existing)
	if s.Kick != nil {
		s.Kick()
	}
	if settingsBefore != nil {
		s.recordStackSettingChanges(ctx, existing, settingsBefore, &final.Spec)
	}
	if maintenanceChanged {
		verbCtx, ref := stackServiceTarget(ctx, existing)
		return s.ConfigureMaintenanceMode(verbCtx, ref, maintenanceModeView(final.Spec.MaintenanceMode))
	}
	return s.view(existing), nil
}

// settleStackChange runs what a sync's change of existing needs before it is
// written: it claims the hosts final declares, checks that a checksPass gate
// the sync turns on can work, and sets final's port mode for a build source the
// sync links.
func (s *Service) settleStackChange(ctx context.Context, existing, final *appv1alpha1.App, changes stackChanges) error {
	if changes.domainsChanged {
		if err := s.ensureHostsClaimable(ctx, final); err != nil {
			return err
		}
		if err := s.replaceBlueprintDomains(ctx, existing, final, changes.domainClaims); err != nil {
			return err
		}
	}
	// As the trigger verb proves it (w1/m181).
	if checksGated(final.Spec) && !checksGated(existing.Spec) {
		if err := s.requireChecksPermitted(ctx, final); err != nil {
			return err
		}
	}
	// Before the change is diffed and its intent persisted (w36/m834 t005).
	if blueprintSourceChangeOf(&existing.Spec, &final.Spec) != blueprintSourceLinked || final.Spec.BuildSource == nil {
		return nil
	}
	var carrier appv1alpha1.App
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: existing.Namespace, Name: final.Spec.BuildSource.Name}, &carrier); err != nil {
		return nil
	}
	_, _, _, err := reconcilePortMode(&final.Spec, sourceForImageRules(final.Spec, &carrier), s.PrivateImagePortsDisabled)
	return err
}

// adoptStackSpec gives existing the spec a sync deploys, which already holds
// the sync's fields over the service's own, and the annotations that go with
// it. Maintenance mode stays as it is: ConfigureMaintenanceMode changes it.
func adoptStackSpec(existing *appv1alpha1.App, spec appv1alpha1.AppSpec, waitForServices []string) {
	maintenance := existing.Spec.MaintenanceMode
	existing.Spec = spec
	existing.Spec.MaintenanceMode = maintenance
	// The annotation tracks the current manifest: a re-sync that drops
	// every fromService reference clears the wait rather than stalling
	// the next release on an unreferenced service (w6/189).
	if len(waitForServices) > 0 {
		metav1.SetMetaDataAnnotation(&existing.ObjectMeta, appv1alpha1.AnnotationWaitForServices, strings.Join(waitForServices, ","))
	} else {
		delete(existing.Annotations, appv1alpha1.AnnotationWaitForServices)
	}
	// A sync that moves the service off a prebuilt image declares its own
	// commands, so it forgets the ones kept for a switch back (w32/056).
	if !prebuiltImageSource(existing.Spec) {
		forgetSwitchBackCommands(existing)
	}
	if !checksGated(existing.Spec) {
		clearCheckedPending(existing)
	}
}

// patchStackSpec writes a sync's spec change, from the App the sync read to
// changed, onto live, the App as last read, and reports whether it deployed. A
// setting, a suspend or a deploy that landed since the read stays (w36/033):
// the write is decided against the live App under its lock, its release is that
// App's next generation, and the deploy row opened after it names that release.
//
// A change the caller holds waits for the next deploy, and so does one that
// finds the service suspended since: a deploy that landed ahead of it, the
// first push's or a Resume's, runs the spec it was requested with (w36/030).
func (s *Service) patchStackSpec(ctx context.Context, live, read, changed *appv1alpha1.App, linkedAfter []string, hold bool, awaitAhead func(*appv1alpha1.App) error) (bool, error) {
	var release int64
	var inputs stackReleaseInputs
	sourceChanged := blueprintSourceChangeOf(&read.Spec, &changed.Spec) != blueprintSourceKept
	if err := rollout.PatchChange(ctx, s.Client, live, read, changed, func(next *appv1alpha1.App, before appv1alpha1.AppSpec) error {
		release = 0
		if sourceChanged {
			// The source is one setting, as on the row persistBlueprintIntent
			// wrote: a branch saved beside it was the former repository's.
			next.Spec.Repo, next.Spec.Image, next.Spec.Branch = changed.Spec.Repo, changed.Spec.Image, changed.Spec.Branch
			next.Spec.RegistryCredentialID = changed.Spec.RegistryCredentialID
			if changed.Spec.Repo != "" || changed.Spec.Image != "" {
				next.Spec.BuildSource = nil
			}
		}
		if hold || next.Spec.Suspended {
			return core.HoldForNextDeploy(next, before)
		}
		// Behind a deploy that landed since the sync's first wait too. The
		// adoption then loses this attempt's lock, so the next one reads it.
		if err := awaitAhead(next); err != nil {
			return err
		}
		if err := inputs.resolve(ctx, s, next); err != nil {
			return err
		}
		if err := s.prepareStackGroupRefs(ctx, next, linkedAfter); err != nil {
			return err
		}
		// So do the variables and files saved without a deploy: the operator
		// keeps a Secret still marked pending out of the release.
		rollout.ActivatePendingProjectionReferences(next)
		release = next.Generation + 1
		resourcemeta.StampRelease(next, release, s.Now())
		// This release runs every saved change, so nothing is pending behind
		// it: not persistBlueprintIntent's marker, nor a later one a resync
		// wrote over a deploy that landed since (store's holdCopiedSource).
		delete(next.Annotations, appv1alpha1.AnnotationPendingSourceGeneration)
		delete(next.Annotations, appv1alpha1.AnnotationRepoEmpty)
		// The redeploy builds the branch tip its deploy row records, as a
		// deploy trigger does, never a commit an earlier deploy pinned; an
		// unresolved tip builds the branch (w5/138).
		next.Spec.BuildCommit = inputs.commit.Hash
		if inputs.cloneSecret != "" {
			next.Spec.CloneSecret = inputs.cloneSecret
		}
		if next.Spec.RegistryCredentialID != nil {
			next.Spec.ExternalRegistryPullSecret = inputs.pullSecret
		}
		// Nanoseconds, as a deploy trigger's: a push's deploy that landed in
		// the same second must not leave this release looking like its own.
		next.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339Nano)
		return nil
	}); err != nil {
		return false, err
	}
	if release == 0 {
		return false, nil
	}
	s.recordRelease(ctx, live, store.TriggerBlueprintSync, release, inputs.commit, core.SubjectFrom(ctx))
	return true, nil
}

// prepareStackGroupRefs gives the release a sync stamps on a the env-group
// links and unlinks that waited for one (w36/034), the sync's own new links
// among them. The sync links each group in linkedAfter once this write has
// landed, so the unlink of one does not ship: the service would run without a
// group the file declares until its next deploy.
func (s *Service) prepareStackGroupRefs(ctx context.Context, a *appv1alpha1.App, linkedAfter []string) error {
	var relinked []string
	if len(linkedAfter) > 0 && a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		verbCtx, _ := stackServiceTarget(ctx, a)
		ids, err := s.EnvGroups.GroupIDsByName(verbCtx)
		if err != nil {
			return err
		}
		for _, name := range linkedAfter {
			relinked = append(relinked, ids[name])
		}
	}
	rollout.PrepareGroupRefsForRelease(a, relinked...)
	return nil
}

// stackReleaseInputs is what a sync's release takes from outside its App: the
// branch tip it builds, and the credentials it clones and pulls with.
type stackReleaseInputs struct {
	resolvedFor             *appv1alpha1.App
	commit                  store.CommitInfo
	cloneSecret, pullSecret string
}

// resolve reads the inputs for a, unless an earlier attempt of the same write
// read them for the same source and no deploy has been requested since: a push
// that deployed meanwhile moved the branch tip. An attempt that only lost its
// lock to the operator's status writes is then quick enough to win the next.
func (in *stackReleaseInputs) resolve(ctx context.Context, s *Service, a *appv1alpha1.App) error {
	if was := in.resolvedFor; was != nil && was.Spec.Repo == a.Spec.Repo && was.Spec.Branch == a.Spec.Branch && was.Spec.Image == a.Spec.Image &&
		sameStringPtr(was.Spec.RegistryCredentialID, a.Spec.RegistryCredentialID) &&
		was.Annotations[appv1alpha1.AnnotationReleaseGeneration] == a.Annotations[appv1alpha1.AnnotationReleaseGeneration] {
		return nil
	}
	in.commit = s.resolveDeployCommit(ctx, s.AppWorkspace(ctx, a), a.Spec.Repo, a.Spec.Branch)
	var err error
	if in.cloneSecret, err = s.ensureCloneSecret(ctx, a); err != nil {
		return err
	}
	// An explicit registry binding is projector-owned and names a
	// deterministic Secret; materialize it as a redeploy does.
	in.pullSecret = ""
	if a.Spec.RegistryCredentialID != nil {
		if in.pullSecret, err = s.ensureExternalRegistryPullSecret(ctx, a); err != nil {
			return err
		}
	}
	in.resolvedFor = a.DeepCopy()
	return nil
}

// leaveFormerRepo drops from final what belongs to the repository existing
// builds from, when the apply moves the service to another repository, a
// prebuilt image or a build source, as a source change does
// (applySourceChange): its clone credential, and GitHub's id for it, which
// matches that repository's pushes (repo_identity.go) and tells
// mintCloneSecret of a past grant (w34-routine/489). It reports whether it
// did. A new repository the workspace's installation grants brings its own
// id; a failed lookup leaves none, for a push or the backfill to supply, as
// recordGitHubRepoID does. The same repository in another spelling keeps both.
func (s *Service) leaveFormerRepo(ctx context.Context, existing, final *appv1alpha1.App) bool {
	switched := blueprintRepoSwitch(existing.Spec, final.Spec)
	if final.Spec.Repo != "" && !switched {
		return false
	}
	final.Spec.CloneSecret = ""
	var repoID int64
	if switched && s.GitHub != nil {
		repo, granted, err := s.GitHub.GrantedRepo(ctx, s.AppWorkspace(ctx, existing), final.Spec.Repo)
		if err != nil {
			log.Printf("apps: read GitHub repository id for %s: %v", existing.Name, err)
		} else if granted {
			repoID = repo.ID
		}
	}
	core.SetGitHubRepoID(final, repoID)
	return true
}

// persistBlueprintIntent writes the projector-owned fields a Blueprint update
// changes (source, plan, instance count, disk) onto the managed App row before
// the CR patch — writeThroughStoreFetched's row-first order — because the
// projector restores the CR from that row on every resync. Domains are claimed
// separately. A source change is marked pending first, as
// SetSourceAndRegistryCredential does, so if the CR patch then fails a resync
// that carries the new source onto the CR cannot roll it without a deploy.
//
// Each row is the setting's source of truth, so each change is recorded as
// its setter records it when its row changes (w9/091, w9/092):
// source_changed (and branch_changed), plan_changed, instance_count_changed,
// disk_created or disk_updated. A write the row already held records nothing,
// so an apply retried after a failed patch, before a resync copied the rows
// onto the CR, does not record the change twice. keepDiskSize is
// persistBlueprintDisk's keepSize.
func (s *Service) persistBlueprintIntent(ctx context.Context, a, final *appv1alpha1.App, keepDiskSize bool) error {
	id := s.blueprintIntentRow(a)
	if id == "" {
		return nil
	}
	cur, want := a.Spec, final.Spec
	change := blueprintSourceChangeOf(&cur, &want)
	switch change {
	case blueprintSourceLinked:
		linker, ok := s.buildSourceLinker()
		if !ok {
			return fmt.Errorf("%w: build sources need the control plane", core.ErrUnavailable)
		}
		if err := s.markSourcePending(ctx, a); err != nil {
			return err
		}
		changed, err := linker.SetAppBuildSource(ctx, id, core.BuildSourceIDOfLink(a.Labels[core.LabelTenant], want.BuildSource), want.BuildSource.Image)
		if err != nil {
			return err
		}
		if changed {
			s.recordBlueprintSourceChange(ctx, a, change, &cur, &want)
		}
	case blueprintSourceSet:
		if err := s.markSourcePending(ctx, a); err != nil {
			return err
		}
		changed, err := s.Store.SetAppSource(ctx, id, want.Repo, want.Image, want.Branch, clonePtr(want.RegistryCredentialID))
		if err != nil {
			return err
		}
		// SetAppSource forgot the id with the row's former repo, a respelled
		// one included.
		if cur.Repo != want.Repo {
			s.recordGitHubRepoID(ctx, id, sourceFields{repo: want.Repo, githubRepoID: core.GitHubRepoID(final)})
		}
		if changed {
			s.recordBlueprintSourceChange(ctx, a, change, &cur, &want)
		}
	}
	if cur.Port != want.Port || cur.PortMode != want.PortMode {
		if err := s.Store.SetAppPort(ctx, id, want.Port, want.PortMode); err != nil {
			return err
		}
	}
	if cur.Tier != want.Tier {
		changed, err := s.Store.SetAppTier(ctx, id, want.Tier)
		if err != nil {
			return err
		}
		if changed {
			s.recordStackPlanChange(ctx, a, &cur, &want)
		}
	}
	if cur.Replicas != want.Replicas {
		changed, err := s.Store.SetAppReplicas(ctx, id, want.Replicas)
		if err != nil {
			return err
		}
		if changed {
			s.recordInstanceCountChange(ctx, a, cur.Replicas, want.Replicas, want.Autoscaling)
		}
	}
	if want.Disk != nil && !equalDiskFields(cur.Disk, want.Disk) {
		return s.persistBlueprintDisk(ctx, a, id, final.Spec.Disk, keepDiskSize)
	}
	return nil
}

// blueprintIntentRow is the managed App row persistBlueprintIntent writes a's
// Blueprint intent to, empty for a store-less or unmanaged App.
func (s *Service) blueprintIntentRow(a *appv1alpha1.App) string {
	if s.Store == nil {
		return ""
	}
	return managedAppID(a)
}

// recordStackPlanChange records a Blueprint sync's or deploy's move of a from
// plan before to plan after (w9/091): plan_changed, with the edge-cache toggle
// the move caused, by the apply's own actor, as its deploy row records it: the
// member who deployed, ran a manual sync or approved a planned one, and none
// for an automatic sync.
func (s *Service) recordStackPlanChange(ctx context.Context, a *appv1alpha1.App, before, after *appv1alpha1.AppSpec) {
	s.RecordPlanChanged(ctx, a, renderPlanName(before.Tier), renderPlanName(after.Tier), planEdgeCacheToggle(before, after))
}

// persistBlueprintDisk creates or grows/remounts the App's one disk row. A
// Blueprint never detaches a disk (omission preserves), and a shrink was
// refused before any write. The row's change is recorded as AddDisk and
// UpdateDisk record theirs (w9/092); a row that already held the disk records
// nothing. keepSize leaves the row's size, which is what is billed, as it is and
// sets disk to it: the App can lag its row, and one that shows no disk yet reads
// as a new one, sized at the default.
func (s *Service) persistBlueprintDisk(ctx context.Context, a *appv1alpha1.App, appID string, disk *appv1alpha1.DiskSpec, keepSize bool) error {
	tenantID := a.Labels[core.LabelTenant]
	rows, err := s.Store.ListDisks(ctx, tenantID, appID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		created, err := s.Store.CreateDisk(ctx, tenantID, appID, disk.Name, disk.MountPath, disk.SizeGB)
		if err != nil {
			return err
		}
		s.RecordDiskChanged(ctx, a, core.AuditVerbAddDisk, created.ID, nil, &created.SizeGB)
		return nil
	}
	before := rows[0]
	size := &disk.SizeGB
	if keepSize {
		size = nil
	}
	updated, err := s.Store.UpdateDisk(ctx, before.ID, &disk.Name, &disk.MountPath, size)
	if err != nil {
		return err
	}
	disk.SizeGB = updated.SizeGB
	if updated.Name != before.Name || updated.MountPath != before.MountPath || updated.SizeGB != before.SizeGB {
		s.RecordDiskChanged(ctx, a, core.AuditVerbUpdateDisk, updated.ID, &before.SizeGB, &updated.SizeGB)
	}
	return nil
}

func equalDiskFields(a, b *appv1alpha1.DiskSpec) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Name == b.Name && a.MountPath == b.MountPath && a.SizeGB == b.SizeGB
}

// recordRelease records the deploy row of the release a Blueprint sync or an
// image source's edit stamped on a: building commit, or for a service linked
// to a build source, shipping the build whose image its link names
// (w34-routine/640). A nil Store or an unmanaged App records nothing. A failed
// insert is logged, not returned, as after any App write that rolls a release
// (rollout.Tracker.Open): the change is live by then, and a caller told it
// failed would find nothing left to retry.
func (s *Service) recordRelease(ctx context.Context, a *appv1alpha1.App, trigger string, release int64, commit store.CommitInfo, triggeredBy string) {
	id := s.blueprintIntentRow(a)
	if id == "" {
		return
	}
	if link := a.Spec.BuildSource; link != nil {
		commit = rollout.LinkedBuild(ctx, s.Store, id, a, link.Image)
	}
	// a carries the written spec, and the status its instances run.
	rowCtx := store.WithReleasePlan(store.WithAdoptedRelease(ctx, a), a)
	if _, err := s.Store.CreateDeploy(store.WithDeployRuntime(rowCtx, core.EffectiveRuntime(a.Spec, a.Spec.Type)), id, trigger, a.Spec.Image, release, commit, triggeredBy, false); err != nil {
		log.Printf("apps: record the %s deploy of %s: %v", trigger, a.Name, err)
	}
}

// initialDeployHookState reconciles a re-applied initialDeployHook with an
// existing service (w2/m45, w8/m63). The operator owns completion
// (status.initialDeployHookCompleted) and runs spec.initialDeployHook after a
// release is live until one run succeeds (w33/m435). A service created before
// the w8/m63 split carried the hook injected as its
// preDeployCommand: if that hook already succeeded, it is never reintroduced,
// and desired keeps the regular command either way. markHookRan reports the
// ran-once annotation should be set now; hookChanged reports a not-yet-run
// hook whose command differs from the recorded annotation.
func initialDeployHookState(req CreateRequest, existing *appv1alpha1.App, desired *appv1alpha1.AppSpec) (markHookRan, hookChanged bool) {
	if req.InitialDeployHook == "" {
		return false, false
	}
	legacy := existing.Spec.InitialDeployHook == ""
	ran := existing.Annotations[initialDeployHookRanAnnotation] != "" || existing.Status.InitialDeployHookCompleted
	if !ran && legacy {
		if pd := existing.Status.PreDeploy; pd != nil && pd.Status == appv1alpha1.PreDeploySucceeded {
			ran = true // the injected hook already succeeded
		}
	}
	if ran && legacy {
		desired.InitialDeployHook = ""
	}
	markHookRan = ran && existing.Annotations[initialDeployHookRanAnnotation] == ""
	hookChanged = !ran && existing.Annotations[initialDeployHookAnnotation] != req.InitialDeployHook
	return markHookRan, hookChanged
}

// linkedEnvGroupHold extends exit with the rule Render's server applies to
// every move of a service, a Blueprint sync's included (w1/191, w1/248): a
// service does not leave an environment while an env group scoped to it links
// the service. A group the sync moves out of that environment does not hold
// it: the services move first, and the group's own move
// (applyStackEnvGroupMoves) judges where they landed. Every read happens here,
// so the store may call the guard inside its transaction.
func (s *Service) linkedEnvGroupHold(ctx context.Context, a *appv1alpha1.App, exit core.EnvironmentExitGuard) (core.EnvironmentExitGuard, error) {
	if s.EnvGroups == nil || s.EnvGroupPlacements == nil {
		return exit, nil
	}
	linked, err := s.EnvGroups.LinkedGroupNames(ctx, a)
	if err != nil || len(linked) == 0 {
		return exit, err
	}
	placements, err := s.EnvGroupPlacements(ctx)
	if err != nil {
		return nil, err
	}
	moves := blueprintGroupMoves(ctx)
	held := map[string][]string{} // environment → the linked groups the sync leaves in it
	for _, name := range linked {
		env := id.EnvironmentStorageID(placements[name])
		if to, moving := moves[name]; env == "" || (moving && id.EnvironmentStorageID(to) != env) {
			continue
		}
		held[env] = append(held[env], name)
	}
	if len(held) == 0 {
		return exit, nil
	}
	groupIDs, err := s.EnvGroups.GroupIDsByName(ctx)
	if err != nil {
		return nil, err
	}
	serviceID := core.AppPublicID(a)
	return func(left ...string) error {
		if err := exit(left...); err != nil {
			return err
		}
		var holding []string
		for _, env := range left {
			for _, name := range held[id.EnvironmentStorageID(env)] {
				holding = append(holding, groupIDs[name])
			}
		}
		if len(holding) == 0 {
			return nil
		}
		slices.Sort(holding)
		return core.NewServiceMoveLinkedEnvGroupsError([]string{serviceID}, holding)
	}, nil
}

// placementMove is the move from one label placement to another, nil
// when the project and environment are the same. An empty label is no
// placement on that side.
func placementMove(fromProject, fromEnvironment, toProject, toEnvironment string) *core.ServiceMove {
	if fromProject == toProject && fromEnvironment == toEnvironment {
		return nil
	}
	placement := func(label string) *string {
		if label == "" {
			return nil
		}
		return &label
	}
	return &core.ServiceMove{
		ProjectFrom: placement(fromProject), ProjectTo: placement(toProject),
		EnvironmentFrom: placement(fromEnvironment), EnvironmentTo: placement(toEnvironment),
	}
}

// regroupPatchBase is the patch base for a Blueprint re-apply of an existing
// datastore. A regroup that leaves an environment is authorized first, and its
// patch is optimistically locked to the snapshot that check read, so a
// concurrent move cannot hand it an unchecked source (w4/m232).
func (s *Service) regroupPatchBase(ctx context.Context, existing client.Object, groupingChanged bool, nextEnvironmentID string) (client.Patch, error) {
	if !groupingChanged {
		return client.MergeFrom(existing.DeepCopyObject().(client.Object)), nil
	}
	exit, err := s.ExitGuards.Load(ctx, s.resolveTenantID(ctx))
	if err != nil {
		return nil, err
	}
	if err := exit(leftEnvironment(existing.GetLabels()[core.LabelEnvironment], nextEnvironmentID)...); err != nil {
		return nil, err
	}
	return client.MergeFromWithOptions(existing.DeepCopyObject().(client.Object), client.MergeFromWithOptimisticLock{}), nil
}

// leftEnvironment is the environment a regroup from current to next leaves,
// if any.
func leftEnvironment(current, next string) []string {
	if current == "" || current == next {
		return nil
	}
	return []string{current}
}

func serviceSpecChangedOnlyByMaintenance(cur, want appv1alpha1.AppSpec) bool {
	if reflect.DeepEqual(cur.MaintenanceMode, want.MaintenanceMode) {
		return false
	}
	probe := want.DeepCopy()
	probe.MaintenanceMode = cur.MaintenanceMode
	return reflect.DeepEqual(*probe, cur)
}

func applyBlueprintServiceSpec(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec, fields map[string]BlueprintField) (bool, error) {
	if fields == nil {
		before := *dst
		applyCreateToSpec(dst, want)
		return !reflect.DeepEqual(*dst, before), nil
	}
	return ApplyBlueprintServiceSpec(dst, want, fields)
}

func blueprintDatabaseSpecChanged(cur *appv1alpha1.Database, want appv1alpha1.DatabaseSpec, fields map[string]BlueprintField, now time.Time) (bool, error) {
	return ApplyBlueprintDatabaseSpec(cur.DeepCopy(), want, fields, now)
}

func blueprintKeyValueSpecChanged(cur, want appv1alpha1.KeyValueSpec, fields map[string]BlueprintField) bool {
	probe := cur
	return ApplyBlueprintKeyValueSpec(&probe, want, fields)
}

// applyDatabase is the stack path's idempotent Database upsert: create when
// absent (stamped with the caller's tenant labels, mirroring CreatePostgres),
// else merge-patch the owned spec fields only when they changed. An unchanged
// re-apply is a no-op. databases is deployParsedStack's pre-fetched workspace
// snapshot.
func (s *Service) applyDatabase(ctx context.Context, db parsedDatabase, assignment core.EnvironmentAssignment, databases []appv1alpha1.Database) (StackDatabaseView, error) {
	if err := s.claimBlueprintResourceName(ctx, store.BlueprintClaimDatabase, db.name); err != nil {
		return StackDatabaseView{}, err
	}
	tenantID, scoped := s.Tenant(ctx)
	existing, duplicate := uniqueDatabaseByDisplayName(databases, scoped, tenantID, db.name)
	if duplicate {
		return StackDatabaseView{}, fmt.Errorf("%w: database name %q is already used more than once in this workspace; run the Postgres name migration before applying this Blueprint", core.ErrConflict, db.name)
	}
	if existing != nil {
		refuseIfFailed := func(fallback error) (StackDatabaseView, error) {
			if err := postgres.RefuseRecoveryFailed(existing); err != nil {
				return StackDatabaseView{}, err
			}
			return StackDatabaseView{}, fallback
		}
		if db.spec.DatabaseName != "" && db.spec.DatabaseName != existing.Spec.EffectiveDatabaseName(existing.Name) {
			return refuseIfFailed(fmt.Errorf("%w: database %q databaseName is immutable after creation", core.ErrBadRequest, db.name))
		}
		if db.spec.DatabaseUser != "" && db.spec.DatabaseUser != existing.Spec.EffectiveDatabaseUser(existing.Name) {
			return refuseIfFailed(fmt.Errorf("%w: database %q user is immutable after creation", core.ErrBadRequest, db.name))
		}
		// A declared diskSizeGB is judged below, by ApplyBlueprintDatabaseSpec
		// against the plan the sync leaves the database on — the same judge
		// the plan previews with, so the two cannot drift apart (a downgrade
		// to a smaller floor reaching that floor is no shrink).
		// One instant for the whole sync: the storage wait check and the
		// increase stamp must agree.
		now := s.Now()
		specChanged, err := blueprintDatabaseSpecChanged(existing, db.spec, db.fields, now)
		if err != nil {
			return refuseIfFailed(fmt.Errorf("%w: database %q %v", core.ErrBadRequest, db.name, err))
		}
		groupingSpecified := db.grouping != "" || db.ungrouped
		groupingChanged := groupingSpecified && diffPlacement(existing.Labels, assignment).moved()
		// Also when the sync changed nothing: the one before may have moved the
		// database and failed here.
		settled := func() (StackDatabaseView, error) {
			if err := core.SettleEnvironmentMember(ctx, s.Environments, existing, existing.Spec.EnvironmentIPAllowList); err != nil {
				return StackDatabaseView{}, err
			}
			return stackDatabaseView(existing), nil
		}
		if !specChanged && !groupingChanged {
			return settled()
		}
		if err := postgres.RefuseRecoveryFailed(existing); err != nil {
			return StackDatabaseView{}, err
		}
		next := existing.DeepCopy()
		if specChanged {
			if _, err := ApplyBlueprintDatabaseSpec(next, db.spec, db.fields, now); err != nil {
				return StackDatabaseView{}, fmt.Errorf("%w: database %q %v", core.ErrBadRequest, db.name, err)
			}
			if err := s.requireStackDatastoreAccess(ctx, existing.Labels[core.LabelEnvironment],
				datastoreAccess{existing.Spec.IPAllowList, existing.Spec.Public}, datastoreAccess{next.Spec.IPAllowList, next.Spec.Public}, func() error {
					return s.AuthorizeDatabaseFresh(ctx, core.RelCanManage, existing)
				}); err != nil {
				return StackDatabaseView{}, err
			}
		}
		base, err := s.regroupPatchBase(ctx, existing, groupingChanged, assignment.ID)
		if err != nil {
			return StackDatabaseView{}, err
		}
		before := existing.DeepCopy()
		if specChanged {
			existing.Spec = next.Spec
			existing.Annotations = next.Annotations
			postgres.SyncFreeClock(before.Spec.Plan, existing, s.Now())
		}
		if groupingChanged {
			existing.Spec.EnvironmentIPAllowList = core.ApplyGrouping(existing, assignment)
		}
		postgres.MarkRestartFree(before, existing)
		resourcemeta.Touch(existing, s.Now())
		// A move onto the free plan is checked here as SetPlan checks it, under
		// the tenant lock with the write: the plan judged the whole file, and
		// this catches a free database another writer made since.
		claimsFree := existing.Spec.Plan == core.FreePlanID && before.Spec.Plan != core.FreePlanID
		if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, claimsFree, func(ctx context.Context) error {
			if claimsFree {
				if err := postgres.CheckFreeLimit(ctx, s.Base, tenantID, existing.Name, core.FreePlanID); err != nil {
					return err
				}
			}
			return s.Client.Patch(ctx, existing, base)
		}); err != nil {
			return StackDatabaseView{}, err
		}
		return settled()
	}
	d, err := s.planStackDatabase(ctx, db, assignment)
	if err != nil {
		return StackDatabaseView{}, err
	}
	labelNewBlueprintResource(ctx, d)
	if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, d.Spec.Plan == core.FreePlanID, func(ctx context.Context) error {
		return postgres.CreateResource(ctx, s.Base, tenantID, d)
	}); err != nil {
		return StackDatabaseView{}, err
	}
	s.openDatabaseDeployment(ctx, tenantID, d)
	if err := s.SettleNewMember(ctx, s.Environments, d, d.Spec.EnvironmentIPAllowList); err != nil {
		return StackDatabaseView{}, err
	}
	// Same successful-create effect hook as interactive CreatePostgres so
	// Blueprint-provisioned managed Postgres lands in product_activity_events
	// (creation-surface panel; w5/056). Re-apply of an existing DB returns above.
	s.RecordDatabaseEffect(ctx, d, core.DatabaseCreated)
	return stackDatabaseView(d), nil
}

func (s *Service) applyKeyValue(ctx context.Context, kv parsedKeyValue, assignment core.EnvironmentAssignment, keyValues []appv1alpha1.KeyValue) (StackKeyValueView, error) {
	// Resolve an existing store by its mutable DISPLAY name within the workspace,
	// not by metadata.name — a store now carries an opaque red- id, so a re-apply
	// of the same render.yaml entry must match on the user-facing name (w9/m6,
	// mirroring applyDatabase). keyValues is deployParsedStack's pre-fetched
	// workspace snapshot.
	if err := s.claimBlueprintResourceName(ctx, store.BlueprintClaimKeyValue, kv.name); err != nil {
		return StackKeyValueView{}, err
	}
	tenantID, scoped := s.Tenant(ctx)
	existing, duplicate := uniqueKeyValueByDisplayName(keyValues, scoped, tenantID, kv.name)
	if duplicate {
		return StackKeyValueView{}, fmt.Errorf("%w: key-value name %q is already used more than once in this workspace; run the key-value name migration before applying this Blueprint", core.ErrConflict, kv.name)
	}
	current := ""
	if existing != nil {
		current = existing.Spec.Plan
	}
	// Judge the plan the sync leaves the store on, as the plan does — never
	// the create default a plan-less file carries (blueprintKeyValueGatePlan).
	// A create has no current plan to downgrade from, so the paused refusal
	// runs here; an update judges the downgrade first — as the plan, the
	// patch plan change, and the API do (w5/m856) — with the paused refusal
	// alongside the spec change below.
	if existing == nil {
		if err := keyvalue.ErrPausedPlan(blueprintKeyValueGatePlan(kv, current), current); err != nil {
			return StackKeyValueView{}, err
		}
	}
	if existing != nil {
		specChanged := blueprintKeyValueSpecChanged(existing.Spec, kv.spec, kv.fields)
		groupingSpecified := kv.grouping != "" || kv.ungrouped
		groupingChanged := groupingSpecified && diffPlacement(existing.Labels, assignment).moved()
		// Also when the sync changed nothing: the one before may have moved the
		// store and failed here.
		settled := func() (StackKeyValueView, error) {
			if err := core.SettleEnvironmentMember(ctx, s.Environments, existing, existing.Spec.EnvironmentIPAllowList); err != nil {
				return StackKeyValueView{}, err
			}
			return stackKeyValueView(existing), nil
		}
		if !specChanged && !groupingChanged {
			return settled()
		}
		var next appv1alpha1.KeyValueSpec
		if specChanged {
			// A sync has no confirm channel and the auto-sync worker runs
			// unattended, so a change that would empty the store is refused
			// here as it is in the plan (w4/358).
			next = existing.Spec
			ApplyBlueprintKeyValueSpec(&next, kv.spec, kv.fields)
			if err := keyvalue.RefuseBlueprintExternalAccessRestart(existing, next.Public); err != nil {
				return StackKeyValueView{}, err
			}
			if err := keyvalue.ErrPlanDowngrade(next.Plan, existing.Spec.Plan); err != nil {
				return StackKeyValueView{}, err
			}
			// A plan change onto a paused tier is refused after the
			// downgrade, as the plan and the API judge it (w5/m856): the
			// paused refusal's advice is to choose a smaller plan.
			if err := keyvalue.ErrPausedPlan(blueprintKeyValueGatePlan(kv, current), current); err != nil {
				return StackKeyValueView{}, err
			}
			if err := settleBlueprintKeyValue(existing, &next, kv.fields); err != nil {
				return StackKeyValueView{}, fmt.Errorf("key-value %q: %w", kv.name, err)
			}
			if err := s.requireStackDatastoreAccess(ctx, existing.Labels[core.LabelEnvironment],
				datastoreAccess{existing.Spec.IPAllowList, existing.Spec.Public}, datastoreAccess{next.IPAllowList, next.Public}, func() error {
					return s.AuthorizeKeyValueFresh(ctx, core.RelCanManage, existing)
				}); err != nil {
				return StackKeyValueView{}, err
			}
		}
		base, err := s.regroupPatchBase(ctx, existing, groupingChanged, assignment.ID)
		if err != nil {
			return StackKeyValueView{}, err
		}
		before := existing.DeepCopy()
		if specChanged {
			existing.Spec = next
		}
		if groupingChanged {
			existing.Spec.EnvironmentIPAllowList = core.ApplyGrouping(existing, assignment)
		}
		keyvalue.MarkRestartFree(before, existing)
		resourcemeta.Touch(existing, s.Now())
		// A move onto the free plan is checked here as the patch plan change
		// checks it, under the tenant lock with the write: the plan judged
		// the whole file, and this catches a free store another writer made
		// since.
		claimsFree := existing.Spec.Plan == core.FreePlanID && current != core.FreePlanID
		if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, claimsFree, func(ctx context.Context) error {
			if claimsFree {
				if err := keyvalue.CheckFreeLimit(ctx, s.Base, tenantID, existing.Name, core.FreePlanID); err != nil {
					return err
				}
			}
			return s.Client.Patch(ctx, existing, base)
		}); err != nil {
			return StackKeyValueView{}, err
		}
		return settled()
	}
	resource, err := s.planStackKeyValue(ctx, kv, assignment)
	if err != nil {
		return StackKeyValueView{}, err
	}
	labelNewBlueprintResource(ctx, resource)
	if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, resource.Spec.Plan == core.FreePlanID, func(ctx context.Context) error {
		return keyvalue.CreateResource(ctx, s.Base, tenantID, resource)
	}); err != nil {
		return StackKeyValueView{}, err
	}
	if err := s.SettleNewMember(ctx, s.Environments, resource, resource.Spec.EnvironmentIPAllowList); err != nil {
		return StackKeyValueView{}, err
	}
	// Same successful-create effect hook as interactive CreateKeyValue so
	// Blueprint-provisioned Key Value lands in product_activity_events (w5/056).
	s.RecordKeyValueEffect(ctx, resource, core.KeyValueCreated)
	return stackKeyValueView(resource), nil
}

// withStackWorkspaceIPLayer carries the acting workspace's inbound-IP layer on
// ctx for a Blueprint apply or preview, so its creates read the rules once
// rather than once each (w9/m388).
func (s *Service) withStackWorkspaceIPLayer(ctx context.Context) (context.Context, error) {
	tenantID, _ := s.Tenant(ctx)
	return s.WithWorkspaceIPLayer(ctx, tenantID)
}

// planStackDatabase is a stack Postgres create up to its first write: the
// Database exactly as applyDatabase creates it. Apply creates it, and a
// Blueprint preview dry-runs it through admission (w5/m126), so the CRD's
// rules and the plan's count cap refuse both alike.
func (s *Service) planStackDatabase(ctx context.Context, db parsedDatabase, assignment core.EnvironmentAssignment) (*appv1alpha1.Database, error) {
	spec := db.spec
	spec.Version = cmp.Or(spec.Version, appv1alpha1.DefaultPostgresVersion)
	// An omitted databaseName or user is named after the database, as
	// CreatePostgres names it (w8-routine/475).
	postgres.NameNewDatabase(&spec)
	if err := postgres.CheckNewDatabase(spec); err != nil {
		return nil, fmt.Errorf("%w: database %q %s", core.ErrBadRequest, db.name, blueprintDatabaseAdmissionConflict(err, db.fields))
	}
	tenantID, scoped := s.Tenant(ctx)
	d := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: id.New(id.Postgres), Namespace: s.TenantNamespace(tenantID)},
		Spec:       spec,
	}
	if scoped {
		d.Labels = core.TenantLabels(tenantID)
	}
	if assignment.ID != "" {
		d.Spec.EnvironmentIPAllowList = core.ApplyGrouping(d, assignment)
	}
	// Born inside its workspace's inbound-IP rules, as every create is (w9/m388).
	workspaceLayer, err := s.WorkspaceIPLayer(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	d.Spec.WorkspaceIPAllowList = workspaceLayer
	resourcemeta.StampRegion(d, db.region)
	resourcemeta.Touch(d, s.Now())
	return d, nil
}

// planStackKeyValue is planStackDatabase for a stack Key Value create.
func (s *Service) planStackKeyValue(ctx context.Context, kv parsedKeyValue, assignment core.EnvironmentAssignment) (*appv1alpha1.KeyValue, error) {
	tenantID, scoped := s.Tenant(ctx)
	resource := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: id.New(id.KeyValue), Namespace: s.TenantNamespace(tenantID)},
		Spec:       kv.spec,
	}
	// A new Free store is Render's in-memory one, persistence off (w4/m726).
	if err := settleBlueprintKeyValue(nil, &resource.Spec, kv.fields); err != nil {
		return nil, fmt.Errorf("key-value %q: %w", kv.name, err)
	}
	if scoped {
		resource.Labels = core.TenantLabels(tenantID)
	}
	if assignment.ID != "" {
		resource.Spec.EnvironmentIPAllowList = core.ApplyGrouping(resource, assignment)
	}
	workspaceLayer, err := s.WorkspaceIPLayer(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	resource.Spec.WorkspaceIPAllowList = workspaceLayer
	resourcemeta.StampRegion(resource, kv.region)
	resourcemeta.Touch(resource, s.Now())
	return resource, nil
}

// settleBlueprintKeyValue is keyvalue.SettleFreeSpec for a Blueprint create
// (live nil) or sync of live to next: the file names a persistence mode when
// its entry declares persistenceMode (w4/m726).
func settleBlueprintKeyValue(live *appv1alpha1.KeyValue, next *appv1alpha1.KeyValueSpec, fields map[string]BlueprintField) error {
	_, declared := fields["persistenceMode"]
	return keyvalue.SettleFreeSpec(live, next, declared)
}

func stackKeyValueView(kv *appv1alpha1.KeyValue) StackKeyValueView {
	return StackKeyValueView{ID: kv.Name, Name: kv.Spec.Name, Status: keyvalue.ServedStatus(kv)}
}

func stackDatabaseView(d *appv1alpha1.Database) StackDatabaseView {
	return StackDatabaseView{ID: d.Name, Name: d.Spec.Name, Status: postgres.ServedStatus(d), ref: databaseRefOf(d)}
}

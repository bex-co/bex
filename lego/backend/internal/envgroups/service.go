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

// Package envgroups is the environment-groups feature (Render's /v1/env-groups):
// a named, reusable set of env vars + secret files that can be linked to many
// services at once. A group's non-secret facts — name, workspace, Environment,
// links, timestamps, the names its content holds and its save coordination —
// are a control-plane row (GroupStore, env_groups); its values are two OpenBao
// maps under the group's workspace tenant ("env-groups/<id>/{env,files}"),
// materialized into two Kubernetes Secrets ("<id>-env", "<id>-files"). Linking
// a group to a service appends those Secret names to the service's App spec
// (spec.envFromSecrets / spec.filesFromSecrets); the operator wires them into
// the container's envFrom and the shared /etc/secrets volume. One
// implementation, three surfaces + dashboard.
package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Service manages environment groups and projects them into linked services.
// Embeds *core.Base for the client, clock, and authorization gate.
type Service struct {
	*core.Base
	// Store holds the groups' env and files maps (OpenBao).
	Store core.SecretKV
	// Groups holds every non-secret fact about a group (the control-plane
	// store). Both are required; either unset answers ErrSecretsUnavailable.
	Groups GroupStore
	// EnvironmentWorkspace resolves an Environment id to its owning workspace.
	// The composition root wires this to environments.Service.Get. It is only
	// required when a caller supplies environmentId; nil keeps standalone env
	// groups available while honestly refusing an association the process cannot
	// validate.
	EnvironmentWorkspace func(ctx context.Context, environmentID string) (string, error)
	// Environments is the resource-create environment resolver every other
	// kind places through (environments.NewCreateResolver): when wired, an
	// association is validated there, so creating a group in a protected
	// environment or moving one into it needs an Admin, as on Render (w3/m281).
	// nil keeps the EnvironmentWorkspace same-workspace check alone.
	Environments core.EnvironmentResolver
	// Protection reads an environment's protectedStatus: only Admins view or
	// change the values of a group in a protected environment, or linked to a
	// service in one, or delete it (requireValuesAdmin, w4/m594). nil leaves
	// every group unprotected (environments unwired).
	Protection core.EnvironmentProtectionStore
	// RebuildService starts one full rebuild for a linked service. The API
	// composition root wires deploys.Service.Rebuild, recorded as a
	// configuration change (w4/347); nil makes only the explicit
	// rebuild save mode unavailable while save_only/deploy continue to work.
	// It answers the id of the deploy it opened, which a link or unlink in
	// that mode hands back (LinkStarted).
	RebuildService func(ctx context.Context, serviceID string) (string, error)
	// BuildBuildSource starts one build of a build source, for a link or
	// unlink that asks for "Link and rebuild" (DeployModeBuildAndDeploy,
	// w4/m740). The composition root wires deploys.Service.TriggerBuild; nil
	// makes only that mode unavailable on a build source. It answers the id of
	// the build it started.
	BuildBuildSource func(ctx context.Context, buildSourceID string) (string, error)
	// ExitGuards authorizes a move out of the group's current environment: a
	// protected one needs a fresh can_manage (w4/m232). The composition root
	// wires environments.ExitGuards; nil (environments unwired) has no
	// environment to protect.
	ExitGuards core.ExitGuardLoader
	// ServiceEnvironment reads a service's environment from the control-plane
	// store, which an environment move writes first; the App label follows on
	// the store reconciler's next pass. Scoping guards read it here so moving a
	// service and its group in one request does not see the service in its old
	// environment (w4/m211). nil (store unwired) falls back to the App label.
	ServiceEnvironment func(ctx context.Context, serviceID string) (string, error)

	// Rollout records the deploy-history row every linked-service patch below
	// owes the user: linking, unlinking, and changing a group's values all roll
	// a new release on each linked service, and until w6/m51 that rollout was
	// invisible in the Deploys tab and Events feed. The composition root wires
	// the control-plane store; nil leaves the patches untracked (CR-only mode).
	Rollout *rollout.Tracker

	// MaxEnvGroups caps how many groups ONE workspace may own (round-11 #3,
	// BEX_MAX_ENV_GROUPS_PER_WORKSPACE, default 100; 0 disables).
	MaxEnvGroups int

	// OpLease bounds how long a busy content/clone operation may run before
	// another API instance may reclaim it from durable recovery evidence
	// (w4/m98). Zero uses defaultEnvGroupOpLease.
	OpLease time.Duration
	// lockQueue orders this process's calls that wait for a group's content lock.
	lockQueue core.Turns
}

// EnvVarView is a group env var ({key, value}); value is empty in list/get
// responses (fetched per key), present only on the sensitive single-var read.
type EnvVarView struct {
	Key           string `json:"key" jsonschema:"the variable's name: at most 253 letters, digits, hyphens, underscores or periods, not starting with \"..\""`
	Value         string `json:"value,omitempty" jsonschema:"the value; a write sends exactly one of value or generateValue, and an empty string is a value. KEY=value at most 131071 bytes, with no NUL byte"`
	ValueSet      bool   `json:"-"`
	GenerateValue bool   `json:"generateValue,omitempty" jsonschema:"true to store a random value, 256 bits in base64, instead of sending one"`
}

func (v EnvVarView) MarshalJSON() ([]byte, error) {
	type wire struct {
		Key           string  `json:"key"`
		Value         *string `json:"value,omitempty"`
		GenerateValue bool    `json:"generateValue,omitempty"`
	}
	out := wire{Key: v.Key, GenerateValue: v.GenerateValue}
	if v.ValueSet {
		out.Value = &v.Value
	}
	return json.Marshal(out)
}

func (v *EnvVarView) UnmarshalJSON(data []byte) error {
	type wire EnvVarView
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*v = EnvVarView(decoded)
	v.ValueSet = set
	return nil
}

// SecretFileView is a group secret file ({name, content}); content follows the
// same names-first discipline as EnvVarView.
type SecretFileView struct {
	Name    string `json:"name" jsonschema:"the file's name; a linked service reads it at /etc/secrets/<name>: at most 253 letters, digits, hyphens, underscores or periods, not starting with \"..\""`
	Content string `json:"content,omitempty" jsonschema:"the file's contents, which a write must send; an empty string makes an empty file. A group's files together hold at most 1 MiB"`
	// ContentSet records that a write sent a content, "" included; a JSON null
	// is not one (core.UnmarshalPresence). Responses carry names only, so this
	// only gates writes.
	ContentSet bool `json:"-"`
}

func (v *SecretFileView) UnmarshalJSON(data []byte) error {
	type wire SecretFileView
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "content")
	if err != nil {
		return err
	}
	*v = SecretFileView(decoded)
	v.ContentSet = set
	return nil
}

// SecretFileContent is a revealed group file: the content-read answer of REST
// and MCP. Unlike SecretFileView — names-only in metadata and write
// acknowledgements, where omitempty is the masking — content is always present,
// so a revealed empty file reads `content:""` rather than looking unrevealed
// (w4/326).
type SecretFileContent struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// revealEnvGroupFile is GetEnvGroupFile in the content-read shape — unexported:
// it is the REST/MCP adapters' projection of that verb, not a verb of its own.
func (s *Service) revealEnvGroupFile(ctx context.Context, gid, name string) (SecretFileContent, error) {
	f, err := s.GetEnvGroupFile(ctx, gid, name)
	if err != nil {
		return SecretFileContent{}, err
	}
	return SecretFileContent{Name: f.Name, Content: f.Content}, nil
}

// CreateEnvVarInput is Render's create-time value-or-generate env-var shape.
// GenerateValue is resolved before the group id is minted, so a generation or
// validation failure cannot leave a partially created group behind.
type CreateEnvVarInput struct {
	Key           string `json:"key" jsonschema:"the variable's name: at most 253 letters, digits, hyphens, underscores or periods, not starting with \"..\""`
	Value         string `json:"value,omitempty" jsonschema:"the value; send exactly one of value or generateValue. An empty string is a value. KEY=value at most 131071 bytes, with no NUL byte"`
	ValueSet      bool   `json:"-"`
	GenerateValue bool   `json:"generateValue,omitempty" jsonschema:"true to store a random value, 256 bits in base64, instead of sending one"`
}

func (v *CreateEnvVarInput) UnmarshalJSON(data []byte) error {
	type wire CreateEnvVarInput
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*v = CreateEnvVarInput(decoded)
	v.ValueSet = set
	return nil
}

// CreateEnvGroupRequest is the one neutral create input shared by REST,
// GraphQL, and MCP. All optional initial contents and links are validated before
// any store, Secret, or App mutation is attempted.
type CreateEnvGroupRequest struct {
	Name          string              `json:"name"`
	OwnerID       string              `json:"ownerId,omitempty"`
	EnvironmentID string              `json:"environmentId,omitempty"`
	EnvVars       []CreateEnvVarInput `json:"envVars,omitempty"`
	SecretFiles   []SecretFileView    `json:"secretFiles,omitempty"`
	ServiceIDs    []string            `json:"serviceIds,omitempty"`
	// invalid is a blank environmentId from GraphQL or MCP, refused once the
	// caller is authorized (core.BlankEnvironment).
	invalid error
}

// EnvGroupView is the env-group object every surface starts from: REST and MCP
// answer it as Render's envGroup (renderEnvGroup), GraphQL field by field.
// EnvVars/SecretFiles carry keys/names only (no secret material) — a list/get
// never leaks values; the per-var / per-file reveal verbs return them under the
// sensitive scope. OwnerID/CreatedAt/UpdatedAt are Render's `ownerId`/
// timestamps; EnvironmentID is the optional Render-shaped Environment
// membership.
type EnvGroupView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	OwnerID       string `json:"ownerId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	// ServiceLinks is the stored link set, linked services' srv- ids. GraphQL
	// lists them; REST and MCP name each service instead (w5/092).
	ServiceLinks []string         `json:"-"`
	EnvVars      []EnvVarView     `json:"envVars"`
	SecretFiles  []SecretFileView `json:"secretFiles"`
	CreatedAt    string           `json:"createdAt,omitempty"`
	UpdatedAt    string           `json:"updatedAt,omitempty"`
	Revision     string           `json:"revision,omitempty"`
	// Availability is empty for a healthy idle group. "busy" means an active
	// content/clone lease; "repair_required" means automatic recovery failed.
	// When set, EnvVars/SecretFiles/Revision describe only what is safe to show
	// (empty) so a stranded group cannot poison the workspace list (w4/m98).
	Availability string `json:"availability,omitempty"`
	// PendingServiceIDs is set ONLY on the create-with-services result, naming
	// the services the link did not deploy: a suspended service, whose link
	// waits for its resume and next deploy (w4/m234), a repo-backed service
	// with Auto-Deploy off, whose link waits for its next deploy (w4/m740),
	// and one whose rebuild was refused, whose staged link waits too. A
	// create links each service in the omitted deployMode (ownerMode), so only
	// a service that rolls at once stays off this list. It is a write-result
	// field, never part of a group read, so a list or get always omits it.
	// Same meaning as EnvironmentPatchResult.PendingServiceIDs.
	PendingServiceIDs []string `json:"pendingServiceIds,omitempty"`
	// writtenContents carries the exact contents a create just wrote, so its
	// REST response can reveal them without re-reading the store (w4/m242):
	// a content read that lags or fails right after the create must not turn
	// the response's values blank. Never serialized; reads leave it nil.
	writtenContents *groupContents
	// syncHolds are the row's, for valuesReadable.
	syncHolds []store.EnvGroupSyncHold
}

// --- OpenBao paths + materialized Secret names ---------------------------------

func envPath(gid string) string   { return "env-groups/" + gid + "/env" }
func filesPath(gid string) string { return "env-groups/" + gid + "/files" }

// envSecretName / filesSecretName are the per-group projection Secrets linked
// services consume (envFrom + /etc/secrets projected volume).
func envSecretName(gid string) string   { return gid + "-env" }
func filesSecretName(gid string) string { return gid + "-files" }

// --- group lifecycle ----------------------------------------------------------

// ListEnvGroups returns ownerID's environment groups (no secret material —
// keys/names and links only); "" means the caller's default workspace (w6/m24,
// mirroring apikeys.ListAPIKeys). View scope.
func (s *Service) ListEnvGroups(ctx context.Context, ownerID string) ([]EnvGroupView, error) {
	return s.ListEnvGroupsFiltered(ctx, singleOwnerFilter(ownerID))
}

// singleOwnerFilter is the ListEnvGroups filter for one owner name: ""
// targets the caller's default workspace. Adapters build the same filter so
// the authorize-first head resolves exactly the workspaces the list reads.
func singleOwnerFilter(ownerID string) EnvGroupListFilter {
	var filter EnvGroupListFilter
	if ownerID != "" {
		filter.OwnerIDs = []string{ownerID}
	}
	return filter
}

// EnvGroupListFilter is Render's GET /v1/env-groups filter contract. Values
// within one slice are OR alternatives; different fields compose with AND.
// Empty OwnerIDs targets the caller's default workspace.
type EnvGroupListFilter struct {
	Names          []string
	OwnerIDs       []string
	EnvironmentIDs []string
	CreatedBefore  time.Time
	CreatedAfter   time.Time
	UpdatedBefore  time.Time
	UpdatedAfter   time.Time
}

// ListEnvGroupsFiltered lists each requested workspace's groups — each owner
// resolved through the membership-checked workspace seam — filters them, and
// builds their views from the rows alone: no group's maps are read.
func (s *Service) ListEnvGroupsFiltered(ctx context.Context, filter EnvGroupListFilter) ([]EnvGroupView, error) {
	bound, filter, err := s.authorizeGroupsList(ctx, filter)
	if err != nil {
		return nil, err
	}
	return s.listEnvGroupsFilteredFetched(bound, filter)
}

// authorizeGroupsList is ListEnvGroupsFiltered's head: it resolves the listed
// workspaces exactly as the list does and authorizes can_view on each,
// returning the bound contexts the fetched tail reads. Adapters run it before
// judging filter arguments so an unauthorized caller reads the authz refusal,
// never a 400 naming which argument was wrong. The verb is explicit so every
// path audits as envgroups.ListEnvGroupsFiltered, as the
// s.ListEnvGroupsFiltered call recorded, instead of an adapter closure's frame.
func (s *Service) authorizeGroupsList(ctx context.Context, filter EnvGroupListFilter) ([]context.Context, EnvGroupListFilter, error) {
	filter.EnvironmentIDs = slices.Clone(filter.EnvironmentIDs)
	for i := range filter.EnvironmentIDs {
		filter.EnvironmentIDs[i] = id.EnvironmentStorageID(filter.EnvironmentIDs[i])
	}
	owners := core.EnvironmentOwners(ctx, filter.OwnerIDs, filter.EnvironmentIDs, s.EnvironmentWorkspace)
	if len(owners) == 0 {
		owners = []string{""}
	}
	bound := make([]context.Context, 0, len(owners))
	for _, ownerID := range owners {
		bctx, err := s.authorizeGroupsOwner(ctx, ownerID)
		if err != nil {
			return nil, EnvGroupListFilter{}, err
		}
		bound = append(bound, bctx)
	}
	return bound, filter, nil
}

// authorizeGroupsOwner binds ownerID as the acting workspace and authorizes
// the env-group list's can_view there.
func (s *Service) authorizeGroupsOwner(ctx context.Context, ownerID string) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(ctx, "envgroups.ListEnvGroupsFiltered", core.RelCanView); err != nil {
		return nil, err
	}
	return ctx, nil
}

// listEnvGroupsFilteredFetched is ListEnvGroupsFiltered for workspaces the
// caller already authorized (authorizeGroupsList): the per-workspace reads,
// the filter, and the views, without the per-owner gate.
func (s *Service) listEnvGroupsFilteredFetched(bound []context.Context, filter EnvGroupListFilter) ([]EnvGroupView, error) {
	seen := make(map[string]struct{})
	var out []EnvGroupView
	for _, bctx := range bound {
		groups, err := s.listGroupsFetched(bctx)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			if _, ok := seen[g.ID]; ok || !matchesEnvGroupFilter(g, filter) {
				continue
			}
			seen[g.ID] = struct{}{}
			out = append(out, viewOf(g))
		}
	}
	if out == nil {
		out = []EnvGroupView{}
	}
	return out, nil
}

func matchesEnvGroupFilter(g store.EnvGroup, filter EnvGroupListFilter) bool {
	return (len(filter.Names) == 0 || slices.Contains(filter.Names, g.Name)) &&
		(len(filter.EnvironmentIDs) == 0 || slices.Contains(filter.EnvironmentIDs, g.EnvironmentID)) &&
		core.TimeWindow{Before: filter.CreatedBefore, After: filter.CreatedAfter}.ContainsTime(g.CreatedAt) &&
		core.TimeWindow{Before: filter.UpdatedBefore, After: filter.UpdatedAfter}.ContainsTime(g.UpdatedAt)
}

// pageEnvGroups is the shared GraphQL/MCP/REST paging rule. Callers pass
// requested=false when neither cursor nor limit was supplied, preserving the
// historical complete-list behavior; an explicit page is stable by group id.
// Each caller judges its limit first, a zero reading every row
// (core.ZeroEveryRow).
func pageEnvGroups(groups []EnvGroupView, cursor string, limit int, requested bool) []EnvGroupView {
	return core.StablePage(groups, cursor, limit, requested, func(group EnvGroupView) string { return group.ID })
}

// EnvironmentMembership is the non-secret, narrow projection the Environments
// feature needs to assemble Environment.envGroupIds.
type EnvironmentMembership struct {
	ID            string
	EnvironmentID string
}

// ListEnvironmentMemberships returns one workspace's group-to-Environment
// assignments. It shares ListEnvGroups' exact workspace binding and
// authorization path.
func (s *Service) ListEnvironmentMemberships(ctx context.Context, ownerID string) ([]EnvironmentMembership, error) {
	groups, err := s.listGroups(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]EnvironmentMembership, 0, len(groups))
	for _, g := range groups {
		out = append(out, EnvironmentMembership{ID: g.ID, EnvironmentID: g.EnvironmentID})
	}
	return out, nil
}

// listGroups is the shared workspace-scoped list core: ownerID ("" = the
// caller's default) is bound and authorized, then that workspace's rows are
// read.
func (s *Service) listGroups(ctx context.Context, ownerID string) ([]store.EnvGroup, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	return s.listGroupsFetched(ctx)
}

// listGroupsFetched reads the acting workspace's rows for a caller the adapter
// already authorized (authorizeGroupsOwner): listGroups without its gate.
func (s *Service) listGroupsFetched(ctx context.Context) ([]store.EnvGroup, error) {
	return s.workspaceGroups(ctx)
}

// workspaceGroups reads the acting workspace's rows; its callers have already
// authorized. A caller with no resolvable workspace sees none.
func (s *Service) workspaceGroups(ctx context.Context) ([]store.EnvGroup, error) {
	if err := s.requireGroups(); err != nil {
		return nil, err
	}
	workspace, ok := s.Tenant(ctx)
	if !ok {
		return []store.EnvGroup{}, nil
	}
	return s.Groups.ListEnvGroups(ctx, workspace)
}

// GetEnvGroup returns one group (keys/names + links, no values); ErrForbidden
// for a group belonging to a workspace the caller can't reach. View scope.
func (s *Service) GetEnvGroup(ctx context.Context, gid string) (EnvGroupView, error) {
	g, err := s.authorizeGroup(ctx, core.RelCanView, gid)
	if err != nil {
		return EnvGroupView{}, err
	}
	return viewOf(g), nil
}

// ExportEnvGroup returns a group's display name and env-var key names for
// Blueprint generation (w4/040) — never values. Sensitive scope matches
// GenerateBlueprint's resource gates.
func (s *Service) ExportEnvGroup(ctx context.Context, gid string) (name string, keys []string, err error) {
	g, err := s.authorizeGroup(ctx, core.RelCanViewSensitive, gid)
	if err != nil {
		return "", nil, err
	}
	if err := s.requireValuesAdmin(ctx, g); err != nil {
		return "", nil, err
	}
	if g.Content.State == store.EnvGroupRepairRequired {
		return "", nil, envGroupRestorationFailed()
	}
	if g.Content.State != store.EnvGroupIdle {
		// A save is under way, or one was cut short: the names are the ones it
		// leaves.
		if err := s.withGroupContentRead(ctx, gid, groupBeingChanged(), s.requireValuesAdmin, func(_ context.Context, fresh store.EnvGroup) error {
			g = fresh
			return nil
		}); err != nil {
			return "", nil, err
		}
	}
	view := viewOf(g)
	keys = make([]string, 0, len(view.EnvVars))
	for _, v := range view.EnvVars {
		if v.Key != "" {
			keys = append(keys, v.Key)
		}
	}
	return view.Name, keys, nil
}

// CreateEnvGroup atomically creates a group in req.OwnerID's workspace ("" =>
// the caller's default), optionally populated with vars/files and linked to
// services. Every value, filename, Environment, and service link is validated
// before the id is minted or any state is written. Runtime write failures are
// compensated best-effort across OpenBao, projection Secrets, and App patches;
// validation failures therefore have exactly zero side effects. Manage scope.
func (s *Service) CreateEnvGroup(ctx context.Context, req CreateEnvGroupRequest) (EnvGroupView, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return EnvGroupView{}, err
	}
	if err := s.requireCreateEnvGroupKeyGrants(ctx, req); err != nil {
		return EnvGroupView{}, err
	}
	if req.invalid != nil {
		return EnvGroupView{}, req.invalid
	}
	return s.createEnvGroupRecorded(ctx, "envgroups.CreateEnvGroup", req)
}

// requireCreateEnvGroupKeyGrants enforces scoped API-key grants for composite
// create inputs ahead of any environment/service lookup or mutation
// (w34-routine/056): creating an empty group needs only envgroups.manage, while
// initial values need envgroups.values.set, service links need services.manage,
// and environment placement needs projects.move.
func (s *Service) requireCreateEnvGroupKeyGrants(ctx context.Context, req CreateEnvGroupRequest) error {
	needed := []core.KeyAction{core.KeyEnvGroupsManage}
	if len(req.EnvVars) > 0 || len(req.SecretFiles) > 0 {
		needed = append(needed, core.KeyEnvGroupsValuesSet)
	}
	if len(req.ServiceIDs) > 0 {
		needed = append(needed, core.KeyServicesManage)
	}
	if strings.TrimSpace(req.EnvironmentID) != "" {
		needed = append(needed, core.KeyProjectsMove)
	}
	return s.RequireMissingKeyGrants(ctx, needed...)
}

// createEnvGroupRecorded runs createEnvGroupAuthorized for a verb that
// authorized under WithDeferredAllowedWriteAudit and writes the verb's one
// allowed row once the group exists, naming it: a create refused by
// validation, the quota or a name conflict records none (w4/m321 t012). The
// variables and files it starts with are Render's CreateEnvVarsEvent
// (w9-routine/100).
func (s *Service) createEnvGroupRecorded(ctx context.Context, verb string, req CreateEnvGroupRequest) (EnvGroupView, error) {
	v, err := s.createEnvGroupAuthorized(ctx, req)
	if err != nil {
		return EnvGroupView{}, err
	}
	s.RecordAllowedWrite(ctx, verb, core.RelCanCreate, v.OwnerID, core.EnvGroupTarget(v.ID), v.Name)
	s.RecordEnvGroupContents(ctx, v.OwnerID, v.ID, v.Name,
		core.DiffEnvVars(nil, v.writtenContents.env), core.DiffEnvVars(nil, v.writtenContents.files))
	return v, nil
}

// recordGroupWrite emits one allowed-write audit row after a group mutation
// succeeds, skipped when the caller deferred allowed-write auditing (so an
// enclosing verb records the action instead).
func (s *Service) recordGroupWrite(ctx context.Context, verb string, g store.EnvGroup) {
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, verb, core.RelCanCreate, g.TenantID, core.EnvGroupTarget(g.ID), g.Name)
	}
}

// recordGroupContents is recordGroupWrite for a write to the group's variables
// and secret files: Render's env var events, one row per kind of change.
func (s *Service) recordGroupContents(ctx context.Context, g store.EnvGroup, vars, files core.EnvVarChanges) {
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordEnvGroupContents(ctx, g.TenantID, g.ID, g.Name, vars, files)
	}
}

// createEnvGroupAuthorized is the target-side half shared with CloneEnvGroup.
// Its caller has already bound req.OwnerID and authorized create on that exact
// workspace, so source cloning never needs to reveal values to a client or call
// a second public mutation.
func (s *Service) createEnvGroupAuthorized(ctx context.Context, req CreateEnvGroupRequest) (EnvGroupView, error) {
	req.EnvironmentID = id.EnvironmentStorageID(req.EnvironmentID)
	if err := s.requireGroups(); err != nil {
		return EnvGroupView{}, err
	}
	name, lerr := core.TrimmedLabel(req.Name)
	if lerr != nil {
		return EnvGroupView{}, lerr
	}
	if name == "" {
		return EnvGroupView{}, fmt.Errorf("%w: env group name is required", core.ErrBadRequest)
	}
	workspace, ok := s.Tenant(ctx)
	if !ok {
		return EnvGroupView{}, core.ErrForbidden
	}
	// The named environment answers before the contents (Render's live
	// order), and the contents — pure validation — answer before the quota
	// gate: an invalid variable or secret file gets its own field refusal,
	// not the gate's.
	if err := s.validateEnvironment(ctx, req.EnvironmentID, workspace); err != nil {
		return EnvGroupView{}, err
	}
	env, err := prepareCreateEnv(req.EnvVars)
	if err != nil {
		return EnvGroupView{}, err
	}
	files, err := prepareCreateFiles(req.SecretFiles)
	if err != nil {
		return EnvGroupView{}, err
	}
	// Round-11 #3: per-workspace create quota, checked before the id is minted
	// or any state written — an abuse bound, not a transaction.
	if err := s.envGroupQuota(ctx, workspace); err != nil {
		return EnvGroupView{}, err
	}
	services, links, err := s.prepareCreateServices(ctx, req.ServiceIDs, workspace, req.EnvironmentID)
	if err != nil {
		return EnvGroupView{}, err
	}
	// A taken name fails before any side effect; the unique constraint still
	// decides two creates racing for it (persistCreate's insert).
	if taken, err := s.Groups.EnvGroupNameTaken(ctx, workspace, name); err != nil {
		return EnvGroupView{}, err
	} else if taken {
		return EnvGroupView{}, envGroupNameExists(name, workspace)
	}
	now := s.nowTime()
	g := store.EnvGroup{
		ID: id.New(id.EnvGroup), TenantID: workspace, Name: name, EnvironmentID: req.EnvironmentID,
		ServiceLinks: links, CreatedAt: now, UpdatedAt: now,
	}
	pending, g, err := s.persistCreate(ctx, g, env, files, services)
	if err != nil {
		return EnvGroupView{}, err
	}
	// Each service's feed records the group it gained, as a Link does (w4/563).
	for _, a := range services {
		s.RecordEnvGroupLinkChanged(ctx, a, core.AuditVerbLinkService, g.ID, g.Name)
	}
	view := viewOf(g)
	view.PendingServiceIDs = pending
	written := groupContents{env: env, files: files}
	view.writtenContents = &written
	return view, nil
}

// prepareCreateEnv validates and resolves Render's literal-or-generated input
// before CreateEnvGroup mints an id. Duplicate keys follow the existing
// replace-all semantics: the last declaration wins.
func prepareCreateEnv(vars []CreateEnvVarInput) (map[string]string, error) {
	env := make(map[string]string, len(vars))
	for i, input := range vars {
		key := strings.TrimSpace(input.Key)
		if err := core.CheckEnvKeyAt(i, key); err != nil {
			return nil, err
		}
		hasValue := input.ValueSet || input.Value != ""
		if input.GenerateValue == hasValue {
			return nil, core.InvalidEnvVarValueInput(key)
		}
		value := input.Value
		if err := core.CheckEnvValue(key, value); err != nil {
			return nil, err
		}
		if input.GenerateValue {
			var err error
			value, err = core.GenerateValue()
			if err != nil {
				return nil, err
			}
		}
		env[key] = value
	}
	return env, nil
}

// prepareCreateFiles validates every filename without ever including its
// content in an error. Duplicate names use the final supplied content.
// Render's schema requires content on each item, so one without it is refused,
// never stored as an empty file, as the sparse patch already does (w33/m803).
// A non-empty Content counts as sent without wire presence, so Go-constructed
// inputs (clone, tests) keep working.
func prepareCreateFiles(files []SecretFileView) (map[string]string, error) {
	out := make(map[string]string, len(files))
	for i, input := range files {
		name := strings.TrimSpace(input.Name)
		if err := core.CheckSecretFileNameAt(i, name); err != nil {
			return nil, err
		}
		if !input.ContentSet && input.Content == "" {
			return nil, core.InvalidSecretFileContentInput(input.Name)
		}
		out[name] = input.Content
	}
	return out, nil
}

// prepareCreateServices resolves every serviceId inside the create workspace
// without calling another public verb (and therefore without an authorization
// audit event per service; the create records each service's link once it
// stands, w4/563). It is read-only: all links are proven before any group
// state exists.
func (s *Service) prepareCreateServices(
	ctx context.Context,
	serviceIDs []string,
	workspace string,
	environmentID string,
) ([]*appv1alpha1.App, []string, error) {
	apps := make([]*appv1alpha1.App, 0, len(serviceIDs))
	links := make([]string, 0, len(serviceIDs))
	seen := make(map[string]struct{}, len(serviceIDs))
	checkedEnv := make(map[string]bool)
	for i, raw := range serviceIDs {
		serviceID := strings.TrimSpace(raw)
		if serviceID == "" {
			return nil, nil, core.BadEntry("serviceIds", i, "must be a service id")
		}
		a, err := s.findCreateService(ctx, serviceID, workspace)
		if err != nil {
			// The entry's index, not the id: whatever was pasted there
			// would come back in the error (w34-routine/443).
			return nil, nil, core.AtEntry("serviceIds", i, err)
		}
		key := core.AppPublicID(a)
		if _, ok := seen[key]; ok {
			continue
		}
		env, err := s.serviceEnvironment(ctx, a)
		if err != nil {
			return nil, nil, err
		}
		if err := validateGroupServiceEnvironment(environmentID, key, env); err != nil {
			return nil, nil, err
		}
		// Linking a group to a service in a protected environment changes that
		// service's environment variables, so even a workspace-scoped group
		// needs a workspace Admin (docs/ADR032-environments.md, w31/161).
		if env != "" && !checkedEnv[env] {
			if err := s.requireEnvironmentAdmin(ctx, workspace, env, core.VerbEnvironmentVariables); err != nil {
				return nil, nil, err
			}
			checkedEnv[env] = true
		}
		seen[key] = struct{}{}
		apps = append(apps, a)
		links = append(links, key)
	}
	return apps, links, nil
}

// findCreateService reuses Base's id/name-compatible App resolution, then
// narrows the result to the group workspace. GetApp's resource gate has no
// audit side effect, so the composite create emits its own event and one
// named link row per service, and nothing for the lookups.
func (s *Service) findCreateService(ctx context.Context, serviceID, workspace string) (*appv1alpha1.App, error) {
	a, err := s.GetApp(ctx, core.RelCanCreate, serviceID)
	if err != nil {
		return nil, err
	}
	// A service being deleted cannot join a group: it is absent, as it is to
	// every verb that names it (AuthorizeApp, w8/366).
	if err := core.NotFoundIfDeleting(a); err != nil {
		return nil, err
	}
	if a.Labels[core.LabelTenant] != workspace {
		return nil, core.ErrForbidden
	}
	return a, nil
}

// persistCreate applies the already-validated create plan. The row insert is
// last — the create's commit point — so the group becomes discoverable only
// after its contents, projection Secrets, and service refs exist. Any error —
// the unique name constraint refusing a create that raced another for its name
// included — triggers compensation. A crash before the insert leaves only
// unreferenced maps, which no read reaches.
//
// Each service is linked in the mode an omitted deployMode gives it
// (ownerMode). Rebuilds start only once the row is in; a refused one leaves
// its link staged for the service's next deploy and names the service
// pending.
//
// It returns the ids of services the link did not deploy (rollLinked), so the
// caller can name them on the create result, and the inserted row.
func (s *Service) persistCreate(
	ctx context.Context,
	g store.EnvGroup,
	env, files map[string]string,
	services []*appv1alpha1.App,
) (pending []string, _ store.EnvGroup, err error) {
	if err := secrets.ValidateEnvMapQuota(env); err != nil {
		return nil, store.EnvGroup{}, err
	}
	if err := secrets.ValidateFilesMapQuota(files); err != nil {
		return nil, store.EnvGroup{}, err
	}
	// A brand-new workspace's namespace may not exist yet (the
	// NamespaceReconciler converges it only on its resync tick), so it is
	// ensured before the projection Secrets land there, as every service,
	// Postgres and Key Value create does (w2/026, w4/733).
	if err := s.EnsureWorkspaceNamespace(ctx, g.TenantID); err != nil {
		return nil, store.EnvGroup{}, err
	}
	gid := g.ID
	patched := make([]*appv1alpha1.App, 0, len(services))
	rollback := func(cause error) error {
		cleanupCtx := context.WithoutCancel(ctx)
		var cleanup []error
		for i := len(patched) - 1; i >= 0; i-- {
			before := patched[i]
			var current appv1alpha1.App
			key := client.ObjectKeyFromObject(before)
			if err := s.Client.Get(cleanupCtx, key, &current); err != nil {
				cleanup = append(cleanup, fmt.Errorf("restore service %q: %w", before.Name, err))
				continue
			}
			restored := before.DeepCopy()
			restored.ResourceVersion = current.ResourceVersion
			if err := s.Client.Patch(cleanupCtx, restored, client.MergeFrom(current.DeepCopy())); err != nil {
				cleanup = append(cleanup, fmt.Errorf("restore service %q: %w", before.Name, err))
			}
		}
		for _, name := range []string{envSecretName(gid), filesSecretName(gid)} {
			if err := s.deleteSecret(cleanupCtx, g.TenantID, name); err != nil {
				cleanup = append(cleanup, fmt.Errorf("delete projection Secret %q: %w", name, err))
			}
		}
		if err := s.deleteGroupValues(cleanupCtx, g.TenantID, gid); err != nil {
			cleanup = append(cleanup, fmt.Errorf("delete group %q values: %w", gid, err))
		}
		if len(cleanup) == 0 {
			return cause
		}
		return errors.Join(append([]error{cause}, cleanup...)...)
	}

	canDeploy := true
	if len(services) > 0 {
		var grantErr error
		canDeploy, grantErr = s.KeyGrantAllows(ctx, core.KeyDeploysRun)
		if grantErr != nil {
			return nil, store.EnvGroup{}, grantErr
		}
	}
	if err := s.writeSlot(ctx, g.TenantID, gid, envSlot, env); err != nil {
		return nil, store.EnvGroup{}, rollback(err)
	}
	if err := s.writeSlot(ctx, g.TenantID, gid, filesSlot, files); err != nil {
		return nil, store.EnvGroup{}, rollback(err)
	}
	stamp := s.now()
	var rebuild []*appv1alpha1.App
	for _, a := range services {
		before := a.DeepCopy()
		mode := ownerMode(a, "")
		if !canDeploy && mode != DeployModeNoDeploy {
			mode = DeployModeNoDeploy
		}
		skipped, err := s.rollLinked(ctx, a, stamp, gid, true, mode, store.TriggerConfigChange)
		if err != nil {
			return nil, store.EnvGroup{}, rollback(err)
		}
		if skipped {
			pending = append(pending, core.AppPublicID(a))
		}
		if mode == DeployModeBuildAndDeploy {
			rebuild = append(rebuild, a)
		}
		patched = append(patched, before)
	}
	g.EnvKeys, g.FileNames = slices.Sorted(maps.Keys(env)), slices.Sorted(maps.Keys(files))
	inserted, err := s.Groups.InsertEnvGroup(ctx, g)
	if err != nil {
		if errors.Is(err, store.ErrEnvGroupNameTaken) {
			err = envGroupNameExists(g.Name, g.TenantID)
		}
		return nil, store.EnvGroup{}, rollback(err)
	}
	for _, a := range rebuild {
		if _, err := s.rebuildLinked(ctx, a); err != nil {
			log.Printf("envgroups: create of %s: linked service %s's rebuild was refused, so its link waits for its next deploy: %v", gid, core.AppPublicID(a), err)
			pending = append(pending, core.AppPublicID(a))
		}
	}
	return pending, inserted, nil
}

// SetEnvironmentID assigns or unassigns one group from an Environment, moving
// it only while it is still in expectedEnvironmentID ("" for none), where the
// caller observed it and authorized it leaving: a group another request has
// moved since stays where that request put it, and the move is refused
// (RESOURCE_PLACEMENT_CHANGED), as a datastore's SetEnvironmentID refuses it.
// A non-empty Environment must exist in the group's own workspace; moving a
// group between Environments is a single metadata update. Manage scope.
func (s *Service) SetEnvironmentID(ctx context.Context, gid, expectedEnvironmentID, environmentID string) error {
	expected := id.EnvironmentStorageID(expectedEnvironmentID)
	_, err := s.moveGroup(ctx, "envgroups.SetEnvironmentID", gid, orNone(environmentID), &expected)
	return err
}

// PreflightEnvironmentMove validates moving group gid from
// expectedEnvironmentID to environmentID ("" for workspace scope on either
// side) without mutating metadata or recording an allowed-write audit row
// (w31/498). moveGroup still runs the same checks under the metadata CAS for
// concurrency safety.
func (s *Service) PreflightEnvironmentMove(ctx context.Context, gid, expectedEnvironmentID, environmentID string) error {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	expected := id.EnvironmentStorageID(expectedEnvironmentID)
	environmentID = id.EnvironmentStorageID(environmentID)
	g, err := s.authorizeGroup(ctx, core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if g.EnvironmentID == environmentID {
		return nil
	}
	if err := core.PlacementChanged(g.EnvironmentID, expected); err != nil {
		return err
	}
	if err := s.validateEnvironment(ctx, environmentID, g.TenantID); err != nil {
		return err
	}
	if g.EnvironmentID != "" {
		exit, err := s.ExitGuards.Load(ctx, g.TenantID)
		if err != nil {
			return err
		}
		if err := exit(g.EnvironmentID); err != nil {
			return err
		}
	}
	return s.validateLinkedServiceEnvironments(ctx, g.ServiceLinks, g.EnvironmentID, environmentID)
}

// MoveEnvGroup is the REST/GraphQL/MCP move workflow, from wherever the group
// is. The group id stays pinned throughout and the metadata write happens only
// after every linked service has been validated against the *current* link set
// on each attempt (w4/m97). A nil environmentID takes the group out of its
// environment and a blank one is refused; orNone is for a surface where ""
// means none.
func (s *Service) MoveEnvGroup(ctx context.Context, gid string, environmentID *string) (EnvGroupView, error) {
	return s.moveGroup(ctx, "envgroups.MoveEnvGroup", gid, environmentID, nil)
}

// orNone reads "" as no environment (nil).
func orNone(environmentID string) *string {
	if environmentID == "" {
		return nil
	}
	return &environmentID
}

// moveGroup moves group gid to the environment target names, or out of its own
// for nil; expected, when set, is the environment the group must still be in,
// compared in the metadata CAS.
func (s *Service) moveGroup(ctx context.Context, verb, gid string, target, expected *string) (EnvGroupView, error) {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return EnvGroupView{}, err
	}
	if err := core.BlankEnvironment(target, "take the group out of its environment"); err != nil {
		return EnvGroupView{}, err
	}
	environmentID := id.EnvironmentStorageID(ptr.Deref(target, ""))
	// Staying put places nothing, so it needs no placement check (w3/m281): a
	// Blueprint re-apply of a group already in a protected environment stays
	// open to non-Admins, as Render's Blueprint exception allows.
	if g.EnvironmentID == environmentID {
		return viewOf(g), nil
	}
	moved := func(current string) error {
		if expected == nil {
			return nil
		}
		return core.PlacementChanged(current, *expected)
	}
	if err := moved(g.EnvironmentID); err != nil {
		return EnvGroupView{}, err
	}
	if err := s.validateEnvironment(ctx, environmentID, g.TenantID); err != nil {
		return EnvGroupView{}, err
	}
	exit, err := s.ExitGuards.Load(ctx, g.TenantID)
	if err != nil {
		return EnvGroupView{}, err
	}
	mutated := false
	g, err = s.mutateGroup(ctx, gid, func(cur *store.EnvGroup) error {
		mutated = false
		if cur.EnvironmentID == environmentID {
			return errMetaUnchanged
		}
		if err := moved(cur.EnvironmentID); err != nil {
			return err
		}
		// Checked against the row this write replaces, so a concurrent move
		// cannot hand it an unchecked source (w4/m232).
		if err := exit(cur.EnvironmentID); err != nil {
			return err
		}
		if err := s.validateLinkedServiceEnvironments(ctx, cur.ServiceLinks, cur.EnvironmentID, environmentID); err != nil {
			return err
		}
		cur.EnvironmentID = environmentID
		cur.UpdatedAt = s.nowTime()
		mutated = true
		return nil
	})
	if err != nil {
		return EnvGroupView{}, err
	}
	if mutated {
		s.recordGroupWrite(ctx, verb, g)
	}
	return viewOf(g), nil
}

// DetachEnvironment returns a group still scoped to expectedEnvironmentID to
// workspace scope while that environment is torn down (w4/m187), keeping its
// contents and links. A workspace group links to any service (w8/179), so no
// link blocks the detach. The compare against the expected
// environment leaves a concurrently moved group alone and makes retry a no-op.
func (s *Service) DetachEnvironment(ctx context.Context, gid, expectedEnvironmentID string) error {
	expected := id.EnvironmentStorageID(expectedEnvironmentID)
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if expected == "" || g.EnvironmentID != expected {
		return nil
	}
	mutated := false
	g, err = s.mutateGroup(ctx, gid, func(cur *store.EnvGroup) error {
		mutated = false
		if cur.EnvironmentID != expected {
			return errMetaUnchanged
		}
		cur.EnvironmentID = ""
		cur.UpdatedAt = s.nowTime()
		mutated = true
		return nil
	})
	if err != nil {
		return err
	}
	if mutated {
		s.recordGroupWrite(ctx, "envgroups.DetachEnvironment", g)
	}
	return nil
}

// auditVerbBlueprintMove is the audit verb of a group's move by a sync.
const auditVerbBlueprintMove = "envgroups.SetGroupEnvironment"

// SetGroupEnvironment assigns the named env group to an Environment, or to
// workspace scope for "", satisfying the apps.EnvGroupApplier seam called by the
// Blueprint apply path when a group is declared under
// projects[].environments[].envVarGroups or ungrouped.envVarGroups. It moves
// through moveGroup, so the exit guard and the linked-service checks apply. The
// lookup-by-name is workspace-scoped (the caller's tenant context), matching
// ApplyEnvGroup's contract.
func (s *Service) SetGroupEnvironment(ctx context.Context, name, environmentID string) error {
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return err
	}
	g, found, err := s.findGroupByName(ctx, name)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: env group %q not found", core.ErrNotFound, name)
	}
	_, err = s.moveGroup(ctx, auditVerbBlueprintMove, g.ID, orNone(environmentID), nil)
	return err
}

// RenameEnvGroup updates a group's display name without changing its id,
// contents, links, or materialized Secrets. The name is metadata only, so this
// does not roll linked services; the unique (workspace, name) constraint
// refuses a taken name. Manage scope.
func (s *Service) RenameEnvGroup(ctx context.Context, gid, name string) (EnvGroupView, error) {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return EnvGroupView{}, err
	}
	if name, err = core.TrimmedLabel(name); err != nil {
		return EnvGroupView{}, err
	}
	if name == "" {
		return EnvGroupView{}, fmt.Errorf("%w: env group name is required", core.ErrBadRequest)
	}
	if g.Name == name {
		return viewOf(g), nil
	}
	oldName := g.Name
	mutated := false
	g, err = s.mutateGroup(ctx, gid, func(cur *store.EnvGroup) error {
		mutated = false
		if cur.Name == name {
			return errMetaUnchanged
		}
		if cur.Name != oldName {
			return envGroupMetadataConflict()
		}
		cur.Name = name
		cur.UpdatedAt = s.nowTime()
		mutated = true
		return nil
	})
	if err != nil {
		return EnvGroupView{}, err
	}
	if mutated {
		s.recordGroupWrite(ctx, "envgroups.RenameEnvGroup", g)
	}
	return viewOf(g), nil
}

// GroupRename is s's RenameEnvGroup as the Blueprint sync is wired with
// (w8/382): a sync gives a group it applied, renamed outside the file, its
// declared name back. A function, not a Service method, so the verb sweeps do
// not take it for a verb; the rename records as RenameEnvGroup.
func GroupRename(s *Service) func(ctx context.Context, groupID, name string) error {
	return func(ctx context.Context, groupID, name string) error {
		_, err := s.RenameEnvGroup(ctx, groupID, name)
		return err
	}
}

// DeleteEnvGroup removes the group's row, then unlinks it from every service it
// listed, deletes its projection Secrets, and removes its OpenBao maps. Manage
// scope.
//
// The row goes first so a concurrent link or content writer, whose commit is a
// compare-and-set on the row, finds no group and backs out (w4/m97); the links
// to detach come from the deleted row.
func (s *Service) DeleteEnvGroup(ctx context.Context, gid string) error {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if err := s.requireGroupAdmin(ctx, g, "delete"); err != nil {
		return err
	}
	var deleted store.EnvGroup
	err = s.withGroupLock(ctx, gid, func(ctx context.Context) error {
		fresh, err := s.readGroup(ctx, gid)
		if err != nil {
			return err
		}
		if fresh.EnvironmentID != g.EnvironmentID {
			if err := s.requireGroupAdmin(ctx, fresh, "delete"); err != nil {
				return err
			}
		}
		// Scoped API-key cascade preflight (w34-routine/080): deleting an
		// unlinked group needs only envgroups.manage, whereas detaching live
		// linked services/build sources needs their manage grants (and
		// deploys.run when any linked service will roll out). Re-checked under
		// the content lock ahead of protected-environment checks and row
		// deletion so a concurrent LinkService cannot slip in before delete.
		if err := s.requireDeleteEnvGroupKeyGrants(ctx, fresh); err != nil {
			return err
		}
		// Deleting a workspace-scoped group linked to a protected-environment
		// service detaches and rolls that service, which requires an Admin
		// just like UnlinkService (w31/161). Re-checked under the content lock
		// so a concurrent LinkService cannot slip in before the delete.
		if err := s.requireLinkedServicesAdmin(ctx, fresh); err != nil {
			return err
		}
		deleted, err = s.Groups.DeleteEnvGroup(ctx, gid)
		return err
	})
	if err != nil {
		return contentErr(err, groupErr(err))
	}
	s.recordGroupWrite(ctx, "envgroups.DeleteEnvGroup", deleted)
	// Detach from linked services first (drop the spec refs + roll) so no pod is
	// left referencing a Secret about to be deleted.
	for _, svc := range deleted.ServiceLinks {
		detached, err := s.detach(ctx, gid, svc)
		if err != nil {
			return err
		}
		// Each service's feed records the group it lost, as an Unlink does
		// (w4/563).
		if detached != nil {
			s.RecordEnvGroupLinkChanged(ctx, detached, core.AuditVerbUnlinkService, deleted.ID, deleted.Name)
		}
	}
	if err := s.deleteSecret(ctx, deleted.TenantID, envSecretName(gid)); err != nil {
		return err
	}
	if err := s.deleteSecret(ctx, deleted.TenantID, filesSecretName(gid)); err != nil {
		return err
	}
	return s.deleteGroupValues(ctx, deleted.TenantID, gid)
}

// deleteEnvGroupKeyActions returns the scoped API-key actions required to
// delete g (w34-routine/080): always envgroups.manage, plus services.manage for
// live linked services, buildsources.manage for live linked build sources, and
// deploys.run when any live linked service mounts g and will roll out on delete
// (matching UnlinkService's w34-routine/078 gate). Already-deleted services
// (ErrNotFound) are skipped by detach and need no extra grant.
func (s *Service) deleteEnvGroupKeyActions(ctx context.Context, g store.EnvGroup, relation string) ([]core.KeyAction, error) {
	needed := []core.KeyAction{core.KeyEnvGroupsManage}
	if len(g.ServiceLinks) == 0 {
		return needed, nil
	}
	var needServices, needBuildSources, needDeploys bool
	if s.Client == nil {
		for _, svc := range g.ServiceLinks {
			if id.IsBuildSourceID(svc) {
				needBuildSources = true
			} else {
				needServices = true
			}
		}
	} else {
		appCtx := core.WithBuildSources(core.WithWorkspace(ctx, g.TenantID))
		for _, svc := range g.ServiceLinks {
			a, err := s.GetApp(appCtx, relation, svc)
			if errors.Is(err, core.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if core.IsBuildSource(a) {
				needBuildSources = true
				continue
			}
			needServices = true
			if !a.Spec.Suspended && mountsGroup(a, g.ID) && gatedMode(a) != DeployModeNoDeploy {
				needDeploys = true
			}
		}
	}
	if needServices {
		needed = append(needed, core.KeyServicesManage)
	}
	if needBuildSources {
		needed = append(needed, core.KeyBuildSourcesManage)
	}
	if needDeploys {
		needed = append(needed, core.KeyDeploysRun)
	}
	return needed, nil
}

// requireDeleteEnvGroupKeyGrants enforces deleteEnvGroupKeyActions for scoped
// API keys inside WithEnvGroupContentLock ahead of deleting the group row
// (w34-routine/080). Non-API-key callers and All keys return immediately
// without probing linked apps.
func (s *Service) requireDeleteEnvGroupKeyGrants(ctx context.Context, g store.EnvGroup) error {
	grant, err := s.KeyGrant(ctx)
	if err != nil {
		return err
	}
	if grant.All {
		return nil
	}
	needed, err := s.deleteEnvGroupKeyActions(ctx, g, core.RelCanCreate)
	if err != nil {
		return err
	}
	var missing []core.KeyAction
	for _, a := range needed {
		if !grant.Allows(a) {
			missing = append(missing, a)
		}
	}
	if len(missing) > 0 {
		return core.NewKeyPermissionDeniedError(missing)
	}
	return nil
}

// --- group contents (env vars) ------------------------------------------------

// requireSingleItemRollGrant refuses a scoped API key without deploys.run when
// a single-item or replace-all group write would roll services: those verbs
// always save in SaveModeDeploy, so every linked service rolls once the write
// changes the group (w34-routine/078, as PatchEnvironment's deploy mode). A
// group with no linked service rolls nothing, so env_group_values alone still
// writes it, as a NO_DEPLOY link needs no deploys.run.
func (s *Service) requireSingleItemRollGrant(ctx context.Context, g store.EnvGroup) error {
	if len(g.ServiceLinks) == 0 {
		return nil
	}
	return s.RequireKeyGrant(ctx, core.KeyDeploysRun)
}

// authorizeItemWrite is what a single-item or replace-all write asks of g's
// row, past can_create on its workspace: the Admin role where its values are
// an Admin's (requireValuesAdmin), and the grant to roll its linked services.
func (s *Service) authorizeItemWrite(ctx context.Context, g store.EnvGroup) error {
	if err := s.requireValuesAdmin(ctx, g); err != nil {
		return err
	}
	return s.requireSingleItemRollGrant(ctx, g)
}

// authorizeLockedWrite judges every write of g's contents again on the row it
// found under the content lock: since its first check a service may have been
// linked, or an environment protected. It asks what that check did, but for the
// role only where the values are an Admin's: a save of any other group asks
// OpenFGA and the sign-in service nothing more, and pays one lookup of each
// linked service.
func (s *Service) authorizeLockedWrite(ctx context.Context, g store.EnvGroup, mode SaveMode) error {
	if protected, err := s.valuesProtected(ctx, g); err != nil || protected {
		if err := s.requireValuesAdmin(ctx, g); err != nil {
			return err
		}
	}
	if mode == SaveModeDeploy || mode == SaveModeRebuild {
		return s.requireSingleItemRollGrant(ctx, g)
	}
	return nil
}

// SetEnvGroupVars replaces the group's whole env set, re-materializes the group's
// env Secret, and rolls every linked service when the set changed. Manage scope.
func (s *Service) SetEnvGroupVars(ctx context.Context, gid string, vars []EnvVarView) ([]EnvVarView, error) {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return nil, err
	}
	if err := s.authorizeItemWrite(ctx, g); err != nil {
		return nil, err
	}
	desired := make(map[string]EnvVarView, len(vars))
	for i, v := range vars {
		key := strings.TrimSpace(v.Key)
		if err := core.CheckEnvKeyAt(i, key); err != nil {
			return nil, err
		}
		v.Key = key
		desired[key] = v // retain replace-all's historical last-declaration-wins rule
	}
	var result EnvironmentPatchResult
	err = s.withGroupContent(ctx, gid, nil, func(ctx context.Context, g store.EnvGroup) error {
		if err := s.authorizeLockedWrite(ctx, g, SaveModeDeploy); err != nil {
			return err
		}
		prior, err := s.readGroupContents(ctx, g)
		if err != nil {
			return err
		}
		writes := make([]EnvVarPatch, 0, len(prior.env)+len(desired))
		for _, key := range slices.Sorted(maps.Keys(prior.env)) {
			if _, keep := desired[key]; !keep {
				writes = append(writes, EnvVarPatch{Key: key, Delete: true})
			}
		}
		for _, key := range slices.Sorted(maps.Keys(desired)) {
			v := desired[key]
			writes = append(writes, EnvVarPatch{Key: key, Value: v.Value, ValueSet: v.ValueSet, GenerateValue: v.GenerateValue})
		}
		result, err = s.patchContentsFromSnapshot(ctx, g, prior, EnvironmentPatch{EnvVars: writes, SaveMode: SaveModeDeploy})
		return err
	})
	if err != nil {
		return nil, err
	}
	// A replace that stores what the group already holds rolls nobody (w21/111).
	if err := s.rollIfStored(ctx, g.ID, SaveModeDeploy, result); err != nil {
		return nil, err
	}
	s.recordGroupContents(ctx, g, result.vars, result.files)
	return envKeyViewsFromKeys(result.EnvVarKeys), nil
}

// GetEnvGroupVar reveals one variable's value (sensitive read).
func (s *Service) GetEnvGroupVar(ctx context.Context, gid, key string) (EnvVarView, error) {
	v, g, err := s.envGroupVar(ctx, gid, key)
	if err != nil {
		return EnvVarView{}, err
	}
	s.recordValuesViewed(ctx, g)
	return v, nil
}

// GroupEnvValue reads the named group's variable for a Blueprint
// fromService.envVarKey copy of a service that links it (w4/m742). It is the
// reveal GetEnvGroupVar makes, held to the same checks (can_view_sensitive,
// re-asserted uncached, and the Admin role in a protected environment) and to
// a scoped API key's envgroups.values.view grant, without the view record:
// the copy shows no one the value. ok is false when the group does not set
// key; a group the workspace does not have is ErrNotFound.
func (s *Service) GroupEnvValue(ctx context.Context, name, key string) (string, bool, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyEnvGroupsValues); err != nil {
		return "", false, err
	}
	ids, err := s.GroupIDsByName(ctx)
	if err != nil {
		return "", false, err
	}
	gid, ok := ids[name]
	if !ok {
		return "", false, errGroupNotFound
	}
	// The group was just listed, so a missing one is a key it does not set.
	v, _, err := s.envGroupVar(ctx, gid, key)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return v.Value, true, nil
}

// envGroupVar is GetEnvGroupVar without the view record.
func (s *Service) envGroupVar(ctx context.Context, gid, key string) (EnvVarView, store.EnvGroup, error) {
	g, err := s.authorizeGroup(ctx, core.RelCanViewSensitive, gid)
	if err != nil {
		return EnvVarView{}, store.EnvGroup{}, err
	}
	// codex round-8 #8: per-key reveal — re-assert uncached against the group's
	// owning workspace so a revocation inside PositiveTTL cannot reveal one last
	// value.
	if err := s.authorizeReveal(ctx, g); err != nil {
		return EnvVarView{}, store.EnvGroup{}, err
	}
	var env map[string]string
	err = s.withGroupContentRead(ctx, gid, groupBeingChanged(), s.authorizeReveal, func(ctx context.Context, g store.EnvGroup) error {
		var err error
		env, err = s.getGroupMap(ctx, g.TenantID, envPath(gid))
		return err
	})
	if err != nil {
		return EnvVarView{}, store.EnvGroup{}, err
	}
	v, ok := env[key]
	if !ok {
		return EnvVarView{}, store.EnvGroup{}, core.NotFound("env var")
	}
	return EnvVarView{Key: key, Value: v, ValueSet: true}, g, nil
}

// SetEnvGroupVar adds or updates one variable while preserving every other key,
// then re-materializes the group's env Secret and rolls linked services when the
// write changed the group (a value it already holds rolls nobody, w21/111).
// Manage scope. This is Render's per-key PUT semantics and means clients never
// need to reveal and resubmit the group's other values.
func (s *Service) SetEnvGroupVar(ctx context.Context, gid, key, value string) (EnvVarView, error) {
	return s.setEnvGroupVar(ctx, gid, EnvVarView{Key: key, Value: value, ValueSet: true})
}

// SetEnvGroupVarInput is the literal-or-generated form of SetEnvGroupVar used
// by every public adapter. SetEnvGroupVar remains as the literal compatibility
// seam for existing internal callers.
func (s *Service) SetEnvGroupVarInput(ctx context.Context, gid string, input EnvVarView) (EnvVarView, error) {
	return s.setEnvGroupVar(ctx, gid, input)
}

func (s *Service) setEnvGroupVar(ctx context.Context, gid string, input EnvVarView) (EnvVarView, error) {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return EnvVarView{}, err
	}
	if err := s.authorizeItemWrite(ctx, g); err != nil {
		return EnvVarView{}, err
	}
	key := strings.TrimSpace(input.Key)
	if err := core.CheckEnvKey(key); err != nil {
		return EnvVarView{}, err
	}
	if err := s.putEnvironmentAuthorized(ctx, g, EnvironmentPatch{
		EnvVars:  []EnvVarPatch{{Key: key, Value: input.Value, ValueSet: input.ValueSet, GenerateValue: input.GenerateValue}},
		SaveMode: SaveModeDeploy,
	}); err != nil {
		return EnvVarView{}, err
	}
	return EnvVarView{Key: key}, nil
}

// DeleteEnvGroupVar removes one variable and rolls every linked service. Manage
// scope.
func (s *Service) DeleteEnvGroupVar(ctx context.Context, gid, key string) error {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if err := s.authorizeItemWrite(ctx, g); err != nil {
		return err
	}
	if !slices.Contains(g.EnvKeys, key) {
		return core.NotFound("env var")
	}
	return s.putEnvironmentAuthorized(ctx, g, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: key, Delete: true}}, SaveMode: SaveModeDeploy,
	})
}

// --- group contents (secret files) --------------------------------------------

// authorizeSetEnvGroupFile is SetEnvGroupFile's head for the REST and
// GraphQL adapters, which must judge the content's presence before
// calling the verb: it runs the verb's own checks in its own order
// (authorizeGroup's can_create, the protected-environment admin gate,
// the single-item roll grant) so an unauthorized caller reads the authz
// refusal, never a 400 naming the missing content. The deferred audit
// keeps an allowed head silent — the verb records the one row — while a
// denial is written at once under the verb's own name.
func (s *Service) authorizeSetEnvGroupFile(ctx context.Context, gid string) error {
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), "envgroups.SetEnvGroupFile")
	g, err := s.authorizeGroup(ctx, core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	return s.authorizeItemWrite(ctx, g)
}

// SetEnvGroupFile adds or updates one group secret file (merged), re-materializes
// the group's files Secret, and rolls every linked service when the file
// changed. Manage scope.
func (s *Service) SetEnvGroupFile(ctx context.Context, gid, name, content string) (SecretFileView, error) {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return SecretFileView{}, err
	}
	if err := s.authorizeItemWrite(ctx, g); err != nil {
		return SecretFileView{}, err
	}
	name = strings.TrimSpace(name)
	if err := core.CheckSecretFileName(name); err != nil {
		return SecretFileView{}, err
	}
	if err := s.putEnvironmentAuthorized(ctx, g, EnvironmentPatch{
		SecretFiles: []SecretFilePatch{{Name: name, Content: content, ContentSet: true}}, SaveMode: SaveModeDeploy,
	}); err != nil {
		return SecretFileView{}, err
	}
	return SecretFileView{Name: name}, nil
}

// DeleteEnvGroupFile removes one group secret file (re-materializing the reduced
// set) and rolls linked services. Manage scope.
func (s *Service) DeleteEnvGroupFile(ctx context.Context, gid, name string) error {
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if err := s.authorizeItemWrite(ctx, g); err != nil {
		return err
	}
	if !slices.Contains(g.FileNames, name) {
		return core.NotFound("secret file")
	}
	return s.putEnvironmentAuthorized(ctx, g, EnvironmentPatch{
		SecretFiles: []SecretFilePatch{{Name: name, Delete: true}}, SaveMode: SaveModeDeploy,
	})
}

// GetEnvGroupFile reveals one file's content (sensitive read).
func (s *Service) GetEnvGroupFile(ctx context.Context, gid, name string) (SecretFileView, error) {
	g, err := s.authorizeGroup(ctx, core.RelCanViewSensitive, gid)
	if err != nil {
		return SecretFileView{}, err
	}
	// codex round-9 #7: file content is secret reveal — the same uncached
	// reassertion GetEnvGroupVar (round-8 #8) applies, so a revocation inside
	// PositiveTTL cannot ride a cached positive to one last read.
	if err := s.authorizeReveal(ctx, g); err != nil {
		return SecretFileView{}, err
	}
	var files map[string]string
	err = s.withGroupContentRead(ctx, gid, groupBeingChanged(), s.authorizeReveal, func(ctx context.Context, g store.EnvGroup) error {
		var err error
		files, err = s.getGroupMap(ctx, g.TenantID, filesPath(gid))
		return err
	})
	if err != nil {
		return SecretFileView{}, err
	}
	content, ok := files[name]
	if !ok {
		return SecretFileView{}, core.NotFound("secret file")
	}
	return SecretFileView{Name: name, Content: content}, nil
}

// --- linking ------------------------------------------------------------------

// LinkService links the group to a service: the service's App spec gains the
// group's env + files Secret refs, its pods roll, and the group's link set records
// the service. Idempotent. Manage scope. The group must belong to the SAME
// workspace as the service (w6/m24) — otherwise a caller who can create in their
// own workspace could inject another workspace's group (and its secret values)
// into their own service's Secrets; refused with ErrForbidden, never a silent
// cross-workspace materialization.
//
// mode is how the link reaches the service's running release, Render's
// DeployMode ("" for its default, ownerMode). It reports the deploy or build
// the link started, if any.
func (s *Service) LinkService(ctx context.Context, gid, service string, mode DeployMode) (LinkStarted, error) {
	// Deferred audit (w4/m122): linking is idempotent, so a re-link wrote
	// nothing and still reported "Env group linked" — and the environment-scope
	// check below refuses after authorization. linkFetched records the row once
	// the link is real. The mode is validated there, after both objects
	// authorize, so an unauthorized caller reads 403/404, not 400.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, service)
	if err != nil {
		return LinkStarted{}, err
	}
	if err := s.requireLinkKeyGrant(ctx, a); err != nil {
		return LinkStarted{}, err
	}
	return s.linkFetched(ctx, gid, a, true, mode)
}

// linkFetched is LinkService's post-authorize body, shared with LinkEnvGroup (the
// blueprint seam) so the two link paths authorize + audit exactly once each. It
// appends the group's Secret refs to the already-fetched App, rolls it in mode
// (rollLinked), and records the service in the group's link set by
// compare-and-set so a concurrent link to another service is preserved
// (w4/m97). owner is whether an owner made the link (REST, GraphQL, MCP, the
// dashboard) rather than a Blueprint sync, whose deploy is recorded as the
// sync's (w34-routine/577). It reports the deploy or build the link started.
func (s *Service) linkFetched(ctx context.Context, gid string, a *appv1alpha1.App, owner bool, mode DeployMode) (LinkStarted, error) {
	g, err := s.fetchGroup(ctx, core.RelCanCreate, gid)
	if err != nil {
		return LinkStarted{}, err
	}
	if a.Labels[core.LabelTenant] != g.TenantID {
		return LinkStarted{}, core.ErrForbidden
	}
	// A link materializes every group value inside caller-controlled workload
	// code, so it is a sensitive read even though the API response stays masked.
	// Reassert against the group's own workspace immediately before adding its
	// Secret refs; a write-only OAuth grant or a freshly revoked developer must
	// not turn App control into indirect secret disclosure.
	if err := s.authorizeGroupSensitiveFresh(ctx, g); err != nil {
		return LinkStarted{}, err
	}
	// Guard order: both objects authorized above (the service by the caller,
	// the group here), so the mode is judged only now. Judging it first would
	// answer an unauthorized caller with 400 instead of 403/404. What is
	// judged is the requested mode, before ownerMode resolves it: resolving
	// first would launder an unknown request into NO_DEPLOY on a suspended
	// service or a build source, which the unlink's check of the requested
	// mode refuses. A Blueprint sync passes gatedMode, which always validates.
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return LinkStarted{}, err
	}
	allowed, trigger := DeployModes, store.TriggerBlueprintSync
	if owner {
		allowed, trigger = ownerDeployModes(a), store.TriggerConfigChange
	}
	if err := mode.validate(allowed); err != nil {
		return LinkStarted{}, err
	}
	if owner {
		mode = ownerMode(a, mode)
		if err := s.requireLinkDeployKeyGrant(ctx, a, mode); err != nil {
			return LinkStarted{}, err
		}
	}
	if err = s.withGroupContentRead(ctx, gid, groupWritesInProgress(), s.authorizeGroupSensitiveFresh, func(_ context.Context, fresh store.EnvGroup) error {
		g = fresh
		return nil
	}); err != nil {
		return LinkStarted{}, err
	}
	// Keep the idempotency decision behind the sensitive gate. In particular, a
	// Blueprint re-apply may already control an App linked by an earlier caller;
	// returning before this check would let a write-only caller retain the link
	// while replacing the workload with exfiltration code.
	key := core.AppPublicID(a)
	if slices.Contains(g.ServiceLinks, key) {
		return LinkStarted{}, nil
	}
	serviceEnv, err := s.serviceEnvironment(ctx, a)
	if err != nil {
		return LinkStarted{}, err
	}
	if err := validateGroupServiceEnvironment(g.EnvironmentID, key, serviceEnv); err != nil {
		return LinkStarted{}, err
	}
	// A link adds the group's values to the service's environment variables,
	// which a protected environment keeps to Admins (w4/m594).
	if err := s.requireEnvironmentAdmin(ctx, g.TenantID, serviceEnv, core.VerbEnvironmentVariables); err != nil {
		return LinkStarted{}, err
	}
	// It also hands the service the values, so it asks what viewing them does.
	if err := s.requireValuesAdmin(ctx, g); err != nil {
		return LinkStarted{}, err
	}
	// A DEPLOY_ONLY roll opens its deploy here (rollout.Tracker.Open).
	rollCtx, opened := rollout.WithOpenedDeploy(ctx)
	rollCtx, held := rollout.WithBillingHold(rollCtx)
	if _, err := s.rollLinked(rollCtx, a, s.now(), gid, true, mode, trigger); err != nil {
		return LinkStarted{}, err
	}
	_, err = s.mutateGroup(ctx, gid, func(cur *store.EnvGroup) error {
		if err := validateGroupServiceEnvironment(cur.EnvironmentID, key, serviceEnv); err != nil {
			return err
		}
		if slices.Contains(cur.ServiceLinks, key) {
			return errMetaUnchanged
		}
		cur.ServiceLinks = core.AddString(cur.ServiceLinks, key)
		cur.UpdatedAt = s.nowTime()
		return nil
	})
	if err != nil {
		// Group deleted between App patch and the link commit: detach so the
		// App is not left referencing a group that no longer exists.
		// The undo rolls only a link that rolled; a staged one is unstaged.
		if errors.Is(err, core.ErrNotFound) {
			undo := DeployModeNoDeploy
			if mode == DeployModeDeployOnly {
				undo = DeployModeDeployOnly
			}
			_, _ = s.detachFetched(context.WithoutCancel(ctx), gid, a, undo, trigger)
		}
		return LinkStarted{}, err
	}
	// A link that actually happened: past the already-linked return, past the
	// environment-scope check, and both the App patch and the link commit stuck.
	s.RecordEnvGroupLinkChanged(ctx, a, core.AuditVerbLinkService, g.ID, g.Name)
	// The rebuild comes last, so a refused one leaves the link in place for
	// the service's next deploy, as Render's dashboard reports "Linked …" and
	// then "We weren't able to trigger a deploy" (w4/777).
	if mode == DeployModeBuildAndDeploy {
		return s.rebuildChanged(ctx, a)
	}
	return heldByBilling(held, LinkStarted{DeployID: opened().ID})
}

// rollLinkedService applies mutate to an already-fetched linked service and
// merge-patches it, opening a deploy row when the change rolls a new release
// (w6/m51). Every env-group write that reaches a service's App CR goes through
// here: the group's Secret refs and spec.restartedAt are release identity, so
// the operator rebuilds and redeploys for them exactly as it does for a
// Settings-page edit — and the user is owed the same visible deploy.
//
// The patch is locked (w5/m131): spec.filesFromSecrets is one list a merge
// patch replaces whole, so a write computed from a stale read could drop the
// service's own files reference a secrets write just set. A write that loses
// re-reads the App and applies mutate again.
//
// The release reruns the build the service serves now (selectSavedBuild).
// Behind a deploy in flight the deploy waits for it instead, and nothing is
// released yet (deferServedBuild): stage saves on the App what the waiting
// deploy has to carry, nil when that is all in the group already.
func (s *Service) rollLinkedService(ctx context.Context, a *appv1alpha1.App, trigger string, stage func(*appv1alpha1.App) error, mutate func(*appv1alpha1.App)) error {
	waiting, err := s.deferServedBuild(ctx, a, trigger)
	if err != nil {
		return err
	}
	if waiting == "" {
		return s.Rollout.PatchLocked(ctx, s.Client, a, trigger, func(a *appv1alpha1.App) error {
			mutate(a)
			return s.selectSavedBuild(ctx, a)
		})
	}
	if stage == nil {
		return nil
	}
	if err := rollout.PatchAppLocked(ctx, s.Client, a, stage); err != nil {
		ctx, cancel := groupCleanupContext(ctx)
		defer cancel()
		s.Rollout.CancelServedBuild(ctx, waiting)
		return err
	}
	return nil
}

// deferServedBuild opens a group write's deploy of a as one waiting for the
// deploy in flight, answering its id, or "" when the write releases at once.
// Under Render's default overlap policy, Wait, the deploy in progress finishes
// and the group's then runs what it left live (w34-routine/646): a new image,
// a rollback's, or the older one when that deploy failed.
//
// It releases at once behind a release already written to the App, which waits
// there: the group's takes its place and runs the same code
// (selectSavedBuild), where a waiting deploy would leave a push out. So does
// a service with no live build to rerun, which one group write must not fail
// for, and a static site, which rebuilds; the Tracker holds that rebuild behind
// a rollback in progress (w34-routine/649). A deploy that waits in place of a
// saved setting's also does what that one had to do.
func (s *Service) deferServedBuild(ctx context.Context, a *appv1alpha1.App, trigger string) (string, error) {
	waiting, err := s.Rollout.DeferServedBuild(ctx, a, trigger, true)
	if errors.Is(err, rollout.ErrNoLiveBuild) {
		return "", nil
	}
	return waiting, err
}

// selectSavedBuild makes a group write's release a deploy, not a rebuild:
// like the service's own environment "Save and deploy" (ADR013 w4/m180), it
// reruns the build the service serves with the new group values (w4/708), and
// a prebuilt image never rolls an image override back to its saved tag
// (w4/m418). The group's "Save, rebuild, and deploy" uses RebuildService
// for buildable services. A static site still rebuilds, its environment being
// build-time.
//
// A source-built service with no live build keeps building, since there is
// nothing to rerun and one such service must not fail the whole group write.
//
// A release written while a deploy is still in flight or waiting
// (deferServedBuild, or the workspace's Override policy) runs what that deploy
// runs, as the service's own save does (rollout.Tracker.SelectSavedBuild). A
// source build checks out the commit the
// release pins (spec.buildCommit), so no other code ships. Under Override this
// release cancels a rollback in progress and runs the build it was bringing
// back (w7/127); over an image deploy it reruns the live build (w6/445).
func (s *Service) selectSavedBuild(ctx context.Context, a *appv1alpha1.App) error {
	if err := s.Rollout.SelectSavedBuild(ctx, a); !errors.Is(err, rollout.ErrNoLiveBuild) {
		return err
	}
	return nil
}

// autoDeployGated reports whether a group write must leave this linked
// service's running release alone.
//
// Render: "If you make changes to an environment group (including deleting
// it), Render kicks off a new deploy for every linked service that has
// autodeploys enabled" (render.com/docs/configure-environment-variables,
// fetched 2026-09-14). Turning Auto-Deploy off is an owner opting out of
// releases they did not ask for, and w1/092 found bex shipping one anyway.
//
// The Repo guard is the part Render's sentence does not cover. bex defaults
// spec.autoDeploy to false for an image-backed service purely because there is
// no branch to watch (apps/service.go "off for an image-backed one (no repo to
// rebuild from)"), not because its owner declined anything. Reading that
// default as an opt-out would silently strand every image-backed service on
// stale group values forever — a far worse bug than the one this gate fixes.
// So the gate applies only where Auto-Deploy is a real user-facing toggle with
// Render's on-by-default: a repo-backed service, or one built from a build
// source (ADR097, the cell the dashboard's deploysOnChange already counts as
// off, w1/m700). See the m94 README Decisions.
func autoDeployGated(a *appv1alpha1.App) bool {
	if a == nil {
		return false
	}
	// A build source never deploys from a group change: Render gives it the
	// group "at build time", and a build is triggered separately (w2/m254).
	if core.IsBuildSource(a) {
		return true
	}
	return (a.Spec.Repo != "" || a.Spec.BuildSource != nil) && !a.Spec.AutoDeploy
}

// rollLinked links (link) or unlinks group gid on an already-fetched service
// in mode. DEPLOY_ONLY gives the service the refs and spec.restartedAt in one
// recorded rollout of the build it serves, which the rollout tracker holds for
// the next deploy on a suspended service (w4/m234) and in a workspace under
// billing enforcement, so an unlink, and a group delete's detach, still stand
// there (rollout.WithBillingHold, w22/m1211). Behind a deploy in flight it
// stages the change for the deploy that waits for that one
// (rollLinkedService). Any other mode only stages the change
// (rollout.StageGroupLink): the group's Secret refs are release identity, so
// writing them would make the operator ship a release no deploy row records. The pod keeps serving its current release, and the next
// deploy mints the release that carries the change: the owner's for
// NO_DEPLOY, the build the caller starts once the link is recorded for
// BUILD_AND_DEPLOY (rebuildLinked). trigger is the cause a DEPLOY_ONLY
// rollout's deploy records. It reports whether the change waits for the next
// deploy, so callers can name those services back to the API client.
func (s *Service) rollLinked(ctx context.Context, a *appv1alpha1.App, stamp, gid string, link bool, mode DeployMode, trigger string) (bool, error) {
	stage := func(a *appv1alpha1.App) error {
		rollout.StageGroupLink(a, envSecretName(gid), filesSecretName(gid), link)
		return nil
	}
	if mode != DeployModeDeployOnly {
		return mode == DeployModeNoDeploy, rollout.PatchAppLocked(ctx, s.Client, a, stage)
	}
	ctx, held := rollout.WithBillingHold(ctx)
	if err := s.rollLinkedService(ctx, a, trigger, stage, func(a *appv1alpha1.App) {
		if link {
			a.Spec.EnvFromSecrets = rollout.InsertGroupRef(a.Spec.EnvFromSecrets, envSecretName(gid))
			a.Spec.FilesFromSecrets = rollout.InsertGroupRef(a.Spec.FilesFromSecrets, filesSecretName(gid))
		} else {
			a.Spec.EnvFromSecrets = removeString(a.Spec.EnvFromSecrets, envSecretName(gid))
			a.Spec.FilesFromSecrets = removeString(a.Spec.FilesFromSecrets, filesSecretName(gid))
		}
		rollout.DropStagedGroupLink(a, envSecretName(gid), filesSecretName(gid))
		a.Spec.RestartedAt = stamp
	}); err != nil {
		return false, err
	}
	// a is the App written: on a suspended one, or under billing enforcement,
	// the tracker held the release for the next deploy
	// (rollout.Snapshot.Stamp), so the link is pending.
	return a.Spec.Suspended || held() != nil, nil
}

// UnlinkService reverses LinkService: drop the group's Secret refs from the
// service, roll it in mode (as LinkService's, "" for Render's default), and
// remove it from the group's link set. Idempotent: a service the group neither
// lists nor mounts is left alone, and not restarted. It reports the deploy or
// build the unlink started, if any.
func (s *Service) UnlinkService(ctx context.Context, gid, service string, mode DeployMode) (LinkStarted, error) {
	// Authorize+fetch against the service's OWN workspace (w6/m17) — reused
	// below via detachFetched, so this is the only fetch of `service` UnlinkService
	// makes. detach (DeleteEnvGroup's bulk-unlink path over every linked service,
	// which authorizes once for the GROUP, not per service) still does its own
	// bare GetApp: it records no authorization event per linked service, only
	// the named unlink row each service's feed shows (w4/563).
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, service)
	if errors.Is(err, core.ErrNotFound) {
		return LinkStarted{}, s.dropDeletedLink(ctx, gid, service, err)
	}
	if err != nil {
		return LinkStarted{}, err
	}
	if err := s.requireLinkKeyGrant(ctx, a); err != nil {
		return LinkStarted{}, err
	}
	g, err := s.fetchGroup(ctx, core.RelCanCreate, gid)
	if err != nil {
		return LinkStarted{}, err
	}
	// Linking and unlinking share the same resource-pair invariant. Authorizing
	// each object independently is insufficient for a dual-workspace member:
	// bare service names are workspace-local, so a mismatched pair could detach
	// one workspace's App while mutating another workspace's group metadata.
	if a.Labels[core.LabelTenant] != g.TenantID {
		return LinkStarted{}, core.ErrForbidden
	}
	// Guard order, as in linkFetched: both objects authorized above, so the
	// mode is judged only now — an unauthorized caller reads 403/404, not 400.
	// It stays before the idempotent early return below, so an authorized
	// caller with a bad mode still meets the refusal (and writes nothing).
	if err := mode.validate(ownerDeployModes(a)); err != nil {
		return LinkStarted{}, err
	}
	mode = ownerMode(a, mode)
	if err := s.requireLinkDeployKeyGrant(ctx, a, mode); err != nil {
		return LinkStarted{}, err
	}
	mounted := mountsGroup(a, gid)
	if !mounted && !slices.Contains(g.ServiceLinks, core.AppPublicID(a)) {
		return LinkStarted{}, nil
	}
	// An unlink takes the group's values out of the service's environment
	// variables, which a protected environment keeps to Admins (w4/m594).
	serviceEnv, err := s.serviceEnvironment(ctx, a)
	if err != nil {
		return LinkStarted{}, err
	}
	if err := s.requireEnvironmentAdmin(ctx, g.TenantID, serviceEnv, core.VerbEnvironmentVariables); err != nil {
		return LinkStarted{}, err
	}
	// A DEPLOY_ONLY roll opens its deploy here (rollout.Tracker.Open).
	rollCtx, opened := rollout.WithOpenedDeploy(ctx)
	rollCtx, held := rollout.WithBillingHold(rollCtx)
	if err := s.unlink(rollCtx, g, a, mounted, mode, store.TriggerConfigChange); err != nil {
		return LinkStarted{}, err
	}
	// Last, as a link's: a refused rebuild leaves the unlink for the next
	// deploy.
	if mounted && mode == DeployModeBuildAndDeploy {
		return s.rebuildChanged(ctx, a)
	}
	return heldByBilling(held, LinkStarted{DeployID: opened().ID})
}

// unlink takes g off a, in mode and for trigger when a mounts it, and a out of
// g's links.
func (s *Service) unlink(ctx context.Context, g store.EnvGroup, a *appv1alpha1.App, mounted bool, mode DeployMode, trigger string) error {
	if mounted {
		if _, err := s.detachFetched(ctx, g.ID, a, mode, trigger); err != nil {
			return err
		}
	}
	if err := s.dropLinks(ctx, g.ID, core.AppPublicID(a)); err != nil && !errors.Is(err, core.ErrNotFound) {
		return err
	}
	// A group deleted meanwhile leaves the App detach as the durable outcome.
	s.RecordEnvGroupLinkChanged(ctx, a, core.AuditVerbUnlinkService, g.ID, g.Name)
	return nil
}

// dropDeletedLink drops a link whose service no longer exists (w4/183), on the
// group's own authorization, without which only deleting the whole group could
// clear the row. Ids are never reused, and a group links only services of its
// own workspace, where a caller who may change the group may change them: a
// link equal to an id AuthorizeApp finds nothing at is a deleted service's,
// also where it answers one the caller may not see as missing
// (core.WithUnseenAsMissing). A name keeps the not-found answer, since it may
// be a live service's the caller cannot see.
func (s *Service) dropDeletedLink(ctx context.Context, gid, service string, notFound error) error {
	if !id.IsServiceID(service) {
		return notFound
	}
	g, err := s.fetchGroup(ctx, core.RelCanCreate, gid)
	if err != nil {
		return err
	}
	if !slices.Contains(g.ServiceLinks, service) {
		return notFound
	}
	return s.dropLinks(ctx, gid, service)
}

// detach removes the group's Secret refs from a service and rolls it, tolerating a
// service that no longer exists (a deleted service simply drops from the group).
// A service deleted, or deleted and recreated, since its read is judged again:
// the App now at service is detached if it mounts the group (w5/158). It
// returns the service it detached, or nil when there was nothing to detach, and
// names one whose change waits in withGroupRollout's slot.
func (s *Service) detach(ctx context.Context, gid, service string) (*appv1alpha1.App, error) {
	a, err := s.detachOnce(ctx, gid, service)
	if errors.Is(err, core.ErrServiceReplaced) || apierrors.IsNotFound(err) {
		a, err = s.detachOnce(ctx, gid, service)
	}
	return a, err
}

func (s *Service) detachOnce(ctx context.Context, gid, service string) (*appv1alpha1.App, error) {
	// A link may name a build source (w2/m254); its reference must go too.
	a, err := s.GetApp(core.WithBuildSources(ctx), core.RelCanCreate, service)
	if errors.Is(err, core.ErrNotFound) {
		return nil, nil // a since-deleted service just drops from the group
	}
	if err != nil {
		return nil, err
	}
	if !mountsGroup(a, gid) {
		return nil, nil // whatever the link named, this service does not mount the group
	}
	// A group delete is Render's modify rule ("including deleting it"): only
	// a service with Auto-Deploy on deploys.
	waits, err := s.detachFetched(ctx, gid, a, gatedMode(a), store.TriggerConfigChange)
	if err != nil {
		return nil, err
	}
	if waits {
		rolled := groupRolloutOf(ctx)
		rolled.PendingServiceIDs = append(rolled.PendingServiceIDs, core.AppPublicID(a))
	}
	return a, nil
}

// detachFetched is detach's second half, for a caller (UnlinkService) that
// already holds the App it authorized — reusing it rather than fetching (and
// authorizing, and auditing) a second time. It unlinks in mode, for trigger,
// and reports whether the change waits for the next deploy (rollLinked).
func (s *Service) detachFetched(ctx context.Context, gid string, a *appv1alpha1.App, mode DeployMode, trigger string) (bool, error) {
	return s.rollLinked(ctx, a, s.now(), gid, false, mode, trigger)
}

// rollOne bumps spec.restartedAt on one fetched linked service so it picks up
// the group's changed Secret data (the Secret refs are already on the spec from
// the link).
//
// A service with Auto-Deploy off is left entirely alone: the group's Secret
// already holds the new values, and not touching spec.restartedAt is exactly
// what keeps the running pod on its current release until the owner deploys.
// It reports whether the change waits for the next deploy: skipped for that
// reason, or held because the service was suspended when written.
func (s *Service) rollOne(ctx context.Context, a *appv1alpha1.App, stamp, trigger string) (bool, error) {
	if autoDeployGated(a) {
		return true, nil
	}
	// Behind a deploy in flight there is nothing to stage: the group holds the
	// new values, and the waiting deploy reads them when it runs.
	if err := s.rollLinkedService(ctx, a, trigger, nil, func(a *appv1alpha1.App) {
		a.Spec.RestartedAt = stamp
	}); err != nil {
		return false, err
	}
	// a is the App written: a suspend that landed after the read held the
	// change for the next deploy (rollout.Snapshot.Stamp), so it is pending.
	return a.Spec.Suspended, nil
}

// validateGroupServiceEnvironment is Render's scoping rule: a group with no
// environment links to any service in the workspace, in an environment or not;
// a group scoped to an environment links only to that environment's services
// (w8/179).
func validateGroupServiceEnvironment(groupEnvironment, serviceID, serviceEnvironment string) error {
	if groupEnvironment == "" || serviceEnvironment == groupEnvironment {
		return nil
	}
	return core.NewConflictError(
		"ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH",
		"linked services must have the same Environment scope as the environment group",
		map[string]any{
			"serviceId": serviceID, "serviceEnvironmentId": id.EnvironmentPublicID(serviceEnvironment),
			"targetEnvironmentId": id.EnvironmentPublicID(groupEnvironment),
		},
	)
}

// serviceEnvironment is the environment a's service belongs to: where the
// caller is moving it (core.WithServicePlacement), else the store's row when
// wired, else the App label.
func (s *Service) serviceEnvironment(ctx context.Context, a *appv1alpha1.App) (string, error) {
	if a == nil {
		return "", nil
	}
	if env, moving := core.ServicePlacement(ctx, a.Labels[core.LabelAppID]); moving {
		return env, nil
	}
	if s.ServiceEnvironment != nil {
		env, err := s.ServiceEnvironment(ctx, a.Labels[core.LabelAppID])
		if !errors.Is(err, core.ErrNotFound) {
			return env, err
		}
	}
	return a.Labels[core.LabelEnvironment], nil
}

// StoredServiceEnvironment reports the environment the control-plane store
// holds for the service behind a, falling back to the App label when the
// store is unwired or holds no record for it: the same read the move and
// link guards judge by (serviceEnvironment), exposed so a Blueprint plan
// refuses exactly what the apply refuses instead of judging a label the
// store reconciler has yet to re-stamp.
func (s *Service) StoredServiceEnvironment(ctx context.Context, a *appv1alpha1.App) (string, error) {
	return s.serviceEnvironment(ctx, a)
}

type plannedServiceEnvKey struct{}

type plannedServiceEnv struct {
	environmentID string
	services      map[string]bool
}

// WithPlannedServicesInEnvironment annotates a read-only preflight context
// with services that the same multi-kind request will place in environmentID
// before moving workspace-scoped env groups into that environment. It never
// overrides w1/191's holding check when a group is leaving an existing
// environment.
func WithPlannedServicesInEnvironment(ctx context.Context, environmentID string, serviceIDs []string) context.Context {
	environmentID = id.EnvironmentStorageID(environmentID)
	if environmentID == "" || len(serviceIDs) == 0 {
		return ctx
	}
	m := make(map[string]bool, len(serviceIDs))
	for _, sid := range serviceIDs {
		m[sid] = true
	}
	return context.WithValue(ctx, plannedServiceEnvKey{}, plannedServiceEnv{
		environmentID: environmentID,
		services:      m,
	})
}

// validateLinkedServiceEnvironments refuses a group's move from environment
// from to environmentID ("" for workspace scope on either side). A group
// linked to a service in its environment does not leave it, wherever it is
// going, as Render's server refuses it (w1/191): the service would keep
// another environment's configuration. Otherwise a move into an environment is
// refused while any linked service sits elsewhere. A group without an
// environment links to any service (w8/179), so a move to workspace scope
// strands no other link.
func (s *Service) validateLinkedServiceEnvironments(ctx context.Context, links []string, from, environmentID string) error {
	if from == "" && environmentID == "" {
		return nil
	}
	planned, _ := ctx.Value(plannedServiceEnvKey{}).(plannedServiceEnv)
	var holding, incompatible []string
	for _, serviceID := range links {
		// Linked build sources (w2/m254) count too: one has no environment,
		// so a group it links cannot move into one and strand its link.
		a, err := s.GetApp(core.WithBuildSources(ctx), core.RelCanCreate, serviceID)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		env, err := s.serviceEnvironment(ctx, a)
		if err != nil {
			return err
		}
		if from != "" && env == from {
			holding = append(holding, serviceID)
		}
		effectiveEnv := env
		if from == "" && environmentID != "" && planned.environmentID == environmentID &&
			(planned.services[serviceID] || planned.services[a.Name] || planned.services[a.Labels[core.LabelAppID]]) {
			effectiveEnv = environmentID
		}
		if environmentID != "" && effectiveEnv != environmentID {
			incompatible = append(incompatible, serviceID)
		}
	}
	if len(holding) > 0 {
		return core.NewEnvGroupMoveLinkedServicesError(from, holding)
	}
	if len(incompatible) == 0 {
		return nil
	}
	return core.NewConflictError(
		core.CodeEnvGroupMoveIncompatibleServices,
		"move the linked services to the target Environment or unlink them before moving this group",
		map[string]any{"serviceIds": incompatible, "targetEnvironmentId": id.EnvironmentPublicID(environmentID)},
	)
}

// --- blueprint apply seam (w1/m35) --------------------------------------------

// GroupNames returns the names of the ACTING workspace's existing env groups
// (w6/m24: scoped the same way ListEnvGroups is — a blueprint deploy must not
// see, let alone match against, another workspace's group names). The blueprint
// apply path uses it to pre-flight `fromGroup` references (an unknown group name
// is a per-entry validation error before any resource is written). View scope.
func (s *Service) GroupNames(ctx context.Context) ([]string, error) {
	groups, err := s.GroupIDsByName(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(groups))
	for name := range groups {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

// LinkedGroupNames is the names of the groups a already links, in its link
// order — the order its env Secret refs project into the workload (w8/m64).
// Group identity only: no value is read. A ref no visible group owns is
// returned as itself, so it never matches a declared group name.
func (s *Service) LinkedGroupNames(ctx context.Context, a *appv1alpha1.App) ([]string, error) {
	ids, err := s.GroupIDsByName(ctx) // authorizes before anything is read
	if err != nil || a == nil {
		return nil, err
	}
	bySecret := make(map[string]string, len(ids))
	for name, gid := range ids {
		bySecret[envSecretName(gid)] = name
	}
	refs, _ := rollout.EffectiveGroupSecrets(a)
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		name, ok := bySecret[ref]
		if !ok {
			name = ref // not a visible group: callers treat it as undeclared
		}
		names = append(names, name)
	}
	return names, nil
}

// GroupIDsByName returns the acting workspace's non-secret env-group ids keyed
// by name. It is the narrow read seam Blueprint resource inventories and
// current-state plans need; secret values stay behind the reveal verbs.
func (s *Service) GroupIDsByName(ctx context.Context) (map[string]string, error) {
	groups, err := s.listGroups(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(groups))
	for _, g := range groups {
		out[g.Name] = g.ID
	}
	return out, nil
}

// AuditVerbGroupPlacements is the audit verb of the group-placement read the
// Blueprint protected-placement check makes through GroupPlacements.
const AuditVerbGroupPlacements = "envgroups.GroupPlacements"

// GroupPlacements is s's group-placement read as the Blueprint
// protected-placement check is wired with (w3/m281): each of the acting
// workspace's groups by name, mapped to the environment it is scoped to (""
// for workspace scope), behind the same can_view as GroupIDsByName. A
// function, not a Service method, so the verb sweeps do not take it for a verb.
func GroupPlacements(s *Service) func(ctx context.Context) (map[string]string, error) {
	return func(ctx context.Context) (map[string]string, error) {
		// A closure names no verb, so the check records this function's name (w21/093).
		groups, err := s.listGroups(core.WithAuditVerb(ctx, AuditVerbGroupPlacements), "")
		if err != nil {
			return nil, err
		}
		out := make(map[string]string, len(groups))
		for _, g := range groups {
			out[g.Name] = g.EnvironmentID
		}
		return out, nil
	}
}

// ApplyEnvGroup materializes one blueprint `envVarGroups:` entry (w1/m35),
// keyed by NAME (Render's env groups are name-addressed): create the group if no
// group of that name exists IN THE ACTING WORKSPACE (w6/m24 — findGroupByName is
// workspace-scoped, so a same-named group in another workspace is never matched,
// reused, or overwritten), else reuse it, then reconcile its vars — literals set
// to their declared value (re-synced each apply), generates minted once
// (core.GenerateValue) and thereafter preserved, so a re-sync never re-mints. Keys
// already in the group but absent from the blueprint are retained (Render's
// preservation rule). Idempotent: when the reconciled set already matches, no
// Secret write and no roll of linked services. Manage scope.
//
// A change is owed to the group's linked services, but ApplyEnvGroup does not
// roll them: it returns roll, which the Blueprint apply runs once its own
// service writes are done (w4/633). roll deploys each linked service once,
// recorded as the Blueprint sync, except the services in deployed — those the
// apply already deployed, whose new release reads the group's new values — so
// one sync opens one deploy per service. It keeps the rest of a group save's
// roll: the Auto-Deploy gate, suspended services, build sources, stale links.
// roll is nil when nothing is owed.
//
// entry, when set, is placed before the variables are written (enterFirst), and
// a group the sync creates is created there. A group whose variables stay as
// they are, but are an Admin's now, stays so for the rest of the sync
// (holdGroup).
func (s *Service) ApplyEnvGroup(ctx context.Context, name string, literals map[string]string, generates []string, entry *core.EnvGroupEntry) (roll func(ctx context.Context, deployed map[string]bool) error, err error) {
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return nil, err
	}
	name, err = core.TrimmedLabel(name)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, fmt.Errorf("%w: env group name is required", core.ErrBadRequest)
	}
	if entry == nil {
		entry = &core.EnvGroupEntry{}
	}
	g, found, err := s.findGroupByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if !found {
		workspace, ok := s.Tenant(ctx)
		if !ok {
			return nil, core.ErrForbidden
		}
		// As in createEnvGroupAuthorized: the named environment answers
		// before the declared variables, and they before the quota.
		if err := s.validateEnvironment(ctx, entry.EnvironmentID, workspace); err != nil {
			return nil, err
		}
		inputs := make([]CreateEnvVarInput, 0, len(literals)+len(generates))
		for _, key := range core.SortedKeys(literals) {
			inputs = append(inputs, CreateEnvVarInput{Key: key, Value: literals[key], ValueSet: true})
		}
		for _, key := range generates {
			inputs = append(inputs, CreateEnvVarInput{Key: key, GenerateValue: true})
		}
		env, err := prepareCreateEnv(inputs)
		if err != nil {
			return nil, err
		}
		if err := s.envGroupQuota(ctx, workspace); err != nil {
			return nil, err
		}
		now := s.nowTime()
		// No services to link on a Blueprint-minted group, so nothing can be
		// auto-deploy-gated here.
		_, _, err = s.persistCreate(ctx, store.EnvGroup{
			ID: id.New(id.EnvGroup), TenantID: workspace, Name: name, CreatedAt: now, UpdatedAt: now,
			EnvironmentID: entry.EnvironmentID, SyncHolds: addHolds(nil, entry.Hold),
		}, env, map[string]string{}, nil)
		return nil, err
	}
	var result EnvironmentPatchResult
	changed := false
	err = s.withGroupContent(ctx, g.ID, nil, func(ctx context.Context, g store.EnvGroup) error {
		env, err := s.getGroupMap(ctx, g.TenantID, envPath(g.ID))
		if err != nil {
			return err
		}
		writes, err := blueprintVarWrites(env, literals, generates)
		if err != nil {
			return err
		}
		if len(writes) == 0 {
			return s.holdProtected(ctx, g, entry.Hold)
		}
		if err := s.requireValuesAdmin(ctx, g); err != nil {
			return err
		}
		files, err := s.getGroupMap(ctx, g.TenantID, filesPath(g.ID))
		if err != nil {
			return err
		}
		leave, err := s.enterFirst(ctx, g, entry)
		if err != nil {
			return err
		}
		result, err = s.patchContentsFromSnapshot(ctx, g, groupContents{env: env, files: files}, EnvironmentPatch{EnvVars: writes, SaveMode: SaveModeDeploy})
		changed = err == nil
		if err != nil && !core.VariablesKept(err) {
			leave()
		}
		return err
	})
	if err != nil || !changed || len(result.AffectedServiceIDs) == 0 {
		return nil, err
	}
	return func(ctx context.Context, deployed map[string]bool) error {
		owed := result
		owed.AffectedServiceIDs = slices.DeleteFunc(slices.Clone(result.AffectedServiceIDs), func(serviceID string) bool { return deployed[serviceID] })
		_, err := s.rollGroupPatch(ctx, g.ID, SaveModeDeploy, owed, store.TriggerBlueprintSync)
		return err
	}, nil
}

// enterFirst makes g's variables an Admin's before a sync writes those of the
// protected environment entry names: it holds g (holdGroup), places the services
// that take g with them and, when none does and g is in no protected environment
// yet, g itself. A group its services hold moves after them, as ever
// (SetGroupEnvironment). leave takes back what enterFirst did, for variables
// that were refused.
func (s *Service) enterFirst(ctx context.Context, g store.EnvGroup, entry *core.EnvGroupEntry) (leave func(), err error) {
	hold := entry.Hold
	if entry.EnvironmentID != "" && g.EnvironmentID != entry.EnvironmentID {
		hold.EnvironmentIDs = append(slices.Clone(hold.EnvironmentIDs), entry.EnvironmentID)
	}
	unhold, err := s.holdGroup(ctx, g, hold)
	if err != nil {
		return nil, err
	}
	leave = unhold
	if entry.Services != nil {
		servicesLeave, err := entry.Services(ctx)
		if err != nil {
			unhold()
			return nil, err
		}
		leave = func() { servicesLeave(); unhold() }
	}
	if entry.EnvironmentID == "" || g.EnvironmentID == entry.EnvironmentID {
		return leave, nil
	}
	ctx = core.WithAuditVerb(ctx, auditVerbBlueprintMove) // its caller is the save's closure
	protected, err := s.valuesProtected(ctx, g)
	if err == nil && !protected {
		_, err = s.moveGroup(ctx, auditVerbBlueprintMove, g.ID, &entry.EnvironmentID, &g.EnvironmentID)
	}
	if err != nil {
		leave()
		return nil, err
	}
	if protected {
		return leave, nil
	}
	// No service was placed: the group would be protected by its link.
	return func() {
		defer unhold()
		ctx, cancel := groupCleanupContext(ctx)
		defer cancel()
		if err := s.returnGroup(ctx, g, entry.EnvironmentID); err != nil {
			log.Printf("envgroups: group %s is not back where it was before its variables were refused, which the next sync finishes: %v", g.ID, err)
		}
	}, nil
}

// returnGroup takes g back from the environment entered to the one it was in,
// with the contents it had there, unless it has moved on.
func (s *Service) returnGroup(ctx context.Context, g store.EnvGroup, entered string) error {
	returned := false
	next, err := s.mutateGroup(ctx, g.ID, func(cur *store.EnvGroup) error {
		returned = cur.EnvironmentID == entered
		if !returned {
			return errMetaUnchanged
		}
		cur.EnvironmentID, cur.UpdatedAt = g.EnvironmentID, s.nowTime()
		return s.validateLinkedServiceEnvironments(ctx, cur.ServiceLinks, entered, g.EnvironmentID)
	})
	if err == nil && returned {
		s.recordGroupWrite(ctx, auditVerbBlueprintMove, next)
	}
	return err
}

// blueprintVarWrites is the one diff of a Blueprint group declaration against
// the group's stored variables: ApplyEnvGroup writes exactly these, and
// GroupWritesOwed asks whether there are any, so the plan and the apply
// cannot disagree (w8/376). A literal is written when its key is absent or
// holds another value, a generateValue key only when it is absent.
func blueprintVarWrites(env, literals map[string]string, generates []string) ([]EnvVarPatch, error) {
	writes := make([]EnvVarPatch, 0, len(literals)+len(generates))
	for _, key := range core.SortedKeys(literals) {
		if err := core.CheckEnvKey(key); err != nil {
			return nil, err
		}
		// An absent key reads as "", so presence decides too: a declared
		// empty variable must be written, not mistaken for current (w8/095).
		if current, ok := env[key]; !ok || current != literals[key] {
			writes = append(writes, EnvVarPatch{Key: key, Value: literals[key], ValueSet: true})
		}
	}
	for _, key := range generates {
		if err := core.CheckEnvKey(key); err != nil {
			return nil, err
		}
		if _, ok := env[key]; ok {
			continue // generate-once: an existing value persists across syncs
		}
		writes = append(writes, EnvVarPatch{Key: key, GenerateValue: true})
	}
	return writes, nil
}

// GroupWritesOwed is s's answer to the Blueprint plan's question for an
// existing group: would ApplyEnvGroup(ctx, name, literals, generates) write
// any of its variables (w8/376)? It runs the apply's own diff
// (blueprintVarWrites) and returns no values. Writes the group's variable
// limits refuse once merged with the variables it keeps are refused here
// with the apply's refusal, which names counts, never a value (w22/m1210).
// Whether a declared value matches the stored one is itself a fact about the
// value, so a caller who
// may not read the group's values (no can_view_sensitive, or a key not
// granted them) is refused with core.ErrForbidden, from a probe that records
// nothing; the plan then cannot tell, rather than learning whether a guess
// matched. So is a non-Admin when only Admins view the group's values
// (requireValuesAdmin, w4/m594). A group that does not exist owes its
// creation. A function, not a Service method, so the verb sweeps do not take
// it for a verb.
func GroupWritesOwed(s *Service) func(ctx context.Context, name string, literals map[string]string, generates []string) (bool, error) {
	return func(ctx context.Context, name string, literals map[string]string, generates []string) (bool, error) {
		name, err := core.TrimmedLabel(name)
		if err != nil {
			return false, err
		}
		g, found, err := s.findGroupByName(ctx, name)
		if err != nil {
			return false, err
		}
		if !found {
			return true, nil
		}
		if s.CanDecisionOn(ctx, core.RelCanViewSensitive, core.WorkspaceObject(g.TenantID)).Outcome != core.DecisionAllowed {
			return false, core.ErrForbidden
		}
		if granted, err := s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues); err != nil {
			return false, err
		} else if !granted {
			return false, core.ErrForbidden
		}
		if err := s.requireValuesAdmin(ctx, g); err != nil {
			return false, err
		}
		owed := false
		err = s.withGroupContentRead(ctx, g.ID, groupBeingChanged(), s.authorizeReveal, func(ctx context.Context, g store.EnvGroup) error {
			env, err := s.getGroupMap(ctx, g.TenantID, envPath(g.ID))
			if err != nil {
				return err
			}
			writes, err := blueprintVarWrites(env, literals, generates)
			if err != nil || len(writes) == 0 {
				return err
			}
			owed = true
			next := core.CloneStringMap(env)
			if err := core.ApplyEnvVarPatch(next, writes); err != nil {
				return err
			}
			return secrets.ValidatePatchEnvMapQuota(env, next)
		})
		return owed, err
	}
}

// GroupRollTargets is s's answer to the Blueprint plan's question for an
// existing group whose variables the sync writes: which linked services does
// the roll ApplyEnvGroup returns deploy (w7/115)? It names each by public id,
// judged as rollLink judges it (linkWaits, with rollLink's relation) on the
// group's link set as it stands, and writes nothing. A service that is gone,
// or that the caller may not edit, is left out: the roll deploys neither. A
// group that does not exist links nothing. A function, not a Service method,
// so the verb sweeps do not take it for a verb.
func GroupRollTargets(s *Service) func(ctx context.Context, name string) ([]string, error) {
	return func(ctx context.Context, name string) ([]string, error) {
		name, err := core.TrimmedLabel(name)
		if err != nil {
			return nil, err
		}
		g, found, err := s.findGroupByName(ctx, name)
		if err != nil || !found || s.Client == nil {
			return nil, err
		}
		appCtx := core.WithBuildSources(core.WithWorkspace(ctx, g.TenantID))
		var deployed []string
		for _, serviceID := range g.ServiceLinks {
			a, err := s.GetApp(appCtx, core.RelCanCreate, serviceID)
			if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if waits, err := linkWaits(a, g.ID); err == nil && !waits {
				deployed = append(deployed, core.AppPublicID(a))
			}
		}
		return deployed, nil
	}
}

// LinkEnvGroup links the named group to a service for the blueprint apply path
// (w1/m35's `fromGroup`). Unknown group name is an error (the apply pre-flights
// existence, but this guards the direct call too) — findGroupByName's workspace
// scoping (w6/m24) means a same-named group in another workspace reports as
// unknown here, not linked. Idempotent: an already-linked service is not
// re-patched, so a stack re-apply neither churns the spec nor rolls the pod.
// Manage scope (via LinkService's AuthorizeApp).
//
// Under rollout.WithSaveOnly the link waits, whatever Auto-Deploy says, for the
// release the sync stamps on the service next, so the two are one deploy
// (w36/035).
func (s *Service) LinkEnvGroup(ctx context.Context, name, service string) error {
	// Deferred audit (w4/m122) — the comment this replaces said "authorize (+
	// audit) FIRST", which is exactly the shape that reported an unknown group
	// name as a completed link.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, service)
	if err != nil {
		return err
	}
	g, found, err := s.findGroupByName(ctx, name)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: env group %q does not exist", core.ErrBadRequest, name)
	}
	// Render documents no deploy for a Blueprint's own link, so it keeps
	// the Auto-Deploy gate (w4/m239).
	mode := gatedMode(a)
	if rollout.SaveOnly(ctx) {
		mode = DeployModeNoDeploy
	}
	_, err = s.linkFetched(ctx, g.ID, a, false, mode)
	return err
}

// UnlinkEnvGroup takes back a link LinkEnvGroup made for a release the sync then
// did not stamp, and deploys nothing. A service the group does not link is left
// alone.
func (s *Service) UnlinkEnvGroup(ctx context.Context, name, service string) error {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, service)
	if err != nil {
		return err
	}
	g, found, err := s.findGroupByName(ctx, name)
	if err != nil || !found {
		return err
	}
	mounted := mountsGroup(a, g.ID)
	if !mounted && !slices.Contains(g.ServiceLinks, core.AppPublicID(a)) {
		return nil
	}
	return s.unlink(ctx, g, a, mounted, DeployModeNoDeploy, store.TriggerBlueprintSync)
}

// findGroupByName resolves an env group by its display name WITHIN THE ACTING
// WORKSPACE (Render addresses groups by name; bex stores them by id). w6/m24:
// a name search never matches, and so never reuses or overwrites, another
// workspace's same-named group. Its callers have already authorized.
func (s *Service) findGroupByName(ctx context.Context, name string) (store.EnvGroup, bool, error) {
	if err := s.requireGroups(); err != nil {
		return store.EnvGroup{}, false, err
	}
	workspace, ok := s.Tenant(ctx)
	if !ok {
		return store.EnvGroup{}, false, nil
	}
	g, err := s.Groups.GetEnvGroupByName(ctx, workspace, name)
	if errors.Is(err, store.ErrNotFound) {
		return store.EnvGroup{}, false, nil
	}
	return g, err == nil, err
}

// recordValuesViewed records Render's ViewEnvVarValuesEvent for a read that
// returned g's values (w4/m321).
func (s *Service) recordValuesViewed(ctx context.Context, g store.EnvGroup) {
	s.RecordSecretsViewed(ctx, core.AuditVerbViewEnvVarValues, g.TenantID, core.EnvGroupTarget(g.ID), g.Name)
}

// --- authorization helpers -----------------------------------------------------

// authorizeGroup gates a verb scoped to ONE named group: the group's own
// workspace first (the single audit point every by-id verb has), then the
// group's row via fetchGroup — the AuthorizeApp/AuthorizeLabeled pattern
// (w6/m17). A caller who is admin of their own workspace but merely a viewer of
// (or not a member of) the group's actual owner may not read/reveal/mutate it
// just because they know its id.
func (s *Service) authorizeGroup(ctx context.Context, relation, gid string) (store.EnvGroup, error) {
	ctx, err := s.ScopeByID(ctx, "", s.groupOwner(gid))
	if err != nil {
		return store.EnvGroup{}, err
	}
	if err := s.AuthorizeTarget(ctx, relation, core.EnvGroupTarget(gid)); err != nil {
		return store.EnvGroup{}, err
	}
	return s.fetchGroup(ctx, relation, gid)
}

// groupOwner is authorizeGroup's routing read (w4/m172): the workspace the
// group's row names, so the leading Authorize — the verb's audit point — checks
// the group's own workspace instead of the caller's default. Anything it cannot
// place stays on the default path, where fetchGroup answers.
func (s *Service) groupOwner(gid string) core.ResourceOwner {
	if !id.WellFormed(gid) {
		return nil
	}
	return func(ctx context.Context) ([]string, error) {
		g, err := s.readGroup(ctx, gid)
		if err != nil {
			return nil, nil
		}
		return []string{g.TenantID}, nil
	}
}

// fetchGroup is authorizeGroup's second half, split out for LinkService/
// UnlinkService: they already authorized (and audited) their primary resource —
// the App, via AuthorizeApp — and only need the group-side cross-workspace check
// added, never a second bare Authorize call (which would double the audit event
// TestAuditCoversEveryWriteVerbExactlyOnce guards against).
func (s *Service) fetchGroup(ctx context.Context, relation, gid string) (store.EnvGroup, error) {
	if !id.WellFormed(gid) {
		if err := s.requireGroups(); err != nil {
			return store.EnvGroup{}, err
		}
		return store.EnvGroup{}, errGroupNotFound
	}
	g, err := s.readGroup(ctx, gid)
	if err != nil {
		return store.EnvGroup{}, err
	}
	if err := s.AuthorizeLabeled(ctx, relation, map[string]string{core.LabelTenant: g.TenantID}); err != nil {
		if errors.Is(err, core.ErrNotInNamedWorkspace) {
			err = core.NotInNamedWorkspace("env group")
		}
		return store.EnvGroup{}, err
	}
	return g, nil
}

// authorizeGroupSensitiveFresh is the sink-adjacent, uncached authorization
// shared by direct value reveals and indirect workload materialization. For
// scoped API keys it also enforces core.KeyEnvGroupsValues (envgroups.values.view,
// w34-routine/083) so no path through linkFetched, validateInitialGroup, or
// value reads can expose or materialize group secrets without that grant.
func (s *Service) authorizeGroupSensitiveFresh(ctx context.Context, g store.EnvGroup) error {
	if err := s.AuthorizeFreshOn(ctx, core.RelCanViewSensitive, core.WorkspaceObject(g.TenantID)); err != nil {
		return err
	}
	return s.RequireKeyGrant(ctx, core.KeyEnvGroupsValues)
}

// authorizeReveal is what reading g's values asks of its row, past a cached
// can_view_sensitive on its workspace: the uncached check, and the Admin role
// where they are an Admin's (requireValuesAdmin).
func (s *Service) authorizeReveal(ctx context.Context, g store.EnvGroup) error {
	if err := s.authorizeGroupSensitiveFresh(ctx, g); err != nil {
		return err
	}
	return s.requireValuesAdmin(ctx, g)
}

// --- store + secret helpers ---------------------------------------------------

// viewOf builds a secret-free view solely from the row. A save that is busy or
// needs repair reports its availability without reading or modifying its maps;
// the next content mutation or clone offers it to recovery.
func viewOf(g store.EnvGroup) EnvGroupView {
	view := baseView(g)
	if g.Content.State != store.EnvGroupIdle {
		view.Availability = g.Content.State
		return view
	}
	view.EnvVars = envKeyViewsFromKeys(g.EnvKeys)
	view.SecretFiles = fileNameViewsFromNames(g.FileNames)
	view.Revision = encodeEnvGroupRevision(g.Content.Generation)
	return view
}

// baseView is a group's view without its content names or revision — all a
// group held by a save may show.
func baseView(g store.EnvGroup) EnvGroupView {
	links := g.ServiceLinks
	if links == nil {
		links = []string{}
	}
	return EnvGroupView{
		ID: g.ID, Name: g.Name, OwnerID: g.TenantID, EnvironmentID: id.EnvironmentPublicID(g.EnvironmentID),
		ServiceLinks: links, CreatedAt: timestamp(g.CreatedAt), UpdatedAt: timestamp(g.UpdatedAt),
		EnvVars: []EnvVarView{}, SecretFiles: []SecretFileView{},
		syncHolds: g.SyncHolds,
	}
}

// namesShown answers, for the groups of one answer, whether it may name each
// one's variables and secret files and carry its revision. Render's envGroup
// omits envVars and secretFiles "if the caller doesn't have the permission to
// read the environment group's secret values", so a caller who may not read a
// group's values (valuesReadable) sees it without them on every surface, and
// so does one for whom that cannot be decided.
func (s *Service) namesShown(ctx context.Context) func(EnvGroupView) bool {
	readable := s.valuesReadable(ctx)
	return func(view EnvGroupView) bool { return readable(view).Allowed() }
}

// withheld is view without its variable keys, secret-file names and
// revision, as a group held by a save shows (baseView): what a caller
// namesShown refuses sees.
func withheld(view EnvGroupView) EnvGroupView {
	view.EnvVars, view.SecretFiles, view.Revision, view.writtenContents = []EnvVarView{}, []SecretFileView{}, "", nil
	return view
}

// shown passes a verb's group through as ctx's caller may see it
// (namesShown), so each answer stays one call:
// s.shown(ctx)(s.GetEnvGroup(ctx, id)).
func (s *Service) shown(ctx context.Context) func(EnvGroupView, error) (EnvGroupView, error) {
	return func(view EnvGroupView, err error) (EnvGroupView, error) {
		if err != nil || s.namesShown(ctx)(view) {
			return view, err
		}
		return withheld(view), nil
	}
}

// envGroupQuota refuses a create that would push workspace past its env-group
// cap.
func (s *Service) envGroupQuota(ctx context.Context, workspace string) error {
	_, err := s.envGroupRoom(ctx, workspace, 1)
	return err
}

// envGroupRoom is how many of creates new groups fit under workspace's
// env-group cap and, when fewer than all, the refusal the first past it
// gets. MaxEnvGroups > 0 enables (production wires the env default of 100; 0
// leaves tests uncapped).
func (s *Service) envGroupRoom(ctx context.Context, workspace string, creates int) (int, error) {
	if s.MaxEnvGroups <= 0 {
		return creates, nil
	}
	count, err := s.Groups.CountEnvGroups(ctx, workspace)
	if err != nil {
		return 0, err
	}
	fits := max(min(creates, s.MaxEnvGroups-count), 0)
	if fits == creates {
		return creates, nil
	}
	return fits, core.NewConflictError("ENV_GROUP_LIMIT",
		fmt.Sprintf("workspace already owns %d environment groups (limit %d); delete unused groups or raise the limit", count+fits, s.MaxEnvGroups),
		map[string]any{"count": count + fits, "limit": s.MaxEnvGroups})
}

// GroupCreatesFit is s's answer to a Blueprint plan that creates creates new
// groups in the acting workspace: how many fit under its group limit, and,
// when fewer than all, the refusal ApplyEnvGroup gives the first that does
// not. The apply creates its groups one at a time, so each create's own check
// passed a file whose groups together are past the limit until the first
// past it, after the file's projects, environments and earlier groups were
// written (w22/m1210). Counts only. A function, not a Service method, so the
// verb sweeps do not take it for a verb.
func GroupCreatesFit(s *Service) func(ctx context.Context, creates int) (int, error) {
	return func(ctx context.Context, creates int) (int, error) {
		workspace, ok := s.Tenant(ctx)
		if !ok || creates == 0 {
			return creates, nil
		}
		return s.envGroupRoom(ctx, workspace, creates)
	}
}

// validateEnvironment proves that an optional Environment belongs to the same
// workspace as the group and, through the shared create resolver, admits the
// placement (a protected one needs an Admin, w3/m281). Cross-workspace
// association is always forbidden; an unwired Environments service reports the
// control-plane dependency honestly.
func (s *Service) validateEnvironment(ctx context.Context, environmentID, workspace string) error {
	if environmentID == "" {
		return nil
	}
	if s.Environments != nil {
		_, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, environmentID, workspace)
		return err
	}
	if s.EnvironmentWorkspace == nil {
		return core.ErrWorkspacesUnavailable
	}
	owner, err := s.EnvironmentWorkspace(ctx, environmentID)
	if err != nil {
		return err
	}
	if owner != workspace {
		return core.ErrForbidden
	}
	return nil
}

// upsertSecret creates or replaces a group projection Secret with exactly the
// given data. Group Secrets have no App owner (a group outlives any one service),
// so DeleteEnvGroup removes them explicitly. The workspace is the group's OWNER
// (its row's tenant), never the caller's resolved tenant: an ID-scoped verb
// authorizes against the owning workspace but leaves the caller's
// named-or-default workspace in ctx, so deriving the namespace from ctx would
// write the owner's secret material into the caller's namespace.
func (s *Service) upsertSecret(ctx context.Context, workspace, name string, data map[string]string) error {
	bytesData := make(map[string][]byte, len(data))
	for k, v := range data {
		bytesData[k] = []byte(v)
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: s.envGroupNamespace(workspace)}}
	_, err := controllerutil.CreateOrUpdate(ctx, s.Client, sec, func() error {
		sec.Type = corev1.SecretTypeOpaque
		sec.Data = bytesData
		return nil
	})
	return err
}

// deleteSecret removes one projection Secret from the group's OWNING workspace
// (same owner-workspace rule as upsertSecret).
func (s *Service) deleteSecret(ctx context.Context, workspace, name string) error {
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: s.envGroupNamespace(workspace)}}
	return client.IgnoreNotFound(s.Client.Delete(ctx, sec))
}

// envGroupNamespace is where a group's projection Secrets live: the OWNING
// workspace's own namespace under per-tenant isolation (ADR043), so the linked
// services' pods (all in that one namespace) resolve them via envFrom /
// projected volumes.
func (s *Service) envGroupNamespace(workspace string) string {
	return s.AppNamespace(workspace)
}

// now is the rolling-restart stamp (RFC3339Nano so back-to-back edits differ).
func (s *Service) now() string { return timestamp(s.nowTime()) }

// --- view + validation helpers ------------------------------------------------

func envKeyViewsFromKeys(keys []string) []EnvVarView {
	out := make([]EnvVarView, 0, len(keys))
	for _, key := range keys {
		out = append(out, EnvVarView{Key: key})
	}
	return out
}

func fileNameViewsFromNames(names []string) []SecretFileView {
	out := make([]SecretFileView, 0, len(names))
	for _, name := range names {
		out = append(out, SecretFileView{Name: name})
	}
	return out
}

// removeString returns list without any occurrence of the drop values. It
// clones rather than compacting in place so no caller's retained slice is
// mutated behind its back (the same contract secrets.removeString keeps).
func removeString(list []string, drop ...string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(v string) bool { return slices.Contains(drop, v) })
}

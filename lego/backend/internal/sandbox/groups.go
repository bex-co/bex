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
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Sandbox groups (w22/m311, docs/ADR042-sandbox-cluster-substrate.md
// § Sandbox groups). Every Render sandbox belongs to a group; a group carries a
// concurrency limit, and a sandbox create or resume that would exceed it
// answers 429 (admission.go).

const (
	// RenderMaxSandboxGroups is how many groups Render lets a workspace have
	// (render.com/docs/sandboxes-limits, read 2026-11-10). bex's cap is
	// configurable (BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE); this is its default.
	RenderMaxSandboxGroups = core.SandboxGroupsPerWorkspace
	// RenderMaxGroupConcurrency is Render's ceiling and default for a group's
	// concurrencyLimit, its largest per-group number (10,000 on Scale,
	// render.com/docs/sandboxes-limits, read 2026-12-21; 1,000 until then): a
	// higher value is capped, never refused, and the workspace's plan caps it
	// below that (groupCap). bex's ceiling is configurable
	// (BEX_SANDBOX_MAX_GROUP_CONCURRENCY); this is its default.
	RenderMaxGroupConcurrency = core.MaxConcurrentSandboxes

	maxGroupName = 100
)

// Codes. Where Render's own errorCode vocabulary names the refusal, bex answers
// with that code; the others are bex's, because Render documents none.
const (
	// CodeInvalidSandboxGroupID is Render's `invalid_sandbox_group_id`: an id that
	// is not a well-formed `sbg-` identifier.
	CodeInvalidSandboxGroupID = "invalid_sandbox_group_id"
	// CodeInvalidOwnerID, CodeInvalidLimit and CodeInvalidCursor are Render's
	// `invalid_owner_id` ("the workspace ID is missing or repeated"),
	// `invalid_limit` and `invalid_cursor` ("the cursor is malformed") from the
	// pinned errorCode vocabulary, answered by the REST group list (w22/004).
	CodeInvalidOwnerID = "invalid_owner_id"
	CodeInvalidLimit   = "invalid_limit"
	CodeInvalidCursor  = "invalid_cursor"
	// CodeSandboxGroupLimitReached is Render's `sandbox_group_limit_reached`, a 400:
	// "a sandbox group create, or a sandbox create that needs a new default group,
	// for an owner already at its sandbox group limit" (pinned OpenAPI errorCode).
	CodeSandboxGroupLimitReached = "sandbox_group_limit_reached"
	// CodeSandboxGroupNotFound is a group id that names no group in the workspace.
	CodeSandboxGroupNotFound = core.SandboxGroupNotFoundCode
	// CodeSandboxGroupNameTaken is Render's 409 for a name another group has;
	// Render documents no code for it.
	CodeSandboxGroupNameTaken = "SANDBOX_GROUP_NAME_TAKEN"
	// CodeSandboxGroupNameInvalid refuses an empty, padded, over-long or
	// control-character group name.
	CodeSandboxGroupNameInvalid = "SANDBOX_GROUP_NAME_INVALID"
	// CodeSandboxGroupLimitInvalid refuses a concurrencyLimit below 1 or absent.
	CodeSandboxGroupLimitInvalid = "SANDBOX_GROUP_LIMIT_INVALID"
	// CodeSandboxGroupUpdateEmpty refuses a GraphQL group update that names
	// neither a new name nor a concurrencyLimit (w1/m760).
	CodeSandboxGroupUpdateEmpty = "SANDBOX_GROUP_UPDATE_EMPTY"
	// CodeSandboxGroupRegionInvalid refuses a region other than Render's one.
	CodeSandboxGroupRegionInvalid = "SANDBOX_REGION_INVALID"
	// CodeDefaultSandboxGroupNotDeletable is Render's 409
	// `default_sandbox_group_not_deletable` (CLI v2.36 pkg/sandboxgroup).
	CodeDefaultSandboxGroupNotDeletable = core.DefaultSandboxGroupNotDeletableCode
)

const (
	// groupDeleteRequestTimeout bounds the request's own attempt to finish a
	// delete, inside the server's 30 s write timeout; groupDeleteTimeout bounds
	// a sweeper attempt.
	groupDeleteRequestTimeout = 20 * time.Second
	groupDeleteTimeout        = 2 * time.Minute
	// groupDeleteSweepEvery is how often the sweeper looks, and
	// groupDeleteRetryAfter how long after the last attempt a delete is retried:
	// longer than any attempt, so attempts never overlap.
	groupDeleteSweepEvery = time.Minute
	groupDeleteRetryAfter = 3 * time.Minute
)

// GroupStore is where sandbox groups and each sandbox's group live;
// *store.PGStore implements it. nil (store off) serves no group route, refuses
// a create that names a group, and enforces no concurrency limit.
type GroupStore interface {
	CreateSandboxGroup(ctx context.Context, workspaceID, name, region, environmentID string, concurrencyLimit, maxGroups int) (store.SandboxGroup, error)
	EnsureDefaultSandboxGroup(ctx context.Context, workspaceID string, concurrencyLimit int) (store.SandboxGroup, error)
	DefaultSandboxGroup(ctx context.Context, workspaceID string) (store.SandboxGroup, error)
	SandboxGroups(ctx context.Context, workspaceID string) ([]store.SandboxGroup, error)
	SandboxGroup(ctx context.Context, workspaceID, id string) (store.SandboxGroup, error)
	SandboxGroupWorkspace(ctx context.Context, id string) (string, error)
	UpdateSandboxGroup(ctx context.Context, workspaceID, id string, name *string, limit *int) (store.SandboxGroup, bool, error)
	SetDefaultSandboxGroup(ctx context.Context, workspaceID, id string) (store.SandboxGroup, bool, error)
	MarkSandboxGroupDeleting(ctx context.Context, workspaceID, id string) (store.SandboxGroup, error)
	ClaimStaleSandboxGroupDeletes(ctx context.Context, olderThan time.Duration) ([]store.SandboxGroup, error)
	DeleteSandboxGroup(ctx context.Context, workspaceID, id string) error
	SandboxGroupMembers(ctx context.Context, workspaceID string) (map[string]store.SandboxGroupMember, error)
	WithSandboxAdmission(ctx context.Context, workspaceID string, fn func(store.SandboxAdmission) error) error
	SetSandboxSlotLease(ctx context.Context, workspaceID, sandboxID string, until *time.Time) error
	ReleaseSandboxSlot(ctx context.Context, workspaceID, sandboxID string) error
	PruneSandboxGroupMembers(ctx context.Context, workspaceID string, live []string) error
}

// Group is Render's sandbox group, the shape of the pinned OpenAPI schema.
// EnvironmentID is the public (evm-) id of the project environment the group
// was placed in, null for a group in none (w22/m412, ADR042 § Sandbox groups).
type Group struct {
	ID            string  `json:"id"`
	OwnerID       string  `json:"ownerId"`
	Name          string  `json:"name"`
	Region        string  `json:"region"`
	IsDefault     bool    `json:"isDefault"`
	EnvironmentID *string `json:"environmentId"`
	// ConcurrencyLimit is the effective limit on active sandboxes: the configured
	// value capped by the workspace's per-group number (groupCap).
	ConcurrencyLimit int       `json:"concurrencyLimit"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	// running counts the group's active sandboxes for GraphQL's
	// runningSandboxCount (w1/m658), only when that field is asked for.
	running func(context.Context) (int, error)
	// credentials counts the group's brokered credentials for GraphQL's
	// credentialCount (w1/230), only when that field is asked for.
	credentials func(context.Context) (int, error)
	// deletion counts what a delete takes with the group, for GraphQL's
	// deletionSummary (w6/281), only when that field is asked for.
	deletion func(context.Context) (GroupDeletionSummary, error)
	// shellAccess is GraphQL's permissions.accessShell for the caller
	// (w8-routine/m991).
	shellAccess func(context.Context) ShellPermission
}

// GroupEnvelope wraps a Group for Render's list surface, a cursor-paginated
// `[{sandboxGroup, cursor}]` array.
type GroupEnvelope struct {
	SandboxGroup Group  `json:"sandboxGroup"`
	Cursor       string `json:"cursor"`
}

// CreateGroupRequest is the caller's group create input, and the body of REST's
// POST. OwnerID binds the workspace; Region may be empty, Render's `oregon`, or
// the platform's (validateGroupRegion).
type CreateGroupRequest struct {
	OwnerID string `json:"ownerId,omitempty"`
	Name    string `json:"name"`
	Region  string `json:"region,omitempty"`
	// EnvironmentID places the group in a project environment of the workspace
	// (evm-…; the legacy env-… spelling is accepted), as Render's dashboard does
	// (w22/m412) and Render's SDK v1.10.0 createGroup and CLI v2.38.0
	// `sandbox-groups create --environment` send it (w22/m603).
	EnvironmentID string `json:"environmentId,omitempty"`
	// invalid is a blank environmentId from GraphQL or MCP, refused once the
	// caller is authorized (core.BlankEnvironment).
	invalid error
}

// CodeSandboxGroupsUnavailable is the 503 of a deployment with no control-plane
// store, where groups and their limits cannot be kept.
const CodeSandboxGroupsUnavailable = "SANDBOX_GROUPS_UNAVAILABLE"

func (s *Service) requireGroups() error {
	if s.Groups == nil {
		return core.NewUnavailableError(CodeSandboxGroupsUnavailable, "sandbox groups need the control-plane store", nil)
	}
	return nil
}

// clampLimit applies the platform's ceiling on a group's concurrencyLimit, which
// is Render's rule that a value above it is capped, not refused ("capped by
// Render's limit for this workspace"). With no ceiling (0) a value is capped at
// what the column holds. It is the one place the ceiling is applied: to a
// requested limit, to the one a group starts with, and to a stored one read back.
func (s *Service) clampLimit(limit int) int {
	if c := s.MaxGroupConcurrency; c > 0 {
		return min(limit, c)
	}
	return min(limit, math.MaxInt32)
}

// newGroupLimit is the limit a group starts with: Render's 10,000, or the
// ceiling when that is lower. The workspace's plan caps it on every read
// (effectiveLimit), so a Hobby group reads and is held to 100 and a Pro group
// to 5,000.
func (s *Service) newGroupLimit() int { return s.clampLimit(RenderMaxGroupConcurrency) }

// groupCap is the most active sandboxes one group of workspace may hold: its
// plan's per-group number, Render's "Default concurrent sandboxes per group"
// (core.ConcurrentSandboxes: 100 on Hobby, 5,000 on Pro, 10,000 on Scale and
// Enterprise; w22/039, w41/002), under the platform's ceiling. A group's own
// concurrencyLimit can only lower it. A plan that cannot be read is an error,
// never a guess.
func (s *Service) groupCap(ctx context.Context, workspace string) (int, error) {
	plan, _, err := s.WorkspacePlanOf(ctx, workspace)
	if err != nil {
		return 0, err
	}
	return s.clampLimit(core.ConcurrentSandboxes(plan)), nil
}

// effectiveLimit is the limit a group is held to and reads: its configured
// value capped by its workspace's groupCap. Both are applied on read, so a
// plan change or a lower ceiling moves every group without a rewrite, and a
// limit set above the plan's number takes effect after an upgrade.
func (s *Service) effectiveLimit(g store.SandboxGroup, groupCap int) int {
	return min(s.clampLimit(g.ConcurrencyLimit), groupCap)
}

// viewGroup is groupView with its workspace's groupCap read for it.
func (s *Service) viewGroup(ctx context.Context, g store.SandboxGroup) (Group, error) {
	groupCap, err := s.groupCap(ctx, g.WorkspaceID)
	if err != nil {
		return Group{}, err
	}
	return s.groupView(g, groupCap), nil
}

func (s *Service) groupView(g store.SandboxGroup, groupCap int) Group {
	var environment *string
	if g.EnvironmentID != "" {
		public := ids.EnvironmentPublicID(g.EnvironmentID)
		environment = &public
	}
	return Group{
		ID: g.ID, OwnerID: g.WorkspaceID, Name: g.Name, Region: s.region(), IsDefault: g.IsDefault, EnvironmentID: environment,
		ConcurrencyLimit: s.effectiveLimit(g, groupCap), CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

// validateGroupID refuses an id that is not a sandbox group's: one without its
// shape, or whose xid does not decode, as Render decodes it (w6/395). It never
// repeats what the caller sent (ADR006, w22/m1214).
func validateGroupID(id string) error {
	if ids.Is(ids.SandboxGroup, id) {
		return nil
	}
	return core.NewBadRequestError(CodeInvalidSandboxGroupID,
		fmt.Sprintf("sandbox group id is not well-formed; they look like %s-…", ids.SandboxGroup.Prefix()),
		map[string]any{"field": "sandboxGroupId"})
}

// checkListCursor refuses a cursor that is not a well-formed id of the kind
// the list pages on (a list's cursor is its last item's id); none starts at
// the head. The list verbs run it, so GraphQL and MCP refuse as REST's gate
// does (api.renderCursors), in Render's sentence.
func checkListCursor(cursor string, kind ids.Kind) error {
	if got, ok := ids.KindOf(cursor); cursor != "" && (!ok || got != kind) {
		return InvalidCursorError(cursor)
	}
	return nil
}

// InvalidCursorError is how Render's sandbox group list and a group's builds
// and snapshots refuse a cursor they did not issue, junk, a bare group id and
// another list's cursor alike (read live 2026-12-24, w6/m1165): `invalid
// cursor "<v>"` with invalid_cursor. The value is repeated only when it is
// made of an id's characters (core.IDCharacters, ADR006).
func InvalidCursorError(cursor string) error {
	return core.NewBadRequestError(CodeInvalidCursor, core.SandboxInvalidCursorSentence(cursor), map[string]any{"field": "cursor"})
}

// validateGroupName is the group name rule: Render documents only that a name is
// unique within the workspace, so bex asks for a non-empty, unpadded label with
// no control characters, at most 100 characters.
func validateGroupName(name string) error {
	if labelOK(name, maxGroupName) {
		return nil
	}
	return core.NewBadRequestError(CodeSandboxGroupNameInvalid,
		fmt.Sprintf("sandbox group name must be 1 to %d characters, with no leading or trailing space and no control characters", maxGroupName),
		map[string]any{"field": "name", "maxLength": maxGroupName})
}

// labelOK is the rule for a group's or an imported image's name: non-empty, at
// most max characters, no leading or trailing space, no control characters.
func labelOK(name string, max int) bool {
	return name != "" && strings.TrimSpace(name) == name && utf8.RuneCountInString(name) <= max &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' })
}

// validateGroupRegion accepts a create's region when it is empty, the one
// every group and sandbox reads (s.region), or Render's own `oregon`, the one
// region Render runs sandboxes in and the value Render's clients send.
func (s *Service) validateGroupRegion(region string) error {
	if region == "" || region == store.SandboxGroupRegion || region == s.region() {
		return nil
	}
	supported := []string{s.region()}
	if s.region() != store.SandboxGroupRegion {
		supported = append(supported, store.SandboxGroupRegion)
	}
	return core.NewBadRequestError(CodeSandboxGroupRegionInvalid,
		fmt.Sprintf("sandbox groups run in %s only", s.region()),
		map[string]any{"field": "region", "supported": supported})
}

// CreateGroup adds a group to the caller's workspace, in the project
// environment the request names, if any. The first group created outside an
// environment becomes the workspace's default; one created in an environment
// never does (Render's create-sandbox-group).
func (s *Service) CreateGroup(ctx context.Context, req CreateGroupRequest) (Group, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return Group{}, err
	}
	needed := []core.KeyAction{core.KeySandboxesGroups}
	if strings.TrimSpace(req.EnvironmentID) != "" {
		needed = append(needed, core.KeyProjectsMove)
	}
	if err := s.RequireMissingKeyGrants(ctx, needed...); err != nil {
		return Group{}, err
	}
	if req.invalid != nil {
		return Group{}, req.invalid
	}
	if err := s.requireGroups(); err != nil {
		return Group{}, err
	}
	if err := validateGroupName(req.Name); err != nil {
		return Group{}, err
	}
	if err := s.validateGroupRegion(req.Region); err != nil {
		return Group{}, err
	}
	workspace := s.WorkspaceOrDefault(ctx)
	environment, err := s.placeGroup(ctx, workspace, req.EnvironmentID)
	if err != nil {
		return Group{}, err
	}
	g, err := s.Groups.CreateSandboxGroup(ctx, workspace, req.Name, s.region(), environment, s.newGroupLimit(), s.MaxGroups)
	switch {
	case errors.Is(err, store.ErrSandboxGroupNameTaken):
		return Group{}, groupNameTaken(req.Name)
	case errors.Is(err, store.ErrSandboxGroupLimit):
		return Group{}, s.groupLimitReached()
	case err != nil:
		return Group{}, store.MapError(err)
	}
	return s.viewGroup(ctx, g)
}

// groupNameTaken is the 409 of a create or a rename to a name another live
// group of the workspace has.
func groupNameTaken(name string) error {
	return core.NewConflictError(CodeSandboxGroupNameTaken,
		fmt.Sprintf("a sandbox group named %q already exists in this workspace", name), map[string]any{"field": "name"})
}

// placeGroup resolves the environment a group is created in to its durable id
// ("" for none), through the resolver every resource kind places through, so a
// protected environment needs an Admin (w3/m281). resolveForCreate already
// normalizes foreign-workspace ids to core.NotFound("environment") (w31/195);
// unwrapping ErrNotFound preserves the bare coded NOT_FOUND on GraphQL.
func (s *Service) placeGroup(ctx context.Context, workspace, environmentID string) (string, error) {
	assignment, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, environmentID, workspace)
	switch {
	case err == nil:
		return assignment.ID, nil
	case errors.Is(err, core.ErrNotFound):
		return "", core.NotFound("environment")
	default:
		return "", err
	}
}

// groupLimitReached is Render's `sandbox_group_limit_reached` refusal.
func (s *Service) groupLimitReached() error {
	return core.NewBadRequestError(CodeSandboxGroupLimitReached,
		fmt.Sprintf("this workspace is at its limit of %d sandbox groups", s.MaxGroups),
		map[string]any{"limit": s.MaxGroups})
}

// ListGroups returns the caller's workspace's groups, newest first, one page of
// at most limit after the cursor (Render's default of 20 when limit is zero),
// and the cursor of the next page (empty on the last).
func (s *Service) ListGroups(ctx context.Context, after string, limit int) ([]Group, string, error) {
	if err := s.authorizeList(ctx, "sandbox.ListGroups"); err != nil {
		return nil, "", err
	}
	return s.listGroupsFetched(ctx, after, limit)
}

// listGroupsFetched is ListGroups past its authorization: the GraphQL and
// MCP adapters authorize first (naming the sandbox.ListGroups verb with the
// As seam) so a denied caller reads the refusal, never the limit's 400.
func (s *Service) listGroupsFetched(ctx context.Context, after string, limit int) ([]Group, string, error) {
	if err := s.requireGroups(); err != nil {
		return nil, "", err
	}
	if err := checkListCursor(after, ids.SandboxGroup); err != nil {
		return nil, "", err
	}
	rows, err := s.Groups.SandboxGroups(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, "", store.MapError(err)
	}
	page, next := core.PageNext(rows, after, core.PageLimitOrDefault(limit), func(g store.SandboxGroup) string { return g.ID })
	groupCap, err := s.groupCap(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, "", err
	}
	groups := make([]Group, 0, len(page))
	for _, g := range page {
		groups = append(groups, s.groupView(g, groupCap))
	}
	return groups, next, nil
}

// GetGroup returns one group. With no workspace named it acts in the group's
// own workspace when the caller is a member there; a group the caller cannot
// see answers the same not-found as one that does not exist.
func (s *Service) GetGroup(ctx context.Context, id string) (Group, error) {
	ctx, err := s.scopeGroup(ctx, id)
	if err != nil {
		return Group{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return Group{}, err
	}
	g, err := s.storedGroup(ctx, id)
	if err != nil {
		return Group{}, err
	}
	return s.viewGroup(ctx, g)
}

// GroupUpdate is a change to a group: each field that is set changes, and
// one left nil stays as it is.
type GroupUpdate struct {
	// Name is Render's dashboard rename (updateSandboxGroup's patch, w1/m760).
	Name *string
	// ConcurrencyLimit is the configured limit: a value above the ceiling is
	// capped, not refused.
	ConcurrencyLimit *int
}

// UpdateGroup renames a group, sets its concurrency limit, or both, and
// returns the group with its effective limit. A name follows create's rule and
// one another live group of the workspace has is create's own 409; lowering
// the limit stops no running sandbox: the group simply admits nothing new
// until its active count falls below the limit. Both are checked before
// either is written, and an update that names neither is refused.
//
// Either change needs a workspace Admin (can_manage), and so does an API key,
// whose creator must be one (w2/143). Render's SDK references say updateGroup
// needs Sandbox lifecycle and snapshots: Read & write and "the API key must
// belong to an admin of the associated workspace"
// (render.com/docs/sandboxes-sdk-typescript, sandboxes-sdk-python), and
// Render's dashboard gates its rename with the same single
// SandboxGroupPermissions.updateSandboxGroup permission.
func (s *Service) UpdateGroup(ctx context.Context, id string, update GroupUpdate) (Group, error) {
	ctx, origDefer, err := s.writableGroup(ctx, id, core.RelCanManage)
	if err != nil {
		return Group{}, err
	}
	var clampedLimit *int
	var valErr error
	switch {
	case update.Name == nil && update.ConcurrencyLimit == nil:
		valErr = core.NewBadRequestError(CodeSandboxGroupUpdateEmpty,
			"give the group a new name, a concurrencyLimit, or both", nil)
	default:
		if update.Name != nil {
			valErr = validateGroupName(*update.Name)
		}
		if valErr == nil && update.ConcurrencyLimit != nil {
			if *update.ConcurrencyLimit < 1 {
				valErr = core.NewBadRequestError(CodeSandboxGroupLimitInvalid,
					"concurrencyLimit is required and must be at least 1", map[string]any{"field": "concurrencyLimit", "minimum": 1})
			} else {
				clamped := s.clampLimit(*update.ConcurrencyLimit)
				clampedLimit = &clamped
			}
		}
	}
	if valErr != nil {
		// Verify existence before reporting payload validation errors so missing
		// groups consistently return 404 without adding a round-trip to valid updates.
		if _, err := s.storedGroup(ctx, id); err != nil {
			return Group{}, err
		}
		return Group{}, valErr
	}
	g, changed, err := s.Groups.UpdateSandboxGroup(ctx, s.WorkspaceOrDefault(ctx), id, update.Name, clampedLimit)
	switch {
	case errors.Is(err, store.ErrSandboxGroupNameTaken):
		return Group{}, groupNameTaken(*update.Name)
	case errors.Is(err, store.ErrNotFound):
		return Group{}, core.SandboxGroupNotFound(id)
	case err != nil:
		return Group{}, store.MapError(err)
	}
	if !origDefer && changed {
		s.RecordAllowedWrite(ctx, "sandbox.UpdateGroup", core.RelCanManage, g.WorkspaceID, "", g.Name)
	}
	return s.viewGroup(ctx, g)
}

// SetGroupEnvironment puts a group in a project environment or moves it to
// another one, or, with a nil environmentID, takes it out of the one it is in,
// as Render's SDK setGroupEnvironment does (w22/m603); a blank one is refused,
// since a caller that sends it meant to name one. It is an add to the target,
// or a removal from the environment the group reads. Both go through the
// environment-resources verb REST serves (PlaceGroup), so a protected
// environment on either side needs an Admin and every refusal is REST's.
// Taking a group in no environment out changes nothing. It returns the group
// as it now reads.
func (s *Service) SetGroupEnvironment(ctx context.Context, id string, environmentID *string) (Group, error) {
	ctx, origDefer, err := s.writableGroup(ctx, id, core.RelCanCreate)
	if err != nil {
		return Group{}, err
	}
	if err := core.BlankEnvironment(environmentID, "take the group out of its environment"); err != nil {
		return Group{}, err
	}
	if s.PlaceGroup == nil {
		return Group{}, core.NewUnavailableError(CodeSandboxGroupsUnavailable, "moving a sandbox group needs the environments store", nil)
	}
	g, err := s.storedGroup(ctx, id)
	if err != nil {
		return Group{}, err
	}
	prevEnv := g.EnvironmentID
	switch {
	case environmentID != nil:
		err = s.PlaceGroup(ctx, *environmentID, id, true)
	case g.EnvironmentID != "":
		err = s.PlaceGroup(ctx, g.EnvironmentID, id, false)
	default:
		return s.viewGroup(ctx, g)
	}
	if err != nil {
		return Group{}, err
	}
	if g, err = s.storedGroup(ctx, id); err != nil {
		return Group{}, err
	}
	if !origDefer && g.EnvironmentID != prevEnv {
		s.RecordAllowedWrite(ctx, "sandbox.SetGroupEnvironment", core.RelCanCreate, g.WorkspaceID, "", g.Name)
	}
	return s.viewGroup(ctx, g)
}

// writableGroup is the preamble of a verb that changes a group: scope it,
// authorize the change there at relation with deferred allowed-write auditing
// (so refusals and no-ops emit no allowed row), and check the id.
func (s *Service) writableGroup(ctx context.Context, id, relation string) (context.Context, bool, error) {
	origDefer := core.DefersAllowedWriteAudit(ctx)
	ctx, err := s.scopeGroup(ctx, id)
	if err != nil {
		return ctx, origDefer, err
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(ctx, relation); err != nil {
		return ctx, origDefer, err
	}
	if err := s.requireGroups(); err != nil {
		return ctx, origDefer, err
	}
	return ctx, origDefer, validateGroupID(id)
}

// SetDefaultGroup makes a group its workspace's default (Render's
// `sandbox-groups default set`); a create or an import that names no group
// then uses it. A group in an environment cannot be the default: 409
// default_sandbox_group_not_allowed_in_environment, as Render's
// set-default-sandbox-group answers.
func (s *Service) SetDefaultGroup(ctx context.Context, id string) (Group, error) {
	ctx, origDefer, err := s.writableGroup(ctx, id, core.RelCanCreate)
	if err != nil {
		return Group{}, err
	}
	g, changed, err := s.Groups.SetDefaultSandboxGroup(ctx, s.WorkspaceOrDefault(ctx), id)
	if errors.Is(err, store.ErrNotFound) {
		return Group{}, core.SandboxGroupNotFound(id)
	}
	if errors.Is(err, store.ErrDefaultSandboxGroupInEnvironment) {
		return Group{}, core.SandboxGroupInEnvironmentNotDefault(id)
	}
	if err != nil {
		return Group{}, store.MapError(err)
	}
	if !origDefer && changed {
		s.RecordAllowedWrite(ctx, "sandbox.SetDefaultGroup", core.RelCanCreate, g.WorkspaceID, "", g.Name)
	}
	return s.viewGroup(ctx, g)
}

// guardedGroupDeleter is an optional GroupStore capability (*store.PGStore)
// that re-checks protected-environment and credential-cascade authorization
// under the group's FOR UPDATE row lock before setting deleting_at
// (w34-routine/082).
type guardedGroupDeleter interface {
	MarkSandboxGroupDeletingGuarded(
		ctx context.Context,
		workspaceID, id string,
		guard func(ctx context.Context, g store.SandboxGroup, hasCredentials bool) error,
	) (store.SandboxGroup, error)
}

func (s *Service) requireGroupEnvironmentAdmin(ctx context.Context, g store.SandboxGroup, verb string) error {
	return core.RequireEnvironmentAdmin(ctx, s.Protection, g.EnvironmentID, verb, func() error {
		return s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(g.WorkspaceID))
	})
}

func (s *Service) groupHasCredentials(ctx context.Context, g store.SandboxGroup) (bool, error) {
	if s.Credentials == nil {
		return false, nil
	}
	creds, err := s.Credentials.ListSandboxGroupCredentials(ctx, g.WorkspaceID, g.ID)
	if err != nil {
		return false, store.MapError(err)
	}
	return len(creds) > 0, nil
}

// requireDeleteGroupCredentialsAuth enforces the same gates as
// DeleteGroupCredential when deleting a group cascades its brokered credentials:
// scoped API keys must hold sandboxes.credentials (403 api_key_permission_denied),
// and the caller must hold workspace Admin (can_manage).
func (s *Service) requireDeleteGroupCredentialsAuth(ctx context.Context) error {
	if err := s.RequireMissingKeyGrants(ctx, core.KeySandboxesCredentials); err != nil {
		return err
	}
	return s.AuthorizeAs(ctx, "sandbox.DeleteGroup", core.RelCanManage)
}

// DeleteGroup deletes a group as Render's `sandbox-groups delete` does: it is
// gone from every read at once, its sandboxes are terminated and its imported
// images deleted, and the workspace's default group cannot be deleted. What
// the request cannot finish, the sweeper does.
//
// Deleting a group placed in a protected environment requires a workspace Admin
// (PROTECTED_ENVIRONMENT_ADMIN_REQUIRED), matching CreateGroup and
// SetGroupEnvironment; deleting a group holding credentials additionally
// enforces DeleteGroupCredential's Admin role and sandboxes.credentials API-key
// permission ahead of MarkSandboxGroupDeleting (w34-routine/082).
func (s *Service) DeleteGroup(ctx context.Context, id string) error {
	ctx, origDefer, err := s.writableGroup(ctx, id, core.RelCanCreate)
	if err != nil {
		return err
	}
	g, err := s.storedGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := s.requireGroupEnvironmentAdmin(ctx, g, "delete"); err != nil {
		return err
	}
	hasCreds, err := s.groupHasCredentials(ctx, g)
	if err != nil {
		return err
	}
	usedManage := false
	if hasCreds {
		if err := s.requireDeleteGroupCredentialsAuth(ctx); err != nil {
			return err
		}
		usedManage = true
	}
	workspace := s.WorkspaceOrDefault(ctx)
	var marked store.SandboxGroup
	if guarded, ok := s.Groups.(guardedGroupDeleter); ok {
		marked, err = guarded.MarkSandboxGroupDeletingGuarded(ctx, workspace, id,
			func(txCtx context.Context, locked store.SandboxGroup, lockedHasCreds bool) error {
				if locked.EnvironmentID != "" {
					if err := s.requireGroupEnvironmentAdmin(txCtx, locked, "delete"); err != nil {
						return err
					}
				}
				if lockedHasCreds && !hasCreds {
					if err := s.requireDeleteGroupCredentialsAuth(txCtx); err != nil {
						return err
					}
					usedManage = true
				}
				return nil
			})
	} else {
		marked, err = s.Groups.MarkSandboxGroupDeleting(ctx, workspace, id)
	}
	switch {
	case errors.Is(err, store.ErrSandboxGroupIsDefault):
		return core.NewConflictError(CodeDefaultSandboxGroupNotDeletable,
			fmt.Sprintf("sandbox group %s is the workspace's default and cannot be deleted; make another group the default first (sandbox-groups default set)", id),
			map[string]any{"id": id})
	case errors.Is(err, store.ErrNotFound):
		return core.SandboxGroupNotFound(id)
	case core.IsPublicError(err):
		return err
	case err != nil:
		return store.MapError(err)
	}
	if !origDefer {
		rel := core.RelCanCreate
		if usedManage {
			rel = core.RelCanManage
		}
		s.RecordAllowedWrite(ctx, "sandbox.DeleteGroup", rel, marked.WorkspaceID, "", marked.Name)
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), groupDeleteRequestTimeout)
	defer cancel()
	if err := s.finishGroupDelete(finish, marked); err != nil {
		log.Printf("sandbox groups: finish deleting %s (the sweeper retries): %v", marked.ID, err)
	}
	return nil
}

// finishGroupDelete terminates the group's sandboxes, stops and deletes its
// imported images and removes the group. Every step is idempotent and runs
// even when an earlier one failed, so a retry only repeats what is left; the
// group is removed only when everything else succeeded.
func (s *Service) finishGroupDelete(ctx context.Context, g store.SandboxGroup) error {
	var errs []error
	if err := s.terminateGroupSandboxes(ctx, g); err != nil {
		errs = append(errs, err)
	}
	if s.Images != nil {
		// A pending or running import stops; one that finishes anyway deletes
		// the image it wrote (Images.run).
		if err := s.Images.Store.FailGroupSandboxBuilds(ctx, g.WorkspaceID, g.ID, "its sandbox group was deleted"); err != nil {
			errs = append(errs, err)
		}
		builds, err := s.Images.Store.SandboxBuildIDs(ctx, g.WorkspaceID, g.ID)
		if err == nil {
			err = s.Images.deleteImported(ctx, g.WorkspaceID, builds)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	// After the sandboxes: a capture in flight ends with its source, and its
	// snapshot, like every other of the group, goes with its image.
	if err := s.endGroupSnapshots(ctx, g); err != nil {
		errs = append(errs, err)
	}
	// Purge the group's credential secrets from OpenBao before the group row
	// (and its credential rows by cascade) is removed (ADR122 D3).
	if err := s.purgeGroupCredentials(ctx, g); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return s.Groups.DeleteSandboxGroup(ctx, g.WorkspaceID, g.ID)
}

func (s *Service) purgeGroupCredentials(ctx context.Context, g store.SandboxGroup) error {
	if s.CredentialVault == nil || !s.CredentialVault.enabled() {
		return nil
	}
	var known []store.SandboxCredentialSecretRefEntry
	if s.Credentials != nil {
		refs, err := s.Credentials.ListSandboxGroupCredentialSecretRefs(ctx, g.WorkspaceID, g.ID)
		if err != nil {
			return fmt.Errorf("list sandbox group credential secret refs: %w", err)
		}
		known = refs
	}
	return s.CredentialVault.DeleteGroupPrefix(ctx, g.WorkspaceID, g.ID, known)
}

// terminateGroupSandboxes terminates every live or in-flight creating sandbox
// bound to the group.
func (s *Service) terminateGroupSandboxes(ctx context.Context, g store.SandboxGroup) error {
	members, err := s.Groups.SandboxGroupMembers(ctx, g.WorkspaceID)
	if err != nil {
		return err
	}
	bound := false
	for _, m := range members {
		if m.GroupID == g.ID {
			bound = true
			break
		}
	}
	var creating []store.SandboxRecord
	if s.Records != nil {
		if creating, err = s.Records.CreatingSandboxes(ctx, g.WorkspaceID); err != nil {
			return err
		}
	}
	// The group's sandboxes found creating, each with whether its record has
	// ended.
	creatingInGroup := make(map[string]bool)
	var errs []error
	// End the creates in flight BEFORE listing OpenSandbox. One this ends is
	// removed by its own create (endCreate) without billing; one that settled
	// first is in the Client.List scan below and ends there as any live one.
	for _, r := range creating {
		box, rerr := s.recordView(r)
		if rerr != nil {
			errs = append(errs, rerr)
			continue
		}
		m, isMember := members[r.SandboxID]
		if (!isMember || m.GroupID != g.ID) && box.SandboxGroupID != g.ID {
			continue
		}
		if r.TerminatedAt != nil {
			creatingInGroup[r.SandboxID] = true
			continue
		}
		ended, err := s.endCreating(ctx, g.WorkspaceID, box, systemCause)
		if err == nil && !ended {
			var latest store.SandboxRecord
			latest, err = s.Records.GetSandboxRecord(ctx, g.WorkspaceID, r.SandboxID)
			ended = latest.TerminatedAt != nil
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("terminate creating %s: %w", r.SandboxID, err))
		}
		creatingInGroup[r.SandboxID] = ended
	}
	if (!bound && len(creatingInGroup) == 0) || !s.enabled() {
		return errors.Join(errs...)
	}
	key, err := s.agentSessionKey(ctx, g.WorkspaceID)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	live, err := s.Client.List(ctx, key)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, raw := range live {
		id := canonicalID(raw)
		m, isMember := members[id]
		ended, wasCreating := creatingInGroup[id]
		if ((!isMember || m.GroupID != g.ID) && !wasCreating) || mapOpenSandboxStatus(raw.Status.State) == StatusTerminated {
			continue
		}
		if err := s.clientTerminate(ctx, key, raw); err != nil && !errors.Is(err, errOpenSandboxNotFound) {
			errs = append(errs, fmt.Errorf("terminate %s: %w", id, err))
			continue
		}
		if ended {
			// Its end is recorded, its slot and holds given back; a poll may
			// have metered what its create made meanwhile.
			s.meterTerminated(ctx, raw)
			continue
		}
		s.endTerminated(ctx, g.WorkspaceID, raw)
	}
	return errors.Join(errs...)
}

// RunGroupDeleteSweeper finishes, every minute, the group deletes a request
// could not (an OpenSandbox or registry outage, a bex-api restart).
func (s *Service) RunGroupDeleteSweeper(ctx context.Context) {
	if s.Groups == nil {
		return
	}
	core.Poll(ctx, "sandbox-group-deletes", groupDeleteSweepEvery, func(ctx context.Context) error {
		return s.sweepGroupDeletes(ctx, groupDeleteRetryAfter)
	})
}

// sweepGroupDeletes claims and finishes every group delete last attempted at
// least olderThan ago.
func (s *Service) sweepGroupDeletes(ctx context.Context, olderThan time.Duration) error {
	groups, err := s.Groups.ClaimStaleSandboxGroupDeletes(ctx, olderThan)
	if err != nil {
		return err
	}
	for _, g := range groups {
		attempt, cancel := context.WithTimeout(ctx, groupDeleteTimeout)
		err := s.finishGroupDelete(attempt, g)
		cancel()
		if err != nil {
			log.Printf("sandbox groups: finish deleting %s: %v", g.ID, err)
		}
	}
	return nil
}

// storedGroup loads one group of the request's workspace after the caller was
// authorized there.
func (s *Service) storedGroup(ctx context.Context, id string) (store.SandboxGroup, error) {
	if err := s.requireGroups(); err != nil {
		return store.SandboxGroup{}, err
	}
	return s.loadGroup(ctx, s.WorkspaceOrDefault(ctx), id)
}

// loadGroup reads one group of a workspace by id. A malformed id is Render's
// invalid_sandbox_group_id; an id the workspace does not hold, unused or another
// workspace's, is the same not-found.
func (s *Service) loadGroup(ctx context.Context, workspace, id string) (store.SandboxGroup, error) {
	if err := validateGroupID(id); err != nil {
		return store.SandboxGroup{}, err
	}
	g, err := s.Groups.SandboxGroup(ctx, workspace, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.SandboxGroup{}, core.SandboxGroupNotFound(id)
	}
	if err != nil {
		return store.SandboxGroup{}, store.MapError(err)
	}
	return g, nil
}

// scopeGroup resolves the workspace a by-id group verb acts in: an explicit
// workspace decides as before, otherwise the group's own does, so a member of
// several workspaces reaches a group by id as Render's by-id routes (which take
// no owner) allow. A group held in no workspace the caller belongs to, like one
// that does not exist, stays on the default path and answers not-found.
func (s *Service) scopeGroup(ctx context.Context, id string) (context.Context, error) {
	return s.ScopeByVisibleID(ctx, "", s.groupOwner(id))
}

// groupOwner is the unscoped routing read behind scopeGroup. It only routes:
// the verb still authorizes and loads the group in the workspace it picks.
func (s *Service) groupOwner(id string) core.ResourceOwner {
	return func(ctx context.Context) ([]string, error) {
		if s.Groups == nil || validateGroupID(id) != nil {
			return nil, nil
		}
		return store.OwnerWorkspaces(s.Groups.SandboxGroupWorkspace(ctx, id))
	}
}

// registerGroupREST mounts Render's sandbox-group routes: the four of the
// public OpenAPI and CLI v2.36's delete and default set (w2/m359).
func (s *Service) registerGroupREST(mux *http.ServeMux) {
	s.handle(mux, "POST /v1/sandbox-groups", func(w http.ResponseWriter, r *http.Request) {
		var req CreateGroupRequest
		r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		if owner := r.URL.Query().Get("ownerId"); owner != "" {
			req.OwnerID = owner
		}
		g, err := s.CreateGroup(r.Context(), req)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, g)
	})
	s.handle(mux, "GET /v1/sandbox-groups", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		after, limit := core.PageParams(query)
		groups, _, err := s.ListGroups(core.WithWorkspace(r.Context(), query.Get("ownerId")), after, limit)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		envelopes := make([]GroupEnvelope, 0, len(groups))
		for _, g := range groups {
			envelopes = append(envelopes, GroupEnvelope{SandboxGroup: g, Cursor: g.ID})
		}
		core.WriteJSON(w, http.StatusOK, envelopes)
	})
	s.handle(mux, "GET /v1/sandbox-groups/{sandboxGroupId}", func(w http.ResponseWriter, r *http.Request) {
		g, err := s.GetGroup(r.Context(), r.PathValue("sandboxGroupId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, g)
	})
	s.handle(mux, "PATCH /v1/sandbox-groups/{sandboxGroupId}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			// A pointer so an absent value is refused, not read as 0.
			ConcurrencyLimit *int `json:"concurrencyLimit"`
		}
		r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		// Render's public update takes the limit alone, so REST sends it
		// always: an absent one is refused as a limit below 1 is.
		limit := 0
		if body.ConcurrencyLimit != nil {
			limit = *body.ConcurrencyLimit
		}
		g, err := s.UpdateGroup(r.Context(), r.PathValue("sandboxGroupId"), GroupUpdate{ConcurrencyLimit: &limit})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, g)
	})
	s.handle(mux, "DELETE /v1/sandbox-groups/{sandboxGroupId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DeleteGroup(r.Context(), r.PathValue("sandboxGroupId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	s.handle(mux, "POST /v1/sandbox-groups/{sandboxGroupId}/set-default", func(w http.ResponseWriter, r *http.Request) {
		g, err := s.SetDefaultGroup(r.Context(), r.PathValue("sandboxGroupId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, g)
	})
}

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

package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	mathrand "math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/publichost"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Typed resource ids ("tea-…"/"srv-…"/"cdm-…") are minted through the one id
// package (docs/ADR020-identifiers.md) — never hand-concatenated here, so the format
// and its DNS-safety stay guarded in one place. A rename never breaks a
// reference because ids, not names, are the keys (docs/ADR009-postgresql-management.md §4).

// MaxReplicas is the shared upper bound on an App's replica count, enforced by
// both the create path (store/api.go) and the apps scale verb so the two can't
// disagree about what a valid App is. The lower bounds legitimately differ
// (create treats 0 as "default 1"; scale rejects 0 — see apps.Service.Scale).
// The value is the CRD/operator ceiling (types.MaxReplicas) so autoscaling,
// explicit scale, and create cannot drift from what Kubernetes will admit.
const MaxReplicas = appv1alpha1.MaxReplicas

// Error taxonomy shared by the store and the API: the store classifies
// Postgres failures into these, the API maps them to status codes
// (ErrInvalid→400, ErrNotFound→404, ErrConflict→409).
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
	ErrInvalid  = errors.New("invalid")
	// ErrAccountDeletionPending is returned by membership writers after they
	// serialize with a newly committed account-deletion intent.
	ErrAccountDeletionPending = errors.New("account deletion pending")
	// ErrWorkspaceDeleting refuses seating someone in a workspace that is being
	// deleted (refuseDeletingTenant). It is an ErrNotFound, as a workspace that
	// is already gone answers.
	ErrWorkspaceDeleting = fmt.Errorf("workspace is being deleted: %w", ErrNotFound)
	// ErrWorkspaceGone reports that a write lost a race with the workspace's own
	// deletion: the row it would have referenced is already gone. It is narrower
	// than ErrNotFound on purpose — callers acknowledge it as a no-op instead of
	// retrying, so only the writes that can genuinely lose that race may return
	// it. Today that is the Stripe lifecycle path, whose events are emitted by
	// the deletion itself (see verifyBillingProviderMapping).
	ErrWorkspaceGone = errors.New("workspace no longer exists")
)

// OwnerWorkspaces adapts a by-id routing read that finds one workspace to
// core.ResourceOwner's shape: a missing row is no owner, not an error.
func OwnerWorkspaces(workspace string, err error) ([]string, error) {
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return []string{workspace}, nil
}

// MapError translates this taxonomy into core's, so a feature service can
// return a store error straight out of a verb and have every surface map it to
// the right status. The store error stays in the message (%v, not %w) — the
// core sentinel is what callers match on.
//
// Features whose mapping differs deliberately (workspaces folds Conflict into
// ErrBadRequest; registrycreds and webhooks return bare sentinels) keep their
// own — this is the common case, not a mandate.
func MapError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		// "project: not found" → "project not found"; anything less regular
		// keeps the neutral sentinel rather than a doubled "not found: …".
		if kind, ok := strings.CutSuffix(err.Error(), ": "+ErrNotFound.Error()); ok && kind != "" && !strings.Contains(kind, ":") {
			return core.NotFound(kind)
		}
		return core.ErrNotFound
	case errors.Is(err, ErrConflict):
		return fmt.Errorf("%w: %v", core.ErrConflict, err)
	case errors.Is(err, ErrInvalid):
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	default:
		return err
	}
}

// Tenant is a row of `tenants` — who owns apps; plan names the tier ladder row.
type Tenant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// DisplayName is Render's freeform workspace name (w3/m246); Name is the
	// unique DNS-label slug. Empty means "show Name" (see Label).
	DisplayName string    `json:"displayName,omitempty"`
	Plan        string    `json:"plan"`
	CreatedAt   time.Time `json:"createdAt"`
	// RequireTwoFactor is the workspace admin's "require two-factor
	// authentication" setting (migration 0261).
	RequireTwoFactor bool `json:"requireTwoFactor"`
	// RequireGoogleLogin is the workspace admin's "require Google login"
	// setting (migration 0294, w7/m465).
	RequireGoogleLogin bool `json:"requireGoogleLogin"`
	// OrganizationID is the organization the workspace belongs to (w7/m464,
	// ADR115); "" for a standalone workspace.
	OrganizationID string `json:"organizationId,omitempty"`
	// Privacy is the workspace's org access setting, PrivacyInviteOnly (the
	// default) or PrivacyPublic. It matters only inside an organization.
	Privacy string `json:"privacy,omitempty"`
}

// Label is the name a person sees: the display name, else the slug.
func (t Tenant) Label() string {
	if t.DisplayName != "" {
		return t.DisplayName
	}
	return t.Name
}

// App is a row of `apps` — the source-of-truth service definition the
// reconciler projects into an App CR. Observed state (phase, url) is NOT stored
// here: it lives on the App CR's status, which bex-api reads at query time.
type App struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Name     string `json:"name"`
	// Slug is the globally-unique public subdomain (Render's "slug", distinct
	// from Name which is only workspace-unique): the bare Name when free
	// platform-wide, or "<name>-<4-char suffix>" when CreateApp had to mint one
	// to avoid a cross-tenant collision (w4/m19). The operator reads this —
	// never Name — to derive the platform host.
	Slug string `json:"slug"`
	// Type is the App's service kind (types.AppSpec.Type's vocabulary:
	// web_service | private_service | background_worker | cron_job |
	// static_site). The projector derives spec.expose from it, so a row that
	// does not carry it cannot be projected correctly. Immutable for the app's
	// whole life, so it is recorded once at create. Empty is a pre-w6/m46 row
	// and reads as web_service, exactly as the CRD contract defines the empty
	// type; the projector backfills the real value from the live CR on resync.
	Type string `json:"type,omitempty"`
	Repo string `json:"repo,omitempty"`
	// GitHubRepoID is GitHub's numeric id for Repo, which survives a rename or
	// a transfer (w10/m490): a push matches the service by it rather than by
	// the URL. 0 when unknown: another host, a repository the workspace's
	// GitHub App installation does not grant, or a row not yet backfilled.
	// Internal, never on a tenant-facing read.
	GitHubRepoID int64  `json:"-"`
	Image        string `json:"image,omitempty"`
	// RegistryCredentialID preserves Render's tri-state image credential
	// binding: nil selected none, pointer-to-empty explicitly selects no
	// credential, and a non-empty value pins one workspace credential.
	RegistryCredentialID *string   `json:"registryCredentialId,omitempty"`
	Branch               string    `json:"branch"`
	Port                 int32     `json:"port"`
	ContainerPolicy      string    `json:"containerPolicy,omitempty"`
	PortMode             string    `json:"portMode,omitempty"`
	Replicas             int32     `json:"replicas"`
	Tier                 string    `json:"tier"`
	IdleTTLSeconds       int32     `json:"idleTTLSeconds"`
	Suspended            bool      `json:"suspended"`
	ProjectID            string    `json:"projectId,omitempty"`
	EnvironmentID        string    `json:"environmentId,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
	// DisplayName is the read projection of the CR's mutable spec.displayName
	// (CreateApp, SetAppDisplayName). Empty means the app is shown as Name.
	DisplayName string `json:"displayName,omitempty"`
	// BuildSourceID links the service to a build_source carrier row (Render's
	// buildSourceId, w2/m254); BuildSourceImage is the carrier build it
	// deploys, empty until one is selected. Both empty for every other app.
	BuildSourceID    string `json:"buildSourceId,omitempty"`
	BuildSourceImage string `json:"-"`
	// Egress is the usage meter's egress identity for this App, never
	// persisted with the row: resolved once per catch-up pass for a live App,
	// or a deleted App's recorded one (w6/m333).
	Egress *EgressIdentity `json:"-"`
	// Retired marks a deleted App the usage meter still owes hours to, never
	// persisted with the row (w4/870).
	Retired bool `json:"-"`
	// ScopeProjectID is a build source carrier's project scope (Render's
	// projectId on a build source); empty for every other app.
	ScopeProjectID string `json:"-"`
	// CreationPending withholds a row from the projector while the API's
	// create writes its App (and composes any initial environment groups): a
	// projector pass would otherwise create the App from the row's narrower
	// projection first (w33/029).
	CreationPending bool `json:"-"`
	// ObjectName is the App object's name when it is not CRName(TenantID,
	// Name): a service re-created while its predecessor's App still tears down
	// under that name (w2/m365). Read it through AppObjectName.
	ObjectName string `json:"-"`
	// InitialDisk is CreateApp input only. Save the disk and its first metering
	// period in the service transaction, before a projector can observe the row.
	InitialDisk *appv1alpha1.DiskSpec `json:"-"`
	// FirstDeployCommit is CreateApp INPUT only (w9/001): the resolved commit,
	// or the build source build and its commit (w34-routine/639), stamped onto
	// the first deploy row (trigger "create") CreateApp opens in the same
	// transaction. Not an apps column — never persisted on, or read
	// back from, the app row itself. Zero value ⇒ the first deploy carries no
	// commit metadata (image-backed app, or no GitHub connection to resolve
	// the branch through).
	FirstDeployCommit CommitInfo `json:"-"`
	// SkipFirstDeploy is CreateApp INPUT only (w4/m995): open no first deploy,
	// for a service whose Git repository has no commits to build. The first
	// push or deploy trigger opens the first one.
	SkipFirstDeploy bool `json:"-"`
	// FirstDeployID is CreateApp OUTPUT only (w3/m14): the id minted for the
	// first deploy row. Callers use it to navigate straight to the deploy page.
	// Not stored on the app row — only populated by CreateApp, never read back.
	FirstDeployID string `json:"-"`
}

// Deploy status vocabulary — Render's complete eleven-state enum. The backend
// persists only states supported by current App/Job evidence; it never invents
// an unobserved intermediate phase merely to make the sequence look complete.
const (
	DeployCreated             = "created"
	DeployQueued              = "queued"
	DeployBuildInProgress     = "build_in_progress"
	DeployBuildFailed         = "build_failed"
	DeployPreDeployInProgress = "pre_deploy_in_progress"
	DeployPreDeployFailed     = "pre_deploy_failed"
	DeployUpdateInProgress    = "update_in_progress"
	DeployLive                = "live"
	DeployUpdateFailed        = "update_failed"
	DeployDeactivated         = "deactivated"
	DeployCanceled            = "canceled"
)

// Pre-deploy step status vocabulary — the deploy row's pre_deploy_status column
// (w1/m33). The lowercase projection of the App CR's status.preDeploy.Status,
// distinct from the overall deploy status: a deploy can be update_failed with
// pre_deploy_status 'failed' (its migration failed) or ” (its health check
// failed). Empty means no pre-deploy step ran. Canceled is the close's own
// verdict on a step still running when its deploy ended without going live
// (superseded or canceled, w4/187): no later observation can settle it. A
// pre_deploy_failed close settles such a step failed instead (w5/m114), and
// migration 0142's CHECK keeps any closed row from reading running.
const (
	PreDeployRunning   = "running"
	PreDeploySucceeded = "succeeded"
	PreDeployFailed    = "failed"
	PreDeployCanceled  = "canceled"
)

// RenderDeployStatus maps a TERMINAL bex deploy status onto Render's
// deployStatus enum (succeeded|failed|canceled) — one mapping next to the
// vocabulary it interprets, shared by the events feed's deploy_ended details
// and the webhook payload's data.status so the same deploy can never be
// reported differently by the two (the drift w2/m10's `canceled` addition
// showed is possible).
func RenderDeployStatus(status string) string {
	switch status {
	case DeployLive:
		return "succeeded"
	case DeployDeactivated:
		// A deactivated deploy previously reached live; a newer successful
		// deploy replaced it. Its deploy_ended outcome remains succeeded.
		return "succeeded"
	case DeployCanceled:
		return "canceled"
	default:
		return "failed"
	}
}

// Render's buildRun status enum (Build Sources, w2/m254): a build is a build
// source carrier's deploy row, so BuildRunStatus folds the deploy vocabulary
// into it, terminal outcomes through RenderDeployStatus.
const (
	BuildRunCreated    = "created"
	BuildRunInProgress = "inProgress"
	BuildRunSucceeded  = "succeeded"
	BuildRunFailed     = "failed"
	BuildRunCanceled   = "canceled"
)

// BuildRunStatus is a carrier deploy status as Render's buildRun status.
func BuildRunStatus(status string) string {
	switch status {
	case DeployCreated, DeployQueued:
		return BuildRunCreated
	}
	if IsOpenDeployStatus(status) {
		return BuildRunInProgress
	}
	return RenderDeployStatus(status)
}

// The deploy `trigger` vocabulary — what caused a rollout. One place, since
// both the writers (CreateApp, deploys.Trigger/Rollback) and the readers (the
// events feed's deploy_started trigger flags, internal/events) spell it.
const (
	TriggerCreate     = "create"      // the app's first deploy, opened by CreateApp
	TriggerAPI        = "api"         // an authenticated POST .../deploys
	TriggerManual     = "manual"      // a dashboard Manual Deploy click (Render's spelling, w4/413)
	TriggerDeployHook = "deploy_hook" // the App's unauthenticated secret-URL trigger
	TriggerRollback   = "rollback"    // a deploy created by Rollback (w2/m10), restoring an earlier image
	TriggerNewCommit  = "new_commit"  // a git-push redeploy via the HMAC webhook (Render's spelling)
	// TriggerConfigChange is a rollout an environment write deployed rather
	// than an explicit deploy verb: an env var or secret file, an env-group
	// link/unlink, an environment "Save, rebuild, and deploy". Each is a real
	// deploy the user must be able to see, retry, and roll back — spelled
	// distinctly so the history still tells it apart from a manual deploy
	// (w6/m51). Its deploy_started event reads envUpdated:true.
	TriggerConfigChange = "config_change"
	// TriggerSettingsChange is a rollout a service-settings save deployed: a
	// dashboard Settings field (GraphQL), or a plan change through any
	// surface. It is config_change's settings sibling, kept apart so only an
	// environment change reads envUpdated:true (w8/m135). REST and MCP spell
	// both Render's service_updated.
	TriggerSettingsChange = "settings_change"
	// TriggerRestart is a rollout Restart opened against the live release
	// (w4/379): neither an explicit deploy verb nor a config write. Render
	// spells a restart roll "manual", so REST maps this onto "other", which
	// is Render's own other-trigger value, and the bex surfaces label it
	// Restart (see ADR018). Deliberately NOT "api" — a rollback of a restart
	// roll and the Deploys tab must be able to tell a restart from a
	// just-deploy deploy (w4/m106).
	TriggerRestart = "restart"
	// TriggerServiceResumed is the deploy a Resume opens (w3/m643), in
	// Render's own spelling: Render's deploy trigger enum carries
	// service_resumed, and its dashboard opens the deploy its resume answers.
	// As Render's, it is a new deploy (w5/m773): a repo-backed service builds
	// the latest commit on its branch, recorded with its repo and branch, and
	// the service serves again once it is live.
	TriggerServiceResumed = "service_resumed"
	// TriggerDeployedByRender is a deploy the platform itself started (the
	// platform-rebuild fleet rebuild), in Render's own spelling.
	TriggerDeployedByRender = "deployed_by_render"
	// TriggerBlueprintSync is a rollout a Blueprint sync (manual, approved
	// or automatic) opened on an existing service it changed. It keeps the
	// "blueprint" the first syncs stored; REST spells it Render's
	// blueprint_sync (w8/301).
	TriggerBlueprintSync = "blueprint"
)

// AllTriggers is every Trigger* value — the set REST conformance proves maps
// onto Render's enum (w8/058). A guard test keeps it in step with the consts.
var AllTriggers = []string{TriggerCreate, TriggerAPI, TriggerManual, TriggerDeployHook, TriggerRollback, TriggerNewCommit, TriggerConfigChange, TriggerSettingsChange, TriggerRestart, TriggerServiceResumed, TriggerDeployedByRender, TriggerBlueprintSync}

// ErrCommitNotFound is a commit lookup the repository's host answered with
// "no such commit" (w8/280), as opposed to one that could not be made: the
// host unreachable or rate-limited, a private repository, or a host that
// cannot say.
var ErrCommitNotFound = errors.New("commit not found in the repository")

// CommitInfo is the git commit a build-from-git deploy runs — the resolved
// SHA, message, and author timestamp (w9/001 + w2/m42). Zero value = unknown:
// image-backed app, no GitHub connection to resolve through, resolution
// failed, or no prior deploy ever recorded a commit. Callers that pass zero
// mean "none" — CreateDeploy does not inherit. The rollout tracker is what
// carries a prior release's commit forward onto config_change re-rolls
// (hash + message + authorAt); image-backed apps with no prior commit stay
// empty. Commit metadata is best-effort provenance, never load-bearing — a
// deploy with an empty CommitInfo is still a fully valid deploy.
type CommitInfo struct {
	Hash     string     `json:"hash,omitempty"`
	Message  string     `json:"message,omitempty"`
	AuthorAt *time.Time `json:"authorAt,omitempty"`
	// BuildID is the build source build the deploy ships (w2/m254): source
	// provenance like the commit, written in the same insert.
	BuildID string `json:"buildId,omitempty"`
	// Chosen says that the deploy's caller named this commit
	// (Deploy.CommitChosen).
	Chosen bool `json:"-"`
}

// CommitInfo is the commit d built (its BuildID is the caller's to set, and so
// is Chosen: a deploy that runs d's code again chooses nothing).
func (d Deploy) CommitInfo() CommitInfo {
	return CommitInfo{Hash: d.Commit, Message: d.CommitMessage, AuthorAt: d.CommitAuthorAt}
}

// Deploy is a row of `deploys` — one rollout attempt of an app, Render's
// deploy history (list_deploys/get_deploy). Trigger is "create" (the app's
// first deploy, opened by CreateApp), "api" (an explicit POST .../deploys),
// "deploy_hook" (the service's secret URL), "new_commit" (a git-push redeploy
// via the HMAC webhook), or "rollback" (w2/m10: a deploy created by Rollback,
// RollbackOf naming the source deploy it restores).
// Commit/CommitMessage (w9/001) are the resolved commit a build-from-git
// deploy ran, captured once at open time via the workspace's GitHub App
// connection — "" when unresolvable (omitted by the views, not faked).
// ResolvedImage is the image this deploy
// actually put into the cluster (backfilled by CloseDeploy once the deploy
// reaches live — "" until then, and forever for one that never does): the
// only field Rollback (w2/m10) trusts as a restore target, since Image alone
// is "" for a build-from-git deploy until the build resolves it. Generation
// is the App CR's metadata.generation this deploy runs under, captured once
// at open time — Cancel (w2/m10) derives its build-Job identity from this
// stored value rather than the App's current generation, which a later,
// unrelated spec write could have already moved past.
type Deploy struct {
	ID            string `json:"id"`
	AppID         string `json:"appId"`
	Trigger       string `json:"trigger"`
	Image         string `json:"image,omitempty"`
	ResolvedImage string `json:"-"`
	// Repo, Branch, and Runtime snapshot the Git source this deploy ran from
	// (w32/m608, w36/m834), recorded at deploy creation/promotion when the
	// deploy builds from a repo (empty for image-backed, image-override,
	// rollback, restart, linked build source, and pre-migration rows).
	// Internal-only so public deploy DTOs stay Render-compatible.
	Repo    string `json:"-"`
	Branch  string `json:"-"`
	Runtime string `json:"-"`
	// BuildID is the build source build this deploy shipped (Render's
	// deploy.buildId, w2/m254), "" for any other deploy.
	BuildID string `json:"-"`
	// ImageSHA is the digest ResolvedImage resolved to when this deploy went
	// live (Render's image.sha, w8/m122), stamped with ResolvedImage from the
	// App's status.imageDigest for this deploy's own release — "" until then,
	// and forever for a deploy that never serves or whose digest the operator
	// did not observe.
	ImageSHA string `json:"-"`
	// DetectedHTTPPort preserves this live web deploy's serving port for
	// historical platform logs after another release replaces the App.
	DetectedHTTPPort int32      `json:"-"`
	RollbackOf       string     `json:"rollbackOf,omitempty"`
	Generation       int64      `json:"-"`
	Commit           string     `json:"commit,omitempty"`
	CommitMessage    string     `json:"commitMessage,omitempty"`
	CommitAuthorAt   *time.Time `json:"commitAuthorAt,omitempty"`
	// CommitChosen says that whoever asked for this deploy named its commit
	// (Render's commitId, a deploy hook's ref) instead of the branch, false for
	// rows written before it was recorded (w34-routine/651). Not a Render
	// deploy field.
	CommitChosen bool `json:"-"`
	// Request is what a deferred deploy asked for, kept once it ran or was
	// canceled: a deploy canceled while it waited names its commit only here.
	// Zero for a deploy that never waited as one.
	Request DeferredRequest `json:"-"`
	Status  string          `json:"status"`
	// OverlapPending distinguishes the one latest-pending overlap slot from an
	// active release that may itself report Render status queued while waiting
	// for build capacity. It is store-internal and never exposed on a surface.
	OverlapPending bool `json:"-"`
	// Deferred marks a deploy waiting, under Render's Wait overlap policy,
	// for the deploy in flight (a Restart since w5/m284; a Rollback, an image
	// override, or a deploy behind one since w4/652): it holds the pending
	// slot with no release (generation 0) until the deferred-deploy worker
	// promotes it. The reconciler never projects such a row.
	Deferred bool `json:"-"`
	// BuildDeployScope records Render's trigger-build-source-build
	// deploy.serviceScope on a carrier build row (w4/m596 t002): "" for
	// legacy/git-push builds, else autodeploy_only, none, or custom.
	BuildDeployScope string `json:"-"`
	// AwaitingBuild marks a linked service's deploy row pre-created by
	// trigger-build-source-build while its build_id is still building
	// (generation 0, status created). Promoted in place when the build goes
	// live, or closed terminal when the build fails or is canceled.
	AwaitingBuild bool       `json:"-"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	StartedAt     *time.Time `json:"startedAt,omitempty"`
	FinishedAt    *time.Time `json:"finishedAt,omitempty"`
	// PreDeployStatus is the pre-deploy command's outcome for this deploy
	// (w1/m33): '' (no step) | 'running' | 'succeeded' | 'failed' | 'canceled'. The reconciler
	// projects it from the App CR's status.preDeploy so a migration failure is
	// distinguishable from a health-check failure (both close as update_failed).
	PreDeployStatus string `json:"preDeployStatus,omitempty"`
	// FailureReason is the human-actionable cause stamped when the reconciler
	// closes this deploy failed (w9/011) — the App CR's Ready-condition message
	// (crash loop with the $PORT hint, image-pull failure, build error) or a
	// synthesized health-gate-timeout line. Empty on non-failed deploys. A bex
	// extension beyond Render's deploy shape, like RollbackOf and
	// PreDeployStatus.
	FailureReason string `json:"failureReason,omitempty"`
	// CancelReason is the neutral cause of a canceled deploy when the cancel
	// was not user-initiated (w4/089): "Superseded by dep-…" when a newer
	// release replaced this row (w5/m114: on every path that cancels it), or
	// the suspend that ended its rollout (w4/m171). Empty for deploys.Cancel
	// (w6/m52) and for every non-canceled status. Distinct from FailureReason so the
	// dashboard can render it without text-destructive treatment.
	CancelReason string `json:"cancelReason,omitempty"`
	// StallReason is why an OPEN deploy is not progressing (w4/m112) — the
	// operator's own Ready-condition diagnosis, projected onto the row each
	// reconcile pass and cleared the moment the row goes terminal (from then
	// on FailureReason/CancelReason own the story). Empty means "nothing to
	// report": either the rollout is progressing normally or no diagnosis has
	// been reached yet. Unlike FailureReason this is a live observation, not a
	// verdict — it must never be read as "this deploy failed".
	StallReason string `json:"stallReason,omitempty"`
	// PortScanSince is when the rollout's stall first said no port was open on
	// the instance, and PortScanUntil when a later stall said the scan was over
	// (w8/385, SetDeployStallReason). nil is no scan, or one still running.
	// They time the deploy log's port-scan lines; not a Render deploy field.
	PortScanSince *time.Time `json:"-"`
	PortScanUntil *time.Time `json:"-"`
	// PortScanFound is the first finding Render names apart from "no open
	// ports" that the running scan reported (appv1alpha1.PortScanFound*:
	// a listener only on localhost, open ports answering no HTTP (w8/388), or
	// the closed port a web service's PORT names, "env_port:8080", w8/416),
	// and PortScanFoundAt when. "" and nil are neither.
	PortScanFound   appv1alpha1.PortScanFinding `json:"-"`
	PortScanFoundAt *time.Time                  `json:"-"`
	// End is the structured cause a failed deploy's close recorded (w8/m146):
	// the app container's last exit, an OOM kill, the rollout budget it ran
	// out of; the zero value for every other deploy. The deploy log closes a
	// start command that exited and a spent budget as Render's does (w8/391,
	// w8/393).
	End DeployEnd `json:"-"`
	// Rollout is the operator's record of this deploy's release rollout
	// (status.releaseRollout, w32/m560), stamped while the row was open
	// (SetDeployRollout); the zero value is none. The deploy log narrates it
	// as Render's does; not a Render deploy field.
	Rollout DeployRollout `json:"-"`
	// PreDeployRun is the operator's record of this deploy's pre-deploy step
	// (status.preDeploy, w32/m572), stamped while the row was open
	// (SetDeployPreDeployRun); the zero value is none. The deploy log
	// narrates the step as Render's does; not a Render deploy field.
	PreDeployRun DeployPreDeployRun `json:"-"`
	// CloneLines is how the operator cloned this deploy's release
	// (status.cloneLines, w6/m771), stamped once while the row was open
	// (SetDeployCloneLines): appv1alpha1.CloneLinesBuild or
	// CloneLinesNarration, "" for none. The deploy log writes no `==> Building
	// from` for either; not a Render deploy field.
	CloneLines string `json:"-"`
	// CloneAccessLost reports that the release's clone Secret carried
	// CloneAccessLost (status.cloneLines.accessLost, w6/223), stamped beside
	// CloneLines. A direct publish's deploy log then writes Render's plain
	// lost-access notice before `==> Cloning from`; not a Render deploy field.
	CloneAccessLost bool `json:"-"`
	// CloneStartedAt and CloneCheckedOutAt are when a direct static publish's
	// clone step started and checked out its commit (status.cloneLines,
	// w6/225), stamped beside CloneLines. Not Render deploy fields.
	CloneStartedAt    *time.Time `json:"-"`
	CloneCheckedOutAt *time.Time `json:"-"`
	// CloneCheckoutOutput is what git printed as a direct static publish's
	// clone checked out its commit (status.cloneLines.checkoutOutput,
	// w41/034), stamped with CloneCheckedOutAt: its progress meters, which
	// the deploy log writes between Render's clone lines. Not a Render
	// deploy field.
	CloneCheckoutOutput string `json:"-"`
	// RollbackRuntimeNote is the operator's native-base decision for a
	// rollback release (status.rollbackRuntime, w35/m1080), stamped once while
	// the row was open (SetDeployRollbackRuntime). Narrated in the deploy log;
	// not a Render deploy field.
	RollbackRuntimeNote string `json:"-"`
	// QueuedWaits are the dependency waits this deploy's release was held in
	// while its row was queued (w22/073), in the order the control plane
	// first saw them (AddDeployQueuedWait); nil is none. The deploy log keeps
	// their wait lines after the deploy starts; not a Render deploy field.
	QueuedWaits []DeployQueuedWait `json:"-"`
	// Unpublished is what a static deploy's publish left out because the
	// static-site store cannot name it (status.unpublishedFiles,
	// w8-routine/m988), stamped once while the row was open
	// (SetDeployUnpublished); nil is none. The deploy log names each file;
	// not a Render deploy field.
	Unpublished *DeployUnpublished `json:"-"`
	// LiveURLs are the URLs a web service's deploy went live at, primary
	// first, recorded once by its live close (w32/m567); nil is no record.
	// The deploy log closes with Render's primary URL block from them, so the
	// block does not follow the service's later domains. Not a Render deploy
	// field.
	LiveURLs []string `json:"-"`
	// TriggeredBy is the subject of the person behind the caller that opened
	// this row (w4/072): core.ActingSubject, which for a bex API key is the
	// key's creator (w1/m805) and its own client for one with no recorded
	// creator. Empty for unattributed triggers (git push, deploy hook). Not a
	// Render deploy field — kept off the REST wire; the events feed projects
	// it as Details.TriggeredByUser.
	TriggeredBy string `json:"-"`
	// CanceledBy is who asked for this deploy's cancel (w1/m762), recorded by
	// the write that closed it; the zero value for every other deploy. Not a
	// Render deploy field: GraphQL serves the person it resolves to.
	CanceledBy DeployCanceler `json:"-"`
	// TriggeredWithAPIKey and TriggerUserAgent say the request that opened
	// this row came with an OAuth token (an API key or a person's own token)
	// and which client sent it, its User-Agent as core.AuditUserAgent bounds
	// it (w1/m805): Render's triggerDetails.type api and userAgent, the deploy
	// page's "Deployed via <client>". Written when the row opens
	// (stampTriggerOrigin); false and "" for every other deploy. Not Render
	// deploy fields on REST.
	TriggeredWithAPIKey bool   `json:"-"`
	TriggerUserAgent    string `json:"-"`
	// ClearCache records that this deploy was opened with Render's
	// clearCache=clear (w4/413), so the events feed can report it long after
	// the release-scoped App annotation has moved on.
	ClearCache bool `json:"-"`
	// BlueprintID and BlueprintSyncID are the Blueprint and the sync run that
	// opened this deploy (durable blp- and bsr- keys), "" for any other deploy
	// and for rows written before w1/m659: the deploy page's "Synced from"
	// notice. Not Render deploy fields on REST.
	BlueprintID     string `json:"-"`
	BlueprintSyncID string `json:"-"`
	// FreePlanTransition records a deploy that moves the service from the
	// paid plan its instances ran onto the Free plan it applies (w1/m659,
	// w5/m930): Render's triggerDetails.isTransitionToFreeTier, the deploy
	// page's "Updated to a free compute plan" notice. Written when the
	// deploy's release opens (WithReleasePlan).
	FreePlanTransition bool `json:"-"`
	// Plan is the compute plan the deploy's release runs, a tier id
	// (WithReleasePlan, w5/m930): the one its instances' memory limit is, so
	// an out-of-memory event of this deploy names the limit it ran out of,
	// whatever plan is saved or deployed since. "" for a deploy that has not
	// opened its release and for rows written before it was recorded. Not a
	// Render deploy field.
	Plan string `json:"-"`
	// RegistryCredentialName is the name of the registry credential the
	// deploy's release pulls its image with (WithReleaseCredential, w27/007),
	// as it was when the release opened: a later rename or delete leaves it.
	// "" for an anonymous pull, for a deploy that has not opened its release
	// and for rows written before it was recorded.
	RegistryCredentialName string `json:"-"`
	// BuildImage is the image of the build source build the deploy ships, ""
	// for a Git build, and BuildCredentialName the build's registry credential.
	// They are read from that build's row and not kept on this one: Image stays
	// what the deploy itself selected, which a cancel and a rollback decide by
	// (w34-routine/640).
	BuildImage          string `json:"-"`
	BuildCredentialName string `json:"-"`
}

type blueprintSyncKey struct{}

// blueprintSyncRef is the Blueprint sync WithBlueprintSync names.
type blueprintSyncRef struct{ blueprintID, syncID string }

// WithBlueprintSync tells a Blueprint sync's deploy row opened under ctx which
// Blueprint and sync run opened it (w1/m659), durable keys. Only a
// TriggerBlueprintSync row records them.
func WithBlueprintSync(ctx context.Context, blueprintID, syncID string) context.Context {
	if blueprintID == "" || syncID == "" {
		return ctx
	}
	return context.WithValue(ctx, blueprintSyncKey{}, blueprintSyncRef{blueprintID: ids.BlueprintStorageID(blueprintID), syncID: ids.BlueprintSyncStorageID(syncID)})
}

// BlueprintSyncOf is the Blueprint and sync run WithBlueprintSync named, as
// durable keys, or "" and "".
func BlueprintSyncOf(ctx context.Context) (blueprintID, syncID string) {
	ref, _ := ctx.Value(blueprintSyncKey{}).(blueprintSyncRef)
	return ref.blueprintID, ref.syncID
}

type releasePlanKey struct{}

// releasePlan is what WithReleasePlan recorded: the plan a's instances ran
// and the plan its new release runs.
type releasePlan struct{ running, applied string }

// WithReleasePlan tells the deploy row whose release opens under ctx the plan
// that release runs and the plan the service's instances ran until then
// (w5/m930). a is the App as the write opening the release leaves it: the
// release runs its saved plan, as every release does (the operator adopts the
// saved spec, or the spec the release was requested with when a later save
// waits for the next deploy, w22/m787), and its instances run
// App.RunningTier (w6/m609). Every path that opens a release passes it, so
// the row records Plan and FreePlanTransition alike on each, and the saved
// registry credential as the one the release pulls with (w27/007), which a
// Restart or rollback replaces with its selection's (WithReleaseCredential).
func WithReleasePlan(ctx context.Context, a *appv1alpha1.App) context.Context {
	if a == nil {
		return ctx
	}
	ctx = WithReleaseCredential(ctx, a.Spec.RegistryBinding().CredentialID)
	return context.WithValue(ctx, releasePlanKey{}, releasePlan{running: a.RunningTier(), applied: a.Spec.Tier})
}

type releaseCredentialKey struct{}

// WithReleaseCredential tells the deploy row whose release opens under ctx the
// id of the registry credential that release pulls its image with, "" for an
// anonymous pull (App.ReleasePullSecret's rule, w27/007). The row records its
// name.
func WithReleaseCredential(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, releaseCredentialKey{}, id)
}

// ReleaseCredential is the credential id WithReleaseCredential named, or "".
func ReleaseCredential(ctx context.Context) string {
	id, _ := ctx.Value(releaseCredentialKey{}).(string)
	return id
}

// ReleasePlan is the plan WithReleasePlan recorded the release runs, or "".
func ReleasePlan(ctx context.Context) string {
	plan, _ := ctx.Value(releasePlanKey{}).(releasePlan)
	return plan.applied
}

// FreePlanTransition reports whether the release WithReleasePlan recorded
// moves the service from the paid plan its instances ran onto Free: Render's
// "Updated to a free compute plan" (w1/m659). A service that never ran a paid
// plan never moves onto Free, whatever was saved in between (w5/m930).
func FreePlanTransition(ctx context.Context) bool {
	plan, _ := ctx.Value(releasePlanKey{}).(releasePlan)
	return core.PaidPlan(plan.running) && !core.PaidPlan(plan.applied)
}

type deployUpdatedPropertyKey struct{}

// WithDeployUpdatedProperty names the setting that caused the rollout.
func WithDeployUpdatedProperty(ctx context.Context, property string) context.Context {
	return context.WithValue(ctx, deployUpdatedPropertyKey{}, property)
}

// DeployUpdatedProperty reports the property named for a settings rollout.
func DeployUpdatedProperty(ctx context.Context) string {
	property, _ := ctx.Value(deployUpdatedPropertyKey{}).(string)
	return property
}

// Domain is a row of `domains` — a BYOD custom domain attached to an app.
// The primary domain becomes the App CR's spec.host, the rest spec.hosts.
// ClaimState is durable DNS-verification admission (pending = Render's
// "unverified": the traffic record does not yet point at the service); only
// verified rows are projected into App CRs. TLS/cert status remains observed
// from the cluster.
type Domain struct {
	ID                   string     `json:"id"`
	AppID                string     `json:"appId"`
	Host                 string     `json:"host"`
	Primary              bool       `json:"primary"`
	RedirectForName      string     `json:"redirectForName,omitempty"`
	ClaimState           string     `json:"claimState"`
	VerificationReason   string     `json:"verificationReason,omitempty"`
	VerificationAttempts int64      `json:"verificationAttempts"`
	LastVerificationAt   *time.Time `json:"lastVerificationAt,omitempty"`
	VerifiedAt           *time.Time `json:"verifiedAt,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
}

// DomainDeclaration is one desired host plus projection metadata. Replacing a
// declaration set preserves an unchanged row's claim state; newly declared
// hosts enter pending.
type DomainDeclaration struct {
	Host            string
	Primary         bool
	RedirectForName string
}

// DesiredApp is an apps row joined with everything projection needs: the
// owning tenant's name (part of the CR name) and the app's domains,
// primary first.
// Disk is a persistent volume attached to one service
// (docs/ADR082-persistent-disks.md). Size is PROVISIONED capacity: it is what
// the tenant is billed for whether the service is running, suspended, or
// scaled to zero, exactly as Render bills its disks and as Hetzner bills the
// volume underneath.
type Disk struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenantId"`
	AppID     string     `json:"appId"`
	Name      string     `json:"name"`
	MountPath string     `json:"mountPath"`
	SizeGB    int32      `json:"sizeGB"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
}

// DiskUsageRow is one service's provisioned disk GB-seconds within a metering
// window, attributed to the owning service (ADR082 D9 — the disk is a property
// of its service, so the meter keys on srv-, not dsk-).
type DiskUsageRow struct {
	TenantID  string
	AppID     string
	GBSeconds int64
}

type DesiredApp struct {
	App
	// ReadAt is when the projector pass read this row (its pass start), zero
	// outside a pass. The observed service state carries it as SpecReadAt.
	ReadAt time.Time
	// StatusReadAt is when the same pass read the App CRs, whose status it
	// observes, zero outside a pass. The observed service state carries it.
	StatusReadAt time.Time
	// SourceRevision advances only on explicit source writes, including a
	// rollback selecting the same image. It fences checked-dispatch recovery
	// without treating unrelated settings as a newer source decision.
	SourceRevision int64
	// Disk is the service's live disk, nil when it has none. The projector
	// turns it into spec.disk; clearing it detaches the volume.
	Disk       *Disk
	TenantName string
	// OverlappingDeployPolicy is the workspace's (w4/653): OverlapWait or
	// OverlapOverride. The projector labels an Override App so the operator
	// holds no release in flight for it.
	OverlappingDeployPolicy string
	// TenantPlan is the workspace's plan. The projector labels each App with
	// the number of builds that plan keeps for rollback (core.KeptBuilds), so
	// a plan change reaches the registry's retention within one pass.
	TenantPlan    string
	PrimaryHost   string
	Hosts         []string
	HostRedirects map[string]string
	// EnvironmentRules is what the service's environment has its members
	// enforce, zero when it is in none. A CR the projector creates starts with
	// them. One that exists is written by the calls that place it or change
	// the settings, so they are deliberately not in applyOwnedSpec; the pass
	// repairs one that enforces others (repairRules).
	EnvironmentRules MemberRules
	// ChangedAt is when the service last changed: its row's last write or its
	// newest deploy, whichever is later. The projector gives it to an App that
	// records no update time of its own (stampLabels).
	ChangedAt time.Time
}

// Store is the persistence boundary. The API writes through it, the reconciler
// reads desired state and projects it into App CRs. Observed state (phase/url)
// is not persisted — it stays on the CR. The production implementation is
// PGStore; tests use an in-memory fake.
type Store interface {
	CreateTenant(ctx context.Context, name, plan string) (Tenant, error)
	ListTenants(ctx context.Context) ([]Tenant, error)
	// GetTenant and CountAppsForTenant back the per-plan service cap the create
	// path enforces (w6/m1): a Hobby workspace is capped at 25 apps.
	GetTenant(ctx context.Context, id string) (Tenant, error)
	CountAppsForTenant(ctx context.Context, tenantID string) (int, error)
	// SetTenantBillingExcluded flips a workspace's Stripe billing-exclusion
	// flag (docs/ADR040-billing-metronome.md §7), auditing the change. Admin-only
	// — the control-plane internal API is its sole caller. Returns whether the
	// value changed; ErrNotFound for an unknown workspace.
	SetTenantBillingExcluded(ctx context.Context, tenantID string, excluded bool, actor string, at time.Time) (bool, error)
	// TenantForIdentity returns the subject's DEFAULT workspace (w6/m14): the
	// tenant of its OLDEST membership in tenant_members, or ErrNotFound. One
	// lookup serves both human (Kratos identity id) and machine (Hydra client
	// id) callers since tenant_members.subject covers both kinds of id.
	//
	// The default-workspace contract: a subject may belong to several
	// workspaces (w6/m1 multi-workspace, w4/m12 invites), so this is the
	// implicit resolution used when a caller names no workspace — deterministic
	// by membership created_at (tenant id as the tie-break), never an arbitrary
	// row of the join. Oldest-first makes it the workspace the caller has had
	// longest, which for a human is the personal tenant minted on first login,
	// matching Render ("passing a user id returns that user's default
	// workspace"). A caller that wants another of its workspaces names it
	// explicitly (REST ownerId / GraphQL ownerId / MCP workspaceId →
	// core.WithWorkspace), which is membership-checked at core.Base.
	TenantForIdentity(ctx context.Context, subject string) (Tenant, error)
	// IsMember reports whether a subject belongs to a workspace — the check
	// core.Base runs before honoring an explicit workspace override, so naming
	// a workspace the caller is not a member of is refused (ErrForbidden)
	// rather than silently redirected to the caller's own (w6/m14).
	IsMember(ctx context.Context, subject, tenantID string) (bool, error)
	// CreateTenantWithMember mints a personal tenant for an identity on first
	// login: a tenant row owned by the identity plus an admin membership. It is
	// idempotent and race-safe — concurrent first logins for the same identity
	// yield exactly one tenant (the partial unique index on owner_identity_id
	// is the gate, not a check-then-insert). The tenant name is a placeholder
	// (its id) pending a future rename API.
	CreateTenantWithMember(ctx context.Context, identityID, plan string) (Tenant, error)
	// AddMember records a subject's membership in a tenant (idempotent). The
	// platform tenant-create path uses it to make the Admin identity a member —
	// without the row the resolver can't map that identity to its workspace.
	AddMember(ctx context.Context, subject, tenantID, role string) error
	// BindClient records that an API key belongs to a tenant — a tenant_members
	// row keyed by the key's client_id, the same table TenantForIdentity reads
	// (idempotent — a re-bind to the same or another tenant upserts). The
	// api-keys mint calls this after creating the Hydra client.
	BindClient(ctx context.Context, clientID, tenantID string) error
	// UnbindClient removes an API key's tenant binding (idempotent — a key that
	// was never bound is not an error). The api-keys revoke calls this.
	UnbindClient(ctx context.Context, clientID string) error
	CreateApp(ctx context.Context, a App) (App, error)
	GetApp(ctx context.Context, id string) (App, error)
	ListApps(ctx context.Context) ([]App, error)
	DeleteApp(ctx context.Context, id string) error
	// AppDeletionRecorded and TenantDeletionRecorded report whether the
	// database recorded deleting the apps or tenants row id (its tombstone,
	// migration 0364). The projector and the namespace reconciler delete only
	// what they confirm (w10/m778): an absent row alone proves nothing.
	AppDeletionRecorded(ctx context.Context, id string) (bool, error)
	TenantDeletionRecorded(ctx context.Context, id string) (bool, error)
	CreateDomain(ctx context.Context, appID, host string, primary bool) (Domain, error)
	ReplaceDomains(ctx context.Context, appID, primary string, hosts []string) error
	// DeleteDomain removes a custom domain row. Not-found is ErrNotFound.
	DeleteDomain(ctx context.Context, appID, host string) error
	// Persistent service disks (docs/ADR082-persistent-disks.md). The row is
	// the source of truth for both the projected spec.disk and the provisioned
	// GB-seconds meter, which is why every write also closes or opens a size
	// period — see service_disk_sizes in migration 0096.
	//
	// CreateDisk returns ErrConflict when the service already has a live disk:
	// a service can carry at most one, and the unique index enforces it even
	// against a racing second create.
	CreateDisk(ctx context.Context, tenantID, appID, name, mountPath string, sizeGB int32) (Disk, error)
	GetDisk(ctx context.Context, id string) (Disk, error)
	// ListDisks returns the workspace's live disks, newest first. An empty
	// appID lists them all; a non-empty one narrows to a single service.
	ListDisks(ctx context.Context, tenantID, appID string) ([]Disk, error)
	// UpdateDisk applies a grow and/or a rename/remount. sizeGB below the
	// current size is ErrInvalid — a disk never shrinks (ADR082 D2).
	UpdateDisk(ctx context.Context, id string, name, mountPath *string, sizeGB *int32) (Disk, error)
	// DeleteDisk soft-deletes the row, which both detaches the volume (the
	// projector clears spec.disk) and stops the meter by closing the open size
	// period. The row is retained so an already-billed period stays auditable.
	DeleteDisk(ctx context.Context, id string) error
	// DiskUsageForWindow integrates provisioned disk GB-seconds per service
	// over [from, to); LatestDiskUsageWindow is that meter's cursor.
	DiskUsageForWindow(ctx context.Context, from, to time.Time) ([]DiskUsageRow, error)
	LatestDiskUsageWindow(ctx context.Context) (time.Time, bool, error)
	ListDesiredApps(ctx context.Context) ([]DesiredApp, error)
	// SetAppSuspended flips the row's suspended flag — the single write path
	// for suspend/resume on store-managed Apps. bex-api's lifecycle verbs call
	// this (row first, then the CR fast-path) so the projection loop never
	// reverts a suspend it didn't know about.
	SetAppSuspended(ctx context.Context, id string, suspended bool) error
	// SetAppTier updates the row's tier — the single write path for plan
	// changes on store-managed Apps, same row-first rationale as
	// SetAppSuspended. It reports whether the row changed: false when it
	// already had the tier.
	SetAppTier(ctx context.Context, id string, tier string) (bool, error)
	// SetAppReplicas updates the row's replica count — the single write path
	// for the manual-scale verb on store-managed Apps, same row-first
	// rationale as SetAppSuspended (the projector owns spec.replicas). It
	// reports whether the row changed.
	SetAppReplicas(ctx context.Context, id string, replicas int32) (bool, error)
	// SetAppIdleTTL updates the row's idle-TTL — the single write path for the
	// idle-timeout verb on store-managed Apps (the projector owns
	// spec.idleTTLSeconds), same row-first rationale as SetAppReplicas.
	SetAppIdleTTL(ctx context.Context, id string, seconds int32) error
	// SetAppDisplayName mirrors the App CR's mutable human label onto the row.
	// Unlike its neighbours here the row is NOT the writer of truth: the CR's
	// spec.displayName is, and this is only its read projection, kept so a
	// store-side query can resolve the label without a per-row k8s read
	// (w6/m101 — the workspace-wide event feed, webhook and push dispatch
	// alike, is its only reader).
	SetAppDisplayName(ctx context.Context, id string, displayName string) error
	// SetAppSource atomically updates the projector-owned source tuple and its
	// context-sensitive registry credential binding. It reports whether the
	// row changed.
	SetAppSource(ctx context.Context, id, repo, image, branch string, registryCredentialID *string) (bool, error)
	// BackfillAppType records the service type of a row created before the type
	// column existed (w6/m46 t001), read off the row's own live App CR. It is a
	// one-way heal, never a rename: the type is immutable, so it only ever
	// writes a row whose type is still empty and reports whether it wrote. Not a
	// lifecycle verb — the projector is its sole caller.
	BackfillAppType(ctx context.Context, id, serviceType string) (bool, error)
	// SetAppImage updates the row's image — the single write path for a
	// rollback's restored image on store-managed Apps (the projector owns
	// spec.image), same row-first rationale as SetAppReplicas (w2/m10).
	SetAppImage(ctx context.Context, id string, image string) error
	// GetEnvironmentProtectedStatus resolves an Environment's destructive-verb
	// protection state for Database/KeyValue members whose membership is stored
	// as a CR label rather than in a control-plane resource row.
	GetEnvironmentProtectedStatus(ctx context.Context, environmentID string) (string, error)

	// UpsertUsageHourly writes one window row idempotently (ON CONFLICT DO
	// UPDATE) — the write path for the metering loop (w8/m1). Re-processing
	// the same window is safe.
	UpsertUsageHourly(ctx context.Context, row HourlyRow) error
	// RecordUsageSourceHealth persists explicit source evidence for a window
	// that could not produce a usage row. Missing evidence remains unknown.
	RecordUsageSourceHealth(ctx context.Context, records []UsageSourceRecord) error
	// ReconcileUsageSourceStreams closes streams for resources no longer in the
	// collector inventory, without deleting their current-month evidence.
	ReconcileUsageSourceStreams(ctx context.Context, active []UsageResourceRef, through time.Time) error
	// CurrentUsageCoverage aggregates explicit current-month source evidence.
	CurrentUsageCoverage(ctx context.Context, workspaceID string, now time.Time) (UsageCoverage, error)
	// LatestUsageWindow returns the most-recent window_start for one resource
	// and meter kind so each meter can catch up independently after a restart.
	// Returns zero time when no matching rows exist yet.
	LatestUsageWindow(ctx context.Context, resourceKind, serviceID, kind string) (time.Time, error)
	// UsageMonthToDate returns month-to-date aggregates (grouped by service /
	// kind / tier) for a workspace, bounded by the caller-supplied now so tests
	// don't depend on wall time. Sums usage_hourly and usage_monthly together,
	// so the result is exact whether or not the month has been compacted.
	UsageMonthToDate(ctx context.Context, workspaceID string, now time.Time) ([]UsageSummaryRow, error)
	// CompactUsage folds hourly rows older than before into usage_monthly and
	// purges them — atomic and idempotent; the retention loop (w8/m4) calls it
	// daily with the hot-window boundary.
	CompactUsage(ctx context.Context, before time.Time) (UsageCompaction, error)

	// CreateDeploy opens a new deploy row for appID (status DeployCreated) —
	// CreateApp calls this for an app's first deploy
	// (trigger "create"); the deploys feature's Trigger verb calls it for an
	// explicit redeploy (trigger "api"). generation is the App CR's
	// metadata.generation this deploy runs under, captured once at open time
	// (w2/m10) — Cancel's build-Job identity is derived from this stored
	// value, not a fresh re-fetch, so a later unrelated spec write can't make
	// it compute the wrong Job name. commit is the resolved commit this deploy
	// runs (w9/001), zero when unresolvable. triggeredBy is
	// core.Identity.Subject for the caller that opened the row (w4/072), or
	// "" for git auto-deploy / deploy-hook / system paths. The reconciler's
	// write-back closes it.
	CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit CommitInfo, triggeredBy string, clearCache ...bool) (Deploy, error)
	// LatestDeployCommit returns the newest non-empty commit for the app, or
	// zero CommitInfo when none exists (image-backed history, or only empty
	// rows). Used by rollout.Tracker to carry a prior release's provenance
	// onto config_change re-rolls — CreateDeploy itself never inherits.
	LatestDeployCommit(ctx context.Context, appID string) (CommitInfo, error)
	// CreateRollbackDeploy opens a new deploy row for appID whose trigger is
	// "rollback", naming image (its image.ref) and running resolved, the
	// target being restored — Render models rollback as a fresh deploy, never
	// a history rewrite (w2/m10). rollbackOf records provenance: the source
	// deploy id being rolled back to; commit is the target's own commit
	// metadata (w9/001), copied rather than re-resolved against a branch that
	// has since moved.
	// triggeredBy is core.Identity.Subject for the rollback caller (w4/072).
	CreateRollbackDeploy(ctx context.Context, appID, image, resolved, rollbackOf string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error)
	// CreateRestartDeploy opens a Restart's deploy row: CreateDeploy with
	// trigger "api", except that a latest-pending row it replaces is canceled
	// naming the restart and its undeployed change (w8/m119).
	CreateRestartDeploy(ctx context.Context, appID, image string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error)
	// ListDeploys returns an app's deploy history, newest first, narrowed by
	// filter (w2/m31) — a zero DeployFilter returns the full history, the
	// pre-m31 contract.
	ListDeploys(ctx context.Context, appID string, filter DeployFilter) ([]Deploy, error)
	// GetDeploy fetches one deploy scoped to appID — a deployID belonging to a
	// different app is ErrNotFound, not a cross-app leak.
	GetDeploy(ctx context.Context, appID, deployID string) (Deploy, error)
	// ListOpenDeploys returns every non-terminal deploy across all apps in one
	// query — the reconciler's write-back hook
	// calls this once per ReconcileOnce pass and looks apps up in the result,
	// rather than one query per app in its per-app loop.
	ListOpenDeploys(ctx context.Context) ([]Deploy, error)
	// TransitionDeploy applies one legal lifecycle transition, advances
	// updated_at only when the status actually changes, stamps started_at on
	// the first dispatch-observing phase (see DeployStatusStampsDispatch) and
	// finished_at on terminal transitions, and atomically deactivates a prior
	// live deploy when this one reaches live. ran is what a live close ran
	// (each non-empty part stored; pass the zero value otherwise). failureReason (w9/011) is stored
	// with the same transition when non-empty — pass it only alongside a
	// failure status. startedAt is observed execution-start evidence (the
	// operator's recorded build window, w6/m123), applied only when the row
	// carries none — a terminal skip (failure, or live first observed at live,
	// w4/m156) otherwise leaves started_at honestly null rather than
	// fabricating one; pass nil without evidence. On a dispatch-observing
	// phase it outranks this transition's clock: a row first seen past its
	// build began when the build did (w8/287).
	// A stale/repeated/invalid transition returns false without changing data.
	// cancelReason (w4/089) is stored with the same transition when non-empty —
	// pass it only alongside DeployCanceled from the reconciler's supersede or
	// suspend close; deploys.Cancel / CloseDeploy leave it empty.
	TransitionDeploy(ctx context.Context, id, status string, ran RanImage, failureReason, failureCode, cancelReason string, startedAt *time.Time, end ...DeployEnd) (bool, error)
	// DeployIDByGeneration returns the deploy id for appID at generation, or
	// "" when none exists (w4/089 supersede naming). Newest wins if somehow
	// multiple rows share a generation.
	DeployIDByGeneration(ctx context.Context, appID string, generation int64) (string, error)
	// CloseDeploy is the terminal-transition compatibility seam used by the
	// deploy service's Cancel path. It delegates to TransitionDeploy.
	CloseDeploy(ctx context.Context, id, status, resolvedImage string) (bool, error)
	// SetDeployPreDeployStatus records the pre-deploy step's outcome ('' |
	// 'running' | 'succeeded' | 'failed') on a deploy row (w1/m33), projected from
	// the App CR's status.preDeploy by the reconciler. No-op when unchanged;
	// returns whether a row was updated.
	SetDeployPreDeployStatus(ctx context.Context, id, status string) (bool, error)
	// SettleCanceledPreDeploy gives a canceled release's deploy the verdict
	// ('succeeded' | 'failed') of the pre-deploy step its close settled as
	// 'canceled' while it still ran, and records the step's pre_deploy_ended
	// fact at finishedAt (w5/085). Returns whether a row was settled; a repeat,
	// or any other row, is a no-op.
	SettleCanceledPreDeploy(ctx context.Context, appID string, generation int64, status string, finishedAt time.Time) (bool, error)
	// SetDeployStallReason records why an OPEN deploy is not progressing, or
	// clears it with "" (w4/m112). Projected from the App CR's Ready condition
	// each pass; ignored once the row is terminal. Best-effort observation —
	// never a verdict, and never a reason to fail reconciliation. readAt is
	// when the App status it comes from was read: one read before the status
	// behind the stored reason records nothing. Zero means unknown.
	SetDeployStallReason(ctx context.Context, id, reason string, readAt time.Time) error
	// SetDeployRollout copies the operator's record of an OPEN deploy's
	// release rollout onto its row (w32/m560): the start, command and
	// WEB_CONCURRENCY default once, and the app starts as they grow, up to
	// appv1alpha1.MaxReleaseRolloutAppStarts. Ignored once the row is terminal.
	SetDeployRollout(ctx context.Context, id string, rollout DeployRollout) error
	// SetDeployCloneLines copies how the operator cloned an OPEN deploy's
	// release onto its row (w6/m771, w6/223, w6/225): the writer and accessLost
	// verdict once (or a build's over a narration, w6/m786), plus a direct
	// publish's clone start and checkout moments as they arrive. Ignored once
	// the row is terminal.
	SetDeployCloneLines(ctx context.Context, id string, rec DeployCloneLines) error
	// SetDeployPreDeployRun copies the operator's record of an OPEN deploy's
	// pre-deploy step onto its row (w32/m572): the start, command and launch
	// once, then the container's start, and the end with its exit status
	// once. Ignored once the row is terminal.
	SetDeployPreDeployRun(ctx context.Context, id string, run DeployPreDeployRun) error
	// SetDeployRollbackRuntime stamps an OPEN rollback deploy row with the
	// operator's native runtime base decision (status.rollbackRuntime,
	// w35/m1080) once. Ignored once the row is terminal.
	SetDeployRollbackRuntime(ctx context.Context, id, note string) error
	// SetDeployUnpublished stamps an OPEN static deploy row with what its
	// publish left out because the store cannot name it
	// (status.unpublishedFiles, w8-routine/m988) once. Ignored once the row is
	// terminal.
	SetDeployUnpublished(ctx context.Context, id string, rec DeployUnpublished) error
	// AddDeployQueuedWait records a dependency wait that holds a deploy's
	// release while its row is created or queued (w22/073), once each.
	// Ignored once the row has left the queue.
	AddDeployQueuedWait(ctx context.Context, id string, wait DeployQueuedWait) error
	// RecordObservedServiceState persists level-triggered App status edges through
	// a typed checkpoint; repeated reconciler observations are no-ops.
	RecordObservedServiceState(ctx context.Context, obs ObservedServiceState) ([]ServiceEventFact, error)
	// LastHealthyTransitionAt returns the Ready=True transition time recorded
	// with the service's current healthy checkpoint — the reference the
	// reconciler's stale-conclusion guard (w6/m41) orders an unhealthy edge
	// against. Zero when there is no healthy checkpoint or its transition time
	// is unknown; callers must fail open toward recording, never silence.
	LastHealthyTransitionAt(ctx context.Context, appID string) (time.Time, error)
	// RecordObservedDatastoreState is RecordObservedServiceState for a managed
	// Database or KeyValue (w3/m82): the same checkpoint CAS keyed on the
	// datastore's own dpg-/red- id, emitting the availability edges Render
	// names postgres_unavailable/postgres_available and
	// key_value_unhealthy/key_value_available.
	RecordObservedDatastoreState(ctx context.Context, obs ObservedDatastoreState) ([]DatastoreEventFact, error)
	// LastDatastoreHealthyTransitionAt is LastHealthyTransitionAt's datastore
	// twin, with the same fail-open-toward-recording contract.
	LastDatastoreHealthyTransitionAt(ctx context.Context, datastoreID string) (time.Time, error)
	InsertServiceEventFact(ctx context.Context, fact ServiceEventFact) (bool, error)
	InsertServiceEventFacts(ctx context.Context, facts []ServiceEventFact) error
}

// PGStore is the Postgres-backed Store over a pgx pool. It holds no business
// logic — validation happens in the API layer, classification of Postgres
// errors happens here.
type PGStore struct {
	Pool *pgxpool.Pool
	// OpsWorkspaceID pins the platform ops workspace (BEX_OPS_WORKSPACE,
	// docs/ADR088-platform-observability-ui.md §4). Two store-level guards key
	// on it: invite redemption exempts it from seat/plan gating
	// (planAllowsJoin — a cap must never silently block onboarding an
	// operator), and account-deletion disposition classifies a sole-member ops
	// workspace as blocked rather than delete (its teardown would lock every
	// operator out of the observability UI). Empty (unset) => both guards inert.
	OpsWorkspaceID string
	// SandboxUsageBilledFrom is the instant sandbox billing switches from the
	// weighted allocated-shape meter to used CPU plus allocated memory, as
	// Render bills (w22/m314, ADR104 D8): the sandbox meter writes by it and
	// the usage reads mark the CPU and memory recorded before it as shown, not
	// billed. An hour boundary; the composition root sets it from the price
	// sheet. Zero means the switch never happens.
	SandboxUsageBilledFrom time.Time
	// AgentSandboxUsageBilledFrom is the same switch for an agent session's
	// sandbox (w6/m566), which kept the weighted meter until then: from it
	// the meter stops writing the weighted meter for it and writes its CPU
	// and memory as billed rows, and attributes them to its session. An hour
	// boundary, never before SandboxUsageBilledFrom. Zero means never.
	AgentSandboxUsageBilledFrom time.Time
	// StorageCapacityBilledFrom is the instant a Postgres database's storage
	// starts billing on its provisioned capacity instead of its used bytes, as
	// Render bills it, and a Key Value's storage stops billing (w4/m713): the
	// usage reads, the billing outbox and the settle totals classify both
	// storage kinds by hour against it (storageShown). A UTC month start; the
	// composition root sets it from the price sheet. Zero means never: capacity
	// is shown at $0 and used bytes bill.
	StorageCapacityBilledFrom time.Time
	// PlanFeeStart is the instant bex starts charging the Pro and Scale plans'
	// monthly fee (BEX_STRIPE_PLAN_FEE_START, w4/m689, docs/ADR030 §2): from it
	// a customer's upgrade or new workspace is charged at once, and a workspace
	// already on the plan 30 days after its notice. Zero means never: no fee, no
	// notice and no waiver.
	PlanFeeStart time.Time
	// SandboxCredentialLockTimeout overrides the per-group write lock timeout
	// for sandbox group credential mutations (default 2s).
	SandboxCredentialLockTimeout time.Duration
	// KickReconciler, when set, asks this process's Reconciler for a pass at
	// once (Reconciler.Kick). A deploy opened behind an adopted waiting deploy
	// waits for that pass to record the deploy ahead (awaitDeployAheadRecorded).
	KickReconciler func()
	// DeployAheadRecordWait bounds that wait (default 5s).
	DeployAheadRecordWait time.Duration
	// gitWebhookReplayInstance identifies this API process's signing-epoch
	// leases. It is process-local and never exposed as a public resource id.
	gitWebhookReplayInstance string
	// requestLocks bounds the connections request-path locks open, and orders
	// them.
	requestLocks requestLocks

	// cliRefreshLocal is IdempotentCLIRefresh's replica-local response cache
	// (codex-security 2026-08 F2), keyed by the inbound token's digest: token
	// responses are never persisted, so only a same-replica duplicate can
	// receive the minting process's response bytes byte-identically. The
	// durable marker decides whether an entry may be served, and no entry
	// outlives its marker.
	cliRefreshLocal core.TTLCache[cliRefreshResponse]
}

func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{Pool: pool, gitWebhookReplayInstance: ids.New(ids.WebhookReplayLease), requestLocks: newRequestLocks()}
}

// The query pool of each process on bex-db. Set, because pgx otherwise takes one
// per CPU of the node (at least 4), and counted, because bex-db accepts 97
// connections besides a superuser's (max_connections 100 less 3 reserved, read
// 2026-12-23). The most each opens, with both replicas and a rollout's extra pod:
//
//   - bex-api: 3 × (APIPoolConns, 1 Blueprint sync listener, 6 request-path
//     locks) = 39, and 7 exclusive passes that a starting pod tries while
//     another holds them = 14 (advisory.go);
//   - the S3 API and the SSH gateway: 3 × ConsumerPoolConns each = 24;
//   - the log forwarder, which has one pod: ConsumerPoolConns = 4;
//   - Grafana's two analytics roles, limited to 6 each = 12, and CloudNativePG's
//     metrics exporter = 2.
//
// That is 95. Count again before raising one or adding an exclusive pass.
//
// Only five of bex-api's six serve queries once a process has waited on an agent
// session: ListenAgentSessionStates takes one then, and keeps it for the life of
// the process.
const (
	APIPoolConns      = 6
	ConsumerPoolConns = 4
)

// NewControlPlanePool is a control-plane process's query pool on bex-db: uri's,
// with maxConns connections at most (APIPoolConns or ConsumerPoolConns) and JIT
// off for every session (w22/m1130). Postgres compiles a plan whose
// estimated cost passes jit_above_cost, and a request-path statement's
// estimate can pass it while the statement itself takes a millisecond: the
// spend-ceiling check assumes its recursive CTE runs ten levels, and on bex-db
// compiling its per-session sums took 109 ms against 0.2 ms to run them.
func NewControlPlanePool(ctx context.Context, uri string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(uri)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = maxConns
	cfg.ConnConfig.RuntimeParams["jit"] = "off"
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Ping reports whether the database is reachable — the /healthz check.
func (s *PGStore) Ping(ctx context.Context) error { return s.Pool.Ping(ctx) }

// withTx runs fn inside one transaction: begin, deferred best-effort rollback,
// commit iff fn returns nil. The commit here is the transaction's ONLY commit —
// fn returns nil early for fast paths and carries results out via closure
// captures. The commit error is fn's caller's error.
func (s *PGStore) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) CreateTenant(ctx context.Context, name, plan string) (Tenant, error) {
	t := Tenant{ID: ids.New(ids.Workspace), Name: name, Plan: plan}
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO tenants (id, name, plan) VALUES ($1, $2, $3) RETURNING created_at`,
		t.ID, name, plan,
	).Scan(&t.CreatedAt)
	if err != nil {
		return Tenant{}, classify("tenant", err)
	}
	return t, nil
}

func (s *PGStore) ListTenants(ctx context.Context) ([]Tenant, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+tenantColumns+` FROM tenants ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// tenantColumns are the public tenant columns scanTenant reads, in order
// (owner_identity_id is internal and never surfaced in the Tenant shape).
const tenantColumns = "id, name, plan, created_at, display_name, require_two_factor, require_google_login, COALESCE(organization_id, ''), privacy"

// tenantColumnsT is tenantColumns for a query that names tenants as t.
const tenantColumnsT = "t.id, t.name, t.plan, t.created_at, t.display_name, t.require_two_factor, t.require_google_login, COALESCE(t.organization_id, ''), t.privacy"

// scanTenant reads tenantColumns off a row.
func scanTenant(row pgx.Row) (Tenant, error) {
	var t Tenant
	err := row.Scan(&t.ID, &t.Name, &t.Plan, &t.CreatedAt, &t.DisplayName, &t.RequireTwoFactor, &t.RequireGoogleLogin, &t.OrganizationID, &t.Privacy)
	return t, err
}

// TenantForIdentity resolves the subject's default workspace — see the Store
// interface for the contract. ORDER BY m.created_at is what makes it a
// *default* rather than an arbitrary row: the bare join returned whichever
// membership Postgres happened to yield first, so a caller with two workspaces
// could resolve to a different one call to call (w6/m11 hit this live). The
// tenant id is the tie-break for two memberships written in the same instant
// (the same-transaction case: a workspace create inserts tenant + membership
// together), so the answer is stable even then.
func (s *PGStore) TenantForIdentity(ctx context.Context, subject string) (Tenant, error) {
	t, err := scanTenant(s.Pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.plan, t.created_at, t.display_name, t.require_two_factor, t.require_google_login, COALESCE(t.organization_id, ''), t.privacy FROM tenants t
		JOIN tenant_members m ON m.tenant_id = t.id
		WHERE m.subject = $1
		ORDER BY m.created_at, t.id
		LIMIT 1`, subject))
	if err != nil {
		return Tenant{}, classify("tenant", err)
	}
	return t, nil
}

// IsMember reports whether the subject belongs to the workspace — the
// membership gate for an explicitly named workspace (w6/m14). A plain existence
// check, so it answers false (not ErrNotFound) for a non-member and for a
// workspace id that does not exist at all: both are "you may not act there".
func (s *PGStore) IsMember(ctx context.Context, subject, tenantID string) (bool, error) {
	var exists bool
	err := s.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM tenant_members WHERE subject = $1 AND tenant_id = $2)`,
		subject, tenantID,
	).Scan(&exists)
	if err != nil {
		return false, classify("workspace", err)
	}
	return exists, nil
}

// CreateTenantWithMember mints a personal tenant for an identity in one
// transaction. The INSERT ... ON CONFLICT (owner_identity_id) DO UPDATE is the
// race-safe idempotent gate: a concurrent first login that already inserted a
// tenant for this identity makes this a no-op that returns the winner's row
// (DO UPDATE exists only to surface RETURNING for the existing row). The
// membership upsert is idempotent for the same reason. The tenant name is its
// id — a unique DNS-safe placeholder.
func (s *PGStore) CreateTenantWithMember(ctx context.Context, identityID, plan string) (Tenant, error) {
	var t Tenant
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockSubjectMembership(ctx, tx, identityID); err != nil {
			return err
		}
		if err := refuseDeletingSubject(ctx, tx, identityID); err != nil {
			return err
		}
		id := ids.New(ids.Workspace)
		var err error
		t, err = scanTenant(tx.QueryRow(ctx, `
		INSERT INTO tenants (id, name, plan, owner_identity_id)
		VALUES ($1, $1, $2, $3)
		ON CONFLICT (owner_identity_id) WHERE owner_identity_id IS NOT NULL
		DO UPDATE SET owner_identity_id = EXCLUDED.owner_identity_id
		RETURNING `+tenantColumns,
			id, plan, identityID))
		if err != nil {
			return classify("tenant", err)
		}
		if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_members (tenant_id, subject, role)
		VALUES ($1, $2, 'admin')
		ON CONFLICT DO NOTHING`, t.ID, identityID); err != nil {
			return classify("member", err)
		}
		return nil
	})
	if err != nil {
		return Tenant{}, err
	}
	return t, nil
}

// AddMember records a PERSON's membership in a tenant (kind defaults to
// 'user') — the platform tenant-create path (store/api.go, an explicit Admin)
// and the invite-acceptance paths. API-key bindings do NOT come through here:
// BindClient writes its own row marked kind='machine' (w5/m103), because the
// two are the same table and shape but not the same thing.
func (s *PGStore) AddMember(ctx context.Context, subject, tenantID, role string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSubjectMembership(ctx, tx, subject); err != nil {
			return err
		}
		if err := refuseDeletingSubject(ctx, tx, subject); err != nil {
			return err
		}
		if err := s.admitToTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO tenant_members (tenant_id, subject, role)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, tenantID, subject, role)
		return err
	})
	if err != nil {
		return classify("member", err)
	}
	return nil
}

// BindClient records that an API key belongs to a tenant: a tenant_members row
// with the key's client_id as subject and role "developer" — least privilege
// that still covers every resource verb, matching the FGA grant apikeys mints
// (w1/m9). The PK is (tenant_id, subject), so a rebind to a DIFFERENT tenant
// is not a PK conflict — delete any existing binding for this client first, in
// the same transaction, so a client is bound to at most one tenant.
func (s *PGStore) BindClient(ctx context.Context, clientID, tenantID string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM tenant_members WHERE subject = $1`, clientID); err != nil {
			return err
		}
		// kind='machine' (w5/m103) is what keeps this row off the Team surface
		// and out of the seat count while still authorizing the key.
		_, err := tx.Exec(ctx, `
			INSERT INTO tenant_members (tenant_id, subject, role, kind)
			VALUES ($1, $2, 'developer', 'machine')`, tenantID, clientID)
		return err
	})
	if err != nil {
		return classify("member", err)
	}
	return nil
}

// ErrRoleUnsettled refuses an API key mint while its creator's own role change
// in the workspace has not converged into OpenFGA yet (w9/m481): the key would
// be seated from a role whose tuples are still moving.
var ErrRoleUnsettled = errors.New("the creator's workspace role change is still being applied")

// BindClientForCreator binds an API key to tenantID at its creator's current
// role there and records the creator on the key's row (w9/m481), returning the
// role it seated. The creator must be a person in the workspace, at any of the
// five member roles, since every member mints keys as on Render (w9/m514):
// anyone else is ErrNotFound. A creator whose own role intent is still queued
// is ErrRoleUnsettled, and a workspace that is being deleted ErrWorkspaceDeleting.
//
// The mint calls it under the workspace advisory lock UpdateMemberRole also
// takes (core.TenantAdvisoryLocker), so a role change and a mint in one workspace
// never interleave: either the key is seated at the new role, or the change
// re-seats the key it finds bound (enqueueRoleReconciliation). So it is with a
// delete of the workspace (StartTenantDelete), which revokes the keys it finds.
func (s *PGStore) BindClientForCreator(ctx context.Context, clientID, tenantID, creator string) (string, error) {
	var role string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := refuseDeletingTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			SELECT role FROM tenant_members
			WHERE tenant_id = $1 AND subject = $2 AND kind = 'user'
			  AND role IN ('admin', 'developer', 'contributor', 'viewer', 'billing')
			FOR SHARE`, tenantID, creator).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("key creator %s: %w", creator, ErrNotFound)
		}
		if err != nil {
			return err
		}
		var pending bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM membership_role_reconciliations WHERE tenant_id = $1 AND subject = $2)`,
			tenantID, creator).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return ErrRoleUnsettled
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenant_members WHERE subject = $1`, clientID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO tenant_members (tenant_id, subject, role, kind, created_by)
			VALUES ($1, $2, $3, 'machine', $4)`, tenantID, clientID, role, creator)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrRoleUnsettled) {
			return "", err
		}
		return "", classify("member", err)
	}
	return role, nil
}

// SetAPIKeyGrant records an API key's grant on its machine row (w9/m496,
// migration 0300): All is NULL (a nil Entries), anything else its
// "permission:level" entries. A key with no binding is ErrNotFound.
func (s *PGStore) SetAPIKeyGrant(ctx context.Context, clientID string, g core.KeyGrant) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE tenant_members SET key_permissions = $2::text[] WHERE subject = $1 AND kind = 'machine'`, clientID, g.Entries())
	if err != nil {
		return classify("member", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("api key %s: %w", clientID, ErrNotFound)
	}
	return nil
}

// APIKeyGrant implements core.KeyGrantResolver: the grant on the key's machine
// row, uncached. A key with no row (unbound, or a client that is not a key)
// and a NULL grant are both All; the dispatch gate decides everything else
// from the key's own tuples and its creator. An organization's audit-log key
// (w1/m657) has no machine row and answers its org's grant, revoked or not.
func (s *PGStore) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	g, _, err := s.BoundAPIKeyGrant(ctx, clientID)
	return g, err
}

// BoundAPIKeyGrant is APIKeyGrant with whether clientID has a machine row at
// all, which the SSH gateway's grant verb answers too (w9/125): a subject
// without one is not a bound key, so its streams have no grant to narrow. An
// organization's audit-log key counts as bound, with a grant that covers no
// stream.
func (s *PGStore) BoundAPIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, bool, error) {
	var machine, all bool
	var entries []string
	var orgID *string
	err := s.Pool.QueryRow(ctx, `
		SELECT m.subject IS NOT NULL, m.key_permissions IS NULL, coalesce(m.key_permissions, '{}'::text[]), k.organization_id
		FROM (SELECT $1::text AS id) c
		LEFT JOIN LATERAL (
			SELECT subject, key_permissions FROM tenant_members
			WHERE subject = c.id AND kind = 'machine' LIMIT 1) m ON true
		LEFT JOIN organization_api_keys k ON k.client_id = c.id`, clientID).Scan(&machine, &all, &entries, &orgID)
	switch {
	case err != nil:
		return core.KeyGrant{}, false, err
	case machine:
		return keyGrantOf(all, entries), true, nil
	case orgID != nil:
		return core.OrganizationKeyGrant(*orgID), true, nil
	}
	return core.AllKeyGrant(), false, nil
}

// APIKeyCreator implements core.KeyCreatorResolver from the key's machine row:
// the creator it records ("" for none), and isKey=false for a subject with no
// such row, a person among them. It needs no Hydra, so it is what holds a
// stream a key opened to its creator's role (core.Base.StreamKeyCreators), and
// the SSH gateway's role can read it.
func (s *PGStore) APIKeyCreator(ctx context.Context, clientID string) (creator string, isKey bool, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT coalesce(created_by, '') FROM tenant_members
		WHERE subject = $1 AND kind = 'machine' LIMIT 1`, clientID).Scan(&creator)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return creator, err == nil, err
}

var _ core.KeyCreatorResolver = (*PGStore)(nil)

// APIKeyGrantsOfTenant is APIKeyGrant for every key bound to tenantID, in one
// query: the list of a workspace's keys reads them all at once.
func (s *PGStore) APIKeyGrantsOfTenant(ctx context.Context, tenantID string) (map[string]core.KeyGrant, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT subject, key_permissions IS NULL, coalesce(key_permissions, '{}'::text[])
		FROM tenant_members WHERE tenant_id = $1 AND kind = 'machine'`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]core.KeyGrant{}
	for rows.Next() {
		var subject string
		var all bool
		var entries []string
		if err := rows.Scan(&subject, &all, &entries); err != nil {
			return nil, err
		}
		out[subject] = keyGrantOf(all, entries)
	}
	return out, rows.Err()
}

func keyGrantOf(all bool, entries []string) core.KeyGrant {
	if all {
		return core.AllKeyGrant()
	}
	return core.KeyGrantFromEntries(entries)
}

// ClientBindingsOfTenants answers which API keys are bound to tenantIDs: each
// bound client id with its workspace, read from the machine rows BindClient
// writes. The enable confirmation of a login requirement assesses these keys
// (w7/m471).
func (s *PGStore) ClientBindingsOfTenants(ctx context.Context, tenantIDs []string) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT subject, tenant_id FROM tenant_members WHERE tenant_id = ANY($1) AND kind = 'machine'`, tenantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var clientID, tenantID string
		if err := rows.Scan(&clientID, &tenantID); err != nil {
			return nil, err
		}
		out[clientID] = tenantID
	}
	return out, rows.Err()
}

// UnbindClient permanently revokes an API key and removes its tenant_members
// rows atomically. The marker also rejects already-issued tokens on every API
// replica. Keys are never reused, so an existing marker remains authoritative.
// A key that was never bound is still revoked without returning an error.
func (s *PGStore) UnbindClient(ctx context.Context, clientID string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO oauth_revocations (subject, client_id, revoked_at)
			VALUES ($1, $1, clock_timestamp())
			ON CONFLICT (subject, client_id) DO NOTHING`, clientID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM tenant_members WHERE subject = $1`, clientID)
		return err
	})
	if err != nil {
		return classify("member", err)
	}
	return nil // idempotent — a key that was never bound is not an error
}

// FirstDeployGeneration is the release generation a service's create-triggered
// deploy runs under: a freshly created Kubernetes object always starts at
// metadata.generation 1, and the reconciler projects this row into exactly such
// an object. bex-api stamps the same value on the CR's release-generation
// annotation, and the two MUST agree — a row pinned to a release the operator
// never reports reads as superseded and closes canceled (w6/m46 t004).
const FirstDeployGeneration int64 = 1

// maxSlugMintAttempts bounds each loop that draws a fresh random slug suffix
// (w4/m19 t002): claimSlug's, and CreateApp's retry on apps_slug_idx. Each
// draw is from a 36^4 space, so exhausting this many is a practical
// impossibility short of a bug — treat it as a real conflict rather than loop
// forever.
const maxSlugMintAttempts = 5

const (
	slugSuffixAlphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	slugSuffixLength   = 4
)

// randomSlugSuffix mints a 4-char base36 suffix ("-xxxx" once joined), the
// same shape Render's own onrender.com suffix uses
// (docs/render-artifacts/duplicate-service-names.md). Not a resource id — the
// slug is a hostname fragment, so it is minted here rather than through
// internal/id (docs/ADR020-identifiers.md scopes that package to id columns).
func randomSlugSuffix() string {
	b := make([]byte, slugSuffixLength)
	for i := range b {
		b[i] = slugSuffixAlphabet[mathrand.IntN(len(slugSuffixAlphabet))]
	}
	return string(b)
}

// suffixedSlug is name with a fresh random "-xxxx" suffix.
func suffixedSlug(name string) string { return name + "-" + randomSlugSuffix() }

// slugBase is the name a service's slug is made from: the service's own, less
// the workspace id it may start with. The workspace's private network knows each
// of its services by its slug and as CRName, and no slug starts as those names
// do, so each names one service there (docs/ADR041 D1).
func slugBase(tenantID, name string) string {
	return strings.TrimLeft(strings.TrimPrefix(name, CRName(tenantID, "")), "-")
}

// isSlugConflict reports whether err is a unique-violation on apps_slug_idx
// specifically — the signal CreateApp retries on with a suffixed slug (a
// concurrent create took the same one), as opposed to a tenant_id+name conflict
// (a real same-workspace duplicate, which must surface to the caller, not be
// silently retried away).
func isSlugConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "apps_slug_idx"
}

// privateHosts is the hosts a service of serviceType answers at on its
// workspace's private network when its slug is slug: the slug itself, for a type
// that takes traffic, and the discovery host (docs/ADR041 D1, D6).
func privateHosts(serviceType, slug string) []string {
	app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: serviceType, Subdomain: slug}}
	var hosts []string
	if app.Spec.InternallyAddressable() {
		hosts = append(hosts, slug)
	}
	if renderenv.HasDiscoveryService(app) {
		hosts = append(hosts, renderenv.DiscoveryServiceName(app))
	}
	return hosts
}

// workspacePrivateHosts is the privateHosts of every service tenantID has. Read
// it under lockServiceNames, so that no other create adds to it.
func workspacePrivateHosts(ctx context.Context, tx pgx.Tx, tenantID string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT a.type, a.slug FROM apps a WHERE a.tenant_id = $1 AND `+serviceAppsOnly, tenantID)
	if err != nil {
		return nil, err
	}
	hosts := map[string]bool{}
	var serviceType, slug string
	_, err = pgx.ForEachRow(rows, []any{&serviceType, &slug}, func() error {
		for _, host := range privateHosts(serviceType, slug) {
			hosts[host] = true
		}
		return nil
	})
	return hosts, err
}

// claimSlug records a.Slug for the service a, or base with a suffix when that
// slug is in use: any service holds or ever held it, or another service of the
// workspace answers at one of its privateHosts. The service_slugs ledger never
// releases a slug (Render never reuses a subdomain:
// docs/render-artifacts/duplicate-service-names.md Rule 4). Claiming with ON
// CONFLICT DO NOTHING keeps a retired common name (web, api) from aborting the
// create's transaction on each attempt, and a concurrent create of the same slug
// waits on the ledger's key. The caller holds lockServiceNames.
func claimSlug(ctx context.Context, tx pgx.Tx, a App, base string) (string, error) {
	taken, err := workspacePrivateHosts(ctx, tx, a.TenantID)
	if err != nil {
		return "", err
	}
	slug := a.Slug
	for range maxSlugMintAttempts + 1 {
		if !slices.ContainsFunc(privateHosts(a.Type, slug), func(host string) bool { return taken[host] }) {
			err := tx.QueryRow(ctx,
				`INSERT INTO service_slugs (slug, service_id) VALUES ($1, $2) ON CONFLICT (slug) DO NOTHING RETURNING slug`,
				slug, a.ID).Scan(&slug)
			if err == nil {
				return slug, nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return "", err
			}
		}
		slug = suffixedSlug(base)
	}
	return "", fmt.Errorf("app: no free slug for %q: %w", base, ErrConflict)
}

// ServiceIDKind returns the id kind minted for a newly created service of
// serviceType: CronJob (crn-) for cron jobs and Service (srv-) for every other
// service type (docs/ADR020-identifiers.md, w35/m936). Existing cron jobs keep
// their stored srv- ids.
func ServiceIDKind(serviceType string) ids.Kind {
	if serviceType == appv1alpha1.TypeCronJob {
		return ids.CronJob
	}
	return ids.Service
}

// CreateApp inserts the app row and opens its first deploy row (trigger
// "create") in one transaction — every store-managed app has exactly one
// deploy the instant it exists, so ListDeploys is never truthfully empty for
// an app the reconciler is about to project (t001: "creating a service
// records deploy #1"). Bundling a second, related insert into the row's own
// creation is the same precedent CreateTenantWithMember already sets (a
// tenant plus its owner membership, one transaction) — an invariant the type
// itself guarantees is safer here than trusting every future caller to
// remember a second call.
//
// The slug (the globally-unique public subdomain, w4/m19 t002) starts as the
// bare name; a slug in use (a live or deleted service's in any workspace, or a
// private host of this one's: see claimSlug) makes it take a random "-xxxx"
// suffix, matching Render's own onrender.com behavior. A tenant_id+name
// collision (the caller's own workspace already has this name) is a real
// conflict and is never retried — it classifies straight to ErrConflict.
//
// The display name is written with the row, so a create under a free-form name
// is one transaction. A build source carrier must arrive with its bds- id
// already minted (the CR and the API name it before the row exists, ADR097);
// every other row gets a new crn- (cron_job) or srv- id, whatever the caller
// passed.
func (s *PGStore) CreateApp(ctx context.Context, a App) (App, error) {
	if a.Type == TypeBuildSource {
		if k, ok := ids.KindOf(a.ID); !ok || k != ids.BuildSource {
			return App{}, fmt.Errorf("app: a build source carrier needs its minted bds- id, got %q", a.ID)
		}
	} else {
		a.ID = ids.New(ServiceIDKind(a.Type))
	}
	base := slugBase(a.TenantID, a.Name)
	a.Slug = base
	// A re-created service's new subdomain sits beside its predecessor's App,
	// whose Ingress and slug Service keep the bare slug until they are gone. The
	// ledger holds that slug too, unless the predecessor was deleted before
	// migration 0278 recorded it. A name with the shape of a public bucket's host
	// (pub-<xid>) would take that bucket's host (ADR112 D4), and one with the
	// shape of a sandbox port's host (sbx-<xid>--<port>) that port's public URL
	// (w22/m937), so either takes a suffix too, as a taken subdomain does. So does
	// the rest of a name that starts with the workspace's id (slugBase).
	if a.ObjectName != "" || base != a.Name || publichost.Reserved(a.Name) || sandboxhost.Reserved(a.Name) {
		a.Slug = suffixedSlug(base)
	}
	for attempt := 0; ; attempt++ {
		deployID := ids.New(ids.Deploy)
		var buildSourceImage string
		err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			// The unique index refuses another service's creation name; a name
			// another service is DISPLAYED as is refused here, under the lock
			// renames take (w8/m47).
			if err := lockServiceNames(ctx, tx, a.TenantID); err != nil {
				return err
			}
			if err := refuseTakenServiceName(ctx, tx, a.TenantID, a.ID, a.Name); err != nil {
				return err
			}
			if a.Type == TypeBuildSource {
				if err := refuseTakenBuildSourceName(ctx, tx, a.TenantID, a.ID, a.DisplayName); err != nil {
					return err
				}
			} else if a.DisplayName != "" {
				if err := refuseTakenServiceName(ctx, tx, a.TenantID, a.ID, a.DisplayName); errors.Is(err, ErrConflict) {
					return ErrServiceLabelTaken
				} else if err != nil {
					return err
				}
			}
			slug, err := claimSlug(ctx, tx, a, base)
			if err != nil {
				return err
			}
			a.Slug = slug
			buildSourceImage = a.BuildSourceImage
			firstCommit := a.FirstDeployCommit
			firstGen := FirstDeployGeneration
			awaitingBuild := false
			if a.BuildSourceID != "" && buildSourceImage == "" && a.Type != TypeBuildSource {
				var err error
				buildSourceImage, firstCommit, firstGen, awaitingBuild, err = resolveLinkedFirstBuildTx(ctx, tx, a.BuildSourceID, firstCommit)
				if err != nil {
					return err
				}
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO apps (id, tenant_id, name, slug, type, repo, image, registry_credential_id, branch, port, replicas, tier, idle_ttl_seconds, suspended, project_id, environment_id, container_policy, port_mode, creation_pending,
				   build_source_id, build_source_image, scope_project_id, display_name, object_name, github_repo_id)
				 VALUES ($1, $2, $3, $4, $5, NULLIF($6,''), NULLIF($7,''), $8, $9, $10, $11, $12, $13, $14, NULLIF($15,''), NULLIF($16,''), $17, $18, $19,
				   NULLIF($20,''), $21, NULLIF($22,''), $23, NULLIF($24,''), $25)
				 RETURNING created_at`,
				a.ID, a.TenantID, a.Name, a.Slug, a.Type, a.Repo, a.Image, a.RegistryCredentialID, a.Branch, a.Port, a.Replicas, a.Tier, a.IdleTTLSeconds, a.Suspended, a.ProjectID, a.EnvironmentID, a.ContainerPolicy, a.PortMode, a.CreationPending,
				a.BuildSourceID, buildSourceImage, a.ScopeProjectID, a.DisplayName, a.ObjectName, a.GitHubRepoID,
			).Scan(&a.CreatedAt); err != nil {
				return err
			}
			if disk := a.InitialDisk; disk != nil {
				if _, err := createDiskTx(ctx, tx, a.TenantID, a.ID, disk.Name, disk.MountPath, disk.SizeGB); err != nil {
					return err
				}
			}
			deployRepo, deployBranch := deploySource(a.Repo, a.Branch, a.Image, TriggerCreate)
			deployRuntime := ""
			if deployRepo != "" {
				deployRuntime = DeployRuntimeFrom(ctx)
			}
			credentialName, err := registryCredentialName(ctx, tx, a.ID, ptr.Deref(a.RegistryCredentialID, ""))
			if err != nil {
				return err
			}
			if a.SkipFirstDeploy {
				deployID = ""
			} else if _, err := tx.Exec(ctx,
				// The resolved commit's author time and build, as every other
				// deploy insert writes them (w4/638).
				// The first release runs the plan the service is created on and
				// pulls with the credential it is created with.
				// When the build source's first build is still running, the
				// create deploy waits on that build (awaiting_build, w37/031)
				// so BuildSucceeded promotes it in place with no canceled row.
				`INSERT INTO deploys (id, app_id, trigger, image, repo, branch, runtime, generation, commit, commit_message, commit_author_at, build_id, status, awaiting_build, triggered_by, plan, registry_credential_name)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''), $13, $14, $15, $16, $17)`,
				deployID, a.ID, TriggerCreate, a.Image, deployRepo, deployBranch, deployRuntime, firstGen, firstCommit.Hash, storable(firstCommit.Message),
				firstCommit.AuthorAt, firstCommit.BuildID, DeployCreated, awaitingBuild, core.SubjectFrom(ctx), a.Tier, credentialName); err != nil {
				return err
			}
			// Retain the name now, in the same transaction, so the service's
			// charges can still name it after it is deleted (w2/m96 t001).
			_, err = tx.Exec(ctx,
				`INSERT INTO resource_display_names (tenant_id, resource_kind, resource_id, display_name)
				 VALUES ($1, $2, $3, $4)
				 ON CONFLICT (tenant_id, resource_kind, resource_id)
				 DO UPDATE SET display_name = EXCLUDED.display_name, updated_at = now()`,
				a.TenantID, ResourceKindService, a.ID, cmp.Or(a.DisplayName, a.Name))
			return err
		})
		if err == nil {
			a.BuildSourceImage = buildSourceImage
			a.FirstDeployID = deployID
			return a, nil
		}
		if isSlugConflict(err) && attempt < maxSlugMintAttempts {
			a.Slug = suffixedSlug(base)
			continue
		}
		return App{}, classify("app", err)
	}
}

const appColumns = `a.id, a.tenant_id, a.name, a.slug, a.type, COALESCE(a.repo,''), COALESCE(a.image,''), a.registry_credential_id,
	a.branch, a.port, a.replicas, a.tier, a.idle_ttl_seconds, a.suspended,
	COALESCE(a.project_id::text,''), COALESCE(a.environment_id::text,''), a.created_at, a.container_policy, a.port_mode, a.creation_pending,
	COALESCE(a.display_name,''), COALESCE(a.build_source_id,''), a.build_source_image, COALESCE(a.scope_project_id,''),
	COALESCE(a.object_name,''), a.github_repo_id`

// SetAppBuildSource links service id to build source carrierID, deploying
// image (empty until the source has built): the source then provides the
// service's source, so its own repo, image and branch are cleared in the same
// write (apps_check admits a linked service with neither). It reports whether
// the row changed: false when it already had this link (updateAppRow).
func (s *PGStore) SetAppBuildSource(ctx context.Context, id, carrierID, image string) (bool, error) {
	return s.updateAppRow(ctx, ` AND type <> '`+TypeBuildSource+`'`,
		`build_source_id = $2, build_source_image = $3, repo = NULL, image = NULL, branch = '', registry_credential_id = NULL, github_repo_id = 0`,
		`(a.build_source_id, a.build_source_image, a.repo, a.image, a.branch, a.registry_credential_id, a.github_repo_id) IS DISTINCT FROM ($2, $3, NULL, NULL, '', NULL, 0)`,
		fmt.Errorf("app %s: %w", id, ErrNotFound), id, carrierID, image)
}

// updateAppRow writes set onto app id's row, among the rows where also
// matches, only when changed holds for it, and reports whether it wrote. A row
// that already holds the values is left as it was, updated_at included, so a
// caller can tell a change from a repeat of one: a Blueprint apply retried
// before the projector copied its first write onto the App records the change
// once (w9/092). set and changed name the row as a; notFound is the error for
// no matching row.
func (s *PGStore) updateAppRow(ctx context.Context, where, set, changed string, notFound error, args ...any) (bool, error) {
	var found, wrote bool
	err := s.Pool.QueryRow(ctx, `
		WITH target AS (SELECT id FROM apps WHERE id = $1`+where+` FOR UPDATE),
		     updated AS (UPDATE apps a SET `+set+`, updated_at = now() FROM target t WHERE a.id = t.id AND (`+changed+`) RETURNING 1)
		SELECT EXISTS (SELECT 1 FROM target), EXISTS (SELECT 1 FROM updated)`, args...).Scan(&found, &wrote)
	if err != nil {
		return false, classify("app", err)
	}
	if !found {
		return false, notFound
	}
	return wrote, nil
}

// SetAppBuildSourceImage selects the carrier build linked service id deploys
// (ADR097): the projector carries it onto spec.buildSource.image. ErrNotFound
// unless the row still links carrierID.
func (s *PGStore) SetAppBuildSourceImage(ctx context.Context, id, carrierID, image string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE apps SET build_source_image = $3, updated_at = now()
		WHERE id = $1 AND build_source_id = $2`, id, carrierID, image)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app %s: %w", id, ErrNotFound)
	}
	return nil
}

// SelectAppBuildSourceImage records image as linked service id's build only
// when it is not already the service's build (ADR097 §5, w9/m180). False when
// the row already has it, so of two fan-outs of one build racing for the same
// service, only one deploys it. ErrNotFound when the row no longer links
// carrierID.
func (s *PGStore) SelectAppBuildSourceImage(ctx context.Context, id, carrierID, image string) (bool, error) {
	var linked, changed bool
	err := s.Pool.QueryRow(ctx, `
		WITH linked AS (
		  SELECT id FROM apps WHERE id = $1 AND build_source_id = $2
		), changed AS (
		  UPDATE apps SET build_source_image = $3, updated_at = now()
		  WHERE id IN (SELECT id FROM linked) AND build_source_image IS DISTINCT FROM $3
		  RETURNING id
		)
		SELECT EXISTS (SELECT 1 FROM linked), EXISTS (SELECT 1 FROM changed)`, id, carrierID, image).Scan(&linked, &changed)
	if err != nil {
		return false, classify("app", err)
	}
	if !linked {
		return false, fmt.Errorf("app %s: %w", id, ErrNotFound)
	}
	return changed, nil
}

// ListBuildSourceLinks returns the services linked to build source carrierID,
// by name (Render's serviceLinks).
func (s *PGStore) ListBuildSourceLinks(ctx context.Context, carrierID string) ([]App, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+appColumns+` FROM apps a WHERE a.build_source_id = $1 ORDER BY a.name`, carrierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []App
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// TypeBuildSource is the apps.type of a Render Build Source carrier row
// (w2/m254). Carriers are not services: every service listing excludes them
// with serviceAppsOnly.
const TypeBuildSource = appv1alpha1.TypeBuildSource

// serviceAppsOnly is the predicate (over alias a) a service listing adds so a
// build source carrier never reads as a service.
const serviceAppsOnly = `a.type <> '` + TypeBuildSource + `'`

// buildSourcesOnly is serviceAppsOnly's complement: the carrier rows.
const buildSourcesOnly = `a.type = '` + TypeBuildSource + `'`

// AppObjectName is the name of the App object a row projects to: its
// ObjectName, else CRName(tenant, name).
func (a App) AppObjectName() string {
	if a.ObjectName != "" {
		return a.ObjectName
	}
	return CRName(a.TenantID, a.Name)
}

func scanApp(row pgx.Row) (App, error) {
	var a App
	err := row.Scan(&a.ID, &a.TenantID, &a.Name, &a.Slug, &a.Type, &a.Repo, &a.Image,
		&a.RegistryCredentialID, &a.Branch, &a.Port, &a.Replicas, &a.Tier, &a.IdleTTLSeconds, &a.Suspended,
		&a.ProjectID, &a.EnvironmentID, &a.CreatedAt, &a.ContainerPolicy, &a.PortMode, &a.CreationPending, &a.DisplayName,
		&a.BuildSourceID, &a.BuildSourceImage, &a.ScopeProjectID, &a.ObjectName, &a.GitHubRepoID)
	return a, err
}

func (s *PGStore) GetApp(ctx context.Context, id string) (App, error) {
	a, err := scanApp(s.Pool.QueryRow(ctx,
		`SELECT `+appColumns+` FROM apps a WHERE a.id = $1`, id))
	if err != nil {
		return App{}, classify("app", err)
	}
	return a, nil
}

// CompleteAppCreation releases an explicitly prepared initial configuration.
// Repeating completion is safe; a concurrently deleted row is never recreated.
// If the service's create deploy waits on a build source build that already
// went live while this row was creation_pending, that build's fan-out is
// reopened so the next reconciler pass promotes the create deploy in place
// (w37/031).
func (s *PGStore) CompleteAppCreation(ctx context.Context, id string) error {
	var found bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var buildSourceID string
		err := tx.QueryRow(ctx,
			`UPDATE apps SET creation_pending = false WHERE id = $1 RETURNING COALESCE(build_source_id, '')`,
			id,
		).Scan(&buildSourceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if buildSourceID == "" {
			return nil
		}
		return reopenBuildFanoutForAwaitingAppTx(ctx, tx, id, buildSourceID)
	})
	if err != nil {
		return classify("app", err)
	}
	if !found {
		return fmt.Errorf("app %s: %w", id, ErrNotFound)
	}
	return nil
}

// GetAppProtectedStatus resolves a store-managed App's protectedStatus via
// its Environment (w6/m19, apps.Service's destructive-verb guard,
// apps/protection.go): "unprotected" when the App has no environment_id, or
// its environment's own protected_status column otherwise. "unprotected" is
// the same literal 0024_environment_acl.up.sql defaults protected_status to
// — an App outside any environment behaves exactly like one in a freshly
// created, unprotected environment.
func (s *PGStore) GetAppProtectedStatus(ctx context.Context, appID string) (string, error) {
	var protectedStatus *string
	err := s.Pool.QueryRow(ctx,
		`SELECT e.protected_status FROM apps a LEFT JOIN environments e ON e.id = a.environment_id WHERE a.id = $1`,
		appID,
	).Scan(&protectedStatus)
	if err != nil {
		return "", classify("app", err)
	}
	if protectedStatus == nil {
		return "unprotected", nil
	}
	return *protectedStatus, nil
}

// GetEnvironmentProtectedStatus returns an Environment's protectedStatus.
// Missing, NULL, and empty values are all unprotected: protection is opt-in,
// and a resource may race with deletion of its Environment row. Either id
// spelling names the row: a view's public evm- alias read as missing made a
// protected environment's group read as unprotected (w4/m594).
func (s *PGStore) GetEnvironmentProtectedStatus(ctx context.Context, environmentID string) (string, error) {
	var protectedStatus *string
	err := s.Pool.QueryRow(ctx,
		`SELECT protected_status FROM environments WHERE id = $1`,
		ids.EnvironmentStorageID(environmentID),
	).Scan(&protectedStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return "unprotected", nil
	}
	if err != nil {
		return "", err
	}
	if protectedStatus == nil || *protectedStatus == "" {
		return "unprotected", nil
	}
	return *protectedStatus, nil
}

func (s *PGStore) ListApps(ctx context.Context) ([]App, error) {
	return s.listAppsWhere(ctx, serviceAppsOnly)
}

// ListBuildSourceCarriers lists every build source carrier row (w2/m254):
// the usage meter bills their builds, which ListApps leaves out.
func (s *PGStore) ListBuildSourceCarriers(ctx context.Context) ([]App, error) {
	return s.listAppsWhere(ctx, buildSourcesOnly)
}

// ListWorkspaceApps lists one workspace's rows of both kinds, services and
// build source carriers: everything of its that bills under an apps id.
func (s *PGStore) ListWorkspaceApps(ctx context.Context, tenantID string) ([]App, error) {
	return s.listAppsWhere(ctx, `a.tenant_id = $1`, tenantID)
}

func (s *PGStore) listAppsWhere(ctx context.Context, where string, args ...any) ([]App, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+appColumns+` FROM apps a WHERE `+where+` ORDER BY a.created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []App
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteApp's database trigger closes and retains disk size periods so a
// service removed before its last hourly rollup still owes that interval.
func (s *PGStore) DeleteApp(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM apps WHERE id = $1`, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "apps_build_source_id_fkey" {
		// A build source still linked by a service (w2/m254): the services
		// must be unlinked first, which is a conflict, not a missing row.
		return fmt.Errorf("build source %s has linked services: %w", id, ErrConflict)
	}
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app %s: %w", id, ErrNotFound)
	}
	return nil
}

func (s *PGStore) CreateDomain(ctx context.Context, appID, host string, primary bool) (Domain, error) {
	now := time.Now().UTC()
	d := Domain{ID: ids.New(ids.Domain), AppID: appID, Host: host, Primary: primary, ClaimState: "verified", VerifiedAt: &now}
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO domains (id, app_id, host, is_primary, claim_state, verified_at)
		 VALUES ($1, $2, $3, $4, 'verified', $5)
		 RETURNING created_at`,
		d.ID, appID, host, primary, now,
	).Scan(&d.CreatedAt)
	if err != nil {
		return Domain{}, classify("domain", err)
	}
	return d, nil
}

// expiredPendingClaim selects a domain row that is unverified and past the 48
// hours that bound a reservation. created_at is the first claim's time even
// across a delete and re-add (migration 0261), so deleting and adding a claim
// again does not restart the bound. Verified rows never match.
const expiredPendingClaim = `claim_state = 'pending' AND created_at < now() - interval '48 hours'`

const domainClaimColumns = `id, app_id, host, is_primary, COALESCE(redirect_for_name, ''),
	claim_state, verification_reason, verification_attempts,
	last_verification_at, verified_at, created_at`

func scanDomainClaim(row rowScanner) (Domain, error) {
	var d Domain
	err := row.Scan(&d.ID, &d.AppID, &d.Host, &d.Primary, &d.RedirectForName,
		&d.ClaimState, &d.VerificationReason, &d.VerificationAttempts,
		&d.LastVerificationAt, &d.VerifiedAt, &d.CreatedAt)
	return d, err
}

// AddDomainClaim creates one globally-unique pending claim. A same-App retry
// returns the exact existing row, clearing redirect intent on an explicit
// add and preserving it for generated partners. A claim
// owned by another App remains a conflict until expiry, including a www/apex
// partner the caller passes.
func (s *PGStore) AddDomainClaim(ctx context.Context, appID, host, redirectForName, partner string) (Domain, bool, error) {
	var redirect any
	if redirectForName != "" {
		redirect = redirectForName
	}
	var d Domain
	created := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if partner != "" {
			if err := lockDomainOverlap(ctx, tx, host); err != nil {
				return err
			}
		}
		// SECURITY (finding-6): expired pending claims are reclaimed atomically
		// before evaluating the global uniqueness conflict. Without expiry a
		// tenant can squat any hostname indefinitely without ever pointing its
		// DNS here. 48h bounds the reservation while keeping a fresh pending
		// claim conflicting during its setup window. Verified rows are never
		// reclaimed.
		if _, err := tx.Exec(ctx, `DELETE FROM domains WHERE host = $1 AND `+expiredPendingClaim+
			` AND ($3::bool OR app_id <> $2)`, host, appID, redirectForName == ""); err != nil {
			return err
		}
		var insertErr error
		d, insertErr = scanDomainClaim(tx.QueryRow(ctx,
			`INSERT INTO domains (id, app_id, host, is_primary, redirect_for_name, claim_state)
			 VALUES ($1, $2, $3, false, $4, 'pending')
			 ON CONFLICT (host) DO NOTHING
			 RETURNING `+domainClaimColumns,
			ids.New(ids.Domain), appID, host, redirect))
		if insertErr == nil {
			if err := refuseActiveDomainPartner(ctx, tx, appID, partner); err != nil {
				return err
			}
			created = true
			return nil
		}
		if !errors.Is(insertErr, pgx.ErrNoRows) {
			return insertErr
		}
		existing, err := scanDomainClaim(tx.QueryRow(ctx,
			`SELECT `+domainClaimColumns+` FROM domains WHERE host = $1 FOR UPDATE`, host))
		if err != nil {
			return err
		}
		if existing.AppID != appID {
			// Expired pending owned by another app was already deleted above;
			// a remaining row here is either verified (never reclaim) or fresh
			// pending within the proof window — both remain conflicts.
			return ErrConflict
		}
		d = existing
		if redirectForName != "" || existing.RedirectForName == "" {
			return nil
		}
		d, err = scanDomainClaim(tx.QueryRow(ctx,
			`UPDATE domains SET redirect_for_name = NULL WHERE app_id = $1 AND host = $2 RETURNING `+domainClaimColumns,
			appID, host))
		return err
	})
	if err != nil {
		return Domain{}, false, classify("domain", err)
	}
	return d, created, nil
}

// GetDomainClaim returns one exact host claim owned by appID.
func (s *PGStore) GetDomainClaim(ctx context.Context, appID, host string) (Domain, error) {
	d, err := scanDomainClaim(s.Pool.QueryRow(ctx,
		`SELECT `+domainClaimColumns+` FROM domains WHERE app_id = $1 AND host = $2`, appID, host))
	if errors.Is(err, pgx.ErrNoRows) {
		return Domain{}, ErrNotFound
	}
	return d, err
}

// ListDomainClaims returns pending and verified claims in stable projection
// order, primary first and then creation order.
// collectDomainClaims drains a claim query into rows (the one scan loop both
// list functions share).
func collectDomainClaims(rows pgx.Rows, err error) ([]Domain, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Domain
	for rows.Next() {
		d, err := scanDomainClaim(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) ListDomainClaims(ctx context.Context, appID string) ([]Domain, error) {
	return collectDomainClaims(s.Pool.Query(ctx,
		`SELECT `+domainClaimColumns+` FROM domains WHERE app_id = $1 ORDER BY is_primary DESC, created_at, id`, appID))
}

// CountWorkspaceDomainClaims returns how many claims (pending and verified) one
// workspace holds across all its apps — the per-workspace custom-domain quota
// check (BEX_MAX_CUSTOM_DOMAINS_PER_WORKSPACE, codex-security round 18),
// mirroring CountGitConnections.
func (s *PGStore) CountWorkspaceDomainClaims(ctx context.Context, workspaceID string) (int, error) {
	var n int
	if err := s.Pool.QueryRow(ctx,
		`SELECT count(*) FROM domains d JOIN apps a ON a.id = d.app_id WHERE a.tenant_id = $1`, workspaceID,
	).Scan(&n); err != nil {
		return 0, classify("domain", err)
	}
	return n, nil
}

// ListPendingDomainClaims returns still-unverified claims that are DUE for
// another check, across all apps, for the verification sweep: never-checked
// rows first, then least-recently checked, bounded per tick. The due rule is
// an exponential backoff from the recorded attempts (30s doubling, capped at
// 1h), so a claim whose tenant never creates the record decays to one DNS
// check + one attempt write per hour instead of one per sweep tick forever.
// Workspaces held by billing do not occupy a slot or change a claim's backoff.
// Once enforcement lifts, any claim that was due remains eligible.
// A manual Verify bypasses this list entirely and always checks now.
func (s *PGStore) ListPendingDomainClaims(ctx context.Context, limit int) ([]Domain, error) {
	if limit <= 0 {
		limit = 100
	}
	return collectDomainClaims(s.Pool.Query(ctx,
		`SELECT `+domainClaimColumns+` FROM domains
		 WHERE claim_state = 'pending'
		   AND (last_verification_at IS NULL
		        OR last_verification_at <= now() - LEAST(interval '1 hour',
		             interval '30 seconds' * power(2, LEAST(verification_attempts, 7)::double precision)))
		   AND NOT EXISTS (
		         SELECT 1
		         FROM apps a
		         JOIN billing_lifecycles b ON b.workspace_id = a.tenant_id
		         WHERE a.id = domains.app_id AND a.tenant_id <> $3 AND b.status = ANY($2))
		 ORDER BY last_verification_at ASC NULLS FIRST, created_at, id LIMIT $1`,
		limit, billingMutationHeldStatuses[:], core.DefaultTenant))
}

// RecordDomainVerificationAttempt records a failed resolver attempt and its
// bounded conflict reason (empty for ordinary unpointed DNS) without changing
// claim state.
func (s *PGStore) RecordDomainVerificationAttempt(ctx context.Context, appID, id string, at time.Time, reason string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE domains
		 SET verification_attempts = verification_attempts + 1,
		     last_verification_at = $3,
		     verification_reason = $4
		 WHERE app_id = $1 AND id = $2 AND claim_state = 'pending'`, appID, id, at, storable(reason))
	return err
}

// PromoteDomainClaim atomically promotes the same pending row the caller
// checked; promoted reports whether THIS call flipped it (false when another
// replica won the race — the row comes back already verified, and the caller
// must not re-run promotion side effects like projection kicks or the
// verified audit event). A concurrent delete/recreate cannot promote the new
// row (the id changed) and is ErrConflict, as is an unknown id.
//
// A claim that a verified domain of another workspace overlaps through a
// wildcard is ErrDomainCovered and stays pending (w4/m326). The check and the
// write run in one transaction under the advisory lock of the claim's overlap
// domain (lockDomainOverlap), so of two replicas promoting an overlapping
// pair at once only the first verifies, whatever their host-claim indexes
// held.
func (s *PGStore) PromoteDomainClaim(ctx context.Context, appID, id string, at time.Time, partner string) (d Domain, promoted bool, err error) {
	read := func(tx pgx.Tx) (Domain, error) {
		return scanDomainClaim(tx.QueryRow(ctx,
			`SELECT `+domainClaimColumns+` FROM domains WHERE app_id = $1 AND id = $2`, appID, id))
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		current, err := read(tx)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if current.ClaimState == "verified" {
			d = current
			return nil
		}
		if err := lockDomainOverlap(ctx, tx, current.Host); err != nil {
			return err
		}
		if partner != "" {
			var verified bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM domains WHERE host = $1 AND app_id <> $2 AND claim_state = 'verified'
			)`, partner, appID).Scan(&verified); err != nil {
				return err
			}
			if verified {
				return ErrDomainPartnerVerified
			}
		}
		if covered, err := verifiedOverlapElsewhere(ctx, tx, appID, current.Host); err != nil {
			return err
		} else if covered {
			return ErrDomainCovered
		}
		d, err = scanDomainClaim(tx.QueryRow(ctx,
			`UPDATE domains
			 SET claim_state = 'verified', verified_at = $3,
			     verification_attempts = verification_attempts + 1, last_verification_at = $3,
			     verification_reason = ''
			 WHERE app_id = $1 AND id = $2 AND claim_state = 'pending'
			 RETURNING `+domainClaimColumns, appID, id, at))
		if err == nil {
			promoted = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Promoted or deleted by another replica while this one waited.
		d, err = read(tx)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && d.ClaimState != "verified") {
			return ErrConflict
		}
		return err
	})
	if err != nil {
		return Domain{}, false, err
	}
	return d, promoted, nil
}

// ReplaceDomainClaims atomically reconciles a declaration set while preserving
// unchanged rows' claim state. Newly introduced hosts start pending.
func (s *PGStore) ReplaceDomainClaims(ctx context.Context, appID string, declarations []DomainDeclaration) ([]Domain, error) {
	seen := make(map[string]struct{}, len(declarations))
	for _, declaration := range declarations {
		if declaration.Host == "" {
			continue
		}
		if _, exists := seen[declaration.Host]; exists {
			return nil, fmt.Errorf("domain: %w", ErrInvalid)
		}
		seen[declaration.Host] = struct{}{}
	}
	var out []Domain
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, `SELECT id FROM apps WHERE id = $1 FOR UPDATE`, appID).Scan(&locked); err != nil {
			return err
		}
		// Reclaim the declared hosts whose pending claim by another app is past
		// its 48 hours, as AddDomainClaim does, so the Blueprint and
		// service-create paths honour the same bound (w21/m394 t013).
		if _, err := tx.Exec(ctx,
			`DELETE FROM domains WHERE host = ANY($1::text[]) AND app_id <> $2 AND `+expiredPendingClaim,
			slices.Collect(maps.Keys(seen)), appID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE domains SET is_primary = false WHERE app_id = $1`, appID); err != nil {
			return err
		}
		hosts := make([]string, 0, len(seen))
		for _, declaration := range declarations {
			if declaration.Host == "" {
				continue
			}
			hosts = append(hosts, declaration.Host)
			var redirect any
			if declaration.RedirectForName != "" {
				redirect = declaration.RedirectForName
			}
			tag, err := tx.Exec(ctx,
				`INSERT INTO domains (id, app_id, host, is_primary, redirect_for_name, claim_state)
				 VALUES ($1, $2, $3, $4, $5, 'pending')
				 ON CONFLICT (host) DO UPDATE
				 SET is_primary = EXCLUDED.is_primary, redirect_for_name = EXCLUDED.redirect_for_name
				 WHERE domains.app_id = EXCLUDED.app_id`,
				ids.New(ids.Domain), appID, declaration.Host, declaration.Primary, redirect)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrConflict
			}
		}
		if len(hosts) == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM domains WHERE app_id = $1`, appID); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx,
			`DELETE FROM domains WHERE app_id = $1 AND NOT (host = ANY($2::text[]))`, appID, hosts); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT `+domainClaimColumns+` FROM domains WHERE app_id = $1 ORDER BY is_primary DESC, created_at, id`, appID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			d, err := scanDomainClaim(rows)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, classify("domain", err)
	}
	return out, nil
}

func (s *PGStore) DeleteDomain(ctx context.Context, appID, host string) error {
	tag, err := s.Pool.Exec(ctx,
		`DELETE FROM domains WHERE app_id = $1 AND host = $2`, appID, host)
	if err != nil {
		return classify("domain", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("domain: %w", ErrNotFound)
	}
	return nil
}

// AddDomain appends or updates a non-primary domain row for apps.IntentStore.
// Re-adding a host this app already owns updates redirect_for_name (used when an
// auto-paired sibling becomes explicit); another app owning it is a real
// cross-app conflict.
func (s *PGStore) AddDomain(ctx context.Context, appID, host, redirectForName string) error {
	d := Domain{ID: ids.New(ids.Domain), AppID: appID, Host: host, RedirectForName: redirectForName}
	var redirect any
	if redirectForName != "" {
		redirect = redirectForName
	}
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO domains (id, app_id, host, is_primary, redirect_for_name, claim_state, verified_at)
		 VALUES ($1, $2, $3, false, $4, 'verified', now())`, d.ID, appID, host, redirect)
	if err == nil {
		return nil
	}
	err = classify("domain", err)
	if errors.Is(err, ErrConflict) {
		if owner, ok, e := s.DomainOwner(ctx, host); e == nil && ok && owner == appID {
			_, e = s.Pool.Exec(ctx,
				`UPDATE domains SET redirect_for_name = $3 WHERE app_id = $1 AND host = $2`,
				appID, host, redirect)
			return e
		}
		return ErrConflict
	}
	return err
}

// DomainOwner returns the app id that owns host, or ok=false if the host is
// unclaimed. Backs AddDomain's same-app-vs-cross-app conflict decision, and
// names the service a refused add links when it is in the caller's own
// workspace (apps.domainInUse, w2/095).
func (s *PGStore) DomainOwner(ctx context.Context, host string) (string, bool, error) {
	var appID string
	err := s.Pool.QueryRow(ctx, `SELECT app_id FROM domains WHERE host = $1`, host).Scan(&appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return appID, true, nil
}

// RemoveDomain deletes a domain row for apps.IntentStore. If host is the
// canonical target of an auto-generated redirecting sibling, that sibling is
// deleted in the same statement: preserving it while clearing its redirect
// would silently turn a generated redirect into a directly served claim.
// Deleting the redirecting sibling itself leaves the canonical host unchanged.
// A sibling the tenant explicitly re-added has a NULL redirect_for_name and is
// therefore independent. The operation is idempotent (not-found is ignored).
func (s *PGStore) RemoveDomain(ctx context.Context, appID, host string) error {
	_, err := s.Pool.Exec(ctx,
		`DELETE FROM domains WHERE app_id = $1 AND (host = $2 OR redirect_for_name = $2)`, appID, host)
	return classify("domain", err)
}

// ReplaceDomains atomically reconciles one App's complete domain set. Locking
// the App row serializes concurrent re-syncs of the same service; the global
// UNIQUE(domains.host) index arbitrates claims between different services.
// Any conflict rolls the transaction back, preserving the former set.
func (s *PGStore) ReplaceDomains(ctx context.Context, appID, primary string, hosts []string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, `SELECT id FROM apps WHERE id = $1 FOR UPDATE`, appID).Scan(&locked); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM domains WHERE app_id = $1`, appID); err != nil {
			return err
		}
		insert := func(host string, primary bool) error {
			if host == "" {
				return nil
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO domains (id, app_id, host, is_primary, claim_state, verified_at)
				 VALUES ($1, $2, $3, $4, 'verified', now())`,
				ids.New(ids.Domain), appID, host, primary)
			return err
		}
		if err := insert(primary, true); err != nil {
			return err
		}
		for _, host := range hosts {
			if err := insert(host, false); err != nil {
				return err
			}
		}
		return nil
	})
	return classify("domain", err)
}

func (s *PGStore) ListDesiredApps(ctx context.Context) ([]DesiredApp, error) {
	// LEFT JOIN environments so a member row carries its environment's rules
	// (w4/m28), which a CR the projector (re)creates is born with and every
	// other is compared with (DesiredApp.EnvironmentRules).
	rows, err := s.Pool.Query(ctx,
		`SELECT `+appColumns+`, t.name, e.ip_allow_list, COALESCE(e.network_isolation_enabled, false), a.source_revision, t.overlapping_deploy_policy, t.plan,
		        GREATEST(a.updated_at, (SELECT max(d.created_at) FROM deploys d WHERE d.app_id = a.id))
		 FROM apps a JOIN tenants t ON t.id = a.tenant_id
		 LEFT JOIN environments e ON e.id = a.environment_id ORDER BY a.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DesiredApp
	index := map[string]int{}
	for rows.Next() {
		var d DesiredApp
		var envRules []byte
		var isolated bool
		err := rows.Scan(&d.ID, &d.TenantID, &d.Name, &d.Slug, &d.Type, &d.Repo, &d.Image,
			&d.RegistryCredentialID, &d.Branch, &d.Port, &d.Replicas, &d.Tier, &d.IdleTTLSeconds, &d.Suspended,
			&d.ProjectID, &d.EnvironmentID, &d.CreatedAt, &d.ContainerPolicy, &d.PortMode, &d.CreationPending, &d.DisplayName,
			&d.BuildSourceID, &d.BuildSourceImage, &d.ScopeProjectID, &d.ObjectName, &d.GitHubRepoID, &d.TenantName, &envRules, &isolated, &d.SourceRevision, &d.OverlappingDeployPolicy, &d.TenantPlan, &d.ChangedAt)
		if err != nil {
			return nil, err
		}
		if d.EnvironmentID != "" && envRules != nil {
			var entries []core.IPAllowListEntry
			if err := json.Unmarshal(envRules, &entries); err != nil {
				return nil, err
			}
			d.EnvironmentRules = Environment{NetworkIsolationEnabled: isolated, IPAllowList: entries}.MemberRules()
		}
		index[d.ID] = len(out)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Attach the primary domain to PrimaryHost (projection's spec.host), keep
	// non-primary domains in Hosts, and carry redirect metadata for verified
	// redirecting siblings whose canonical target claim exists on the App (even
	// while that target is still pending DNS verification), matching
	// applyVerifiedDomainClaims.
	drows, err := s.Pool.Query(ctx,
		`SELECT d.app_id, d.host, d.is_primary,
		        CASE WHEN d.redirect_for_name IS NOT NULL AND d.redirect_for_name <> '' AND d.redirect_for_name <> d.host AND EXISTS (
		            SELECT 1 FROM domains target
		            WHERE target.app_id = d.app_id
		              AND target.host = d.redirect_for_name)
		        THEN d.redirect_for_name ELSE '' END
		 FROM domains d
		 WHERE d.claim_state = 'verified'
		 ORDER BY d.is_primary DESC, d.created_at`)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var appID, host, redirectForName string
		var primary bool
		if err := drows.Scan(&appID, &host, &primary, &redirectForName); err != nil {
			return nil, err
		}
		if i, ok := index[appID]; ok {
			if primary {
				out[i].PrimaryHost = host
			} else {
				out[i].Hosts = append(out[i].Hosts, host)
			}
			if redirectForName != "" {
				if out[i].HostRedirects == nil {
					out[i].HostRedirects = map[string]string{}
				}
				out[i].HostRedirects[host] = redirectForName
			}
		}
	}
	if err := drows.Err(); err != nil {
		return nil, err
	}
	// Attach each service's live disk (ADR082). Only live rows are selected, so
	// a soft-deleted disk projects as absent, which is what detaches the volume.
	krows, err := s.Pool.Query(ctx,
		`SELECT `+diskColumns+` FROM service_disks WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer krows.Close()
	for krows.Next() {
		disk, err := scanDisk(krows)
		if err != nil {
			return nil, err
		}
		if i, ok := index[disk.AppID]; ok {
			out[i].Disk = &disk
		}
	}
	return out, krows.Err()
}

const diskColumns = `id, tenant_id, app_id, name, mount_path, size_gb, created_at, updated_at, deleted_at`

func scanDisk(row rowScanner) (Disk, error) {
	var d Disk
	err := row.Scan(&d.ID, &d.TenantID, &d.AppID, &d.Name, &d.MountPath, &d.SizeGB,
		&d.CreatedAt, &d.UpdatedAt, &d.DeletedAt)
	return d, err
}

// CreateDisk inserts the disk and opens its first size period in one
// transaction, so a disk can never exist unmetered or be metered before it
// exists.
func (s *PGStore) CreateDisk(ctx context.Context, tenantID, appID, name, mountPath string, sizeGB int32) (Disk, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Disk{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	disk, err := createDiskTx(ctx, tx, tenantID, appID, name, mountPath, sizeGB)
	if err != nil {
		return Disk{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Disk{}, err
	}
	return disk, nil
}

// createDiskTx is shared by explicit attachment and atomic service creation.
func createDiskTx(ctx context.Context, tx pgx.Tx, tenantID, appID, name, mountPath string, sizeGB int32) (Disk, error) {
	diskID := ids.New(ids.Disk)
	row := tx.QueryRow(ctx,
		`INSERT INTO service_disks (id, tenant_id, app_id, name, mount_path, size_gb)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+diskColumns,
		diskID, tenantID, appID, name, mountPath, sizeGB)
	disk, err := scanDisk(row)
	if err != nil {
		// The partial unique index on a live disk per app surfaces a second
		// disk as a duplicate-key violation, which classify maps to conflict.
		return Disk{}, classify("disk", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO service_disk_sizes (disk_id, size_gb, from_ts) VALUES ($1, $2, $3)`,
		disk.ID, sizeGB, disk.CreatedAt); err != nil {
		// from_ts is the row's own created_at (also the DB clock), so the first
		// period starts exactly when the disk starts existing.
		return Disk{}, classify("disk", err)
	}
	return disk, nil
}

func (s *PGStore) GetDisk(ctx context.Context, id string) (Disk, error) {
	disk, err := scanDisk(s.Pool.QueryRow(ctx,
		`SELECT `+diskColumns+` FROM service_disks WHERE id = $1 AND deleted_at IS NULL`, id))
	if err != nil {
		return Disk{}, classify("disk", err)
	}
	return disk, nil
}

func (s *PGStore) ListDisks(ctx context.Context, tenantID, appID string) ([]Disk, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+diskColumns+` FROM service_disks
		 WHERE tenant_id = $1 AND ($2 = '' OR app_id = $2) AND deleted_at IS NULL
		 ORDER BY created_at DESC, id`, tenantID, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Disk{}
	for rows.Next() {
		disk, err := scanDisk(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, disk)
	}
	return out, rows.Err()
}

// UpdateDisk applies the mutable fields. A size change closes the current
// period and opens a new one at the same instant, so the meter integrates the
// old size right up to the grow and the new size from it — a disk grown
// mid-hour bills both, which is what makes the invoice reproducible.
func (s *PGStore) UpdateDisk(ctx context.Context, id string, name, mountPath *string, sizeGB *int32) (Disk, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Disk{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := scanDisk(tx.QueryRow(ctx,
		`SELECT `+diskColumns+` FROM service_disks WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
	if err != nil {
		return Disk{}, classify("disk", err)
	}
	if sizeGB != nil && *sizeGB < current.SizeGB {
		return Disk{}, fmt.Errorf("disk: %w: size can only grow (current %dGB, requested %dGB)",
			ErrInvalid, current.SizeGB, *sizeGB)
	}

	// Every period boundary comes from the DATABASE clock, never Go's. The two
	// clocks can disagree by more than the gap between a create and a grow, and
	// a to_ts behind its own from_ts is both a constraint violation and, worse,
	// negative billed time. Inside one transaction now() is the transaction
	// timestamp, so the close and the open land on the same instant exactly.
	if sizeGB != nil && *sizeGB > current.SizeGB {
		if _, err := tx.Exec(ctx,
			`UPDATE service_disk_sizes SET to_ts = now() WHERE disk_id = $1 AND to_ts IS NULL`,
			id); err != nil {
			return Disk{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO service_disk_sizes (disk_id, size_gb, from_ts) VALUES ($1, $2, now())`,
			id, *sizeGB); err != nil {
			return Disk{}, err
		}
	}
	updated, err := scanDisk(tx.QueryRow(ctx,
		`UPDATE service_disks
		    SET name = COALESCE($2, name),
		        mount_path = COALESCE($3, mount_path),
		        size_gb = GREATEST(size_gb, COALESCE($4, size_gb)),
		        updated_at = now()
		  WHERE id = $1 AND deleted_at IS NULL
		 RETURNING `+diskColumns, id, name, mountPath, sizeGB))
	if err != nil {
		return Disk{}, classify("disk", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Disk{}, err
	}
	return updated, nil
}

// DeleteDisk soft-deletes and closes the open size period in one transaction:
// the instant billing stops is the same instant the volume is released.
func (s *PGStore) DeleteDisk(ctx context.Context, id string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE service_disks SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`,
		id)
	if err != nil {
		return classify("disk", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("disk: %w", ErrNotFound)
	}
	// Same transaction clock as the deletion above, so the moment billing stops
	// is exactly the moment the volume is released.
	if _, err := tx.Exec(ctx,
		`UPDATE service_disk_sizes SET to_ts = now() WHERE disk_id = $1 AND to_ts IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DiskUsageForWindow returns provisioned disk GB-seconds per service for the
// half-open window [from, to).
//
// It integrates the size periods rather than sampling a current size, so a
// disk grown mid-window contributes its old size up to the change and its new
// size after it, and a disk deleted mid-window contributes only up to the
// deletion. Because it reads committed control-plane rows, the same window
// recomputed later yields the same number — which is what lets the invoice be
// re-derived, and what makes the meter independent of the app cluster.
//
// The disk of a service that has never had a deploy has no volume yet, so it
// counts nothing until the first one (w7/125).
func (s *PGStore) DiskUsageForWindow(ctx context.Context, from, to time.Time) ([]DiskUsageRow, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT d.tenant_id, d.app_id,
		        SUM(s.size_gb * EXTRACT(EPOCH FROM (
		            LEAST(COALESCE(s.to_ts, $2), $2) - GREATEST(s.from_ts, $1)
		        )))::bigint
		   FROM service_disk_sizes s
		   JOIN service_disks d ON d.id = s.disk_id
		  WHERE s.from_ts < $2 AND (s.to_ts IS NULL OR s.to_ts > $1)
		    AND NOT EXISTS (
		        SELECT 1 FROM apps a
		         WHERE a.id = d.app_id AND NOT EXISTS (SELECT 1 FROM deploys p WHERE p.app_id = a.id))
		  GROUP BY d.tenant_id, d.app_id`, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DiskUsageRow{}
	for rows.Next() {
		var r DiskUsageRow
		if err := rows.Scan(&r.TenantID, &r.AppID, &r.GBSeconds); err != nil {
			return nil, err
		}
		if r.GBSeconds < 0 {
			r.GBSeconds = 0
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestDiskUsageWindow is the newest window the provisioned-disk meter has
// recorded for any disk: that meter's cursor, since it writes a window's rows
// for every disk at once rather than disk by disk.
func (s *PGStore) LatestDiskUsageWindow(ctx context.Context) (time.Time, bool, error) {
	var window *time.Time
	if err := s.Pool.QueryRow(ctx, latestDiskUsageWindowSQL).Scan(&window); err != nil {
		return time.Time{}, false, err
	}
	if window == nil {
		return time.Time{}, false, nil
	}
	return window.UTC(), true, nil
}

// latestDiskUsageWindowSQL reads one entry, the newest, of the disk rows' own
// index (0431, w22/109). The kind is a literal so that a generic plan can use
// that partial index too: with it as a parameter, each call read all of
// usage_hourly.
const latestDiskUsageWindowSQL = `SELECT MAX(window_start) FROM usage_hourly WHERE kind = '` + UsageKindDiskGBSeconds + `'`

func (s *PGStore) SetAppSuspended(ctx context.Context, id string, suspended bool) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET suspended = $2, updated_at = now() WHERE id = $1`,
		id, suspended)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

// SetAppTier updates the row's tier (the apps feature's plan-change verb
// validates it against lego/types/tiers before calling this). The projector
// carries it onto spec.tier the same way it carries suspended. It reports
// whether the row changed (updateAppRow).
func (s *PGStore) SetAppTier(ctx context.Context, id string, tier string) (bool, error) {
	return s.updateAppRow(ctx, "", `tier = $2`, `a.tier IS DISTINCT FROM $2`, fmt.Errorf("app: %w", ErrNotFound), id, tier)
}

// SetAppPort saves both the port and whether it overrides image discovery.
// A projector resync must not undo a successful service-port update.
func (s *PGStore) SetAppPort(ctx context.Context, id string, port int32, mode string) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET port = $2, port_mode = $3, updated_at = now() WHERE id = $1`, id, port, mode)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

// SetAppContainerPolicy moves one row to a persisted container policy; only
// the operator-run migration calls it (w6/m149 t008). The CHECK refuses an
// unknown policy.
func (s *PGStore) SetAppContainerPolicy(ctx context.Context, id, policy string) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET container_policy = $2, updated_at = now() WHERE id = $1`, id, policy)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

// SetAppReplicas updates the row's replica count (the apps feature's scale
// verb validates the bound before calling this). The projector carries it
// onto spec.replicas the same way it carries suspended/tier. It reports
// whether the row changed (updateAppRow).
func (s *PGStore) SetAppReplicas(ctx context.Context, id string, replicas int32) (bool, error) {
	return s.updateAppRow(ctx, "", `replicas = $2`, `a.replicas IS DISTINCT FROM $2`, fmt.Errorf("app: %w", ErrNotFound), id, replicas)
}

// ErrAppReplicaIncrease means the requested count is above the saved count.
var ErrAppReplicaIncrease = errors.New("requested replicas exceed saved replicas")

// ReduceAppReplicas updates the count only if it reduces or preserves the
// saved count. It returns the previous count, even when another writer
// committed while the App projection was stale.
func (s *PGStore) ReduceAppReplicas(ctx context.Context, id string, replicas int32) (int32, error) {
	var before int32
	err := s.Pool.QueryRow(ctx, `
		WITH target AS (SELECT replicas FROM apps WHERE id = $1 FOR UPDATE),
		     updated AS (
		         UPDATE apps a SET replicas = $2, updated_at = now()
		         FROM target t WHERE a.id = $1 AND t.replicas > $2
		     )
		SELECT replicas FROM target`, id, replicas).Scan(&before)
	if err != nil {
		return 0, classify("app", err)
	}
	if replicas > before {
		return before, ErrAppReplicaIncrease
	}
	return before, nil
}

// SetAppIdleTTL updates the row's idle-TTL seconds (the apps feature's
// idle-timeout verb accepts only 0 since w1/m1124). The projector carries it
// onto spec.idleTTLSeconds the same way it carries replicas.
func (s *PGStore) SetAppIdleTTL(ctx context.Context, id string, seconds int32) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET idle_ttl_seconds = $2, updated_at = now() WHERE id = $1`,
		id, seconds)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

// ShownServiceName is the name a service created as name is shown as once
// displayName is written over it: displayName, or its creation name when that is
// empty. That is the name the workspace's uniqueness rule
// holds (w8/367); the patch preflight asks for the same one.
func ShownServiceName(displayName, name string) string {
	return cmp.Or(displayName, name)
}

// SetAppDisplayName mirrors spec.displayName onto the row. Empty means never
// renamed, and readers fall back to apps.name.
//
// It also moves the retained display name forward (w2/m96 t001) so the service
// bills under its current name, and keeps that name after deletion. The
// retained value follows the same "empty means fall back to apps.name" rule,
// resolved here rather than left for every reader.
func (s *PGStore) SetAppDisplayName(ctx context.Context, id string, displayName string) error {
	return classify("app", pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var tenantID, name, appType string
		if err := tx.QueryRow(ctx, `SELECT tenant_id, name, type FROM apps WHERE id = $1`, id).Scan(&tenantID, &name, &appType); err != nil {
			return err
		}
		// A rename is a name like any other (w8/m47): the name the service is
		// shown as afterwards, its creation name when the label is cleared, is
		// unique in the workspace against every other service's shown name,
		// checked and written under the same lock CreateApp takes, so two
		// concurrent renames (or a rename racing a create) cannot both land.
		// A build source's name is not a service name (w2/m254).
		if appType != TypeBuildSource {
			if err := lockServiceNames(ctx, tx, tenantID); err != nil {
				return err
			}
			if err := refuseTakenServiceName(ctx, tx, tenantID, id, ShownServiceName(displayName, name)); err != nil {
				return err
			}
		}
		if appType == TypeBuildSource {
			if err := refuseTakenBuildSourceName(ctx, tx, tenantID, id, displayName); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE apps SET display_name = $2, updated_at = now() WHERE id = $1`,
			id, displayName); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO resource_display_names (tenant_id, resource_kind, resource_id, display_name)
			 SELECT a.tenant_id, $2, a.id, COALESCE(NULLIF(a.display_name, ''), a.name)
			 FROM apps a WHERE a.id = $1
			 ON CONFLICT (tenant_id, resource_kind, resource_id)
			 DO UPDATE SET display_name = EXCLUDED.display_name, updated_at = now()`,
			id, ResourceKindService)
		return err
	}))
}

// lockServiceNames serializes one workspace's service-name writes — creates
// and renames — for the rest of the transaction (w8/m47). The unique
// (tenant_id, name) index covers creation names only; displayed names need
// the check-then-write below to be atomic.
func lockServiceNames(ctx context.Context, tx pgx.Tx, tenantID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "service-names:"+tenantID)
	return err
}

// ServiceNameTaken reports whether another service in tenantID than selfID
// ("" for one not created yet) is shown as name: the refusal CreateApp and
// SetAppDisplayName make under the workspace's name lock
// (refuseTakenServiceName), read ahead of them so a create's plan and a
// patch's preflight meet it before anything is written (w5/m116).
func (s *PGStore) ServiceNameTaken(ctx context.Context, tenantID, selfID, name string) (bool, error) {
	taken, err := serviceNameTaken(ctx, s.Pool, tenantID, selfID, name)
	if err != nil {
		return false, classify("app", err)
	}
	return taken, nil
}

// DomainHostsClaimed returns which of hosts some service already claims,
// verified or still pending verification — the hosts the unique domains.host
// constraint refuses a new service (w5/m116) — except a pending claim past its
// 48 hours, which the new service's own claim reclaims (w21/m394 t013).
func (s *PGStore) DomainHostsClaimed(ctx context.Context, hosts []string) ([]string, error) {
	return s.DomainHostsClaimedExcept(ctx, hosts, "")
}

// DomainHostsClaimedExcept is DomainHostsClaimed excluding exceptAppID's own
// rows: a service that already holds claims re-states them on every sync, and
// its own hosts never count against it. "" excludes nothing — the create
// path's read, where the service has no rows yet. Blueprint validation reads
// through this so it refuses what the apply's ReplaceDomainClaims will —
// another app's verified or still-pending host (or its auto-paired www/apex
// sibling, which the declaration set carries) — without tripping on the
// service's own.
func (s *PGStore) DomainHostsClaimedExcept(ctx context.Context, hosts []string, exceptAppID string) ([]string, error) {
	if len(hosts) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT host FROM domains WHERE host = ANY($1) AND app_id <> $2 AND NOT (`+expiredPendingClaim+`) ORDER BY host`, hosts, exceptAppID)
	if err != nil {
		return nil, classify("domain", err)
	}
	claimed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, classify("domain", err)
	}
	return claimed, nil
}

// refuseTakenServiceName is ErrConflict when another service in the workspace
// (not selfID) is shown as name.
func refuseTakenServiceName(ctx context.Context, tx pgx.Tx, tenantID, selfID, name string) error {
	taken, err := serviceNameTaken(ctx, tx, tenantID, selfID, name)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("service name %q: %w", name, ErrConflict)
	}
	return nil
}

// ErrServiceLabelTaken is CreateApp's refusal of a new service's display name
// another service is shown as, apart from a refusal of its Name. It wraps
// ErrConflict.
var ErrServiceLabelTaken = fmt.Errorf("service display name: %w", ErrConflict)

// ErrBuildSourceNameTaken refuses a build source name another build source in
// the workspace already has. Render's Blueprint schema makes a build source's
// name unique in the workspace, and a sync finds a carrier by it, so the API
// enforces the same rule (w9/m180 t004). It wraps ErrConflict.
var ErrBuildSourceNameTaken = fmt.Errorf("build source name: %w", ErrConflict)

// refuseTakenBuildSourceName is ErrBuildSourceNameTaken when another build
// source in tenantID (not selfID) is named name, checked under a per-workspace
// lock so two concurrent creates or renames cannot both take it. A build
// source's name is its display_name, or its public name when that is empty
// (as the API reads it); service names are a separate space.
func refuseTakenBuildSourceName(ctx context.Context, tx pgx.Tx, tenantID, selfID, name string) error {
	if name == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "build-source-names:"+tenantID); err != nil {
		return err
	}
	var taken bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM apps a WHERE a.tenant_id = $1 AND a.id <> $2 AND (a.display_name = $3 OR (a.display_name = '' AND a.name = $3)) AND `+buildSourcesOnly+`)`,
		tenantID, selfID, name).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrBuildSourceNameTaken
	}
	return nil
}

// serviceNameTaken is the one query behind refuseTakenServiceName and
// ServiceNameTaken, on a transaction or the pool. A service's name is the one
// it is shown as, as on Render ("All of a workspace's services must have
// unique names"): its display name when renamed, else its creation name. A
// renamed service's creation name is free for another service to be shown as
// (w8/367); the unique (tenant_id, name) index still keeps it as that
// service's resource name, so a create under it takes a suffixed one
// (apps.Service.Create).
func serviceNameTaken(ctx context.Context, q queryRower, tenantID, selfID, name string) (bool, error) {
	var taken bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM apps a WHERE a.tenant_id = $1 AND a.id <> $2 AND COALESCE(NULLIF(a.display_name, ''), a.name) = $3 AND `+serviceAppsOnly+`)`,
		tenantID, selfID, name).Scan(&taken)
	return taken, err
}

// SetAppSource atomically updates repo/image/branch and the explicit registry
// credential binding so the projector never observes mismatched source/auth.
// It reports whether the row changed (updateAppRow).
func (s *PGStore) SetAppSource(ctx context.Context, id, repo, image, branch string, registryCredentialID *string) (bool, error) {
	// A service given its own source no longer builds from a build source
	// (w2/m254 t005).
	const noOwnSource = `NULLIF($2, '') IS NULL AND NULLIF($3, '') IS NULL`
	const next = `NULLIF($2, ''), NULLIF($3, ''), $4, $5,
		CASE WHEN ` + noOwnSource + ` THEN a.build_source_id END,
		CASE WHEN ` + noOwnSource + ` THEN a.build_source_image ELSE '' END`
	// A GitHub repository id names the repository the row built from, so a
	// new repository forgets it; the caller records the new one
	// (SetAppGitHubRepoID) once it knows it (w10/m490).
	return s.updateAppRow(ctx, "",
		`(repo, image, branch, registry_credential_id, build_source_id, build_source_image) = (`+next+`),
		github_repo_id = CASE WHEN a.repo IS DISTINCT FROM NULLIF($2, '') THEN 0 ELSE a.github_repo_id END`,
		`(a.repo, a.image, a.branch, a.registry_credential_id, a.build_source_id, a.build_source_image) IS DISTINCT FROM (`+next+`)`,
		fmt.Errorf("app: %w", ErrNotFound), id, repo, image, branch, registryCredentialID)
}

// ReplaceAppRegistryCredential changes only the credential of the same saved
// source. A retry after the row changed but before its projection landed is
// accepted as long as the source and the intended replacement still match.
// branch comes from the App, whose CRD fills in DefaultBranch where the row of
// an image service, or of a repo saved without one, holds a blank.
func (s *PGStore) ReplaceAppRegistryCredential(ctx context.Context, id, repo, image, branch, oldID, newID string) (bool, error) {
	const where = ` AND repo IS NOT DISTINCT FROM NULLIF($2, '')
		AND image IS NOT DISTINCT FROM NULLIF($3, '')
		AND COALESCE(NULLIF(branch, ''), '` + appv1alpha1.DefaultBranch + `') = $4
		AND registry_credential_id IN ($5, $6)`
	_, err := s.updateAppRow(ctx, where, `registry_credential_id = $6`,
		`a.registry_credential_id = $5`, ErrNotFound, id, repo, image, cmp.Or(branch, appv1alpha1.DefaultBranch), oldID, newID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// BackfillAppType heals a pre-w6/m46 row that predates the type column. Only
// matching an empty type is the whole safety story: it makes the write
// idempotent, race-free between concurrent projector passes, and incapable of
// changing a type the create path already recorded (spec.type is immutable, so
// a disagreement would be corruption, not an update). It leaves updated_at
// alone: healing a row is not a change to the service (DesiredApp.ChangedAt).
func (s *PGStore) BackfillAppType(ctx context.Context, id, serviceType string) (bool, error) {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET type = $2 WHERE id = $1 AND type = ''`,
		id, serviceType)
	if err != nil {
		return false, classify("app", err)
	}
	return tag.RowsAffected() > 0, nil
}

// SetAppEnvironment atomically assigns an App row to an Environment and its
// owning Project. Empty ids clear both memberships (Blueprint ungrouped:).
// exit, when set, vets the environment the row leaves, read under the row
// lock so a concurrent move cannot hand it an unchecked source; a refusal
// writes nothing (w4/m232). It writes only when the row's placement differs,
// and returns the move it made, nil when the row already held the placement
// (w9/093): a Blueprint apply retried after a failed patch records its move
// once.
func (s *PGStore) SetAppEnvironment(ctx context.Context, id, projectID, environmentID string, exit core.EnvironmentExitGuard) (*core.ServiceMove, error) {
	var move *core.ServiceMove
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		next := core.ServiceMove{ProjectTo: nullIfEmpty(projectID), EnvironmentTo: nullIfEmpty(environmentID)}
		err := tx.QueryRow(ctx, `SELECT project_id, environment_id FROM apps WHERE id = $1 FOR UPDATE`, id).
			Scan(&next.ProjectFrom, &next.EnvironmentFrom)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("app: %w", ErrNotFound)
		}
		if err != nil {
			return classify("app", err)
		}
		if equalStringPtrs(next.ProjectFrom, next.ProjectTo) && equalStringPtrs(next.EnvironmentFrom, next.EnvironmentTo) {
			return nil
		}
		if current := next.EnvironmentFrom; current != nil && *current != environmentID && exit != nil {
			if err := exit(*current); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE apps SET project_id = $2, environment_id = $3, updated_at = now() WHERE id = $1`,
			id, next.ProjectTo, next.EnvironmentTo); err != nil {
			return classify("app", err)
		}
		move = &next
		return nil
	})
	if err != nil {
		return nil, err
	}
	return move, nil
}

// SetAppImage updates the row's image (the deploys feature's Rollback verb,
// w2/m10). The projector carries it onto spec.image the same way it carries
// replicas/tier — the write-through-store discipline every intent field with
// a row as its single writer of truth follows.
func (s *PGStore) SetAppImage(ctx context.Context, id string, image string) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET image = NULLIF($2, ''), updated_at = now() WHERE id = $1`,
		id, image)
	if err != nil {
		return classify("app", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

// CheckedDeploySourceVersion snapshots a checked dispatch's exact source
// without mutating it. The accepted dispatch stores its revision so recovery
// cannot clear a later rollback, even if that rollback selects the same image.
func (s *PGStore) CheckedDeploySourceVersion(ctx context.Context, appID, repo, branch, image string) (int64, bool, error) {
	var version int64
	err := s.Pool.QueryRow(ctx,
		`SELECT source_revision FROM apps
		 WHERE id = $1 AND COALESCE(repo, '') = $2 AND branch = $3 AND COALESCE(image, '') = $4`,
		appID, repo, branch, image).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return version, err == nil, classify("app", err)
}

// ClearCheckedDeployImage clears a rollback's image override only while the
// row still has the accepted checked dispatch's source and version. An empty
// image is a read-only check: recovery must not advance the app's update clock.
func (s *PGStore) ClearCheckedDeployImage(ctx context.Context, appID, repo, branch, image string, expectedVersion int64) (bool, error) {
	if image == "" {
		var matches bool
		err := s.Pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM apps
			 WHERE id = $1 AND COALESCE(repo, '') = $2 AND branch = $3 AND COALESCE(image, '') = '' AND source_revision = $4)`,
			appID, repo, branch, expectedVersion).Scan(&matches)
		return matches, classify("app", err)
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE apps SET image = NULL, updated_at = now()
		 WHERE id = $1 AND COALESCE(repo, '') = $2 AND branch = $3 AND COALESCE(image, '') = $4 AND source_revision = $5`,
		appID, repo, branch, image, expectedVersion)
	return tag.RowsAffected() != 0, classify("app", err)
}

func (s *PGStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit CommitInfo, triggeredBy string, clearCache ...bool) (Deploy, error) {
	return s.createDeploy(ctx, appID, trigger, image, generation, commit, triggeredBy, supersededByReason, len(clearCache) > 0 && clearCache[0])
}

// EnsureCheckedDeploy records a checked commit's already-applied CR release.
// Its durable dispatch receipt can be retried after either process loss or an
// uncertain database commit, including after the deploy has become terminal.
// The app row lock serializes the lookup and insert with every deploy creator.
func (s *PGStore) EnsureCheckedDeploy(ctx context.Context, appID string, generation int64, commit CommitInfo) (Deploy, error) {
	d := Deploy{ID: ids.New(ids.Deploy), AppID: appID, Trigger: TriggerNewCommit, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, CommitAuthorAt: commit.AuthorAt,
		FreePlanTransition: FreePlanTransition(ctx), Plan: ReleasePlan(ctx), Status: DeployCreated}
	if err := s.awaitDeployAheadRecorded(ctx, appID); err != nil {
		return Deploy{}, classify("checked deploy", err)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var lockedID string
		if err := tx.QueryRow(ctx, `SELECT id FROM apps WHERE id = $1 FOR UPDATE`, appID).Scan(&lockedID); err != nil {
			return err
		}
		existing, err := scanDeploy(tx.QueryRow(ctx,
			`SELECT `+deployColumns+` FROM deploys WHERE app_id = $1 AND generation = $2 ORDER BY created_at, id LIMIT 1`,
			appID, generation))
		if err == nil {
			if existing.Trigger != TriggerNewCommit || existing.Commit != commit.Hash || existing.Image != "" || existing.TriggeredBy != "" {
				return fmt.Errorf("checked deploy generation %d has different provenance: %w", generation, ErrConflict)
			}
			d = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return insertDeploy(ctx, tx, &d, supersededByReason(d.ID))
	})
	if err != nil {
		return Deploy{}, classify("checked deploy", err)
	}
	return d, nil
}

// CreateRestartDeploy opens a Restart's deploy row (trigger "restart",
// w4/379). Unlike CreateDeploy, a latest-pending row it replaces closes
// naming the restart and the change it leaves undeployed
// (restartCanceledReason): a Restart re-releases what is running and never
// carries that row's saved change (w8/m119).
func (s *PGStore) CreateRestartDeploy(ctx context.Context, appID, image string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error) {
	return s.createDeploy(ctx, appID, TriggerRestart, image, generation, commit, triggeredBy, restartCanceledReason, false)
}

// createDeploy inserts a deploy row; replaced names the cause stamped on a
// latest-pending row the new one replaces, given the new row's id.
func (s *PGStore) createDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit CommitInfo, triggeredBy string, replaced func(id string) string, clearCache bool) (Deploy, error) {
	if id := DeferredDeployID(ctx); id != "" {
		return s.promoteDeferredDeploy(ctx, id, appID, image, image, generation, commit)
	}
	if id := AwaitingBuildDeployID(ctx); id != "" {
		return s.promoteAwaitingBuildDeploy(ctx, id, appID, image, generation, commit, replaced)
	}
	d := Deploy{ID: ids.New(ids.Deploy), AppID: appID, Trigger: trigger, Image: image, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, CommitAuthorAt: commit.AuthorAt, CommitChosen: commit.Chosen, BuildID: commit.BuildID, BuildDeployScope: BuildDeployScopeFrom(ctx), TriggeredBy: triggeredBy, ClearCache: clearCache, FreePlanTransition: FreePlanTransition(ctx), Plan: ReleasePlan(ctx), Status: DeployCreated}
	if trigger == TriggerBlueprintSync {
		d.BlueprintID, d.BlueprintSyncID = BlueprintSyncOf(ctx)
	}
	if err := s.awaitDeployAheadRecorded(ctx, appID); err != nil {
		return Deploy{}, classify("deploy", err)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return insertDeploy(ctx, tx, &d, replaced(d.ID))
	})
	if err != nil {
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

func insertDeploy(ctx context.Context, tx pgx.Tx, d *Deploy, replacedReason string) error {
	stampTriggerOrigin(ctx, d)
	d.CommitMessage = storable(d.CommitMessage)
	status, cancelReason, appRepo, appBranch, err := prepareDeployCreate(ctx, tx, d.AppID, d.Generation, replacedReason)
	if err != nil {
		return err
	}
	d.Status, d.CancelReason = status, cancelReason
	d.OverlapPending = status == DeployQueued
	if status != DeployCanceled {
		if err := supersedePlannedDeploys(ctx, tx, d.AppID, d.ID, d.Trigger); err != nil {
			return err
		}
	}
	d.Repo, d.Branch, d.Runtime = deploySourceAndRuntime(ctx, appRepo, appBranch, d.Image, d.Trigger)
	var updatedProperty string
	if d.Trigger == TriggerSettingsChange {
		updatedProperty = DeployUpdatedProperty(ctx)
	}
	if d.RegistryCredentialName, err = registryCredentialName(ctx, tx, d.AppID, ReleaseCredential(ctx)); err != nil {
		return err
	}
	return tx.QueryRow(ctx,
		`INSERT INTO deploys (id, app_id, trigger, image, repo, branch, runtime, generation, commit, commit_message, commit_author_at, triggered_by, status, overlap_pending, finished_at, cancel_reason, clear_cache, build_id, build_deploy_scope, blueprint_id, blueprint_sync_id, free_plan_transition, triggered_with_api_key, trigger_user_agent, updated_property, plan, registry_credential_name, commit_chosen)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, CASE WHEN $13 = $15 THEN clock_timestamp() END, $16, $17, NULLIF($18, ''), $19, NULLIF($20, ''), NULLIF($21, ''), $22, $23, $24, $25, $26, $27, $28)
		 RETURNING created_at, updated_at, finished_at, `+deployBuildColumns,
		d.ID, d.AppID, d.Trigger, d.Image, d.Repo, d.Branch, d.Runtime, d.Generation, d.Commit, d.CommitMessage, d.CommitAuthorAt, d.TriggeredBy, d.Status, d.OverlapPending, DeployCanceled, d.CancelReason, d.ClearCache, d.BuildID, d.BuildDeployScope, d.BlueprintID, d.BlueprintSyncID, d.FreePlanTransition, d.TriggeredWithAPIKey, d.TriggerUserAgent, updatedProperty, d.Plan, d.RegistryCredentialName, d.CommitChosen,
	).Scan(&d.CreatedAt, &d.UpdatedAt, &d.FinishedAt, &d.BuildImage, &d.BuildCredentialName)
}

// stampTriggerOrigin records on d, a row about to open, whether the request in
// ctx opened it with an OAuth token and the User-Agent that request sent
// (w1/m805 D3, D4). Only a row a caller opened (TriggeredBy) is stamped, and
// only when that caller came with an OAuth token, an API key or a person's
// own (the rule a cancel's canceledWithApiKey follows): a dashboard session,
// a deploy hook, a git push and the platform's own deploys record neither,
// and a dashboard deploy never records the browser.
func stampTriggerOrigin(ctx context.Context, d *Deploy) {
	if d.TriggeredBy == "" {
		return
	}
	if id, ok := core.IdentityFrom(ctx); !ok || id.Method != core.MethodOAuth2 {
		return
	}
	d.TriggeredWithAPIKey = true
	if origin, ok := core.RequestOriginFrom(ctx); ok {
		d.TriggerUserAgent = core.AuditUserAgent(origin.UserAgent)
	}
}

// ErrDeferredDeployGone is a deferred deploy that is no longer waiting: a
// newer trigger replaced it, or it was canceled.
var ErrDeferredDeployGone = fmt.Errorf("%w: the queued deploy was replaced or canceled", ErrConflict)

// ErrDeferredDeployNotReady is a deferred deploy whose app still has a
// deploy in flight.
var ErrDeferredDeployNotReady = fmt.Errorf("%w: a deploy is still in flight", ErrConflict)

type deferredDeployKey struct{}

// WithDeferredDeploy makes the deploy row opened under ctx promote the
// waiting deferred row id rather than insert a new one, so the deploy a caller
// was answered with is the one that runs (w5/m284, w4/652).
func WithDeferredDeploy(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, deferredDeployKey{}, id)
}

// DeferredDeployID is the deferred row WithDeferredDeploy named, or "".
func DeferredDeployID(ctx context.Context) string {
	id, _ := ctx.Value(deferredDeployKey{}).(string)
	return id
}

type adoptedReleaseKey struct{}

// adoptedRelease is what the operator reported for an App when its writer
// read it: the release it adopted (status.releaseGeneration) and the one that
// serves (status.activeRevision).
type adoptedRelease struct{ release, served int64 }

// WithAdoptedRelease tells the deploy row opened under ctx what the operator
// reports for a, read by the writer after its App write (w8/396): the release
// it adopted and the release that serves. A deploy ahead that the App has
// moved past or reports served is one the reconciler has still to record, so
// the new row waits for that record (awaitDeployAheadRecorded).
func WithAdoptedRelease(ctx context.Context, a *appv1alpha1.App) context.Context {
	if a == nil {
		return ctx
	}
	served, _ := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision)
	if a.Status.ReleaseGeneration <= 0 && served <= 0 {
		return ctx
	}
	return context.WithValue(ctx, adoptedReleaseKey{}, adoptedRelease{release: a.Status.ReleaseGeneration, served: served})
}

// reportedRelease is what WithAdoptedRelease recorded, or zero.
func reportedRelease(ctx context.Context) adoptedRelease {
	r, _ := ctx.Value(adoptedReleaseKey{}).(adoptedRelease)
	return r
}

// AdoptedRelease is the release generation WithAdoptedRelease named, or 0.
func AdoptedRelease(ctx context.Context) int64 { return reportedRelease(ctx).release }

// proceedToWaitingDeploy frees appID's latest-pending slot once nothing
// executes ahead of the release waiting in it: under Render's Wait the deploy
// in progress finished, so the waiting deploy is the one in progress now
// ("proceed directly to the most recently triggered deploy",
// render.com/docs/deploys). A newer deploy then waits behind it and never
// replaces it, whichever release the operator reported when its writer read
// the App: the operator may already run it from an earlier read of its own
// (w8/396). It adopts it on its next pass; a release written to the App
// before then would replace it there, so every writer waits for that adoption
// first (rollout.DeployAheadUnadopted). A deferred deploy (generation 0) has
// no release yet; the deferred-deploy worker runs it. While another deploy is
// still recorded executing, the slot stays as it is: the writer first waits
// for the reconciler to record that deploy when the App reports it served or
// passed (awaitDeployAheadRecorded, w8/397). Under Override nothing waits.
func proceedToWaitingDeploy(ctx context.Context, tx pgx.Tx, appID string) error {
	_, err := tx.Exec(ctx,
		`UPDATE deploys SET overlap_pending = false
		 WHERE app_id = $1 AND overlap_pending AND status = $2 AND generation > 0
		   AND NOT EXISTS (SELECT 1 FROM deploys o WHERE o.app_id = $1 AND o.status = ANY($3) AND NOT o.overlap_pending AND NOT o.awaiting_build)
		   AND EXISTS (SELECT 1 FROM apps a JOIN tenants t ON t.id = a.tenant_id WHERE a.id = $1 AND t.overlapping_deploy_policy = $4)`,
		appID, DeployQueued, openDeployStatuses, OverlapWait)
	return err
}

// defaultDeployAheadRecordWait bounds awaitDeployAheadRecorded. A kicked pass
// records the deploy ahead within a second or so, and a git host's webhook
// waits about 10s for its answer.
const defaultDeployAheadRecordWait = 5 * time.Second

// deployAheadRecordPoll is how often awaitDeployAheadRecorded re-reads.
const deployAheadRecordPoll = 100 * time.Millisecond

// awaitDeployAheadRecorded holds a deploy about to open under the release
// the operator reported (WithAdoptedRelease) while a deploy waits in the
// pending slot behind an older one still recorded executing that the App
// reports served, or has moved past to adopt the waiting one (w8/397). The
// operator is done with that older release, so the waiting deploy is the one
// in progress, but only the reconciler's next pass records the older row's
// verdict (recordDeploy). Until then the waiting row cannot leave the pending
// slot (one executing row per app), so the new deploy would replace a deploy
// the operator runs next, or already runs. It kicks the reconciler and
// re-reads until that older row closes or DeployAheadRecordWait passes; then
// proceedToWaitingDeploy frees the slot. It never records a verdict itself and
// never refuses the deploy: past the bound the row opens as before. Override,
// whose new deploy replaces the one in progress, does not wait.
func (s *PGStore) awaitDeployAheadRecorded(ctx context.Context, appID string) error {
	reported := reportedRelease(ctx)
	if reported.release <= 0 && reported.served <= 0 {
		return nil
	}
	behind, err := s.deployAheadUnrecorded(ctx, appID, reported)
	if err != nil || !behind {
		return err
	}
	if s.KickReconciler != nil {
		s.KickReconciler()
	}
	wait := cmp.Or(s.DeployAheadRecordWait, defaultDeployAheadRecordWait)
	for deadline := time.Now().Add(wait); behind; {
		if !time.Now().Before(deadline) {
			log.Printf("store: the deploy ahead of %s's waiting deploy was not recorded within %s; opening the deploy anyway", appID, wait)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(deployAheadRecordPoll):
		}
		if behind, err = s.deployAheadUnrecorded(ctx, appID, reported); err != nil {
			return err
		}
	}
	return nil
}

// deployAheadUnrecorded reports awaitDeployAheadRecorded's condition for
// appID under Wait: a waiting row with a release, and an older row still
// recorded executing whose release the App reports served or has passed,
// which the reconciler's next pass closes (supersededDeployStatus).
func (s *PGStore) deployAheadUnrecorded(ctx context.Context, appID string, reported adoptedRelease) (bool, error) {
	var behind bool
	err := s.Pool.QueryRow(ctx,
		`SELECT t.overlapping_deploy_policy = $6
		    AND EXISTS (SELECT 1 FROM deploys w WHERE w.app_id = a.id AND w.overlap_pending AND w.status = $4 AND w.generation > 0)
		    AND EXISTS (SELECT 1 FROM deploys o WHERE o.app_id = a.id AND o.status = ANY($5) AND NOT o.overlap_pending AND NOT o.awaiting_build AND o.generation > 0
		                  AND (o.generation < $2 OR o.generation <= $3))
		 FROM apps a JOIN tenants t ON t.id = a.tenant_id WHERE a.id = $1`,
		appID, reported.release, reported.served, DeployQueued, openDeployStatuses, OverlapWait).Scan(&behind)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return behind, err
}

// DeferredRequest is what a deferred deploy asks for beyond its row's own
// trigger, caller, image and rollback target (w4/652): the parameters its
// deploy verb runs with once nothing is in flight.
type DeferredRequest struct {
	ImageURL          string `json:"imageUrl,omitempty"`
	CommitID          string `json:"commitId,omitempty"`
	BuildID           string `json:"buildId,omitempty"`
	BuildDeployScope  string `json:"buildDeployScope,omitempty"`
	DeployMode        string `json:"deployMode,omitempty"`
	ClearCache        string `json:"clearCache,omitempty"`
	DisableAutoDeploy bool   `json:"disableAutoDeploy,omitempty"`
	// Rebuild marks a waiting config_change deploy as "Save, rebuild, and
	// deploy" (deploys.Service.Rebuild), which builds the latest commit; any
	// other waiting config_change is an environment "Save and deploy" on the
	// build serving (w4/667).
	Rebuild bool `json:"rebuild,omitempty"`
	// ShipsCode marks a deploy of code: a git push, a build source's build, a
	// manual deploy, one of a commit, a build or an image. A save's deploy that
	// takes its place ships that code (withCodeOf).
	ShipsCode bool `json:"shipsCode,omitempty"`
	// Pushed marks CommitID as a git push's, which nobody chose.
	Pushed bool `json:"pushed,omitempty"`
	// ServedBuild marks a deploy of saved configuration that chooses what it
	// runs when it runs, whichever trigger it records: a Blueprint sync's
	// environment group deploys too (w34-routine/646), and so does a setting
	// saved behind a rollback (w34-routine/649) or a push (w7/118). It reruns the
	// build serving then, unless SavedChange or ShipsFailed says otherwise.
	ServedBuild bool        `json:"servedBuild,omitempty"`
	SavedChange SavedChange `json:"savedChange,omitempty"`
	// ShipsFailed marks a ServedBuild deploy that a setting saved behind a
	// standard deploy waits for. When that one fails, this one ships its code,
	// which may need the setting; canceled, it leaves the build serving (w7/118).
	ShipsFailed bool `json:"shipsFailed,omitempty"`
	// HeldAt is the generation whose save the deploy itself holds on the App
	// (appv1alpha1.AnnotationPendingSourceGeneration), 0 when it holds none. A
	// later one was held for the next deploy by something else.
	HeldAt int64 `json:"heldAt,omitempty"`
}

// withCodeOf is what a save's deploy runs that asked for r and takes the place
// of the waiting deploy of code replaced: that code, with the configuration
// saved by then, which any deploy of code ships (w7/m1097).
func (r DeferredRequest) withCodeOf(replaced DeferredRequest) DeferredRequest {
	replaced.SavedChange, replaced.HeldAt = r.SavedChange, r.HeldAt
	// A waiting config_change that is no rebuild reruns the build serving.
	replaced.Rebuild = true
	return replaced
}

// SavedChange is what a waiting deploy of a saved change has to do on a
// service built from its own repository.
type SavedChange string

const (
	// SavedChangeReruns builds nothing: the change applies to the build serving.
	SavedChangeReruns SavedChange = ""
	// SavedChangeStarts changes how a native build starts, which reruns the
	// build serving where that build can run it.
	SavedChangeStarts SavedChange = "start"
	// SavedChangeBuilds changes a build input.
	SavedChangeBuilds SavedChange = "build"
)

// And is what one deploy of both changes has to do.
func (c SavedChange) And(other SavedChange) SavedChange {
	if other == SavedChangeBuilds {
		return other
	}
	return cmp.Or(c, other)
}

// CreateDeferredDeploy records a deploy that waits for its app's deploy in
// flight, as Render's Wait overlap policy does: a Restart (w5/m284), and a
// Rollback, an image-override deploy, or any deploy behind one of those
// (w4/652). d names the app, trigger, caller, and the image and rollback
// target the row shows while it waits; req is what runs. It replaces the
// latest-pending row like any newer trigger and changes no App CR: its release
// is opened when it runs. deferred=false (no row) means nothing is in flight,
// or the workspace's policy is Override (w4/653), and the caller deploys at
// once.
//
// A save's deploy (req.ServedBuild) that replaces a waiting deploy of code, such
// as a git push's, ships that code, so the push is not lost (w7/m1097). It waits
// even when the deploy ahead has just ended: deployed at once, the save would
// cancel the push before the deferred-deploy worker ran it.
func (s *PGStore) CreateDeferredDeploy(ctx context.Context, d Deploy, req DeferredRequest) (_ Deploy, deferred bool, err error) {
	d.ID, d.Generation, d.Status, d.OverlapPending, d.Deferred = ids.New(ids.Deploy), 0, DeployQueued, true, true
	switch d.Trigger {
	case TriggerRollback:
		d.ResolvedImage = cmp.Or(d.ResolvedImage, d.Image)
	case TriggerBlueprintSync:
		d.BlueprintID, d.BlueprintSyncID = BlueprintSyncOf(ctx)
	}
	stampTriggerOrigin(ctx, &d)
	replaced := supersededByReason(d.ID)
	if d.Trigger == TriggerRestart {
		replaced = restartCanceledReason(d.ID)
	}
	if err := s.awaitDeployAheadRecorded(ctx, d.AppID); err != nil {
		return Deploy{}, false, classify("deploy", err)
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		appRepo, appBranch, err := lockAppSource(ctx, tx, d.AppID)
		if err != nil {
			return err
		}
		if err := proceedToWaitingDeploy(ctx, tx, d.AppID); err != nil {
			return err
		}
		if deferred, err = appWaitsForActiveDeploy(ctx, tx, d.AppID); err != nil {
			return err
		}
		if req.ServedBuild {
			waiting, err := waitingRequest(ctx, tx, d.AppID)
			if err != nil {
				return err
			}
			if waiting.ShipsCode {
				deferred, req, d.Image = true, req.withCodeOf(waiting), waiting.ImageURL
			}
		}
		if !deferred {
			return nil
		}
		d.ClearCache = req.ClearCache == "clear"
		d.BuildDeployScope = cmp.Or(d.BuildDeployScope, req.BuildDeployScope, BuildDeployScopeFrom(ctx))
		req.BuildDeployScope = cmp.Or(req.BuildDeployScope, d.BuildDeployScope)
		if err := cancelPendingDeploys(ctx, tx, d.AppID, replaced); err != nil {
			return err
		}
		if err := supersedePlannedDeploys(ctx, tx, d.AppID, d.ID, d.Trigger); err != nil {
			return err
		}
		if req.DeployMode != "deploy_only" {
			d.Repo, d.Branch, d.Runtime = deploySourceAndRuntime(ctx, appRepo, appBranch, cmp.Or(d.Image, req.ImageURL), d.Trigger)
		}
		return tx.QueryRow(ctx,
			`INSERT INTO deploys (id, app_id, trigger, image, resolved_image, repo, branch, runtime, rollback_of, generation, triggered_by, clear_cache, status, overlap_pending, restart_deferred, deferred_request, build_deploy_scope, triggered_with_api_key, trigger_user_agent, blueprint_id, blueprint_sync_id, updated_property)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 0, $10, $11, $12, true, true, $13, $14, $15, $16, NULLIF($17, ''), NULLIF($18, ''), $19)
			 RETURNING created_at, updated_at`,
			d.ID, d.AppID, d.Trigger, d.Image, d.ResolvedImage, d.Repo, d.Branch, d.Runtime, d.RollbackOf, d.TriggeredBy, d.ClearCache, DeployQueued, req, d.BuildDeployScope, d.TriggeredWithAPIKey, d.TriggerUserAgent, d.BlueprintID, d.BlueprintSyncID, DeployUpdatedProperty(ctx),
		).Scan(&d.CreatedAt, &d.UpdatedAt)
	})
	if err != nil {
		return Deploy{}, false, classify("deploy", err)
	}
	if !deferred {
		return Deploy{}, false, nil
	}
	return d, true, nil
}

// promoteDeferredDeploy turns a waiting deferred deploy into the release just
// opened for it, keeping its id, trigger, trigger time, caller and rollback
// target; a rollback's resolved_image becomes resolved, the image its release
// runs. It refuses if the row stopped waiting or another deploy is in flight.
func (s *PGStore) promoteDeferredDeploy(ctx context.Context, id, appID, image, resolved string, generation int64, commit CommitInfo) (Deploy, error) {
	var d Deploy
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		appRepo, appBranch, err := lockAppSource(ctx, tx, appID)
		if err != nil {
			return err
		}
		if err := deferredDeployWaiting(ctx, tx, id, appID, true); err != nil {
			return err
		}
		credentialName, err := registryCredentialName(ctx, tx, appID, ReleaseCredential(ctx))
		if err != nil {
			return err
		}
		promoRepo, promoBranch, promoRuntime := deploySourceAndRuntime(ctx, appRepo, appBranch, image, "")
		d, err = scanDeploy(tx.QueryRow(ctx,
			`UPDATE deploys
			 SET image = $2, resolved_image = CASE WHEN trigger = $9 THEN $17 ELSE resolved_image END,
			     repo = CASE WHEN trigger NOT IN ($9, $10) THEN $11 ELSE '' END,
			     branch = CASE WHEN trigger NOT IN ($9, $10) THEN $12 ELSE '' END,
			     runtime = CASE WHEN trigger NOT IN ($9, $10) THEN $14 ELSE '' END,
			     generation = $3, commit = $4, commit_message = $5, commit_author_at = $6, commit_chosen = $19,
			     build_id = NULLIF($7, ''), build_deploy_scope = COALESCE(NULLIF(build_deploy_scope, ''), $13),
			     status = $8, overlap_pending = false, restart_deferred = false,
			     free_plan_transition = $15, plan = $16, registry_credential_name = $18,
			     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
			 WHERE id = $1
			 RETURNING `+deployColumns,
			id, image, generation, commit.Hash, storable(commit.Message), commit.AuthorAt, commit.BuildID, DeployCreated, TriggerRollback, TriggerRestart, promoRepo, promoBranch, BuildDeployScopeFrom(ctx), promoRuntime,
			FreePlanTransition(ctx), ReleasePlan(ctx), resolved, credentialName, commit.Chosen))
		return err
	})
	if err != nil {
		if errors.Is(err, ErrDeferredDeployGone) || errors.Is(err, ErrDeferredDeployNotReady) {
			return Deploy{}, err
		}
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

func lockApp(ctx context.Context, tx pgx.Tx, appID string) error {
	var lockedID string
	return tx.QueryRow(ctx, `SELECT id FROM apps WHERE id = $1 FOR UPDATE`, appID).Scan(&lockedID)
}

func lockAppSource(ctx context.Context, tx pgx.Tx, appID string) (repo, branch string, err error) {
	err = tx.QueryRow(ctx, `SELECT COALESCE(repo, ''), branch FROM apps WHERE id = $1 FOR UPDATE`, appID).Scan(&repo, &branch)
	return repo, branch, err
}

// deploySource returns the Git repo and branch a deploy row records (w32/m608).
// Image-backed deploys, image-override deploys, rollbacks and restarts do not
// build from a Git repo and record empty strings. The deploy a resume opens
// builds its branch head, as a manual deploy does (w5/m773).
func deploySource(repo, branch, image, trigger string) (string, string) {
	if repo == "" || image != "" || trigger == TriggerRollback || trigger == TriggerRestart {
		return "", ""
	}
	return repo, branch
}

func deploySourceAndRuntime(ctx context.Context, appRepo, appBranch, image, trigger string) (repo, branch, runtime string) {
	if DeploySkipsBuild(ctx) {
		return "", "", ""
	}
	repo, branch = deploySource(appRepo, appBranch, image, trigger)
	if repo != "" {
		runtime = DeployRuntimeFrom(ctx)
	}
	return repo, branch, runtime
}

// appHasActiveDeploy reports a deploy executing for appID; the latest-pending
// row is not one.
func appHasActiveDeploy(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, appID string) (bool, error) {
	var active bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM deploys WHERE app_id = $1 AND status = ANY($2) AND NOT overlap_pending AND NOT awaiting_build)`,
		appID, openDeployStatuses).Scan(&active)
	return active, err
}

// deferredDeployWaiting refuses a deferred deploy that stopped waiting or
// whose app has a deploy in flight; lock row-locks it for a promotion.
func deferredDeployWaiting(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, appID string, lock bool) error {
	query := `SELECT restart_deferred AND status = $3 FROM deploys WHERE id = $1 AND app_id = $2`
	if lock {
		query += ` FOR UPDATE`
	}
	var waiting bool
	err := q.QueryRow(ctx, query, id, appID, DeployQueued).Scan(&waiting)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !waiting) {
		return ErrDeferredDeployGone
	}
	if err != nil {
		return err
	}
	if busy, err := appHasActiveDeploy(ctx, q, appID); err != nil {
		return err
	} else if busy {
		return ErrDeferredDeployNotReady
	}
	return nil
}

// CheckDeferredDeploy is deferredDeployWaiting outside a transaction: the
// pre-check a Restart runs under its trigger lock before it changes the App,
// so a restart another replica already ran is never released twice.
func (s *PGStore) CheckDeferredDeploy(ctx context.Context, id, appID string) error {
	return deferredDeployWaiting(ctx, s.Pool, id, appID, false)
}

// CancelDeferredDeploy closes a deferred deploy only while it still waits,
// recording who asked for the cancel; false means it already ran or closed.
// A deferred deploy that could not run passes an error's own text as the
// reason, which can quote build output.
func (s *PGStore) CancelDeferredDeploy(ctx context.Context, id, reason string, by DeployCanceler) (bool, error) {
	reason = storable(reason)
	tag, err := s.Pool.Exec(ctx,
		`UPDATE deploys
		 SET status = $2, cancel_reason = $3, overlap_pending = false,
		     canceled_by = $5, canceled_with_api_key = $6,
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp()),
		     finished_at = clock_timestamp()
		 WHERE id = $1 AND restart_deferred AND status = $4`,
		id, DeployCanceled, reason, DeployQueued, by.Subject, by.APIKey)
	if err != nil {
		return false, classify("deploy", err)
	}
	return tag.RowsAffected() == 1, nil
}

// DeferredDeploy is a waiting deferred deploy, which runs its Request; Ready means
// its app has no other deploy in flight, so it can run now.
type DeferredDeploy struct {
	Deploy
	Ready bool
}

// WaitingRequest is what appID's waiting deferred deploy runs, zero when none
// waits.
func (s *PGStore) WaitingRequest(ctx context.Context, appID string) (DeferredRequest, error) {
	return waitingRequest(ctx, s.Pool, appID)
}

func waitingRequest(ctx context.Context, q queryRower, appID string) (DeferredRequest, error) {
	var req DeferredRequest
	err := q.QueryRow(ctx,
		`SELECT COALESCE(deferred_request, '{}') FROM deploys WHERE app_id = $1 AND restart_deferred AND status = $2`,
		appID, DeployQueued).Scan(&req)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeferredRequest{}, nil
	}
	return req, err
}

// SavedChangesWaiting is the apps in appIDs whose waiting deferred deploy
// applies their saved configuration when it runs: any but a Restart or a
// rollback, which run a recorded one.
func (s *PGStore) SavedChangesWaiting(ctx context.Context, appIDs []string) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT app_id FROM deploys WHERE app_id = ANY($1) AND restart_deferred AND status = $2 AND trigger <> ALL($3)`,
		appIDs, DeployQueued, []string{TriggerRestart, TriggerRollback})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ListDeferredDeploys returns every waiting deferred deploy, oldest first.
func (s *PGStore) ListDeferredDeploys(ctx context.Context, limit int) ([]DeferredDeploy, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+deployColumns+`, NOT EXISTS (
			SELECT 1 FROM deploys o WHERE o.app_id = deploys.app_id AND o.status = ANY($2) AND NOT o.overlap_pending AND NOT o.awaiting_build)
		 FROM deploys WHERE restart_deferred AND status = $1
		 ORDER BY created_at LIMIT $3`, DeployQueued, openDeployStatuses, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeferredDeploy
	for rows.Next() {
		var r DeferredDeploy
		var err error
		if r.Deploy, err = scanDeploy(rows, &r.Ready); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestDeployCommit returns the newest non-empty commit for appID. Rows with
// an empty commit (image-backed creates, unresolved git) are skipped so a
// later empty config_change does not hide an earlier repo-backed release.
func (s *PGStore) LatestDeployCommit(ctx context.Context, appID string) (CommitInfo, error) {
	var c CommitInfo
	err := s.Pool.QueryRow(ctx,
		`SELECT commit, commit_message, commit_author_at
		 FROM deploys
		 WHERE app_id = $1 AND commit <> ''
		 ORDER BY created_at DESC
		 LIMIT 1`,
		appID,
	).Scan(&c.Hash, &c.Message, &c.AuthorAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CommitInfo{}, nil
		}
		return CommitInfo{}, classify("deploy", err)
	}
	return c, nil
}

// HasDeployFromRepo reports whether a deploy of appID, in any status, was
// opened from a commit resolved in repo. A settings or config re-roll records
// the service's current repository beside the commit it carried from the
// release before (rollout.Tracker.Open), so a commit that another row of the
// app records under another source proves nothing about repo.
func (s *PGStore) HasDeployFromRepo(ctx context.Context, appID, repo string) (bool, error) {
	var opened bool
	err := s.Pool.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM deploys d
		   WHERE d.app_id = $1 AND d.repo = $2 AND d.commit <> ''
		     AND NOT EXISTS (SELECT 1 FROM deploys o WHERE o.app_id = d.app_id AND o.commit = d.commit AND o.repo <> d.repo))`,
		appID, repo).Scan(&opened)
	return opened, classify("deploy", err)
}

// prepareDeployCreate serializes creation for one App, then compares App
// generations before choosing the visible initial status. A delayed request
// for an older generation records itself canceled, naming the
// higher-generation open row, without disturbing it. Otherwise the new generation replaces only the
// previous overlap-pending row, which closes canceled with replacedReason,
// unless nothing executes ahead of it any more (proceedToWaitingDeploy). The
// new row starts queued while an active deploy is running, or created when the
// active slot is free. Partial unique indexes are the final
// one-active-plus-one-pending guard.
func prepareDeployCreate(ctx context.Context, tx pgx.Tx, appID string, generation int64, replacedReason string) (status, cancelReason, appRepo, appBranch string, err error) {
	appRepo, appBranch, err = lockAppSource(ctx, tx, appID)
	if err != nil {
		return "", "", "", "", err
	}
	var newer string
	err = tx.QueryRow(ctx,
		`SELECT id FROM deploys
		 WHERE app_id = $1 AND status = ANY($2) AND NOT awaiting_build AND generation >= $3
		 ORDER BY generation DESC, created_at DESC
		 LIMIT 1`, appID, openDeployStatuses, generation,
	).Scan(&newer)
	if err == nil {
		return DeployCanceled, supersededByReason(newer), appRepo, appBranch, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", err
	}
	if err := proceedToWaitingDeploy(ctx, tx, appID); err != nil {
		return "", "", "", "", err
	}
	if err := cancelPendingDeploys(ctx, tx, appID, replacedReason); err != nil {
		return "", "", "", "", err
	}
	waits, err := appWaitsForActiveDeploy(ctx, tx, appID)
	if err != nil || waits {
		return DeployQueued, "", appRepo, appBranch, err
	}
	// Under Override the deploy in progress ends here, as the new one starts;
	// the operator replaces its release (w4/653).
	return DeployCreated, "", appRepo, appBranch, cancelOpenDeploys(ctx, tx, appID, replacedReason, false)
}

// Render's two Overlapping Deploy Policy values (w4/653), tenants'
// overlapping_deploy_policy.
const (
	// OverlapWait lets the deploy in progress finish, then runs the most
	// recently triggered one: Render's default for workspaces created on or
	// after 2025-07-14, and so every bex workspace's.
	OverlapWait = "wait"
	// OverlapOverride cancels the deploy in progress and starts the new one.
	OverlapOverride = "override"
)

// appWaitsForActiveDeploy reports that a new deploy of appID must wait: a
// deploy is executing and the app's workspace keeps Render's Wait. Under
// Override nothing waits: the deploy in progress is canceled and the new one
// starts at once (w4/653).
func appWaitsForActiveDeploy(ctx context.Context, tx queryRower, appID string) (bool, error) {
	var waits bool
	err := tx.QueryRow(ctx,
		`SELECT t.overlapping_deploy_policy = $3 AND EXISTS (
			SELECT 1 FROM deploys d WHERE d.app_id = a.id AND d.status = ANY($2) AND NOT d.overlap_pending AND NOT d.awaiting_build)
		 FROM apps a JOIN tenants t ON t.id = a.tenant_id WHERE a.id = $1`,
		appID, openDeployStatuses, OverlapWait).Scan(&waits)
	return waits, err
}

// AppWaitsForActiveDeploy reads appWaitsForActiveDeploy outside a transaction:
// whether a deploy of appID would wait behind the one in progress. A build
// source build's trigger names such a service in queuedServices (w2/m1156).
func (s *PGStore) AppWaitsForActiveDeploy(ctx context.Context, appID string) (bool, error) {
	waits, err := appWaitsForActiveDeploy(ctx, s.Pool, appID)
	return waits, classify("deploy", err)
}

// SetOverlappingDeployPolicy sets workspaceID's Overlapping Deploy Policy
// (w4/653), OverlapWait or OverlapOverride.
func (s *PGStore) SetOverlappingDeployPolicy(ctx context.Context, workspaceID, policy string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE tenants SET overlapping_deploy_policy = $2, updated_at = now() WHERE id = $1`, workspaceID, policy)
	if err != nil {
		return classify("workspace", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("workspace: %w", ErrNotFound)
	}
	return nil
}

// OverlappingDeployPolicies reads the Overlapping Deploy Policy (w4/653) of
// each of workspaceIDs that exists, in one query: a workspaces list reads the
// whole list's at once.
func (s *PGStore) OverlappingDeployPolicies(ctx context.Context, workspaceIDs []string) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, overlapping_deploy_policy FROM tenants WHERE id = ANY($1)`, workspaceIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, policy string
		if err := rows.Scan(&id, &policy); err != nil {
			return nil, err
		}
		out[id] = policy
	}
	return out, rows.Err()
}

// cancelPendingDeploys coalesces overlapping triggers into one latest-pending
// slot without preempting the deploy already executing. Keeping cancellation
// and insert in one App-row-locked transaction makes concurrent triggers
// deterministic.
func cancelPendingDeploys(ctx context.Context, tx pgx.Tx, appID, cancelReason string) error {
	return cancelOpenDeploys(ctx, tx, appID, cancelReason, true)
}

// cancelOpenDeploys closes appID's latest-pending row (pending), or the deploy
// executing, with cancelReason.
func cancelOpenDeploys(ctx context.Context, tx pgx.Tx, appID, cancelReason string, pending bool) error {
	_, err := tx.Exec(ctx,
		`UPDATE deploys
		 SET status = $2,
		     cancel_reason = $4,
		     -- A close settles a running step (TransitionDeploy's rule; migration
		     -- 0142's CHECK): the reconciler can mark an adopted overlap row's step
		     -- running just before a newer trigger lands here.
		     pre_deploy_status = CASE WHEN pre_deploy_status = $5 THEN $6 ELSE pre_deploy_status END,
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp()),
		     finished_at = clock_timestamp(),
		     overlap_pending = false
		 WHERE app_id = $1 AND status = ANY($3) AND overlap_pending = $7 AND NOT awaiting_build`,
		appID, DeployCanceled, openDeployStatuses, cancelReason, PreDeployRunning, PreDeployCanceled, pending)
	return err
}

// supersededByReason is the cancel_reason of a deploy a newer one replaced,
// whichever path closes it: the coalesced pending slot, a late trigger for an
// older generation, or the reconciler's supersede close.
func supersededByReason(id string) string {
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededBy, deployParam(id))
}

// deployParam is a deploy id as a cancel reason's {deploy}.
func deployParam(id string) appv1alpha1.DeployReasonParam {
	return appv1alpha1.DeployReasonParam{Name: "deploy", Value: id}
}

// SupersedingDeployID is the newer deploy a cancel_reason names (w8/m146):
// the id supersededByReason or restartCanceledReason wrote, or "" for any
// other reason, a user cancel or a supersede whose deploy was unresolved.
func SupersedingDeployID(cancelReason string) string {
	rest, ok := strings.CutPrefix(cancelReason, "Superseded by ")
	if !ok {
		if rest, ok = strings.CutPrefix(cancelReason, "Canceled by restart "); ok {
			rest, _, ok = strings.Cut(rest, ",")
		}
	}
	if !ok || !strings.HasPrefix(rest, "dep-") || strings.ContainsAny(rest, " ,") {
		return ""
	}
	return rest
}

// restartCanceledReason is the cancel_reason of a deploy a Restart ended, in
// flight or pending. A Restart re-releases what is running, so it never carries
// what the ended deploy was applying — saved changes, or a rollback's target;
// "Superseded" would imply it did (w8/m119).
func restartCanceledReason(id string) string {
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledByRestart, deployParam(id))
}

// CreateRollbackDeploy opens a "rollback"-triggered deploy row (w2/m10):
// image is the reference the row names (image.ref) and, unlike a normal
// trigger, resolved_image is set at open to resolved, the reference its
// release runs. A build's exact image or a digest is already fully known, and
// a registry tag's target runs the digest it pulled (w41/006); only a target
// that recorded no digest leaves a tag for the operator to resolve again
// (w4/m432). The reconciler's live close overwrites resolved_image and
// image_sha with what it ran. commit is the TARGET deploy's commit metadata
// (w9/001) — a rollback re-runs what the restored deploy built, so its
// provenance is copied, never re-resolved against a branch that has since
// moved.
func (s *PGStore) CreateRollbackDeploy(ctx context.Context, appID, image, resolved, rollbackOf string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error) {
	if id := DeferredDeployID(ctx); id != "" {
		return s.promoteDeferredDeploy(ctx, id, appID, image, resolved, generation, commit)
	}
	d := Deploy{ID: ids.New(ids.Deploy), AppID: appID, Trigger: TriggerRollback, Image: image, ResolvedImage: resolved, RollbackOf: rollbackOf, Generation: generation, Commit: commit.Hash, CommitMessage: storable(commit.Message), CommitAuthorAt: commit.AuthorAt, BuildID: commit.BuildID, TriggeredBy: triggeredBy,
		FreePlanTransition: FreePlanTransition(ctx), Plan: ReleasePlan(ctx), Status: DeployCreated}
	stampTriggerOrigin(ctx, &d)
	if err := s.awaitDeployAheadRecorded(ctx, appID); err != nil {
		return Deploy{}, classify("deploy", err)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		status, cancelReason, _, _, err := prepareDeployCreate(ctx, tx, appID, generation, supersededByReason(d.ID))
		if err != nil {
			return err
		}
		d.Status, d.CancelReason = status, cancelReason
		d.OverlapPending = status == DeployQueued
		if status != DeployCanceled {
			if err := supersedePlannedDeploys(ctx, tx, appID, d.ID, d.Trigger); err != nil {
				return err
			}
		}
		if d.RegistryCredentialName, err = registryCredentialName(ctx, tx, appID, ReleaseCredential(ctx)); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO deploys (id, app_id, trigger, image, resolved_image, rollback_of, generation, commit, commit_message, commit_author_at, triggered_by, status, overlap_pending, finished_at, cancel_reason, build_id, triggered_with_api_key, trigger_user_agent, free_plan_transition, plan, registry_credential_name)
			 VALUES ($1, $2, $3, $4, $20, $5, $6, $7, $8, $9, $10, $11, $12, CASE WHEN $11 = $13 THEN clock_timestamp() END, $14, NULLIF($15, ''), $16, $17, $18, $19, $21)
			 RETURNING created_at, updated_at, finished_at`,
			d.ID, d.AppID, d.Trigger, image, rollbackOf, generation, d.Commit, d.CommitMessage, d.CommitAuthorAt, d.TriggeredBy, d.Status, d.OverlapPending, DeployCanceled, d.CancelReason, d.BuildID, d.TriggeredWithAPIKey, d.TriggerUserAgent, d.FreePlanTransition, d.Plan, resolved, d.RegistryCredentialName,
		).Scan(&d.CreatedAt, &d.UpdatedAt, &d.FinishedAt)
	})
	if err != nil {
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

// DeployFilter narrows ListDeploys using Render's status and exclusive
// created/updated/finished time bounds. Cursor resumes strictly after a
// previously returned deploy's id (newest-first keyset paging, stable under
// concurrent inserts); an unknown cursor yields an empty page. Limit is
// clamped here by clampHistoryLimit: <=0 (absent) and >core.MaxPageLimit both
// become core.MaxPageLimit, but for a zero limit's first 1000 — no query runs
// uncapped.
type DeployFilter struct {
	Statuses       []string
	CreatedBefore  time.Time
	CreatedAfter   time.Time
	UpdatedBefore  time.Time
	UpdatedAfter   time.Time
	FinishedBefore time.Time
	FinishedAfter  time.Time
	Cursor         string
	// After is a position to resume strictly after, which a REST cursor
	// carries (w6/m1165): another service's deploy is one, as on Render, and
	// no row is looked up for it. Cursor is ignored beside it.
	After core.KeysetCursor
	Limit int
}

// clampPageLimit is the store's page-size invariant for the history lists
// (through clampHistoryLimit, DeployFilter and JobListFilter; and agent
// session attachments): every query gets a LIMIT. An absent limit
// (<=0) becomes core.MaxPageLimit — the pre-m31 "omitted limit = full
// history" contract let any service viewer materialize an unbounded history
// (DB + memory + JSON + per-row k8s sync work, codex-security round-6 #7);
// callers wanting more page with the keyset cursor. Anything else caps at
// core.MaxPageLimit. The store is the enforcing layer — feature translators
// (deploys.FilterOf) pass the caller's value through rather than each
// keeping their own copy of the clamp.
func clampPageLimit(n int) int {
	if n <= 0 {
		return core.MaxPageLimit
	}
	return min(n, core.MaxPageLimit)
}

// clampHistoryLimit is clampPageLimit for the Render history lists that take
// a zero limit (deploys, a build source's builds, one-off jobs, w6/m1164): the
// first 1000 rows a zero reads (core.ZeroFirstThousand) pass, so the read
// stays bounded where Render's every row is not. Their adapters refuse any
// other limit past 100, so only a zero hands it over.
func clampHistoryLimit(n int) int {
	if core.ZeroFirstThousand.IsPage(n) {
		return n
	}
	return clampPageLimit(n)
}

// SetDeployStallReason records (or clears) why an open deploy is not
// progressing — w4/m112's in-flight sibling of the terminal failure_reason.
//
// Guarded four ways, because this runs on every reconcile pass over every
// open deploy:
//
//   - `finished_at IS NULL` — a terminal row's story belongs to
//     failure_reason/cancel_reason; a late pass must not reopen it.
//   - `stall_reason IS DISTINCT FROM $2` — an unchanged observation writes
//     nothing, so a stall that persists for 15 minutes costs one UPDATE.
//   - `stall_read_at <= $6` — every bex-api replica runs passes, and a pass
//     reads every App before it records the first one, so it can record after
//     another replica's pass that read a newer status. Its older reading
//     replaces neither the reason nor the scan (w3-routine/371), as
//     staleStatus keeps one off the event checkpoint.
//   - `updated_at` is deliberately NOT touched. This is an observation about
//     the row, not a transition of it; bumping the row's clock would churn
//     every updated_at-keyed reader (the events feed, the deploy list's
//     ordering) once per pass for as long as the stall lasts.
//
// The same write times the port scan the deploy log narrates (w8/385): the
// first stall that says no port is open stamps port_scan_since, and the
// first later one that says the scan is over stamps port_scan_until. A row
// has one scan: a second no-open-port stretch after the first ended adds no
// lines, so a line is only ever written for a moment the scan was running.
// The first stall of a running scan that names a finding (a listener only on
// localhost, open ports answering no HTTP, w8/388; the closed port PORT
// names, w8/416) records it and its moment,
// and nothing later changes it, so a scan line already read never rewords.
// One clock reading stamps all three, so a scan that starts with a finding
// finds it at its first line.
func (s *PGStore) SetDeployStallReason(ctx context.Context, id, reason string, readAt time.Time) error {
	// The diagnosis quotes the Ready condition's message.
	reason = storable(reason)
	scan, found := appv1alpha1.ReadPortScan(reason)
	_, err := s.Pool.Exec(ctx,
		`UPDATE deploys SET stall_reason = $2, stall_read_at = COALESCE($6, stall_read_at),
		     port_scan_since = CASE WHEN $3 THEN COALESCE(port_scan_since, c.at) ELSE port_scan_since END,
		     port_scan_until = CASE WHEN $4 AND port_scan_since IS NOT NULL THEN COALESCE(port_scan_until, c.at)
		                            ELSE port_scan_until END,
		     port_scan_found = CASE WHEN $5 <> '' AND port_scan_until IS NULL AND port_scan_found IS NULL THEN $5
		                            ELSE port_scan_found END,
		     port_scan_found_at = CASE WHEN $5 <> '' AND port_scan_until IS NULL AND port_scan_found IS NULL THEN c.at
		                               ELSE port_scan_found_at END
		 FROM (SELECT clock_timestamp() AS at) c
		 WHERE id = $1 AND finished_at IS NULL AND stall_reason IS DISTINCT FROM $2
		   AND COALESCE(stall_read_at <= $6, true)`,
		id, reason, scan.Scanning(), scan == appv1alpha1.PortScanOver, found, nullTime(readAt))
	return classify("deploy stall reason", err)
}

// DeployRollout is the operator's record of a deploy's release rollout
// (appv1alpha1.ReleaseRolloutStatus, w32/m560): when it first wrote the
// release's serving template, the starts of its app container while the
// rollout ran (oldest first), the start command it launched on a native
// image, whether that image's instance names the command itself (w32/m575),
// its WEB_CONCURRENCY default, the earliest non-OOM exit of its app
// container while the rollout ran (w32/m591), and which of its starts were an
// instance's restart (w6/m772). The zero value is none.
type DeployRollout struct {
	StartedAt         *time.Time
	AppStarts         []time.Time
	AppRestarts       []AppRestart
	Command           string
	InstanceAnnounces bool
	WebConcurrency    int32
	FirstExitAt       *time.Time
	FirstExitCode     *int32
}

// AppRestart is one restart of a deploy's app container while its rollout ran
// (appv1alpha1.ReleaseRolloutRestart, w6/m772, w6/227): the restarted run's
// start, when the operator first observed the restart (zero for rows an older
// control plane or operator recorded), and the public instance id of the pod
// it restarted on.
type AppRestart struct {
	At         time.Time
	ObservedAt time.Time
	Instance   string
}

// SetDeployRollout stamps an open row with its release's rollout record. The
// start, command, whether the instance names it and the default are written
// once, by the first write; the app starts, and the restarts among them, are
// merged with the row's own, distinct, oldest first and bounded, so a record
// read again or out of order only ever adds them; the first non-OOM exit is
// written when none is stored yet or replaced only by a strictly earlier exit
// while the row is open. A
// write that changes nothing is skipped, and like SetDeployStallReason it
// leaves updated_at alone: it is an observation of the row, not a transition.
// A terminal row keeps what it had: a start or exit recorded after the close
// is not this deploy's.
func (s *PGStore) SetDeployRollout(ctx context.Context, id string, rollout DeployRollout) error {
	if rollout.StartedAt == nil {
		return nil
	}
	var firstExitAt *time.Time
	var firstExitCode *int32
	if rollout.FirstExitAt != nil && rollout.FirstExitCode != nil {
		firstExitAt, firstExitCode = rollout.FirstExitAt, rollout.FirstExitCode
	}
	restartedAt := make([]time.Time, 0, len(rollout.AppRestarts))
	restartInstances := make([]string, 0, len(rollout.AppRestarts))
	restartObservedAt := make([]*time.Time, 0, len(rollout.AppRestarts))
	for _, r := range rollout.AppRestarts {
		var observed *time.Time
		if !r.ObservedAt.IsZero() {
			t := r.ObservedAt
			observed = &t
		}
		restartedAt = append(restartedAt, r.At)
		restartInstances = append(restartInstances, r.Instance)
		restartObservedAt = append(restartObservedAt, observed)
	}
	_, err := s.Pool.Exec(ctx,
		`WITH merged AS (
		   SELECT d.id, (SELECT array_agg(t ORDER BY t) FROM (
		       SELECT DISTINCT t FROM unnest(COALESCE(d.app_started_at, '{}') || $5::timestamptz[]) AS u(t) ORDER BY t LIMIT $6
		     ) s) AS starts,
		     r.restarted_at, r.restart_instances, r.restart_observed_at
		   FROM deploys d
		   CROSS JOIN LATERAL (
		     SELECT array_agg(t ORDER BY t, i) AS restarted_at,
		            array_agg(i ORDER BY t, i) AS restart_instances,
		            CASE WHEN count(o) > 0 THEN array_agg(o ORDER BY t, i) END AS restart_observed_at
		     FROM (
		       SELECT t, i, MIN(o) AS o FROM (
		         SELECT * FROM unnest(COALESCE(d.app_restarted_at, '{}'), COALESCE(d.app_restart_instances, '{}'), COALESCE(d.app_restart_observed_at, '{}'))
		         UNION ALL SELECT * FROM unnest($10::timestamptz[], $11::text[], $12::timestamptz[])
		       ) AS u(t, i, o) GROUP BY t, i ORDER BY t, i LIMIT $6
		     ) s
		   ) r
		   WHERE d.id = $1 AND d.finished_at IS NULL
		 )
		 UPDATE deploys SET
		     rollout_started_at = COALESCE(deploys.rollout_started_at, $2),
		     rollout_command = CASE WHEN deploys.rollout_started_at IS NULL THEN NULLIF($3, '') ELSE deploys.rollout_command END,
		     rollout_web_concurrency = CASE WHEN deploys.rollout_started_at IS NULL THEN NULLIF($4, 0) ELSE deploys.rollout_web_concurrency END,
		     rollout_instance_announces = CASE WHEN deploys.rollout_started_at IS NULL THEN $7 ELSE deploys.rollout_instance_announces END,
		     app_started_at = merged.starts,
		     app_restarted_at = merged.restarted_at,
		     app_restart_instances = merged.restart_instances,
		     app_restart_observed_at = merged.restart_observed_at,
		     rollout_first_exit_at = CASE WHEN $8::timestamptz IS NOT NULL AND (deploys.rollout_first_exit_at IS NULL OR $8::timestamptz < deploys.rollout_first_exit_at) THEN $8::timestamptz ELSE deploys.rollout_first_exit_at END,
		     rollout_first_exit_code = CASE WHEN $8::timestamptz IS NOT NULL AND (deploys.rollout_first_exit_at IS NULL OR $8::timestamptz < deploys.rollout_first_exit_at) THEN $9::integer ELSE deploys.rollout_first_exit_code END
		 FROM merged
		 WHERE deploys.id = merged.id
		   AND (deploys.rollout_started_at IS NULL
		     OR deploys.app_started_at IS DISTINCT FROM merged.starts
		     OR deploys.app_restarted_at IS DISTINCT FROM merged.restarted_at
		     OR deploys.app_restart_instances IS DISTINCT FROM merged.restart_instances
		     OR deploys.app_restart_observed_at IS DISTINCT FROM merged.restart_observed_at
		     OR ($8::timestamptz IS NOT NULL AND (deploys.rollout_first_exit_at IS NULL OR $8::timestamptz < deploys.rollout_first_exit_at)))`,
		id, *rollout.StartedAt, storable(rollout.Command), rollout.WebConcurrency, rollout.AppStarts, appv1alpha1.MaxReleaseRolloutAppStarts, rollout.InstanceAnnounces, firstExitAt, firstExitCode, restartedAt, restartInstances, restartObservedAt)
	return classify("deploy rollout", err)
}

// DeployCloneLines is the operator's record of how one deploy's release was
// cloned (appv1alpha1.CloneLinesStatus, w6/m771, w6/223, w6/225).
type DeployCloneLines struct {
	Writer       string
	AccessLost   bool
	StartedAt    *time.Time
	CheckedOutAt *time.Time
	// CheckoutOutput is what git printed as the clone checked out
	// (w41/034), recorded with CheckedOutAt and written with it.
	CheckoutOutput string
}

// SetDeployCloneLines stamps an open row with how the operator cloned its
// release (appv1alpha1.CloneLinesStatus, w6/m771, w6/223, w6/225): the first
// record stands, like the rollout's start, except that a direct publish's
// narration gives way to the build it handed its release to (w6/m786), whose
// record keeps the clone's start when the deploy log still writes `==> Cloning
// from` (w3-routine/259), and a direct publish's clone start and checkout moments fill in once each as they
// arrive without rewriting clone_access_lost. What git printed as the clone
// checked out (w41/034) is written with the checkout moment and stands with
// it. Like SetDeployRollout it leaves updated_at alone and skips a terminal
// row.
func (s *PGStore) SetDeployCloneLines(ctx context.Context, id string, rec DeployCloneLines) error {
	if rec.Writer == "" {
		return nil
	}
	replaced := cloneLinesReplaced(rec.Writer)
	// git's output can hold any byte a path does.
	output := storable(rec.CheckoutOutput)
	_, err := s.Pool.Exec(ctx,
		`UPDATE deploys SET
		     clone_lines = $2,
		     clone_access_lost = CASE WHEN clone_lines IS NULL OR clone_lines = $6 THEN $3 ELSE clone_access_lost END,
		     clone_started_at = CASE WHEN clone_lines IS NULL OR clone_lines = $6 THEN $4 ELSE COALESCE(clone_started_at, $4) END,
		     clone_checked_out_at = CASE WHEN clone_lines IS NULL OR clone_lines = $6 THEN $5 ELSE COALESCE(clone_checked_out_at, $5) END,
		     clone_checkout_output = CASE WHEN clone_lines IS NULL OR clone_lines = $6 OR clone_checked_out_at IS NULL THEN $8 ELSE clone_checkout_output END
		 WHERE id = $1
		   AND finished_at IS NULL
		   AND (
		     clone_lines IS NULL
		     OR clone_lines = $6
		     OR (clone_lines = $2 AND $2 = $7 AND (
		       (clone_started_at IS NULL AND $4::timestamptz IS NOT NULL)
		       OR (clone_checked_out_at IS NULL AND $5::timestamptz IS NOT NULL)
		     ))
		   )`,
		id, rec.Writer, rec.AccessLost, rec.StartedAt, rec.CheckedOutAt, replaced, appv1alpha1.CloneLinesNarration, output)
	return classify("deploy clone lines", err)
}

// SetDeployRollbackRuntime stamps an open deploy row with the operator's native
// runtime base decision once (status.rollbackRuntime, w35/m1080). Like
// SetDeployRollout it leaves updated_at alone and skips terminal rows.
func (s *PGStore) SetDeployRollbackRuntime(ctx context.Context, id, note string) error {
	if note == "" {
		return nil
	}
	_, err := s.Pool.Exec(ctx,
		`UPDATE deploys SET rollback_runtime_note = $2
		 WHERE id = $1 AND finished_at IS NULL AND rollback_runtime_note = ''`,
		id, storable(note))
	return classify("deploy rollback runtime", err)
}

// DeployUnpublished is what a static deploy's publish left out because the
// static-site store cannot name it (w8-routine/m988): each file in the order
// the publish walked them, and how many more the operator's record had no
// room for.
type DeployUnpublished struct {
	Files []DeployUnpublishedFile `json:"files,omitempty"`
	More  int                     `json:"more,omitempty"`
}

// empty reports a record that names no file and counts none.
func (u DeployUnpublished) empty() bool { return len(u.Files) == 0 && u.More == 0 }

// DeployUnpublishedFile is one file, or a directory with everything in it
// (its path ending in "/"), a static deploy's publish left out: its path as
// the deploy log names it and appv1alpha1.UnpublishedNotUTF8 or one of its
// siblings.
type DeployUnpublishedFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// SetDeployUnpublished stamps an open deploy row with what its publish left
// out once (status.unpublishedFiles, w8-routine/m988). Like SetDeployRollout
// it leaves updated_at alone and skips terminal rows.
func (s *PGStore) SetDeployUnpublished(ctx context.Context, id string, rec DeployUnpublished) error {
	if rec.empty() {
		return nil
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx,
		`UPDATE deploys SET unpublished_files = $2::jsonb
		 WHERE id = $1 AND finished_at IS NULL AND unpublished_files IS NULL`,
		id, string(storableJSON(b)))
	return classify("deploy unpublished files", err)
}

// DeployQueuedWait is one dependency wait that held a deploy's release while
// its row was queued (w22/073): the operator's Ready reason
// (appv1alpha1.ReasonDatastorePending or ReasonServicePending) and its
// message, which the deploy log renders through its own allow-list.
type DeployQueuedWait struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// AddDeployQueuedWait appends wait to a created or queued row's queued_waits
// unless the row already holds it, so its deploy log keeps the wait line once
// the deploy starts (w22/073). Like SetDeployRollout it leaves updated_at
// alone.
func (s *PGStore) AddDeployQueuedWait(ctx context.Context, id string, wait DeployQueuedWait) error {
	// queued_waits is a jsonb column, which cannot store NUL or invalid
	// UTF-8: the wait's message quotes a condition message, so make it
	// storable before marshaling (as SetDeployStallReason does).
	wait.Message = storable(wait.Message)
	add, err := json.Marshal([]DeployQueuedWait{wait})
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx,
		`UPDATE deploys SET queued_waits = COALESCE(queued_waits, '[]'::jsonb) || $2::jsonb
		 WHERE id = $1 AND status IN ($3, $4)
		   AND NOT COALESCE(queued_waits, '[]'::jsonb) @> $2::jsonb`,
		id, string(add), DeployCreated, DeployQueued)
	return classify("deploy queued wait", err)
}

// cloneLinesNeedsUpdate reports whether an open deploy row would take any field
// from rec (w6/m771, w6/m786, w6/225): its first record, a build's over a
// direct publish's narration, or a direct publish's not-yet-recorded clone
// start or checkout moment.
func cloneLinesNeedsUpdate(open Deploy, rec DeployCloneLines) bool {
	if rec.Writer == "" {
		return false
	}
	if open.CloneLines == "" || open.CloneLines == cloneLinesReplaced(rec.Writer) {
		return true
	}
	if open.CloneLines == rec.Writer && rec.Writer == appv1alpha1.CloneLinesNarration {
		return (open.CloneStartedAt == nil && rec.StartedAt != nil) ||
			(open.CloneCheckedOutAt == nil && rec.CheckedOutAt != nil)
	}
	return false
}

// cloneLinesReplaced is the record writer's record replaces on a row, ""
// for none: a build replaces the narration.
func cloneLinesReplaced(writer string) string {
	if writer == appv1alpha1.CloneLinesBuild {
		return appv1alpha1.CloneLinesNarration
	}
	return ""
}

// DeployPreDeployRun is the operator's record of a deploy's pre-deploy step
// (appv1alpha1.PreDeployStatus, w32/m572): when the operator launched it
// (microseconds), the command it ran as configured and whether a native
// image's entrypoint ran it, when its container started (whole seconds), and
// when the operator settled its verdict (microseconds) with the exit status
// of a command that ended on its own or was killed for memory. The zero value
// is none.
type DeployPreDeployRun struct {
	StartedAt          *time.Time
	ContainerStartedAt *time.Time
	FinishedAt         *time.Time
	Command            string
	Native             bool
	ExitCode           *int32
	OOMKilled          bool
}

// SetDeployPreDeployRun stamps an open row with its release's pre-deploy
// record. Each part is written once, by the first write that carries it: the
// start with the command and the launch, the container's start, and the end
// with the exit status. A write that adds nothing is skipped, and like
// SetDeployRollout it leaves updated_at alone: it is an observation of the
// row, not a transition. A terminal row keeps what it had: an end recorded
// after the close is not this deploy's.
func (s *PGStore) SetDeployPreDeployRun(ctx context.Context, id string, run DeployPreDeployRun) error {
	if run.StartedAt == nil && run.ContainerStartedAt == nil && run.FinishedAt == nil {
		return nil
	}
	_, err := s.Pool.Exec(ctx,
		`UPDATE deploys SET
		     pre_deploy_started_at = COALESCE(pre_deploy_started_at, $2),
		     pre_deploy_command = CASE WHEN pre_deploy_started_at IS NULL AND $2::timestamptz IS NOT NULL THEN NULLIF($3, '') ELSE pre_deploy_command END,
		     pre_deploy_native = CASE WHEN pre_deploy_started_at IS NULL AND $2::timestamptz IS NOT NULL THEN $4 ELSE pre_deploy_native END,
		     pre_deploy_container_started_at = COALESCE(pre_deploy_container_started_at, $5),
		     pre_deploy_finished_at = COALESCE(pre_deploy_finished_at, $6),
		     pre_deploy_exit_code = CASE WHEN pre_deploy_finished_at IS NULL AND $6::timestamptz IS NOT NULL THEN $7 ELSE pre_deploy_exit_code END,
		     pre_deploy_oom_killed = CASE WHEN pre_deploy_finished_at IS NULL AND $6::timestamptz IS NOT NULL THEN $8 ELSE pre_deploy_oom_killed END
		 WHERE id = $1 AND finished_at IS NULL
		   AND ((pre_deploy_started_at IS NULL AND $2::timestamptz IS NOT NULL)
		     OR (pre_deploy_container_started_at IS NULL AND $5::timestamptz IS NOT NULL)
		     OR (pre_deploy_finished_at IS NULL AND $6::timestamptz IS NOT NULL))`,
		id, run.StartedAt, storable(run.Command), run.Native, run.ContainerStartedAt, run.FinishedAt, run.ExitCode, run.OOMKilled)
	return classify("deploy pre-deploy run", err)
}

// pageKeyset appends the keyset-pagination tail shared by the store's list
// queries (ListDeploys, ListJobs, ListAuditEvents, SandboxExecutions,
// ListAgentSessionAttachments, ListAgentAutomations, ListBlueprintSyncs): the
// cursor resume clause, the (sortCol, id) total order — the id tiebreak makes
// the order total, so paging can never skip or repeat two rows created in the
// same instant — and the LIMIT (skipped when limit <= 0, the unbounded case).
// oldestFirst=false is newest-first (DESC, the default everywhere);
// oldestFirst=true is the mirror (ASC) — Render's direction=forward on audit
// logs (w4/013). The cursor resumes strictly PAST the cursor row's own
// (sortCol, id) in the paging direction — the same cursor id resumes older
// rows newest-first and newer rows oldest-first; an unknown, unbindable, or
// out-of-scope cursor id matches no subquery row, so the comparison is NULL
// (never true) and yields an empty page, never a crash, leak, or ordering
// oracle.
//
// scopeWhere MUST be non-empty and scope the cursor subquery to the outer
// query's tenant/parent boundary using placeholders already present in args
// (for example "app_id = $1"); an empty scopeWhere fails closed (AND false).
func pageKeyset(query string, args []any, table, sortCol, scopeWhere, cursor string, limit int, oldestFirst bool) (string, []any) {
	cmp, ord := "<", "DESC"
	if oldestFirst {
		cmp, ord = ">", "ASC"
	}
	switch {
	case strings.TrimSpace(scopeWhere) == "":
		// Fail closed so no caller can emit an unscoped cursor subquery.
		query += " AND false"
	case cursor == "":
	case !textBindable(cursor):
		// No row has such an id: the empty page an unknown cursor gets, not a
		// bind fault (w4/519).
		query += " AND false"
	default:
		args = append(args, cursor)
		query += fmt.Sprintf(" AND (%s, id) %s (SELECT %s, id FROM %s WHERE id = $%d AND (%s))", sortCol, cmp, sortCol, table, len(args), scopeWhere)
	}
	query += fmt.Sprintf(" ORDER BY %s %s, id %s", sortCol, ord, ord)
	if limit > 0 {
		args = append(args, limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}
	return query, args
}

const deployColumns = `id, app_id, trigger, image, resolved_image, repo, branch, runtime, image_sha, rollback_of, generation, commit, commit_message, commit_author_at, triggered_by, clear_cache, status, overlap_pending, created_at, updated_at, started_at, finished_at, pre_deploy_status, failure_reason, cancel_reason, stall_reason, port_scan_since, port_scan_until, COALESCE(port_scan_found, ''), port_scan_found_at, detected_http_port, COALESCE(build_id, ''), restart_deferred, build_deploy_scope, awaiting_build, end_exit_code, end_oom_killed, end_timed_out_seconds, end_eviction_reason, rollout_started_at, app_started_at, COALESCE(rollout_command, ''), COALESCE(rollout_web_concurrency, 0), COALESCE(rollout_instance_announces, false), rollout_first_exit_at, rollout_first_exit_code, app_restarted_at, app_restart_instances, app_restart_observed_at, live_urls, pre_deploy_started_at, pre_deploy_container_started_at, pre_deploy_finished_at, COALESCE(pre_deploy_command, ''), COALESCE(pre_deploy_native, false), pre_deploy_exit_code, COALESCE(pre_deploy_oom_killed, false), COALESCE(blueprint_id, ''), COALESCE(blueprint_sync_id, ''), free_plan_transition, canceled_by, canceled_with_api_key, COALESCE(clone_lines, ''), clone_access_lost, clone_started_at, clone_checked_out_at, clone_checkout_output, rollback_runtime_note, triggered_with_api_key, trigger_user_agent, plan, registry_credential_name, queued_waits, unpublished_files, commit_chosen, COALESCE(deferred_request, '{}'), ` + deployBuildColumns

// deployBuildColumns are Deploy.BuildImage and Deploy.BuildCredentialName,
// from the build's own row: its id under the deploy's kind (DeployBuildID).
const deployBuildColumns = `COALESCE((SELECT b.image FROM deploys b WHERE b.id = 'dep-' || substr(deploys.build_id, 5)), ''),
	COALESCE((SELECT b.registry_credential_name FROM deploys b WHERE b.id = 'dep-' || substr(deploys.build_id, 5)), '')`

// scanDeploy scans deployColumns, then any extra columns a query appends.
func scanDeploy(row pgx.Row, extra ...any) (Deploy, error) {
	var d Deploy
	var restartedAt []time.Time
	var restartInstances []string
	var restartObservedAt []*time.Time
	err := row.Scan(append([]any{&d.ID, &d.AppID, &d.Trigger, &d.Image, &d.ResolvedImage, &d.Repo, &d.Branch, &d.Runtime, &d.ImageSHA, &d.RollbackOf, &d.Generation, &d.Commit, &d.CommitMessage, &d.CommitAuthorAt, &d.TriggeredBy, &d.ClearCache, &d.Status, &d.OverlapPending, &d.CreatedAt, &d.UpdatedAt, &d.StartedAt, &d.FinishedAt, &d.PreDeployStatus, &d.FailureReason, &d.CancelReason, &d.StallReason, &d.PortScanSince, &d.PortScanUntil, &d.PortScanFound, &d.PortScanFoundAt, &d.DetectedHTTPPort, &d.BuildID, &d.Deferred, &d.BuildDeployScope, &d.AwaitingBuild, &d.End.ExitCode, &d.End.OOMKilled, &d.End.TimedOutSeconds, &d.End.EvictionReason,
		&d.Rollout.StartedAt, &d.Rollout.AppStarts, &d.Rollout.Command, &d.Rollout.WebConcurrency, &d.Rollout.InstanceAnnounces, &d.Rollout.FirstExitAt, &d.Rollout.FirstExitCode, &restartedAt, &restartInstances, &restartObservedAt, &d.LiveURLs,
		&d.PreDeployRun.StartedAt, &d.PreDeployRun.ContainerStartedAt, &d.PreDeployRun.FinishedAt, &d.PreDeployRun.Command, &d.PreDeployRun.Native,
		&d.PreDeployRun.ExitCode, &d.PreDeployRun.OOMKilled, &d.BlueprintID, &d.BlueprintSyncID, &d.FreePlanTransition, &d.CanceledBy.Subject, &d.CanceledBy.APIKey, &d.CloneLines, &d.CloneAccessLost, &d.CloneStartedAt, &d.CloneCheckedOutAt, &d.CloneCheckoutOutput, &d.RollbackRuntimeNote, &d.TriggeredWithAPIKey, &d.TriggerUserAgent, &d.Plan, &d.RegistryCredentialName, &d.QueuedWaits, &d.Unpublished, &d.CommitChosen, &d.Request, &d.BuildImage, &d.BuildCredentialName}, extra...)...)
	for i := range min(len(restartedAt), len(restartInstances)) {
		var observed time.Time
		if i < len(restartObservedAt) && restartObservedAt[i] != nil {
			observed = *restartObservedAt[i]
		}
		d.Rollout.AppRestarts = append(d.Rollout.AppRestarts, AppRestart{At: restartedAt[i], ObservedAt: observed, Instance: restartInstances[i]})
	}
	return d, err
}

func (s *PGStore) ListDeploys(ctx context.Context, appID string, filter DeployFilter) ([]Deploy, error) {
	query := `SELECT ` + deployColumns + ` FROM deploys WHERE app_id = $1`
	args := []any{appID}
	if len(filter.Statuses) > 0 {
		args = append(args, filter.Statuses)
		query += fmt.Sprintf(" AND status = ANY($%d)", len(args))
	}
	if !filter.CreatedAfter.IsZero() {
		args = append(args, filter.CreatedAfter)
		query += fmt.Sprintf(" AND created_at > $%d", len(args))
	}
	if !filter.CreatedBefore.IsZero() {
		args = append(args, filter.CreatedBefore)
		query += fmt.Sprintf(" AND created_at < $%d", len(args))
	}
	if !filter.UpdatedAfter.IsZero() {
		args = append(args, filter.UpdatedAfter)
		query += fmt.Sprintf(" AND updated_at > $%d", len(args))
	}
	if !filter.UpdatedBefore.IsZero() {
		args = append(args, filter.UpdatedBefore)
		query += fmt.Sprintf(" AND updated_at < $%d", len(args))
	}
	if !filter.FinishedAfter.IsZero() {
		args = append(args, filter.FinishedAfter)
		query += fmt.Sprintf(" AND finished_at > $%d", len(args))
	}
	if !filter.FinishedBefore.IsZero() {
		args = append(args, filter.FinishedBefore)
		query += fmt.Sprintf(" AND finished_at < $%d", len(args))
	}
	cursor := filter.Cursor
	if !filter.After.At.IsZero() {
		args = append(args, filter.After.At, filter.After.Key)
		query += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
		cursor = ""
	}
	query, args = pageKeyset(query, args, "deploys", "created_at", "app_id = $1", cursor, clampHistoryLimit(filter.Limit), false)
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deploy
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LatestDeploysByApp returns the newest deploy row per app in appIDs, of those
// with one of statuses when any are given, in one query, matching
// ListDeploys(appID, Limit: 1) ordering (created_at DESC, id DESC).
func (s *PGStore) LatestDeploysByApp(ctx context.Context, appIDs []string, statuses ...string) (map[string]Deploy, error) {
	out := make(map[string]Deploy, len(appIDs))
	if len(appIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT DISTINCT ON (app_id) `+deployColumns+`
		 FROM deploys
		 WHERE app_id = ANY($1) AND (cardinality($2::text[]) = 0 OR status = ANY($2))
		 ORDER BY app_id, created_at DESC, id DESC`, appIDs, append([]string{}, statuses...))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out[d.AppID] = d
	}
	return out, rows.Err()
}

// LastDeployedAt returns when a deploy of each app in appIDs last went live, in
// one query. finished_at is that instant for a live deploy, and a deactivated
// one, which a newer live deploy replaced, keeps it. An app with neither is
// absent.
func (s *PGStore) LastDeployedAt(ctx context.Context, appIDs []string) (map[string]time.Time, error) {
	out := make(map[string]time.Time, len(appIDs))
	if len(appIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT a.id, d.finished_at
		 FROM unnest($1::text[]) AS a(id)
		 CROSS JOIN LATERAL (
		     SELECT finished_at FROM deploys
		     WHERE app_id = a.id AND status = ANY($2) AND finished_at IS NOT NULL
		     ORDER BY finished_at DESC LIMIT 1) d`,
		appIDs, []string{DeployLive, DeployDeactivated})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

func (s *PGStore) GetDeploy(ctx context.Context, appID, deployID string) (Deploy, error) {
	d, err := scanDeploy(s.Pool.QueryRow(ctx,
		`SELECT `+deployColumns+` FROM deploys WHERE id = $1 AND app_id = $2`, deployID, appID))
	if err != nil {
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

func (s *PGStore) ListOpenDeploys(ctx context.Context) ([]Deploy, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+deployColumns+` FROM deploys WHERE status = ANY($1)
		 ORDER BY app_id, generation, created_at, id`, openDeployStatuses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deploy
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) DeployIDByGeneration(ctx context.Context, appID string, generation int64) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx,
		`SELECT id FROM deploys WHERE app_id = $1 AND generation = $2
		 ORDER BY created_at DESC, id DESC LIMIT 1`, appID, generation).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// DeployBuildID is the public `bld-` id of the build deploy deployID ran: its
// id re-kinded (id.Rekind), so a build maps back to its deploy without a
// lookup. A Build Source carrier's build (ADR097) and a service's or a cron
// job's (w6/m1167) are named alike, so a build line, a build event and a
// forwarded line's build tag name one build by one id. Render mints a
// service build's id apart from its deploy's; bex's shares the deploy's 20
// characters. "" for an id of no registered kind.
func DeployBuildID(deployID string) string {
	bld, _ := ids.Rekind(ids.Build, deployID)
	return bld
}

// DeployRefs are the public ids a log line is tagged with: the deploy a
// release belongs to and its build (bld-): the build source build a release
// shipped from, else the deploy's own build (DeployBuildID), so a deploy that
// builds is never left without one (w2/129). Build is "" only when Deploy is.
type DeployRefs struct{ Deploy, Build string }

// withBuild fills a row's build id: the recorded build source build, else the
// deploy's own (DeployBuildID). The id derives from the deploy id, so rows
// written before this answer too and no migration is needed.
func withBuild(r DeployRefs) DeployRefs {
	if r.Build == "" && r.Deploy != "" {
		r.Build = DeployBuildID(r.Deploy)
	}
	return r
}

// DeployRefsByGeneration is DeployIDByGeneration with the deploy's build id:
// the zero value when appID has no deploy at generation.
func (s *PGStore) DeployRefsByGeneration(ctx context.Context, appID string, generation int64) (DeployRefs, error) {
	var r DeployRefs
	err := s.Pool.QueryRow(ctx,
		`SELECT id, COALESCE(build_id, '') FROM deploys WHERE app_id = $1 AND generation = $2
		 ORDER BY created_at DESC, id DESC LIMIT 1`, appID, generation).Scan(&r.Deploy, &r.Build)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeployRefs{}, nil
	}
	return withBuild(r), err
}

// LiveDeployRefs is appID's newest live deploy and its build id, for a service
// whose pods carry no revision (a cron job's runs): the zero value when none is
// live.
func (s *PGStore) LiveDeployRefs(ctx context.Context, appID string) (DeployRefs, error) {
	var r DeployRefs
	err := s.Pool.QueryRow(ctx,
		`SELECT id, COALESCE(build_id, '') FROM deploys WHERE app_id = $1 AND status = $2
		 ORDER BY created_at DESC, id DESC LIMIT 1`, appID, DeployLive).Scan(&r.Deploy, &r.Build)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeployRefs{}, nil
	}
	return withBuild(r), err
}

// RanImage is what a deploy put into the cluster, known once it goes live:
// Ref is its resolved_image (Rollback's restore target) and SHA the digest
// that reference resolved to (image_sha, w8/m122). DetectedHTTPPort is the
// web release's serving port. Zero values are unknown and leave stored
// values alone.
type RanImage struct {
	Ref              string
	SHA              string
	DetectedHTTPPort int32
	// Commit is the git commit a source build checked out, read from the
	// image's revision label. It only fills a row whose trigger-time lookup
	// recorded none (w4/458); a recorded commit is never overwritten.
	Commit string
	// URLs are the URLs a web service went live at, primary first
	// (Deploy.LiveURLs, w32/m567). Only a live close records them, and only
	// on a row that has none.
	URLs []string
}

// DeployEnd is the structured cause a failing close records (w8/m146), from
// the operator's status.rolloutFailure for the row's release: the app
// container's last exit (0 for a clean exit during startup, w8/383), an OOM
// kill, and the rollout budget a deadline close ran out of. The zero value
// records nothing.
type DeployEnd struct {
	ExitCode        *int32
	OOMKilled       bool
	TimedOutSeconds int32
	// EvictionReason is Render's evictionReason when the kubelet evicted an
	// instance of the release while it rolled out (w10/m780); empty when none
	// was.
	EvictionReason string
}

// DeployCanceler is who asked for a deploy's cancel (w1/m762), Render's
// deploy_ended reason canceledBy and canceledWithApiKey: the caller's identity
// subject, in triggered_by's form, and whether it asked with an API key (any
// OAuth token, machine or personal — a person's personal token still names
// them, with the key flag). The zero value is a cancel nobody asked for: a
// supersede, a suspend, the platform's own. Each closing write records it
// only when its close wins.
type DeployCanceler struct {
	Subject string
	APIKey  bool
}

func (s *PGStore) TransitionDeploy(ctx context.Context, id, status string, ran RanImage, failureReason, failureCode, cancelReason string, startedAt *time.Time, end ...DeployEnd) (bool, error) {
	var ended DeployEnd
	if len(end) > 0 {
		ended = end[0]
	}
	return s.transitionDeploy(ctx, id, status, ran, failureReason, failureCode, cancelReason, startedAt, ended, DeployCanceler{})
}

// transitionDeploy is TransitionDeploy, also recording who asked for a cancel
// in the same write (CancelDeploy); the zero canceler records none.
func (s *PGStore) transitionDeploy(ctx context.Context, id, status string, ran RanImage, failureReason, failureCode, cancelReason string, startedAt *time.Time, ended DeployEnd, by DeployCanceler) (bool, error) {
	failureReason, cancelReason, ended.EvictionReason = storable(failureReason), storable(cancelReason), storable(ended.EvictionReason)
	var liveURLs []string // NULL, not an empty array, when there is none
	if len(ran.URLs) > 0 {
		liveURLs = ran.URLs
	}
	transitioned := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var appID, current string
		var overlapPending bool
		if err := tx.QueryRow(ctx,
			`SELECT app_id, status, overlap_pending FROM deploys WHERE id = $1 FOR UPDATE`, id,
		).Scan(&appID, &current, &overlapPending); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		// Adoption can be a real internal transition without a wire-status
		// change: the latest overlap was already exposed as queued, and the
		// operator has now advanced to that release while it still reports
		// BuildQueued. Free the pending slot without churning updated_at.
		if current == status && current == DeployQueued && overlapPending {
			tag, err := tx.Exec(ctx, `UPDATE deploys SET overlap_pending = false WHERE id = $1 AND overlap_pending`, id)
			if err != nil {
				return err
			}
			transitioned = tag.RowsAffected() > 0
			return nil
		}
		if !CanTransitionDeploy(current, status) {
			return nil
		}

		// started_at: an in-progress transition IS the dispatch moment, so it
		// may stamp the clock; a terminal close (failure w6/m123, live w4/m156)
		// may only apply the caller's observed evidence ($9) or leave the
		// column null — stamping the clock there reported the close's
		// observation time as the moment work began.
		stampNow := DeployStatusStampsDispatch(status)
		terminal := IsTerminalDeployStatus(status)
		if _, err := tx.Exec(ctx,
			`UPDATE deploys
			 SET status = $2,
			     overlap_pending = CASE WHEN $2 = $7 THEN overlap_pending ELSE false END,
			     resolved_image = COALESCE(NULLIF($3, ''), resolved_image),
			     image_sha = COALESCE(NULLIF($16, ''), image_sha),
			     detected_http_port = CASE WHEN $2 = $11 AND $17 > 0 THEN $17 ELSE detected_http_port END,
			     commit = CASE WHEN $2 = $11 AND commit = '' THEN $18::text ELSE commit END,
			     -- w32/m567: where a web service's deploy went live, written once.
			     live_urls = CASE WHEN $2 = $11 THEN COALESCE(live_urls, $22::text[]) ELSE live_urls END,
			     failure_reason = COALESCE(NULLIF($6, ''), failure_reason),
			     -- w8/m146: the structured cause of a failed rollout.
			     end_exit_code = COALESCE($19, end_exit_code),
			     end_oom_killed = end_oom_killed OR $20,
			     end_timed_out_seconds = GREATEST(end_timed_out_seconds, $21),
			     end_eviction_reason = COALESCE(NULLIF($25, ''), end_eviction_reason),
			     cancel_reason = COALESCE(NULLIF($8, ''), cancel_reason),
			     -- w1/m762: who asked for the cancel, set only by CancelDeploy.
			     canceled_by = COALESCE(NULLIF($23, ''), canceled_by),
			     canceled_with_api_key = canceled_with_api_key OR $24,
			     -- A terminal row's story is failure_reason/cancel_reason; the
			     -- in-flight stall observation is over, so clear it (w4/m112).
			     stall_reason = CASE WHEN $5 THEN '' ELSE stall_reason END,
			     -- Likewise a still-running pre-deploy step: SetDeployPreDeployStatus
			     -- only writes open rows, so nothing else would ever settle it. A
			     -- release that went live passed its pre-deploy, a pre_deploy_failed
			     -- close (the gate timing the step out) failed it, and any other
			     -- close ended it (w4/187, w5/m114).
			     pre_deploy_status = CASE WHEN $5 AND pre_deploy_status = $10
			                              THEN CASE $2 WHEN $11 THEN $12 WHEN $14 THEN $15 ELSE $13 END
			                              ELSE pre_deploy_status END,
			     started_at = CASE WHEN $4 THEN COALESCE(started_at, $9, clock_timestamp())
			                       ELSE COALESCE(started_at, $9) END,
			     finished_at = CASE WHEN $5 THEN COALESCE(finished_at, clock_timestamp()) ELSE finished_at END,
			     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
			 WHERE id = $1`,
			id, status, ran.Ref, stampNow, terminal, failureReason, DeployQueued, cancelReason, startedAt,
			PreDeployRunning, DeployLive, PreDeploySucceeded, PreDeployCanceled, DeployPreDeployFailed, PreDeployFailed, ran.SHA, ran.DetectedHTTPPort, ran.Commit,
			ended.ExitCode, ended.OOMKilled, ended.TimedOutSeconds, liveURLs, by.Subject, by.APIKey, ended.EvictionReason); err != nil {
			return err
		}
		if status == DeployLive {
			if _, err := tx.Exec(ctx,
				`UPDATE deploys
				 SET status = $3,
				     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
				 WHERE app_id = $1 AND id <> $2 AND status = $4`,
				appID, id, DeployDeactivated, DeployLive); err != nil {
				return err
			}
		}
		if terminal && status != DeployLive && status != DeployDeactivated {
			if buildID, ok := ids.Rekind(ids.Build, id); ok {
				if err := closeBuildAwaitingDeploysTx(ctx, tx, buildID, status, failureReason, cancelReason); err != nil {
					return err
				}
			}
		}
		if failureCode == EventReasonImagePullBackoff {
			// A deploy that shipped a build-source build records Render's
			// artifact_fetch_failed (instead of image_pull_failed), with the
			// same source key observedImagePullFailure writes so the fact lands
			// at most once (w4/m510). Either keeps the deploy's failure reason as
			// its message: the cause of an image pull failure (w4/m669).
			if _, err := tx.Exec(ctx,
				`INSERT INTO service_event_facts (
				     source_key, app_id, fact_type, at, deploy_id, image, reason_code, build_id, message
				 )
				 SELECT CASE WHEN COALESCE(build_id, '') <> '' THEN 'deploy:' || id || ':artifact_fetch_failed'
				             ELSE 'deploy:' || id || ':image_pull_failed' END,
				        app_id,
				        CASE WHEN COALESCE(build_id, '') <> '' THEN $2 ELSE $3 END,
				        COALESCE(finished_at, clock_timestamp()),
				        id,
				        CASE WHEN COALESCE(build_id, '') <> '' THEN '' ELSE image END,
				        $4,
				        COALESCE(build_id, ''),
				        CASE WHEN COALESCE(build_id, '') <> '' THEN COALESCE(NULLIF(BTRIM(failure_reason), ''), $5) ELSE COALESCE(BTRIM(failure_reason), '') END
				 FROM deploys WHERE id = $1
				 ON CONFLICT (source_key) DO NOTHING`,
				id, EventFactArtifactFetchFailed, EventFactImagePullFailed, EventReasonImagePullBackoff, DefaultArtifactFetchFailedMessage); err != nil {
				return err
			}
		}
		transitioned = true
		return nil
	})
	return transitioned, err
}

func (s *PGStore) CloseDeploy(ctx context.Context, id, status, resolvedImage string) (bool, error) {
	if !IsTerminalDeployStatus(status) || status == DeployDeactivated {
		return false, nil
	}
	return s.TransitionDeploy(ctx, id, status, RanImage{Ref: resolvedImage}, "", "", "", nil)
}

// CancelDeploy closes a still-open deploy canceled at its caller's request
// (deploys.Cancel), CAS-guarded as CloseDeploy is, and records who asked in
// the same write (w1/m762): a close the reconciler won records nothing.
func (s *PGStore) CancelDeploy(ctx context.Context, id string, by DeployCanceler) (bool, error) {
	return s.transitionDeploy(ctx, id, DeployCanceled, RanImage{}, "", "", "", nil, DeployEnd{}, by)
}

// LiveDeployBuildID returns the build-source build id (bld-...) shipped by
// appID's release at generation (falling back to the live deploy), or "" when
// that release did not come from a build source. Used by
// servedReleasePullFailureFor to record artifact_fetch_failed instead of
// image_pull_failed (w4/m510).
func (s *PGStore) LiveDeployBuildID(ctx context.Context, appID string, generation int64) (string, error) {
	var buildID string
	err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(build_id, '')
		 FROM deploys
		 WHERE app_id = $1 AND (generation = $2 OR status = $3) AND COALESCE(build_id, '') <> ''
		 ORDER BY (generation = $2) DESC, created_at DESC
		 LIMIT 1`,
		appID, generation, DeployLive).Scan(&buildID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return buildID, err
}

// SetDeployPreDeployStatus records the pre-deploy step's outcome on a deploy
// row (w1/m33), no-op when unchanged (IS DISTINCT FROM guards the write so the
// reconciler's every-pass projection doesn't churn the row). Returns whether a
// row was updated.
func (s *PGStore) SetDeployPreDeployStatus(ctx context.Context, id, status string) (bool, error) {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE deploys
		 SET pre_deploy_status = $2,
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
		 WHERE id = $1 AND status = ANY($3) AND pre_deploy_status IS DISTINCT FROM $2`,
		id, status, openDeployStatuses)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SettleCanceledPreDeploy settles the row and its pre_deploy_ended fact in one
// statement, so a fact can never be lost to a row that already reads settled.
func (s *PGStore) SettleCanceledPreDeploy(ctx context.Context, appID string, generation int64, status string, finishedAt time.Time) (bool, error) {
	ended, ok := preDeployEndedStatus(status)
	if !ok {
		return false, fmt.Errorf("settle canceled pre-deploy: %q is not a verdict", status)
	}
	var settled int
	err := s.Pool.QueryRow(ctx,
		`WITH settled AS (
		     UPDATE deploys
		     SET pre_deploy_status = $3,
		         updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
		     WHERE app_id = $1 AND generation = $2 AND status = $4 AND pre_deploy_status = $5
		     RETURNING id
		 ), ended AS (
		     INSERT INTO service_event_facts (source_key, app_id, fact_type, at, deploy_id, status)
		     SELECT 'deploy:' || id || ':pre_deploy_ended', $1, $6, $7, id, $8 FROM settled
		     ON CONFLICT (source_key) DO NOTHING
		 )
		 SELECT count(*) FROM settled`,
		appID, generation, status, DeployCanceled, PreDeployCanceled, EventFactPreDeployEnded, finishedAt, ended).Scan(&settled)
	if err != nil {
		return false, err
	}
	return settled > 0, nil
}

// classify maps Postgres errors to the shared taxonomy: unique violations are
// conflicts, FK violations mean the referenced parent doesn't exist, and
// check violations are caller errors. (Ids are plain text, so a malformed id
// simply matches no rows — ErrNoRows covers it.)
func classify(entity string, err error) error {
	if code := sqlState(err); code == "22021" { // invalid byte sequence: the value was refused, not stored
		return fmt.Errorf("%s: %w: not valid text", entity, ErrInvalid)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", entity, ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%s: %w", entity, ErrConflict)
		case "23503": // foreign_key_violation — referenced tenant/app is gone
			return fmt.Errorf("%s reference: %w", entity, ErrNotFound)
		case "23514": // check_violation
			return fmt.Errorf("%s: %w: %s", entity, ErrInvalid, pgErr.ConstraintName)
		}
	}
	return err
}

// textBindable reports whether s can be bound as a PostgreSQL text parameter:
// text holds neither NUL nor invalid UTF-8, and binding either raises a data
// exception (SQLSTATE 22021) rather than matching no row. A by-id read of such
// an id is a plain not-found (w4/482). The predicate is core.ValidText, the one
// definition every store and API boundary shares.
func textBindable(s string) bool {
	return core.ValidText(s)
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

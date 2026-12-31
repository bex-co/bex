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

// blueprint.go: Git-connected Blueprints (w2/m62, extends w2/m15 + w2/m41).
// Full surface: validate · create · list · get · sync (recorded) · list-syncs ·
// update · disconnect. Auto-sync on push is in webhook.go.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// BlueprintStore is the persistence interface blueprints need.
// *store.PGStore satisfies it structurally.
type BlueprintStore interface {
	UpsertBlueprint(ctx context.Context, b store.Blueprint) (store.Blueprint, error)
	GetBlueprint(ctx context.Context, id, tenantID string) (store.Blueprint, error)
	// BlueprintNameTaken reports whether another live, approved Blueprint in
	// the workspace has name, ignoring case; every create and a rename ask
	// it (w8/250).
	BlueprintNameTaken(ctx context.Context, tenantID, name, exceptID string) (bool, error)
	// BlueprintWorkspace resolves the workspace owning a live Blueprint id —
	// routing only; the caller authorizes against it (w4/m169).
	BlueprintWorkspace(ctx context.Context, id string) (string, error)
	// BlueprintCreateRetry returns the Blueprint a one-step create of this
	// file and mode would retry — a live one no sync has brought in sync — or
	// store.ErrNotFound when the create is a new Blueprint (w8/m153).
	BlueprintCreateRetry(ctx context.Context, tenantID, repo, branch, path, mode string) (store.Blueprint, error)
	// ListAutoSyncBlueprints returns auto-sync-enabled, non-disconnected
	// Blueprints on branch (w8/m38). tenantScope "" = all workspaces;
	// otherwise confine to that installation-bound workspace. Repo URL
	// matching is the caller's responsibility (repoURLsMatch).
	ListAutoSyncBlueprints(ctx context.Context, branch, tenantScope string) ([]store.Blueprint, error)
	ListBlueprints(ctx context.Context, tenantID string) ([]store.Blueprint, error)
	// EnqueueBlueprintAutoSyncIntent persists accepted automatic work before
	// webhook acknowledgment (w8/m38). inserted=false on duplicate delivery.
	EnqueueBlueprintAutoSyncIntent(ctx context.Context, intent store.BlueprintAutoSyncIntent) (inserted bool, err error)
	// ClaimBlueprintAutoSyncIntents leases a bounded pending batch for the
	// durable auto-sync worker (w8/m38).
	ClaimBlueprintAutoSyncIntents(ctx context.Context, limit int, lease time.Duration) ([]store.BlueprintAutoSyncIntent, error)
	CompleteBlueprintAutoSyncIntent(ctx context.Context, id string, claimGeneration int64, reason string) error
	FailBlueprintAutoSyncIntent(ctx context.Context, id string, claimGeneration int64, errMsg string) error
	AssertBlueprintAutoSyncIntent(ctx context.Context, id string, claimGeneration int64) error
	// BeginBlueprintAutoSyncAttempt and EndBlueprintAutoSyncAttempt bracket an
	// attempt that leaves its intent claimed: the store fails an intent whose
	// attempts keep stopping with their process.
	BeginBlueprintAutoSyncAttempt(ctx context.Context, id string, claimGeneration int64) error
	EndBlueprintAutoSyncAttempt(ctx context.Context, id string, claimGeneration int64) error
	AdmitBlueprintAutoSyncRun(ctx context.Context, intent store.BlueprintAutoSyncIntent, source store.Blueprint, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error)
	UpdateBlueprint(ctx context.Context, id, tenantID string, name *string, autoSync *bool, path, branch *string, status *string, lastSyncAt *time.Time) (store.Blueprint, error)
	DisconnectBlueprint(ctx context.Context, id, tenantID string) error
	InsertBlueprintSync(ctx context.Context, run store.BlueprintSync) (store.BlueprintSync, error)
	UpdateBlueprintSync(ctx context.Context, id, state string, completedAt *time.Time, errMsg *string) (store.BlueprintSync, error)
	ListBlueprintSyncs(ctx context.Context, blueprintID, cursor string, limit int) ([]store.BlueprintSync, error)
	// AdmitBlueprintSyncRun atomically claims the active apply for an existing
	// Blueprint and records its running run (w8/m37 t002). Zero claimed rows
	// (disconnected between lookup and admission, or a lost admission race)
	// report store.ErrBlueprintSyncBusy.
	AdmitBlueprintSyncRun(ctx context.Context, blueprintID, tenantID string, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error)
	// AdmitBlueprintCreate atomically records an explicit one-step create and
	// claims its initial sync (w8/m37 t001). It inserts a new Blueprint, or,
	// when retryOf names BlueprintCreateRetry's answer, continues on that row
	// under a bumped generation (w8/m153). store.ErrBlueprintSyncBusy reports
	// a create of the same file already applying, or a retry target that
	// changed since the caller looked.
	AdmitBlueprintCreate(ctx context.Context, b store.Blueprint, run store.BlueprintSync, retryOf string) (store.Blueprint, store.BlueprintSync, error)
	// SetBlueprintSyncNote annotates an already-admitted run (w4/120).
	SetBlueprintSyncNote(ctx context.Context, runID, note string) error
	// StageBlueprintManifest stores the admitted sync's preflighted manifest,
	// fencing on the admitted generation (w8/m37 t002/t005).
	StageBlueprintManifest(ctx context.Context, id, tenantID string, generation int64, runID, manifest string) (store.Blueprint, error)
	// AssertBlueprintExecution confirms the admitted (generation, runID) still
	// owns the claim before a resource-mutation family (w8/m39).
	AssertBlueprintExecution(ctx context.Context, id, tenantID string, generation int64, runID string) error
	// CompleteBlueprintSync commits a run's terminal state together with the
	// status projected from the current row (w8/m37 t002/t005). A stale
	// completion reports store.ErrBlueprintSyncBusy without overwriting.
	CompleteBlueprintSync(ctx context.Context, id, tenantID, runID string, generation int64, state string, completedAt time.Time, errMsg *string) (store.Blueprint, error)
	// FailAdmittedSync settles an admitted run in error without projecting
	// Blueprint status: preflight/stage failures leave current settings and
	// status untouched while releasing the claim (w8/m37 t005).
	FailAdmittedSync(ctx context.Context, id, tenantID, runID string, generation int64, completedAt time.Time, errMsg *string, failureReason string) error
	// ListAbandonedBlueprintSyncs returns stale running runs for the recovery
	// sweep, oldest first, bounded per tick (w8/m37 t004).
	ListAbandonedBlueprintSyncs(ctx context.Context, before time.Time, limit int) ([]store.AbandonedBlueprintSync, error)
	// AbandonBlueprintSync settles one stale running run as interrupted,
	// flipping its Blueprint to error and bumping generation only while the
	// abandoned generation still owns it (w8/m37 t004 + w8/m39). False means
	// another writer settled first.
	AbandonBlueprintSync(ctx context.Context, runID string, now time.Time, reason string) (bool, error)
	// DeleteExpiredBlueprintPlans deletes planned syncs left unapproved for
	// store.BlueprintPlanApprovalWindow, oldest first, bounded per tick, as
	// Render deletes them (w32/075).
	DeleteExpiredBlueprintPlans(ctx context.Context, now time.Time, limit int) (int, error)
	// ClaimBlueprintResource takes (or keeps) the durable workspace claim for
	// one resource name (w8/m40). expectedOwner "" adopts only when absent or
	// already ours; non-empty transfers only while that owner still holds it.
	ClaimBlueprintResource(ctx context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID, expectedOwner string) error
	// ReleaseBlueprintResourceClaims drops every durable claim for a
	// disconnected Blueprint (w8/m40), its env group claims included.
	ReleaseBlueprintResourceClaims(ctx context.Context, tenantID, blueprintID string) error
	// BlueprintEnvGroupClaims maps each env group blueprintID's syncs applied,
	// by the name its file declares it as, to the group's id (w8/382).
	BlueprintEnvGroupClaims(ctx context.Context, tenantID, blueprintID string) (map[string]string, error)
	// RecordBlueprintEnvGroupClaims makes groups (declared name → id) the
	// whole of blueprintID's env group claims (w8/382). Not exclusive: two
	// Blueprints may claim one group.
	RecordBlueprintEnvGroupClaims(ctx context.Context, tenantID, blueprintID string, groups map[string]string) error
	// RecordBlueprintResourceID records the id of the Postgres or Key Value
	// blueprintID's claim on (kind, name) holds, while it holds it, so a sync
	// follows the datastore through a rename outside the file (w33/m959).
	RecordBlueprintResourceID(ctx context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID, resourceID string) error
	// OpenDatabaseGitHubDeployment opens the GitHub deployment of a database a
	// sync created (w8-routine/602, openDatabaseDeployment).
	OpenDatabaseGitHubDeployment(ctx context.Context, row store.GitHubDeployment, now time.Time) error
	// ListBlueprintResourceClaims lists durable claims owned by blueprintID —
	// also what a sync diffs against the manifest's declarations (w4/m125).
	ListBlueprintResourceClaims(ctx context.Context, tenantID, blueprintID string) ([]store.BlueprintResourceClaim, error)
	// GetBlueprintResourceOwner returns the owning blueprint id, or "" if none.
	GetBlueprintResourceOwner(ctx context.Context, tenantID string, kind store.BlueprintClaimKind, name string) (string, error)
	// BlueprintResourceOwners maps every claimed resource in the workspace to
	// its owning blueprint id (w5/114).
	BlueprintResourceOwners(ctx context.Context, tenantID string) (map[store.BlueprintResourceKey]string, error)
	// ReleaseBlueprintResourceClaim drops one claim, and only while this
	// blueprint still holds it (w4/m125).
	ReleaseBlueprintResourceClaim(ctx context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID string) error
}

// errBlueprintSyncBusy is the one documented 409 for every lifecycle fencing
// outcome (admission contention, fenced stage/completion/assert, disconnect-
// busy): one coded error through REST, GraphQL, MCP, and the dashboard
// (w8/m37 t002 + w8/m39).
func errBlueprintSyncBusy(msg string) error {
	return core.NewConflictError("BLUEPRINT_SYNC_BUSY", msg, nil)
}

// errBlueprintSourceChanged is the documented 409 when a manual sync's
// reviewed-source precondition no longer matches the Blueprint's configured
// repo/path (w8/m41). Callers must refresh the preview and confirm again —
// the apply never silently follows a moved branch tip.
func errBlueprintSourceChanged(msg string, params map[string]any) error {
	return core.NewConflictError("BLUEPRINT_SOURCE_CHANGED", msg, params)
}

// ReviewedBlueprintSource is the optional manual-sync precondition (w8/m41):
// when set, sync fetches that immutable commit and refuses repo/path drift
// instead of re-resolving the branch HEAD. Omit (nil / empty CommitID) to
// keep today's HEAD-resolve semantics — auto-sync and older clients.
type ReviewedBlueprintSource struct {
	Repo     string // optional; CanonicalRepo-must-match the Blueprint row
	Path     string // required with CommitID; must match the configured path
	CommitID string // immutable SHA from preview.commitId
	// PlannedRunID, Branch and EnvVarValues are set only by approving a
	// planned sync (w2/m256): admission turns the planned row into the run,
	// the plan's own path and branch are its source whatever an update saved
	// since (w32/074; an empty Branch is a plan recorded before migration 0321,
	// applied with the Blueprint's), and the manual env var values approval
	// supplied are seeded once by the apply.
	PlannedRunID   string
	Branch         string
	EnvVarValues   map[string]string
	plannedActions []BlueprintPlanAction
}

// sentBlueprintSync is a sync's optional arguments as a REST, GraphQL or MCP
// caller sent them: nil is one left out, which a blank one is not.
type sentBlueprintSync struct {
	BexYAML, CommitID, Path, Repo *string
	Confirm                       string
}

// syncBlueprintAsSent is SyncBlueprint for the adapters. A blank file or pin is
// what a caller whose variable is empty sends: read as left out, it would apply
// the branch's newest commit, which nobody reviewed, so it is refused
// (w34-routine/572).
func (s *Service) syncBlueprintAsSent(ctx context.Context, bpID, ownerID string, in sentBlueprintSync) (SyncBlueprintResult, error) {
	if err := s.refuseOnceAuthorized(ctx, "apps.SyncBlueprint", bpID, ownerID, cmp.Or(
		core.BlankArgument(in.CommitID, "commitId must name the commit that was reviewed; leave it out to sync the branch's newest commit"),
		core.BlankArgument(in.Path, "path must name the Blueprint file that was reviewed at commitId; leave both out to sync the branch's newest commit"),
		core.BlankArgument(in.Repo, "repo must name the repository that was reviewed; leave it out to sync from the Blueprint's own"),
		core.BlankArgument(in.BexYAML, "bexYaml must hold the Blueprint file to apply; leave it out to sync the Blueprint's own source"),
	)); err != nil {
		return SyncBlueprintResult{}, err
	}
	return s.SyncBlueprint(ctx, bpID, ownerID, derefString(in.BexYAML), in.Confirm,
		&ReviewedBlueprintSource{Repo: derefString(in.Repo), Path: derefString(in.Path), CommitID: derefString(in.CommitID)})
}

// refuseOnceAuthorized answers refusal, if any, to a caller who may run the
// write verb on Blueprint bpID; any other caller reads the access refusal. The
// refused call wrote nothing, so it records no allowed row.
func (s *Service) refuseOnceAuthorized(ctx context.Context, verb, bpID, ownerID string, refusal error) error {
	if refusal == nil {
		return nil
	}
	if _, _, err := s.blueprintScopeAs(core.WithDeferredAllowedWriteAudit(ctx), verb, core.RelCanCreate, bpID, ownerID); err != nil {
		return err
	}
	return refusal
}

// matchReviewedBlueprintSource rejects incomplete pins and settings that
// drifted between preview and confirm. It does not fetch Git.
func matchReviewedBlueprintSource(b store.Blueprint, reviewed *ReviewedBlueprintSource) error {
	if reviewed == nil || reviewed.CommitID == "" {
		return fmt.Errorf("%w: reviewed commitId is required", core.ErrBadRequest)
	}
	if !core.ValidCommitSHA(reviewed.CommitID) {
		return fmt.Errorf("%w: reviewed commitId must be a full git object id", core.ErrBadRequest)
	}
	if reviewed.Path == "" {
		return fmt.Errorf("%w: reviewed path is required with commitId", core.ErrBadRequest)
	}
	cleanConfigured, err := approvedBlueprintPath(b.Path)
	if err != nil {
		return err
	}
	cleanReviewed, err := approvedBlueprintPath(reviewed.Path)
	if err != nil {
		return fmt.Errorf("%w: reviewed path must be a clean repository-relative .yaml/.yml path", core.ErrBadRequest)
	}
	if cleanReviewed != cleanConfigured {
		return errBlueprintSourceChanged(
			"blueprint path no longer matches the reviewed source; refresh the preview and confirm again",
			map[string]any{
				"expectedPath":   cleanConfigured,
				"reviewedPath":   cleanReviewed,
				"expectedCommit": reviewed.CommitID,
			})
	}
	if reviewed.Repo != "" && core.CanonicalRepo(reviewed.Repo) != core.CanonicalRepo(b.Repo) {
		return errBlueprintSourceChanged(
			"blueprint repository no longer matches the reviewed source; refresh the preview and confirm again",
			map[string]any{
				"expectedRepo":   store.RedactRepoURL(b.Repo),
				"reviewedRepo":   store.RedactRepoURL(reviewed.Repo),
				"expectedCommit": reviewed.CommitID,
			})
	}
	return nil
}

// errBlueprintExecutionLost is the busy conflict for a mid-apply assert that
// lost authority — actionable: start an explicit new sync; partial work is
// never replayed automatically.
func errBlueprintExecutionLost() error {
	return errBlueprintSyncBusy("this sync no longer owns blueprint execution (superseded, interrupted, or disconnected); start a new sync — partial work is never replayed automatically")
}

// isBlueprintBusy reports a lost (or never held) execution claim from the store.
func isBlueprintBusy(err error) bool {
	return errors.Is(err, store.ErrBlueprintSyncBusy)
}

// requireBlueprintExecution asserts the DeployRequest's admitted claim still
// holds before a mutation family. Non-blueprint / unguarded deploys (empty id
// or zero generation) are no-ops.
func (s *Service) requireBlueprintExecution(ctx context.Context, req DeployRequest) error {
	if req.BlueprintID == "" || req.BlueprintGeneration == 0 || req.BlueprintRunID == "" || s.Blueprints == nil {
		return nil
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok {
		tenantID = s.resolveTenantID(ctx)
	}
	if tenantID == "" {
		return nil
	}
	if err := s.Blueprints.AssertBlueprintExecution(ctx, req.BlueprintID, tenantID, req.BlueprintGeneration, req.BlueprintRunID); err != nil {
		if isBlueprintBusy(err) {
			return errBlueprintExecutionLost()
		}
		return err
	}
	return nil
}

// BlueprintFetcher fetches a blueprint file from its Git repository. The
// github.Service.BlueprintFileFetcher() adapter satisfies it. nil on
// apps.Service (s.GitFetcher) ⇒ create/sync cannot pull-from-repo.
//
// The revision contract (w8/m36 t002): resolve the branch to one immutable
// commit first, then read every manifest byte at that commit — a branch that
// advances mid-sync cannot mix revisions into one apply.
type BlueprintFetcher interface {
	// ResolveBlueprintCommit pins branch to its immutable HEAD commit.
	// Lookup failure or an empty/malformed commit ID is an actionable error,
	// never fabricated provenance.
	ResolveBlueprintCommit(ctx context.Context, workspaceID, repoURL, branch string) (commitSHA string, err error)
	// FetchBlueprintFileAtCommit reads filePath at an already-resolved commit.
	FetchBlueprintFileAtCommit(ctx context.Context, workspaceID, repoURL, commitSHA, filePath string) (contents string, err error)
}

// ErrBlueprintsUnavailable is returned when the control-plane store is not wired.
var ErrBlueprintsUnavailable = core.Unavailable("blueprints store not configured (BEX_CP_DB_URI required)")

// ErrBlueprintFetchUnavailable is returned when no GitFetcher is configured.
var ErrBlueprintFetchUnavailable = core.Unavailable("blueprint file fetch unavailable (GitHub App not configured)")

// ErrBlueprintSyncWorkspaceUnresolved is returned when a sync cannot name the
// workspace it acts in (w1/m69). Fail closed: an identity-less apply would
// create unlabeled CRs in the shared namespace, invisible to workspace
// lists/purge/quota/billing — the round-15 scan's tenant-attribution break.
var ErrBlueprintSyncWorkspaceUnresolved = core.Unavailable("blueprint sync cannot resolve its acting workspace; refusing to apply")

// ErrBlueprintFilenameAmbiguous is returned only for implicit discovery when a
// repository contains both the canonical and legacy filename. Requiring a path
// avoids choosing a manifest based on a filename accident.
var ErrBlueprintFilenameAmbiguous = errors.New("both render.yaml and legacy bex.yml exist; specify the Blueprint path explicitly")

// CanonicalBlueprintFilename is the public discovery default. LegacyBexYAML is
// retained only as an identical-grammar discovery fallback and for existing
// explicit records; it is never a second dialect.
const (
	CanonicalBlueprintFilename = "render.yaml"
	LegacyBlueprintFilename    = "bex.yml"
)

// discoverBlueprintFile implements ADR049's filename rule. An explicit path is
// fetched as-is. For an implicit request, render.yaml wins only when the
// legacy alias is absent; legacy alone remains compatible; both are an error.
//
// Every probe reads at one resolved commit (w8/m36 t002): the branch is pinned
// once up front, so canonical/legacy discovery examines a consistent revision
// instead of two independently moving branch tips.
func discoverBlueprintFile(ctx context.Context, fetcher BlueprintFetcher, workspaceID, repo, branch, explicitPath string) (contents, commitSHA, filePath string, err error) {
	commitSHA, err = fetcher.ResolveBlueprintCommit(ctx, workspaceID, repo, branch)
	if err != nil {
		return "", "", "", err
	}
	contents, filePath, err = discoverBlueprintFileAtCommit(ctx, fetcher, workspaceID, repo, commitSHA, explicitPath)
	if err != nil {
		return "", "", "", err
	}
	return contents, commitSHA, filePath, nil
}

// discoverBlueprintFileAtCommit applies ADR049's filename rule at an already
// pinned Git commit SHA without resolving a branch tip (w3/m719).
func discoverBlueprintFileAtCommit(ctx context.Context, fetcher BlueprintFetcher, workspaceID, repo, commitSHA, explicitPath string) (contents, filePath string, err error) {
	if explicitPath != "" {
		explicitPath, err = approvedBlueprintPath(explicitPath)
		if err != nil {
			return "", "", err
		}
		contents, err = fetcher.FetchBlueprintFileAtCommit(ctx, workspaceID, repo, commitSHA, explicitPath)
		return contents, explicitPath, err
	}
	canonicalContents, canonicalErr := fetcher.FetchBlueprintFileAtCommit(ctx, workspaceID, repo, commitSHA, CanonicalBlueprintFilename)
	legacyContents, legacyErr := fetcher.FetchBlueprintFileAtCommit(ctx, workspaceID, repo, commitSHA, LegacyBlueprintFilename)
	switch {
	case canonicalErr == nil && legacyErr == nil:
		return "", "", ErrBlueprintFilenameAmbiguous
	case canonicalErr == nil:
		return canonicalContents, CanonicalBlueprintFilename, nil
	case legacyErr == nil:
		return legacyContents, LegacyBlueprintFilename, nil
	default:
		return "", "", canonicalErr
	}
}

// classifyBlueprintFetchError turns a Blueprint fetch failure into a coded
// reason plus a sentence an author can act on.
//
// This is the whole point of w2/m97: every failure used to arrive as the raw
// internal error, so "you pushed to a branch that does not exist" and "your
// GitHub app was uninstalled" both read as `github: unexpected status 404`, and
// a missing file quoted the pinned commit SHA at the user. Nothing this
// function returns contains upstream vocabulary or a SHA — the message is built
// here, never from err.Error(). Nor does it repeat the caller's branch, path
// or commit, any of which may be a secret pasted into the wrong field
// (ADR006, w22/m1215); the reason code says which one is wrong.
func classifyBlueprintFetchError(err error, repo string) (BlueprintPreviewReason, string) {
	return classifyBlueprintFetchErrorAt(err, repo, onTheBranch)
}

// The revision a Blueprint file was read at, as a fetch refusal names it: a
// branch tip, or a commit the caller pinned (w34-routine/279).
const (
	onTheBranch    = "on the branch"
	atPinnedCommit = "at the pinned commit"
)

// classifyBlueprintFetchErrorAt is classifyBlueprintFetchError with the
// revision the file was read at, onTheBranch or atPinnedCommit.
func classifyBlueprintFetchErrorAt(err error, repo, revision string) (BlueprintPreviewReason, string) {
	switch {
	case errors.Is(err, ErrBlueprintFilenameAmbiguous):
		return BlueprintFetchAmbiguousFilename, fmt.Sprintf(
			"This repository has both %s and %s %s. Remove one, or name the file explicitly.",
			CanonicalBlueprintFilename, LegacyBlueprintFilename, revision)
	case errors.Is(err, github.ErrBranchNotFound):
		return BlueprintFetchBranchNotFound, "The branch does not exist in this repository."
	case errors.Is(err, github.ErrRepoNotFoundOrNoAccess):
		return BlueprintFetchRepoNotFound, blueprintWordingFor(repo).repoNotFound
	case errors.Is(err, github.ErrFileTooLarge):
		return BlueprintFetchFileTooLarge,
			"The Blueprint file is larger than the 1 MiB Blueprint size limit. Shrink it below the limit and try again."
	}
	// A repository on a host bex reads no Blueprint from (w8/344): its
	// message states the rule and names no host the caller chose (w22/121).
	var coded *core.CodedError
	if errors.As(err, &coded) && coded.Code == github.CodeBlueprintHostUnsupported {
		return BlueprintFetchRepoNotFound, coded.Error()
	}
	// A URL that names no owner/repo is about the repository, not the path,
	// and is refused as a host bex reads nothing from is (w34-routine/484).
	if errors.Is(err, github.ErrNotOwnerRepoURL) {
		return BlueprintFetchRepoNotFound, strings.TrimPrefix(github.ErrNotOwnerRepoURL.Error(), "bad request: ")
	}
	// What ErrBadRequest is left is approvedBlueprintPath's, about the
	// caller's path, not the repository.
	if errors.Is(err, core.ErrBadRequest) {
		message := err.Error()
		if after, ok := strings.CutPrefix(message, "bad request: "); ok {
			message = after
		}
		return BlueprintFetchInvalidPath, message
	}
	var apiErr *github.APIError
	if errors.As(err, &apiErr) {
		if apiErr.RateLimited {
			return BlueprintFetchRateLimited, blueprintWordingFor(repo).rateLimited
		}
		switch apiErr.Status {
		case http.StatusNotFound:
			// A branch read resolved its commit first (a branch/repo 404 is
			// caught above), so the only remaining 404 is the file itself. A
			// pinned read has resolved nothing: its caller rules the
			// repository out (pinnedBlueprintFetchError).
			return BlueprintFetchFileNotFound, "The Blueprint file was not found " + revision + "."
		case http.StatusUnauthorized, http.StatusForbidden:
			return BlueprintFetchAccessDenied, blueprintWordingFor(repo).accessDenied
		case http.StatusTooManyRequests:
			return BlueprintFetchRateLimited, blueprintWordingFor(repo).rateLimited
		}
	}
	return BlueprintFetchUnavailable, blueprintWordingFor(repo).unreachable
}

// blueprintWording is how a failed Blueprint read names where the repository
// lives, per reason. GitHub's names bex's GitHub app, which reads it. A
// gitlab.com or bitbucket.org repository is read anonymously from its own
// host (w8/344), so its sentences name that host and no app (w8/346).
type blueprintWording struct {
	repoNotFound, accessDenied, rateLimited, unreachable string
}

func blueprintWordingFor(repo string) blueprintWording {
	host := github.BlueprintHost(repo)
	if host == "" {
		return blueprintWording{
			repoNotFound: "Repository not found, or bex's GitHub app cannot access it.",
			accessDenied: "bex's GitHub app is not authorized to read this repository. Re-check the installation and its repository access.",
			rateLimited:  "GitHub is rate-limiting bex right now. Try again in a few minutes.",
			unreachable:  "Could not reach GitHub to read the Blueprint file. Try again in a few minutes.",
		}
	}
	return blueprintWording{
		repoNotFound: fmt.Sprintf("Repository not found on %s, or it is not public. bex reads a Blueprint there from a public repository.", host),
		accessDenied: fmt.Sprintf("%s did not let bex read this repository. bex reads a Blueprint there from a public repository.", host),
		rateLimited:  fmt.Sprintf("%s is rate-limiting bex right now. Try again in a few minutes.", host),
		unreachable:  fmt.Sprintf("Could not reach %s to read the Blueprint file. Try again in a few minutes.", host),
	}
}

// blueprintFetchFailure is a refused Blueprint read as a sync run records it
// (w2/m97 t003) in `blueprint_syncs.error_message`, which REST, GraphQL, MCP
// and the Blueprint detail page all surface — so the raw `github:` text and the
// pinned SHA were leaking there too, not just into the preview.
//
// The message is `"<reason>: <sentence>"`. The leading token is a stable,
// machine-keyable code so a client does not parse prose, and it needs no new
// column or migration: the existing error_message carries it. Split on the
// first ": " to read the code. The sentence is the public refusal a create
// answers, so sync history keeps it (publicSyncError).
func blueprintFetchFailure(refusal *core.CodedError) error {
	return fmt.Errorf("%s: %w", refusal.Code, refusal)
}

// blueprintCreateFetchError is classifyBlueprintFetchError for the create
// path's HTTP answer (w8/134). blueprintFetchFailure's plain error is right for
// sync history but carried no status, so a create answered every fetch failure
// as a bare 500 and threw the classified sentence away. The caller's repo,
// branch, path or GitHub access is a 400; GitHub being rate-limited or
// unreachable a 503. The reason is the error code, the same token the preview
// and sync history carry.
func blueprintCreateFetchError(err error, repo string) *core.CodedError {
	return blueprintFetchErrorAt(err, repo, onTheBranch)
}

// blueprintFetchErrorAt is blueprintCreateFetchError with the revision the file
// was read at, onTheBranch or atPinnedCommit.
func blueprintFetchErrorAt(err error, repo, revision string) *core.CodedError {
	reason, message := classifyBlueprintFetchErrorAt(err, repo, revision)
	var params map[string]any
	var apiErr *github.APIError
	if reason == BlueprintFetchRateLimited && errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
		params = map[string]any{"retryAfterSeconds": apiErr.RetryAfter}
	}
	return blueprintFetchRefusal(reason, message, params)
}

// pinnedBlueprintFetchError is blueprintFetchErrorAt for a file read at a
// pinned commit before anything else read the repository. GitHub answers one
// 404 for a missing file and for a repository it does not show, so a missing
// file is the repository's refusal when bex cannot see the repository.
func (s *Service) pinnedBlueprintFetchError(ctx context.Context, tenantID, repo string, err error) *core.CodedError {
	refusal := blueprintFetchErrorAt(err, repo, atPinnedCommit)
	if refusal.Code != string(BlueprintFetchFileNotFound) {
		return refusal
	}
	_, lookupErr := s.blueprintBranch(ctx, tenantID, repo, "")
	if repoRefusal, ok := blueprintBranchCodedError(lookupErr, repo); ok {
		return repoRefusal
	}
	return refusal
}

// blueprintFetchRefusal is a classified Blueprint read failure as a create
// answers it, coded with its reason.
func blueprintFetchRefusal(reason BlueprintPreviewReason, message string, params map[string]any) *core.CodedError {
	// The 503 set is RetryableBlueprintFetch's, by name: a new retryable
	// reason must stay a 503 here without a second edit.
	if RetryableBlueprintFetch(reason) {
		return core.NewUnavailableError(string(reason), message, params)
	}
	return core.NewBadRequestError(string(reason), message, params)
}

// approvedBlueprintPath keeps Blueprint discovery from becoming an arbitrary
// private-repository file reader. Since Render's 2026-02-09 custom Blueprint
// paths (w8/m19 t006), an explicit path may use any YAML filename in any
// subdirectory — the containment checks (clean, relative, no escapes) and the
// yaml/yml extension are what bound the readable surface; implicit discovery
// still looks only for render.yaml / the legacy bex.yml alias.
func approvedBlueprintPath(filePath string) (string, error) {
	filePath = strings.TrimSpace(filePath)
	clean := path.Clean(filePath)
	if !isContainedRepositoryPath(filePath, clean) {
		return "", fmt.Errorf("%w: Blueprint path must be a clean repository-relative path", core.ErrBadRequest)
	}
	switch path.Ext(clean) {
	case ".yaml", ".yml":
		return clean, nil
	default:
		return "", fmt.Errorf("%w: Blueprint path must be a .yaml or .yml file", core.ErrBadRequest)
	}
}

// isContainedRepositoryPath reports whether filePath is already its own clean
// form and stays inside the repository: non-empty, relative, and free of ".."
// and backslash segments. clean is path.Clean(filePath).
func isContainedRepositoryPath(filePath, clean string) bool {
	return filePath != "" && clean != "." && clean == filePath &&
		!path.IsAbs(clean) && clean != ".." && !strings.HasPrefix(clean, "../") &&
		!strings.Contains(clean, `\`)
}

// BlueprintView is the API shape for a blueprint — all three surfaces return this.
type BlueprintView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// OwnerID is the Blueprint's workspace, required on Render's blueprint
	// objects since the 2026-11 contract (w2/065).
	OwnerID   string              `json:"ownerId"`
	Repo      string              `json:"repo"`
	Branch    string              `json:"branch"`
	Path      string              `json:"path"`
	AutoSync  bool                `json:"autoSync"`
	Manifest  string              `json:"manifest"`
	Status    string              `json:"status"`
	LastSync  *string             `json:"lastSync,omitempty"`
	Resources []BlueprintResource `json:"resources,omitempty"`
	CreatedAt time.Time           `json:"createdAt"`
	UpdatedAt time.Time           `json:"updatedAt"`
	// ResourceSuffix is the suffix a create_new Blueprint appends to its
	// resources' names, empty for one that manages the names its file gives.
	// It tells apart several Blueprints made from one file (w8/m153). GraphQL
	// only: Render's blueprint object has no such field.
	ResourceSuffix string `json:"-"`
}

// BlueprintResource is one managed resource returned on by-id reads.
type BlueprintResource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// BlueprintSyncView is the API shape for a sync run. ID is the exe- public
// alias of the stored bsr- key (w2/m288).
type BlueprintSyncView struct {
	ID           string  `json:"id"`
	CommitID     string  `json:"commitId,omitempty"`
	State        string  `json:"state"`
	StartedAt    string  `json:"startedAt"`
	CompletedAt  *string `json:"completedAt,omitempty"`
	ErrorMessage *string `json:"errorMessage,omitempty"`
	// Note says what the run did when its state cannot: today, the resources
	// a sync detached from the Blueprint. Absent when there is nothing to
	// report.
	Note string `json:"note,omitempty"`
	// CommitMessage is the commit's message for bex's GraphQL, which the sync
	// card shows (w3/m678). REST and MCP keep Render's shape without it.
	CommitMessage string `json:"-"`
	// FailureReason is the machine-readable BlueprintPreviewReason code when
	// the sync failed reading its repository (w3/143); "" for every other
	// sync. GraphQL only: Render's REST sync object has no such field.
	FailureReason string `json:"-"`
}

// BlueprintValidationError is Render's validation-error shape.
type BlueprintValidationError struct {
	Code   string  `json:"code,omitempty"`
	Error  string  `json:"error"`
	Line   *int    `json:"line,omitempty"`
	Column *int    `json:"column,omitempty"`
	Path   *string `json:"path,omitempty"`
	// conflict is the ownership conflict this entry reports, if it reports
	// one. Error words it for a surface that takes `confirm`; a planned sync,
	// which has none, words it again from this (w8/251).
	conflict *blueprintOwnershipConflict
}

// BlueprintValidationPlan is structural when current state is unavailable,
// otherwise it reports create/update/noop actions and, with an explicit
// blueprint scope, detach actions for claims the new manifest drops.
type BlueprintValidationPlan struct {
	Mode                  string                `json:"mode"`
	Services              []string              `json:"services,omitempty"`
	Databases             []string              `json:"databases,omitempty"`
	KeyValue              []string              `json:"keyValue,omitempty"`
	EnvGroups             []string              `json:"envGroups,omitempty"`
	SyncFalseVars         []string              `json:"syncFalseVars,omitempty"`
	RequiredManualEnvVars []ManualEnvVar        `json:"requiredManualEnvVars,omitempty"`
	TotalActions          int                   `json:"totalActions"`
	Actions               []BlueprintPlanAction `json:"actions,omitempty"`
	// Regions are the Render regions the file's resources name
	// (blueprintFileRegions). GraphQL only: Render's validate answers none.
	Regions []string `json:"-"`
}

// BlueprintValidation is the result of a dry-run validate.
type BlueprintValidation struct {
	Valid  bool                       `json:"valid"`
	Errors []BlueprintValidationError `json:"errors,omitempty"`
	Plan   *BlueprintValidationPlan   `json:"plan,omitempty"`
	// EstimatedPricing is the always-on monthly cost projection for the
	// declared resources, on bex's price sheet (internal/pricing). Present
	// only when the manifest is valid; an all-free stack carries empty lines
	// and a "0.00" total (the dashboard hides the panel).
	EstimatedPricing *pricing.MonthlyEstimate `json:"estimatedPricing,omitempty"`
	// warnings are located entries a valid manifest earns, which a plan and a
	// preview report as Render's warning notices; Render's validate has none.
	warnings []BlueprintValidationError
}

// SyncBlueprintResult is what a sync applied. REST and MCP answer it as
// renderBlueprintSync, whose services are Render's service object.
type SyncBlueprintResult struct {
	Blueprint         BlueprintView
	Stack             StackResult
	DetachedResources []BlueprintResource
}

// BlueprintPreview is the pre-create dry-run result: the manifest fetched from
// Git plus its validation. A fetch failure (file missing, bad branch) is
// reported in Error with Found=false rather than as a verb error, so the
// dashboard can render Render's "Blueprint file not found on branch" + Retry
// state instead of a toast.
type BlueprintPreview struct {
	Found bool `json:"found"`
	// Branch is the branch previewed: the one asked for, or when none was, the
	// existing Blueprint's own (w34-routine/279), else the repository's default
	// branch (w4/532). Empty when commitId is set and no default is known.
	Branch   string `json:"branch,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	CommitID string `json:"commitId,omitempty"`
	Warning  string `json:"warning,omitempty"`
	// Error is a human-readable sentence for API clients. It never carries
	// upstream error text (`github:`, `unexpected status NNN`) or a commit SHA
	// the caller did not name — see classifyBlueprintFetchError.
	Error string `json:"error,omitempty"`
	// Reason is the machine-readable cause, so a client (and the dashboard)
	// picks its own copy instead of parsing prose. Empty on success.
	Reason     BlueprintPreviewReason `json:"reason,omitempty"`
	Validation *BlueprintValidation   `json:"validation,omitempty"`
	// Notices are the warnings a plan of the file would carry
	// (BlueprintPlanResult.Notices).
	Notices []BlueprintNotice `json:"notices,omitempty"`
	// ExistingResources is the mode the file was reviewed in (adopt or
	// create_new) and ResourceSuffix the suffix a create_new review used; a
	// create passes both back so it makes exactly what was reviewed.
	// MatchedResources are the resources the file declares whose names
	// already exist in the workspace — when Render's creation flow shows its
	// notice and suffixes the new Blueprint's resources (w8/m153). All three
	// are set only for a not-yet-created Blueprint.
	ExistingResources string                 `json:"existingResources,omitempty"`
	ResourceSuffix    string                 `json:"resourceSuffix,omitempty"`
	MatchedResources  []BlueprintResourceRef `json:"matchedResources,omitempty"`
	// SuggestedName is set when an approved Blueprint already has the name
	// the create would use (the repository's, or the one the caller named):
	// a free name derived from it (defaultBlueprintName), for a form to
	// propose instead (w8/250). "" when none is free.
	SuggestedName string `json:"suggestedName,omitempty"`
	// AutoSync is whether a Blueprint created from this review auto-syncs:
	// false for a repo whose pushes cannot reach bex, which CreateBlueprint
	// creates paused (w10/m375). Set only for a not-yet-created Blueprint.
	AutoSync *bool `json:"autoSync,omitempty"`
}

// BlueprintPreviewReason is the closed set of reasons a Blueprint fetch failed.
// It exists because the preview used to pass internal error text straight to
// the client — `github: file "render.yaml" not found at ref "<40-hex>"` — which
// told an author nothing actionable, leaked the upstream vocabulary, and left
// the dashboard rendering every failure as "Blueprint file not found" (w2/m97).
type BlueprintPreviewReason string

const (
	// BlueprintFetchFileNotFound: the repo and branch resolved; the file did not.
	BlueprintFetchFileNotFound BlueprintPreviewReason = "file_not_found"
	// BlueprintFetchFileTooLarge: the file exceeds the 1 MiB Git read limit.
	// A deterministic refusal, never an outage: retrying the same request
	// cannot succeed, so it is not retryable and answers 400, like the
	// pasted-manifest BLUEPRINT_YAML_TOO_LARGE validation.
	BlueprintFetchFileTooLarge BlueprintPreviewReason = "file_too_large"
	// BlueprintFetchBranchNotFound: the repo resolved; the branch did not.
	BlueprintFetchBranchNotFound BlueprintPreviewReason = "branch_not_found"
	// BlueprintFetchRepoNotFound: missing repo and invisible-private repo are
	// one reason on purpose — GitHub answers 404 for both, and distinguishing
	// them would be an existence oracle for private repositories.
	BlueprintFetchRepoNotFound BlueprintPreviewReason = "repo_not_found_or_no_access"
	// BlueprintFetchAccessDenied: 401/403 — the installation exists but is not
	// permitted.
	BlueprintFetchAccessDenied BlueprintPreviewReason = "access_denied"
	// BlueprintFetchRateLimited: 429. Retryable.
	BlueprintFetchRateLimited BlueprintPreviewReason = "rate_limited"
	// BlueprintFetchInvalidPath: the caller's path failed approvedBlueprintPath.
	BlueprintFetchInvalidPath BlueprintPreviewReason = "invalid_path"
	// BlueprintFetchAmbiguousFilename: both render.yaml and the legacy alias exist.
	BlueprintFetchAmbiguousFilename BlueprintPreviewReason = "ambiguous_filename"
	// BlueprintFetchUnavailable: any other upstream status or transport
	// failure. Retryable.
	BlueprintFetchUnavailable BlueprintPreviewReason = "unavailable"
)

// RetryableBlueprintFetch reports whether retrying the same request could
// plausibly succeed without the author changing anything. It is what decides
// whether the dashboard offers a Retry button.
func RetryableBlueprintFetch(reason BlueprintPreviewReason) bool {
	return reason == BlueprintFetchRateLimited || reason == BlueprintFetchUnavailable
}

// CreateBlueprintRequest is the input to CreateBlueprint.
type CreateBlueprintRequest struct {
	Repo         string
	Branch       string
	Path         string            // defaults to render.yaml
	Name         string            // defaults to repo basename
	EnvVarValues map[string]string // values for sync:false env vars
	// invalid is why the caller's surface refused the request: a name,
	// branch, path or existingResources sent blank (blankBlueprintSource,
	// blankExistingResources), or EnvVarValues it could not decode.
	// CreateBlueprint refuses with it after authorizing, so a caller with no
	// access never reads it.
	invalid error
	Confirm string
	// ExistingResources is Render's existingResources for this one-step
	// create: "" or adopt manages the resources the file names, create_new a
	// separate set whose names carry this Blueprint's suffix (w8/m153).
	ExistingResources string
	// ResourceSuffix is the create_new suffix the caller reviewed in the
	// preview, so the create makes the names the review showed. Empty mints
	// one. It only names resources, so a caller-chosen value grants nothing.
	ResourceSuffix string
}

// blueprintPreviewOptions are the optional inputs of previewBlueprintWith.
type blueprintPreviewOptions struct {
	// ForBlueprintID previews on behalf of an existing Blueprint (its pre-sync
	// dialog), with that Blueprint's own mode and suffix.
	ForBlueprintID string
	// ExistingResources is the mode a not-yet-created Blueprint is reviewed
	// in: adopt or create_new (w8/m153). Empty is adopt, or create_new for
	// PlannedCreate.
	ExistingResources string
	// PlannedCreate reviews what MCP's create_blueprint would plan, not the
	// one-step create: create_new unless ExistingResources says adopt, and
	// always a new Blueprint, never the retry of a failed one-step create
	// (w34-routine/600). It changes nothing for an existing Blueprint.
	PlannedCreate bool
	// Name is the name the caller's create would send, when that is not the
	// repository's (a form that proposes its own default); SuggestedName is
	// worked out against it (w8/250).
	Name string
	// CommitID pins the file read to an exact Git commit SHA instead of
	// resolving branch HEAD, so a failed sync's page can show the Blueprint
	// file at that sync's commit (w3/m719). A branch named beside it must exist;
	// whether it contains the commit is not checked.
	CommitID string
}

// BlueprintResourceRef names one resource a Blueprint file declares. Kind is
// a BlueprintResourceKind value, the name its plan actions use.
type BlueprintResourceRef struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

var errBlueprintExistingResourcesMode = fmt.Errorf("%w: existingResources must be adopt or create_new", core.ErrBadRequest)

// blankExistingResources refuses GraphQL's existingResources sent blank,
// which blueprintExistingResourcesMode reads as adopt, as MCP's enum and
// createPlannedBlueprint refuse it (w7/m1092).
func blankExistingResources(v *string) error {
	if v != nil && *v == "" {
		return errBlueprintExistingResourcesMode
	}
	return nil
}

// blueprintExistingResourcesMode reads Render's existingResources: empty or
// adopt, or create_new.
func blueprintExistingResourcesMode(v string) (string, error) {
	switch v {
	case "", store.BlueprintExistingAdopt:
		return store.BlueprintExistingAdopt, nil
	case store.BlueprintExistingCreateNew:
		return store.BlueprintExistingCreateNew, nil
	}
	return "", errBlueprintExistingResourcesMode
}

// UpdateBlueprintRequest is the partial-update input to UpdateBlueprint.
type UpdateBlueprintRequest struct {
	Name     *string
	AutoSync *bool
	Path     *string
	// Branch moves the Blueprint to another branch of its repository (Render's
	// update-blueprint branch, w2/065). The branch must hold the Blueprint file
	// at the (new or current) path; changing it plans no sync.
	Branch *string
}

// ValidateBlueprint parses a Render Blueprint and returns per-entry errors without
// applying anything. An optional blueprint ID includes owned-resource detachments.
// Reads current state when available and requires can_view.
func (s *Service) ValidateBlueprint(ctx context.Context, ownerID, bexYAML, blueprintID string) (BlueprintValidation, error) {
	ctx, blueprintID, err := s.blueprintRequestScope(ctx, AuditVerbValidateBlueprint, core.RelCanView, blueprintID, ownerID)
	if err != nil {
		return BlueprintValidation{}, err
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsView); err != nil {
		return BlueprintValidation{}, err
	}
	return s.blueprintValidationFor(ctx, "", "", bexYAML, blueprintID)
}

// The audit verbs of a Blueprint validation, preview and MCP update check, named
// rather than derived: the REST, GraphQL and MCP adapters each reach them through
// a closure, whose name would be the verb recorded.
const (
	AuditVerbValidateBlueprint   = "apps.ValidateBlueprint"
	AuditVerbPreviewBlueprint    = "apps.PreviewBlueprint"
	AuditVerbBlueprintNameExists = "apps.BlueprintNameExists"
	// AuditVerbListBlueprintSyncs names the sync history's read on every
	// surface, GraphQL's included, which reaches it through the
	// authorize-first listBlueprintSyncsFetched tail (w3/m678).
	AuditVerbListBlueprintSyncs = "apps.ListBlueprintSyncs"
	// AuditVerbUpdateBlueprint is the verb of MCP's update_blueprint edit check,
	// the one UpdateBlueprint derives for the write itself.
	AuditVerbUpdateBlueprint = core.AuditVerbUpdateBlueprint
)

// blueprintRequestScope authorizes a validate/preview under verb: on behalf of an
// existing Blueprint it acts in that Blueprint's own workspace (blueprintScope,
// w4/m172) unless ownerID names one; for a new manifest, in the named or default
// one. Like blueprintScope it returns the storage (blp-) form of bpID.
func (s *Service) blueprintRequestScope(ctx context.Context, verb, relation, bpID, ownerID string) (context.Context, string, error) {
	if bpID != "" {
		return s.blueprintScopeAs(ctx, verb, relation, bpID, ownerID)
	}
	if ownerID != "" {
		ctx = core.WithWorkspace(ctx, ownerID)
	}
	return ctx, bpID, s.AuthorizeAs(ctx, verb, relation)
}

// unresolvedRepoKey marks a read-only Blueprint validation that does not know
// the repository containing the manifest (the CLI's validate uploads only
// ownerId and the file).
type unresolvedRepoKey struct{}

// blueprintReadSpec is specFromCreate for the read-only validation and plan
// stages. Render defaults an omitted repo to the repository containing the
// Blueprint, so where that is unknown a Git-backed service without one has an
// unresolved source, not a missing one; a runtime: image service still needs
// its image. Creation and apply call specFromCreate and stay strict.
func blueprintReadSpec(ctx context.Context, req CreateRequest) (appv1alpha1.AppSpec, error) {
	if req.Repo == "" && req.Image == "" && req.blueprintBuildSource == "" && !strings.EqualFold(strings.TrimSpace(req.Runtime), buildImage) {
		req.implicitRepo, _ = ctx.Value(unresolvedRepoKey{}).(bool)
	}
	return specFromCreate(req)
}

// withCurrentSettings records what an existing service already runs on a
// Blueprint request that re-applies it: its tier, so a paused tier (w2/m250)
// is refused only as a new selection, and its disk's size, so a disk above the
// 1 TB cap (w4/732) is refused only as a grow. existing nil (a create) leaves
// req unchanged.
func withCurrentSettings(req CreateRequest, existing *appv1alpha1.App) CreateRequest {
	if existing != nil {
		req.currentTier = existing.Spec.Tier
		if existing.Spec.Disk != nil {
			req.currentDiskSizeGB = existing.Spec.Disk.SizeGB
		}
	}
	return req
}

// blueprintValidationFor is the read-only dry-run core shared by
// ValidateBlueprint and PreviewBlueprint. repo/branch feed the same parse a
// create would run; both empty for a manifest-only validate.
func (s *Service) blueprintValidationFor(ctx context.Context, repo, branch, bexYAML, blueprintID string) (BlueprintValidation, error) {
	var b store.Blueprint
	if blueprintID != "" {
		if s.Blueprints == nil {
			return BlueprintValidation{}, ErrBlueprintsUnavailable
		}
		var err error
		b, err = s.Blueprints.GetBlueprint(ctx, blueprintID, s.resolveTenantID(ctx))
		if err != nil {
			return BlueprintValidation{}, store.MapError(err)
		}
	}
	return s.validateBlueprintManifest(ctx, repo, branch, bexYAML, b, nil)
}

// blueprintUpdate reports whether a sync of b updates a Blueprint, which ignores
// its file's sync: false variables, or still sets it up. Setup lasts until the
// whole file has been applied once, so after a first sync that failed halfway a
// plan asks for the values of what is still missing (w8-routine/603). The status
// cannot tell: such a sync leaves created like any other, and both initial plans
// and updates can create resources.
func blueprintUpdate(b store.Blueprint) bool {
	return b.FirstAppliedAt != nil
}

// validateBlueprintManifest uses the same lifecycle and resource names as
// the apply. An unsaved file is a preview of a new Blueprint. The Free plan of a
// new background worker, where the apply ends (freeWorkerStop), is a warning of a
// file the apply takes and one more error of a file it refuses, so that the
// reader fixes both at once (w8-routine/241).
func (s *Service) validateBlueprintManifest(ctx context.Context, repo, branch, bexYAML string, b store.Blueprint, snap *workspaceSnapshot) (v BlueprintValidation, err error) {
	blueprintID := b.ID
	// One memo for the whole validation: it writes nothing, so every check of
	// the platform's host claims (domains, maintenance URIs) reads one index.
	ctx = core.WithRequestMemo(ctx)
	if repo == "" {
		ctx = context.WithValue(ctx, unresolvedRepoKey{}, true)
	}
	source, ir, problems, err := s.compileBlueprint(ctx, bexYAML, b.ResourceSuffix)
	if err != nil {
		return BlueprintValidation{}, err
	}
	if len(problems) > 0 {
		return BlueprintValidation{Errors: blueprintCompilerValidationErrors(problems)}, nil
	}
	var freeWorkers []BlueprintValidationError
	defer func() {
		if err == nil && !v.Valid {
			v.Errors = addValidationErrors(v.Errors, freeWorkers)
		}
	}()
	overrides := blueprintParseOverrides{repo: repo, branch: branch, containing: true, blueprintUpdate: blueprintUpdate(b)}
	st, _ := parseCompiledStack(overrides, source, ir)
	if grantErr := s.requireBlueprintValidationKeyGrants(ctx, ir, st, blueprintID); grantErr != nil {
		return BlueprintValidation{}, grantErr
	}
	// The validation writes nothing, so its checks share one workspace snapshot.
	if snap == nil {
		snap = s.newWorkspaceSnapshot(ctx)
	}
	// Which services the file's entries are is read from the workspace, which a
	// key without the grants above may not have read, so the stack is parsed
	// again with their names.
	if err := s.nameBlueprintServices(ctx, source, &ir, blueprintID, snap); err != nil {
		return BlueprintValidation{}, err
	}
	st, err = parseCompiledStack(overrides, source, ir)
	workers, workersErr := s.newFreeWorkers(ctx, st, snap)
	if workersErr != nil {
		return BlueprintValidation{}, workersErr
	}
	freeWorkers = st.located(workers)
	var refused blueprintResourceErrors
	if errors.As(err, &refused) {
		// Some declarations were refused; the services that parsed still get
		// their own checks, which do not depend on the refused ones.
		if svcErr := s.validateBlueprintServices(ctx, st, snap); svcErr != nil {
			var more blueprintResourceErrors
			if !errors.As(svcErr, &more) {
				return BlueprintValidation{}, svcErr
			}
			refused = append(refused, more...)
		}
		return BlueprintValidation{Errors: blueprintResourceValidationErrors(source, ir, refused)}, nil
	}
	if err == nil {
		// Every check below reads a Postgres or Key Value this Blueprint
		// manages by its claim's id under its declared name, as the apply
		// does, renamed outside the file or not (w33/m959).
		err = snap.followBlueprintDatastores(ctx, blueprintID, st)
	}
	if err == nil {
		err = s.resolveBlueprintRegistryCredentials(ctx, &st)
	}
	if err == nil {
		err = s.validateBlueprintServices(ctx, st, snap)
	}
	if err == nil {
		err = s.validateBlueprintBuildSources(ctx, st, snap)
	}
	if err == nil {
		// w4/118: fromDatabase and fromService→KeyValue resolve against the
		// WORKSPACE rather than the file, and their checks ran only at apply —
		// so a manifest naming a database that exists nowhere validated
		// `valid: true` with a clean plan, while the same manifest's
		// fromService→service (a same-file-only reference) was rejected. The
		// resolvers, their wording and their ambiguous-name case already
		// existed; only the step was wrong.
		//
		// fromGroup stays deferred, deliberately. Its check is gated on an
		// uncached can_view_sensitive re-assert (preflightBlueprintEnv) because
		// a group link materializes secret values to workload code, and
		// validateBlueprint is a can_view verb — running it here would either
		// refuse a viewer's validate or weaken that gate. Recorded in ADR018's
		// Blueprint row so a manifest author knows which checks are which.
		if entries := s.validateWorkspaceReferences(ctx, source, ir, st, snap); len(entries) > 0 {
			return BlueprintValidation{Errors: entries}, nil
		}
		// The groupings' refusals the apply raises as it writes them: the
		// workspace plan's environment cap, isolation and protection rules
		// (w8/m138 t013), the grouping limit, and a non-Admin's change to an
		// existing environment's controls (w22/m1210).
		if entries := s.blueprintPlanLimitErrors(ctx, source, st.groupings, snap); len(entries) > 0 {
			return BlueprintValidation{Errors: entries}, nil
		}
		// A non-Admin's create in, or move into or out of, a protected
		// environment, which the apply refuses before any write (w3/m281).
		// A renamed group reads by its live name, as the apply's gate
		// does; an unreadable rename degrades to the declared name
		// rather than failing the validation.
		var groupRenames map[string]blueprintEnvGroupRename
		if blueprintID != "" && len(st.envGroups) > 0 {
			groupRenames, _ = s.renamedBlueprintEnvGroups(ctx, blueprintID, st.envGroups, nil)
		}
		var placed blueprintResourceErrors
		if placed, _, err = s.blueprintProtectedPlacementProblems(ctx, st, snap, groupRenames); len(placed) > 0 {
			return BlueprintValidation{Errors: blueprintResourceValidationErrors(source, ir, placed)}, nil
		}
	}
	if err == nil && repo != "" && s.Blueprints != nil {
		// Ownership conflicts surface in the preview/validation result (the
		// dashboard's create review + pre-sync dialog) so nobody discovers
		// them at apply time; the apply-path preflight still enforces.
		if entries := s.previewOwnershipConflicts(ctx, blueprintID, st, snap); len(entries) > 0 {
			return BlueprintValidation{Errors: entries}, nil
		}
	}
	if err == nil {
		plan := blueprintValidationPlanFromIR(ir, st)
		if actionPlan, available, planErr := s.blueprintActionPlan(ctx, ir, st, blueprintID, snap); planErr != nil {
			return blueprintRefusalValidation(source, ir, planErr)
		} else if available {
			creates, createErr := s.previewStackCreates(ctx, st, actionPlan, snap)
			if createErr != nil {
				return BlueprintValidation{}, createErr
			}
			if len(creates) > 0 {
				return BlueprintValidation{Errors: blueprintResourceValidationErrors(source, ir, creates)}, nil
			}
			plan.Mode = "current_state"
			plan.Actions = actionPlan.Actions
			plan.TotalActions = len(actionPlan.Actions)
		}
		if blueprintUpdate(b) {
			plan.RequiredManualEnvVars = []ManualEnvVar{}
		} else {
			plan.SyncFalseVars = syncFalseVarsFromBlueprintIR(ir)
			plan.RequiredManualEnvVars = requiredManualEnvVarsFromStack(st, plan.Actions)
		}
		// Priced as the apply leaves it: an existing resource with the
		// settings it keeps where its entry omits them (w33/006,
		// w34-routine/339).
		kept, err := s.stackAtKeptSettings(ctx, st, snap)
		if err != nil {
			return BlueprintValidation{}, err
		}
		return BlueprintValidation{Valid: true, Plan: &plan, EstimatedPricing: blueprintEstimatedPricing(kept),
			warnings: slices.Concat(blueprintAliasWarnings(source), blueprintIgnoredGroupVars(source, ir, st),
				blueprintInertPreviewWarnings(source), blueprintIgnoredKeyWarnings(source), freeWorkers)}, nil
	}
	return blueprintRefusalValidation(source, ir, err)
}

// blueprintRefusalValidation is a stage's refusal of the file as validation
// answers it. Per-resource refusals are located entries whatever their
// sentinel (a host another site serves is a 409, w8/055), every one of them
// even when the first is a conflict (w36/m952); any other bad request is one
// entry, and anything else is not the file's problem.
func blueprintRefusalValidation(source *BlueprintSource, ir BlueprintIR, err error) (BlueprintValidation, error) {
	var refused blueprintResourceErrors
	if errors.As(err, &refused) {
		return BlueprintValidation{Errors: blueprintResourceValidationErrors(source, ir, refused)}, nil
	}
	if !errors.Is(err, core.ErrBadRequest) {
		return BlueprintValidation{}, err
	}
	return BlueprintValidation{Errors: []BlueprintValidationError{blueprintValidationError(ir, blueprintManifestCreateMessage(blueprintValidationMessage(err)))}}, nil
}

// blueprintValidationMessage drops the ErrBadRequest/ErrConflict sentinel text wherever a
// wrap put it — "service \"x\": bad request: …" as well as a leading one. The
// entry is already a validation error; the sentinel is transport detail.
func blueprintValidationMessage(err error) string {
	msg := strings.ReplaceAll(err.Error(), core.ErrBadRequest.Error()+": ", "")
	return strings.ReplaceAll(msg, core.ErrConflict.Error()+": ", "")
}

// blueprintIgnoredGroupVars locates each sync:false entry of an env group, which
// Render ignores rather than refusing the file (w8/293).
func blueprintIgnoredGroupVars(source *BlueprintSource, ir BlueprintIR, st parsedStack) []BlueprintValidationError {
	var ignored blueprintResourceErrors
	for _, g := range st.envGroups {
		for _, err := range g.ignored {
			ignored = append(ignored, blueprintResourceError{kind: BlueprintResourceEnvVarGroup, name: g.name, err: err})
		}
	}
	if len(ignored) == 0 {
		return nil
	}
	return blueprintResourceValidationErrors(source, ir, ignored)
}

// blueprintInertPreviewWarnings locates each preview-only field of a Blueprint
// that enables no preview environment, which Render applies nowhere, so the
// entry's own value is the one that applies (w32/032) and a preview size
// changes nothing (w4/810).
func blueprintInertPreviewWarnings(source *BlueprintSource) []BlueprintValidationError {
	if source == nil {
		return nil
	}
	warnings := make([]BlueprintValidationError, 0, len(source.inertPreviewFields))
	for _, path := range source.inertPreviewFields {
		msg := previewOnlyFieldName(path) + " has no effect: this Blueprint creates no preview environments"
		warnings = append(warnings, blueprintLocatedError(source, msg, source.authoredPath(path)))
	}
	return warnings
}

// blueprintResourceValidationErrors turns per-resource refusals into entries
// located from the IR: the failing field's line/column when the message names
// one, else the declaration's own.
func blueprintResourceValidationErrors(source *BlueprintSource, ir BlueprintIR, refused blueprintResourceErrors) []BlueprintValidationError {
	out := make([]BlueprintValidationError, 0, len(refused))
	for _, problem := range refused {
		// Located by the reason alone: the resource's name could read as a field.
		msg, sentence := problem.reason(), problem.sentence()
		var entry BlueprintValidationError
		if resource, ok := blueprintIRResource(ir, problem.kind, problem.name); ok {
			pointer := resource.SourcePath + strings.ReplaceAll(blueprintErrorField(msg), ".", "/")
			if i, ok := blueprintEnvEntryIndex(resource, problem.err, msg); ok {
				pointer = fmt.Sprintf("%s/envVars/%d", resource.SourcePath, i) + blueprintEnvRefField(resource, i, msg)
			} else if link, ok := blueprintFromGroupEntry(resource, problem.err); ok {
				pointer = resource.SourcePath + link
			} else if i, ok := blueprintDomainIndex(resource, msg); ok {
				pointer = fmt.Sprintf("%s/domains/%d", resource.SourcePath, i)
			} else if rule, ok := blueprintStaticRulePointer(resource, msg); ok {
				pointer = resource.SourcePath + rule
			} else if field, ok := blueprintCodedField(problem.err, resource); ok {
				pointer = resource.SourcePath + "/" + field
			} else if field, ok := blueprintConflictField(problem.err, resource); ok {
				pointer = resource.SourcePath + "/" + field
			}
			entry = blueprintLocatedError(source, sentence, pointer)
		} else {
			entry = blueprintValidationError(ir, sentence)
		}
		entry.Code = blueprintRefusalCode(problem.err)
		out = append(out, entry)
	}
	// Parsing visits resource kinds separately; present refusals in source order.
	sortValidationErrors(out)
	return out
}

func sortValidationErrors(entries []BlueprintValidationError) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Line == nil {
			return false
		}
		if entries[j].Line == nil {
			return true
		}
		return *entries[i].Line < *entries[j].Line
	})
}

// addValidationErrors is entries with each of more that they lack, in source order.
func addValidationErrors(entries, more []BlueprintValidationError) []BlueprintValidationError {
	added := false
	for _, e := range more {
		if !slices.ContainsFunc(entries, func(have BlueprintValidationError) bool {
			return have.Error == e.Error && derefString(have.Path) == derefString(e.Path)
		}) {
			entries, added = append(entries, e), true
		}
	}
	if added {
		sortValidationErrors(entries)
	}
	return entries
}

// blueprintConflictField is the declared field a sync's field conflict names
// (BlueprintFieldConflictError.Path): a disk the file adds to a service that
// autoscales is refused at the disk, though its sentence names autoscaling
// (ADR082: refused "at the field that breaks them", w4/m694).
func blueprintConflictField(err error, resource BlueprintResourceIR) (string, bool) {
	var conflict *BlueprintFieldConflictError
	if !errors.As(err, &conflict) || conflict.Path == "" {
		return "", false
	}
	top, _, _ := strings.Cut(conflict.Path, ".")
	if _, declared := resource.Fields[top]; !declared {
		return "", false
	}
	return strings.ReplaceAll(conflict.Path, ".", "/"), true
}

// blueprintCodedField is the declared field a coded refusal names. It locates
// the refusal where the message alone can mislead: a Key Value named
// Plan_Cache is refused for its name, not its plan.
func blueprintCodedField(err error, resource BlueprintResourceIR) (string, bool) {
	var coded *core.CodedError
	if !errors.As(err, &coded) {
		return "", false
	}
	field, ok := coded.Params["field"].(string)
	if !ok {
		return "", false
	}
	_, declared := resource.Fields[field]
	return field, declared
}

// blueprintRefusalCode is the code the apply's own refusal carries, so
// preview and apply name a refusal alike (w5/m126).
func blueprintRefusalCode(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

// blueprintEnvEntryIndex is the envVars entry a refusal belongs to: the index
// the parser recorded (exact, even for a repeated key, w8/100), else the first
// entry with the key the message names.
func blueprintEnvEntryIndex(resource BlueprintResourceIR, err error, msg string) (int, bool) {
	var entry *envEntryError
	if errors.As(err, &entry) {
		if envVars, _ := resource.Fields["envVars"].Value.([]any); entry.index < len(envVars) {
			return entry.index, true
		}
	}
	return blueprintEnvVarIndex(resource, msg)
}

// blueprintFromGroupEntry is the envVars entry, a service's or a build
// source's git.envVars, that links the group a fromGroupEntryError names.
func blueprintFromGroupEntry(resource BlueprintResourceIR, err error) (string, bool) {
	var link *fromGroupEntryError
	if !errors.As(err, &link) {
		return "", false
	}
	list, prefix := resource.Fields["envVars"].Value, "/envVars"
	if git, ok := resource.Fields["git"].Value.(map[string]any); ok {
		list, prefix = git["envVars"], "/git/envVars"
	}
	envVars, _ := list.([]any)
	for i, raw := range envVars {
		if env, _ := raw.(map[string]any); env["fromGroup"] == link.group {
			return fmt.Sprintf("%s/%d", prefix, i), true
		}
	}
	return "", false
}

var blueprintEnvKeyRE = regexp.MustCompile(`envVars\["([^"]+)"\]`)

// blueprintEnvVarIndex resolves a message naming envVars["KEY"] to that entry.
func blueprintEnvVarIndex(resource BlueprintResourceIR, msg string) (int, bool) {
	match := blueprintEnvKeyRE.FindStringSubmatch(msg)
	if match == nil {
		return 0, false
	}
	envVars, _ := resource.Fields["envVars"].Value.([]any)
	for i, raw := range envVars {
		if env, _ := raw.(map[string]any); env["key"] == match[1] {
			return i, true
		}
	}
	return 0, false
}

// blueprintEnvRefField narrows an env-entry refusal that names its
// fromService.type to that authored field (w8/096), when the entry declares it.
func blueprintEnvRefField(resource BlueprintResourceIR, i int, msg string) string {
	if !strings.Contains(msg, "fromService.type") {
		return ""
	}
	envVars, _ := resource.Fields["envVars"].Value.([]any)
	entry, _ := envVars[i].(map[string]any)
	if ref, _ := entry["fromService"].(map[string]any); ref != nil {
		if _, declared := ref["type"]; declared {
			return "/fromService/type"
		}
	}
	return ""
}

var blueprintStaticRuleRE = regexp.MustCompile(`\b(routes|headers)\[(\d+)\]\.(type|source|destination|path|name|value)\b`)

// blueprintStaticRulePointer resolves a static-site rule refusal naming
// routes[i].field or headers[i].field to that authored rule (w8/101): the
// field when the entry declares it, else the entry. An index the resource
// does not declare falls back to the keyword locator.
func blueprintStaticRulePointer(resource BlueprintResourceIR, msg string) (string, bool) {
	match := blueprintStaticRuleRE.FindStringSubmatch(msg)
	if match == nil {
		return "", false
	}
	rules, _ := resource.Fields[match[1]].Value.([]any)
	i, err := strconv.Atoi(match[2])
	if err != nil || i >= len(rules) {
		return "", false
	}
	pointer := fmt.Sprintf("/%s/%d", match[1], i)
	if entry, _ := rules[i].(map[string]any); entry != nil {
		if _, declared := entry[match[3]]; declared {
			pointer += "/" + match[3]
		}
	}
	return pointer, true
}

var (
	blueprintQuotedRE      = regexp.MustCompile(`"([^"]+)"`)
	blueprintDomainEntryRE = regexp.MustCompile(`\bdomains\[(\d+)\]: `)
)

// blueprintDomainIndex resolves a hostname refusal to the domains entry it
// names by index, as an invalid hostname is named (w34-routine/450), to the
// first wildcard entry for a platform with no wildcards, or else to the entry
// it quotes (w8/055) — compared case- and trailing-dot-insensitively, as hosts
// are canonicalized before the check that quotes them. Falls back to matching
// an entry whose auto-paired www<->apex sibling is quoted (w22/m830).
func blueprintDomainIndex(resource BlueprintResourceIR, msg string) (int, bool) {
	domains, _ := resource.Fields["domains"].Value.([]any)
	if match := blueprintDomainEntryRE.FindStringSubmatch(msg); match != nil {
		if i, err := strconv.Atoi(match[1]); err == nil && i < len(domains) {
			return i, true
		}
	}
	if strings.Contains(msg, wildcardsUnavailableRefusal) {
		for i, raw := range domains {
			if host, _ := raw.(string); appv1alpha1.IsWildcardHost(normalizeHostname(host)) {
				return i, true
			}
		}
	}
	matches := blueprintQuotedRE.FindAllStringSubmatch(msg, -1)
	find := func(pred func(host, quoted string) bool) (int, bool) {
		for _, match := range matches {
			quoted := normalizeHostname(match[1])
			for i, raw := range domains {
				if host, _ := raw.(string); pred(normalizeHostname(host), quoted) {
					return i, true
				}
			}
		}
		return 0, false
	}
	if i, ok := find(func(host, quoted string) bool { return host == quoted }); ok {
		return i, true
	}
	return find(func(host, quoted string) bool { return wwwSibling(host) == quoted })
}

func blueprintIRResource(ir BlueprintIR, kind BlueprintResourceKind, name string) (BlueprintResourceIR, bool) {
	name = strings.TrimSpace(name)
	for _, resource := range ir.Resources {
		if resource.Kind == kind && resource.Name == name {
			return resource, true
		}
	}
	return BlueprintResourceIR{}, false
}

// blueprintLocatedError is an entry for the JSON pointer: its display path and
// the nearest recorded source location at or above it.
func blueprintLocatedError(source *BlueprintSource, msg, pointer string) BlueprintValidationError {
	entry := BlueprintValidationError{Error: msg}
	if path := blueprintDisplayPath(pointer); path != "" {
		entry.Path = &path
	}
	if source == nil {
		return entry
	}
	location := lookupBlueprintLocation(pointer, source.Locations)
	if location.Line > 0 {
		line := location.Line
		entry.Line = &line
	}
	if location.Column > 0 {
		column := location.Column
		entry.Column = &column
	}
	return entry
}

// blueprintManifestCreateMessage maps create-API field names onto the keys
// a render.yaml author can actually write. publishPath is the only current
// split: REST/MCP create keep that spelling; the pinned schema rejects it.
func blueprintManifestCreateMessage(message string) string {
	if !strings.Contains(message, "publishPath") || strings.Contains(message, "staticPublishPath") {
		return message
	}
	return strings.ReplaceAll(message, "publishPath", "staticPublishPath")
}

func blueprintCompilerValidationErrors(problems []BlueprintSourceProblem) []BlueprintValidationError {
	errors := make([]BlueprintValidationError, 0, len(problems))
	for _, problem := range problems {
		path := blueprintDisplayPath(problem.Path)
		entry := BlueprintValidationError{Code: problem.Code, Error: problem.Message, Path: &path}
		if problem.Line > 0 {
			line := problem.Line
			entry.Line = &line
		}
		if problem.Column > 0 {
			column := problem.Column
			entry.Column = &column
		}
		errors = append(errors, entry)
	}
	return errors
}

func blueprintDisplayPath(pointer string) string {
	if pointer == "" || pointer == "#" {
		return ""
	}
	var path strings.Builder
	for segment := range strings.SplitSeq(strings.TrimPrefix(pointer, "#/"), "/") {
		segment = strings.ReplaceAll(strings.ReplaceAll(segment, "~1", "/"), "~0", "~")
		if _, err := strconv.Atoi(segment); err == nil {
			path.WriteString("[" + segment + "]")
			continue
		}
		if path.Len() > 0 {
			path.WriteString(".")
		}
		path.WriteString(segment)
	}
	return path.String()
}

// PreviewBlueprint fetches repo/branch/path from Git and dry-run validates the
// manifest without creating or applying anything — Render's pre-create
// "Review Blueprint configurations" step. Repository contents are private
// source material, so preview requires the sensitive-read role.
// forBlueprintID names the blueprint this preview is on behalf of — the detail
// page's pre-sync dialog passes its own id, `/blueprints/new` passes "".
func (s *Service) PreviewBlueprint(ctx context.Context, ownerID, repo, branch, filePath, forBlueprintID string) (BlueprintPreview, error) {
	return s.previewBlueprintWith(ctx, ownerID, repo, branch, filePath, blueprintPreviewOptions{ForBlueprintID: forBlueprintID})
}

// previewBlueprintWith is PreviewBlueprint with its optional inputs.
//
// For a Blueprint that does not exist yet it also reports which of the file's
// resources already exist in the workspace (w8/m153). Render's creation flow
// "displays a notice if your new Blueprint matches existing resources in your
// workspace" and "appends a suffix to the name of each new resource to prevent
// collisions": a caller that sees matches reviews again with
// existingResources create_new, which validates and plans under a suffix
// minted here and returns it for the create to pass back. The default is the
// mode of the create under review: adopt, the review of managing the resources
// the file names, for the one-step create, and create_new for PlannedCreate.
func (s *Service) previewBlueprintWith(ctx context.Context, ownerID, repo, branch, filePath string, opts blueprintPreviewOptions) (BlueprintPreview, error) {
	// The three adapters reach this from a closure, so the authorizations deeper in
	// the preview (a build source's, say) name the preview too (w21/093).
	ctx = core.WithAuditVerb(ctx, AuditVerbPreviewBlueprint)
	ctx, forBlueprintID, err := s.blueprintRequestScope(ctx, AuditVerbPreviewBlueprint, core.RelCanViewSensitive, opts.ForBlueprintID, ownerID)
	if err != nil {
		return BlueprintPreview{}, err
	}
	// Private repo contents are a sensitive sink: the opening gate already
	// decided can_view_sensitive uncached (w22/m1213), and it is re-checked
	// uncached right before any Git fetch as defense in depth (codex round-15 #4).
	if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
		return BlueprintPreview{}, err
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsView, core.KeyServicesEnv, core.KeyGitView); err != nil {
		return BlueprintPreview{}, err
	}
	// The Blueprint a preview is for is found before any argument is judged:
	// a missing one is 404 whatever else is wrong (w34-routine/308).
	tenantID := s.resolveTenantID(ctx)
	var existing store.Blueprint
	if forBlueprintID != "" && s.Blueprints != nil {
		if existing, err = s.Blueprints.GetBlueprint(ctx, forBlueprintID, tenantID); err != nil {
			return BlueprintPreview{}, store.MapError(err)
		}
	}
	if s.GitFetcher == nil {
		return BlueprintPreview{}, ErrBlueprintFetchUnavailable
	}
	if opts.ExistingResources != "" && forBlueprintID != "" {
		return BlueprintPreview{}, fmt.Errorf("%w: existingResources is fixed when a Blueprint is created; it cannot be set for an existing Blueprint", core.ErrBadRequest)
	}
	mode, err := blueprintExistingResourcesMode(opts.ExistingResources)
	if err != nil {
		return BlueprintPreview{}, err
	}
	if opts.PlannedCreate && opts.ExistingResources == "" {
		mode = store.BlueprintExistingCreateNew
	}
	repo = strings.TrimSpace(repo)
	if repo != "" && !store.ValidRepo(repo) {
		return BlueprintPreview{}, fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
	}
	// A sync reads the Blueprint's own branch, so a preview for it does too.
	branch = strings.TrimSpace(branch)
	ownRepo := existing.Repo != "" && core.CanonicalRepo(repo) == core.CanonicalRepo(existing.Repo)
	if branch == "" && ownRepo {
		branch = existing.Branch
	}
	var contents, commitSHA, discoveredPath string
	if pinned := strings.TrimSpace(opts.CommitID); pinned != "" {
		if !core.ValidCommitSHA(pinned) {
			return BlueprintPreview{}, fmt.Errorf("%w: commitId must be a valid Git commit SHA", core.ErrBadRequest)
		}
		// The Blueprint's own branch is not looked up: the file at an old
		// sync's commit stays readable after that branch is deleted.
		knownBranch := ownRepo && branch == existing.Branch
		read, path, err := s.readBlueprintAtCommit(ctx, tenantID, repo, branch, pinned, filePath, knownBranch)
		if err != nil || !read.Found {
			return read, err
		}
		branch, contents, commitSHA, discoveredPath = read.Branch, read.Manifest, pinned, path
	} else {
		branch, err = s.blueprintBranch(ctx, tenantID, repo, branch)
		if err != nil {
			if reason, message, ok := blueprintBranchRefusal(err, repo); ok {
				return BlueprintPreview{Reason: reason, Error: message}, nil
			}
			return BlueprintPreview{}, err
		}
		contents, commitSHA, discoveredPath, err = discoverBlueprintFile(ctx, s.GitFetcher, tenantID, repo, branch, filePath)
		if err != nil {
			reason, message := classifyBlueprintFetchError(err, repo)
			return BlueprintPreview{Branch: branch, Reason: reason, Error: message}, nil
		}
	}
	preview := BlueprintPreview{Found: true, Branch: branch, Manifest: contents, CommitID: commitSHA}
	var validation BlueprintValidation
	if forBlueprintID != "" {
		validation, err = s.blueprintValidationFor(ctx, repo, branch, contents, forBlueprintID)
	} else {
		// One workspace snapshot serves the match list and the validation.
		snap := s.newWorkspaceSnapshot(ctx)
		preview.MatchedResources, err = s.blueprintMatchedResources(ctx, contents, snap)
		if err != nil {
			return BlueprintPreview{}, err
		}
		preview.ExistingResources = mode
		autoSync := !s.repoPushesUnreachable(ctx, tenantID, repo)
		preview.AutoSync = &autoSync
		// Review what the create would do. A one-step create that would
		// continue a failed one (BlueprintCreateRetry) is reviewed as that
		// Blueprint, with its suffix and with its own resources not in
		// conflict with it.
		selfID := ""
		if s.Blueprints != nil && !opts.PlannedCreate {
			switch retry, lookupErr := s.Blueprints.BlueprintCreateRetry(ctx, tenantID, repo, branch, discoveredPath, mode); {
			case lookupErr == nil:
				selfID, preview.ResourceSuffix = retry.ID, retry.ResourceSuffix
			case !errors.Is(lookupErr, store.ErrNotFound):
				return BlueprintPreview{}, lookupErr
			}
		}
		if selfID == "" && mode == store.BlueprintExistingCreateNew {
			preview.ResourceSuffix = store.NewNameSuffix()
		}
		if selfID == "" {
			base := strings.TrimSpace(opts.Name)
			if base == "" {
				base = repoName(repo)
			}
			name, err := s.defaultBlueprintName(ctx, tenantID, base, preview.ResourceSuffix)
			if err != nil {
				return BlueprintPreview{}, err
			}
			if name != base {
				preview.SuggestedName = name
			}
		}
		creating := store.Blueprint{ID: selfID, ResourceSuffix: preview.ResourceSuffix}
		validation, err = s.validateBlueprintManifest(ctx, repo, branch, contents, creating, snap)
	}
	if err != nil {
		return BlueprintPreview{}, err
	}
	preview.Validation, preview.Notices = &validation, blueprintWarningNotices(validation)
	if filePath == "" && discoveredPath == LegacyBlueprintFilename {
		preview.Warning = "bex.yml is a deprecated filename-only alias; rename it to render.yaml"
	}
	return preview, nil
}

// readBlueprintAtCommit reads a preview's file at the commit the caller pinned,
// and settles the branch the preview reports and plans with
// (w34-routine/279). A pinned read resolves no branch, so each thing a branch
// read learns on the way is asked for here: an omitted branch is the
// repository's default, a named one must exist unless knownBranch, and a 404
// for the file is the repository's when bex cannot see the repository.
// It answers the preview so far and the path the file was found at; one not
// Found says why.
func (s *Service) readBlueprintAtCommit(ctx context.Context, tenantID, repo, branch, commitSHA, filePath string, knownBranch bool) (BlueprintPreview, string, error) {
	refuse := func(reason BlueprintPreviewReason, message string) (BlueprintPreview, string, error) {
		return BlueprintPreview{Branch: branch, CommitID: commitSHA, Reason: reason, Error: message}, "", nil
	}
	switch {
	case branch == "":
		// The commit names the revision, so no default to offer is not a
		// refusal here, as it is for a branch read.
		var err error
		branch, err = s.blueprintBranch(ctx, tenantID, repo, "")
		if err != nil && !errors.Is(err, errBlueprintBranchRequired) {
			if reason, message, ok := blueprintBranchRefusal(err, repo); ok {
				return refuse(reason, message)
			}
			return BlueprintPreview{}, "", err
		}
	case !knownBranch:
		if _, err := s.GitFetcher.ResolveBlueprintCommit(ctx, tenantID, repo, branch); err != nil {
			return refuse(classifyBlueprintFetchError(err, repo))
		}
	}
	contents, discoveredPath, err := discoverBlueprintFileAtCommit(ctx, s.GitFetcher, tenantID, repo, commitSHA, filePath)
	if err == nil {
		return BlueprintPreview{Found: true, Branch: branch, CommitID: commitSHA, Manifest: contents}, discoveredPath, nil
	}
	if knownBranch {
		refusal := s.pinnedBlueprintFetchError(ctx, tenantID, repo, err)
		return refuse(BlueprintPreviewReason(refusal.Code), refusal.Error())
	}
	return refuse(classifyBlueprintFetchErrorAt(err, repo, atPinnedCommit))
}

// blueprintMatchedResources lists the services, datastores and environment
// groups manifest declares whose names already exist in the caller's
// workspace, in the file's order, read through snap. A manifest that does not
// compile, or a workspace that cannot be read, matches nothing: the validation
// that follows reports the first, and the create's own checks do not depend on
// this list.
func (s *Service) blueprintMatchedResources(ctx context.Context, manifest string, snap *workspaceSnapshot) ([]BlueprintResourceRef, error) {
	source, ir, problems, err := s.compileBlueprint(ctx, manifest, "")
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, nil
	}
	// A partly refused file still names the resources that parsed.
	st, _ := parseCompiledStack(blueprintParseOverrides{containing: true}, source, ir)
	if err := s.requireBlueprintValidationKeyGrants(ctx, ir, st, ""); err != nil {
		return nil, err
	}
	if s.Client == nil {
		return nil, nil
	}
	if err := s.nameBlueprintServices(ctx, source, &ir, "", snap); err != nil {
		return nil, nil
	}
	st, _ = parseCompiledStack(blueprintParseOverrides{containing: true}, source, ir)
	tenantID, scoped := s.Tenant(ctx)
	var matched []BlueprintResourceRef
	if len(st.services) > 0 {
		services, err := snap.services(ctx)
		if err != nil {
			return nil, nil
		}
		for _, svc := range st.services {
			if services[svc.req.Name] != nil {
				matched = append(matched, BlueprintResourceRef{Kind: string(BlueprintResourceService), Name: svc.typedName()})
			}
		}
	}
	if len(st.databases) > 0 {
		databases, err := snap.databases(ctx)
		if err != nil {
			return nil, nil
		}
		for _, db := range st.databases {
			// Any database of that name is a match, a duplicated one included.
			if found, duplicate := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, db.name); found != nil || duplicate {
				matched = append(matched, BlueprintResourceRef{Kind: string(BlueprintResourcePostgres), Name: db.name})
			}
		}
	}
	if len(st.keyValues) > 0 {
		keyValues, err := snap.keyValues(ctx)
		if err != nil {
			return nil, nil
		}
		for _, kv := range st.keyValues {
			if found, duplicate := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, kv.name); found != nil || duplicate {
				matched = append(matched, BlueprintResourceRef{Kind: string(BlueprintResourceKeyValue), Name: kv.name})
			}
		}
	}
	if len(st.envGroups) > 0 && s.EnvGroups != nil {
		groups, err := s.EnvGroups.GroupIDsByName(ctx)
		if err != nil {
			return nil, nil
		}
		for _, group := range st.envGroups {
			if _, ok := groups[group.name]; ok {
				matched = append(matched, BlueprintResourceRef{Kind: string(BlueprintResourceEnvVarGroup), Name: group.name})
			}
		}
	}
	if len(st.buildSources) > 0 {
		carriers, err := snap.buildSources(ctx)
		if err != nil {
			return nil, nil
		}
		for _, b := range st.buildSources {
			if carriers[b.name] != nil {
				matched = append(matched, BlueprintResourceRef{Kind: string(BlueprintResourceBuildSource), Name: b.name})
			}
		}
	}
	return matched, nil
}

// CreateBlueprint creates a new Git-connected Blueprint instance by fetching
// the manifest from Git, validating it, applying the stack, and recording an
// initial sync run.
func (s *Service) CreateBlueprint(ctx context.Context, ownerID string, req CreateBlueprintRequest) (BlueprintView, error) {
	if ownerID != "" {
		ctx = core.WithWorkspace(ctx, ownerID)
	}
	// The create's one row is written once the Blueprint has applied, naming
	// it: a create refused by the fetch, the compile, a check or the apply
	// records none, while a denial is still recorded here (w4/679).
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return BlueprintView{}, err
	}
	if req.invalid != nil {
		return BlueprintView{}, req.invalid
	}
	if s.Blueprints == nil {
		return BlueprintView{}, ErrBlueprintsUnavailable
	}
	var err error
	req.Name, err = core.TrimmedLabel(req.Name)
	if err != nil {
		return BlueprintView{}, err
	}
	tenantID := s.resolveTenantID(ctx)

	if s.GitFetcher == nil {
		return BlueprintView{}, ErrBlueprintFetchUnavailable
	}
	mode, err := blueprintExistingResourcesMode(req.ExistingResources)
	if err != nil {
		return BlueprintView{}, err
	}
	if req.ResourceSuffix != "" && (mode != store.BlueprintExistingCreateNew || !store.ValidBlueprintResourceSuffix(req.ResourceSuffix)) {
		return BlueprintView{}, fmt.Errorf("%w: resourceSuffix is four lowercase letters or digits and applies only to existingResources create_new", core.ErrBadRequest)
	}
	req.Repo = strings.TrimSpace(req.Repo)
	if req.Repo != "" && !store.ValidRepo(req.Repo) {
		return BlueprintView{}, fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
	}
	if req.Branch, err = s.blueprintBranch(ctx, tenantID, req.Repo, req.Branch); err != nil {
		return BlueprintView{}, blueprintBranchError(err, req.Repo)
	}
	contents, commitSHA, discoveredPath, err := discoverBlueprintFile(ctx, s.GitFetcher, tenantID, req.Repo, req.Branch, req.Path)
	if err != nil {
		return BlueprintView{}, blueprintCreateFetchError(err, req.Repo)
	}
	req.Path = discoveredPath
	ctx = withGitFile(ctx)

	// A create is a new Blueprint, whatever else tracks this file (w8/m153;
	// Render: "You can create multiple Blueprints from a single YAML file").
	// The one reuse is a retry: a create whose apply failed left its row, and
	// repeating it continues there, with that row's suffix, instead of
	// leaving a second half-made Blueprint beside the first. The fetch above
	// is read-only, which is why the lookup sits after it: the path a create
	// lands on is the DISCOVERED one.
	retryOf, suffix := "", ""
	switch retry, err := s.Blueprints.BlueprintCreateRetry(ctx, tenantID, req.Repo, req.Branch, req.Path, mode); {
	case err == nil:
		// The names a caller reviewed are the ones it gets: a suffix that is
		// not the retried Blueprint's would silently be replaced by it.
		if req.ResourceSuffix != "" && req.ResourceSuffix != retry.ResourceSuffix {
			return BlueprintView{}, fmt.Errorf("%w: this create continues Blueprint %s, whose resources use the suffix %q, not %q; preview again and retry",
				core.ErrConflict, ids.BlueprintPublicID(retry.ID), retry.ResourceSuffix, req.ResourceSuffix)
		}
		retryOf, suffix = retry.ID, retry.ResourceSuffix
	case !errors.Is(err, store.ErrNotFound):
		// Fail closed. An unreadable blueprint table must not be read as "a
		// new Blueprint", which would leave a duplicate beside a failed one.
		return BlueprintView{}, err
	case mode == store.BlueprintExistingCreateNew:
		if suffix = req.ResourceSuffix; suffix == "" {
			suffix = store.NewNameSuffix()
		}
	}
	// A retry keeps the name its Blueprint already has (admission writes a
	// retried row's manifest only), so only a new Blueprint is named here.
	if retryOf == "" {
		if req.Name, err = s.newBlueprintName(ctx, tenantID, req.Name, req.Repo, suffix); err != nil {
			return BlueprintView{}, err
		}
	}

	prepareReq := DeployRequest{
		Repo: req.Repo, Branch: req.Branch, ContainingSource: true, Manifest: contents,
		EnvVarValues: req.EnvVarValues, resourceSuffix: suffix, acceptDeclaredServicePrompts: true,
	}
	preflight := s.newWorkspaceSnapshot(ctx)
	parsed, ir, parseErr := s.compileStack(ctx, prepareReq, retryOf, preflight)
	if parseErr != nil {
		return BlueprintView{}, parseErr
	}
	if err := s.requireBlueprintBuildSourceKeyGrants(ctx, parsed); err != nil {
		return BlueprintView{}, err
	}
	if err := s.requireStackBilling(ctx, parsed, preflight, nil); err != nil {
		return BlueprintView{}, err
	}
	plan, _, err := s.blueprintActionPlan(ctx, ir, parsed, "", preflight)
	if err != nil {
		return BlueprintView{}, err
	}
	// The per-service create checks the apply would run first, now, so a
	// manifest `blueprints validate` refuses answers 400 with no row behind it
	// (w8/166) instead of leaving an auto-syncing Blueprint in error.
	checked := parsed
	if err := s.resolveBlueprintRegistryCredentials(ctx, &checked); err != nil {
		return BlueprintView{}, err
	}
	if err := s.validateBlueprintServices(core.WithRequestMemo(ctx), checked, preflight); err != nil {
		return BlueprintView{}, err
	}
	if err := s.refuseStackCreates(ctx, checked, plan.Actions, preflight); err != nil {
		return BlueprintView{}, err
	}
	// One manager per resource, asked before anything is recorded: the apply
	// asks again under the claim it then holds.
	if err := s.refuseUnconfirmedTakeover(ctx, retryOf, req.Confirm, checked, preflight); err != nil {
		return BlueprintView{}, err
	}
	// So is reaching a datastore or a protected environment the caller may
	// not, or placing a resource in one: the apply asks again, but a refusal
	// here leaves no Blueprint behind.
	if err := s.requireBlueprintReach(ctx, checked, retryOf, preflight); err != nil {
		return BlueprintView{}, err
	}
	// And so is whatever else the apply refuses before its first write. The
	// request names no repo, so that no other Blueprint of this file stands in
	// for a new one (deployRegistration), and no actions, whose creates were
	// asked above.
	if _, _, err := s.deployParsedStackPreflight(ctx, DeployRequest{BlueprintID: retryOf, Confirm: req.Confirm}, checked, preflight); err != nil {
		return BlueprintView{}, err
	}

	// Admission claims the initial apply and records its run atomically (w8/m37
	// t002): a failed admission blocks every workload side effect, and a
	// create of the same file that is already applying loses with the
	// documented busy conflict.
	now := s.Now().UTC()
	b, run, err := s.Blueprints.AdmitBlueprintCreate(ctx, store.Blueprint{
		TenantID:          tenantID,
		Name:              req.Name,
		Repo:              req.Repo,
		Branch:            req.Branch,
		Path:              req.Path,
		AutoSync:          !s.repoPushesUnreachable(ctx, tenantID, req.Repo),
		Manifest:          contents,
		ExistingResources: mode,
		ResourceSuffix:    suffix,
	}, store.BlueprintSync{
		CommitID:      commitSHA,
		CommitMessage: s.blueprintCommitMessage(ctx, tenantID, req.Repo, commitSHA),
		State:         store.BlueprintSyncStateRunning,
		StartedAt:     now,
	}, retryOf)
	if err != nil {
		if isBlueprintBusy(err) {
			return BlueprintView{}, errBlueprintSyncBusy("a create of this Blueprint file is already running in this workspace; retry after it settles")
		}
		return BlueprintView{}, err
	}

	// The first sync's page lists what the create planned (w3/m678).
	s.recordBlueprintSyncPlan(ctx, run.ID, plan.Actions)
	prepareReq.Confirm = req.Confirm
	prepareReq.BlueprintID = b.ID
	prepareReq.BlueprintGeneration = b.ExecutionGeneration
	prepareReq.BlueprintRunID = run.ID
	prepareReq.plannedActions = plan.Actions
	// The apply reads the workspace again: admission serializes this
	// Blueprint's applies, and one admitted before it may have created a
	// resource since the plan read them.
	snap := s.newWorkspaceSnapshot(ctx)
	_, applyErr := s.deployParsedStack(ctx, prepareReq, parsed, snap)

	b, cerr := s.completeAdmittedSync(ctx, b, run, applyErr, "create")
	if cerr != nil {
		return BlueprintView{}, answerStoppedApply(cerr)
	}
	s.RecordAllowedWrite(ctx, "apps.CreateBlueprint", core.RelCanCreate, cmp.Or(b.TenantID, core.DefaultTenant),
		core.BlueprintTarget(ids.BlueprintPublicID(b.ID)), b.Name)
	// The apply succeeded, so its last write, the ownership stamp, left snap
	// as the apply left the workspace.
	v := s.blueprintView(ctx, b)
	v.Resources = s.resolveBlueprintResourcesFromIR(ctx, b, ir, snap)
	return v, nil
}

// newBlueprintName is the name a one-step create gives a new Blueprint. Render
// keeps names unique among approved Blueprints, which its own create and the
// approval already enforce here; this create did not, so two copies of one
// file both took the repository's name (w8/250). A name the caller sent is
// refused when it is taken. A create that sends none gets the default, and is
// refused only when no default is free.
func (s *Service) newBlueprintName(ctx context.Context, tenantID, name, repo, suffix string) (string, error) {
	if name == "" {
		raw := repoName(repo)
		base := fitBlueprintLabel(raw, "")
		if base == "" {
			if _, err := core.CheckLabel("name", raw); err != nil {
				return "", err
			}
			return "", errBlueprintNameTaken(raw)
		}
		free, err := s.defaultBlueprintName(ctx, tenantID, base, suffix)
		if err != nil {
			return "", err
		}
		if free == "" {
			return "", errBlueprintNameTaken(base)
		}
		return free, nil
	}
	taken, err := s.blueprintNameTaken(ctx, tenantID, name, "")
	if err != nil {
		return "", err
	}
	if taken {
		return "", errBlueprintNameTaken(name)
	}
	return name, nil
}

// defaultBlueprintNameTries bounds the numbered names defaultBlueprintName
// tries for a Blueprint that has no resource suffix.
const defaultBlueprintNameTries = 20

// fitBlueprintLabel keeps a derived Blueprint name within core.CheckLabel's
// bounds (no control characters or line separators, at most core.MaxLabelLength
// runes once trimmed) while keeping tail intact. Returns "" when base holds no
// valid label characters or tail leaves no room for base.
func fitBlueprintLabel(base, tail string) string {
	var clean strings.Builder
	for _, r := range base {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			continue
		}
		clean.WriteRune(r)
	}
	b := strings.TrimSpace(clean.String())
	if b == "" {
		return ""
	}
	maxBase := core.MaxLabelLength - utf8.RuneCountInString(tail)
	if maxBase <= 0 {
		return ""
	}
	if utf8.RuneCountInString(b) > maxBase {
		b = strings.TrimSpace(string([]rune(b)[:maxBase]))
		if b == "" {
			return ""
		}
	}
	return b + tail
}

// defaultBlueprintName is the free name nearest base, the name a new
// Blueprint would otherwise take (the repository's, for a create that names
// none): base itself, or, when an approved Blueprint already has that, base
// with the Blueprint's resource suffix, which is how copies of one file are
// told apart (w8/m153). A Blueprint without a suffix (adopt) gets the first
// free of `<base>-2`, `<base>-3`, …. Every candidate stays within
// core.CheckLabel bounds; returns "" when none is free.
func (s *Service) defaultBlueprintName(ctx context.Context, tenantID, base, suffix string) (string, error) {
	var candidates []string
	add := func(tail string) {
		if c := fitBlueprintLabel(base, tail); c != "" {
			candidates = append(candidates, c)
		}
	}
	add("")
	if suffix != "" {
		add("-" + suffix)
	} else {
		for n := 2; n <= defaultBlueprintNameTries; n++ {
			add(fmt.Sprintf("-%d", n))
		}
	}
	for _, candidate := range candidates {
		taken, err := s.blueprintNameTaken(ctx, tenantID, candidate, "")
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", nil
}

// BlueprintNameExists reports whether another live, approved Blueprint in the
// workspace already has name (case-insensitive, trimmed), matching
// UpdateBlueprint's uniqueness rule (w3/140). When blueprintID is set (exs- or
// blp- form), that Blueprint is excepted and the check runs in its workspace.
func (s *Service) BlueprintNameExists(ctx context.Context, ownerID, name, blueprintID string) (bool, error) {
	ctx, blueprintID, err := s.blueprintRequestScope(ctx, AuditVerbBlueprintNameExists, core.RelCanView, blueprintID, ownerID)
	if err != nil {
		return false, err
	}
	tenantID := s.resolveTenantID(ctx)
	if blueprintID != "" {
		b, err := s.Blueprints.GetBlueprint(ctx, blueprintID, tenantID)
		if err != nil {
			return false, store.MapError(err)
		}
		// A Blueprint awaiting its first approval is renamed freely at save
		// time: UpdateBlueprint skips the taken-name check for status created
		// and approval refuses instead, so the live check reports free for it
		// too rather than blocking a rename the save accepts (w3/140).
		if b.Status == store.BlueprintStatusCreated {
			return false, nil
		}
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || tenantID == "" {
		return false, nil
	}
	return s.blueprintNameTaken(ctx, tenantID, trimmed, blueprintID)
}

// blueprintNameTaken reports whether an approved Blueprint in the workspace,
// other than exceptID, has name. Without a store there are no Blueprints.
func (s *Service) blueprintNameTaken(ctx context.Context, tenantID, name, exceptID string) (bool, error) {
	if s.Blueprints == nil {
		return false, nil
	}
	return s.Blueprints.BlueprintNameTaken(ctx, tenantID, strings.TrimSpace(name), exceptID)
}

// completeAdmittedSync commits the terminal state of an admitted run together
// with the status projected from the current row (w8/m37 t002/t005), and maps
// the outcome to the verb's return. applyErr is the apply outcome (nil on
// success); recordVerb names the verb for completion-persistence failures
// ("sync"/"create"). A fenced completion is never reported as success: on a
// failed apply the apply error is returned, on a successful apply the fencing
// error is.
func (s *Service) completeAdmittedSync(ctx context.Context, b store.Blueprint, run store.BlueprintSync, applyErr error, recordVerb string) (store.Blueprint, error) {
	state := store.BlueprintSyncStateSuccess
	if applyErr != nil {
		state = store.BlueprintSyncStateError
	}
	completedAt := s.Now().UTC()
	updated, err := s.Blueprints.CompleteBlueprintSync(ctx, b.ID, b.TenantID, run.ID, run.ExecutionGeneration, state, completedAt, errMsgPtr(applyErr))
	if err != nil {
		if isBlueprintBusy(err) {
			if applyErr != nil {
				return b, applyErr
			}
			return b, errBlueprintSyncBusy("this sync no longer owns blueprint execution (superseded or disconnected); start a new sync")
		}
		return b, fmt.Errorf("blueprint %s: record completion: %w", recordVerb, err)
	}
	if applyErr != nil {
		return updated, applyErr
	}
	return updated, nil
}

// GetBlueprintByID returns a single blueprint by its opaque id.
func (s *Service) GetBlueprintByID(ctx context.Context, bpID, ownerID string) (BlueprintView, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanView, bpID, ownerID)
	if err != nil {
		return BlueprintView{}, err
	}
	tenantID := s.resolveTenantID(ctx)
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID)
	if err != nil {
		return BlueprintView{}, store.MapError(err)
	}
	v := s.blueprintView(ctx, b)
	v.Resources, err = s.resolveBlueprintResources(ctx, b)
	return v, err
}

// ListBlueprints returns all non-disconnected blueprints for a workspace.
func (s *Service) ListBlueprints(ctx context.Context, ownerID string) ([]BlueprintView, error) {
	if ownerID != "" {
		ctx = core.WithWorkspace(ctx, ownerID)
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	return s.listBlueprintsAuthorized(ctx)
}

func (s *Service) listBlueprintsAuthorized(ctx context.Context) ([]BlueprintView, error) {
	if s.Blueprints == nil {
		return nil, ErrBlueprintsUnavailable
	}
	tenantID := s.resolveTenantID(ctx)
	if tenantID == "" {
		return []BlueprintView{}, nil
	}
	bs, err := s.Blueprints.ListBlueprints(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	views := make([]BlueprintView, len(bs))
	for i, b := range bs {
		views[i] = toBlueprintView(b)
	}
	if len(views) > 0 && !s.canReadManifest(ctx) {
		for i := range views {
			views[i].Manifest = ""
		}
	}
	return views, nil
}

// listApprovedBlueprintViews is Render's REST GET /blueprints list: the
// workspace's Blueprints whose first sync was approved. A Blueprint still
// awaiting its first approval (created) is left out, as render-mcp-server
// #245 documents for the list_blueprints tool that passes Render's REST page
// through unfiltered; get_blueprint, GraphQL blueprints and the dashboard,
// which shows it on its Blueprints page as Render's does, still read it.
func (s *Service) listApprovedBlueprintViews(ctx context.Context, ownerID string) ([]BlueprintView, error) {
	views, err := s.ListBlueprints(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(views, func(v BlueprintView) bool { return v.Status == store.BlueprintStatusCreated }), nil
}

// pageLimit is list_blueprints' page size: limit, or 20 when it is absent.
func (in listBlueprintsArgs) pageLimit() (int, error) {
	if in.Limit == nil {
		return core.DefaultPageLimit, nil
	}
	if limit := *in.Limit; limit >= 1 && limit <= core.MaxPageLimit {
		return limit, nil
	}
	return 0, core.BadRequestSentence("limit must be an integer from 1 to 100") // upstream's sentence alone (w5/207)
}

// listApprovedBlueprints is MCP list_blueprints' page (render-mcp-server
// #245): REST's approved Blueprints as Render's blueprint objects, at most
// limit (1-100, default 20) after cursor. Authorizes workspace view before
// validating either so unauthorized callers receive 403 instead of 400
// (w9/m801, w31/485). The limit is the handler's own refusal, and answers
// before the cursor's, which the handler relays from its REST list (read live
// 2026-12-28, w6/476).
func (s *Service) listApprovedBlueprints(ctx context.Context, in listBlueprintsArgs) ([]renderBlueprint, error) {
	if ownerID := core.NamedWorkspace(ctx); ownerID != "" {
		ctx = core.WithWorkspace(ctx, ownerID)
	}
	if err := s.AuthorizeAs(ctx, "apps.ListBlueprints", core.RelCanView); err != nil {
		return nil, err
	}
	limit, err := in.pageLimit()
	if err != nil {
		return nil, err
	}
	if err := core.CheckBareCursor(in.Cursor, nil, ids.Blueprint); err != nil {
		return nil, mcputil.RelayedRefusal(err)
	}
	views, err := s.listBlueprintsAuthorized(ctx)
	if err != nil {
		return nil, err
	}
	approved := slices.DeleteFunc(views, func(v BlueprintView) bool { return v.Status == store.BlueprintStatusCreated })
	page := core.StablePage(approved, ids.BlueprintPublicID(in.Cursor), limit, true,
		func(v BlueprintView) string { return v.ID })
	out := make([]renderBlueprint, len(page))
	for i, v := range page {
		out[i] = toRenderBlueprint(v)
	}
	return out, nil
}

// blueprintView is b as a Blueprint answer shows it to this caller: the
// stored manifest only when canReadManifest admits them. Get and every write
// that answers with the Blueprint (create, update, sync) share it, so a
// caller refused the manifest on a read is not handed it by a write
// (w34-routine/255).
func (s *Service) blueprintView(ctx context.Context, b store.Blueprint) BlueprintView {
	v := toBlueprintView(b)
	if !s.canReadManifest(ctx) {
		v.Manifest = ""
	}
	return v
}

// canReadManifest is the one place the raw-manifest sensitivity rule lives:
// the stored manifest is the same private repository content PreviewBlueprint
// gates on RelCanViewSensitive, and its envVars may carry literal values the
// env-vars API protects behind the same relation — serving it at can_view
// would be a read-around of both (codex r7 #11). Every Blueprint answer
// blanks Manifest for callers below that role (blueprintView, and list);
// blueprint metadata stays viewer-readable.
func (s *Service) canReadManifest(ctx context.Context) bool {
	// Can would ride a stale positive, and Authorize would fail the whole read.
	// Get/list blank Manifest instead: metadata stays viewer-readable (codex
	// round-15 #4). A scoped API key needs the env-var values read too, as a
	// preview does (w9/m496).
	return s.readsSensitiveEnv(ctx, core.KeyServicesEnv)
}

// readsSensitiveEnv is a fresh can_view_sensitive plus, for a scoped key,
// the env view action names.
func (s *Service) readsSensitiveEnv(ctx context.Context, action core.KeyAction) bool {
	if granted, err := s.KeyGrantAllows(ctx, action); err != nil || !granted {
		return false
	}
	return s.AuthorizeFresh(ctx, core.RelCanViewSensitive) == nil
}

// canReadEnvValues reports whether the caller may read the env values a
// Blueprint plan compares a file's literals with: a service's under
// canReadManifest's rule, or (buildSource) a build source's, which takes its
// own key grant. A Blueprint's own Git-triggered sync has no caller to tell,
// and compares as before (w34-routine/219).
func (s *Service) canReadEnvValues(ctx context.Context, buildSource bool) bool {
	switch {
	case core.BlueprintSync(ctx):
		return true
	case buildSource:
		return s.readsSensitiveEnv(ctx, core.KeyBuildSourcesEnv)
	}
	return s.canReadManifest(ctx)
}

// SyncBlueprint re-applies the blueprint by id. reviewed is optional (w8/m41):
// when non-nil with CommitID set, the apply pins that revision and never
// re-resolves the branch tip; omit for HEAD-resolve (auto-sync / old clients).
func (s *Service) SyncBlueprint(ctx context.Context, bpID, ownerID, bexYAML, confirm string, reviewed *ReviewedBlueprintSource) (SyncBlueprintResult, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanCreate, bpID, ownerID)
	if err != nil {
		return SyncBlueprintResult{}, err
	}
	tenantID := s.resolveTenantID(ctx)
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID)
	if err != nil {
		return SyncBlueprintResult{}, store.MapError(err)
	}
	// A Blueprint created through Render's plan-then-approve flow (w2/m256)
	// applies only by approving its plan, which is also where the plan's
	// manual env var values are supplied. A manual sync would skip both.
	if b.Status == store.BlueprintStatusCreated {
		return SyncBlueprintResult{}, core.NewConflictError(BlueprintAwaitingApprovalCode,
			"this Blueprint is waiting for its planned sync to be approved; approve it (or plan a new sync) instead of syncing",
			map[string]any{"blueprintId": ids.BlueprintPublicID(b.ID)})
	}
	return s.runSync(ctx, b, bexYAML, confirm, reviewed, nil)
}

// BlueprintAwaitingApprovalCode refuses a manual sync of a Blueprint that has
// not had a planned sync approved yet.
const BlueprintAwaitingApprovalCode = "BLUEPRINT_AWAITING_APPROVAL"

// runSync is the shared sync engine: admits the apply, pulls-from-repo or uses
// the supplied/stored manifest, applies the stack, and commits status +
// lastSyncAt together with the run's terminal state.
// prepareSyncManifest validates one candidate manifest and stages it as the
// blueprint's syncing manifest under the admitted generation. Both sync
// sources — a caller-supplied YAML and a git-fetched file — run the identical
// compile → action-plan → billing-gate preflight, and then the apply's own
// (deployParsedStackPreflight), before anything is persisted, so a manifest that
// cannot be applied never becomes the stored one. Only the manifest (the
// sync-owned field) is written: current name/path/autoSync settings survive the
// sync (w8/m37 t005). branch is the one the manifest was read from, which the
// services on the Blueprint's repo inherit: the Blueprint's, or an approved
// plan's own (w32/074).
//
// It also returns the plan's actions, which the run records for its page
// (w3/m678).
func (s *Service) prepareSyncManifest(ctx context.Context, b store.Blueprint, branch string, run store.BlueprintSync, manifest, confirm string, envVarValues map[string]string, snap *workspaceSnapshot) (store.Blueprint, *parsedStack, []BlueprintPlanAction, error) {
	parsed, ir, err := s.compileStack(ctx, DeployRequest{
		Repo: b.Repo, Branch: branch, ContainingSource: true, Manifest: manifest,
		EnvVarValues: envVarValues, resourceSuffix: b.ResourceSuffix, blueprintUpdate: blueprintUpdate(b),
	}, b.ID, snap)
	if err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	if err := s.requireBlueprintBuildSourceKeyGrants(ctx, parsed); err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	// Planned for this Blueprint, as validation plans it: a group renamed
	// outside the file plans the update that renames it back, and a declared
	// name another group has taken is refused here, before the manifest is
	// staged (w34-routine/305).
	plan, _, err := s.blueprintActionPlan(ctx, ir, parsed, b.ID, snap)
	if err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	// The billing gate reads the plan: under enforcement only a sync that
	// adds nothing billed applies (stackShedsOnly, w5/229).
	if err := s.requireStackBilling(ctx, parsed, snap, plan.Actions); err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	// So is reaching a datastore or a protected environment the caller, or a
	// push, may not, or placing a resource in one, as a create asks before
	// admission: the apply asks again under its claim.
	if err := s.requireBlueprintReach(ctx, parsed, b.ID, snap); err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	// And so is whatever else the apply refuses before its first write.
	if _, _, err := s.deployParsedStackPreflight(ctx, DeployRequest{BlueprintID: b.ID, Confirm: confirm, currentActions: plan.Actions}, parsed, snap); err != nil {
		return store.Blueprint{}, nil, nil, err
	}
	staged, err := s.Blueprints.StageBlueprintManifest(ctx, b.ID, b.TenantID, run.ExecutionGeneration, run.ID, manifest)
	if err != nil {
		if isBlueprintBusy(err) {
			return store.Blueprint{}, nil, nil, errBlueprintSyncBusy("this sync no longer owns blueprint execution (superseded or disconnected); start a new sync")
		}
		return store.Blueprint{}, nil, nil, err
	}
	return staged, &parsed, plan.Actions, nil
}

// failSync records a failed attempt for an existing Blueprint and returns the
// source error (w8/m36 t004, w8/m37 t002). The run is inserted directly in its
// terminal error state — one statement, so a process dying mid-report cannot
// strand a running row. Source, validation, and admission-contention failures
// terminate in sync history with their sanitized reason instead of vanishing
// before any run is recorded. No workload mutation happens here; when the
// store itself is unavailable the source error is returned without promising
// a history row.
func (s *Service) failSync(ctx context.Context, b store.Blueprint, commitSHA string, startedAt time.Time, srcErr error, reason BlueprintPreviewReason) (SyncBlueprintResult, error) {
	completedAt := s.Now().UTC()
	_, _ = s.Blueprints.InsertBlueprintSync(ctx, store.BlueprintSync{
		BlueprintID:   b.ID,
		CommitID:      commitSHA,
		CommitMessage: s.blueprintCommitMessage(ctx, b.TenantID, b.Repo, commitSHA),
		State:         store.BlueprintSyncStateError,
		StartedAt:     startedAt,
		CompletedAt:   &completedAt,
		ErrorMessage:  errMsgPtr(srcErr),
		FailureReason: string(reason),
	})
	return SyncBlueprintResult{}, srcErr
}

// Automatic delivery is a wake-up for the current branch, not a manual
// reviewed-commit pin. Its durable claim also fences admission and each later
// mutation through the existing Blueprint execution authority.
func (s *Service) runSync(ctx context.Context, b store.Blueprint, bexYAML, confirm string, reviewed *ReviewedBlueprintSource, auto *store.BlueprintAutoSyncIntent) (SyncBlueprintResult, error) {
	tenantID := b.TenantID
	// w1/m69: a sync that cannot name the workspace it acts in must refuse
	// rather than apply identity-less (ErrBlueprintSyncWorkspaceUnresolved's
	// doc has the why). Store-off mode is unaffected: there is no tenant to
	// resolve and one shared namespace by design. The refusal also covers the
	// acting/named-conflict programming error, which Tenant collapses into
	// ok=false alongside a plain unresolved workspace.
	if s.Workspace != nil {
		if _, ok := s.Tenant(ctx); !ok {
			return SyncBlueprintResult{}, ErrBlueprintSyncWorkspaceUnresolved
		}
	}
	if auto != nil {
		if b.Repo == "" {
			return SyncBlueprintResult{}, fmt.Errorf("%w: automatic Blueprint sync requires a Git source", core.ErrBadRequest)
		}
		if err := s.Blueprints.AssertBlueprintAutoSyncIntent(ctx, auto.ID, auto.ClaimGeneration); err != nil {
			return SyncBlueprintResult{}, errBlueprintExecutionLost()
		}
	}
	now := s.Now().UTC()
	// An empty reviewed source is no pin: the adapters send one when the caller
	// left every field out (syncBlueprintAsSent).
	if reviewed != nil && reviewed.CommitID == "" && reviewed.Repo == "" && reviewed.Path == "" {
		reviewed = nil
	}
	// src is the source this run reads and compiles: the Blueprint's settings,
	// except for an approved plan, which applies the path and branch it was
	// planned from. Render's approve does ("Updating does not change a sync
	// that is waiting for approval, so approve could still apply a sync planned
	// from the previous branch or path", the pinned CLI's NewUpdateOut). The
	// Blueprint keeps the settings the update saved (w32/074).
	src := b
	if reviewed != nil && reviewed.PlannedRunID != "" {
		src.Path, src.Branch = reviewed.Path, cmp.Or(reviewed.Branch, b.Branch)
	}
	var source runSyncSource
	if result, err := s.runSyncReadSource(ctx, b, src, bexYAML, reviewed, auto, now, &source); err != nil {
		return result, err
	}
	ctx, commitSHA, manifest, useStored := source.ctx, source.commitSHA, source.manifest, source.useStored
	var prepared *parsedStack
	// planned is what the apply plans to do, which the run records for its
	// page (w3/m678).
	var planned []BlueprintPlanAction

	// Admission claims the active apply and records its run atomically (w8/m37
	// t002): at most one admitted apply per Blueprint across replicas, and a
	// failed admission blocks every workload side effect below. A competing
	// live claim loses with the documented busy conflict (recorded in history);
	// a disconnect that lands first fences here the same way.
	run := store.BlueprintSync{CommitID: commitSHA, CommitMessage: s.blueprintCommitMessage(ctx, tenantID, src.Repo, commitSHA),
		State: store.BlueprintSyncStateRunning, StartedAt: now}
	var envVarValues map[string]string
	if reviewed != nil {
		run.ID, envVarValues = reviewed.PlannedRunID, reviewed.EnvVarValues
		if reviewed.PlannedRunID != "" {
			ctx = withPlannedApply(ctx)
		}
	}
	var admitted store.Blueprint
	var err error
	if auto != nil {
		run.Note = fmt.Sprintf("Automatic delivery accepted commit %s; consumed current branch commit %s.", auto.CommitSHA, commitSHA)
		admitted, run, err = s.Blueprints.AdmitBlueprintAutoSyncRun(ctx, *auto, b, run)
	} else {
		admitted, run, err = s.Blueprints.AdmitBlueprintSyncRun(ctx, b.ID, tenantID, run)
	}
	if err != nil {
		if isBlueprintBusy(err) {
			return s.failSync(ctx, b, commitSHA, now, errBlueprintSyncBusy("another sync is already running for this blueprint; retry after it settles"), "")
		}
		if auto != nil {
			return SyncBlueprintResult{}, &blueprintAutoSyncRetry{err: err}
		}
		return SyncBlueprintResult{}, err
	}
	b = admitted
	// The admitted sync's reads until it writes a resource share one snapshot;
	// staging writes only the store.
	snap := s.newWorkspaceSnapshot(ctx)

	// settleStage terminates an admitted run whose manifest could not be staged
	// (preflight refusal, or a lost fence on the legacy path) without touching
	// Blueprint status or settings (w8/m37 t005), releasing the claim. The
	// proximate error is what the caller can act on; a settle-persistence
	// failure is best-effort (the recovery sweep bounds a leaked claim).
	settleStage := func(stageErr error, reason BlueprintPreviewReason) (SyncBlueprintResult, error) {
		completedAt := s.Now().UTC()
		_ = s.Blueprints.FailAdmittedSync(ctx, b.ID, tenantID, run.ID, run.ExecutionGeneration, completedAt, errMsgPtr(stageErr), string(reason))
		return SyncBlueprintResult{}, stageErr
	}
	if auto != nil {
		// A slow immutable fetch may have finished after the branch moved. The
		// admitted execution serializes applies, so revalidate before staging
		// or any workload mutation. A retry resolves the new head afresh.
		head, err := s.GitFetcher.ResolveBlueprintCommit(ctx, tenantID, b.Repo, b.Branch)
		if err != nil {
			refusal := blueprintCreateFetchError(err, b.Repo)
			reason, failure := BlueprintPreviewReason(refusal.Code), blueprintFetchFailure(refusal)
			if RetryableBlueprintFetch(reason) {
				return settleStage(&blueprintAutoSyncRetry{err: failure}, reason)
			}
			return settleStage(failure, reason)
		}
		if head != commitSHA {
			return settleStage(&blueprintAutoSyncRetry{err: core.ConflictSentence("automatic Blueprint source advanced before apply; retry current branch")}, "")
		}
	}
	if useStored {
		// Legacy non-Git rows apply the stored manifest: staging records the
		// same bytes and marks the admitted apply syncing under the fence.
		staged, err := s.Blueprints.StageBlueprintManifest(ctx, b.ID, tenantID, run.ExecutionGeneration, run.ID, b.Manifest)
		if err != nil {
			if isBlueprintBusy(err) {
				err = errBlueprintSyncBusy("this sync no longer owns blueprint execution (superseded or disconnected); start a new sync")
			}
			return settleStage(err, "")
		}
		b = staged
	} else {
		staged, parsed, actions, err := s.prepareSyncManifest(ctx, b, src.Branch, run, manifest, confirm, envVarValues, snap)
		if err != nil {
			return settleStage(err, "")
		}
		b, prepared, planned = staged, parsed, actions
	}

	deployReq := DeployRequest{
		BlueprintID:         b.ID,
		BlueprintGeneration: b.ExecutionGeneration,
		BlueprintRunID:      run.ID,
		Repo:                b.Repo,
		Branch:              src.Branch,
		ContainingSource:    true,
		Manifest:            b.Manifest,
		Confirm:             confirm,
		EnvVarValues:        envVarValues,
		resourceSuffix:      b.ResourceSuffix,
		blueprintUpdate:     blueprintUpdate(admitted),
	}
	var applyErr error
	if prepared == nil {
		parsed, ir, err := s.compileStack(ctx, deployReq, b.ID, snap)
		applyErr = err
		if applyErr == nil {
			prepared = &parsed
			var plan BlueprintPlan
			plan, _, applyErr = s.blueprintActionPlan(ctx, ir, parsed, b.ID, snap)
			planned = plan.Actions
		}
	}
	baseline := []BlueprintResource{}
	var stack StackResult
	if applyErr == nil {
		var detached []blueprintDetachment
		if detached, err = s.blueprintDetachments(ctx, b.TenantID, b.ID, *prepared, func() (*blueprintActionResolver, error) {
			// The apply resolves through the same manifest the plan did: an
			// empty parsed stack leaves buildSources unloaded, so a dropped
			// build source the plan names never resolves here and vanishes
			// from the sync's note and detachedResources.
			return newBlueprintActionResolver(ctx, s, *prepared, snap)
		}); err != nil {
			return settleStage(err, "")
		}
		// The plan already lists each detach action (blueprintActionPlan
		// with this Blueprint's id); these are the note's and the result's.
		baseline = make([]BlueprintResource, 0, len(detached))
		for _, resource := range detached {
			baseline = append(baseline, resource.BlueprintResource)
		}
		// An approved plan already carries the actions it was approved with,
		// so action_states stays parallel to that stored plan (w3/136).
		if reviewed == nil || reviewed.PlannedRunID == "" {
			s.recordBlueprintSyncPlan(ctx, run.ID, planned)
			deployReq.plannedActions = planned
		} else if len(reviewed.plannedActions) > 0 {
			deployReq.plannedActions = reviewed.plannedActions
		} else {
			deployReq.plannedActions = planned
		}
		// The creates are previewed on the plan made now, an approved one's
		// included: what exists may have changed since it was approved.
		deployReq.currentActions = planned
		stack, applyErr = s.deployParsedStack(ctx, deployReq, *prepared, snap)
	}

	b, cerr := s.completeAdmittedSync(ctx, b, run, applyErr, "sync")
	if prepared != nil {
		// Nobody answers a push or a manual sync of a Blueprint still being
		// set up, and no later sync asks once this one has applied the file.
		stack.RequiredManualEnvVars = s.unsetManualEnvVars(ctx, *prepared, planned, envVarValues, cerr != nil)
	}
	notes := core.Filter([]string{run.Note, unsetManualEnvVarsNote(stack.RequiredManualEnvVars)}, func(note string) bool { return note != "" })
	if cerr != nil {
		var stopped *stoppedApplyError
		if errors.As(cerr, &stopped) {
			stopped.unset = stack.RequiredManualEnvVars
		}
		if len(stack.RequiredManualEnvVars) > 0 {
			if err := s.Blueprints.SetBlueprintSyncNote(context.WithoutCancel(ctx), run.ID, strings.Join(notes, "\n")); err != nil {
				log.Printf("blueprint sync %s: recording its note failed: %v", run.ID, err)
			}
		}
		return SyncBlueprintResult{}, answerStoppedApply(cerr)
	}
	if len(baseline) > 0 {
		names := make([]string, 0, len(baseline))
		for _, resource := range baseline {
			names = append(names, fmt.Sprintf("%s %q (%s)", resource.Type, resource.Name, resource.ID))
		}
		notes = append(notes, "Detached from this blueprint: "+strings.Join(names, ", ")+". These resources continue running and may incur charges.")
	}
	if note := strings.Join(notes, "\n"); note != run.Note {
		if err := s.Blueprints.SetBlueprintSyncNote(ctx, run.ID, note); err != nil {
			return SyncBlueprintResult{}, fmt.Errorf("sync applied but recording its note failed: %w", err)
		}
	}
	return SyncBlueprintResult{Blueprint: s.blueprintView(ctx, b), Stack: stack, DetachedResources: baseline}, nil
}

// runSyncSource is the manifest runSyncReadSource read, the commit it read it
// at, and the context it leaves.
type runSyncSource struct {
	ctx       context.Context
	commitSHA string
	manifest  string
	useStored bool
}

// runSyncReadSource reads the manifest runSync applies: the supplied one, the
// Git file at one commit, or a legacy row's stored one. A refusal comes back
// as runSync's own answer; otherwise source holds what was read.
func (s *Service) runSyncReadSource(ctx context.Context, b, src store.Blueprint, bexYAML string, reviewed *ReviewedBlueprintSource, auto *store.BlueprintAutoSyncIntent, now time.Time, source *runSyncSource) (SyncBlueprintResult, error) {
	tenantID := b.TenantID
	// Only pre-apply, retryable provider failures retain the automatic intent.
	// The public failure stays sanitized through the shared source classifier.
	failSource := func(commit string, sourceErr error) (SyncBlueprintResult, error) {
		refusal := blueprintCreateFetchError(sourceErr, src.Repo)
		if reviewed != nil {
			refusal = s.pinnedBlueprintFetchError(ctx, tenantID, src.Repo, sourceErr)
		}
		reason := BlueprintPreviewReason(refusal.Code)
		result, err := s.failSync(ctx, b, commit, now, blueprintFetchFailure(refusal), reason)
		if auto != nil && RetryableBlueprintFetch(reason) {
			return result, &blueprintAutoSyncRetry{err: err}
		}
		if auto == nil {
			// The sync history keeps the "<reason>: <sentence>" text. The caller
			// gets the answer a create gives: 503 for a GitHub that is
			// rate-limiting or unreachable, 400 for the repository, path or
			// access it can fix. The plain history error answered every one of
			// them 500 (w21/m421; production, 2026-11-08).
			return result, refusal
		}
		return result, err
	}
	var commitSHA string
	var manifest string
	// useStored covers only legacy non-Git rows (no Repo to fetch from): the
	// one path that still applies the stored manifest. A Git-backed source
	// that cannot be fetched is a failure, never an implicit reapply (w8/m36
	// t003) — the stored manifest is preserved untouched for the next attempt.
	useStored := false

	if bexYAML != "" {
		// Explicit supplied-manifest sync (the documented bex extension): no
		// Git commit is consumed, so none is claimed. A reviewed pin would
		// contradict that provenance claim (w8/m41).
		if reviewed != nil {
			return SyncBlueprintResult{}, fmt.Errorf("%w: bexYaml and reviewed commitId cannot both be set", core.ErrBadRequest)
		}
		manifest = bexYAML
	} else if b.Repo != "" {
		if s.GitFetcher == nil {
			if auto != nil {
				return SyncBlueprintResult{}, &blueprintAutoSyncRetry{err: ErrBlueprintFetchUnavailable}
			}
			return s.failSync(ctx, b, "", now, ErrBlueprintFetchUnavailable, BlueprintFetchUnavailable)
		}
		// Re-validate the stored path before the token-backed fetch (round-6
		// #14): a legacy row written before UpdateBlueprint enforced the
		// allowlist must not become an arbitrary private-file read at sync time.
		if _, pathErr := approvedBlueprintPath(src.Path); pathErr != nil {
			return s.failSync(ctx, b, "", now, pathErr, BlueprintFetchInvalidPath)
		}
		if reviewed != nil {
			// Manual sync with reviewed-source pin (w8/m41): never Resolve the
			// branch tip — fetch exactly the previewed commit. Settings that
			// drifted since review fail before any Git read or admission; an
			// approved plan's source is its own, so it never drifts.
			if matchErr := matchReviewedBlueprintSource(src, reviewed); matchErr != nil {
				// Precondition refusal — no Git read yet; do not invent a history row.
				return SyncBlueprintResult{}, matchErr
			}
			contents, fetchErr := s.GitFetcher.FetchBlueprintFileAtCommit(ctx, tenantID, src.Repo, reviewed.CommitID, src.Path)
			if fetchErr != nil {
				return failSource(reviewed.CommitID, fetchErr)
			}
			commitSHA, manifest = reviewed.CommitID, contents
		} else {
			// Resolve-then-read at one immutable commit (w8/m36 t002): the commit
			// is known before the run is recorded, and any fetch failure below
			// fails the sync without touching the stored manifest. Auto-sync and
			// callers that omit the reviewed pin keep this HEAD-resolve path.
			sha, resolveErr := s.GitFetcher.ResolveBlueprintCommit(ctx, tenantID, b.Repo, b.Branch)
			if resolveErr != nil {
				return failSource("", resolveErr)
			}
			if auto != nil && (!validGitObjectID(sha) || isZeroSHA(sha)) {
				return failSource("", errors.New("GitHub returned an invalid Blueprint source commit"))
			}
			contents, fetchErr := s.GitFetcher.FetchBlueprintFileAtCommit(ctx, tenantID, b.Repo, sha, b.Path)
			if fetchErr != nil {
				return failSource(sha, fetchErr)
			}
			commitSHA, manifest = sha, contents
		}
		ctx = withGitFile(ctx)
	} else {
		if reviewed != nil {
			return SyncBlueprintResult{}, fmt.Errorf("%w: reviewed commitId requires a Git-backed blueprint", core.ErrBadRequest)
		}
		useStored = true
	}
	*source = runSyncSource{ctx: ctx, commitSHA: commitSHA, manifest: manifest, useStored: useStored}
	return SyncBlueprintResult{}, nil
}

// ListBlueprintSyncs returns recorded sync runs for a blueprint, newest first.
// cursor is a sync id in either spelling (exe- public, bsr- durable, w2/m288).
// A plan still waiting for approval is not listed, as on Render (the store
// leaves `created` rows out, w32/077); PlannedSync reads it.
func (s *Service) ListBlueprintSyncs(ctx context.Context, bpID, ownerID, cursor string, limit int) ([]BlueprintSyncView, error) {
	return s.listBlueprintSyncs(ctx, bpID, ownerID, cursor, limit, false)
}

// listBlueprintSyncs is ListBlueprintSyncs, with, when withWaiting is set, the
// plan waiting for approval placed on the first page (GraphQL's blueprintSyncs
// field, w3/m678).
func (s *Service) listBlueprintSyncs(ctx context.Context, bpID, ownerID, cursor string, limit int, withWaiting bool) ([]BlueprintSyncView, error) {
	ctx, bpID, err := s.authorizeBlueprintSyncsList(ctx, bpID, ownerID)
	if err != nil {
		return nil, err
	}
	return s.listBlueprintSyncsFetched(ctx, bpID, cursor, limit, withWaiting)
}

// authorizeBlueprintSyncsList is the sync-history list head: it authorizes
// can_view on the blueprint before any limit argument is judged, returning
// the scoped context and storage-form id the fetched tail reads. Adapters
// run it before judging the limit so an unauthorized caller reads the authz
// refusal, never the limit's 400. The verb is explicit so every path audits
// as the listBlueprintSyncs call recorded.
func (s *Service) authorizeBlueprintSyncsList(ctx context.Context, bpID, ownerID string) (context.Context, string, error) {
	return s.blueprintScopeAs(ctx, AuditVerbListBlueprintSyncs, core.RelCanView, bpID, ownerID)
}

// listBlueprintSyncsFetched is listBlueprintSyncs for a caller the adapter
// already authorized (authorizeBlueprintSyncsList): it reads the history
// without another audit row, exactly as listBlueprintSyncs would past its own
// check.
func (s *Service) listBlueprintSyncsFetched(ctx context.Context, bpID, cursor string, limit int, withWaiting bool) ([]BlueprintSyncView, error) {
	// A sync's cursor is its id, read in Render's exe- spelling.
	if err := core.CheckBareCursor(ids.BlueprintSyncStorageID(cursor), nil, ids.BlueprintSync); err != nil {
		return nil, err
	}
	tenantID := s.resolveTenantID(ctx)
	if _, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID); err != nil {
		return nil, store.MapError(err)
	}
	limit = core.ZeroFirstThousand.PageLimitOrAbsent(limit)
	runs, err := s.Blueprints.ListBlueprintSyncs(ctx, bpID, ids.BlueprintSyncStorageID(cursor), limit)
	if err != nil {
		return nil, store.MapError(err)
	}
	out := make([]BlueprintSyncView, len(runs))
	for i, r := range runs {
		out[i] = toBlueprintSyncView(r)
	}
	if !withWaiting || cursor != "" {
		return out, nil
	}
	waiting, err := s.waitingBlueprintPlan(ctx, bpID)
	if err != nil || waiting == nil {
		return out, err
	}
	return withWaitingPlan(out, toBlueprintSyncView(*waiting), limit), nil
}

// UpdateBlueprint applies a partial update to name/autoSync/path/branch.
func (s *Service) UpdateBlueprint(ctx context.Context, bpID, ownerID string, req UpdateBlueprintRequest) (BlueprintView, error) {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanCreate, bpID, ownerID)
	if err != nil {
		return BlueprintView{}, err
	}
	tenantID := s.resolveTenantID(ctx)
	b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID)
	if err != nil {
		return BlueprintView{}, store.MapError(err)
	}
	updated, err := s.updateLoadedBlueprint(ctx, tenantID, bpID, b, req)
	if err != nil {
		return BlueprintView{}, err
	}
	return s.blueprintView(ctx, updated), nil
}

func (s *Service) updateLoadedBlueprint(ctx context.Context, tenantID, bpID string, b store.Blueprint, req UpdateBlueprintRequest) (store.Blueprint, error) {
	if req.Name == nil && req.AutoSync == nil && req.Path == nil && req.Branch == nil {
		return store.Blueprint{}, fmt.Errorf("%w: at least one of name/autoSync/path/branch must be provided", core.ErrBadRequest)
	}
	if req.Branch != nil {
		trimmed := strings.TrimSpace(*req.Branch)
		if trimmed == "" {
			return store.Blueprint{}, fmt.Errorf("%w: branch cannot be empty", core.ErrBadRequest)
		}
		req.Branch = &trimmed
	}
	if req.Name != nil {
		trimmed, err := core.TrimmedLabel(*req.Name)
		if err != nil {
			return store.Blueprint{}, err
		}
		if trimmed == "" {
			return store.Blueprint{}, fmt.Errorf("%w: name cannot be empty", core.ErrBadRequest)
		}
		req.Name = &trimmed
	}
	if req.Path != nil && *req.Path == "" {
		return store.Blueprint{}, fmt.Errorf("%w: path cannot be empty", core.ErrBadRequest)
	}
	// The same allowlist discovery enforces (codex-security round-6 #14): a
	// later sync fetches this stored path with the workspace's GitHub
	// installation token and echoes the parsed content in BlueprintView, so an
	// unvalidated update would turn Blueprint create rights into an arbitrary
	// private-repository file probe. Store only the normalized result.
	if req.Path != nil {
		clean, err := approvedBlueprintPath(*req.Path)
		if err != nil {
			return store.Blueprint{}, err
		}
		req.Path = &clean
	}
	// A rename follows the create's rule (w8/250). A Blueprint that awaits its
	// first approval is checked when it is approved, and a rename that only
	// changes the case of its own name takes no one's.
	if req.Name != nil && !strings.EqualFold(*req.Name, b.Name) && b.Status != store.BlueprintStatusCreated {
		taken, err := s.blueprintNameTaken(ctx, tenantID, *req.Name, b.ID)
		if err != nil {
			return store.Blueprint{}, err
		}
		if taken {
			return store.Blueprint{}, errBlueprintNameTaken(*req.Name)
		}
	}
	branchChanged := req.Branch != nil && *req.Branch != b.Branch
	// Which pushes apply to a Blueprint that manages a resource in a protected
	// environment is an Admin's to change; its name and turning Auto Sync off
	// stay open (requireSourceAdmin).
	if branchChanged || (req.Path != nil && *req.Path != autoSyncPath(b.Path)) || (req.AutoSync != nil && *req.AutoSync && !b.AutoSync) {
		if err := s.requireSourceAdmin(ctx, tenantID, b.ID); err != nil {
			return store.Blueprint{}, err
		}
	}
	// A new branch or a new path must hold the Blueprint file, as Render's
	// update-blueprint requires, so a typo never replaces a working source
	// (w8/418, w3/m679). Render answers a missing file on the unchanged branch
	// 404 and a new branch's unreadable file 400.
	if branchChanged || (req.Path != nil && *req.Path != b.Path) {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyGitView); err != nil {
			return store.Blueprint{}, err
		}
		if s.GitFetcher == nil {
			return store.Blueprint{}, ErrBlueprintFetchUnavailable
		}
		branch, path := b.Branch, b.Path
		if branchChanged {
			branch = *req.Branch
		}
		if req.Path != nil {
			path = *req.Path
		}
		if _, _, _, err := discoverBlueprintFile(ctx, s.GitFetcher, tenantID, b.Repo, branch, path); err != nil {
			reason, message := classifyBlueprintFetchError(err, b.Repo)
			if !branchChanged && reason == BlueprintFetchFileNotFound {
				return store.Blueprint{}, core.NewNotFoundError(string(reason), message, nil)
			}
			return store.Blueprint{}, blueprintFetchRefusal(reason, message, nil)
		}
	}
	if req.AutoSync != nil && *req.AutoSync && !b.AutoSync && s.repoPushesUnreachable(ctx, tenantID, b.Repo) {
		return store.Blueprint{}, errAutoSyncUnreachable()
	}
	var newStatus *string
	// A Blueprint whose first sync awaits approval stays created, as on
	// Render ("status remains created until its first sync has been
	// approved"); approving it with autoSync off settles paused (w5/m283).
	if req.AutoSync != nil && !*req.AutoSync && b.Status != store.BlueprintStatusPaused && b.Status != store.BlueprintStatusCreated {
		st := store.BlueprintStatusPaused
		newStatus = &st
	}
	if req.AutoSync != nil && *req.AutoSync && b.Status == store.BlueprintStatusPaused {
		st := store.BlueprintStatusInSync
		newStatus = &st
	}
	updated, err := s.Blueprints.UpdateBlueprint(ctx, bpID, tenantID, req.Name, req.AutoSync, req.Path, req.Branch, newStatus, nil)
	if err != nil {
		return store.Blueprint{}, store.MapError(err)
	}
	return updated, nil
}

// DisconnectBlueprint stops syncing and hides the blueprint from the workspace.
// Resources remain untouched (Render semantics).
//
// Lifecycle coordination (w8/m37 t003): the store fences the transition on the
// execution boundary — a fresh apply still owning the claim refuses with the
// documented busy conflict (retry after it settles), a stale claim is settled
// inline, and late completions or ownership stamps from the fenced run cannot
// restore management afterwards. Cleanup failures are returned, never
// discarded: the row stays disconnected either way, and the error names the
// failed sweep for the operator.
func (s *Service) DisconnectBlueprint(ctx context.Context, bpID, ownerID string) error {
	ctx, bpID, err := s.blueprintScope(ctx, core.RelCanCreate, bpID, ownerID)
	if err != nil {
		return err
	}
	tenantID := s.resolveTenantID(ctx)
	// Read the stored manifest before the row disappears — it names the
	// groupings this blueprint minted, which the post-disconnect sweep may
	// reclaim (w8/m20 t004). A disconnected row reads as absent, so its
	// manifest is simply unavailable to the sweep.
	manifest := ""
	if b, err := s.Blueprints.GetBlueprint(ctx, bpID, tenantID); err == nil {
		manifest = b.Manifest
	}
	if err := s.Blueprints.DisconnectBlueprint(ctx, bpID, tenantID); err != nil {
		if isBlueprintBusy(err) {
			return errBlueprintSyncBusy("a sync is currently applying for this blueprint; retry disconnect after it settles")
		}
		return store.MapError(err)
	}
	if err := s.reclaimBlueprintGroupings(ctx, tenantID, manifest); err != nil {
		log.Printf("blueprint %s: %v", bpID, err)
		return err
	}
	if err := s.Blueprints.ReleaseBlueprintResourceClaims(ctx, tenantID, bpID); err != nil {
		log.Printf("blueprint %s: disconnect claim release failed: %v", bpID, err)
		return fmt.Errorf("blueprint disconnected but claim release failed: %w", err)
	}
	if err := s.clearBlueprintOwnership(ctx, tenantID, bpID); err != nil {
		log.Printf("blueprint %s: disconnect ownership cleanup failed: %v", bpID, err)
		return fmt.Errorf("blueprint disconnected but ownership cleanup failed: %w", err)
	}
	return nil
}

// GroupingReclaimer is the optional store seam DisconnectBlueprint sweeps
// orphaned grouping rows through (*store.PGStore satisfies it). nil ⇒ no
// reclaim, the pre-w8/m20 behavior.
type GroupingReclaimer interface {
	ReclaimEmptyBlueprintGroupings(ctx context.Context, tenantID string, pairs []store.GroupingPair, referencedEnvironments, referencedProjects map[string]bool) (removedEnvironments []store.Environment, removedProjects []store.Project, err error)
}

// reclaimBlueprintGroupings deletes the empty grouping rows the disconnected
// blueprint's stored manifest declared. Skips (no manifest, unparseable
// manifest, no pairs, incomplete reference snapshot) are benign and return
// nil: disconnect has already succeeded, deployed resources are never touched
// (Render disconnect semantics), and a populated or externally-referenced
// grouping survives. Only a genuine reclaim-store failure is returned, so
// disconnect reports failed cleanup instead of inferring success from a
// discarded error (w8/m37 t003).
func (s *Service) reclaimBlueprintGroupings(ctx context.Context, tenantID, manifest string) error {
	if s.GroupingReclaim == nil || manifest == "" {
		return nil
	}
	source, ir, problems, err := s.compileBlueprint(ctx, manifest, "")
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		log.Printf("blueprint disconnect: stored manifest no longer compiles; skipping grouping reclaim (workspace %s)", tenantID)
		return nil
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		log.Printf("blueprint disconnect: stored manifest no longer parses; skipping grouping reclaim (workspace %s): %v", tenantID, err)
		return nil
	}
	seen := map[store.GroupingPair]bool{}
	var pairs []store.GroupingPair
	for _, grouping := range st.groupings {
		pair := store.GroupingPair{Project: grouping.projectName, Environment: grouping.environmentName}
		if !seen[pair] {
			seen[pair] = true
			pairs = append(pairs, pair)
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	referencedEnvironments, referencedProjects, err := s.datastoreGroupingRefs(ctx, tenantID)
	if err != nil {
		// Fail closed: the CR labels are the ONLY guard for datastore-populated
		// groupings — an incomplete reference snapshot must skip the sweep
		// (recoverable) rather than risk deleting a populated grouping
		// (irreversible).
		log.Printf("blueprint disconnect: datastore reference scan failed; skipping grouping reclaim (workspace %s): %v", tenantID, err)
		return nil
	}
	removedEnvironments, removedProjects, err := s.GroupingReclaim.ReclaimEmptyBlueprintGroupings(ctx, tenantID, pairs, referencedEnvironments, referencedProjects)
	if err != nil {
		return fmt.Errorf("blueprint disconnect: grouping reclaim: %w", err)
	}
	// Each environment's DeleteEnvironmentEvent comes before its project's
	// DeleteProjectEvent, as a project delete logs them (w37/m949).
	var audits []groupingAuditEntry
	for _, e := range removedEnvironments {
		audits = append(audits, environmentAudit("environments.DeleteIfEmpty", e))
	}
	for _, p := range removedProjects {
		audits = append(audits, projectAudit("projects.DeleteIfEmpty", p))
	}
	s.emitGroupingAudits(ctx, tenantID, audits)
	return nil
}

// datastoreGroupingRefs collects the environment/project ids the workspace's
// Database and KeyValue CRs still reference through their membership labels —
// a datastore-populated grouping must survive the reclaim sweep.
func (s *Service) datastoreGroupingRefs(ctx context.Context, tenantID string) (map[string]bool, map[string]bool, error) {
	environments, projects := map[string]bool{}, map[string]bool{}
	databases, err := s.listWorkspaceDatabases(ctx, tenantID)
	if err != nil {
		return nil, nil, fmt.Errorf("listing workspace databases: %w", err)
	}
	for _, db := range databases.Items {
		if id := db.Labels[core.LabelEnvironment]; id != "" {
			environments[id] = true
		}
		if id := db.Labels[core.LabelProject]; id != "" {
			projects[id] = true
		}
	}
	keyValues, err := s.listWorkspaceKeyValues(ctx, tenantID)
	if err != nil {
		return nil, nil, fmt.Errorf("listing workspace key values: %w", err)
	}
	for _, kv := range keyValues.Items {
		if id := kv.Labels[core.LabelEnvironment]; id != "" {
			environments[id] = true
		}
		if id := kv.Labels[core.LabelProject]; id != "" {
			projects[id] = true
		}
	}
	return environments, projects, nil
}

// upsertBlueprint auto-registers a blueprint row after a successful deployStack
// call and returns its id, "" when none was registered. Called from deploy.go
// when req.Repo is non-empty; the caller then stamps the Blueprint's ownership
// of what the deploy wrote (w36/m950).
func (s *Service) upsertBlueprint(ctx context.Context, req DeployRequest) string {
	if s.Blueprints == nil || req.Repo == "" {
		return ""
	}
	tenantID := s.resolveTenantID(ctx)
	if tenantID == "" {
		return ""
	}
	branch := req.Branch
	if branch == "" {
		branch = appv1alpha1.DefaultBranch
	}
	// Used only when the upsert inserts: an existing row keeps its name.
	name := cmp.Or(fitBlueprintLabel(repoName(req.Repo), ""), "blueprint")
	if free, err := s.defaultBlueprintName(ctx, tenantID, name, ""); err == nil && free != "" {
		name = free
	}
	autoSync, status := true, store.BlueprintStatusInSync
	if s.repoPushesUnreachable(ctx, tenantID, req.Repo) {
		autoSync, status = false, store.BlueprintStatusPaused
	}
	b, err := s.Blueprints.UpsertBlueprint(ctx, store.Blueprint{
		TenantID: tenantID,
		Name:     name,
		Repo:     req.Repo,
		Branch:   branch,
		Path:     CanonicalBlueprintFilename,
		AutoSync: autoSync,
		Manifest: req.Manifest,
		Status:   status,
	})
	if err != nil || b.ID == "" || b.Status == "disconnected" {
		return ""
	}
	// The deploy that reached here just applied this manifest, so the row's
	// in_sync claim has exactly one justification — record it (w4/368):
	// a terminal success run plus last_sync_at, through the same seams the
	// git-connected lifecycle uses (InsertBlueprintSync as failSync writes
	// its terminal row; UpdateBlueprint for the stamp). Without them the
	// detail page said In Sync over "No syncs yet" / "Last synced —"
	// forever, and later deploys never repaired the history.
	now := s.Now().UTC()
	if _, err := s.Blueprints.InsertBlueprintSync(ctx, store.BlueprintSync{
		BlueprintID: b.ID,
		State:       store.BlueprintSyncStateSuccess,
		StartedAt:   now,
		CompletedAt: &now,
	}); err == nil {
		_, _ = s.Blueprints.UpdateBlueprint(ctx, b.ID, tenantID, nil, nil, nil, nil, nil, &now)
	}
	return b.ID
}

// deployRegistration is the live Blueprint upsertBlueprint would record a
// deploy with repo under, "" when it would register a new one: the oldest
// live, unsuffixed Blueprint of the same repository and branch, as the
// store's upsert picks it.
func (s *Service) deployRegistration(ctx context.Context, req DeployRequest) (string, error) {
	tenantID := s.resolveTenantID(ctx)
	if s.Blueprints == nil || tenantID == "" {
		return "", nil
	}
	blueprints, err := s.Blueprints.ListBlueprints(ctx, tenantID)
	if err != nil {
		return "", err
	}
	branch := cmp.Or(req.Branch, appv1alpha1.DefaultBranch)
	var match *store.Blueprint
	for i := range blueprints {
		b := &blueprints[i]
		if b.Repo != req.Repo || b.Branch != branch || b.ResourceSuffix != "" {
			continue
		}
		if match == nil || b.CreatedAt.Before(match.CreatedAt) || (b.CreatedAt.Equal(match.CreatedAt) && b.ID < match.ID) {
			match = b
		}
	}
	if match == nil {
		return "", nil
	}
	return match.ID, nil
}

// blueprintScope scopes ctx to the workspace that owns Blueprint bpID and
// authorizes relation there (core.Base.ScopeByID, ADR072's by-id matrix). An
// explicit ownerID (or a workspace already named on ctx) keeps the caller's
// choice. Without one the id resolves its own workspace, so a caller who
// belongs to several needs no ownerId, as Render's owner-less
// GET /blueprints/{id} implies (w4/m169). A caller outside that workspace gets
// the typed-id 403, audited once like any refusal (w5/m115), or, under
// core.WithUnseenAsMissing, a Blueprint that exists nowhere.
//
// bpID may be the public exs- alias or the durable blp- key (w2/m269); the
// returned id is always the storage form, which callers use for every lookup,
// comparison and write downstream.
func (s *Service) blueprintScope(ctx context.Context, relation, bpID, ownerID string) (context.Context, string, error) {
	ctx, bpID, err := s.resolveBlueprintScope(ctx, bpID, ownerID)
	if err != nil {
		return ctx, bpID, err
	}
	if err := s.AuthorizeTarget(ctx, relation, core.BlueprintTarget(ids.BlueprintPublicID(bpID))); err != nil {
		return ctx, bpID, err
	}
	return ctx, bpID, s.blueprintsAvailable()
}

// blueprintScopeAs is blueprintScope with the audit verb named by the caller, for
// the adapters' shared helpers (blueprintRequestScope).
func (s *Service) blueprintScopeAs(ctx context.Context, verb, relation, bpID, ownerID string) (context.Context, string, error) {
	ctx, bpID, err := s.resolveBlueprintScope(ctx, bpID, ownerID)
	if err != nil {
		return ctx, bpID, err
	}
	if err := s.AuthorizeTargetAs(ctx, verb, relation, core.BlueprintTarget(ids.BlueprintPublicID(bpID))); err != nil {
		return ctx, bpID, err
	}
	return ctx, bpID, s.blueprintsAvailable()
}

// resolveBlueprintScope scopes ctx to the workspace that owns Blueprint bpID and
// returns its storage-form id; the authorization is the caller's.
func (s *Service) resolveBlueprintScope(ctx context.Context, bpID, ownerID string) (context.Context, string, error) {
	bpID = ids.BlueprintStorageID(bpID)
	var owner core.ResourceOwner
	if s.Blueprints != nil {
		owner = func(ctx context.Context) ([]string, error) {
			return store.OwnerWorkspaces(s.Blueprints.BlueprintWorkspace(ctx, bpID))
		}
	}
	var err error
	if core.UnseenAsMissing(ctx) {
		ctx, err = s.ScopeByVisibleID(ctx, ownerID, owner)
	} else {
		ctx, err = s.ScopeByID(ctx, ownerID, owner)
	}
	if err != nil {
		return ctx, bpID, store.MapError(err)
	}
	return ctx, bpID, nil
}

func (s *Service) blueprintsAvailable() error {
	if s.Blueprints == nil {
		return ErrBlueprintsUnavailable
	}
	return nil
}

// resolveTenantID returns the effective tenant id.
// An explicitly named workspace in the context wins; otherwise the caller's
// default is resolved through the store (Workspace). When the store is off
// (Workspace == nil), only an explicitly named workspace is available.
func (s *Service) resolveTenantID(ctx context.Context) string {
	if named, ok := core.WorkspaceFrom(ctx); ok && named != "" {
		return named
	}
	if s.Workspace == nil {
		return ""
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return ""
	}
	tenantID, _ := s.Workspace.Tenant(ctx, id)
	return tenantID
}

// resolveBlueprintResources resolves the manifest's declared resources to their
// current live App / Database CRs within the workspace.
func (s *Service) resolveBlueprintResources(ctx context.Context, b store.Blueprint) ([]BlueprintResource, error) {
	if b.Manifest == "" {
		return nil, nil
	}
	snap := &workspaceSnapshot{s: s, tenantID: b.TenantID}
	_, ir, problems, err := s.compileBlueprintIn(ctx, b.Manifest, b.ResourceSuffix, b.ID, snap)
	if err != nil || len(problems) > 0 || len(ir.Resources) == 0 {
		return nil, err
	}
	return s.resolveBlueprintResourcesFromIR(ctx, b, ir, snap), nil
}

// resolveBlueprintResourcesFromIR resolves ir's declared resources through
// snap, which must postdate any write the view should show.
func (s *Service) resolveBlueprintResourcesFromIR(ctx context.Context, b store.Blueprint, ir BlueprintIR, snap *workspaceSnapshot) []BlueprintResource {
	if len(ir.Resources) == 0 {
		return nil
	}

	tenantID := b.TenantID
	declared := map[BlueprintResourceKind]bool{}
	declaredBuildSources := map[string]bool{}
	for _, resource := range ir.Resources {
		declared[resource.Kind] = true
		if resource.Kind == BlueprintResourceBuildSource {
			declaredBuildSources[resource.Name] = true
		}
	}
	appByName := map[string]*appv1alpha1.App{}
	dbByName := map[string]*appv1alpha1.Database{}
	dbByID := map[string]*appv1alpha1.Database{}
	keyValueByName := map[string]*appv1alpha1.KeyValue{}
	keyValueByID := map[string]*appv1alpha1.KeyValue{}
	buildSourceByName := map[string]*appv1alpha1.App{}
	// Each kind the manifest declares is read as the apply reads it, across
	// namespaces, since a workspace's resources may still sit in the shared
	// namespace (ADR043 D8, w5/125); a service as the apply resolves it
	// (w5/m133). A failed read leaves its kind unreported.
	if s.Client != nil {
		if declared[BlueprintResourceService] {
			if services, err := snap.services(ctx); err == nil {
				appByName = services
			}
		}
		if declared[BlueprintResourcePostgres] {
			if dbList, err := snap.databases(ctx); err == nil {
				for i := range dbList.Items {
					d := &dbList.Items[i]
					dbByName[d.Spec.Name] = d
					dbByID[d.Name] = d
				}
			}
		}
		if declared[BlueprintResourceBuildSource] {
			if carriers, err := snap.buildSources(ctx); err == nil {
				buildSourceByName = carriers
			}
		}
		if declared[BlueprintResourceKeyValue] {
			if keyValueList, err := snap.keyValues(ctx); err == nil {
				for i := range keyValueList.Items {
					kv := &keyValueList.Items[i]
					keyValueByName[kv.Spec.Name] = kv
					keyValueByID[kv.Name] = kv
				}
			}
		}
	}
	// The env groups b applied are its claims (w8/382), each listed under the
	// name it has now: one renamed outside the file stays b's until the next
	// sync names it back, and a same-named group b never applied is not b's
	// (w36/m950, w34-routine/312).
	var envGroupClaims map[string]string
	envGroupNames := map[string]string{}
	if declared[BlueprintResourceEnvVarGroup] && s.EnvGroups != nil && s.Blueprints != nil {
		if groups, err := s.EnvGroups.GroupIDsByName(ctx); err == nil {
			for name, groupID := range groups {
				envGroupNames[groupID] = name
			}
		}
		if claims, err := s.Blueprints.BlueprintEnvGroupClaims(ctx, tenantID, b.ID); err == nil {
			envGroupClaims = claims
		}
	}

	// A Postgres or Key Value b's claim records the id of is b's under the
	// name it has now, renamed outside the file or not, until the next sync
	// names it back (w33/m959). A claim recorded before its id matches by name.
	claimIDs := map[store.BlueprintResourceKey]string{}
	if (declared[BlueprintResourcePostgres] || declared[BlueprintResourceKeyValue]) && s.Blueprints != nil {
		if claims, err := s.Blueprints.ListBlueprintResourceClaims(ctx, tenantID, b.ID); err == nil {
			for _, c := range claims {
				if c.ResourceID != "" {
					claimIDs[c.Key()] = c.ResourceID
				}
			}
		}
	}

	// Only a resource b manages is listed (blueprintResourceOwner, w8/m40):
	// one that only matches the manifest or b's claim by name is not.
	owners, _ := snap.claimOwners(ctx) // as nil, the CR labels decide
	owned := func(kind store.BlueprintClaimKind, name, labelOwner string) bool {
		return blueprintResourceOwner(owners, b.ID, kind, name, labelOwner) == b.ID
	}
	var resources []BlueprintResource
	for _, resource := range ir.Resources {
		switch resource.Kind {
		case BlueprintResourceService:
			a, ok := appByName[resource.Name]
			if !ok {
				continue
			}
			if !owned(store.BlueprintClaimService, resource.Name, a.Labels[core.LabelBlueprint]) {
				continue
			}
			resourceID := store.ManagedAppID(a.Labels)
			if resourceID == "" {
				resourceID = a.Name
			}
			resources = append(resources, BlueprintResource{ID: resourceID, Name: core.DisplayedAppName(a), Type: effectiveType(a.Spec.Type)})
		case BlueprintResourcePostgres:
			key := store.BlueprintResourceKey{Kind: store.BlueprintClaimDatabase, Name: resource.Name}
			d := dbByName[resource.Name]
			if id := claimIDs[key]; id != "" {
				d = dbByID[id]
			}
			if d == nil || !owned(key.Kind, resource.Name, d.Labels[core.LabelBlueprint]) {
				continue
			}
			resources = append(resources, BlueprintResource{ID: d.Name, Name: snap.liveDatastoreName(key.Kind, d.Name, d.Spec.Name), Type: string(BlueprintResourcePostgres)})
		case BlueprintResourceKeyValue:
			key := store.BlueprintResourceKey{Kind: store.BlueprintClaimKeyValue, Name: resource.Name}
			kv := keyValueByName[resource.Name]
			if id := claimIDs[key]; id != "" {
				kv = keyValueByID[id]
			}
			if kv == nil || !owned(key.Kind, resource.Name, kv.Labels[core.LabelBlueprint]) {
				continue
			}
			resources = append(resources, BlueprintResource{ID: kv.Name, Name: snap.liveDatastoreName(key.Kind, kv.Name, kv.Spec.Name), Type: string(BlueprintResourceKeyValue)})
		case BlueprintResourceEnvVarGroup:
			groupID := envGroupClaims[resource.Name]
			name, live := envGroupNames[groupID]
			if groupID == "" || !live {
				continue
			}
			resources = append(resources, BlueprintResource{ID: groupID, Name: name, Type: "environment_group"})
		case BlueprintResourceBuildSource:
			carrier := resolveBlueprintBuildSourceCarrier(b.ID, resource.Name, buildSourceByName, declaredBuildSources)
			if carrier == nil || !owned(store.BlueprintClaimBuildSource, resource.Name, carrier.Labels[core.LabelBlueprint]) {
				continue
			}
			resources = append(resources, BlueprintResource{ID: core.AppPublicID(carrier), Name: buildSourceName(carrier), Type: string(BlueprintResourceBuildSource)})
		}
	}
	return resources
}

// blueprintValidationPlanFromIR builds the structural validation summary from
// the exact normalized declarations that were compiled for this request. It
// deliberately does not touch the raw manifest: this prevents a second YAML
// parse from disagreeing with the strict compiler on aliases, duplicate keys,
// scalar types, or nested resource placement.
func blueprintValidationPlanFromIR(ir BlueprintIR, st parsedStack) BlueprintValidationPlan {
	plan := BlueprintValidationPlan{
		Mode:      "structural",
		Services:  make([]string, 0, len(st.services)),
		Databases: make([]string, 0, len(st.databases)),
		KeyValue:  make([]string, 0, len(st.keyValues)),
		EnvGroups: make([]string, 0, len(st.envGroups)),
		Regions:   blueprintFileRegions(ir),
	}
	for _, svc := range st.services {
		plan.Services = append(plan.Services, svc.typedName())
	}
	for _, db := range st.databases {
		plan.Databases = append(plan.Databases, db.name)
	}
	for _, kv := range st.keyValues {
		plan.KeyValue = append(plan.KeyValue, kv.name)
	}
	for _, group := range st.envGroups {
		plan.EnvGroups = append(plan.EnvGroups, group.name)
	}
	plan.TotalActions = len(plan.Services) + len(plan.Databases) + len(plan.KeyValue) + len(plan.EnvGroups)
	return plan
}

func syncFalseVarsFromBlueprintIR(ir BlueprintIR) []string {
	seen := map[string]bool{}
	var names []string
	for _, resource := range ir.Resources {
		var envVars []any
		switch resource.Kind {
		case BlueprintResourceService:
			envVars, _ = resource.Fields["envVars"].Value.([]any)
		case BlueprintResourceBuildSource:
			git, _ := resource.Fields["git"].Value.(map[string]any)
			envVars, _ = git["envVars"].([]any)
		default:
			continue
		}
		for _, rawEnv := range envVars {
			env, _ := rawEnv.(map[string]any)
			key, _ := env["key"].(string)
			sync, declared := env["sync"].(bool)
			if declared && !sync && key != "" && !seen[key] {
				seen[key] = true
				names = append(names, key)
			}
		}
	}
	return names
}

var (
	yamlLineRE              = regexp.MustCompile(`(?i)\bline\s+(\d+)\b`)
	unknownBlueprintFieldRE = regexp.MustCompile(`^(.+) contains unknown field "([^"]+)"$`)
)

func blueprintValidationError(ir BlueprintIR, message string) BlueprintValidationError {
	out := BlueprintValidationError{Error: message}
	if match := yamlLineRE.FindStringSubmatch(message); len(match) == 2 {
		if line, err := strconv.Atoi(match[1]); err == nil && line > 0 {
			out.Line = &line
		}
	}
	if fieldPath := blueprintErrorPath(ir, message); fieldPath != "" {
		out.Path = &fieldPath
	}
	return out
}

func blueprintErrorPath(ir BlueprintIR, message string) string {
	if match := unknownBlueprintFieldRE.FindStringSubmatch(message); len(match) == 3 {
		return match[1] + "." + match[2]
	}
	for _, resource := range ir.Resources {
		if strings.Contains(message, fmt.Sprintf("%q", resource.Name)) || strings.Contains(message, resource.Name+" ") {
			return blueprintDisplayPath(resource.SourcePath) + blueprintErrorField(message)
		}
	}
	return ""
}

func blueprintErrorField(message string) string {
	// The checksPass gate's refusal names a repository and an image, but the
	// field the author changes is the trigger (requireChecksPermitted).
	if strings.Contains(message, "autoDeployTrigger") {
		return ".autoDeployTrigger"
	}
	if strings.Contains(message, "healthCheckPath") {
		return ".healthCheckPath"
	}
	if strings.Contains(message, "preDeployCommand") {
		return ".preDeployCommand"
	}
	if strings.Contains(message, diskShutdownDelayRefusal) {
		return ".maxShutdownDelaySeconds"
	}
	if strings.Contains(message, scaleTypeRefusal) {
		return ".numInstances"
	}
	// "The Scale plan" is the workspace's, not the service's plan field.
	if strings.Contains(message, core.InboundIPRulesMessage) {
		return ".ipAllowList"
	}
	// Workspace build-source ceiling ("the limit for its plan") belongs to the
	// build source entry itself, not a nonexistent .plan field.
	if strings.Contains(message, "limit for its plan") {
		return ""
	}
	// A paid-only refusal on a free plan names a "paid compute plan": the
	// declared feature, else the plan, is what changes (w4/416).
	if strings.Contains(message, "paid compute plan") {
		switch {
		case strings.Contains(message, "autoscaling"):
			return ".scaling"
		case strings.Contains(message, "disk"):
			return ".disk"
		}
		return ".plan"
	}
	// Hostname refusals contain "name"; they belong to domains (w8/055).
	for _, marker := range []string{"hostname", "wildcard", "this domain", "custom domains"} {
		if strings.Contains(strings.ToLower(message), marker) {
			return ".domains"
		}
	}
	for _, field := range []string{"numInstances", "dockerContext", "dockerfilePath", "maintenanceMode", "highAvailability", "readReplicas", "diskSizeGB", "storageAutoscalingEnabled", "connectionPool", "postgresMajorVersion", "plan", "domains", "schedule", "runtime", "type", "image", "databaseName", "name", "ipAllowList", "renderSubdomainPolicy", "scaling", "staticPublishPath", "publishPath"} {
		if strings.Contains(strings.ToLower(message), strings.ToLower(field)) {
			return "." + field
		}
	}
	if strings.Contains(message, " env ") || strings.Contains(message, "env var") || strings.Contains(message, "envVars[") {
		return ".envVars"
	}
	return ""
}

// repoName extracts a human-friendly name from a repo URL.
func repoName(repo string) string {
	base := path.Base(strings.TrimRight(repo, "/"))
	return strings.TrimSuffix(base, ".git")
}

func toBlueprintView(b store.Blueprint) BlueprintView {
	status := b.Status
	if status == "active" {
		status = store.BlueprintStatusInSync
	}
	// in_sync claims a recorded apply converged the manifest. Every path
	// that legitimately lands there also stamps last_sync_at — a completed
	// sync (CompleteBlueprintSync settles success and error alike), a
	// git-connected create's first completion, deploy auto-registration
	// since w4/368 — so an in_sync row with no stamp has genuinely never
	// applied (deploy-auto-registered before w4/368, pre-m62 'active'
	// rows) and reads created, agreeing with its empty sync history.
	if status == store.BlueprintStatusInSync && b.LastSyncAt == nil {
		status = store.BlueprintStatusCreated
	}
	v := BlueprintView{
		ID:             ids.BlueprintPublicID(b.ID),
		Name:           b.Name,
		OwnerID:        b.TenantID,
		Repo:           store.RedactRepoURL(b.Repo),
		Branch:         b.Branch,
		Path:           b.Path,
		AutoSync:       b.AutoSync,
		Manifest:       b.Manifest,
		Status:         status,
		ResourceSuffix: b.ResourceSuffix,
		CreatedAt:      b.CreatedAt,
		UpdatedAt:      b.UpdatedAt,
	}
	if b.LastSyncAt != nil {
		s := b.LastSyncAt.UTC().Format(time.RFC3339)
		v.LastSync = &s
	}
	return v
}

func toBlueprintSyncView(r store.BlueprintSync) BlueprintSyncView {
	v := BlueprintSyncView{
		ID:           ids.BlueprintSyncPublicID(r.ID),
		CommitID:     r.CommitID,
		State:        r.State,
		StartedAt:    r.StartedAt.UTC().Format(time.RFC3339),
		ErrorMessage: r.ErrorMessage,
		Note:         r.Note,
		// Render's sync card shows the commit's message (w3/m678).
		CommitMessage: r.CommitMessage,
		FailureReason: r.FailureReason,
	}
	if r.CompletedAt != nil {
		s := r.CompletedAt.UTC().Format(time.RFC3339)
		v.CompletedAt = &s
	}
	return v
}

// errMsgPtr is nil on success, or the failure's publicSyncError on failure —
// the shape UpdateBlueprintSync persists into blueprint_syncs.error_message.
// An internal failure's full text goes to the log, since an automatic sync's
// reaches no caller that would log it.
func errMsgPtr(err error) *string {
	if err == nil {
		return nil
	}
	if !core.IsPublicError(err) && !errors.Is(err, context.Canceled) {
		log.Printf("blueprint sync: %v", err)
	}
	msg := publicSyncError(err)
	return &msg
}

// publicSyncError is what sync history records for a failure, the sync's
// error message and an action's reason: what REST, GraphQL and MCP answer
// for err, since every Viewer of the Blueprint reads the history. A public
// refusal keeps its message; an internal failure (a Kubernetes or pgx error)
// reads "internal error" (w34-routine/330).
func publicSyncError(err error) string {
	_, msg, _ := core.ErrorReply(err)
	return msg
}

// blueprintBranch is the branch a Blueprint preview or create reads: the one
// asked for, or else the repository's default branch, resolved as a service
// create resolves it (ValidateRepo, anonymous for a public repo) (w4/532,
// w8/343). With no opinion — GitHub unconfigured, or a Git host that did not
// answer — a branch stays required. A host bex reads no Blueprint from is
// refused as the read with a branch refuses it, before any lookup (w8/346).
func (s *Service) blueprintBranch(ctx context.Context, tenantID, repo, branch string) (string, error) {
	if repo == "" {
		return "", errBlueprintBranchRequired
	}
	if branch != "" {
		return branch, nil
	}
	if err := github.RefuseBlueprintHost(repo); err != nil {
		return "", blueprintCreateFetchError(err, repo)
	}
	if s.GitHub != nil {
		defaultBranch, _, err := s.GitHub.ValidateRepo(ctx, tenantID, repo)
		if err != nil {
			return "", err
		}
		if defaultBranch != "" {
			return defaultBranch, nil
		}
	}
	return "", errBlueprintBranchRequired
}

var errBlueprintBranchRequired = fmt.Errorf("%w: repo and branch are required", core.ErrBadRequest)

// blueprintBranchRefusal turns a failed default-branch lookup into the
// preview's own reason, so the Review step keeps saying why in one place, in
// the wording of the repository's host (w8/346). A missing branch with no
// default to offer stays a 400.
func blueprintBranchRefusal(err error, repo string) (BlueprintPreviewReason, string, bool) {
	var coded *core.CodedError
	switch {
	case errors.As(err, &coded) && coded.Code == string(BlueprintFetchRepoNotFound):
		// blueprintBranch's host refusal, already classified.
		return BlueprintFetchRepoNotFound, coded.Error(), true
	case errors.As(err, &coded) && coded.Code == github.CodeGitHubRateLimited:
		return BlueprintFetchRateLimited, coded.Error(), true
	case errors.As(err, &coded) && coded.Code == github.CodeGitHubAccessDenied:
		return BlueprintFetchAccessDenied, coded.Error(), true
	case errors.Is(err, core.ErrUnavailable):
		return BlueprintFetchUnavailable, blueprintWordingFor(repo).unreachable, true
	case errors.Is(err, core.ErrBadRequest) && !errors.Is(err, errBlueprintBranchRequired):
		return BlueprintFetchRepoNotFound, blueprintWordingFor(repo).repoNotFound, true
	}
	return "", "", false
}

// blueprintBranchError is a failed default-branch lookup as a create answers
// it: the preview's reason and sentence, coded as a read with a branch codes
// them, not the service create's uncoded wording the lookup returns
// (w32/070). A rate limit keeps its Retry-After. An error the preview does not
// classify, errBlueprintBranchRequired among them, is returned as it is.
func blueprintBranchError(err error, repo string) error {
	if refusal, ok := blueprintBranchCodedError(err, repo); ok {
		return refusal
	}
	return err
}

// blueprintBranchCodedError is blueprintBranchError for a lookup error the
// preview classifies; ok is false for any other.
func blueprintBranchCodedError(err error, repo string) (refusal *core.CodedError, ok bool) {
	reason, message, ok := blueprintBranchRefusal(err, repo)
	if !ok {
		return nil, false
	}
	var params map[string]any
	var coded *core.CodedError
	if errors.As(err, &coded) {
		params = coded.Params
	}
	return blueprintFetchRefusal(reason, message, params), true
}

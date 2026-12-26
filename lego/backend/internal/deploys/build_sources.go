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

package deploys

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render Build Source builds (w2/m254 t006, docs/ADR097-build-sources.md). A
// build is a deploy row of the build source's carrier App: triggering one is a
// deploy of the carrier, and its public id is that row's id as a bld- id.

// BuildRunView is Render's buildRun: the run that produced a git build.
type BuildRunView struct {
	ID              string `json:"id"`
	Status          string `json:"status,omitempty"`
	BuildStartedAt  string `json:"buildStartedAt,omitempty"`
	BuildFinishedAt string `json:"buildFinishedAt,omitempty"`
	Runtime         string `json:"runtime,omitempty"`
	CommitID        string `json:"commitId,omitempty"`
	CommitURL       string `json:"commitUrl,omitempty"`
}

// BuildImageView is Render's image: an image-backed build's identity.
type BuildImageView struct {
	SHA                  string  `json:"SHA,omitempty"`
	Ref                  string  `json:"ref,omitempty"`
	ImageURL             string  `json:"imageUrl,omitempty"`
	RegistryCredentialID *string `json:"registryCredentialId,omitempty"`
}

// imageRef is the tag or digest an image URL names ("" when it names none).
func imageRef(image string) string {
	if _, digest, ok := strings.Cut(image, "@"); ok {
		return digest
	}
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[i+1:]
	}
	return ""
}

// BuildView is Render's build object.
type BuildView struct {
	ID              string                `json:"id"`
	BuildSourceID   string                `json:"buildSourceId"`
	BuildRun        *BuildRunView         `json:"buildRun,omitempty"`
	Image           *BuildImageView       `json:"image,omitempty"`
	CreatedAt       string                `json:"createdAt"`
	UpdatedAt       string                `json:"updatedAt"`
	Deploys         []BuildDeployRef      `json:"-"`
	SkippedServices []SkippedBuildService `json:"-"`
	QueuedServices  []QueuedBuildService  `json:"-"`

	deployID string
	// tenantID is the build source's workspace, whose services' deploys
	// withBuildDeploys reads.
	tenantID string
}

// Render's trigger-build-source-build deploy.serviceScope values (round 9,
// w4/m596 t002).
const (
	BuildDeployScopeAutoDeployOnly = store.BuildDeployScopeAutoDeployOnly
	BuildDeployScopeNone           = store.BuildDeployScopeNone
	BuildDeployScopeCustom         = store.BuildDeployScopeCustom
)

// Render's trigger-build-source-build skippedServices[].reason values.
// bex never emits deploys_shut_off because it has no per-plan-tier deploy
// shut-off; a billing-enforced workspace refuses the build trigger itself.
const (
	SkipReasonSuspended      = "suspended"
	SkipReasonDeploysShutOff = "deploys_shut_off"
)

// BuildDeployScope is Render's trigger-build-source-build deploy body object.
type BuildDeployScope struct {
	ServiceScope string    `json:"serviceScope" jsonschema:"which linked services deploy the build: autodeploy_only (those with auto-deploy on), none, or custom (those serviceIds names)"`
	ServiceIDs   *[]string `json:"serviceIds,omitempty" jsonschema:"the services to deploy (srv-… or crn-…), each linked to this build source; required with custom and refused with any other scope. A suspended one is skipped"`
}

// BuildDeployRef is one entry of Render's trigger-build-source-build 201
// deploys array. On GraphQL it is also a row of Render's Linked Services tab
// in a build's drawer (w2/091, its artifact(id).deploys): the service's name
// and type, and when and how the deploy was triggered. REST and MCP keep
// Render's {serviceId, deployId}.
type BuildDeployRef struct {
	ServiceID   string     `json:"serviceId"`
	DeployID    string     `json:"deployId"`
	ServiceName string     `json:"-"`
	ServiceType string     `json:"-"`
	Deploy      DeployView `json:"-"`
}

// SkippedBuildService is one entry of Render's trigger-build-source-build 201
// skippedServices array.
type SkippedBuildService struct {
	ServiceID string `json:"serviceId"`
	Reason    string `json:"reason"`
}

// QueuedBuildService is one entry of Render's trigger-build-source-build 201
// queuedServices array (its 2026-12-14 document, round 14, w2/m1156).
type QueuedBuildService struct {
	ServiceID string `json:"serviceId"`
}

// TriggerBuildResult is Render's 201 for trigger-build-source-build: the build
// plus the deploys it started, the services in scope it skipped, and the
// services whose deploy waits behind one in progress (queuedServices: the
// workspace's Overlapping Deploy Policy is Wait, and the deploy starts when the
// one ahead ends, so it is not among deploys).
type TriggerBuildResult struct {
	BuildView
	Deploys         []BuildDeployRef      `json:"deploys"`
	SkippedServices []SkippedBuildService `json:"skippedServices"`
	QueuedServices  []QueuedBuildService  `json:"queuedServices"`
}

// deployWaitReader is the store read that tells a trigger which targets wait
// behind a deploy in progress. *store.PGStore satisfies it.
type deployWaitReader interface {
	AppWaitsForActiveDeploy(ctx context.Context, appID string) (bool, error)
}

var _ deployWaitReader = (*store.PGStore)(nil)

// buildAwaitingDeployStore is the store surface for pre-created service deploy
// rows waiting on a build source build (w4/m596 t002), on one a trigger opens
// or one already running (w2/107). *store.PGStore satisfies it.
type buildAwaitingDeployStore interface {
	CreateAwaitingBuildDeploy(ctx context.Context, appID, trigger, buildID string, commit store.CommitInfo, triggeredBy string) (store.Deploy, error)
	CreateAwaitingDeploysOnOpenBuild(ctx context.Context, carrierID, buildID string, appIDs []string, trigger string, commit store.CommitInfo, triggeredBy string) ([]store.Deploy, error)
	ListBuildAwaitingDeploys(ctx context.Context, buildID string) ([]store.Deploy, error)
	CancelAwaitingBuildDeploy(ctx context.Context, id, reason string, by store.DeployCanceler) (bool, error)
	CheckAwaitingBuildDeploy(ctx context.Context, id, appID string) error
	DeferAwaitingBuildDeploy(ctx context.Context, id, appID string, req store.DeferredRequest) (store.Deploy, bool, error)
}

var _ buildAwaitingDeployStore = (*store.PGStore)(nil)

// buildDeployScopeDeploys reports whether a raw deploy scope asks to deploy
// anything: every scope but an explicit none (an omitted deploy defaults to
// autodeploy_only, and an unrecognized scope is not none — the parse below
// refuses it, after the grant check this feeds). It reads the scope before
// parseBuildDeployScope validates it so the deploys.run grant can be judged
// ahead of any lookup, as trigger judges it before authorizing the service.
func buildDeployScopeDeploys(d *BuildDeployScope) bool {
	return d == nil || d.ServiceScope != BuildDeployScopeNone
}

func parseBuildDeployScope(d *BuildDeployScope) (scope string, serviceIDs []string, err error) {
	if d == nil {
		return BuildDeployScopeAutoDeployOnly, nil, nil
	}
	switch d.ServiceScope {
	case BuildDeployScopeAutoDeployOnly, BuildDeployScopeNone:
		if d.ServiceIDs != nil {
			return "", nil, fmt.Errorf("%w: deploy.serviceIds is only allowed when deploy.serviceScope is %q", core.ErrBadRequest, BuildDeployScopeCustom)
		}
		return d.ServiceScope, nil, nil
	case BuildDeployScopeCustom:
		if d.ServiceIDs == nil || len(*d.ServiceIDs) == 0 {
			return "", nil, fmt.Errorf("%w: deploy.serviceIds is required when deploy.serviceScope is %q", core.ErrBadRequest, BuildDeployScopeCustom)
		}
		out := distinctServiceIDs(*d.ServiceIDs)
		if slices.Contains(out, "") {
			return "", nil, fmt.Errorf("%w: deploy.serviceIds must not contain an empty service id", core.ErrBadRequest)
		}
		return BuildDeployScopeCustom, out, nil
	default:
		return "", nil, fmt.Errorf("%w: deploy.serviceScope must be one of %s, %s, %s", core.ErrBadRequest, BuildDeployScopeAutoDeployOnly, BuildDeployScopeNone, BuildDeployScopeCustom)
	}
}

// buildDeployID is store.DeployBuildID's inverse: the carrier deploy row
// buildID names.
func buildDeployID(buildID string) (string, bool) {
	if k, ok := ids.KindOf(buildID); !ok || k != ids.Build {
		return "", false
	}
	return ids.Rekind(ids.Deploy, buildID)
}

// buildSourceApp authorizes relation on build source id. Unexported so the
// audit verb walk names the exported verb calling it.
func (s *Service) buildSourceApp(ctx context.Context, relation, id string) (context.Context, *appv1alpha1.App, error) {
	ctx = core.WithBuildSources(ctx)
	a, err := core.BuildSourceOrNotFound(s.AuthorizeApp(ctx, relation, id))
	return ctx, a, err
}

// buildSourceAppAs is buildSourceApp with the verb named by the caller, for
// a path that reaches the seam through a closure, where callerVerb would
// record that frame's name instead of the verb's ("deploys.ListBuilds").
func (s *Service) buildSourceAppAs(ctx context.Context, verb, relation, id string) (context.Context, *appv1alpha1.App, error) {
	ctx = core.WithBuildSources(ctx)
	a, err := core.BuildSourceOrNotFound(s.AuthorizeAppAs(ctx, verb, relation, id))
	return ctx, a, err
}

// BuildRequest is what a build of a build source takes: Render's
// trigger-build-source-build body, which its dashboard's Build a specific
// commit also sends (w2/m862).
type BuildRequest struct {
	// ClearCache is Render's optional "clear" | "do_not_clear" (round 7,
	// w3/m367), honored as a service deploy's is; "" is do_not_clear.
	ClearCache string
	// Deploy is Render's optional deploy scope (round 9, w4/m596 t002):
	// omitted defaults to autodeploy_only.
	Deploy *BuildDeployScope
	// CommitID builds this commit (a short or full SHA, or a ref) instead of
	// the branch head: Render's commitId on REST and MCP (its 2026-12-21
	// OpenAPI, w41/m2) and buildArtifactSourceV2's input.commitId on GraphQL.
	// It needs deploy.serviceScope none or custom. nil is left out, which a
	// blank one is not (TriggerBuild).
	CommitID *string
	// invalid is a clearCache a GraphQL or MCP adapter could not read,
	// refused once the caller is authorized, as TriggerParams' is.
	invalid error
}

// TriggerBuild is Render's trigger-build-source-build: a new build of the
// source's branch head, or of req.CommitID, even when an up-to-date build
// exists. Only a git source builds. Each targeted linked service gets a
// readable deploy row immediately (awaiting_build), promoted in place when
// the build succeeds or closed terminal if the build fails or is canceled.
// A commit is refused unless the scope is none or custom, and a build of one
// behind the branch head turns auto-deploy off on each service it deploys,
// as Render's commitId says; the source's own auto-build is left alone.
func (s *Service) TriggerBuild(ctx context.Context, id string, req BuildRequest) (TriggerBuildResult, error) {
	origCtx := ctx
	// The deploys.run grant comes first, as trigger's does: a narrowed key
	// without it reads api_key_permission_denied, never the source's
	// existence or a scope refusal. A scope of none deploys nothing and
	// needs no grant.
	if buildDeployScopeDeploys(req.Deploy) {
		if err := s.RequireMissingKeyGrants(origCtx, core.KeyDeploysRun); err != nil {
			return TriggerBuildResult{}, err
		}
	}
	ctx, carrier, err := s.buildSourceApp(ctx, core.RelCanOperate, id)
	if err != nil {
		return TriggerBuildResult{}, err
	}
	// A blank commitId is refused as a deploy's is (paramsAsSent).
	if err := cmp.Or(req.invalid, core.BlankArgument(req.CommitID,
		"commitId must name the commit to build; leave it out to build the newest commit on the build source's branch")); err != nil {
		return TriggerBuildResult{}, err
	}
	if carrier.Spec.Repo == "" {
		return TriggerBuildResult{}, fmt.Errorf("%w: only a git build source can be built; build source %s is image-backed", core.ErrBadRequest, id)
	}
	scope, serviceIDs, err := parseBuildDeployScope(req.Deploy)
	if err != nil {
		return TriggerBuildResult{}, err
	}
	p := TriggerParams{ClearCache: req.ClearCache, CommitID: strings.TrimSpace(ptr.Deref(req.CommitID, ""))}
	if p.CommitID != "" && scope != BuildDeployScopeNone && scope != BuildDeployScopeCustom {
		return TriggerBuildResult{}, fmt.Errorf("%w: commitId requires deploy.serviceScope to be %s or %s", core.ErrBadRequest, BuildDeployScopeNone, BuildDeployScopeCustom)
	}
	// Validation first, in triggerFetched's own order (deleting, then
	// validateTrigger), as Trigger's: a suspended carrier or a commit this
	// source cannot build is refused on its own merits, never masked by the
	// billing refusal a valid build meets below. Both checks are pure reads
	// of the fetched carrier and the request, so triggerFetched re-judging
	// them on the same App cannot diverge; target resolution (a lookup)
	// stays behind the gate with it.
	if err := core.NotFoundIfDeleting(carrier); err != nil {
		return TriggerBuildResult{}, err
	}
	if err := s.validateTrigger(id, carrier, p); err != nil {
		return TriggerBuildResult{}, err
	}
	if err := s.RequireBillingMutation(ctx, carrier.Labels[core.LabelTenant]); err != nil {
		return TriggerBuildResult{}, err
	}

	targets, skipped, err := s.resolveBuildDeployTargets(origCtx, carrier, scope, serviceIDs)
	if err != nil {
		return TriggerBuildResult{}, err
	}
	bv, err := s.buildForTargets(ctx, id, carrier, scope, p, targets)
	if err != nil {
		return TriggerBuildResult{}, err
	}
	if skipped == nil {
		skipped = []SkippedBuildService{}
	}
	bv.SkippedServices = skipped
	return TriggerBuildResult{
		BuildView:       bv,
		Deploys:         bv.Deploys,
		SkippedServices: skipped,
		QueuedServices:  bv.QueuedServices,
	}, nil
}

// buildForTargets opens a build of carrier recorded with deploy scope, and a
// readable deploy of each target waiting for it (awaiting_build), promoted in
// place when the build succeeds (fanoutPlannedBuildDeploys). The build's
// Deploys are those deploys, in targets' order. A build of p.CommitID behind
// the branch head then turns auto-deploy off on every target, so a push that
// lands while it builds cannot deploy over it. A failure after the build
// opened cancels it and the deploys planned so far (abortTriggeredBuild).
func (s *Service) buildForTargets(ctx context.Context, id string, carrier *appv1alpha1.App, scope string, p TriggerParams, targets []*appv1alpha1.App) (BuildView, error) {
	d, err := s.triggerFetched(store.WithBuildDeployScope(ctx, scope), id, carrier, p, store.TriggerAPI)
	if err != nil {
		return BuildView{}, err
	}

	buildID := store.DeployBuildID(d.ID)
	refs := make([]BuildDeployRef, 0, len(targets))
	queued := []QueuedBuildService{}
	if len(targets) > 0 {
		aw, ok := s.Store.(buildAwaitingDeployStore)
		if !ok {
			s.abortTriggeredBuild(ctx, id, d, nil, nil)
			return BuildView{}, fmt.Errorf("%w: build deploy scope requires the control plane", core.ErrUnavailable)
		}
		commit := store.CommitInfo{Hash: d.CommitID, Message: d.CommitMessage, AuthorAt: d.CommitAuthorAt}
		triggeredBy := s.ActingSubject(ctx)
		var created []string
		for _, target := range targets {
			planned, err := aw.CreateAwaitingBuildDeploy(ctx, appStoreID(target), store.TriggerAPI, buildID, commit, triggeredBy)
			if err != nil {
				s.abortTriggeredBuild(ctx, id, d, aw, created)
				return BuildView{}, err
			}
			created = append(created, planned.ID)
			// A service whose deploy waits behind one in progress is
			// listed apart from the deploys the build started; its
			// awaiting row stays, and the fan-out queues it when the build
			// ends.
			if reader, ok := s.Store.(deployWaitReader); ok {
				waits, err := reader.AppWaitsForActiveDeploy(ctx, appStoreID(target))
				if err != nil {
					s.abortTriggeredBuild(ctx, id, d, aw, created)
					return BuildView{}, err
				}
				if waits {
					queued = append(queued, QueuedBuildService{ServiceID: core.AppPublicID(target)})
					continue
				}
			}
			refs = append(refs, BuildDeployRef{
				ServiceID:   core.AppPublicID(target),
				DeployID:    planned.ID,
				ServiceName: core.DisplayedAppName(target),
				ServiceType: cmp.Or(target.Spec.Type, appv1alpha1.TypeWebService),
				Deploy:      view(target, planned),
			})
		}
		if p.CommitID != "" && !s.buildsBranchHead(ctx, carrier, p.CommitID, d.CommitID) {
			for _, target := range targets {
				if err := s.disableAutoDeployForCommitBuild(ctx, target); err != nil {
					s.abortTriggeredBuild(ctx, id, d, aw, created)
					return BuildView{}, err
				}
			}
		}
	}
	bv := buildView(carrier, core.AppPublicID(carrier), d)
	bv.Deploys = refs
	bv.QueuedServices = queued
	return bv, nil
}

// buildsBranchHead reports whether a build of ref (the caller's commitId)
// builds carrier's branch head. commit is ref's full SHA when the build
// already resolved it ("" when it waits, or the resolver could not say). When
// either SHA stays unknown, only a ref naming the branch itself is its head:
// any other commit the caller chose turns auto-deploy off, as Render's
// "If commitId is not the current HEAD of the build source's branch" does.
func (s *Service) buildsBranchHead(ctx context.Context, carrier *appv1alpha1.App, ref, commit string) bool {
	branch := cmp.Or(carrier.Spec.Branch, appv1alpha1.DefaultBranch)
	head, err := s.lookupCommit(ctx, carrier, "")
	if err != nil || head.Hash == "" {
		return ref == branch
	}
	if commit == "" {
		resolved, err := s.lookupCommit(ctx, carrier, ref)
		if err != nil || resolved.Hash == "" {
			return ref == branch
		}
		commit = resolved.Hash
	}
	return commit == head.Hash
}

// disableAutoDeployForCommitBuild turns auto-deploy off on a service a build
// of a commit behind the branch head deploys, recorded as Render's
// auto_deploy_disabled {reason: manual_deploy}, under the service's trigger
// lock as a waiting specific-commit deploy does (disableAutoDeployWhenWaiting).
func (s *Service) disableAutoDeployForCommitBuild(ctx context.Context, target *appv1alpha1.App) error {
	a := target.DeepCopy()
	return s.withTriggerLock(ctx, appStoreID(a), func(ctx context.Context) error {
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return err
		}
		return s.patchAutoDeployOff(ctx, a, core.AutoDeployReasonManualDeploy)
	})
}

// abortTriggeredBuild rolls back a trigger-build-source-build that failed
// after its carrier build opened: it cancels the awaiting rows planned so
// far and the carrier build itself, so the reconciler's fan-out finds
// nothing to promote for a build the caller saw fail. Without it the carrier
// build still runs and deploys the half-planned scope — services the 201
// never named — and a caller retry builds and deploys them a second time.
// Cleanup is best-effort (the trigger already failed): failures are logged
// and the original error is what the caller acts on. The context is
// decoupled from the caller's cancellation so a client disconnect that
// failed the plan cannot also fail its cleanup.
func (s *Service) abortTriggeredBuild(ctx context.Context, carrierID string, carrier DeployView, aw buildAwaitingDeployStore, created []string) {
	ctx = context.WithoutCancel(ctx)
	by := s.cancelerFrom(ctx)
	for _, rowID := range created {
		if _, err := aw.CancelAwaitingBuildDeploy(ctx, rowID, "the build trigger failed", by); err != nil {
			log.Printf("deploys: abort build trigger %s: cancel planned deploy %s: %v", carrier.ID, rowID, err)
		}
	}
	if _, err := s.cancel(ctx, carrierID, carrier.ID, false); err != nil {
		log.Printf("deploys: abort build trigger %s: cancel carrier build %s: %v", carrier.ID, carrier.ID, err)
	}
}

// resolveBuildDeployTargets selects the linked services to deploy and the
// services in scope to skip, verifying per-service deploy authorization for
// custom serviceIds before the carrier build is opened.
func (s *Service) resolveBuildDeployTargets(origCtx context.Context, carrier *appv1alpha1.App, scope string, serviceIDs []string) ([]*appv1alpha1.App, []SkippedBuildService, error) {
	switch scope {
	case BuildDeployScopeNone:
		return nil, []SkippedBuildService{}, nil
	case BuildDeployScopeCustom:
		var targets []*appv1alpha1.App
		skipped := []SkippedBuildService{}
		// A service named twice, by its srv- id and by its name, is one
		// target: it gets one deploy, or one skip (w34-routine/412).
		seen := make(map[string]bool, len(serviceIDs))
		for _, sid := range serviceIDs {
			a, err := s.AuthorizeApp(origCtx, core.RelCanOperate, sid)
			if err != nil {
				return nil, nil, err
			}
			if err := core.NotFoundIfDeleting(a); err != nil {
				return nil, nil, err
			}
			if a.Spec.BuildSource == nil || a.Spec.BuildSource.Name != carrier.Name {
				return nil, nil, fmt.Errorf("%w: deploy.serviceIds: service %s is not linked to build source %s", core.ErrBadRequest, sid, core.AppPublicID(carrier))
			}
			id := core.AppPublicID(a)
			if seen[id] {
				continue
			}
			seen[id] = true
			if a.Spec.Suspended {
				skipped = append(skipped, SkippedBuildService{
					ServiceID: id,
					Reason:    SkipReasonSuspended,
				})
				continue
			}
			targets = append(targets, a)
		}
		return targets, skipped, nil
	case BuildDeployScopeAutoDeployOnly:
		st, ok := s.Store.(buildSourceStore)
		if !ok {
			return nil, []SkippedBuildService{}, nil
		}
		links, err := st.ListBuildSourceLinks(origCtx, appStoreID(carrier))
		if err != nil {
			return nil, nil, err
		}
		var targets []*appv1alpha1.App
		for _, row := range links {
			// For autodeploy_only, Render does not list suspended services in
			// skippedServices.
			if row.Suspended {
				continue
			}
			var a appv1alpha1.App
			if err := s.Client.Get(origCtx, client.ObjectKey{Namespace: carrier.Namespace, Name: row.AppObjectName()}, &a); err != nil {
				if apierrors.IsNotFound(err) {
					continue
				}
				return nil, nil, err
			}
			// The link row alone does not make a target: the service's CR
			// must still link this carrier, or the build would open a deploy
			// row for a service that moved on, which the fan-out then cancels
			// as unlinked. The custom branch refuses such a service; the
			// discovery branch silently skips it, like every other non-target.
			if a.Spec.BuildSource == nil || a.Spec.BuildSource.Name != carrier.Name {
				continue
			}
			if !a.Spec.AutoDeploy || a.Spec.Suspended || a.DeletionTimestamp != nil {
				continue
			}
			cp := a
			targets = append(targets, &cp)
		}
		return targets, []SkippedBuildService{}, nil
	default:
		return nil, nil, fmt.Errorf("%w: deploy.serviceScope must be one of %s, %s, %s", core.ErrBadRequest, BuildDeployScopeAutoDeployOnly, BuildDeployScopeNone, BuildDeployScopeCustom)
	}
}

// ListBuilds lists a page of a build source's builds, newest first. cursor
// is the last page's final cursor (that build's carrier deploy id).
func (s *Service) ListBuilds(ctx context.Context, id, cursor string, limit int) ([]BuildView, error) {
	ctx, carrier, err := s.buildSourceApp(ctx, core.RelCanViewActivity, id)
	if err != nil {
		return nil, err
	}
	return s.listBuildsFetched(ctx, carrier, cursor, limit)
}

// listBuildsFetched is ListBuilds for a build source the caller already
// authorized (with the ListBuilds verb). Adapters authorize first
// (buildSourceAppAs) so an unauthorized caller reads the authz refusal
// before the limit is judged.
func (s *Service) listBuildsFetched(ctx context.Context, carrier *appv1alpha1.App, cursor string, limit int) ([]BuildView, error) {
	// A build's cursor is its carrier deploy's dep- id.
	if err := core.CheckBareCursor(cursor, nil, ids.Deploy); err != nil {
		return nil, err
	}
	deploys, err := s.listFetched(ctx, carrier, ListFilter{Cursor: cursor, Limit: limit})
	if err != nil {
		return nil, err
	}
	sourceID := core.AppPublicID(carrier)
	out := make([]BuildView, len(deploys))
	for i, d := range deploys {
		out[i] = buildView(carrier, sourceID, d)
	}
	return out, nil
}

// GetBuild returns one build of a build source.
func (s *Service) GetBuild(ctx context.Context, id, buildID string) (BuildView, error) {
	ctx, carrier, err := s.buildSourceApp(ctx, core.RelCanViewActivity, id)
	if err != nil {
		return BuildView{}, err
	}
	deployID, ok := buildDeployID(buildID)
	if !ok {
		return BuildView{}, core.NotFound("build")
	}
	d, err := s.getFetched(ctx, carrier, deployID)
	if errors.Is(err, core.ErrNotFound) {
		return BuildView{}, core.NotFound("build")
	}
	if err != nil {
		return BuildView{}, err
	}
	return buildView(carrier, core.AppPublicID(carrier), d), nil
}

// buildReads is what a GraphQL build read adds to Render's build object, when
// its selection asks: the deploys each build ships, and who triggered them.
// REST and MCP keep Render's object.
type buildReads struct {
	deploys bool
	people  bool
}

// gqlBuildReads is what a GraphQL build selection reads.
func gqlBuildReads(p graphql.ResolveParams) buildReads {
	return buildReads{
		deploys: gqlutil.Selects(p, "deploys"),
		people:  gqlutil.Selects(p, "triggerDetails"),
	}
}

// withBuildDeployPeople names who triggered each of refs' deploys.
func (s *Service) withBuildDeployPeople(ctx context.Context, refs []BuildDeployRef) {
	views := make([]DeployView, len(refs))
	for i, r := range refs {
		views[i] = r.Deploy
	}
	s.withPeople(ctx, views)
	for i := range refs {
		refs[i].Deploy = views[i]
	}
}

// buildDeployLister reads the deploys that ship given builds (w2/091).
// *store.PGStore satisfies it.
type buildDeployLister interface {
	ListBuildDeploys(ctx context.Context, tenantID string, buildIDs []string) ([]store.BuildDeploy, error)
}

// withBuildDeploys sets each build's Deploys, newest first, from one read of
// the deploys that ship them: Render's artifact(id).deploys, its Linked
// Services tab (w2/091). A build no deploy ships has none. builds come from
// one authorized read of one build source (ListBuilds or GetBuild).
func (s *Service) withBuildDeploys(ctx context.Context, builds []BuildView, reads buildReads) error {
	if !reads.deploys || len(builds) == 0 {
		return nil
	}
	lister, ok := s.Store.(buildDeployLister)
	if !ok {
		return nil
	}
	allowed, err := s.KeyGrantAllows(ctx, core.KeyServicesView, core.KeyDeploysView)
	if err != nil {
		return err
	}
	if !allowed {
		for i := range builds {
			builds[i].Deploys = []BuildDeployRef{}
		}
		return nil
	}
	buildIDs := make([]string, len(builds))
	for i, b := range builds {
		buildIDs[i] = b.ID
	}
	rows, err := lister.ListBuildDeploys(ctx, builds[0].tenantID, buildIDs)
	if err != nil {
		return err
	}
	refs := make([]BuildDeployRef, len(rows))
	for i, row := range rows {
		refs[i] = BuildDeployRef{
			ServiceID:   row.AppID,
			DeployID:    row.ID,
			ServiceName: row.ServiceName,
			ServiceType: cmp.Or(row.ServiceType, appv1alpha1.TypeWebService),
			Deploy:      view(nil, row.Deploy),
		}
	}
	if reads.people {
		s.withBuildDeployPeople(ctx, refs)
	}
	byBuild := make(map[string][]BuildDeployRef, len(builds))
	for i, row := range rows {
		byBuild[row.BuildID] = append(byBuild[row.BuildID], refs[i])
	}
	for i := range builds {
		if refs := byBuild[builds[i].ID]; refs != nil {
			builds[i].Deploys = refs
		} else {
			builds[i].Deploys = []BuildDeployRef{}
		}
	}
	return nil
}

func buildView(carrier *appv1alpha1.App, sourceID string, d DeployView) BuildView {
	v := BuildView{ID: store.DeployBuildID(d.ID), BuildSourceID: sourceID, deployID: d.ID,
		CreatedAt: formatTime(d.CreatedAt), UpdatedAt: formatTime(d.UpdatedAt)}
	if carrier != nil {
		v.tenantID = carrier.Labels[core.LabelTenant]
	}
	if !store.DeployGitBacked(d.Repo, d.CommitID, d.Runtime, d.Image, carrier != nil && carrier.Spec.Repo != "") {
		var credID *string
		if carrier != nil {
			credID = carrier.Spec.RegistryCredentialID
		}
		v.Image = &BuildImageView{ImageURL: d.Image, SHA: d.ImageSHA, Ref: imageRef(d.Image), RegistryCredentialID: credID}
		return v
	}
	runtime := d.Runtime
	if runtime == "" && carrier != nil && carrier.Spec.Repo != "" {
		runtime = core.EffectiveRuntime(carrier.Spec, carrier.Spec.Type)
	}
	repo := d.Repo
	if repo == "" && carrier != nil {
		repo = carrier.Spec.Repo
	}
	v.BuildRun = &BuildRunView{ID: d.ID, Status: store.BuildRunStatus(d.Status), Runtime: runtime, CommitID: d.CommitID, CommitURL: core.CommitURL(repo, d.CommitID),
		BuildStartedAt: formatTimePtr(d.StartedAt), BuildFinishedAt: formatTimePtr(d.FinishedAt)}
	return v
}

// sourceBuild is the build source build a deploy of a linked service ships:
// the link selecting its image, and its public bld- id ("" when unknown).
type sourceBuild struct {
	link *appv1alpha1.BuildSourceLink
	id   string
	// fanout marks a build source fan-out's deploy: it ships only when the
	// service is not already on this build, decided under the trigger lock.
	fanout bool
	// commit is what the build built, so the service's deploy reports the
	// build's commit as Render's does.
	commit store.CommitInfo
}

// Render's create-deploy refusals for buildId.
const (
	buildNotFoundCode     = "build_not_found"
	buildNotSucceededCode = "build_not_succeeded"
)

// linkedBuild is the build a deploy of linked service a ships: buildID when
// the caller chose one (Render's create-deploy buildId), else the source's
// current build. nil for a service with no build source.
func (s *Service) linkedBuild(ctx context.Context, a *appv1alpha1.App, buildID string) (*sourceBuild, error) {
	if a.Spec.BuildSource == nil {
		return nil, nil
	}
	var carrier appv1alpha1.App
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: a.Spec.BuildSource.Name}, &carrier)
	if apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("%w: the build source of service %s no longer exists", core.ErrConflict, a.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("read build source of %s: %w", a.Name, err)
	}
	if buildID != "" {
		return s.chosenBuild(ctx, &carrier, buildID)
	}
	b, _ := s.currentBuild(ctx, &carrier)
	if b == nil {
		return nil, errNotBuiltYet(core.BuildSourceIDOf(a))
	}
	return b, nil
}

// errNotBuiltYet refuses a deploy from build source id before it has built.
func errNotBuiltYet(id string) error {
	return fmt.Errorf("%w: build source %s has not built yet; trigger a build first", core.ErrConflict, id)
}

// currentBuild is carrier's current build, nil until it has built, and the
// carrier deploy row that recorded it (currentBuildDeploy). Its id is
// provenance only, so an unresolved row ships the build without one.
func (s *Service) currentBuild(ctx context.Context, carrier *appv1alpha1.App) (*sourceBuild, store.Deploy) {
	link := core.BuildSourceLinkTo(carrier)
	if link.Image == "" {
		return nil, store.Deploy{}
	}
	b := &sourceBuild{link: link}
	d, err := s.currentBuildDeploy(ctx, carrier)
	if err != nil || d.ID == "" {
		return b, store.Deploy{}
	}
	b.id, b.commit = store.DeployBuildID(d.ID), d.CommitInfo()
	return b, d
}

// NewServiceBuild is the build a, a service about to be created on a build
// source that has built, deploys first, as any later deploy of it would
// (linkedBuild): the link selecting it, and the build id and commit its deploy
// reports (w34-routine/639).
func (s *Service) NewServiceBuild(ctx context.Context, a *appv1alpha1.App) (*appv1alpha1.BuildSourceLink, store.CommitInfo, error) {
	b, err := s.linkedBuild(ctx, a, "")
	if err != nil {
		return nil, store.CommitInfo{}, err
	}
	commit := b.commit
	commit.BuildID = b.id
	return b.link, commit, nil
}

// An edit of an image source records the image's build right after it saves
// the image (apps.Service.saveSourceImage). A deploy that reads the source in
// between waits this long for that row, then ships the image without naming
// its build.
const (
	imageBuildRecordWait = 2 * time.Second
	imageBuildRecordPoll = 50 * time.Millisecond
)

// currentBuildDeploy is the carrier deploy row of its current build: the one
// it serves, or for an image-backed source the one its image was last saved
// with, which the operator may not have served yet (core.CurrentBuild). The
// zero Deploy when no row records that image, with an error when one was still
// to come.
func (s *Service) currentBuildDeploy(ctx context.Context, carrier *appv1alpha1.App) (store.Deploy, error) {
	if !core.IsImageBuildSource(carrier) {
		return s.servingDeploy(ctx, carrier.Name, carrier)
	}
	saved, _ := appv1alpha1.GenerationAnnotation(carrier, appv1alpha1.AnnotationReleaseGeneration)
	var build store.Deploy
	err := wait.PollUntilContextTimeout(ctx, imageBuildRecordPoll, imageBuildRecordWait, true, func(ctx context.Context) (bool, error) {
		newest, err := s.Store.ListDeploys(ctx, appStoreID(carrier), store.DeployFilter{Limit: 1})
		if err != nil || len(newest) == 0 {
			return true, err
		}
		if newest[0].Image == carrier.Spec.Image {
			build = newest[0]
			return true, nil
		}
		return newest[0].Generation >= saved, nil
	})
	return build, err
}

// chosenBuild resolves buildID as a succeeded build of carrier.
func (s *Service) chosenBuild(ctx context.Context, carrier *appv1alpha1.App, buildID string) (*sourceBuild, error) {
	// An unknown buildId is refused by field, never repeated (w22/m1214); a
	// build that exists is named by its own stored id.
	notFound := core.NewNotFoundError(buildNotFoundCode, "buildId names no build of this service's build source", map[string]any{"field": "buildId"})
	deployID, ok := buildDeployID(buildID)
	if !ok {
		return nil, notFound
	}
	d, err := s.Store.GetDeploy(ctx, appStoreID(carrier), deployID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	// A succeeded build is one a rollback could restore: it went live with a
	// resolved image the service can still run now. The rollback verb's
	// restoreRefusal decides — a pruned build (w8/m156), a Free web service's
	// expired build, or one built for another runtime than the carrier's
	// current one is refused at once: the deploy would otherwise be accepted
	// and fail at the pull minutes later, mid-rollout, or run a build its
	// runtime cannot execute.
	stored := store.DeployBuildID(d.ID)
	if !RollbackEligible(carrier, d) {
		return nil, core.NewConflictError(buildNotSucceededCode, fmt.Sprintf("build %s has not succeeded", stored), map[string]any{"buildId": stored})
	}
	origins, err := s.buildOrigins(ctx, carrier, d)
	if err != nil {
		return nil, err
	}
	if refusal := restoreRefusal(carrier, d, origins, s.Now()); refusal != nil {
		msg := strings.TrimPrefix(refusal.Error(), core.ErrConflict.Error()+": ")
		return nil, core.NewConflictError(buildNotSucceededCode, fmt.Sprintf("build %s cannot be deployed — %s; trigger a new build first", stored, msg), map[string]any{"buildId": stored})
	}
	// Only the source's repository: the operator refuses an external image
	// that neither its source names nor the service itself ran
	// (mayRunExternalImage).
	if core.IsImageBuildSource(carrier) && !store.PlatformImage(d.ResolvedImage) && sameImageRepository(carrier.Spec.Image, d.ResolvedImage) != nil {
		return nil, core.NewConflictError(buildNotSucceededCode, fmt.Sprintf("build %s cannot be deployed — it is an image of another repository than the build source's; set the build source's image back to it first", stored), map[string]any{"buildId": stored})
	}
	return &sourceBuild{link: &appv1alpha1.BuildSourceLink{Name: carrier.Name, Image: d.ResolvedImage}, id: buildID, commit: d.CommitInfo()}, nil
}

// buildSourceStore is the control-plane store surface linked services need.
type buildSourceStore interface {
	SetAppBuildSourceImage(ctx context.Context, id, carrierID, image string) error
	ListBuildSourceLinks(ctx context.Context, carrierID string) ([]store.App, error)
}

func (s *Service) buildSourceStore() (buildSourceStore, error) {
	st, ok := s.Store.(buildSourceStore)
	if !ok {
		return nil, fmt.Errorf("%w: build sources need the control plane", core.ErrUnavailable)
	}
	return st, nil
}

// errAlreadyOnBuild skips a fan-out deploy of a service already on the build:
// another fan-out of the same build got there first.
var errAlreadyOnBuild = errors.New("the service is already on this build")

// linkedBuildSelector is the store's conditional build write (PGStore): it
// reports whether the row changed, so a fan-out deploys a service once.
type linkedBuildSelector interface {
	SelectAppBuildSourceImage(ctx context.Context, id, carrierID, image string) (bool, error)
}

// selectLinkedBuild records image as the build linked service appID deploys,
// in the row the projector owns spec.buildSource from. The write holds only
// while the row still links carrierID, so a deploy racing a re-link can never
// pair one source's build with another source. A fan-out's write (onlyNew)
// runs under the trigger lock and returns errAlreadyOnBuild when the row is
// already on image: two fan-outs of one build, a resync overlapping a slow
// first run, open one deploy per service between them.
func (s *Service) selectLinkedBuild(ctx context.Context, appID, carrierID, image string, onlyNew bool) error {
	st, err := s.buildSourceStore()
	if err != nil {
		return err
	}
	if sel, ok := s.Store.(linkedBuildSelector); ok && onlyNew {
		changed, err := sel.SelectAppBuildSourceImage(ctx, appID, carrierID, image)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%w: the service's build source changed during the deploy; deploy again", core.ErrConflict)
		}
		if err == nil && !changed {
			return errAlreadyOnBuild
		}
		return err
	}
	err = st.SetAppBuildSourceImage(ctx, appID, carrierID, image)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%w: the service's build source changed during the deploy; deploy again", core.ErrConflict)
	}
	return err
}

// BuildSucceeded deploys a carrier's new build to every service linked to it
// with auto-deploy on (Render: "services linked to the build source with
// autodeploy enabled are deployed with the result"), and to any linked service
// still waiting for the source's first build, whose first deploy this
// completes. The reconciler calls it when a carrier deploy goes live, with no
// caller identity. Every service ships b.Image, even if a newer build lands
// mid fan-out (that build fans out itself); a service already on b.Image is
// left alone, checked again under its trigger lock, so a re-run of an
// interrupted fan-out, or one overlapping it, opens no second deploy. The
// error joins every service that failed transiently, so the reconciler
// retries the fan-out (store.BuildFanoutLedger); a refusal that a retry would
// meet again (billing enforcement, a missing or re-linked service) is logged
// and the fan-out completes without it.
//
// The deploys planned on the build ship it first, whatever its scope: those
// trigger-build-source-build planned (autodeploy_only, custom), and those a
// link planned on it while it ran (w2/107). Only a build with no scope, one
// that a push or the source's create started, deploys the rest, and a service
// that already has a deploy of the build is left alone, so the service a link
// planned on the source's first build deploys it once.
func (s *Service) BuildSucceeded(ctx context.Context, b store.BuiltSource) error {
	if b.Image == "" {
		return nil
	}
	wrap := func(target string, err error) error {
		log.Printf("deploys: fan out build of %s to %s: %v", b.Carrier, target, err)
		return fmt.Errorf("fan out build of %s to %s: %w", b.Carrier, target, err)
	}
	planned := s.fanoutPlannedBuildDeploys(ctx, b, wrap)
	if b.BuildDeployScope != "" {
		return planned
	}
	st, err := s.buildSourceStore()
	if err != nil {
		return errors.Join(planned, wrap("its services", err))
	}
	links, err := st.ListBuildSourceLinks(ctx, b.CarrierID)
	if err != nil {
		return errors.Join(planned, wrap("its services", err))
	}
	if len(links) == 0 {
		return planned
	}
	if err := s.RequireBillingMutation(ctx, b.TenantID); err != nil {
		if permanentFanoutError(err) {
			log.Printf("deploys: fan out build of %s skipped: %v", b.Carrier, err)
			return planned
		}
		return errors.Join(planned, wrap("its services", err))
	}
	onBuild, err := s.servicesOnBuild(ctx, b)
	if err != nil {
		return errors.Join(planned, wrap("its services", err))
	}
	build := &sourceBuild{link: &appv1alpha1.BuildSourceLink{Name: b.Carrier, Image: b.Image}, id: store.DeployBuildID(b.DeployID), commit: b.Commit, fanout: true}
	errs := []error{planned}
	for _, row := range links {
		waiting := row.BuildSourceImage == ""
		if row.Suspended || row.CreationPending || row.BuildSourceImage == b.Image || onBuild[row.ID] {
			continue
		}
		var a appv1alpha1.App
		if err := s.Client.Get(ctx, client.ObjectKey{Namespace: b.Namespace, Name: row.AppObjectName()}, &a); err != nil {
			errs = append(errs, fanoutFailure(wrap(row.ID, err)))
			continue
		}
		if (!a.Spec.AutoDeploy && !waiting) || a.Spec.Suspended || a.DeletionTimestamp != nil {
			continue
		}
		_, err := s.triggerFetched(ctx, core.AppPublicName(&a), &a, TriggerParams{build: build, firstBuild: waiting}, store.TriggerNewCommit)
		if err != nil && !errors.Is(err, errAlreadyOnBuild) {
			errs = append(errs, fanoutFailure(wrap(row.ID, err)))
		}
	}
	return errors.Join(errs...)
}

// servicesOnBuild is the services that already have a deploy of b: one
// planned on it, or one an earlier run of its fan-out opened.
func (s *Service) servicesOnBuild(ctx context.Context, b store.BuiltSource) (map[string]bool, error) {
	lister, ok := s.Store.(buildDeployLister)
	if !ok {
		return nil, nil
	}
	rows, err := lister.ListBuildDeploys(ctx, b.TenantID, []string{store.DeployBuildID(b.DeployID)})
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.AppID] = true
	}
	return out, nil
}

// fanoutPlannedBuildDeploys promotes each pre-created awaiting-build service
// deploy of b: a trigger-build-source-build run's (autodeploy_only or custom),
// a link's planned while b ran (w2/107), or a service's create deploy opened
// while the source's first build ran (w37/031). Retries from BuildFanoutLedger
// only see rows still awaiting_build, so the scope chosen at trigger time is
// preserved across restarts and partial runs.
func (s *Service) fanoutPlannedBuildDeploys(ctx context.Context, b store.BuiltSource, wrap func(string, error) error) error {
	aw, ok := s.Store.(buildAwaitingDeployStore)
	if !ok {
		return nil
	}
	planned, err := aw.ListBuildAwaitingDeploys(ctx, store.DeployBuildID(b.DeployID))
	if err != nil {
		return wrap("its planned deploys", err)
	}
	if len(planned) == 0 {
		return nil
	}
	cancelPlanned := func(id, reason string) {
		if _, err := aw.CancelAwaitingBuildDeploy(ctx, id, reason, store.DeployCanceler{}); err != nil {
			log.Printf("deploys: cancel planned build deploy %s: %v", id, err)
		}
	}
	if err := s.RequireBillingMutation(ctx, b.TenantID); err != nil {
		if permanentFanoutError(err) {
			log.Printf("deploys: fan out build of %s skipped: %v", b.Carrier, err)
			for _, wd := range planned {
				cancelPlanned(wd.ID, err.Error())
			}
			return nil
		}
		return wrap("its planned deploys", err)
	}
	build := &sourceBuild{link: &appv1alpha1.BuildSourceLink{Name: b.Carrier, Image: b.Image}, id: store.DeployBuildID(b.DeployID), commit: b.Commit, fanout: true}
	var errs []error
	for _, wd := range planned {
		var list appv1alpha1.AppList
		opts := []client.ListOption{client.MatchingLabels{core.LabelAppID: wd.AppID}}
		if b.Namespace != "" {
			opts = append(opts, client.InNamespace(b.Namespace))
		}
		if err := s.Client.List(ctx, &list, opts...); err != nil {
			errs = append(errs, fanoutFailure(wrap(wd.AppID, err)))
			continue
		}
		items := core.ServiceApps(list.Items)
		if len(items) != 1 || items[0].DeletionTimestamp != nil {
			cancelPlanned(wd.ID, "the service was deleted")
			continue
		}
		a := &items[0]
		if a.Spec.Suspended {
			cancelPlanned(wd.ID, "the service is suspended")
			continue
		}
		if a.Spec.BuildSource == nil || a.Spec.BuildSource.Name != b.Carrier {
			cancelPlanned(wd.ID, "the service was unlinked from the build source")
			continue
		}
		trigger := wd.Trigger
		if trigger == "" {
			trigger = store.TriggerAPI
		}
		_, err := s.triggerFetched(store.WithAwaitingBuildDeploy(ctx, wd.ID), core.AppPublicName(a), a, TriggerParams{build: build, firstBuild: wd.Trigger == store.TriggerCreate}, trigger)
		if err == nil || errors.Is(err, store.ErrAwaitingBuildDeployGone) || errors.Is(err, errAlreadyOnBuild) {
			continue
		}
		if permanentFanoutError(err) {
			log.Printf("deploys: cancel planned build deploy %s for %s: %v", wd.ID, wd.AppID, err)
			cancelPlanned(wd.ID, err.Error())
			continue
		}
		errs = append(errs, wrap(wd.AppID, err))
	}
	return errors.Join(errs...)
}

// fanoutFailure is err when a retry could succeed, nil when it would meet the
// same refusal: the fan-out then completes without that service (logged by
// wrap), instead of re-running every lease period until a newer build lands.
func fanoutFailure(err error) error {
	if permanentFanoutError(err) {
		return nil
	}
	return err
}

// permanentFanoutError reports a refusal that does not change on retry: the
// service or its CR is gone, it was re-linked, a request-shape refusal, or the
// workspace's billing is enforced (its owner deploys by hand once settled).
func permanentFanoutError(err error) bool {
	return apierrors.IsNotFound(err) ||
		errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrBadRequest) ||
		errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrGone) ||
		errors.Is(err, core.ErrBillingEnforced) || errors.Is(err, core.ErrPaymentRequired)
}

type buildWithCursor struct {
	Build  BuildView `json:"build"`
	Cursor string    `json:"cursor"`
}

func toBuildList(builds []BuildView) []buildWithCursor {
	out := make([]buildWithCursor, 0, len(builds))
	for _, b := range builds {
		out = append(out, buildWithCursor{Build: b, Cursor: b.deployID})
	}
	return out
}

func (s *Service) registerBuildSourceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/build-sources/{buildSourceId}/builds", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		var body struct {
			ClearCache string            `json:"clearCache"`
			CommitID   *string           `json:"commitId"`
			Deploy     *BuildDeployScope `json:"deploy"`
		}
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		return s.TriggerBuild(r.Context(), r.PathValue("buildSourceId"), BuildRequest{ClearCache: body.ClearCache, Deploy: body.Deploy, CommitID: body.CommitID})
	}))
	mux.HandleFunc("POST /v1/build-sources/{buildSourceId}/services", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[LinkServicesRequest](r)
		if err != nil {
			return nil, err
		}
		return s.LinkServices(r.Context(), r.PathValue("buildSourceId"), req)
	}))
	mux.HandleFunc("GET /v1/build-sources/{buildSourceId}/builds", core.HandleMapped(http.StatusOK, func(r *http.Request) ([]BuildView, error) {
		cursor, limit := core.ZeroFirstThousand.PageParams(r.URL.Query())
		return s.ListBuilds(r.Context(), r.PathValue("buildSourceId"), cursor, limit)
	}, toBuildList))
	mux.HandleFunc("GET /v1/build-sources/{buildSourceId}/builds/{buildId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetBuild(r.Context(), r.PathValue("buildSourceId"), r.PathValue("buildId"))
	}))
}

var buildRunGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildRun",
	Fields: graphql.Fields{
		"id":              gqlutil.StrField(func(r *BuildRunView) any { return r.ID }),
		"status":          gqlutil.StrField(func(r *BuildRunView) any { return r.Status }),
		"buildStartedAt":  gqlutil.OptionalStrField(func(r *BuildRunView) any { return r.BuildStartedAt }),
		"buildFinishedAt": gqlutil.OptionalStrField(func(r *BuildRunView) any { return r.BuildFinishedAt }),
		"runtime":         gqlutil.OptionalStrField(func(r *BuildRunView) any { return r.Runtime }),
		"commitId":        gqlutil.OptionalStrField(func(r *BuildRunView) any { return r.CommitID }),
		"commitUrl":       gqlutil.OptionalStrField(func(r *BuildRunView) any { return r.CommitURL }),
	},
})

var buildImageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildImage",
	Fields: graphql.Fields{
		"sha":                  gqlutil.OptionalStrField(func(i *BuildImageView) any { return i.SHA }),
		"ref":                  gqlutil.OptionalStrField(func(i *BuildImageView) any { return i.Ref }),
		"imageUrl":             gqlutil.OptionalStrField(func(i *BuildImageView) any { return i.ImageURL }),
		"registryCredentialId": gqlutil.StrField(func(i *BuildImageView) any { return i.RegistryCredentialID }),
	},
})

// buildDeployRefGQLType is a deploy that ships the build. Its service's name
// and type, its createdAt and its triggerDetails are a row of Render's Linked
// Services tab (w2/091: Service, Trigger, Deployed).
var buildDeployRefGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildDeployRef",
	Fields: graphql.Fields{
		"serviceId":      gqlutil.StrField(func(r BuildDeployRef) any { return r.ServiceID }),
		"deployId":       gqlutil.StrField(func(r BuildDeployRef) any { return r.DeployID }),
		"serviceName":    gqlutil.OptionalStrField(func(r BuildDeployRef) any { return r.ServiceName }),
		"serviceType":    gqlutil.OptionalStrField(func(r BuildDeployRef) any { return r.ServiceType }),
		"createdAt":      gqlutil.TimeField(func(r BuildDeployRef) any { return r.Deploy.CreatedAt }),
		"triggerDetails": gqlutil.Typed(graphql.NewNonNull(deployTriggerDetailsGQLType), func(r BuildDeployRef) any { return r.Deploy }),
	},
})

var skippedBuildServiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SkippedBuildService",
	Fields: graphql.Fields{
		"serviceId": gqlutil.StrField(func(s SkippedBuildService) any { return s.ServiceID }),
		"reason":    gqlutil.StrField(func(s SkippedBuildService) any { return s.Reason }),
	},
})

var queuedBuildServiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "QueuedBuildService",
	Fields: graphql.Fields{
		"serviceId": gqlutil.StrField(func(s QueuedBuildService) any { return s.ServiceID }),
	},
})

var buildDeployScopeInputGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BuildDeployScopeInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"serviceScope": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"serviceIds":   &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(graphql.String))},
	},
})

// linkedServiceGQLType is one entry of linkServicesToBuildSource's services.
var linkedServiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "LinkedBuildSourceService",
	Fields: graphql.Fields{
		"serviceId":           gqlutil.ReqStrField(func(l LinkedService) any { return l.ServiceID }),
		"status":              gqlutil.ReqStrField(func(l LinkedService) any { return l.Status }),
		"deployId":            gqlutil.OptionalStrField(func(l LinkedService) any { return l.DeployID }),
		"deploySkippedReason": gqlutil.OptionalStrField(func(l LinkedService) any { return l.DeploySkippedReason }),
		"error":               gqlutil.OptionalStrField(func(l LinkedService) any { return l.Error }),
	},
})

var linkServicesResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "LinkServicesToBuildSourceResult",
	Fields: graphql.Fields{
		"build": gqlutil.Typed(buildGQLType, func(r LinkServicesResult) any {
			if r.Build == nil {
				return nil
			}
			return *r.Build
		}),
		"services": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(linkedServiceGQLType))), func(r LinkServicesResult) any { return r.Services }),
	},
})

var buildGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Build",
	Fields: graphql.Fields{
		"id":              gqlutil.StrField(func(b BuildView) any { return b.ID }),
		"buildSourceId":   gqlutil.StrField(func(b BuildView) any { return b.BuildSourceID }),
		"buildRun":        gqlutil.Typed(buildRunGQLType, func(b BuildView) any { return b.BuildRun }),
		"image":           gqlutil.Typed(buildImageGQLType, func(b BuildView) any { return b.Image }),
		"deploys":         gqlutil.Typed(graphql.NewList(buildDeployRefGQLType), func(b BuildView) any { return b.Deploys }),
		"skippedServices": gqlutil.Typed(graphql.NewList(skippedBuildServiceGQLType), func(b BuildView) any { return b.SkippedServices }),
		"queuedServices":  gqlutil.Typed(graphql.NewList(queuedBuildServiceGQLType), func(b BuildView) any { return b.QueuedServices }),
		"cursor":          gqlutil.StrField(func(b BuildView) any { return b.deployID }),
		"createdAt":       gqlutil.StrField(func(b BuildView) any { return b.CreatedAt }),
		"updatedAt":       gqlutil.StrField(func(b BuildView) any { return b.UpdatedAt }),
	},
})

func (s *Service) buildGQLQueryFields() graphql.Fields {
	return graphql.Fields{
		"builds": &graphql.Field{
			Type: graphql.NewList(buildGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{"buildSourceId": gqlutil.ReqArg(graphql.String)}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// The build source authorizes before the limit is judged,
				// like the REST builds read: an unauthorized caller reads
				// the authz refusal, never the limit's 400. The As seam
				// keeps the audit verb the s.ListBuilds call recorded
				// instead of the closure's frame.
				ctx, carrier, err := s.buildSourceAppAs(p.Context, "deploys.ListBuilds", core.RelCanViewActivity, p.Args["buildSourceId"].(string))
				if err != nil {
					return nil, err
				}
				limit, err := gqlutil.PageLimitOrDefault(p.Args, core.ZeroFirstThousand)
				if err != nil {
					return nil, err
				}
				builds, err := s.listBuildsFetched(ctx, carrier, gqlutil.Str(p.Args, "cursor"), limit)
				if err != nil {
					return nil, err
				}
				if err := s.withBuildDeploys(p.Context, builds, gqlBuildReads(p)); err != nil {
					return nil, err
				}
				return builds, nil
			},
		},
		"build": &graphql.Field{
			Type: buildGQLType,
			Args: graphql.FieldConfigArgument{
				"buildSourceId": gqlutil.ReqArg(graphql.String),
				"id":            gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				build, err := s.GetBuild(p.Context, p.Args["buildSourceId"].(string), p.Args["id"].(string))
				if err != nil {
					return nil, err
				}
				builds := []BuildView{build}
				if err := s.withBuildDeploys(p.Context, builds, gqlBuildReads(p)); err != nil {
					return nil, err
				}
				return builds[0], nil
			},
		},
	}
}

func (s *Service) buildGQLMutationFields() graphql.Fields {
	return graphql.Fields{
		"triggerBuild": &graphql.Field{
			Type: buildGQLType,
			Args: graphql.FieldConfigArgument{
				"buildSourceId": gqlutil.ReqArg(graphql.String),
				"clearCache":    gqlutil.Arg(graphql.String),
				"deploy":        gqlutil.Arg(buildDeployScopeInputGQLType),
				// Render's dashboard sends Build a specific commit's choice
				// as buildArtifactSourceV2's input.commitId (w2/m862), with
				// REST's and MCP's rules (w41/m2).
				"commitId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				clearCache, invalid := clearCacheArg(p.Args["clearCache"])
				res, err := s.TriggerBuild(p.Context, p.Args["buildSourceId"].(string), BuildRequest{
					ClearCache: clearCache,
					Deploy:     gqlBuildDeployScope(p.Args),
					CommitID:   gqlutil.StrPtr(p.Args, "commitId"),
					invalid:    invalid,
				})
				if err != nil {
					return nil, err
				}
				if gqlBuildReads(p).people {
					s.withBuildDeployPeople(p.Context, res.Deploys)
				}
				return res.BuildView, nil
			},
		},
		// linkServicesToBuildSource is REST's link-services-to-build-source
		// (w2/m914): the dashboard's Link services modal sends it.
		"linkServicesToBuildSource": &graphql.Field{
			Type: graphql.NewNonNull(linkServicesResultGQLType),
			Args: graphql.FieldConfigArgument{
				"buildSourceId": gqlutil.ReqArg(graphql.String),
				"serviceIds":    gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"deploy":        gqlutil.Arg(buildDeployScopeInputGQLType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.LinkServices(p.Context, p.Args["buildSourceId"].(string), LinkServicesRequest{
					ServiceIDs: gqlutil.StringList(p.Args["serviceIds"]),
					Deploy:     gqlBuildDeployScope(p.Args),
				})
			},
		},
	}
}

// gqlBuildDeployScope is a mutation's deploy argument (BuildDeployScopeInput),
// nil when omitted.
func gqlBuildDeployScope(args map[string]any) *BuildDeployScope {
	raw, ok := args["deploy"].(map[string]any)
	if !ok || raw == nil {
		return nil
	}
	scope, _ := raw["serviceScope"].(string)
	out := &BuildDeployScope{ServiceScope: scope}
	if sids := gqlutil.StringList(raw["serviceIds"]); sids != nil {
		out.ServiceIDs = &sids
	}
	return out
}

type buildSourceArgs struct {
	BuildSourceID string `json:"buildSourceId" jsonschema:"the build source id (bds-…)"`
}

type triggerBuildArgs struct {
	buildSourceArgs
	// ClearCache is a boolean, as on trigger_deploy (Render's MCP shape), or
	// Render's REST strings clear and do_not_clear.
	ClearCache any `json:"clearCache,omitempty" jsonschema:"true (or the REST string clear) builds without importing prior cached layers, as trigger_deploy's clearCache does"`
	// Deploy selects which linked services the build deploys to (Render's
	// deploy.serviceScope: autodeploy_only, none, or custom with serviceIds).
	Deploy *BuildDeployScope `json:"deploy,omitempty" jsonschema:"optional deploy scope: {serviceScope: autodeploy_only|none|custom, serviceIds?: [...]}; omitted defaults to autodeploy_only"`
	// CommitID is Render's commitId: a commit to build instead of the
	// branch head.
	CommitID *string `json:"commitId,omitempty" jsonschema:"optional SHA (or Git ref) of a commit in the build source's repository to build instead of the branch head; requires deploy.serviceScope none or custom, and a commit that is not the branch head turns auto-deploy off on each service the build deploys"`
}

type listBuildsArgs struct {
	BuildSourceID string `json:"buildSourceId" jsonschema:"the build source id (bds-…)"`
	Cursor        string `json:"cursor,omitempty" jsonschema:"the cursor of the previous page's last build"`
	Limit         *int   `json:"limit,omitempty" jsonschema:"page size, default 20, at most 100"`
}

type listBuildsResult struct {
	Builds []buildWithCursor `json:"builds"`
}

type getBuildArgs struct {
	BuildSourceID string `json:"buildSourceId" jsonschema:"the build source id (bds-…)"`
	BuildID       string `json:"buildId" jsonschema:"the build id (bld-…)"`
}

func (s *Service) registerBuildTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "trigger_build_source_build",
		Title:       "Trigger build source build",
		Description: "Build a git build source's branch head, or the commit commitId names, even when an up-to-date build exists. clearCache: true (or the REST string clear) builds without prior cached layers, as Render's trigger-build-source-build. Optional deploy.serviceScope (autodeploy_only, none, or custom with serviceIds) chooses which linked services deploy; commitId requires none or custom, and a commit that is not the branch head turns auto-deploy off on each service the build deploys. Returns the build with deploys, skippedServices and queuedServices (services whose deploy waits behind one in progress).",
		InputSchema: mcputil.InputSchema[triggerBuildArgs](
			mcputil.PropTypes("clearCache", "boolean", "string"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in triggerBuildArgs) (*mcp.CallToolResult, TriggerBuildResult, error) {
		clearCache, invalid := clearCacheArg(in.ClearCache)
		b, err := s.TriggerBuild(ctx, in.BuildSourceID, BuildRequest{ClearCache: clearCache, Deploy: in.Deploy, CommitID: in.CommitID, invalid: invalid})
		return nil, b, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_build_source_builds",
		Title:       "List build source builds",
		Description: "List a build source's builds, newest first, with a cursor per build for paging. Each build is as get_build_source_build returns it.",
		InputSchema: mcputil.InputSchema[listBuildsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listBuildsArgs) (*mcp.CallToolResult, listBuildsResult, error) {
		// The build source authorizes before the limit is judged, like
		// the REST builds read: an unauthorized caller reads the authz
		// refusal, never the limit's 400. The As seam keeps the audit
		// verb the s.ListBuilds call recorded instead of the closure's
		// frame.
		ctx, carrier, err := s.buildSourceAppAs(ctx, "deploys.ListBuilds", core.RelCanViewActivity, in.BuildSourceID)
		if err != nil {
			return nil, listBuildsResult{}, err
		}
		limit, err := core.ZeroFirstThousand.PageLimitOrDefault(in.Limit)
		if err != nil {
			return nil, listBuildsResult{}, err
		}
		builds, err := s.listBuildsFetched(ctx, carrier, in.Cursor, limit)
		return nil, listBuildsResult{Builds: toBuildList(builds)}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_build_source_build",
		Title:       "Get build source build",
		Description: "Get one build of a build source: its run status, commit and timing, or the image for an image-backed source.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getBuildArgs) (*mcp.CallToolResult, BuildView, error) {
		b, err := s.GetBuild(ctx, in.BuildSourceID, in.BuildID)
		return nil, b, err
	})
}

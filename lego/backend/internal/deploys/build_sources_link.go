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
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's link-services-to-build-source (w2/m914, ADR097): link several
// services to a build source in one call, each on its own, and deploy the
// newly linked ones from one shared build.

// Render's link-services-to-build-source services[].status values.
const (
	LinkStatusLinked                 = "linked"
	LinkStatusLinkedDeployQueued     = "linked_deploy_queued"
	LinkStatusLinkedDeployNotStarted = "linked_deploy_not_started"
	LinkStatusNotLinked              = "not_linked"
)

// linkConcurrency bounds how many services one link call links, or deploys,
// at once: the dashboard's Link services modal linked six at a time before
// this call replaced its fan-out (w36/m838).
const linkConcurrency = 6

// LinkServicesRequest is Render's link-services-to-build-source body.
type LinkServicesRequest struct {
	ServiceIDs []string          `json:"serviceIds"`
	Deploy     *BuildDeployScope `json:"deploy,omitempty"`
}

// LinkedService is one entry of Render's link-services-to-build-source
// services: what happened to one requested service.
type LinkedService struct {
	ServiceID           string `json:"serviceId"`
	Status              string `json:"status"`
	DeployID            string `json:"deployId,omitempty"`
	DeploySkippedReason string `json:"deploySkippedReason,omitempty"`
	Error               string `json:"error,omitempty"`
}

// LinkServicesResult is Render's link-services-to-build-source 200: one
// entry per distinct service in request order, and the build the deploys
// use, absent when no deploy started or the build source is image-based.
type LinkServicesResult struct {
	Build    *BuildView      `json:"build,omitempty"`
	Services []LinkedService `json:"services"`
}

// AuditVerbLinkServices names the authorizations LinkServices makes from the
// goroutines that link and deploy its services, whose frames name no verb.
const AuditVerbLinkServices = "deploys.LinkServices"

// linkTarget is a linked service the call deploys: its entry's index and the
// service as linked.
type linkTarget struct {
	i   int
	app *appv1alpha1.App
}

// LinkServices is Render's link-services-to-build-source: each service in
// req.ServiceIDs links to build source id as Render's update-service
// buildSourceId does (apps' LinkBuildSource, with the command the service
// has), a refusal failing that service alone. Nothing links when the batch
// would take the source past 150 linked services, when req.Deploy is invalid,
// or when the caller may not deploy a service deploy.serviceIds names.
//
// By default each newly linked service with auto-deploy on deploys; none
// deploys with serviceScope none; with custom, the listed services deploy
// whatever their auto-deploy. The services that deploy share one build: the
// source's up-to-date build when it has one (upToDateBuild), else its build
// of the branch head still running (openHeadBuild), else one new build. Each
// deploy waits for a build still running, as trigger-build-source-build's
// planned deploys do. A suspended service is skipped with Render's reason
// suspended.
func (s *Service) LinkServices(ctx context.Context, id string, req LinkServicesRequest) (LinkServicesResult, error) {
	ctx = core.WithAuditVerb(ctx, AuditVerbLinkServices)
	if err := s.RequireMissingKeyGrants(ctx, core.KeyBuildSourcesManage, core.KeyServicesManage); err != nil {
		return LinkServicesResult{}, err
	}
	// A deploying scope needs deploys.run too, judged with the other grants
	// before the source lookup and the body's validation: a narrowed key
	// without it reads api_key_permission_denied, never a 400. A scope of
	// none deploys nothing and needs no grant.
	if buildDeployScopeDeploys(req.Deploy) {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyDeploysRun); err != nil {
			return LinkServicesResult{}, err
		}
	}
	_, carrier, err := s.buildSourceApp(ctx, core.RelCanView, id)
	if err != nil {
		return LinkServicesResult{}, err
	}
	if req.ServiceIDs == nil {
		return LinkServicesResult{}, fmt.Errorf("%w: serviceIds is required", core.ErrBadRequest)
	}
	id = core.AppPublicID(carrier)
	scope, deployIDs, err := parseBuildDeployScope(req.Deploy)
	if err != nil {
		return LinkServicesResult{}, err
	}
	// The batch names services by identity, not by spelling: resolve each id
	// to its canonical public id so the ceiling check, the deploy-subset
	// check and the entries all read the same set the single link's gate
	// reads. A service named twice, by its srv- id and by its name, is then
	// one entry with one link and one deploy, as TriggerBuild's custom scope
	// already treats it (w34-routine/412).
	serviceIDs := s.canonicalServiceIDs(ctx, distinctServiceIDs(req.ServiceIDs))
	// One entry per distinct service, in first-occurrence order: Render's "A
	// repeated ID has one entry".
	seen := make(map[string]bool, len(serviceIDs))
	uniq := make([]string, 0, len(serviceIDs))
	for _, sid := range serviceIDs {
		if !seen[sid] {
			seen[sid] = true
			uniq = append(uniq, sid)
		}
	}
	serviceIDs = uniq
	deployIDs = s.canonicalServiceIDs(ctx, deployIDs)
	for _, sid := range deployIDs {
		if !slices.Contains(serviceIDs, sid) {
			// The entry is not repeated: it may name nothing (w22/m1214).
			return LinkServicesResult{}, fmt.Errorf("%w: deploy.serviceIds must name only services in serviceIds", core.ErrBadRequest)
		}
	}
	// Render: "You must be authorized to trigger a deploy for each service
	// that you include in this list", checked before anything links.
	for _, sid := range deployIDs {
		if _, err := s.AuthorizeApp(ctx, core.RelCanOperate, sid); err != nil {
			return LinkServicesResult{}, err
		}
	}
	if s.CheckBuildSourceLinks == nil || s.LinkBuildSource == nil {
		return LinkServicesResult{}, fmt.Errorf("%w: linking services needs the control plane", core.ErrUnavailable)
	}
	alreadyLinked, err := s.CheckBuildSourceLinks(ctx, carrier, serviceIDs)
	if err != nil {
		return LinkServicesResult{}, err
	}

	out := make([]LinkedService, len(serviceIDs))
	linked := make([]*appv1alpha1.App, len(serviceIDs))
	eachBounded(len(serviceIDs), func(i int) {
		out[i] = LinkedService{ServiceID: serviceIDs[i], Status: LinkStatusNotLinked}
		a, err := s.linkService(ctx, serviceIDs[i], id)
		if err != nil {
			out[i].Error = publicMessage(err)
			return
		}
		out[i].Status, linked[i] = LinkStatusLinked, a
	})

	var targets []linkTarget
	for i, a := range linked {
		switch {
		case a == nil:
		case scope == BuildDeployScopeCustom && slices.Contains(deployIDs, serviceIDs[i]),
			scope == BuildDeployScopeAutoDeployOnly && a.Spec.AutoDeploy && !alreadyLinked[core.AppPublicID(a)]:
			targets = append(targets, linkTarget{i: i, app: a})
		}
	}
	return LinkServicesResult{Build: s.deployLinked(ctx, id, carrier, targets, out), Services: out}, nil
}

// canonicalServiceIDs resolves each id to the public id of the service it
// names, best-effort: an id that does not resolve stays as-is, and the link
// pass reports that entry's refusal, exactly as an unknown id today. A
// view-denied service keeps its spelling for the same reason: its link still
// runs under its own create grant.
func (s *Service) canonicalServiceIDs(ctx context.Context, ids []string) []string {
	out := make([]string, len(ids))
	for i, sid := range ids {
		out[i] = sid
		if a, err := s.AuthorizeApp(ctx, core.RelCanView, sid); err == nil {
			if id := core.AppPublicID(a); id != "" {
				out[i] = id
			}
		}
	}
	return out
}

// linkService links service sid to build source id through apps and reads it
// back as linked.
func (s *Service) linkService(ctx context.Context, sid, id string) (*appv1alpha1.App, error) {
	if err := s.LinkBuildSource(ctx, sid, id); err != nil {
		return nil, err
	}
	return s.AuthorizeApp(ctx, core.RelCanView, sid)
}

// deployLinked deploys each of targets from one build of carrier and records
// each outcome in out. It answers the build they share, nil when none
// started or carrier is image-based.
func (s *Service) deployLinked(ctx context.Context, id string, carrier *appv1alpha1.App, targets []linkTarget, out []LinkedService) *BuildView {
	ctx = core.WithAuditVerb(ctx, AuditVerbLinkServices)
	var deploy []linkTarget
	for _, t := range targets {
		if t.app.Spec.Suspended {
			out[t.i].Status, out[t.i].DeploySkippedReason = LinkStatusLinkedDeployNotStarted, SkipReasonSuspended
			out[t.i].Error = fmt.Sprintf("service %s is suspended", out[t.i].ServiceID)
			continue
		}
		deploy = append(deploy, t)
	}
	if len(deploy) == 0 {
		return nil
	}
	notStarted := func(t linkTarget, err error) {
		out[t.i].Status, out[t.i].Error = LinkStatusLinkedDeployNotStarted, publicMessage(err)
	}

	build, served := s.upToDateBuild(ctx, carrier)
	var open *store.Deploy
	if build == nil {
		open = s.openHeadBuild(ctx, carrier)
	}
	if open != nil {
		bv, err := s.planOnOpenBuild(ctx, id, *open, deploy, out)
		if !errors.Is(err, store.ErrBuildClosed) {
			if err != nil {
				for _, t := range deploy {
					notStarted(t, err)
				}
			}
			return bv
		}
		// It closed meanwhile: a build that went live is now up to date.
		fresh := &appv1alpha1.App{}
		if err := s.Client.Get(ctx, client.ObjectKeyFromObject(carrier), fresh); err == nil {
			carrier = fresh
			build, served = s.upToDateBuild(ctx, carrier)
		}
	}
	if build == nil && carrier.Spec.Repo == "" {
		for _, t := range deploy {
			notStarted(t, errNotBuiltYet(id))
		}
		return nil
	}
	if build != nil {
		eachBounded(len(deploy), func(k int) {
			t := deploy[k]
			d, err := s.trigger(ctx, core.AppPublicID(t.app), TriggerParams{build: build}, store.TriggerAPI)
			switch {
			case err != nil:
				notStarted(t, err)
			case d.Status == store.DeployQueued:
				out[t.i].Status = LinkStatusLinkedDeployQueued
			default:
				out[t.i].DeployID = d.ID
			}
		})
		for _, t := range deploy {
			if out[t.i].Status != LinkStatusLinkedDeployNotStarted {
				return served
			}
		}
		return nil
	}

	bv, err := s.buildLinked(ctx, id, deploy)
	if err != nil {
		for _, t := range deploy {
			notStarted(t, err)
		}
		return nil
	}
	for k, t := range deploy {
		out[t.i].DeployID = bv.Deploys[k].DeployID
	}
	return &bv
}

// buildLinked opens one new build of build source id with a deploy of each
// of targets waiting for it, authorized as trigger-build-source-build is: a
// build is started by whoever may run one, which an API key's Trigger builds
// permission grants.
func (s *Service) buildLinked(ctx context.Context, id string, targets []linkTarget) (BuildView, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyBuildSourcesBuild); err != nil {
		return BuildView{}, err
	}
	bctx, carrier, err := s.buildSourceApp(ctx, core.RelCanOperate, id)
	if err != nil {
		return BuildView{}, err
	}
	// Validation first, in triggerFetched's own order (deleting, then
	// validateTrigger with the empty params buildForTargets triggers), as
	// Trigger's: a suspended carrier is refused on its own merits, never
	// masked by the billing refusal a valid linked build meets below. Both
	// checks are pure reads of the fetched carrier, so triggerFetched
	// re-judging them cannot diverge.
	if err := core.NotFoundIfDeleting(carrier); err != nil {
		return BuildView{}, err
	}
	if err := s.validateTrigger(id, carrier, TriggerParams{}); err != nil {
		return BuildView{}, err
	}
	if err := s.RequireBillingMutation(bctx, carrier.Labels[core.LabelTenant]); err != nil {
		return BuildView{}, err
	}
	apps := make([]*appv1alpha1.App, len(targets))
	for k, t := range targets {
		apps[k] = t.app
	}
	return s.buildForTargets(bctx, id, carrier, BuildDeployScopeCustom, TriggerParams{}, apps)
}

// openHeadBuild is the build of git source carrier still running that the
// services a link deploys wait for, when the source has no up-to-date build,
// instead of opening a second build of the same commit (w2/107), such as the
// first build a source's create starts: its newest open build when that
// builds the branch head. nil otherwise, or when the head or the open build's
// commit cannot be told.
func (s *Service) openHeadBuild(ctx context.Context, carrier *appv1alpha1.App) *store.Deploy {
	if carrier.Spec.Repo == "" {
		return nil
	}
	open, err := s.Store.ListDeploys(ctx, appStoreID(carrier), store.DeployFilter{Statuses: store.OpenDeployStatuses(), Limit: 1})
	if err != nil || len(open) == 0 || open[0].Commit == "" {
		return nil
	}
	head, err := s.lookupCommit(ctx, carrier, "")
	if err != nil || head.Hash != open[0].Commit {
		return nil
	}
	return &open[0]
}

// planOnOpenBuild plans a deploy of each of targets on open, a build of
// build source id still running, as trigger-build-source-build plans its
// deploys: each waits for the build and ships it when it succeeds
// (BuildSucceeded promotes it whatever the build's scope), or closes with it.
// Planning starts no build, so it needs what buildLinked needs except the
// permission to build. store.ErrBuildClosed, with nothing planned, when the
// build closed first.
func (s *Service) planOnOpenBuild(ctx context.Context, id string, open store.Deploy, targets []linkTarget, out []LinkedService) (*BuildView, error) {
	bctx, carrier, err := s.buildSourceApp(ctx, core.RelCanOperate, id)
	if err != nil {
		return nil, err
	}
	// Validation first, in buildLinked's own order (deleting, then
	// validateTrigger with the empty params a linked build triggers), as
	// this verb needs what buildLinked needs except the permission to
	// build: a suspended carrier is refused on its own merits and plans
	// nothing, never masked by the billing refusal a valid plan meets
	// below. Both checks are pure reads of the fetched carrier.
	if err := core.NotFoundIfDeleting(carrier); err != nil {
		return nil, err
	}
	if err := s.validateTrigger(id, carrier, TriggerParams{}); err != nil {
		return nil, err
	}
	if err := s.RequireBillingMutation(bctx, carrier.Labels[core.LabelTenant]); err != nil {
		return nil, err
	}
	aw, ok := s.Store.(buildAwaitingDeployStore)
	if !ok {
		return nil, fmt.Errorf("%w: build deploy scope requires the control plane", core.ErrUnavailable)
	}
	appIDs := make([]string, len(targets))
	for k, t := range targets {
		appIDs[k] = appStoreID(t.app)
	}
	planned, err := aw.CreateAwaitingDeploysOnOpenBuild(bctx, appStoreID(carrier), store.DeployBuildID(open.ID), appIDs, store.TriggerAPI, open.CommitInfo(), s.ActingSubject(bctx))
	if err != nil {
		return nil, err
	}
	for k, t := range targets {
		out[t.i].DeployID = planned[k].ID
	}
	bv := buildView(carrier, id, view(carrier, open))
	return &bv, nil
}

// upToDateBuild is the build of carrier that the services a link deploys
// share without building: Render's "If the build source has an up-to-date
// build, they deploy it instead of starting a new one". An image source's
// is its image, answered with no build view (Render's response has none). A
// git source's is its current build when that built the branch head, with
// its view. nil when the source has not built, or when the head or the
// current build's commit cannot be told, which starts a new build.
func (s *Service) upToDateBuild(ctx context.Context, carrier *appv1alpha1.App) (*sourceBuild, *BuildView) {
	build, served := s.currentBuild(ctx, carrier)
	if build == nil || carrier.Spec.Repo == "" {
		return build, nil
	}
	if served.Commit == "" {
		return nil, nil
	}
	head, err := s.lookupCommit(ctx, carrier, "")
	if err != nil || head.Hash != served.Commit {
		return nil, nil
	}
	bv := buildView(carrier, core.AppPublicID(carrier), view(carrier, served))
	return build, &bv
}

// distinctServiceIDs is ids trimmed, each once, in first-occurrence order:
// Render's "A repeated ID has one entry".
func distinctServiceIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, sid := range ids {
		sid = strings.TrimSpace(sid)
		if !seen[sid] {
			seen[sid] = true
			out = append(out, sid)
		}
	}
	return out
}

// eachBounded runs fn for each index below n, at most linkConcurrency at a
// time, and waits for all of them.
func eachBounded(n int, fn func(int)) {
	var g errgroup.Group
	g.SetLimit(linkConcurrency)
	for i := range n {
		g.Go(func() error {
			fn(i)
			return nil
		})
	}
	_ = g.Wait()
}

// publicMessage is what a REST refusal of err would say, which an entry's
// error reports: an internal failure's cause is logged, never shown.
func publicMessage(err error) string {
	status, message, _ := core.ErrorReply(err)
	if status == http.StatusInternalServerError {
		log.Printf("deploys: link services: %v", err)
	}
	return message
}

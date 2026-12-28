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
	"log"
	"slices"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Wait overlap policy for the deploys bex-api opens without the
// operator's pin. Render lets an in-progress deploy finish before the most
// recently triggered one runs — the default for every workspace created on or
// after 2025-07-14, which is every bex workspace — and that holds for a restart
// ("a special form of manual deploy") and a rollback ("a new deploy using the
// target deploy's build artifact") as for any other deploy
// (render.com/docs/deploys, render.com/docs/rollbacks).
//
// The operator pins the release in flight once it adopted it — a source build,
// a saved prebuilt image, or a selected release (w8/m119, w4/635, w4/661) —
// but a newer selection written to the App (Restart, Rollback, an image
// override) overrides it, so such a deploy waits here, at the row level: it
// holds the latest-pending slot with no release and no App CR change, and runs
// once nothing is in flight. A Restart waits behind any deploy (w5/m284),
// restarting what serves once that deploy settles; a Rollback or an image
// override waits behind any deploy, and any deploy this service opens waits
// behind one of those (w4/652), which also covers a selection the operator has
// not adopted yet. A plain deploy waits here too while the deploy ahead of it
// has not been adopted (w8/387), since written to the App it would replace
// that deploy. An environment "Save and deploy" (w4/667) and an environment
// group's deploy (w34-routine/646) select the build serving when they run, so
// they wait here too (rollout.Tracker.DeferServedBuild opens them), and so does
// a setting saved behind a Rollback or an image override (w34-routine/649) or
// behind a deploy of the saved source (w7/118):
// rollout.Tracker.DeploySavedChange runs all three. One that takes the place of a
// waiting deploy of code runs that code instead, as that deploy would have
// (store.DeferredRequest.ShipsCode, w7/m1097). A git push and a build-source
// fan-out wait here behind a deploy the operator has not adopted (w8/390);
// behind an adopted one they and a Blueprint sync write through and wait behind
// the operator's pin, and a Blueprint sync, or a configuration save that does
// not wait here, waits for that adoption first (rollout.AwaitAdoption).

// DeployDeferrer is the store capability a waiting deploy needs;
// *store.PGStore provides it. Without it the deploy replaces the one in
// flight, as it did before w5/m284.
type DeployDeferrer interface {
	CreateDeferredDeploy(ctx context.Context, d store.Deploy, req store.DeferredRequest) (store.Deploy, bool, error)
}

// DeferredDeployQueue is what the deferred-deploy worker and Cancel read and
// close: a close lands only on a row still waiting.
type DeferredDeployQueue interface {
	ListDeferredDeploys(ctx context.Context, limit int) ([]store.DeferredDeploy, error)
	CancelDeferredDeploy(ctx context.Context, id, reason string, by store.DeployCanceler) (bool, error)
}

// deferredDeployChecker is openRelease's pre-check for a deferred deploy.
type deferredDeployChecker interface {
	CheckDeferredDeploy(ctx context.Context, id, appID string) error
}

var (
	_ DeployDeferrer        = (*store.PGStore)(nil)
	_ DeferredDeployQueue   = (*store.PGStore)(nil)
	_ deferredDeployChecker = (*store.PGStore)(nil)
)

// deferDeploy records d, a deploy of a, as waiting for the deploy in flight
// when waits says it must, judged on a as re-read under the trigger lock.
// deferred=false means nothing is in flight, waits declined, or the deploy is
// a deferred one already running (the worker's own call), and the caller
// deploys now.
func (s *Service) deferDeploy(ctx context.Context, a *appv1alpha1.App, d store.Deploy, req store.DeferredRequest, waits func(context.Context, *appv1alpha1.App) (bool, error)) (DeployView, bool, error) {
	d.AppID = appStoreID(a)
	if d.AppID == "" || store.DeferredDeployID(ctx) != "" {
		return DeployView{}, false, nil
	}
	if awaitingID := store.AwaitingBuildDeployID(ctx); awaitingID != "" {
		aw, ok := s.Store.(buildAwaitingDeployStore)
		if !ok {
			return DeployView{}, false, nil
		}
		var deferred bool
		err := s.withTriggerLock(ctx, d.AppID, func(ctx context.Context) error {
			if err := core.RereadApp(ctx, s.Client, a); err != nil {
				return err
			}
			if err := core.NotFoundIfDeleting(a); err != nil {
				return err
			}
			if wait, err := waits(ctx, a); err != nil || !wait {
				return err
			}
			var err error
			d, deferred, err = aw.DeferAwaitingBuildDeploy(store.WithAdoptedRelease(ctx, a), awaitingID, d.AppID, req)
			if err == nil && deferred {
				err = s.disableAutoDeployWhenWaiting(ctx, a, d, req)
			}
			return err
		})
		if err != nil || !deferred {
			return DeployView{}, false, err
		}
		return view(a, d), true, nil
	}
	deferrer, ok := s.Store.(DeployDeferrer)
	if !ok {
		return DeployView{}, false, nil
	}
	var deferred bool
	err := s.withTriggerLock(ctx, d.AppID, func(ctx context.Context) error {
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return err
		}
		if err := core.NotFoundIfDeleting(a); err != nil {
			return err
		}
		if wait, err := waits(ctx, a); err != nil || !wait {
			return err
		}
		// A waiting deploy whose deploy ahead has ended is the one in
		// progress: this one waits behind it rather than replacing it
		// (w8/396).
		var err error
		d, deferred, err = deferrer.CreateDeferredDeploy(store.WithAdoptedRelease(ctx, a), d, req)
		if err == nil && deferred {
			err = s.disableAutoDeployWhenWaiting(ctx, a, d, req)
		}
		return err
	})
	if err != nil || !deferred {
		return DeployView{}, false, err
	}
	return view(a, d), true, nil
}

// disableAutoDeployWhenWaiting turns auto-deploy off the moment a rollback
// (w41/004), a dashboard specific-commit deploy or a hook's ref is recorded as
// waiting, under the trigger lock its caller holds, and records the event then
// (w4/m992). A push before the waiting deploy opens would otherwise find
// auto-deploy on and supersede it, shipping the very commit the rollback
// meant to leave. The deploy opening later finds auto-deploy already off and
// records nothing again; canceling it leaves auto-deploy off.
// disableAutoDeployWithReason turns auto-deploy off on a when it is currently
// on, stamps reason, and returns the prior Render autoDeployTrigger (or "" when
// auto-deploy was already off). Shared by the immediate and waiting rollback
// and specific-commit deploy writes, and by a build source's build of a commit
// behind its branch head (disableAutoDeployForCommitBuild).
func disableAutoDeployWithReason(a *appv1alpha1.App, reason string) string {
	if !a.Spec.AutoDeploy {
		return ""
	}
	fromTrigger := core.RenderAutoDeployTrigger(true, a.Spec.AutoDeployTrigger)
	a.Spec.AutoDeploy = false
	core.SetAutoDeployDisabledReason(a, reason)
	return fromTrigger
}

func (s *Service) disableAutoDeployWhenWaiting(ctx context.Context, a *appv1alpha1.App, d store.Deploy, req store.DeferredRequest) error {
	if !req.DisableAutoDeploy {
		return nil
	}
	reason := core.AutoDeployReasonManualDeploy
	if d.Trigger == store.TriggerRollback {
		reason = core.AutoDeployReasonRollback
	}
	return s.patchAutoDeployOff(ctx, a, reason)
}

// patchAutoDeployOff writes auto-deploy off on a, read under its caller's
// trigger lock, and records the switch-off with reason. A service already off
// is neither written nor recorded. The deploy that turns it off is recorded by
// then, so a write that loses to another, such as the operator's status during
// the deploy in progress, is made again: left on, auto-deploy would let the next
// push replace that deploy (w34-routine/665).
func (s *Service) patchAutoDeployOff(ctx context.Context, a *appv1alpha1.App, reason string) error {
	if !a.Spec.AutoDeploy {
		return nil
	}
	fromTrigger := ""
	if err := rollout.PatchAppLocked(ctx, s.Client, a, func(a *appv1alpha1.App) error {
		fromTrigger = disableAutoDeployWithReason(a, reason)
		return nil
	}); err != nil {
		return err
	}
	if fromTrigger != "" {
		s.recordAutoDeployDisabled(ctx, a, fromTrigger, reason)
	}
	return nil
}

type deferredRequesterKey struct{}

// withDeferredRequester carries who asked for the waiting deploy r to its run,
// which has no caller of its own. It is not the run's identity: only
// recordAutoDeployDisabled reads it, so nothing the run reaches authorizes or
// attributes as that person. A deploy nobody asked for (a git push) has none.
func withDeferredRequester(ctx context.Context, r store.DeferredDeploy) context.Context {
	if r.TriggeredBy == "" {
		return ctx
	}
	method := core.MethodSession
	if r.TriggeredWithAPIKey {
		method = core.MethodOAuth2
	}
	return context.WithValue(ctx, deferredRequesterKey{}, core.Identity{Subject: r.TriggeredBy, Method: method})
}

// recordAutoDeployDisabled is RecordAutoDeployDisabled naming the person who
// asked for a waiting deploy when it is that deploy's run that turns
// auto-deploy off: someone turned it back on while the deploy waited.
func (s *Service) recordAutoDeployDisabled(ctx context.Context, a *appv1alpha1.App, fromTrigger, reason string) {
	if requester, ok := ctx.Value(deferredRequesterKey{}).(core.Identity); ok {
		ctx = core.WithIdentity(ctx, requester)
	}
	s.RecordAutoDeployDisabled(ctx, a, fromTrigger, reason)
}

// alwaysWaits is deferDeploy's rule for a deploy that selects its own release
// (Restart, Rollback): it waits behind whatever is in flight.
func alwaysWaits(context.Context, *appv1alpha1.App) (bool, error) { return true, nil }

// deployAheadUnadopted reports that the deploy in progress for a carries a
// release the operator has not adopted yet (w8/387): the deploy executing, or
// the one waiting once the deploy ahead of it has ended (w8/396). Written to
// the App before then, a release replaces it, and the deploy a 201 named never
// runs (rollout.DeployAheadUnadopted, the rule every release writer shares).
func (s *Service) deployAheadUnadopted(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	return rollout.DeployAheadUnadopted(ctx, s.Store, a)
}

// whileAutoDeployOn is waits for a deploy nobody asked for: it ends with
// rollout.ErrAutoDeployOff when the App, re-read under the trigger lock, has
// auto-deploy off.
func whileAutoDeployOn(waits func(context.Context, *appv1alpha1.App) (bool, error)) func(context.Context, *appv1alpha1.App) (bool, error) {
	return func(ctx context.Context, a *appv1alpha1.App) (bool, error) {
		if err := rollout.RequireAutoDeploy(a); err != nil {
			return false, err
		}
		return waits(ctx, a)
	}
}

// DeferNewCommit opens a git push's deploy of commit as a deploy waiting
// behind one the operator has not adopted yet (w8/390), as a trigger waits
// (w8/387): queued, with no App change, and run with that commit by the
// deferred-deploy worker once the deploy ahead has ended. Only waiting
// deploys replace each other, so a newer push replaces this one alone.
// false means nothing waits ahead, and the push writes through.
// rollout.ErrAutoDeployOff means that the service's auto-deploy has been turned
// off since the push read it, and nothing deploys.
func (s *Service) DeferNewCommit(ctx context.Context, a *appv1alpha1.App, commit store.CommitInfo) (bool, error) {
	_, deferred, err := s.deferDeploy(ctx, a, store.Deploy{Trigger: store.TriggerNewCommit}, store.DeferredRequest{CommitID: commit.Hash, ShipsCode: true, Pushed: true}, whileAutoDeployOn(s.deployAheadUnadopted))
	return deferred, err
}

// deferRestart records a Restart that waits for the deploy in flight.
// deferred=false means nothing is in flight (or the service has never been
// live, which Restart's own refusal covers), and the caller restarts now.
func (s *Service) deferRestart(ctx context.Context, service string, a *appv1alpha1.App) (DeployView, bool, error) {
	if _, ok := s.Store.(DeployDeferrer); !ok || appStoreID(a) == "" {
		return DeployView{}, false, nil
	}
	if err := s.validateTrigger(service, a, TriggerParams{restart: true}); err != nil {
		return DeployView{}, false, err
	}
	live, err := s.Store.ListDeploys(ctx, appStoreID(a), store.DeployFilter{Statuses: []string{store.DeployLive}, Limit: 1})
	if err != nil || len(live) == 0 {
		return DeployView{}, false, err
	}
	return s.deferDeploy(ctx, a, store.Deploy{Trigger: store.TriggerRestart, TriggeredBy: s.ActingSubject(ctx)}, store.DeferredRequest{}, alwaysWaits)
}

// DeferredDeployWorker runs each waiting deploy once its app has no deploy in
// flight, and cancels one that has waited longer than any deploy can run.
type DeferredDeployWorker struct {
	Svc      *Service
	Interval time.Duration
	// MaxWait bounds a wait; past it the deploy ahead has outlived every gate
	// timeout (build 125m + rollout 18m), so something is stuck.
	MaxWait time.Duration
	Now     func() time.Time
}

const deferredDeployBatch = 20

func (w *DeferredDeployWorker) Run(ctx context.Context) {
	if w == nil || w.Svc == nil {
		return
	}
	if _, ok := w.Svc.Store.(DeferredDeployQueue); !ok {
		return
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	core.Poll(ctx, "deferred deploy", interval, w.tick)
}

func (w *DeferredDeployWorker) tick(ctx context.Context) error {
	queue := w.Svc.Store.(DeferredDeployQueue)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	waiting, err := queue.ListDeferredDeploys(ctx, deferredDeployBatch)
	if err != nil {
		log.Printf("deferred deploy: list: %v", err)
		return nil
	}
	maxWait := w.MaxWait
	if maxWait <= 0 {
		maxWait = 3 * time.Hour
	}
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	for _, r := range waiting {
		if ctx.Err() != nil {
			return nil
		}
		switch {
		case r.Ready:
			w.Svc.runDeferredDeploy(ctx, queue, r)
		case now().Sub(r.CreatedAt) > maxWait:
			code := appv1alpha1.DeployReasonDeployWaitTimedOut
			if r.Trigger == store.TriggerRestart {
				code = appv1alpha1.DeployReasonRestartWaitTimedOut
			}
			closeDeferredDeploy(ctx, queue, r.ID, appv1alpha1.FormatDeployReason(code,
				appv1alpha1.DeployReasonParam{Name: "wait", Value: maxWait.String()}))
		}
	}
	return nil
}

// runDeferredDeploy runs the waiting deploy's verb through its row, so the
// deploy the caller was answered with is the one that runs. A Restart restarts
// what serves now; a Rollback and any other deploy run as asked. A workspace
// that came under billing enforcement while the deploy waited runs nothing: the
// gate the verb took at enqueue is asked again, and its refusal, like every
// refusal a retry cannot change (permanentFanoutError), ends the row once
// (w22/m1211).
func (s *Service) runDeferredDeploy(ctx context.Context, queue DeferredDeployQueue, r store.DeferredDeploy) {
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, client.MatchingLabels{core.LabelAppID: r.AppID}); err != nil {
		log.Printf("deferred deploy %s: find service: %v", r.ID, err)
		return
	}
	a := deferredDeployApp(list.Items)
	if a == nil || core.NotFoundIfDeleting(a) != nil {
		closeDeferredDeploy(ctx, queue, r.ID, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartServiceGone))
		return
	}
	ctx = withDeferredRequester(store.WithDeferredDeploy(ctx, r.ID), r)
	if scope := cmp.Or(r.BuildDeployScope, r.Request.BuildDeployScope); scope != "" {
		ctx = store.WithBuildDeployScope(ctx, scope)
	}
	service := core.AppPublicName(a)
	err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant])
	switch {
	case err != nil:
	case r.Trigger == store.TriggerRestart:
		_, err = s.restartNow(ctx, service, a)
	case r.Trigger == store.TriggerRollback:
		_, err = s.rollbackFetched(ctx, service, a, r.RollbackOf)
	case r.Request.ServedBuild, r.Trigger == store.TriggerConfigChange && !r.Request.Rebuild:
		err = s.deploySavedChange(ctx, a, r)
	default:
		_, err = s.triggerFetched(ctx, service, a, TriggerParams{
			ImageURL: r.Request.ImageURL, CommitID: r.Request.CommitID, BuildID: r.Request.BuildID,
			DeployMode: r.Request.DeployMode, ClearCache: r.Request.ClearCache, DisableAutoDeploy: r.Request.DisableAutoDeploy,
			pushed: r.Request.Pushed,
		}, r.Trigger)
	}
	switch {
	case err == nil, errors.Is(err, store.ErrDeferredDeployGone):
	case errors.Is(err, store.ErrDeferredDeployNotReady):
		// Another deploy started since the list; the next tick retries.
	case permanentFanoutError(err):
		closeDeferredDeploy(ctx, queue, r.ID, "the "+deferredVerb(r.Trigger)+" could not run: "+err.Error())
	default:
		// Transient (the cluster or the database); the next tick retries.
		log.Printf("deferred deploy %s: %v", r.ID, err)
	}
}

// deferredDeployApp is the service among the Apps that carry its id: the only
// one, or the only one in its workspace's own namespace when a stray copy sits
// elsewhere (core.AppInOwnWorkspaceNamespace). nil when neither names one.
func deferredDeployApp(items []appv1alpha1.App) *appv1alpha1.App {
	if len(items) > 1 {
		items = slices.DeleteFunc(items, func(a appv1alpha1.App) bool { return !core.AppInOwnWorkspaceNamespace(&a) })
	}
	if len(items) != 1 {
		return nil
	}
	return &items[0]
}

// deploySavedChange runs a waiting deploy of saved configuration through
// DeploySavedChange, under the trigger lock and checked first like any deferred
// deploy openRelease runs: another replica may have run it already.
func (s *Service) deploySavedChange(ctx context.Context, a *appv1alpha1.App, r store.DeferredDeploy) error {
	if s.DeploySavedChange == nil {
		return fmt.Errorf("%w: deploys of saved changes are unavailable", core.ErrBadRequest)
	}
	return s.withTriggerLock(ctx, r.AppID, func(ctx context.Context) error {
		if checker, ok := s.Store.(deferredDeployChecker); ok {
			if err := checker.CheckDeferredDeploy(ctx, r.ID, r.AppID); err != nil {
				return err
			}
		}
		return s.DeploySavedChange(ctx, a, r.Trigger, r.Request)
	})
}

// deferredVerb names a waiting deploy's verb in its cancel reason.
func deferredVerb(trigger string) string {
	switch trigger {
	case store.TriggerRestart:
		return "restart"
	case store.TriggerRollback:
		return "rollback"
	}
	return "deploy"
}

// closeDeferredDeploy ends a waiting deploy with reason as its cancelReason.
// The fixed reasons are worded from the shared templates, which the dashboard
// words in its own language (w4/591).
func closeDeferredDeploy(ctx context.Context, queue DeferredDeployQueue, id, reason string) {
	if _, err := queue.CancelDeferredDeploy(ctx, id, reason, store.DeployCanceler{}); err != nil {
		log.Printf("deferred deploy %s: cancel: %v", id, err)
	}
}

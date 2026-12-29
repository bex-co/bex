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
	"context"
	"fmt"
	"slices"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// FreeHoursMonth is the UTC calendar month ("2006-01") the Free instance-hours
// budget accounts in (w8/m139).
func FreeHoursMonth(t time.Time) string { return t.UTC().Format("2006-01") }

// FreeHoursErrorCode is the refusal for resuming a service the monthly Free
// instance hours suspended, and for starting a new Free web service once they
// are spent (requireFreeHoursLeft).
const FreeHoursErrorCode = "FREE_INSTANCE_HOURS_EXHAUSTED"

// DefaultFreeHoursBudget is Render's monthly Free instance-hours allowance per
// workspace (render.com/docs/free).
const DefaultFreeHoursBudget = 750

// FreeHoursSpent reports whether seconds of Free instance run time spend a
// monthly budget of budgetHours (non-positive means DefaultFreeHoursBudget),
// compared in the meter's unit as the sweeper compares it.
func FreeHoursSpent(seconds int64, budgetHours float64) bool {
	if budgetHours <= 0 {
		budgetHours = DefaultFreeHoursBudget
	}
	return float64(seconds) >= budgetHours*time.Hour.Seconds()
}

// freeHoursExhaustedMessage carries the server text Render's create page
// matches (/free tier usage quota has been exhausted/i) to show "You have
// reached your free instance usage limit for this month. Please select a paid
// compute plan to continue." (w4/m725).
const freeHoursExhaustedMessage = "free tier usage quota has been exhausted: this workspace has used its Free instance hours for this month; select a paid compute plan to continue"

// startsFreeWebService reports whether a write that leaves a service on next,
// from current (nil on create), starts a Free web service: a web service on
// the free plan that did not already run one. A static site runs no instance
// and every other type is paid-only, so only web services spend Free instance
// hours. A service already on Free, saved or running, starts nothing new, so
// a Blueprint re-sync or a re-sent plan of one is left alone.
func startsFreeWebService(next appv1alpha1.AppSpec, current *appv1alpha1.App) bool {
	if !core.FreeWebService(next.Type, next.Tier) {
		return false
	}
	return current == nil || (core.PaidPlan(current.Spec.Tier) && core.PaidPlan(current.RunningTier()))
}

// requireFreeHoursLeft refuses a write that starts a Free web service (a
// create, a plan change to Free, a Blueprint that creates one or moves one
// onto Free) while the workspace's Free instance hours for this UTC month are
// spent, as Render's create refuses it, instead of creating a service that
// builds and is suspended at the sweeper's next pass (w4/m725). It reads the
// meter the sweeper reads, against the same budget. No reader (store off), no
// workspace, or a dry-run by a caller who could not make the write and may
// not see the workspace's usage (core.BillingHiddenFromPreview) refuses
// nothing.
func (s *Service) requireFreeHoursLeft(ctx context.Context, workspaceID string, next appv1alpha1.AppSpec, current *appv1alpha1.App) error {
	if !startsFreeWebService(next, current) || core.BillingHiddenFromPreview(ctx) {
		return nil
	}
	month, err := s.spentFreeHoursMonth(ctx, workspaceID)
	if err != nil || month == "" {
		return err
	}
	return core.NewBadRequestError(FreeHoursErrorCode, freeHoursExhaustedMessage, map[string]any{"month": month})
}

// spentFreeHoursMonth is this UTC month ("2006-01") when the meter the
// sweeper reads says workspaceID's Free instance hours for it are spent,
// against the same budget, and "" while hours are left. No reader (store
// off) or no workspace reads as hours left; a failed read is an error, so a
// caller refuses rather than run Free compute it cannot account.
func (s *Service) spentFreeHoursMonth(ctx context.Context, workspaceID string) (string, error) {
	if s.FreeInstanceSeconds == nil || workspaceID == "" {
		return "", nil
	}
	now := s.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	seconds, err := s.FreeInstanceSeconds(ctx, workspaceID, monthStart, now)
	if err != nil {
		return "", fmt.Errorf("free instance hours: %w", err)
	}
	if !FreeHoursSpent(seconds, s.FreeInstanceHours) {
		return "", nil
	}
	return FreeHoursMonth(now), nil
}

// The causes a "billing" suspension can have, in the words Render's dashboard
// names its banners' suspensions with (`suspension_type`, w3/125): spent Free
// instance hours are its Free Tier Usage Exceeded ("Free usage limit
// reached"), included bandwidth used without a payment method its Monthly
// Quota Exceeded ("Service suspended by Render"), and a Free web service's
// uncommonly high service-initiated traffic its Free Tier High Egress
// ("Service suspended", w5/m777).
const (
	BillingSuspensionFreeHours  = "free_tier_usage_exceeded"
	BillingSuspensionBandwidth  = "monthly_quota_exceeded"
	BillingSuspensionHighEgress = "free_tier_high_egress"
)

// billingSuspension is the cause that suspended a, or "" when a is running or
// was suspended for another reason. They are checked in the order Render's
// banner checks Monthly Quota Exceeded, Free Tier Usage Exceeded and Free
// Tier High Egress.
func billingSuspension(a *appv1alpha1.App) string {
	if !a.Spec.Suspended {
		return ""
	}
	switch {
	case a.Annotations[core.AnnotBandwidthSuspended] != "":
		return BillingSuspensionBandwidth
	case a.Annotations[core.AnnotFreeHoursSuspended] != "":
		return BillingSuspensionFreeHours
	case a.Annotations[core.AnnotHighEgressSuspended] != "":
		return BillingSuspensionHighEgress
	}
	return ""
}

// suspendForBilling adds a billing cause's hold to a's suspension, recording
// value under annotation (core.AnnotFreeHoursSuspended or
// core.AnnotBandwidthSuspended with the month, core.AnnotHighEgressSuspended
// with the time). It is an internal worker verb: no caller identity, no audit
// row; the "billing" suspender it adds is its suspender_added event
// (w5/m776). A service its owner suspended takes the hold beside the owner's,
// as Render's suspenders hold together, so a resume of it lifts only the
// owner's until the billing hold lifts, and the owner's survives the month
// rollover. One whose Resume's deploy rolls takes it too, which ends that
// rollout (App.HoldSuspension, w37/m977), and the feed logs back the owner's
// hold the Resume meant to lift; so does one whose Resume is to lift this
// very hold once live, since it applies again. A hold already at value is
// left alone; a stale one (last month's) restamps to value in place, so a
// workspace that spent the new month's allowance before the first sweep
// after the turn never sees its services resume for one interval.
func (s *Service) suspendForBilling(ctx context.Context, a *appv1alpha1.App, annotation, value string) error {
	if a.Annotations[annotation] == value && !slices.Contains(a.ResumeLifts(), annotation) {
		return nil
	}
	before := core.AppSuspenders(a)
	now := s.Now()
	resume := ""
	_, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, true) },
		func(a *appv1alpha1.App) {
			resume = a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration]
			a.HoldSuspension(annotation, value, now)
		})
	if err != nil {
		return err
	}
	s.recordPlatformSuspenders(ctx, a, before)
	if resume == "" {
		return nil
	}
	if appID := managedAppID(a); s.EventFacts != nil && appID != "" {
		store.RecordResumeKeptHold(ctx, s.EventFacts, appID, resume, a, now)
	}
	// The control plane's next pass cancels the resume's deploy.
	if s.Kick != nil {
		s.Kick()
	}
	return nil
}

// resumeFromBilling lifts the holds suspendForBilling recorded under
// annotations. A service another hold keeps (its owner's, another
// allowance's) stays suspended by it (w5/m776); one none of them holds is
// untouched.
func (s *Service) resumeFromBilling(ctx context.Context, a *appv1alpha1.App, annotations ...string) error {
	if !a.HeldByAny(annotations...) {
		return nil
	}
	before := core.AppSuspenders(a)
	held := a.SuspensionHeldWithout(annotations...)
	_, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, held) },
		func(a *appv1alpha1.App) { a.LiftSuspension(annotations...) })
	if err != nil {
		return err
	}
	s.recordPlatformSuspenders(ctx, a, before)
	return nil
}

// recordPlatformSuspenders records, for the event feed, each platform
// suspender a platform action added to or lifted from a's suspension, against
// its suspenders before it (store.RecordPlatformSuspenders, w5/m776).
func (s *Service) recordPlatformSuspenders(ctx context.Context, a *appv1alpha1.App, before []string) {
	appID := managedAppID(a)
	if s.EventFacts == nil || appID == "" {
		return
	}
	store.RecordPlatformSuspenders(ctx, s.EventFacts, appID, before, core.AppSuspenders(a), s.Now())
}

// requireFreeHoursAvailable refuses a manual resume of a Free web service
// while its workspace's Free instance hours for the month are spent, as
// Render suspends "all Free web services until next month"
// (render.com/docs/free):
//
//   - one the budget suspended, while it is still that month and the service
//     still runs the free plan. A paid plan saved for the next deploy does
//     not count: the service would resume on Free (w6/m609), so the refusal
//     names the deploy that applies the saved plan and lifts the suspension
//     instead.
//   - one that would come back on Free, its saved and running plans both
//     Free, while the meter reads the hours spent, before the sweeper's next
//     pass has held it (w5/m929). One with a paid plan saved resumes through
//     the deploy that applies it (resume), so it runs no Free hours.
//
// A failed meter read refuses too (spentFreeHoursMonth).
func (s *Service) requireFreeHoursAvailable(ctx context.Context, a *appv1alpha1.App) error {
	if !a.Spec.Suspended || core.PaidPlan(a.RunningTier()) {
		return nil
	}
	month := a.Annotations[core.AnnotFreeHoursSuspended]
	if month != FreeHoursMonth(s.Now()) {
		if !core.FreeWebService(a.Spec.Type, a.Spec.Tier) {
			return nil
		}
		var err error
		if month, err = s.spentFreeHoursMonth(ctx, a.Labels[core.LabelTenant]); err != nil || month == "" {
			return err
		}
	}
	return core.NewBadRequestError(FreeHoursErrorCode,
		"this workspace has used its monthly Free instance hours; Free web services resume at the start of next month, or "+paidPlanNext(a, "run it now"),
		map[string]any{"month": month})
}

// paidPlanNext is a Free plan hold's refusal's way out, ending in outcome:
// upgrade a to a paid plan, or, when a paid plan is saved for its next deploy,
// deploy it (core.DeployLiftsFreePlanSuspension).
func paidPlanNext(a *appv1alpha1.App, outcome string) string {
	if core.DeployLiftsFreePlanSuspension(a) {
		return fmt.Sprintf("deploy %q to apply its saved %s plan and %s", core.DisplayedAppName(a), renderPlanName(a.Spec.Tier), outcome)
	}
	return fmt.Sprintf("upgrade %q to a paid plan to %s", core.DisplayedAppName(a), outcome)
}

// PaidPlanDeployLive reports whether a has a paid plan saved that its
// instances do not run yet while one of its deploys is still open: the
// deploy's lift of a Free plan's suspension (core.DeployLiftsFreePlanSuspension)
// is in flight, and a sweeper must not suspend the service again before the
// paid template rolls. It asks for an open deploy, not the newest one: a
// deploy queued behind the lifting one and then canceled is newer and closed
// while the lifting one still rolls (w5/m929). A hand-applied app keeps no
// deploy rows and never reads as lifting.
func PaidPlanDeployLive(ctx context.Context, deploys rollout.DeployLister, a *appv1alpha1.App) (bool, error) {
	if !core.PaidPlan(a.Spec.Tier) || core.PaidPlan(a.RunningTier()) {
		return false, nil
	}
	id := a.Labels[core.LabelAppID]
	if id == "" || deploys == nil {
		return false, nil
	}
	open, err := deploys.ListDeploys(ctx, id, store.DeployFilter{Statuses: store.OpenDeployStatuses(), Limit: 1})
	return len(open) > 0, err
}

// BillingSuspensionWorker exposes one billing suspension to its sweeper:
// Annotation is core.AnnotFreeHoursSuspended (Free instance hours),
// core.AnnotBandwidthSuspended (included bandwidth, w6/m319) or
// core.AnnotHighEgressSuspended (a Free web service's high egress, w5/m777).
// They are worker operations with no caller identity, so they live on their
// own type rather than as verbs of Service.
type BillingSuspensionWorker struct {
	Svc        *Service
	Annotation string
}

// Now is the service clock.
func (w BillingSuspensionWorker) Now() time.Time { return w.Svc.Now() }

// Suspend adds the hold to a's suspension, recording value: the month of a
// spent allowance, the time of a high-egress suspension.
func (w BillingSuspensionWorker) Suspend(ctx context.Context, a *appv1alpha1.App, value string) error {
	return w.Svc.suspendForBilling(ctx, a, w.Annotation, value)
}

// Resume lifts the hold. A service that never served — its first deploy
// still rolling when a hold landed, which ended that rollout and stamped
// its release canceled — cannot come back on the plain lift: nothing
// re-requests the release, so it would read resumed and answer no-deploy
// until deployed by hand (#700). When this lift is the last hold keeping
// it down, it comes back through the deploy its resume opens (w5/m773),
// lifting the hold once that deploy is live, as a person's Resume does. A
// served service plain-lifts, rescales on its kept template, as before.
//
// The lift opens that deploy at most once per hold (#701): it claims the
// hold's value under AnnotationBillingResumeDeploy in an optimistic-lock
// patch before opening anything, so two replicas lifting from one listing
// open one deploy between them, and a failed or canceled lift deploy —
// settleResume drops the resume marks and leaves the hold — is left for a
// person's Resume to retry instead of being re-opened every sweep. A
// claim already standing for this hold therefore leaves the service
// suspended, behind the deploy the claim opened or for the person's retry.
func (w BillingSuspensionWorker) Resume(ctx context.Context, a *appv1alpha1.App) error {
	if w.Svc.billingLiftOpensDeploy(a, w.Annotation) {
		claimed, err := w.Svc.claimBillingResumeDeploy(ctx, a, w.Annotation)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		deployID, _, err := w.Svc.ResumeDeploy(ctx, core.DisplayedAppName(a), a, func(a *appv1alpha1.App) {
			markResumeLifts(a, []string{w.Annotation})
		})
		if err != nil {
			return err
		}
		if deployID != "" { // opened, or a resume already in flight
			return nil
		}
		// No deploy opened (an empty repository): the plain lift.
	}
	return w.Svc.resumeFromBilling(ctx, a, w.Annotation)
}

// billingLiftOpensDeploy reports whether lifting annotation alone would
// fully unsuspend a, a has never served, and a resume deploy can open for
// it: store-managed, a deploys verb wired, and a revision-serving type — a
// cron job serves no revision, carriers are never listed here, and both
// keep the plain lift.
func (s *Service) billingLiftOpensDeploy(a *appv1alpha1.App, annotation string) bool {
	return s.ResumeDeploy != nil && s.Store != nil && managedAppID(a) != "" &&
		a.Status.ActiveRevision == "" && a.Spec.Type != appv1alpha1.TypeCronJob &&
		!core.IsBuildSource(a) && a.HeldByAny(annotation) && !a.SuspensionHeldWithout(annotation)
}

// claimBillingResumeDeploy stamps a's claim for the hold annotation carries
// and reports whether this call won it. The stamp lands through
// rollout.PatchAppLocked, which re-reads and re-runs the mutation on a
// conflict, so the check inside the mutation judges the live App: a claim
// another replica stamped since this sweep listed already stands here when
// the mutation re-runs, and this call loses.
func (s *Service) claimBillingResumeDeploy(ctx context.Context, a *appv1alpha1.App, annotation string) (bool, error) {
	value := a.Annotations[annotation]
	claimed := false
	err := rollout.PatchAppLocked(ctx, s.Client, a, func(a *appv1alpha1.App) error {
		// Re-decided on every run: a re-read after a conflicted patch
		// judges the claim the winner stamped, not this run's earlier one.
		claimed = false
		if a.Annotations[appv1alpha1.AnnotationBillingResumeDeploy] == value {
			return nil // already claimed for this hold; nothing to stamp
		}
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		a.Annotations[appv1alpha1.AnnotationBillingResumeDeploy] = value
		claimed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	// A mutation that stamped nothing changed nothing; PatchAppLocked still
	// patched, which is harmless, but the claim is another sweep's.
	return claimed, nil
}

// List returns every service App in the cluster.
func (w BillingSuspensionWorker) List(ctx context.Context) ([]appv1alpha1.App, error) {
	var list appv1alpha1.AppList
	if err := w.Svc.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	return core.ServiceApps(list.Items), nil
}

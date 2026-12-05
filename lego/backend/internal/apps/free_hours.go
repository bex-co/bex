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
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
	if !startsFreeWebService(next, current) || s.FreeInstanceSeconds == nil || workspaceID == "" || core.BillingHiddenFromPreview(ctx) {
		return nil
	}
	now := s.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	seconds, err := s.FreeInstanceSeconds(ctx, workspaceID, monthStart, now)
	if err != nil {
		return fmt.Errorf("free instance hours: %w", err)
	}
	if !FreeHoursSpent(seconds, s.FreeInstanceHours) {
		return nil
	}
	return core.NewBadRequestError(FreeHoursErrorCode, freeHoursExhaustedMessage, map[string]any{"month": FreeHoursMonth(now)})
}

// The allowances a "billing" suspension can be for, in the words Render's
// dashboard names its banners' suspensions with (`suspension_type`, w3/125):
// spent Free instance hours are its Free Tier Usage Exceeded ("Free usage
// limit reached"), included bandwidth used without a payment method its
// Monthly Quota Exceeded ("Service suspended by Render").
const (
	BillingSuspensionFreeHours = "free_tier_usage_exceeded"
	BillingSuspensionBandwidth = "monthly_quota_exceeded"
)

// billingSuspension is the allowance that suspended a, or "" when a is running
// or was suspended for another reason. The bandwidth comes first, as Render's
// banner checks Monthly Quota Exceeded before Free Tier Usage Exceeded.
func billingSuspension(a *appv1alpha1.App) string {
	if !a.Spec.Suspended {
		return ""
	}
	switch {
	case a.Annotations[core.AnnotBandwidthSuspended] != "":
		return BillingSuspensionBandwidth
	case a.Annotations[core.AnnotFreeHoursSuspended] != "":
		return BillingSuspensionFreeHours
	}
	return ""
}

// suspendForBilling adds a spent monthly allowance's hold to a's suspension,
// recording month under annotation (core.AnnotFreeHoursSuspended or
// core.AnnotBandwidthSuspended). It is an internal worker verb: no caller
// identity, no audit row; the "billing" suspender it adds is its
// suspender_added event (w5/m776). A service its owner suspended takes the
// hold beside the owner's, as Render's suspenders hold together, so a resume
// of it lifts only the owner's until the allowance's hold lifts, and the
// owner's survives the month rollover.
func (s *Service) suspendForBilling(ctx context.Context, a *appv1alpha1.App, annotation, month string) error {
	if a.Annotations[annotation] != "" {
		return nil
	}
	before := core.AppSuspenders(a)
	now := s.Now()
	_, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, true) },
		func(a *appv1alpha1.App) { a.HoldSuspension(annotation, month, now) })
	if err != nil {
		return err
	}
	s.recordPlatformSuspenders(ctx, a, before)
	return nil
}

// resumeFromBilling lifts the hold suspendForBilling recorded under
// annotation. A service another hold keeps (its owner's, another
// allowance's) stays suspended by it (w5/m776); one that allowance does not
// hold is untouched.
func (s *Service) resumeFromBilling(ctx context.Context, a *appv1alpha1.App, annotation string) error {
	if a.Annotations[annotation] == "" {
		return nil
	}
	before := core.AppSuspenders(a)
	held := a.SuspensionHeldWithout(annotation)
	_, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, held) },
		func(a *appv1alpha1.App) { a.LiftSuspension(annotation) })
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

// requireFreeHoursAvailable refuses a manual resume of a service the budget
// suspended while it is still the same month and the service still runs the
// free plan. A paid plan saved for the next deploy does not count: the service
// would resume on Free (w6/m609), so the refusal names the deploy that applies
// the saved plan and lifts the suspension instead.
func (s *Service) requireFreeHoursAvailable(a *appv1alpha1.App) error {
	month := a.Annotations[core.AnnotFreeHoursSuspended]
	if month == "" || month != FreeHoursMonth(s.Now()) || core.PaidPlan(a.RunningTier()) {
		return nil
	}
	next := fmt.Sprintf("upgrade %q to a paid plan to run it now", core.DisplayedAppName(a))
	if core.DeployLiftsFreeHoursSuspension(a) {
		next = fmt.Sprintf("deploy %q to apply its saved %s plan and run it now", core.DisplayedAppName(a), renderPlanName(a.Spec.Tier))
	}
	return core.NewBadRequestError(FreeHoursErrorCode,
		"this workspace has used its monthly Free instance hours; Free web services resume at the start of next month, or "+next,
		map[string]any{"month": month})
}

// BillingSuspensionWorker exposes one spent-allowance suspension to its
// sweeper: Annotation is core.AnnotFreeHoursSuspended (Free instance hours) or
// core.AnnotBandwidthSuspended (included bandwidth, w6/m319). They are worker
// operations with no caller identity, so they live on their own type rather
// than as verbs of Service.
type BillingSuspensionWorker struct {
	Svc        *Service
	Annotation string
}

// Now is the service clock.
func (w BillingSuspensionWorker) Now() time.Time { return w.Svc.Now() }

// Suspend suspends a for the month's spent allowance.
func (w BillingSuspensionWorker) Suspend(ctx context.Context, a *appv1alpha1.App, month string) error {
	return w.Svc.suspendForBilling(ctx, a, w.Annotation, month)
}

// Resume lifts the allowance's suspension.
func (w BillingSuspensionWorker) Resume(ctx context.Context, a *appv1alpha1.App) error {
	return w.Svc.resumeFromBilling(ctx, a, w.Annotation)
}

// List returns every service App in the cluster.
func (w BillingSuspensionWorker) List(ctx context.Context) ([]appv1alpha1.App, error) {
	var list appv1alpha1.AppList
	if err := w.Svc.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	return core.ServiceApps(list.Items), nil
}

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

package api

import (
	"context"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/bandwidth"
	"github.com/bex-co/bex/lego/backend/internal/buildminutes"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/freehours"
	"github.com/bex-co/bex/lego/backend/internal/highegress"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/planfee"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// newFreeHours wires the monthly Free instance-hours sweeper. It does nothing
// unless the intent store can account the meter (the production PGStore).
func newFreeHours(appsSvc *apps.Service, d Deps, notificationsSvc *notifications.Service) *freehours.Sweeper {
	accounting, ok := d.Store.(freehours.Store)
	if !ok {
		return nil
	}
	return &freehours.Sweeper{
		Apps:        apps.BillingSuspensionWorker{Svc: appsSvc, Annotation: core.AnnotFreeHoursSuspended},
		Store:       accounting,
		Notifier:    notifications.FreeHoursNotifier{Service: notificationsSvc},
		BudgetHours: d.FreeInstanceHours,
	}
}

// wireFreeHoursGate has a write that starts a Free web service refused once
// the workspace's Free instance hours are spent (w4/m725), read from the meter
// and against the budget the sweeper uses. Without an intent store that can
// account the meter, as without the sweeper, nothing is refused.
func wireFreeHoursGate(appsSvc *apps.Service, d Deps) {
	meter, ok := d.Store.(interface {
		FreeInstanceSecondsOf(ctx context.Context, workspaceID string, monthStart, now time.Time) (int64, error)
	})
	if !ok {
		return
	}
	appsSvc.FreeInstanceSeconds = meter.FreeInstanceSecondsOf
	appsSvc.FreeInstanceHours = d.FreeInstanceHours
}

// wireBandwidthGate has a manual resume read the month's egress meter for
// its one workspace when the service carries no current-month bandwidth
// hold, so it refuses a workspace that already spent this month's included
// bandwidth before the sweeper's next pass stamps the hold, as
// wireFreeHoursGate does for Free instance hours. Without an intent store
// that can account the meter, as without the sweeper, nothing extra is
// refused.
func wireBandwidthGate(appsSvc *apps.Service, d Deps) {
	meter, ok := d.Store.(interface {
		EgressBytesForWorkspace(ctx context.Context, workspaceID string, monthStart, now time.Time) (store.MonthUsage, error)
	})
	if !ok {
		return
	}
	appsSvc.EgressBytesForWorkspace = meter.EgressBytesForWorkspace
}

// wireBuildMinutesGate has a create whose workspace no living sibling marks
// stopped read the build-seconds meter the sweeper reads, so a service born
// into a stopped month carries the stop from birth, as wireBandwidthGate
// does for a resume. With Stripe billing off nothing is metered for a
// price, so the sweeper's own condition gates this too.
func wireBuildMinutesGate(appsSvc *apps.Service, d Deps) {
	if d.Billing == nil {
		return
	}
	meter, ok := d.Store.(interface {
		BuildSecondsForWorkspace(ctx context.Context, workspaceID string, monthStart, now time.Time) (store.MonthUsage, error)
	})
	if !ok {
		return
	}
	appsSvc.BuildSecondsForWorkspace = meter.BuildSecondsForWorkspace
}

// newBuildMinutes wires the monthly build-minutes sweeper (w6/m308): with Stripe
// billing on, a workspace that has used its plan's included pipeline minutes
// and cannot pay for more stops building until the month turns. Without
// billing (self-hosted) nothing is metered for a price, so nothing stops.
func newBuildMinutes(appsSvc *apps.Service, d Deps, notificationsSvc *notifications.Service) *buildminutes.Sweeper {
	accounting, ok := d.Store.(buildminutes.Store)
	if !ok || d.Billing == nil {
		return nil
	}
	return &buildminutes.Sweeper{
		Apps:     apps.BuildMinutesWorker{Svc: appsSvc},
		Store:    accounting,
		Notifier: notifications.BuildMinutesNotifier{Service: notificationsSvc},
		Plans:    appsSvc.Base,
	}
}

// newHighEgress wires the Free high-egress sweeper (w5/m777): a Free web
// service that sent more than the threshold to the public internet over a
// rolling day is suspended until it runs a paid plan, in every workspace. It
// needs the direct meter's reader (BEX_PROM_URL) and the deploy history, so
// it leaves a service alone while the deploy of its saved paid plan is live.
func newHighEgress(appsSvc *apps.Service, d Deps) *highegress.Sweeper {
	deploys, ok := d.Store.(rollout.DeployLister)
	if !ok || d.DirectEgress == nil {
		return nil
	}
	return &highegress.Sweeper{
		Apps:           apps.BillingSuspensionWorker{Svc: appsSvc, Annotation: core.AnnotHighEgressSuspended},
		Meter:          d.DirectEgress,
		Deploys:        deploys,
		ThresholdBytes: d.FreeHighEgressBytes,
	}
}

// newBandwidth wires the monthly included-bandwidth sweeper (w6/m319): with
// Stripe billing on, a workspace that has used its plan's outbound bandwidth
// and has no payment method has its services spun down until the month turns.
// It also needs the payment-method gate (BEX_REQUIRE_PAYMENT_METHOD): that
// gate refuses the manual resume, and without it a resume and the next sweep
// would undo each other.
func newBandwidth(appsSvc *apps.Service, d Deps, notificationsSvc *notifications.Service) *bandwidth.Sweeper {
	accounting, ok := d.Store.(bandwidth.Store)
	if !ok || d.Billing == nil || appsSvc.Payment == nil {
		return nil
	}
	return &bandwidth.Sweeper{
		Apps:     apps.BillingSuspensionWorker{Svc: appsSvc, Annotation: core.AnnotBandwidthSuspended},
		Store:    accounting,
		Notifier: notifications.BandwidthNotifier{Service: notificationsSvc},
		Plans:    appsSvc.Base,
	}
}

// newPlanFeeNoticer wires the notice each workspace already on a plan with a
// monthly fee gets before it is charged (w4/m689). It sends nothing until the
// fees are live (BEX_STRIPE_PLAN_FEE_START).
func newPlanFeeNoticer(base *core.Base, d Deps, notificationsSvc *notifications.Service) *planfee.Noticer {
	notices, ok := d.Store.(planfee.Store)
	if !ok || d.Billing == nil {
		return nil
	}
	return &planfee.Noticer{Store: notices, Mailer: notifications.PlanFeeMailer{Service: notificationsSvc}, Now: base.Now}
}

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
	"errors"
	"log"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// domain_verification_worker.go (w5/m137) is Render's automatic domain
// verification: a pending claim promotes by itself once its traffic DNS
// record propagates, without the tenant clicking Verify. It runs the exact
// promote path the manual verb runs (checkAndPromoteClaim), so the two can
// never disagree about what "verified" means.

const domainVerificationBatch = 100

// DomainVerificationWorker periodically re-checks unverified custom-domain
// claims. Run is a no-op when the claim store is unwired (storeless mode has
// no pending rows — its synchronous gate already ran at add time).
type DomainVerificationWorker struct {
	Svc *Service
	// Interval between sweep ticks; non-positive means 30s.
	Interval time.Duration
}

// Run drives the loop until ctx is canceled.
func (w *DomainVerificationWorker) Run(ctx context.Context) {
	if w == nil || w.Svc == nil {
		return
	}
	if _, ok := w.Svc.Store.(domainVerificationStore); !ok {
		return
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	core.Poll(ctx, "domain verification", interval, w.tick)
}

func (w *DomainVerificationWorker) tick(ctx context.Context) error {
	claims0, ok := w.Svc.Store.(domainVerificationStore)
	if !ok {
		return nil
	}
	pending, err := claims0.ListPendingDomainClaims(ctx, domainVerificationBatch)
	if err != nil {
		return err
	}
	// One index of the platform's host claims for the tick's promotion checks
	// (w4/m326), kept current as claims promote, so two overlapping claims
	// cannot both promote in one tick.
	ctx = withHostClaimScope(ctx)
	// Resolve each App CR once per tick: an auto-paired apex+www are two
	// claims on one App, and the client is uncached. Each workspace's billing
	// state is read once per tick too.
	appsByID := map[string]*appv1alpha1.App{}
	held := map[string]bool{}
	for _, claim := range pending {
		if ctx.Err() != nil {
			return nil
		}
		app, seen := appsByID[claim.AppID]
		if !seen {
			app = w.resolveApp(ctx, claim.AppID)
			appsByID[claim.AppID] = app
		}
		if app == nil {
			continue
		}
		workspace := app.Labels[core.LabelTenant]
		hold, seen := held[workspace]
		if !seen {
			hold = w.billingHolds(ctx, workspace)
			held[workspace] = hold
		}
		if hold {
			if err := claims0.DeferDomainVerification(ctx, claim.AppID, claim.ID, w.Svc.Now()); err != nil {
				log.Printf("domain verification: defer %s on %s: %v", claim.Host, claim.AppID, err)
			}
			continue
		}
		w.checkOne(ctx, claims0, app, claim)
	}
	return nil
}

// billingHolds reports whether the sweep leaves workspace's pending claims
// unchecked this tick (w33/m919): a verified domain is served and metered, so
// while billing enforcement refuses the Verify verb the sweep promotes
// nothing either, and the first tick after enforcement lifts checks them
// again. A billing state it cannot read holds too, and is logged.
func (w *DomainVerificationWorker) billingHolds(ctx context.Context, workspace string) bool {
	err := w.Svc.RequireBillingMutation(ctx, workspace)
	if err != nil && !errors.Is(err, core.ErrBillingEnforced) {
		log.Printf("domain verification: billing state of %s: %v", workspace, err)
	}
	return err != nil
}

// resolveApp finds the App CR for a claim's app id. The sweep is a system
// actor: it resolves by the stable app-id label, not through any caller
// authorization (there is no caller). Nil means not projected yet — the
// claim is retried next tick.
func (w *DomainVerificationWorker) resolveApp(ctx context.Context, appID string) *appv1alpha1.App {
	var list appv1alpha1.AppList
	if err := w.Svc.Client.List(ctx, &list, client.MatchingLabels{core.LabelAppID: appID}); err != nil {
		log.Printf("domain verification: list app %s: %v", appID, err)
		return nil
	}
	if len(list.Items) == 0 {
		return nil
	}
	return &list.Items[0]
}

func (w *DomainVerificationWorker) checkOne(ctx context.Context, claims domainClaimStore, app *appv1alpha1.App, claim store.Domain) {
	if _, err := w.Svc.checkAndPromoteClaim(ctx, app, claims, claim.AppID, claim); err != nil {
		log.Printf("domain verification: %s on %s: %v", claim.Host, claim.AppID, err)
	}
}

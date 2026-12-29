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
	"fmt"
	"log"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// BandwidthErrorCode is the refusal for resuming a service suspended because
// its workspace used its included outbound bandwidth without a payment method
// (w6/m319).
const BandwidthErrorCode = "OUTBOUND_BANDWIDTH_EXHAUSTED"

// requireBandwidthAvailable refuses a manual resume of a service the spent
// included bandwidth suspended, while it is still that month and the workspace
// still has no payment method. With one bound, the resume goes ahead: the
// bandwidth beyond the allowance is billed from then on.
//
// A service the sweeper has not stamped (or restamped, #582) yet carries no
// current-month hold, so the resume then reads the month's meter the sweeper
// reads for this workspace, as it reads the Free instance-hours meter
// (w5/m929): a workspace that has already spent this month's included
// bandwidth and cannot pay meets the same refusal before the sweeper's next
// pass holds it. A failed meter read refuses too (spentBandwidthMonth).
func (s *Service) requireBandwidthAvailable(ctx context.Context, a *appv1alpha1.App) error {
	refuse := func(month string) error {
		return core.NewBadRequestError(BandwidthErrorCode,
			"this workspace has used the outbound bandwidth its plan includes this month; its services resume at the start of next month, or add a payment method to run them now",
			map[string]any{"month": month})
	}
	if month := a.Annotations[core.AnnotBandwidthSuspended]; month == FreeHoursMonth(s.Now()) {
		err := s.RequirePaymentMethod(ctx, a.Labels[core.LabelTenant])
		if !errors.Is(err, core.ErrPaymentRequired) {
			return err
		}
		return refuse(month)
	}
	month, err := s.spentBandwidthMonth(ctx, a.Labels[core.LabelTenant])
	if err != nil || month == "" {
		return err
	}
	return refuse(month)
}

// stampBandwidthHoldAtBirth suspends a new App with this month's bandwidth
// hold when the meter the bandwidth sweeper reads says its workspace is
// spun down — at least its plan's included egress used and it cannot pay,
// the sweeper's own predicate — so a service born into a spun-down month
// never runs before the sweeper's next pass holds it, as an existing
// service is held. Delete-and-recreate must not repeat the interval
// without limit. Only while the sweeper runs (BandwidthSweeperWired):
// unwired, nothing would lift the hold. Never a build source carrier: the
// sweeper's List drops carriers, so nothing would lift a carrier's hold
// (#700). A failed meter read logs and stamps nothing: a create is never
// refused over the hold, and the sweeper holds the App on its next pass.
// Reports whether the hold was stamped.
func (s *Service) stampBandwidthHoldAtBirth(ctx context.Context, a *appv1alpha1.App, tenantID string) bool {
	if !s.BandwidthSweeperWired || core.IsBuildSource(a) {
		return false
	}
	month, err := s.spentBandwidthMonth(ctx, tenantID)
	if err != nil {
		log.Printf("apps: bandwidth hold at birth: %v (the sweeper stamps it)", err)
		return false
	}
	if month == "" {
		return false
	}
	a.HoldSuspension(core.AnnotBandwidthSuspended, month, s.Now())
	return true
}

// spentBandwidthMonth is this UTC month ("2006-01") when the meter the
// bandwidth sweeper reads says workspaceID has used at least its plan's
// included egress bytes this month and cannot pay for more, and "" while
// bytes are left, the workspace can pay, or no plan includes egress bytes
// for it. No reader (store off) or no workspace reads as bytes left; a
// failed plan or meter read is an error, so a caller refuses rather than
// run a service the sweeper would spin down unaccounted.
func (s *Service) spentBandwidthMonth(ctx context.Context, workspaceID string) (string, error) {
	if s.EgressBytesForWorkspace == nil || workspaceID == "" {
		return "", nil
	}
	allowances, err := pricing.IncludedForWorkspace(ctx, s.Base, workspaceID)
	if err != nil {
		return "", fmt.Errorf("included bandwidth: %w", err)
	}
	included := allowances[store.UsageKindEgressBytes]
	if included <= 0 {
		return "", nil
	}
	now := s.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	row, err := s.EgressBytesForWorkspace(ctx, workspaceID, monthStart, now)
	if err != nil {
		return "", fmt.Errorf("included bandwidth: %w", err)
	}
	if row.WorkspaceID == "" || row.CanPay || row.Quantity < included {
		return "", nil
	}
	return FreeHoursMonth(now), nil
}

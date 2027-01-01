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

// Package planfee tells each workspace that was already on a plan with a monthly
// fee when bex began charging it (w4/m689, docs/ADR030 §2): one email, and the
// fee starts at least 30 days after it. A workspace whose email reached nobody
// is not charged. What is charged is internal/usage's (plan_fee.go).
package planfee

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	// noticeDays is how long before its first charge a workspace is told.
	noticeDays = 30
	// claimLease is how long a replica holds a notice it is sending; a send
	// that failed is tried again after it.
	claimLease = time.Hour
	// sweepInterval is how soon a workspace is told once it is owed a notice.
	sweepInterval = 15 * time.Minute
)

// Store is the persistence the noticer needs; *store.PGStore satisfies it.
type Store interface {
	PlanFeeLive(at time.Time) bool
	ClaimPlanFeeNotices(ctx context.Context, plans []string, lease time.Duration) ([]store.PlanFeeNotice, error)
	RecordPlanFeeNotice(ctx context.Context, n store.PlanFeeNotice, sentAt, chargedFrom time.Time) error
}

// Mailer mails a workspace's billing owners and its billing email that its
// plan's monthly fee starts at chargedFrom. reached reports whether the email
// went to at least one address, whatever err says about the others.
type Mailer interface {
	NotifyPlanFee(ctx context.Context, n store.PlanFeeNotice, chargedFrom time.Time) (reached bool, err error)
}

// Noticer sends the notices.
type Noticer struct {
	Store  Store
	Mailer Mailer
	Now    func() time.Time
}

// Run sends the notices owed until ctx is canceled. A nil noticer is a no-op.
func (w *Noticer) Run(ctx context.Context) {
	if w == nil {
		return
	}
	core.Poll(ctx, "plan fee notices", sweepInterval, w.SweepOnce)
}

// SweepOnce tells every workspace owed a notice, and records each that was
// reached: from then its fee has a start date.
func (w *Noticer) SweepOnce(ctx context.Context) error {
	if !w.Store.PlanFeeLive(w.Now()) {
		return nil
	}
	due, err := w.Store.ClaimPlanFeeNotices(ctx, pricing.Default.PlansWithFee(), claimLease)
	if err != nil {
		return fmt.Errorf("claim notices: %w", err)
	}
	var errs []error
	for _, n := range due {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		from := firstCharge(w.Now())
		reached, err := w.Mailer.NotifyPlanFee(ctx, n, from)
		switch {
		case reached:
			err = errors.Join(err, w.Store.RecordPlanFeeNotice(ctx, n, w.Now(), from))
		case err == nil:
			err = errors.New("no address to send to")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n.WorkspaceID, err))
		}
	}
	return errors.Join(errs...)
}

// firstCharge is the start of the first UTC day at least noticeDays after a
// notice sent at now, so the date in the email is the one that is charged. The
// hour covers the time the email takes to send.
func firstCharge(now time.Time) time.Time {
	return now.UTC().Add(time.Hour).AddDate(0, 0, noticeDays+1).Truncate(24 * time.Hour)
}

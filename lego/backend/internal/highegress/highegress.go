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

// Package highegress suspends a Free web service that sends an uncommonly
// high volume of traffic to the public internet, as Render does (w5/m777,
// render.com/docs/free § Service-initiated traffic threshold): "Render may
// suspend a Free web service that initiates an uncommonly high volume of
// traffic over the public internet. ... If your service is suspended this
// way, you can restore it by moving it to any paid compute plan."
//
// The traffic is the direct egress meter's, the bytes a service's pods sent
// to destinations outside the cluster (lego/operator/internal/egressmeter),
// summed over a rolling day. A Free web service at or over the threshold is
// suspended under its own "billing" hold, which Render's dashboard calls Free
// Tier High Egress; only the service running a paid plan lifts it, never the
// passing of time. Services on a paid plan, and every other type, are never
// suspended for their traffic, in every workspace.
package highegress

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
)

// Window is the rolling span a Free web service's traffic is summed over.
const Window = 24 * time.Hour

// DefaultThresholdBytes is the traffic in a Window at which a Free web service
// is suspended: 10 GiB, a tenth of a Hobby workspace's monthly included
// bandwidth in a single day from a single service. Render publishes no
// number; on 2026-12-05 no service on bex had sent more than 0.13 GiB in any
// day of the previous 29 (ADR023 § Service-initiated traffic threshold).
const DefaultThresholdBytes int64 = 10 << 30

// Meter reads every service's direct egress over the window ending at `at`,
// in bytes, by its app id (srv-…).
type Meter interface {
	DirectEgress(ctx context.Context, window time.Duration, at time.Time) (map[string]int64, error)
}

// PrometheusMeter reads the direct meter's counters from Prometheus
// (egressquery.DirectEgressByApp).
type PrometheusMeter struct {
	Base string
	// HTTP is the client for Prometheus; nil means core.UpstreamClient.
	HTTP *http.Client
}

// DirectEgress implements Meter.
func (m PrometheusMeter) DirectEgress(ctx context.Context, window time.Duration, at time.Time) (map[string]int64, error) {
	return egressquery.DirectEgressByApp(ctx, m.HTTP, m.Base, window, at)
}

// Sweeper suspends each Free web service over the threshold and lifts the
// suspension of each that runs a paid plan again. Suspensions are idempotent,
// so concurrent bex-api replicas may sweep together.
type Sweeper struct {
	Apps  apps.BillingSuspensionWorker
	Meter Meter
	// Deploys reads a service's deploys, so a sweep leaves alone a service
	// whose saved paid plan is being deployed (apps.PaidPlanDeployLive).
	Deploys rollout.DeployLister
	// ThresholdBytes is the traffic in a Window that suspends a Free web
	// service; non-positive means DefaultThresholdBytes.
	ThresholdBytes int64
	// Interval between sweeps; non-positive means five minutes.
	Interval time.Duration

	reported atomic.Bool
}

func (w *Sweeper) threshold() int64 {
	if w.ThresholdBytes > 0 {
		return w.ThresholdBytes
	}
	return DefaultThresholdBytes
}

// Run sweeps until ctx is canceled. A nil sweeper, an unwired Service or no
// meter is a no-op.
func (w *Sweeper) Run(ctx context.Context) {
	if w == nil || w.Apps.Svc == nil || w.Apps.Svc.Base == nil || w.Apps.Svc.Client == nil || w.Meter == nil {
		return
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	core.Poll(ctx, "free high egress", interval, w.SweepOnce)
}

// SweepOnce brings every Free web service in line with its traffic over the
// last Window. A failed meter read suspends nothing, but still lifts the
// suspension of a service that runs a paid plan.
func (w *Sweeper) SweepOnce(ctx context.Context) error {
	now := w.Apps.Now().UTC()
	items, err := w.Apps.List(ctx)
	if err != nil {
		return fmt.Errorf("list apps: %w", err)
	}
	var errs []error
	sent, err := w.Meter.DirectEgress(ctx, Window, now)
	read := err == nil
	if !read {
		errs = append(errs, fmt.Errorf("direct egress: %w", err))
	} else if !w.reported.Swap(true) {
		w.reportFirstRead(items, sent)
	}
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		if err := w.reconcileApp(ctx, &items[i], sent, read, now); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", items[i].Name, err))
		}
	}
	return errors.Join(errs...)
}

// reportFirstRead logs, once per process, how close the Free web services
// came to the threshold on the first meter read, so a rollout shows whether
// its first sweeps would suspend anything.
func (w *Sweeper) reportFirstRead(items []appv1alpha1.App, sent map[string]int64) {
	free, highest := 0, int64(0)
	for i := range items {
		a := &items[i]
		if a.DeletionTimestamp.IsZero() && core.FreeWebService(a.Spec.Type, a.RunningTier()) {
			free++
			highest = max(highest, sent[a.Labels[core.LabelAppID]])
		}
	}
	log.Printf("free high egress: first read: %d Free web services, the most sent %d bytes in %s, threshold %d bytes",
		free, highest, Window, w.threshold())
}

// reconcileApp lifts a's suspension once it runs a paid plan, and suspends a
// Free web service that sent at or over the threshold. An unread meter (read
// false) suspends nothing.
func (w *Sweeper) reconcileApp(ctx context.Context, a *appv1alpha1.App, sent map[string]int64, read bool, now time.Time) error {
	if !a.DeletionTimestamp.IsZero() {
		return nil
	}
	// A service is Free while its instances run Free (App.RunningTier),
	// whatever plan is saved for its next deploy (w6/m609).
	running := a.RunningTier()
	if a.Annotations[core.AnnotHighEgressSuspended] != "" {
		if !core.PaidPlan(running) {
			return nil
		}
		log.Printf("free high egress: %s runs the %s plan; lifting its suspension", a.Name, running)
		return w.Apps.Resume(ctx, a)
	}
	if !read || !core.FreeWebService(a.Spec.Type, running) {
		return nil
	}
	bytes := sent[a.Labels[core.LabelAppID]]
	if bytes < w.threshold() {
		return nil
	}
	// The deploy that applies a saved paid plan lifts the suspension; until
	// it settles the service still runs Free, and suspending it would undo
	// that lift and park the rollout.
	if lifting, err := apps.PaidPlanDeployLive(ctx, w.Deploys, a); err != nil || lifting {
		return err
	}
	log.Printf("free high egress: suspending %s: %d bytes sent to the public internet in %s, threshold %d", a.Name, bytes, Window, w.threshold())
	return w.Apps.Suspend(ctx, a, now.Format(time.RFC3339))
}

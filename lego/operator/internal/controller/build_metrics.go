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

package controller

import (
	"context"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Build-plane SLIs (ADR060 §D5, the subset w2/m72 needs). The operator emitted
// no build metrics before this — diagnosis was kubectl archaeology. Two series:
// an outcome counter whose whole point is to separate a supersede (a newer push
// coalesced into the pending slot — expected, cheap) from a user Cancel (human
// intent) from a real build failure/timeout, and a run-duration histogram. If
// outcome="canceled" ever climbs outside the explicit Cancel verb after w2/m72
// ships, a supersede path was missed — that is the tripwire this exists for.
const (
	buildOutcomeSucceeded = "succeeded"
	// The user/infra split is what makes an infrastructure-success SLO definable:
	// a tenant's broken Dockerfile must not consume the platform's error budget.
	// buildOutcomeFailed remains for genuinely unclassifiable failures (kpack).
	buildOutcomeUserFailed  = "user_failed"
	buildOutcomeInfraFailed = "infra_failed"
	buildOutcomeFailed      = "failed"
	buildOutcomeTimeout     = "timeout"
	buildOutcomeSuperseded  = "superseded"
	buildOutcomeCanceled    = "canceled"
)

var (
	buildOutcomesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_build_outcomes_total",
		Help: "Count of build terminal outcomes by kind (succeeded, user_failed, infra_failed, failed, timeout, superseded, canceled).",
	}, []string{"outcome"})

	// A separate workspace-labelled series rather than a workspace label on the
	// outcome counter: the correlated-failure alert must count DISTINCT
	// workspaces, and this way cardinality stays proportional to real incidents
	// rather than to the size of the estate.
	buildInfraFailuresTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_build_infra_failures_total",
		Help: "Builds that failed for a platform-owned reason, by workspace. Feeds the correlated-failure detector: infra causes hit many workspaces at once, tenant errors do not.",
	}, []string{"workspace"})

	buildRunSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "bex_build_run_seconds",
		Help: "Wall-clock seconds a build Job ran (status.startTime → status.completionTime), for succeeded and failed builds.",
		// Builds run minutes; cover ~15s to the 30-minute activeDeadlineSeconds.
		Buckets: []float64{15, 30, 60, 120, 300, 600, 900, 1800},
	})

	// QUEUE time, not run time (docs/ADR060 D5). The split is the point: a build
	// that waits for a node is the PLATFORM failing to supply capacity, while the
	// time it then spends compiling is mostly the tenant's own code. Conflating
	// them is what misattributed the 2026-08-11 incident, where a build sat
	// Pending 22 minutes and the deploy was failed by the control-plane gate while
	// the build itself was healthy — and, with no series at all, why every
	// incident in this class has presented as silence.
	buildQueueSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "bex_build_queue_seconds",
		Help: "Seconds a build waited between admission (Job creation) and the scheduler placing its pod on a node.",
		// The buckets have to resolve the two regimes this series exists to tell
		// apart, so they are not a copied default:
		//   • warm node — a free slot on an already-running build node places the
		//     pod in single-digit seconds (5/15/30 separate "instant" from "a
		//     moment", which is where the prewarm DaemonSet's effect shows up);
		//   • cold scale-from-zero — Hetzner provisioning + kubeadm join + Cilium
		//     readiness is minutes, never seconds (60/120/300 is the healthy band).
		// 600 is the "something is wrong" line, and 1200 exists so a build that
		// queued past the 18-minute deploy gate lands in a countable bucket rather
		// than disappearing into +Inf — that case is the one worth alerting on.
		Buckets: []float64{5, 15, 30, 60, 120, 300, 600, 1200},
	})

	// The live admission picture. All three are SET from a full recount of the
	// build namespace (build.CountBuilds), never incremented/decremented: a gauge
	// driven by edges strands above zero the first time the process restarts
	// mid-build or misses an event, and a stranded capacity gauge is worse than
	// none — it pages forever about a build that finished hours ago.
	buildsActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_builds_active",
		Help: "Builds dispatched and not yet finished, cluster-wide (queued ones included). The quantity BEX_MAX_ACTIVE_BUILDS caps.",
	})
	buildsQueued = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_builds_queued",
		Help: "Builds whose pod the scheduler has not yet placed on a node — waiting for capacity, doing no work.",
	})
	// A histogram of FINISHED builds cannot answer "is a build stuck right now?",
	// and that is the question the deploy gate makes urgent. This gauge can, at
	// one series: it is the age of the longest-waiting queued build.
	buildQueueOldestSeconds = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_build_queue_oldest_seconds",
		Help: "Age of the longest-currently-queued build, in seconds (0 when nothing is queued).",
	})

	// The held half of the same wait (w6/m306, docs/ADR060 §D5): a release held
	// before its build Job exists. The gauges are SET from a full recount of App
	// status (countHeldBuilds), for the same reason as the three above.
	buildHoldSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "bex_build_hold_seconds",
		Help:    "Seconds a release's build was held before its build Job existed, by the hold's last cause: admission (the cluster ceiling was full) or datastore (a linked datastore was still being created). With bex_build_queue_seconds it is the whole wait a tenant sees as a queued deploy.",
		Buckets: []float64{5, 15, 30, 60, 120, 300, 600, 1200, 1800},
	}, []string{"cause"})
	buildsHeld = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "bex_builds_held",
		Help: "Releases whose build is held before dispatch, by cause (admission, datastore). No build Job exists for them yet, so bex_builds_queued does not count them.",
	}, []string{"cause"})
	buildHoldOldestSeconds = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_build_hold_oldest_seconds",
		Help: "Age of the longest-currently-held release build, in seconds (0 when nothing is held).",
	})

	// The push phase is the one part of a build the platform owns end to end
	// (docs/ADR060 D4): skopeo, the platform's own credential, the platform's own
	// registry. Its duration and error rate are therefore platform signals even
	// when the build as a whole failed for a tenant reason. Deferred here from
	// w7/m82 t004 because both are read off the per-container states this file's
	// caller already fetches — emitting them there would have meant a second pod
	// read path or an always-zero counter.
	buildPushSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "bex_build_push_seconds",
		Help: "Seconds the skopeo push phase ran on a build's final attempt.",
		// A push moves one OCI archive to an in-cluster registry: sub-second for a
		// small image, minutes for a multi-GB one against a slow disk. The top
		// bucket is deliberately far below the 30-minute build deadline — a push
		// approaching 600s is already the incident, not the tail.
		Buckets: []float64{1, 5, 15, 30, 60, 120, 300, 600},
	})
	buildPushErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_build_push_errors_total",
		Help: "Build push phases that exited non-zero. A platform-owned failure: the credential, the archive, and the registry are all ours.",
	})
	// Labelled by the CLOSED reason set in internal/build (disruption, oom,
	// transient, tenant, unclassified) so cardinality is fixed. reason="disruption"
	// climbing is the podFailurePolicy absorbing node churn as designed;
	// reason="tenant" climbing at all means a phase stopped classifying, because
	// the policy fails those Jobs outright instead of retrying them.
	buildRetriesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_build_retries_total",
		Help: "Build attempts that were superseded by a retry, by classified reason.",
	}, []string{"reason"})

	// The build-cache trial's gate, as the fleet sees it (docs/ADR060 D3,
	// .pm/w7/047). BEX_BUILD_CACHE in the production overlay says what was
	// REQUESTED; this gauge says what builds are actually getting, and the two
	// diverge exactly when the trial's breaker has withdrawn the cache. Without
	// it a tripped trial is invisible — builds quietly stop being cached and the
	// overlay still reads `registry`, which is the most confusing possible state
	// to debug from Git alone.
	buildCacheEnabled = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_build_cache_enabled",
		Help: "1 when builds dispatched now carry cache phases (registry or S3 backend), 0 when the gate is off or the trial breaker has withdrawn it.",
	})
	// Labelled by a CLOSED reason set (deadline, push_latency, push_errors) so
	// cardinality is fixed. A counter rather than a gauge because the reason a
	// trial ended is a fact worth keeping after a manager restart clears the
	// in-process breaker.
	buildCacheWithdrawalsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_build_cache_withdrawals_total",
		Help: "Times the build-cache trial breaker withdrew the cache, by stop rule.",
	}, []string{"reason"})

	// What each S3 cache phase did and how long it took (w9/m492), for each
	// cache it carries: the BuildKit layer cache, and a native build's
	// $XDG_CACHE_HOME archive beside it (w9/m493). The phases always exit 0, so
	// without this a store outage is indistinguishable from a fleet of first
	// builds: both just build uncached. Every label is a closed set (the three
	// phases; build.CacheKindLayer and CacheKindXDG; build.CacheHit and its
	// siblings).
	buildCachePhaseSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "bex_build_cache_phase_seconds",
		Help: "Seconds an S3 build-cache phase (cache-restore, cache-purge, cache-save) spent on one cache kind (layer, xdg), by its reported outcome (hit, miss, incomplete, saved, skipped, purged, error). A layer outcome is the phase's whole run; an xdg outcome is the archive's own transfer, beside it.",
		// A miss or a purge is sub-second; a cold multi-GB save takes minutes,
		// and 300 is the phase's own budget (cacheCommandTimeout).
		Buckets: []float64{0.5, 1, 2, 5, 10, 30, 60, 120, 300},
	}, []string{"phase", "kind", "outcome"})
	// The size of the layout or archive a restore brought in or a save stored,
	// which is what the store's capacity and each warm build's transfer cost
	// follow.
	buildCacheBytes = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "bex_build_cache_bytes",
		Help: "Bytes of the BuildKit layer-cache layout (kind=layer) or $XDG_CACHE_HOME archive (kind=xdg) an S3 cache-restore restored (hit) or a cache-save stored (saved) or refused as over its bound (skipped: 8 GB layout, 7 GB archive).",
		// 1 MiB to the 8 GB volume bound, a factor of four apart.
		Buckets: prometheus.ExponentialBuckets(1<<20, 4, 8),
	}, []string{"phase", "kind"})

	// What a native build's export cost after its build command (w33/m571):
	// the image's export, its layers' compression within it, the layer cache's
	// export, the $XDG_CACHE_HOME archive, and the whole stretch from the
	// command's end to the buildkit phase's end. They say which part of the
	// minutes a large image spends there to cut, which the build log no longer
	// shows (nativeLogDisplay). The parts are build.exportParts, a closed set.
	buildExportSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "bex_build_export_seconds",
		Help: "Seconds a native build's buildkit phase spent after its build command, by part: image (the OCI archive, layers included), layers (their compression), cache (the layer cache's export), xdg (the $XDG_CACHE_HOME and dependency archive) and total (from the command's end to the phase's end, every other part included).",
		// A small image exports in seconds; a 1.4 GB Node image took over seven
		// minutes on 2026-11-22.
		Buckets: []float64{1, 5, 15, 30, 60, 120, 240, 480, 900},
	}, []string{"part"})

	// What a native build spent before its build command (w8-routine/m984):
	// the phase's seconds to the command's step, the silence after the
	// version lines, and, in the image's solve, the layers' downloads, their
	// unpacking and the toolchain steps besides, by the snapshotter BuildKit
	// chose and whether it started from the ready copy (w33/m984). They say
	// where the minute Render's log does not have goes. The parts are
	// build.PrepareParts and the snapshotters a closed set.
	buildPrepareSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "bex_build_prepare_seconds",
		Help: "Seconds a native build's buildkit phase spent before its build command, by part: total (from the phase's start to the command's step), silent (from the version lines to it), pull (the layers' downloads, side by side), unpack (their unpacking) and steps (the toolchain steps besides), and by the snapshotter BuildKit chose (overlayfs, native, fuse-overlayfs, stargz, other, unknown) and whether the build started from the ready copy the build nodes hold (ready true or false).",
		// Render reaches the command within seconds; bex took about a minute
		// on 2026-12-21 (w8-routine/477).
		Buckets: []float64{1, 2, 5, 10, 20, 30, 60, 120, 300},
	}, []string{"part", "snapshotter", "ready"})
)

// The closed reason set for buildCacheWithdrawalsTotal, and for the log line
// that accompanies a withdrawal.
const (
	trialStopDeadline    = "deadline"
	trialStopPushLatency = "push_latency"
	trialStopPushErrors  = "push_errors"
)

func init() {
	ctrlmetrics.Registry.MustRegister(
		buildOutcomesTotal, buildInfraFailuresTotal, buildRunSeconds,
		buildQueueSeconds, buildsActive, buildsQueued, buildQueueOldestSeconds,
		buildHoldSeconds, buildsHeld, buildHoldOldestSeconds,
		buildPushSeconds, buildPushErrorsTotal, buildRetriesTotal,
		buildCacheEnabled, buildCacheWithdrawalsTotal,
		buildCachePhaseSeconds, buildCacheBytes, buildExportSeconds,
		buildPrepareSeconds,
	)
}

// recordBuildOutcome increments the outcome counter. Called once per terminal
// build event; superseded and canceled are distinct series by construction.
func recordBuildOutcome(outcome string) {
	buildOutcomesTotal.WithLabelValues(outcome).Inc()
}

// recordBuildRunSeconds records a finished build's run duration, computed by the
// build plane from the Job's own status timestamps (never an operator-side clock,
// which a manager restart would reset — the wart ADR060 §D1 removes). A
// non-positive value (unknown timestamps, or the kpack path, which does not
// surface them) is skipped rather than metered as a zero.
func recordBuildRunSeconds(seconds float64) {
	if seconds > 0 {
		buildRunSeconds.Observe(seconds)
	}
}

// recordBuildHoldSeconds records a release's whole hold once its build exists.
func recordBuildHoldSeconds(cause string, seconds float64) {
	buildHoldSeconds.WithLabelValues(cause).Observe(max(seconds, 0))
}

// recordBuildInfraFailure counts a platform-owned build failure for one
// workspace. Called only for FaultInfra: a tenant error must never appear here,
// or the correlated-failure alert would page on a tenant pushing bad code.
func recordBuildInfraFailure(workspace string) {
	// An unlabelled App (the shared bootstrap namespace admits them) is dropped
	// rather than bucketed into a shared "unknown" series. Bucketing would fold
	// N distinct tenants into one label value, and the correlated-failure alert
	// counts DISTINCT workspaces — so it would under-report during exactly the
	// fleet-wide incident it exists to catch.
	if workspace == "" {
		return
	}
	buildInfraFailuresTotal.WithLabelValues(workspace).Inc()
}

// recordBuildSignals meters the pod-derived series for one finished build
// (docs/ADR060 D5). Called under the same once-per-build gate as the outcome
// counter, so a level-triggered re-reconcile of an already-finished build cannot
// re-observe the same queue wait.
//
// UNMEASURED values are skipped rather than metered: a build whose pods were
// reaped has none to read, and observing its absent queue wait as 0s would drag the
// platform's capacity percentile toward zero with data that was never taken. A
// genuinely-zero measurement is a different thing and IS recorded — see
// build.Signals.QueueMeasured.
func recordBuildSignals(sig build.Signals) {
	if sig.QueueMeasured {
		buildQueueSeconds.Observe(sig.QueueSeconds)
	}
	if sig.PushSeconds > 0 {
		buildPushSeconds.Observe(sig.PushSeconds)
	}
	if sig.PushFailed {
		buildPushErrorsTotal.Inc()
	}
	for _, reason := range sig.Retries {
		buildRetriesTotal.WithLabelValues(reason).Inc()
	}
	for _, phase := range sig.CachePhases {
		buildCachePhaseSeconds.WithLabelValues(phase.Phase, phase.Kind, phase.Outcome).Observe(phase.Seconds)
		if phase.Bytes > 0 {
			buildCacheBytes.WithLabelValues(phase.Phase, phase.Kind).Observe(float64(phase.Bytes))
		}
	}
	for _, part := range sig.Export {
		buildExportSeconds.WithLabelValues(part.Part).Observe(part.Seconds)
	}
	for _, report := range sig.Prepare {
		for _, part := range report.Parts {
			buildPrepareSeconds.WithLabelValues(part.Part, report.Snapshotter, strconv.FormatBool(report.Ready)).Observe(part.Seconds)
		}
	}
}

// logBuildPrepare logs each native build's report of the stretch before its
// build command (w8-routine/m984), one line per build Job.
func logBuildPrepare(ctx context.Context, reports []build.PrepareReport) {
	for _, report := range reports {
		kv := make([]any, 0, 6+2*len(report.Parts))
		kv = append(kv, "job", report.Job, "snapshotter", report.Snapshotter, "ready", report.Ready)
		for _, part := range report.Parts {
			kv = append(kv, part.Part+"Seconds", part.Seconds)
		}
		logf.FromContext(ctx).Info("build prepare seconds", kv...)
	}
}

// recordBuildCacheWithdrawn counts one trial stop and drops the gauge. The
// gauge is set here rather than polled because the breaker trips between
// reconciles: a poll would leave the fleet reading 1 for however long the next
// scrape took to notice.
func recordBuildCacheWithdrawn(reason string) {
	buildCacheWithdrawalsTotal.WithLabelValues(reason).Inc()
	buildCacheEnabled.Set(0)
}

// publishBuildCacheEnabled republishes the gate gauge. Called once at manager
// start so the series exists from the first scrape — an absent series and a
// disabled cache are different things, and only one of them is a broken rule.
func publishBuildCacheEnabled(on bool) {
	if on {
		buildCacheEnabled.Set(1)
		return
	}
	buildCacheEnabled.Set(0)
}

// publishBuildCensus republishes the live admission gauges from a full recount.
func publishBuildCensus(c build.Census) {
	buildsActive.Set(float64(c.Active))
	buildsQueued.Set(float64(c.Queued))
	buildQueueOldestSeconds.Set(c.OldestQueued.Seconds())
}

// publishHoldCensus republishes the held-release gauges from a full recount.
// Both causes are always set, so a cause that emptied reads 0 rather than its
// last value.
func publishHoldCensus(c holdCensus) {
	for _, cause := range []string{appv1alpha1.BuildHoldAdmission, appv1alpha1.BuildHoldDatastore} {
		buildsHeld.WithLabelValues(cause).Set(float64(c.held[cause]))
	}
	buildHoldOldestSeconds.Set(c.oldest.Seconds())
}

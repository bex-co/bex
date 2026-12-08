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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/types/podmetrics"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// autoscaleInterval is how often the autoscaling loop re-evaluates utilization
// when a service has autoscaling enabled. Chosen to match the metrics-server's
// default scrape interval (60 s) so we never ask faster than data refreshes.
const autoscaleInterval = 30 * time.Second

// scaleDownStabilizationWindow is the minimum time that must elapse above the
// desired scale-down replica count before the reconciler actually writes a lower
// replica count. This prevents oscillation during brief load drops (HPA-style).
const scaleDownStabilizationWindow = 5 * time.Minute

// autoscaleTransitionTimeout is the maximum time an autoscaling transition may
// stay Started waiting for the Deployment's Ready replicas to match ToReplicas.
// Well above normal pod scheduling and node-autoscaler spin-up (~2-3 min), yet
// bounded so a Pending/unschedulable or CrashLoopBackOff pod never deadlocks
// autoscaling permanently (w6/m794).
const autoscaleTransitionTimeout = 10 * time.Minute

// autoscaleTolerance is the relative deadband around each utilization target
// within which a criterion votes to hold the current replica count (Kubernetes
// HPA's canonical 10% tolerance, w10/062). Render's pinned OpenAPI spec
// triggers scaling when average utilization is "significantly above/below the
// target" without publishing an internal constant.
const autoscaleTolerance = 0.10

// autoscaleToleranceEpsilon absorbs IEEE-754 float64 rounding at the exact
// ±autoscaleTolerance boundary (e.g. 66%/60% yields 1.1 - 1.0 > 0.10 by
// ~8.3e-17).
const autoscaleToleranceEpsilon = 1e-12

// annotAutoscaleScaleDown records the RFC3339 timestamp when the reconciler
// first decided to scale down; the decision is only committed after the
// stabilization window has passed.
const annotAutoscaleScaleDown = "app.bex.co/autoscale-scale-down-at"

// annotAutoscaleScaleDownTo records the highest replica count the autoscaler
// asked for while the scale-down window runs, which is what the window commits
// (w5/120): like HPA's stabilization, one deep reading at the end of a shallow
// dip does not scale past what the whole window supports.
const annotAutoscaleScaleDownTo = "app.bex.co/autoscale-scale-down-to"

// annotAutoscaleReplicas persists the autoscaler's last decided replica count
// between reconcile passes. Stored as an annotation (not spec.replicas) so it
// doesn't bump metadata.generation — a spec change bumps generation, which
// causes the reconciler to treat git-backed Apps as needing a rebuild even
// though only the replica count changed. This was the root cause of the
// 51-generation / 9.7 Gi registry incident (eden-cms-v2-git, 2026-07-12).
const annotAutoscaleReplicas = appv1alpha1.AnnotationAutoscaleReplicas

// metricsFailureLogInterval is how often a still-failing metrics read is logged
// again for one App after its first failure is logged (w4/m364).
const metricsFailureLogInterval = 10 * time.Minute

// autoscalingMetricsUnavailableMessage is the tenant-safe message of the
// AutoscalingMetricsAvailable condition. The read error itself is logged.
const autoscalingMetricsUnavailableMessage = "Autoscaling is paused: utilization metrics are unavailable, so the instance count is held"

// autoscalingMetricsReadFailures counts failed utilization reads per App
// (w4/m364). The series exist only for autoscaled Apps whose read failed, and
// go with the App (forgetMetricsFailures). It feeds the
// AutoscalingMetricsUnavailable alert.
var autoscalingMetricsReadFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "bex_autoscaling_metrics_read_failures_total",
	Help: "Failed metrics-server utilization reads by the autoscaler, by App. While an App's reads fail its autoscaler holds the instance count.",
}, []string{"namespace", "app"})

func init() {
	ctrlmetrics.Registry.MustRegister(autoscalingMetricsReadFailures)
}

// PodUsage is one pod's current resource consumption, as reported by metrics-server.
// It is the shared decoder's record so autoscaling and bex-api's reported usage
// read the same payload identically.
type PodUsage = podmetrics.Usage

// MetricsReader reads the current resource usage of an App's pods from
// metrics-server. Returns one entry per running pod. A nil MetricsReader
// disables metrics-based autoscaling (the reconciler skips it).
type MetricsReader func(ctx context.Context, namespace, app string) ([]PodUsage, error)

// NewMetricsServerReader returns a MetricsReader backed by the metrics.k8s.io
// aggregated API (metrics-server). Uses the kubernetes clientset's REST client
// to avoid a direct dependency on the metrics-server client library.
//
// The label selector requires both labelApp=<app> and the existence of
// labelAppID so pre-deploy and initial-deploy hook Job pods (which run in the
// App's namespace with labelApp alone) are excluded at the query layer.
func NewMetricsServerReader(cs kubernetes.Interface) MetricsReader {
	return func(ctx context.Context, namespace, app string) ([]PodUsage, error) {
		raw, err := cs.Discovery().RESTClient().Get().
			AbsPath("/apis/metrics.k8s.io/v1beta1/namespaces", namespace, "pods").
			Param("labelSelector", labelApp+"="+app+","+labelAppID).
			DoRaw(ctx)
		if err != nil {
			return nil, describeMetricsReadError(err, raw)
		}
		return podmetrics.Parse(raw)
	}
}

// filterServingPodUsage restricts metrics-server samples to Ready,
// non-terminating serving Deployment pods of app (carrying labelAppID and, when
// dep sets a revision label, matching dep's current revision). When no Pod
// objects for app exist in the client (fake-client or pod-less envtest
// fixtures), usage is returned unchanged — matching currentRevisionPodsReady's
// inconclusive-empty semantics.
func (r *AppReconciler) filterServingPodUsage(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, usage []PodUsage) ([]PodUsage, error) {
	if len(usage) == 0 || r.Client == nil {
		return usage, nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name}); err != nil {
		return nil, err
	}
	if len(pods.Items) == 0 {
		return usage, nil
	}
	revision := ""
	if dep != nil {
		revision = dep.Spec.Template.Labels[labelRevision]
	}
	serving := make(map[string]struct{}, len(pods.Items))
	for i := range pods.Items {
		pod := &pods.Items[i]
		if !pod.DeletionTimestamp.IsZero() || pod.Labels[labelAppID] == "" ||
			(revision != "" && pod.Labels[labelRevision] != revision) || !podReady(pod) {
			continue
		}
		serving[pod.Name] = struct{}{}
	}
	if len(serving) == 0 {
		return nil, nil
	}
	filtered := make([]PodUsage, 0, len(usage))
	for _, u := range usage {
		if _, ok := serving[u.Pod]; ok {
			filtered = append(filtered, u)
		}
	}
	return filtered, nil
}

// describeMetricsReadError names the HTTP status and the server's own reason
// for a failed metrics.k8s.io read. The discovery REST client does not decode
// an error response's Status body, so its error reads only "unknown", and a
// lost RBAC grant (403) looked the same in the log as a metrics-server outage
// (503) (w4/696). The original error stays wrapped for errors.Is/As, but its
// "unknown" text is not repeated.
func describeMetricsReadError(err error, body []byte) error {
	var apiStatus apierrors.APIStatus
	if !errors.As(err, &apiStatus) {
		return fmt.Errorf("metrics.k8s.io pods list: %w", err)
	}
	code := int(apiStatus.Status().Code)
	detail := apiStatus.Status().Message
	var st metav1.Status
	if json.Unmarshal(body, &st) == nil && st.Message != "" {
		detail = st.Message
	} else if text := strings.TrimSpace(string(body)); text != "" && len(text) <= 512 {
		detail = text
	}
	return metricsReadError{
		msg: fmt.Sprintf("metrics.k8s.io pods list: %d %s: %s", code, http.StatusText(code), detail),
		err: err,
	}
}

// metricsReadError is a described metrics read failure that still unwraps
// to client-go's API status error.
type metricsReadError struct {
	msg string
	err error
}

func (e metricsReadError) Error() string { return e.msg }
func (e metricsReadError) Unwrap() error { return e.err }

// promInstantSample is one labeled scalar from a Prometheus instant query.
type promInstantSample struct {
	labels map[string]string
	value  float64
}

// promInstantQuery fires an instant query against Prometheus and returns the
// result vector as (labels, float64) pairs.
func promInstantQuery(ctx context.Context, hc *http.Client, base, query string) ([]promInstantSample, error) {
	requestCtx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet,
		fmt.Sprintf("%s/api/v1/query?query=%s", base, url.QueryEscape(query)), nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prometheus: status %d", resp.StatusCode)
	}
	var pr struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  []any             `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := boundedhttp.DecodeJSON(resp.Body, &pr); err != nil {
		return nil, err
	}
	out := make([]promInstantSample, 0, len(pr.Data.Result))
	for _, r := range pr.Data.Result {
		if len(r.Value) < 2 {
			continue
		}
		str, ok := r.Value[1].(string)
		if !ok {
			continue
		}
		f, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(f) {
			continue
		}
		out = append(out, promInstantSample{labels: r.Metric, value: f})
	}
	return out, nil
}

// metricDesiredReplicas computes one criterion's replica vote from average pod
// usage against its target usage. When |avg/target - 1.0| <= autoscaleTolerance
// (within float64 rounding), the criterion holds at current to prevent
// target-boundary flapping; otherwise it returns ceil(current * avg/target).
func metricDesiredReplicas(current int32, avg, target float64) int32 {
	ratio := avg / target
	if math.Abs(ratio-1.0) <= autoscaleTolerance+autoscaleToleranceEpsilon {
		return current
	}
	return int32(math.Ceil(float64(current) * ratio))
}

// autoscaleMetrics is the rounded CPU and memory utilization snapshot
// evaluated by autoscaleDesired for an autoscaling transition (w33/m752). Only
// dimensions with an active target and positive tier limit are populated.
type autoscaleMetrics struct {
	currentCPU    *int32
	targetCPU     *int32
	currentMemory *int32
	targetMemory  *int32
}

// autoscaleDesired computes the desired replica count for an App based on
// current pod utilization vs the declared targets. Returns (desired, metrics, skip):
//   - desired is the clamped replica count [min, max]
//   - metrics holds rounded utilization percentages and configured targets for
//     each evaluated dimension (nil on non-evaluated dimensions)
//   - skip is true when metrics are unavailable, partial (fewer samples than
//     current), or no target can be evaluated, so no action should be taken
//
// The algorithm mirrors HPA: for each enabled metric, utilization within
// ±autoscaleTolerance (10%) of the target votes for current to avoid
// target-boundary flapping; outside the band, desired = ceil(current * (avg /
// target)), using the active serving replica count (current) rather than raw
// len(usage). The maximum across all enabled metrics is used so the replica
// count satisfies all constraints simultaneously, and [min, max] clamping
// always applies.
func autoscaleDesired(as *appv1alpha1.AutoscalingSpec, usage []PodUsage, current int32, tier string) (int32, autoscaleMetrics, bool) {
	if as == nil || !as.Enabled || current <= 0 || len(usage) < int(current) {
		return current, autoscaleMetrics{}, true // no metrics, partial sample coverage, or not enabled — skip
	}

	minR, maxR := autoscaleBounds(as)

	// Average utilization across sampled pods.
	var totalCPU, totalMem float64
	for _, u := range usage {
		totalCPU += u.CPUCores
		totalMem += u.MemoryBytes
	}
	avgCPU := totalCPU / float64(len(usage))
	avgMem := totalMem / float64(len(usage))

	// Resolve tier resources so we can compute utilization as a %.
	cpuLimit, memLimit := tierLimits(tier)

	// desired is the maximum across all evaluated metrics (HPA algorithm).
	// Starting at 0 lets scale-down be computed; anyEvaluated guards the
	// best-effort-tier "no limits → hold steady" path.
	desired := int32(0)
	anyEvaluated := false
	var metrics autoscaleMetrics
	if as.TargetCPUPercent != nil && *as.TargetCPUPercent > 0 && cpuLimit > 0 {
		desired = max(desired, metricDesiredReplicas(current, avgCPU, float64(*as.TargetCPUPercent)/100.0*cpuLimit))
		metrics.currentCPU = new(roundedUtilizationPercent(avgCPU, cpuLimit))
		metrics.targetCPU = new(*as.TargetCPUPercent)
		anyEvaluated = true
	}
	if as.TargetMemoryPercent != nil && *as.TargetMemoryPercent > 0 && memLimit > 0 {
		desired = max(desired, metricDesiredReplicas(current, avgMem, float64(*as.TargetMemoryPercent)/100.0*memLimit))
		metrics.currentMemory = new(roundedUtilizationPercent(avgMem, memLimit))
		metrics.targetMemory = new(*as.TargetMemoryPercent)
		anyEvaluated = true
	}

	// No metric could be evaluated (best-effort tier has no limits) — hold
	// steady rather than blindly driving replicas to 0.
	if !anyEvaluated {
		return current, autoscaleMetrics{}, true
	}

	// Clamp.
	if desired < minR {
		desired = minR
	}
	if desired > maxR {
		desired = maxR
	}
	return desired, metrics, false
}

func roundedUtilizationPercent(avg, limit float64) int32 {
	return max(int32(math.Round(avg/limit*100)), 0)
}

// tierLimits returns the CPU (cores) and memory (bytes) limits for a tier,
// returning 0 for both on a best-effort tier (no resource constraints).
func tierLimits(tier string) (cpuCores float64, memBytes float64) {
	cpuStr, memStr, _, ok := tiers.Compute.Resources(tier)
	if !ok {
		return 0, 0
	}
	if q, err := resource.ParseQuantity(cpuStr); err == nil {
		cpuCores = q.AsApproximateFloat64()
	}
	if q, err := resource.ParseQuantity(memStr); err == nil {
		memBytes = float64(q.Value())
	}
	return cpuCores, memBytes
}

// autoscaleBounds is the replica range autoscaling may choose from: the spec's
// min and max, at least one and at most appv1alpha1.MaxReplicas.
func autoscaleBounds(as *appv1alpha1.AutoscalingSpec) (minR, maxR int32) {
	minR = min(max(as.MinReplicas, 1), appv1alpha1.MaxReplicas)
	maxR = min(max(as.MaxReplicas, minR), appv1alpha1.MaxReplicas)
	return minR, maxR
}

// effectiveAutoscaleBounds is autoscaleBounds clamped by the plan's instance
// cap (clampReplicas), so bounds enforcement never targets an unreachable
// count.
func effectiveAutoscaleBounds(app *appv1alpha1.App) (minR, maxR int32) {
	minR, maxR = autoscaleBounds(app.Spec.Autoscaling)
	return clampReplicas(app, minR), clampReplicas(app, maxR)
}

// clampToBounds clamps n into [minR, maxR].
func clampToBounds(n, minR, maxR int32) int32 {
	return min(max(n, minR), maxR)
}

// stalledScaleUpFallback computes a settled replica count when a scale-up
// transition stalls past autoscaleTransitionTimeout because one or more added
// replicas never became Ready/Available. Falling back to the Deployment's
// ready/available count (clamped to [minR, maxR]) lets Kubernetes reap the
// unschedulable or crash-looping replicas so deploymentRolloutReady and full
// serving-pod metric coverage recover on subsequent passes. Returns (_, false)
// when the transition is not a scale-up, no Deployment status is observed, a
// rolling update is still turning over old pods, or Ready/Available already
// satisfies current.
func stalledScaleUpFallback(dep *appsv1.Deployment, transition *appv1alpha1.AutoscalingStatus, current, minR, maxR int32) (int32, bool) {
	if dep == nil || transition.ToReplicas <= transition.FromReplicas {
		return current, false
	}
	if dep.Status.ObservedGeneration < dep.Generation || dep.Status.Replicas <= 0 || dep.Status.UpdatedReplicas != dep.Status.Replicas {
		return current, false
	}
	ready := min(dep.Status.ReadyReplicas, dep.Status.AvailableReplicas)
	fallback := clampToBounds(ready, minR, maxR)
	if fallback >= current {
		return current, false
	}
	return fallback, true
}

// reconcileActiveAutoscalingTransition handles an in-flight Started transition
// before metrics evaluation (w6/m794):
//   - If bounds changed so transition.ToReplicas is out of [minR, maxR], settle
//     the clamped count, end the superseded transition, and start a fresh one
//     when the count changes.
//   - If the transition is younger than autoscaleTransitionTimeout, keep
//     holding transition.ToReplicas steady.
//   - Otherwise (stalled past autoscaleTransitionTimeout or unreadable
//     StartedAt), end the transition; for a stalled scale-up whose Deployment
//     never brought all replicas Ready, fall back to the ready count so
//     unschedulable/crashing pods are reaped and metrics evaluation recovers.
//
// Returns (desired, true) when this pass's replica decision is settled, or
// (0, false) to continue into normal bounds and metrics evaluation.
func (r *AppReconciler) reconcileActiveAutoscalingTransition(
	ctx context.Context,
	app *appv1alpha1.App,
	current int32,
	dep *appsv1.Deployment,
	minR, maxR int32,
	now time.Time,
) (int32, bool) {
	transition := app.Status.Autoscaling
	if transition == nil || transition.State != appv1alpha1.AutoscalingTransitionStarted {
		return 0, false
	}
	if clamped := clampToBounds(transition.ToReplicas, minR, maxR); clamped != transition.ToReplicas {
		from := transition.ToReplicas
		if dep != nil && dep.Spec.Replicas != nil && *dep.Spec.Replicas > 0 {
			from = *dep.Spec.Replicas
		}
		if clamped != from && autoscalingHistoryFull(app) {
			return r.holdAutoscaling(ctx, app, from)
		}
		if err := r.settleAutoscaler(ctx, app, strconv.Itoa(int(clamped))); err != nil {
			return from, true
		}
		ended := transition.DeepCopy()
		finishAutoscalingTransition(ended, now)
		// Publish the completed and replacement edges before the caller
		// resizes the Deployment. A failed status write retries from the
		// Deployment's old count, even if the target annotation landed.
		if err := r.patchAppStatus(ctx, app, func(status *appv1alpha1.AppStatus) {
			status.Autoscaling = ended
			if clamped != from {
				status.SupersededAutoscaling = retainAutoscalingTransition(app, ended)
				status.Autoscaling = newAutoscalingTransition(from, clamped, now, autoscaleMetrics{})
			}
		}); err != nil {
			logf.FromContext(ctx).Error(err, "record superseded autoscaling transition", "app", app.Name, "namespace", app.Namespace)
			return from, true
		}
		return clamped, true
	}

	startedAt, parseErr := time.Parse(time.RFC3339Nano, transition.StartedAt)
	if parseErr == nil && now.Sub(startedAt) < autoscaleTransitionTimeout {
		return transition.ToReplicas, true
	}
	elapsed := "unparseable"
	if parseErr == nil {
		elapsed = now.Sub(startedAt).String()
	}

	fallback, fallingBack := stalledScaleUpFallback(dep, transition, current, minR, maxR)
	if fallingBack {
		if err := r.settleAutoscaler(ctx, app, strconv.Itoa(int(fallback))); err != nil {
			return current, true
		}
	}
	logKVs := []any{
		"app", app.Name,
		"namespace", app.Namespace,
		"transitionID", transition.TransitionID,
		"from", transition.FromReplicas,
		"to", transition.ToReplicas,
		"elapsed", elapsed,
	}
	if fallingBack {
		logKVs = append(logKVs, "fallbackReplicas", fallback)
	}
	logf.FromContext(ctx).Info("autoscaling transition stalled past deadline; ending transition", logKVs...)
	endAutoscalingTransition(app, now)
	if fallingBack {
		return fallback, true
	}
	return 0, false
}

// applyAutoscaling runs the autoscaling decision and, if action is needed,
// records the desired count in annotAutoscaleReplicas. It respects the
// scale-down stabilization window: a first downward decision stamps
// annotAutoscaleScaleDown, annotAutoscaleScaleDownTo tracks the highest count
// asked for, and that count is committed once the window elapses. Any other
// decision clears both (w5/109, w5/120). Returns the replica count to use and
// whether to requeue.
func (r *AppReconciler) applyAutoscaling(ctx context.Context, app *appv1alpha1.App, current int32, dep *appsv1.Deployment) (desired int32, requeue bool) {
	if r.MetricsReader == nil {
		r.skipAutoscaling(ctx, app)
		return current, false
	}
	if !autoscalingEnabled(app) {
		return current, false
	}
	as := app.Spec.Autoscaling
	minR, maxR := effectiveAutoscaleBounds(app)
	if _, recorded := recordedAutoscaleCount(app); !recorded {
		initial := dep == nil && !releaseHasServed(app) && app.Status.Autoscaling == nil
		if initial {
			current = minR
		}
		seed, err := r.seedAutoscaler(ctx, app, current, dep != nil)
		if initial {
			return seed, true
		}
		if err != nil {
			return current, true
		}
		current = seed
	}
	now := time.Now().UTC()

	if target, handled := r.reconcileActiveAutoscalingTransition(ctx, app, current, dep, minR, maxR, now); handled {
		return target, true
	}

	// Policy bounds (minInstances / maxInstances, capped by plan) take effect
	// immediately — bypassing the utilization scale-down stabilization window
	// and working even during a metrics outage or rollout (w6/m794).
	if target := clampToBounds(current, minR, maxR); target != current {
		if autoscalingHistoryFull(app) {
			return r.holdAutoscaling(ctx, app, current)
		}
		if err := r.settleAutoscaler(ctx, app, strconv.Itoa(int(target))); err != nil {
			return current, true
		}
		startAutoscalingTransition(app, current, target, now, autoscaleMetrics{})
		return target, true
	}

	// Hold utilization scaling while pods are turning over:
	// - webImageReleaseHeld: new pods run beside serving ones without traffic (w4/571);
	// - platformRedeployInProgress: drain-guard zero-downtime handover in flight;
	// - dep != nil && !deploymentRolloutReady(dep, current): active rolling deploy
	//   (surging/draining pods) or unsettled initial rollout.
	if webImageReleaseHeld(app) || platformRedeployInProgress(app) || (dep != nil && !deploymentRolloutReady(dep, current)) {
		return r.holdAutoscaling(ctx, app, current)
	}
	usage, err := r.MetricsReader(ctx, app.Namespace, app.Name)
	if err != nil {
		// Metrics unavailable — hold steady, requeue to retry, and say so.
		r.metricsReadFailed(ctx, app, err)
		return r.holdAutoscaling(ctx, app, current)
	}
	r.metricsReadRecovered(ctx, app)

	usage, err = r.filterServingPodUsage(ctx, app, dep, usage)
	if err != nil {
		logf.FromContext(ctx).Error(err, "autoscaling pod list failed; holding the instance count",
			"app", app.Name, "namespace", app.Namespace)
		return r.holdAutoscaling(ctx, app, current)
	}

	want, metrics, skip := autoscaleDesired(as, usage, current, app.RunningTier())
	if skip {
		return r.holdAutoscaling(ctx, app, current)
	}
	want = clampToBounds(want, minR, maxR)

	if want < current {
		// Scale-down: respect the stabilization window. It holds a dip for its
		// whole length from the first low reading, then commits the highest
		// count any reading in it asked for (w5/120).
		started, err := time.Parse(time.RFC3339, app.Annotations[annotAutoscaleScaleDown])
		if err != nil {
			// First downward signal, or a stamp that cannot be read: stamp now
			// and hold.
			_ = r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
				metav1.SetMetaDataAnnotation(meta, annotAutoscaleScaleDown, now.Format(time.RFC3339))
				metav1.SetMetaDataAnnotation(meta, annotAutoscaleScaleDownTo, strconv.Itoa(int(want)))
			})
			return current, true
		}
		ceiling := want
		if n, err := strconv.ParseInt(app.Annotations[annotAutoscaleScaleDownTo], 10, 32); err == nil {
			ceiling = max(ceiling, int32(n))
		}
		if now.Sub(started) < scaleDownStabilizationWindow {
			// A failed write loses only this reading's rise, as a failed stamp
			// loses only this pass's hold.
			if recorded := strconv.Itoa(int(ceiling)); recorded != app.Annotations[annotAutoscaleScaleDownTo] {
				_ = r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
					metav1.SetMetaDataAnnotation(meta, annotAutoscaleScaleDownTo, recorded)
				})
			}
			return current, true // window not yet elapsed — hold
		}
		// The record predates any change to the bounds; this pass's reading
		// already honors them, so only a lowered max can bind it.
		want = min(ceiling, current, maxR)
	}

	// Persist the desired count in an annotation, not spec.replicas.
	// Writing spec.replicas would bump metadata.generation, which causes
	// git-backed Apps to rebuild on every autoscaler tick (annotAutoscaleReplicas
	// explains the incident). The caller reads this annotation to seed `current`
	// on the next reconcile pass so a metrics-failure pass doesn't revert to
	// spec.replicas (the user's static count).
	if want != current && autoscalingHistoryFull(app) {
		return r.holdAutoscaling(ctx, app, current)
	}
	if err := r.settleAutoscaler(ctx, app, strconv.Itoa(int(want))); err != nil {
		return current, true
	}
	if want != current {
		startAutoscalingTransition(app, current, want, now, metrics)
	}

	return want, true // always requeue while autoscaling is on
}

// startAutoscalingTransition records the autoscaler moving app from one
// replica count to another, which the backend reports as autoscaling_started
// and, once the Deployment is there, autoscaling_ended.
func startAutoscalingTransition(app *appv1alpha1.App, from, to int32, now time.Time, metrics autoscaleMetrics) {
	if previous := app.Status.Autoscaling; previous != nil && previous.State == appv1alpha1.AutoscalingTransitionEnded {
		app.Status.SupersededAutoscaling = retainAutoscalingTransition(app, previous)
	}
	app.Status.Autoscaling = newAutoscalingTransition(from, to, now, metrics)
}

// Only projected Apps have a control plane that can acknowledge a history.
func retainsAutoscalingHistory(app *appv1alpha1.App) bool {
	return app.Labels[appv1alpha1.ManagedAppLabel] == appv1alpha1.ManagedAppLabelValue
}

func autoscalingHistoryFull(app *appv1alpha1.App) bool {
	return retainsAutoscalingHistory(app) && len(app.PendingAutoscalingSupersessions()) >= appv1alpha1.MaxPendingAutoscalingTransitions
}

func retainAutoscalingTransition(app *appv1alpha1.App, ended *appv1alpha1.AutoscalingStatus) []appv1alpha1.AutoscalingStatus {
	if !retainsAutoscalingHistory(app) {
		return nil
	}
	return append(slices.Clone(app.PendingAutoscalingSupersessions()), *ended)
}

func newAutoscalingTransition(from, to int32, now time.Time, metrics autoscaleMetrics) *appv1alpha1.AutoscalingStatus {
	return &appv1alpha1.AutoscalingStatus{
		TransitionID:  fmt.Sprintf("%s-%d-%d", now.Format(time.RFC3339Nano), from, to),
		FromReplicas:  from,
		ToReplicas:    to,
		State:         appv1alpha1.AutoscalingTransitionStarted,
		StartedAt:     now.Format(time.RFC3339Nano),
		CurrentCPU:    metrics.currentCPU,
		TargetCPU:     metrics.targetCPU,
		CurrentMemory: metrics.currentMemory,
		TargetMemory:  metrics.targetMemory,
	}
}

// recordedAutoscaleCount is the replica count the autoscaler last recorded on
// app, if it recorded a usable one.
func recordedAutoscaleCount(app *appv1alpha1.App) (int32, bool) {
	n, err := strconv.ParseInt(app.Annotations[annotAutoscaleReplicas], 10, 32)
	if err != nil || n <= 0 {
		return 0, false
	}
	return int32(n), true
}

// autoscaleStart is the replica count an autoscaled pass starts from: the
// count the autoscaler last recorded, else the count the service runs now (its
// Deployment's), else its own configured count.
func autoscaleStart(app *appv1alpha1.App, configured int32, dep *appsv1.Deployment) int32 {
	if n, ok := recordedAutoscaleCount(app); ok {
		return n
	}
	if dep != nil && dep.Spec.Replicas != nil && *dep.Spec.Replicas > 0 {
		return *dep.Spec.Replicas
	}
	return configured
}

// seedAutoscaler gives the autoscaler a recorded count on its first pass:
// running, clamped to the autoscaling range (w4/m364). From then on the
// autoscaler owns the running count, and spec.replicas is only the stored
// manual count the service returns to when autoscaling is turned off, as
// Render ignores a manual scale while autoscaling is on. Before, the first
// pass had no record until the first decision, so a manual scale inside the
// first scale-down window still changed the running count. The seed is also
// held to the plan's instance cap, as the Deployment will be: a transition to a
// count it can never reach would never end, and its hold would stop the
// autoscaler. A count the clamps move is a scaling the autoscaler made, so it
// records a transition when there is a Deployment to resize and no transition
// is already under way. The initial Deployment starts at the seed count.
func (r *AppReconciler) seedAutoscaler(ctx context.Context, app *appv1alpha1.App, running int32, hasDeployment bool) (int32, error) {
	minR, maxR := effectiveAutoscaleBounds(app)
	seed := clampToBounds(running, minR, maxR)
	if seed != running && hasDeployment && autoscalingHistoryFull(app) {
		return running, nil
	}
	if err := r.settleAutoscaler(ctx, app, strconv.Itoa(int(seed))); err != nil {
		return seed, err
	}
	if transition := app.Status.Autoscaling; hasDeployment && seed != running &&
		(transition == nil || transition.State != appv1alpha1.AutoscalingTransitionStarted) {
		startAutoscalingTransition(app, running, seed, time.Now().UTC(), autoscaleMetrics{})
	}
	return seed, nil
}

// A pass without a trustworthy sample interrupts the stabilization window.
func (r *AppReconciler) holdAutoscaling(ctx context.Context, app *appv1alpha1.App, current int32) (int32, bool) {
	err := r.settleAutoscaler(ctx, app, app.Annotations[annotAutoscaleReplicas])
	if apierrors.IsConflict(err) {
		// The skipped sample breaks the old window even when another writer
		// touched the App. Clear it on the live object without reapplying any
		// stale replica annotation or changing this pass's release view.
		var live appv1alpha1.App
		reader := cmp.Or(r.APIReader, client.Reader(r.Client))
		if err = reader.Get(ctx, client.ObjectKeyFromObject(app), &live); err == nil && live.UID == app.UID && scaleDownPending(&live) {
			err = r.patchAppMeta(ctx, &live, clearScaleDownWindow)
		}
	}
	if err != nil {
		logf.FromContext(ctx).Error(err, "clear interrupted autoscaling window", "app", app.Name, "namespace", app.Namespace)
	}
	return current, true
}

// metricsReadFailed surfaces a failed utilization read (w4/m364): it counts
// it, sets the AutoscalingMetricsAvailable condition and logs the error with
// the App, at once on the first failure and then at most once per
// metricsFailureLogInterval while reads keep failing.
func (r *AppReconciler) metricsReadFailed(ctx context.Context, app *appv1alpha1.App, err error) {
	autoscalingMetricsReadFailures.WithLabelValues(app.Namespace, app.Name).Inc()
	changed := meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type:               appv1alpha1.ConditionAutoscalingMetricsAvailable,
		Status:             metav1.ConditionFalse,
		Reason:             appv1alpha1.AutoscalingMetricsUnavailableReason,
		Message:            autoscalingMetricsUnavailableMessage,
		ObservedGeneration: app.Generation,
	})
	key := app.Namespace + "/" + app.Name
	now := time.Now()
	if last, ok := r.metricsFailureLogged.Load(key); !changed && ok && now.Sub(last.(time.Time)) < metricsFailureLogInterval {
		return
	}
	r.metricsFailureLogged.Store(key, now)
	logf.FromContext(ctx).Error(err, "autoscaling metrics read failed; holding the instance count",
		"app", app.Name, "namespace", app.Namespace)
}

// forgetMetricsFailures drops a deleted App's failed-read log limit and its
// failure series, so neither outlives the App.
func (r *AppReconciler) forgetMetricsFailures(namespace, name string) {
	r.metricsFailureLogged.Delete(namespace + "/" + name)
	autoscalingMetricsReadFailures.DeleteLabelValues(namespace, name)
}

// metricsReadRecovered clears what metricsReadFailed set once a read succeeds.
func (r *AppReconciler) metricsReadRecovered(ctx context.Context, app *appv1alpha1.App) {
	r.metricsFailureLogged.Delete(app.Namespace + "/" + app.Name)
	if meta.RemoveStatusCondition(&app.Status.Conditions, appv1alpha1.ConditionAutoscalingMetricsAvailable) {
		logf.FromContext(ctx).Info("autoscaling metrics read recovered", "app", app.Name, "namespace", app.Namespace)
	}
}

// scaleDownPending reports whether a scale-down window is recorded on app.
func scaleDownPending(app *appv1alpha1.App) bool {
	return app.Annotations[annotAutoscaleScaleDown] != "" || app.Annotations[annotAutoscaleScaleDownTo] != ""
}

// skipAutoscaling settles the autoscaler's state on a pass it does not run
// (autoscaling turned off, metrics unwired, or the service suspended). A
// pending scale-down window always goes: it must hold a dip for its whole
// length on readings it saw, so a stamp from before a pause must not let one
// low reading after it commit (w5/120). Only autoscaling turned off also
// forgets the count the autoscaler last chose and ends a transition it started,
// so turning it back on starts from the service's own count (w5/130). A
// suspended or unwired service keeps both and resumes where it was.
func (r *AppReconciler) skipAutoscaling(ctx context.Context, app *appv1alpha1.App) {
	// A pass that reads no metrics has no failing read to report.
	meta.RemoveStatusCondition(&app.Status.Conditions, appv1alpha1.ConditionAutoscalingMetricsAvailable)
	r.metricsFailureLogged.Delete(app.Namespace + "/" + app.Name)
	count := app.Annotations[annotAutoscaleReplicas]
	if !autoscalingEnabled(app) {
		count = ""
		endAutoscalingTransition(app, time.Now())
	}
	_ = r.settleAutoscaler(ctx, app, count)
}

// settleAutoscaler records count as the autoscaler's last decision ("" for
// none) and clears any scale-down window in the same write, so a failure cannot
// clear the window yet keep the old count, which would restart it. A pass with
// nothing to change writes nothing.
func (r *AppReconciler) settleAutoscaler(ctx context.Context, app *appv1alpha1.App, count string) error {
	if !scaleDownPending(app) && app.Annotations[annotAutoscaleReplicas] == count {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		clearScaleDownWindow(meta)
		if count == "" {
			delete(meta.Annotations, annotAutoscaleReplicas)
		} else {
			metav1.SetMetaDataAnnotation(meta, annotAutoscaleReplicas, count)
		}
	})
}

// autoscalingEnabled reports whether app's autoscaling is turned on and
// eligible to run on the tier the App's instances currently serve (w6/m795).
// A plan capped at one instance (Free, including while a save-only paid upgrade
// waits for deploy under w6/m609) never runs the autoscaler or polls metrics;
// untiered/bare CRs (empty RunningTier) have no plan cap and stay unaffected.
func autoscalingEnabled(app *appv1alpha1.App) bool {
	if app.Spec.Autoscaling == nil || !app.Spec.Autoscaling.Enabled {
		return false
	}
	if cap, ok := tiers.Compute.InstanceCap(app.RunningTier()); ok && cap <= 1 {
		return false
	}
	return true
}

// clearScaleDownWindow removes a scale-down window's stamp and its record.
func clearScaleDownWindow(om *metav1.ObjectMeta) {
	delete(om.Annotations, annotAutoscaleScaleDown)
	delete(om.Annotations, annotAutoscaleScaleDownTo)
}

func completeAutoscalingTransition(app *appv1alpha1.App, replicas, ready int32, now time.Time) {
	if transition := app.Status.Autoscaling; transition != nil && replicas == transition.ToReplicas && ready >= transition.ToReplicas {
		endAutoscalingTransition(app, now)
	}
}

// endAutoscalingTransition ends app's autoscaling transition if one is under
// way.
func endAutoscalingTransition(app *appv1alpha1.App, now time.Time) {
	transition := app.Status.Autoscaling
	if transition == nil || transition.State != appv1alpha1.AutoscalingTransitionStarted {
		return
	}
	finishAutoscalingTransition(transition, now)
}

func finishAutoscalingTransition(transition *appv1alpha1.AutoscalingStatus, now time.Time) {
	transition.State = appv1alpha1.AutoscalingTransitionEnded
	transition.FinishedAt = now.UTC().Format(time.RFC3339Nano)
}

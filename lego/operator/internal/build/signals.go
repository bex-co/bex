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

package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Retry classification labels (docs/ADR060 D5). A CLOSED set: the reason is a
// Prometheus label, so an open-ended string would let one pathological build
// mint unbounded series. Every spent attempt maps to exactly one of these.
const (
	// RetryDisruption: the attempt was evicted/preempted/drained. buildPodFailurePolicy
	// Ignores DisruptionTarget, so this retry cost the tenant nothing — it is the
	// mechanism working, and separating it is what keeps it out of the infra SLO.
	RetryDisruption = "disruption"
	// RetryOOM: a phase was OOM-killed. Never absorbed as a disruption. The
	// buildkit phase's OOM kill fails the Job at once (buildPodFailurePolicy,
	// w33/m590), so a retry attributed here is another phase's, whose limit is
	// bex's own: capped like any unclassified failure.
	RetryOOM = "oom"
	// RetryTransient: a phase exited ExitTransient — classifyPrelude matched
	// transientLogPattern, so a retry could plausibly change the outcome.
	RetryTransient = "transient"
	// RetryTenant: a phase exited ExitTenantError. podFailurePolicy fails the Job
	// outright on this code, so a retry attributed here means the policy did not
	// apply — the tripwire for a build phase that stopped classifying.
	RetryTenant = "tenant"
	// RetryUnclassified: anything else (signal exits, an image that never started).
	RetryUnclassified = "unclassified"
)

// Signals are the per-attempt facts the build plane can only read from a Job's
// pods: how long the build waited for capacity, how long its push phase took,
// and why each spent attempt was retried (docs/ADR060 D5).
//
// Read once per build at its terminal observation rather than every reconcile.
// The build-plane client is UNCACHED (cmd/manager wires BuildClient to the
// uncached reader, because the build namespace is outside the manager's Secret
// cache), so a per-reconcile read here would put a Job Get + Pod List on the
// hot path of every repo-backed App for the finished Job's whole hour-long TTL.
// Everything below is derivable after the fact — the pods outlive the Job by
// construction — so paying for it once is not a loss of fidelity.
type Signals struct {
	// QueueSeconds is admission → first placement: the Job's own creation
	// timestamp to the moment the scheduler first bound one of its pods to a
	// node. THE platform capacity SLI (queue time is ours; run time is mostly the
	// tenant's — conflating them is what misattributed the 2026-08-11 incident).
	// QueueMeasured distinguishes "waited zero seconds" from "never observed".
	// metav1.Time serializes at SECOND granularity, so a build placed on a warm
	// node reads as exactly 0 — and that is the regime the low buckets exist to
	// resolve. Dropping it as unmeasured would populate the histogram only with
	// the slow cases and inflate the p95 the capacity alert pages on.
	QueueSeconds  float64
	QueueMeasured bool
	// PlacedAt is that first placement: when the build's own work could start,
	// so the start of what the tenant is metered for (StampMetering).
	PlacedAt metav1.Time
	// RegistryWaitSeconds is how long the build's attempts, up to the one that
	// pushed its image, waited for Docker Hub's rate limit (registrywait.go):
	// the platform's time, which the tenant is not metered for (StampMetering).
	RegistryWaitSeconds int64
	// PushSeconds is the skopeo push phase's own duration on the final
	// attempt, and PushFailed whether it exited non-zero. The push phase is the
	// one part of a build the platform owns end to end (docs/ADR060 D4), so its
	// duration and error rate are platform signals even when the build failed.
	// A push beside BuildKit (w22/m1174) waits for the image first: the wait
	// it reports is not its own, and a failed one, which reports none, is
	// counted and not timed. One that never got an image is neither.
	PushSeconds float64
	PushFailed  bool
	// Retries holds one classification label per SPENT attempt — that is, per pod
	// that was superseded by a later one. len(Retries) is the number of retries,
	// never the number of attempts.
	Retries []string
	// CachePhases are the S3 cache phases the final attempt ran (w9/m492), in
	// execution order. A registry-backend phase reports no outcome and is left
	// out: its skopeo wrapper writes nothing to the termination log.
	CachePhases []CachePhaseSignal
	// AfterImagePending is the final attempt's cache-save, or its buildkit
	// phase beside the push (w22/m1174), still running: the build succeeded at
	// its image push (w33/m569), before the phases after the image ended.
	// StampMetering marks the Job so PendingAfterImage meters them once they
	// have.
	AfterImagePending bool
	// Export is what a native build's export cost on the final attempt
	// (w33/m571), in exportParts order: the parts its buildkit phase reported
	// once it succeeded. Empty for a Dockerfile build, a failed phase and a
	// phase from before the report, and left to PendingAfterImage while a
	// buildkit phase beside the push has a phase after the image running.
	Export []ExportPart
	// Prepare is what native builds' buildkit phases reported of the stretch
	// before their build command (w8-routine/m984), one report per build,
	// read when Export is.
	Prepare []PrepareReport
}

// ExportPart is one part of a native build's export and the seconds it took.
type ExportPart struct {
	Part    string
	Seconds float64
}

// The parts of a native build's export its buildkit phase reports
// (nativeLogDisplay, nativeExportReport), a CLOSED set because each is a
// Prometheus label.
const (
	// ExportImage is the image's export to its OCI archive, BuildKit's own
	// count for the step: its layers' compression, then the archive's writing.
	ExportImage = "image"
	// ExportLayers is the image's layers' compression, within ExportImage.
	ExportLayers = "layers"
	// ExportCache is the layer cache's export (mode=max, zstd).
	ExportCache = "cache"
	// ExportXDG is the solve that archives $XDG_CACHE_HOME and the dependency
	// directories (xdgcache.go).
	ExportXDG = "xdg"
	// The archive solve's RUN and its compression pipeline, then its snapshot copy and client export.
	ExportXDGPack     = "xdgPack"
	ExportXDGCompress = "xdgCompress"
	ExportXDGCopy     = "xdgCopy"
	ExportXDGExport   = "xdgExport"
	// ExportTotal is the whole time from `==> Uploading build...` to the
	// phase's end, every part above included.
	ExportTotal = "total"
)

// exportParts is the closed set in the order the phase reports it.
var exportParts = []string{ExportImage, ExportLayers, ExportCache, ExportXDG, ExportXDGPack, ExportXDGCompress, ExportXDGCopy, ExportXDGExport, ExportTotal}

// The parts of the stretch before a native build's command its buildkit
// phase reports (nativeLogDisplay, w8-routine/m984), a CLOSED set because
// each is a Prometheus label. Downloads run side by side, so their seconds
// can add up to more than the stretch.
const (
	// PrepareTotal is from the phase's start to the command's step.
	PrepareTotal = "total"
	// PrepareSilent is from the version lines to the command's step: the
	// silence the build log shows, as far as the phase can see it (the
	// resolve phase prints the lines before it starts on a first build).
	PrepareSilent = "silent"
	// PreparePull is the layers' downloads in the image's solve, from a
	// registry or the restored layer cache.
	PreparePull = "pull"
	// PrepareUnpack is the layers' unpacking in the image's solve.
	PrepareUnpack = "unpack"
	// PrepareSteps is what the image's steps before the command took besides
	// the downloads and unpacking each carried: the toolchain's RUN, COPY and
	// ADD steps.
	PrepareSteps = "steps"
)

// PrepareParts is the closed set in the order the phase reports it.
var PrepareParts = []string{PrepareTotal, PrepareSilent, PreparePull, PrepareUnpack, PrepareSteps}

// The snapshotters a native build's report may name (BuildKit v0.30.0's
// worker label); any other reads as SnapshotterOther, and a report without
// one as SnapshotterUnknown. A closed set because each is a Prometheus label.
const (
	SnapshotterOther   = "other"
	SnapshotterUnknown = "unknown"
)

var knownSnapshotters = []string{"overlayfs", "native", "fuse-overlayfs", "stargz"}

// PrepareReport is what one native build's buildkit phase reported of the
// stretch before its build command (w8-routine/m984): the parts, in
// PrepareParts order, the snapshotter BuildKit chose for them, and whether it
// started from the ready copy (nativeReadySeed, w33/m984).
type PrepareReport struct {
	Job         string
	Snapshotter string
	Ready       bool
	Parts       []ExportPart
}

// CachePhaseSignal is one cache phase's own account of what it did. The phases
// always exit 0 (the cache affects speed, never results), so an outcome read
// back from the termination log is the only way to tell a hit from a miss or a
// store outage.
type CachePhaseSignal struct {
	// Phase is the container: cache-restore, cache-purge or cache-save.
	Phase string
	// Kind is the cache the outcome is about: CacheKindLayer, BuildKit's layer
	// cache, or CacheKindXDG, a native build's $XDG_CACHE_HOME (w9/m493).
	Kind string
	// Outcome is one of the closed Cache* outcomes.
	Outcome string
	// Seconds is the layer cache's phase's own terminated duration, and the
	// XDG archive's own transfer time, which runs beside it.
	Seconds float64
	// Bytes is the layout's or the archive's size for a hit, a save or an
	// oversize skip; 0 otherwise.
	Bytes int64
}

// The cache kinds a phase reports on, a CLOSED set because each is a
// Prometheus label.
const (
	CacheKindLayer = "layer"
	CacheKindXDG   = xdgCacheKind
)

// ReadSignals derives a finished build's queue/push/retry facts from its Job and
// pods. Errors are returned rather than swallowed so the caller can log them;
// a build with no pods (a Job reaped before observation) yields a
// zero Signals and no error, which the metric recorders skip.
func ReadSignals(ctx context.Context, cl client.Client, namespace, jobName string) (Signals, error) {
	var job batchv1.Job
	if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: jobName}, &job); err != nil {
		return Signals{}, fmt.Errorf("build signals: get job %s: %w", jobName, err)
	}
	pods, err := listJobPods(ctx, cl, namespace, jobName)
	if err != nil {
		return Signals{}, fmt.Errorf("build signals: %w", err)
	}
	return signalsFrom(&job, pods), nil
}

// StampMetering records on a terminal build's Job what bex-api's build_seconds
// meter needs and cannot see once the pods are reaped (w6/m307, docs/ADR023):
// when the build's pod was first placed; for a succeeded build, when it ended,
// its image push and not the Job's end after cache-save (obs.FinishedAt,
// w33/012); for a failed build, its fault; and how long it waited for Docker
// Hub's rate limit (w8-routine/612). A zero time or wait or an empty fault
// leaves that annotation off. A phase after the image still running gets the
// Job marked for PendingAfterImage.
func StampMetering(ctx context.Context, cl client.Client, namespace, jobName string, sig Signals, obs Observation) error {
	annotations := map[string]string{}
	if !sig.PlacedAt.IsZero() {
		annotations[appv1alpha1.AnnotationBuildPlacedAt] = sig.PlacedAt.UTC().Format(time.RFC3339)
	}
	if obs.Phase == PhaseSucceeded && !obs.FinishedAt.IsZero() {
		annotations[appv1alpha1.AnnotationBuildEndedAt] = obs.FinishedAt.UTC().Format(time.RFC3339)
	}
	if obs.Fault != FaultNone {
		annotations[appv1alpha1.AnnotationBuildFault] = string(obs.Fault)
	}
	if sig.RegistryWaitSeconds > 0 {
		annotations[appv1alpha1.AnnotationBuildRegistryWaited] = strconv.FormatInt(sig.RegistryWaitSeconds, 10)
	}
	meta := map[string]any{}
	if len(annotations) > 0 {
		meta["annotations"] = annotations
	}
	if sig.AfterImagePending {
		meta["labels"] = map[string]any{afterImagePendingLabel: "true"}
	}
	if len(meta) == 0 {
		return nil
	}
	if err := patchJobMeta(ctx, cl, namespace, jobName, meta); err != nil {
		return fmt.Errorf("stamp metering on build job %s: %w", jobName, err)
	}
	return nil
}

// afterImagePendingLabel marks a build Job metered while a phase after its
// image still ran (Signals.AfterImagePending). A label, so the census
// collector lists only the Jobs it marks. Its name is from when cache-save
// was the only such phase, kept so a Job marked by an operator from before
// w22/m1174 is still metered.
const afterImagePendingLabel = "app.bex.co/cache-save-pending"

// PendingAfterImage returns what the phases after the image reported on each
// finished build Job marked afterImagePendingLabel, and clears its mark, so
// each is counted once: the mark goes before the signals are returned, and a
// failed clear leaves it for a later pass. A Job still running keeps its
// mark. They are the cache-save's outcome and, from a buildkit phase beside
// the push, the export's parts (Signals.Export), which the build's own
// observation left here. The census collector calls it on its interval; the
// App's reconcile has moved on to the rollout.
func PendingAfterImage(ctx context.Context, cl client.Client, namespace string) (Signals, error) {
	sel := workspaceSelector("")
	sel[afterImagePendingLabel] = "true"
	jobs, err := listBuildJobs(ctx, cl, namespace, sel)
	if err != nil {
		return Signals{}, err
	}
	var sig Signals
	var errs []error
	for i := range jobs {
		job := &jobs[i]
		if !execution.JobFinished(job) {
			continue
		}
		pods, err := listJobPods(ctx, cl, namespace, job.Name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := patchJobMeta(ctx, cl, namespace, job.Name, map[string]any{"labels": map[string]any{afterImagePendingLabel: nil}}); err != nil {
			errs = append(errs, fmt.Errorf("clear %s on build job %s: %w", afterImagePendingLabel, job.Name, err))
			continue
		}
		if len(pods) == 0 {
			continue
		}
		attempts := attemptsInOrder(pods)
		last := attempts[len(attempts)-1]
		for _, phase := range cachePhaseSignals(last) {
			if phase.Phase == cacheSavePhase {
				sig.CachePhases = append(sig.CachePhases, phase)
			}
		}
		if buildkitBeside(last) {
			sig.readReports(last, job.Name)
		}
	}
	return sig, errors.Join(errs...)
}

// patchJobMeta merge-patches a build Job's metadata. A Job already gone is
// not an error: it took its metering with it.
func patchJobMeta(ctx context.Context, cl client.Client, namespace, jobName string, meta map[string]any) error {
	patch, err := json.Marshal(map[string]any{"metadata": meta})
	if err != nil {
		return err
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: jobName, Namespace: namespace}}
	if err := cl.Patch(ctx, job, client.RawPatch(types.MergePatchType, patch)); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// signalsFrom is the pure half of ReadSignals, so the derivation is testable
// without a cluster.
func signalsFrom(job *batchv1.Job, pods []corev1.Pod) Signals {
	if len(pods) == 0 {
		return Signals{}
	}
	attempts := attemptsInOrder(pods)

	sig := Signals{}
	// Queue time is measured to the FIRST placement, not the last: a retry's own
	// wait is a consequence of the retry, and charging it here would double-count
	// the same capacity shortage the first attempt already recorded.
	for _, pod := range attempts {
		if at, ok := scheduledAt(pod); ok {
			sig.QueueSeconds = max(at.Sub(job.CreationTimestamp.Time).Seconds(), 0)
			sig.QueueMeasured = true
			sig.PlacedAt = at
			break
		}
	}
	// The tenant is metered to the first image push that succeeded
	// (imagePushedAt), so an attempt after it waited outside the metered time.
	for _, pod := range attempts {
		sig.RegistryWaitSeconds += registryWaitedSeconds(pod)
		if PushedImage(pod) {
			break
		}
	}
	// Every attempt but the last was superseded by a retry; classify why.
	for _, pod := range attempts[:len(attempts)-1] {
		sig.Retries = append(sig.Retries, retryReason(pod))
	}
	last := attempts[len(attempts)-1]
	sig.PushSeconds, sig.PushFailed = pushSignal(last)
	sig.CachePhases = cachePhaseSignals(last)
	sig.AfterImagePending = phaseRunning(last, buildkitPhase) || phaseRunning(last, cacheSavePhase)
	// A buildkit phase beside the push reports its export once its solves
	// after the image are done too, so a Job marked pending meters it then,
	// and only then (PendingAfterImage).
	if !sig.AfterImagePending || !buildkitBeside(last) {
		sig.readReports(last, job.Name)
	}
	return sig
}

// readReports adds what pod's buildkit phase reported once it succeeded: its
// export's parts and job's stretch before the command.
func (sig *Signals) readReports(pod *corev1.Pod, job string) {
	sig.Export = append(sig.Export, exportSignals(pod)...)
	if report := prepareSignals(pod, job); report != nil {
		sig.Prepare = append(sig.Prepare, *report)
	}
}

// pushSignal is the push phase's own seconds on pod and whether it failed
// (Signals.PushSeconds).
func pushSignal(pod *corev1.Pod) (seconds float64, failed bool) {
	for _, cs := range containerStatuses(pod) {
		t := cs.State.Terminated
		if cs.Name != pushContainer || t == nil || t.ExitCode == exitImageNotBuilt {
			continue
		}
		seconds = max(t.FinishedAt.Sub(t.StartedAt.Time).Seconds(), 0)
		if waited, ok := waitedSeconds(t.Message); ok {
			seconds = max(seconds-waited, 0)
		} else if buildkitBeside(pod) {
			seconds = 0
		}
		return seconds, t.ExitCode != 0
	}
	return 0, false
}

// exportSignals reads the export's parts off pod's buildkit phase once it has
// succeeded: "export <part> <seconds>" lines (nativeExportReport), each part
// at most once and in exportParts order. A line outside the closed set, or
// with seconds that are not a finite non-negative number, is dropped.
func exportSignals(pod *corev1.Pod) []ExportPart {
	message, ok := buildkitReport(pod)
	if !ok {
		return nil
	}
	return reportedParts(message, "export", exportParts)
}

// prepareSignals reads the stretch before the command off pod's buildkit
// phase once it has succeeded: "prepare <part> <seconds>" lines, a
// "snapshotter <name>" line (nativeLogDisplay) and, on a build given the ready
// copy, "ready yes" or "ready no" (nativeReadySeed), read as exportSignals
// reads the export's. A phase that reported no part gives nil.
func prepareSignals(pod *corev1.Pod, job string) *PrepareReport {
	message, ok := buildkitReport(pod)
	if !ok {
		return nil
	}
	parts := reportedParts(message, "prepare", PrepareParts)
	if len(parts) == 0 {
		return nil
	}
	report := &PrepareReport{Job: job, Snapshotter: SnapshotterUnknown, Parts: parts}
	named := false
	for line := range strings.SplitSeq(message, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		switch {
		case f[0] == "snapshotter" && !named:
			named = true
			report.Snapshotter = SnapshotterOther
			if slices.Contains(knownSnapshotters, f[1]) {
				report.Snapshotter = f[1]
			}
		case f[0] == "ready":
			report.Ready = f[1] == "yes"
		}
	}
	return report
}

// buildkitReport is the termination message of pod's buildkit phase once it
// has succeeded, where nativeExportReport leaves the phase's report.
func buildkitReport(pod *corev1.Pod) (string, bool) {
	for _, cs := range containerStatuses(pod) {
		if term := cs.State.Terminated; cs.Name == buildkitPhase && term != nil && term.ExitCode == 0 {
			return term.Message, true
		}
	}
	return "", false
}

// reportedParts reads message's "<kind> <part> <seconds>" lines: each part of
// the closed set parts at most once, in that order. A line outside the set,
// or with seconds that are not a finite non-negative number, is dropped.
func reportedParts(message, kind string, parts []string) []ExportPart {
	seen := map[string]float64{}
	for line := range strings.SplitSeq(message, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != kind || !slices.Contains(parts, f[1]) {
			continue
		}
		secs, err := strconv.ParseFloat(f[2], 64)
		if _, dup := seen[f[1]]; dup || err != nil || secs < 0 || math.IsNaN(secs) || math.IsInf(secs, 0) {
			continue
		}
		seen[f[1]] = secs
	}
	var out []ExportPart
	for _, part := range parts {
		if secs, ok := seen[part]; ok {
			out = append(out, ExportPart{Part: part, Seconds: secs})
		}
	}
	return out
}

// attemptsInOrder is a Job's pods in its retry order, oldest first. Sorted by
// creation, tie-broken by name: two pods created inside the same second must
// still order stably, or "the last attempt" (whose push phase is metered)
// would flip between reads.
func attemptsInOrder(pods []corev1.Pod) []*corev1.Pod {
	attempts := make([]*corev1.Pod, 0, len(pods))
	for i := range pods {
		attempts = append(attempts, &pods[i])
	}
	sort.Slice(attempts, func(a, b int) bool {
		return newerFirst(attempts[b].CreationTimestamp, attempts[b].Name,
			attempts[a].CreationTimestamp, attempts[a].Name)
	})
	return attempts
}

// phaseRunning reports whether pod's named main container is still to end:
// the pod has it, is not over, and has not seen it terminate.
func phaseRunning(pod *corev1.Pod, name string) bool {
	if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed ||
		!slices.ContainsFunc(pod.Spec.Containers, func(c corev1.Container) bool { return c.Name == name }) {
		return false
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name == name {
			return cs.State.Terminated == nil
		}
	}
	return true
}

// cacheOutcomes is the closed outcome set each phase may report on each kind.
// A message outside it, which only a phase that is not ours could write, is
// dropped rather than minted as a label.
var cacheOutcomes = map[string]map[string][]string{
	cacheRestorePhase: {
		CacheKindLayer: {CacheHit, CacheMiss, CacheIncomplete, CacheError},
		CacheKindXDG:   {CacheHit, CacheMiss, CacheSkipped, CacheError},
	},
	cachePurgePhase: {
		CacheKindLayer: {CachePurged, CacheError},
		CacheKindXDG:   {CachePurged, CacheError},
	},
	cacheSavePhase: {
		CacheKindLayer: {CacheSaved, CacheSkipped, CacheError},
		CacheKindXDG:   {CacheSaved, CacheSkipped, CacheError},
	},
}

// cachePhaseSignals reads each terminated cache phase's termination message
// on pod: one line per kind, the layer cache's "<outcome> [bytes]" and a
// native build's "xdg <outcome> <bytes> <seconds>" (xdgCacheOutcome), at most
// one of each.
func cachePhaseSignals(pod *corev1.Pod) []CachePhaseSignal {
	var out []CachePhaseSignal
	for _, cs := range containerStatuses(pod) {
		allowed, isCache := cacheOutcomes[cs.Name]
		term := cs.State.Terminated
		if !isCache || term == nil {
			continue
		}
		seen := map[string]bool{}
		for line := range strings.SplitSeq(term.Message, "\n") {
			signal, ok := cacheLineSignal(strings.Fields(line), allowed)
			if !ok || seen[signal.Kind] {
				continue
			}
			seen[signal.Kind] = true
			signal.Phase = cs.Name
			if signal.Kind == CacheKindLayer {
				waited, _ := waitedSeconds(term.Message)
				signal.Seconds = max(term.FinishedAt.Sub(term.StartedAt.Time).Seconds()-waited, 0)
			}
			out = append(out, signal)
		}
	}
	return out
}

// cacheLineSignal reads one outcome line against the outcomes allowed for its
// kind; ok is false for anything else.
func cacheLineSignal(fields []string, allowed map[string][]string) (signal CachePhaseSignal, ok bool) {
	signal.Kind = CacheKindLayer
	if len(fields) > 0 && fields[0] == CacheKindXDG {
		if len(fields) != 4 {
			return signal, false
		}
		signal.Kind, fields = CacheKindXDG, fields[1:]
		secs, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || secs < 0 {
			return signal, false
		}
		signal.Seconds, fields = float64(secs), fields[:2]
	}
	if len(fields) == 0 || len(fields) > 2 || !slices.Contains(allowed[signal.Kind], fields[0]) {
		return signal, false
	}
	signal.Outcome = fields[0]
	if len(fields) == 2 {
		if n, err := strconv.ParseInt(fields[1], 10, 64); err == nil && n >= 0 {
			signal.Bytes = n
		}
	}
	return signal, true
}

// scheduledAt is when the scheduler bound pod to a node. The PodScheduled
// condition's transition — not the pod's start time — is the exact end of the
// capacity wait: the build's own work begins only once a kubelet owns the pod.
func scheduledAt(pod *corev1.Pod) (metav1.Time, bool) {
	for i := range pod.Status.Conditions {
		cond := &pod.Status.Conditions[i]
		if cond.Type == corev1.PodScheduled && cond.Status == corev1.ConditionTrue {
			return cond.LastTransitionTime, true
		}
	}
	return metav1.Time{}, false
}

// retryReason classifies one spent attempt into the closed label set above.
// Order matters: DisruptionTarget is checked first because an evicted pod's
// containers also report an exit code, and the disruption is the cause.
func retryReason(pod *corev1.Pod) string {
	for i := range pod.Status.Conditions {
		cond := &pod.Status.Conditions[i]
		if cond.Type == corev1.DisruptionTarget && cond.Status == corev1.ConditionTrue {
			return RetryDisruption
		}
	}
	// First failing phase wins: the build's init phases run strictly serially,
	// so the earliest non-zero exit is the one that ended the attempt — anything
	// after it is a consequence. The phases that run beside each other (BuildKit,
	// the push and cache-save, w22/m1174) are told apart by decidesAttempt, which
	// leaves at most one of them.
	for _, cs := range containerStatuses(pod) {
		term := cs.State.Terminated
		if !decidesAttempt(pod, cs) {
			continue
		}
		switch {
		case term.Reason == "OOMKilled":
			return RetryOOM
		case term.ExitCode == ExitTransient:
			return RetryTransient
		case term.ExitCode == ExitTenantError:
			return RetryTenant
		}
		return RetryUnclassified
	}
	return RetryUnclassified
}

// containerStatuses is a pod's phase statuses in execution order: initContainers
// (clone, native prepare, and BuildKit and the push when signing is enabled)
// then main containers. Both slices always, because tenant-image signing MOVES
// BuildKit and the push between them — a slice-specific lookup would silently
// stop metering the push the moment signing is turned on.
func containerStatuses(pod *corev1.Pod) []corev1.ContainerStatus {
	all := make([]corev1.ContainerStatus, 0, len(pod.Status.InitContainerStatuses)+len(pod.Status.ContainerStatuses))
	all = append(all, pod.Status.InitContainerStatuses...)
	return append(all, pod.Status.ContainerStatuses...)
}

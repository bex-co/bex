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
	"fmt"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildFaultView is everything a terminal build failure projects outward: the
// metrics series, the App condition reason, and the sentence the tenant reads.
//
// One table rather than three switches, because the three must agree. A build
// metered as infra_failed while its condition says the tenant's code broke is
// worse than either message alone, and keeping the mapping in one place makes
// that agreement structural instead of something a test has to police.
type buildFaultView struct {
	outcome string
	reason  string
	message string
}

var buildFaultViews = map[build.Fault]buildFaultView{
	build.FaultTenant: {
		outcome: buildOutcomeUserFailed,
		reason:  appv1alpha1.ReasonBuildFailedUserError,
		message: appv1alpha1.BuildFailedMessage,
	},
	build.FaultInfra: {
		outcome: buildOutcomeInfraFailed,
		reason:  appv1alpha1.ReasonBuildFailedInfrastructure,
		message: appv1alpha1.BuildInfrastructureFailureMessage,
	},
	build.FaultTimeout: {
		outcome: buildOutcomeTimeout,
		reason:  appv1alpha1.ReasonBuildFailed,
		message: appv1alpha1.BuildTimeLimitMessage,
	},
}

// unclassifiedBuildFailure is the fallback for a build whose class could not be
// determined — a kpack build, or a failure reason the operator does not model.
// It is deliberately neither user nor infra: filing an unknown under either
// would corrupt the infrastructure-success SLO in one direction.
var unclassifiedBuildFailure = buildFaultView{
	outcome: buildOutcomeFailed,
	reason:  appv1alpha1.ReasonBuildFailed,
	message: appv1alpha1.BuildFailedMessage,
}

func viewForBuildFault(f build.Fault) buildFaultView {
	if v, ok := buildFaultViews[f]; ok {
		return v
	}
	return unclassifiedBuildFailure
}

// buildFailureMessage composes the sentence a tenant reads for a terminal
// build failure (w6/m123). House style is the runtime crash-loop message (the
// CrashLoopBackOff branch in app_controller.go): name the symptom, say where
// to look, add the one hint that usually explains it — never internals. The
// raw Kubernetes Job text (build namespace, Job/pod names, exit codes,
// PodFailurePolicy rule indices) stays in the operator log; it must not enter
// the string this returns.
func buildFailureMessage(v buildFaultView, obs build.Observation) string {
	if obs.OOMKilled {
		// Render's own sentence and its limit (w33/m590): the step's tail
		// stops wherever the kernel's kill cut it off, and names nothing.
		return appv1alpha1.BuildOutOfMemoryReason(obs.MemoryLimit)
	}
	switch obs.Fault {
	case build.FaultInfra:
		if obs.MemoryPressureEvicted {
			return obs.Message
		}
		if obs.PlatformFetch != nil {
			return platformFetchMessage(*obs.PlatformFetch)
		}
		// A tenant cannot act on an infrastructure tail (it names registry
		// endpoints and platform components), so this class carries guidance
		// instead of output — with or without a captured tail.
		return v.message + " — this was not caused by a change in your code; trigger a new deploy to retry, and contact support if it keeps happening"
	case build.FaultTimeout:
		// A deadline reap kills the pods rather than letting one exit, so
		// there is never a failing container's tail to quote here.
		return fmt.Sprintf("%s (%d minutes) — reduce work done at build time, or enable the build cache so unchanged layers are reused",
			v.message, int(build.BuildTimeout.Minutes()))
	}
	// FaultTenant and the unclassified fallback: quote the failing step's own
	// output when the capture survived, otherwise point at the build logs.
	// bex-api reads this wording back to close the build's log as Render's
	// does (appv1alpha1.IsBuildFailed, w8/393).
	return appv1alpha1.FormatBuildFailed(obs.FailedStep, obs.Tail)
}

// platformFetchMessage names a toolchain bex supplies that failed to arrive
// (w8/m148): a tenant reading "digest mismatch sha256:…" blames their own
// build, and the remedy is a retry, not a code change.
func platformFetchMessage(f build.PlatformFetch) string {
	if f.RateLimited() {
		// Another deploy now would be refused too, and spend more of the limit.
		return fmt.Sprintf("Docker Hub limits how many images bex may download, and bex could not get its %s (HTTP %s from %s) in the %d minutes a build waits; "+
			"this is a platform problem, not a problem with your code — wait an hour before you deploy again, and contact support if it keeps happening",
			f.Tool, f.Status, f.Host, int(build.RegistryWaitBound.Minutes()))
	}
	var how string
	switch {
	case f.Status != "" && f.Host != "":
		how = " (HTTP " + f.Status + " from " + f.Host + ")"
	case f.Status != "":
		how = " (HTTP " + f.Status + ")"
	case f.ChecksumMismatch && f.Host != "":
		how = " (" + f.Host + " served a file that did not match its pinned checksum)"
	case f.ChecksumMismatch:
		how = " (the download did not match its pinned checksum)"
	case f.Host != "":
		how = " (from " + f.Host + ")"
	}
	return "bex could not download its " + f.Tool + how + "; this is a platform problem, not a problem with your code — trigger a new deploy to retry, and contact support if it keeps happening"
}

// stampBuildRun records a terminal build's execution window on the App status:
// a failed build Job's (w6/m123) or a direct static publish's clone step
// (w32/034), called just before r.fail so it rides the same status update as
// the Build condition, and a succeeded build's, ending at its image push
// (w33/m569), written with the artifact it built. Either pair can never be
// observed apart. A window the Job never reported writes nothing: bex-api
// treats an absent window as "start unknown" and leaves the deploy row's
// started_at honestly null rather than fabricating one at observation time.
// Every stamp replaces the last, so a newer build clears what
// stampBuildFailure recorded of an older one.
func stampBuildRun(app *appv1alpha1.App, start, finish time.Time) {
	if start.IsZero() || finish.IsZero() {
		return
	}
	// A release the direct publish handed over began its build with that
	// publish's clone (w6/m786).
	if h := app.Status.InstallHandover; installHandedOver(app) && h.CloneStartedAt != nil && h.CloneStartedAt.Time.Before(start) {
		start = h.CloneStartedAt.Time
	}
	app.Status.BuildRun = &appv1alpha1.BuildRunStatus{
		Generation: releaseGeneration(app),
		StartedAt:  stepTime(start),
		FinishedAt: stepTime(finish),
	}
}

// stampBuildFailure records on status.buildRun how the failed build ended,
// after stampBuildRun and in the same status update: that it ran out of its
// memory limit (w33/m590) and its exit status (w6/396), for bex-api's
// build_ended and deploy_ended reason.failure.oomKilled and nonZeroExit. A
// build whose window the Job never reported still records them, under its
// release generation alone.
func stampBuildFailure(app *appv1alpha1.App, obs build.Observation) {
	if !obs.OOMKilled && obs.ExitCode == nil {
		return
	}
	if run := app.Status.BuildRun; run == nil || run.Generation != releaseGeneration(app) {
		app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: releaseGeneration(app)}
	}
	run := app.Status.BuildRun
	run.ExitCode = obs.ExitCode
	if obs.OOMKilled {
		run.OOMKilled, run.MemoryLimit = true, obs.MemoryLimit
	}
}

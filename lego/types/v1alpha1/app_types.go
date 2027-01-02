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

package v1alpha1

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Pending environment projection annotations let bex-api stage the first
// service-local Secret without changing App.spec (and therefore without
// rolling the current pods). The operator consumes these names on the next
// release, while reconciliation of the current release retains its sources.
const (
	PendingEnvSecretAnnotation   = "app.bex.co/pending-env-secret"
	PendingFilesSecretAnnotation = "app.bex.co/pending-files-secret"
)

// CachePurgedAtAnnotation records the last manual edge-cache purge (Render's
// POST /services/{id}/cache/purge; w5/m151). The operator copies it onto each
// live pod, whose edge-cache proxy empties its cache when the value changes, so
// a purge restarts no instance, as on Render's CDN (w3/m486). A pod template
// stored before w3/m486 carries it instead, and such pods still roll.
const CachePurgedAtAnnotation = "app.bex.co/cache-purged-at"

// AnnotationLastActive records when the App last served (or received) traffic.
// The activator stamps it on wake; the operator advances it while the App is
// awake. A free web app auto-hibernates once the window passes after this
// stamp with no newer traffic. It lives here so the stamp and the read can
// never drift apart.
const AnnotationLastActive = "app.bex.co/last-active"

// AnnotationWakeStarted records when a sleeping web service last began to
// start (w8/216). The activator stamps it on the request that wakes the
// service, and the operator when it starts a parked Free one itself, for a
// deploy or a resume (w34-routine/657). Whatever phase that leaves, the
// activator reads from it that the service is starting, not failing.
const AnnotationWakeStarted = "app.bex.co/wake-started"

// CacheProfile values (AppSpec.CacheProfile).
const (
	CacheProfileNone   = "no-cache"
	CacheProfileStatic = "origin-controlled"
	CacheProfileAll    = "origin-controlled-all"
)

// EdgeCacheContainer names the edge-cache sidecar the operator adds to the
// pods of an App that ServesEdgeCache. Its CPU and memory are the platform's:
// Render's cache runs on its CDN, outside the instance, so a service's usage,
// limits and autoscaling leave the sidecar out (w3/m487).
const EdgeCacheContainer = "edge-cache"

// EdgeCaching reports whether the App caches at the edge: a web service with
// a caching profile.
func (s AppSpec) EdgeCaching() bool {
	return (s.Type == "" || s.Type == TypeWebService) &&
		(s.CacheProfile == CacheProfileStatic || s.CacheProfile == CacheProfileAll)
}

// ServesEdgeCache reports whether the App's edge cache actually runs: a
// caching profile (EdgeCaching) on a paid web service. A free web service
// never caches, as Render offers no edge caching on free web services; an
// empty tier is the free tier. The port mode does not matter: on an
// image-port service the sidecar fronts the image network's primary.
func (s AppSpec) ServesEdgeCache() bool {
	return s.EdgeCaching() && s.Tier != "" && s.Tier != "free"
}

// RunningTier is the compute plan the App's instances run: Status.ServedTier,
// or spec.tier before the operator has rolled a template for it. The two
// differ while a plan saved through Render's Update Service waits for its
// deploy (w6/m609).
func (a *App) RunningTier() string {
	if a.Status.ServedTier != "" {
		return a.Status.ServedTier
	}
	return a.Spec.Tier
}

// RunsEdgeCache is ServesEdgeCache on the plan the App's instances run
// (RunningTier): a saved plan starts or stops the cache with the deploy that
// applies it, so a Free service with a paid plan saved gets no cache before
// it runs that plan. The operator starts the sidecar on exactly this (plus
// knowing its own image), and bex-api reads it on both sides of a profile
// save, so edge_cache_enabled / edge_cache_disabled never name a cache the
// operator does not run (w9/m345).
func (a *App) RunsEdgeCache() bool {
	spec := a.Spec
	spec.Tier = a.RunningTier()
	return spec.ServesEdgeCache()
}

// AnnotationSavedConfigRevision is an opaque notification for an effective
// service-local Save-only write. It contains no configuration or value digest,
// changes no release identity, and wakes only configuration-status comparison.
const AnnotationSavedConfigRevision = "app.bex.co/saved-config-revision"

// AnnotationReleaseGeneration pins a backend-opened deploy to the App
// generation whose release work it represents. Metadata-only and operational
// spec changes may arrive before the operator first observes that deploy; the
// annotation keeps its build, pre-deploy Job, revision, and history row on one
// stable identity.
const AnnotationReleaseGeneration = "app.bex.co/release-generation"

// LabelOverlappingDeployPolicy carries the App's workspace Overlapping Deploy
// Policy (w4/653), projected by bex-api: OverlappingDeployPolicyOverride, or
// absent for Render's default Wait. Under Override the operator never holds a
// release in flight: the newest release replaces it at once, as Render's
// "Immediately cancel the in-progress deploy and start the new one" does.
const LabelOverlappingDeployPolicy = "app.bex.co/overlapping-deploy-policy"

// OverlappingDeployPolicyOverride is LabelOverlappingDeployPolicy's one value.
const OverlappingDeployPolicyOverride = "override"

// LabelKeptBuilds carries how many of the App's most recent builds its
// workspace plan keeps for rollback besides the live one, as a decimal count
// (w7/m429; Render's "Instant rollbacks" row: 5 on Hobby, 15 on Pro, 30 on
// Scale and Enterprise, each "+ current live build" on its rollbacks page,
// w41/m5). bex-api projects it from the workspace plan, and absent when the
// plan is unknown. The operator's registry retention keeps that many of the
// repository's newest live- builds plus the serving one in place of its
// default, and as many of a static site's publications (w34-routine/654);
// anything that is not a positive count is read as absent.
const LabelKeptBuilds = "app.bex.co/kept-builds"

// AnnotationPendingSourceGeneration marks a generation whose release-relevant
// change is saved but not deployed: Update Source (repo/branch/image), a
// rolling write on a suspended service, and every Render-shaped Update
// Service setting (PATCH /v1/services/{id}, w8/m135). The operator keeps the
// active release serving, rendered from the settings it was adopted with,
// until a later deploy verb stamps AnnotationReleaseGeneration at this or a
// newer generation. This is Render's contract: configuration is saved now;
// the next deploy consumes it.
const AnnotationPendingSourceGeneration = "app.bex.co/pending-source-generation"

// AnnotationPendingGroupLinks holds env-group links and unlinks an
// Auto-Deploy-off service has been asked for but not yet shipped: JSON the
// backend's rollout package reads and folds into spec.envFromSecrets and
// spec.filesFromSecrets when the owner's next release is minted. It is
// metadata only, so staging a link moves no release identity and the operator
// keeps the running release serving until then (w4/m239).
const AnnotationPendingGroupLinks = "app.bex.co/pending-env-group-links"

// AnnotationCanceledReleaseGeneration records a release that was ended before
// it served — by a user Cancel, or by a suspend that interrupted its rollout —
// for repo- and image-backed sources alike. The operator keeps (or restores)
// the previous healthy release and must neither recreate this generation's
// build artifacts nor roll it; a later deploy carries a newer
// AnnotationReleaseGeneration and supersedes this marker.
const AnnotationCanceledReleaseGeneration = "app.bex.co/canceled-release-generation"

// AnnotationSuspendCanceledReleaseGeneration repeats the release
// AnnotationCanceledReleaseGeneration names when the suspend verb stamped that
// cancel, so the deploys it ended still say so once the service is resumed. A
// later cancel moves the stamp past it, and it then names nothing.
const AnnotationSuspendCanceledReleaseGeneration = "app.bex.co/suspend-canceled-release-generation"

// AnnotationSurvivingReleaseGeneration names the older release a cancel left
// running (w8/m117). The release AnnotationCanceledReleaseGeneration names was
// only waiting in the latest-pending slot behind it (ADR060 §D1a), so the
// cancel ends that deploy alone: the operator carries this release through its
// build and rollout and settles the cancel once it has served. With another
// deploy requested meanwhile, that one waits behind this release instead. Every
// later cancel restates the name, and this release's own puts NoSurvivingRelease
// in its place.
const AnnotationSurvivingReleaseGeneration = "app.bex.co/surviving-release-generation"

// NoSurvivingRelease is AnnotationSurvivingReleaseGeneration's value once the
// release in flight was canceled as well as the newer one
// AnnotationCanceledReleaseGeneration names (w8-routine/640). That stamp holds
// one generation and never moves back, and the absence of a name does not say
// it: bex-api used to leave none when another deploy was requested while the
// cancel was on its way, and there the release in flight goes on. It is not a
// generation, so a reader that does not know it reads no name.
const NoSurvivingRelease = "none"

// ReleaseCanceled reports that a cancel the App carries ended release
// generation: it is the one AnnotationCanceledReleaseGeneration names, or an
// older one that did not survive it (NoSurvivingRelease). An older release that
// served is not: it was live.
func (a *App) ReleaseCanceled(generation int64) bool {
	canceled, ok := GenerationAnnotation(a, AnnotationCanceledReleaseGeneration)
	if !ok || generation <= 0 || generation > canceled {
		return false
	}
	served, _ := RevisionGeneration(a.Status.ActiveRevision)
	return generation == canceled || (generation > served && a.Annotations[AnnotationSurvivingReleaseGeneration] == NoSurvivingRelease)
}

// AnnotationClearCacheReleaseGeneration records a repo-backed release that must
// rebuild without importing the App's prior registry build cache (Render's
// clearCache=clear / "Clear build cache & deploy"). The value is the release
// generation the reset is bound to — never a sticky App-wide boolean. The
// operator skips cache restore/import for that generation only, still exports a
// fresh cache, and a later deploy without clear supersedes the marker (w7/m88).
const AnnotationClearCacheReleaseGeneration = "app.bex.co/clear-cache-release-generation"

// AnnotationResumeReleaseGeneration names the release a user's Resume opened
// (w5/m773). As on Render, "most services come back through a new deploy …
// Such a service is not serving again until that deploy is live", so the App
// stays suspended (spec.suspended) while that release builds and rolls out:
// the operator builds it and rolls it despite the suspension, its public host
// keeps the suspended answer, and bex-api lifts the suspension once the
// release's deploy is live. A deploy that fails or is canceled drops the
// marker and leaves the service suspended, so Resume is what retries.
const AnnotationResumeReleaseGeneration = "app.bex.co/resume-release-generation"

// AnnotationAutoDeployDisabledReason records why bex turned spec.autoDeploy
// off for the person: "rollback" (a dashboard rollback) or "manual_deploy" (a
// dashboard deploy of a specific commit, or a deploy hook's ref), Render's
// Service.autoDeployDisabledReason (w4/m992). It is read only while
// spec.autoDeploy is false, and every write that sets auto-deploy by hand
// drops it, so a person's own switch-off reads as no reason.
const AnnotationAutoDeployDisabledReason = "app.bex.co/auto-deploy-disabled-reason"

// AnnotationResumeLifts lists, comma-separated, the platform's marks (a crash
// loop's, a billing cause's) the Resume that opened
// AnnotationResumeReleaseGeneration lifts (w37/m977). They stay on the App
// while that release rolls, as the owner's does, and bex-api lifts them with
// the suspension once its deploy is live; a deploy that fails or is canceled
// leaves them in place.
const AnnotationResumeLifts = "app.bex.co/resume-lifts"

// ResumeLifts is the marks AnnotationResumeLifts lists.
func (a *App) ResumeLifts() []string {
	if a == nil || a.Annotations[AnnotationResumeLifts] == "" {
		return nil
	}
	return strings.Split(a.Annotations[AnnotationResumeLifts], ",")
}

// EndResume drops a Resume's marks (AnnotationResumeReleaseGeneration,
// AnnotationResumeLifts), which ends its rollout: the operator parks the App
// again and bex-api cancels the release's deploy.
func (a *App) EndResume() {
	delete(a.Annotations, AnnotationResumeReleaseGeneration)
	delete(a.Annotations, AnnotationResumeLifts)
}

// ResumeRolling reports a suspended App whose current release is the one its
// Resume opened (AnnotationResumeReleaseGeneration), not yet canceled: the
// release builds and rolls out while the App still reads suspended.
func (a *App) ResumeRolling() bool {
	_, ok := a.ResumeRollingRelease()
	return ok
}

// ResumeRollingRelease is the release a ResumeRolling App rolls, and whether
// it is one.
func (a *App) ResumeRollingRelease() (int64, bool) {
	if a == nil || !a.Spec.Suspended {
		return 0, false
	}
	resume, ok := GenerationAnnotation(a, AnnotationResumeReleaseGeneration)
	if !ok {
		return 0, false
	}
	release, _ := GenerationAnnotation(a, AnnotationReleaseGeneration)
	canceled, _ := GenerationAnnotation(a, AnnotationCanceledReleaseGeneration)
	if resume != release || canceled == resume {
		return 0, false
	}
	return resume, true
}

// AnnotationWaitForServices records the comma-separated App CR names of
// same-sync Blueprint services this App references through fromService
// (w6/189). Before dispatching a release's build or workload, the operator
// waits until every listed App in the same namespace has served its first
// release (or stopped trying: failed, canceled, suspended, or deleted).
// Cycles are excluded when the Blueprint sync writes the list.
const AnnotationWaitForServices = "app.bex.co/wait-for-services"

// LabelProtectedFromTenantMount marks an operational Secret (a clone token, a
// registry credential, a backup writer, …) that a tenant workload must never
// mount by name. Kubelet secret projection needs no pod-side API token, so pod
// hardening alone does not stop a tenant App CR naming such a Secret in
// envFrom/volume/env — the operator's App reconcile rejects every reference to
// a Secret carrying this label. It lives in the shared types module (not the
// operator's execution package) because BOTH sides stamp it: the operator on
// the Secrets it mints, bex-api on the operational Secrets it writes (clone
// tokens, external-registry pull credentials). Same lineage as codex F1;
// annotation + coverage extended in round-11 #1.
const (
	LabelProtectedFromTenantMount = "app.bex.co/protected-from-tenant-mount"
	ProtectedFromTenantMount      = "true"
)

// PlatformOnlySecret reports whether only the platform may read a Secret, so
// that neither a service, its build nor its one-off jobs are given it. Every
// reader that resolves a Secret by a name in an App asks this one function.
//
// Beside the Secrets bex labels, it knows by what they are the private keys
// that cert-manager and CloudNativePG write and bex does not label. A
// certificate's is kubernetes.io/tls; two are Opaque and known by their owner:
// the CA of a CloudNativePG Cluster, and the next key of a cert-manager
// Certificate while it is issued. A database's connection Secrets are none of
// these: "<id>-app" is kubernetes.io/basic-auth, whoever wrote it, and the
// others are Opaque and owned by the Database.
//
// secretType is the Secret's type: this module does not import k8s.io/api.
func PlatformOnlySecret(secret metav1.Object, secretType string) bool {
	switch {
	case secret.GetLabels()[LabelProtectedFromTenantMount] == ProtectedFromTenantMount:
		return true
	case secretType == "kubernetes.io/tls":
		return true
	case secretType == "Opaque":
		return slices.ContainsFunc(secret.GetOwnerReferences(), func(owner metav1.OwnerReference) bool {
			group, _, _ := strings.Cut(owner.APIVersion, "/")
			return group == "postgresql.cnpg.io" && owner.Kind == "Cluster" ||
				group == "cert-manager.io" && owner.Kind == "Certificate"
		})
	default:
		return false
	}
}

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// ConditionPublicRouting is the App status condition reporting whether a service
// that asked to be publicly reachable actually has a host to be reached at
// (w7/m79). It is deliberately separate from Ready: a service with no public
// address can be perfectly healthy, so folding the two together would either
// mark healthy services unhealthy or bury the routing state inside a signal
// nobody reads that way.
//
// It lives on the CRD contract because both sides need it and must not drift —
// the operator writes it (it alone knows the base domain actually in effect),
// and bex-api reads it to explain a null url. Reasons:
//
//   - Routed        (True)  — serving at the listed hosts
//   - NoPublicHost  (False) — exposed, but no platform subdomain and no custom
//     domain, so nothing will ever route to it
//
// Absent for a service that carries no public URL by nature (worker, cron job,
// private service) or whose owner switched its own platform subdomain off.
const ConditionPublicRouting = "PublicRouting"

// ConditionReady is the status condition every bex resource (App, Database,
// KeyValue) reports its convergence on: True once the reconciler has the
// resource at its desired state, False with a reason/message while it is
// building, rolling out, suspended, or failed. It lives on the CRD contract
// because both sides key on it — the operator writes it, and the control plane
// maps its reasons onto deploy/service state (see the reconcilers' shared
// reason vocabulary).
const ConditionReady = "Ready"

// ConditionDiskReady is the status condition tracking the attached persistent
// disk's convergence (docs/ADR082-persistent-disks.md D4). True once the PVC is
// bound at the requested size; False while it is being created or expanded, and
// on the two blocked states an owner can act on — a namespace storage quota
// with no headroom (reason StorageBlockedByQuota) and a StorageClass that
// cannot expand (reason StorageClassNotExpandable). Absent when spec.disk is
// unset. A grow whose filesystem has not caught up yet reports reason
// DiskResizePending while the volume and then the node grow it online, within
// seconds; only a node that reports it could not leaves the last step to the
// next restart.
const ConditionDiskReady = "DiskReady"

// ConditionAutoscalingMetricsAvailable reports an autoscaled service whose
// utilization read keeps failing (w4/m364). The autoscaler holds the instance
// count when it cannot read pod metrics, and before this condition that hold
// was silent: production ran every autoscaled service at a fixed count for
// months because the operator was not allowed to read metrics.k8s.io.
//
// Present only as False with reason AutoscalingMetricsUnavailableReason while
// reads fail, and removed on the first good read, when autoscaling is turned
// off and while the service is suspended. Its message is tenant-safe: the raw
// read error goes to the operator log, never into the App. It lives on the CRD
// contract because the operator writes it and bex-api reads it to report
// autoscaling as paused.
const ConditionAutoscalingMetricsAvailable = "AutoscalingMetricsAvailable"

// AutoscalingMetricsUnavailableReason is ConditionAutoscalingMetricsAvailable's
// only reason.
const AutoscalingMetricsUnavailableReason = "MetricsUnavailable"

// AnnotationAutoscaleReplicas persists the autoscaler's last decided replica
// count across reconciles and serves as the pre-rollout fallback when
// status.runningReplicas is not yet stamped (w4/m364, w10/m802).
const AnnotationAutoscaleReplicas = "app.bex.co/autoscale-replicas"

// AnnotationAutoscalingObserved is the newest superseded transition whose
// activity facts the control plane has stored.
const AnnotationAutoscalingObserved = "app.bex.co/autoscaling-observed"

// MaxPendingAutoscalingTransitions bounds the status kept while the control
// plane cannot consume activity records.
const MaxPendingAutoscalingTransitions = 64

// ConditionWALArchiving mirrors CNPG's ContinuousArchiving on a backup-enabled
// Database: True while WAL reaches the object store, False (with CNPG's reason
// and message) when archiving fails — which silently stops point-in-time
// recovery from advancing. The operator also sets False with reason
// WALArchiveStalled when segments wait with nothing archived for 15 minutes:
// an archive command that hangs instead of failing, which CNPG still reports
// as True (w5/175). A False that begins as an HA database changes its primary
// reaches this condition only if it lasts 90 seconds: CNPG refuses to archive
// from a new primary until it has recorded it (w6/516). Absent when backups are
// off or CNPG has not reported yet.
const ConditionWALArchiving = "WALArchiving"

// ConditionBuild is the durable record of a source build's terminal outcome,
// stamped with the RELEASE generation that was built (status.releaseGeneration)
// rather than metadata.generation (w6/m100). Present and False with a
// build-failure reason means "that release generation's build is settled and
// failed"; absent means no build failure has been recorded for any generation.
//
// It exists because Ready cannot carry this fact unambiguously (w6/m100):
//
//   - Ready is stamped with metadata.generation, which a SECOND deploy's spec
//     patch can already have bumped past the generation whose build is failing.
//     The operator's re-dispatch gate then reads the failure as belonging to the
//     newer, still-queued generation and halts before ever building it — the
//     deploy stranded at queued forever this condition exists to prevent.
//   - Ready is overwritten within milliseconds by the next release's
//     Building/Deploying reason, so it cannot still explain, on bex-api's next
//     30s resync, why the previous release's deploy row ended. This condition is
//     written only on a terminal build failure, so it survives that advance and
//     keeps the failed row closing build_failed (with its message) instead of
//     the canceled a bare generation comparison would infer.
//
// Both sides key on it, so it belongs on the CRD contract: the operator writes
// it in the same status update as Ready, and bex-api reads it to close the
// matching deploy row. It is written ONLY as False, only for a terminal build
// failure — a True Build condition is not part of this contract, and every
// reader guards on IsBuildFailureReason rather than assuming one.
//
// Bounded like status.preDeploy, and for the same reason: one slot, keyed by
// type, so a LATER generation's failure replaces an earlier one's. The earlier
// verdict is therefore readable for as long as the next build runs, which is
// minutes for a real build but can be seconds for one that fails on clone. A
// deploy row still open across two consecutive sub-resync build failures loses
// its own verdict and falls back to the superseded-row inference (canceled) —
// the same bound status.preDeploy has always carried, and still strictly better
// than the permanent strand this condition replaced.
const ConditionBuild = "Build"

// ConditionRollout is ConditionBuild's rollout sibling (w8/m44): the durable
// record of a rollout that failed over a release that had already served. Its
// Ready condition then describes the prior release that keeps serving
// (PriorReleaseServing, True), so without this record the failed deploy row
// kept no trace of why: bex-api waited out its health-gate timeout and closed
// with the generic "did not become healthy" line while the operator had
// already named an image pull, a crash loop, a failing health check or a quota.
//
// Written only as False, stamped with the RELEASE generation that failed to
// roll out, with the operator's diagnosis as Reason (ImagePullBackOff,
// CrashLoopBackOff, CreateContainerConfigError, CreateContainerError,
// HealthCheckFailing, RolloutBlockedByQuota, Unschedulable,
// ContainerCreating, or ProgressDeadlineExceeded when nothing was found)
// and its user-facing text as Message. Bounded to one slot like ConditionBuild.
//
// A static site's rollout is its publication (w4/m155): a publish that failed,
// over a served revision or on a first deploy, is recorded here with Reason
// PublishFailed. It is final: that release is never published again (w4/877).
//
// A first release that never served records its failed rollout here too
// (w1/m179), with the same Reason and Message as its Ready condition. The
// operator then stops that release at zero replicas instead of restarting it,
// until a newer release moves the release generation past the record.
const ConditionRollout = "Rollout"

// ConditionImageAvailable reports whether the registry still serves the image
// a running image-backed service runs (w4/m671). Render "periodically checks
// image availability for active services. If an image is unavailable, Render
// can notify you even if your running services are unaffected"
// (render.com/docs/deploying-an-image); a restart, a scale-up or a node
// replacement would pull it again and fail.
//
// The operator's app-image-check controller alone writes it, with
// status.imageCheck, from a manifest HEAD on status.image (see ADR004 § A
// running image service's image is checked):
//
//   - ImageAvailable    (True)  — the registry served the manifest
//   - ImageNotFound     (False) — it answered 404 twice in a row
//   - ImageCredentialRefused / ImageAccessRefused (False) — it answered 401 or
//     403 twice in a row, with or without the release's registry credential
//
// A rate limit, a server error or an unreachable registry never sets it. Its
// message is the cause in the deploy reason templates' words
// (image_not_found, image_credential_refused, image_access_refused, or the
// image_source_ forms of the last two for a build source's image). Absent
// until the served image's first conclusive check, and dropped with
// status.imageCheck when another image starts serving. bex-api records one
// image_pull_failed event, with no deploy, per False transition.
const ConditionImageAvailable = "ImageAvailable"

// ConditionImageAvailable's reasons.
const (
	ReasonImageAvailable         = "ImageAvailable"
	ReasonImageNotFound          = "ImageNotFound"
	ReasonImageCredentialRefused = "ImageCredentialRefused"
	ReasonImageAccessRefused     = "ImageAccessRefused"
)

// Build-failure condition reasons. These are part of the CR contract, not an
// operator-internal detail: the operator writes them onto the Ready condition
// and bex-api reads them to classify a deploy, so they live here where both
// modules can share one definition rather than two drifting string literals.
//
// The split (w7/m82, docs/ADR060 D2) tells a tenant whether the build failed on
// their input or on ours. ReasonBuildFailed is retained for builds whose class
// could not be determined — a kpack build, or any failure the classifier could
// not attribute — so an unclassifiable failure is never filed under either side.
const (
	ReasonPreDeployFailed           = "PreDeployFailed"
	ReasonBuildFailed               = "BuildFailed"
	ReasonBuildFailedUserError      = "BuildFailedUserError"
	ReasonBuildFailedInfrastructure = "BuildFailedInfrastructure"
	// ReasonBuildMinutesExhausted: the build never ran because the workspace
	// has used its plan's included pipeline minutes this month and cannot buy
	// more (AnnotationBuildMinutesExhausted).
	ReasonBuildMinutesExhausted = "BuildMinutesExhausted"
)

// IsBuildFailureReason reports whether a Ready-condition reason denotes a build
// failure of any class. Use this rather than comparing against ReasonBuildFailed
// alone, which silently misses the classified variants.
func IsBuildFailureReason(reason string) bool {
	switch reason {
	case ReasonBuildFailed, ReasonBuildFailedUserError, ReasonBuildFailedInfrastructure, ReasonBuildMinutesExhausted:
		return true
	}
	return false
}

// AnnotationRepoEmpty marks an App created from a Git repository that had no
// commits (Render's isGithubRepoEmpty, w4/m995): its create opened no deploy,
// and the operator starts no build, which could only fail at the clone, until
// a deploy trigger or the first push removes it.
const AnnotationRepoEmpty = "app.bex.co/repo-empty"

// RepoEmptyMessage is what the held App's Ready condition reads.
const RepoEmptyMessage = "The Git repository is empty. Make a commit to deploy."

// ReasonRepoEmpty is the Ready reason of an App held on an empty repository.
const ReasonRepoEmpty = "RepoEmpty"

// AnnotationAwaitingFirstDeploy marks an App whose create was refused after it
// wrote the service, as Render's is over a secret file with no name (w7/125):
// the service keeps its name and has no deploy, and the operator runs nothing
// for it, whatever its source, until a release is stamped
// (resourcemeta.StampRelease removes it).
const AnnotationAwaitingFirstDeploy = "app.bex.co/awaiting-first-deploy"

// AwaitingFirstDeployMessage is what the held App's Ready condition reads.
const AwaitingFirstDeployMessage = "The service has no deploy yet. Deploy it to start it."

// ReasonAwaitingFirstDeploy is the Ready reason of an App held by
// AnnotationAwaitingFirstDeploy.
const ReasonAwaitingFirstDeploy = "AwaitingFirstDeploy"

// AnnotationBuildMinutesExhausted marks an App whose workspace has used its
// plan's included pipeline minutes this month and cannot buy more: no payment
// method, or its pipeline spend limit is reached (w6/m308, w6/m309,
// docs/ADR030 §13). Its value is that UTC month ("2006-01").
// bex-api's sweeper writes and removes it; while it names the current month,
// the operator starts no build or pre-deploy run, as Render stops pipeline
// tasks for the rest of the month.
const AnnotationBuildMinutesExhausted = "app.bex.co/build-minutes-exhausted"

// BuildMinutesExhaustedMessage is what a deploy that could not build reads.
// "Build Minutes Exhausted" is Render's own name for the error.
const BuildMinutesExhaustedMessage = "Build Minutes Exhausted: this workspace has used its plan's included pipeline minutes for the month and cannot buy more. Add a payment method or raise the pipeline spend limit to keep building, or wait for next month's minutes."

// BuildMinutesMonth is t's UTC month as AnnotationBuildMinutesExhausted
// spells it, for the sweeper that writes the mark and the operator that reads it.
func BuildMinutesMonth(t time.Time) string { return t.UTC().Format("2006-01") }

// BuildMinutesExhaustedIn reports whether app's workspace is out of build
// minutes in now's UTC month.
func BuildMinutesExhaustedIn(app *App, now time.Time) bool {
	return app.Annotations[AnnotationBuildMinutesExhausted] == BuildMinutesMonth(now)
}

// Platform-suspension annotations stamped by bex-api alongside spec.suspended=true.
// Canonical definitions live here so the operator, activator and static server
// can distinguish a platform suspension (x-render-routing: suspend) from an
// owner suspension (x-render-routing: suspend-by-user) without drifting from
// bex-api's writers (w4/755).
const (
	// AnnotationFreeHoursSuspended marks an App suspended because its workspace
	// spent its monthly Free instance hours (w8/m139); value is "2006-01".
	AnnotationFreeHoursSuspended = "app.bex.co/free-hours-suspended"
	// AnnotationBandwidthSuspended marks an App suspended because its workspace
	// spent its monthly included bandwidth with no payment method (w6/m319);
	// value is "2006-01".
	AnnotationBandwidthSuspended = "app.bex.co/bandwidth-suspended"
	// AnnotationHighEgressSuspended marks a Free web service suspended because
	// it sent an uncommonly high volume of traffic to the public internet
	// (w5/m777, Render's "Free Tier High Egress"); value is RFC 3339.
	AnnotationHighEgressSuspended = "app.bex.co/high-egress-suspended"
	// AnnotationCrashLoopSuspended marks an App suspended because it stayed
	// crash-looping for a whole window (w2/m253); value is RFC 3339.
	AnnotationCrashLoopSuspended = "app.bex.co/crashloop-suspended"
	// AnnotationBillingEnforcement marks a resource suspended by overdue-invoice
	// dunning enforcement; value is "<workspace>:<transitionVersion>".
	AnnotationBillingEnforcement = "billing.bex.co/enforcement"
)

// AnnotationUserSuspended marks an App its owner suspended, Render's "user"
// suspender (w5/m776); its value is the RFC 3339 time the hold was recorded.
// A service's suspension is a set of holds, as Render's suspenders are: the
// owner's sits beside the platform's above, and each is added and lifted on
// its own, so the owner's survives the platform lifting its own. spec.suspended
// stays the one flag the operator reads, true while any hold is in place.
const AnnotationUserSuspended = "app.bex.co/user-suspended"

// platformSuspensionAnnotations are the platform's holds, in no order.
var platformSuspensionAnnotations = [...]string{
	AnnotationFreeHoursSuspended,
	AnnotationBandwidthSuspended,
	AnnotationHighEgressSuspended,
	AnnotationCrashLoopSuspended,
	AnnotationBillingEnforcement,
}

// HeldByAny reports whether any of the annotations keys is set on a.
func (a *App) HeldByAny(keys ...string) bool {
	return slices.ContainsFunc(keys, func(key string) bool { return a.Annotations[key] != "" })
}

func (a *App) platformHeld() bool { return a.HeldByAny(platformSuspensionAnnotations[:]...) }

// PlatformSuspended reports whether a is suspended by the platform (a spent
// monthly allowance, a Free web service's high egress, overdue billing
// enforcement, or a crash loop), whether or not its owner holds a suspension
// too.
func (a *App) PlatformSuspended() bool {
	return a != nil && a.Spec.Suspended && a.platformHeld()
}

// UserSuspended reports whether a's owner holds its suspension: the
// AnnotationUserSuspended mark, or a suspension no platform hold explains,
// which is how a suspension written before the mark existed reads (w5/m776),
// and how one whose Resume deploy is still rolling or failed reads.
func (a *App) UserSuspended() bool {
	if a == nil || !a.Spec.Suspended {
		return false
	}
	return a.Annotations[AnnotationUserSuspended] != "" || !a.platformHeld()
}

// SuspensionHeldWithout reports whether a stays suspended once the holds
// marked by lifted are lifted: its owner's hold (AnnotationUserSuspended in
// lifted lifts it) or a platform hold not in lifted remains.
func (a *App) SuspensionHeldWithout(lifted ...string) bool {
	if a == nil || !a.Spec.Suspended {
		return false
	}
	if a.UserSuspended() && !slices.Contains(lifted, AnnotationUserSuspended) {
		return true
	}
	for _, key := range platformSuspensionAnnotations {
		if a.Annotations[key] != "" && !slices.Contains(lifted, key) {
			return true
		}
	}
	return false
}

// HoldSuspension adds the hold annotation marks, with value, and suspends a.
// An owner's hold that only the absence of platform marks shows is written
// down first (at), so adding a platform hold on top does not erase it, and an
// owner's mark left on a running App is dropped, as it holds nothing. A hold
// placed while a Resume's release rolls ends that resume (EndResume), the
// owner's Suspend and a billing hold alike (w37/m977), so no resume build or
// instance runs while the service is held.
func (a *App) HoldSuspension(annotation, value string, at time.Time) {
	a.EndResume()
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	switch {
	case !a.Spec.Suspended:
		delete(a.Annotations, AnnotationUserSuspended)
	case annotation != AnnotationUserSuspended && a.UserSuspended() && a.Annotations[AnnotationUserSuspended] == "":
		a.Annotations[AnnotationUserSuspended] = at.UTC().Format(time.RFC3339)
	}
	a.Annotations[annotation] = value
	a.Spec.Suspended = true
}

// LiftSuspension lifts the holds marked by lifted and reports whether a stays
// suspended by another (SuspensionHeldWithout). Once none remains, a resumes
// and its owner's mark goes with the last hold.
func (a *App) LiftSuspension(lifted ...string) bool {
	held := a.SuspensionHeldWithout(lifted...)
	for _, key := range lifted {
		delete(a.Annotations, key)
	}
	if !held {
		delete(a.Annotations, AnnotationUserSuspended)
	}
	a.Spec.Suspended = held
	return held
}

// Build-progress condition reasons, the PhaseBuilding half of the same
// contract. The operator writes them, bex-api reads them to decide whether a
// deploy row is queued or building — which is the difference between "a
// BuildKit pod is compiling your code right now" and "nothing is running yet".
//
// They live here for the reason above: before w6/m95 each side spelled them as
// its own string literal, and the DEFAULT on the reading side was "building" —
// so every reason the operator invented for a pre-dispatch wait (today
// RegistryCredsPending, while zot has not yet accepted a fresh App's push
// credential and no build Job exists at all) silently reported the deploy as
// build_in_progress with no build behind it.
const (
	// ReasonBuilding is written ONLY once a build pod is placed and running, so
	// it is the one reason that licenses the build_in_progress deploy status.
	ReasonBuilding = "Building"
	// ReasonBuildQueued covers every dispatched-but-not-running wait: a
	// concurrency cap, a Job whose pod the scheduler cannot place, and the
	// window between the Job's creation and its first pod.
	ReasonBuildQueued = "BuildQueued"
	// ReasonRegistryCredsPending parks an App before its build Job is created
	// at all, while zot is re-read for a freshly written per-App credential
	// (lego/operator/internal/registry/verify.go).
	ReasonRegistryCredsPending = "RegistryCredsPending"
)

// BuildIsRunningReason reports whether a PhaseBuilding Ready-condition reason
// proves a build is actually executing, as opposed to waiting to start.
//
// Deliberately an allow-list, not a deny-list: a reader that defaults an
// unrecognised reason to "running" claims backing infrastructure it has no
// evidence for, which is the exact shape of the w6/m95 hang. An operator newer
// than its control plane can add a wait reason; it can never add a running one
// without changing this contract.
func BuildIsRunningReason(reason string) bool {
	return reason == ReasonBuilding
}

// Ready-condition reasons for a service that is not failing while its Ready
// condition is not a plain healthy True — the third slice of the same shared
// vocabulary. The operator writes them; bex-api's availability projection reads
// them (lego/backend/internal/store/reconciler.go observedServiceStateFor):
// a parked (Suspended/AutoHibernated) or bookkeeping-lagged (RolloutSettling)
// service is excluded from the "unhealthy" verdict, and PriorReleaseServing is
// the w6/m124 terminal — a failed build whose previously released image keeps
// serving, which must read as a serving service, not a failing instance.
// ServedReleaseCannotStart is a newer release's stall while the release that
// served is started first on a wake or resume: the Deployment reports pods its
// ReplicaSet cannot create, and bex-api shows the message as the deploy's stall
// reason (w5/m123).
const (
	ReasonSuspended                = "Suspended"
	ReasonAutoHibernated           = "AutoHibernated"
	ReasonRolloutSettling          = "RolloutSettling"
	ReasonPriorReleaseServing      = "PriorReleaseServing"
	ReasonServedReleaseCannotStart = "ServedReleaseCannotStart"
	// ReasonUnschedulable and ReasonContainerCreating name a new instance that
	// never started: no node had room for it, or its container stayed in
	// creation (image download, disk attach). bex-api shows the message as the
	// deploy's stall reason (w6/080).
	ReasonUnschedulable     = "Unschedulable"
	ReasonContainerCreating = "ContainerCreating"
	// ReasonImageRegistryRateLimited and ReasonImageRegistryUnavailable name a
	// deploy waiting out a throttled (429) or failing (5xx, network) image
	// metadata read; the operator retries it. bex-api shows the message as the
	// deploy's stall reason, so the wait is never silent (w4/m243 t013).
	ReasonImageRegistryRateLimited = "ImageRegistryRateLimited"
	ReasonImageRegistryUnavailable = "ImageRegistryUnavailable"
	// ReasonPublishBlocked names a static site's deploy whose publish could not
	// start yet; the operator retries it. bex-api shows the message as the
	// deploy's stall reason (w4/877).
	ReasonPublishBlocked = "PublishBlocked"
	// ReasonDatastorePending holds a deploy before pre-deploy and workload
	// dispatch while a linked Database or KeyValue created alongside it is
	// still provisioning (w6/184). bex-api projects it as queued and narrates
	// what the deploy waited for in its deploy log.
	ReasonDatastorePending = "DatastorePending"
	// ReasonServicePending holds a deploy before pre-deploy and workload
	// dispatch while a linked service created in the same Blueprint sync has
	// not yet served its first release (w6/189). bex-api projects it as queued
	// and narrates what the deploy waited for in its deploy log.
	ReasonServicePending = "ServicePending"
	// ReasonImagePullFailed names a deploy that ended on its image before any pod
	// was dispatched: the image or tag does not exist (404), it will not be served
	// without a valid credential (401/403), or bex cannot run what the registry
	// served, such as an image without the hosting platform (w9-routine/178).
	// Render reports a failed pull as an Image Pull Failed service event and
	// email, so bex-api records the same image_pull_failed fact it records for a
	// kubelet ImagePullBackOff (w2/072).
	ReasonImagePullFailed = "ImagePullFailed"

	// ReasonCrashLoopBackOff is the kubelet's verdict for a container that keeps
	// exiting, passed through as the Ready reason; ReasonHealthCheckFailing is a
	// running container that never passes its health check. bex-api reads both
	// as a service failing to start and become healthy (crash-loop suspension,
	// w2/m253).
	ReasonCrashLoopBackOff   = "CrashLoopBackOff"
	ReasonHealthCheckFailing = "HealthCheckFailing"

	// ReasonImagePullBackOff is the kubelet's Waiting reason for a container
	// whose image cannot be pulled, passed through as the Ready and Rollout
	// reasons. ReasonInvalidImageName is the kubelet's Waiting reason for an
	// image reference it cannot even parse, passed through the same way.
	// ReasonCreateContainerConfigError is the kubelet's Waiting reason for a
	// container whose Secret/ConfigMap reference cannot be resolved, passed
	// through as the Ready reason. ReasonCreateContainerError is its Waiting
	// reason for a container the runtime cannot create from a pulled image, for
	// example one whose USER the image does not have; it becomes the Ready
	// reason once it has lasted. The operator writes them all; bex-api's
	// availability, stall and image-pull projections read them
	// (lego/backend/internal/store/reconciler.go imagePullFailure,
	// stallDiagnosis, concreteContainerFailure). They live here, the one
	// module both sides import, so the stamp and the reads can never drift
	// apart: an operator-side reason the backend does not classify closes
	// with the generic health-gate line and records no image_pull_failed
	// event, although the operator already named the exact defect.
	ReasonImagePullBackOff           = "ImagePullBackOff"
	ReasonInvalidImageName           = "InvalidImageName"
	ReasonCreateContainerConfigError = "CreateContainerConfigError"
	ReasonCreateContainerError       = "CreateContainerError"
	// ReasonRolloutBlockedByQuota is the operator's Ready reason for a rollout
	// whose surge pod a workspace ResourceQuota rejects, read back by bex-api's
	// stall projection under the same spelling.
	ReasonRolloutBlockedByQuota = "RolloutBlockedByQuota"

	// ReasonNodeLost is Ready=False because an instance was lost with its
	// node — the node went NotReady or away, Kubernetes evicted the pod for
	// it, or the pod is being deleted on a node that stopped reporting — not
	// because the service's own container failed. The control plane
	// records it as Render's server_hardware_failure rather than server_failed.
	ReasonNodeLost = "NodeLost"
	// ReasonNodeUnreachable is Ready=False because an instance's node stopped
	// reporting (its Ready condition went Unknown) while the pod is still
	// bound to it and nothing has disrupted or deleted it: the instance may
	// still be running, and is back as it was if the node returns (w9/m1192).
	// The control plane holds it for the unreachable-node toleration before
	// recording server_hardware_failure, timed from the start. Once Kubernetes
	// evicts the pod or the node goes away, the reason becomes ReasonNodeLost.
	ReasonNodeUnreachable = "NodeUnreachable"
)

// DefaultBranch is the git branch a repo-backed App tracks when none is
// specified. It lives on the CRD contract because both sides default to it
// independently — the backend when validating a source patch or projecting a
// row, the operator when cloning — and a silent disagreement would build the
// wrong ref.
const DefaultBranch = "main"

// SubdomainPolicy controls whether the platform subdomain (<slug>.onbex.co) is
// active for an App. Render's renderSubdomainPolicy enum values.
const (
	// SubdomainPolicyEnabled keeps the platform host in the Ingress. Default.
	SubdomainPolicyEnabled = "enabled"
	// SubdomainPolicyDisabled drops the platform host from the Ingress so only
	// custom domains in spec.hosts[] serve the App.
	SubdomainPolicyDisabled = "disabled"
)

// Service types, tracking Render's serviceType vocabulary. An empty spec.type is
// treated as TypeWebService, so pre-existing Apps keep their behavior.
const (
	// TypeWebService is an HTTP service exposed at a URL (Deployment + Service +
	// optional Ingress). The default.
	TypeWebService = "web_service"
	// TypePrivateService is an HTTP service reachable only in-cluster (Deployment +
	// ClusterIP Service, no platform Ingress).
	TypePrivateService = "private_service"
	// TypeBackgroundWorker runs the built image with no HTTP port: a bare
	// Deployment, no Service, no Ingress, no URL.
	TypeBackgroundWorker = "background_worker"
	// TypeCronJob runs the built image's command on Spec.Schedule as a Kubernetes
	// CronJob — no Deployment/Service/Ingress; run history lands in Status.Runs.
	TypeCronJob = "cron_job"
	// TypeStaticSite builds a repo and serves the built output (Spec.PublishPath)
	// from an object-store origin behind the shared static-server proxy — no
	// Deployment/Service/Ingress for the served content. Redirects/rewrites
	// (Spec.Routes) and custom response headers (Spec.Headers) apply at the edge.
	TypeStaticSite = "static_site"
	// TypeBuildSource is a Render Build Source (w2/m254, ADR097): a carrier the
	// operator builds exactly as a service but never runs — no Deployment,
	// Service, Ingress or URL. Linked services (Spec.BuildSource) deploy copies
	// of its builds.
	TypeBuildSource = "build_source"
)

// BuildSourceLink names the build a linked service deploys (ADR097).
type BuildSourceLink struct {
	// Name is the build_source carrier App's name.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// Image is the carrier build to deploy: a digest reference in the
	// carrier's repository. Empty until the source has a build to deploy;
	// changing it is a new release.
	// +optional
	Image string `json:"image,omitempty"`
}

// AppSpec is the desired state of a deploy-from-git App — the Render-like
// unit from strategy 211.09. Mirrors the Node MVP's service spec (src/api.js).
// +kubebuilder:validation:XValidation:rule="(has(self.type) ? self.type : 'web_service') == (has(oldSelf.type) ? oldSelf.type : 'web_service')",message="spec.type is immutable; delete and recreate the service to change type"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || (has(self.type) ? self.type : 'web_service') in ['web_service','private_service','background_worker']",message="spec.disk is supported only on web_service, private_service and background_worker"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || !has(self.tier) || self.tier != 'free'",message="spec.disk requires a paid tier"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || !has(self.replicas) || self.replicas <= 1",message="a service with spec.disk cannot run more than one instance"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || !has(self.autoscaling) || !self.autoscaling.enabled",message="a service with spec.disk cannot use autoscaling"
// +kubebuilder:validation:XValidation:rule="!has(self.disk) || !has(oldSelf.disk) || self.disk.sizeGB >= oldSelf.disk.sizeGB",message="spec.disk.sizeGB can only grow; a disk is never shrunk"
// +kubebuilder:validation:XValidation:rule="!has(self.image) || (has(self.type) ? self.type : 'web_service') != 'static_site'",message="a static_site builds from spec.repo; spec.image is not supported"
// +kubebuilder:validation:XValidation:rule="!has(self.buildSource) || (!has(self.repo) && !has(self.image))",message="a service linked to a build source takes its source from it; spec.repo and spec.image must be empty"
// +kubebuilder:validation:XValidation:rule="!has(self.buildSource) || (has(self.type) ? self.type : 'web_service') in ['web_service','private_service','background_worker','cron_job']",message="spec.buildSource is supported only on web_service, private_service, background_worker and cron_job"
type AppSpec struct {
	// ContainerPolicy is the persisted application-container execution policy.
	// Omission retains the historical drop-all-capabilities policy. Only new
	// services opt into image-v1 or render-v1, each a fixed added capability set;
	// changing platform defaults cannot migrate an existing service during
	// reconciliation or Blueprint synchronization.
	// +optional
	// +kubebuilder:validation:Enum=strict-v1;image-v1;render-v1
	ContainerPolicy string `json:"containerPolicy,omitempty"`

	// DisplayName is the free-form, human-facing label for this App. It is
	// intentionally distinct from the App object's immutable, DNS-safe Name:
	// changing this field relabels the service without changing its Kubernetes
	// identity, platform hostname, or derived resource names. Empty falls back
	// to Name in human-facing clients so existing Apps remain unchanged.
	// Kept as typed, as on Render (w6/465): blank, padded, of any length and
	// with control characters, so whatever prints it escapes or shortens it.
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// CacheProfile is Render's web-service edge caching
	// (serviceDetails.cache.profile; w5/m151): "no-cache" (the default when
	// empty) serves every response from the service, "origin-controlled"
	// caches Render's common static file types and "origin-controlled-all"
	// every eligible response, each under the response's Cache-Control. Only
	// a web_service on a paid plan caches; the operator puts a caching proxy
	// in front of the app container (internal/edgecache). Like Render's CDN
	// setting, it is operational: a switch opens no deploy, and the running
	// proxies take it without a restart (w3/m486).
	// +optional
	// +kubebuilder:validation:Enum=no-cache;origin-controlled;origin-controlled-all
	CacheProfile string `json:"cacheProfile,omitempty"`

	// Type is the service kind, tracking Render's serviceType vocabulary:
	// web_service (default), private_service, background_worker, cron_job,
	// static_site. Empty is treated as web_service so existing Apps are unchanged.
	// A background_worker runs the image with no HTTP port/Service/Ingress; a
	// cron_job runs the image's command on Schedule as a Kubernetes CronJob (no
	// Deployment/Service/Ingress); a static_site builds the repo and serves its
	// PublishPath output from an object-store origin behind the shared
	// static-server (no Deployment/Service for the served content).
	// +optional
	// +kubebuilder:validation:Enum=web_service;private_service;background_worker;cron_job;static_site;build_source
	Type string `json:"type,omitempty"`

	// BuildSource links this service to a build_source carrier App in the same
	// namespace (Render's buildSourceId, w2/m254, ADR097). The service builds
	// nothing itself: it deploys a copy of BuildSource.Image in its own
	// repository.
	// +optional
	BuildSource *BuildSourceLink `json:"buildSource,omitempty"`

	// Schedule is the cron expression (standard 5-field crontab) a cron_job runs
	// on. Required when Type is cron_job; ignored for every other type.
	// +optional
	Schedule string `json:"schedule,omitempty"`

	// Command overrides the built image's default entrypoint/cmd for a cron_job's
	// run (Render's cron "Command" field, e.g. "npm run report"); empty runs the
	// image's own command unmodified. Ignored for every other type.
	// +optional
	Command string `json:"command,omitempty"`

	// RunAt requests a one-off run of a cron_job now (verb-as-timestamp, like
	// RestartedAt): when it changes, the operator creates a single Job from the
	// cron's template. Empty = never requested; re-setting the same value is a
	// no-op. Ignored for non-cron types. See docs/ADR006-bex-api.md (cron run trigger).
	// +optional
	RunAt string `json:"runAt,omitempty"`

	// CancelRun requests cancellation of one in-flight cron_job run. The backend
	// resolves the public run id to the backing Job name and records intent here;
	// the operator owns the mechanism (foreground Job deletion) and writes the
	// terminal Canceled entry to status.runs. Nil means no cancellation has been
	// requested. Ignored for non-cron types. Kept alongside CancelRuns for
	// backwards compatibility during rolling upgrades; readers union both.
	// +optional
	CancelRun *CronRunCancellation `json:"cancelRun,omitempty"`

	// CancelRuns requests cancellation of one or more in-flight or unmaterialized
	// cron_job runs (w22/m847). Bounded to MaxCronRunCancellations entries so
	// rapid trigger-then-cancel or suspend sequences preserve prior unacknowledged
	// cancellation intents instead of clobbering the single CancelRun slot.
	// Ignored for non-cron types.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	CancelRuns []CronRunCancellation `json:"cancelRuns,omitempty"`

	// PublishPath is the built output directory a static_site serves as its
	// document root (Render's "Publish Directory", e.g. "dist", "build",
	// "public"), relative to the built image's working directory. The publish
	// step uploads only this directory's contents to the object-store origin, so
	// the origin prefix root IS the site root. Required when Type is static_site;
	// ignored for every other type. See docs/ADR029-static-sites.md.
	// +optional
	PublishPath string `json:"publishPath,omitempty"`

	// Routes are the ordered redirect/rewrite rules a static_site applies at the
	// edge (Render's /routes), first match wins. Ignored for every other type.
	// Count-capped (codex-security round 12, finding 3): the shared static
	// server linearly scans the list on every public request, so the durable
	// per-site rule state must stay bounded.
	// +optional
	// +kubebuilder:validation:MaxItems=100
	Routes []StaticRoute `json:"routes,omitempty"`

	// Headers are the custom response-header rules a static_site applies at the
	// edge (Render's /headers), scoped by request-path pattern. Ignored for every
	// other type. Count-capped like Routes (codex-security round 12, finding 3).
	// +optional
	// +kubebuilder:validation:MaxItems=100
	Headers []StaticHeader `json:"headers,omitempty"`

	// Repo is the git repository URL to deploy from (https://, ssh://, or git@
	// SCP form). Either Repo (build-from-git) or Image (prebuilt) must be set.
	// file://, bare local paths, and cleartext http:// are rejected at the CRD
	// schema so a request can never point a build at the build pod's own
	// filesystem or an on-path-substitutable origin (w6/m6 t003; codex geyRc8 #6).
	// +optional
	// +kubebuilder:validation:Pattern=`^(https://|ssh://|git@)`
	// +kubebuilder:validation:MaxLength=2048
	Repo string `json:"repo,omitempty"`

	// Image is a prebuilt OCI image to run directly, skipping the build plane.
	// Constrained at the CRD schema (w1/m53) so a hand-applied CR can't carry an
	// image reference with whitespace or shell/SSRF-meta characters that bex-api's
	// ValidImage would reject — host[:port]/repo[:tag][@digest] only. Not
	// supported for a static_site (spec XValidation): a static site is built
	// from Repo and published to the object-store origin (ADR029).
	// +optional
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._/:@-]*$`
	// +kubebuilder:validation:MaxLength=512
	Image string `json:"image,omitempty"`

	// RootDir scopes build-from-git to a subdirectory of Repo (Render's Root
	// Directory setting, for monorepos): the build-context git ref gets a
	// ":<RootDir>" suffix so BuildKit builds only that subdirectory's
	// Dockerfile, and, when BuildFilter sets no included paths, the git-push
	// auto-deploy webhook only redeploys when the pushed diff touches paths
	// under it. Empty means the repo root (today's behavior, unchanged).
	// Ignored for prebuilt Image apps. Traversal ("..")
	// is rejected at the API boundary (w6/m6 t003).
	// +optional
	// +kubebuilder:validation:MaxLength=512
	RootDir string `json:"rootDir,omitempty"`

	// BuildFilter scopes git-push auto-deploys to changes matching a glob filter
	// (Render's Build Filters, monorepo support): a push whose changed files do
	// not satisfy the filter does not trigger an auto-deploy. Globs are
	// repository-root-relative and support the *, **, ?, and [class]
	// wildcards. As on Render, included paths decide when set, even paths
	// outside RootDir; with none set, RootDir decides; an ignored path always
	// wins. nil or an all-empty filter leaves RootDir alone to decide.
	// Applies to build-from-git only; ignored for prebuilt Image apps.
	// +optional
	BuildFilter *BuildFilterSpec `json:"buildFilter,omitempty"`

	// DockerfilePath is Render's Dockerfile Path setting, relative to RootDir.
	// Empty uses Dockerfile. It applies only when Runtime is docker (or the
	// legacy Dockerfile builder).
	// +optional
	// +kubebuilder:validation:MaxLength=512
	DockerfilePath string `json:"dockerfilePath,omitempty"`

	// DockerContext is the Docker build context directory as a path relative
	// to the repository root, resolved independently of RootDir (Docker's own
	// context-vs-dockerfile split). Empty uses RootDir as the context. Docker
	// builds only (w8/m19). bex-api's surfaces speak Render's rootDir-relative
	// form and translate at one seam (w8/m128); this field stays the path the
	// build reads.
	// +optional
	// +kubebuilder:validation:MaxLength=512
	DockerContext string `json:"dockerContext,omitempty"`

	// Branch to track. Defaults to "main". A git ref (no shell metacharacters,
	// no leading dash) — enforced at the CRD schema (w6/m6 t003).
	// +optional
	// +kubebuilder:default=main
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._/@+-]*$`
	// +kubebuilder:validation:MaxLength=255
	Branch string `json:"branch,omitempty"`

	// BuildCommit pins a release's build to a specific Git ref (SHA, tag, or
	// any ref accepted by the source-clone phase) instead of Branch HEAD.
	// bex-api pins the commit each deploy records: the branch tip a create, a
	// webhook push, a deploy trigger or a Blueprint redeploy resolves, or the
	// CreateDeploy API's commitId. An unresolved tip leaves it empty, and a
	// saved repo or branch change clears it, so the next build follows Branch
	// HEAD. A configuration-only rollout keeps it, and so does a rollback, which
	// builds nothing; the first saved change that builds after a rollback pins
	// the commit the rollback runs. Only meaningful for
	// repo-backed services; ignored for image-backed ones. A cron_job rejects
	// commitId at the API layer before this field is set.
	// The pattern is Branch's own (codex-security 2026-08 F5): this value
	// reaches the clone phase's `git fetch` argv, so a leading dash must be
	// schema-refused as an admission backstop, not only at the API boundary.
	// +optional
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._/@+-]*$`
	// +kubebuilder:validation:MaxLength=512
	BuildCommit string `json:"buildCommit,omitempty"`

	// CloneSecret names a Secret in the App's namespace holding a git credential
	// (key "token") used to clone a private Repo. When set, the build Job exposes
	// it only to its source-clone init container; BuildKit receives the resulting
	// local checkout and never the token. Empty means an unauthenticated (public)
	// clone. The operator is GitHub-unaware: it only mounts the Secret in that
	// phase; bex-api mints and refreshes the token
	// (docs/ADR026-github-integration.md). An absent/expired Secret fails the build
	// with a clear condition (no silent public-clone fallback).
	// +optional
	CloneSecret string `json:"cloneSecret,omitempty"`

	// ExternalRegistryPullSecret names a `kubernetes.io/dockerconfigjson` Secret
	// in the App's namespace, materialized by bex-api from a workspace's stored
	// registry credential. For image-backed Apps the credential serves Image's
	// host and the Secret is added to imagePullSecrets (w2/m14). For repo-backed Docker builds
	// the operator merges it into BuildKit's daemon-only Docker config (w6/m34).
	// Empty means no external-registry credential applies. The operator never
	// resolves which credential to use; it only wires the materialized Secret.
	// +optional
	ExternalRegistryPullSecret string `json:"externalRegistryPullSecret,omitempty"`

	// RegistryCredentialID is Render's explicit registryCredentialId binding.
	// A non-nil, non-empty value pins this App to that workspace credential; a
	// non-nil empty value explicitly disables registry authentication, and nil
	// selected none: no credential is ever chosen by Image's host. For a
	// Dockerfile build, a non-empty id names the credential BuildKit uses for
	// private FROM resolution. ExternalRegistryPullSecret is the derived
	// Kubernetes Secret name; this field is the durable user intent.
	// +optional
	RegistryCredentialID *string `json:"registryCredentialId,omitempty"`

	// Runtime is Render's source-build runtime. Native language values use the
	// command-preserving native builder; docker uses the repository Dockerfile.
	// Empty retains the legacy Builder behavior for hand-applied Apps.
	// +optional
	// +kubebuilder:validation:Enum=docker;elixir;go;image;node;python;ruby;rust
	Runtime string `json:"runtime,omitempty"`

	// BuildCommand is Render's native-runtime build command, ignored for
	// Dockerfile/buildpack builds. The command runs from RootDir in the
	// generated native build image. Empty runs none, as on Render, whose log
	// reads `==> Empty build command; skipping build` instead (w6/m782).
	//
	// Like StartCommand, PreDeployCommand and InitialDeployHook (and the status
	// records that copy them), it has no length cap: Render's API schema sets
	// none, and its pg_pinecone_render template inlines a 4,717-byte
	// dockerCommand that a 4096-byte cap refused (w6/183). The request body and
	// object size limits bound it instead.
	// +optional
	BuildCommand string `json:"buildCommand,omitempty"`

	// StartCommand is Render's runtime launch command. For a native runtime it
	// becomes the generated image's CMD; for docker or a prebuilt image it is
	// dockerCommand and overrides the image command on Deployments/CronJobs
	// when non-empty. No length cap (BuildCommand).
	// +optional
	StartCommand string `json:"startCommand,omitempty"`

	// Builder is bex's internal/extension build strategy. "auto" preserves the
	// historical Dockerfile path; Render-facing runtime inputs are translated to
	// "native" or "dockerfile" before they reach the operator. "buildpack" is an
	// explicit Paketo extension for zero-command source builds.
	// +optional
	// +kubebuilder:validation:Enum=auto;buildpack;dockerfile;native
	// +kubebuilder:default=auto
	Builder string `json:"builder,omitempty"`

	// Replicas for the kubernetes runtime (pods bin-packed across machines/nodes).
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	Replicas int32 `json:"replicas,omitempty"`

	// Port the application listens on (PORT is injected).
	// +optional
	// +kubebuilder:default=10000
	Port int32 `json:"port,omitempty"`

	// PortMode preserves whether a new Docker service selected image
	// metadata discovery. Omission keeps the historical configured port contract.
	// +optional
	// +kubebuilder:validation:Enum=configured-v1;image-v1;image-configured-v1;web-image-v1;web-image-configured-v1
	PortMode string `json:"portMode,omitempty"`

	// Env are environment variables set on the App's container, in the order
	// given. Each entry is either a plain literal (Value) or a single-key
	// reference into a Secret (ValueFrom.SecretKeyRef). Literal entries carry
	// non-secret configuration only; a secret-backed entry — the shape a bex.yml
	// `fromDatabase` reference resolves to — wires a service's DATABASE_URL at the
	// referenced Database's CNPG connection Secret without the credential ever
	// appearing in the App spec (docs/ADR013-secrets.md, w1/m24). Bulk secret
	// material still arrives via EnvFromSecret. The operator-owned PORT always
	// wins: a user Env entry named PORT is ignored, so it can never shadow the
	// injected value.
	// +optional
	Env []EnvVar `json:"env,omitempty"`

	// EnvFromSecret names a Secret in the App's namespace whose keys are injected
	// into the container as environment variables (envFrom). This is where the
	// env-vars API (docs/ADR013-secrets.md) materializes a service's OpenBao-backed
	// credentials — a per-app "<name>-env" Secret projected from the source of
	// truth. PORT still wins over any colliding key.
	// +optional
	EnvFromSecret string `json:"envFromSecret,omitempty"`

	// EnvFromSecrets names additional Secrets injected via envFrom, one per linked
	// environment group (docs/ADR013-secrets.md — environment groups: a "<evg-id>-env"
	// Secret the env-groups API materializes and shares across services). These are
	// wired BEFORE EnvFromSecret, so a service's own env var wins over a linked
	// group's on a key collision; the operator-owned PORT still wins over all. Each
	// is referenced as optional, so a group whose Secret is briefly absent never
	// wedges the pod. Empty => no group env. See EnvFromSecret for the per-service set.
	// +optional
	EnvFromSecrets []string `json:"envFromSecrets,omitempty"`

	// FilesFromSecrets names Secrets whose keys are projected as files under
	// /etc/secrets (one file per key) via a single projected volume: the service's
	// own secret files ("<name>-files", docs/ADR013-secrets.md — secret files) plus each
	// linked environment group's files ("<evg-id>-files"). All sources merge into
	// the one /etc/secrets mount; each is optional, so an absent source contributes
	// no files rather than failing the mount. Empty => no /etc/secrets volume.
	// +optional
	FilesFromSecrets []string `json:"filesFromSecrets,omitempty"`

	// HealthCheckPath selects what "healthy" means for this service, in the two
	// modes Render offers:
	//
	//   unset — a TCP socket probe against the container port. The platform has
	//           not been told what healthy looks like, so it asks only whether
	//           the process is listening. This is Render's default.
	//   set   — an HTTP GET of the path; 2xx/3xx is healthy. The opt-in to a
	//           stricter check, for a service that can answer the question.
	//
	// Wired as both the startup and readiness probes (identical handler, see
	// deployment_projection.go). Applies only to a web service
	// (HTTPHealthCheckPath): a private service gets the TCP check whatever is
	// stored here, as on Render, and workers and cron jobs are never probed.
	//
	// Deliberately carries NO +kubebuilder:default. It used to default to "/",
	// which forced the strict mode on every service and made an ordinary API —
	// one whose root is a legitimate 404 — impossible to deploy, since
	// Kubernetes scores an HTTP probe healthy only on 200 <= code < 400.
	// Because defaults are applied at write time, Apps stored before that
	// change still carry a persisted "/" and keep the HTTP check until an
	// owner clears the field; see docs/ADR004-app-deployment.md.
	// +optional
	HealthCheckPath string `json:"healthCheckPath,omitempty"`

	// MaxShutdownDelaySeconds is the maximum graceful-shutdown window after
	// Kubernetes sends SIGTERM before it sends SIGKILL. It maps directly to the
	// pod template's terminationGracePeriodSeconds. Render allows 1-300 seconds
	// and defaults to 30; nil deliberately leaves Kubernetes' identical 30-second
	// default untouched so existing Apps reconcile byte-identically. Applies to
	// web_service, private_service, and background_worker only, and never to a
	// service with a disk, which keeps the 30-second default as on Render
	// (ShutdownDelaySeconds).
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=300
	MaxShutdownDelaySeconds *int32 `json:"maxShutdownDelaySeconds,omitempty"`

	// Disk attaches one persistent volume to this service, mounted at
	// Disk.MountPath — Render's per-service persistent disk
	// (docs/ADR082-persistent-disks.md). Only writes under the mount path
	// survive a deploy or restart; the rest of the container filesystem stays
	// ephemeral. nil (the default) is byte-identical to a service with no disk:
	// no volume, no PVC, and the implicit RollingUpdate strategy.
	//
	// Attaching a disk is a deliberate trade, enforced by the spec-level CEL
	// rules above rather than left to the caller: the service is pinned to a
	// single instance (Replicas ≤ 1, no autoscaling) and loses zero-downtime
	// deploys, because two revisions must never write one volume at once. It
	// requires a paid tier and an eligible type; cron jobs and static sites
	// have no long-lived filesystem to persist.
	// +optional
	Disk *DiskSpec `json:"disk,omitempty"`

	// AutoDeploy triggers a deploy on each push to Branch.
	// +optional
	AutoDeploy bool `json:"autoDeploy,omitempty"`

	// AutoDeployTrigger refines AutoDeploy with Render's autoDeployTrigger
	// (w1/m181): "checksPass" deploys a pushed commit only once all of its
	// GitHub checks pass; empty (or "commit") deploys on push. bex-api reads it
	// only while AutoDeploy is true. The operator never reads it.
	// +optional
	// +kubebuilder:validation:Enum=commit;checksPass
	AutoDeployTrigger string `json:"autoDeployTrigger,omitempty"`

	// NotifyOnFail is Render's per-service deploy-failure notification override
	// (spec.notifyOnFail, byte-identical name/enum to Render's service object —
	// docs/render-artifacts/notify-on-fail.md): "default" defers to each
	// workspace member's own w3/m9 preference, "ignore" suppresses the
	// failure email for every member regardless of their preference, "notify"
	// forces it to every member regardless of their preference. Governs
	// deploy-FAILURE notifications only; a success email always follows each
	// member's own preference. Empty is treated as "default".
	// +optional
	// +kubebuilder:validation:Enum=default;notify;ignore
	NotifyOnFail string `json:"notifyOnFail,omitempty"`

	// NotificationsToSend is Render's authoritative per-service notification
	// override: "default" inherits the workspace/member preference, "failure"
	// sends only failure mail, "all" sends every supported lifecycle mail, and
	// "none" suppresses all deploy mail. Empty is the legacy/default state.
	// +optional
	// +kubebuilder:validation:Enum=default;none;failure;all
	NotificationsToSend string `json:"notificationsToSend,omitempty"`

	// PreviewNotificationsEnabled is the other half of Render's per-service
	// notification override: whether the service's preview environments
	// notify. bex has no previews, so nothing reads it; it is kept so the
	// override reads back what it was sent (w9/112). Empty is "default";
	// "true" is refused before it is written.
	// +optional
	// +kubebuilder:validation:Enum=default;"false"
	PreviewNotificationsEnabled string `json:"previewNotificationsEnabled,omitempty"`

	// PreDeployCommand is a command run to completion against the new revision's
	// image before that revision serves traffic (Render's Pre-Deploy Command —
	// typically a database migration or other one-off setup step). The operator
	// runs it as a Kubernetes Job whose container is the newly built/pulled image
	// with the same env as the app pod, wrapped in a shell ("sh -c <command>").
	// The rollout is gated on its outcome: a zero exit rolls the Deployment to the
	// new revision; a non-zero exit fails the deploy and leaves the previous
	// revision live and serving. Empty means no pre-deploy step (today's behavior,
	// unchanged). Applies to web_service/private_service/background_worker; ignored
	// for cron_job (its own Command already runs the image) and static_site (no
	// running container). See docs/ADR004-app-deployment.md.
	// +optional
	PreDeployCommand string `json:"preDeployCommand,omitempty"`

	// InitialDeployHook is Render's Blueprint initialDeployHook: a one-time
	// command the operator runs as its own Job after the service's first
	// release is live, beside preDeployCommand and never in its place
	// (w33/m435). A failed run leaves the deploy live and is retried after the
	// next release goes live; one success sets
	// status.initialDeployHookCompleted and nothing selects it again. See
	// docs/ADR004-app-deployment.md § Initial deploy hook.
	// +optional
	InitialDeployHook string `json:"initialDeployHook,omitempty"`

	// IdleTTLSeconds a free web service may go without traffic (HTTP requests it
	// served, or WebSocket frames it received or sent) before it auto-hibernates
	// ("sleep = free"). 0 or unset means the platform default idle window (15
	// minutes); a positive value overrides it. Paid tiers never auto-sleep. The
	// operator interprets 0 as the default, so this field is never rewritten.
	// +optional
	IdleTTLSeconds int32 `json:"idleTTLSeconds,omitempty"`

	// RestartedAt requests a rolling restart when set or changed (verb-as-timestamp,
	// e.g. RFC3339 now): the operator copies it to the pod template annotation
	// "app.bex.co/restarted-at"; the changed template rolls new pods with no gap.
	// Empty = never requested; re-setting the same value is a no-op.
	// See docs/ADR007-restart-suspend-and-resume.md.
	// +optional
	RestartedAt string `json:"restartedAt,omitempty"`

	// ReleaseConfig selects historical runtime inputs for one rollback or restart.
	// Saved configuration remains in the other spec fields. A later deployment
	// supersedes Generation and therefore returns to the saved configuration.
	// +optional
	ReleaseConfig *ReleaseConfigReference `json:"releaseConfig,omitempty"`

	// Suspended parks the App without losing anything: the kubernetes runtime
	// scales the Deployment to 0 (Service, Ingress, TLS and Replicas are all
	// kept, so resume just scales back); the opensandbox runtime pauses the
	// sandbox. Phase becomes Hibernated. See docs/ADR007-restart-suspend-and-resume.md.
	// +optional
	Suspended bool `json:"suspended,omitempty"`

	// Autoscaling declares the per-service autoscaling policy. When enabled, the
	// operator adjusts spec.replicas within [minReplicas, maxReplicas] based on
	// live CPU/memory utilization. When nil or disabled, the service runs at a
	// fixed spec.replicas. Only applies to the kubernetes runtime.
	// +optional
	Autoscaling *AutoscalingSpec `json:"autoscaling,omitempty"`

	// Tier is the plan/size; the operator sets the pod's resources (requests==limits)
	// from it. Empty => no resource constraints (best-effort); the control plane sets
	// a tier explicitly. Resource ladder lives in docs/ADR003-control-plane.md.
	// +optional
	// +kubebuilder:validation:Enum=free;starter;standard;pro;pro-plus;pro-max;pro-ultra
	Tier string `json:"tier,omitempty"`

	// Host is the primary external FQDN to expose this App at (e.g.
	// "beancount.1.2.3.4.sslip.io", or a tenant's custom domain). On the kubernetes
	// runtime the operator creates an Ingress (+ TLS via cert-manager) routing this
	// host to the App's Service. When neither Host, Expose nor Hosts yields a host =>
	// in-cluster only (ClusterIP). Host keeps first position in the effective host
	// list, so existing Apps keep their "<name>-tls" certificate secret untouched.
	// +optional
	Host string `json:"host,omitempty"`

	// Expose, when true and the controller's BEX_BASE_DOMAIN env is set, serves the
	// App at the platform hostname "<subdomain-or-name>.<BEX_BASE_DOMAIN>" (in
	// addition to Host and Hosts, if given). Requires wildcard DNS for the base
	// domain.
	// +optional
	Expose bool `json:"expose,omitempty"`

	// Subdomain is the globally-unique slug the platform hostname is built from
	// (Render's "slug", distinct from the CR's own Name — a workspace's chosen
	// name is only workspace-unique, but the public host must be unique across
	// every workspace on the platform). The control plane mints and sets this
	// (w4/m19); it is the bare service name when free platform-wide, or
	// "<name>-<4-char suffix>" when a cross-tenant collision required one. Empty
	// falls back to the CR's Name — a hand-applied App (e.g. examples/whoami-app.yaml)
	// with no control plane behind it keeps working unchanged.
	// +optional
	Subdomain string `json:"subdomain,omitempty"`

	// Hosts are additional external FQDNs to serve this App at — typically tenants'
	// custom domains, CNAME'd to the platform hostname. Every effective host gets its
	// own Ingress rule and its own cert-manager certificate/secret, so one domain's
	// broken DNS can never block another's issuance or renewal.
	// Count-capped (codex-security round 18): every host fans out into routing,
	// certificate, and host-cache state, so the durable per-App host set must
	// stay bounded; bex-api enforces the same per-service cap (and a
	// per-workspace one) with CUSTOM_DOMAIN_LIMIT before any host reaches here.
	// +optional
	// +kubebuilder:validation:MaxItems=100
	Hosts []string `json:"hosts,omitempty"`

	// HostRedirects maps an additional host to the canonical host it redirects
	// to. Both the source and target must also be present in the App's effective
	// hosts so cert-manager can issue a certificate for the redirecting host and
	// the target remains reachable. The operator renders each entry as its own
	// Traefik redirect router; hosts absent from this map serve the App directly.
	// Used for Render-compatible auto-paired www<->apex custom domains.
	// Count-capped like Hosts (codex-security round 18) — each entry is its own
	// redirect router.
	// +optional
	// +kubebuilder:validation:MaxProperties=100
	HostRedirects map[string]string `json:"hostRedirects,omitempty"`

	// SubdomainPolicy controls whether the platform subdomain
	// "<subdomain>.<BEX_BASE_DOMAIN>" is active for this App (Render's
	// renderSubdomainPolicy). "enabled" (default, or empty) keeps the platform
	// host in the Ingress; "disabled" drops it so only custom hosts in Hosts[]
	// serve the App. Cannot be set to "disabled" without at least one custom
	// host — that would leave the service silently unreachable. Only meaningful
	// for types that have a public Ingress (web_service, static_site).
	// +optional
	// +kubebuilder:validation:Enum=enabled;disabled
	SubdomainPolicy string `json:"subdomainPolicy,omitempty"`

	// IPAllowList is the legacy flat-CIDR service allowlist written before
	// w9/m56. It remains readable so existing Apps keep enforcing identically;
	// all new writes use IPAllowListEntries and clear this field. When structured
	// entries are present they take precedence. Empty means the Ingress is open
	// to all source IPs (Render's default).
	// +optional
	IPAllowList []string `json:"ipAllowList,omitempty"`

	// IPAllowListEntries restricts the HTTP(S) Ingress to these CIDRs via a
	// Traefik Middleware while preserving each entry's optional human-facing
	// description. Only meaningful for web_service and static_site (the types
	// with a public Ingress); ignored for private_service, background_worker,
	// and cron_job. Enforcement reads CIDR only.
	// +optional
	IPAllowListEntries []IPAllowEntry `json:"ipAllowListEntries,omitempty"`

	// EnvironmentIPAllowList is the environment-layer inbound-IP rule set
	// (w4/m28) — written only by the environment fan-out (never by the
	// service's own allowlist verb), rendered as a SECOND Traefik Middleware
	// chained with IPAllowList's on the same Ingress, so a source must pass
	// both layers (Render's every-applicable-rule intersection). Empty means
	// no environment layer (unassigned, or the environment allows all
	// pre-migration); an environment with an explicitly empty rule list
	// projects the unmatchable deny-all placeholder instead (the backend
	// projects policy; this field is mechanism). Same eligibility as
	// IPAllowList: web_service and static_site only.
	// +optional
	EnvironmentIPAllowList []string `json:"environmentIPAllowList,omitempty"`

	// WorkspaceIPAllowList is the workspace-layer inbound-IP rule set
	// (w9/m388) — written only by the workspace fan-out and stamped at create,
	// rendered as a THIRD Traefik Middleware chained with the service and
	// environment layers on the same Ingress, so a source must pass every
	// layer (Render: "an inbound IP must be allowed by each level's rules").
	// Empty means no workspace layer (the workspace never set rules); a
	// workspace with an explicitly empty rule list projects the unmatchable
	// deny-all placeholder instead (the backend projects policy; this field is
	// mechanism). Same eligibility as IPAllowList: web_service and static_site
	// only.
	// +optional
	WorkspaceIPAllowList []string `json:"workspaceIPAllowList,omitempty"`

	// MaintenanceMode takes the service intentionally offline behind an
	// interstitial page without suspending it — pods keep running, only the
	// Ingress routing changes. Render's maintenanceMode (web_service only;
	// other types rejected at the bex-api layer). nil/unset is the same as
	// {enabled: false}. See docs/render-artifacts/maintenance-mode.md.
	// +optional
	MaintenanceMode *MaintenanceModeSpec `json:"maintenanceMode,omitempty"`
}

// DefaultPort is the platform port default applied when spec.port is unset —
// the same value the CRD marker on AppSpec.Port declares. Pre-spec call sites
// (request builders that haven't materialized an AppSpec yet) use this const;
// spec readers use EffectivePort.
//
// It is Render's documented PORT default for web services (w8/168). Apps
// created before the change carry their port explicitly (the CRD default stored
// 3000 on them), so they keep it.
const DefaultPort = 10000

// MaxReplicas is the platform-wide ceiling on spec.replicas and on autoscaling
// min/max. Shared by the API validators, the CRD schema, and the operator's
// replica projection so a hand-applied App CR cannot drive a Deployment past
// the bound the API enforces (codex round-15 #1).
const MaxReplicas int32 = 100

// EffectivePort returns the port the App's container listens on: spec.port,
// or DefaultPort when unset. The single defaulting rule the operator's
// Deployment/Service derivation and bex-api's address/blueprint projections
// must apply identically, so it lives here once (the PlatformSubdomain
// rationale below).
func (s AppSpec) EffectivePort() int32 {
	if s.Port <= 0 {
		return DefaultPort
	}
	return s.Port
}

// ShutdownDelaySeconds is the maxShutdownDelaySeconds the service runs with:
// nil, Kubernetes' and Render's 30-second default, for a service with a disk,
// whatever spec.maxShutdownDelaySeconds holds. Render: "You can't change the
// shutdown delay for a service with a persistent disk"
// (docs/ADR082-persistent-disks.md). A disk service deploys stop-then-start,
// so a longer delay is that much more downtime. The operator's pod grace and
// bex-api's reads apply it alike, so a value left in the spec by a release
// recorded before the disk, or written past bex-api, changes nothing.
func (s AppSpec) ShutdownDelaySeconds() *int32 {
	if s.Disk != nil {
		return nil
	}
	return s.MaxShutdownDelaySeconds
}

// InternallyAddressable reports whether this service type owns a
// private-network address: web_service (including the empty-type default) and
// private_service. Workers, cron jobs, and static sites can dial out but are
// not addressable (Render's own rule — docs/ADR041-service-addresses.md).
func (s AppSpec) InternallyAddressable() bool {
	return s.Type == "" || s.Type == TypeWebService || s.Type == TypePrivateService
}

// TypeSupportsScaling reports whether the service type has a scalable replica
// set. An empty type defaults to a web service.
func TypeSupportsScaling(serviceType string) bool {
	switch serviceType {
	case "", TypeWebService, TypePrivateService, TypeBackgroundWorker:
		return true
	default:
		return false
	}
}

// TypeHasHTTPHealthCheck reports whether a Health Check Path applies to the
// service type: a web service only (including the empty-type default). On
// Render "Private services only support default TCP checks", and a worker, a
// cron job or a static site has no health check at all
// (render.com/docs/health-checks; w8/406).
func TypeHasHTTPHealthCheck(serviceType string) bool {
	return serviceType == "" || serviceType == TypeWebService
}

// HTTPHealthCheckPath is the path the platform's HTTP health check GETs, or ""
// for Render's default TCP check. A path stored on a type with no HTTP check (a
// private service created before w8/406) has no effect.
func (s AppSpec) HTTPHealthCheckPath() string {
	if !TypeHasHTTPHealthCheck(s.Type) {
		return ""
	}
	return s.HealthCheckPath
}

// ReceivesPrivateTraffic reports whether other services may dial the App's
// internal address: an addressable type on a paid tier. Render's Free plan does
// not support "Receiving private network traffic" (render.com/docs/free), and
// background workers and cron jobs "can send private network requests, but
// they can't receive them" (render.com/docs/private-network). The operator
// labels the pods of every App this reports false for send-only, and the
// platform's deny-send-only-private-ingress policy drops tenant traffic to them
// (w6/m640), free-plan pods included (w8/m130).
// An empty tier is the free tier.
func (s AppSpec) ReceivesPrivateTraffic() bool {
	return s.InternallyAddressable() && s.Tier != "" && s.Tier != "free"
}

// PlatformSubdomain returns the slug the platform hostname is built from:
// Subdomain when the control plane minted one, else name (typically the CR's
// own Name) — the single fallback rule every reader of Subdomain (the
// operator's Ingress/status host derivation, the static-site resolver, and
// the custom-domain DNS-instructions surface) must apply identically, so it
// lives here once instead of being hand-copied at each call site.
func (s AppSpec) PlatformSubdomain(name string) string {
	if s.Subdomain != "" {
		return s.Subdomain
	}
	return name
}

// PubliclyRoutable reports whether this service type is ever served at a public
// host. web_service (including the empty-type default) and static_site are; a
// private_service is "accessible only within the platform network" — the
// product's own advertised guarantee — and a background_worker or cron_job has
// no HTTP endpoint at all.
//
// This is the TYPE half of the public-routing decision, deliberately separate
// from the intent half (spec.expose / spec.host / spec.hosts /
// spec.subdomainPolicy): intent is mutable state any writer can get wrong,
// while the type is immutable for the App's whole life (the XValidation rule on
// AppSpec). Gating on it is what makes a private_service unpublishable by a bad
// Expose value, a stray spec.host, or a custom domain.
func (s AppSpec) PubliclyRoutable() bool {
	return TypePubliclyRoutable(s.Type)
}

// TypePubliclyRoutable is PubliclyRoutable for a bare type string — for callers
// that hold the type before a spec exists (bex-api's create validation, the
// control-plane projector's row-to-spec derivation).
//
// An allowlist, not a denylist: this gates public exposure, so a type it does
// not recognize must fail closed. The CRD enum keeps that unreachable today.
func TypePubliclyRoutable(serviceType string) bool {
	switch serviceType {
	case "", TypeWebService, TypeStaticSite:
		return true
	default:
		return false
	}
}

// EffectiveHosts returns the ordered, deduplicated public hosts the platform
// serves this App at: spec.host first, then the platform hostname
// `<PlatformSubdomain>.<baseDomain>` when the App is exposed and the subdomain
// policy allows it, then spec.hosts. This is the single host-precedence rule
// every reader — the operator's Ingress/status derivation, the static-server
// resolver, and bex-api's pending-URL projection (w5/m48) — must apply
// identically, so it lives here once instead of being hand-copied at each call
// site (the same contract-level rationale as PlatformSubdomain above). name is
// the App CR's Name (the PlatformSubdomain fallback); an empty baseDomain
// yields no platform host. A type that is not PubliclyRoutable yields no hosts
// at all, regardless of Expose/Host/Hosts.
func (s AppSpec) EffectiveHosts(name, baseDomain string) []string {
	if !s.PubliclyRoutable() {
		return nil
	}
	var hosts []string
	seen := map[string]bool{}
	add := func(h string) {
		if h != "" && !seen[h] {
			seen[h] = true
			hosts = append(hosts, h)
		}
	}
	add(s.Host)
	if s.UsesPlatformHost(baseDomain) {
		add(s.PlatformSubdomain(name) + "." + baseDomain)
	}
	for _, h := range s.Hosts {
		add(h)
	}
	return hosts
}

// UsesPlatformHost reports whether the App's routing fields admit the platform
// hostname `<PlatformSubdomain>.<baseDomain>`: exposed, a permitted subdomain
// policy, and a known base domain. EffectiveHosts and renderenv's
// RENDER_EXTERNAL_HOSTNAME both apply this one rule instead of hand-copying it;
// renderenv additionally requires PubliclyRoutable, which EffectiveHosts has
// never checked.
func (s AppSpec) UsesPlatformHost(baseDomain string) bool {
	return s.Expose && baseDomain != "" && s.SubdomainPolicy != SubdomainPolicyDisabled
}

// HasPublicHosts reports whether EffectiveHosts yields any host on a platform
// with a base domain, which is when the operator keeps an Ingress for the App.
// It is for readers that do not know the base domain, such as bex-api's
// Traefik router lookup. Any domain answers alike, since it only spells the
// platform host; asking EffectiveHosts keeps the one rule.
func (s AppSpec) HasPublicHosts() bool {
	return len(s.EffectiveHosts("app", "base.invalid")) > 0
}

// AutoscalingSpec declares the autoscaling policy for a service. When enabled,
// the operator adjusts spec.replicas within [minReplicas, maxReplicas] based on
// live CPU/memory utilization vs the declared targets. Mirrors Render's Scaling
// tab (minInstances / maxInstances / targetCPUPercent / targetMemoryPercent).
type AutoscalingSpec struct {
	// Enabled turns per-service autoscaling on. When false the service runs at
	// spec.replicas as today (a fixed count). Required.
	Enabled bool `json:"enabled"`

	// MinReplicas is the lower replica bound; the autoscaler never drives replicas
	// below this. 1–100, Render's range (w4/739); bex-api refuses a lower value,
	// and the operator runs one instance when it is omitted.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	MinReplicas int32 `json:"minReplicas,omitempty"`

	// MaxReplicas is the upper replica bound; the autoscaler never drives replicas
	// above this. Must be ≥ MinReplicas. Required when Enabled.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	MaxReplicas int32 `json:"maxReplicas,omitempty"`

	// TargetCPUPercent is the desired average CPU utilization as a percentage of
	// the tier's CPU limit across all running pods. The autoscaler adjusts
	// replicas to approach this target. Either TargetCPUPercent or
	// TargetMemoryPercent (or both) is required when Enabled. 1–90, Render's
	// range (w4/739).
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=90
	TargetCPUPercent *int32 `json:"targetCPUPercent,omitempty"`

	// TargetMemoryPercent is the desired average memory utilization as a
	// percentage of the tier's memory limit across all running pods. 1–90.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=90
	TargetMemoryPercent *int32 `json:"targetMemoryPercent,omitempty"`

	// DisabledCPUPercent is the percentage given to a CPU criterion that is
	// turned off: Render's criteria.cpu {enabled: false, percentage: N}
	// keeps N and reads it back (w9/111). It never drives scaling, which
	// TargetCPUPercent alone does, so the two are never both set. Unset reads
	// as 0. Held to a target's 90 ceiling (w4/739).
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=90
	DisabledCPUPercent *int32 `json:"disabledCPUPercent,omitempty"`

	// DisabledMemoryPercent is DisabledCPUPercent for the memory criterion.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=90
	DisabledMemoryPercent *int32 `json:"disabledMemoryPercent,omitempty"`
}

// DiskSpec declares the persistent disk attached to a service, mirroring
// Render's `disk` Blueprint block and /v1/disks object field-for-field
// (docs/ADR082-persistent-disks.md D2, evidence in
// docs/render-artifacts/disks.md).
//
// The mount-path rules are Render's own denylist plus bex's own mounts. They
// exist because a volume mounted over a directory the platform populates would
// shadow it: the build output at /opt/render/project/src, the projected
// credentials at /etc/secrets, the whole root filesystem, or the health-probe
// helper at /bex-health (which the operator also mounts into the container).
// Subdirectories of every denied path remain legal — it is mounting *over*
// the directory that breaks, not mounting inside it.
// +kubebuilder:validation:XValidation:rule="self.mountPath.startsWith('/')",message="disk.mountPath must be an absolute path"
// +kubebuilder:validation:XValidation:rule="!self.mountPath.endsWith('/')",message="disk.mountPath must not be the root directory or end with a slash"
// +kubebuilder:validation:XValidation:rule="!self.mountPath.contains(':') && !self.mountPath.matches('[\\x00-\\x1f\\x7f]')",message="disk.mountPath must not contain ':' or control characters"
// +kubebuilder:validation:XValidation:rule="!self.mountPath.contains('//') && self.mountPath.split('/').all(s, s != '.' && s != '..')",message="disk.mountPath must be a canonical path without '//', '.', or '..' segments"
// +kubebuilder:validation:XValidation:rule="!(self.mountPath in ['/etc','/etc/secrets','/home','/home/render','/opt','/opt/render','/opt/render/project','/opt/render/project/src','/bex-health'])",message="disk.mountPath is a reserved platform path; mount a subdirectory of it instead"
// +kubebuilder:validation:XValidation:rule="!self.name.matches('[\\x00-\\x1f\\x7f]')",message="disk.name must not contain control characters"
type DiskSpec struct {
	// Name labels the disk. Render accepts any string here and does not display
	// it in its dashboard, so it is identity for the Blueprint/API contract
	// rather than something the volume itself derives its name from — the PVC
	// is named after the App, since a service has at most one disk.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Name string `json:"name"`

	// MountPath is the absolute in-container path the volume is mounted at.
	// Only files written under it persist across deploys and restarts.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	MountPath string `json:"mountPath"`

	// SizeGB is the provisioned capacity, in gigabytes. It grows only: the
	// spec-level transition rule refuses any decrease, because shrinking a
	// filesystem under a running service destroys data. 10 is Render's
	// Blueprint default; the 10000 ceiling is the Hetzner Cloud volume maximum.
	// bex-api stops a requested size at Render's 1000 (1 TB), and a larger disk
	// is a support request, which this ceiling leaves room for.
	// +optional
	// +kubebuilder:default=10
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10000
	SizeGB int32 `json:"sizeGB,omitempty"`

	// RestoreSnapshot requests that the volume be replaced with a stored
	// snapshot — a verb-as-value like RestartedAt, holding the object key the
	// control plane verified. Setting it makes the operator stop the service,
	// restore the freed volume, and bring it back; the operator clears it once
	// the restore has run, so re-setting the same key requests a fresh restore
	// rather than being a no-op.
	//
	// This DISCARDS everything written after the snapshot, which is Render's
	// documented behavior. Empty means no restore is pending, which is the
	// normal state.
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	RestoreSnapshot string `json:"restoreSnapshot,omitempty"`
}

// MaintenanceModeSpec declares whether a web service is taking itself offline
// behind an interstitial page (Render's maintenanceMode). Mirrors Render's
// object shape exactly: {enabled, uri}.
type MaintenanceModeSpec struct {
	// Enabled turns maintenance mode on. While true, every host the App serves
	// answers 503 with the maintenance page instead of reaching the app's pods;
	// the pods themselves are left running untouched. Required.
	Enabled bool `json:"enabled"`

	// URI is an absolute http(s) URL to a custom maintenance page, fetched and
	// served in place of the default page (not a redirect — the visitor's
	// address bar stays on the service's own host). Empty serves bex's default
	// page. The API rejects URLs that point back to the same service to avoid a
	// routing loop while maintenance mode owns its public hosts.
	// +optional
	// +kubebuilder:validation:MaxLength=2048
	URI string `json:"uri,omitempty"`
}

// BuildFilterSpec is Render's Build Filters object (spec.buildFilter):
// repository-root-relative glob patterns deciding whether a git push triggers
// an auto-deploy. See AppSpec.BuildFilter for the composed semantics.
type BuildFilterSpec struct {
	// Paths are include globs. When set, a push deploys only when a changed
	// file matches one of these (and is not ignored), wherever it lies. Empty
	// means every path under RootDir is included.
	// +optional
	// +kubebuilder:validation:MaxItems=100
	Paths []string `json:"paths,omitempty"`

	// IgnoredPaths are exclude globs. A changed file matching one never triggers
	// a deploy, even if it also matches Paths (ignored wins, per Render). Empty
	// means nothing is excluded.
	// +optional
	// +kubebuilder:validation:MaxItems=100
	IgnoredPaths []string `json:"ignoredPaths,omitempty"`
}

// EnvVar is one environment variable for an App's container — either a plain
// literal (Value) or a single-key Secret reference (ValueFrom). Mirrors the
// two shapes a bex.yml envVars entry resolves to: a hardcoded {key,value} maps
// to a literal, and a fromDatabase reference maps to a ValueFrom.SecretKeyRef
// into the Database's CNPG connection Secret (w1/m24). Value and ValueFrom are
// mutually exclusive; ValueFrom is the only way a connection string reaches a
// container without its plaintext landing in the App spec (docs/ADR013-secrets.md).
type EnvVar struct {
	// Name of the environment variable.
	// +required
	Name string `json:"name"`

	// Value is the literal value; empty is allowed (sets the variable to "").
	// Mutually exclusive with ValueFrom.
	// +optional
	Value string `json:"value,omitempty"`

	// ValueFrom sources this variable from a Secret key in the App's namespace.
	// The bex.yml fromDatabase form resolves here, so a service's DATABASE_URL
	// points at the CNPG "<database>-app" Secret without the credential ever
	// appearing in bex.yml or the App spec (survives credential rotation: a
	// redeploy reads the live Secret value). Mutually exclusive with Value.
	// +optional
	ValueFrom *EnvVarSource `json:"valueFrom,omitempty"`
}

// EnvVarSource selects a single Secret key to source an EnvVar from — the
// shape a fromDatabase reference resolves to. Mirrors Kubernetes' core EnvVar
// sourcing (a narrowed EnvVarSource with only the SecretKeyRef selector bex
// uses today).
type EnvVarSource struct {
	// SecretKeyRef names the Secret + key whose value populates this variable.
	// +optional
	SecretKeyRef *SecretKeySelector `json:"secretKeyRef,omitempty"`
}

// SecretKeySelector names one key of one Secret in the App's namespace.
type SecretKeySelector struct {
	// Name is the Secret name (e.g. a Database's "<stable-id>-app" connection Secret).
	// +required
	Name string `json:"name"`

	// Key is the key within the Secret (e.g. "uri", "host", "port", "username",
	// "password", "dbname" — the CNPG app-Secret vocabulary, which Render's
	// fromDatabase property names map onto).
	// +required
	Key string `json:"key"`
}

// StaticRoute is one redirect/rewrite rule for a static_site, matching Render's
// route shape. Rules are evaluated in order (first match wins). A redirect
// answers with a 301 to Destination; a rewrite serves Destination's content
// with 200 (the SPA fallback is a rewrite of "/*" to "/index.html"). Source and
// Destination are request paths; "/*" is a trailing wildcard.
type StaticRoute struct {
	// Type is "redirect" (301 Location) or "rewrite" (200, serve another path).
	// +required
	// +kubebuilder:validation:Enum=redirect;rewrite
	Type string `json:"type"`

	// Source is the request path pattern to match (e.g. "/old", "/app/*",
	// "/blog*"). As on Render, a "*" matches any string, "/" included, from its
	// position, and a whole ":name" segment matches one segment.
	// +required
	// +kubebuilder:validation:MaxLength=2048
	Source string `json:"source"`

	// Destination is the target path or http(s) URL ("/new", "/index.html",
	// "/new-*"). Each "*" in it takes the string the Source's "*" in the same
	// position captured (the last one past the Source's count), ":splat" the
	// first, and ":name" the Source's segment of that name.
	// +required
	// +kubebuilder:validation:MaxLength=2048
	Destination string `json:"destination"`
}

// StaticHeader is one custom response-header rule for a static_site, matching
// Render's header shape: Name/Value is added to responses whose request path
// matches Path (e.g. "/*" for all paths, "/assets/*" for a subtree).
type StaticHeader struct {
	// Path is the request path pattern the header applies to (e.g. "/*").
	// +required
	// +kubebuilder:validation:MaxLength=2048
	Path string `json:"path"`

	// Name is the response header name (e.g. "X-Frame-Options").
	// +required
	// +kubebuilder:validation:MaxLength=256
	Name string `json:"name"`

	// Value is the response header value (e.g. "DENY").
	// +required
	// +kubebuilder:validation:MaxLength=4096
	Value string `json:"value"`
}

// AppPhase mirrors the lifecycle state machine (211.09 §Agent Lifecycle).
// +kubebuilder:validation:Enum=Pending;Building;Deploying;Running;Hibernated;Canceled;Failed
type AppPhase string

const (
	PhasePending    AppPhase = "Pending"
	PhaseBuilding   AppPhase = "Building"
	PhaseDeploying  AppPhase = "Deploying"
	PhaseRunning    AppPhase = "Running"
	PhaseHibernated AppPhase = "Hibernated"
	// PhaseCanceled: the user canceled the release that was rolling and no
	// earlier release ever succeeded, so nothing is running and nothing failed.
	// Reusing PhaseFailed here made a service contradict its own deploy history
	// — the deploy read "canceled" while the service header read "Failed", and a
	// user who deliberately stopped their own first deploy had no way to tell
	// whether they had broken something (w6/m52). A cancel with an earlier
	// healthy release never reaches this state: that release keeps serving and
	// the phase stays Running.
	PhaseCanceled AppPhase = "Canceled"
	// PhaseFailed: the App could not be converged and nothing is serving. A
	// BUILD failure reaches this state only when no earlier release ever
	// succeeded (Status.Image empty): with a released image the failed build is
	// a deploy fact — the Build condition and the deploy row carry it — and the
	// phase keeps describing the release that is still serving (or parked), the
	// same rule PhaseCanceled above applies to user cancels (w6/m52 → w6/m124).
	// A ROLLOUT failure (Deployment ProgressDeadlineExceeded — crash-loop,
	// unpullable image, …) reaches this state the same way when
	// Status.ActiveRevision is empty: nothing ever served. With an ActiveRevision
	// the failed rollout is likewise a deploy fact and the phase keeps describing
	// the release that is still serving or parked (w4/m103).
	PhaseFailed AppPhase = "Failed"
)

// CronRun is one execution of a cron_job — a Kubernetes Job spawned either by the
// CronJob's schedule or by a one-off RunAt trigger. Recorded in AppStatus.Runs so
// the run history is visible over the API without listing Jobs.
type CronRun struct {
	// Name is the Kubernetes Job name backing this run.
	// +required
	Name string `json:"name"`

	// StartedAt is when the run's Job began (RFC3339, from Job.status.startTime);
	// empty if it has not started yet. Includes Pod scheduling and image-pull
	// waits. Kept separate from ContainerStartedAt so historical entries and
	// 12-hour Job deadlines keep their origin (w35/m934).
	// +optional
	StartedAt string `json:"startedAt,omitempty"`

	// ContainerStartedAt is when the run's app container started executing
	// (RFC3339, from containerStatuses running.startedAt or terminated.startedAt);
	// empty while waiting for a node or pulling the image, or if the container
	// never started (w35/m934).
	// +optional
	ContainerStartedAt string `json:"containerStartedAt,omitempty"`

	// ContainerStartTracked records that an operator tracking container starts
	// observed this run (w35/m934). When true, an empty ContainerStartedAt is an
	// authoritative "not yet started / never started" state rather than a
	// historical pre-w35/m934 record, so readers must not fall back to StartedAt.
	// +optional
	ContainerStartTracked bool `json:"containerStartTracked,omitempty"`

	// FinishedAt is when the run completed or failed (RFC3339); empty while running.
	// +optional
	FinishedAt string `json:"finishedAt,omitempty"`

	// Status is the run outcome: Running, Succeeded, Failed, or Canceled.
	// +required
	Status string `json:"status"`

	// FailureReason is why a Failed run failed, from the closed CronRunReason*
	// set. Empty while running, on success or cancel, and when the operator
	// could not observe the cause (w4/m114).
	// +optional
	FailureReason string `json:"failureReason,omitempty"`

	// ExitCode is the run container's exit status when FailureReason is
	// NonZeroExit or OOMKilled.
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`

	// MemoryLimit is the run container's memory limit (e.g. "512Mi", "2Gi")
	// when FailureReason is OOMKilled, captured from the killed Pod's app
	// container spec so later plan changes never rewrite historical OOM
	// events (w22/m848).
	// +optional
	MemoryLimit string `json:"memoryLimit,omitempty"`

	// FailureMessage is the bounded diagnosis of a run that failed before its
	// command started (FailureReason ImagePullFailed): Render's pull-failure
	// cause and remedy, an invalid image reference, or an unresolved container
	// configuration (w35/m932).
	// +optional
	FailureMessage string `json:"failureMessage,omitempty"`

	// Image is the image reference a pull-failed run tried to pull, captured
	// from the run's Pod so a later image change never rewrites historical
	// image_pull_failed events (w35/m932).
	// +optional
	Image string `json:"image,omitempty"`

	// OrderedAt is the operator-internal clock the bounded history is ordered
	// by (RFC3339): the Job's start time, else its creation time. It survives
	// the Job, so a run canceled before it started still sorts after its Job
	// is deleted (w4/m210). Not part of any public run view.
	// +optional
	OrderedAt string `json:"orderedAt,omitempty"`
}

// CronRunCancellation is durable cancellation intent for a cron Job. Name is
// the exact backing Kubernetes Job name; RequestedAt is the API acceptance time
// and becomes the canceled run's FinishedAt timestamp after the operator has
// terminated it.
type CronRunCancellation struct {
	// Name is the Kubernetes Job name to terminate.
	// +required
	Name string `json:"name"`

	// RequestedAt is when cancellation was accepted (RFC3339Nano).
	// +required
	RequestedAt string `json:"requestedAt"`

	// Unmaterialized marks a cancellation of a manual run the backend saw
	// acknowledged but not yet in run history: its Job may never exist, so
	// the operator records the run Canceled itself rather than losing it
	// (w4/m300).
	// +optional
	Unmaterialized bool `json:"unmaterialized,omitempty"`
}

// Cron run status vocabulary stored in App.status.runs. The backend maps these
// mechanism-facing values onto Render's public pending/successful/unsuccessful/
// canceled enum at the API boundary.
const (
	CronRunRunning   = "Running"
	CronRunSucceeded = "Succeeded"
	CronRunFailed    = "Failed"
	CronRunCanceled  = "Canceled"
)

// CronRunActiveDeadlineSeconds is Render's twelve-hour cap on one cron run; the
// operator sets it as every run Job's activeDeadlineSeconds, and a
// DeadlineExceeded run reports it as Render's timedOutSeconds.
const CronRunActiveDeadlineSeconds int64 = 12 * 60 * 60

// Cron run failure reasons stored in CronRun.FailureReason. They mirror the
// fields of the reason object on Render's "Cron Job Run Ended" event.
const (
	CronRunReasonNonZeroExit      = "NonZeroExit"
	CronRunReasonOOMKilled        = "OOMKilled"
	CronRunReasonEvicted          = "Evicted"
	CronRunReasonDeadlineExceeded = "DeadlineExceeded"
	// CronRunReasonImagePullFailed is a run whose Pod could not pull its image
	// or resolve its container configuration within the pull grace (or the
	// transient-registry retry bound) (w35/m932).
	CronRunReasonImagePullFailed = "ImagePullFailed"
)

// Pre-deploy step outcomes, shared by the operator (which writes
// AppStatus.PreDeploy.Status) and the backend (which projects it onto the
// deploy record). Mirror the CronRun.Status vocabulary.
const (
	PreDeployRunning   = "Running"
	PreDeploySucceeded = "Succeeded"
	PreDeployFailed    = "Failed"
)

// ReleaseStart pairs a release generation with the time the operator
// dispatched it (RFC3339, to the microsecond since w37/069), so a reader can
// tell whose start it is.
type ReleaseStart struct {
	// +required
	Generation int64 `json:"generation"`
	// StartedAt is empty while a pre-dispatch gate holds the release (w22/073).
	// +required
	StartedAt string `json:"startedAt"`
}

// PreDeployStatus records the outcome of the pre-deploy command
// (spec.preDeployCommand) for the revision the operator is currently rolling
// out, or for a canceled release whose step was left to finish (w5/085).
// status.initialDeployHook records the one-time hook's run in the same shape.
// It is
// populated only when a pre-deploy step is configured, and lets the
// deploy record show that step's progress — and tell a pre-deploy failure apart
// from a health-check failure — without a client having to list Jobs. Mirrors
// the CronRun precedent (a Job's outcome recorded in status). See
// docs/ADR004-app-deployment.md.
type PreDeployStatus struct {
	// Job is the Kubernetes Job name backing this pre-deploy run
	// ("pre-<name>-gen-<generation>"); the API reads its pod logs from it.
	// +required
	Job string `json:"job"`

	// Generation is the spec generation this pre-deploy step ran for, so a stale
	// status from an earlier revision is distinguishable from the current one.
	// +optional
	Generation int64 `json:"generation,omitempty"`

	// StartedAt is when the operator began the pre-deploy step (RFC3339, to
	// the microsecond since w37/069); empty before it starts.
	// +optional
	StartedAt string `json:"startedAt,omitempty"`

	// FinishedAt is when it completed or failed (RFC3339): its Job's end, to
	// the microsecond the operator read it at when it read it as it was
	// reported (w37/069). Empty while running.
	// +optional
	FinishedAt string `json:"finishedAt,omitempty"`

	// Status is the step outcome: Running, Succeeded, or Failed.
	// +required
	Status string `json:"status"`

	// Message is a short human-readable detail, e.g. the failure reason.
	// +optional
	Message string `json:"message,omitempty"`

	// The fields below are what the operator saw of the step's run (w32/m572).
	// bex-api copies them onto the release's deploy row, and the deploy log
	// narrates the step as Render's does: `==> Starting pre-deploy:
	// <command>` at LaunchedAt, `==> Running '<command>'` at
	// ContainerStartedAt on a native runtime, then `==> Pre-deploy complete!`
	// or `==> Pre-deploy has failed` and `==> Exited with status N` at
	// SettledAt. A record an older operator wrote has none of them.

	// Command is the command the step ran, as the release configured it
	// ($PORT unexpanded), recorded when the operator launched the step's Job.
	// Empty for a step refused before its Job existed (no build minutes left,
	// an infrastructure fault).
	// +optional
	Command string `json:"command,omitempty"`

	// Native reports that Command ran as arguments to a native image's
	// entrypoint, native-init, as the release's own start command does.
	// +optional
	Native bool `json:"native,omitempty"`

	// LaunchedAt is when the operator launched the step, on its first pass
	// for the release. Microseconds, so it sorts after the build's own last
	// line. A requeue, a manager restart or a re-check of the verdict never
	// moves it.
	// +optional
	LaunchedAt *metav1.MicroTime `json:"launchedAt,omitempty"`

	// ContainerStartedAt is when the step's container started, as the
	// kubelet reports it (whole seconds). Unset for a step whose command
	// never ran: its image could not be pulled, or the runtime could not
	// launch its program.
	// +optional
	ContainerStartedAt *metav1.Time `json:"containerStartedAt,omitempty"`

	// SettledAt is when the operator first saw the step end and recorded its
	// verdict, in microseconds: after the command's last output line, and
	// before anything the release does next. Unset while the step runs.
	// +optional
	SettledAt *metav1.MicroTime `json:"settledAt,omitempty"`

	// ExitCode is the exit status of the step's container once its command
	// ended on its own or the kernel killed it for memory (OOMKilled). Unset
	// while it runs, for a command that never ran, and for one stopped at the
	// step's time limit.
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`

	// OOMKilled is true when the kernel killed the step's container for
	// exceeding its memory limit.
	// +optional
	OOMKilled bool `json:"oomKilled,omitempty"`
}

// BuildRunStatus is when a source build Job actually ran, from the Job's own
// status timestamps (start) and its image push or terminal condition
// (finish), which Kubernetes keeps to the whole second. A succeeded build's
// finish is the microsecond the operator read the push at, when it read the
// push as the kubelet reported it (w37/069). A later read keeps the push's
// own second, never the operator's observation clock, so the window survives
// a manager restart and a late first observation alike (w6/m123). One slot,
// replaced by the next terminal build, bounded exactly like status.preDeploy
// and ConditionBuild.
type BuildRunStatus struct {
	// Generation is the release generation whose build this window describes
	// (status.releaseGeneration at dispatch), so a stale window from an earlier
	// release is distinguishable from the current one.
	// +optional
	Generation int64 `json:"generation,omitempty"`

	// StartedAt is when the build Job's first pod started work (RFC3339).
	// +optional
	StartedAt string `json:"startedAt,omitempty"`

	// FinishedAt is when the build pushed its image or the Job reached its
	// terminal condition (RFC3339, to the microsecond at most).
	// +optional
	FinishedAt string `json:"finishedAt,omitempty"`

	// OOMKilled is true when the build failed because its image phase ran
	// out of its memory limit (w33/m590): the kernel killed the BuildKit
	// container, or a build step BuildKit ran inside it. bex-api reports it
	// as Render's build_ended reason.failure.oomKilled.
	// +optional
	OOMKilled bool `json:"oomKilled,omitempty"`

	// MemoryLimit is the memory limit the build ran out of, a Kubernetes
	// quantity ("8G"); set with OOMKilled.
	// +optional
	// +kubebuilder:validation:MaxLength=32
	MemoryLimit string `json:"memoryLimit,omitempty"`

	// ExitCode is the non-zero exit status of a failed build (w6/396): the
	// build command's or Dockerfile step's that BuildKit reports, 137 for a
	// build the kernel killed for memory or bex stopped at its time limit,
	// or another exit of the failing phase that is none of bex's reserved
	// codes. Nil when the build recorded none. bex-api reports it as Render's
	// build_ended and deploy_ended reason.failure.nonZeroExit.
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`
}

// RegistryWaitStatus records a release waiting on an image registry that does
// not answer its metadata read (w4/692). The wait retries within a bound; past
// it the release fails over the serving one, as Render fails a deploy whose
// image "is no longer available or reachable".
type RegistryWaitStatus struct {
	// Generation is the release generation that waits.
	Generation int64 `json:"generation"`

	// Since is when that generation's read first failed.
	Since metav1.Time `json:"since"`
}

// Causes of a build hold (BuildHoldStatus.Cause).
const (
	// BuildHoldAdmission: the build admission ceiling is full.
	BuildHoldAdmission = "admission"
	// BuildHoldDatastore: a linked datastore is still being created.
	BuildHoldDatastore = "datastore"
)

// BuildHoldStatus records a release whose source build has not been dispatched
// yet (w6/m306, docs/ADR060 §D5). A tenant sees the hold as a deploy sitting
// `queued`, but no build Job exists, so nothing in the build plane can measure
// it: the operator keeps the start here, where a manager restart cannot lose it.
type BuildHoldStatus struct {
	// Generation is the release generation that is held.
	Generation int64 `json:"generation"`

	// Since is when that generation first entered the hold.
	Since metav1.Time `json:"since"`

	// Cause is the latest reason for the hold: admission or datastore.
	// +kubebuilder:validation:Enum=admission;datastore
	Cause string `json:"cause"`
}

// MaxInstanceExits bounds AppStatus.InstanceExits.
const MaxInstanceExits = 10

// EvictionMessageMaxLength bounds InstanceExit.EvictionMessage and
// RolloutFailureStatus.EvictionMessage. The kubelet's eviction messages are
// under 200 characters, a node-pressure one with its figures included.
const EvictionMessageMaxLength = 256

// BoundEvictionMessage is message cut to EvictionMessageMaxLength bytes on a
// character boundary.
func BoundEvictionMessage(message string) string {
	return boundUTF8(message, EvictionMessageMaxLength)
}

// InstanceExit is one exit of a serving instance's app container, or the
// instance's eviction. Instance and RestartCount together identify it.
type InstanceExit struct {
	// Instance is the pod whose app container exited.
	Instance string `json:"instance"`

	// RestartCount is the container's restart count once it had restarted
	// after this exit. An evicted instance is not restarted: its eviction
	// carries the count its next run would have had.
	RestartCount int32 `json:"restartCount"`

	// ExitCode is the status the process exited with; 0 is a process that
	// ended on its own, which a service never should.
	ExitCode int32 `json:"exitCode"`

	// OOMKilled is true when the kernel killed the container for exceeding
	// its memory limit.
	// +optional
	OOMKilled bool `json:"oomKilled,omitempty"`

	// AfterUnready is true when the instance had already stopped being ready
	// before its process exited. The exit is then not what took the instance
	// down: the platform restarts an instance that keeps failing its health
	// check, and a crash loop's later exits follow its first. bex-api records
	// no Instance Failed event for such an exit; the outage has its own.
	// +optional
	AfterUnready bool `json:"afterUnready,omitempty"`

	// Unhealthy is true when the kubelet restarted an instance that had been
	// serving because its health check kept failing (w5/m816): Render's
	// "If an instance fails consecutive health checks for 60 seconds, Render
	// automatically restarts the instance". ExitCode is the process's answer
	// to that restart, 137 or 143 included. Such an exit always follows the
	// outage (AfterUnready), and bex-api still records it, naming the
	// instance, unless the whole service was already down.
	// +optional
	Unhealthy bool `json:"unhealthy,omitempty"`

	// HealthCheckResult is what the failing health check last got back
	// before an Unhealthy restart, in Render's words ("HTTP health check
	// failed with status code 503"); empty when the kubelet recorded none.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	HealthCheckResult string `json:"healthCheckResult,omitempty"`

	// Evicted is true when the kubelet evicted the instance (pod phase
	// Failed, reason Evicted, w10/m780), most often for writing past its
	// ephemeral-storage limit, rather than its process exiting. ExitCode is
	// then 0 and says nothing: the kubelet killed the process.
	// +optional
	Evicted bool `json:"evicted,omitempty"`

	// EvictionMessage is the kubelet's message for an eviction ("Pod
	// ephemeral local storage usage exceeds the total limit of containers
	// 1Gi."), which bex-api words as Render's evictionReason.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	EvictionMessage string `json:"evictionMessage,omitempty"`

	// FinishedAt is when the container exited, or when the instance was
	// evicted.
	FinishedAt metav1.Time `json:"finishedAt"`
}

// StoredImagesStatus is one reading of an App's repository in the in-cluster
// registry.
type StoredImagesStatus struct {
	// Generation is the serving release's generation when the repository was
	// read. A reading says nothing about a build made after it: only a deploy
	// of this generation or an earlier one can be missing from Digests because
	// retention removed it.
	// +optional
	Generation int64 `json:"generation,omitempty"`

	// Digests are the manifest digests ("sha256:…") the repository's tags
	// point at, sorted. A deploy's build is stored when its digest is here.
	// +optional
	// +listType=set
	// +kubebuilder:validation:MaxItems=64
	Digests []string `json:"digests,omitempty"`
}

// HoldsImage reports whether image, a reference pinned by digest, is among the
// stored manifests. An unpinned reference is never held: it names no build.
func (s *StoredImagesStatus) HoldsImage(image string) bool {
	_, digest, pinned := strings.Cut(image, "@")
	return s != nil && pinned && slices.Contains(s.Digests, digest)
}

// Dropped reports that this reading proves the registry no longer holds image,
// which the release of generation ran. It proves nothing of what it does not
// cover: no reading yet, a release newer than the reading or with no
// generation, an unpinned image. The caller knows whether image is of the
// App's own repository, the only one that was read.
func (s *StoredImagesStatus) Dropped(image string, generation int64) bool {
	return s != nil && strings.Contains(image, "@") && generation > 0 && generation <= s.Generation && !s.HoldsImage(image)
}

// ImageDigestStatus is the digest of the image a serving release's app
// container runs (w8/m122): Render's deploy image.sha, "the SHA that the image
// reference was resolved to". It is the digest the reference itself pins or,
// for a tag, the one the kubelet reports in a Ready current-revision pod's
// imageID once the release first serves. It is never carried from one release
// to the next.
type ImageDigestStatus struct {
	// Generation is the release generation that ran Digest.
	Generation int64 `json:"generation"`

	// Digest is the content digest, "sha256:<64 hex>".
	Digest string `json:"digest"`
}

// ImageCheckStatus is the last answer of the periodic check that the registry
// still serves the image a running image-backed service runs (w4/m671). It
// keeps the check's schedule across manager restarts; the outcome is
// ConditionImageAvailable.
type ImageCheckStatus struct {
	// Image is the reference checked: status.image when the registry answered.
	Image string `json:"image"`

	// CheckedAt is when the registry last gave the check a conclusive answer.
	CheckedAt metav1.Time `json:"checkedAt"`

	// Refusals counts the consecutive checks the registry answered not found
	// or refused (401, 403, 404); an answer that served the image resets it.
	// +optional
	Refusals int32 `json:"refusals,omitempty"`
}

// Who writes a release's clone lines, Render's `==> Cloning from <url>` and
// `==> Checking out commit <sha> in branch <branch>` (CloneLinesStatus.Writer,
// w6/m771).
const (
	// CloneLinesBuild: the build Job's clone step writes them as it clones.
	CloneLinesBuild = "build"
	// CloneLinesNarration: a static site's direct publish clones the
	// release. No build log carries the publish Job's output, so the deploy
	// log writes them from the deploy's own repository, branch and commit.
	CloneLinesNarration = "narration"
)

// CloneLinesStatus is how the operator cloned one release's source (w6/m771):
// a build Job whose clone step writes Render's clone lines, or a direct static
// publish. bex-api copies it onto the release's deploy row, and the deploy log
// then writes no `==> Building from` line of its own. A release an older
// operator built has no record, and its deploy keeps the line.
type CloneLinesStatus struct {
	// Generation is the release generation the record belongs to.
	Generation int64 `json:"generation"`

	// Writer is CloneLinesBuild or CloneLinesNarration.
	// +kubebuilder:validation:Enum=build;narration
	Writer string `json:"writer"`

	// AccessLost reports that the release's clone Secret carried
	// CloneAccessLost (w6/223): the workspace's GitHub installation no longer
	// grants a repository the service was connected through. A direct static
	// publish's deploy log then writes Render's lost-access notice before
	// `==> Cloning from`, also once a build takes the release over (StartedAt).
	// +optional
	AccessLost bool `json:"accessLost,omitempty"`

	// StartedAt is when a direct static publish's clone step started, in whole
	// seconds as the kubelet reports it (w6/225). Unset until the publish
	// Job's clone container has started, and unset for builds whose own clone
	// step writes every line. The deploy log writes `==> Cloning from` (and any
	// lost-access notice before it) at this moment. A build that took the
	// release over from a direct publish (status.installHandover) keeps it, and
	// its own clone writes only the lines after those (w3-routine/259).
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// CheckedOutAt is when a direct static publish's clone step checked out
	// the commit, in whole seconds as the kubelet reports it (w6/225). Unset
	// until the clone checked the commit out (exited 0 or reached a post-
	// checkout directory check), and unset for builds. The deploy log stamps
	// `==> Checking out commit` (and `==> Empty build command; skipping
	// build`) at this moment.
	// +optional
	CheckedOutAt *metav1.Time `json:"checkedOutAt,omitempty"`

	// CheckoutOutput is what git printed as a direct static publish's clone
	// step checked out the commit, recorded with CheckedOutAt from a clone
	// that exited 0 (w41/034): its `Updating files` and `Filtering content`
	// meters, each one line of git's updates ending in carriage returns, which
	// git draws once a step has run for two seconds, as while a repository's
	// Git LFS files download. The deploy log writes each line between `==>
	// Cloning from` and `==> Checking out commit`, where a build's clone step
	// prints them. Empty for builds and when git drew no meter.
	// +kubebuilder:validation:MaxLength=4096
	// +optional
	CheckoutOutput string `json:"checkoutOutput,omitempty"`
}

// Why a static publish left a file out (UnpublishedFile.Reason,
// w8-routine/m988): the static-site store cannot name its object key (the
// first three; the operator's publish steps share the rule,
// identity.StaticKeyFault), or it holds nothing the upload could store
// (w8-routine/489). The same words as identity.UnpublishedReasons.
const (
	// UnpublishedNotUTF8: the file's name is not UTF-8.
	UnpublishedNotUTF8 = "notUTF8"
	// UnpublishedLineFeed: the file's name holds a line feed.
	UnpublishedLineFeed = "lineFeed"
	// UnpublishedTooLong: the file's object key passes the store's 1,024
	// bytes, its revision prefix counted.
	UnpublishedTooLong = "tooLong"
	// UnpublishedNotRegular: the entry is a FIFO, socket or device.
	UnpublishedNotRegular = "notRegular"
	// UnpublishedUnreadable: the file or directory cannot be read.
	UnpublishedUnreadable = "unreadable"
)

// UnpublishedFilesStatus is what one static release's publish left out
// (w8-routine/m988): a file the static-site store cannot name, which no
// visitor could reach, or an entry with nothing to store, so the site goes
// live without it. bex-api copies it onto the release's deploy row, whose
// log names each file.
type UnpublishedFilesStatus struct {
	// Generation is the release generation the publish was for.
	Generation int64 `json:"generation"`

	// Files are the files left out, in the order the publish walked them, as
	// many as the upload's report holds (identity.MaxUnpublishedFiles).
	// +kubebuilder:validation:MaxItems=64
	// +optional
	Files []UnpublishedFile `json:"files,omitempty"`

	// More counts the files left out that Files has no room for.
	// +kubebuilder:validation:Minimum=0
	// +optional
	More int32 `json:"more,omitempty"`
}

// UnpublishedFile is one file, or one directory with everything in it, that a
// static publish left out (w8-routine/m988).
type UnpublishedFile struct {
	// Path is the file's path under the publish directory as the deploy log
	// writes it: each byte that is not UTF-8 and each control character as
	// \xNN, a long path cut in its middle, and a directory's ending in "/".
	// +kubebuilder:validation:MaxLength=512
	Path string `json:"path"`

	// Reason is UnpublishedNotUTF8, UnpublishedLineFeed, UnpublishedTooLong,
	// UnpublishedNotRegular or UnpublishedUnreadable.
	// +kubebuilder:validation:Enum=notUTF8;lineFeed;tooLong;notRegular;unreadable
	Reason string `json:"reason"`
}

// InstallHandoverStatus records a release whose static site the direct
// publish handed to the native static build (w6/m786): the site has no build
// command, and its clone found a package.json or a Gemfile in its root
// directory. Render installs such a site's dependencies before it publishes,
// so the release builds natively with no build command, which installs them.
type InstallHandoverStatus struct {
	// Generation is the release generation that was handed over.
	Generation int64 `json:"generation"`

	// CloneStartedAt is when the direct publish's clone started, where the
	// release's build began. A build that fails reports its window from it.
	// +optional
	CloneStartedAt *metav1.Time `json:"cloneStartedAt,omitempty"`
}

// MaxReleaseRolloutAppStarts bounds ReleaseRolloutStatus.AppStarts.
const MaxReleaseRolloutAppStarts = 10

// ReleaseRolloutStatus is what the operator saw of one release's rollout
// (w32/m560): when it first wrote the release's serving pod template, each
// start of the release's app container while the rollout ran, the start
// command that container launched on a native image, whether that image names
// the command itself (w32/m575), and the WEB_CONCURRENCY default it got.
// bex-api copies it onto the release's deploy row, and the deploy log
// narrates it as Render's does: `==> Deploying...`, `==> Setting
// WEB_CONCURRENCY=N by default…` and, unless the instance writes it,
// `==> Running '<command>'`. A static site gets none. A cron job runs no
// instance at deploy, so its record holds the start alone, when the operator
// first applied the release's CronJob template (w6/394).
type ReleaseRolloutStatus struct {
	// Generation is the release generation whose rollout this is. A newer
	// release's rollout replaces the record.
	Generation int64 `json:"generation"`

	// StartedAt is when the operator first wrote the release's serving pod
	// template, after its build and any pre-deploy step. Microseconds, so it
	// sorts after the build's own last line. A resync, a cancel's revert and
	// a survivor's redispatch never move it.
	StartedAt metav1.MicroTime `json:"startedAt"`

	// AppStarts are the starts of the release's app container on its pods
	// while the rollout ran, oldest first, at most
	// MaxReleaseRolloutAppStarts: the first start, then one per restart.
	// Whole seconds, as the kubelet reports them. Nothing is added once the
	// release serves, fails or is replaced.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	AppStarts []metav1.Time `json:"appStarts,omitempty"`

	// AppRestarts are the restarts among AppStarts, oldest first, at most
	// MaxReleaseRolloutAppStarts: each start of the app container after its
	// first run on the same pod, with that pod (w6/m772). The deploy log
	// writes Render's `==> Instance <instance id> restarted` at each. A record
	// written before the field existed has none and writes no such line.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	AppRestarts []ReleaseRolloutRestart `json:"appRestarts,omitempty"`

	// Command is the start command the release's app container launched on a
	// native image, as configured ($PORT unexpanded); empty for any other
	// launch (a Docker image, with or without a Docker Command, a prebuilt
	// image, or the image's own command).
	// +optional
	Command string `json:"command,omitempty"`

	// WebConcurrency is the WEB_CONCURRENCY default the app container got
	// (a web or private service created after the default shipped, which sets
	// no value of its own); zero for none.
	// +optional
	WebConcurrency int32 `json:"webConcurrency,omitempty"`

	// InstanceAnnounces reports that the release's app container writes
	// `==> Running '<Command>'` itself at each start: its image's native-init
	// does (ImageRevisionStatus.NativeInitAnnounces, w32/m575). The deploy log
	// then narrates no copy of its own. False for a release on an image built
	// before that native-init, whose log keeps the narrated line, and for
	// every launch with no Command. Decided with the record's start and never
	// moved.
	// +optional
	InstanceAnnounces bool `json:"instanceAnnounces,omitempty"`

	// FirstExit is the earliest non-OOM exit of the release's app container
	// while the rollout ran (w32/m591). Whole seconds, as the kubelet reports
	// them. Once recorded, a later restart's exit never overwrites it; only a
	// strictly earlier termination seen out of order across pods replaces it,
	// and a newer release's rollout replaces the whole ReleaseRolloutStatus.
	// +optional
	FirstExit *ReleaseRolloutExitStatus `json:"firstExit,omitempty"`
}

// RollbackRuntimeStatus is the operator's native-base decision for one
// rollback release (w35/m1080).
type RollbackRuntimeStatus struct {
	// Generation is the release generation this decision belongs to.
	Generation int64 `json:"generation"`

	// Message is the tenant-safe deploy-log line stating which native runtime
	// base the rollback ran on, or why it kept the target deploy's image.
	// +optional
	Message string `json:"message,omitempty"`
}

// ReleaseRolloutRestart is one restart of a release's app container while its
// rollout ran (w6/m772): the run's start, the pod it restarted on, and when
// the operator first observed that restart (w6/227).
type ReleaseRolloutRestart struct {
	// StartedAt is when the restarted run started, in whole seconds as the
	// kubelet reports it; the same moment AppStarts records.
	StartedAt metav1.Time `json:"startedAt"`

	// Instance is the pod whose app container restarted. bex-api names it by
	// the pod's public instance id.
	// +kubebuilder:validation:MaxLength=253
	Instance string `json:"instance"`

	// ObservedAt is when the operator first saw this restart, in microseconds
	// (w6/227). Render stamps `==> Instance <id> restarted` when its platform
	// notices the restart, up to half a second after the run starts, so the
	// deploy log stamps the line at ObservedAt when set rather than at
	// kubelet's whole-second StartedAt. Unset on a record an older operator
	// wrote, which keeps StartedAt.
	// +optional
	ObservedAt *metav1.MicroTime `json:"observedAt,omitempty"`
}

// ReleaseRolloutExitStatus is the first non-OOM exit of a release's app
// container while its rollout ran (w32/m591). Render's deploy log places a
// failed deploy's single `==> Exited with status N` and troubleshooting line
// right after the start command's first exit rather than at the deploy's close
// after later restarts.
type ReleaseRolloutExitStatus struct {
	// FinishedAt is when that first non-OOM termination ended, in whole
	// seconds as the kubelet reports it.
	FinishedAt metav1.Time `json:"finishedAt"`

	// ExitCode is the exit status of that first non-OOM termination. Zero is a
	// clean exit during startup, which a service must not make (w8/383), and
	// is preserved as 0.
	ExitCode int32 `json:"exitCode"`
}

// HealthCheckFailureMaxLength bounds HealthCheckFailureStatus.Message. A
// result in Render's words is under 100 characters, a dial error's included.
const HealthCheckFailureMaxLength = 256

// BoundHealthCheckFailure is message cut to HealthCheckFailureMaxLength bytes
// on a character boundary.
func BoundHealthCheckFailure(message string) string {
	return boundUTF8(message, HealthCheckFailureMaxLength)
}

// boundUTF8 is s as a text row can store it (valid UTF-8, no NUL), cut to
// max bytes on a character boundary. The unstorable bytes drop before the
// cut at any length: a text under the cap kept them, and a text over it
// kept the NUL, so a health-check result or eviction message quoting one
// failed its fact's insert (SQLSTATE 22021) on every pass.
func boundUTF8(s string, max int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	if len(s) <= max {
		return s
	}
	cut := max
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// HealthCheckFailureStatus is what the failing health check of one of the
// App's instances last got back (w6/m634), read from the kubelet's Unhealthy
// event for that instance when Ready names it HealthCheckFailing.
type HealthCheckFailureStatus struct {
	// Instance is the pod whose check failed.
	// +kubebuilder:validation:MaxLength=253
	Instance string `json:"instance"`

	// Message is the check's result in Render's words: "HTTP health check
	// failed with status code 503", "HTTP health check failed (timed out
	// after 5 seconds)", or what a connect got back ("… connect: connection
	// refused", "… i/o timeout").
	// +kubebuilder:validation:MaxLength=256
	Message string `json:"message"`
}

// RolloutFailureStatus is the structured cause of a failed rollout (w8/m146):
// the app container's last exit, read from a current-revision pod, and the
// rollout budget when the deadline ended it. The operator records the exit as
// soon as Ready says the release crash-loops, and again when it settles the
// rollout, so an exit alone does not say the rollout has failed.
type RolloutFailureStatus struct {
	// Generation is the release generation whose rollout failed, or is
	// crash-looping.
	Generation int64 `json:"generation"`

	// ExitCode is the app container's last exit code, if it exited. Zero is a
	// clean exit during startup, which a service must not make (w8/383).
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`

	// OOMKilled is true when the kernel killed the container for exceeding
	// its memory limit.
	// +optional
	OOMKilled bool `json:"oomKilled,omitempty"`

	// TimedOutSeconds is the rollout budget the release ran out of; zero when
	// the rollout failed before its deadline (a startup crash).
	// +optional
	TimedOutSeconds int32 `json:"timedOutSeconds,omitempty"`

	// Evicted is true when the kubelet evicted a pod of the release while it
	// rolled out (w10/m780); ExitCode is then not recorded, as the kubelet
	// killed the process.
	// +optional
	Evicted bool `json:"evicted,omitempty"`

	// EvictionMessage is the kubelet's message for that eviction, which
	// bex-api words as Render's evictionReason.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	EvictionMessage string `json:"evictionMessage,omitempty"`
}

const (
	AutoscalingTransitionStarted = "Started"
	AutoscalingTransitionEnded   = "Ended"

	PlatformRedeployStateStarted = "Started"
	PlatformRedeployStateEnded   = "Ended"

	PlatformRedeployTriggerNodeReplacement   = "node_replacement"
	PlatformRedeployTriggerNodeConsolidation = "node_consolidation"
)

// PlatformRedeployStatus is the typed, mechanism-only handoff for one
// drain-guard zero-downtime handover off a node about to be replaced or
// consolidated. The backend observes it through the App status subresource and
// persists zero_downtime_redeploy_started/_ended facts; the operator remains
// database-free.
type PlatformRedeployStatus struct {
	// TransitionID is stable for the lifetime of this handover, keyed on the
	// evacuated node and the Deployment generation that carried the change.
	// +required
	TransitionID string `json:"transitionId"`
	// Node is the drained node's name (the drain-guard.bex.co/evacuated-from
	// pod-template annotation value).
	// +required
	Node string `json:"node"`
	// Generation is the Deployment generation that carried this evacuation
	// annotation value.
	// +required
	Generation int64 `json:"generation"`
	// Trigger classifies why the node was vacated: node_replacement (CAPI
	// Machine deletion) or node_consolidation (Cluster Autoscaler scale-down).
	// +kubebuilder:validation:Enum=node_replacement;node_consolidation
	// +required
	Trigger string `json:"trigger"`
	// State is Started while the replacement rolls out and Ended once the
	// rollout of Generation completes or the old pod is gone after hold expiry.
	// +kubebuilder:validation:Enum=Started;Ended
	// +required
	State string `json:"state"`
	// +required
	StartedAt string `json:"startedAt"`
	// +optional
	FinishedAt string `json:"finishedAt,omitempty"`
}

// AutoscalingStatus is the typed, mechanism-only handoff for one autoscaler
// replica transition. The backend observes it through the App status
// subresource and persists activity; the operator remains database-free.
type AutoscalingStatus struct {
	// TransitionID is stable for the lifetime of this from/to edge.
	// +required
	TransitionID string `json:"transitionId"`
	// +required
	FromReplicas int32 `json:"fromReplicas"`
	// +required
	ToReplicas int32 `json:"toReplicas"`
	// State is Started while the Deployment converges and Ended once the target
	// replica count is ready.
	// +kubebuilder:validation:Enum=Started;Ended
	// +required
	State string `json:"state"`
	// +required
	StartedAt string `json:"startedAt"`
	// +optional
	FinishedAt string `json:"finishedAt,omitempty"`
	// CurrentCPU and TargetCPU record the autoscaler's observed average CPU
	// utilization percentage (rounded integer) and configured target when a
	// utilization-driven scale transition began; omitted when no CPU target
	// was evaluated or on bounds-only transitions (w33/m752).
	// +optional
	CurrentCPU *int32 `json:"currentCPU,omitempty"`
	// +optional
	TargetCPU *int32 `json:"targetCPU,omitempty"`
	// CurrentMemory and TargetMemory record the autoscaler's observed average
	// memory utilization percentage (rounded integer) and configured target
	// when a utilization-driven scale transition began; omitted when no memory
	// target was evaluated or on bounds-only transitions (w33/m752).
	// +optional
	CurrentMemory *int32 `json:"currentMemory,omitempty"`
	// +optional
	TargetMemory *int32 `json:"targetMemory,omitempty"`
}

// PendingAutoscalingSupersessions returns the completed transitions that
// still need to be stored. The acknowledgment covers every entry up to the
// named transition, in the order the operator appended them.
func (a *App) PendingAutoscalingSupersessions() []AutoscalingStatus {
	transitions := a.Status.SupersededAutoscaling
	observed := a.Annotations[AnnotationAutoscalingObserved]
	if i := slices.IndexFunc(transitions, func(t AutoscalingStatus) bool { return t.TransitionID == observed }); i >= 0 {
		return transitions[i+1:]
	}
	return transitions
}

// DiskStatus is the observed state of a service's persistent disk. It carries
// the same three sizes the managed datastores report, for the same reason: the
// request the operator has accepted, the spec value that request came from, and
// the capacity the volume actually has — which trails the other two while a
// grow is still being applied.
type DiskStatus struct {
	// AllocatedSizeGB is the grow-only PVC request the operator has accepted.
	// It is the high-water mark, so it never drops even if a spec were rolled
	// back by some path other than the (refused) shrink.
	// +optional
	AllocatedSizeGB int32 `json:"allocatedSizeGB,omitempty"`

	// ObservedSizeGB is the spec.disk.sizeGB value the grow-only reconciler last
	// accepted, which is what distinguishes a genuine new shrink attempt from an
	// unchanged spec whose allocation has since grown past it.
	// +optional
	ObservedSizeGB int32 `json:"observedSizeGB,omitempty"`

	// CapacityGB is the capacity most recently observed on the PVC. While it
	// trails AllocatedSizeGB the DiskReady condition explains the in-progress
	// resize.
	// +optional
	CapacityGB int32 `json:"capacityGB,omitempty"`

	// Owner caches the resolved runtime UID and GID of the service's image for
	// initializing a newly created disk's mount root (ADR082 § D3, w6/m716).
	// +optional
	Owner *DiskOwnerStatus `json:"owner,omitempty"`
}

// DiskOwnerStatus is the resolved numeric runtime identity of a disk-bearing
// service's image, cached per image and release revision so the operator does
// not re-read image metadata on every reconcile.
type DiskOwnerStatus struct {
	// Image is the image reference whose runtime user was resolved.
	Image string `json:"image"`
	// Revision is the release revision that resolved it, so a mutable tag
	// re-resolves on the next deploy.
	// +optional
	Revision string `json:"revision,omitempty"`
	// UID is the image's resolved numeric user id (0 for root).
	// +kubebuilder:validation:Minimum=0
	UID int64 `json:"uid"`
	// GID is the image's resolved numeric group id.
	// +kubebuilder:validation:Minimum=0
	GID int64 `json:"gid"`
}

// ImageRevisionStatus is the commit one image was built from, and whether its
// native-init names each command it starts.
type ImageRevisionStatus struct {
	// Image is the reference the commit was read for.
	Image string `json:"image"`
	// Commit is the image's org.opencontainers.image.revision label; empty
	// when the image carries none.
	// +optional
	// +kubebuilder:validation:MaxLength=64
	Commit string `json:"commit,omitempty"`
	// NativeInitAnnounces reports that the image carries a native build's
	// co.bex.native-init.announces label: its native-init writes Render's
	// `==> Running '<command>'` each time it starts a command (w32/m575).
	// False for every image built before that native-init, and for a read
	// an older operator cached.
	// +optional
	NativeInitAnnounces bool `json:"nativeInitAnnounces,omitempty"`
}

// AppStatus is the observed state of a App.
// Why saved configuration differs from the serving release
// (status.undeployedChangesReason, w4/414).
const (
	UndeployedReasonSaved             = "saved"
	UndeployedReasonImageOverride     = "image_override"
	UndeployedReasonHistoricalRelease = "historical_release"
)

type AppStatus struct {
	// ImageNetwork is the verified private port set for the candidate image.
	// +optional
	ImageNetwork *ImageNetworkStatus `json:"imageNetwork,omitempty"`

	// VerifiedImage caches the prebuilt external image resolved and verified
	// before dispatch for a service that does not run image port discovery
	// (background worker, cron job, or configured-port web/private service,
	// w4/754), so one release reads its manifest once and pulls the exact
	// digest whose compressed size was checked.
	// +optional
	VerifiedImage *VerifiedImageStatus `json:"verifiedImage,omitempty"`

	// EnvPort is the port a service's own PORT environment variable selected
	// (Render lets a service set PORT; w5/m149):
	// the operator serves, routes and probes on it instead of spec.port. Zero
	// means the service sets no valid PORT and spec.port applies.
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=65535
	EnvPort int32 `json:"envPort,omitempty"`

	// DetectedPort is the one TCP port a web or private service's process was
	// found listening on when its health check failed on the default port
	// (Render "is usually able to detect and use" a port other than PORT,
	// w8/177, and serves a private service on any port it binds, w8/m504).
	// While it is set and neither spec.port nor a PORT variable names a port,
	// the operator serves, routes and probes on it. Zero means nothing was
	// detected.
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=65535
	DetectedPort int32 `json:"detectedPort,omitempty"`

	// DetectedPortSource is the source of the release DetectedPort was found
	// on: a prebuilt image ("image") or a Git build ("build"). A release from
	// the other source runs another program, so it is probed on its own port
	// first, as a new service is, and it drops the detection once it serves
	// (w32/065). Empty for a detection recorded before w32/065 or on a Restart
	// or rollback, which every release keeps.
	// +optional
	// +kubebuilder:validation:Enum=image;build
	DetectedPortSource string `json:"detectedPortSource,omitempty"`

	// RuntimePorts is the TCP listeners a web or private service's instances
	// were found accepting connections on, from outside the pod (Render
	// publishes any port a service binds on its private network; w3/m273,
	// w3/m276). The ones its configured or declared ports lack are published
	// on its stable Services and in openPorts (App.RuntimeOnlyPorts); once its
	// release is scanned, openPorts leaves out a declared port nothing binds.
	// +optional
	RuntimePorts *RuntimePortsStatus `json:"runtimePorts,omitempty"`

	// ImageRevision caches the commit the serving image was built from, read
	// once per image from its OCI revision label, so the projection can set
	// Render's RENDER_GIT_COMMIT without a registry read every pass (w5/m148).
	// +optional
	ImageRevision *ImageRevisionStatus `json:"imageRevision,omitempty"`
	// ServingNetwork retains the active release's ports while a candidate starts.
	// +optional
	ServingNetwork *ImageNetworkStatus `json:"servingNetwork,omitempty"`
	// PriorServingNetwork is the network a rollout replaced when it moved
	// routing to its first ready pod before completing: a port change (w4/428)
	// or a web image change (w4/m320). While it is set the Services pin the new
	// revision, the old pods' ports stay aliased until they are gone, and a
	// canceled or failed rollout restores it. A canceled web image release
	// also records the served network here, to keep the served pin until its
	// rollback completes.
	// +optional
	PriorServingNetwork *ImageNetworkStatus `json:"priorServingNetwork,omitempty"`
	// Phase is the high-level lifecycle state.
	// +optional
	Phase AppPhase `json:"phase,omitempty"`

	// PreDeploy is the outcome of the pre-deploy command for the revision the
	// operator is currently rolling out, or for a canceled release whose step was
	// left to finish (nil when no pre-deploy step is configured or none has run
	// yet). See spec.preDeployCommand.
	// +optional
	PreDeploy *PreDeployStatus `json:"preDeploy,omitempty"`

	// InitialDeployHookCompleted records that spec.initialDeployHook ran to
	// success, so no later release selects it again. Set only by the operator.
	// +optional
	InitialDeployHookCompleted bool `json:"initialDeployHookCompleted,omitempty"`

	// InitialDeployHook is the latest run of spec.initialDeployHook, in the
	// pre-deploy step's shape: its Job, the release generation that was live
	// when it started, and how it ended. It is separate from preDeploy because
	// the hook runs after that release's rollout and never gates or fails a
	// deploy (w33/m435). Nil until the hook first starts.
	// +optional
	InitialDeployHook *PreDeployStatus `json:"initialDeployHook,omitempty"`

	// BuildRun is the execution window of the most recent terminal source
	// build, read off the build Job's own status timestamps (w6/m123). It is
	// the failure path's timing truth: a build that fails between two bex-api
	// resync passes is first observed already-terminal, and without this record
	// the deploy row's started_at would be stamped at observation time —
	// collapsing a minute-long build into a microsecond. bex-api reads it (via
	// its Generation attribution, like status.preDeploy) to stamp the failed
	// deploy row's real start. A succeeded build's window ends at its image
	// push, where bex-api dates its build_ended (w33/m569); a static site's
	// build ends with its publish and records none. Nil when no terminal build
	// has been observed or the Job's timestamps were unavailable.
	// +optional
	BuildRun *BuildRunStatus `json:"buildRun,omitempty"`

	// BuildHold is the current release's build while it waits to be
	// dispatched; nil once its build Job exists or when nothing is held.
	// +optional
	BuildHold *BuildHoldStatus `json:"buildHold,omitempty"`

	// RegistryWait is when the current release's image metadata read first
	// failed transiently (a network error, 5xx or 429), so the wait is bounded
	// across manager restarts (w4/692); nil once the read answers.
	// +optional
	RegistryWait *RegistryWaitStatus `json:"registryWait,omitempty"`

	// Autoscaling is the latest autoscaler-driven replica transition. Manual
	// Scale changes never populate it.
	// +optional
	Autoscaling *AutoscalingStatus `json:"autoscaling,omitempty"`

	// SupersededAutoscaling retains prior transitions when a replacement would
	// otherwise overwrite their completed status before the control plane sees it.
	// +optional
	// +kubebuilder:validation:MaxItems=64
	SupersededAutoscaling []AutoscalingStatus `json:"supersededAutoscaling,omitempty"`

	// RunningReplicas is the active Deployment's live ready replica count for
	// instance-bearing services (web_service, private_service, background_worker):
	// 0 when parked/suspended/hibernated or before a release has served, the
	// Deployment's live ready count while serving (including autoscaled pods),
	// and nil for types without long-running replicas (static_site, cron_job,
	// build_source) or pre-rollout CRs (w10/m802).
	// +optional
	// +kubebuilder:validation:Minimum=0
	RunningReplicas *int32 `json:"runningReplicas,omitempty"`

	// PlatformRedeploy is the latest drain-guard handover transition, mirrored
	// by the backend into zero_downtime_redeploy_started/_ended event facts
	// (w4/m504).
	// +optional
	PlatformRedeploy *PlatformRedeployStatus `json:"platformRedeploy,omitempty"`

	// Disk is the observed state of the attached persistent disk; nil when
	// spec.disk is unset. See the DiskReady condition for why a size is still
	// converging.
	// +optional
	Disk *DiskStatus `json:"disk,omitempty"`

	// Runs is the recent run history of a cron_job (newest first), populated from
	// the Jobs the CronJob schedule and one-off RunAt triggers create. Empty for
	// every other service type.
	// +optional
	Runs []CronRun `json:"runs,omitempty"`

	// LastSuccessfulRunAt is the FinishedAt (RFC3339) of the newest Succeeded
	// run the operator has observed. Unlike Runs it survives bounded history
	// eviction, so a cron_job's last success stays known through any number of
	// later failures (Render's cronJobDetails.lastSuccessfulRunAt, w3/m366).
	// +optional
	LastSuccessfulRunAt string `json:"lastSuccessfulRunAt,omitempty"`

	// ManualRunHandledAt is the exact spec.runAt token whose Job has been
	// materialized or whose cancellation has been accepted. It survives bounded
	// run-history eviction and Job deletion, preventing the same intent from
	// executing again. This acknowledges handling, not a terminal run outcome.
	// +optional
	ManualRunHandledAt string `json:"manualRunHandledAt,omitempty"`

	// CancelRunRecorded is the spec.cancelRun (name@requestedAt) whose
	// Unmaterialized run the operator has recorded Canceled in Runs, so a
	// record evicted from bounded history is never added back (w4/m300). Kept
	// alongside CancelRunsRecorded for rolling compatibility.
	// +optional
	CancelRunRecorded string `json:"cancelRunRecorded,omitempty"`

	// CancelRunsRecorded lists each spec.cancelRun / spec.cancelRuns token
	// (name@requestedAt) whose Unmaterialized run the operator has recorded
	// Canceled in Runs, so entries evicted from bounded history are never added
	// back (w22/m847). Pruned to active tokens still present in spec.
	// +optional
	// +kubebuilder:validation:MaxItems=32
	CancelRunsRecorded []string `json:"cancelRunsRecorded,omitempty"`

	// URL is the canonical serving URL (first effective host).
	// +optional
	URL string `json:"url,omitempty"`

	// URLs are all serving URLs when the App has multiple hosts (canonical first).
	// +optional
	URLs []string `json:"urls,omitempty"`

	// ActiveRevision currently serving traffic (e.g. "rev-5").
	// +optional
	ActiveRevision string `json:"activeRevision,omitempty"`

	// Image is the OCI image of the active revision.
	// +optional
	Image string `json:"image,omitempty"`

	// ImageDigest is the digest the serving release's app container runs,
	// attributed to that release's generation. Nil until a release serves with
	// a known digest, and for releases without a long-running app container
	// (static sites; cron jobs whose image is a tag).
	// +optional
	ImageDigest *ImageDigestStatus `json:"imageDigest,omitempty"`

	// ImageCheck is the last conclusive answer of the periodic check that the
	// registry still serves status.image, for a running web service, private
	// service or background worker whose image is outside bex's registry
	// (w4/m671). Written only by the app-image-check controller, beside
	// ConditionImageAvailable; nil until the first answer, and for every other
	// App.
	// +optional
	ImageCheck *ImageCheckStatus `json:"imageCheck,omitempty"`

	// RolloutFailure is the structured cause of a release whose rollout failed
	// (w8/m146): how its app container last exited, or the deadline it ran
	// out of. bex-api reports it as Render's deploy_ended reason.failure, and,
	// while the release still crash-loops, as the reason of the server_failed of
	// a service its rollout took down (w3-routine/289). Attributed to the
	// release generation, like ImageDigest; dropped once the release serves.
	// +optional
	RolloutFailure *RolloutFailureStatus `json:"rolloutFailure,omitempty"`

	// HealthCheckFailure is the last result of the failing health check Ready
	// names while its reason is HealthCheckFailing (w6/m634). A rollout pass
	// that stamps another Ready, and every instance passing again, clear it;
	// bex-api reads it only beside that reason, as server_failed's
	// failureReason.unhealthy.
	// +optional
	HealthCheckFailure *HealthCheckFailureStatus `json:"healthCheckFailure,omitempty"`

	// ReleaseRollout is what the operator saw of the latest release rollout
	// it started (w32/m560): its start, its app container's starts, its
	// native start command and its WEB_CONCURRENCY default. bex-api narrates
	// it in the release's deploy log. Attributed to the release generation,
	// like RolloutFailure.
	// +optional
	ReleaseRollout *ReleaseRolloutStatus `json:"releaseRollout,omitempty"`

	// CloneLines is how the operator cloned the latest release it built or
	// published from source (w6/m771): whether its build Job's clone step
	// writes Render's clone lines or a direct static publish cloned it.
	// bex-api copies it onto the release's deploy row. Attributed to the
	// release generation, like ReleaseRollout.
	// +optional
	CloneLines *CloneLinesStatus `json:"cloneLines,omitempty"`

	// RollbackRuntime records the native runtime base decision for a rollback
	// release (w35/m1080): whether the rollback rebased onto the current native
	// base or kept the target deploy's original image and why. bex-api copies
	// Message onto the deploy row for the deploy log. Attributed to the release
	// generation, like ReleaseRollout.
	// +optional
	RollbackRuntime *RollbackRuntimeStatus `json:"rollbackRuntime,omitempty"`

	// UnpublishedFiles is what the latest static release published from
	// source left out because the store cannot name it (w8-routine/m988).
	// bex-api copies it onto the release's deploy row for the deploy log.
	// Attributed to the release generation, like CloneLines; a release whose
	// publish left nothing out clears it.
	// +optional
	UnpublishedFiles *UnpublishedFilesStatus `json:"unpublishedFiles,omitempty"`

	// InstallHandover is the latest release whose direct static publish
	// handed it to the native static build to install its dependencies
	// (w6/m786). The release builds while it holds for that release's
	// generation; any other release publishes directly again.
	// +optional
	InstallHandover *InstallHandoverStatus `json:"installHandover,omitempty"`

	// ProtectedImageTag is the live-<generation> tag the operator last pushed
	// for the serving release's image in the in-cluster registry, which
	// retention keeps however many newer builds are pushed (w1/m183). Empty
	// until the first successful tag; a failed tag retries next reconcile. A
	// tag rather than a digest, so a release rolled back to an older image
	// gets a fresh live tag of its own.
	// +optional
	ProtectedImageTag string `json:"protectedImageTag,omitempty"`

	// InstanceExits are the most recent exits of the serving release's app
	// container, newest first (w8/m158). A process that crashes or is killed
	// for memory restarts in place within seconds, often before anything
	// samples the service as down, so the operator records the exit itself
	// and bex-api turns each into one Instance Failed event with its cause.
	// A release whose rollout is failing reports through RolloutFailure
	// instead.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=10
	InstanceExits []InstanceExit `json:"instanceExits,omitempty"`

	// StoredImages is what the in-cluster registry still holds for this App's
	// own repository, as the operator last read it (w8/m156). The registry
	// keeps a bounded history, so the build an old deploy ran on can be gone;
	// bex-api refuses a rollback to a build that is not listed instead of
	// accepting it and failing at the pull. Nil until the operator has read
	// the repository, and for an App whose images are not built into the
	// in-cluster registry: readers treat nil as unknown, never as empty.
	// +optional
	StoredImages *StoredImagesStatus `json:"storedImages,omitempty"`

	// ArtifactFingerprint is the operator-computed, versioned identity of the
	// source/build inputs that produced ArtifactImage (or selected a prebuilt
	// image). It lets operational spec updates reuse the resolved artifact without
	// source access. It contains a one-way digest only, never Secret contents.
	// +optional
	ArtifactFingerprint string `json:"artifactFingerprint,omitempty"`

	// ArtifactImage is the resolved OCI image for ArtifactFingerprint. It is
	// separate from Image, which remains the image of ActiveRevision while a new
	// artifact waits on pre-deploy or rollout health gates.
	// +optional
	ArtifactImage string `json:"artifactImage,omitempty"`

	// BuildCacheGeneration is the release generation of the App's latest
	// clear-cache deploy (annotation app.bex.co/clear-cache-release-generation),
	// recorded before that release's build starts, or zero. kpack reads and
	// writes a single cache tag and cannot skip restoring it, so the App's
	// buildpack cache tag is named after this generation: a clear starts a fresh
	// cache that later releases build on. The annotation goes once that release
	// builds or the next deploy supersedes it, so the operator keeps the
	// generation here (w5/m134).
	// +optional
	BuildCacheGeneration int64 `json:"buildCacheGeneration,omitempty"`

	// StaticPrefix is the object-store key prefix the currently published static
	// revision lives under, including the trailing slash (e.g. "web/rev-7/" or
	// "tea-<xid>/web/rev-7/"). Empty means the legacy "<app.Name>/<revision>/"
	// scheme so already-published sites keep serving without a republish
	// (docs/ADR074). The static-server serves from this prefix when set.
	// +optional
	StaticPrefix string `json:"staticPrefix,omitempty"`

	// ReleaseFingerprint is the operator-computed, versioned identity of the
	// artifact plus rollout inputs for the current release attempt. Operational
	// fields such as replicas, suspension, autoscaling, and routing are excluded.
	// +optional
	ReleaseFingerprint string `json:"releaseFingerprint,omitempty"`

	// ReleaseSettingsFingerprint is the saved-settings identity of the release
	// ReleaseFingerprint names, recorded when it was dispatched: its release
	// identity without the stamps a deploy or a rebuilding save writes (the
	// restart stamp, the commit). A static site's saved change waits for a
	// deploy only while its saved settings differ from these (w8/339). Empty
	// for a release an older operator dispatched.
	// +optional
	ReleaseSettingsFingerprint string `json:"releaseSettingsFingerprint,omitempty"`

	// ServedSettingsFingerprint is the ReleaseSettingsFingerprint of the static
	// publication serving now, recorded when it published. A later release that
	// fails or is canceled leaves it in place, so a static site's saved change
	// after that release is compared with what still serves (w32/053). Empty
	// for a publication an older operator recorded, and for other service
	// types.
	// +optional
	ServedSettingsFingerprint string `json:"servedSettingsFingerprint,omitempty"`

	// ReleaseGeneration is the App metadata generation that initiated the current
	// release attempt. Later operational generations retain this value, keeping
	// build/pre-deploy Jobs, pod revision labels, and deploy history attached to
	// the release that caused them.
	// +optional
	ReleaseGeneration int64 `json:"releaseGeneration,omitempty"`

	// ReleaseArtifactFingerprint is the artifact identity of the in-flight release
	// (the one whose build is running), pinned alongside ReleaseFingerprint at
	// dispatch. While a build runs, a newer push is coalesced into the pending slot
	// and the release identity stays pinned to the running build (ADR060 §D1a
	// run-to-completion); this field lets the completing build record its resolved
	// artifact with the correct fingerprint rather than the coalesced newer spec's,
	// which would otherwise make the next generation falsely reuse this image. It
	// holds a one-way digest only, never Secret contents.
	// +optional
	ReleaseArtifactFingerprint string `json:"releaseArtifactFingerprint,omitempty"`

	// ReleaseStart is when the operator dispatched a release generation: the
	// moment ReleaseGeneration moved forward to it (w4/449). It is the start of
	// a prebuilt-image deploy, which has no build window, so a release that
	// rolls out between two control-plane passes still closes with a start.
	// Stamped only on a forward move, never by a cancel's revert or a
	// survivor's redispatch, and read only when its generation is the deploy's.
	// A release held for a linked datastore or service (ReasonDatastorePending,
	// ReasonServicePending) has not started: its record has no time until it
	// leaves the wait, which is then its start (w22/073).
	// +optional
	ReleaseStart *ReleaseStart `json:"releaseStart,omitempty"`

	// ManagedOIDC is the Managed OIDC decision of the release the App runs
	// (docs/ADR116-managed-oidc.md D9): the providers whose trigger variable
	// the release sets, and whether the workspace plan let its pods mount
	// their tokens. The operator records it when it first projects a release,
	// before any of its pods exist; no providers means none was asked for.
	// bex-api mints the tokens of Mounted() and narrates Refused() in the
	// deploy log.
	// +optional
	ManagedOIDC *ManagedOIDCStatus `json:"managedOIDC,omitempty"`

	// BuildManagedOIDC is the Managed OIDC decision of the service build in
	// flight (docs/ADR116-managed-oidc.md D12, w2/m480): its generation is
	// the release being built. The operator records it before the build Job
	// exists and clears it when the build ends; bex-api mints the tokens of
	// Mounted() into ManagedOIDCBuildSecretName while the App builds.
	// Buildpack builds and Build Sources have no build token decision.
	// +optional
	BuildManagedOIDC *ManagedOIDCStatus `json:"buildManagedOIDC,omitempty"`

	// ConfigSnapshotGeneration is the release generation whose configuration
	// sources have been copied into immutable per-release Secrets (0 = none, the
	// pre-w1/m152 state and every App that has not dispatched a release since).
	//
	// It exists so the pod-template projection stays a pure function of the App:
	// when it is set the projection substitutes that generation's snapshot names,
	// and when it is zero it references the mutable `<name>-env` / `<evg-id>-env`
	// Secrets. A cancel points it back at the served release's generation.
	//
	// It records a generation only, never Secret contents. See
	// docs/ADR004-app-deployment.md §Per-release configuration snapshots for the
	// per-source (never flattened) shape, how long they are kept, and why
	// flattening would breach Kubernetes' 1 MiB Secret ceiling.
	// +optional
	ConfigSnapshotGeneration int64 `json:"configSnapshotGeneration,omitempty"`

	// UndeployedChanges reports saved configuration that differs from the serving
	// pod release, including service-local Save-only writes, cancellation and
	// historical selection. Missing historical evidence after a save is treated
	// conservatively as pending. A static site's is compared with what its build
	// read (App.StaticValuesWait), and missing evidence of that claims nothing.
	// Saved settings remain available for the next standard deploy; merely
	// selecting an identical configuration for Restart does not set the flag.
	// +optional
	UndeployedChanges bool `json:"undeployedChanges,omitempty"`

	// UndeployedChangesApplying is set with UndeployedChanges while a release
	// newer than the serving one is rolling with the saved configuration, so
	// those changes go live when it finishes and no further deploy is needed
	// (w4/m184). A Restart, rollback, cancel or failed release never sets it.
	// +optional
	UndeployedChangesApplying bool `json:"undeployedChangesApplying,omitempty"`

	// UndeployedChangesReason says WHY UndeployedChanges is set, so a reader
	// does not have to guess (w4/414): UndeployedReasonSaved for a saved
	// change a standard deploy applies, UndeployedReasonImageOverride when
	// the only difference is a per-deploy image override, and
	// UndeployedReasonHistoricalRelease when a rollback or restart serves a
	// retained release. Empty while UndeployedChanges is false.
	// +optional
	UndeployedChangesReason string `json:"undeployedChangesReason,omitempty"`

	// ServedTier is the compute plan (a spec.tier value) of the instances the
	// App runs: the tier of the pod template the operator last rolled out. A
	// plan saved through Render's Update Service waits for a deploy (w6/m609),
	// as Render's "compute plan does not change until the first successful
	// deploy after you update it", so spec.tier can name the next plan while
	// this one still runs. Billing, the Free instance hours and the edge cache
	// follow this one (App.RunningTier). Empty until the operator rolls a
	// template for the App.
	// +optional
	ServedTier string `json:"servedTier,omitempty"`

	// PendingReleaseGeneration is the newest requested release generation coalesced
	// while a release is in flight (0 = none). It is observability + SLI
	// bookkeeping: the pending spec itself remains the source of truth and is
	// picked up once the in-flight release serves or settles and the release
	// advances (ADR060 §D1a latest-pending slot).
	// +optional
	PendingReleaseGeneration int64 `json:"pendingReleaseGeneration,omitempty"`

	// SelectedReleaseGeneration is the release generation last adopted from
	// spec.releaseConfig (a Rollback or Restart), or 0. A later deploy clears
	// that selection while the release may still be rolling out; this keeps it
	// from reading as a source build the latest-pending slot would carry on the
	// saved configuration (w8/m119).
	// +optional
	SelectedReleaseGeneration int64 `json:"selectedReleaseGeneration,omitempty"`

	// SandboxID is the runtime handle of the active revision (OpenSandbox sandbox id).
	// +optional
	SandboxID string `json:"sandboxID,omitempty"`

	// Endpoint is the raw runtime target for the edge ("host:port/prefix").
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// ObservedGeneration is the .metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions represent the current state (Ready / Progressing / Degraded).
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Revision",type=string,JSONPath=`.status.activeRevision`
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.status.url`
// +kubebuilder:printcolumn:name="Repo",type=string,JSONPath=`.spec.repo`,priority=1

// App is the Schema for the services API
type App struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of App
	// +required
	Spec AppSpec `json:"spec"`

	// status defines the observed state of App
	// +optional
	Status AppStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// AppList contains a list of App
type AppList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []App `json:"items"`
}

func init() {
	SchemeBuilder.Register(&App{}, &AppList{})
}

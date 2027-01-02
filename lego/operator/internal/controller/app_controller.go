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
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	crbuilder "sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	crcontroller "sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	crsource "sigs.k8s.io/controller-runtime/pkg/source"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/portscan"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	bexruntime "github.com/bex-co/bex/lego/operator/internal/runtime"
	"github.com/bex-co/bex/lego/types/k8sname"
	"github.com/bex-co/bex/lego/types/renderenv"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	finalizer                    = "app.bex.co/finalizer"
	appKind                      = "App"
	registryCredentialRotateTrue = "true"
	childHealthRequeue           = 30 * time.Second
	// settleRequeue is the short retry every reconciler in this package uses
	// while a dependency settles — an optimistic-conflict retry, a child still
	// being torn down, a Secret a controller has not derived yet.
	settleRequeue = 2 * time.Second

	// finalizerOverrunAfter bounds how long App finalization may run before the
	// operator surfaces it as stalled. Ordinary deletion clears in 1–15s; the one
	// long pole is a static site's object-prefix purge Job, itself capped at a
	// 15-minute activeDeadlineSeconds (publish.PurgeJob). Past this window a
	// still-pending or erroring finalizer is a genuine overrun (a missing publish
	// Secret, a Job wedged on admission, an S3 outage), not a slow-but-healthy
	// teardown, so it is stamped DeletionStalled and its requeue backs off from
	// settleRequeue to childHealthRequeue (w3/m81, docs/ADR029 § Deletion and
	// finalizer bound). AppReconciler.FinalizerOverrunAfter overrides it so the
	// failure path is tested without a multi-minute sleep.
	finalizerOverrunAfter = 15 * time.Minute

	// conditionDeletionStalled is the App status condition the operator stamps
	// (Status=True) when finalization overruns finalizerOverrunAfter. Conditions
	// are a free-form list, so this needs no CRD enum. Its presence is the
	// actionable operator signal (`kubectl get app -o yaml` / describe); by-id
	// tenant reads are already NotFound and the resource still counts against the
	// workspace `terminating` quota (w6/m129) until the finalizer clears.
	conditionDeletionStalled      = "DeletionStalled"
	reasonCleanupExceededDeadline = "CleanupExceededDeadline"

	// Ready-condition reasons for the two halves of a source build. They are a
	// shared vocabulary, not local strings: the control plane keys on them to
	// tell "waiting for capacity" from "building" and gives each its own phase
	// budget (lego/backend/internal/store/reconciler.go observedDeployStatus).
	// Changing either value silently re-times deploys, so both sides now read
	// ONE definition on the CRD contract (w6/m95) instead of a matched pair of
	// literals that could drift apart unnoticed.
	reasonBuildQueued          = appv1alpha1.ReasonBuildQueued
	reasonBuilding             = appv1alpha1.ReasonBuilding
	reasonRegistryCredsPending = appv1alpha1.ReasonRegistryCredsPending

	// A deploy waiting out a throttled or failing image metadata read
	// (w4/m243 t008); bex-api reports it as the stall reason (t013).
	reasonImageRegistryRateLimited = appv1alpha1.ReasonImageRegistryRateLimited
	reasonImageRegistryUnavailable = appv1alpha1.ReasonImageRegistryUnavailable

	// Ready-condition reasons for a parked or settling workload and for the
	// failed-build-over-serving-release terminal (w6/m124) — the same shared
	// vocabulary, defined once on the CRD contract for the same reason: bex-api's
	// availability projection keys on them to keep a non-failing service out of
	// the "unhealthy" verdict.
	reasonSuspended           = appv1alpha1.ReasonSuspended
	reasonAutoHibernated      = appv1alpha1.ReasonAutoHibernated
	reasonRolloutSettling     = appv1alpha1.ReasonRolloutSettling
	reasonPriorReleaseServing = appv1alpha1.ReasonPriorReleaseServing

	// reasonRolloutProgressing is ordinary rollout progress, which bex-api
	// keeps silent on the deploy row.
	reasonRolloutProgressing = "RolloutProgressing"

	// reasonPublishFailed is a static site's publication failure: on
	// ConditionRollout, and on Ready too for a first publish (failPublish).
	reasonPublishFailed = "PublishFailed"

	// reasonPublishing is a static site uploading a revision to the object
	// store, which bex-api reads as update_in_progress.
	reasonPublishing = "Publishing"

	// reasonMiddlewareFailed is a Traefik middleware (IP allow-list, edge
	// compression, websocket meter) the Ingress needs but could not apply.
	reasonMiddlewareFailed = "MiddlewareFailed"
	reasonIngressFailed    = "IngressFailed"
)

// generationOrDeletionPredicate adds App's explicit registry-credential rotation
// and the other stamps that bump no generation to the shared lifecycle
// predicate.
type generationOrDeletionPredicate struct {
	generationDeletionOrFinalizerPredicate
}

func (p generationOrDeletionPredicate) Update(e event.UpdateEvent) bool {
	rotationRequested := e.ObjectNew != nil &&
		e.ObjectNew.GetAnnotations()[annotRotateRegistryCreds] == registryCredentialRotateTrue &&
		(e.ObjectOld == nil || e.ObjectOld.GetAnnotations()[annotRotateRegistryCreds] != registryCredentialRotateTrue)
	// An Environment's isolation toggle and a membership move change only the
	// environment labels, which bump no generation: the event was filtered and
	// a saved boundary waited for an unrelated reconcile, up to a Free
	// service's 15 minute idle timer (w4/m185). The pass relabels the running
	// pods in place (w4/m342).
	isolationChanged := e.ObjectNew != nil && e.ObjectOld != nil &&
		!inPlaceLabelsEqual(e.ObjectNew.GetLabels(), e.ObjectOld.GetLabels())
	// A cancel is a stamp, which bumps no generation either: the settle
	// waited for a pod event or a requeue, 1.5-15 s on production, while the
	// canceled release kept rolling toward traffic (w8/265).
	cancelStamped := e.ObjectNew != nil && e.ObjectOld != nil &&
		(e.ObjectNew.GetAnnotations()[appv1alpha1.AnnotationCanceledReleaseGeneration] != e.ObjectOld.GetAnnotations()[appv1alpha1.AnnotationCanceledReleaseGeneration] ||
			e.ObjectNew.GetAnnotations()[appv1alpha1.AnnotationSurvivingReleaseGeneration] != e.ObjectOld.GetAnnotations()[appv1alpha1.AnnotationSurvivingReleaseGeneration])
	// A workspace plan change relabels the builds its Apps keep (w7/m429),
	// which bumps no generation either; the pass's registry credential write
	// carries the new count into the registry's retention.
	keptBuildsChanged := e.ObjectNew != nil && e.ObjectOld != nil &&
		e.ObjectNew.GetLabels()[appv1alpha1.LabelKeptBuilds] != e.ObjectOld.GetLabels()[appv1alpha1.LabelKeptBuilds]
	// A manual edge-cache purge is a stamp too: the pass hands it to the
	// running proxies (annotateEdgeCacheTierPods, w3/m486) instead of waiting out
	// the 30 s steady-state requeue.
	cachePurged := e.ObjectNew != nil && e.ObjectOld != nil &&
		e.ObjectNew.GetAnnotations()[appv1alpha1.CachePurgedAtAnnotation] != e.ObjectOld.GetAnnotations()[appv1alpha1.CachePurgedAtAnnotation]
	oldApp, _ := e.ObjectOld.(*appv1alpha1.App)
	newApp, _ := e.ObjectNew.(*appv1alpha1.App)
	// A resume deploy that failed or was canceled drops its marker, which bumps
	// no generation: the release it rolled parks again at once (w5/m773).
	resumeRollingChanged := oldApp != nil && newApp != nil && oldApp.ResumeRolling() != newApp.ResumeRolling()
	// A manual TLS certificate retry request is an annotation stamp too: wake
	// the reconciler immediately instead of waiting out the steady-state requeue
	// (w22/m832).
	certRetryChanged := e.ObjectNew != nil && e.ObjectOld != nil &&
		e.ObjectNew.GetAnnotations()[appv1alpha1.AnnotationCertRetryRequests] != e.ObjectOld.GetAnnotations()[appv1alpha1.AnnotationCertRetryRequests]
	// Asking again to restore the same snapshot changes only when it was asked
	// for, and a parked App whose last restore was refused has no poll left.
	restoreAsked := e.ObjectNew != nil && e.ObjectOld != nil &&
		e.ObjectNew.GetAnnotations()[appv1alpha1.DiskRestoreRequestedAtAnnotation] != e.ObjectOld.GetAnnotations()[appv1alpha1.DiskRestoreRequestedAtAnnotation]
	return p.generationDeletionOrFinalizerPredicate.Update(e) ||
		rotationRequested || isolationChanged || cancelStamped || keptBuildsChanged || cachePurged ||
		resumeRollingChanged || certRetryChanged || restoreAsked
}

// labelApp marks the workloads bex creates for an App. It aliases the
// canonical key in lego/types (v1alpha1), which the backend also reads.
const labelApp = appv1alpha1.LabelApp

// kindReplicaSet is the owner kind of a Deployment's pods.
const kindReplicaSet = "ReplicaSet"

// createContainerConfigError is the kubelet pod-condition reason the stuck-pod
// classifier surfaces as its own App condition (a referenced Secret/ConfigMap
// that cannot be resolved). It aliases the canonical key in lego/types
// (v1alpha1), which the backend also reads.
const createContainerConfigError = appv1alpha1.ReasonCreateContainerConfigError

// crashLoopBackOff is the kubelet's Waiting reason for a container it keeps
// restarting; stuckPodMessage reuses it as the Ready reason bex-api admits.
const crashLoopBackOff = appv1alpha1.ReasonCrashLoopBackOff

// imagePullBackOff is the Ready reason for an image the kubelet cannot pull;
// ErrImagePull is reported under it too. It aliases the canonical key in
// lego/types (v1alpha1), which the backend also reads.
const imagePullBackOff = appv1alpha1.ReasonImagePullBackOff

// defaultAppsNamespace mirrors BEX_APPS_NAMESPACE's default: the shared
// bootstrap apps namespace an unset field must never refuse.
const defaultAppsNamespace = "default"

// labelAppID is the immutable Render-shaped service id propagated from the App
// CR onto workload pods for node-local egress attribution. It aliases the
// canonical key in lego/types (renderenv), which the backend also reads.
const labelAppID = renderenv.LabelAppID

// labelRevision ties a pod to the App revision it was created for. It aliases
// the canonical key in lego/types (v1alpha1), which the backend also reads;
// SSH target discovery uses it to exclude a still-Ready old ReplicaSet during
// a rollout, including same-image restarts where image equality is insufficient.
const labelRevision = appv1alpha1.LabelRevision

// labelHostRedirectOwner marks the per-App Traefik redirect middlewares so a
// level-triggered reconcile can remove entries whose source host stopped being
// an auto-paired sibling. The value is the App name (already a label-safe DNS
// label); owner references still provide lifecycle garbage collection.
const labelHostRedirectOwner = "app.bex.co/host-redirect-owner"

// labelWorkspace carries the owning workspace (tenant) id on pod templates so
// NetworkPolicy selectors can express "same-workspace" allow rules. It aliases
// the canonical key in lego/types (v1alpha1), which the backend also reads.
const labelWorkspace = appv1alpha1.LabelWorkspace

// appIdentity is the shared-sink identity for app (w2/m75, docs/ADR074).
func appIdentity(app *appv1alpha1.App) identity.Identity {
	return identity.ForApp(app.Name, app.Labels[labelWorkspace])
}

// labelNetworkIsolation carries an App's environment id (w6/m19 protected-
// environment ACLs), present on the App CR ONLY when that environment has
// networkIsolationEnabled=true (environments.Service stamps/clears it —
// internal/environments/service.go's applyAppEnvironmentLabels). It aliases
// the canonical key in lego/types (v1alpha1), which the backend also reads —
// a distinct label from labelEnvironment (the v1alpha1 unconditional
// membership key, which App CRs carry too). Since w4/m342 the workspace
// boundary selects pods by labelEnvironment, so neither label rolls a pod:
// the template carries only labelEnvironment, held lazily, and relabelAppPods
// mirrors both onto the running pods in place. This label now marks only the
// operator's own datastore and build-reach selectors; the per-App policy it
// once scoped is gone (w4/647).
const labelNetworkIsolation = appv1alpha1.LabelNetworkIsolation

// labelPlatformAliasPurpose marks the only ExternalName Services the operator
// may create in tenant namespaces. The API-server admission policy in
// deploy/gitops/base/operator-alias-admission.yaml requires this label, the
// exact platform target, and an App controller owner reference before admitting
// an ExternalName create/update from the manager ServiceAccount.
const labelPlatformAliasPurpose = "app.bex.co/platform-alias"

// shellBinary is the shell every operator-authored container command runs
// through, and awsIMDSDisabledEnv is the env var each S3-touching Job sets so
// the AWS SDK never probes instance metadata.
const (
	shellBinary        = "/bin/sh"
	awsIMDSDisabledEnv = "AWS_EC2_METADATA_DISABLED"
	awsIMDSDisabled    = "true"
)

const (
	platformAliasStatic      = "static-server"
	platformAliasMaintenance = "maintenance"
	platformAliasActivator   = "activator"
)

// annotLastActive records when the app last served (or received) traffic.
// Three writers: the operator stamps it on first Running; the activator stamps
// it on the request that wakes a sleeping app; and, once the idle window has
// elapsed by this stamp, the operator advances it to the latest traffic
// ActivityReader observed while the app was awake (w1/m151) — an awake app's
// requests go straight to its own Service and never pass the activator. A free
// web app auto-hibernates once the window passes after this stamp with no
// newer traffic.
// annotLastActive aliases the canonical annotation in lego/types (v1alpha1),
// shared with the activator, which stamps it on wake.
const annotLastActive = appv1alpha1.AnnotationLastActive

// annotReleaseWakeGeneration records the release generation a sleeping App was
// last woken to roll out (w6/076), so each release wakes it at most once.
const annotReleaseWakeGeneration = "app.bex.co/release-wake-generation"

// annotTLSSecretHistory persists every cert-manager Secret name ever selected
// for an App. spec.hosts is mutable, so deletion cannot reconstruct removed
// custom-domain names from the final spec alone.
const annotTLSSecretHistory = "app.bex.co/tls-secret-history"

// maxTLSSecretHistoryEntries bounds the retained history (codex-security round
// 18): delete/churn cycles on spec.hosts otherwise grow the annotation without
// bound. 500 covers five full churn cycles at the 100-per-service host cap.
// Which names survive a trim does not affect cleanup: App deletion does not
// depend on the annotation alone — deleteTLSSecrets also lists every
// "<app>-tls*" Secret by name prefix, and live hosts' names are always
// re-derived from the current spec, so a trimmed name's Secret is still
// reclaimed and its ingress-shim Certificate cascades with the Ingress.
const maxTLSSecretHistoryEntries = 500

const annotStaticPurgeComplete = "app.bex.co/static-purge-complete"

// annotBuildCachePurgeComplete records, with the App's UID, that the App's S3
// build caches were deleted (w9/m492), the cache-purge Job's persisted phase.
const annotBuildCachePurgeComplete = "app.bex.co/build-cache-purge-complete"

// annotStaticPublishDispatched is stamped (value: the App UID) before the
// first publish Job is dispatched, so deletion knows content may exist in the
// object store even after the Job is reaped (w2/076).
const annotStaticPublishDispatched = "app.bex.co/static-publish-dispatched"
const annotRegistryPurgeComplete = "app.bex.co/registry-purge-complete"

// Runtime modes.
const (
	ModeOpenSandbox = "opensandbox" // run revisions as OpenSandbox sandboxes (host)
	ModeKubernetes  = "kubernetes"  // run revisions as k8s Deployments (pods on cluster nodes)
	runtimeDocker   = "docker"
)

// AppReconciler reconciles an App: resolve an image (prebuilt or built from git)
// and run it as a revision on the selected runtime, recording status.
type AppReconciler struct {
	client.Client
	// APIReader bypasses informer lag when a cron run's Job is about to be
	// created: a cancel or replacement that landed during a long reconcile
	// must keep the run from executing (w4/m300 t010). Nil reads r.Client.
	APIReader client.Reader
	// PortScanner connects to every port of a pod to find what it listens
	// on: the port a web service's process binds when its health check keeps
	// failing on the default port (w8/177), and every listener a private
	// service's instances bind (w3/m273). Since w6/m530 it runs only for a
	// pod whose node has no listener reader (Listeners). With both nil,
	// detection is off.
	PortScanner portscan.Scanner
	// Listeners reads a pod's listeners from the listener reader on its node
	// (w6/m530); PortScanner's sweep then runs only for a node with no reader
	// pod. Nil sweeps every pod.
	Listeners ListenerSource
	// listenerSweepLogged rate-limits the log line of a node without a
	// reader: node name -> time.Time of the last line.
	listenerSweepLogged sync.Map
	// registryReadGate bounds the tenant-controlled registry reads an App
	// reconcile makes, and counts each App's consecutive failed reads
	// (registry_read_gate.go, w21/m394 t014). Built on first use.
	registryReadsOnce sync.Once
	registryReadGate  *registryReadGate
	// imageConfigReads holds each App's read of its image's config that runs off
	// the worker, until a pass takes its answer (readExternalImageConfig).
	imageConfigReads sync.Map // client.ObjectKey -> *imageRead[registry.ImageConfig]

	portScanned sync.Map // "<ns>/<name>" -> time.Time of the last scan
	// metricsFailureLogged rate-limits the autoscaler's failed-read log line
	// (w4/m364).
	metricsFailureLogged sync.Map // "<ns>/<name>" -> time.Time of the last log
	// pullErrorLogged rate-limits the log line of a pull error that names no
	// cause, which every pass over a stalled rollout meets again.
	pullErrorLogged sync.Map // "<ns>/<name>" -> pullErrorLog
	// storedImagesRead is when each App's repository is next due to be read
	// (refreshStoredImages): "<ns>/<name>" -> time.Time.
	storedImagesRead sync.Map
	// snapshotsCollected is what decided each App's last finished collection of
	// its releases' records and copies (gcReleaseConfigSnapshots): App UID ->
	// string.
	snapshotsCollected sync.Map
	// nativeRollbackRebase overrides build.NativeRollbackRebase in controller
	// unit tests; nil runs build.NativeRollbackRebase.
	nativeRollbackRebase func(context.Context, build.RebaseNativeOptions) build.RebaseNativeResult
	// privatePortScanned spaces a web or private service's listener scans the same way.
	privatePortScanned sync.Map // "<ns>/<name>" -> time.Time of the last scan
	// privatePortSweeps holds each service's listener sweep, running or
	// finished, until a pass takes its record (w4/665).
	privatePortSweeps sync.Map // "<ns>/<name>" -> *privatePortSweep
	// privatePortStable counts, per service, the consecutive sweeps of one
	// revision that found what the sweep before found, which spaces the next
	// (privatePortRescanEvery).
	privatePortStable sync.Map // "<ns>/<name>" -> privatePortHistory
	// privatePortRescans counts the rescans of an already-swept revision that
	// run now, bounded by privatePortRescanSlots; a new revision's first sweep
	// never waits for a slot.
	privatePortRescans atomic.Int32
	// imageUserReads holds each App's read of its new disk's image user, running
	// or ended, until status records the answer (disk_ownership.go).
	imageUserReads sync.Map // client.ObjectKey -> *imageUserRead
	// imageUserLines holds the places those reads run in (enterImageUserLine):
	// workspace namespace, or "" and zstdLayerLine for those all workspaces
	// share -> chan struct{} with the line's places as its capacity. A line is
	// never removed: it is one empty channel for each workspace that has needed
	// such a read.
	imageUserLines sync.Map
	// layerDecoder reads the zstd layers of all of them, for the one read that
	// holds the place of zstdLayerLine.
	layerDecoder registry.LayerDecoder
	// appWoken wakes an App whose listener sweep or image-user read ended
	// (wakeApp). Made by SetupWithManager; nil in tests that drive Reconcile
	// directly.
	appWoken chan event.GenericEvent
	// portCandidate remembers the lone port a scan found until a second scan agrees.
	portCandidate sync.Map // "<ns>/<name>" -> int
	// httpReadyScanned is the web image candidate each App's HTTP port was
	// last looked for at Ready, inside the grace (httpPortAtReady).
	httpReadyScanned sync.Map // "<ns>/<name>" -> types.UID of the pod
	// portHint keeps the last scan's stall hint for the passes between scans.
	portHint sync.Map // "<ns>/<name>" -> scannedHint
	// healthCheckRead spaces the reads of an instance's Unhealthy events
	// while none has given a result yet (w6/m634).
	healthCheckRead sync.Map // "<ns>/<name>" -> healthCheckReadAt
	// portDetectEvery overrides the scan spacing (tests); zero uses the default.
	portDetectEvery time.Duration
	// BuildClient bypasses controller-runtime's shared cache for build-plane
	// objects. Secrets and ServiceAccounts are authorized only in build/app
	// namespaces; a cached client would try to establish forbidden cluster-wide
	// informers before performing a namespaced Get. Tests may leave it nil and
	// use Client.
	//
	// It also backs uncachedSecretClient below: any Secret in an App's OWN
	// namespace needs the same bypass, for the same reason.
	BuildClient client.Client
	Scheme      *runtime.Scheme
	// stoppedCanceledBuilds holds, per App UID, the canceled release
	// generation whose build a canceled pass ended (endCanceledBuild).
	stoppedCanceledBuilds sync.Map
	// suspendRouteMoved is when each suspended App with no preStop drain had its
	// public route moved, while its instance waits to stop (routeBeforeSuspend).
	suspendRouteMoved sync.Map // App UID -> time.Time
	// unnamedMiddlewares is when each Middleware its App no longer needs was
	// first found named by no Ingress of the App (deleteOwnedMiddlewares).
	unnamedMiddlewares sync.Map // client.ObjectKey -> time.Time
	// middlewareGrace overrides firstRuleReadGrace and the wait of
	// deleteOwnedMiddlewares (tests); zero uses them, and below zero is no wait.
	middlewareGrace time.Duration
	// unreadyRuns remembers when a serving instance stopped being ready while
	// its process still ran, for the exit that follows (recordInstanceExits).
	unreadyRuns unreadyRuns
	// healthCheckKills remembers what a pod's events said about whether an
	// exit was the kubelet's restart for a failed health check (w5/m816).
	healthCheckKills healthCheckKills
	// AppsNamespace is the shared/bootstrap tenant namespace (BEX_APPS_NAMESPACE,
	// default "default"). Together with each App's own workspace namespace it
	// defines the canonical set the reconciler will act on — see canonicalNamespace
	// and the codex #4 guard in Reconcile.
	AppsNamespace  string
	Mode           string                  // ModeOpenSandbox | ModeKubernetes
	Registry       string                  // in-cluster registry, e.g. zot.bex-registry.svc:5000
	KpackRegistry  string                  // optional kpack alias for Registry (e.g. zot.local:5000 for plain HTTP)
	CNBBuilder     string                  // e.g. paketobuildpacks/builder-jammy-base
	BuildNamespace string                  // namespace in-cluster build Jobs run in; empty => the App's namespace
	KpackNamespace string                  // namespace kpack builds in, and its Images, Secrets and service accounts; empty => where the build Jobs run
	Runtime        *bexruntime.OpenSandbox // OpenSandbox client (ModeOpenSandbox)
	BaseDomain     string                  // optional: "<name>.<BaseDomain>" when Expose && Host=="" (e.g. bex.co)
	APIPublicURL   string                  // optional: bex-api's public origin (BEX_API_PUBLIC_URL, e.g. https://api.bex.co); injects RENDER_API_URL=<origin>/v1 unless the service sets it (w6/m720)
	ClusterIssuer  string                  // cert-manager ClusterIssuer for App Ingresses (letsencrypt-staging|-prod)
	// WildcardClusterIssuer issues wildcard custom domains' certificates by
	// DNS-01 through each domain's delegated _acme-challenge CNAME (w4/m326).
	// Empty: a wildcard routes with no certificate of its own.
	WildcardClusterIssuer string
	// SecondClusterIssuer (BEX_SECOND_CLUSTER_ISSUER, Google Trust Services
	// in production) issues a host's certificate when ClusterIssuer's CA
	// cannot (settleCertificateIssuers, w21/m618). Empty: every host stays on
	// ClusterIssuer and nothing extra is read.
	SecondClusterIssuer string
	HTTPSRedirect       bool   // redirect every tenant host's plain HTTP to HTTPS (httpsRedirectSpec); BEX_HTTPS_REDIRECT=false turns it off
	ActivatorService    string // k8s Service name of the wake activator; empty => auto-sleep disabled
	ActivatorNamespace  string // namespace of the wake activator Service (default bex-system)
	ActivatorPort       int    // activator listen port (default 8888)
	// ActivityReader observes a free web service's served traffic (Traefik
	// requests and WebSocket egress) so an awake service is not put to sleep
	// while it is being used (w1/m151). nil (no BEX_PROM_URL) => the
	// last-active stamp alone decides, as before.
	ActivityReader       AppActivityReader
	MaintenanceService   string // shared public maintenance responder Service (default bex-activator)
	MaintenanceNamespace string // namespace of the shared responder Service (default bex-system)
	MaintenancePort      int    // maintenance responder Service port (default 8888)
	// DiskStorageClass is the StorageClass persistent service disks are
	// provisioned from (BEX_DISK_STORAGE_CLASS; production sets the encrypted
	// hcloud class). Empty leaves the claim's class unset, which selects the
	// cluster's default — what lets the local CAPD cluster back disks with
	// local-path instead of pretending to have Hetzner volumes.
	DiskStorageClass string
	// DiskSnapshots is the object store nightly disk snapshots are written to
	// (docs/ADR082-persistent-disks.md D5). Unconfigured ⇒ no snapshot CronJob
	// is created and no disk is backed up, the same way unset backup vars
	// disable the KeyValue backups.
	DiskSnapshots DiskSnapshotStore
	// DatastoreBackupSecrets names the Secrets the Postgres and Key Value
	// backups write with (BEX_DB_BACKUP_S3_SECRET, BEX_KV_BACKUP_S3_SECRET)
	// and the one logical exports do (TenantExportSecretName).
	// The datastore reconcilers use them; an App may not name them
	// (rejectProtectedSecretRefs).
	DatastoreBackupSecrets []string
	// BackupHelperImage is the image the disk snapshot Job runs (bex's own, for
	// its /disk-snapshot entrypoint). Resolved from the operator's own Pod so
	// the Job always matches the digest the operator was rolled out with.
	BackupHelperImage string
	// HealthProbeImageVolume mounts the health-probe helper from an image
	// volume of BackupHelperImage instead of installing it with an init
	// container (BEX_HEALTH_PROBE_IMAGE_VOLUME, w6/m624). On only where the
	// API server and every kubelet that runs an App have ImageVolume: an API
	// server without it drops the volume's source, and the pods are Invalid.
	HealthProbeImageVolume bool
	// KubeletHealthCheck has the kubelet ask a started service for its Health
	// Check Path itself, which starts no process in the service's container
	// (BEX_KUBELET_HEALTH_CHECK, w8-routine/m1010). On only where every kubelet
	// that runs an App carries infra/packer's kubelet-probe-first-answer.patch:
	// a stock one follows a redirect and judges the page behind it.
	KubeletHealthCheck bool
	// ManagedOIDCInstanceTokens has each release decided from now on read
	// Managed OIDC tokens of its own, from the node driver
	// managed-oidc.csi.bex.co, in place of the shared <app>-oidc Secret
	// (docs/ADR116-managed-oidc.md D9 amendment, w41/m9). It is set
	// (BEX_MANAGED_OIDC_INSTANCE_TOKENS) only where that driver runs on every
	// node that runs tenant workloads: a pod whose volume no driver serves
	// never starts.
	ManagedOIDCInstanceTokens bool
	// StaticStore is the object-store target for static_site publishing
	// (BEX_STATIC_S3_ENDPOINT/BUCKET + BEX_STATIC_PUBLISH_S3_SECRET).
	// Unconfigured => static_site Apps are rejected with a clear status, the way
	// unset backup vars disable backups.
	StaticStore publish.Store
	// StaticPublishKeys, when set (BEX_STATIC_PUBLISH_KEYS=workspace), makes
	// every publish, image pass and purge hold its workspace's own key, minted
	// by it, in place of StaticStore's shared one, and StaticMoves moves what
	// was published before (docs/ADR029-static-sites.md § Workspace publishing
	// keys). A publish whose workspace has no key yet waits for it.
	StaticPublishKeys *StaticPublishCredentials
	StaticMoves       *StaticMoves
	// StaticServerService is the k8s Service name of the shared static-server that
	// serves static_site content. A static-site host's Ingress backs onto an
	// App-owned ExternalName alias when the shared Service is in another
	// namespace. Empty => static_site serving is unavailable.
	StaticServerService string
	// StaticServerNamespace is the namespace of the shared static-server Service
	// (normally the operator's own namespace, default bex-system).
	StaticServerNamespace string
	// StaticServerPort is the static-server Service port (default 8080).
	StaticServerPort int
	// TenantSignKeySecret names a Secret (in the build namespace, keys
	// "cosign.key"+"cosign.password") that enables tenant-image signing in the
	// in-cluster build Job (w6/006). Empty => tenant images unsigned (the default).
	// RenderV1UserNamespaces lists the workspaces (namespaces; "*" = all)
	// whose render-v1 runtime pods run with hostUsers=false
	// (BEX_RENDER_V1_USER_NAMESPACES, w6/m151).
	RenderV1UserNamespaces map[string]bool
	TenantSignKeySecret    string
	// TenantSignImage overrides the cosign image used by the signing container.
	TenantSignImage string
	// RegistryPushSecret names the docker-config Secret of the platform's own
	// registry user, which reaches every repository (RegistryPushSecretKey says
	// in which namespace). With PerAppRegistry only the operator reads it; without
	// it, build push/sign phases share it. Empty => unauthenticated registry (dev
	// default).
	RegistryPushSecret string
	// RegistryPullSecret names a docker-config Secret (in the apps namespace) the
	// operator attaches as an imagePullSecret to tenant Deployments/CronJobs so
	// kubelet pulls authenticate against an auth-enabled registry (w7/m8). Empty
	// => no imagePullSecret attached. Superseded by PerAppRegistry when set.
	RegistryPullSecret string
	// RegistryBuildPullSecret names a dockerconfigjson Secret in the BUILD namespace
	// that the static-site publish Job pulls the just-built image with when Apps
	// share one credential and builds run in a separate BEX_BUILD_NAMESPACE, where
	// RegistryPullSecret (in the App namespace) is unreachable. PerAppRegistry
	// supersedes it, and such an install has no Secret of this name. Empty =>
	// anonymous pull (dev default).
	RegistryBuildPullSecret string
	// BuildCache turns on the per-App layer cache for source builds
	// (BEX_BUILD_CACHE=registry or s3, docs/ADR060 D3). False => the build Job
	// spec is byte-identical to before the feature existed.
	BuildCache bool
	// BuildCacheStore is BEX_BUILD_CACHE=s3's object store (w9/m492). Unset
	// keeps the cache in the registry. When set, deleting a source-built App
	// also deletes its bc-<workspace>/<app-uid>/ prefix there.
	BuildCacheStore build.CacheStore
	// BuildCacheKeys, when set (BEX_BUILD_CACHE_KEYS=workspace), makes every
	// build and purge hold its workspace's own key, minted by it, in place of
	// BuildCacheStore's bucket-wide Secret. A build whose workspace has no key
	// yet runs uncached and asks for one.
	BuildCacheKeys *BuildCacheCredentials
	// DiskSnapshotKeys, when set (BEX_DISK_SNAPSHOT_KEYS=workspace), makes a
	// disk's backup, restore and purge Jobs wait for its workspace's own key
	// from this minter. Nil, they hold the shared one.
	DiskSnapshotKeys *TenantBackupCredentials
	// cacheTrial bounds BuildCache for a production trial: a hard deadline plus
	// push-latency and push-failure stop rules the operator enforces itself
	// (.pm/w7/047). Nil means unbounded, which is what every test and every
	// development cluster wants — see buildCacheTrial.allow. Armed through
	// EnableBuildCacheTrial.
	cacheTrial *buildCacheTrial
	// PerAppRegistry, when non-nil, enables per-App Zot pull credentials (w7/m36,
	// docs/ADR022-tenant-isolation.md §Read policy). Each App gets its own
	// "app-<name>" htpasswd user scoped to its image repository, replacing the
	// shared bex-puller credential. Nil => shared RegistryPullSecret path (w7/m8).
	PerAppRegistry *registry.Creds
	// HTTPClient is the bounded shared client used for internal registry (Zot)
	// reads and finalization (cmd/manager/main.go wires boundedhttp.Shared).
	// When nil in tests, non-image-port services skip the external manifest
	// check (w4/754).
	HTTPClient *http.Client
	// ExternalRegistryHTTPClient is the bounded client for external OCI
	// registry metadata and availability reads (ADR125 D12, w4/m717). When set
	// (BEX_IMAGE_REGISTRY_PROXY_URL in production), external reads tunnel
	// through bex-image-pull-proxy while internal Zot reads stay direct on
	// HTTPClient; otherwise they dial public addresses and Registry only.
	// Nil falls back to HTTPClient.
	ExternalRegistryHTTPClient *http.Client
	// ImageCheckInterval is how often the app-image-check controller asks the
	// registry whether a running image service's image is still served
	// (BEX_IMAGE_CHECK_INTERVAL, 6 h by default; image_check.go, w4/m671).
	// Zero turns the check off.
	ImageCheckInterval time.Duration
	// imageCheckNow is the check's clock (tests); nil reads time.Now.
	imageCheckNow func() time.Time
	// cronNow is the cron missed-slot/resume clock (tests); nil reads time.Now.
	cronNow func() time.Time
	// imageCheckPace spaces the checks; imageCheckReadGate is their own
	// registry read gate, built on first use.
	imageCheckPace      imageCheckPacer
	imageCheckReadsOnce sync.Once
	imageCheckReadGate  *registryReadGate
	// MetricsReader reads live CPU/memory utilization from the metrics-server API.
	// When nil, spec.autoscaling is accepted in the CR but the autoscaling loop
	// is skipped (no replica adjustment). Tests inject a fake reader.
	MetricsReader MetricsReader
	// MaxConcurrentBuilds, when positive, caps how many active build Jobs a
	// workspace may have at once. When the workspace is at its limit, the
	// reconciler sets phase=Building/BuildQueued and requeues for 30s rather than
	// starting another build. 0 = unlimited (the default; byte-identical to before).
	// Has no effect for Apps without the workspace label (legacy/hand-applied).
	MaxConcurrentBuilds int
	// MaxActiveBuilds, when positive, caps active builds CLUSTER-WIDE, across
	// every workspace (docs/ADR060 D6). The per-workspace cap above bounds one
	// tenant's fan-out but not the estate's: N workspaces each at their limit
	// still saturate shared build capacity, which is the recurring shape of
	// dispatch-storm outages. Before D1 (w2/m72) the reconcile-worker count
	// happened to bound total fan-out; observation is non-blocking now, so
	// admission is the only concurrency control left and has to be honest.
	// 0 = unlimited (the default; byte-identical to before).
	MaxActiveBuilds int
	// buildSlotFreed carries wakes for releases held by the cluster ceiling
	// when a build ends (wakeHeldBuilds). Made by SetupWithManager; nil in
	// tests that drive Reconcile directly, which then wake on requeue only.
	buildSlotFreed chan event.GenericEvent
	// MaxConcurrentReconciles controls how many App reconcile loops may run at
	// once. Source builds wait synchronously for their Build Jobs, so the
	// controller-runtime default of one serializes otherwise independent Apps.
	// Values below 1 retain controller-runtime's safe default of one worker.
	MaxConcurrentReconciles int
	// FinalizerOverrunAfter overrides finalizerOverrunAfter — the window past
	// which a still-running App finalization is surfaced as DeletionStalled
	// (w3/m81). Zero uses the constant; a small value lets tests exercise the
	// overrun path without a multi-minute wall-clock wait.
	FinalizerOverrunAfter time.Duration
}

// +kubebuilder:rbac:groups=app.bex.co,resources=apps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=app.bex.co,resources=apps/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=app.bex.co,resources=apps/finalizers,verbs=update
// Per-App registry credential access (w7/m36): secrets in bex-registry namespace
// are granted via deploy/gitops/base/operator-registry-rbac.yaml (namespace-scoped
// Role, not this ClusterRole, because the kustomize namePrefix transform would
// rewrite the namespace field to bex-system).
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=replicasets,verbs=get;list;watch
// A caching web service's edge-cache tier has a PodDisruptionBudget (w9/m850).
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;patch
// The autoscaler reads pod utilization from metrics-server's aggregated API
// (NewMetricsServerReader). Without this grant every read was refused and the
// autoscaler held every service at its count on production (w4/m364).
// +kubebuilder:rbac:groups=metrics.k8s.io,resources=pods,verbs=get;list
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
// Persistent service disks (docs/ADR082-persistent-disks.md): the App controller
// creates and grows the per-App PVC itself, and deletes it when the disk is
// detached. The pre-existing cluster-wide PVC grant carries no create/delete —
// it was minted by the KeyValue expander, whose claims a StatefulSet creates.
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=storage.k8s.io,resources=storageclasses,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=cronjobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=cronjobs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=kpack.io,resources=images,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups=kpack.io,resources=builds,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups=kpack.io,resources=clusterbuilders,verbs=get;list;watch
// +kubebuilder:rbac:groups=traefik.io,resources=middlewares,verbs=get;list;watch;create;update;patch;delete

// traefikHTTPMiddlewareGVK is Traefik's HTTP middleware CRD (v3). Used to
// gate the App Ingress with an ipAllowList (source-range) middleware.
var traefikHTTPMiddlewareGVK = schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "Middleware"}

const traefikRouterMiddlewaresAnnotation = "traefik.ingress.kubernetes.io/router.middlewares"

// traefikPluginKey is where a Traefik Middleware's spec names a local plugin.
const traefikPluginKey = "plugin"

const (
	ingressClassTraefik                = "traefik"
	certManagerClusterIssuerAnnotation = "cert-manager.io/cluster-issuer"
)

// traefikCRDProvider ends a reference to an object Traefik's CRD provider reads.
const traefikCRDProvider = "@kubernetescrd"

// traefikMiddlewareRef is how a Traefik Ingress annotation addresses a
// Middleware CR in a namespace.
func traefikMiddlewareRef(namespace, name string) string {
	return namespace + "-" + name + traefikCRDProvider
}

// chainedMiddlewares are the Middlewares ing names, in router order.
func chainedMiddlewares(ing *networkingv1.Ingress) []string {
	var out []string
	for ref := range strings.SplitSeq(ing.Annotations[traefikRouterMiddlewaresAnnotation], ",") {
		if name, ok := strings.CutSuffix(strings.TrimPrefix(ref, ing.Namespace+"-"), traefikCRDProvider); ok {
			out = append(out, name)
		}
	}
	return out
}

// applyIngressRouting stamps the shape every App-owned Ingress shares: the
// cert-manager issuer (which settleIngressTLS drops again when no host needs
// a certificate of its own), the Traefik middleware refs (or their removal), the
// ingress class, and a cleared TLS/rule set ready for
// appendIngressHostRoute. The serving Ingress and the host-redirect Ingress both
// go through here so their routing contract cannot drift.
func (r *AppReconciler) applyIngressRouting(ing *networkingv1.Ingress, middlewareRefs []string) {
	if ing.Annotations == nil {
		ing.Annotations = map[string]string{}
	}
	if r.ClusterIssuer != "" {
		ing.Annotations[certManagerClusterIssuerAnnotation] = r.ClusterIssuer
	}
	if len(middlewareRefs) > 0 {
		ing.Annotations[traefikRouterMiddlewaresAnnotation] = strings.Join(middlewareRefs, ",")
	} else {
		delete(ing.Annotations, traefikRouterMiddlewaresAnnotation)
	}
	class := ingressClassTraefik
	ing.Spec.IngressClassName = &class
	ing.Spec.TLS = nil
	ing.Spec.Rules = nil
}

// appendIngressHostRoute adds one host's TLS entry (ingressTLSFor) plus its
// catch-all rule routing to svc:port. tlsIndex picks the host's TLS Secret
// name.
func (r *AppReconciler) appendIngressHostRoute(ing *networkingv1.Ingress, appName, host string, tlsIndex int, svc string, port int32) {
	pathType := networkingv1.PathTypePrefix
	ing.Spec.TLS = append(ing.Spec.TLS, r.ingressTLSFor(appName, host, tlsIndex == 0))
	ing.Spec.Rules = append(ing.Spec.Rules, networkingv1.IngressRule{
		Host: host,
		IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{
				Path: "/", PathType: &pathType,
				Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
					Name: svc, Port: networkingv1.ServiceBackendPort{Number: port},
				}},
			}},
		}},
	})
}

// canonicalNamespace reports whether app lives in a namespace the reconciler is
// allowed to act on: the shared/bootstrap apps namespace (AppsNamespace, default
// "default") or its own per-workspace namespace. The control plane projects each
// App into WorkspaceNamespace(workspaceID)==workspaceID and stamps that same id as
// the app.bex.co/workspace label, so for every legitimate App the namespace equals
// one of those two. Any other namespace is a confused-deputy / cross-tenant write
// (codex #4).
//
// In the bootstrap namespace the workspace label must be EMPTY (codex-security
// 2026-08 F11): the App projector always writes workspace-scoped Apps into
// their own <ws> namespace, so a labeled App in the bootstrap namespace is at
// best an ADR043 cutover stray — and at worst a compromised bex-api forging
// artifact identity, because appIdentity() derives the Zot repository,
// htpasswd username, static-site prefix, and snapshot prefix from that label
// verbatim. In the bootstrap namespace the label is unbound input; treating it
// as authoritative lets one write capture ANOTHER workspace's registry
// repository ACL. An unlabeled bootstrap App (hand-applied legacy) stays
// canonical and reconciles on the legacy identity column.
func (r *AppReconciler) canonicalNamespace(app *appv1alpha1.App) bool {
	appsNS := r.AppsNamespace
	if appsNS == "" {
		appsNS = defaultAppsNamespace // an unset field never refuses bootstrap Apps
	}
	if app.Namespace == appsNS {
		return app.Labels[labelWorkspace] == ""
	}
	ws := app.Labels[labelWorkspace]
	return ws != "" && app.Namespace == ws
}

func (r *AppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var app appv1alpha1.App
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil {
		if apierrors.IsNotFound(err) {
			r.registryReads().appSucceeded(req.Namespace + "/" + req.Name)
			r.dropImageUserRead(req.NamespacedName)
			dropImageRead[registry.ImageConfig](&r.imageConfigReads, req.NamespacedName)
			r.forgetPortScans(req.Namespace + "/" + req.Name)
			r.forgetMetricsFailures(req.Namespace, req.Name)
			r.pullErrorLogged.Delete(req.Namespace + "/" + req.Name)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Deletion: tear down external resources; the owned k8s Deployment/Service/
	// Ingress/CronJob/NetworkPolicy are garbage-collected via owner refs. The
	// finalizer cleans up artifacts that ownerRefs can't reach: cross-namespace
	// build artifacts, cert-manager TLS Secrets, static-site S3 content, and
	// registry images (w7/m12).
	if !app.DeletionTimestamp.IsZero() {
		return r.handleAppDeletion(ctx, &app)
	}

	// SECURITY (codex #4): the bex-api ServiceAccount can create App CRs
	// cluster-wide, so a compromised API pod could plant an App in a platform
	// namespace or another tenant's namespace and use this operator as a deputy to
	// run its image and resolve that namespace's Secrets. Fail closed: every
	// legitimately-projected App lives in its own workspace namespace (namespace ==
	// app.bex.co/workspace, since WorkspaceNamespace(id)==id) or the shared
	// bootstrap apps namespace. Anything else gets no finalizer, no child
	// workloads, and no requeue — the confused-deputy write is inert.
	if !r.canonicalNamespace(&app) {
		logf.FromContext(ctx).Info("refusing App outside a canonical tenant namespace (codex #4)",
			"appNamespace", app.Namespace, "workspaceLabel", app.Labels[labelWorkspace], "appsNamespace", r.AppsNamespace)
		return ctrl.Result{}, nil
	}

	if res, done, err := stampFinalizer(ctx, r.Client, &app, finalizer); done {
		return res, err
	}
	if err := r.recordTLSSecretHistory(ctx, &app); err != nil {
		return ctrl.Result{}, err
	}
	// The running pods' environment labels are operational, not part of a
	// release: every pass moves them, ahead of any build, hold or gate, so a
	// toggle or a move reaches a pod within the pass its event (or the pod's
	// own creation) triggers (w4/m342). The edge-cache tier converges here
	// too, and a manual purge, a successful deploy and the profile reach its
	// running proxies the same way, through each pod's annotations (w3/m486,
	// w3/m489).
	if err := r.updateAppPodsInPlace(ctx, &app); err != nil {
		return ctrl.Result{}, err
	}
	// A running initial deploy hook gates nothing, so no later step of the
	// pass waits on it; its end is read here, on every pass, live or not.
	r.observeInitialDeployHook(ctx, &app)

	// A service whose create left it with no deploy runs nothing until one is
	// asked for (w7/125): no release is adopted, so nothing is built, pulled,
	// published or scheduled. Its host answers as any other's before its first
	// deploy.
	if _, held := app.Annotations[appv1alpha1.AnnotationAwaitingFirstDeploy]; held {
		if !app.Spec.Suspended {
			r.routeFirstDeploy(ctx, &app)
		}
		r.setPhaseWith(ctx, &app, appv1alpha1.PhasePending, appv1alpha1.ReasonAwaitingFirstDeploy, appv1alpha1.AwaitingFirstDeployMessage, false)
		return ctrl.Result{}, nil
	}

	// Decide the release identity before any validation/convergence gate can fail.
	// Those gates write a Ready=False condition against this metadata generation;
	// the control-plane deploy projector must also see the matching release
	// generation or a rejected redeploy remains queued until its timeout. This is
	// still only an in-memory status mutation on the success path — the normal
	// runtime/status write persists it later in the reconcile.
	dispatched := app.Status.ReleaseGeneration
	releaseDecision, view, err := r.decideRelease(ctx, &app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if releaseDecision.releaseChanged {
		r.askForStaticPublishKey(ctx, &app)
		if res, halted, err := r.stopReplacedFirstRelease(ctx, &app); halted {
			return res, err
		}
	}
	if res, halted, err := r.stopEndedRelease(ctx, &app); halted {
		return res, err
	}
	stampReleaseStart(&app, dispatched, time.Now())
	if view != nil && (releaseDecision.pinned || releaseDecision.requested != nil) {
		// The pinned release builds and runs as it was adopted; the saved spec
		// waits behind it (w8/m121). So does a release adopted on the spec it
		// was requested with, ahead of a save that landed first (w22/m787). In
		// memory only: no App spec write follows the release decision.
		ctx = withViewedRelease(ctx, &app, *view)
	} else if releaseDecision.sourcePending {
		// A saved change waits for a deploy: the current release keeps running
		// the settings it was adopted with (w8/m135). In memory only, as above.
		pending, err := r.pendingReleaseView(ctx, &app)
		if err != nil {
			return ctrl.Result{}, err
		}
		if pending != nil {
			ctx = withPendingReleaseView(ctx, &app, *pending)
		}
	}
	// codex F1: refuse to build any workload for an App that references an
	// operator-managed Secret marked protected-from-tenant-mount (the shared S3
	// backup credential the Database/KeyValue reconcilers project into a datastore
	// namespace). A co-located tenant App could otherwise mount it by name; kubelet
	// projection needs no pod-side API token, so pod hardening does not prevent it.
	// Ahead of the release's record and configuration copies, so a refused
	// release leaves neither.
	if err := r.rejectProtectedSecretRefs(ctx, &app); err != nil {
		return r.fail(ctx, &app, "ProtectedSecretReference", err)
	}
	if releaseDecision.releaseChanged && pinnableRelease(&app) {
		if err := r.recordAdoptedRelease(ctx, &app); err != nil {
			return r.fail(ctx, &app, "DeployFailed", err)
		}
	}

	if res, halted, err := r.convergeRegistryCredentials(ctx, &app); halted {
		return res, err
	}

	// NOTE: intentionally NO early-return on ObservedGeneration==Generation here.
	// This controller is level-triggered: every reconcile re-applies desired state
	// (Deployment/Service/Ingress via CreateOrUpdate below) so operator-level config
	// changes — cluster issuer, base domain, tier — reach already-running Apps on the
	// next reconcile / operator restart, not only on a spec bump. Re-adding an
	// early-return here reintroduces the config-drift bug. The expensive build path is
	// gated separately (Status.Image reuse below), so a no-op pass never rebuilds.

	port := int(releaseRuntimeSpec(&app).EffectivePort())
	// A service's own PORT selects the serving port (w5/m149), decided before
	// the cancel branch so a cancel settles on the same port it reports. An
	// image-port service's PORT, web or private, becomes its image network's
	// primary (App.ConfiguredImagePort, w3/m273 t010).
	if port, err = r.envPort(ctx, &app, port); err != nil {
		return ctrl.Result{}, err
	}

	// A port the process was found listening on stands in for the default when
	// the service names none (w8/177).
	port = detectedServingPort(&app, port)

	// The desired spec was classified before the validation/convergence gates so
	// their failure status is attributable to the release that requested it.
	// Kubernetes generation acknowledges every spec mutation; release identity
	// records only mutations that actually need a build/pre-deploy/rollout.
	// Operational mutations such as manual scale therefore keep using the active
	// artifact and release.
	if releaseDecision.canceled {
		r.stopAbandonedBuild(ctx, &app, releaseDecision.abandoned)
		return r.settleCanceledRelease(ctx, &app, port)
	}

	image, res, halted, err := r.resolveDeployImage(ctx, &app, releaseDecision, port)
	if halted {
		return res, err
	}
	if app.Spec.Type == appv1alpha1.TypeBuildSource {
		return ctrl.Result{}, r.markBuilt(ctx, &app, image)
	}
	image, port, res, halted, err = r.resolveImageMetadataBeforeDispatch(ctx, &app, image, port)
	if halted {
		return res, err
	}
	return r.dispatchRuntime(ctx, &app, image, port)
}

func (r *AppReconciler) resolveImageMetadataBeforeDispatch(
	ctx context.Context,
	app *appv1alpha1.App,
	image string,
	port int,
) (string, int, ctrl.Result, bool, error) {
	var resolvedConfigUser string
	var hasResolvedConfigUser bool
	if failure := firstImageReadFailure(app); failure != nil {
		// Recorded again so that Ready describes the App's newest generation.
		res, _ := r.fail(ctx, app, failure.Reason, errors.New(failure.Message))
		return "", 0, res, true, nil
	}
	if imageReadFailureRecorded(app) {
		if held, res, err := r.holdPendingArtifact(ctx, app, ctrl.Result{}); held {
			return "", 0, res, true, err
		}
	}
	if app.Spec.HasImagePorts() || r.checksExternalImage(app, image) {
		requested := image
		var err error
		if app.Spec.HasImagePorts() {
			image, port, resolvedConfigUser, hasResolvedConfigUser, err = r.resolveImageNetworkWithUser(ctx, app, image)
		} else {
			image, resolvedConfigUser, hasResolvedConfigUser, err = r.resolveExternalImage(ctx, app, image)
		}
		if err != nil {
			if registryWaitExpired(app, err, r.registryReads().now()) {
				err = registryUnreachableError(app, requested, err)
			}
			if wait, waiting := r.imageRegistryWait(ctx, app, err); waiting {
				return "", 0, r.holdRegistryWait(ctx, app, wait), true, nil
			}
			res, ferr := r.failBeforeDispatch(ctx, app, imageMetadataFailureReason(err), imageRefusalError(requested, err, r.readCredential(ctx, app, requested)))
			return "", 0, res, true, ferr
		}
	}
	if res, halted, err := r.reconcileDiskOwnerBeforeDispatch(ctx, app, image, resolvedConfigUser, hasResolvedConfigUser); halted {
		return "", 0, res, true, err
	}
	// Only here has every read of the release answered. The first read ending the
	// wait would restart it on each pass that the disk owner's read then failed,
	// and the deploy would never reach its bound.
	r.endRegistryWait(app)
	return image, port, ctrl.Result{}, false, nil
}

// convergeRegistryCredentials mints this App's per-App pull credentials, mirrors
// them, and backfills them onto already-running workloads. Registry auth is
// operator-level configuration, so it converges before a source build can halt
// the pass: a failed newer build deliberately leaves the previous
// Deployment/CronJob serving, and without this early backfill that older
// workload could retain an unauthenticated pod template forever and fail as soon
// as Kubernetes reschedules it onto a fresh node. halted reports that the caller
// should return (res, err) as this reconcile's outcome.
func (r *AppReconciler) convergeRegistryCredentials(ctx context.Context, app *appv1alpha1.App) (res ctrl.Result, halted bool, err error) {
	if r.Mode != ModeKubernetes {
		return ctrl.Result{}, false, nil
	}
	// Per-App pull credentials (w7/m36): mint before the backfill so the
	// "reg-pull-<name>" Secret exists by the time backfill patches workloads.
	if err := r.ensurePerAppRegistryCreds(ctx, app); err != nil {
		if errors.Is(err, registry.ErrConflictRequeue) {
			return ctrl.Result{RequeueAfter: settleRequeue}, true, nil
		}
		res, err := r.fail(ctx, app, "PerAppRegistryCredsFailed", err)
		return res, true, err
	}
	if err := r.mirrorPerAppRegistryCredential(ctx, app); err != nil {
		res, err := r.fail(ctx, app, "PerAppRegistryCredsFailed", err)
		return res, true, err
	}
	if err := r.backfillWorkloadPullSecrets(ctx, app); err != nil {
		res, err := r.fail(ctx, app, "RegistryPullSecretFailed", err)
		return res, true, err
	}
	return ctrl.Result{}, false, nil
}

// stopAbandonedBuild stops the build of a release in flight that a cancel
// settled below without naming it: the release a cancel left running and then
// ended too (survivorInFlight), or one a canceled configuration change took
// with it. It can no more promote than the canceled release, and its build
// would hold a build-cap slot to the end. Best effort, like bex-api's own stop:
// only the pass that settles knows the generation.
func (r *AppReconciler) stopAbandonedBuild(ctx context.Context, app *appv1alpha1.App, generation int64) {
	if generation == 0 || app.Spec.Repo == "" {
		return
	}
	owner := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID)}
	if err := build.StopRevision(ctx, r.buildPlaneClient(), r.buildNamespaces(app.Namespace), owner, appv1alpha1.BuildRevision(generation)); err != nil {
		logf.FromContext(ctx).Error(err, "stop the build of a release the cancel settled below", "app", app.Name, "generation", generation)
	}
}

// canceledBuildStopped reports that a canceled pass already ended the build
// of uid's canceled release generation.
func (r *AppReconciler) canceledBuildStopped(uid types.UID, generation int64) bool {
	stopped, ok := r.stoppedCanceledBuilds.Load(uid)
	return ok && stopped.(int64) == generation
}

// endCanceledBuild ends the canceled release's build: it stops its Job, which
// frees its build slot for the releases held behind it, and revokes what the
// App's builds share: their build reach (w9/124) and a native build's Managed
// OIDC tokens (w9/136). No build of the App goes on once a cancel settles:
// the release a cancel leaves running does not settle it (survivorInFlight),
// and stopAbandonedBuild has stopped one it settles below. Left to the next
// build's end, the policies would outlive the canceled build, and its tokens
// with the decision that keeps bex-api minting them. An image-backed release
// has no build to stop, but its saved source may have replaced the repo whose
// build the cancel ended, so its reach and tokens go too.
func (r *AppReconciler) endCanceledBuild(ctx context.Context, app *appv1alpha1.App, generation int64) error {
	buildNs := r.buildNamespace(app.Namespace)
	if app.Spec.Repo != "" {
		owner := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID)}
		if err := build.StopRevision(ctx, r.buildPlaneClient(), r.buildNamespaces(app.Namespace), owner, appv1alpha1.BuildRevision(generation)); err != nil {
			return err
		}
		r.wakeHeldBuilds(ctx, app.Namespace)
	}
	return errors.Join(r.revokeBuildReach(ctx, app, buildNs), r.revokeBuildManagedOIDC(ctx, app, buildNs))
}

// settleCanceledRelease handles a generation the backend canceled: stop its
// build if one still runs, preserve the last healthy release (if any) and
// acknowledge the current App generation without ever dispatching the
// canceled build again.
func (r *AppReconciler) settleCanceledRelease(ctx context.Context, app *appv1alpha1.App, port int) (ctrl.Result, error) {
	// Meter the cancel once — a user Cancel, or a suspend that ended the
	// rollout (w5/m114). Reconciliation is level-triggered, so gate on the
	// first pass that processes this generation (ObservedGeneration is still
	// the previous release's until this pass acknowledges it below / in
	// dispatch). This keeps the canceled series a true count of user-ended
	// releases — the tripwire that must stay flat under supersede churn
	// (ADR060 §D5).
	if app.Status.ObservedGeneration != app.Generation {
		recordBuildOutcome(buildOutcomeCanceled)
	}
	// A canceled release no longer waits for a build.
	app.Status.BuildHold = nil
	poll := r.observeCanceledPreDeploy(ctx, app)
	// bex-api stops the canceled release's build once, best effort, after its
	// stamp lands. A build a pass dispatched after that delete, or one whose
	// delete failed, would run to the end and hold a build-cap slot, and its
	// build reach and Managed OIDC tokens would outlive it. Canceled passes
	// end it until one succeeds; no canceled pass dispatches, so the release's
	// build cannot start again, and later passes skip the build plane's
	// uncached reads (w5/149).
	if generation, ok := canceledReleaseGeneration(app); ok && !r.canceledBuildStopped(app.UID, generation) {
		if err := r.endCanceledBuild(ctx, app, generation); err != nil {
			logf.FromContext(ctx).Error(err, "end the canceled release's build", "app", app.Name)
			poll = soonerRequeue(poll, childHealthRequeue)
		} else {
			r.stoppedCanceledBuilds.Store(app.UID, generation)
		}
	}
	// Only a release that served can be reverted to; otherwise there is simply
	// no release yet and the Canceled branch below is the truth (w1/m160).
	// A build source runs nothing: a canceled build leaves its previous build
	// current (ADR097), never a dispatched runtime.
	if app.Spec.Type == appv1alpha1.TypeBuildSource && releaseHasServed(app) {
		return ctrl.Result{RequeueAfter: poll}, r.markBuilt(ctx, app, app.Status.Image)
	}
	if releaseHasServed(app) {
		// Revert the CONFIGURATION with the image (w1/m152 t002). Dispatching
		// app.Status.Image alone rendered the prior image against the CURRENT spec,
		// so a canceled config_change still shipped: the pod template picked up the
		// already-rewritten Secrets and a new pod served the canceled value. Pointing
		// the projection at the last served release's snapshot reverts both together,
		// and the saved spec is deliberately left alone — the change stays saved and a
		// later deploy ships it (t002 step 2).
		//
		// If that release has no snapshot (it predates t001, or GC reclaimed it beyond
		// the retained window) the projection is left as it is: restoring the image
		// only is the honest outcome and matches pre-m152 behaviour.
		if _, err := r.settleConfigSnapshotTo(ctx, app, successfulReleaseGeneration(app)); err != nil {
			return r.fail(ctx, app, "DeployFailed", err)
		}
		image := app.Status.Image
		if app.Spec.HasImagePorts() {
			// status.image can already describe the failed rollout. The serving
			// network binds the last ready image and ports to its active revision.
			// Restore the projection metadata too, including when its recorded
			// pod template is unavailable. Keep ArtifactImage for a later deploy.
			heldCandidate := webImageReleaseHeld(app)
			serving := app.Status.ServingNetwork
			// A port change that routed early and then failed has moved
			// ServingNetwork to the candidate; the network it replaced is the
			// served one (w4/428).
			if restoreServedNetwork(app) {
				serving = app.Status.ServingNetwork
			}
			// A rollout records its release active once every pod of it is
			// Ready (w4/405), a pass before promoteImageNetwork moves the
			// serving network to it. A cancel settling in that window (on the
			// release it left running, w8/m117) settles on that release's own
			// network, which the dispatch below promotes.
			if candidate := app.Status.ImageNetwork; candidate != nil && candidate.Revision == app.Status.ActiveRevision &&
				(serving == nil || serving.Revision != app.Status.ActiveRevision) {
				serving = candidate
			}
			if serving == nil || serving.Revision != app.Status.ActiveRevision || serving.Image == "" {
				return r.fail(ctx, app, reasonImageMetadataUnavailable, fmt.Errorf("served release has no matching image network metadata"))
			}
			if heldCandidate {
				if err := r.pinServedThroughCancel(ctx, app, serving); err != nil {
					return r.fail(ctx, app, "DeployFailed", err)
				}
			}
			app.Status.ImageNetwork = serving.DeepCopy()
			image, port = serving.Image, int(serving.PrimaryPort)
		}
		res, err := r.dispatchRuntime(ctx, app, image, port)
		res.RequeueAfter = soonerRequeue(res.RequeueAfter, poll)
		return res, err
	}
	// Canceled, not Failed: the Condition below has always said "BuildCanceled",
	// but the coarse phase reused PhaseFailed, so the service reported an error
	// for something the user did on purpose — contradicting its own deploy row,
	// which reads "canceled" (w6/m52). Nothing here failed; there is simply no
	// release yet.
	// Nothing served, so the canceled release is all that would run: stop it,
	// as a canceled deploy runs nothing on Render, rather than leave a rolling
	// first release's pods restarting (w1/132). The template, Service and
	// Ingress stay; the next release scales it back up.
	if scalableRuntime(app) {
		if err := r.scaleDeploymentToZero(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
	}
	app.Status.Phase = appv1alpha1.PhaseCanceled
	app.Status.ObservedGeneration = app.Generation
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: "BuildCanceled",
		Message: "build canceled before a release became available", ObservedGeneration: app.Generation,
	})
	return ctrl.Result{RequeueAfter: poll}, updateStatusIfChanged(ctx, r.Client, app)
}

// observeCanceledPreDeploy records how a canceled release's pre-deploy step
// ended (w5/085). A cancel, whether the user's or a suspend that ended the
// rollout, leaves a running step to finish. Nothing gates on it any more, so
// reconcilePreDeploy stops reading its Job, but bex-api projects this verdict
// onto the canceled deploy, which otherwise reads "canceled" for a migration
// that ran. It only sets status.preDeploy, for the pass's own status write to
// persist: the verdict neither fails the service nor rolls the release. It
// returns how soon to look again while the Job runs, zero once there is nothing
// to observe. Nobody waits on this verdict, and the step's pod ending already
// triggers a pass, so the look-again is the unhurried child-health cadence.
func (r *AppReconciler) observeCanceledPreDeploy(ctx context.Context, app *appv1alpha1.App) time.Duration {
	pd := app.Status.PreDeploy
	if gen, ok := canceledReleaseGeneration(app); !ok || pd == nil || pd.Generation != gen ||
		pd.Status != appv1alpha1.PreDeployRunning || pd.Job == "" {
		return 0
	}
	job := &batchv1.Job{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: pd.Job}, job); err != nil {
		if apierrors.IsNotFound(err) {
			return 0 // reaped before anyone read it: the deploy keeps "canceled"
		}
		logf.FromContext(ctx).Error(err, "read canceled release's pre-deploy Job", "app", app.Name, "job", pd.Job)
		return childHealthRequeue
	}
	ended, ok := r.preDeployEnded(ctx, job, *pd)
	if !ok {
		return childHealthRequeue
	}
	app.Status.PreDeploy = &ended
	return 0
}

// resolveDeployImage settles which image this pass deploys — prebuilt, a reused
// artifact, or one built from git — and stamps the resolved artifact identity on
// status. halted reports that the phase already produced this reconcile's
// terminal outcome (a direct static publish, a build that halted the pass, or a
// prior release held while the new one has no image), so the caller must return
// (res, err) instead of dispatching.
func (r *AppReconciler) resolveDeployImage(ctx context.Context, app *appv1alpha1.App, decision appReleaseDecision, port int) (image string, res ctrl.Result, halted bool, err error) {
	// A static site's release has its own publish lifecycle: a direct publish,
	// a retained-publication restore (Restart or Rollback, w32/101), or a built
	// site's publish Job and first-deploy host handover (w8/m460). When a saved
	// change waits for a deploy (decision.sourcePending — including under
	// Override overlap policy), a finishing static release continues into
	// reconcileKubernetes on its own artifact so its publish Job or handover
	// completes; an unbuilt, failed, or never-dispatched static release holds
	// the served revision's routing instead (w32/003).
	if decision.sourcePending && app.Spec.Type == appv1alpha1.TypeStaticSite {
		res, err := r.resolvePendingStaticRelease(ctx, app, port)
		return "", res, true, err
	}
	// A never-deployed service has no active artifact yet, so Update Source must
	// simply wait; the next deploy annotation re-enters with sourcePending=false.
	if decision.sourcePending && app.Status.Image == "" {
		return "", ctrl.Result{}, true, nil
	}
	// A save after a failed build leaves the release generation on the failed
	// one. Dispatching the serving image under it would roll a new pod template
	// with no deploy (w8/289). Hold the active release instead.
	if decision.sourcePending && releaseRevision(app) != app.Status.ActiveRevision && terminalBuildFailureRecorded(app) {
		if held, res, err := r.holdPendingArtifact(ctx, app, ctrl.Result{}); held {
			return "", res, true, err
		}
	}
	// A static rollback or restart restores the target's retained publication
	// (w4/m197, w32/049): nothing to build, and no image to extract through
	// today's settings. Stamp the resolved artifact identity so an in-flight
	// copy is recognized as finishing if a save arrives mid-copy (w32/101). The
	// selection is static-only; any other type refuses it rather than running
	// it as a runtime selection.
	if ref := staticRestoreSelection(app); ref != nil {
		if app.Spec.Type != appv1alpha1.TypeStaticSite || r.Mode != ModeKubernetes {
			res, err := r.fail(ctx, app, "BadSpec", fmt.Errorf("a retained static publication can only be restored by a static_site on the kubernetes runtime"))
			return "", res, true, err
		}
		app.Status.ArtifactFingerprint = decision.desired.artifact
		app.Status.ArtifactImage = ref.Image
		res, err := r.reconcileKubernetes(ctx, app, ref.Image, port)
		return "", res, true, err
	}
	image, artifactResolved := reusableArtifactImage(app, decision)
	if res, halted, err := r.checkLinkedSelectedImage(ctx, app); halted {
		return "", res, true, err
	}
	if rebased, err := r.resolveRollbackNativeBase(ctx, app, decision, image); err != nil {
		return "", ctrl.Result{}, true, err
	} else {
		image = rebased
	}
	// Direct static publish (w9/010): a repo-backed static_site with no
	// Dockerfile path, no build command, and no native runtime has nothing to
	// build — Render publishes the repo's publish directory as-is. Skip the
	// build plane entirely; reconcileStaticSite dispatches a clone-mode publish
	// Job (image stays ""). An explicit dockerfilePath/buildCommand/runtime/
	// builder keeps the build path (the built image's publishPath holds the
	// site).
	if directStaticPublish(app) {
		// Direct static publishing has no OCI image, but ActiveRevision remains the
		// success gate. Recording its source identity here is safe: a failed publish
		// keeps the old ActiveRevision, and its verdict ends the release
		// (failedPublish).
		app.Status.ArtifactFingerprint = decision.desired.artifact
		app.Status.ArtifactImage = ""
		if r.Mode != ModeKubernetes {
			res, err := r.fail(ctx, app, "BadSpec", fmt.Errorf("static_site requires the kubernetes runtime"))
			return "", res, true, err
		}
		res, err := r.reconcileKubernetes(ctx, app, "", port)
		return "", res, true, err
	}
	// A release without an image yet leaves the prior release serving: a suspended
	// App reuses that release's image instead of building, and a build that halts
	// has nothing to roll. Hold the prior release's replicas and routing rather than
	// writing the unbuilt release onto its template (w1/m157).
	if parkedBySuspend(app) && image != "" && !artifactResolved && app.Spec.Type != appv1alpha1.TypeStaticSite {
		if held, res, err := r.holdPendingArtifact(ctx, app, ctrl.Result{}); held {
			return "", res, true, err
		}
	}
	if image == "" && app.Spec.BuildSource != nil {
		linked, res, linkHalted, err := r.linkedBuildImage(ctx, app)
		if linkHalted {
			return "", res, true, err
		}
		image, artifactResolved = linked, true
	}
	if image == "" {
		r.routeFirstDeploy(ctx, app)
		built, res, buildHalted, err := r.buildFromSource(ctx, app, decision.desired.artifact)
		if buildHalted {
			if err == nil {
				if held, heldRes, heldErr := r.holdPendingArtifact(ctx, app, res); held {
					return "", heldRes, true, heldErr
				}
			}
			return "", res, true, err
		}
		image, artifactResolved = built, true
	}
	if artifactResolved {
		app.Status.ArtifactFingerprint = decision.desired.artifact
		app.Status.ArtifactImage = image
	}
	return image, ctrl.Result{}, false, nil
}

// resolvePendingStaticRelease finishes an in-flight static publish, restore
// copy, or first-deploy handover when a save-only update is pending, and
// otherwise holds the served revision's routing without republishing.
func (r *AppReconciler) resolvePendingStaticRelease(ctx context.Context, app *appv1alpha1.App, port int) (ctrl.Result, error) {
	if r.Mode != ModeKubernetes {
		return ctrl.Result{}, nil
	}
	if staticReleaseFinishing(app) {
		image := app.Status.ArtifactImage
		if ref := staticRestoreSelection(app); ref != nil {
			image = ref.Image
		} else if releaseRevision(app) == app.Status.ActiveRevision && app.Status.Image != "" {
			image = app.Status.Image
		}
		return r.reconcileKubernetes(ctx, app, image, port)
	}
	if held, res, err := r.holdPendingStaticArtifact(ctx, app, ctrl.Result{}); held {
		return res, err
	}
	return ctrl.Result{}, nil
}

// dispatchRuntime hands the resolved image to the configured runtime.
func (r *AppReconciler) dispatchRuntime(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, error) {
	if r.Mode == ModeKubernetes {
		return r.reconcileKubernetes(ctx, app, image, port)
	}
	return r.reconcileOpenSandbox(ctx, app, image, port)
}

// buildObserveRequeue is how often a reconcile re-reads an in-flight build's
// Job/Image while it runs — the non-blocking cadence internal/predeploy uses for
// pre-deploy Jobs (ADR060 §D1). A build takes minutes, so a few-second poll is
// cheap and frees the reconcile worker between reads.
const buildObserveRequeue = 5 * time.Second

// buildDatastoreWaitRequeue paces a build held for a linked datastore that is
// still being created (w8/m129).
const buildDatastoreWaitRequeue = 10 * time.Second

// refuseBuildOutOfMinutes fails the release when the workspace is out of
// build minutes with no way to buy more (docs/ADR030 §13): no new build starts
// this month, as Render stops pipeline tasks. A build already running
// finishes. halted reports that the caller stops with (res, err).
func (r *AppReconciler) refuseBuildOutOfMinutes(ctx context.Context, app *appv1alpha1.App) (halted bool, res ctrl.Result, err error) {
	if !appv1alpha1.BuildMinutesExhaustedIn(app, time.Now()) {
		return false, ctrl.Result{}, nil
	}
	started, err := build.ReleaseBuildStarted(ctx, r.buildPlaneClient(), r.buildNamespaces(app.Namespace), app.Name, string(app.UID), releaseBuildRevision(app))
	if err != nil {
		res, err = r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, fmt.Errorf("finding the release's build: %w", err))
		return true, res, err
	}
	if started {
		return false, ctrl.Result{}, nil
	}
	// Through %s: the tenant reads it as sentences, period included.
	res, err = r.fail(ctx, app, appv1alpha1.ReasonBuildMinutesExhausted, fmt.Errorf("%s", appv1alpha1.BuildMinutesExhaustedMessage))
	return true, res, err
}

// buildFromSource resolves the image for a repo-backed App by dispatching an
// in-cluster build and OBSERVING it without blocking (ADR060 §D1): one
// create-if-absent + one read per reconcile, requeuing while the build runs.
// halted=true means this reconcile pass must stop and return (res, err): the
// credential gate, the per-workspace cap, a still-running build (requeue), a
// build failure that has already recorded its status, or a succeeded build
// whose artifact write failed (requeue). Over a serving prior release,
// resolveDeployImage holds that release's runtime instead (holdPendingArtifact).
// The image is the only output on success.
//
// Supersede semantics (ADR060 §D1a): this never cancels a running build. The
// generation whose build is in flight is pinned by prepareAppReleaseDecision
// until it resolves, so releaseBuildRevision here is always the running build's
// revision — a newer push is coalesced into the pending slot and picked up once
// this build completes and the release advances.
func (r *AppReconciler) buildFromSource(ctx context.Context, app *appv1alpha1.App, artifact string) (string, ctrl.Result, bool, error) {
	halt := func(res ctrl.Result, err error) (string, ctrl.Result, bool, error) {
		return "", res, true, err
	}
	if app.Spec.Repo == "" {
		return halt(r.fail(ctx, app, "BadSpec", fmt.Errorf("one of spec.image or spec.repo is required")))
	}
	// A service created from a repository with no commits has nothing to clone:
	// it waits for its first deploy instead of failing one (w4/m995).
	if _, empty := app.Annotations[appv1alpha1.AnnotationRepoEmpty]; empty {
		r.setPhaseWith(ctx, app, appv1alpha1.PhasePending, appv1alpha1.ReasonRepoEmpty, appv1alpha1.RepoEmptyMessage, false)
		return halt(ctrl.Result{}, nil)
	}
	// A terminally failed build for THIS RELEASE generation is settled (w2/m82
	// t006): the Build condition r.fail wrote is the durable marker. Everything
	// below this gate dispatches or observes a build Job — and EnsureBuild is
	// create-if-absent, so once the failed Job is TTL-reaped (or an operator
	// restart resyncs the App), re-entering would re-create the Job and re-run
	// the whole doomed build (2026-08-20 evidence: a customer service re-ran npm
	// install 3 days after its failure; beancount-forum re-ran a failing clone
	// for 18 days). Halting here also keeps setPhase(PhaseBuilding) from
	// overwriting the Failed marker, which is what double-metered the outcome
	// through the recorded-gate below. A tenant deploy advances the release
	// generation and the condition's ObservedGeneration no longer matches, so
	// this gate opens again — including for a deploy that was already queued
	// behind THIS build when it failed (w6/m100), which is the case the old
	// metadata.generation comparison stranded. The predeploy analogue's terminal
	// bookkeeping is the same pattern.
	if terminalBuildFailureRecorded(app) {
		return halt(ctrl.Result{}, nil)
	}
	ref := effectiveDeployRef(app.Spec)
	// Tag by release generation: a deploy trigger (including a webhook redeploy
	// that stamps spec.restartedAt) yields a new tag, while an operational spec
	// generation retains the current tag/artifact.
	//
	// A fresh tag makes the built image fresh and
	// the Deployment re-pulls it. An in-cluster BuildKit Job does the work — no
	// docker daemon on the node.
	buildNs := r.buildNamespace(app.Namespace)
	builder := sourceBuilder(app)

	if halted, res, err := r.refuseBuildOutOfMinutes(ctx, app); halted {
		return halt(res, err)
	}

	// The build's serial push phase uses this App's repository-scoped Zot
	// credential. Zot hot-reloads the htpasswd and ACL Secrets, but only once
	// the kubelet has projected the write into its pod, so a new App's freshly
	// minted credential may not be active for a few seconds. The workload gate
	// in reconcileKubernetes is necessarily too late for this path: the image
	// must be pushed before there is an image to roll out. Prove activation
	// before creating the build Job so a healthy build cannot fail at its final
	// push with a misleading BuildFailed/authentication-required error.
	if r.PerAppRegistry != nil && r.Registry != "" {
		if res, halted := r.awaitRegistryCredActive(ctx, app, appv1alpha1.PhaseBuilding,
			"registry credential probe failed before build; requeueing",
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedBuildCred)); halted {
			return halt(res, nil)
		}
	}

	buildClient := r.buildPlaneClient()

	// Build admission (w7/m9 per-workspace cap; docs/ADR060 D6 cluster-wide
	// ceiling): hold off when a cap is reached — requeue until a slot opens rather
	// than starting another build. The caps gate only a NEW dispatch: once builds
	// are observed across many reconciles (§D1), an App already building must
	// never be stalled by a cap (it would deadlock on its own build), so the whole
	// gate is skipped when this pass only observes the App's own build.
	caps := r.buildCaps(app)
	if len(caps) > 0 {
		observing, err := build.ObservingAppBuild(ctx, buildClient, r.buildNamespaces(app.Namespace), app.Name, string(app.UID), releaseBuildRevision(app))
		if err != nil {
			return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, fmt.Errorf("counting app builds: %w", err)))
		}
		if !observing {
			msg, err := r.admitBuild(ctx, app, caps, buildClient)
			if err != nil {
				return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, err))
			}
			if msg != "" {
				r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuildQueued, msg,
					holdBuild(app, appv1alpha1.BuildHoldAdmission, time.Now()))
				return halt(ctrl.Result{RequeueAfter: 30 * time.Second}, nil)
			}
		}
	}

	// The clone Secret (docs/ADR026-github-integration.md) that bex-api wrote lives
	// in the App's namespace, but the build Job runs in buildNs
	// (BEX_BUILD_NAMESPACE). When they differ, relocate it so BuildKit can read
	// GIT_AUTH_TOKEN — otherwise the build pod is CreateContainerConfigError
	// ("secret not found"). Mechanism-only: the operator just copies an opaque
	// Secret across namespaces; it never mints or inspects the token.
	if err := r.relocateBuildSecret(ctx, app, buildNs, app.Spec.CloneSecret, "clone secret"); err != nil {
		return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, err))
	}
	buildLiterals, inputs, wait, err := r.prepareSourceBuildEnv(ctx, app, buildNs, builder)
	if err != nil {
		return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, err))
	}
	if wait != "" {
		r.setBuildingPhase(ctx, app, reasonBuildQueued, wait, holdBuild(app, appv1alpha1.BuildHoldDatastore, time.Now()))
		return halt(ctrl.Result{RequeueAfter: buildDatastoreWaitRequeue}, nil)
	}
	buildRegistryPullSecret, buildPullRegistry, err := r.prepareBuildRegistrySecret(ctx, app, buildNs, builder)
	if err != nil {
		return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, fmt.Errorf("preparing Docker-build registry credential: %w", err)))
	}
	skipCacheImport := clearCacheApplies(app)
	if skipCacheImport {
		// A clear-cache rebuild must not let an older in-flight Job's cache-save
		// reinstall pre-clear layers after this Job exports a fresh cache. D1a's
		// "let the in-flight build finish" still holds for ordinary deploys; the
		// explicit clear request is the narrow exception (w7/m88 t004).
		if err := r.deleteSiblingBuildJobs(ctx, app, buildNs, releaseBuildRevision(app)); err != nil {
			return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, fmt.Errorf("clearing superseded builds before cache reset: %w", err)))
		}
		// kpack cannot skip restoring its one cache tag, so the clear moves the
		// App to a new one (build.Options.KpackCacheRef). Record it before the
		// build starts: the marker goes once this release builds, or as soon as
		// the next deploy supersedes it.
		if generation := releaseGeneration(app); app.Status.BuildCacheGeneration != generation {
			app.Status.BuildCacheGeneration = generation
			r.updateStatusRetrying(ctx, app, "buildCacheGeneration")
		}
	}
	opts := build.Options{
		Repo: app.Spec.Repo, Ref: ref, Branch: deployBranch(app.Spec), CloneNarrated: cloneNarrated(app), ExpectedCommit: expectedGitObjectID(app.Spec.BuildCommit), RootDir: app.Spec.RootDir,
		DockerfilePath: app.Spec.DockerfilePath, DockerContext: app.Spec.DockerContext,
		Name: app.Name, AppUID: string(app.UID),
		Registry: r.Registry, KpackRegistry: r.KpackRegistry,
		Builder:            builder,
		Runtime:            app.Spec.Runtime,
		StaticSite:         app.Spec.Type == appv1alpha1.TypeStaticSite,
		BuildOnly:          app.Spec.Type == appv1alpha1.TypeBuildSource,
		StaticPublishPath:  app.Spec.PublishPath,
		BuildCommand:       app.Spec.BuildCommand,
		StartCommand:       app.Spec.StartCommand,
		BuildEnv:           buildLiterals,
		RuntimeEnvSecret:   inputs.envSecret,
		NativeEnvRevision:  inputs.revision,
		NativeFilesSecrets: inputs.filesSecrets,
		NativeFiles:        inputs.files,
		NativeFileSizes:    inputs.fileSizes,
		ManagedOIDCSecret:  inputs.oidcSecret,
		ManagedOIDC:        inputs.oidc,
		// bex's own image runs the version resolver (w8/m51); unresolved, the
		// build keeps its runtime's default line.
		NativeResolverImage:  r.BackupHelperImage,
		NativeReadyImage:     r.nativeReadyImage(ctx, builder),
		ServiceCreatedAt:     app.CreationTimestamp.Time,
		Revision:             releaseBuildRevision(app),
		Namespace:            buildNs,
		KpackNamespace:       r.KpackNamespace,
		AppNamespace:         app.Namespace,
		Workspace:            app.Labels[labelWorkspace],
		CloneSecret:          app.Spec.CloneSecret,
		SignKeySecret:        r.TenantSignKeySecret,
		SignImage:            r.TenantSignImage,
		PushSecret:           r.buildJobPushSecret(app),
		SharedPushCredential: r.PerAppRegistry == nil,
		PullSecret:           buildRegistryPullSecret,
		PullRegistry:         buildPullRegistry,
		RegistryConfig:       usesBuildRegistryConfig(app, builder),
		BuildCache:           r.buildCacheAllowed(),
		CacheStore:           r.buildCacheStore(ctx, app, buildClient, buildNs),
		// Without workspace keys, the store's Secret is the bucket-wide one.
		SharedCacheCredential: r.BuildCacheKeys == nil,
		// bex's own image stores an S3 cache (cmd/cache-save); unresolved,
		// such builds run uncached.
		CacheSaveImage:       r.BackupHelperImage,
		SkipCacheImport:      skipCacheImport,
		KpackCacheGeneration: app.Status.BuildCacheGeneration,
		Client:               buildClient,
	}
	obs, err := build.EnsureBuild(ctx, opts)
	if err != nil {
		return halt(r.fail(ctx, app, appv1alpha1.ReasonBuildFailed, fmt.Errorf("dispatching build: %w", err)))
	}
	// When this pass read the build: a push it read as the kubelet reported
	// it is dated by this read, to the microsecond (stepEnd, w37/069).
	seen := time.Now()
	// The caps above are list-then-create, so two concurrent reconciles can each
	// see the same free slot. Re-count on the one pass that actually created a
	// build and shed the excess (docs/ADR060 D6) — self-correcting, and still not
	// a distributed lock.
	if obs.Created {
		shed, err := r.shedBuildOvershoot(ctx, app, buildClient)
		if err != nil {
			// The build itself is healthy; an overshoot that outlives one reconcile
			// is a capacity nuisance, not a reason to fail the tenant's deploy.
			logf.FromContext(ctx).Error(err, "re-count after build create failed; leaving the overshoot in place", "app", app.Name)
		} else if shed {
			r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuildQueued,
				appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedSlotTaken),
				holdBuild(app, appv1alpha1.BuildHoldAdmission, time.Now()))
			return halt(ctrl.Result{RequeueAfter: 30 * time.Second}, nil)
		}
		r.linkNativeBase(ctx, app, builder, build.NativeImageBase(opts))
	}
	// The build exists now: the hold before it is over (status.buildHold), and
	// how it clones is recorded (status.cloneLines). Every branch below writes
	// status, the waiting ones told explicitly.
	dispatchRecorded := recordBuildDispatch(app, obs, time.Now())
	r.endBuildReach(ctx, app, buildNs, obs.Phase)
	r.endPriorNativeEnv(ctx, app, inputs.envSecret, obs.Phase)
	// An attempt that read the build's tokens failed and the Job runs
	// another: that one reads tokens signed after it (w41/021). Best-effort:
	// the next pass counts the attempts again.
	if err := r.spendBuildManagedOIDC(ctx, app, buildNs, obs.SpentManagedOIDCAttempts); err != nil {
		logf.FromContext(ctx).Error(err, "spending the build's Managed OIDC tokens", "app", app.Name)
	}
	switch obs.Phase {
	case build.PhaseSucceeded:
		return r.storeBuiltArtifact(ctx, app, obs, seen, buildNs, artifact)
	case build.PhaseFailed:
		r.endBuildManagedOIDC(ctx, app, buildNs, obs.Phase)
		view := viewForBuildFault(obs.Fault)
		// The failure branch needs a DIFFERENT marker: r.fail deliberately never
		// stamps Status.ObservedGeneration (successfulReleaseGeneration derives the
		// last good release from it, so a failed build must not advance it). The
		// Build condition r.fail itself writes is the durable marker: reason plus
		// the RELEASE generation that actually built (w6/m100), already persisted
		// in status, so it survives a manager restart without an extra write.
		//
		// Once that condition is recorded, do NOT call r.fail again: it returns an
		// error, so controller-runtime logs Reconciler ERROR and requeues ~20×/h
		// until the Job's TTL reaps it. Metering on that gate counted one failure
		// ~20 times and — since w7/m83 — re-observed the same queue wait into the
		// histogram the p95 capacity alert pages on. Returning nil with no
		// requeue holds the pass terminal without re-failing or re-metering: a
		// first release stays Failed until a watch event (the tenant bumping
		// generation) re-enters here, and a serving prior release keeps
		// converging on its own cadence (holdPendingArtifact).
		if buildOutcomeAlreadyRecorded(app, view.reason) {
			return halt(ctrl.Result{}, nil)
		}
		recordBuildRunSeconds(obs.RunSeconds)
		recordBuildOutcome(view.outcome)
		if obs.Fault == build.FaultInfra {
			recordBuildInfraFailure(app.Labels[labelWorkspace])
		}
		r.meterBuildSignals(ctx, app, buildNs, obs)
		r.wakeHeldBuilds(ctx, app.Namespace)
		// The Job/pod identity and Kubernetes' own verdict stay in the operator
		// log, where they are useful; the tenant-facing message carries the
		// failing step's own captured output instead (w6/m123 — the raw Job
		// text leaked the bex-build namespace, the internal Job naming scheme,
		// and PodFailurePolicy internals to the tenant).
		logf.FromContext(ctx).Info("build failed",
			"app", app.Name, "fault", string(obs.Fault), "step", obs.FailedStep, "oomKilled", obs.OOMKilled, "exitCode", obs.ExitCode, "jobMessage", obs.Message)
		stampBuildRun(app, obs.StartedAt, obs.FinishedAt)
		stampBuildFailure(app, obs)
		return halt(r.fail(ctx, app, view.reason, errors.New(buildFailureMessage(view, obs))))
	case build.PhaseWaiting:
		// Dispatched, but no pod placed yet — capacity wait. Report BuildQueued so
		// the control plane's build budget restarts on the queued→building edge
		// (a build that waits for a node must not spend that wait from its own
		// budget; the 2026-08-11 misattribution incident, ADR034 §3).
		r.setBuildingPhase(ctx, app, reasonBuildQueued,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedCapacity, appv1alpha1.DeployReasonParam{Name: "detail", Value: obs.Message}),
			dispatchRecorded)
		return halt(ctrl.Result{RequeueAfter: buildObserveRequeue}, nil)
	default: // build.PhaseBuilding — a pod is placed and compiling
		r.setBuildingPhase(ctx, app, reasonBuilding, "Building image from "+app.Spec.Repo, dispatchRecorded)
		return halt(ctrl.Result{RequeueAfter: buildObserveRequeue}, nil)
	}
}

// storeBuiltArtifact settles a succeeded build: it stores the artifact before
// anything else can end the pass, then meters the build. Until the artifact is
// stored, every pass re-enters buildFromSource for a build that already
// succeeded: admission, the digest lookup and the metering again (w5/108).
// Once it is, resolveDeployImage reuses it. seen is when the pass read obs.
func (r *AppReconciler) storeBuiltArtifact(ctx context.Context, app *appv1alpha1.App, obs build.Observation, seen time.Time, buildNs, artifact string) (string, ctrl.Result, bool, error) {
	image := r.pinBuiltImage(ctx, app, obs.Image)
	app.Status.ArtifactFingerprint, app.Status.ArtifactImage = artifact, image
	// Stop minting in the same write that claims the build outcome. A retrying
	// token cleanup write must not advance a stale pass past the artifact CAS.
	hadBuildTokens := app.Status.BuildManagedOIDC != nil
	app.Status.BuildManagedOIDC = nil
	// The build's own window rides the same write, so bex-api dates
	// build_ended at the image push, not at the pass that saw the rollout
	// begin (w33/m569), to the microsecond when this pass read the push as
	// it was reported, as Render dates a build that succeeded (w37/069). A
	// failed build keeps its Job's whole second, as Render's reads. A static
	// site's build ends with its publish instead (w4/493), which bex-api
	// dates when it sees the publish's outcome.
	if app.Spec.Type != appv1alpha1.TypeStaticSite {
		stampBuildRun(app, obs.StartedAt, stepEnd(obs.FinishedAt, seen, obs.StartedAt))
	}
	// An unconditional write, not updateStatusIfChanged: a pass that read the
	// App before an earlier pass stored this artifact must conflict here. Its
	// cache may have caught up since, and a skipped write would let it meter
	// the build again.
	if err := r.writeAppStatus(ctx, app); err != nil {
		return "", ctrl.Result{}, true, err
	}
	if hadBuildTokens {
		r.cleanupBuildManagedOIDC(ctx, app, buildNs)
	}
	// Earlier releases' kpack artifacts are spent once this one is stored. A
	// failed prune is retried by the next stored build and swept with the App.
	owner := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID)}
	if err := build.PruneKpackRevisions(ctx, r.buildPlaneClient(), r.buildNamespaces(app.Namespace), owner, releaseBuildRevision(app)); err != nil {
		logf.FromContext(ctx).Error(err, "prune earlier releases' kpack artifacts", "app", app.Name)
	}
	// Meter once per build, not once per reconcile: only the pass whose write
	// above stored the artifact gets here. ObservedGeneration, the same gate the
	// user-cancel counter uses (settleCanceledRelease), stays as a backstop.
	if app.Status.ObservedGeneration != app.Generation {
		recordBuildOutcome(buildOutcomeSucceeded)
		recordBuildRunSeconds(obs.RunSeconds)
		r.meterBuildSignals(ctx, app, buildNs, obs)
		r.consumeClearCacheAnnotation(ctx, app)
		r.wakeHeldBuilds(ctx, app.Namespace)
	}
	return image, ctrl.Result{}, false, nil
}

func expectedGitObjectID(value string) string {
	if len(value) != 40 && len(value) != 64 {
		return ""
	}
	for _, c := range value {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return ""
		}
	}
	return value
}

// consumeClearCacheAnnotation drops a spent clear-cache marker once its release
// has built successfully, so a later normal deploy cannot inherit SkipCacheImport.
func (r *AppReconciler) consumeClearCacheAnnotation(ctx context.Context, app *appv1alpha1.App) {
	if !clearCacheApplies(app) {
		return
	}
	if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		delete(meta.Annotations, appv1alpha1.AnnotationClearCacheReleaseGeneration)
		if len(meta.Annotations) == 0 {
			meta.Annotations = nil
		}
	}); err != nil {
		logf.FromContext(ctx).Error(err, "clearing spent clear-cache annotation", "app", app.Name)
	}
}

// deleteSiblingBuildJobs removes other active build Jobs for this App so an
// older cache-save cannot overwrite a clear-cache rebuild's fresh export. The
// Job for keepRevision is left alone (it may already exist from a retry).
func (r *AppReconciler) deleteSiblingBuildJobs(ctx context.Context, app *appv1alpha1.App, buildNs, keepRevision string) error {
	keep := build.JobName(app.Name, keepRevision)
	var jobs batchv1.JobList
	sel := build.AppBuildSelector(app.Name, string(app.UID))
	if err := r.buildPlaneClient().List(ctx, &jobs, client.InNamespace(buildNs), sel); err != nil {
		return err
	}
	var errs []error
	for i := range jobs.Items {
		if jobs.Items[i].Name == keep {
			continue
		}
		if err := build.StopJob(ctx, r.buildPlaneClient(), &jobs.Items[i]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// recordedBuildVerdict returns the terminal build-failure reason already
// recorded for the release generation this pass is about to build, and whether
// one exists. Both build gates read it, so they can never disagree about which
// generation a verdict belongs to.
//
// It compares against the RELEASE generation, not metadata.generation (w6/m100).
// Those coincide for a solo deploy, but diverge exactly where this used to
// strand a service: a second deploy patched the spec (bumping metadata.generation
// to G2) while G1's build was still running, prepareAppReleaseDecision pinned the
// release to G1 (ADR060 §D1a), and G1's build then failed. Reading
// metadata.generation took a G1 failure for G2's verdict, so buildFromSource's
// gate halted forever — G2's build was never dispatched, Status.ReleaseGeneration
// never left G1 (the in-memory advance was discarded with the halted pass), and
// bex-api's queued deploy row waited on that advance until a human clicked
// Cancel. Reading the release generation lets the pending generation through
// while keeping the failed one settled: a generation whose failure is recorded
// still matches its own record.
//
// The Build condition alone carries the verdict: fail() writes it on every
// build failure, so a status write that replaces Ready cannot erase it. A
// Build condition stamped with another generation reports "no verdict".
func recordedBuildVerdict(app *appv1alpha1.App) (string, bool) {
	cond := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionBuild)
	if cond == nil {
		return "", false
	}
	return cond.Reason, cond.ObservedGeneration == releaseGeneration(app)
}

// buildOutcomeAlreadyRecorded reports whether the release generation now being
// built has already been metered with this terminal reason.
func buildOutcomeAlreadyRecorded(app *appv1alpha1.App, reason string) bool {
	recorded, ok := recordedBuildVerdict(app)
	return ok && recorded == reason
}

// terminalBuildFailureRecorded reports whether the release generation this pass
// is about to build already failed terminally (any build-failure class). It
// gates re-DISPATCH (buildFromSource's entry), where the exact reason doesn't
// matter — only that this generation's verdict is in — while
// buildOutcomeAlreadyRecorded gates METERING, where the reason must match so a
// reclassified fault (infra → tenant) still meters its own outcome once.
func terminalBuildFailureRecorded(app *appv1alpha1.App) bool {
	recorded, ok := recordedBuildVerdict(app)
	return ok && appv1alpha1.IsBuildFailureReason(recorded)
}

// meterBuildSignals records the pod-derived build series (queue wait, push
// duration/errors, classified retries, a native build's export seconds) for
// one finished build, and logs the export's seconds with the Job's name.
//
// Failure to read is logged, never fatal: these are observability series, and
// a Job its TTL reaped legitimately 404s, so a missing signal is an expected
// outcome rather than an error worth surfacing. A buildpack build's Job is its
// source Job (w41/m14): its signals are the clone's and the source upload's,
// and its kpack Build has no Job to read.
func (r *AppReconciler) meterBuildSignals(ctx context.Context, app *appv1alpha1.App, buildNs string, obs build.Observation) {
	jobName := build.JobName(app.Name, releaseBuildRevision(app))
	sig, err := build.ReadSignals(ctx, r.buildPlaneClient(), buildNs, jobName)
	// bex-api bills the build from its placement to its image push and skips
	// a platform failure by these stamps (w6/m307, w33/012). The end and the
	// fault go on even without signals: a lost stamp bills from the Job's
	// startTime to its end and reads the fault off the Job's own failure
	// reason, which misses only the operator's overrides.
	if stampErr := build.StampMetering(ctx, r.buildPlaneClient(), buildNs, jobName, sig, obs); stampErr != nil {
		logf.FromContext(ctx).Error(stampErr, "build metering stamp failed; build_seconds falls back to the Job's own times", "app", app.Name)
	}
	if err != nil {
		logf.FromContext(ctx).V(1).Info("build signals unavailable; queue/push/retry series not metered",
			"app", app.Name, "job", jobName, "error", err.Error())
		return
	}
	recordBuildSignals(sig)
	if len(sig.Export) > 0 {
		kv := []any{"app", app.Name, "job", jobName}
		for _, part := range sig.Export {
			kv = append(kv, part.Part+"Seconds", part.Seconds)
		}
		logf.FromContext(ctx).Info("build export seconds", kv...)
	}
	logBuildPrepare(ctx, sig.Prepare)
	// Same once-per-build gate as the histogram above, which is what keeps a
	// re-reconcile of an already-finished build from counting one slow push
	// twice toward the trial's latency rule.
	if r.BuildCache {
		before := r.cacheTrial.stopReason()
		r.cacheTrial.observePush(time.Now(), sig.PushSeconds, sig.PushFailed)
		if after := r.cacheTrial.stopReason(); after != "" && before == "" {
			logf.FromContext(ctx).Info("build cache withdrawn by the trial breaker; builds dispatched from now on carry no cache phases",
				"reason", after, "app", app.Name, "pushSeconds", sig.PushSeconds, "pushFailed", sig.PushFailed)
		}
	}
}

// EnableBuildCacheTrial arms the trial breaker that bounds BEX_BUILD_CACHE
// (docs/ADR060 D3, .pm/w7/047). A zero deadline leaves only the push-latency and
// push-failure stop rules armed. Called once at manager start; a reconciler left
// without it caches without bounds, which is the development-cluster shape.
func (r *AppReconciler) EnableBuildCacheTrial(deadline time.Time) {
	r.cacheTrial = newBuildCacheTrial(deadline)
}

// buildCacheAllowed reports whether a build dispatched now carries cache phases:
// the configured gate AND the trial breaker still holding. Consulted at dispatch
// rather than cached on the reconciler because the breaker can trip between two
// builds of the same App.
func (r *AppReconciler) buildCacheAllowed() bool {
	if !r.BuildCache {
		return false
	}
	allowed := r.cacheTrial.allow(time.Now())
	publishBuildCacheEnabled(allowed)
	return allowed
}

// buildCacheStore is the store an App's build holds a key to: the bucket-wide
// Secret, or, where workspaces hold their own keys, its workspace's, which
// reaches only that workspace's prefix. A workspace whose key is not minted
// yet, or that cannot hold one, gets no Secret, so its build runs uncached:
// the cache only ever costs a build speed. The minter is asked for the key at
// once, so the next build holds it.
func (r *AppReconciler) buildCacheStore(ctx context.Context, app *appv1alpha1.App, cl client.Client, namespace string) build.CacheStore {
	store := r.BuildCacheStore
	if r.BuildCacheKeys == nil || !store.Configured() {
		return store
	}
	store.Secret = ""
	workspace := app.Labels[labelWorkspace]
	if !canonicalWorkspace.MatchString(workspace) {
		return store
	}
	var secret corev1.Secret
	err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: BuildCacheSecretName(workspace)}, &secret)
	if err == nil && holdsS3Key(&secret) {
		store.Secret = secret.Name
		return store
	}
	if err != nil && !apierrors.IsNotFound(err) {
		logf.FromContext(ctx).Error(err, "reading the workspace build-cache key; this build runs uncached", "workspace", workspace)
	}
	r.BuildCacheKeys.Kick(workspace)
	return store
}

// buildCap is one admission scope: which builds it covers, how many may run at
// once, and how to name it to the tenant. Returning the two caps
// as a list rather than open-coding each is what keeps the gate below and
// shedBuildOvershoot from ever disagreeing about which caps are in force — a
// disagreement between them would be a correction that sheds a build the gate
// had legitimately admitted.
type buildCap struct {
	// workspace scopes the count; empty means cluster-wide.
	workspace string
	limit     int
	noun      string
}

// fullMessage is what a release held by a full workspace cap reads.
func (c buildCap) fullMessage(active int) string {
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedBuildLimit, appv1alpha1.DeployReasonParam{Name: "noun", Value: c.noun},
		appv1alpha1.DeployReasonParam{Name: "active", Value: strconv.Itoa(active)}, appv1alpha1.DeployReasonParam{Name: "limit", Value: strconv.Itoa(c.limit)})
}

// clusterFullMessage is what a release held by the cluster ceiling reads. It
// carries no counts: a count would change with every slot that frees and turn
// each turnover into a status write per held release.
var clusterFullMessage = appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedClusterFull)

// admitBuild applies the caps to a new dispatch and returns why the release
// must wait, or "" to admit it. One build-plane listing answers every cap.
// Below the cluster ceiling a free slot still goes to whichever release ranks
// first in the fair order (fairOrderAhead), not to whichever held App's
// requeue happens to land first.
func (r *AppReconciler) admitBuild(ctx context.Context, app *appv1alpha1.App, caps []buildCap, cl client.Client) (string, error) {
	active, byWorkspace, err := build.ActiveBuildsByWorkspace(ctx, cl, r.buildNamespaces(app.Namespace))
	if err != nil {
		return "", fmt.Errorf("counting active builds: %w", err)
	}
	for _, c := range caps {
		if c.workspace != "" {
			if n := byWorkspace[c.workspace]; n >= c.limit {
				return c.fullMessage(n), nil
			}
			continue
		}
		if active >= c.limit {
			return clusterFullMessage, nil
		}
		ahead, err := r.fairOrderAhead(ctx, app, byWorkspace, time.Now())
		if err != nil {
			return "", fmt.Errorf("ranking held builds: %w", err)
		}
		if ahead >= c.limit-active {
			return clusterFullMessage, nil
		}
	}
	return "", nil
}

// buildCaps lists the admission caps in force for this App, narrowest first. The
// per-workspace cap cannot bite for an App without the workspace label
// (legacy/hand-applied) and so is absent then; both are absent at their `0`
// default, and the caller does no counting at all — so every configuration a cap
// does not affect issues exactly the API calls it did before.
func (r *AppReconciler) buildCaps(app *appv1alpha1.App) []buildCap {
	var caps []buildCap
	if workspace := app.Labels[labelWorkspace]; workspace != "" && r.MaxConcurrentBuilds > 0 {
		caps = append(caps, buildCap{workspace: workspace, limit: r.MaxConcurrentBuilds, noun: "workspace"})
	}
	if r.MaxActiveBuilds > 0 {
		caps = append(caps, buildCap{limit: r.MaxActiveBuilds, noun: "cluster"})
	}
	return caps
}

// shedBuildOvershoot re-counts the same caps the gate used after this reconcile
// created a build, and deletes the newest builds over each limit — reporting
// whether THIS App's build was one of them, so the caller re-queues instead of
// observing a Job it just deleted. Deleting the newest means the racer that did
// the least work backs off, and the ordering is total, so two racers converge on
// the same survivor.
func (r *AppReconciler) shedBuildOvershoot(ctx context.Context, app *appv1alpha1.App, cl client.Client) (bool, error) {
	mine := build.JobName(app.Name, releaseBuildRevision(app))
	shed := false
	for _, cap := range r.buildCaps(app) {
		deleted, err := build.TrimOvershoot(ctx, cl, r.buildNamespaces(app.Namespace), cap.workspace, cap.limit)
		for _, name := range deleted {
			if name == mine {
				shed = true
			}
		}
		if err != nil {
			return shed, err
		}
	}
	return shed, nil
}

// pinBuiltImage rewrites a freshly built mutable-tag reference to its immutable
// `<repo>:<tag>@<digest>` form (w9/013). The per-release `gen-N` tag RESETS
// on delete+recreate of the same App name, so a node that cached the previous
// incarnation's `gen-1` could silently run stale code; pinning to the digest
// the registry serves right after this build's push makes every downstream
// consumer (Deployment, CronJob, static-site publish Job, rollback's
// resolvedImage) pull exactly the built bytes. Resolution failure falls back
// to the tag with a logged warning — behavior then matches the pre-w9/013
// state (dev clusters where the registry is unreachable from the operator).
func (r *AppReconciler) pinBuiltImage(ctx context.Context, app *appv1alpha1.App, image string) string {
	if strings.Contains(image, "@") {
		return image // kpack builds already return a digest-pinned reference
	}
	prefix := r.Registry + "/"
	if !strings.HasPrefix(image, prefix) {
		return image
	}
	repo, tag, ok := strings.Cut(strings.TrimPrefix(image, prefix), ":")
	if !ok {
		return image
	}
	digest, err := r.resolveBuiltDigest(ctx, app, repo, tag)
	if err != nil {
		logf.FromContext(ctx).Error(err, "resolving built image digest; using the mutable tag",
			"app", app.Name, "image", image)
		return image
	}
	return image + "@" + digest
}

// resolveBuiltDigest picks the credential the operator itself can use against
// the registry: the App's own per-App credential when per-App registry auth is
// on (the identity EnsureActive just proved accepted), else the shared pull
// secret's basic-auth pair, else anonymous (the dev default).
func (r *AppReconciler) resolveBuiltDigest(ctx context.Context, app *appv1alpha1.App, repo, tag string) (string, error) {
	if r.PerAppRegistry != nil {
		return r.PerAppRegistry.ResolveBuiltDigestFor(ctx, appIdentity(app), app.Namespace, tag)
	}
	username, password := "", ""
	if r.RegistryPullSecret != "" {
		var sec corev1.Secret
		if err := r.buildPlaneClient().Get(ctx,
			client.ObjectKey{Namespace: app.Namespace, Name: r.RegistryPullSecret}, &sec); err == nil {
			username, password, _ = registry.BasicAuthFromDockerConfig(sec.Data[corev1.DockerConfigJsonKey], r.Registry)
		}
	}
	return registry.ResolveDigest(ctx, nil, r.Registry, repo, tag, username, password)
}

// tenantImagePullPolicy is Always for every tenant container, digest-pinned or
// not. A mutable tag must Always-pull, or a node can reuse a previous App
// lifetime's cached gen-N tag and run stale code (codex-security #29). A digest
// must too: with IfNotPresent a kubelet that already holds the image starts it
// without presenting the pod's pull credentials to the registry, so any
// workspace naming another workspace's private image@sha256 on a shared node
// would run it (w4/426). KubeletEnsureSecretPulledImages, on by default since
// v1.35, does not replace this: image GC deletes the records it relies on
// (docs/ADR022-tenant-isolation.md, Node image cache). Always costs a manifest
// check per container start; layers stay cached.
const tenantImagePullPolicy = corev1.PullAlways

// directStaticPublish reports whether the App takes the no-build static publish
// path (w9/010): a repo-backed static_site whose spec declares no build input
// at all — no prebuilt image, no Dockerfile path, no build command, no native
// runtime, no explicit builder (a native one without a runtime only projects a
// build command, so with none it builds nothing, w8/m59). Its publish Job clones the repo and uploads
// rootDir/publishPath as-is (Render's no-build static site); any declared
// build input keeps the build-then-extract path. A release the publish handed
// over because its root directory holds a dependency manifest builds instead
// (installHandedOver, w6/m786).
func directStaticPublish(app *appv1alpha1.App) bool {
	return app.Spec.Type == appv1alpha1.TypeStaticSite &&
		app.Spec.Image == "" && app.Spec.Repo != "" &&
		app.Spec.DockerfilePath == "" && app.Spec.BuildCommand == "" &&
		app.Spec.Runtime == "" &&
		(app.Spec.Builder == "" || app.Spec.Builder == build.BuilderAuto || app.Spec.Builder == build.BuilderNative) &&
		!installHandedOver(app)
}

// installHandedOver reports whether the direct publish of the release in
// flight handed it to the native static build (status.installHandover,
// w6/m786): its clone found a package.json or a Gemfile in the site's root
// directory, and Render installs such a site's dependencies before it
// publishes, build command or none. The release then builds natively with no
// build command, whose install step installs them and whose log reads
// Render's install lines and `==> Empty build command; skipping build`.
func installHandedOver(app *appv1alpha1.App) bool {
	h := app.Status.InstallHandover
	return h != nil && h.Generation == releaseGeneration(app)
}

// sourceBuilder is the builder of the release's source build: the spec's
// (effectiveBuilder), or the native static build, the one that installs a
// static site's dependencies, for a release the direct publish handed over
// (w6/m786).
func sourceBuilder(app *appv1alpha1.App) string {
	if installHandedOver(app) {
		return build.BuilderNative
	}
	return effectiveBuilder(app.Spec)
}

// handOverInstall records that the direct publish handed the release in
// flight over (installHandedOver), from a clone that started at cloneStarted.
// The release's artifact is a build now, unresolved until it succeeds, so no
// pass reads the release as a publish that is finishing.
func handOverInstall(app *appv1alpha1.App, cloneStarted time.Time) {
	rec := &appv1alpha1.InstallHandoverStatus{Generation: releaseGeneration(app)}
	if !cloneStarted.IsZero() {
		rec.CloneStartedAt = &metav1.Time{Time: cloneStarted}
	}
	app.Status.InstallHandover = rec
	app.Status.ArtifactFingerprint, app.Status.ArtifactImage = "", ""
}

// effectiveBuilder is the shared resolution of a spec's builder, which bex-api
// reads too (appv1alpha1.SpecBuilds).
var effectiveBuilder = appv1alpha1.EffectiveBuilder

// prepareSourceBuildEnv assembles what a source build receives beside its
// source: the literal env, the projected Secret inputs, and — for native and
// Dockerfile builds — reach to the workspace's own datastores (w8/m129) and
// services (w9/m495). A
// non-empty wait holds the dispatch as BuildQueued: a linked datastore is still
// being created, and the build's `migrate` must not run before it exists.
func (r *AppReconciler) prepareSourceBuildEnv(ctx context.Context, app *appv1alpha1.App, buildNs, builder string) ([]corev1.EnvVar, buildInputs, string, error) {
	literals := buildEnv(builder, app.Spec.Env)
	if builder == build.BuilderBuildpack {
		pendingService, err := r.servicePending(ctx, app)
		if err != nil {
			return nil, buildInputs{}, "", fmt.Errorf("checking linked services: %w", err)
		}
		if pendingService != "" {
			return nil, buildInputs{}, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedService,
				appv1alpha1.DeployReasonParam{Name: "service", Value: pendingService}), nil
		}
		projected, err := r.projectBuildpackBuildEnv(ctx, app, literals)
		if err != nil {
			return nil, buildInputs{}, "", err
		}
		// kpack cannot mount the env Secret (w1/121), so its build gets no
		// datastore credentials and no build reach either.
		return projected, buildInputs{}, "", r.reconcileBuildReach(ctx, app, buildNs, false)
	}
	pending, err := r.datastorePending(ctx, app.Namespace, buildEnvRefs(app))
	if err != nil {
		return nil, buildInputs{}, "", fmt.Errorf("checking linked datastores: %w", err)
	}
	if pending.kind != pendingDatastoreNone {
		return nil, buildInputs{}, pending.buildWaitMessage(), nil
	}
	pendingService, err := r.servicePending(ctx, app)
	if err != nil {
		return nil, buildInputs{}, "", fmt.Errorf("checking linked services: %w", err)
	}
	if pendingService != "" {
		return nil, buildInputs{}, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedService,
			appv1alpha1.DeployReasonParam{Name: "service", Value: pendingService}), nil
	}
	// Native builds and Dockerfile builds (including "auto", which builds the
	// repo's Dockerfile) both receive the merged env and secret files: a
	// Dockerfile build as build args and Render-id build secrets, as on Render
	// (w1/m178). Its literals reach BuildKit directly, so they need no Secret,
	// and only native builds use the cache revision they feed. Render's
	// build-time platform variables ride along (w5/m148); the commit is added
	// in the build pod, the only place that knows it. RENDER_API_URL is added
	// when BEX_API_PUBLIC_URL is set and the release does not configure it
	// itself (w6/m720).
	release, err := r.inFlightRelease(ctx, app)
	if err != nil {
		return nil, buildInputs{}, "", err
	}
	renderAPIURL, err := r.renderAPIURLDefault(ctx, release)
	if err != nil {
		return nil, buildInputs{}, "", err
	}
	literals = withBuildRenderAPIURL(withBuildPlatformEnv(literals, app, r.BaseDomain), renderAPIURL)
	projectLiterals := literals
	if builder != build.BuilderNative {
		projectLiterals = nil
	}
	inputs, err := r.projectBuildInputs(ctx, app, buildNs, projectLiterals)
	if errors.Is(err, errBuildEnvRefPending) {
		return nil, buildInputs{}, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedDatastore), nil
	}
	if err != nil {
		return nil, buildInputs{}, "", err
	}
	// Build Sources (TypeBuildSource) are shared bds- carriers with no single
	// srv- service identity for Render's OIDC sub claim; exclude them so a
	// build source carrying an OIDC trigger env var builds normally
	// instead of waiting on an unmintable token (ADR116 D12, w2/m480).
	if app.Spec.Type != appv1alpha1.TypeBuildSource {
		if inputs.oidcSecret, inputs.oidc, err = r.projectBuildManagedOIDC(ctx, app, release, buildNs); err != nil {
			return nil, buildInputs{}, "", err
		}
	}
	// The build may reach its own workspace's datastores and services and
	// nothing else (docs/ADR022-tenant-isolation.md § Build reach); revoked at
	// the build's terminal observation in buildFromSource, when a cancel
	// settles (endCanceledBuild), or when the App is deleted.
	if err := r.reconcileBuildReach(ctx, app, buildNs, true); err != nil {
		return nil, buildInputs{}, "", err
	}
	return literals, inputs, "", nil
}

// relocateBuildSecret copies one App-namespace Secret next to the build Job
// when the build runs in a different namespace. A missing name or a same-
// namespace build is a no-op, so callers need no guard of their own. label
// names the secret in the error a failure produces.
func (r *AppReconciler) relocateBuildSecret(ctx context.Context, app *appv1alpha1.App, buildNs, secretName, label string) error {
	if secretName == "" || buildNs == app.Namespace {
		return nil
	}
	if err := r.copyCloneSecret(ctx, app, app.Namespace, buildNs, secretName); err != nil {
		return fmt.Errorf("relocating %s to %s: %w", label, buildNs, err)
	}
	return nil
}

// buildInputs is what a native or Dockerfile build receives beside its source:
// the merged env Secret, the opaque native cache revision covering env and file
// bytes, and the secret-files Secrets (packSecretFiles) with their sorted file
// names and sizes.
type buildInputs struct {
	envSecret, revision string
	filesSecrets, files []string
	fileSizes           map[string]int
	// oidcSecret and oidc are a service build's Managed OIDC tokens
	// (projectBuildManagedOIDC).
	oidcSecret string
	oidc       []appv1alpha1.ManagedOIDCProvider
}

// projectBuildInputs projects the in-flight release's secret files and
// environment next to the build Job. Files go first because their bytes feed
// the environment Secret's revision (w4/m163).
func (r *AppReconciler) projectBuildInputs(ctx context.Context, app *appv1alpha1.App, buildNs string, literals []corev1.EnvVar) (buildInputs, error) {
	filesSecrets, files, err := r.projectNativeBuildFiles(ctx, app, buildNs)
	if err != nil {
		return buildInputs{}, err
	}
	envSecret, revision, err := r.projectNativeBuildEnv(ctx, app, buildNs, literals, files)
	if err != nil {
		return buildInputs{}, err
	}
	sizes := make(map[string]int, len(files))
	for name, content := range files {
		sizes[name] = len(content)
	}
	return buildInputs{envSecret: envSecret, revision: revision,
		filesSecrets: filesSecrets, files: slices.Sorted(maps.Keys(files)), fileSizes: sizes}, nil
}

// nativeEnvSecretName is the App-owned merged native-build env Secret in a
// build namespace of its own. Linked group Secrets and the service's own Secret
// collapse into one deterministic per-App destination so the build keeps a
// single BuildKit secret mount and two Apps sharing a group never contend over
// the shared `<evg>-env` name (w4/m93).
func nativeEnvSecretName(app string) string { return app + "-native-env" }

// colocatedNativeEnvSecretName is nativeEnvSecretName where builds run in the
// App's own namespace. The "bld-" prefix keeps it apart from the
// "<service>-env" names bex-api writes there, as nativeFilesSecretName's does.
func colocatedNativeEnvSecretName(app string) string { return build.JobName(app, "native-env") }

const (
	// annotNativeEnvRevision is the opaque BuildKit cache key for the effective
	// native environment. It is the only revision value that enters the
	// generated Dockerfile (w7/m87).
	annotNativeEnvRevision = "app.bex.co/native-env-revision"
	// annotNativeEnvInput is a keyed equality token over Secret bytes, literals
	// and secret-file bytes.
	// It lives only on the App-owned Secret so reconciles can keep the opaque
	// revision stable; it is never passed to BuildKit or image metadata.
	annotNativeEnvInput = "app.bex.co/native-env-input"
)

// projectNativeBuildEnv merges the App's ordered runtime env sources — linked
// environment-group Secrets first (each optional, like the runtime envFrom
// projection), the service's own Secret last so its keys win — into one
// App-owned Secret next to the build Job, returning its name for the BuildKit
// secret mount and an opaque environment revision for the native Dockerfile's
// cache key. Literal spec.env entries still travel separately and still win
// over every Secret source: the preparer appends them after the Secret records
// and the decoder's later-wins export order matches Kubernetes env precedence.
//
// The revision also covers the merged secret files (projectNativeBuildFiles):
// their bytes ride separate secret mounts that BuildKit's cache key ignores
// just the same, and one counter keeps a single durable home for the native
// cache key (w4/m163).
//
// spec.env SecretKeyRef entries (fromDatabase, Key Value fromService) are
// resolved into the same Secret after the envFrom sources (readBuildEnvRefs,
// w8/m129), so DATABASE_URL reaches a native or Dockerfile build through the
// mount and never as a Job-spec literal.
//
// No Secret sources, no SecretKeyRef entries, no build-relevant literals and no files => ("", "none")
// with no Secret written. Literals or files alone still mint the App-owned
// Secret so the revision survives operator restarts. A missing group Secret
// contributes nothing, but any other read failure — including the own Secret
// missing — fails the build rather than silently building with a partial
// environment.
func (r *AppReconciler) projectNativeBuildEnv(ctx context.Context, app *appv1alpha1.App, buildNs string, literals []corev1.EnvVar, files map[string][]byte) (string, string, error) {
	// envFromSources owns the source list, order, and optionality — iterating
	// its output keeps build-time and runtime environments single-sourced.
	release, err := r.inFlightRelease(ctx, app)
	if err != nil {
		return "", "", err
	}
	sources := envFromSources(release)
	// The preparer's own literal set, so the revision covers exactly what the
	// native RUN exports.
	literals = build.BuildLiterals(literals)
	refs := buildEnvRefs(app)
	if len(sources) == 0 && len(literals) == 0 && len(refs) == 0 && len(files) == 0 {
		return "", build.NativeEnvNoneRevision, nil
	}
	data, err := r.readBuildEnvSources(ctx, app, sources)
	if err != nil {
		return "", "", err
	}
	// fromDatabase/fromService values join the same Secret after the envFrom
	// sources, as a container-level env entry overrides envFrom at runtime
	// (w8/m129). They reach the build only through this mount.
	refData, err := r.readBuildEnvRefs(ctx, app, refs)
	if err != nil {
		return "", "", err
	}
	maps.Copy(data, refData)
	input := nativeEnvInputToken(string(app.UID), data, literals, files)
	name := nativeEnvSecretName(app.Name)
	var prior *corev1.Secret
	if buildNs == app.Namespace {
		name = colocatedNativeEnvSecretName(app.Name)
		if prior, err = r.priorNativeEnvSecret(ctx, app); err != nil {
			return "", "", err
		}
	}
	var revision string
	merged := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: buildNs}}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.buildPlaneClient(), merged, func() error {
		if err := checkOwnedArtifact(merged, app); err != nil {
			return err
		}
		if merged.ResourceVersion == "" && prior != nil {
			// The revision counts on: a number the layer cache has seen would
			// reuse the layers of another environment.
			merged.Annotations = maps.Clone(prior.Annotations)
		}
		prevInput, prevRev := "", ""
		if merged.Annotations != nil {
			prevInput = merged.Annotations[annotNativeEnvInput]
			prevRev = merged.Annotations[annotNativeEnvRevision]
		}
		revision = prevRev
		if revision == "" || prevInput != input {
			revision = bumpNativeEnvRevision(prevRev)
		}
		merged.Type = corev1.SecretTypeOpaque
		merged.Data = data
		merged.Labels = artifactLabels(app, "native-env-secret")
		if merged.Annotations == nil {
			merged.Annotations = map[string]string{}
		}
		merged.Annotations[annotNativeEnvRevision] = revision
		merged.Annotations[annotNativeEnvInput] = input
		return nil
	}); err != nil {
		return "", "", fmt.Errorf("projecting build env: %w", err)
	}
	if revision == "" {
		// CreateOrUpdate can short-circuit when the live object already matched;
		// read back the durable revision in that case.
		revision = merged.Annotations[annotNativeEnvRevision]
	}
	return merged.Name, revision, nil
}

// priorNativeEnvSecret is colocatedNativeEnvSecretName's Secret under the name
// it had until 2027-01-02, nil when app has none.
func (r *AppReconciler) priorNativeEnvSecret(ctx context.Context, app *appv1alpha1.App) (*corev1.Secret, error) {
	prior := &corev1.Secret{}
	if err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: nativeEnvSecretName(app.Name)}, prior); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	if !artifactIdentity(app).Owns(prior) {
		return nil, nil
	}
	return prior, nil
}

// endPriorNativeEnv deletes priorNativeEnvSecret when the build that read
// envSecret is over; until then a build from before the move may mount it. One
// that another App's "<service>-env" has replaced since stays. Best-effort: the
// next build's end or the finalizer retries.
func (r *AppReconciler) endPriorNativeEnv(ctx context.Context, app *appv1alpha1.App, envSecret string, phase build.Phase) {
	if envSecret != colocatedNativeEnvSecretName(app.Name) || phase != build.PhaseSucceeded && phase != build.PhaseFailed {
		return
	}
	prior, err := r.priorNativeEnvSecret(ctx, app)
	if err == nil && prior != nil && !anothersChild(prior, app) {
		err = client.IgnoreNotFound(r.buildPlaneClient().Delete(ctx, prior))
	}
	if err != nil {
		logf.FromContext(ctx).Error(err, "deleting the prior build env Secret", "app", app.Name)
	}
}

// readBuildEnvSources reads a build's ordered env Secret sources (envFromSources
// of the in-flight release) into one map, later sources winning — the runtime
// envFrom precedence. A missing optional group Secret contributes nothing; any
// other read failure, including the service's own Secret missing, fails the
// build rather than building with a partial environment.
func (r *AppReconciler) readBuildEnvSources(ctx context.Context, app *appv1alpha1.App, sources []corev1.EnvFromSource) (map[string][]byte, error) {
	refs := make([]buildSecretSource, 0, len(sources))
	for _, source := range sources {
		ref := source.SecretRef
		refs = append(refs, buildSecretSource{name: ref.Name, optional: ref.Optional != nil && *ref.Optional})
	}
	return r.readBuildSecretSources(ctx, app, "env", refs)
}

// buildSecretSource is one App-namespace Secret a build reads, in precedence
// order, and whether its absence is tolerated.
type buildSecretSource struct {
	name     string
	optional bool
}

// readBuildSecretSources merges ordered Secret sources into one map, later
// sources winning. Only NotFound on an optional source is skipped; every other
// read failure fails the build rather than building with partial inputs.
func (r *AppReconciler) readBuildSecretSources(ctx context.Context, app *appv1alpha1.App, kind string, sources []buildSecretSource) (map[string][]byte, error) {
	reader := r.uncachedSecretClient()
	data := map[string][]byte{}
	for _, ref := range sources {
		var src corev1.Secret
		if err := reader.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: ref.name}, &src); err != nil {
			if ref.optional && apierrors.IsNotFound(err) {
				continue
			}
			return nil, fmt.Errorf("reading build %s Secret %s/%s: %w", kind, app.Namespace, ref.name, err)
		}
		// rejectProtectedSecretRefs already vets the spec references; re-check at
		// the read like copyCloneSecret does, so a protected operational Secret
		// can never be laundered into a build (codex F1/F7).
		if appv1alpha1.PlatformOnlySecret(&src, string(src.Type)) {
			return nil, fmt.Errorf("refusing to project protected operator Secret %s/%s into a build", app.Namespace, ref.name)
		}
		maps.Copy(data, src.Data)
	}
	return data, nil
}

// nativeFilesSecretName is the App-owned merged native-build secret-files
// Secret. The "bld-" prefix keeps it apart from the "<service>-files" names
// bex-api writes when builds run in the App namespace; checkOwnedArtifact
// refuses any remaining same-name collision rather than overwriting it.
func nativeFilesSecretName(app string) string { return build.JobName(app, "native-files") }

// nativeFilesShardName is the i-th (0-based) Secret of a build's packed secret
// files: the first keeps nativeFilesSecretName, the rest are numbered from 2.
func nativeFilesShardName(app string, i int) string {
	if i == 0 {
		return nativeFilesSecretName(app)
	}
	return build.JobName(app, "native-files-"+strconv.Itoa(i+1))
}

// maxFilesPerShard bounds one packed Secret's keys at a single source map's
// file count, so a shard is never a larger object than bex-api's own
// `<name>-files` Secret at its limits (500 names, 1 MiB of contents), the
// shape secret_files_bound_envtest_test.go proves the apiserver and etcd take.
const maxFilesPerShard = 500

// packSecretFiles splits a build's merged secret files into Secrets that each
// fit Kubernetes' limit (w4/m363). bex-api bounds each source map, a service's
// or a group's, at corev1.MaxSecretSize of contents, the apiserver's own
// measure of a Secret (the raw bytes of its Data values). The service and every
// linked group merged can exceed it, so the files go, in name order, into as
// many Secrets as they need: each at most MaxSecretSize of values and
// maxFilesPerShard keys. The build projects them all into one directory, so
// where a file lands does not matter. A single file over the limit cannot have
// come from a map bex-api accepted, and fails the build by name.
func packSecretFiles(data map[string][]byte) ([]map[string][]byte, error) {
	var shards []map[string][]byte
	size := 0
	for _, name := range slices.Sorted(maps.Keys(data)) {
		value := data[name]
		if len(value) > corev1.MaxSecretSize {
			return nil, fmt.Errorf("secret file %q is %d bytes, over the %d bytes one Secret can hold", name, len(value), corev1.MaxSecretSize)
		}
		if len(shards) == 0 || size+len(value) > corev1.MaxSecretSize || len(shards[len(shards)-1]) == maxFilesPerShard {
			shards = append(shards, map[string][]byte{})
			size = 0
		}
		shards[len(shards)-1][name] = value
		size += len(value)
	}
	return shards, nil
}

// projectNativeBuildFiles merges the in-flight release's secret-file sources —
// secretFileSources, the exact list and order the runtime /etc/secrets volume
// projects, so linked groups come first and the service's own files win — into
// App-owned Secrets next to the build Job (w4/m163), packed so none exceeds
// Kubernetes' Secret limit (packSecretFiles, w4/m363). Like the runtime
// projection every source is optional: an absent one contributes no files,
// while any other read failure or a protected source fails the build.
//
// It returns the Secrets' names and the merged bytes (which feed the native
// cache revision; they never leave the operator otherwise). No files => (nil,
// nil). Every packed Secret past the ones this pass wrote is deleted, so
// removed file bytes do not linger in the build namespace.
func (r *AppReconciler) projectNativeBuildFiles(ctx context.Context, app *appv1alpha1.App, buildNs string) ([]string, map[string][]byte, error) {
	release, err := r.inFlightRelease(ctx, app)
	if err != nil {
		return nil, nil, err
	}
	names := secretFileSources(release)
	sources := make([]buildSecretSource, 0, len(names))
	for _, name := range names {
		sources = append(sources, buildSecretSource{name: name, optional: true})
	}
	data, err := r.readBuildSecretSources(ctx, app, "file", sources)
	if err != nil {
		return nil, nil, err
	}
	shards, err := packSecretFiles(data)
	if err != nil {
		return nil, nil, err
	}
	written := make([]string, 0, len(shards))
	for i, shard := range shards {
		packed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: nativeFilesShardName(app.Name, i), Namespace: buildNs}}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.buildPlaneClient(), packed, func() error {
			if err := checkOwnedArtifact(packed, app); err != nil {
				return err
			}
			packed.Type = corev1.SecretTypeOpaque
			packed.Data = shard
			packed.Labels = artifactLabels(app, "native-files-secret")
			return nil
		}); err != nil {
			return nil, nil, fmt.Errorf("projecting build secret files: %w", err)
		}
		written = append(written, packed.Name)
	}
	if err := r.deleteStaleFilesShards(ctx, app, buildNs, len(shards)); err != nil {
		return nil, nil, err
	}
	return written, data, nil
}

// deleteStaleFilesShards removes this App's packed secret-files Secrets from
// index from on. Shards are written contiguously, so the first absent name ends
// the sweep; a same-named Secret another App owns is left alone.
func (r *AppReconciler) deleteStaleFilesShards(ctx context.Context, app *appv1alpha1.App, buildNs string, from int) error {
	owned := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: app.Labels[labelWorkspace], Namespace: app.Namespace}
	cl := r.buildPlaneClient()
	for i := from; ; i++ {
		stale := &corev1.Secret{}
		err := cl.Get(ctx, client.ObjectKey{Namespace: buildNs, Name: nativeFilesShardName(app.Name, i)}, stale)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("removing stale native build files: %w", err)
		}
		if owned.Owns(stale) {
			if err := cl.Delete(ctx, stale); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("removing stale native build files: %w", err)
			}
		}
	}
}

// projectBuildpackBuildEnv is the buildpack (kpack) counterpart of
// projectNativeBuildEnv (w1/121). Render exposes a service's environment to its
// build; on the buildpack path the build-visible part is Paketo's own
// configuration surface — BP_* (build) and BPE_* (launch) — so those keys are
// read from the same ordered Secret sources the native build merges (groups,
// then the service's own Secret), and the selected literals win last.
//
// Only BP_/BPE_ keys leave the Secrets: kpack v0.18 rejects secretKeyRef in
// Image/Build env (pkg/apis/build/v1alpha2/build_validation.go,
// validateBuildEnvSecretKeyRefs), so a projected value is a plaintext Image
// spec field. Every other service variable stays out of the kpack build rather
// than landing in a CR in clear.
func (r *AppReconciler) projectBuildpackBuildEnv(ctx context.Context, app *appv1alpha1.App, literals []corev1.EnvVar) ([]corev1.EnvVar, error) {
	release, err := r.inFlightRelease(ctx, app)
	if err != nil {
		return nil, err
	}
	sources := envFromSources(release)
	if len(sources) == 0 {
		return literals, nil
	}
	data, err := r.readBuildEnvSources(ctx, app, sources)
	if err != nil {
		return nil, err
	}
	merged := map[string]string{}
	for key, value := range data {
		if buildpackEnvName(key) {
			merged[key] = string(value)
		}
	}
	for _, item := range literals {
		merged[item.Name] = item.Value
	}
	out := make([]corev1.EnvVar, 0, len(merged))
	for _, key := range slices.Sorted(maps.Keys(merged)) {
		out = append(out, corev1.EnvVar{Name: key, Value: merged[key]})
	}
	return out, nil
}

// buildpackEnvName reports whether a variable is Paketo build (BP_) or launch
// (BPE_) configuration — the only names a kpack build receives.
func buildpackEnvName(name string) bool {
	return strings.HasPrefix(name, "BP_") || strings.HasPrefix(name, "BPE_")
}

// nativeEnvInputToken is a keyed equality fingerprint over the effective native
// environment. The App UID is the HMAC key so the token is not an unkeyed hash
// of secret values; it never enters BuildKit, logs, or image metadata.
func nativeEnvInputToken(uid string, data map[string][]byte, literals []corev1.EnvVar, files map[string][]byte) string {
	var buf bytes.Buffer
	for _, key := range slices.Sorted(maps.Keys(data)) {
		buf.WriteString(key)
		buf.WriteByte(0)
		buf.Write(data[key])
		buf.WriteByte(0)
	}
	buf.WriteByte(0x1e)
	for _, item := range literals {
		buf.WriteString(item.Name)
		buf.WriteByte(0)
		buf.WriteString(item.Value)
		buf.WriteByte(0)
	}
	// Files append a section only when present, so an App without files keeps
	// the token (and its warm cache) it had before files joined the input.
	// Lengths frame the bytes because a file, unlike an env value, may contain
	// NUL; an empty file still differs from no file by its name.
	if len(files) > 0 {
		buf.WriteByte(0x1d)
		for _, name := range slices.Sorted(maps.Keys(files)) {
			buf.WriteString(name)
			buf.WriteByte(0)
			buf.WriteString(strconv.Itoa(len(files[name])))
			buf.WriteByte(0)
			buf.Write(files[name])
		}
	}
	mac := hmac.New(sha256.New, []byte(uid))
	_, _ = mac.Write(buf.Bytes())
	return hex.EncodeToString(mac.Sum(nil))
}

func bumpNativeEnvRevision(prev string) string {
	if prev == "" || prev == build.NativeEnvNoneRevision {
		return "1"
	}
	n, err := strconv.ParseUint(prev, 10, 64)
	if err != nil {
		return "1"
	}
	return strconv.FormatUint(n+1, 10)
}

// effectiveDeployRef is the git ref a source clone checks out: spec.BuildCommit,
// the commit bex-api pinned for the release (see AppSpec.BuildCommit), else the
// tracked branch. Both the build path and the static-site direct publish resolve
// through here — they are required to agree, and drifted while they were two
// copies.
func effectiveDeployRef(spec appv1alpha1.AppSpec) string {
	if spec.BuildCommit != "" {
		return spec.BuildCommit
	}
	return deployBranch(spec)
}

// deployBranch is the branch the service deploys, which Render's
// `==> Checking out commit <sha> in branch <branch>` names whatever commit a
// deploy pins (w6/m771).
func deployBranch(spec appv1alpha1.AppSpec) string {
	return cmp.Or(spec.Branch, appv1alpha1.DefaultBranch)
}

// recordBuildDispatch records what a dispatched build changes in status: the
// hold before it is over (status.buildHold), and, when the build's clone
// writes Render's clone lines itself, that its deploy log writes no
// `==> Building from` (status.cloneLines, w6/m771). Recorded on every pass
// that sees the Job, so no later than the pass that reports it running. It
// reports whether either changed.
func recordBuildDispatch(app *appv1alpha1.App, obs build.Observation, now time.Time) bool {
	holdEnded := endBuildHold(app, now)
	cloneStamped := obs.CloneLines && stampBuildCloneLines(app, obs.CloneNarrated)
	return holdEnded || cloneStamped
}

// cloneNarrated reports that the deploy log of the release in flight already
// opened with its clone (w3-routine/259): the direct publish that handed it
// over recorded its clone's start, from which the log writes `==> Cloning
// from`. The release's build then writes the lines after it only, so a live
// tail reads that line once.
func cloneNarrated(app *appv1alpha1.App) bool {
	rec := app.Status.CloneLines
	return installHandedOver(app) && rec != nil && rec.Generation == releaseGeneration(app) && rec.StartedAt != nil
}

// stampBuildCloneLines records that the release's build writes its clone
// lines. For a build whose clone leaves the opening ones to the deploy log
// (narrated, read off its Job), the direct publish's lost-access verdict and
// clone start stay on the record, which the log writes them from.
func stampBuildCloneLines(app *appv1alpha1.App, narrated bool) bool {
	if narrated && cloneNarrated(app) {
		rec := app.Status.CloneLines
		return stampCloneLines(app, appv1alpha1.CloneLinesBuild, rec.AccessLost, rec.StartedAt.Time, time.Time{}, "")
	}
	return stampCloneLines(app, appv1alpha1.CloneLinesBuild, false, time.Time{}, time.Time{}, "")
}

// stampCloneLines records how the current release's source is cloned
// (status.cloneLines, w6/m771, w6/223, w6/225) and reports whether that
// changed the status. bex-api copies it onto the release's deploy row, whose
// log then writes no `==> Building from`, and for a direct publish writes
// Render's lost-access notice when accessLost holds and stamps Cloning from
// and Checking out commit at startedAt and checkedOutAt. Within one release
// and writer, already-recorded moments stand so a later pass whose pod was
// swept never erases them. checkoutOutput, what git printed as the clone
// checked out (w41/034), is recorded with checkedOutAt and stands with it.
func stampCloneLines(app *appv1alpha1.App, writer string, accessLost bool, startedAt, checkedOutAt time.Time, checkoutOutput string) bool {
	gen := releaseGeneration(app)
	next := appv1alpha1.CloneLinesStatus{Generation: gen, Writer: writer, AccessLost: accessLost}
	if rec := app.Status.CloneLines; rec != nil && rec.Generation == gen && rec.Writer == writer {
		next.StartedAt = rec.StartedAt.DeepCopy()
		next.CheckedOutAt = rec.CheckedOutAt.DeepCopy()
		next.CheckoutOutput = rec.CheckoutOutput
	}
	if next.StartedAt == nil && !startedAt.IsZero() {
		t := metav1.NewTime(startedAt)
		next.StartedAt = &t
	}
	if next.CheckedOutAt == nil && !checkedOutAt.IsZero() {
		t := metav1.NewTime(checkedOutAt)
		next.CheckedOutAt = &t
		next.CheckoutOutput = checkoutOutput
	}
	if sameCloneLinesStatus(app.Status.CloneLines, &next) {
		return false
	}
	app.Status.CloneLines = &next
	return true
}

func sameCloneLinesStatus(a, b *appv1alpha1.CloneLinesStatus) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Generation == b.Generation && a.Writer == b.Writer && a.AccessLost == b.AccessLost &&
		sameMetaTime(a.StartedAt, b.StartedAt) && sameMetaTime(a.CheckedOutAt, b.CheckedOutAt) && a.CheckoutOutput == b.CheckoutOutput
}

func sameMetaTime(a, b *metav1.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Time.Equal(b.Time)
}

// directPublishAccessLost reports whether app's clone Secret carries
// CloneAccessLost (w6/223): bex-api wrote it when the workspace's GitHub
// installation no longer grants a repository the service was connected
// through. Once stamped for this release, the recorded verdict stands without
// re-reading the Secret on every observe pass.
func (r *AppReconciler) directPublishAccessLost(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if app.Spec.CloneSecret == "" {
		return false, nil
	}
	if rec := app.Status.CloneLines; rec != nil && rec.Generation == releaseGeneration(app) && rec.Writer == appv1alpha1.CloneLinesNarration {
		return rec.AccessLost, nil
	}
	var src corev1.Secret
	if err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Spec.CloneSecret}, &src); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return string(src.Data[appv1alpha1.CloneSecretAccessKey]) == appv1alpha1.CloneAccessLost, nil
}

// buildEnv selects literal App.spec.env entries for the active source builder.
// Native builds receive every literal (the OpenBao-backed bulk Secret travels
// separately as a BuildKit secret); kpack receives only its documented BP_ and
// BPE_ configuration (projectBuildpackBuildEnv adds the same keys from the
// service's Secret sources). SecretKeyRef entries never enter a world-readable
// Image CR or generated Dockerfile.
func buildEnv(builder string, env []appv1alpha1.EnvVar) []corev1.EnvVar {
	literals := appv1alpha1.BakedEnv(builder, env)
	out := make([]corev1.EnvVar, 0, len(literals))
	for _, item := range literals {
		out = append(out, corev1.EnvVar{Name: item.Name, Value: item.Value})
	}
	return out
}

// resourcesForTier maps an App tier (plan) to a fixed pod allocation, set as
// requests == limits — one ladder, lego/types/tiers' compute family, shared
// with the backend store's tier/plan validation. Empty/unknown tier => no
// constraints (best-effort, prior behavior); the control plane sets a tier
// explicitly.
//
// A tier that names a cpuLimit (Free) may use that much CPU while its node has
// CPU to spare, and keeps the plan's figure as its request, which the node's
// kernel shares a full node by (w8-routine/m1009, ADR053 § What a plan's CPU
// is worth). Every mode fed from here follows the same rule. Whatever states
// or measures the plan's CPU reads the request, never the limit.
//
// The allocation includes the tier's ephemeral-storage bound (round-14 #2):
// tenant code controls what its container writes to the writable layer and
// logs, so every execution mode fed from here — serving Deployments, cron and
// one-off Jobs, pre-deploy Jobs — gets a disk ceiling with kubelet eviction
// at the container instead of node DiskPressure falling on co-tenants.
func resourcesForTier(tier string) corev1.ResourceRequirements {
	cpu, mem, storage, ok := tiers.Compute.Resources(tier)
	if !ok {
		return corev1.ResourceRequirements{} // unset => best-effort, unchanged behavior
	}
	requests := corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse(cpu),
		corev1.ResourceMemory:           resource.MustParse(mem),
		corev1.ResourceEphemeralStorage: resource.MustParse(storage),
	}
	limits := requests.DeepCopy()
	limits[corev1.ResourceCPU] = resource.MustParse(tiers.Compute.CPULimit(tier))
	return corev1.ResourceRequirements{Requests: requests, Limits: limits}
}

// guaranteedResources builds a Guaranteed-QoS allocation (requests == limits)
// from two k8s quantity strings, for Key Value plans and the platform's own
// helper containers. Catalog quantities are validated at load,
// so MustParse cannot panic.
func guaranteedResources(cpu, memory string) corev1.ResourceRequirements {
	list := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(cpu),
		corev1.ResourceMemory: resource.MustParse(memory),
	}
	return corev1.ResourceRequirements{Requests: list, Limits: list}
}

// tierFree is the free plan's ID as it appears in AppSpec.Tier; an empty tier
// means the same plan. Named because the mechanism layer keys several policies
// on it — auto-hibernation here, persistent-disk eligibility in the CRD rules.
const tierFree = "free"

// isFreeApp reports whether the app is on the free tier (empty or "free").
// Paid tiers are always-on and never auto-hibernate.
func isFreeApp(app *appv1alpha1.App) bool {
	return isFreeTier(app.Spec.Tier)
}

func isFreeTier(tier string) bool { return tier == "" || tier == tierFree }

// buildNamespace is where an App's in-cluster build Job runs: the configured
// BuildNamespace, or the App's own namespace when unset (co-located; the
// registry is reached over cluster DNS either way).
func (r *AppReconciler) buildNamespace(appNS string) string {
	return cmp.Or(r.BuildNamespace, appNS)
}

// buildNamespaces adds to buildNamespace where a buildpack build's kpack Image is.
func (r *AppReconciler) buildNamespaces(appNS string) build.Namespaces {
	return build.Namespaces{Jobs: r.buildNamespace(appNS), Kpack: r.KpackNamespace}
}

// imagePullSecrets returns the imagePullSecrets a tenant pod carries so kubelet
// pulls authenticate. Two independent sources, both additive (w2/m14 extends,
// doesn't replace, w7/m8's internal-registry path):
//   - the internal-registry pull secret — per-App (w7/m36) when PerAppRegistry
//     is set, otherwise the shared RegistryPullSecret (w7/m8); included only
//     when the image is hosted in our registry, so the credential is never sent
//     to a foreign registry (docs/ADR022-tenant-isolation.md § Registry access
//     control);
//   - the external registry pull Secret the release pulls with
//     (App.ReleasePullSecret), when bex-api has materialized one for this App's
//     image host (w2/m14) — the operator just references it by name, unaware of
//     which registry or credential it corresponds to. A Restart or rollback
//     names the one its release went live with, never a newer saved binding
//     (w8/m529).
//
// registryHosted reports whether image lives in the platform registry.
func (r *AppReconciler) registryHosted(image string) bool {
	return r.Registry != "" && strings.HasPrefix(image, r.Registry+"/")
}

func (r *AppReconciler) imagePullSecrets(app *appv1alpha1.App, image string) []corev1.LocalObjectReference {
	out := r.platformPullSecrets(app, image)
	if name := app.ReleasePullSecret(); name != "" {
		out = append(out, corev1.LocalObjectReference{Name: name})
	}
	return out
}

// platformPullSecrets is imagePullSecrets' internal-registry source alone.
func (r *AppReconciler) platformPullSecrets(app *appv1alpha1.App, image string) []corev1.LocalObjectReference {
	if !r.registryHosted(image) {
		return nil
	}
	if r.PerAppRegistry != nil {
		// Per-App pull secret (w7/m36): "reg-pull-<name>" in the app namespace.
		return []corev1.LocalObjectReference{{Name: appIdentity(app).PullSecretName()}}
	}
	if r.RegistryPullSecret != "" {
		// Shared pull secret (w7/m8, byte-identical when PerAppRegistry is nil).
		return []corev1.LocalObjectReference{{Name: r.RegistryPullSecret}}
	}
	return nil
}

// errProtectedSecretRef marks a reference rejectProtectedSecretRefs refuses, as
// opposed to one it could not check because a read failed.
var errProtectedSecretRef = errors.New("refused Secret reference")

// rejectProtectedSecretRefs fails the reconcile when a tenant App names a
// platform-only Secret (appv1alpha1.PlatformOnlySecret) in any of its
// secret-name fields (codex F1), or names an operator-configured operational
// Secret directly (round-11 #1). It covers every Secret reference the platform
// resolves BY NAME on the App's behalf: spec.envFromSecret,
// spec.envFromSecrets[], spec.filesFromSecrets[], per-variable
// env[].valueFrom.secretKeyRef, the two pending-projection annotations
// (pending-env-secret, pending-files-secret) — runtimeEnvSecret and
// secretFileMounts project those names exactly like the spec fields, so leaving
// them out of the validator was a bypass — AND spec.cloneSecret +
// spec.externalRegistryPullSecret (codex-security 2026-08 F7): the copier and
// the kubelet resolve those by name too, so a tenant naming a protected Secret
// there must be refused by the same denylist, not silently relocated into the
// shared build namespace. The permitted own-pair copies (copyCloneSecret,
// copyBuildRegistryCredential, prepareBuildRegistrySecret) all preserve the
// marker, so a relocated Secret is no more mountable there than it was in the
// tenant namespace. Reads use the uncached
// build-plane client so the lookup is reliable in per-tenant namespaces the
// manager does not cache; a referenced Secret that does not exist is not our
// concern here (it resolves to nothing / fails the pod on its own). Zero
// secret references => no lookups.
//
// Those two fields carry ONE carve-out (w6/m97): bex-api mints this App's own
// clone token and registry-pull credential under names derived from the App's
// own name (appv1alpha1.CloneSecretName / ExternalRegistryPullSecretName) and
// writes them straight into these two fields itself, so refusing them failed
// every GitHub-connected deploy before any build ran. An exact match on the
// name derived for the field that mints it is therefore accepted: for the pull
// Secret, the legacy per-App name or a per-credential one
// (IsExternalRegistryPullSecretName), named by the saved binding or by the
// binding a Restart or rollback selected (w8/m529). Everything
// else stays refused: another App's <other>-clone, an unrelated protected
// Secret, an operator-configured operational Secret (the by-name check below
// runs over the full set, carve-out included), the wrong one of the two
// self-names, and this App's own clone Secret named through any mount field —
// the copier reads spec.cloneSecret at build time, but a mount field would
// hand the same token to tenant code at runtime.
func (r *AppReconciler) rejectProtectedSecretRefs(ctx context.Context, app *appv1alpha1.App) error {
	// names holds every Secret this App references; guarded drops the single
	// exempted reference shape — this App's own build-plane Secret named
	// through the field that mints it. Two sets rather than one because the
	// name-based operational denylist below must still see the full set, and
	// because exemption is a property of the REFERENCE, not of the name: a
	// Secret reached through both an exempt and a non-exempt reference stays
	// guarded regardless of which the App declared first.
	names := make(map[string]bool)
	guarded := make(map[string]bool)
	add := func(n string) {
		if n != "" {
			names[n] = true
			guarded[n] = true
		}
	}
	for _, n := range app.Spec.EnvFromSecrets {
		add(n)
	}
	for _, n := range app.Spec.FilesFromSecrets {
		add(n)
	}
	add(app.Spec.EnvFromSecret)
	for _, e := range app.Spec.Env {
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			add(e.ValueFrom.SecretKeyRef.Name)
		}
	}
	// The pending annotations are runtime Secret references too (see godoc);
	// they join the validated set so neither can smuggle a protected name.
	add(app.Annotations[appv1alpha1.PendingEnvSecretAnnotation])
	add(app.Annotations[appv1alpha1.PendingFilesSecretAnnotation])
	// The two build-plane fields join the same set, exempt from the protected
	// -label lookup only when the reference is a name derived from THIS App's
	// own name for THIS field (see the godoc's w6/m97
	// paragraph). Anything else — another App's Secret, the wrong one of the
	// two self-names, the same Secret also named through a mount field — stays
	// guarded.
	addBuildRef := func(ref string, self bool) {
		if ref == "" {
			return
		}
		names[ref] = true
		if !self {
			guarded[ref] = true
		}
	}
	addBuildRef(app.Spec.CloneSecret, app.Spec.CloneSecret == appv1alpha1.CloneSecretName(app.Name))
	// The saved binding and the one a Restart or rollback selected (w8/m529):
	// either may name one of this App's own per-credential pull Secrets.
	for _, ref := range []string{app.Spec.ExternalRegistryPullSecret, app.ReleasePullSecret()} {
		addBuildRef(ref, appv1alpha1.IsExternalRegistryPullSecretName(app.Name, ref))
	}
	if len(names) == 0 {
		return nil
	}
	// Operator-configured operational Secrets (shared pull/push credentials,
	// build-ns pull credential, tenant signing key, static-site publish and
	// S3 build cache credentials, disk-snapshot and datastore backup
	// credentials, the registry's htpasswd and config) are created out of
	// band, so a copy may lack the protected label — deny them by NAME,
	// without a lookup, whether or not the Secret exists yet.
	// The build credentials normally live in the build namespace, but with
	// BEX_BUILD_NAMESPACE unset that IS the App namespace. Only an actual
	// App-side reference is denied; configuring the name alone changes nothing,
	// and the operator's own backup, restore and purge Jobs never pass here.
	for _, n := range r.operationalSecretNames() {
		if n != "" && names[n] {
			return fmt.Errorf("%w: app references operational Secret %q which tenant workloads may not mount", errProtectedSecretRef, n)
		}
	}
	cl := r.buildPlaneClient()
	for name := range guarded {
		var sec corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &sec); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return fmt.Errorf("validating secret reference %s/%s: %w", app.Namespace, name, err)
		}
		if appv1alpha1.PlatformOnlySecret(&sec, string(sec.Type)) {
			return fmt.Errorf("%w: app references protected operator Secret %q which tenant workloads may not mount", errProtectedSecretRef, name)
		}
	}
	return nil
}

// operationalSecretNames are the Secrets the operator is configured with
// (rejectProtectedSecretRefs); an unset one is "". They are every Secret name
// the manager reads from its environment but a datastore wildcard's, which is
// kubernetes.io/tls and so refused by its type (PlatformOnlySecret).
func (r *AppReconciler) operationalSecretNames() []string {
	names := append([]string{
		r.RegistryPullSecret, r.RegistryPushSecret, r.RegistryBuildPullSecret, r.TenantSignKeySecret,
		r.StaticStore.Secret, r.BuildCacheStore.Secret, r.DiskSnapshots.S3Secret, r.DiskSnapshots.AgeSecret,
	}, r.DatastoreBackupSecrets...)
	if r.PerAppRegistry != nil {
		names = append(names, r.PerAppRegistry.HTPasswdName, r.PerAppRegistry.ConfigName)
	}
	return names
}

// refuseReleaseCopy keeps a release's configuration copies to the Secrets an
// App may name: never an operational one, never a platform-only one. A copy is
// App-owned and carries no protected label, so whatever it holds reads as the
// App's own configuration to every later check.
func (r *AppReconciler) refuseReleaseCopy(source string, src *corev1.Secret) error {
	if slices.Contains(r.operationalSecretNames(), source) {
		return fmt.Errorf("%w: a release may not copy operational Secret %q", errProtectedSecretRef, source)
	}
	if appv1alpha1.PlatformOnlySecret(src, string(src.Type)) {
		return fmt.Errorf("%w: a release may not copy protected operator Secret %q", errProtectedSecretRef, source)
	}
	return nil
}

// buildJobPullSecret returns the single imagePullSecret name a build-plane Job
// (the static-site publish Job) uses to pull the just-built, always platform-
// registry-hosted tenant image from Zot. When the build Job runs in a separate
// BEX_BUILD_NAMESPACE, the tenant pull secret (per-App reg-pull-<name> or shared
// RegistryPullSecret) lives in the App namespace and is NOT reachable from the
// build namespace: a per-App one is mirrored there
// (mirrorPerAppRegistryCredential), a shared one has a counterpart there
// (RegistryBuildPullSecret).
// When the build and App namespaces coincide, the tenant pull secret is right
// here. Empty => anonymous pull (dev's unauthenticated Zot). This is the pull
// counterpart to the build Job's own build-namespace RegistryPushSecret.
func (r *AppReconciler) buildJobPullSecret(app *appv1alpha1.App) string {
	if r.PerAppRegistry != nil {
		return appIdentity(app).PullSecretName()
	}
	if r.buildNamespace(app.Namespace) != app.Namespace {
		return r.RegistryBuildPullSecret
	}
	return r.RegistryPullSecret
}

func (r *AppReconciler) buildJobPushSecret(app *appv1alpha1.App) string {
	if r.PerAppRegistry != nil {
		return appIdentity(app).PullSecretName()
	}
	return r.RegistryPushSecret
}

// backfillWorkloadPullSecrets converges existing long-running pod templates
// before image resolution/building. It is intentionally update-only: the normal
// workload reconcilers remain the single creation seam, while this closes the
// migration gap for an old revision that stays live because a newer source
// build or pre-deploy step fails. Jobs are immutable and revision-scoped; every
// newly generated manual/pre-deploy/static-publish Job already receives the
// secret at construction time.
func (r *AppReconciler) backfillWorkloadPullSecrets(ctx context.Context, app *appv1alpha1.App) error {
	if (r.RegistryPullSecret == "" && r.PerAppRegistry == nil) || r.Registry == "" {
		return nil
	}

	patch := func(obj client.Object, podSpec *corev1.PodSpec) error {
		if !metav1.IsControlledBy(obj, app) || len(podSpec.Containers) == 0 {
			return nil
		}
		image := podSpec.Containers[0].Image
		if !r.registryHosted(image) {
			return nil
		}
		// The release keeps the external pull Secret it was rendered with: the
		// saved binding may be a newer switch that never went live (w8/m529).
		// One the release pulls with by any name stays, as the render puts it.
		desired := r.platformPullSecrets(app, image)
		for _, ref := range podSpec.ImagePullSecrets {
			if appv1alpha1.IsExternalRegistryPullSecretName(app.Name, ref.Name) || ref.Name == app.ReleasePullSecret() {
				desired = append(desired, ref)
			}
		}
		if localObjectReferencesEqual(podSpec.ImagePullSecrets, desired) {
			return nil
		}
		before := obj.DeepCopyObject().(client.Object)
		podSpec.ImagePullSecrets = desired
		return r.Patch(ctx, obj, client.MergeFrom(before))
	}

	key := client.ObjectKey{Name: app.Name, Namespace: app.Namespace}
	var dep appsv1.Deployment
	if err := r.Get(ctx, key, &dep); err == nil {
		if err := patch(&dep, &dep.Spec.Template.Spec); err != nil {
			return fmt.Errorf("backfill Deployment %s/%s imagePullSecrets: %w", app.Namespace, app.Name, err)
		}
	} else if !apierrors.IsNotFound(err) {
		return fmt.Errorf("get Deployment %s/%s for imagePullSecrets backfill: %w", app.Namespace, app.Name, err)
	}

	var cron batchv1.CronJob
	if err := r.Get(ctx, client.ObjectKey{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace}, &cron); err == nil {
		if err := patch(&cron, &cron.Spec.JobTemplate.Spec.Template.Spec); err != nil {
			return fmt.Errorf("backfill CronJob %s/%s imagePullSecrets: %w", app.Namespace, app.Name, err)
		}
	} else if !apierrors.IsNotFound(err) {
		return fmt.Errorf("get CronJob %s/%s for imagePullSecrets backfill: %w", app.Namespace, app.Name, err)
	}
	return nil
}

// annotRotateRegistryCreds is the annotation key that triggers per-App registry
// credential rotation. Set to "true" on the App CR; the reconciler calls
// RotateCreds then clears the annotation.
const annotRotateRegistryCreds = "bex.co/rotate-registry-creds"

// appNeedsRegistryCred reports whether the App needs a platform-registry
// credential: it will build+push to our registry (Repo-based), already has a
// registry-hosted image in spec or status, or runs a linked build source's
// registry-hosted build, which copyLinkedBuild copies into its own repository
// and the deploy gate then pulls (w2/m254 t018).
func (r *AppReconciler) appNeedsRegistryCred(app *appv1alpha1.App) bool {
	return app.Spec.Repo != "" || r.registryHosted(app.Spec.Image) ||
		r.registryHosted(app.Status.Image) || r.registryHosted(app.Status.ArtifactImage) ||
		(app.Spec.BuildSource != nil && r.registryHosted(app.Spec.BuildSource.Image))
}

// ensurePerAppRegistryCreds mints per-App pull credentials (w7/m36) when
// PerAppRegistry is configured and the App needs a registry-hosted image. It is
// a no-op when PerAppRegistry is nil or the App is not registry-hosted.
func (r *AppReconciler) ensurePerAppRegistryCreds(ctx context.Context, app *appv1alpha1.App) error {
	if r.PerAppRegistry == nil || r.Registry == "" {
		return nil
	}
	if !r.appNeedsRegistryCred(app) {
		return nil
	}

	// Rotation: if the annotation is set, re-issue credentials first, then clear it.
	if app.Annotations[annotRotateRegistryCreds] == registryCredentialRotateTrue {
		if err := r.PerAppRegistry.RotateCredsFor(ctx, appIdentity(app), app.Namespace); err != nil {
			return fmt.Errorf("rotate registry creds: %w", err)
		}
		if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) { delete(meta.Annotations, annotRotateRegistryCreds) }); err != nil {
			return fmt.Errorf("clear rotate annotation: %w", err)
		}
		logf.FromContext(ctx).Info("rotated per-app registry credentials", "app", app.Name)
	}

	return r.PerAppRegistry.EnsureCredsFor(ctx, appIdentity(app), app.Namespace)
}

// mirrorPerAppRegistryCredential copies the per-App, repository-scoped Zot
// credential beside build/publish/pre-deploy workloads. This removes the shared
// bex-builder credential from every tenant-execution Pod while preserving the
// kubelet imagePullSecret in the App namespace.
func (r *AppReconciler) mirrorPerAppRegistryCredential(ctx context.Context, app *appv1alpha1.App) error {
	if r.PerAppRegistry == nil || r.Registry == "" || r.buildNamespace(app.Namespace) == app.Namespace {
		return nil
	}
	if !r.appNeedsRegistryCred(app) {
		return nil
	}
	name := appIdentity(app).PullSecretName()
	if err := r.copyBuildRegistryCredential(ctx, app, app.Namespace, r.buildNamespace(app.Namespace), name); err != nil {
		return fmt.Errorf("relocating per-App registry credential to %s: %w", r.buildNamespace(app.Namespace), err)
	}
	return nil
}

func localObjectReferencesEqual(a, b []corev1.LocalObjectReference) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name {
			return false
		}
	}
	return true
}

// copyCloneSecret relocates an opaque git-credential Secret from srcNS to dstNS
// so a build Job running in a separate BEX_BUILD_NAMESPACE can read it (the
// Secret is created by bex-api in the App's namespace). Idempotent: overwritten
// on every build, so the token stays fresh. Mechanism-only — the operator never
// reads the token, only copies the bytes.
//
// A source carrying LabelProtectedFromTenantMount is refused outright
// (codex-security 2026-08 F7): the denylist exists to keep operator-projected
// Secrets (backup credentials, and anything else stamped protected) out of
// tenant-reachable positions, and relocating one into the shared build
// namespace would sidestep it. For the Secrets that ARE copyable, the
// protective marker is preserved on the copy rather than replaced — a copy
// that drops the label would present itself as an ordinary artifact to any
// later check.
// ownBuildPlaneSecret reports whether name is one of the two Secrets bex-api
// mints for THIS App under a name derived from the App's own name — its git
// clone token and its external-registry pull credential. Both carry
// LabelProtectedFromTenantMount by design (so no other App can mount them),
// which is why the two places that enforce that label need to recognize an
// App's own pair: rejectProtectedSecretRefs (per-field, stricter — it knows
// which field the reference came from) and copyCloneSecret (no field context,
// so either name qualifies).
func ownBuildPlaneSecret(app *appv1alpha1.App, name string) bool {
	return name == appv1alpha1.CloneSecretName(app.Name) ||
		appv1alpha1.IsExternalRegistryPullSecretName(app.Name, name)
}

func (r *AppReconciler) copyCloneSecret(ctx context.Context, app *appv1alpha1.App, srcNS, dstNS, name string) error {
	buildClient := r.buildPlaneClient()
	var src corev1.Secret
	if err := buildClient.Get(ctx, client.ObjectKey{Namespace: srcNS, Name: name}, &src); err != nil {
		return err
	}
	// F7's relocation half of the same rule rejectProtectedSecretRefs enforces
	// on the spec fields, with the same w6/m97 carve-out: bex-api stamps the
	// protected label on the very Secrets it mints FOR this App's build (its
	// clone token, its registry-pull credential), and relocating those into the
	// build namespace is the whole reason this function exists — refusing them
	// left every GitHub-connected App failing here the moment the guard let it
	// through. Any OTHER protected Secret stays unrelocatable, and the copy
	// below preserves the marker so the relocated Secret is no more mountable
	// in bex-build than it was in the tenant namespace.
	if appv1alpha1.PlatformOnlySecret(&src, string(src.Type)) && !ownBuildPlaneSecret(app, name) {
		return fmt.Errorf("refusing to relocate protected operator Secret %s/%s (codex-security 2026-08 F7)", srcNS, name)
	}
	owned := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: app.Labels[labelWorkspace], Namespace: app.Namespace}
	dst := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: dstNS}}
	_, err := controllerutil.CreateOrUpdate(ctx, buildClient, dst, func() error {
		// A tenant-controlled spec field names the destination, so a same-named
		// Secret belonging to another App (or the platform) may already occupy it.
		// Refuse to overwrite a foreign owner rather than clobbering its bytes under
		// the operator's build-namespace Secret CRUD (codex-security #14).
		if dst.UID != "" {
			if err := owned.CheckOwner(dst); err != nil {
				return err
			}
		}
		dst.Type = src.Type
		dst.Data = src.Data
		dst.Labels = artifactLabels(app, "copied-secret")
		// Reached by the w6/m97 carve-out above: this App's own clone /
		// registry-pull Secret is relocatable, but the marker rides along
		// so no App in the build namespace can mount the copy either.
		carryProtectedMarker(dst.Labels, src.Labels)
		return nil
	})
	return err
}

// buildPlaneClient returns the uncached client used for build-plane resources.
// Tests and embedders that do not provide one retain the historical client.
func (r *AppReconciler) buildPlaneClient() client.Client {
	if r.BuildClient != nil {
		return r.BuildClient
	}
	return r.Client
}

// uncachedSecretClient reads and writes Secrets that live in an App's OWN
// namespace. It must not be the cached client: the manager's Secret informer
// covers exactly one namespace (NamespacedSecretCacheOptions), while under
// ADR043 D8 a tenant App lives in its workspace's own `<ws>` namespace — so a
// cached Get there fails outright with "unknown namespace for the cache", and
// the App never converges. Widening the informer is not the alternative: the
// operator's ClusterRole deliberately omits cluster-wide Secrets (w7/m7), so a
// cluster-wide Secret list would fail and stop the entire shared cache from
// starting. This is the App-side counterpart of Database/KeyValue's
// SecretClient, and it is why the disk's LUKS passphrase Secret is read here
// rather than through r.Get.
//
// Found by the w1/m86 cluster drill: envtest runs its Apps in the cache's own
// namespace, so no test could distinguish the two clients.
func (r *AppReconciler) uncachedSecretClient() client.Client {
	return r.buildPlaneClient()
}

// lastActiveTime parses the annotLastActive annotation, returning zero if absent or invalid.
func lastActiveTime(app *appv1alpha1.App) time.Time {
	raw := app.Annotations[annotLastActive]
	if raw == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}
	}
	return t
}

// defaultIdleTTL is the platform idle window a free web App auto-hibernates
// after when it sets no explicit idleTTLSeconds (idleTTLSeconds: 0 / unset). 15
// minutes mirrors Render's fixed free spin-down window; 0 means "the platform
// default" (what the API/UI surfaces advertise) — not "off". A free App cannot
// disable auto-sleep, matching Render's always-on spin-down (ADR003 sleep=free,
// w6/m116).
const defaultIdleTTL = 15 * time.Minute

// autoSleepWindow is how long a web App may sit idle before it auto-hibernates,
// or 0 if it never auto-sleeps (paid tier). A free App with no explicit window
// falls back to defaultIdleTTL; a positive idleTTLSeconds always wins. This is
// the ONE place the effective idle window is resolved, so autoSleepEligible,
// shouldAutoHibernate and idleRequeueAfter cannot disagree about the default.
// The spec value is never rewritten — 0 stays 0 on the CR and is interpreted
// here — so the default can evolve without migrating stored Apps (w6/m116).
func autoSleepWindow(app *appv1alpha1.App) time.Duration {
	if !isFreeApp(app) {
		return 0
	}
	if app.Spec.IdleTTLSeconds > 0 {
		return time.Duration(app.Spec.IdleTTLSeconds) * time.Second
	}
	return defaultIdleTTL
}

// autoSleepEligible reports whether the activator is this App's wake path at
// all — every condition shouldAutoHibernate checks EXCEPT "has it been idle
// long enough". Split out because the routing question ("can the activator
// serve for this App right now?") and the scheduling question ("should it sleep
// yet?") have different answers while an App is waking: replicas are back but no
// pod is ready, so the activator must still hold the route (w6/m94).
func autoSleepEligible(app *appv1alpha1.App) bool {
	return isWebService(app) && !app.Spec.Suspended && autoSleepWindow(app) > 0
}

// startsFree reports whether the App's instances start behind the activator, as
// a Free service's do. A paid plan saved over a sleeping Free service is not its
// plan until a deploy applies it (App.RunningTier), and its Free instance starts
// first (actStartServed), so that wake is one too (w34-routine/657).
func startsFree(app *appv1alpha1.App) bool {
	return isWebService(app) && !app.Spec.Suspended && (isFreeApp(app) || isFreeTier(app.RunningTier()))
}

// isWebService reports whether the App is a web service — the empty type is the
// historical web_service default. The ONE place that equality lives, so the
// sleep-eligibility and suspended-routing branches cannot disagree about
// whether an untyped App is a web service.
func isWebService(app *appv1alpha1.App) bool {
	return app.Spec.Type == "" || app.Spec.Type == appv1alpha1.TypeWebService
}

// suspendedRoutable reports whether a manually suspended App's public Ingress
// should be handed to the activator's suspended responder (w2/m98): a web
// service instead of its own endpoint-less Service, and a static site instead
// of the static-server, whose resolver answers a suspended site's host with
// the 404 it gives an unknown one (w4/160). One responder, so the two suspended
// states cannot drift. A private_service, background_worker or cron_job has no
// public host to answer at. With no activator configured there is nothing to
// route to, so each keeps its pre-m98 backend.
func (r *AppReconciler) suspendedRoutable(app *appv1alpha1.App) bool {
	return app.Spec.Suspended && r.ActivatorService != "" &&
		(isWebService(app) || app.Spec.Type == appv1alpha1.TypeStaticSite)
}

// shouldAutoHibernate reports whether an auto-sleep-eligible app should scale
// to zero now: its last-active timestamp is older than the effective window.
func shouldAutoHibernate(app *appv1alpha1.App) bool {
	if !autoSleepEligible(app) {
		return false
	}
	last := lastActiveTime(app)
	if last.IsZero() {
		return false // not yet stamped; operator will stamp on first Running reconcile
	}
	return time.Since(last) >= autoSleepWindow(app)
}

// idleRequeueAfter returns how long until the idle window elapses from now.
func idleRequeueAfter(app *appv1alpha1.App, now time.Time) time.Duration {
	ttl := autoSleepWindow(app)
	last := lastActiveTime(app)
	if last.IsZero() {
		return ttl
	}
	remaining := last.Add(ttl).Sub(now)
	if remaining < 5*time.Second {
		return 5 * time.Second
	}
	return remaining
}

// maintenanceEnabled reports whether the App has requested maintenance mode,
// nil-safe (unset spec.maintenanceMode == {enabled: false}).
func maintenanceEnabled(app *appv1alpha1.App) bool {
	return app.Spec.MaintenanceMode != nil && app.Spec.MaintenanceMode.Enabled
}

// reconcileKubernetes runs the revision as a Deployment (+ ClusterIP k8s Service)
// owned by the App — pods are scheduled onto the cluster's nodes (machines).
func (r *AppReconciler) reconcileKubernetes(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, error) {
	result, err := r.reconcileKubernetesRuntime(ctx, app, image, port)
	// Workspace Secrets bypass the manager's cache. Bound the next observation
	// even for direct-published static sites and sleeping services without pod
	// events, so issuance/deletion updates the certificate order within 30s.
	if err == nil && len(app.Spec.EffectiveHosts(app.Name, r.BaseDomain)) > 1 {
		result.RequeueAfter = soonerRequeue(result.RequeueAfter, childHealthRequeue)
	}
	return result, err
}

func (r *AppReconciler) reconcileKubernetesRuntime(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, error) {
	r.routeFirstDeploy(ctx, app)
	if res, halted, err := r.deployPreDispatchGates(ctx, app, image); halted {
		return res, err
	}
	// A release a dependency held starts now, as it leaves the wait; the
	// pass's next status write records it (w22/073).
	startHeldRelease(app, time.Now())

	if err := r.convergeSharedChildren(ctx, app, port); err != nil {
		return r.failStep(ctx, app, err)
	}
	// A cron_job diverges entirely: a batch/v1 CronJob, no Deployment/Service/Ingress.
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		return r.reconcileCronJob(ctx, app, image, port)
	}
	// A static_site diverges too: build → object store, then serve from the shared
	// static-server (no Deployment/Service for the served content).
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		res, err := r.reconcileStaticSite(ctx, app, image)
		if err == nil {
			// The status now names the release that serves, so the one it replaced
			// counts among the replaced.
			r.reclaimReleaseSnapshots(ctx, app)
		}
		return res, err
	}
	// A background_worker runs the image with no HTTP port: a bare Deployment, no
	// Service, no Ingress, no URL, no auto-sleep (nothing routes traffic to wake it).
	worker := app.Spec.Type == appv1alpha1.TypeBackgroundWorker
	if err := r.ensureSelectedConfigBeforePlanning(ctx, app); err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}

	obs, err := r.observeRelease(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}
	// Its artifact resolved, the release a Resume opened rolls out (w5/m773).
	obs.resume = app.ResumeRolling()
	plan, res, halted, err := r.planReplicas(ctx, app, obs, false)
	if halted {
		if err != nil {
			return r.failStep(ctx, app, err)
		}
		return res, nil
	}
	replicas := plan.replicas

	// Pre-deploy gate (w1/m33): run spec.preDeployCommand to completion against
	// the new revision's image before rolling the Deployment to it; a non-zero
	// exit fails the deploy. While a prior release serves, holdNewerRelease keeps
	// the template on it until the step passes and keeps its replicas and routing
	// converging (w1/m156; a worker's replicas alone, w1/m158). For a first release
	// the gate below halts the pass, and it is skipped while parked or stopped,
	// where nothing rolls.
	if held, res, err := r.holdNewerRelease(ctx, app, image, port, &plan); held {
		return res, err
	}
	if plan.deploying() {
		if res, halt, err := r.reconcilePreDeploy(ctx, app, image, port); halt || err != nil {
			return res, err
		}
	}

	// Snapshot saved inputs after pre-deploy and persist the projection generation
	// before applying its template. Historical inputs were already materialized
	// and checked before replica planning, so this stage leaves them alone.
	if err := r.ensureSavedReleaseConfigSnapshot(ctx, app); err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}

	// A cancel over a served release restores that release's recorded template
	// verbatim instead of projecting the current spec, so nothing the canceled save
	// changed — restartedAt, commands, probes, plan — reaches the template, and an
	// unchanged Deployment is not rolled (w1/m152 t002). nil means project as usual.
	restore, err := r.servedPodTemplateForCancel(ctx, app)
	if err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}

	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	holdWait, err := r.applyServingDeployment(ctx, app, dep, deploymentParams{
		image:       image,
		port:        port,
		replicas:    replicas,
		worker:      worker,
		verifyImage: r.TenantSignKeySecret != "",
		baseDomain:  r.BaseDomain,
		// Authenticate kubelet pulls against the auth-enabled registry
		// (w7/m8). nil when no pull secret is configured or the image isn't
		// registry-hosted, so a prebuilt public image is left untouched.
		pullSecrets:    r.withLinkedSourcePullSecret(ctx, app, image, r.imagePullSecrets(app, image)),
		userNamespaces: r.userNamespacesFor(app),
	}, restore)
	if err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}
	// A disk-bearing App's rollout waits for its volume to be held on its node
	// (disk_holder.go). The old instance serves meanwhile, and the next pass
	// writes the template.
	if holdWait > 0 {
		reportReleaseAwaitingDisk(app, image)
		return ctrl.Result{RequeueAfter: holdWait}, updateStatusIfChanged(ctx, r.Client, app)
	}
	// The k8s core Service (ClusterIP) that fronts the App's pods, and the one
	// the public Ingress routes to. It converges before reportDeploymentStarting
	// can halt the pass: during a web image's HTTP port discovery every pass
	// halts there, and a Service left unpinned while a port change rolls
	// selected the ready candidate on the serving port, which it does not
	// listen on (502s, w8/m142 t006). The slug Service already converges first
	// (convergeSharedChildren), so both pin the serving revision together. A
	// worker has no Service.
	if !worker {
		if err := r.applyClusterIPService(ctx, app, app.Name, port); err != nil {
			return r.fail(ctx, app, "ServiceFailed", err)
		}
	}
	if res, halt, err := r.reportDeploymentStarting(ctx, app, dep, image, port, plan.deploying()); halt {
		return res, err
	}

	// Reclaim expired snapshots only after the Deployment is in place, so a
	// reference the live template still needs is never deleted first.
	r.reclaimReleaseSnapshots(ctx, app)

	// A worker skips the Service, the Ingress, and the URL entirely; any left over
	// from a type change are cleaned up so nothing dangles.
	if worker {
		if plan.stopped {
			return r.holdFailedFirstRelease(ctx, app)
		}
		return r.reconcileWorkerStatus(ctx, app, image, dep, replicas)
	}

	// Optional external exposure: when any host resolves (spec.host, the computed
	// platform hostname, or spec.hosts custom domains), front the Service with one
	// Ingress carrying a rule + TLS certificate per host. No hosts => in-cluster
	// only, exactly as before. The operator emits a standard networking.k8s.io
	// Ingress, so the ingress controller (traefik today) stays swappable.
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)

	// Belt and braces (w6/m46 t002): EffectiveHosts already drops these, repeated
	// here at the one place that actually creates the Ingress. A private service
	// keeps the ClusterIP Service above and nothing else.
	if !app.Spec.PubliclyRoutable() {
		hosts = nil
	}

	r.setPublicRoutingCondition(app, hosts)

	// dep carries the live status CreateOrUpdate read before it wrote, so this is
	// the App's own readiness as Kubernetes last observed it — no extra API call.
	serving := dep.Status.ReadyReplicas > 0
	directRoute, err := r.convergePublicRoute(ctx, app, hosts, port, plan, serving, false)
	if err != nil {
		return r.failStep(ctx, app, err)
	}

	if plan.parked {
		r.reconcilePlatformRedeploy(ctx, app, dep, time.Now().UTC())
		return r.parkKubernetes(ctx, app, image, hosts, plan.autoHibernating, plan.hibernateHold)
	}
	// A stopped Deployment at zero reads as a complete rollout; reporting it
	// would mark a release that never served Running.
	if plan.stopped {
		return r.holdFailedFirstRelease(ctx, app)
	}

	if res, halt, err := r.reportKubernetesRunning(ctx, app, dep, image, hosts, directRoute, replicas, port); halt || err != nil {
		return res, err
	}

	// The release is live: the one-time initial deploy hook, if still owed,
	// starts now and never before (w33/m435).
	hookPoll := r.reconcileInitialDeployHook(ctx, app, dep, image)
	res, err = r.runningRequeue(ctx, app, plan.autoscaleRequeue)
	res.RequeueAfter = soonerRequeue(res.RequeueAfter, hookPoll)
	return res, err
}

// convergeSharedChildren converges what every type's pass owns before its
// runtime. Its errors carry their failure reason (stepFailure).
func (r *AppReconciler) convergeSharedChildren(ctx context.Context, app *appv1alpha1.App, port int) error {
	// The slug-named Service converges bidirectionally for every type BEFORE the
	// per-type dispatch: an addressable App (web/private) gets the alias, a
	// non-addressable type (cron/static/worker — including one hand-edited away
	// from web/private) gets it removed. One seam owns both halves, so no type
	// path can forget the delete (docs/ADR041-service-addresses.md D2).
	if err := r.reconcileSlugService(ctx, app, port); err != nil {
		return &stepFailure{reason: "ServiceFailed", err: err}
	}
	if err := r.reconcileDiscoveryService(ctx, app); err != nil {
		return &stepFailure{reason: "ServiceFailed", err: err}
	}
	// The isolation boundary is operational, not part of a release: converge
	// it on every pass, held and prior-release passes included (w4/m185).
	if err := deleteProtectedAppNetworkPolicy(ctx, r.Client, app); err != nil {
		return &stepFailure{reason: "NetworkPolicyFailed", err: err}
	}
	return nil
}

// planReplicas plans the release from obs (planRelease), resolves the replicas
// this pass rolls and runs the disk lifecycle that must settle before anything
// scales. poll marks a held pass on a step's or build's few-second poll: it runs
// only the disk restore gate, and the plan lets the route skip writes that would
// not change. halted reports that the caller must return (res, err): a restore
// that owns the volume, or a routing or disk failure carrying its reason
// (stepFailure). The rollout and both held-release paths (w1/m156, w1/m157)
// scale from the plan it returns.
func (r *AppReconciler) planReplicas(ctx context.Context, app *appv1alpha1.App, obs releaseObservation, poll bool) (replicaPlan, ctrl.Result, bool, error) {
	effectiveApp, err := r.selectedRuntimeApp(ctx, app)
	if err != nil {
		return replicaPlan{}, ctrl.Result{}, true, &stepFailure{reason: "DeployFailed", err: err}
	}
	configured := effectiveReplicas(effectiveApp)
	if obs.resume {
		configured = awakeReplicas(effectiveApp)
	}
	replicas, autoscaleRequeue, release := r.desiredReplicas(ctx, app, configured, obs)

	// Hibernating drains the App's own Service. Let the public Ingress move to
	// the activator FIRST and give Traefik a pass to ingest it, because the two
	// are separate, non-atomic API writes: scaling to 0 in the same pass that
	// swaps the route means Traefik can still be pointing at the App's Service
	// when its last endpoint disappears, and the next request gets Traefik's own
	// "no available server" rather than bex's interstitial (w6/m94).
	//
	// The cost is one extra reconcile on a service that has already been idle
	// for its whole TTL, and a request landing inside the grace gets the wake
	// interstitial from an App that is still up — a second early, and the same
	// answer it would have got a second later anyway.
	replicas, hibernateHold, err := r.holdHibernateForRouting(ctx, app, release.autoHibernating, replicas)
	if err != nil {
		return replicaPlan{}, ctrl.Result{}, true, &stepFailure{reason: reasonIngressFailed, err: err}
	}
	routed, wait := r.routeBeforeSuspend(ctx, app, release, obs.dep)
	if wait > 0 {
		return replicaPlan{}, ctrl.Result{RequeueAfter: wait}, true, nil
	}

	if res, halt, err := r.reconcileDiskLifecycle(ctx, app, !poll); halt || err != nil {
		return replicaPlan{}, res, true, err
	}
	if err := r.stampWakeStarted(ctx, app, release, replicas, obs.dep); err != nil {
		return replicaPlan{}, ctrl.Result{}, true, err
	}
	return replicaPlan{
		releasePlan: release, prior: obs.prior, replicas: replicas, autoscaleRequeue: autoscaleRequeue,
		hibernateHold: hibernateHold, routed: routed, poll: poll,
	}, ctrl.Result{}, false, nil
}

// deployPreDispatchGates runs the gates that must pass before a release creates
// or rolls any workload: pull-credential activation on the internal registry,
// initial provisioning of any linked Database or KeyValue (w6/184), and first
// deploy readiness of any linked Blueprint service (w6/189).
func (r *AppReconciler) deployPreDispatchGates(ctx context.Context, app *appv1alpha1.App, image string) (ctrl.Result, bool, error) {
	if res, halted := r.deployRegistryGate(ctx, app, image); halted {
		return res, true, nil
	}
	if res, halted, err := r.deployDatastoreGate(ctx, app); halted || err != nil {
		return res, true, err
	}
	if res, halted, err := r.deployServiceGate(ctx, app); halted || err != nil {
		return res, true, err
	}
	return ctrl.Result{}, false, nil
}

// deployRegistryGate holds a rollout until zot accepts this App's pull
// credential (w9/m43): a credential write activates only once zot hot-reloads
// the projected Secrets (see registry/verify.go), so before rolling any workload (Deployment, CronJob,
// static-site publish Job) to a registry-hosted image, the credential must be
// proven live. Suspended Apps skip the gate: they scale to zero and pull nothing.
func (r *AppReconciler) deployRegistryGate(ctx context.Context, app *appv1alpha1.App, image string) (ctrl.Result, bool) {
	if r.PerAppRegistry == nil || parkedBySuspend(app) || !r.registryHosted(image) {
		return ctrl.Result{}, false
	}
	return r.awaitRegistryCredActive(ctx, app, appv1alpha1.PhaseDeploying,
		"registry credential probe failed; requeueing",
		appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedPullCred))
}

// deployDatastoreWaitRequeue paces a release waiting for a creating linked
// Postgres Database or KeyValue (w6/184). Reads hit the local informer cache.
const deployDatastoreWaitRequeue = 5 * time.Second

// deployDependencyGateEligible reports whether app's current release may wait
// on a creating linked datastore or Blueprint sibling service before dispatch.
func deployDependencyGateEligible(app *appv1alpha1.App) bool {
	if parkedBySuspend(app) || app.Spec.Type == appv1alpha1.TypeStaticSite {
		return false
	}
	if releaseHasServed(app) && !newerReleaseUnserved(app) {
		return false
	}
	if failedFirstRelease(app) || failedRolloutOverServed(app) || preDeployFailedFor(app, releaseGeneration(app)) {
		return false
	}
	return true
}

// holdForPendingDependency parks an eligible release in PhaseDeploying with
// reason and message, keeping any previously served release serving until the
// dependency clears. The release has no start while it waits (w22/073).
func (r *AppReconciler) holdForPendingDependency(ctx context.Context, app *appv1alpha1.App, reason, message string) (ctrl.Result, bool, error) {
	r.setPhaseWith(ctx, app, appv1alpha1.PhaseDeploying, reason, message, holdReleaseStart(app))
	wait := ctrl.Result{RequeueAfter: deployDatastoreWaitRequeue}
	if releaseHasServed(app) {
		if held, res, holdErr := r.holdServingRelease(ctx, app, wait, true); held {
			return res, true, holdErr
		}
	}
	return wait, true, nil
}

// deployDatastoreGate holds a release before pre-deploy and workload dispatch
// while a linked Postgres Database or KeyValue created alongside it is still
// provisioning (w6/184). Source builds wait before building
// (prepareSourceBuildEnv), but prebuilt image services skip the build plane
// and would otherwise start pods and fail startup migrations while the
// datastore is still creating.
func (r *AppReconciler) deployDatastoreGate(ctx context.Context, app *appv1alpha1.App) (ctrl.Result, bool, error) {
	if !deployDependencyGateEligible(app) {
		return ctrl.Result{}, false, nil
	}
	pending, err := r.datastorePending(ctx, app.Namespace, envRefs(releaseRuntimeSpec(app).Env))
	if err != nil {
		return ctrl.Result{}, false, fmt.Errorf("checking linked datastores: %w", err)
	}
	if pending.kind == pendingDatastoreNone {
		return ctrl.Result{}, false, nil
	}
	return r.holdForPendingDependency(ctx, app, appv1alpha1.ReasonDatastorePending, pending.deployWaitMessage())
}

// deployServiceGate holds a release before pre-deploy and workload dispatch
// while a linked service created in the same Blueprint sync has not yet served
// its first release (w6/189). Source builds wait before building
// (prepareSourceBuildEnv), while prebuilt image services skip the build plane
// and wait here instead of starting before their dependency is live.
func (r *AppReconciler) deployServiceGate(ctx context.Context, app *appv1alpha1.App) (ctrl.Result, bool, error) {
	if !deployDependencyGateEligible(app) {
		return ctrl.Result{}, false, nil
	}
	pending, err := r.servicePending(ctx, app)
	if err != nil {
		return ctrl.Result{}, false, fmt.Errorf("checking linked services: %w", err)
	}
	if pending == "" {
		return ctrl.Result{}, false, nil
	}
	msg := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingService,
		appv1alpha1.DeployReasonParam{Name: "service", Value: pending})
	return r.holdForPendingDependency(ctx, app, appv1alpha1.ReasonServicePending, msg)
}

// rolloutPending reports whether something is actually rolling out. A settled
// Running app on a steady-state pass (childHealthRequeue, pod events) must not
// flap Running→Deploying→Running, so the transitional phase is stamped only
// when this is true. A spec write that leaves a Running App on its live
// release (a scale, a domain, a setting that waits for a deploy) rolls no
// release, during an outage of that release or not (w4/m327).
func rolloutPending(app *appv1alpha1.App, dep *appsv1.Deployment, image string) bool {
	if app.Status.Phase == appv1alpha1.PhaseRunning && app.Status.Image == image && runsActiveRelease(app, dep) {
		return false
	}
	return app.Status.Phase != appv1alpha1.PhaseRunning ||
		app.Status.ObservedGeneration != app.Generation ||
		app.Status.Image != image
}

// runsActiveRelease reports a Deployment whose template is the active revision
// and the App's release: the release that served, with no newer one to roll.
func runsActiveRelease(app *appv1alpha1.App, dep *appsv1.Deployment) bool {
	rev := dep.Spec.Template.Labels[labelRevision]
	return rev == app.Status.ActiveRevision && rev == releaseRevision(app)
}

// carriesUnservedRelease reports a Deployment whose template is the App's
// release, which has not served.
func carriesUnservedRelease(app *appv1alpha1.App, dep *appsv1.Deployment) bool {
	rev := dep.Spec.Template.Labels[labelRevision]
	return rev == releaseRevision(app) && rev != app.Status.ActiveRevision
}

// workerSuspendedMessage is a suspended worker's Ready message, the same whether
// a held pass or reconcileWorkerStatus parks it.
const workerSuspendedMessage = "worker suspended (scaled to 0)"

// parkKubernetes settles an App that serves nothing this pass.
// Suspended: parked at 0 replicas with Service/Ingress/TLS (and spec.replicas)
// all kept — resume is just scaling back. Report Hibernated and stop. A held
// background worker parks here too, with none of those to keep (w1/m158).
// Auto-hibernated: idle free-tier app scaled to 0, Ingress now points at the
// activator. The next inbound request will wake it; no further requeue needed.
func (r *AppReconciler) parkKubernetes(ctx context.Context, app *appv1alpha1.App, image string, hosts []string, autoHibernating, routingHold bool) (ctrl.Result, error) {
	// The activator route was written this pass but Traefik has not observed it
	// yet. The App is still serving on its own pods; come back after the grace
	// and park it then, so its last endpoint never disappears while the public
	// route still points at it (w6/m94).
	if routingHold {
		return ctrl.Result{RequeueAfter: hibernateRoutingGrace}, nil
	}
	reason, message := reasonSuspended, "suspended (scaled to 0; config, host and certs kept)"
	if !app.Spec.InternallyAddressable() {
		message = workerSuspendedMessage // a held worker parks here (w1/m158)
	}
	// The effective window, not the raw spec value — a created-default free App
	// hibernates on defaultIdleTTL with idleTTLSeconds still 0 (w6/m116). Read
	// once so the message and the log provably report the same number.
	windowSeconds := 0
	if autoHibernating {
		reason = reasonAutoHibernated
		windowSeconds = int(autoSleepWindow(app).Seconds())
		message = fmt.Sprintf("idle ≥%ds on free tier; wakes on next request", windowSeconds)
	}
	res, err := r.hibernated(ctx, app, image, hosts, reason, message)
	if err == nil && autoHibernating {
		logf.FromContext(ctx).Info("app auto-hibernated", "name", app.Name, "idleTTL", windowSeconds)
	}
	return res, err
}

// reconcileDiskLifecycle converges the App's persistent disk, its nightly
// snapshot schedule, and any requested restore — everything that must settle
// before the Deployment that mounts the volume is rolled. halt=true means the
// caller must stop this reconcile; a failure carries its reason (stepFailure).
// upkeep=false runs only
// the restore gate: a held pass on a build's few-second poll leaves the volume
// and its snapshot schedule to the next full pass (w1/m157).
func (r *AppReconciler) reconcileDiskLifecycle(ctx context.Context, app *appv1alpha1.App, upkeep bool) (ctrl.Result, bool, error) {
	if app.Annotations[annotDiskPurgePending] != "" && app.Spec.Disk != nil {
		done, err := r.reconcileDiskSnapshotCleanup(ctx, app)
		if err != nil {
			return ctrl.Result{}, true, err
		}
		if !done {
			// The condition says what an unfinished cleanup waits for.
			return ctrl.Result{RequeueAfter: r.diskCleanupRequeue(app)}, true, updateStatusIfChanged(ctx, r.Client, app)
		}
		if err := r.patchAppMeta(ctx, app, clearDiskSnapshotMarkers); err != nil {
			return ctrl.Result{}, true, err
		}
	}
	if upkeep {
		// The disk converges before the Deployment that mounts it, so a pod is
		// never rolled at a claim that does not exist yet. Suspension deliberately
		// does not skip this: a parked App keeps its volume (that is the whole
		// point of suspend), and a grow requested while parked is applied to the
		// free volume rather than waiting for a resume.
		if err := r.reconcileDisk(ctx, app); err != nil {
			return ctrl.Result{}, true, &stepFailure{reason: "DiskFailed", err: err}
		}
		if app.Spec.Disk == nil && app.Annotations[annotDiskProvisioned] != "" {
			return ctrl.Result{RequeueAfter: r.diskCleanupRequeue(app)}, true, updateStatusIfChanged(ctx, r.Client, app)
		}
		// The nightly snapshot rides beside the volume, not the rollout: a failure
		// to converge the CronJob must not stop the service from deploying, so it
		// is logged rather than failing the App.
		if err := r.reconcileDiskBackup(ctx, app); err != nil {
			logf.FromContext(ctx).Error(err, "disk snapshot schedule not converged", "app", app.Name)
		}
		if err := r.retireDiskPrivateKeyCopy(ctx, app); err != nil {
			logf.FromContext(ctx).Error(err, "disk snapshot private key copy not deleted", "app", app.Name)
		}
	}
	// A requested restore owns the volume until it finishes. While it does, the
	// rest of the reconcile must not run: it would scale the service back up
	// onto a filesystem the Job is still rewriting.
	restoring, err := r.reconcileDiskRestore(ctx, app)
	if err != nil {
		return ctrl.Result{}, true, &stepFailure{reason: "DiskRestoreFailed", err: err}
	}
	if !restoring {
		return ctrl.Result{}, false, nil
	}
	stampDiskRestoreDowntime(app)
	return ctrl.Result{RequeueAfter: diskRestorePoll}, true, updateStatusIfChanged(ctx, r.Client, app)
}

// holdHibernateForRouting reports whether this pass must keep the App's pods
// running so the activator route can land first.
//
// Maintenance mode is exempt: its own alias owns the public route, so the App's
// Service is not what a visitor reaches and draining it cannot surface a raw
// 503. Holding there would also never resolve — the Ingress will never name the
// activator while maintenance owns it — so the workload would stop hibernating
// entirely, breaking the independence ingressBackend documents (routing and
// replica policy are separate).
// It returns the replica count this pass should roll: the App's normal count
// while holding (the pods keep serving), otherwise the caller's own.
func (r *AppReconciler) holdHibernateForRouting(ctx context.Context, app *appv1alpha1.App, autoHibernating bool, replicas int32) (int32, bool, error) {
	if !autoHibernating || maintenanceEnabled(app) {
		return replicas, false, nil
	}
	routed, err := r.ingressRoutesToActivator(ctx, app)
	if err != nil {
		return replicas, false, err
	}
	if routed {
		return replicas, false, nil
	}
	return clampReplicas(app, effectiveReplicas(app)), true, nil
}

// hibernateRoutingGrace is how long the operator waits, after pointing the
// public Ingress at the activator, before scaling an auto-hibernating App to 0.
// It exists to cover the ingress controller's config propagation, which the
// operator cannot observe — Traefik reports no readiness for "I have ingested
// this Ingress". Generous on purpose: the App is already idle, so waiting costs
// nothing, while being too short reintroduces the raw-503 window it closes.
const hibernateRoutingGrace = 10 * time.Second

// suspendRoutingGrace is how long a suspend keeps an instance that has no drain
// once its public route has moved. Traefik takes a route up within two seconds,
// plus the time it needs to build its configuration.
const suspendRoutingGrace = 5 * time.Second

// routeBeforeSuspend moves a suspended web service's public route to the
// activator before the pass stops its instances. Traefik rebuilds its routes at
// most every two seconds, and a rebuild that fell between the two writes kept
// the old route with no instance behind it until the next: visitors read 502
// before the suspended page (w34-routine/659). routed reports the route
// written; the pass must not write it again from a cache that may not show it.
//
// An instance told to stop serves the old route through its preStop drain. One
// with no drain, as a service with a disk has none, stops at once, so wait asks
// the pass to end here and come back once Traefik has the new route.
//
// A route that cannot be written never keeps a suspended service running: the
// pass stops the instances anyway, and its own route write reports the failure.
func (r *AppReconciler) routeBeforeSuspend(ctx context.Context, app *appv1alpha1.App, plan releasePlan, dep *appsv1.Deployment) (routed bool, wait time.Duration) {
	if !plan.facts.suspended {
		r.suspendRouteMoved.Delete(app.UID)
		return false, 0
	}
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if dep == nil || specReplicas(dep) == 0 || len(hosts) == 0 || !r.suspendedRoutable(app) || maintenanceEnabled(app) {
		return false, 0
	}
	lostRace := func(err error) bool { return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) }
	if err := retry.OnError(retry.DefaultBackoff, lostRace, func() error {
		svc, port, err := r.activatorBackend(ctx, app)
		if err != nil {
			return err
		}
		_, err = r.reconcileIngressWithMiddlewares(ctx, app, hosts, svc, port)
		return err
	}); err != nil {
		logf.FromContext(ctx).Error(err, "stopping a suspended service before its public route has moved", "app", app.Name)
		return false, 0
	}
	if drain, _ := storedDrain(dep.Spec.Template.Spec); drain > 0 || dep.Status.ReadyReplicas == 0 {
		return true, 0
	}
	moved, _ := r.suspendRouteMoved.LoadOrStore(app.UID, time.Now())
	return true, max(0, suspendRoutingGrace-time.Since(moved.(time.Time)))
}

// ingressRoutesToActivator reports whether the App's public Ingress ALREADY
// names the activator as the backend for every rule — i.e. whether a previous
// pass has written the wake route. Auto-sleep eligibility guarantees this is a
// public web service; a missing Ingress therefore means there is no route to
// protect yet and answers true.
func (r *AppReconciler) ingressRoutesToActivator(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	var ing networkingv1.Ingress
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &ing); err != nil {
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	}
	activator := activatorAliasName(app.Name)
	if app.Namespace == r.activatorNamespace() {
		activator = r.ActivatorService
	}
	rules := 0
	for _, rule := range ing.Spec.Rules {
		if rule.HTTP == nil {
			continue
		}
		for _, path := range rule.HTTP.Paths {
			rules++
			if path.Backend.Service == nil || path.Backend.Service.Name != activator {
				return false, nil
			}
		}
	}
	return rules > 0, nil
}

// desiredReplicas resolves the replica count reconcileKubernetes rolls the
// Deployment to and plans the release (planRelease) from app and obs, plus the
// autoscaler's poll. configured is the count the release runs with, from the
// configuration it runs (selectedRuntimeApp). app must be the pass's own App,
// never that projected copy: the last-active stamp and the autoscaler write to
// it. On a copy, the pass's App kept its old resourceVersion, so its status
// write conflicted, and the autoscaler's Started record was lost (w5/110).
//
// Auto-hibernate: idle free-tier web app past its TTL → scale to 0 without
// touching spec.suspended, so manual-suspend semantics are preserved. Other
// types never auto-hibernate: they have no public Ingress wake path (private,
// worker, cron), or no per-App workload to scale (static).
func (r *AppReconciler) desiredReplicas(ctx context.Context, app *appv1alpha1.App, configured int32, obs releaseObservation) (int32, bool, releasePlan) {
	now := time.Now()
	f := obs.facts(app)
	// A stopped release runs at zero whatever its traffic or load says.
	if f.firstReleaseFailed && !f.suspended {
		return 0, false, planRelease(f, now)
	}
	// The stamp is the cheap gate; traffic is read only once it says the window
	// has elapsed (w1/m151), and not while a rollout awaits its verdict, which
	// keeps the App up whatever the traffic.
	f.idle = r.ActivatorService != "" && shouldAutoHibernate(app)
	if f.idle && !f.awaitingVerdict(now) {
		f.idle = !r.recentlyActive(ctx, app)
	}

	replicas := configured
	var autoscaleRequeue bool
	// Start from the autoscaler's recorded count, so neither a metrics-failure
	// pass nor a manual scale reverts to spec.replicas (the stored manual count,
	// which Render ignores while autoscaling is on; w4/m364). The first pass
	// seeds that record from what runs (autoscaleStart, seedAutoscaler).
	// applyAutoscaling writes the annotation instead of spec.replicas to avoid
	// bumping generation (see annotAutoscaleReplicas).
	// Web, private, and background_worker all honor autoscaling (w4/m101); cron/static
	// never reach this path. The API refuses config for types that cannot scale.
	if autoscalingEnabled(app) && !f.suspended {
		replicas, autoscaleRequeue = r.applyAutoscaling(ctx, app, autoscaleStart(app, configured, obs.dep), obs.dep)
	} else {
		r.skipAutoscaling(ctx, app)
	}
	f.replicas = clampReplicas(app, replicas)
	plan := planRelease(f, now)
	if plan.autoHibernating {
		return 0, autoscaleRequeue, plan
	}
	return f.replicas, autoscaleRequeue, plan
}

// ingressBackend picks the Service/port the public Ingress routes to, in a
// fixed precedence: maintenance → suspended → sleep → the App's edge-cache
// tier while one of its pods is Ready (edgeCacheTierServing, w3/m489) → the
// App's own Service.
// Maintenance has public-routing precedence over both manual suspension and
// auto-hibernation — an owner who put a service into maintenance mode gets the
// page they chose even if the service is also suspended. It changes only the
// public Ingress backend; the workload follows its independent
// replica/suspension policy.
func (r *AppReconciler) ingressBackend(ctx context.Context, app *appv1alpha1.App, port int, autoHibernating, serving bool) (string, int32, error) {
	if maintenanceEnabled(app) {
		maintenanceSvc, err := r.reconcileMaintenanceAlias(ctx, app)
		if err != nil {
			return "", 0, err
		}
		return maintenanceSvc, int32(r.maintenancePort()), nil
	}
	// A manually suspended web service keeps its Ingress and certificate but
	// scales to zero (parkKubernetes), so its own Service has no endpoint and
	// Traefik answers the public host with its raw "503 no available server" —
	// indistinguishable from a platform outage to a browser, an uptime monitor
	// or a webhook sender (w1/094 pass 13, w2/m98). Route to the activator,
	// which reads spec.suspended off the App and answers with a
	// content-negotiated bex 503 WITHOUT waking anything. Clearing
	// spec.suspended drops straight back through to the App's own Service on the
	// very next reconcile — no extra step, because this is a pure function of
	// the current spec.
	if r.suspendedRoutable(app) {
		return r.activatorBackend(ctx, app)
	}
	// Route through the activator whenever the App's own Service has no ready
	// endpoint AND the activator is this App's wake path — not only once the
	// idle TTL has elapsed. Pointing the public Ingress at an endpoint-less
	// Service is exactly what makes Traefik answer with its own raw
	// "no available server" instead of bex's documented wake interstitial.
	//
	// The waking direction is the one this catches, and it was the more
	// reliable failure: the activator answers a sleeping App with
	// "Retry-After: 5", but the request that woke it also stamps lastActive, so
	// the very next reconcile used to hand the route straight back to a
	// Deployment whose pods were still starting. The client then retried at
	// exactly the second bex told it to and got raw infrastructure text
	// (w6/m94). Holding the route until a pod is actually ready means that
	// retry gets the interstitial again, and the swap back happens when it can
	// actually be served.
	//
	// A public App whose first release has never served routes there on every
	// plan, not only a sleep-eligible one: there is no endpoint and nothing to
	// wake, and the activator answers its first-deploy response instead of
	// Traefik's raw "no available server" (w4/m235).
	if autoHibernating || (!serving && r.activatorIsWakePath(app)) {
		return r.activatorBackend(ctx, app)
	}
	// The tier forwards to the App's Service on port 10000, which follows
	// the primary through a port change, so its own port never moves.
	if r.edgeCacheTierServing(ctx, app) {
		return edgeCacheTierName(app.Name), edgeCacheTierPort, nil
	}
	// The Services keep the serving network's ports until the candidate is
	// promoted, so the route names the serving primary: a port-changing or
	// failed deploy never points the host at a port no Service has (w4/m243 t007).
	// A port change routed early keeps naming the replaced primary while the
	// Services alias it, until its rollout completes: the route's port never
	// changes in the same instant as the Services' (w4/430).
	if network := app.ActiveImageNetwork(); network != nil {
		port = int(network.PrimaryPort)
		if old, ok := aliasedPriorPrimary(app); ok {
			port = int(old)
		}
	}
	return app.Name, int32(port), nil
}

// activatorBackend reconciles this App's activator alias and returns it as the
// Ingress backend.
func (r *AppReconciler) activatorBackend(ctx context.Context, app *appv1alpha1.App) (string, int32, error) {
	svc, err := r.reconcileActivatorAlias(ctx, app)
	if err != nil {
		return "", 0, err
	}
	return svc, int32(r.ActivatorPort), nil
}

// activatorIsWakePath reports whether the activator answers this App's host
// before its own Service can: a service that starts as a Free one does, or a
// public App whose first release has never served.
func (r *AppReconciler) activatorIsWakePath(app *appv1alpha1.App) bool {
	return r.ActivatorService != "" && (startsFree(app) || awaitingFirstServe(app))
}

// awaitingFirstServe reports a public App whose first release has never
// served: its host belongs to the activator's first-deploy response (w4/m235).
func awaitingFirstServe(app *appv1alpha1.App) bool {
	return app.Status.ActiveRevision == "" && app.Spec.PubliclyRoutable()
}

// routeFirstDeploy keeps a public App's host answered while its release halts
// before the release's own routing runs: a build, a publish, or the registry
// or pre-deploy gate. Those paths stop the reconcile before the Ingress is
// written, so the host the dashboard shows from creation answered Traefik's
// raw 404 for the whole first build (w4/m235). A never-served App routes to
// the activator's first-deploy response. A static site that has served but is
// still on the activator (a newer deploy arrived right after its first-publish
// handover) moves to the static-server, which serves its active revision. A
// failed write is logged and retried by the next pass; it never holds a build.
func (r *AppReconciler) routeFirstDeploy(ctx context.Context, app *appv1alpha1.App) {
	if err := r.writeFirstRoute(ctx, app); err != nil {
		logf.FromContext(ctx).Error(err, "routing a public host before its release", "app", app.Name)
	}
}

func (r *AppReconciler) writeFirstRoute(ctx context.Context, app *appv1alpha1.App) error {
	if r.ActivatorService == "" || r.Mode != ModeKubernetes || !app.Spec.PubliclyRoutable() {
		return nil
	}
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if len(hosts) == 0 {
		return nil
	}
	static := app.Spec.Type == appv1alpha1.TypeStaticSite
	if !awaitingFirstServe(app) {
		if !static || app.Spec.Suspended {
			return nil
		}
		if onActivator, err := r.ingressRoutesToActivator(ctx, app); err != nil || !onActivator {
			return err
		}
		_, err := r.reconcileStaticIngressWithMiddlewares(ctx, app, hosts)
		return err
	}
	// Only the first route: once the Ingress exists, the release path owns its
	// backend with the Deployment's real readiness, so a pass that halts here
	// never flips a ready first release back to the activator. A static site
	// has no Deployment, and its host stays here until its first publish hands
	// it over, so this route keeps following its IP allow-list through the
	// build and the publish (w8/m460); a suspended one's is the suspended path's.
	if !static || app.Spec.Suspended {
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &networkingv1.Ingress{}); !apierrors.IsNotFound(err) {
			return err
		}
	}
	svc, port, err := r.ingressBackend(ctx, app, 0, false, false)
	if err != nil {
		return err
	}
	if static {
		// A static site's own middleware set, so the handover to the
		// static-server removes no middleware the Ingress still names.
		_, err := r.reconcileStaticRouteWithMiddlewares(ctx, app, hosts, svc, port)
		return err
	}
	_, err = r.reconcileIngressWithMiddlewares(ctx, app, hosts, svc, port)
	return err
}

// reconcileIngressWithMiddlewares assembles the App's Traefik middlewares (IP
// allow-list, edge compression, websocket meter) and applies the Ingress
// fronting svc:port. On error it returns the failure reason for the caller's
// r.fail.
func (r *AppReconciler) reconcileIngressWithMiddlewares(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32) (string, error) {
	mwNames, stale, err := r.ensureIPAllowListMiddlewares(ctx, app, svc)
	if err != nil {
		return reasonMiddlewareFailed, err
	}
	compression, err := r.reconcileEdgeCompressionMiddlewares(ctx, app, len(hosts) > 0)
	if err != nil {
		return reasonMiddlewareFailed, err
	}
	wsMeter, err := r.reconcileWebsocketMeterMiddleware(ctx, app, len(hosts) > 0)
	if err != nil {
		return reasonMiddlewareFailed, err
	}
	// A suspended service's route leaves the compress and origin-server
	// instances out, but the objects stay. Traefik reads Middlewares and
	// Ingresses on their own schedules, and answers 404 on a route naming a
	// Middleware it does not have: right after a resume, for up to two seconds,
	// when the resume created it (w34-routine/657).
	originServer := ""
	if len(hosts) > 0 && app.Spec.Type != appv1alpha1.TypeStaticSite {
		edgeCache := svc == edgeCacheTierName(app.Name)
		originServer, err = r.reconcileOwnedMiddleware(ctx, app, app.Name+"-origin-server",
			originServerSpec(!maintenanceEnabled(app) && !edgeCache, edgeCache), true)
		if err != nil {
			return reasonMiddlewareFailed, err
		}
	} else {
		stale = append(stale, app.Name+"-origin-server")
	}
	suspended := dropsRndrID(app)
	middlewareNames := mwNames
	// Render's edge passes a suspended web service's 503 on with no Vary
	// (docs/render-artifacts/suspended-response.md), where the compress
	// middleware gives every text/html answer Accept-Encoding (w8-routine/542).
	if !suspended {
		middlewareNames = append(middlewareNames, compression...)
	}
	if wsMeter != "" {
		middlewareNames = append(middlewareNames, wsMeter)
	}
	// Last: a compiled middleware after it would see its interpreted writer
	// without Flush (originServerSpec).
	if originServer != "" && !suspended {
		middlewareNames = append(middlewareNames, originServer)
	}
	if err := r.reconcileIngress(ctx, app, hosts, svc, port, middlewareNames); err != nil {
		return reasonIngressFailed, err
	}
	// Only once neither the serving nor the redirect Ingress names a removed
	// middleware: Traefik disables a router whose middleware is missing.
	if err := r.deleteOwnedMiddlewares(ctx, app, stale); err != nil {
		return reasonMiddlewareFailed, err
	}
	return "", nil
}

// reportKubernetesRunning reports the web/private path's rollout readiness and,
// once ready, stamps the Running status. halt=true means the caller must stop
// this reconcile and return (res, err) — the rollout is still progressing (or a
// status write failed); halt=false falls through to the running requeue policy.
func (r *AppReconciler) reportKubernetesRunning(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, image string, hosts []string, directRoute bool, replicas int32, port int) (ctrl.Result, bool, error) {
	// Readiness: requeue until this Deployment revision, rather than retained
	// ready replicas from the previous ReplicaSet, has completed its rollout.
	// A rollout that routes early keeps the template this pass wrote: the
	// cached re-read can predate it.
	var written *corev1.PodTemplateSpec
	if routesEarly(app) {
		written = dep.Spec.Template.DeepCopy()
	}
	_ = r.Get(ctx, client.ObjectKeyFromObject(dep), dep)
	completeAutoscalingTransition(app, dep.Status.Replicas, dep.Status.ReadyReplicas, time.Now())
	r.reconcilePlatformRedeploy(ctx, app, dep, time.Now().UTC())
	// A port change, or a held web image release (w4/m320), routes to its
	// first ready pod of the written template while the old ones are held
	// (w4/428), then completes as any rollout does. The public route stays on
	// the replaced primary's alias until then (w4/430).
	if written != nil {
		if _, err := r.promoteEarly(ctx, app, dep, written, image, port, replicas); err != nil {
			res, err := r.fail(ctx, app, "ServiceFailed", err)
			return res, true, err
		}
	}
	rolloutDone := deploymentRolloutReady(dep, replicas) && r.deploymentPodsReady(ctx, dep, replicas)
	// A web or private service publishes every port its instances bind; a rollout
	// keeps the old instances' ports until it completes (w3/m273).
	if err := r.discoverPrivatePorts(ctx, app, dep, port, rolloutDone); err != nil {
		res, err := r.fail(ctx, app, "ServiceFailed", err)
		return res, true, err
	}
	if !rolloutDone {
		app.Status.Image = image
		res, err := r.reportRolloutProgress(ctx, app, dep, replicas, port,
			"waiting for the current Deployment revision and pods to become ready")
		return res, true, err
	}
	moved, err := r.promoteImageNetwork(ctx, app, image, port)
	if err != nil {
		res, err := r.fail(ctx, app, "ServiceFailed", err)
		return res, true, err
	}
	// The rollout is complete: no old pod remains to pin around (w4/428).
	_, rerouted := aliasedPriorPrimary(app)
	app.Status.PriorServingNetwork = nil
	// The route this pass applied named the old primary. The promoted
	// Services no longer carry it, or carry it only as the early port
	// change's alias, which the next Service write drops (w4/430).
	if (moved || rerouted) && directRoute && len(hosts) > 0 {
		if reason, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, app.Name, app.ActiveImageNetwork().PrimaryPort); err != nil {
			res, err := r.fail(ctx, app, reason, err)
			return res, true, err
		}
	}

	app.Status.Image = image
	settleDetectedPort(app)
	setServingURLs(app, hosts)
	app.Status.ObservedGeneration = app.Generation
	if err := r.markRunning(ctx, app, dep, replicas, "app running (kubernetes)",
		"name", app.Name, "image", image, "replicas", replicas); err != nil {
		return ctrl.Result{}, true, err
	}
	return ctrl.Result{}, false, nil
}

// settledReleaseRequeue is how soon the pass that settles a release comes back
// when a newer one is waiting in the pending slot, or to stop a first release
// that failed.
const settledReleaseRequeue = time.Second

// owedReleaseRequeue brings the reconcile straight back when a deploy that
// arrived while the current release was in flight is waiting in the pending
// slot (ADR060 §D1a). The pass that settles a release writes status only,
// which the App watch ignores, so nothing else schedules the adoption: the
// waiting deploy started up to a minute later, at the next unrelated event
// (w8/270; a static site already requeues, w4/m163). ok is false when nothing
// is owed and the caller's own requeue stands.
func owedReleaseRequeue(app *appv1alpha1.App) (res ctrl.Result, ok bool) {
	if !pendingReleaseOwed(app) {
		return ctrl.Result{}, false
	}
	return ctrl.Result{RequeueAfter: settledReleaseRequeue}, true
}

// runningRequeue picks the steady-state requeue for a Running app.
func (r *AppReconciler) runningRequeue(ctx context.Context, app *appv1alpha1.App, autoscaleRequeue bool) (ctrl.Result, error) {
	if res, owed := owedReleaseRequeue(app); owed {
		return res, nil
	}
	// Eligible free web services: stamp last-active on first Running reconcile and
	// schedule a re-check after the TTL so the operator can auto-hibernate.
	if r.ActivatorService != "" && autoSleepEligible(app) {
		now := time.Now().UTC()
		if lastActiveTime(app).IsZero() {
			if err := r.stampLastActive(ctx, app, now); err != nil {
				return ctrl.Result{}, err
			}
		}
		requeue := idleRequeueAfter(app, now)
		// Awake although the stamp says the window elapsed: recentlyActive could
		// not read (or record) the traffic. Ask again on a slower beat than the
		// 5s floor rather than hammering an unavailable metrics backend.
		if shouldAutoHibernate(app) && requeue < activityRecheck {
			requeue = activityRecheck
		}
		return ctrl.Result{RequeueAfter: requeue}, nil
	}
	// Autoscaling: always requeue at the poll interval so the loop keeps running.
	if autoscaleRequeue {
		return ctrl.Result{RequeueAfter: autoscaleInterval}, nil
	}
	return ctrl.Result{RequeueAfter: childHealthRequeue}, nil
}

// setRunningReplicas stamps status.runningReplicas for Deployment-backed Apps
// (web_service, private_service, background_worker) and clears it to nil for
// types without long-running replicas (static_site, cron_job, build_source).
// Reports whether the field changed.
func setRunningReplicas(app *appv1alpha1.App, count int32) bool {
	if !app.RollsDeployment() {
		changed := app.Status.RunningReplicas != nil
		app.Status.RunningReplicas = nil
		return changed
	}
	if count < 0 {
		count = 0
	}
	if app.Status.RunningReplicas != nil && *app.Status.RunningReplicas == count {
		return false
	}
	app.Status.RunningReplicas = new(count)
	return true
}

// hibernated reports an App parked at 0 replicas with its Service, Ingress and
// certificates intact (a held background worker has none of them). Manual suspension and idle auto-hibernation reach the
// same resting state and differ only in why, so they share one terminal status
// write rather than two that can drift apart.
func (r *AppReconciler) hibernated(ctx context.Context, app *appv1alpha1.App, image string, hosts []string, reason, message string) (ctrl.Result, error) {
	app.Status.Phase = appv1alpha1.PhaseHibernated
	app.Status.Image = image
	setRunningReplicas(app, 0)
	// A parked App's spec can still change, and the activator routes by status
	// as well as by spec, so a host the owner dropped must leave status now,
	// not at the next Running pass (w21/m394 t011).
	setServingURLs(app, hosts)
	app.Status.ObservedGeneration = app.Generation
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: app.Generation,
	})
	return ctrl.Result{RequeueAfter: r.diskKeyWait(app)}, updateStatusIfChanged(ctx, r.Client, app)
}

// markRunning stamps the Running terminal shared by the web and worker paths:
// phase Running, the release revision as active, and Ready=True with the
// replica tally. URL/Image bookkeeping stays with each caller, as does the log
// line, so the two paths keep their distinct messages.
func (r *AppReconciler) markRunning(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, replicas int32, logMsg string, logKVs ...any) error {
	written, err := r.settleReady(ctx, app, dep, "Deployed", fmt.Sprintf("%d/%d replicas ready", dep.Status.ReadyReplicas, replicas))
	if written {
		logf.FromContext(ctx).Info(logMsg, logKVs...)
	}
	return err
}

// settleReady is the Running terminal: the release revision active, its image
// digest recorded, and Ready=True; once that is written, the image is
// protected from retention (protectPublishedImage). dep is the
// serving Deployment, nil for a build source (which runs none). A settled app
// re-stamps identical status on every steady-state pass (childHealthRequeue),
// so the no-op PUT is skipped; written reports whether status was written.
func (r *AppReconciler) settleReady(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, reason, message string) (bool, error) {
	// Before ActiveRevision moves: only a release that had already served recovers.
	clearRecoveredRolloutVerdict(app)
	// Every instance passes its health check again (w6/m634).
	app.Status.HealthCheckFailure = nil
	// The release serves, so an exit while it started failed no rollout.
	if f := app.Status.RolloutFailure; f != nil && f.Generation == releaseGeneration(app) {
		app.Status.RolloutFailure = nil
	}
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ActiveRevision = releaseRevision(app)
	if dep != nil {
		setRunningReplicas(app, dep.Status.ReadyReplicas)
		// Running settles Serving too, so a release that never paused in a
		// rollout pass still reports its own pods serving (w2/078).
		r.observeServingRevision(ctx, app, dep, specReplicas(dep))
	} else {
		setRunningReplicas(app, 0)
	}
	r.recordImageDigest(ctx, app, dep)
	r.recordInstanceExits(ctx, app, dep)
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: reason,
		Message: message, ObservedGeneration: app.Generation,
		LastTransitionTime: r.wakeReadySince(ctx, app, dep),
	})
	written := !statusUnchanged(ctx, r.Client, app)
	if written {
		if err := r.writeAppStatus(ctx, app); err != nil {
			return true, err
		}
	}
	return written, r.protectPublishedImage(ctx, app)
}

// clearRecoveredRolloutVerdict drops the Rollout verdict a served release
// recorded against itself (an instance that could not pull its image or crashed
// on a wake, a restart or a reschedule) once every instance is ready again
// (w32/042). Left behind, the verdict read as a failure of the release that serves, and
// meta.SetStatusCondition kept its transition time on every later False write,
// so bex-api, which keys the served release's image_pull_failed by that time,
// recorded one event for the release, ever. Dropped, the next failure is
// written afresh with its own transition time. Only the served release's own
// verdict goes: a release that has not served yet keeps its verdict, as does
// an earlier release's, which bex-api may still need to close its deploy row.
func clearRecoveredRolloutVerdict(app *appv1alpha1.App) {
	if app.Status.ActiveRevision != releaseRevision(app) {
		return
	}
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout); c != nil &&
		c.ObservedGeneration == releaseGeneration(app) {
		meta.RemoveStatusCondition(&app.Status.Conditions, appv1alpha1.ConditionRollout)
	}
}

// deleteStaleChildren removes the children app no longer needs.
func (r *AppReconciler) deleteStaleChildren(ctx context.Context, app *appv1alpha1.App, objs ...client.Object) error {
	for _, obj := range objs {
		if _, err := r.deleteAppChild(ctx, app, obj); err != nil {
			return err
		}
	}
	return nil
}

// deleteAppChild deletes the object obj names and reports whether app has no
// such child left, which only a later pass sees after a delete. An object that
// another controller owns is not app's child, whatever its name: a service may
// be called "<app>-host-redirects", and its serving Ingress then has the name
// app's redirect Ingress had (v1alpha1.PriorHostRedirectsIngressSuffix). One
// with no controller is deleted.
//
// The read comes first because a child is absent on every steady-state pass,
// and a blind Delete is a live API round trip where this is a cached one.
func (r *AppReconciler) deleteAppChild(ctx context.Context, app *appv1alpha1.App, obj client.Object) (bool, error) {
	if err := r.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
		return apierrors.IsNotFound(err), client.IgnoreNotFound(err)
	}
	if anothersChild(obj, app) {
		return true, nil
	}
	if !obj.GetDeletionTimestamp().IsZero() {
		return false, nil
	}
	return false, client.IgnoreNotFound(r.Delete(ctx, obj))
}

// applyClusterIPService creates/updates one ClusterIP Service named name over
// the App's runtime pods (privateServiceProjection's selector) on the App's
// port, targeting the pods' named listener (servingTargetPort). An image-port
// service publishes its image network's ports instead. Both target the app
// itself: a caching web service's public route goes through its edge-cache
// tier, which reaches the app through port 10000 here (w3/m489), and its
// private network does not, as Render's CDN fronts only the public URL.
// Shared by the primary CR-named Service and the slug alias so the two cannot
// drift.
// The port carries the server's own defaults so the mutate matches the stored
// object and steady-state reconciles stay read-only (no perpetual no-op PUT).
func (r *AppReconciler) applyClusterIPService(ctx context.Context, app *appv1alpha1.App, name string, port int) error {
	selector, ports, err := privateServiceProjection(app, port)
	if err != nil {
		return err
	}
	if !app.Spec.HasImagePorts() {
		var pods corev1.PodList
		if err := r.List(ctx, &pods, client.InNamespace(app.Namespace), client.MatchingLabels(selector)); err != nil {
			return err
		}
		ports[0].Name, ports[0].TargetPort = servingPortName, servingTargetPort(pods.Items)
	}
	ports = withPrivateNetworkPorts(app, ports)
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Spec.Selector = selector
		svc.Spec.Ports = ports
		return controllerutil.SetControllerReference(app, svc, r.Scheme)
	})
	return err
}

// servingTargetPort targets each pod's own named listener, so a port edit moves
// traffic with readiness instead of retargeting ready old pods to a port they
// do not listen on (w4/m182). A live pod projected before the name existed
// would drop out of a named Service, so its numeric port is kept until it is
// gone. pods are those the Service selects.
func servingTargetPort(pods []corev1.Pod) intstr.IntOrString {
	for i := range pods {
		p := &pods[i]
		if !routablePod(p) {
			continue
		}
		for _, c := range p.Spec.Containers {
			if c.Name != appContainerName || len(c.Ports) == 0 {
				continue
			}
			if !slices.ContainsFunc(c.Ports, func(cp corev1.ContainerPort) bool { return cp.Name == servingPortName }) {
				return intstr.FromInt32(c.Ports[0].ContainerPort)
			}
		}
	}
	return intstr.FromString(servingPortName)
}

// routablePod reports whether a pod a Service selects can still become one of
// its endpoints, so its listeners must decide the Service's target ports. A
// terminating pod cannot, and neither can a Failed or Succeeded one (an
// eviction, a graceful node shutdown): it keeps its labels and its ReplicaSet
// never deletes it, so counting it would hold a target back indefinitely.
func routablePod(p *corev1.Pod) bool {
	return p.DeletionTimestamp == nil && p.Status.Phase != corev1.PodFailed && p.Status.Phase != corev1.PodSucceeded
}

// reconcileSlugService converges the slug-named ClusterIP Service that gives an
// addressable App (web/private) its Render-shaped internal address
// `<slug>:<port>` (docs/ADR041-service-addresses.md D2): present exactly when
// the App is addressable and its slug differs from the CR name, absent
// otherwise — including after a hand-edit to a non-addressable type, so the
// delete half cannot be forgotten by a type path. The CR-named Service stays
// the primary object; this one only adds the slug DNS identity over the same
// pods. If the slug name is squatted by an object owned by someone else (a
// hand-applied CR whose *name* equals this App's slug — the store cannot see
// such CRs when minting slugs), the alias is skipped with a log rather than
// failing the deploy; deletion likewise touches only an object this App
// controls. A slug that starts with a digit is no Service name, so its alias
// takes the name serviceNameForHost gives it, which CoreDNS answers the slug
// with (w22/068).
func (r *AppReconciler) reconcileSlugService(ctx context.Context, app *appv1alpha1.App, port int) error {
	slug := app.Spec.PlatformSubdomain(app.Name)
	if slug == app.Name {
		return nil // the CR-named Service already answers this hostname
	}
	name := serviceNameForHost(slug)
	if name == "" {
		logf.FromContext(ctx).Info("no Service can be named for the slug; skipping the alias",
			"app", app.Name, "slug", slug)
		return nil
	}
	if !app.Spec.InternallyAddressable() {
		svc := &corev1.Service{}
		if err := r.Get(ctx, client.ObjectKey{Name: name, Namespace: app.Namespace}, svc); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}
		if !metav1.IsControlledBy(svc, app) {
			return nil
		}
		return r.Delete(ctx, svc)
	}
	err := r.applyClusterIPService(ctx, app, name, port)
	if _, ok := errors.AsType[*controllerutil.AlreadyOwnedError](err); ok {
		logf.FromContext(ctx).Info("slug Service name already owned by another object; skipping the alias",
			"app", app.Name, "slug", slug, "service", name)
		return nil
	}
	return err
}

// internalURL is the address surfaced when an App has no public host (private
// services). An App whose slug differs from its CR name (store-minted, w4/m19)
// gets the Render-shaped `http://` + spec.InternalAddress (the contract-level
// `<slug>:<port>` in types/v1alpha1, shared with bex-api's surfaced field) —
// resolvable via the slug Service; otherwise (legacy and adopted Apps, where
// the slug falls back to or equals the CR name) the fully-qualified
// in-namespace form is kept, byte-identical to prior behavior (ADR041 D1).
// The predicate is deliberately the same `slug != app.Name` its sibling
// reconcileSlugService uses, so the surfaced URL flips to the slug form only
// when the slug Service actually exists.
func internalURL(app *appv1alpha1.App) string {
	if slug := app.Spec.PlatformSubdomain(app.Name); slug != app.Name {
		return "http://" + app.InternalAddress()
	}
	return fmt.Sprintf("http://%s.%s.svc:%d", app.Name, app.Namespace, app.ServicePort())
}

// setServingURLs projects the App's current public hosts onto status, or its
// internal URL when it has none (an addressable type; any other type has no
// URL at all).
func setServingURLs(app *appv1alpha1.App, hosts []string) {
	if len(hosts) > 0 {
		setStatusURLs(app, hosts)
		return
	}
	app.Status.URL = ""
	if app.Spec.InternallyAddressable() {
		app.Status.URL = internalURL(app)
	}
	app.Status.URLs = nil
}

// setStatusURLs projects a serving App's public hosts onto status: the first
// host is the canonical URL, the full list lands in URLs. hosts must be
// non-empty; the no-host cases (internal URL, no URL at all) stay per-type.
func setStatusURLs(app *appv1alpha1.App, hosts []string) {
	// A wildcard custom domain names no single site, so it is no URL
	// (w4/m326).
	app.Status.URL = ""
	if host := appv1alpha1.PublicURLHost(hosts); host != "" {
		app.Status.URL = "https://" + host
	}
	app.Status.URLs = nil
	for _, h := range hosts {
		if !appv1alpha1.IsWildcardHost(h) {
			app.Status.URLs = append(app.Status.URLs, "https://"+h)
		}
	}
}

// reconcileWorkerStatus finishes the background_worker reconcile: a worker's
// Deployment is already applied by reconcileKubernetes, so here we tear down any
// Service/Ingress left from a prior type, then report status with no URL (a
// worker has no HTTP endpoint). It shares the Deployment/readiness shape with the
// web path but skips exposure and the auto-sleep machinery entirely.
func (r *AppReconciler) reconcileWorkerStatus(ctx context.Context, app *appv1alpha1.App, image string, dep *appsv1.Deployment, replicas int32) (ctrl.Result, error) {
	if err := r.deleteStaleChildren(ctx, app,
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: wildcardIngressName(app.Name), Namespace: app.Namespace}},
	); err != nil {
		return r.fail(ctx, app, "WorkerCleanupFailed", err)
	}

	app.Status.Image = image
	app.Status.URL = "" // a worker has no HTTP endpoint
	app.Status.URLs = nil
	app.Status.ObservedGeneration = app.Generation

	_ = r.Get(ctx, client.ObjectKeyFromObject(dep), dep)
	r.reconcilePlatformRedeploy(ctx, app, dep, time.Now().UTC())

	if parkedBySuspend(app) {
		app.Status.Phase = appv1alpha1.PhaseHibernated
		setRunningReplicas(app, 0)
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonSuspended,
			Message: workerSuspendedMessage, ObservedGeneration: app.Generation,
		})
		if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// End a scaling transition the way the web path does. Without this a
	// worker's transition stayed Started forever, and applyAutoscaling keeps
	// returning the recorded ToReplicas without reading metrics while one is
	// Started — so an autoscaled worker scaled once and never again
	// (w1/m160, from w1/105).
	completeAutoscalingTransition(app, dep.Status.Replicas, dep.Status.ReadyReplicas, time.Now())
	if !deploymentRolloutReady(dep, replicas) || !r.deploymentPodsReady(ctx, dep, replicas) {
		// Port 0 — a worker has no HTTP endpoint, so the $PORT hint is omitted (w9/011).
		return r.reportRolloutProgress(ctx, app, dep, replicas, 0,
			"waiting for the current worker Deployment revision and pods to become ready")
	}

	if err := r.markRunning(ctx, app, dep, replicas, "worker running (kubernetes)",
		"name", app.Name, "image", image, "replicas", replicas); err != nil {
		return ctrl.Result{}, err
	}
	// Live: start the initial deploy hook if it is still owed (w33/m435).
	hookPoll := r.reconcileInitialDeployHook(ctx, app, dep, image)
	if res, owed := owedReleaseRequeue(app); owed {
		return res, nil
	}
	return ctrl.Result{RequeueAfter: soonerRequeue(childHealthRequeue, hookPoll)}, nil
}

// stampNotReadyCondition stamps the shared Ready=False shape for a rollout that
// is still progressing or has a specific stall diagnosis.
func stampNotReadyCondition(app *appv1alpha1.App, reason, message string) {
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: app.Generation,
	})
}

// reportRolloutProgress records the shared not-ready shape of a Deployment
// rollout (the web and worker paths): phase Deploying, Ready=False with
// RolloutProgressing — upgraded to RolloutSettling when a live pod listing
// shows the current revision fully ready while the Deployment status is still
// converging — then overlaid with the stuck-pod diagnosis when a pod is
// crash-looping or cannot pull its image: the deploy would otherwise time out
// as an opaque update_failed with the cause visible only in pod state no
// tenant surface shows (w9/011). The no-pods-at-all complement is the quota
// block: the ReplicaSet's FailedCreate verdict is stamped the same way, so the
// mechanism's specific cause reaches the deploy record instead of the generic
// health-gate timeout line (deployment_projection.go's two-timer design).
//
// When the Deployment has ProgressDeadlineExceeded, this settles a terminal
// phase instead of leaving Deploying forever (w4/m103): Failed when nothing
// ever served (ActiveRevision empty), or the prior-release Running/Hibernated
// shape when an earlier release is still the truth.
func (r *AppReconciler) reportRolloutProgress(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, replicas int32, port int, notReadyMessage string) (ctrl.Result, error) {
	// The served release's own pods going unready is not a rollout: a process
	// that crashed is restarting. Its exit is recorded here as well as on the
	// pass that finds it Ready again, so one that never recovers is not lost
	// (w8/m158). Every return below writes status.
	if rev := dep.Spec.Template.Labels[labelRevision]; rev != "" && rev == app.Status.ActiveRevision {
		r.recordInstanceExits(ctx, app, dep)
	}
	if rolloutDeadline(app, dep) != nil {
		return r.settleFailedRollout(ctx, app, dep, port)
	}
	if reason, msg := r.permanentRolloutPullFailure(ctx, dep, time.Now()); msg != "" {
		return r.settleFailedRolloutMessage(ctx, app, dep, reason, msg)
	}
	if reason, msg := r.permanentRolloutCrash(ctx, dep, crashHintPort(app, port)); msg != "" {
		return r.settleFailedRolloutMessage(ctx, app, dep, reason, msg)
	}
	if !servedReleaseOutage(app, dep) {
		app.Status.Phase = appv1alpha1.PhaseDeploying
	}
	notReadyReason, published := reasonRolloutProgressing, false
	if fullyReady := r.currentRevisionFullyReady(ctx, dep, replicas); fullyReady {
		notReadyReason, notReadyMessage = reasonRolloutSettling, "current revision fully ready; Deployment status still converging"
		// w4/405: every pod of this revision is Ready, so the Service already
		// routes traffic to it — record it as the active revision now, not
		// only when the Deployment status converges. A newer release that
		// supersedes in that window otherwise closes this deploy's row
		// canceled even though it served. A rollout that routes early takes no
		// traffic until it is promoted, so before that it has not served
		// (w4/m320). bex-api can close the deploy row live on this very
		// status, and a row's image digest is fixed when it closes, so the
		// release's digest is recorded with it (w4/m320 t011, w8/m122). Its
		// image is protected from retention after the write, as settleReady's
		// is (w4/682).
		if rev := dep.Spec.Template.Labels[labelRevision]; rev != "" && rev == releaseRevision(app) && !routesEarly(app) {
			app.Status.ActiveRevision = rev
			r.recordImageDigest(ctx, app, dep)
			published = true
		}
	}
	stampNotReadyCondition(app, notReadyReason, notReadyMessage)
	if reason, msg := r.rolloutStallDiagnosis(ctx, app, dep, port); msg != "" {
		stampNotReadyCondition(app, reason, msg+r.healthCheckResultHint(ctx, app, dep, reason, false))
		r.recordCrashingRollout(ctx, app, dep, reason)
	} else if reason, msg := r.rolloutQuotaBlockMessage(ctx, dep); msg != "" {
		stampNotReadyCondition(app, reason, msg)
	} else if reason, msg := r.nodeLoss(ctx, dep); msg != "" {
		stampNotReadyCondition(app, reason, msg)
	}
	keepHealthCheckFailureWithReady(app)
	setRunningReplicas(app, dep.Status.ReadyReplicas)
	r.observeServingRevision(ctx, app, dep, replicas)
	// Best-effort progress stamp: the 5s requeue below re-writes it if lost.
	err := updateStatusIfChanged(ctx, r.Client, app)
	if err == nil && published {
		err = r.protectPublishedImage(ctx, app)
	}
	if err != nil {
		logf.FromContext(ctx).V(1).Info("rollout progress status write failed; requeue re-stamps",
			"app", app.Name, "error", err.Error())
	}
	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// servedReleaseOutage reports a live release whose pods lost readiness with no
// newer release rolling: the Deployment runs the active revision, which is the
// release, and the App was Running. That is the release's outage, not a deploy
// (w4/m327), as Render reports an instance failing its health check: the phase
// stays Running while Ready=False names the cause. Its start after a wake or a
// resume left Hibernated, not Running, so it still reads Deploying (ADR004).
func servedReleaseOutage(app *appv1alpha1.App, dep *appsv1.Deployment) bool {
	return app.Status.Phase == appv1alpha1.PhaseRunning && runsActiveRelease(app, dep)
}

// reasonProgressDeadlineExceeded is Kubernetes' Progressing=False reason for a
// rollout past Deployment.spec.progressDeadlineSeconds.
const reasonProgressDeadlineExceeded = "ProgressDeadlineExceeded"

// reasonNewReplicaSetAvailable is Kubernetes' Progressing=True reason once a
// rollout completed. Scaling the Deployment afterwards leaves it in place.
const reasonNewReplicaSetAvailable = "NewReplicaSetAvailable"

// reportReleaseAwaitingDisk reports a release whose rollout waits for its
// disk holder. One adopted behind a first release that failed reads Deploying
// from that pass on: Failed beside its generation would be the failed
// release's verdict, and bex-api would close its deploy with it before it
// rolled (w22/m1225).
func reportReleaseAwaitingDisk(app *appv1alpha1.App, image string) {
	if app.Status.Phase == appv1alpha1.PhaseFailed && !releaseSettledFailed(app) {
		app.Status.Phase = appv1alpha1.PhaseDeploying
		stampNotReadyCondition(app, "Deploying", "Reconciling Deployment for "+image)
	}
}

// releaseSettledFailed reports a failed rollout or pre-deploy verdict stored
// for app's current release.
func releaseSettledFailed(app *appv1alpha1.App) bool {
	gen := releaseGeneration(app)
	return rolloutFailedFor(app, gen) || preDeployFailedFor(app, gen)
}

// progressDeadlineExceeded returns Kubernetes' Progressing=False
// ProgressDeadlineExceeded verdict for app's release, or nil — the operator's
// own rolloutBudgetSeconds projected onto
// Deployment.spec.progressDeadlineSeconds.
func progressDeadlineExceeded(app *appv1alpha1.App, dep *appsv1.Deployment) *appsv1.DeploymentCondition {
	// A status the deployment controller has not observed for the current
	// template still carries the previous rollout's verdict: the pass that
	// writes a new release reads it before the controller resets Progressing,
	// and would settle the new release failed — and stop it, if nothing has
	// served (w1/m179).
	if dep == nil || dep.Status.ObservedGeneration < dep.Generation {
		return nil
	}
	c := deploymentCondition(dep, appsv1.DeploymentProgressing)
	if c == nil || c.Status != corev1.ConditionFalse || c.Reason != reasonProgressDeadlineExceeded {
		return nil
	}
	// So does one it observed while a Recreate rollout (a service with a
	// disk) waits for the old instances to go: the controller resets
	// Progressing only when it creates the new ReplicaSet. Behind a release
	// that failed, a verdict from before the second the release's own rollout
	// began is that release's (the condition keeps whole seconds; the
	// release's own comes a progress deadline after its start), and the
	// release waiting behind it would otherwise fail with it and never run
	// (w22/m1225).
	if followsFailedRelease(app) && c.LastTransitionTime.Time.Before(app.Status.ReleaseRollout.StartedAt.Truncate(time.Second)) {
		return nil
	}
	return c
}

// followsFailedRelease reports that app's current release has begun its own
// rollout after an earlier release settled failed.
func followsFailedRelease(app *appv1alpha1.App) bool {
	gen := releaseGeneration(app)
	rec := app.Status.ReleaseRollout
	verdict := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
	return rec != nil && rec.Generation == gen &&
		verdict != nil && verdict.Status == metav1.ConditionFalse && verdict.ObservedGeneration < gen
}

// deploymentCondition returns dep's condition of type t, nil when it has none.
// The deployment controller keeps one condition per type.
func deploymentCondition(dep *appsv1.Deployment, t appsv1.DeploymentConditionType) *appsv1.DeploymentCondition {
	for i := range dep.Status.Conditions {
		if dep.Status.Conditions[i].Type == t {
			return &dep.Status.Conditions[i]
		}
	}
	return nil
}

// rolloutDeadline returns the progress-deadline verdict for app's release on
// dep: Kubernetes' own, releaseWindowPassed's for a rollout that keeps making
// progress past Render's window, or scaledUpPastDeadline's for the start
// Kubernetes never times. nil while the release is still within its budget.
func rolloutDeadline(app *appv1alpha1.App, dep *appsv1.Deployment) *appsv1.DeploymentCondition {
	if c := progressDeadlineExceeded(app, dep); c != nil {
		return c
	}
	if c := releaseWindowPassed(app, dep, time.Now()); c != nil {
		return c
	}
	return scaledUpPastDeadline(app, dep)
}

// releaseWindowPassed is the verdict a release gets when not all of its new
// instances are healthy 15 minutes after its rollout began (w5/m817). Render:
// "Whenever all of the new instances are passing their health checks at the
// same time, Render considers the deploy successful. If this condition is not
// met within 15 minutes, Render cancels the deploy" (render.com/docs/
// health-checks). Kubernetes' progressDeadlineSeconds restarts on every pod
// that becomes ready, so a 4-instance release whose instances each take five
// minutes rolls a quarter at a time past any single deadline, and bex-api's
// 18-minute gate used to close its deploy failed while the Deployment rolled on
// until the release served. The window is counted from the release's own
// recorded rollout start (status.releaseRollout.startedAt), which a resync, a
// cancel's revert or a survivor's redispatch never moves. A rollout the
// deployment controller completed (NewReplicaSetAvailable) is not timed here:
// it is either fully ready or a scale-up that scaledUpPastDeadline times from
// its own start. A served release is excluded, because its pods going unready
// is not a deploy.
func releaseWindowPassed(app *appv1alpha1.App, dep *appsv1.Deployment, now time.Time) *appsv1.DeploymentCondition {
	if !runsUnservedRelease(app, dep) {
		return nil
	}
	rec := app.Status.ReleaseRollout
	if rec == nil || rec.Generation != releaseGeneration(app) || rec.StartedAt.IsZero() {
		return nil
	}
	if p := deploymentCondition(dep, appsv1.DeploymentProgressing); p == nil || p.Reason == reasonNewReplicaSetAvailable {
		return nil
	}
	deadline := rec.StartedAt.Add(time.Duration(rolloutBudgetSeconds) * time.Second)
	if now.Before(deadline) {
		return nil
	}
	return &appsv1.DeploymentCondition{
		Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: reasonProgressDeadlineExceeded,
		LastTransitionTime: metav1.NewTime(deadline),
	}
}

// scaledUpPastDeadline is the verdict a release that has not served gets when
// its Deployment was scaled up rather than rolled, and it stayed unavailable
// past rolloutBudgetSeconds (w1/124). The deployment controller times only
// rollouts: a Deployment that completed at zero replicas keeps Progressing at
// NewReplicaSetAvailable when it scales up, however long its pods stay unready.
// A wake, or a resume, of a parked Deployment carrying such a release therefore
// never settled: the awaited verdict deferred the park, and the service read
// Deploying behind the activator until someone suspended it. Counting the
// budget from when the Deployment lost availability gives the start the verdict
// its rollout would have had. A served release is excluded, because its pods
// going unready is not a deploy.
func scaledUpPastDeadline(app *appv1alpha1.App, dep *appsv1.Deployment) *appsv1.DeploymentCondition {
	if !runsUnservedRelease(app, dep) {
		return nil
	}
	progressing := deploymentCondition(dep, appsv1.DeploymentProgressing)
	available := deploymentCondition(dep, appsv1.DeploymentAvailable)
	if progressing == nil || progressing.Reason != reasonNewReplicaSetAvailable ||
		available == nil || available.Status != corev1.ConditionFalse {
		return nil
	}
	deadline := available.LastTransitionTime.Add(time.Duration(rolloutBudgetSeconds) * time.Second)
	if time.Now().Before(deadline) {
		return nil
	}
	return &appsv1.DeploymentCondition{
		Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: reasonProgressDeadlineExceeded,
		LastTransitionTime: metav1.NewTime(deadline),
	}
}

// runsUnservedRelease reports that dep, observed at its current generation and
// asked for instances, carries app's current release, which has not served:
// the only shape a deploy verdict is timed on.
func runsUnservedRelease(app *appv1alpha1.App, dep *appsv1.Deployment) bool {
	if dep == nil || dep.Status.ObservedGeneration < dep.Generation || dep.Spec.Replicas == nil || *dep.Spec.Replicas == 0 {
		return false
	}
	return carriesUnservedRelease(app, dep)
}

// holdFailedFirstRelease keeps a stopped first release (releasePlan.stopped)
// Failed, with its recorded diagnosis on Ready for the current metadata
// generation, while its Deployment sits at zero. A newer release, a suspend or
// a resume each change the App and wake the pass; only a disk that waits for
// its workspace's snapshot key requeues it.
func (r *AppReconciler) holdFailedFirstRelease(ctx context.Context, app *appv1alpha1.App) (ctrl.Result, error) {
	app.Status.Phase = appv1alpha1.PhaseFailed
	setRunningReplicas(app, 0)
	if verdict := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout); verdict != nil {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: verdict.Reason,
			Message: verdict.Message, ObservedGeneration: app.Generation,
		})
	}
	return ctrl.Result{RequeueAfter: r.diskKeyWait(app)}, updateStatusIfChanged(ctx, r.Client, app)
}

// settleFailedRollout is the ProgressDeadlineExceeded terminal for a rollout
// that never became ready (w4/m103). ActiveRevision empty ⇒ first release never
// served ⇒ PhaseFailed. ActiveRevision set ⇒ prior release still describes what
// is (or was) serving ⇒ Running / Hibernated, deploy fact only.
func (r *AppReconciler) settleFailedRollout(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, port int) (ctrl.Result, error) {
	// The verdict is kept for good, so it rests on a scan of now, not the
	// last one replayed (w5/m356).
	r.portScanned.Delete(app.Namespace + "/" + app.Name)
	reason, msg := r.rolloutStallDiagnosis(ctx, app, dep, port)
	// The verdict ends with what the check got back last, read afresh.
	msg += r.healthCheckResultHint(ctx, app, dep, reason, true)
	if msg == "" {
		if qr, qm := r.rolloutQuotaBlockMessage(ctx, dep); qm != "" {
			reason, msg = qr, qm
		} else if lr, lm := lastStallDiagnosis(app); lm != "" {
			reason, msg = lr, lm
		} else {
			reason = reasonProgressDeadlineExceeded
			msg = appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRolloutDeadline)
		}
	}
	msg = appv1alpha1.TerminalStallText(msg)
	rolloutFailureFor(app).TimedOutSeconds = rolloutBudgetSeconds
	return r.settleFailedRolloutMessage(ctx, app, dep, reason, msg)
}

// stopsFirstRelease reports that a failed rollout stops its release (w1/m179):
// nothing has served, dep carries the current release (a cached read can still
// hold the previous template and its verdict), and no pod of it is ready, so
// stopping takes nothing away that serves. Every settle stops — the progress
// deadline, the startup-crash settle and the permanent-pull settle (w4/m351) —
// because a deploy row that reads failed must never be the release that goes
// on to serve: on Render a failed deploy is final, and only a new deploy,
// restart or resume runs the service again.
//
// A release past its whole-release window stops even with some of its
// instances ready (w5/m817): Render cancels the entire deploy, and a first
// release left rolling would finish and serve under a deploy that reads failed.
func stopsFirstRelease(app *appv1alpha1.App, dep *appsv1.Deployment) bool {
	return !releaseHasServed(app) && dep.Spec.Template.Labels[labelRevision] == releaseRevision(app) &&
		(dep.Status.ReadyReplicas == 0 || releaseWindowPassed(app, dep, time.Now()) != nil)
}

// stopReplacedFirstRelease stops a first release that ended before it served,
// which the Deployment still runs, before the newer one app has just adopted
// takes its place (releaseEnded). The newer one's template alone does not stop
// it: it is written only once that release has built, and a rolling update then
// keeps the old instance until a new one is ready. All that time a failed
// command kept starting (w3-routine/365), and a canceled instance ran on its old
// settings beside the new one and took the service's traffic if it turned
// healthy (w8-routine/635).
//
// A release that did not fail and has every instance ready serves in all but
// the record, and nothing else does: it stays until the newer one is ready.
//
// The pass halts until the deployment controller has acted on the scale, since
// it would read a template written before that as an ordinary rolling update from
// one instance. Nothing of the halted pass's release decision is stored: a later
// one takes it again.
func (r *AppReconciler) stopReplacedFirstRelease(ctx context.Context, app *appv1alpha1.App) (res ctrl.Result, halted bool, err error) {
	if releaseHasServed(app) || !app.RollsDeployment() {
		return ctrl.Result{}, false, nil
	}
	dep := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKeyFromObject(app), dep); err != nil {
		err = client.IgnoreNotFound(err)
		return ctrl.Result{}, err != nil, err
	}
	revision := dep.Spec.Template.Labels[labelRevision]
	if !releaseEnded(app, revision) {
		return ctrl.Result{}, false, nil
	}
	if specReplicas(dep) == 0 && dep.Status.ObservedGeneration >= dep.Generation {
		return ctrl.Result{}, false, nil
	}
	if !revisionFailed(app, revision) && r.currentRevisionFullyReady(ctx, dep, specReplicas(dep)) {
		return ctrl.Result{}, false, nil
	}
	if err := r.scaleDeploymentToZero(ctx, app); err != nil {
		return ctrl.Result{}, true, err
	}
	return ctrl.Result{RequeueAfter: settledReleaseRequeue}, true, nil
}

// releaseEnded reports that revision is a release that ended before it served:
// one newer than the release that serves, if any does, which settled failed
// (revisionFailed), or which app has left for another because a cancel covers it
// or the Override policy replaced it.
func releaseEnded(app *appv1alpha1.App, revision string) bool {
	generation, ok := appv1alpha1.RevisionGeneration(revision)
	served, _ := appv1alpha1.RevisionGeneration(app.Status.ActiveRevision)
	if !ok || generation <= served {
		return false
	}
	canceled, _ := canceledReleaseGeneration(app)
	return revisionFailed(app, revision) ||
		revision != releaseRevision(app) && (generation <= canceled || overridesInFlight(app))
}

// lastStallDiagnosis keeps the previous reconcile's stall diagnosis until the
// terminal (w8/039). The startupProbe budget and progressDeadlineSeconds are
// both 900s, but the probe counts from container start, so kubelet routinely
// restarts a never-healthy container a few seconds before the deadline lands.
// The settle-time pod scan then sees a fresh container that has not had a
// probe period to fail and reports nothing, and the deploy closed with the
// generic deadline line although Ready had named the failing probe for
// fifteen minutes. Only a stall reason stamped for this generation counts.
func lastStallDiagnosis(app *appv1alpha1.App) (string, string) {
	c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if c == nil || c.Status != metav1.ConditionFalse || c.ObservedGeneration != app.Generation {
		return "", ""
	}
	switch c.Reason {
	case reasonHealthCheckFailing, crashLoopBackOff, imagePullBackOff, reasonInvalidImageName, createContainerConfigError,
		createContainerError, appv1alpha1.ReasonUnschedulable, appv1alpha1.ReasonContainerCreating, reasonRolloutBlockedByQuota:
		return c.Reason, c.Message
	}
	return "", ""
}

// settleFailedRolloutMessage stamps a failed rollout's terminal status. Over a
// release that served it also puts the Deployment back on that release's pod
// template (w1/m172), so the phase it settles describes pods that can serve; with
// nothing to restore from it settles Failed rather than a Running no pod backs.
func (r *AppReconciler) settleFailedRolloutMessage(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, reason, msg string) (ctrl.Result, error) {
	// Read before a restore puts the Deployment back on the served release.
	r.recordRolloutExit(ctx, app, dep)
	// Over a served release the diagnosis outlives the Ready condition, which
	// now describes the serving release: ConditionRollout carries it to the
	// failed deploy row (w8/m44). Over nothing served, the same release-scoped
	// verdict stops the release (failedFirstRelease, w1/m179, w4/m351). Either
	// way it rides the status write below.
	if releaseHasServed(app) || stopsFirstRelease(app, dep) {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: reason,
			Message: msg, ObservedGeneration: releaseGeneration(app),
		})
	}
	if releaseHasServed(app) {
		if !failedRolloutOverServed(app) {
			r.settleFailureOverPriorRelease(ctx, app, failedRolloutSummary(msg))
			res, _ := owedReleaseRequeue(app)
			return res, nil
		}
		// The verdict is stored before the served template goes back. A restore
		// whose verdict write is lost leaves the Deployment on the served release
		// with nothing to hold it there: the next pass rolls the failed release
		// again on a fresh progress deadline, its new instance runs beside the
		// served one, and the deploy closes only at bex-api's 18-minute gate
		// (w8/352). Unwritten, the Deployment keeps its deadline verdict and the
		// next pass settles again.
		if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
			return ctrl.Result{}, err
		}
		restored, wait, err := r.restoreServedTemplate(ctx, app, dep, ptr.Deref(dep.Spec.Replicas, 1))
		if err != nil {
			return ctrl.Result{}, err
		}
		if wait > 0 {
			// The volume is not held on its node yet. The stored verdict plans the
			// failed-rollout hold (actHoldVerdict), which writes the served
			// template once it is and settles the phase.
			return ctrl.Result{RequeueAfter: wait}, nil
		}
		if restored {
			if err := r.restoreServedRouting(ctx, app); err != nil {
				return ctrl.Result{}, err
			}
			parked := dep.Spec.Replicas != nil && *dep.Spec.Replicas == 0
			if !parked {
				setRunningReplicas(app, dep.Status.ReadyReplicas)
			}
			r.settlePriorRelease(ctx, app, failedRolloutSummary(msg), parked)
			// Come back for the failed-rollout hold (actHoldVerdict) to converge the
			// served release's
			// routing and its idle requeue.
			return ctrl.Result{RequeueAfter: wakeReadyPoll}, nil
		}
	}
	app.Status.Phase = appv1alpha1.PhaseFailed
	setRunningReplicas(app, 0)
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: msg, ObservedGeneration: app.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
		return ctrl.Result{}, err
	}
	if failedFirstRelease(app) {
		// The stop is the next pass's (releasePlan.stopped), which reads the
		// stored verdict: in this one, a pass on an App cached before the
		// verdict would start the release again. Status wakes no reconcile, so
		// without this the next event was the kubelet starting the failed
		// command once more (w3-routine/365).
		return ctrl.Result{RequeueAfter: settledReleaseRequeue}, nil
	}
	// A release that failed frees the slot as one that serves does.
	res, _ := owedReleaseRequeue(app)
	return res, nil
}

// recordRolloutExit records how the app container last ended in a pod of the
// failing release (w8/m146): its exit code, and whether the kernel killed it
// for memory. A clean exit (status 0) is recorded too, as Render's earlyExit
// with no nonZeroExit (w8/383), but a non-zero exit or an OOM kill in any pod,
// the first by name, wins over it. A pod the kubelet evicted is recorded as its eviction, with
// the kubelet's message (w10/m780), never as its process's SIGKILL; it wins
// over a clean exit too. Nothing is recorded when no current-revision
// container exited; an earlier record for the same release (a deadline, or an
// exit seen while it rolled out) is kept.
func (r *AppReconciler) recordRolloutExit(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) {
	revision := dep.Spec.Template.Labels[labelRevision]
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 || revision == "" {
		return
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return
	}
	// The cache lists in no fixed order: pods that exited differently must not
	// change the record on every pass.
	slices.SortFunc(pods.Items, func(a, b corev1.Pod) int { return strings.Compare(a.Name, b.Name) })
	record := func(t *corev1.ContainerStateTerminated) {
		failure := rolloutFailureFor(app)
		exit := t.ExitCode
		failure.ExitCode, failure.OOMKilled = &exit, t.Reason == containerReasonOOMKilled
		failure.Evicted, failure.EvictionMessage = false, ""
	}
	var clean *corev1.ContainerStateTerminated
	var evicted *corev1.Pod
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.DeletionTimestamp != nil || pod.Labels[labelRevision] != revision {
			continue
		}
		if podEvicted(pod) {
			if evicted == nil {
				evicted = pod
			}
			continue
		}
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name != appContainerName {
				continue
			}
			t, _ := lastExit(cs)
			switch {
			case t == nil:
			case !exitedClean(t):
				record(t)
				return
			case clean == nil:
				clean = t
			}
		}
	}
	switch {
	case evicted != nil:
		failure := rolloutFailureFor(app)
		failure.Evicted, failure.EvictionMessage = true, evictionMessage(evicted)
		failure.ExitCode, failure.OOMKilled = nil, false
	case clean != nil:
		record(clean)
	}
}

// recordCrashingRollout records how the release dep rolls out last exited, in
// the status write whose Ready says it crash-loops (reason), and not only once
// its rollout settles as failed (w3-routine/289). A service with a disk is down
// from the first exit, because its rollout stops the old instance first, and
// bex-api records that outage before the settle, naming this exit. The served
// release's own exits are its instances' (recordInstanceExits).
func (r *AppReconciler) recordCrashingRollout(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, reason string) {
	if reason == crashLoopBackOff && carriesUnservedRelease(app, dep) {
		r.recordRolloutExit(ctx, app, dep)
	}
}

// exitedClean reports a container that ended with status 0 on its own, not
// killed for memory: Render's earlyExit (w8/383).
func exitedClean(t *corev1.ContainerStateTerminated) bool {
	return t.ExitCode == 0 && t.Reason != containerReasonOOMKilled
}

// rolloutFailureFor is the current release's RolloutFailure record, started
// fresh when the recorded one belongs to an earlier release.
func rolloutFailureFor(app *appv1alpha1.App) *appv1alpha1.RolloutFailureStatus {
	if f := app.Status.RolloutFailure; f != nil && f.Generation == releaseGeneration(app) {
		return f
	}
	app.Status.RolloutFailure = &appv1alpha1.RolloutFailureStatus{Generation: releaseGeneration(app)}
	return app.Status.RolloutFailure
}

// failedRolloutSummary names a failed rollout in the serving release's Ready
// message.
func failedRolloutSummary(msg string) string {
	return "the latest rollout failed: " + strings.TrimSuffix(msg, ".")
}

// permanentRolloutPullFailure only considers live pods of the desired revision.
// Old ReplicaSets and deleting pods cannot condemn a replacement rollout.
func (r *AppReconciler) permanentRolloutPullFailure(ctx context.Context, dep *appsv1.Deployment, now time.Time) (string, string) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 || dep.Spec.Template.Labels[labelRevision] == "" {
		return "", ""
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return "", ""
	}
	for _, pod := range pods.Items {
		if pod.DeletionTimestamp != nil || pod.Labels[labelRevision] != dep.Spec.Template.Labels[labelRevision] {
			continue
		}
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name == appContainerName && predeploy.PermanentPullFailure(cs.State.Waiting, pod.CreationTimestamp.Time, now) {
				if cs.State.Waiting.Reason == reasonInvalidImageName {
					return reasonInvalidImageName, fmt.Sprintf("image reference is invalid: %s: %s", cs.Image, cs.State.Waiting.Message)
				}
				return imagePullBackOff, appv1alpha1.TerminalStallText(r.pullFailureMessage(ctx, &pod, cs))
			}
		}
	}
	return "", ""
}

// pullFailureMessage is the stall text of a container whose image pull is
// failing: a build's in product terms (platformPullFailure), an image the user
// supplied as the Render cause the kubelet's message names (w4/m669), as its
// metadata read words a refusal. A message that names no cause is one fixed
// sentence naming the image (predeploy.UnnamedPullFailure), and the kubelet's
// line goes to the log. The reason stays ImagePullBackOff, so bex-api records
// image_pull_failed.
func (r *AppReconciler) pullFailureMessage(ctx context.Context, pod *corev1.Pod, cs corev1.ContainerStatus) string {
	kubelet := cs.State.Waiting.Message
	if msg, own := r.platformPullFailure(cs.Image, kubelet); own {
		return msg
	}
	if msg, ok := predeploy.UserPullFailure(cs.Image, kubelet, predeploy.PodCredential(ctx, r.Client, pod.Namespace, pod.Labels[labelApp], pod.Spec.ImagePullSecrets)); ok {
		return msg
	}
	r.notePullError(ctx, pod, cs.Image, kubelet)
	return predeploy.UnnamedPullFailure(cs.Image)
}

// pullErrorLogInterval is how often an App's pull error that names no cause is
// logged again for the same image.
const pullErrorLogInterval = 10 * time.Minute

// pullErrorLog is the last pull error logged for an App.
type pullErrorLog struct {
	image string
	at    time.Time
}

// notePullError logs the kubelet's line for a pull error that names no cause,
// once per App, image and pullErrorLogInterval: a rollout's stuck pods share
// the image, and each pass may meet another of them.
func (r *AppReconciler) notePullError(ctx context.Context, pod *corev1.Pod, image, kubelet string) {
	app := pod.Labels[labelApp]
	key, now := pod.Namespace+"/"+app, time.Now()
	if v, ok := r.pullErrorLogged.Load(key); ok {
		if last := v.(pullErrorLog); last.image == image && now.Sub(last.at) < pullErrorLogInterval {
			return
		}
	}
	r.pullErrorLogged.Store(key, pullErrorLog{image: image, at: now})
	logf.FromContext(ctx).Info("an image pull failed with an error that names no cause", "app", app, "pod", pod.Name, "image", image, "kubelet", kubelet)
}

// crashSettleRestarts is the restart floor before a startup crash is final:
// after two restarts the kubelet waits out a 20 s back-off, its own
// CrashLoopBackOff verdict (w4/454).
//
// The exit that begins that back-off settles the rollout. The kubelet names the
// back-off in the pod's status a second later, or, for a command that exits at
// once, only as it starts the command again: a settle that waited for the name
// came with one start too many (w3-routine/365).
const crashSettleRestarts = 2

// permanentRolloutCrash settles a rollout whose start command exits during
// startup, as Render fails a deploy whose process "exited or crashed during
// startup", instead of holding update_in_progress for the whole progress
// deadline. Only current-revision, non-deleting pods count, and every such
// pod's app container must have exited past a restart floor, with no run since,
// and must never have been Ready: a process that served and later died is a
// runtime failure that keeps the deadline path, as does a running pod whose
// health check fails (ADR004's three-timer contract). Never-Ready is read
// from the pod's Ready condition, which the kubelet stamps False at first
// sync and moves only when the pod actually turned Ready.
// CreateContainerConfigError is not settled: a linked datastore's Secret can
// legitimately arrive later.
func (r *AppReconciler) permanentRolloutCrash(ctx context.Context, dep *appsv1.Deployment, port int) (string, string) {
	revision := dep.Spec.Template.Labels[labelRevision]
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 || revision == "" {
		return "", ""
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return "", ""
	}
	// A non-zero exit or an OOM kill in any pod words the reason over a clean
	// exit, as recordRolloutExit records it (w8/383).
	msg, clean := "", false
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.DeletionTimestamp != nil || pod.Labels[labelRevision] != revision {
			continue
		}
		crashed := false
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name != appContainerName {
				continue
			}
			exited := cs.State.Terminated != nil || cs.State.Waiting != nil && cs.State.Waiting.Reason == crashLoopBackOff
			crashed = exited && cs.RestartCount >= crashSettleRestarts && !podEverReady(pod)
			if crashed && (msg == "" || clean) {
				t, _ := lastExit(cs)
				msg, clean = crashLoopMessage(pod, cs, port), t != nil && exitedClean(t)
			}
		}
		if !crashed {
			return "", ""
		}
	}
	if msg == "" {
		return "", ""
	}
	// The settle stops the release's instance (stopsFirstRelease), or puts the
	// Deployment back on the served one: the reason says it has stopped.
	return crashLoopBackOff, appv1alpha1.TerminalStallText(msg)
}

// podEverReady reports whether the pod may ever have been Ready: its Ready
// condition is True, or it flipped to False well after scheduling. A pod that
// never started keeps the condition's first-sync stamp, within seconds of
// being scheduled.
func podEverReady(pod *corev1.Pod) bool {
	var scheduled, ready *corev1.PodCondition
	for i := range pod.Status.Conditions {
		switch c := &pod.Status.Conditions[i]; c.Type {
		case corev1.PodScheduled:
			scheduled = c
		case corev1.PodReady:
			ready = c
		}
	}
	if ready == nil || ready.Status == corev1.ConditionTrue {
		return ready != nil
	}
	if scheduled == nil {
		return false
	}
	return ready.LastTransitionTime.Sub(scheduled.LastTransitionTime.Time) > neverReadyFirstSyncSlack
}

// neverReadyFirstSyncSlack bounds how long after scheduling the kubelet's
// first status sync may stamp Ready=False.
const neverReadyFirstSyncSlack = 30 * time.Second

// deploymentRolloutReady follows the Deployment controller's rollout-complete
// shape. ReadyReplicas alone is insufficient: during a failed rolling update,
// the old ReplicaSet can keep the desired number ready while every pod in the
// new revision is stuck in ErrImagePull.
func deploymentRolloutReady(dep *appsv1.Deployment, replicas int32) bool {
	return dep.Status.ObservedGeneration >= dep.Generation &&
		dep.Status.UpdatedReplicas == replicas &&
		dep.Status.Replicas == replicas &&
		dep.Status.AvailableReplicas >= replicas
}

// deploymentPodsReady is currentRevisionPodsReady over the Deployment's own
// selector and revision label (see that helper for the inconclusive-true
// semantics it shares with keyValuePodsReady).
func (r *AppReconciler) deploymentPodsReady(ctx context.Context, dep *appsv1.Deployment, replicas int32) bool {
	if replicas == 0 || dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return true
	}
	return currentRevisionPodsReady(ctx, r.Client, dep.Namespace, dep.Spec.Selector.MatchLabels,
		labelRevision, dep.Spec.Template.Labels[labelRevision], replicas)
}

// currentRevisionFullyReady reports that a LIVE pod listing shows the full
// desired complement of current-revision, non-terminating pods PodReady. It is
// the truthful counterpart to deploymentRolloutReady's status-based view: when
// this holds while the Deployment status has not converged (stale bookkeeping
// as kube-controller-manager catches up or reaps the old ReplicaSet), the
// service is serving, so Ready=False must carry RolloutSettling rather than
// RolloutProgressing — observed-state consumers exclude RolloutSettling from
// availability (w3/m78: a phantom server_failed page otherwise fires on every
// slow old-pod reap). Unlike deploymentPodsReady, a failed or empty listing is
// NOT inconclusive-true: no visible current pods means not fully ready.
func (r *AppReconciler) currentRevisionFullyReady(ctx context.Context, dep *appsv1.Deployment, replicas int32) bool {
	if replicas == 0 || dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return false
	}
	revision := dep.Spec.Template.Labels[labelRevision]
	if revision == "" {
		return false
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return false
	}
	var ready int32
	for i := range pods.Items {
		pod := &pods.Items[i]
		if !pod.DeletionTimestamp.IsZero() || pod.Labels[labelRevision] != revision {
			continue
		}
		if podReady(pod) {
			ready++
		}
	}
	return ready >= replicas
}

// An App's inbound-IP layers are one Traefik HTTP Middleware each: its own
// ipAllowList ("<app>-ip-allow"), the environment-projected
// environmentIPAllowList ("<app>-ip-allow-env", w4/m28) and the
// workspace-projected workspaceIPAllowList ("<app>-ip-allow-ws", w9/m388). No
// suffix of an App's Middlewares ends in another one, so no two Apps share a
// Middleware, whatever they are called. A dot, which keeps an App's Ingresses
// apart, cannot do that here: Traefik writes one as a hyphen in the
// Middleware's ID.
const (
	ipAllowMiddlewareSuffix    = "-ip-allow"
	envIPAllowMiddlewareSuffix = "-ip-allow-env"
	wsIPAllowMiddlewareSuffix  = "-ip-allow-ws"

	// The projected layers' suffixes until 2027-01-02, which end in
	// ipAllowMiddlewareSuffix (ensureIPAllowListMiddlewares moves them).
	priorEnvIPAllowMiddlewareSuffix = "-env-ip-allow"
	priorWsIPAllowMiddlewareSuffix  = "-ws-ip-allow"
)

// middlewareReadGrace is how long Traefik may take to read a change to a
// Middleware or an Ingress, generously. It reads the two on their own
// schedules, each within two seconds, and answers 404 on a route that names a
// Middleware it does not have (w34-routine/657).
const middlewareReadGrace = 10 * time.Second

// firstRuleReadGrace is middlewareReadGrace for the Middleware of an inbound-IP
// layer a live route does not have yet. The layer is not in force meanwhile, and
// Render's rules "take effect within a few seconds"
// (render.com/docs/inbound-ip-rules), so it is as short as Traefik's two seconds
// and a creationTimestamp of whole seconds allow.
const firstRuleReadGrace = 5 * time.Second

// ipAllowLayer is one inbound-IP layer: its Middleware's suffix, the suffix it
// had until 2027-01-02 ("" when it is the same), and the sources it lets in.
type ipAllowLayer struct {
	suffix, priorSuffix string
	cidrs               []string
}

// ipAllowLayers are app's inbound-IP layers in router order.
func ipAllowLayers(app *appv1alpha1.App) []ipAllowLayer {
	return []ipAllowLayer{
		{ipAllowMiddlewareSuffix, "", app.Spec.EffectiveIPAllowListCIDRs()},
		{envIPAllowMiddlewareSuffix, priorEnvIPAllowMiddlewareSuffix, app.Spec.EnvironmentIPAllowList},
		{wsIPAllowMiddlewareSuffix, priorWsIPAllowMiddlewareSuffix, app.Spec.WorkspaceIPAllowList},
	}
}

func ipAllowListMiddlewareNames(appName string, middlewareNames []string) []string {
	var out []string
	for _, name := range middlewareNames {
		switch name {
		case appName + ipAllowMiddlewareSuffix, appName + envIPAllowMiddlewareSuffix, appName + wsIPAllowMiddlewareSuffix,
			appName + priorEnvIPAllowMiddlewareSuffix, appName + priorWsIPAllowMiddlewareSuffix:
			out = append(out, name)
		}
	}
	return out
}

// ensureIPAllowListMiddlewares upserts every active inbound-IP layer Middleware
// and returns the active names (in router order) alongside any inactive layer
// names to delete only after the App's Ingresses drop references to them.
// Traefik ANDs chained Middlewares, so a source must pass every active layer
// (Render's every-applicable-rule intersection).
//
// Only a publicly routable type (web_service, static_site) has an Ingress to
// guard: for any other type every layer's Middleware is stale, so a private
// service, worker or cron job carrying a projected layer owns none.
//
// A layer that is new to a live route to svc, where this pass routes app, is
// active only once Traefik has had time to read its Middleware (routesWithout).
// Until then every source still gets the service's answer, as it did before: a
// route that named the Middleware at once could answer 404.
//
// A layer whose Middleware has its prior name moves to the new one with its
// rules in force and its routes up throughout: the routes keep the prior
// Middleware until Traefik has had time to read the new one, and only then name
// it. deleteOwnedMiddlewares deletes the prior one.
func (r *AppReconciler) ensureIPAllowListMiddlewares(ctx context.Context, app *appv1alpha1.App, svc string) (active, stale []string, err error) {
	routable := app.Spec.PubliclyRoutable()
	for _, layer := range ipAllowLayers(app) {
		prior := ""
		if layer.priorSuffix != "" {
			if has, err := r.hasMiddleware(ctx, app, app.Name+layer.priorSuffix); err != nil {
				return nil, nil, err
			} else if has {
				prior = app.Name + layer.priorSuffix
			}
		}
		mw := &unstructured.Unstructured{}
		mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		mw.SetName(app.Name + layer.suffix)
		mw.SetNamespace(app.Namespace)
		if !routable || len(layer.cidrs) == 0 {
			stale = append(stale, mw.GetName())
			if prior != "" {
				stale = append(stale, prior)
			}
			continue
		}
		spec := cidrMiddlewareSpec(layer.cidrs)
		if err := upsertOwnedObject(ctx, r.Client, r.Scheme, app, mw, spec); err != nil {
			return nil, nil, err
		}
		r.unnamedMiddlewares.Delete(client.ObjectKeyFromObject(mw))
		age := time.Since(mw.GetCreationTimestamp().Time)
		if prior == "" {
			if wait := cmp.Or(r.middlewareGrace, firstRuleReadGrace) - age; wait > 0 {
				if open, err := r.routesWithout(ctx, app, svc, mw.GetName()); err != nil {
					return nil, nil, err
				} else if open {
					r.wakeAppAfter(app, wait)
					continue
				}
			}
			active = append(active, mw.GetName())
			continue
		}
		if wait := middlewareReadGrace - age; wait > 0 {
			if err := upsertOwned(ctx, r.Client, r.Scheme, app, traefikHTTPMiddlewareGVK, prior, spec); err != nil {
				return nil, nil, err
			}
			active = append(active, prior)
			r.unnamedMiddlewares.Delete(client.ObjectKey{Namespace: app.Namespace, Name: prior})
			r.wakeAppAfter(app, wait)
			continue
		}
		active = append(active, mw.GetName())
		stale = append(stale, prior)
	}
	return active, stale, nil
}

// hasMiddleware reports whether app has a Middleware called name of its own.
func (r *AppReconciler) hasMiddleware(ctx context.Context, app *appv1alpha1.App, name string) (bool, error) {
	mw := &unstructured.Unstructured{}
	mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, mw); err != nil {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return false, nil
		}
		return false, err
	}
	return !anothersChild(mw, app), nil
}

// appIngresses are the Ingresses app has.
func (r *AppReconciler) appIngresses(ctx context.Context, app *appv1alpha1.App) ([]*networkingv1.Ingress, error) {
	var out []*networkingv1.Ingress
	for _, name := range append([]string{app.Name}, appv1alpha1.ChildIngressNames(app.Name)...) {
		ing := &networkingv1.Ingress{}
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, ing); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, ing)
	}
	return out, nil
}

// routesWithout reports whether app is live at svc on a route that does not
// name middleware. No route yet, or one that leads elsewhere, is not that: what
// answers there is not the service, or judges the rules itself (the activator's
// admitsSource), so the service is never reached there without its rules.
func (r *AppReconciler) routesWithout(ctx context.Context, app *appv1alpha1.App, svc, middleware string) (bool, error) {
	ingresses, err := r.appIngresses(ctx, app)
	if err != nil {
		return false, err
	}
	live := false
	for _, ing := range ingresses {
		if slices.Contains(chainedMiddlewares(ing), middleware) {
			return false, nil
		}
		live = live || ingressRoutesTo(ing, svc)
	}
	return live, nil
}

// namesIPRules brings app's inbound-IP Middlewares up to date and reports
// whether each of its Ingresses names the ones a route to svc now has.
func (r *AppReconciler) namesIPRules(ctx context.Context, app *appv1alpha1.App, svc string) (bool, error) {
	active, _, err := r.ensureIPAllowListMiddlewares(ctx, app, svc)
	if err != nil {
		return false, err
	}
	ingresses, err := r.appIngresses(ctx, app)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(ingresses, func(ing *networkingv1.Ingress) bool {
		return !slices.Equal(ipAllowListMiddlewareNames(app.Name, chainedMiddlewares(ing)), active)
	}), nil
}

// deleteOwnedMiddlewares deletes app's Middlewares called names, which none of
// its Ingresses names any more, once Traefik has had time to read that: a route
// it still has with one of them would answer 404 without it.
func (r *AppReconciler) deleteOwnedMiddlewares(ctx context.Context, app *appv1alpha1.App, names []string) error {
	for _, name := range names {
		key := client.ObjectKey{Namespace: app.Namespace, Name: name}
		has, err := r.hasMiddleware(ctx, app, name)
		if err != nil {
			return err
		}
		if has {
			since, _ := r.unnamedMiddlewares.LoadOrStore(key, time.Now())
			if wait := cmp.Or(r.middlewareGrace, middlewareReadGrace) - time.Since(since.(time.Time)); wait > 0 {
				r.wakeAppAfter(app, wait)
				continue
			}
			if err := deleteOwned(ctx, r.Client, app, traefikHTTPMiddlewareGVK, name); err != nil {
				return err
			}
		}
		r.unnamedMiddlewares.Delete(key)
	}
	return nil
}

// appIDOrName is the Render-shaped service id stamped on the App CR, falling
// back to the CR name for legacy/hand-applied Apps that carry no id label.
func appIDOrName(app *appv1alpha1.App) string {
	return cmp.Or(app.Labels[labelAppID], app.Name)
}

func (r *AppReconciler) reconcileWebsocketMeterMiddleware(ctx context.Context, app *appv1alpha1.App, enabled bool) (string, error) {
	return r.reconcileOwnedMiddleware(ctx, app, app.Name+"-ws-egress", websocketMeterSpec(app), enabled)
}

// websocketMeterSpec is the WebSocket egress plugin's per-App instance.
func websocketMeterSpec(app *appv1alpha1.App) map[string]any {
	return map[string]any{traefikPluginKey: map[string]any{
		"bexWebsocketEgress": map[string]any{"appId": appIDOrName(app), "metricsAddr": ":9101"},
	}}
}

// reconcileOwnedMiddleware converges one App-owned Traefik Middleware: spec
// when enabled, absent otherwise. It returns the name to chain, or "".
func (r *AppReconciler) reconcileOwnedMiddleware(ctx context.Context, app *appv1alpha1.App, name string, spec map[string]any, enabled bool) (string, error) {
	if !enabled {
		return "", deleteOwned(ctx, r.Client, app, traefikHTTPMiddlewareGVK, name)
	}
	if err := upsertOwned(ctx, r.Client, r.Scheme, app, traefikHTTPMiddlewareGVK, name, spec); err != nil {
		return "", err
	}
	return name, nil
}

// clientIPHeadersPluginKey is the Traefik plugin key for bex's edge plugin
// (deploy/gitops/charts/traefik-plugins/clientipheaders), and
// pluginHTTPSRedirect the config key that makes an instance a redirect.
const (
	clientIPHeadersPluginKey = "bexClientIPHeaders"
	pluginHTTPSRedirect      = "httpsRedirect"
)

// originServerSpec is the edge plugin's per-web-service instance (w8/321): it
// moves the app's Server response header to X-Render-Origin-Server, and names
// "Render" there when the app sent none, as Render's edge does. Static sites
// and platform hosts never carry it. The plugin runs interpreted, and Yaegi
// hides Flush from the compiled proxy behind it, so the plugin flushes
// streams itself (deploy/gitops/charts/traefik-plugins/clientipheaders).
// Keep the empty-backend fallback on across Service ↔ activator changes.
// Traefik can observe the Middleware before the Ingress, while the direct
// Service is empty. Actual activator responses have an upstream byte and
// pass through, including the 503 loading page.
// edgeCache says that the route leads to the service's edge cache, whose pages
// have hints as the service's own do, where a maintenance page, the route with
// neither, has none (w8-routine/m1006). A plugin from before it ignores it.
func originServerSpec(noDeploy, edgeCache bool) map[string]any {
	return map[string]any{traefikPluginKey: map[string]any{
		clientIPHeadersPluginKey: map[string]any{"originServer": true, "noDeploy": noDeploy, "edgeCache": edgeCache},
	}}
}

// reconcileIngress applies one networking.k8s.io Ingress fronting the App's
// hosts, each with a rule + cert-manager TLS certificate, routed to backend
// svc:port. With no hosts it removes any Ingress previously created (exposure
// turned off). The backend is parameterized so a web/private service points at
// its own Service, an auto-hibernating app at the activator, and a static_site
// at the shared static-server — all through the same emitted Ingress shape, so
// the ingress controller (traefik today) stays swappable. middlewareNames,
// when non-empty, wire Traefik HTTP Middlewares (the ipAllowList layers and
// WebSocket egress meter) via
// the router.middlewares Ingress annotation — comma-joined, which Traefik
// applies as an AND chain. The HTTPS redirect (httpsRedirectSpec) leads the
// chain.
func (r *AppReconciler) reconcileIngress(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32, middlewareNames []string) error {
	// The redirect Ingress runs the inbound IP allowlist middlewares ahead of
	// its own redirect (hostRedirectsSpec), so disallowed IPs get 403 before
	// any redirect runs; the serving Ingresses' httpsRedirect, which leads
	// their chain, would leak 301s to blocked IPs on :80 there.
	redirectSources, err := r.reconcileHostRedirects(ctx, app, hosts, svc, port, ipAllowListMiddlewareNames(app.Name, middlewareNames))
	if err != nil {
		return err
	}
	hasServedHost := len(hosts) > len(redirectSources)
	httpsRedirect := hasServedHost && r.HTTPSRedirect
	if httpsRedirect {
		if err := upsertOwned(ctx, r.Client, r.Scheme, app, traefikHTTPMiddlewareGVK, httpsRedirectName(app), httpsRedirectSpecFor(app)); err != nil {
			return err
		}
		middlewareNames = append([]string{httpsRedirectName(app)}, middlewareNames...)
	}
	if err := r.applyAppIngress(ctx, app, hosts, svc, port, middlewareNames, redirectSources); err != nil {
		return err
	}
	if !httpsRedirect {
		// Only once the Ingress no longer names it: Traefik disables a router
		// whose middleware is missing.
		return deleteOwned(ctx, r.Client, app, traefikHTTPMiddlewareGVK, httpsRedirectName(app))
	}
	return nil
}

// applyAppIngress writes the App's serving Ingress for its concrete hosts and
// its wildcard Ingress for its wildcard custom domains (w4/m326), deleting
// either when it has no host.
func (r *AppReconciler) applyAppIngress(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32, middlewareNames []string, redirectSources map[string]bool) error {
	refs := make([]string, len(middlewareNames))
	for i, name := range middlewareNames {
		refs[i] = traefikMiddlewareRef(app.Namespace, name)
	}
	served := func(wildcard bool) bool {
		return slices.ContainsFunc(hosts, func(h string) bool { return appv1alpha1.IsWildcardHost(h) == wildcard && !redirectSources[h] })
	}
	if err := r.applyServingIngress(ctx, app, app.Name, hosts, svc, port, refs, redirectSources, served(false), false); err != nil {
		return err
	}
	return r.applyServingIngress(ctx, app, wildcardIngressName(app.Name), hosts, svc, port, refs, redirectSources, served(true), true)
}

// applyServingIngress writes the Ingress named name routing hosts' concrete
// hosts, or their wildcards, to svc, or deletes it when none is served. A
// wildcard's Ingress takes the lowest router priority, so a concrete host
// under it, Traefik's longer-ruled match otherwise, keeps its own route, and
// its certificate comes from the DNS-01 issuer, since HTTP-01 cannot issue a
// wildcard.
func (r *AppReconciler) applyServingIngress(ctx context.Context, app *appv1alpha1.App, name string, hosts []string, svc string, port int32, refs []string, redirectSources map[string]bool, serve, wildcard bool) error {
	ing := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}}
	if !serve {
		return r.deleteStaleChildren(ctx, app, ing)
	}
	return r.writeAppIngress(ctx, app, ing, func() error {
		r.applyIngressRouting(ing, refs)
		if wildcard {
			ing.Annotations[traefikRouterPriorityAnnotation] = wildcardRouterPriority
			if r.WildcardClusterIssuer != "" {
				ing.Annotations[certManagerClusterIssuerAnnotation] = r.WildcardClusterIssuer
			} else {
				delete(ing.Annotations, certManagerClusterIssuerAnnotation)
			}
		}
		for i, host := range hosts {
			if redirectSources[host] || appv1alpha1.IsWildcardHost(host) != wildcard {
				continue
			}
			r.appendIngressHostRoute(ing, app.Name, host, i, svc, port)
		}
		if err := r.settleIngressTLS(ctx, ing); err != nil {
			return err
		}
		return controllerutil.SetControllerReference(app, ing, r.Scheme)
	})
}

// traefikRouterPriorityAnnotation sets the priority of every router an
// Ingress mints. wildcardRouterPriority is the lowest: Traefik otherwise ranks
// a router by its rule's length, and a wildcard's HostRegexp outranks the
// Host rule of a concrete name under it.
const (
	traefikRouterPriorityAnnotation = "traefik.ingress.kubernetes.io/router.priority"
	wildcardRouterPriority          = "1"
)

// wildcardIngressName is the Ingress serving an App's wildcard custom
// domains. Its dot keeps it from ever naming another App's serving Ingress:
// an App's name has none, an Ingress's may.
func wildcardIngressName(appName string) string {
	return appv1alpha1.ChildIngressName(appName, appv1alpha1.WildcardIngressSuffix)
}

// httpsRedirectSpec is the HTTP-to-HTTPS redirect every tenant host's Ingress
// leads its middleware chain with (BEX_HTTPS_REDIRECT, w8/m118): Render
// redirects every HTTP request to HTTPS, with 301 for GET and HEAD and 307
// for every other method (w8/357). Traefik's redirectScheme answers those
// with 308, so the edge plugin's redirect instance sends them
// (deploy/gitops/charts/traefik-plugins/clientipheaders). Traefik mints a
// plain-HTTP router and a TLS sibling from each Ingress rule and applies the
// chain to both; a request already on https passes through. The `web`
// entrypoint deliberately has no global redirect, so cert-manager's HTTP-01
// solver — its own Ingress, without the App's middlewares — still answers on
// :80.
//
// Its redirects carry Render's cf-cache-status, DYNAMIC, and no rndr-id
// (w4/m703).
var httpsRedirectSpec = map[string]any{traefikPluginKey: map[string]any{
	clientIPHeadersPluginKey: map[string]any{pluginHTTPSRedirect: true},
}}

// suspendedWebRedirectSpec is a suspended web service's redirect (owner or
// platform, w4/755, w9/147): Render omits rndr-id on every suspended web
// service's 503. A plugin from before dropRndrID reads it as httpsRedirectSpec,
// so the plugin and the operator roll out in either order.
var suspendedWebRedirectSpec = map[string]any{traefikPluginKey: map[string]any{
	clientIPHeadersPluginKey: map[string]any{pluginHTTPSRedirect: true, "dropRndrID": true},
}}

// staticSiteRedirectSpec is a running static site's redirect (w4/m703): its
// 301 reads the cf-cache-status Render's CDN reports for it, BYPASS every
// time (w8-routine/539), and varies by encoding. A plugin from before the
// staticSite redirect reads it as httpsRedirectSpec, so the plugin and the
// operator roll out in either order.
var staticSiteRedirectSpec = map[string]any{traefikPluginKey: map[string]any{
	clientIPHeadersPluginKey: map[string]any{pluginHTTPSRedirect: true, "staticSite": true},
}}

// suspendedStaticSiteRedirectSpec is a suspended static site's redirect
// (w4/755): it keeps the static-site 301 cache semantics and drops Rndr-Id on
// passed-through HTTPS answers, as Render's suspended static sites carry none.
var suspendedStaticSiteRedirectSpec = map[string]any{traefikPluginKey: map[string]any{
	clientIPHeadersPluginKey: map[string]any{pluginHTTPSRedirect: true, "staticSite": true, "dropRndrID": true},
}}

// dropsRndrID reports whether app's public HTTPS answers serve a suspended
// response (owner or platform, not overridden by maintenance mode), which
// omits Rndr-Id and (for web services) <app>-origin-server (w4/755, w9/147)
// and <app>-compress (w8-routine/542).
func dropsRndrID(app *appv1alpha1.App) bool {
	return app.Spec.Suspended && !maintenanceEnabled(app)
}

// httpsRedirectSpecFor is app's redirect, naming app's workspace: the
// redirect holds an HTTPS request's body until it is whole, as Render's
// edge does, and the body takes that workspace's share of the edge pod's
// room, so one workspace's uploads cannot fill it for the others
// (w37/m1148, the plugin's hold.go). The memory its answers' codecs hold
// takes the same workspace's share of theirs (deploy/traefik/
// traefik-patches/0013). A plugin from before the field ignores it, so the
// two roll out in either order.
func httpsRedirectSpecFor(app *appv1alpha1.App) map[string]any {
	static := app.Spec.Type == appv1alpha1.TypeStaticSite
	drop := dropsRndrID(app)
	spec := httpsRedirectSpec
	switch {
	case static && drop:
		spec = suspendedStaticSiteRedirectSpec
	case static:
		spec = staticSiteRedirectSpec
	case drop:
		spec = suspendedWebRedirectSpec
	}
	return inWorkspace(spec, app.Namespace)
}

// inWorkspace is a redirect spec with the workspace its held bodies and its
// answers' codecs count against.
func inWorkspace(spec map[string]any, workspace string) map[string]any {
	config := maps.Clone(spec[traefikPluginKey].(map[string]any)[clientIPHeadersPluginKey].(map[string]any))
	config["workspace"] = workspace
	return map[string]any{traefikPluginKey: map[string]any{clientIPHeadersPluginKey: config}}
}

func httpsRedirectName(app *appv1alpha1.App) string { return app.Name + "-https" }

// effectiveHostRedirects returns every well-formed source->target entry whose
// source exists in the effective host set. A redirecting sibling stays on the
// redirect Ingress even while its canonical target is not yet in hosts (for
// example, while the target is still pending DNS verification), so it never
// falls back to serving the app directly.
func effectiveHostRedirects(app *appv1alpha1.App, hosts []string) map[string]string {
	present := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		present[host] = true
	}
	out := map[string]string{}
	for source, target := range app.Spec.HostRedirects {
		if source != "" && target != "" && source != target && present[source] {
			out[source] = target
		}
	}
	return out
}

// hostRedirectsSpec is the edge plugin's redirect for the redirecting half
// of every www/apex pair on an App (w4/m966), keyed by redirecting host: plain
// HTTP goes to HTTPS on the same host first, then HTTPS to the canonical
// host, with Render's codes, body and edge headers
// (docs/render-artifacts/custom-domain-pairing.md), where Traefik's
// redirectRegex answers HEAD and every other method with 308. It stands
// alone: every edge pod has run a plugin with redirectHosts since production
// pin e1dcd4c3be0e (w4/846), and one from before it would read this as
// httpsRedirectSpec and pass HTTPS on to the app.
func hostRedirectsSpec(redirects map[string]string, staticSite bool) map[string]any {
	hosts := make(map[string]any, len(redirects))
	for source, target := range redirects {
		hosts[source] = target
	}
	config := map[string]any{pluginHTTPSRedirect: true, "redirectHosts": hosts}
	if staticSite {
		config["staticSite"] = true
	}
	return map[string]any{traefikPluginKey: map[string]any{clientIPHeadersPluginKey: config}}
}

// redirectRegexHTTPMiddlewareSpec builds the Traefik RedirectRegex for the
// redirecting half where BEX_HTTPS_REDIRECT is off, on a cluster that may not
// load the edge plugin: a permanent redirect to the HTTPS canonical target,
// case-insensitive host matching with optional explicit port and
// bare-host/root paths, and the complete path/query suffix preserved by the
// single capture group. It sends plain HTTP to the canonical host in one hop
// and answers HEAD and every other method with 308, where hostRedirectsSpec
// answers as Render does.
func redirectRegexHTTPMiddlewareSpec(source, target string) map[string]any {
	return map[string]any{"redirectRegex": map[string]any{
		"regex":       `(?i)^https?://` + regexp.QuoteMeta(source) + `(?::\d+)?(?:/(.*))?$`,
		"replacement": `https://` + target + `/${1}`,
		"permanent":   true,
	}}
}

func hostRedirectResourceName(appName, source string) string {
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(source)))[:10]
	suffix := "-redirect-" + sum
	if len(appName)+len(suffix) <= 63 {
		return appName + suffix
	}
	return strings.TrimRight(appName[:63-len(suffix)], "-") + suffix
}

// hostRedirectsMiddlewareName is the edge plugin's redirect Middleware. No
// other Middleware's name ends so, and it has no dot: Traefik writes one as a
// hyphen in the Middleware's ID, which traefikMiddlewareRef would then miss.
func hostRedirectsMiddlewareName(appName string) string {
	return appv1alpha1.ChildIngressName(appName, "-host-redirects")
}

func hostRedirectIngressName(appName string) string {
	return appv1alpha1.ChildIngressName(appName, appv1alpha1.HostRedirectsIngressSuffix)
}

// reconcileHostRedirects projects every valid auto-paired sibling onto one
// dedicated Ingress. A dedicated Ingress is necessary because middleware
// annotations apply to every rule in an Ingress: the canonical hosts must
// stay on the plain serving router. Its chain is any active inbound IP
// allowlist middlewares, so disallowed IPs receive 403 Forbidden before any
// redirect runs, then the edge plugin's redirect for every sibling
// (hostRedirectsSpec), or a per-host RedirectRegex where BEX_HTTPS_REDIRECT
// is off. Each redirecting host retains its original per-host TLS secret.
func (r *AppReconciler) reconcileHostRedirects(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32, ipAllowNames []string) (map[string]bool, error) {
	redirects := effectiveHostRedirects(app, hosts)
	desiredMiddleware := make(map[string]bool, len(redirects)+1)
	middlewareNames := make([]string, 0, len(ipAllowNames)+len(redirects)+1)
	for _, name := range ipAllowNames {
		middlewareNames = append(middlewareNames, traefikMiddlewareRef(app.Namespace, name))
	}
	sources := make([]string, 0, len(redirects))
	for source := range redirects {
		sources = append(sources, source)
	}
	sort.Strings(sources)

	upsert := func(name string, spec map[string]any) error {
		desiredMiddleware[name] = true
		middlewareNames = append(middlewareNames, traefikMiddlewareRef(app.Namespace, name))
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		o.SetName(name)
		o.SetNamespace(app.Namespace)
		_, err := controllerutil.CreateOrUpdate(ctx, r.Client, o, func() error {
			if err := projectUnstructuredSpec(o, spec); err != nil {
				return err
			}
			labels := o.GetLabels()
			if labels == nil {
				labels = map[string]string{}
			}
			labels[labelHostRedirectOwner] = app.Name
			o.SetLabels(labels)
			return controllerutil.SetControllerReference(app, o, r.Scheme)
		})
		return lostCreateRace(err)
	}
	switch {
	case !r.HTTPSRedirect:
		for _, source := range sources {
			if err := upsert(hostRedirectResourceName(app.Name, source), redirectRegexHTTPMiddlewareSpec(source, redirects[source])); err != nil {
				return nil, err
			}
		}
	case len(redirects) > 0:
		if err := upsert(hostRedirectsMiddlewareName(app.Name), hostRedirectsSpec(redirects, app.Spec.Type == appv1alpha1.TypeStaticSite)); err != nil {
			return nil, err
		}
	}

	ing := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: hostRedirectIngressName(app.Name), Namespace: app.Namespace}}
	prior := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.ChildIngressName(app.Name, appv1alpha1.PriorHostRedirectsIngressSuffix), Namespace: app.Namespace,
	}}
	stale := []client.Object{prior}
	if len(redirects) == 0 {
		stale = append(stale, ing)
	} else {
		if err := r.writeAppIngress(ctx, app, ing, func() error {
			r.applyIngressRouting(ing, middlewareNames)
			ing.Labels = map[string]string{labelHostRedirectOwner: app.Name}
			for _, source := range sources {
				r.appendIngressHostRoute(ing, app.Name, source, slices.Index(hosts, source), svc, port)
			}
			if err := r.settleIngressTLS(ctx, ing); err != nil {
				return err
			}
			return controllerutil.SetControllerReference(app, ing, r.Scheme)
		}); err != nil {
			return nil, err
		}
		if err := r.adoptCertificates(ctx, ing, prior); err != nil {
			return nil, err
		}
	}
	// The prior Ingress goes only once ing routes its hosts and holds their
	// Certificates, so no host loses either.
	if err := r.deleteStaleChildren(ctx, app, stale...); err != nil {
		return nil, err
	}

	// Prune stale redirect middlewares only after the redirect Ingress no longer
	// names them: Traefik disables a router whose middleware is missing.
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: traefikHTTPMiddlewareGVK.Group, Version: traefikHTTPMiddlewareGVK.Version, Kind: "MiddlewareList"})
	// A NoMatchError means the Middleware CRD isn't installed, which leaves Items
	// empty — so the prune loop below is safe to run unconditionally.
	if err := r.List(ctx, list, client.InNamespace(app.Namespace), client.MatchingLabels{labelHostRedirectOwner: app.Name}); err != nil && !meta.IsNoMatchError(err) {
		return nil, err
	}
	for i := range list.Items {
		if desiredMiddleware[list.Items[i].GetName()] {
			continue
		}
		// The item came back from the List above, so it exists: delete it
		// directly rather than paying deleteOwned's existence check.
		if err := deleteTolerantly(ctx, r.Client, &list.Items[i]); err != nil {
			return nil, err
		}
	}

	redirectSources := make(map[string]bool, len(sources))
	for _, source := range sources {
		redirectSources[source] = true
	}
	return redirectSources, nil
}

// publishStaticRevision uploads one revision's output to the object store —
// either extracted from the built image, or (direct publish, w9/010) cloned from
// the repo when no build ran. It records its own failure (failPublish, r.fail,
// or retryPublish for one that ran no Job), so a non-nil error carries the reconcile result the caller must return; an
// in-flight publish returns RequeueAfter with a nil error, which the caller
// treats the same way (round-13 #6: the reconcile NEVER blocks on the Job —
// two slow tenant publishes must not occupy every App reconciler worker).
func (r *AppReconciler) publishStaticRevision(ctx context.Context, app *appv1alpha1.App, image, rev string) (ctrl.Result, error) {
	publishNamespace := r.buildNamespace(app.Namespace)
	const publishingMessage = "Publishing static output to object store"
	restore := staticRestoreSelection(app)
	direct := restore == nil && image == ""
	store := r.staticStoreOf(app)
	if store.WorkspaceKey && !canonicalWorkspace.MatchString(app.Labels[labelWorkspace]) {
		return r.failPublish(ctx, app, errors.New("a static site is published with its workspace's own key, and this service belongs to no workspace"))
	}
	if err := r.staticPublishKey(ctx, app, r.buildPlaneClient(), publishNamespace); errors.Is(err, errStaticKeyPending) {
		return r.holdPublish(ctx, app, direct, "Waiting for this workspace's storage credential for static sites")
	} else if err != nil {
		return r.retryPublish(ctx, app, fmt.Errorf("static publish %w", err))
	}
	opts := publish.Options{
		Image:        image,
		PublishPath:  app.Spec.PublishPath,
		AppID:        app.Name,
		AppUID:       string(app.UID),
		Revision:     rev,
		Store:        store,
		Namespace:    publishNamespace,
		Workspace:    app.Labels[labelWorkspace],
		AppNamespace: app.Namespace,
		VerifyImage:  r.TenantSignKeySecret != "",
		// The extract initContainer pulls the built image from authed Zot. Use
		// the BUILD-namespace pull credential: the per-App/shared tenant pull
		// secret lives in the App namespace, unreachable when the publish Job
		// runs in a separate BEX_BUILD_NAMESPACE (w9/m44 — static-site publish
		// failed on prod pulling with the apps-ns secret; docs/ADR029).
		PullSecret: r.buildJobPullSecret(app),
		Client:     r.Client,
		// bex's own image compresses the site's large compressible files once
		// per deploy, for the static server to serve (w6/m744).
		HelperImage: r.BackupHelperImage,
	}
	if restore != nil {
		// Rollback (w4/m197): copy the target's retained publication. Neither
		// the target's image nor today's publish directory takes part.
		source, err := r.restoreSource(ctx, app, restore)
		if errors.Is(err, errPublicationGone) {
			return r.failPublish(ctx, app, err)
		} else if err != nil {
			return r.retryPublish(ctx, app, fmt.Errorf("reading where the retained publication is: %w", err))
		}
		if r.staticAwaitsMove(app, source) {
			r.StaticMoves.Kick(app)
			return r.holdPublish(ctx, app, false, "Waiting for the files of the deploy being restored to be ready to copy")
		}
		opts = publish.Options{
			SourcePrefix: source, AppID: opts.AppID, AppUID: opts.AppUID, Revision: rev, Store: store,
			Namespace: publishNamespace, Workspace: opts.Workspace, AppNamespace: app.Namespace, Client: r.Client,
			HelperImage: opts.HelperImage,
		}
	} else if direct {
		// Direct publish (w9/010): no build ran — the publish Job clones the
		// repo and uploads rootDir/publishPath as-is.
		opts.Repo = app.Spec.Repo
		opts.Ref = effectiveDeployRef(app.Spec)
		opts.RootDir = app.Spec.RootDir
		opts.CloneSecret = app.Spec.CloneSecret
		opts.PullSecret = "" // clone mode pulls only public platform images
		// A private repo's clone Secret lives in the App namespace; relocate
		// it beside the publish Job when the build namespace differs (the
		// same seam the build plane uses).
		if app.Spec.CloneSecret != "" && opts.Namespace != app.Namespace {
			if err := r.copyCloneSecret(ctx, app, app.Namespace, opts.Namespace, app.Spec.CloneSecret); err != nil {
				return r.retryPublish(ctx, app, fmt.Errorf("relocating clone secret to %s: %w", opts.Namespace, err))
			}
		}
	} else {
		opts.Carrier = build.BuiltStaticCarrier(ctx, r.Client, build.Options{
			Name: app.Name, AppUID: string(app.UID), Workspace: opts.Workspace, AppNamespace: app.Namespace,
			Registry: r.Registry, Revision: releaseBuildRevision(app), Namespace: publishNamespace,
		}, image)
	}
	// Persist the publish evidence BEFORE a Job can upload anything: deletion
	// treats an App without it (and without any other publish trace) as
	// having no object-store content to purge.
	// So is the root the Job stores under, which the purge goes by too.
	if err := setStaticLayout(ctx, r.Client, app, staticLayoutOf(app).afterPublish(store.WorkspaceKey, staticPublishRecorded(app))); err != nil {
		return r.retryPublish(ctx, app, fmt.Errorf("recording where the site is published: %w", err))
	}
	if err := r.markStaticPublishDispatched(ctx, app); err != nil {
		return r.retryPublish(ctx, app, fmt.Errorf("recording static publish dispatch: %w", err))
	}
	obs, err := publish.Ensure(ctx, opts)
	if _, invalid := errors.AsType[*publish.InvalidError](err); invalid {
		return r.failPublish(ctx, app, err)
	}
	if err != nil {
		return r.retryPublish(ctx, app, err)
	}
	// A direct publish's clone is the site's build, and its output reaches
	// no build log: the deploy log writes Render's clone lines for it
	// (w6/m771), including Render's lost-access notice when the clone Secret
	// carries CloneAccessLost (w6/223).
	var accessLost bool
	if direct {
		if accessLost, err = r.directPublishAccessLost(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
	}
	cloneStamped := direct && stampCloneLines(app, appv1alpha1.CloneLinesNarration, accessLost, obs.StartedAt, obs.CheckedOutAt, obs.CheckoutOutput)
	switch obs.Phase {
	case publish.PhaseSucceeded:
		// Rides the status write that records the published revision.
		recordUnpublished(app, obs)
		return ctrl.Result{}, r.recordStaticImagesLeft(ctx, app, rev, obs.ImagesLeft)
	case publish.PhaseWaiting:
		// A direct publish's clone is a build that has not started: Render's
		// static deploy builds from its clone (w32/028).
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuildQueued, obs.Message, cloneStamped)
	case publish.PhaseCloning:
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuilding, "Building the site from "+app.Spec.Repo, cloneStamped)
	case publish.PhasePublishing:
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseDeploying, reasonPublishing, publishingMessage, cloneStamped)
	case publish.PhaseHandedOver:
		// The site's root directory holds a dependency manifest, and nothing
		// was uploaded (w6/m786). The next pass builds the release natively,
		// still the same build to the deploy, whose clone lines after
		// `==> Cloning from` its build then writes (recordBuildDispatch).
		handOverInstall(app, obs.StartedAt)
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuilding, "Building the site from "+app.Spec.Repo, true)
		return ctrl.Result{RequeueAfter: installHandoverRequeue}, nil
	case publish.PhaseFailed:
		if obs.UserError {
			// The tenant's own source (a publish directory that does not exist,
			// or a branch, commit or repository the clone cannot fetch) fails
			// the build, as it does on Render (w4/493, w32/028). r.fail records the
			// durable Build condition bex-api closes the row build_failed from,
			// and over a release that already served it keeps that release
			// serving (settleFailureOverPriorRelease), so m155's guarantee holds.
			// The clone's own window rides the same write, so a publish first
			// seen already failed still reports the build it ran (w32/034).
			stampBuildRun(app, obs.StartedAt, obs.FinishedAt)
			return r.fail(ctx, app, appv1alpha1.ReasonBuildFailedUserError, errors.New(obs.Message))
		}
		return r.failPublish(ctx, app, errors.New(obs.Message))
	}
	// In flight: hand the worker back; the requeue re-observes the Job
	// (Ensure is create/get, never a wait).
	return ctrl.Result{RequeueAfter: obs.NextLook(direct)}, nil
}

// recordUnpublished records what the release's publish left out because the
// store cannot name it (status.unpublishedFiles, w8-routine/m988), which
// bex-api copies onto its deploy row for the log to name each file, or clears
// an earlier release's record when it left out nothing.
func recordUnpublished(app *appv1alpha1.App, obs publish.Observation) {
	app.Status.UnpublishedFiles = obs.Unpublished
	if obs.Unpublished != nil {
		app.Status.UnpublishedFiles.Generation = releaseGeneration(app)
	}
}

// installHandoverRequeue is how soon the pass after a hand-over
// (publish.PhaseHandedOver) dispatches the release's build.
const installHandoverRequeue = time.Second

// failPublish records a terminal publication failure (w4/m155). Over a static
// release that already served it is a deploy fact, not an outage: the failed
// revision never replaced the immutable prefix, so the site keeps serving the
// prior release (or stays suspended), and the phase says so. The diagnosis
// rides ConditionRollout, release-scoped and in the same status write, so
// bex-api still closes the deploy row update_failed with the exact reason —
// publication is a rollout of the static release, not a build. A first publish
// has nothing serving, so it is a plain failure beside the same record. The
// record makes the release final (failedPublish). An exit before a Job runs is
// not one: it stays open for a retry (retryPublish).
func (r *AppReconciler) failPublish(ctx context.Context, app *appv1alpha1.App, err error) (ctrl.Result, error) {
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: reasonPublishFailed,
		Message: err.Error(), ObservedGeneration: releaseGeneration(app),
	})
	if !releaseHasServed(app) {
		return r.fail(ctx, app, reasonPublishFailed, err)
	}
	// No Deployment to probe: a static site is parked only by suspension, and
	// the static-server's resolver keeps a suspended site out of serving.
	r.settlePriorRelease(ctx, app, latestPublishFailed, app.Spec.Suspended)
	return ctrl.Result{}, err
}

// latestPublishFailed opens the Ready message of a static release whose
// publish failed while the prior release serves.
const latestPublishFailed = "the latest publish failed"

// failedPublish is the recorded failure of a static site's current release, nil
// when it has none: the Build condition for the tenant's own source, the
// Rollout condition for the rest (failPublish). It is final, as a failed deploy
// is on Render: the deploy closed on it, and publishing again once the failed
// Job's TTL removed it ran the clone or the extraction anew and could put the
// files live under that closed deploy (w4/877). Only a newer release publishes.
func failedPublish(app *appv1alpha1.App) *metav1.Condition {
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionBuild); c != nil && terminalBuildFailureRecorded(app) {
		return c
	}
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout); c != nil &&
		c.Reason == reasonPublishFailed && rolloutFailedFor(app, releaseGeneration(app)) {
		return c
	}
	return nil
}

// holdFailedPublish is a pass over a release whose publish failed. The release
// that serves keeps following the App, its hosts, IP allow-list and suspension
// among it. A first release has none, and its failure is recorded again so that
// Ready describes the App's newest generation.
func (r *AppReconciler) holdFailedPublish(ctx context.Context, app *appv1alpha1.App, failure *metav1.Condition) (ctrl.Result, error) {
	if !releaseHasServed(app) {
		res, _ := r.fail(ctx, app, failure.Reason, errors.New(failure.Message))
		return res, nil
	}
	if held, res, err := r.holdPendingStaticArtifact(ctx, app, ctrl.Result{}); held {
		return res, err
	}
	// With no host to route (staticHostMissing), only the phase is left to settle.
	r.settlePriorRelease(ctx, app, heldReleaseFailure(app), app.Spec.Suspended)
	return ctrl.Result{}, nil
}

// retryPublish keeps a release open whose publish could not start or be read: a
// missing credential, a clone Secret that did not copy, a Job the API server
// did not create. No step of the site ran, so the returned error has the
// controller try again. A Failed phase would close the deploy at once, and the
// retry would then publish under a deploy that reads failed (w4/877). In
// Deploying bex-api shows the cause as the deploy's stall, and its gate, which
// ends the release with the row, bounds the retries.
func (r *AppReconciler) retryPublish(ctx context.Context, app *appv1alpha1.App, err error) (ctrl.Result, error) {
	if apierrors.IsConflict(err) {
		return ctrl.Result{}, err
	}
	shown, _ := customerFailure(ctx, app, appv1alpha1.ReasonPublishBlocked, err)
	r.setPhase(ctx, app, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonPublishBlocked, shown)
	return ctrl.Result{}, err
}

// holdPublish keeps a release open whose publish waits for something bex itself
// is about to have ready, and looks again soon. Nothing of the site has run, so
// a direct publish waits as one whose clone has not started does
// (publish.PhaseWaiting).
func (r *AppReconciler) holdPublish(ctx context.Context, app *appv1alpha1.App, direct bool, why string) (ctrl.Result, error) {
	if direct {
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reasonBuildQueued, why, false)
	} else {
		r.setPhase(ctx, app, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonPublishBlocked, why)
	}
	return ctrl.Result{RequeueAfter: settleRequeue}, nil
}

// publishedStaticPrefix is the prefix a publish of app's revision rev stores
// under, as the publish itself has it.
func (r *AppReconciler) publishedStaticPrefix(app *appv1alpha1.App, rev string) string {
	return publish.Options{AppID: app.Name, Workspace: app.Labels[labelWorkspace], Revision: rev, Store: r.staticStoreOf(app)}.Prefix()
}

// recordStaticRevision makes rev the served revision. Only a pass that just
// published it may write status.staticPrefix: an already-active App with an
// empty prefix serves the bare one (identity.ServedStaticPrefix).
//
// It also records the settings rev was released with, which a save after a
// later failed or canceled release compares with (staticSaveWaits, w32/053).
// A publication an older operator recorded takes them from its release while
// that release is the one serving, unless a cancel left the canceled
// release's settings there.
func (r *AppReconciler) recordStaticRevision(app *appv1alpha1.App, rev string, published bool) {
	app.Status.ActiveRevision = rev
	if published {
		app.Status.StaticPrefix = r.publishedStaticPrefix(app, rev)
	}
	if published || (app.Status.ServedSettingsFingerprint == "" && !latestRequestCanceled(app)) {
		app.Status.ServedSettingsFingerprint = app.Status.ReleaseSettingsFingerprint
	}
}

// staticHandoverDelay is how long a first publish keeps its host on the
// activator after recording the active revision. The static-server reloads its
// sites on every App change (internal/appwatch), at most once every 250 ms,
// so it holds the site well within it. It was 2 s, a second of every first
// deploy that no reload needed (w37/m1139); a redeploy never waits on it.
const staticHandoverDelay = time.Second

// reconcileStaticSite materializes a static_site: build → object store (the
// publish plane), then serve the published revision from the shared
// static-server (no Deployment/Service for the served content). Routes/headers
// live on the CR and the static-server reads them live, so an edge-rule edit
// takes effect on the next resolver refresh without a republish. The image is
// already resolved (built from git or prebuilt) by Reconcile.
func (r *AppReconciler) reconcileStaticSite(ctx context.Context, app *appv1alpha1.App, image string) (ctrl.Result, error) {
	if app.Spec.PublishPath == "" {
		return r.fail(ctx, app, "BadSpec", fmt.Errorf("static_site requires spec.publishPath"))
	}
	if !r.StaticStore.Configured() || r.StaticServerService == "" {
		return r.fail(ctx, app, "StaticUnavailable",
			fmt.Errorf("static_site is unavailable: set BEX_STATIC_S3_ENDPOINT/BUCKET, BEX_STATIC_PUBLISH_S3_SECRET, and BEX_STATIC_SERVER_SERVICE"))
	}

	// Type-change cleanup: a static_site has no Deployment/Service of its own.
	// (The slug alias is converged by reconcileSlugService before dispatch.)
	if err := r.deleteStaleChildren(ctx, app,
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}},
	); err != nil {
		return r.fail(ctx, app, "StaticCleanupFailed", err)
	}

	rev := releaseRevision(app)

	// Publishing is skipped when rev is already active (idempotent: the publish
	// Job is named per revision, so a retry reuses the exact-lifetime Job rather
	// than re-uploading). An in-flight publish halts the reconcile with its
	// RequeueAfter result (round-13 #6).
	//
	// published is the only moment we may write status.staticPrefix. An already-
	// active labeled App whose prefix is empty serves from the bare A/<rev>/
	// (identity.ServedStaticPrefix). Stamping W/A/<rev>/ here without a publish
	// would point the static-server at an empty prefix.
	published, firstPublish := false, app.Status.ActiveRevision == ""
	if app.Status.ActiveRevision != rev {
		if failure := failedPublish(app); failure != nil {
			return r.holdFailedPublish(ctx, app, failure)
		}
		res, err := r.publishStaticRevision(ctx, app, image, rev)
		if err != nil || res.RequeueAfter > 0 {
			// The revision that serves keeps following the App, its IP
			// allow-list among it, while this one publishes and on the pass
			// that fails it (w8/m460); holdFailedPublish takes over from there.
			if _, _, holdErr := r.holdPendingStaticArtifact(ctx, app, ctrl.Result{}); holdErr != nil && err == nil {
				err = holdErr
			}
			return res, err
		}
		if err := r.recordStaticPublications(ctx, app, rev); err != nil {
			return ctrl.Result{}, err
		}
		published = true
	}

	// A static_site must be reachable at a host (there is no in-cluster-only mode
	// for served content — the static-server dispatches by Host), unless its
	// owner turned the platform subdomain off before a custom domain verified.
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if staticHostMissing(app, hosts) {
		// A static site fails loudly here, and always has. That asymmetry is
		// what w7/m79 closes for web services, which produced the identical
		// no-host state in silence.
		return r.fail(ctx, app, "BadSpec",
			fmt.Errorf("static_site requires a host: set spec.expose (with BEX_BASE_DOMAIN), spec.host, or spec.hosts"))
	}
	r.setPublicRoutingCondition(app, hosts)

	// Suspended: keep the host Ingress and its TLS certificate (w3/m46), so the
	// site answers over its own managed certificate instead of Traefik's default
	// self-signed one. Removing the Ingress (the pre-w3/m46 behavior) left
	// visitors with a TLS error. The backend is the activator's suspended
	// responder, the same one a suspended web service uses (w2/m98): a
	// content-negotiated 503 with Retry-After, so a visitor, monitor, or crawler
	// reads "suspended" rather than the static-server's "no static site for
	// host" 404, which says the site is gone (w4/160). With no activator
	// configured, the static-server's 404 is the fallback. The published content
	// stays in the object store, and resume points the Ingress back at the
	// static-server on the next reconcile.
	if app.Spec.Suspended {
		if reason, err := r.convergeStaticRouting(ctx, app, hosts); err != nil {
			return r.fail(ctx, app, reason, err)
		}
		r.recordStaticRevision(app, rev, published)
		return r.hibernated(ctx, app, image, hosts, reasonSuspended,
			"static site suspended (published content kept; host and certificate retained)")
	}

	// The static-server serves a site from its active revision, so the first
	// publish records that revision while the host still answers the
	// activator's first-deploy response, and hands the host over on the next
	// pass: the route never reaches the static-server before it can serve the
	// site, where it would answer "no static site for host" (w4/m235).
	if published && firstPublish && r.ActivatorService != "" {
		r.recordStaticRevision(app, rev, published)
		setServingURLs(app, hosts)
		if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: staticHandoverDelay}, nil
	}

	if reason, err := r.convergeStaticRouting(ctx, app, hosts); err != nil {
		return r.fail(ctx, app, reason, err)
	}

	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.Image = image
	app.Status.RunningReplicas = nil
	r.recordStaticRevision(app, rev, published)
	app.Status.ObservedGeneration = app.Generation
	setServingURLs(app, hosts)
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Published",
		Message: "static site published and served from the object-store origin", ObservedGeneration: app.Generation,
	})
	// A deploy that arrived while this release built sits in the pending slot.
	// A published site has no pods whose events would bring the reconcile back,
	// so requeue to start it (w4/m163).
	next, _ := owedReleaseRequeue(app)
	// Skip the write when nothing changed, the same guard markRunning and
	// hibernated already use — a re-published static site otherwise re-stamps a
	// byte-identical status (and logs) on every event.
	if !statusUnchanged(ctx, r.Client, app) {
		if err := r.writeAppStatus(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
		logf.FromContext(ctx).Info("static site running", "name", app.Name, "revision", rev, "image", image)
	}
	return r.followWithStaticImages(ctx, app, rev, published, next), nil
}

// staticHostMissing reports a static site that has no host though its owner
// did not turn the platform subdomain off: the installation has no base
// domain, or the App is not exposed. One whose owner did is unrouted by
// choice, as setPublicRoutingCondition reads it, and runs, deploys and
// suspends with no Ingress and no URL (w3-routine/278).
func staticHostMissing(app *appv1alpha1.App, hosts []string) bool {
	return len(hosts) == 0 && app.Spec.SubdomainPolicy != appv1alpha1.SubdomainPolicyDisabled
}

// convergeStaticRouting points a static site's hosts at the shared
// static-server or, while suspended, at the activator's suspended responder,
// behind its IP allow-list either way. It serves whichever revision is
// active, so it also runs while a newer build is pending or failed
// (holdPendingArtifact). On error it returns the r.fail reason for the caller.
func (r *AppReconciler) convergeStaticRouting(ctx context.Context, app *appv1alpha1.App, hosts []string) (string, error) {
	if app.Spec.Suspended {
		if _, err := r.reconcileWebsocketMeterMiddleware(ctx, app, false); err != nil {
			return "MiddlewareCleanupFailed", err
		}
		var svc string
		var port int32
		var err error
		if r.suspendedRoutable(app) {
			if svc, port, err = r.activatorBackend(ctx, app); err != nil {
				return "ActivatorAliasFailed", err
			}
		} else {
			if svc, err = r.reconcileStaticServerAlias(ctx, app); err != nil {
				return "StaticAliasFailed", err
			}
			port = int32(r.staticServerPort())
		}
		// The IP rules alone: the static-site marker is for a published file.
		mwNames, stale, err := r.ensureIPAllowListMiddlewares(ctx, app, svc)
		if err != nil {
			return reasonMiddlewareFailed, err
		}
		if err := r.reconcileIngress(ctx, app, hosts, svc, port, mwNames); err != nil {
			return reasonIngressFailed, err
		}
		if err := r.deleteOwnedMiddlewares(ctx, app, stale); err != nil {
			return reasonMiddlewareFailed, err
		}
		return "", nil
	}
	if _, err := r.reconcileWebsocketMeterMiddleware(ctx, app, false); err != nil {
		return reasonMiddlewareFailed, err
	}
	return r.reconcileStaticIngressWithMiddlewares(ctx, app, hosts)
}

// ensureStaticSiteMiddlewares upserts a static site's active middlewares (IP
// allow-list layers, then the edge plugin's static-site marker while it has
// hosts) and returns any stale middleware names to delete after Ingress writes.
func (r *AppReconciler) ensureStaticSiteMiddlewares(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string) (active, stale []string, err error) {
	active, stale, err = r.ensureIPAllowListMiddlewares(ctx, app, svc)
	if err != nil {
		return nil, nil, err
	}
	markerName := app.Name + "-static-site"
	if len(hosts) > 0 {
		if err := upsertOwned(ctx, r.Client, r.Scheme, app, traefikHTTPMiddlewareGVK, markerName, staticSiteSpec); err != nil {
			return nil, nil, err
		}
		return append(active, markerName), stale, nil
	}
	return active, append(stale, markerName), nil
}

func (r *AppReconciler) reconcileStaticRouteWithMiddlewares(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32) (string, error) {
	mwNames, stale, err := r.ensureStaticSiteMiddlewares(ctx, app, hosts, svc)
	if err != nil {
		return reasonMiddlewareFailed, err
	}
	if err := r.reconcileIngress(ctx, app, hosts, svc, port, mwNames); err != nil {
		return reasonIngressFailed, err
	}
	if err := r.deleteOwnedMiddlewares(ctx, app, stale); err != nil {
		return reasonMiddlewareFailed, err
	}
	return "", nil
}

func (r *AppReconciler) reconcileStaticIngressWithMiddlewares(ctx context.Context, app *appv1alpha1.App, hosts []string) (string, error) {
	staticService, err := r.reconcileStaticServerAlias(ctx, app)
	if err != nil {
		return "StaticAliasFailed", err
	}
	return r.reconcileStaticRouteWithMiddlewares(ctx, app, hosts, staticService, int32(r.staticServerPort()))
}

// staticSiteSpec is the edge plugin's per-static-site instance (w8/363). It
// marks a request whose client sent no Accept-Encoding, which Traefik's
// forwarder hides from the static server by asking for gzip itself, so an
// icon reaches that client identity under its strong tag, as on Render
// (deploy/gitops/charts/traefik-plugins/clientipheaders). It only edits the
// request, so no compiled middleware after it loses Flush.
var staticSiteSpec = map[string]any{traefikPluginKey: map[string]any{
	clientIPHeadersPluginKey: map[string]any{"staticSite": true},
}}

// staticServerPort is the static-server Service port, defaulting to 8080.
func (r *AppReconciler) staticServerPort() int {
	return cmp.Or(r.StaticServerPort, 8080)
}

func (r *AppReconciler) staticServerNamespace() string {
	return cmp.Or(r.StaticServerNamespace, platformNamespace)
}

// Ingress backends must live in the Ingress namespace. Static sites normally
// live in tenant namespaces while the shared origin runs in bex-system, so
// route through an App-owned ExternalName alias there.
func (r *AppReconciler) reconcileStaticServerAlias(ctx context.Context, app *appv1alpha1.App) (string, error) {
	if app.Namespace == r.staticServerNamespace() {
		return r.StaticServerService, nil
	}
	name := staticServerAliasName(app.Name)
	if err := r.reconcilePlatformAlias(ctx, app, name, platformAliasStatic,
		r.StaticServerService, r.staticServerNamespace(), int32(r.staticServerPort())); err != nil {
		return "", fmt.Errorf("reconciling static-server alias: %w", err)
	}
	return name, nil
}

// staticServerAliasName derives the static server's ExternalName alias,
// truncated by the same child-name rule the disk plane uses
// (types.DiskChildName) so one App's derived names cut at the same point.
func staticServerAliasName(appName string) string {
	return k8sname.Prefixed("bex-static-", appName)
}

// defaultMaintenanceService is the wake-activator Service name assumed when
// MaintenanceService is unset — the same default cmd/manager wires for
// ActivatorService via BEX_ACTIVATOR_SERVICE.
const defaultMaintenanceService = "bex-activator"

// platformNamespace is where bex's own shared workloads (the static server, the
// wake activator) run when no override is configured — never a tenant namespace.
const platformNamespace = "bex-system"

func (r *AppReconciler) maintenanceService() string {
	return cmp.Or(r.MaintenanceService, defaultMaintenanceService)
}

func (r *AppReconciler) maintenanceNamespace() string {
	return cmp.Or(r.MaintenanceNamespace, platformNamespace)
}

func (r *AppReconciler) maintenancePort() int {
	if r.MaintenancePort > 0 {
		return r.MaintenancePort
	}
	return 8888
}

// Ingress backends must live in the Ingress namespace. When the shared
// responder is in the platform namespace, create an App-owned ExternalName
// alias without replacing the tenant's private ClusterIP Service.
func (r *AppReconciler) reconcileMaintenanceAlias(ctx context.Context, app *appv1alpha1.App) (string, error) {
	if app.Namespace == r.maintenanceNamespace() {
		return r.maintenanceService(), nil
	}
	name := maintenanceAliasName(app.Name)
	if err := r.reconcilePlatformAlias(ctx, app, name, platformAliasMaintenance,
		r.maintenanceService(), r.maintenanceNamespace(), int32(r.maintenancePort())); err != nil {
		return "", fmt.Errorf("reconciling maintenance responder alias: %w", err)
	}
	return name, nil
}

// reconcilePlatformAlias is the single constructor for tenant ExternalName
// Services. Keep its labels, owner reference, target, and one-port shape aligned
// with operator-alias-admission.yaml: admission treats every other ExternalName
// create/update in a tenant namespace as an attempted routing-authority escape.
func (r *AppReconciler) reconcilePlatformAlias(ctx context.Context, app *appv1alpha1.App, name, purpose, service, namespace string, port int32) error {
	alias := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, alias, func() error {
		alias.Labels = map[string]string{
			labelApp:                       app.Name,
			labelPlatformAliasPurpose:      purpose,
			"app.kubernetes.io/managed-by": "bex-operator",
		}
		alias.Spec.Type = corev1.ServiceTypeExternalName
		alias.Spec.ExternalName = fmt.Sprintf("%s.%s.svc.cluster.local", service, namespace)
		alias.Spec.Selector = nil
		// TargetPort is set explicitly (and Protocol defaulted below) so the
		// mutate matches the server-defaulted object and steady-state reconciles
		// stay read-only — otherwise CreateOrUpdate diffs against the defaults
		// and PUTs on every pass forever.
		alias.Spec.Ports = []corev1.ServicePort{{Name: "http", Port: port, TargetPort: intstr.FromInt32(port)}}
		applyServicePortServerDefaults(alias.Spec.Ports)
		return controllerutil.SetControllerReference(app, alias, r.Scheme)
	}); err != nil {
		return err
	}
	return nil
}

func maintenanceAliasName(appName string) string {
	return k8sname.Prefixed("bex-maintenance-", appName)
}

func (r *AppReconciler) activatorNamespace() string {
	return cmp.Or(r.ActivatorNamespace, platformNamespace)
}

// reconcileActivatorAlias resolves the Ingress backend that fronts an
// auto-hibernated App. It exists for the same reason reconcileMaintenanceAlias
// does — an Ingress backend resolves only within the Ingress's own namespace —
// and its absence was the whole free-tier wake path's defect (w6/m47 t001):
// the hibernating branch used to name the platform Service directly, so under
// per-tenant namespaces (ADR043) every sleeping App's Ingress pointed at a
// Service that does not exist in the tenant namespace. Traefik then answered
// the public URL with its own default-backend "404 page not found", the
// activator never saw the request, and the App stayed Hibernated forever.
func (r *AppReconciler) reconcileActivatorAlias(ctx context.Context, app *appv1alpha1.App) (string, error) {
	if app.Namespace == r.activatorNamespace() {
		return r.ActivatorService, nil
	}
	name := activatorAliasName(app.Name)
	if err := r.reconcilePlatformAlias(ctx, app, name, platformAliasActivator,
		r.ActivatorService, r.activatorNamespace(), int32(r.ActivatorPort)); err != nil {
		return "", fmt.Errorf("reconciling wake activator alias: %w", err)
	}
	return name, nil
}

func activatorAliasName(appName string) string {
	return k8sname.Prefixed("bex-activator-", appName)
}

// maxCronRuns caps how many recent runs the status carries — enough to show a
// history without unbounded status growth.
const maxCronRuns = 10

// reconcileCronJob materializes a cron_job as a batch/v1 CronJob (no
// Deployment/Service/Ingress), triggers a one-off run when spec.runAt asks for
// one, and records recent runs in status. Because the shared
// GenerationChangedPredicate filters owned Job/CronJob status events, it polls
// (RequeueAfter) to keep the run history fresh rather than watching Jobs.
func (r *AppReconciler) reconcileCronJob(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, error) {
	if app.Spec.Schedule == "" {
		return r.fail(ctx, app, "BadSpec", fmt.Errorf("spec.schedule is required for a cron_job"))
	}
	// Same steady-state gate as the Deployment path: the 1-minute run-history
	// poll of a settled cron, Running or suspended (Hibernated), must not flap
	// through Deploying (w5/074).
	settled := appv1alpha1.PhaseRunning
	if app.Spec.Suspended {
		settled = appv1alpha1.PhaseHibernated
	}
	// A run request (spec.runAt, spec.cancelRun) moves the generation too, but
	// it deploys nothing: Render's Trigger Run and Cancel run leave the cron
	// job live, so they must not flip it through Deploying (w10/m420).
	if app.Status.Phase != settled || app.Status.Image != image ||
		(app.Status.ObservedGeneration != app.Generation && !r.cronReleaseAndScheduleUnchanged(ctx, app)) {
		r.setPhase(ctx, app, appv1alpha1.PhaseDeploying, "Deploying", "Reconciling CronJob for "+image)
	}
	labels := map[string]string{labelApp: app.Name, labelAppID: appIDOrName(app)}
	// The send-only ingress deny knows a tenant source by its workspace label,
	// as for Deployment pods (appPodLabels): without it a cron run could reach
	// a background worker or a free web service, which on Render receive no
	// private traffic (w6/m640).
	if ws := app.Labels[labelWorkspace]; ws != "" {
		labels[labelWorkspace] = ws
	}
	// The environment boundary admits peers by this label, as for Deployment
	// pods (appPodLabels); without it an isolated cron could not reach its own
	// environment's services (w4/m185 audit, w4/m342). A run in flight takes
	// an isolation change in place (relabelAppPods).
	if env := app.Labels[labelEnvironment]; env != "" {
		labels[labelEnvironment] = env
	}
	// A run carries the App's region, as metadata (w4/m712; no policy selects
	// it since w10/m1020).
	labels = withRegion(labels, app)
	if r.TenantSignKeySecret != "" {
		labels[execution.LabelVerifyImage] = execution.VerifyImageEnabled
	}
	// The same release discipline as the Deployment path (w1/m152 t004): runs read
	// this release's configuration snapshots, and a cancel over a served release
	// restores that release's recorded template. Without both, a canceled change —
	// an env var, a group value, the command — reached every later run, scheduled
	// or manual, while the deploy row said canceled (live, pass 19).
	if err := r.ensureReleaseConfigSnapshot(ctx, app); err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}
	restore, err := r.servedPodTemplateForCancel(ctx, app)
	if err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}
	effectiveApp, launch, err := r.selectedLaunch(ctx, app)
	if err != nil {
		return r.fail(ctx, app, "DeployFailed", err)
	}
	var tmpl corev1.PodTemplateSpec
	if restore != nil {
		tmpl = *restore
		r.syncRestoredTemplate(&tmpl, app)
		syncTemplateLabel(&tmpl, labelWorkspace, labels[labelWorkspace])
		syncTemplateLabel(&tmpl, labelRegion, labels[labelRegion])
		pinCronPodAgainstScaleDown(&tmpl)
		recordManagedOIDCOf(app, tmpl)
	} else {
		renderAPIURL, err := r.renderAPIURLDefault(ctx, effectiveApp)
		if err != nil {
			return r.fail(ctx, app, "DeployFailed", err)
		}
		links, err := r.keyValueLinkCopies(ctx, effectiveApp)
		if err != nil {
			return r.fail(ctx, app, "DeployFailed", err)
		}
		tmpl = r.cronPodSpec(effectiveApp, image, port, labels, launch, r.imageProvenance(ctx, app, image).Commit)
		tmpl.Spec.Containers[0].Env = withRenderAPIURL(withKeyValueLinkCopies(tmpl.Spec.Containers[0].Env, links), renderAPIURL)
		tmpl.Spec.ImagePullSecrets = r.withLinkedSourcePullSecret(ctx, effectiveApp, image, tmpl.Spec.ImagePullSecrets)
		// Every run of this release reads its token files (managed_oidc.go).
		oidc, err := r.managedOIDC(ctx, app, effectiveApp)
		if err != nil {
			return r.fail(ctx, app, "DeployFailed", err)
		}
		withManagedOIDCPod(&tmpl, effectiveApp, oidc)
	}
	// Before the first release has served, any spec.runAt already on the CR was
	// stamped pre-release (e.g. before the backend guard rolled out or via a
	// direct CR edit). Mark it handled before convergeCronRuntime runs so the
	// first deploy never fires an unsolicited manual Job or records a fake run
	// (w22/m845).
	if !releaseHasServed(app) {
		if err := r.acknowledgeManualRun(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
	}
	res, err := r.applyServingCronJob(ctx, app, tmpl, restore != nil)
	if err != nil {
		return r.failStep(ctx, app, err)
	}
	// A cancel's restore of the served release starts no rollout.
	if restore == nil {
		startReleaseRollout(app, time.Now(), appv1alpha1.ReleaseRolloutStatus{})
	}
	recordServedTier(app, effectiveApp.Spec.Tier, restore)

	app.Status.Image = image
	app.Status.URL = "" // a cron_job has no serving URL
	app.Status.URLs = nil
	app.Status.ActiveRevision = releaseRevision(app)
	r.recordImageDigest(ctx, app, nil)
	r.protectServingImage(ctx, app)
	app.Status.ObservedGeneration = app.Generation
	if app.Spec.Suspended {
		app.Status.Phase = appv1alpha1.PhaseHibernated
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonSuspended,
			Message: "cron schedule suspended", ObservedGeneration: app.Generation,
		})
	} else {
		app.Status.Phase = appv1alpha1.PhaseRunning
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Scheduled",
			Message: "cron scheduled: " + app.Spec.Schedule, ObservedGeneration: app.Generation,
		})
	}
	app.Status.RunningReplicas = nil
	if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
		return ctrl.Result{}, err
	}
	r.reclaimReleaseSnapshots(ctx, app)
	logf.FromContext(ctx).Info("cron reconciled (kubernetes)", "name", app.Name, "schedule", app.Spec.Schedule, "runs", len(app.Status.Runs))
	return res, nil
}

// cronReleaseAndScheduleUnchanged reports that a cron job's generation moved
// since its last observation without a new release or schedule: no release
// was adopted after the observed generation, and the CronJob already carries
// the schedule. What else moved is operational (a run request, a notification
// setting) and is converged in place.
func (r *AppReconciler) cronReleaseAndScheduleUnchanged(ctx context.Context, app *appv1alpha1.App) bool {
	if app.Status.ObservedGeneration == 0 || app.Status.ReleaseGeneration > app.Status.ObservedGeneration {
		return false
	}
	cj := &batchv1.CronJob{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, cj); err != nil {
		return false
	}
	return cj.Spec.Schedule == app.Spec.Schedule
}

// annotationCronUserSuspended marks a CronJob paused by the owner's Suspend,
// as opposed to the pause that delays a slot behind a manual run.
const annotationCronUserSuspended = "app.bex.co/user-suspended"

// skipPassedSlots keeps a cron job from running a slot that passed before its
// owner resumed it (w4/592) or gave it another schedule (w3-routine/335). With
// no starting deadline, the CronJob controller starts the newest slot after the
// last schedule time, so that time moves to now first.
//
// cj is the stored CronJob, so a new one, or an operator upgrade over an
// unchanged one, shows no change of schedule. The time is written before the
// spec: if either write fails, the old schedule stays and the next pass sees the
// change again. A stale cj, which can show a change already applied, is refused;
// an accepted write refreshes its resourceVersion for the update that follows.
//
// Nothing else moves the time: a slot that waits behind a run, a manual one or a
// pending cancel included, still starts when that run ends, Render's delay. A
// resume or a change during a run moves it, so only the slots after it wait.
func (r *AppReconciler) skipPassedSlots(ctx context.Context, cj *batchv1.CronJob, schedule string, now time.Time) error {
	resumed := cj.Annotations[annotationCronUserSuspended] == "true" && ptr.Deref(cj.Spec.Suspend, false)
	rescheduled := cj.Spec.Schedule != "" && cj.Spec.Schedule != schedule
	if !resumed && !rescheduled {
		return nil
	}
	before := cj.DeepCopy()
	cj.Status.LastScheduleTime = new(metav1.NewTime(now))
	return r.buildPlaneClient().Status().Patch(ctx, cj, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

const reasonCronRunFailed = "CronRunFailed"

// convergeCronRuntime applies operational controls to an explicitly selected
// template. During a pending build the caller supplies the existing CronJob's
// template, including for manual runs, so new release configuration cannot leak
// into the still-active release.
func (r *AppReconciler) convergeCronRuntime(ctx context.Context, app *appv1alpha1.App, template corev1.PodTemplateSpec) (ctrl.Result, error) {
	// Adopt existing evidence before deletion or history truncation can erase it.
	if err := r.adoptManualRun(ctx, app); err != nil {
		return ctrl.Result{}, &stepFailure{reason: reasonCronRunFailed, err: err}
	}
	suspended := app.Spec.Suspended

	// Read cancellation state without deleting anything: the recurring schedule
	// must be paused before foreground deletion releases its active execution.
	cancelPending := false
	for _, c := range appv1alpha1.PendingCronRunCancellations(app.Spec) {
		job := &batchv1.Job{}
		err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: c.Name}, job)
		if err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, &stepFailure{reason: "CronRunCancelFailed", err: err}
		}
		if err == nil {
			cancelPending = true
			break
		}
	}
	manualRunActive, err := r.manualCronRunActive(ctx, app)
	if err != nil {
		return ctrl.Result{}, &stepFailure{reason: reasonCronRunFailed, err: err}
	}
	failedPullPending, err := r.manualFailedPullPending(ctx, app)
	if err != nil {
		return ctrl.Result{}, &stepFailure{reason: reasonCronRunFailed, err: err}
	}
	scheduleSuspended := suspended || manualRunActive || cancelPending || failedPullPending

	now := r.nowCron()
	cj := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace}}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.buildPlaneClient(), cj, func() error {
		if suspended {
			metav1.SetMetaDataAnnotation(&cj.ObjectMeta, annotationCronUserSuspended, "true")
		} else {
			if err := r.skipPassedSlots(ctx, cj, app.Spec.Schedule, now); err != nil {
				return err
			}
			if err := r.boundMissedCronSlots(ctx, cj, app.Spec.Schedule, now); err != nil {
				return err
			}
			delete(cj.Annotations, annotationCronUserSuspended)
		}
		cj.Spec.Schedule = app.Spec.Schedule
		// Render runs at most one cron execution at a time. Scheduled overlap is
		// delayed; a manual trigger explicitly cancels the active Job before its
		// replacement is created below.
		cj.Spec.ConcurrencyPolicy = batchv1.ForbidConcurrent
		// Suspend pauses scheduling without losing history — resume just clears
		// it. Set for a user Suspend AND for the span of a manual run.
		cj.Spec.Suspend = &scheduleSuspended
		cj.Spec.JobTemplate.Labels = template.Labels // so the Jobs it creates carry labelApp
		cj.Spec.JobTemplate.Spec.Template = template
		applyCronJobRunPolicy(&cj.Spec.JobTemplate.Spec)
		return controllerutil.SetControllerReference(app, cj, r.Scheme)
	}); err != nil {
		return ctrl.Result{}, &stepFailure{reason: "CronJobFailed", err: err}
	}

	cancelPending, err = r.cancelRequestedCronRun(ctx, app)
	if err != nil {
		return ctrl.Result{}, &stepFailure{reason: "CronRunCancelFailed", err: err}
	}
	if suspended {
		if err := r.cancelHeldManualRun(ctx, app); err != nil {
			return ctrl.Result{}, &stepFailure{reason: "CronRunCancelFailed", err: err}
		}
	}
	// A suspend ends every run in progress, whether or not the API named it: a
	// platform suspension names none, and a scheduled run may have started
	// since the API last read the history.
	if manualRunActive || suspended {
		pending, err := r.preemptCronRuns(ctx, app, cj)
		if err != nil {
			return ctrl.Result{}, &stepFailure{reason: "CronRunCancelFailed", err: err}
		}
		cancelPending = cancelPending || pending
	}

	// One-off run trigger (spec.runAt, from the API's cron run verb): materialize a
	// single Job from the same template, named deterministically from runAt so a
	// re-reconcile of the same value is a no-op. Skipped while suspended.
	var startHold time.Duration
	if app.Spec.RunAt != "" && !suspended && !cancelPending && !manualRunSettled(app) {
		if startHold, err = r.ensureManualRun(ctx, app, template); err != nil {
			return ctrl.Result{}, &stepFailure{reason: reasonCronRunFailed, err: err}
		}
	}

	obs, err := r.observeCronRuns(ctx, app, cj, now)
	if err != nil {
		return ctrl.Result{}, &stepFailure{reason: reasonCronRunFailed, err: err}
	}

	app.Status.Runs = obs.runs
	app.Status.LastSuccessfulRunAt = appv1alpha1.NewestSuccessfulRunAt(app.Status.LastSuccessfulRunAt, obs.runs)
	return cronRuntimeRequeue(cancelPending, failedPullPending, suspended, manualRunActive, startHold, obs), nil
}

func cronRuntimeRequeue(cancelPending, failedPullPending, suspended, manualRunActive bool, startHold time.Duration, obs cronRunObservation) ctrl.Result {
	if cancelPending || obs.deletingFailed || failedPullPending {
		return ctrl.Result{RequeueAfter: time.Second}
	}
	if suspended {
		return ctrl.Result{}
	}
	if startHold > 0 {
		return ctrl.Result{RequeueAfter: startHold}
	}
	requeue := time.Minute
	if manualRunActive {
		// The schedule is paused for this run's duration, so converge back
		// faster than the 1-minute history poll — otherwise a finished manual
		// run could keep a once-a-minute schedule suspended past its next tick.
		// This cadence also keeps boundMissedCronSlots well ahead of the
		// 100-missed-slot TooManyMissedTimes cliff during multi-hour runs.
		requeue = 10 * time.Second
	}
	// The 1-minute poll refreshes run history and keeps boundMissedCronSlots
	// advancing LastScheduleTime well before 100 missed ticks accumulate during
	// a long-running scheduled Job (up to Render's 12-hour limit). When a run's
	// Pod is waiting on a failing image pull, come back as soon as its grace or
	// transient bound expires rather than waiting out the full poll interval.
	if obs.pullRequeue > 0 {
		requeue = soonerRequeue(requeue, max(obs.pullRequeue, time.Second))
	}
	return ctrl.Result{RequeueAfter: requeue}
}

// cancelRequestedCronRun converges every pending cancellation intent across
// spec.cancelRuns and legacy spec.cancelRun by recording unmaterialized cancels
// and foreground-deleting each exact backing Job (w22/m847). NotFound is
// success: a retry after deletion and a run the CronJob controller already
// removed are both already at the desired state. Status reconciliation below
// preserves and marks each run Canceled even after its Job object disappears.
// The bool reports that at least one deletion is still in progress, which keeps
// a manual replacement and the recurring schedule paused until old pods end.
func (r *AppReconciler) cancelRequestedCronRun(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	cancels := appv1alpha1.PendingCronRunCancellations(app.Spec)
	if len(cancels) == 0 {
		return false, nil
	}
	pending := false
	for _, cancel := range cancels {
		// Record before acknowledging: a reader must never find the run neither
		// pending nor canceled (w4/m300).
		if err := r.recordUnmaterializedCancel(ctx, app, cancel); err != nil {
			return false, err
		}
		if isManualRunJob(app.Name, app.Spec.RunAt, cancel.Name) {
			if err := r.acknowledgeManualRun(ctx, app); err != nil {
				return false, err
			}
		}
		job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: cancel.Name, Namespace: app.Namespace}}
		if err := r.buildPlaneClient().Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return false, err
		}
		pending = true
		// Persist the cancellation before deleting its only backing object so a
		// crash or immediate GC after deletion never loses the run's outcome.
		if err := r.recordCanceledCronJob(ctx, app, job, cancel.RequestedAt); err != nil {
			return false, err
		}
		if !job.DeletionTimestamp.IsZero() {
			continue
		}
		// Suspend first: a suspended Job creates no Pod, so a run canceled before
		// its Job made one never starts a container (w4/m300 t010). Foreground
		// deletion alone leaves the Job controller free to create it meanwhile.
		// Only a manual run's Job, which the App controls: bex-operator-workloads
		// refuses an update to a scheduled run's CronJob-controlled Job, so that
		// one is only deleted, as preemptCronRuns does (w3-routine/243).
		if metav1.IsControlledBy(job, app) && !ptr.Deref(job.Spec.Suspend, false) {
			before := job.DeepCopy()
			job.Spec.Suspend = new(true)
			if err := r.buildPlaneClient().Patch(ctx, job, client.MergeFrom(before)); err != nil && !apierrors.IsNotFound(err) {
				return false, err
			}
		}
		if err := r.buildPlaneClient().Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
			return false, err
		}
	}
	return pending, nil
}

// recordCanceledCronJob persists a Canceled status.runs entry for job before
// its backing Job is deleted. No-op once the run is already recorded Canceled,
// preserving its original FinishedAt timestamp across polling passes (w5/121).
func (r *AppReconciler) recordCanceledCronJob(ctx context.Context, app *appv1alpha1.App, job *batchv1.Job, finishedAt string) error {
	priorIdx := slices.IndexFunc(app.Status.Runs, func(existing appv1alpha1.CronRun) bool { return existing.Name == job.Name })
	if priorIdx >= 0 && app.Status.Runs[priorIdx].Status == appv1alpha1.CronRunCanceled {
		return nil
	}
	run := toCronRun(job)
	if priorIdx >= 0 {
		old := app.Status.Runs[priorIdx]
		if run.StartedAt == "" {
			run.StartedAt = old.StartedAt
		}
		run.ContainerStartedAt = old.ContainerStartedAt
		run.ContainerStartTracked = old.ContainerStartTracked
	}
	run.Status = appv1alpha1.CronRunCanceled
	run.FinishedAt = finishedAt
	run.OrderedAt = jobStartKey(job).UTC().Format(time.RFC3339)
	if pods, err := r.listCronJobPods(ctx, job); err == nil {
		observeCronRunContainerStartFromPods(&run, pods)
	}
	dropStartAfterCancel(&run)
	return r.patchAppStatus(ctx, app, func(status *appv1alpha1.AppStatus) {
		if idx := slices.IndexFunc(status.Runs, func(existing appv1alpha1.CronRun) bool { return existing.Name == run.Name }); idx < 0 {
			status.Runs = append(status.Runs, run)
		} else {
			status.Runs[idx] = run
		}
	})
}

// cancelHeldManualRun records canceled, and handled, a manual run a
// suspension caught before its Job existed (inside manualRunStartHold), so a
// resume never starts it (w5/m775). A user's suspend names that run in
// spec.cancelRun, which recordUnmaterializedCancel records first; a platform
// suspension names none. adoptManualRun has already handled a run whose Job
// exists, so a run not handled by now has none.
func (r *AppReconciler) cancelHeldManualRun(ctx context.Context, app *appv1alpha1.App) error {
	if app.Spec.RunAt == "" || manualRunHandled(app) || manualRunSettled(app) {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	run := appv1alpha1.CronRun{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Status: appv1alpha1.CronRunCanceled, FinishedAt: now, OrderedAt: now}
	return r.patchAppStatus(ctx, app, func(status *appv1alpha1.AppStatus) {
		status.Runs = append([]appv1alpha1.CronRun{run}, status.Runs...)
		status.ManualRunHandledAt = app.Spec.RunAt
	})
}

// recordUnmaterializedCancel records, once, the Canceled outcome of a manual
// run canceled or replaced before its Job existed (w4/m300, w22/m847). Render's
// single-run guarantee cancels the active run before its replacement; a run
// that never got a Job still has to read canceled rather than vanish. The run
// is recorded only for a cancellation the backend marked Unmaterialized, only
// while no Job and no history entry carries it, and only once per cancellation
// (status.cancelRunsRecorded / legacy status.cancelRunRecorded), so an entry
// later evicted from the bounded history is never added back.
func (r *AppReconciler) recordUnmaterializedCancel(ctx context.Context, app *appv1alpha1.App, cancel appv1alpha1.CronRunCancellation) error {
	if !cancel.Unmaterialized || appv1alpha1.CronRunCancelRecorded(app.Status, cancel) {
		return nil
	}
	token := appv1alpha1.CronRunCancelToken(cancel)
	markRecorded := func(status *appv1alpha1.AppStatus) {
		status.CancelRunsRecorded = appv1alpha1.MergeRecordedCronRunCancels(app.Spec, *status, token)
		if app.Spec.CancelRun != nil && appv1alpha1.CronRunCancelToken(*app.Spec.CancelRun) == token {
			status.CancelRunRecorded = token
		}
	}
	if slices.ContainsFunc(app.Status.Runs, func(run appv1alpha1.CronRun) bool { return run.Name == cancel.Name }) {
		return r.patchAppStatus(ctx, app, markRecorded)
	}
	job := &batchv1.Job{}
	err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Name: cancel.Name, Namespace: app.Namespace}, job)
	if err == nil {
		return nil // a Job exists: the ordinary cancellation path records it
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	run := appv1alpha1.CronRun{Name: cancel.Name, Status: appv1alpha1.CronRunCanceled, FinishedAt: cancel.RequestedAt, OrderedAt: cancel.RequestedAt}
	return r.patchAppStatus(ctx, app, func(status *appv1alpha1.AppStatus) {
		status.Runs = append([]appv1alpha1.CronRun{run}, status.Runs...)
		markRecorded(status)
	})
}

// manualCronRunActive reports whether spec.runAt names a one-off run that is
// still executing, or is about to be created later in this same reconcile.
//
// A missing, unacknowledged Job is about to be created, so scheduling pauses
// before its creation. A missing acknowledged Job must not be recreated or keep
// the schedule paused. An existing nonterminal Job remains active even after
// acknowledgement; handling an intent says nothing about its execution outcome.
// The caller separately pauses scheduling while cancellation is in flight.
func (r *AppReconciler) manualCronRunActive(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if app.Spec.RunAt == "" || app.Spec.Suspended || manualRunSettled(app) {
		return false, nil
	}
	job := &batchv1.Job{}
	err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace}, job)
	if err == nil {
		return !jobSettled(job), nil
	}
	if !apierrors.IsNotFound(err) {
		return false, err
	}
	return !manualRunHandled(app), nil
}

// preemptCronRuns cancels the runs preemptedCronRun selects, catching those
// missing from the backend's last history snapshot. Reads bypass the informer
// cache, and foreground deletion keeps the replacement gated until dependent
// Pods are gone. Suspension plus a fresh list closes the observed handoff race;
// Kubernetes does not expose a suspension acknowledgement that could exclude an
// already-in-flight scheduler Create.
func (r *AppReconciler) preemptCronRuns(ctx context.Context, app *appv1alpha1.App, cron *batchv1.CronJob) (bool, error) {
	cl := r.buildPlaneClient()
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name}); err != nil {
		return false, err
	}
	pending := false
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if jobSettled(job) {
			continue
		}
		if !preemptedCronRun(app, cron, job) {
			continue
		}
		pending = true
		finishedAt := time.Now().UTC().Format(time.RFC3339)
		// The run the API canceled finished when it recorded the cancel, as
		// cronRuns reports it: the record kept here is the one events read.
		if c, ok := appv1alpha1.FindPendingCronRunCancellation(app.Spec, job.Name); ok {
			finishedAt = c.RequestedAt
		}
		// Persist the extra cancellation before deleting its only backing object.
		// A crash or later reconcile error must not erase this run's outcome.
		if err := r.recordCanceledCronJob(ctx, app, job, finishedAt); err != nil {
			return false, err
		}
		if job.DeletionTimestamp.IsZero() {
			if err := cl.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
				return false, err
			}
		}
	}
	return pending, nil
}

// preemptedCronRun reports a run of app's that must end now: while a manual
// run is active, every other run, as Render runs one at a time; while app is
// suspended, every run, as Render's suspend cancels the run in progress (#291,
// w5/m775). Scheduled Jobs belong to the CronJob; manual Jobs belong directly
// to the App. A superseding trigger may arrive before the previous manual Job
// reached run history, so both owner kinds must participate in foreground
// preemption.
func preemptedCronRun(app *appv1alpha1.App, cron *batchv1.CronJob, job *batchv1.Job) bool {
	if !app.Spec.Suspended && isManualRunJob(app.Name, app.Spec.RunAt, job.Name) {
		return false
	}
	return ownedCronRun(app, cron, job)
}

func ownedCronRun(app *appv1alpha1.App, cron *batchv1.CronJob, job *batchv1.Job) bool {
	owner := metav1.GetControllerOf(job)
	if owner == nil {
		return false
	}
	switch owner.Kind {
	case "CronJob":
		return owner.Name == cron.Name && owner.UID == cron.UID
	case appKind:
		runAt := job.Annotations[annotationManualRunAt]
		if runAt == "" {
			runAt = app.Spec.RunAt // the current legacy manual Job has a known identity
		}
		return owner.Name == app.Name && owner.UID == app.UID && isManualRunJob(app.Name, runAt, job.Name)
	default:
		return false
	}
}

// jobSettled reports whether a Job has reached a terminal condition.
func jobSettled(job *batchv1.Job) bool {
	for _, c := range job.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		if c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed {
			return true
		}
	}
	return false
}

// manualRunSettled reports whether the manual run named by the current
// spec.runAt is over — so the stable runAt value must not recreate its Job.
// A later trigger changes runAt, producing a different Job name, so a genuine
// replacement is created normally.
//
// w4/m114 t001: this used to consult ONLY spec.cancelRun, which is a single
// slot the backend overwrites on every cancel. Live on 2026-09-17 a user
// canceled their manual run `…-run-2207ebf1`, then canceled an unrelated
// scheduled run four minutes later — overwriting the slot — and the canceled
// manual run came back `pending` and EXECUTED two fresh attempts. Three facts
// composed: the slot moved off the manual job, nothing clears spec.runAt when
// its job ends, and the job itself had been deleted by the cancel, so
// ensureManualRun saw runAt set + job absent + guard false and recreated it.
// (Suspend/resume only delayed the effect; the minimal repro needs no suspend
// at all — trigger, cancel the manual run, cancel any other run.)
//
// Terminal history and the cancellation intent establish that a run is over.
// The separate ManualRunHandledAt acknowledgement prevents replay after these
// bounded records disappear; it is not consulted here because a materialized
// Job can still be running. The operator never clears backend-owned spec.runAt.
func manualRunSettled(app *appv1alpha1.App) bool {
	if app.Spec.RunAt == "" {
		return false
	}
	if manualRunCanceledInSpec(app.Spec, app.Name, app.Spec.RunAt) {
		return true
	}
	for _, run := range app.Status.Runs {
		if !isManualRunJob(app.Name, app.Spec.RunAt, run.Name) {
			continue
		}
		return appv1alpha1.CronRunStatusTerminal(run.Status)
	}
	return false
}

// cronRunBackoffLimit is every cron run's Job backoffLimit: a failed run is
// reported failed and the next tick runs on time, never retried in place.
const cronRunBackoffLimit = 0

// manualRunStartHold is how long a triggered run waits, from the trigger's
// runAt, before its Job is created. A Job's Pod starts within a second of its
// creation, faster than a cancel sent right after the trigger reaches the
// operator, so without the hold a run canceled at API speed still executed
// (w4/m300 t010, production 2026-11-16: 2 of 9 cancels sent 0.3 s after the
// trigger started a Pod). On render.com a run canceled right after its
// trigger never starts either. The hold is measured from runAt, which bex-api
// stamps before it answers the trigger, and a cancel lands only after the
// trigger's answer and the cancel's own authorization and actor record. On
// production those took up to 8 s between them, so a 2 s hold still let 3 of
// 19 cancels sent 0.3 s after the trigger's answer start their run
// (2026-11-16, pin 7aaa8700befa). 10 s covers that tail, and a Render run
// takes longer than that to start anyway.
const manualRunStartHold = 10 * time.Second

// ensureManualRun creates the one-off Job for the current spec.runAt if it does
// not already exist. The Job carries labelApp (so it shows up in run history) and
// is owned by the App (so it is garbage-collected with it). A positive duration
// means the trigger is still inside manualRunStartHold: nothing was created,
// and the caller requeues after that long.
func (r *AppReconciler) ensureManualRun(ctx context.Context, app *appv1alpha1.App, template corev1.PodTemplateSpec) (time.Duration, error) {
	if manualRunHandled(app) {
		return 0, nil
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace,
	}}
	err := r.buildPlaneClient().Get(ctx, client.ObjectKeyFromObject(job), job)
	if err == nil {
		return 0, r.acknowledgeManualRun(ctx, app)
	}
	if !apierrors.IsNotFound(err) {
		return 0, err
	}
	if wait := manualRunHoldRemaining(app.Spec.RunAt, time.Now()); wait > 0 {
		return wait, nil
	}
	// The App was read at the start of a reconcile that may have taken seconds.
	// A cancel or a replacing trigger that landed since must win: creating the
	// Job now would execute a run already reported canceled (w4/m300 t010). The
	// spec update requeues this App, and the next pass sees it.
	if superseded, err := r.manualRunSuperseded(ctx, app); err != nil || superseded {
		return 0, err
	}
	job.Labels = template.Labels
	job.Annotations = map[string]string{annotationManualRunAt: app.Spec.RunAt}
	job.Spec.Template = template
	applyCronJobRunPolicy(&job.Spec)
	if err := controllerutil.SetControllerReference(app, job, r.Scheme); err != nil {
		return 0, err
	}
	if err := r.buildPlaneClient().Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
		return 0, err
	}
	return 0, r.acknowledgeManualRun(ctx, app)
}

// manualRunHoldRemaining is how much of manualRunStartHold is left for a
// trigger stamped runAt. An unparseable runAt is not held, and a runAt ahead
// of the operator's clock (skew with bex-api) is held at most
// manualRunStartHold: the hold only narrows a race and must never keep a run
// from starting.
func manualRunHoldRemaining(runAt string, now time.Time) time.Duration {
	at, err := time.Parse(time.RFC3339Nano, runAt)
	if err != nil {
		return 0
	}
	return min(max(at.Add(manualRunStartHold).Sub(now), 0), manualRunStartHold)
}

// manualRunSuperseded re-reads the App past the informer cache and reports
// whether the trigger this reconcile is about to materialize has since been
// replaced, canceled or suspended.
func (r *AppReconciler) manualRunSuperseded(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	fresh := &appv1alpha1.App{}
	if err := cmp.Or(r.APIReader, client.Reader(r.Client)).Get(ctx, client.ObjectKeyFromObject(app), fresh); err != nil {
		return false, err
	}
	return fresh.Spec.RunAt != app.Spec.RunAt || fresh.Spec.Suspended || manualRunCanceledInSpec(fresh.Spec, app.Name, app.Spec.RunAt), nil
}

type cronRunObservation struct {
	runs           []appv1alpha1.CronRun
	pullRequeue    time.Duration
	deletingFailed bool
}

// observeCronRuns projects the App's cron run history and bounds active runs
// whose Pod cannot pull its image or resolve its container configuration
// (w35/m932).
func (r *AppReconciler) observeCronRuns(ctx context.Context, app *appv1alpha1.App, cron *batchv1.CronJob, now time.Time) (cronRunObservation, error) {
	var jobs batchv1.JobList
	if err := r.buildPlaneClient().List(ctx, &jobs, client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name}); err != nil {
		return cronRunObservation{}, err
	}
	items := jobs.Items
	pendingCancels := appv1alpha1.PendingCronRunCancellations(app.Spec)
	cancelsByName := make(map[string]appv1alpha1.CronRunCancellation, len(pendingCancels))
	for _, c := range pendingCancels {
		cancelsByName[c.Name] = c
	}
	prior := make(map[string]appv1alpha1.CronRun, len(app.Status.Runs))
	priorIdx := make(map[string]int, len(app.Status.Runs))
	for idx, run := range app.Status.Runs {
		prior[run.Name] = run
		priorIdx[run.Name] = idx
	}
	// w4/m210: every observation — a live Job or a retained terminal record —
	// competes on one chronological clock and the cap applies once, after the
	// merge. Absence from the bounded status used to mean "new", so an old
	// completed Job whose record had been evicted jumped back to the head.
	entries := make([]cronRunEntry, 0, len(items)+len(app.Status.Runs))
	jobByName := make(map[string]*batchv1.Job, len(items))
	podsByJob := make(map[string][]corev1.Pod, len(items))
	fallbackImage := cmp.Or(app.Status.Image, app.Spec.Image)
	var obs cronRunObservation
	for i := range items {
		job := &items[i]
		if err := r.enforceCronRunDeadline(ctx, app, cron, job); err != nil {
			return cronRunObservation{}, err
		}
		jobByName[job.Name] = job
		run := toCronRun(job)
		key := jobStartKey(job)
		run.OrderedAt = key.UTC().Format(time.RFC3339)
		alreadyTerminal := false
		if old, ok := prior[run.Name]; ok {
			alreadyTerminal = appv1alpha1.CronRunStatusTerminal(old.Status)
			mergePriorCronRun(&run, old)
		}
		if err := r.observeActiveCronJob(ctx, app, cron, job, &run, cancelsByName, alreadyTerminal, fallbackImage, now, &obs, podsByJob); err != nil {
			return cronRunObservation{}, err
		}
		// A live Job keeps its prior index too, so a tie with a retained record
		// keeps the order the status already showed.
		idx, ok := priorIdx[run.Name]
		if !ok {
			idx = -1
		}
		entries = append(entries, cronRunEntry{run: run, key: key, priorIdx: idx})
	}
	// Kubernetes may garbage-collect terminal Jobs (and cancellation deletes its
	// Job by definition). Retain terminal entries already captured in status so
	// the first-class run ids and cursor history remain stable across reads.
	for idx, old := range app.Status.Runs {
		if _, ok := jobByName[old.Name]; ok {
			continue
		}
		if c, ok := cancelsByName[old.Name]; ok {
			old.Status = appv1alpha1.CronRunCanceled
			old.FinishedAt = c.RequestedAt
		}
		switch old.Status {
		case appv1alpha1.CronRunSucceeded, appv1alpha1.CronRunFailed, appv1alpha1.CronRunCanceled:
			entries = append(entries, cronRunEntry{run: old, key: retainedRunKey(old), priorIdx: idx})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].newerThan(entries[j]) })
	if len(entries) > maxCronRuns {
		entries = entries[:maxCronRuns]
	}
	obs.runs = r.settleCronRunObservations(ctx, entries, jobByName, prior, podsByJob)
	return obs, nil
}

// mergePriorCronRun carries observed start times and recorded terminal
// outcomes from a previous App.status.runs entry onto the freshly projected run.
func mergePriorCronRun(run *appv1alpha1.CronRun, old appv1alpha1.CronRun) {
	if run.StartedAt == "" {
		run.StartedAt = old.StartedAt
	}
	if old.ContainerStartedAt != "" {
		run.ContainerStartedAt = old.ContainerStartedAt
	}
	if old.ContainerStartTracked {
		run.ContainerStartTracked = true
	}
	if old.Status == appv1alpha1.CronRunCanceled {
		run.Status, run.FinishedAt = old.Status, old.FinishedAt
	}
	if old.Status == appv1alpha1.CronRunFailed {
		// A run failed for a pull error has its Job foreground-deleted
		// without a Kubernetes JobFailed condition, and an evicted run
		// whose process exited 0 on SIGTERM leaves its Job JobComplete,
		// so carry both recorded failures forward until the Job
		// disappears (and finish deleting a pull-failed Job if an
		// earlier pass crashed mid-step).
		if run.Status == appv1alpha1.CronRunFailed ||
			old.FailureReason == appv1alpha1.CronRunReasonImagePullFailed ||
			old.FailureReason == appv1alpha1.CronRunReasonEvicted {
			run.Status = appv1alpha1.CronRunFailed
			if run.FinishedAt == "" {
				run.FinishedAt = old.FinishedAt
			}
			run.FailureReason, run.ExitCode, run.MemoryLimit = old.FailureReason, old.ExitCode, old.MemoryLimit
			run.FailureMessage, run.Image = old.FailureMessage, old.Image
		}
	}
}

// observeActiveCronJob applies pending cancel intent, captures container start
// for active Jobs, and reconciles image-pull failures on owned unsettled Jobs.
func (r *AppReconciler) observeActiveCronJob(
	ctx context.Context,
	app *appv1alpha1.App,
	cron *batchv1.CronJob,
	job *batchv1.Job,
	run *appv1alpha1.CronRun,
	cancelsByName map[string]appv1alpha1.CronRunCancellation,
	alreadyTerminal bool,
	fallbackImage string,
	now time.Time,
	obs *cronRunObservation,
	podsByJob map[string][]corev1.Pod,
) error {
	if c, ok := cancelsByName[run.Name]; ok {
		run.Status = appv1alpha1.CronRunCanceled
		run.FinishedAt = c.RequestedAt
		run.FailureReason, run.ExitCode, run.MemoryLimit = "", nil, ""
		run.FailureMessage, run.Image = "", ""
		return nil
	}
	if ownedCronRun(app, cron, job) && !jobSettled(job) {
		var pods []corev1.Pod
		if run.Status == appv1alpha1.CronRunRunning && job.DeletionTimestamp.IsZero() {
			var err error
			pods, err = r.listCronJobPods(ctx, job)
			if err != nil {
				return err
			}
			podsByJob[run.Name] = pods
			observeCronRunContainerStartFromPods(run, pods)
		}
		requeue, deleting, err := r.reconcileCronJobPullFailure(ctx, app, job, run, pods, fallbackImage, now)
		if err != nil {
			return err
		}
		if deleting {
			obs.deletingFailed = true
		} else if requeue > 0 {
			obs.pullRequeue = soonerRequeue(obs.pullRequeue, requeue)
		}
		return nil
	}
	if !alreadyTerminal && run.Status == appv1alpha1.CronRunRunning {
		if pods, err := r.listCronJobPods(ctx, job); err == nil {
			podsByJob[run.Name] = pods
			observeCronRunContainerStartFromPods(run, pods)
		}
	}
	return nil
}

// settleCronRunObservations probes newly-terminal Jobs once while their Pods
// still exist to capture container start times, failure reasons, and platform
// disruptions, then normalizes canceled starts.
func (r *AppReconciler) settleCronRunObservations(
	ctx context.Context,
	entries []cronRunEntry,
	jobByName map[string]*batchv1.Job,
	prior map[string]appv1alpha1.CronRun,
	podsByJob map[string][]corev1.Pod,
) []appv1alpha1.CronRun {
	runs := make([]appv1alpha1.CronRun, 0, len(entries))
	for _, e := range entries {
		run := e.run
		if job, ok := jobByName[run.Name]; ok {
			if old, ok := prior[run.Name]; !ok || !appv1alpha1.CronRunStatusTerminal(old.Status) {
				pods, listed := podsByJob[run.Name]
				if !listed && (run.ContainerStartedAt == "" || run.Status == appv1alpha1.CronRunFailed || run.Status == appv1alpha1.CronRunSucceeded) {
					if p, err := r.listCronJobPods(ctx, job); err == nil {
						pods, listed = p, true
						observeCronRunContainerStartFromPods(&run, pods)
					}
				}
				if listed {
					observeCronRunFailureForPods(job, &run, pods)
				} else {
					r.observeCronRunFailure(ctx, job, &run)
				}
			}
		}
		dropStartAfterCancel(&run)
		runs = append(runs, run)
	}
	return runs
}

// dropStartAfterCancel clears the start of a canceled run whose Job or
// container started only after the cancel: the run was canceled before it
// started, and its record must never read startedAt later than finishedAt
// (w4/m300 t010, w35/m934).
func dropStartAfterCancel(run *appv1alpha1.CronRun) {
	if run.Status != appv1alpha1.CronRunCanceled {
		return
	}
	finished, err := time.Parse(time.RFC3339Nano, run.FinishedAt)
	if err != nil {
		return
	}
	if run.StartedAt != "" {
		if started, err := time.Parse(time.RFC3339Nano, run.StartedAt); err == nil && started.After(finished) {
			run.StartedAt = ""
			run.ContainerStartedAt = ""
			run.ContainerStartTracked = false
			return
		}
	}
	if run.ContainerStartedAt != "" {
		if started, err := time.Parse(time.RFC3339Nano, run.ContainerStartedAt); err == nil && started.After(finished) {
			run.ContainerStartedAt = ""
			if run.StartedAt != "" {
				run.ContainerStartTracked = true
			}
		}
	}
}

// cronRunEntry is one candidate for the bounded run history: its run record,
// the clock it orders by, and where it sat in the prior status (-1 if new).
type cronRunEntry struct {
	run      appv1alpha1.CronRun
	key      time.Time
	priorIdx int
}

// newerThan orders the history newest first: by clock, then — for equal
// clocks — by the order the prior status already showed (a new run before a
// retained one), then by Job name, so every pass picks the same ten.
func (e cronRunEntry) newerThan(o cronRunEntry) bool {
	if !e.key.Equal(o.key) {
		return e.key.After(o.key)
	}
	if e.priorIdx != o.priorIdx {
		return e.priorIdx < o.priorIdx
	}
	return e.run.Name > o.run.Name
}

// retainedRunKey recovers a retained record's ordering clock: the persisted
// OrderedAt, else its StartedAt.
func retainedRunKey(run appv1alpha1.CronRun) time.Time {
	for _, v := range []string{run.OrderedAt, run.StartedAt} {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

// jobStartKey orders runs by when they started, falling back to creation time for
// a Job the scheduler has not started yet.
func jobStartKey(job *batchv1.Job) time.Time {
	if job.Status.StartTime != nil {
		return job.Status.StartTime.Time
	}
	return job.CreationTimestamp.Time
}

// toCronRun projects a Job's status onto the CR's run-history shape.
func toCronRun(job *batchv1.Job) appv1alpha1.CronRun {
	run := appv1alpha1.CronRun{Name: job.Name, Status: appv1alpha1.CronRunRunning}
	if job.Status.StartTime != nil {
		run.StartedAt = job.Status.StartTime.UTC().Format(time.RFC3339)
	}
	for _, c := range job.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		switch c.Type {
		case batchv1.JobComplete:
			run.Status = appv1alpha1.CronRunSucceeded
			run.FinishedAt = c.LastTransitionTime.UTC().Format(time.RFC3339)
		case batchv1.JobFailed:
			run.Status = appv1alpha1.CronRunFailed
			run.FinishedAt = c.LastTransitionTime.UTC().Format(time.RFC3339)
		}
	}
	if run.FinishedAt == "" && job.Status.CompletionTime != nil {
		run.FinishedAt = job.Status.CompletionTime.UTC().Format(time.RFC3339)
	}
	return run
}

// cronPodSpec is the pod template shared by the CronJob's jobTemplate and any
// one-off RunAt Job: the built image run to completion (RestartPolicyNever), with
// the App's env. A cron container declares no port — it is not an HTTP server.
// spec.command, when set, overrides the image's default entrypoint/cmd via a
// shell (Render's cron "Command" field), or on a native image its CMD only;
// empty leaves the image's own command.
func (r *AppReconciler) cronPodSpec(app *appv1alpha1.App, image string, port int, labels map[string]string, launch launchMode, gitCommit string) corev1.PodTemplateSpec {
	platform := platformEnv(app, platformEnvInputs{baseDomain: r.BaseDomain, gitCommit: gitCommit})
	container := corev1.Container{
		Name:            appContainerName,
		Image:           image,
		ImagePullPolicy: tenantImagePullPolicy,
		Env:             withPlatformEnv(appEnv(app, port), platform),
		EnvFrom:         envFromSources(app),
		Resources:       resourcesForTier(app.Spec.Tier),
		SecurityContext: appSecCtx(app.Spec),
	}
	command := app.Spec.Command
	if command == "" && (launch == launchNativeArgs || shellRunsStartCommand(app, image, launch)) {
		command = app.Spec.StartCommand
	}
	switch {
	case command == "":
	case runsNativeEntrypoint(app, image, launch):
		// A native image, the cron's own build or a linked native build
		// source's (w2/m262): bash arguments to its native-init entrypoint, as
		// a native service runs, so the run finds the secret files mounted for
		// it in the service root (w8/350).
		container.Args = nativeStartArgs(command)
	default:
		container.Command = shellCommand(command)
	}
	spec := corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
		EnableServiceLinks:           new(false),
		RestartPolicy:                corev1.RestartPolicyNever,
		AutomountServiceAccountToken: new(false),
	}
	// Secret files reach the cron run's container the same way as a Deployment's.
	if vol, mount := secretFileMounts(app); vol != nil {
		container.VolumeMounts = []corev1.VolumeMount{*mount}
		spec.Volumes = []corev1.Volume{*vol}
	}
	spec.Containers = []corev1.Container{container}
	// Authenticate the pull under an auth-enabled registry (w7/m8) — owned here so
	// every caller of cronPodSpec gets it without a post-hoc patch at each site.
	spec.ImagePullSecrets = r.imagePullSecrets(app, image)
	spec.HostUsers = appHostUsers(app.Spec.ContainerPolicy, r.userNamespacesFor(app))
	withElixirNodeHostname(&spec, app)
	execution.PlaceOnServingPool(&spec, tiers.Compute.ServingPool(app.Spec.Tier))
	// A run the autoscaler can wait out may start on the overflow pool
	// (ADR053 § Overflow onto cpx); its safe-to-evict pin below keeps the
	// node until the run ends.
	execution.TolerateOverflow(&spec)
	// Last, always — this PodSpec is built from nothing every pass. See
	// server_defaults.go.
	applyPodSpecServerDefaults(&spec)
	tmpl := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: appPolicyLabels(app, labels)},
		Spec:       spec,
	}
	pinCronPodAgainstScaleDown(&tmpl)
	return tmpl
}

// pinCronPodAgainstScaleDown marks a cron run pod template un-evictable by the
// cluster autoscaler so node scale-down never kills an active run (w35/m933).
// Cluster Autoscaler ignores terminated (Succeeded/Failed) pods, so a node is
// still reclaimed once the run finishes.
func pinCronPodAgainstScaleDown(tpl *corev1.PodTemplateSpec) {
	metav1.SetMetaDataAnnotation(&tpl.ObjectMeta, safeToEvictAnnotation, "false")
}

// isManualRunJob reports whether jobName is the manual run for runAt: every
// check that settles, pauses for, cancels or preempts it reads the run by it.
func isManualRunJob(appName, runAt, jobName string) bool {
	return runAt != "" && jobName == appv1alpha1.ManualCronRunJobName(appName, runAt)
}

// reconcileOpenSandbox runs the revision as an OpenSandbox sandbox (host runtime).
func (r *AppReconciler) reconcileOpenSandbox(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// Suspend: real pause (checkpoint snapshot) on this runtime.
	if app.Spec.Suspended {
		if app.Status.SandboxID != "" {
			if err := r.Runtime.Pause(ctx, app.Status.SandboxID); err != nil {
				return r.fail(ctx, app, "PauseFailed", err)
			}
		}
		app.Status.Phase = appv1alpha1.PhaseHibernated
		app.Status.ObservedGeneration = app.Generation
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonSuspended,
			Message: "sandbox paused (snapshot kept)", ObservedGeneration: app.Generation,
		})
		if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// Resume a paused sandbox instead of creating a new one. The host port
	// changes across pause/resume, so re-read the endpoint from the Target.
	if app.Status.Phase == appv1alpha1.PhaseHibernated && app.Status.SandboxID != "" {
		if target, err := r.Runtime.Resume(ctx, app.Status.SandboxID, port); err == nil {
			app.Status.Phase = appv1alpha1.PhaseRunning
			app.Status.Endpoint = fmt.Sprintf("%s:%d%s", target.Host, target.Port, target.Prefix)
			app.Status.URL = target.URL()
			app.Status.ObservedGeneration = app.Generation
			meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Resumed",
				Message: "sandbox resumed", ObservedGeneration: app.Generation,
			})
			if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
				return ctrl.Result{}, err
			}
			log.Info("app resumed (opensandbox)", "name", app.Name, "url", app.Status.URL)
			return ctrl.Result{}, nil
		}
		log.Info("resume failed; creating a fresh sandbox", "name", app.Name)
	}

	r.setPhase(ctx, app, appv1alpha1.PhaseDeploying, "Deploying", "Starting revision for "+image)
	old := app.Status.SandboxID
	id, err := r.Runtime.Create(ctx, image, port, nil, string(app.UID))
	if err != nil {
		if id != "" {
			_ = r.Runtime.Delete(ctx, id)
		}
		return r.fail(ctx, app, "DeployFailed", err)
	}
	target, err := r.Runtime.Endpoint(ctx, id, port)
	if err != nil {
		_ = r.Runtime.Delete(ctx, id)
		return r.fail(ctx, app, "EndpointFailed", err)
	}

	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.Image = image
	app.Status.SandboxID = id
	app.Status.Endpoint = fmt.Sprintf("%s:%d%s", target.Host, target.Port, target.Prefix)
	app.Status.URL = target.URL()
	app.Status.ActiveRevision = releaseRevision(app)
	app.Status.ObservedGeneration = app.Generation
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Deployed",
		Message: "revision running", ObservedGeneration: app.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
		return ctrl.Result{}, err
	}
	if old != "" && old != id {
		_ = r.Runtime.Delete(ctx, old)
	}
	log.Info("app running (opensandbox)", "name", app.Name, "image", image, "url", app.Status.URL)
	return ctrl.Result{}, nil
}

// portEnvName is the operator-owned environment variable carrying the injected
// port — the one env invariant the CRD contract promises (see appEnv).
const portEnvName = "PORT"

// appEnv builds the container's environment: the user's spec.env (literal
// config) first, then PORT last. port is the serving port, which already is
// the service's own PORT when it set one (envPort, w5/m149), so the container
// entry restates the user's value rather than overriding it, and the port the
// process reads equals the port the platform routes to. The one exception is
// a port bex found rather than was told, by detection or from a web image:
// PORT stays the default, as on Render, and only the routing follows the port
// the process listens on (processPort, w8/267, w4/615). Secret-backed
// variables arrive separately through envFrom (envFromSources); a container-level
// Env entry overrides an envFrom key of the same name, so PORT wins over both.
// A ValueFrom.SecretKeyRef entry (a bex.yml fromDatabase reference, w1/m24)
// becomes a corev1 EnvVar.ValueFrom.SecretKeyRef — non-optional, so a service
// waiting on its Database stays Pending until the CNPG connection Secret exists.
func appEnv(app *appv1alpha1.App, port int) []corev1.EnvVar {
	env := make([]corev1.EnvVar, 0, len(app.Spec.Env)+1)
	for _, e := range app.Spec.Env {
		if e.Name == portEnvName {
			continue // restated last as the serving port (envPort, w5/m149)
		}
		// A sync before w8/302 could write a nameless variable, which no
		// process can read and which makes Kubernetes refuse the whole pod
		// template: skipping it lets an App that carries one roll again.
		if e.Name == "" {
			continue
		}
		ev := corev1.EnvVar{Name: e.Name, Value: execution.KubernetesLiteral(e.Value)}
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			ev.Value = ""
			ev.ValueFrom = &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: e.ValueFrom.SecretKeyRef.Name},
					Key:                  e.ValueFrom.SecretKeyRef.Key,
				},
			}
		}
		env = append(env, ev)
	}
	env = append(env, corev1.EnvVar{Name: portEnvName, Value: strconv.Itoa(processPort(app, port))})
	return env
}

// envFromSources wires the App's secret-backed env into the container: each linked
// environment group's "<evg-id>-env" Secret (spec.envFromSecrets) FIRST, then the
// service's own "<name>-env" Secret (active spec reference or save-only pending
// annotation) LAST. Kubernetes applies
// envFrom sources in order and the last wins on a key collision, so a service's own
// variable overrides a linked group's — matching Render (docs/ADR013-secrets.md). The
// group sources are marked optional so a briefly-absent group Secret can't wedge
// the pod; the service's own set keeps its original (non-optional) shape. No
// active or pending service reference => no service envFrom.
func envFromSources(app *appv1alpha1.App) []corev1.EnvFromSource {
	var out []corev1.EnvFromSource
	optional := true
	// snapshotOrSource substitutes this release's immutable copy when one is active
	// (w1/m152). The ORDER is untouched: groups first, the service's own last, so
	// the documented precedence stays a property of list position and the existing
	// precedence tests keep covering it.
	for _, name := range app.Spec.EnvFromSecrets {
		if name == "" {
			continue
		}
		out = append(out, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: snapshotOrSource(app, name)},
				Optional:             &optional,
			},
		})
	}
	if name := runtimeEnvSecret(app); name != "" {
		out = append(out, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: snapshotOrSource(app, name)},
			},
		})
	}
	return out
}

// secretFilesVolumeName is the single projected volume carrying every secret-file
// source, mounted read-only at secretFilesMountPath.
const (
	secretFilesVolumeName = "bex-secret-files"
	secretFilesMountPath  = "/etc/secrets"
)

// secretFileSources is the ordered list of secret-file Secrets an App's
// /etc/secrets view merges: spec.filesFromSecrets plus a save-only pending
// service-file annotation (docs/ADR013-secrets.md — secret files). Each named
// Secret's keys become files "/etc/secrets/<key>" and a LATER source wins a
// duplicate name. A service's own files ("<name>-files") and each linked
// group's files ("<evg-id>-files") all appear here. The runtime projection
// (secretFileMounts) and the native build (projectNativeBuildFiles) both
// iterate this one list, so build-time and runtime precedence cannot drift.
func secretFileSources(app *appv1alpha1.App) []string {
	sources := app.SavedFileSecrets()
	for i, source := range sources {
		sources[i] = snapshotOrSource(app, source)
	}
	return sources
}

// secretFileMounts projects secretFileSources into one read-only /etc/secrets
// volume + mount, each source optional so an absent one contributes no files
// rather than failing the mount. No sources => (nil, nil): no volume,
// unchanged behavior.
func secretFileMounts(app *appv1alpha1.App) (*corev1.Volume, *corev1.VolumeMount) {
	names := secretFileSources(app)
	if len(names) == 0 {
		return nil, nil
	}
	optional := true
	sources := make([]corev1.VolumeProjection, 0, len(names))
	for _, name := range names {
		sources = append(sources, corev1.VolumeProjection{
			Secret: &corev1.SecretProjection{
				LocalObjectReference: corev1.LocalObjectReference{Name: name},
				Optional:             &optional,
			},
		})
	}
	vol := &corev1.Volume{
		Name:         secretFilesVolumeName,
		VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: sources}},
	}
	mount := &corev1.VolumeMount{Name: secretFilesVolumeName, MountPath: secretFilesMountPath, ReadOnly: true}
	return vol, mount
}

// runtimeEnvSecret includes save-only pending configuration. A retained
// release has already selected its own sources before this projection.
func runtimeEnvSecret(app *appv1alpha1.App) string {
	return app.SavedEnvSecret()
}

// effectiveReplicas derives the Deployment size: spec.replicas (default 1),
// overridden to 0 while suspended. spec.replicas itself is never rewritten —
// it keeps meaning "how many when running", so resume knows what to restore.
func effectiveReplicas(app *appv1alpha1.App) int32 {
	if app.Spec.Suspended {
		return 0
	}
	return awakeReplicas(app)
}

// awakeReplicas is spec.replicas (default 1): the size the App runs at when it
// is not suspended, and the size the release a Resume opened rolls out at
// while the App still reads suspended (w5/m773).
func awakeReplicas(app *appv1alpha1.App) int32 {
	if app.Spec.Replicas == 0 {
		return 1
	}
	return app.Spec.Replicas
}

// parkedBySuspend reports an App its owner's suspension parks: suspended, and
// not rolling out the release its Resume opened (appv1alpha1.App.ResumeRolling,
// w5/m773). That release builds, runs its pre-deploy step and rolls out like any
// deploy's, while its public host keeps the suspended answer (suspendedRoutable
// reads spec.suspended alone) until bex-api lifts the suspension once its deploy
// is live (appv1alpha1.AnnotationResumeReleaseGeneration).
func parkedBySuspend(app *appv1alpha1.App) bool {
	return app.Spec.Suspended && !app.ResumeRolling()
}

// clampReplicas is the operator's last bound on a Deployment replica target:
// never negative, never above the ceiling. Autoscaling min/max on a
// hand-applied App CR are attacker-controlled integers; without this clamp
// they become spec.replicas on a shared cluster (codex round-15 #1).
//
// The ceiling is the plan's instance cap when the App's running tier carries
// one (w6/m118 — free pins to 1; w6/m795 — read App.RunningTier so a save-only
// paid plan upgrade under w6/m609 cannot launch >1 Free pod before deploy),
// else the platform-wide MaxReplicas. This is the
// same threat one field over: the API refuses over-cap writes (backend t003),
// but a hand-applied CR or a projector bug that stamps a larger spec.replicas
// must still never run more pods than the plan allows. The bound is read from
// the reviewed tier catalog, not a literal "free" test, so mechanism keeps no
// second copy of the policy. An untiered/bare CR has no plan cap (only
// MaxReplicas), matching how such an App also gets no tier resource limits.
func clampReplicas(app *appv1alpha1.App, n int32) int32 {
	if n <= 0 {
		return 0
	}
	ceiling := appv1alpha1.MaxReplicas
	if cap, ok := tiers.Compute.InstanceCap(app.RunningTier()); ok && cap < ceiling {
		ceiling = cap
	}
	if n > ceiling {
		return ceiling
	}
	return n
}

// rolloutStallDiagnosis is stuckPodMessage plus, for an image-port private
// service whose TCP check never connects, the ports bex expected the process to
// listen on (w6/m148) — Render's "no open ports detected", in bex's terms — and
// what the port scan of a failing check found: a web or private service's own
// listener (w8/177, w8/m504) or a private image's primary (w3/m273 t010).
func (r *AppReconciler) rolloutStallDiagnosis(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, port int) (string, string) {
	reason, msg := r.stuckPodMessage(ctx, app, dep, crashHintPort(app, port))
	if reason == reasonHealthCheckFailing {
		// A process listening only on localhost serves, so a background
		// worker is no alternative, and the localhost hint names the fix the
		// image's port hint would: bind 0.0.0.0 on the port in PORT (w8/394).
		if localhost := r.detectLocalhostAfterDiscovery(ctx, app, dep, port); localhost != "" {
			msg += localhost + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintNoHTTPDiscovered)
		} else {
			msg += imageStallNote(app, port)
		}
		msg += envPortStallHint(app, port)
		msg += r.detectBoundPort(ctx, app, dep, port)
		msg += r.detectPrivatePrimary(ctx, app, dep, port)
	}
	return reason, msg
}

// imageStallNote is imagePortStallHint plus, for a web service whose startup
// discovery found no HTTP listener, that fact. It says no more: the discovery
// does not record whether another, non-HTTP port was open, so advice to "set
// PORT to the HTTP listener" would mislead a process that listens nowhere
// (w21/059); the hint's own advice covers both.
func imageStallNote(app *appv1alpha1.App, port int) string {
	note := imagePortStallHint(app, port)
	if webImageHTTPUnfound(app) {
		note += appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintNoHTTPDiscovered)
	}
	return note
}

// imagePortStallHint names the primary bex selected from the image and the
// TCP ports the image declares, so a server bound elsewhere (or only to
// localhost) is told what to listen on. Empty for configured ports and for an
// HTTP health check, whose failure is about the path rather than the listener.
//
// A primary the owner chose (a service port or its PORT env) is not one the
// image declared: the network carries it alongside the image's ports. The hint
// then calls it configured and lists only the others (w4/m243 t011).
//
// A web service's PORT is envPortStallHint's, so the env cases here are a
// private image service's. A web service with no port of its own is given
// Render's PORT whatever its image declares (w4/615), and a listener there is
// served (w8-routine/m818), so its hint names that PORT beside the declared
// ports (w8-routine/431).
func imagePortStallHint(app *appv1alpha1.App, port int) string {
	network := app.Status.ImageNetwork
	if !app.Spec.HasImagePorts() || app.Spec.HTTPHealthCheckPath() != "" || network == nil || len(network.Ports) == 0 ||
		envPortScanned(app, port) {
		return ""
	}
	env := app.Status.EnvPort > 0
	configured := env || appv1alpha1.IsConfiguredPortMode(app.Spec.PortMode)
	declared := make([]string, 0, len(network.Ports))
	for _, p := range network.Ports {
		if !configured || int(p) != port {
			declared = append(declared, strconv.Itoa(int(p)))
		}
	}
	// A PORT variable wins over any port setting, so the hint names it and
	// only changing it helps (w4/m323).
	var code string
	switch {
	case !configured && network.NoDeclaredPorts:
		code = appv1alpha1.DeployReasonHintImageDefaultPort
	case !configured && isWebService(app):
		code = appv1alpha1.DeployReasonHintWebImageDeclaredPorts
	case !configured:
		code = appv1alpha1.DeployReasonHintImageDeclaredPorts
	case len(declared) == 0 && env:
		code = appv1alpha1.DeployReasonHintEnvPortOnly
	case len(declared) == 0:
		code = appv1alpha1.DeployReasonHintConfiguredPortOnly
	case env:
		code = appv1alpha1.DeployReasonHintEnvPortDeclared
	default:
		code = appv1alpha1.DeployReasonHintConfiguredPortDeclared
	}
	return appv1alpha1.FormatDeployReason(code, portParam(int32(port)),
		appv1alpha1.DeployReasonParam{Name: "ports", Value: strings.Join(declared, ", ")},
		appv1alpha1.DeployReasonParam{Name: "env", Value: strconv.Itoa(processPort(app, port))}) + backgroundWorkerHint
}

// envPortStallHint names the closed port of a web service whose PORT variable
// sets it (w8/416). Render scans only that port once PORT is set: its staff
// answer that "if you want to disable the port detector and specify the port
// to use with the public proxy, you can set the PORT env var", and its deploy
// log reads "Continuing to scan for open port 8080 (from PORT environment
// variable)". So the hint gives Render's fix, bind PORT or change it, and bex,
// like Render, routes to no other listener (explicitServingPort). The process
// serves, so a background worker is no alternative, and Render's PORT line
// offers none.
func envPortStallHint(app *appv1alpha1.App, port int) string {
	if !envPortScanned(app, port) {
		return ""
	}
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintEnvPortClosed, portParam(int32(port)))
}

// envPortScanned reports a web service whose PORT variable sets port and whose
// failing check is the TCP connect to it, native or image. A Health Check
// Path's failure is about the path, as for imagePortStallHint.
func envPortScanned(app *appv1alpha1.App, port int) bool {
	return isWebService(app) && app.Status.EnvPort > 0 && int(app.Status.EnvPort) == port && app.Spec.HTTPHealthCheckPath() == ""
}

// nodeLossDisruptions are the DisruptionTarget reasons Kubernetes gives a pod
// it removed because of its node rather than its workload: the taint manager
// evicting from a NotReady/unreachable node, and pod GC after the node object
// is gone. Every other reason is left out: a drain (EvictionByEvictionAPI) or
// scheduler preemption is planned, and the kubelet's TerminationByKubelet is
// node-pressure eviction the workload's own usage caused or a graceful node
// shutdown, which is a planned stop too.
var nodeLossDisruptions = map[string]bool{
	"DeletionByTaintManager": true,
	"DeletionByPodGC":        true,
}

// nodeLoss reports an unready instance of dep that is down because of its
// node, as the Ready reason and message to stamp. ReasonNodeLost is a loss for
// good: a pod Kubernetes disrupted for a node reason, one being deleted, or one
// bound to a node that is NotReady or no longer exists. ReasonNodeUnreachable
// is a pod still bound, untouched, to a node that stopped reporting (Ready
// Unknown), which comes back as it was if the node does: a control-plane roll
// that cut the kubelets off the API did that to every worker on 2026-12-11
// (w9/m1192). Any instance lost for good outranks an unreachable one. Empty
// when every unready pod is unready for a reason of its own. Node reads go
// through the cached client; one that fails for any other reason is treated
// as no evidence.
func (r *AppReconciler) nodeLoss(ctx context.Context, dep *appsv1.Deployment) (reason, message string) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return "", ""
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace),
		client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return "", ""
	}
	pods.Items = instancePods(pods.Items)
	unreachable := ""
pods:
	for i := range pods.Items {
		p := &pods.Items[i]
		// A terminal pod (an old evicted or completed one awaiting GC) says
		// nothing about why the instances that serve now are unready.
		if podReady(p) || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, c := range p.Status.Conditions {
			if c.Type != corev1.DisruptionTarget || c.Status != corev1.ConditionTrue {
				continue
			}
			if !nodeLossDisruptions[c.Reason] {
				// Planned: its node may go away next (a drained machine is
				// deleted), which must not read as a node loss.
				continue pods
			}
			if p.Spec.NodeName == "" {
				return appv1alpha1.ReasonNodeLost, fmt.Sprintf("instance %s was lost with its node (%s)", p.Name, c.Reason)
			}
			return appv1alpha1.ReasonNodeLost, fmt.Sprintf("instance %s was lost with node %s (%s)", p.Name, p.Spec.NodeName, c.Reason)
		}
		if p.Spec.NodeName == "" {
			continue
		}
		var node corev1.Node
		err := r.Get(ctx, client.ObjectKey{Name: p.Spec.NodeName}, &node)
		switch {
		case apierrors.IsNotFound(err):
			return appv1alpha1.ReasonNodeLost, fmt.Sprintf("instance %s was lost with node %s (node removed)", p.Name, p.Spec.NodeName)
		case err != nil:
			continue
		}
		for _, c := range node.Status.Conditions {
			if c.Type != corev1.NodeReady || c.Status == corev1.ConditionTrue {
				continue
			}
			// A pod already being deleted is not coming back with its node.
			if c.Status == corev1.ConditionUnknown && p.DeletionTimestamp == nil {
				if unreachable == "" {
					unreachable = fmt.Sprintf("instance %s is on node %s, which stopped reporting (node unreachable)", p.Name, p.Spec.NodeName)
				}
				continue pods
			}
			return appv1alpha1.ReasonNodeLost, fmt.Sprintf("instance %s was lost with node %s (node %s)", p.Name, p.Spec.NodeName, nodeReadyWord(c.Status))
		}
	}
	if unreachable != "" {
		return appv1alpha1.ReasonNodeUnreachable, unreachable
	}
	return "", ""
}

func nodeReadyWord(status corev1.ConditionStatus) string {
	if status == corev1.ConditionUnknown {
		return "unreachable"
	}
	return "not ready"
}

// instancePods drops the App's Job pods from pods listed by its app label. A
// pre-deploy step, a disk snapshot or a disk holder (w6/m559) carries that
// label beside the instances, and a component label no instance does: the
// rule core.OwnAppPods applies for bex-api. A Job pod's state says nothing
// about why the instances are not ready, and its name is no instance's.
func instancePods(pods []corev1.Pod) []corev1.Pod {
	return slices.DeleteFunc(pods, func(p corev1.Pod) bool { return p.Labels[execution.LabelComponent] != "" })
}

// stuckPodMessage inspects the pods behind app's not-yet-ready Deployment
// for a terminal-looking container state and returns an actionable Ready
// condition (reason, message). Empty when the rollout is merely progressing.
// Listed with the cached client: SetupWithManager watches pods, so the
// informer already exists and the read is free.
func (r *AppReconciler) stuckPodMessage(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, port int) (string, string) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return "", ""
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace),
		client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return "", ""
	}
	pods.Items = instancePods(pods.Items)
	// The cache lists in no fixed order: two pods stuck for different reasons
	// must not swap the stall text on every pass.
	slices.SortFunc(pods.Items, func(a, b corev1.Pod) int { return strings.Compare(a.Name, b.Name) })
	for i := range pods.Items {
		p := &pods.Items[i]
		for _, cs := range p.Status.ContainerStatuses {
			w := cs.State.Waiting
			if w == nil {
				continue
			}
			switch w.Reason {
			case crashLoopBackOff:
				return crashLoopBackOff, crashLoopMessage(p, cs, port)
			case imagePullBackOff, "ErrImagePull":
				return imagePullBackOff, r.pullFailureMessage(ctx, p, cs)
			case reasonInvalidImageName, createContainerError:
				if cs.Name != appContainerName || p.DeletionTimestamp != nil || dep.Spec.Template.Labels[labelRevision] == "" ||
					p.Labels[labelRevision] != dep.Spec.Template.Labels[labelRevision] {
					continue
				}
				if w.Reason == reasonInvalidImageName {
					return reasonInvalidImageName, "image reference is invalid: " + w.Message
				}
				// The image was pulled, but the runtime cannot create the
				// container, for example because the image sets a USER that it
				// does not have. The kubelet keeps retrying on this pod, so it
				// never crash-loops or pulls badly, and the deploy timed out
				// with no cause.
				//
				// It can also pass: on a new node the container fails this way
				// until the node has its seccomp profile
				// (deploy/gitops/base/seccomp-profiles.yaml). bex-api records an
				// outage for this reason within seconds, so it is named only
				// once the pod has been on its node as long as a container still
				// being created. The kubelet's text can name the node's own
				// paths, so the message leaves it out.
				if at := predeploy.BoundAt(p); at.IsZero() || time.Since(at) <= containerCreatingStallAfter {
					continue
				}
				return createContainerError,
					"The image was pulled, but its container could not be created. " + predeploy.UncreatedContainerAdvice + "."
			case createContainerConfigError:
				// The pod's configuration cannot be resolved — almost always an
				// env var or file whose Secret/ConfigMap is absent from the
				// service's namespace, or present without the referenced key.
				// The kubelet already names the object precisely ("secret
				// \"dpg-…-app\" not found"), so pass its message through rather
				// than re-deriving a worse one.
				//
				// This class was the 2026-08-08 incident's first failure leg and
				// had no signal at all: the pod never starts, so it never crash-
				// loops and never pulls badly, and the deploy simply timed out as
				// an unexplained health-check failure minutes later (ADR043 D8).
				return createContainerConfigError,
					"container configuration cannot be resolved: " + w.Message +
						" — a referenced Secret or ConfigMap must exist in this service's own namespace and carry the referenced key. " +
						"A linked Postgres or Key Value provides its Secret once the instance is provisioned."
			}
		}
	}
	if reason, msg := pendingPodMessage(pods.Items, time.Now(), func(p *corev1.Pod) bool { return r.nodeComingFor(ctx, p) }); msg != "" {
		return reason, msg
	}
	// No container is Waiting, so nothing above fired. The remaining stall
	// class is the one that used to fall through every layer: a container that
	// is RUNNING and simply never becomes Ready because its health-check probe
	// keeps failing (w4/m112). Diagnose it last, so a pod that is both
	// crash-looping and unready still reports the crash — the stronger signal.
	return probeStallMessage(app, pods.Items)
}

// crashLoopMessage words a crash-looping container's diagnosis while the
// rollout is in flight; the terminal deploy reason (permanentRolloutCrash, the
// deadline) restates it as the instance that stopped (appv1alpha1.TerminalStallText,
// w8/386). A container the kernel killed for exceeding its memory limit reads
// as Render's "Out of memory", naming the pod's limit (its instance type's,
// resourcesForTier): it printed nothing and bound no port, so neither the
// logs nor the port hint apply (w4/630). An exit with code 0 is Render's
// early exit (appv1alpha1.StartupCrashReason).
func crashLoopMessage(pod *corev1.Pod, cs corev1.ContainerStatus, port int) string {
	t, _ := lastExit(cs)
	if t == nil {
		msg := "Container exited " + appv1alpha1.CrashStallWaiting + " — check the service logs for the crash output."
		if port > 0 {
			msg += appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintCrashPortBind,
				appv1alpha1.DeployReasonParam{Name: "port", Value: strconv.Itoa(port)})
		}
		return msg
	}
	if t.Reason == runtimeStartError {
		return startErrorMessage(t.Message)
	}
	if memory := containerMemoryLimit(pod, cs.Name); t.Reason == containerReasonOOMKilled && memory != "" {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonStartupOutOfMemory,
			appv1alpha1.DeployReasonParam{Name: "memory", Value: memory},
			appv1alpha1.DeployReasonParam{Name: "code", Value: strconv.Itoa(int(t.ExitCode))})
	}
	return appv1alpha1.StartupCrashReason(t.ExitCode, port)
}

// containerMemoryLimit is the named container's memory limit ("512Mi"), or ""
// when it has none.
func containerMemoryLimit(pod *corev1.Pod, name string) string {
	for _, c := range pod.Spec.Containers {
		if q, ok := c.Resources.Limits[corev1.ResourceMemory]; ok && c.Name == name && q.Sign() > 0 {
			return q.String()
		}
	}
	return ""
}

// pendingStallGrace and containerCreatingStallAfter keep a merely slow start
// from being reported: a scheduling retry, an ordinary image download, a new
// node that does not have its seccomp profile yet (stuckPodMessage). Live on
// 2026-10-20 new starter-plan pods sat unstarted for the whole 900s budget and
// the deploy closed with only the bare progress deadline: the scheduler's
// verdict lived on the pod and reached no tenant surface (w6/080).
const (
	pendingStallGrace           = time.Minute
	containerCreatingStallAfter = 5 * time.Minute
)

// pendingPodMessage diagnoses a live pod that has not started: unschedulable
// past a scheduling retry, or still creating its container long after it was
// placed on a node. An unschedulable pod the cluster autoscaler is adding a
// node for (nodeComing) is waiting for that node, not out of room.
func pendingPodMessage(pods []corev1.Pod, now time.Time, nodeComing func(*corev1.Pod) bool) (string, string) {
	for i := range pods {
		p := &pods[i]
		if p.DeletionTimestamp != nil || p.Status.Phase != corev1.PodPending {
			continue
		}
		var placedAt time.Time
		for _, c := range p.Status.Conditions {
			if c.Type != corev1.PodScheduled {
				continue
			}
			if c.Status == corev1.ConditionFalse && c.Reason == corev1.PodReasonUnschedulable &&
				now.Sub(c.LastTransitionTime.Time) > pendingStallGrace {
				if nodeComing(p) {
					return appv1alpha1.ReasonUnschedulable, nodeComingMessage
				}
				return appv1alpha1.ReasonUnschedulable, unschedulableMessage(c.Message)
			}
			if c.Status == corev1.ConditionTrue {
				placedAt = c.LastTransitionTime.Time
			}
		}
		if placedAt.IsZero() || now.Sub(placedAt) <= containerCreatingStallAfter {
			continue
		}
		for _, cs := range p.Status.ContainerStatuses {
			if w := cs.State.Waiting; w != nil && w.Reason == appv1alpha1.ReasonContainerCreating {
				return appv1alpha1.ReasonContainerCreating, fmt.Sprintf(
					"the new instance was placed on a node %d minutes ago but its container has still not started"+
						" — the image download or the disk attach is taking unusually long. Nothing has run yet, so there are no service logs.",
					int(now.Sub(placedAt).Minutes()))
			}
		}
	}
	return "", ""
}

// unschedulableMessage keeps the scheduler's resource verdict, which names no
// node, and drops its taint/affinity detail, which describes platform layout.
func unschedulableMessage(scheduler string) string {
	msg := "no node currently has room for this service's instance"
	if short := build.ScarceResources(scheduler); len(short) > 0 {
		msg += " (not enough " + strings.Join(short, ", ") + " free for its compute plan)"
	}
	return msg + ". Nothing has run yet, so there are no service logs; " + unschedulableWaiting + ", or choose a smaller compute plan."
}

// nodeComingMessage is an unschedulable instance's diagnosis while the
// cluster autoscaler adds a node for it (ADR053 § Overflow onto cpx): the wait
// is the node's start, so it names no plan to shrink.
const nodeComingMessage = "a new node is being added for this service's instance, which usually takes a few minutes." +
	" Nothing has run yet, so there are no service logs; " + unschedulableWaiting + "."

// Events the cluster autoscaler records on a pending pod: it started adding
// a node the pod fits on, or no node group can take it (or one is backing
// off after a failed scale-up). A scale-up older than
// scaleUpNodeProvisionTime has either landed or failed: the autoscaler's
// default max-node-provision-time, which bex's pools only shorten.
const (
	eventTriggeredScaleUp    = "TriggeredScaleUp"
	eventNotTriggerScaleUp   = "NotTriggerScaleUp"
	scaleUpNodeProvisionTime = 15 * time.Minute
)

// nodeComingFor reports whether the cluster autoscaler is adding a node for
// pod: its newest scale-up event for this pod is a TriggeredScaleUp within
// scaleUpNodeProvisionTime. The events are listed through the API reader, as
// readHealthCheckResult lists them; with none, or on an error, it reports
// false and the pod reads as out of room.
func (r *AppReconciler) nodeComingFor(ctx context.Context, pod *corev1.Pod) bool {
	if r.APIReader == nil {
		return false
	}
	var events corev1.EventList
	if err := r.APIReader.List(ctx, &events, client.InNamespace(pod.Namespace),
		client.MatchingFields{"involvedObject.name": pod.Name}); err != nil {
		logf.FromContext(ctx).V(1).Info("listing a pending instance's events failed", "pod", pod.Name, "error", err.Error())
		return false
	}
	return scaleUpTriggered(events.Items, pod, time.Now())
}

// scaleUpTriggered is nodeComingFor's verdict on pod's listed events.
func scaleUpTriggered(events []corev1.Event, pod *corev1.Pod, now time.Time) bool {
	var newest *corev1.Event
	for i := range events {
		e := &events[i]
		if (e.Reason != eventTriggeredScaleUp && e.Reason != eventNotTriggerScaleUp) ||
			e.InvolvedObject.Kind != "Pod" || (e.InvolvedObject.UID != "" && e.InvolvedObject.UID != pod.UID) {
			continue
		}
		if newest == nil || eventLastSeen(*e).After(eventLastSeen(*newest)) {
			newest = e
		}
	}
	return newest != nil && newest.Reason == eventTriggeredScaleUp && now.Sub(eventLastSeen(*newest)) < scaleUpNodeProvisionTime
}

// unschedulableWaiting is the in-flight half of an unschedulable diagnosis;
// TerminalStallText swaps it for unschedulableFailed.
const (
	unschedulableWaiting = appv1alpha1.UnschedulableStallWaiting
	unschedulableFailed  = appv1alpha1.UnschedulableStallFailed
)

// runtimeStartError is the terminated-state reason the kubelet records when the
// container runtime could not launch the container's program at all — the
// process never ran, so it produced no output and has no meaningful exit code
// (runc reports 128 with a 1970 start time).
const runtimeStartError = "StartError"

// startErrorMessage explains a crash loop whose last termination was a
// StartError, naming the program only when runc's message identifies it in a
// recognizable shape. The raw OCI message (container ids, shim internals) is
// never passed through. Live on 2026-10-07 a Docker Command on a shell-less
// image (traefik/whoami) was reported as an application crash pointing at
// logs that never existed (w4/m177).
func startErrorMessage(runtimeMsg string) string {
	m := predeploy.StartExecFailure.FindStringSubmatch(runtimeMsg)
	if m == nil {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonStartCouldNotLaunch)
	}
	program, cause := m[1], m[2]
	// A Docker Command can run as `/bin/sh -c <command>` (shell_command.go),
	// so a shell the image lacks has advice of its own.
	code, shell := appv1alpha1.DeployReasonStartProgramNotExecuted, appv1alpha1.DeployReasonStartShellNotExecuted
	switch {
	case strings.Contains(cause, "no such file or directory"), strings.Contains(cause, "executable file not found"):
		code, shell = appv1alpha1.DeployReasonStartProgramMissing, appv1alpha1.DeployReasonStartShellMissing
	case strings.Contains(cause, "permission denied"):
		code, shell = appv1alpha1.DeployReasonStartProgramNotExecutable, appv1alpha1.DeployReasonStartShellNotExecutable
	case strings.Contains(cause, "argument list too long"):
		// E2BIG: the environment, not the program, is the problem (w4/423).
		code, shell = appv1alpha1.DeployReasonStartEnvironmentTooLarge, appv1alpha1.DeployReasonStartEnvironmentTooLarge
	}
	if program == shellBinary {
		code = shell
	}
	return appv1alpha1.FormatDeployReason(code, appv1alpha1.DeployReasonParam{Name: "program", Value: program})
}

// probeStallMessage names the health-check probe a Running-but-unready pod is
// stuck on.
//
// Live on 2026-09-17 a service whose Health Check Path was set to a 404ing
// path sat `update_in_progress` for the full 900s rollout budget with the new
// pod logging "Example app listening on port 3000!" and then nothing: the
// deploy page read a bare "In Progress", the events feed was empty, and the
// log stream simply stopped. stuckPodMessage saw no Waiting container — a
// probe-failing pod is Running — so the App's Ready condition carried only the
// generic "waiting for … pods to become ready", and a user could not tell a
// 404ing probe path from a slow image pull until the budget expired.
//
// kubelet does not publish probe results in pod status (the HTTP status code
// lives only in an expiring `Unhealthy` Event, which this controller reads on
// demand for the stall's last result and never watches, health_check_result.go),
// so the diagnosis is derived from what status DOES carry, and says only what
// that proves:
//
//   - `Started == false` — the startupProbe has not passed yet. Boot.
//   - `Ready == false` with the startup probe passed — the readinessProbe is
//     failing in steady state.
//   - `RestartCount > 0` alongside either — the livenessProbe has already
//     restarted the container, so the check is failing, not merely slow.
//
// The probe target comes from the pod's own spec (the three probes share one
// handler by construction — see healthCheckHandler), so the message names the
// exact path or port kubelet is checking rather than re-deriving it from the
// App spec, which may already have moved on.
//
// Silent when every pod is ready, when a pod is too young to have completed a
// probe period, or when no probe is configured — users act on this message, so
// a rollout that is merely progressing must not be reported as stuck.
func probeStallMessage(app *appv1alpha1.App, pods []corev1.Pod) (string, string) {
	stall := probeStallOf(pods)
	if stall == nil {
		return "", ""
	}
	return reasonHealthCheckFailing, probeStallText(stall.kind, stall.probe, chosenHTTPPort(app, stall.pod), stall.status.RestartCount)
}

// chosenHTTPPort is the HTTP port the release pod runs chose, 0 while that
// port is still being discovered or when no network of app is that release's.
// A check on the port discovery would choose names no port (w22/m1236); once
// the port is chosen, its stall names this one, the port the release is served
// on (w22/176).
func chosenHTTPPort(app *appv1alpha1.App, pod *corev1.Pod) int32 {
	if network := releaseNetwork(app, pod.Labels[labelRevision]); network != nil && network.HTTPSelection != "" {
		return network.PrimaryPort
	}
	return 0
}

// probeStall is the instance a probe stall names: its pod, the unready
// container's status, and the probe gating it with that probe's kind.
type probeStall struct {
	pod    *corev1.Pod
	status corev1.ContainerStatus
	probe  *corev1.Probe
	kind   string
}

// probeStallOf is the first running, unready container of pods, by pod name,
// whose probe has had the time to fail (probeStallMessage), nil when there is
// none. The cache lists pods in no fixed order, and the stall names the same
// instance on every pass while it stalls.
func probeStallOf(pods []corev1.Pod) *probeStall {
	byName := make([]*corev1.Pod, len(pods))
	for i := range pods {
		byName[i] = &pods[i]
	}
	slices.SortFunc(byName, func(a, b *corev1.Pod) int { return strings.Compare(a.Name, b.Name) })
	for _, p := range byName {
		if p.DeletionTimestamp != nil || p.Status.Phase != corev1.PodRunning {
			continue // terminating or not yet running: not a probe stall
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Ready || cs.State.Running == nil {
				continue
			}
			probe, kind := stallingProbe(p, cs)
			if probe == nil {
				continue // no probe configured; the unreadiness is not a probe's doing
			}
			// One probe period plus its timeout must have elapsed since the
			// container started, or no probe has even had the chance to fail.
			if !probeHadTimeToFail(probe, cs.State.Running.StartedAt.Time) {
				continue
			}
			return &probeStall{pod: p, status: cs, probe: probe, kind: kind}
		}
	}
	return nil
}

// probeStallText is a probe stall's in-flight sentence, worded from the shared
// templates, which the dashboard words in its own language (w4/591, w5/m356).
// chosen is the port the stalled release chose (chosenHTTPPort), 0 for none.
func probeStallText(kind string, probe *corev1.Probe, chosen int32, restarts int32) string {
	if healthProbeChecksOpenPort(probe.Exec) {
		// Render's default check (w4/m350) has no path and names no port
		// (w8/384).
		return appv1alpha1.OpenPortProbeStallReason(kind, restarts)
	}
	path, port, ok := probeGET(probe)
	tcp := probe.TCPSocket != nil
	if tcp {
		// No path to check: the connect only asks whether anything listens on
		// the port (w8/259).
		port, ok = probe.TCPSocket.Port.String(), true
	}
	if ok && port == "" && chosen > 0 {
		// A check on the port discovery would choose names none (w22/m1236).
		// Once its release chose one, the stall names it: the port the release
		// is served on, where the path has to answer (w22/176).
		port = strconv.Itoa(int(chosen))
	}
	if !ok || port == "" {
		// Neither a GET nor a TCP connect, or a check on the port discovery
		// would choose while that port is being discovered: the stall keeps
		// the path advice and names no port 0.
		return appv1alpha1.OtherProbeStallReason(kind, restarts)
	}
	return appv1alpha1.ProbeStallReason(kind, tcp, path, port, restarts)
}

// probeStallWaiting is the in-flight half of a probe stall message;
// TerminalStallText swaps it for probeStallFailed once the deploy has given up.
const (
	probeStallWaiting = appv1alpha1.ProbeStallWaiting
	probeStallFailed  = appv1alpha1.ProbeStallFailed
)

// reasonHealthCheckFailing is probeStallMessage's Ready-condition reason. It
// is also the wire value the control plane projects and the dashboard renders,
// so it is a contract, not a log string.
const reasonHealthCheckFailing = appv1alpha1.ReasonHealthCheckFailing

// reasonInvalidImageName is kubelet's Waiting reason for an unparseable image
// reference, passed through as the Ready-condition reason. It aliases the
// canonical key in lego/types (v1alpha1), which the backend also reads.
const reasonInvalidImageName = appv1alpha1.ReasonInvalidImageName

// stallingProbe picks which of the container's probes is the one currently
// gating readiness, and what to call it. kubelet suspends readiness (and
// liveness) while a startupProbe runs, so an unstarted container is stuck on
// startup and nothing else.
func stallingProbe(p *corev1.Pod, cs corev1.ContainerStatus) (*corev1.Probe, string) {
	var spec *corev1.Container
	for i := range p.Spec.Containers {
		if p.Spec.Containers[i].Name == cs.Name {
			spec = &p.Spec.Containers[i]
			break
		}
	}
	if spec == nil {
		return nil, ""
	}
	if spec.StartupProbe != nil && (cs.Started == nil || !*cs.Started) {
		return spec.StartupProbe, "startup"
	}
	if spec.ReadinessProbe != nil {
		return spec.ReadinessProbe, "readiness"
	}
	return nil, ""
}

// probeHadTimeToFail reports whether the container has been running long
// enough for the probe to have run and failed at least once, so a pod that is
// simply two seconds old is never reported as stuck.
func probeHadTimeToFail(probe *corev1.Probe, startedAt time.Time) bool {
	if startedAt.IsZero() {
		return false
	}
	period := time.Duration(max(probe.PeriodSeconds, 1)) * time.Second
	timeout := time.Duration(max(probe.TimeoutSeconds, 1)) * time.Second
	delay := time.Duration(max(probe.InitialDelaySeconds, 0)) * time.Second
	return time.Since(startedAt) > delay+period+timeout
}

// probeGET is the path and port a GET probe checks, whether the kubelet sends
// it or the exec health-probe helper does, port "" when the helper checks the
// port discovery would choose (w22/m1236); ok is false for any other check.
func probeGET(probe *corev1.Probe) (path, port string, ok bool) {
	if g := probe.HTTPGet; g != nil {
		return g.Path, g.Port.String(), true
	}
	if path, _, port, ok := healthProbeExecArgs(probe.Exec); ok {
		if port == 0 {
			return path, "", true
		}
		return path, strconv.Itoa(port), true
	}
	return "", "", false
}

// rolloutQuotaBlockMessage is the stall diagnosis for a rollout whose new pod
// the workspace ResourceQuota refuses: the current template's ReplicaSet cannot
// create it, so no pod object exists for stuckPodMessage to see, and the App
// would sit RolloutProgressing until the deploy's health gate failed it with
// the generic timeout line — while the ReplicaSet status already carries the
// exact verdict (a ReplicaFailure/FailedCreate condition whose message the API
// server phrased as "exceeded quota: …"). The datastore siblings of the same
// diagnosis are DiskGrowthBlockedByQuota (database_autoscale.go) and
// StorageBlockedByQuota (keyvalue_controller.go).
//
// The verdict is read from the newest ReplicaSet of the current release, not
// from any ReplicaSet carrying its revision label: a release can roll its
// template more than once (image-port discovery swaps its probe), and the
// replaced template's ReplicaSet keeps serving with a pod while the new one's
// surge pod is refused (w8/223). The ReplicaSet controller clears the condition
// on its first successful sync, so a ReplicaSet that has some pods but cannot
// create the rest is reported too; stuckPodMessage, run first, still owns any
// pod that exists and is stuck.
//
// Empty when the rollout is merely progressing or the ReplicaSet controller has
// recorded no quota rejection — users act on this message.
func (r *AppReconciler) rolloutQuotaBlockMessage(ctx context.Context, dep *appsv1.Deployment) (string, string) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return "", ""
	}
	revision := dep.Spec.Template.Labels[labelRevision]
	if revision == "" {
		return "", ""
	}
	// Listed with the cached client like stuckPodMessage's pods; the ReplicaSet
	// controller's ReplicaFailure condition carries the admission verdict, so no
	// (expiring) Events are needed.
	var rss appsv1.ReplicaSetList
	if err := r.List(ctx, &rss, client.InNamespace(dep.Namespace),
		client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return "", ""
	}
	var current *appsv1.ReplicaSet
	newest := int64(-1)
	for i := range rss.Items {
		rs := &rss.Items[i]
		if rs.Labels[labelRevision] != revision {
			continue
		}
		// The Deployment controller numbers its ReplicaSets in rollout order; the
		// current template's is the highest.
		n, _ := strconv.ParseInt(rs.Annotations[deploymentRevisionAnnotation], 10, 64)
		if n > newest {
			current, newest = rs, n
		}
	}
	if current == nil {
		return "", ""
	}
	for _, c := range current.Status.Conditions {
		if c.Type == appsv1.ReplicaSetReplicaFailure && c.Status == corev1.ConditionTrue &&
			c.Reason == "FailedCreate" && strings.Contains(c.Message, "exceeded quota") {
			return reasonRolloutBlockedByQuota, quotaStallMessage(c.Message)
		}
	}
	return "", ""
}

// reasonRolloutBlockedByQuota is rolloutQuotaBlockMessage's Ready reason, a
// wire value bex-api lists among its stall diagnoses. It aliases the canonical
// key in lego/types (v1alpha1), which the backend also reads.
const reasonRolloutBlockedByQuota = appv1alpha1.ReasonRolloutBlockedByQuota

// quotaVerdictPattern parses the quota admission plugin's refusal:
// "exceeded quota: <name>, requested: <r=q,…>, used: <r=q,…>, limited: <r=q,…>".
var quotaVerdictPattern = regexp.MustCompile(`exceeded quota: [^,]+, requested: (\S+), used: (\S+), limited: (\S+)`)

// quotaStallMessage words a quota refusal for the deploy row. It names only the
// workspace's own quota numbers — what the new instance asks for, what is in
// use, and the limit — never the pod or quota object, nor what uses it.
func quotaStallMessage(verdict string) string {
	detail := ""
	if m := quotaVerdictPattern.FindStringSubmatch(verdict); m != nil {
		used, limited := quotaAmounts(m[2]), quotaAmounts(m[3])
		var parts []string
		named := map[string]bool{}
		for kv := range strings.SplitSeq(m[1], ",") {
			res, requested, _ := strings.Cut(kv, "=")
			// A plan caps limits and requests alike; one line per resource.
			name := quotaResourceName(res)
			if named[name] {
				continue
			}
			named[name] = true
			parts = append(parts, fmt.Sprintf("%s: %s of %s in use, the new instance needs %s",
				name, used[res], limited[res], requested))
		}
		detail = " (" + strings.Join(parts, "; ") + ")"
	}
	return "the workspace's resource quota is full" + detail + ": " + appv1alpha1.QuotaStallWaiting +
		" — to free it, delete, suspend or downsize another service, or upgrade the plan."
}

// quotaAmounts splits "r1=q1,r2=q2" into a map.
func quotaAmounts(list string) map[string]string {
	amounts := map[string]string{}
	for kv := range strings.SplitSeq(list, ",") {
		if res, q, ok := strings.Cut(kv, "="); ok {
			amounts[res] = q
		}
	}
	return amounts
}

// quotaResourceName is a ResourceQuota resource in the terms a plan uses.
func quotaResourceName(res string) string {
	res = strings.TrimPrefix(strings.TrimPrefix(res, "limits."), "requests.")
	switch res {
	case "cpu":
		return "CPU"
	case "pods":
		return "instances"
	case "ephemeral-storage":
		return "disk"
	}
	return res
}

// setPublicRoutingCondition records whether this App has a derivable public
// host, and when it does not, why.
//
// This is w7/m79/t003, and it exists because of what w7/m78 found: production
// runs with BEX_BASE_DOMAIN unset (onbex.co is a registrable domain, so tenant
// JavaScript could set parent cookies a sibling tenant receives — w7/m54). With
// no base domain a service that brought no custom domain has zero effective
// hosts, so reconcileIngress correctly writes nothing, status.URL is never
// populated, and the API reports url: null. All of that is right; the silence
// is not. Nothing told the user their service would never be publicly
// reachable, or what to do about it.
//
// The condition is also the durable per-service trace for a platform-wide
// change: when BEX_BASE_DOMAIN was removed, every service that had only a
// platform host had its Ingress deleted on the next reconcile, fleet-wide and
// unrecorded. A Kubernetes Event would have been the obvious alternative, but
// Events expire (default ~1h) and would be gone long before anyone investigated
// — a condition persists on the CR for exactly as long as the state does.
func (r *AppReconciler) setPublicRoutingCondition(app *appv1alpha1.App, hosts []string) {
	// Only the types that carry a public URL at all. A worker, cron job, or
	// private service has no public route by definition and must never report a
	// routing problem.
	if !app.Spec.PubliclyRoutable() {
		meta.RemoveStatusCondition(&app.Status.Conditions, appv1alpha1.ConditionPublicRouting)
		return
	}
	if len(hosts) > 0 {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionPublicRouting, Status: metav1.ConditionTrue, Reason: "Routed",
			Message:            "serving at " + strings.Join(hosts, ", "),
			ObservedGeneration: app.Generation,
		})
		return
	}
	// A service that did not ask to be exposed, or that switched its own
	// platform subdomain off without adding a custom domain, is in the state its
	// owner chose. Reporting it would train users to ignore the condition.
	if !app.Spec.Expose || app.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled {
		meta.RemoveStatusCondition(&app.Status.Conditions, appv1alpha1.ConditionPublicRouting)
		return
	}
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionPublicRouting, Status: metav1.ConditionFalse, Reason: "NoPublicHost",
		Message: "this service has no public address: the platform subdomain is not available on this " +
			"installation, and no custom domain is attached. Add a custom domain to serve it publicly.",
		ObservedGeneration: app.Generation,
	})
}

// registryCredsPendingRequeue re-probes a pending credential. Activation is a
// hot reload measured in seconds (w4/m347), so a short interval keeps the
// "Preparing registry credentials" wait near that; each probe is one GET.
const registryCredsPendingRequeue = 3 * time.Second

// awaitRegistryCredActive proves zot accepts this App's per-App credential
// before a build pushes or a workload pulls (a write activates once the kubelet
// projects it into the zot pod and zot reloads it, normally seconds — see
// registry/verify.go). It reports halted=true with the result to return while
// the credential is unusable: a probe failure is a platform hiccup (requeue,
// keep the previous state serving), a not-yet-active credential parks the App
// at the caller's phase and is probed again shortly.
func (r *AppReconciler) awaitRegistryCredActive(ctx context.Context, app *appv1alpha1.App, phase appv1alpha1.AppPhase, logMsg, waitMsg string) (ctrl.Result, bool) {
	active, err := r.PerAppRegistry.EnsureActiveFor(ctx, appIdentity(app), app.Namespace)
	if err != nil {
		logf.FromContext(ctx).Error(err, logMsg, "app", app.Name)
		// The held rollout explains itself on the App, not only in the log.
		r.setPhase(ctx, app, phase, reasonRegistryCredsPending, waitMsg)
		return ctrl.Result{RequeueAfter: 15 * time.Second}, true
	}
	if !active {
		r.setPhase(ctx, app, phase, reasonRegistryCredsPending, waitMsg)
		return ctrl.Result{RequeueAfter: registryCredsPendingRequeue}, true
	}
	return ctrl.Result{}, false
}

// setPhase stamps a transitional phase + Ready=False condition. The write is
// skipped when the persisted phase and condition already match: a no-op pass
// re-stamping an unchanged state would otherwise issue a status write per
// reconcile, per App (a diff-before-write discipline that matters now that the
// build phase requeues every few seconds instead of blocking).
func (r *AppReconciler) setPhase(ctx context.Context, app *appv1alpha1.App, p appv1alpha1.AppPhase, reason, msg string) {
	r.setPhaseWith(ctx, app, p, reason, msg, false)
}

// setPhaseWith is setPhase that also writes when the caller changed other
// status (extraChanged), which an unchanged phase and Ready would skip.
func (r *AppReconciler) setPhaseWith(ctx context.Context, app *appv1alpha1.App, p appv1alpha1.AppPhase, reason, msg string, extraChanged bool) {
	samePhase := app.Status.Phase == p
	app.Status.Phase = p
	changed := meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: msg,
		ObservedGeneration: app.Generation,
	})
	if samePhase && !changed && !extraChanged {
		return
	}
	r.updateStatusRetrying(ctx, app, "setPhase")
}

// setBuildingPhase is setPhase(PhaseBuilding) that first re-observes whether
// the live revision still serves (w1/m185). A build can run — or be retried —
// for hours on top of a live release; without this the Serving condition stayed
// whatever the last rollout left, and an outage underneath the build (the live
// pod evicted, its replacement never Ready) produced no server_failed.
// extraChanged makes it write even when phase and Ready are unchanged, for a
// caller that changed other status.
func (r *AppReconciler) setBuildingPhase(ctx context.Context, app *appv1alpha1.App, reason, msg string, extraChanged bool) {
	serving := r.refreshServingWhileBuilding(ctx, app)
	r.setPhaseWith(ctx, app, appv1alpha1.PhaseBuilding, reason, msg, serving || extraChanged)
}

// writeAppStatus writes app's status unconditionally, keeping a viewed pass's
// spec (keepReleaseView).
func (r *AppReconciler) writeAppStatus(ctx context.Context, app *appv1alpha1.App) error {
	defer keepReleaseView(ctx, app)
	return r.Status().Update(ctx, app)
}

// updateStatusRetrying persists app.Status with conflict retries (w2/m82 t007).
// The bex-api control-plane projector rewrites App CRs on resync, racing the
// operator's cache read; a plain status Update loses the write to a 409 that
// used to be `_ =`-swallowed — silently dropping the durable Failed marker every
// gate in buildFromSource keys on (2026-08-20: 8 consecutive lost retries after
// a customer service's first r.fail). On conflict, re-read the live object, re-apply
// the local status, and update again; other errors are logged at ERROR so a
// lost marker is at least visible. The projector never writes status; the
// independent saved-configuration controller owns UndeployedChanges and the
// fields beside it (savedConfigurationStatus), and the app-image-check
// controller owns imageCheck and the ImageAvailable condition
// (imageCheckStatus); a retry retains both from the fresh object, and where
// StaticMoves has moved the revision that serves.
func (r *AppReconciler) updateStatusRetrying(ctx context.Context, app *appv1alpha1.App, site string) {
	for range statusWriteAttempts {
		if err := updateStatusIfChanged(ctx, r.Client, app); err == nil {
			return
		} else if !apierrors.IsConflict(err) {
			logf.FromContext(ctx).Error(err, "app status write failed; durable markers may be stale",
				"app", app.Name, "site", site)
			return
		}
		// Lost the race: re-read the live object (fresh resourceVersion) and
		// re-apply this pass's status on top of it.
		fresh := &appv1alpha1.App{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), fresh); err != nil {
			logf.FromContext(ctx).Error(err, "re-read for status retry failed",
				"app", app.Name, "site", site)
			return
		}
		keepIndependentStatus(&fresh.Status, &app.Status)
		fresh.Status = app.Status
		*app = *fresh
		keepReleaseView(ctx, app)
	}
	logf.FromContext(ctx).Error(nil, "app status write still conflicting after retries; durable markers may be stale",
		"app", app.Name, "site", site)
}

// keepIndependentStatus copies onto local, a runtime pass's status about to be
// retried over fresh, the parts of fresh's status that other controllers own:
// the saved configuration status (app-config-status) and the image check's
// (app-image-check), and the prefix StaticMoves gave the revision both serve.
func keepIndependentStatus(fresh, local *appv1alpha1.AppStatus) {
	keepMovedStaticPrefix(fresh, local)
	savedConfigurationStatusOf(fresh).applyTo(local)
	imageCheckStatusOf(fresh).applyTo(local)
}

// statusWriteAttempts bounds updateStatusRetrying's conflict loop — enough to
// absorb a burst of projector rewrites, few enough to keep a hot loop from
// parking a reconcile worker (the caller requeues regardless).
const statusWriteAttempts = 5

// setNotReadyCondition stamps Ready=False(reason, err) on a resource's
// conditions and persists its status with conflict retries — the shared body
// behind the three per-resource failure helpers (fail, dbFail, kvFail). The
// FAILED phase deliberately stays per-reconciler: each caller assigns its own
// typed phase before calling. A conflict here would silently drop the durable
// failure marker every terminal-outcome gate keys on (w2/m82 t007), so it
// re-reads and re-applies rather than swallowing.
func setNotReadyCondition(ctx context.Context, r client.Client, obj client.Object, conditions *[]metav1.Condition, reason string, err error) {
	meta.SetStatusCondition(conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: err.Error(),
		ObservedGeneration: obj.GetGeneration(),
	})
	for range statusWriteAttempts {
		if err := updateStatusIfChanged(ctx, r, obj); err == nil {
			return
		} else if !apierrors.IsConflict(err) {
			logf.FromContext(ctx).Error(err, "status write failed; durable failure marker may be lost",
				"kind", obj.GetObjectKind().GroupVersionKind().Kind, "name", obj.GetName(), "reason", reason)
			return
		}
		// Lost the race: re-read for a fresh resourceVersion, re-apply this
		// pass's status, and retry. App's independent configuration and image
		// check status are kept.
		fresh := obj.DeepCopyObject().(client.Object)
		if err := r.Get(ctx, client.ObjectKeyFromObject(obj), fresh); err != nil {
			logf.FromContext(ctx).Error(err, "re-read for status retry failed",
				"kind", obj.GetObjectKind().GroupVersionKind().Kind, "name", obj.GetName())
			return
		}
		switch typed := obj.(type) {
		case *appv1alpha1.App:
			local := *typed // keep the local status…
			*typed = *fresh.(*appv1alpha1.App)
			keepIndependentStatus(&typed.Status, &local.Status)
			typed.Status = local.Status // …over the fresh resourceVersion
			keepReleaseView(ctx, typed)
		case *appv1alpha1.Database:
			local := *typed
			*typed = *fresh.(*appv1alpha1.Database)
			typed.Status = local.Status
		case *appv1alpha1.KeyValue:
			local := *typed
			*typed = *fresh.(*appv1alpha1.KeyValue)
			typed.Status = local.Status
		default:
			logf.FromContext(ctx).Error(nil, "status retry: unhandled type; marker lost on conflict",
				"name", obj.GetName(), "reason", reason)
			return
		}
	}
	logf.FromContext(ctx).Error(nil, "status write still conflicting after retries; durable failure marker may be lost",
		"name", obj.GetName(), "reason", reason)
}

// fail records err as the App's failure for reason, except a write conflict:
// a lost race on the App's status or on an object the pass writes, which the
// next pass retries from current state. Recorded, it would close the release's
// open deploy as failed, stand as a terminal build failure nothing retries, or
// overwrite another pass's durable acknowledgement with a stale status (w5/095).
// The status records err as the customer may read it (customerFailure): an API
// server refusal of the operator's own write reads as a platform error with a
// support reference, and the raw text stays in the operator log (w9/090).
func (r *AppReconciler) fail(ctx context.Context, app *appv1alpha1.App, reason string, err error) (ctrl.Result, error) {
	if apierrors.IsConflict(err) {
		return ctrl.Result{}, err
	}
	shown, _ := customerFailure(ctx, app, reason, err)
	// A failed release no longer waits for a build.
	app.Status.BuildHold = nil
	// A build failure additionally gets appv1alpha1.ConditionBuild, the durable
	// record attributed to the RELEASE generation that actually built rather than
	// to metadata.generation (w6/m100 — see that constant for why Ready cannot
	// carry it). Set here rather than in setNotReadyCondition so it rides the
	// SAME status update as Ready: the two halves can never be observed apart,
	// and the conflict retry re-applies both together.
	if appv1alpha1.IsBuildFailureReason(reason) {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionBuild, Status: metav1.ConditionFalse, Reason: reason,
			Message:            shown,
			ObservedGeneration: releaseGeneration(app),
		})
		// A failed build on top of a released image is a deploy fact, not a
		// service outage: the rollout below this build never ran, so that release
		// never stopped serving and the coarse phase keeps describing it. This is
		// the rule PhaseCanceled documents and the cancel path already applies
		// (w6/m52); w6/m124 extends it to the failure path. The Build condition
		// above stays the durable verdict bex-api closes the deploy row from.
		// Only over a release that actually served; otherwise this is a plain
		// failure, not a deploy fact on top of a running service (w1/m160).
		if releaseHasServed(app) {
			r.settleFailureOverPriorRelease(ctx, app, latestBuildFailed)
			return ctrl.Result{}, err
		}
	}
	app.Status.Phase = appv1alpha1.PhaseFailed
	if !releaseHasServed(app) {
		setRunningReplicas(app, 0)
	} else if !app.RollsDeployment() {
		app.Status.RunningReplicas = nil
	}
	setNotReadyCondition(ctx, r.Client, app, &app.Status.Conditions, reason, errors.New(shown))
	return ctrl.Result{}, err
}

// failBeforeDispatch is fail for a release whose image metadata read failed
// before any of its pods were dispatched, such as an image the registry refuses
// (w4/533). Over a release that has served, nothing stopped: the prior
// release keeps serving, so the phase and Ready keep describing it, as for a
// failed build, and the release's Rollout verdict carries the failure to its
// deploy row. That release also keeps following the App, as after a failed
// build: its routing, IP allow-lists, replicas and suspension converge on this
// pass and every later one (w32/m419).
//
// The verdict is final, for a first release too (firstImageReadFailure):
// retrying only read the image again and again, and a registry that changed its
// answer rolled out a deploy already closed as failed (w9-routine/171,
// w9-routine/178). A read that a later pass may answer never comes here: it
// waits (imageRegistryWait).
func (r *AppReconciler) failBeforeDispatch(ctx context.Context, app *appv1alpha1.App, reason string, err error) (ctrl.Result, error) {
	if apierrors.IsConflict(err) {
		return r.fail(ctx, app, reason, err)
	}
	shown, _ := customerFailure(ctx, app, reason, err)
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: reason,
		Message: shown, ObservedGeneration: releaseGeneration(app),
	})
	if !releaseHasServed(app) {
		// fail writes the verdict with the phase. The next pass finds it there
		// and stops, or reads the image again if the write was lost.
		_, _ = r.fail(ctx, app, reason, err)
		return ctrl.Result{RequeueAfter: settleRequeue}, nil
	}
	// Durable before the hold: not every exit of the hold writes status, and a
	// verdict lost there would have the next pass read the registry again.
	r.updateStatusRetrying(ctx, app, "imageReadFailed")
	// Held, the verdict is final (imageReadFailureRecorded), so the failure is
	// not returned for a retry.
	if held, heldRes, heldErr := r.holdPendingArtifact(ctx, app, ctrl.Result{}); held {
		return heldRes, heldErr
	}
	r.settleFailureOverPriorRelease(ctx, app, imageReadFailed)
	return ctrl.Result{}, err
}

// stepFailure is a reconcile step's error with the reason r.fail records it
// under. Returning it lets the caller choose: record the failure (failStep), or
// return the error alone where a Failed phase would be wrong, as on a pass that
// observes a build, whose Building phase pins the release to it (releaseInFlight).
type stepFailure struct {
	reason string
	err    error
}

func (f *stepFailure) Error() string { return f.err.Error() }
func (f *stepFailure) Unwrap() error { return f.err }

// failStep records a stepFailure through r.fail and returns any other error as
// it is.
func (r *AppReconciler) failStep(ctx context.Context, app *appv1alpha1.App, err error) (ctrl.Result, error) {
	if step, ok := errors.AsType[*stepFailure](err); ok {
		return r.fail(ctx, app, step.reason, step.err)
	}
	return ctrl.Result{}, err
}

// latestBuildFailed opens the Ready message of a release whose build failed
// while the prior release serves.
const latestBuildFailed = "the latest build failed"

// settleFailureOverPriorRelease stamps the terminal status for a build,
// pre-deploy or rollout failure while an earlier release is still the truthful
// service state: a build or pre-deploy step runs before the rollout, and a
// rollout that hit ProgressDeadlineExceeded left the old ReplicaSet serving
// (w4/m103). The phase returns to the state that truthfully describes that
// release — Running, or Hibernated when the workload is parked at 0 replicas
// (manual suspension / free-tier auto-sleep, which must not be swept into
// "running") — and Ready describes the release the service is actually
// answering with, so bex-api's availability projection does not read the failed
// step as an instance that stopped passing readiness checks. failed names the
// step, e.g. "the latest build failed".
func (r *AppReconciler) settleFailureOverPriorRelease(ctx context.Context, app *appv1alpha1.App, failed string) {
	parked := false
	// The Deployment's desired scale is the mechanism's own record of a parked
	// prior release (the Get is served by the informer cache). Cron jobs and
	// static sites have no Deployment and stay Running — their release remains
	// scheduled/served. The opensandbox runtime has no parked marker to probe
	// and likewise reports the serving default.
	if r.Mode == ModeKubernetes {
		var dep appsv1.Deployment
		if getErr := r.Get(ctx, client.ObjectKey{Name: app.Name, Namespace: app.Namespace}, &dep); getErr == nil {
			if dep.Spec.Replicas != nil && *dep.Spec.Replicas == 0 {
				parked = true
			} else {
				setRunningReplicas(app, dep.Status.ReadyReplicas)
			}
		}
	}
	// A static site has no Deployment to read, but a user suspend parks it all
	// the same (the static-server's resolver keeps a suspended site out of
	// serving), as failPublish already records for a publish failure (w4/m155).
	if app.Spec.Type == appv1alpha1.TypeStaticSite && app.Spec.Suspended {
		parked = true
	}
	r.settlePriorRelease(ctx, app, failed, parked)
}

// settlePriorRelease is settleFailureOverPriorRelease for a caller that knows the
// scale it wrote this pass, which the informer cache may not show yet.
func (r *AppReconciler) settlePriorRelease(ctx context.Context, app *appv1alpha1.App, failed string, parked bool) {
	phase := appv1alpha1.PhaseRunning
	condition := metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: reasonPriorReleaseServing,
		Message:            failed + "; the previously deployed release keeps serving",
		ObservedGeneration: app.Generation,
	}
	if parked {
		setRunningReplicas(app, 0)
		phase = appv1alpha1.PhaseHibernated
		condition.Status = metav1.ConditionFalse
		condition.Reason = reasonAutoHibernated
		condition.Message = failed + "; the previously deployed release stays parked"
		if app.Spec.Suspended {
			condition.Reason = reasonSuspended
		}
	} else if !app.RollsDeployment() {
		app.Status.RunningReplicas = nil
	}
	app.Status.Phase = phase
	meta.SetStatusCondition(&app.Status.Conditions, condition)
	r.updateStatusRetrying(ctx, app, "failureOverPriorRelease")
}

// reconcilePreDeploy runs spec.preDeployCommand to completion against image
// before the caller rolls the Deployment to it (w1/m33, docs/ADR004-app-deployment.md).
// It returns halt=true when the caller must stop this reconcile and return
// (res, err): either the step failed (err set — the previous revision keeps
// serving because the Deployment update below never runs), a transient API
// error stopped it before its Job existed (err set, nothing recorded), or it is
// still running (requeue). halt=false lets the rollout proceed — the step is
// unset or already succeeded for this revision.
//
// The step is gated per release generation, so operational generations (scale,
// routing, suspension, autoscaling) never re-run it. It runs once per rollout,
// exactly like Render's Pre-Deploy Command, and never re-runs a migration that
// already passed or failed for the same revision. That terminal bookkeeping also
// guards against re-creating the Job after its TTL reap.
func (r *AppReconciler) reconcilePreDeploy(ctx context.Context, app *appv1alpha1.App, image string, port int) (ctrl.Result, bool, error) {
	command := app.PreDeployStepCommand()
	if command == "" || canceledOverServed(app) {
		return ctrl.Result{}, false, nil
	}
	gen := releaseGeneration(app)

	// firstForGen is the first reconcile that runs this revision's step; step
	// is its record, whose start and launch are preserved across the requeues
	// that follow. Terminal per release: a completed step for this revision is
	// decisive, so we never touch the Job again (no re-run, no re-create after
	// TTL reap).
	firstForGen := true
	now := time.Now()
	step := appv1alpha1.PreDeployStatus{Generation: gen, StartedAt: stepTime(now)}
	recordedJob := ""
	if pd := app.Status.PreDeploy; pd != nil && pd.Generation == gen {
		firstForGen = false
		recordedJob = pd.Job
		step = launchRecord(*pd, step.StartedAt)
		switch pd.Status {
		case appv1alpha1.PreDeploySucceeded:
			return ctrl.Result{}, false, nil // passed — proceed to the rollout
		case appv1alpha1.PreDeployFailed:
			// Terminal for this release: re-stamp the same verdict and go quiet,
			// like the build verdict gate. A new release generation is what runs
			// the step again, so retrying this one on error backoff buys nothing.
			res, halt, _ := r.failPreDeploy(ctx, app, pd)
			return res, halt, nil
		}
		// Running/Pending: fall through to re-check the live Job.
	}

	// The Job runs in the App's OWN namespace, never the build namespace
	// (ADR043 D8, applied verbatim): the per-workspace default-deny admits only
	// same-namespace (plus platform) traffic, so a migration Job in BEX_BUILD_NAMESPACE
	// cannot reach the workspace's managed Postgres/KeyValue — its connections
	// time out. Co-locating the Job fixes that with no secret mirroring and no
	// cross-namespace allow; one-off jobs and cron jobs already run tenant images
	// here the same way. BEX_BUILD_NAMESPACE still governs image builds.
	ns := app.Namespace
	rev := appv1alpha1.BuildRevision(gen)
	jobName := predeploy.JobName(app.Name, rev)
	step.Job = jobName
	// notStarted settles a step that could not be started. A transient API
	// error is no verdict: a status write that lost a race with another
	// writer (managedOIDC's), or a busy API server, requeues the pass and the
	// next one starts the step (w22/045).
	notStarted := func(err error) (ctrl.Result, bool, error) {
		if transientAPIError(err) {
			return ctrl.Result{}, true, err
		}
		return r.failPreDeploy(ctx, app, endedStep(step, preDeployNotStarted(ctx, app, err), time.Now()))
	}

	if firstForGen {
		switch refused, err := r.outOfBuildMinutes(ctx, app, jobName); {
		case err != nil:
			return notStarted(err)
		case refused:
			return r.failPreDeploy(ctx, app, endedStep(step, appv1alpha1.BuildMinutesExhaustedMessage, time.Now()))
		}
	}

	// Newest-wins: cancel any older-revision migration still in flight — but only
	// on the FIRST pass for this revision. Re-checking a running migration has
	// nothing newer to supersede (a newer generation would have reset firstForGen),
	// so this avoids a wasted List on every requeue.
	//
	// The recordedJob mismatch is the exception: this revision already started a
	// Job under a DIFFERENT name, which means the name derivation changed under a
	// running step. Without sweeping here, Ensure would create a second Job and
	// run the migration concurrently with the first — the one thing BackoffLimit
	// 0 exists to prevent.
	if firstForGen || (recordedJob != "" && recordedJob != jobName) {
		if err := predeploy.CancelSuperseded(ctx, app.Name, string(app.UID), ns, jobName, r.Client); err != nil {
			return notStarted(err)
		}
	}

	// The step's container mirrors the app pod: same env, envFrom (the app's
	// "<name>-env" Secret a migration reads DATABASE_URL from), pull secrets,
	// security context, tier resources, and secret-file volume. Co-located with
	// the App, the Job resolves every one of those references in-namespace — no
	// secret mirroring, no build-namespace pull credential.
	release, oidcProviders, vols, mounts, err := r.preDeployReleaseInputs(ctx, app)
	if err != nil {
		return notStarted(err)
	}
	pullSecrets := r.withLinkedSourcePullSecret(ctx, app, image, r.imagePullSecrets(app, image))
	// The step starts as the release's instances will.
	selected, launch, err := r.selectedLaunch(ctx, app)
	if err != nil {
		return ctrl.Result{}, true, err
	}
	opts := r.stepJobOptions(app, gen)
	opts.Image = image
	opts.Command, opts.Args = preDeployLaunch(selected, image, launch, command)
	native, provenance := runsNativeEntrypoint(selected, image, launch), r.imageProvenance(ctx, app, image)
	renderAPIURL, err := r.renderAPIURLDefault(ctx, release)
	if err != nil {
		return notStarted(err)
	}
	opts.Env = withManagedOIDC(withRenderAPIURL(withPlatformEnv(appEnv(app, port), platformEnv(app, platformEnvInputs{baseDomain: r.BaseDomain, gitCommit: provenance.Commit})), renderAPIURL), oidcProviders)
	// The step's `==> Running '<command>'` is the deploy log's (preDeployLines,
	// w32/m572), which the CLI's live tail carries and the step's own output
	// does not reach yet (w32/092), so its native-init is told not to write
	// it. Only a native-init that knows the signal gets it: it removes it
	// from the command's environment, where an older one would pass it on.
	if native && provenance.NativeInitAnnounces {
		opts.Env = append(opts.Env, corev1.EnvVar{Name: build.NativeInitQuietEnv, Value: "1"})
	}
	opts.EnvFrom = envFromSources(release)
	opts.ImagePullSecrets = pullSecrets
	opts.SecurityContext = appSecCtx(app.Spec)
	opts.Resources = resourcesForTier(app.Spec.Tier)
	opts.Volumes, opts.VolumeMounts = vols, mounts
	if firstForGen {
		// The launch the deploy log narrates (w32/m572): stamped by the pass
		// that creates the Job, from the step's own start.
		launched := metav1.NewMicroTime(now)
		step.Command, step.Native, step.LaunchedAt = command, native, &launched
	}
	job, err := predeploy.Ensure(ctx, opts)
	if err != nil {
		// A transient API error (create/get) — requeue without marking the deploy
		// failed; the migration itself hasn't reported an outcome.
		return ctrl.Result{}, true, err
	}
	return r.settlePreDeployJob(ctx, app, job, step)
}

// preDeployReleaseInputs resolves the in-flight release view, its Managed OIDC
// providers, and the secret-file / OIDC volumes a pre-deploy Job mounts.
func (r *AppReconciler) preDeployReleaseInputs(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, []appv1alpha1.ManagedOIDCProvider, []corev1.Volume, []corev1.VolumeMount, error) {
	release, err := r.inFlightRelease(ctx, app)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var vols []corev1.Volume
	var mounts []corev1.VolumeMount
	if vol, mount := secretFileMounts(release); vol != nil {
		vols = []corev1.Volume{*vol}
		mounts = []corev1.VolumeMount{*mount}
	}
	// The step reads the release's token files as its instances will
	// (managed_oidc.go): a migration can reach AWS with the same role.
	oidc, err := r.managedOIDC(ctx, app, release)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if vol, mount := managedOIDCVolume(app, oidc); vol != nil {
		vols = append(vols, *vol)
		mounts = append(mounts, *mount)
	}
	return release, oidc.providers, vols, mounts, nil
}

// settlePreDeployJob reads the release's pre-deploy Job once: an ended Job is
// the step's verdict, a running one holds the rollout. step is the step's
// record so far. halt is as for reconcilePreDeploy.
func (r *AppReconciler) settlePreDeployJob(ctx context.Context, app *appv1alpha1.App, job *batchv1.Job, step appv1alpha1.PreDeployStatus) (ctrl.Result, bool, error) {
	running := step
	running.Job, running.Status = job.Name, appv1alpha1.PreDeployRunning
	if ended, ok := r.preDeployEnded(ctx, job, running); ok {
		if ended.Status == appv1alpha1.PreDeployFailed {
			return r.failPreDeploy(ctx, app, &ended)
		}
		app.Status.PreDeploy = &ended
		r.updateStatusRetrying(ctx, app, "predeploy-succeeded")
		logf.FromContext(ctx).Info("pre-deploy succeeded", "name", app.Name, "job", job.Name)
		return ctrl.Result{}, false, nil // proceed to the rollout
	}
	// Pending/Running — keep the old revision serving and requeue, unless its
	// image can never be pulled or its container never created.
	switch msg, err := r.endedBeforeStart(ctx, job); {
	case err != nil:
		return ctrl.Result{}, true, err
	case msg != "":
		return r.failPreDeploy(ctx, app, endedStep(running, msg, time.Now()))
	}
	running.ContainerStartedAt = containerStart(running.ContainerStartedAt, predeploy.ContainerRun(ctx, r.Client, job))
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.PreDeploy = &running
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: "PreDeploy",
		Message: "running pre-deploy command", ObservedGeneration: app.Generation,
	})
	r.updateStatusRetrying(ctx, app, "predeploy-running")
	return ctrl.Result{RequeueAfter: 5 * time.Second}, true, nil
}

// outOfBuildMinutes reports that the first run of the pre-deploy plane Job
// jobName must not start: a run is a pipeline task (docs/ADR030 §13), and out
// of build minutes none starts this month. One whose Job already exists (its
// status write lost) runs on.
func (r *AppReconciler) outOfBuildMinutes(ctx context.Context, app *appv1alpha1.App, jobName string) (bool, error) {
	if !appv1alpha1.BuildMinutesExhaustedIn(app, time.Now()) {
		return false, nil
	}
	err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: jobName}, &batchv1.Job{})
	if apierrors.IsNotFound(err) {
		return true, nil
	}
	return false, err
}

// endedBeforeStart is why a pending pre-deploy plane Job can never start
// its command, "" while it still may: a malformed reference at once, a
// permanent pull error after the retry grace window, or a container the
// runtime still cannot create predeploy.ContainerCreateGrace after its pod was
// scheduled. The Job is deleted before the message is returned, so a late pull
// cannot run the command after its failure is on record; a failed delete is an
// error, never a verdict it cannot back. A build's failure is worded as the
// rollout words it, never with the kubelet's line.
func (r *AppReconciler) endedBeforeStart(ctx context.Context, job *batchv1.Job) (string, error) {
	msg := predeploy.PullFailure(ctx, r.Client, job, time.Now(), r.platformBuild)
	if msg == "" {
		msg = predeploy.CreateFailure(ctx, r.Client, job, time.Now())
	}
	if msg == "" {
		return "", nil
	}
	if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
		return "", err
	}
	return msg, nil
}

// runningStep is the record of a pre-deploy plane command running as job for
// release gen.
func runningStep(job string, gen int64, started string) appv1alpha1.PreDeployStatus {
	return appv1alpha1.PreDeployStatus{Job: job, Generation: gen, Status: appv1alpha1.PreDeployRunning, StartedAt: started}
}

// failedStep is the record of a pre-deploy plane command (the step or the
// initial hook) that failed or could not start for release gen.
func failedStep(job string, gen int64, started, msg string) *appv1alpha1.PreDeployStatus {
	return endedStep(appv1alpha1.PreDeployStatus{Job: job, Generation: gen, StartedAt: started}, msg, time.Now())
}

// endedStep is step failed with msg, settled at now: a command that could not
// start, or that can no longer run. What was recorded of its launch stays.
func endedStep(step appv1alpha1.PreDeployStatus, msg string, now time.Time) *appv1alpha1.PreDeployStatus {
	settled := metav1.NewMicroTime(now)
	step.Status, step.Message, step.FinishedAt, step.SettledAt = appv1alpha1.PreDeployFailed, msg, stepTime(now), &settled
	return &step
}

// launchRecord is the part of a release's recorded step that a later pass
// keeps (w32/m572): its Job, its start and what the operator recorded when it
// launched the step. started stands in for a start the record lacks.
func launchRecord(pd appv1alpha1.PreDeployStatus, started string) appv1alpha1.PreDeployStatus {
	out := appv1alpha1.PreDeployStatus{
		Job: pd.Job, Generation: pd.Generation, StartedAt: pd.StartedAt,
		Command: pd.Command, Native: pd.Native, LaunchedAt: pd.LaunchedAt, ContainerStartedAt: pd.ContainerStartedAt,
	}
	if out.StartedAt == "" {
		out.StartedAt = started
	}
	return out
}

// containerStart is the step's container start: the one recorded, else the
// one run shows, else nil. A start once recorded never moves.
func containerStart(recorded *metav1.Time, run predeploy.Run) *metav1.Time {
	if recorded != nil || run.StartedAt.IsZero() {
		return recorded
	}
	started := run.StartedAt
	return &started
}

// stepJobOptions is what every pre-deploy plane Job of app shares for release
// gen: its identity, labels, admission policy and placement. The caller adds
// the container (image, command, env, mounts).
func (r *AppReconciler) stepJobOptions(app *appv1alpha1.App, gen int64) predeploy.Options {
	return predeploy.Options{
		Name:            app.Name,
		AppUID:          string(app.UID),
		Namespace:       app.Namespace,
		Workspace:       app.Labels[labelWorkspace],
		Environment:     app.Labels[labelEnvironment],
		Region:          regionOf(app),
		AppNamespace:    app.Namespace,
		VerifyImage:     r.TenantSignKeySecret != "",
		Revision:        appv1alpha1.BuildRevision(gen),
		Generation:      gen,
		ContainerPolicy: app.Spec.ContainerPolicy,
		FreePlan:        isFreeApp(app),
		EgressAppID:     appIDOrName(app),
		ServingPool:     tiers.Compute.ServingPool(app.Spec.Tier),
		Client:          r.Client,
	}
}

// preDeployEnded is step settled to how its Job ended, dated by the Job's own
// finish, to the microsecond the pass read it at when it read the end as it
// was reported, and never by a late pass's read (stepEnd, w37/069); ok is
// false while the Job runs. It also records the moment the verdict was
// settled and what the step's container showed of its command's run: its
// start and its exit status (w32/m572).
func (r *AppReconciler) preDeployEnded(ctx context.Context, job *batchv1.Job, step appv1alpha1.PreDeployStatus) (appv1alpha1.PreDeployStatus, bool) {
	switch predeploy.Observe(job) {
	case predeploy.StateSucceeded:
		step.Status = appv1alpha1.PreDeploySucceeded
	case predeploy.StateFailed:
		step.Status, step.Message = appv1alpha1.PreDeployFailed, predeploy.FailureMessage(ctx, r.Client, job, r.platformBuild)
	default:
		return step, false
	}
	now := time.Now()
	settled := metav1.NewMicroTime(now)
	run := predeploy.ContainerRun(ctx, r.Client, job)
	started, _ := time.Parse(time.RFC3339Nano, step.StartedAt)
	step.FinishedAt, step.SettledAt = stepTime(stepEnd(jobFinishedAt(job, now), now, started)), &settled
	step.ContainerStartedAt = containerStart(step.ContainerStartedAt, run)
	step.ExitCode, step.OOMKilled = run.ExitCode, run.OOMKilled
	return step, true
}

// failPreDeploy records the failed pre-deploy step and blocks the rollout — the
// one place the three failure paths (a persisted-Failed re-check, the Job's
// non-zero exit, and a step that could not start) converge, so the status shape
// can't drift between them. status.preDeploy is the durable verdict: it is
// attributed to the release generation, and its message is what bex-api closes
// the deploy row with. The phase follows w6/m124's rule for builds (w1/m149): a
// pre-deploy step runs before the rollout, so over a released image the prior
// release never stopped serving and the phase keeps describing it. Only a
// first release that fails its pre-deploy step reads Failed.
func (r *AppReconciler) failPreDeploy(ctx context.Context, app *appv1alpha1.App, pd *appv1alpha1.PreDeployStatus) (ctrl.Result, bool, error) {
	app.Status.PreDeploy = pd
	err := errors.New(pd.Message)
	// ActiveRevision, not status.image: markRunning sets it only once a release
	// actually served, while status.image can outlive a first release that
	// crash-looped and never did (settleFailedRollout keys on it the same way).
	if releaseHasServed(app) {
		r.settleFailureOverPriorRelease(ctx, app, "the latest pre-deploy command failed")
		return ctrl.Result{}, true, err
	}
	res, ferr := r.fail(ctx, app, appv1alpha1.ReasonPreDeployFailed, err)
	return res, true, ferr
}

// preDeployNotStarted is the pre-deploy verdict when bex could not run the
// command at all (superseding an older run or its network policy failed): an
// infrastructure fault, worded so it never reads as the command's own failure.
// The verdict is the deploy's failure reason, so an API server refusal reads as
// the platform-error sentence (customerFailure, w9/090).
func preDeployNotStarted(ctx context.Context, app *appv1alpha1.App, err error) string {
	if shown, masked := customerFailure(ctx, app, appv1alpha1.ReasonPreDeployFailed, err); masked {
		return shown
	}
	return "The pre-deploy command could not be started: " + err.Error()
}

// hasPreDeployStep reports whether spec.preDeployCommand gates this App's
// rollouts. Cron jobs and static sites run no pre-deploy step.
//
// Neither does a cancel settling back onto a served release (w1/m152 t004): that
// release already passed its gate when it rolled out, and the command in the spec
// is the CANCELED release's. Gating on it ran the canceled deploy's migration
// against the served image — as a Job for the served generation, since the gen-2
// verdict never matches it — and held the service in Deploying until it finished.
func hasPreDeployStep(app *appv1alpha1.App) bool {
	// The selection is empty for a type that rolls no Deployment.
	return strings.TrimSpace(app.PreDeployStepCommand()) != "" && !canceledOverServed(app)
}

// preDeployLaunch is the Command or the Args that start a pre-deploy plane
// command on image, as the release's own container launches (launch):
//   - on a native image, `/bin/sh -c <command>` as arguments to its
//     entrypoint, native-init, which first links the secret files mounted for
//     the run into the service root, as it does for the service (w8/350);
//   - where the service's Docker Command overrides the image's program,
//     through shellCommand (w8/172), so `sh -c <script>` runs its script and
//     a plain command runs on a shell-less image;
//   - otherwise (a buildpack image) `/bin/sh -c` in place of its program.
func preDeployLaunch(app *appv1alpha1.App, image string, launch launchMode, command string) (cmd, args []string) {
	shell := legacyShellCommand(execution.KubernetesLiteral(command))
	switch {
	case runsNativeEntrypoint(app, image, launch):
		return nil, shell
	case shellRunsStartCommand(app, image, launch):
		return shellCommand(command), nil
	}
	return shell, nil
}

// preDeployPassed reports whether the current release may reach the pod
// template: it has no pre-deploy step, or the step already succeeded for this
// release generation.
func preDeployPassed(app *appv1alpha1.App) bool {
	if !hasPreDeployStep(app) {
		return true
	}
	pd := app.Status.PreDeploy
	return pd != nil && pd.Generation == releaseGeneration(app) && pd.Status == appv1alpha1.PreDeploySucceeded
}

// replicaPlan is what planReplicas resolved for this pass: the release plan, the
// served release's runtime a hold keeps serving (nil when there is none) and the
// replicas it runs. routed marks a pass that already wrote the public route
// (routeBeforeSuspend). poll marks a held pass that comes back within seconds on
// a step's or build's own poll.
type replicaPlan struct {
	releasePlan
	prior            *priorRelease
	replicas         int32
	autoscaleRequeue bool
	hibernateHold    bool
	routed           bool
	poll             bool
}

// scalableRuntime reports whether the App runs as a Deployment a held release
// can scale: web and private services and background workers. Cron jobs and
// static sites have none.
func scalableRuntime(app *appv1alpha1.App) bool {
	return app.RollsDeployment()
}

// holdPendingArtifact is holdServingRelease for every halt but a registry wait,
// open while a build's poll leaves the phase Building.
func (r *AppReconciler) holdPendingArtifact(ctx context.Context, app *appv1alpha1.App, buildHalt ctrl.Result) (bool, ctrl.Result, error) {
	building := buildHalt.RequeueAfter > 0 && app.Status.Phase == appv1alpha1.PhaseBuilding
	return r.holdServingRelease(ctx, app, buildHalt, building)
}

// holdRegistryWait holds a served release while its successor's image metadata
// read waits on a throttled or failing registry (imageRegistryWait), as a build
// in flight is held: routing, IP allow-lists, replicas and suspension follow
// the App, and the deploy stays open with the wait's phase and stall message
// and no verdict, so it still rolls once the registry answers (w32/031) within
// the deploy's rollout budget; past it the deploy fails (registryWaitExpired,
// w4/692). The pass keeps the wait's cadence, not the serving release's, and a
// hold error is logged rather than retried at once: either way the registry is
// read no sooner than the wait asks. A save comes back through the watch at once.
func (r *AppReconciler) holdRegistryWait(ctx context.Context, app *appv1alpha1.App, wait ctrl.Result) ctrl.Result {
	if _, _, err := r.holdServingRelease(ctx, app, ctrl.Result{}, true); err != nil {
		logf.FromContext(ctx).Error(err, "serving release not converged while the image registry read waits", "app", app.Name)
	}
	return wait
}

// holdServingRelease is the pre-deploy hold one stage earlier (w1/m157). While a
// newer release has no image yet (its build is queued, running, waiting on a
// registry credential or failed), its image's metadata read failed before
// dispatch (w32/m419) or waits on the registry (w32/031), or a suspended App
// reuses its serving image instead of building, the prior release's replicas
// and public routing keep following the App and its pod template stays
// untouched, or goes back if a release that ended unserved still holds the
// Deployment (restoreServedBehindHeld).
//
// buildHalt is the result buildFromSource halted with, zero for any other
// pass; its requeue is this pass's cadence. open marks a pass that leaves its
// release in flight: a build's poll in Building, or a registry wait in
// Deploying. That phase pins the release (releaseInFlight), so the hold keeps
// it, neither parking over it nor recording a failure in its place.
//
// A static site holds only its routing (holdPendingStaticArtifact).
//
// held=false keeps the pass on its halt: the opensandbox runtime, or no serving
// prior release. A background worker is held too (w1/m158): only its replicas
// move.
func (r *AppReconciler) holdServingRelease(ctx context.Context, app *appv1alpha1.App, buildHalt ctrl.Result, open bool) (bool, ctrl.Result, error) {
	if r.Mode != ModeKubernetes {
		return false, ctrl.Result{}, nil
	}
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		return r.holdPendingCronArtifact(ctx, app, buildHalt, open)
	}
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		return r.holdPendingStaticArtifact(ctx, app, buildHalt)
	}
	if !scalableRuntime(app) {
		return false, ctrl.Result{}, nil
	}
	obs, err := r.observeRelease(ctx, app)
	if err != nil {
		return true, ctrl.Result{}, err
	}
	prior := obs.prior
	if prior == nil {
		return false, ctrl.Result{}, nil
	}
	poll := buildHalt.RequeueAfter > 0
	held := func(res ctrl.Result, err error) (bool, ctrl.Result, error) {
		if err != nil && !open {
			res, err = r.failStep(ctx, app, err)
		}
		return true, res, err
	}

	// Asleep while a build is observed: nothing converges until a request stamps
	// last-active, which ends shouldAutoHibernate. Skip the plan so the build's
	// poll does not repeat traffic, autoscaling and disk reads for a service at 0.
	if poll && prior.dep.Spec.Replicas != nil && *prior.dep.Spec.Replicas == 0 && shouldAutoHibernate(app) {
		return true, buildHalt, nil
	}
	if !poll {
		// Served on the prior release's port, as the route is: the held release
		// may have changed spec.port.
		if err := r.convergeSharedChildren(ctx, app, prior.port); err != nil {
			return held(ctrl.Result{}, err)
		}
	}
	plan, res, halted, err := r.planReplicas(ctx, app, obs, poll)
	if halted {
		res.RequeueAfter = soonerRequeue(res.RequeueAfter, buildHalt.RequeueAfter)
		return held(res, err)
	}
	if wait, err := r.restoreServedBehindHeld(ctx, app, plan); err != nil || wait > 0 {
		return true, ctrl.Result{RequeueAfter: soonerRequeue(wait, buildHalt.RequeueAfter)}, err
	}
	if open && plan.parked {
		if _, _, err := r.convergeServingRoute(ctx, app, plan); err != nil {
			return held(ctrl.Result{}, err)
		}
		r.updateStatusRetrying(ctx, app, "releaseHeld")
		if plan.hibernateHold {
			buildHalt.RequeueAfter = soonerRequeue(buildHalt.RequeueAfter, hibernateRoutingGrace)
		}
		return true, buildHalt, nil
	}
	return held(r.settleHeldRuntime(ctx, app, plan, heldReleaseFailure(app), buildHalt.RequeueAfter))
}

// holdPendingStaticArtifact keeps a served static site's routing (hosts, IP
// allow-list, suspended responder), and the address status gives for it,
// following the App while its newer release is pending or failed (w32/003,
// w3-routine/281). The active revision keeps serving unpublished-over. The
// phase is the release's own while it is on its way; once it failed, the phase
// is the served release's, Running or suspended. The served release's images go
// on getting their forms (followWithStaticImages).
func (r *AppReconciler) holdPendingStaticArtifact(ctx context.Context, app *appv1alpha1.App, buildHalt ctrl.Result) (bool, ctrl.Result, error) {
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if !releaseHasServed(app) || staticHostMissing(app, hosts) {
		return false, ctrl.Result{}, nil
	}
	if _, err := r.convergeStaticRouting(ctx, app, hosts); err != nil {
		return true, ctrl.Result{}, err
	}
	r.setPublicRoutingCondition(app, hosts)
	setServingURLs(app, hosts)
	if failed := heldReleaseFailure(app); failed != "" {
		r.settlePriorRelease(ctx, app, failed, app.Spec.Suspended)
	} else {
		r.updateStatusRetrying(ctx, app, "releaseHeld")
	}
	return true, r.followWithStaticImages(ctx, app, app.Status.ActiveRevision, false, buildHalt), nil
}

// heldReleaseFailure names the failed step that ended the release a hold keeps
// off the served one: its build, its image's metadata read or, on a static
// site, its publish. It is empty while none of them has failed.
func heldReleaseFailure(app *appv1alpha1.App) string {
	switch {
	case terminalBuildFailureRecorded(app):
		return latestBuildFailed
	case imageReadFailureRecorded(app):
		return imageReadFailed
	case failedPublish(app) != nil:
		return latestPublishFailed
	}
	return ""
}

// staticReleaseFinishing reports a static site's current release that serves,
// or whose publish (a direct publish's clone or upload, a retained-publication
// restore copy, or a built site's upload) is still in flight with its artifact
// resolved: a saved change waiting for a deploy lets it finish on what it
// started with (w8/m460, w32/101). A failed release, one never dispatched, and
// one whose build has not produced its image are not finishing: publishing
// that with no image would upload the raw repository.
func staticReleaseFinishing(app *appv1alpha1.App) bool {
	if releaseRevision(app) == app.Status.ActiveRevision {
		return true
	}
	phase := app.Status.Phase
	return (phase == appv1alpha1.PhaseBuilding || phase == appv1alpha1.PhaseDeploying) &&
		app.Status.ReleaseGeneration > successfulReleaseGeneration(app) &&
		app.Status.ArtifactFingerprint == app.Status.ReleaseArtifactFingerprint &&
		!terminalBuildFailureRecorded(app)
}

// holdPendingCronArtifact keeps operational controls and run history converging
// while the next image is unavailable. A missing prior CronJob is not recreated
// from the pending spec: that would execute configuration that never deployed.
func (r *AppReconciler) holdPendingCronArtifact(ctx context.Context, app *appv1alpha1.App, buildHalt ctrl.Result, open bool) (bool, ctrl.Result, error) {
	if !releaseHasServed(app) {
		if err := r.acknowledgeManualRun(ctx, app); err != nil {
			return true, ctrl.Result{}, err
		}
		return false, ctrl.Result{}, nil
	}
	var prior batchv1.CronJob
	if err := r.Get(ctx, client.ObjectKey{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace}, &prior); err != nil {
		return true, buildHalt, client.IgnoreNotFound(err)
	}
	tmpl := prior.Spec.JobTemplate.Spec.Template
	pinCronPodAgainstScaleDown(&tmpl)
	if err := r.carrySavedCronCommand(ctx, app, &tmpl); err != nil {
		return true, ctrl.Result{}, err
	}
	res, err := r.convergeCronRuntime(ctx, app, tmpl)
	if err != nil {
		return true, res, err
	}
	res.RequeueAfter = soonerRequeue(res.RequeueAfter, buildHalt.RequeueAfter)
	if open || app.Status.Phase == appv1alpha1.PhaseBuilding {
		// Building or a registry wait (Deploying) pins the in-flight release.
		// Suspending its schedule must not replace that phase or acknowledge a
		// successful release.
		return true, res, updateStatusIfChanged(ctx, r.Client, app)
	}
	failed := "the latest build has no image yet"
	if imageReadFailureRecorded(app) {
		failed = imageReadFailed
	}
	r.settlePriorRelease(ctx, app, failed, app.Spec.Suspended)
	return true, res, nil
}

// carrySavedCronCommand puts a native cron's saved command into tmpl, the
// served CronJob's template that runs while the next release builds: each run
// reads the command (appv1alpha1.CronCommandOperational, w10/m866), so an
// edit reaches the next run now, and the release being built carries it too.
// Only a template the served release launched through its native image's
// entrypoint takes it, as bash arguments (w8/350); an empty command leaves the
// served release's own.
func (r *AppReconciler) carrySavedCronCommand(ctx context.Context, app *appv1alpha1.App, tmpl *corev1.PodTemplateSpec) error {
	if !appv1alpha1.CronCommandOperational(app.Spec) || app.Spec.Command == "" {
		return nil
	}
	launch, err := r.servedLaunch(ctx, app)
	if err != nil || (launch != launchNativeArgs && launch != launchImage) {
		return err
	}
	for i := range tmpl.Spec.Containers {
		if c := &tmpl.Spec.Containers[i]; c.Name == appContainerName && len(c.Command) == 0 {
			c.Args = nativeStartArgs(app.Spec.Command)
		}
	}
	return nil
}

// settleHeldRuntime converges a held release's serving runtime and, while it is
// awake, settles the status that pass left: the prior release keeps serving when
// failed names the failed step, otherwise as the pass left it. Awake is the
// plan's decision, not the cached Deployment's scale, which on a wake pass can
// still show the parked count. extra folds the gate's own requeue in. Errors
// come back unrecorded, with their reason where they have one.
func (r *AppReconciler) settleHeldRuntime(ctx context.Context, app *appv1alpha1.App, plan replicaPlan, failed string, extra time.Duration) (ctrl.Result, error) {
	res, err := r.convergeServingRuntime(ctx, app, plan)
	if err != nil || plan.parked {
		return res, err
	}
	if failed != "" {
		r.settlePriorRelease(ctx, app, failed, false)
	} else {
		r.updateStatusRetrying(ctx, app, "releaseHeld")
	}
	res.RequeueAfter = soonerRequeue(res.RequeueAfter, extra)
	return res, nil
}

// convergeServingRuntime moves a serving prior release's replicas and, unless it
// is a background worker, its public routing to what the App wants, then parks
// it or keeps its running requeue.
func (r *AppReconciler) convergeServingRuntime(ctx context.Context, app *appv1alpha1.App, plan replicaPlan) (ctrl.Result, error) {
	hosts, serving, err := r.convergeServingRoute(ctx, app, plan)
	if err != nil {
		return ctrl.Result{}, err
	}
	r.reconcilePlatformRedeploy(ctx, app, plan.prior.dep, time.Now().UTC())
	if plan.parked {
		return r.parkKubernetes(ctx, app, app.Status.Image, hosts, plan.autoHibernating, plan.hibernateHold)
	}
	setRunningReplicas(app, plan.prior.dep.Status.ReadyReplicas)
	completeAutoscalingTransition(app, plan.prior.dep.Status.Replicas, plan.prior.dep.Status.ReadyReplicas, time.Now())
	res, err := r.runningRequeue(ctx, app, plan.autoscaleRequeue)
	if err != nil {
		return res, err
	}
	if platformRedeployInProgress(app) {
		res.RequeueAfter = soonerRequeue(res.RequeueAfter, 5*time.Second)
	}
	if plan.replicas > 0 && !serving && r.ActivatorService != "" && startsFree(app) {
		res.RequeueAfter = soonerRequeue(res.RequeueAfter, wakeReadyPoll)
	}
	return res, nil
}

// convergeServingRoute scales the prior release's Deployment and routes its
// public Ingress without touching the pod template, and reports the hosts routed
// and whether a pod is ready. A background worker returns right after the scale,
// with no hosts. Errors carry their failure reason (stepFailure).
func (r *AppReconciler) convergeServingRoute(ctx context.Context, app *appv1alpha1.App, plan replicaPlan) ([]string, bool, error) {
	dep := plan.prior.dep
	scaled := dep.Spec.Replicas == nil || *dep.Spec.Replicas != plan.replicas
	base := dep.DeepCopy()
	// The served template keeps its release, but its pods carry the App's
	// current network policy labels, which the free-plan SMTP deny and the
	// send-only ingress deny select by and which may not wait for the held
	// release (w8/m127, w6/m640). Its environment labels reach the running pods
	// in place instead (relabelAppPods, w4/m342).
	relabeled := syncPolicyLabels(&dep.Spec.Template, app)
	if scaled || relabeled {
		dep.Spec.Replicas = &plan.replicas
		if err := r.Patch(ctx, dep, client.MergeFrom(base)); err != nil {
			return nil, false, err
		}
	}

	serving := dep.Status.ReadyReplicas > 0
	if !app.Spec.InternallyAddressable() {
		return nil, serving, nil // a worker has no Service, Ingress or URL to route (w1/m158)
	}
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if !app.Spec.PubliclyRoutable() {
		hosts = nil
	}
	r.setPublicRoutingCondition(app, hosts)
	// A poll skips the rewrite while the route and its inbound IP rules already
	// match, since a poll comes back every few seconds. Other middleware edits
	// converge on the next pass that is not a poll.
	if _, err := r.convergePublicRoute(ctx, app, hosts, plan.prior.port, plan, serving, plan.poll && !scaled); err != nil {
		return nil, false, err
	}
	// The address moves with the route, not with the next release to go live
	// (w3-routine/281). The caller's status write records it.
	setServingURLs(app, hosts)
	return hosts, serving, nil
}

// convergePublicRoute points hosts at the backend this pass serves them from
// (ingressBackend), and reports whether that is the App's own Service. It writes
// nothing when the pass already moved the route (routeBeforeSuspend) or, with
// skipMatching, while the route already matches and names the App's inbound IP
// rules. Errors carry their failure reason (stepFailure).
func (r *AppReconciler) convergePublicRoute(ctx context.Context, app *appv1alpha1.App, hosts []string, port int, plan replicaPlan, serving, skipMatching bool) (direct bool, err error) {
	if plan.routed {
		return false, nil
	}
	svc, svcPort, err := r.ingressBackend(ctx, app, port, plan.autoHibernating, serving)
	if err != nil {
		return false, &stepFailure{reason: "MaintenanceRoutingFailed", err: err}
	}
	direct = svc == app.Name
	if skipMatching {
		routed, err := r.ingressRoutes(ctx, app, hosts, svc, svcPort)
		if err != nil {
			return direct, err
		}
		if routed {
			if named, err := r.namesIPRules(ctx, app, svc); err != nil || named {
				return direct, err
			}
		}
	}
	if reason, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, svc, svcPort); err != nil {
		return false, &stepFailure{reason: reason, err: err}
	}
	return direct, nil
}

// ingressRoutes reports whether the App's Ingresses already have exactly one
// rule per host, concrete hosts on its serving Ingress and wildcards on its
// wildcard Ingress (w4/m326), sending every path to svc:port. With no hosts of
// a kind, a missing Ingress is already right.
func (r *AppReconciler) ingressRoutes(ctx context.Context, app *appv1alpha1.App, hosts []string, svc string, port int32) (bool, error) {
	var concrete, wildcards []string
	for _, h := range hosts {
		if appv1alpha1.IsWildcardHost(h) {
			wildcards = append(wildcards, h)
		} else {
			concrete = append(concrete, h)
		}
	}
	routed, err := r.ingressHasRoutes(ctx, app.Namespace, app.Name, concrete, svc, port)
	if err != nil || !routed {
		return false, err
	}
	return r.ingressHasRoutes(ctx, app.Namespace, wildcardIngressName(app.Name), wildcards, svc, port)
}

// ingressHasRoutes is ingressRoutes for one Ingress.
func (r *AppReconciler) ingressHasRoutes(ctx context.Context, namespace, name string, hosts []string, svc string, port int32) (bool, error) {
	var ing networkingv1.Ingress
	if err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &ing); err != nil {
		if apierrors.IsNotFound(err) {
			return len(hosts) == 0, nil
		}
		return false, err
	}
	want := make(map[string]bool, len(hosts))
	for _, h := range hosts {
		want[h] = true
	}
	if len(ing.Spec.Rules) != len(want) {
		return false, nil
	}
	for _, rule := range ing.Spec.Rules {
		if !want[rule.Host] || rule.HTTP == nil || len(rule.HTTP.Paths) == 0 {
			return false, nil
		}
		for _, path := range rule.HTTP.Paths {
			if path.Backend.Service == nil || path.Backend.Service.Name != svc || path.Backend.Service.Port.Number != port {
				return false, nil
			}
		}
	}
	return true, nil
}

// syncPolicyLabels sets the App's networkPolicyLabels on tpl, removing those
// that do not apply, and reports whether tpl changed.
func syncPolicyLabels(tpl *corev1.PodTemplateSpec, app *appv1alpha1.App) bool {
	changed := false
	for key, want := range networkPolicyLabels(app) {
		changed = syncTemplateLabel(tpl, key, want) || changed
	}
	return changed
}

// syncRestoredPolicyLabels gives a served release's template, restored over a
// canceled deploy, the networkPolicyLabels of the plan it runs (templateTier,
// as recordServedTier reads it), and reports whether tpl changed. The record
// may predate a label, as every one from before w6/m640 predates the send-only
// one, and a canceled deploy restores it on every pass.
func syncRestoredPolicyLabels(tpl *corev1.PodTemplateSpec, app *appv1alpha1.App) bool {
	served := *app // networkPolicyLabels reads the spec's type and tier only
	if tier, ok := templateTier(*tpl); ok {
		served.Spec.Tier = tier
	}
	return syncPolicyLabels(tpl, &served)
}

// syncTemplateLabel sets key to want on tpl (removing it when want is empty)
// and reports whether tpl changed.
func syncTemplateLabel(tpl *corev1.PodTemplateSpec, key, want string) bool {
	if tpl.Labels[key] == want {
		return false
	}
	if want == "" {
		delete(tpl.Labels, key)
		return true
	}
	if tpl.Labels == nil {
		tpl.Labels = map[string]string{}
	}
	tpl.Labels[key] = want
	return true
}

// SetupWithManager sets up the controller with the Manager.
func (r *AppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if err := r.setupSavedConfigurationStatus(mgr); err != nil {
		return err
	}
	if err := r.setupImageCheck(mgr); err != nil {
		return err
	}
	// Publish the cache gate from setup rather than from the first dispatch, so
	// an idle fleet still reports it: an absent series and a disabled cache are
	// different things, and a dashboard cannot tell them apart after the fact.
	publishBuildCacheEnabled(r.BuildCache)
	// Config propagation on restart: operator-level settings (cluster issuer, base
	// domain, tier ladder) come from env, so a config change always arrives as an
	// operator restart — and reaches every running App because informer replay
	// enqueues a Create per App once the cache syncs (GenerationChangedPredicate
	// only filters Updates). That invariant is pinned by startup_requeue_test.go;
	// this runnable only makes the fleet-wide pass visible in the logs.
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		if !mgr.GetCache().WaitForCacheSync(ctx) {
			return nil // manager shutting down before the cache synced
		}
		var apps appv1alpha1.AppList
		if err := mgr.GetClient().List(ctx, &apps); err != nil {
			mgr.GetLogger().Error(err, "listing Apps at startup failed")
			return nil
		}
		mgr.GetLogger().Info("operator start: all Apps re-reconcile via informer replay", "count", len(apps.Items))
		return nil
	})); err != nil {
		return err
	}
	// The build plane's live admission gauges (docs/ADR060 D5). Cluster-wide, so
	// no single App's reconcile can compute them; registered here so they follow
	// the reconciler's own build-plane wiring rather than being a second place
	// cmd/manager has to remember to configure.
	// r.BuildClient explicitly, never buildPlaneClient()'s cached fallback: the
	// manager's cache narrows only Secrets, so listing build Pods through it would
	// start a cluster-wide Pod informer for a gauge.
	if err := mgr.Add(&BuildCensusCollector{
		Client:         r.BuildClient,
		Namespace:      r.BuildNamespace,
		KpackNamespace: r.KpackNamespace,
		Apps:           mgr.GetClient(),
	}); err != nil {
		return err
	}
	workers := max(r.MaxConcurrentReconciles, 1)
	r.buildSlotFreed = make(chan event.GenericEvent, buildSlotWakeBuffer)
	r.appWoken = make(chan event.GenericEvent, buildSlotWakeBuffer)
	return ctrl.NewControllerManagedBy(mgr).
		// A build ending frees a slot for the releases the cluster ceiling holds
		// (wakeHeldBuilds, docs/ADR060 §D6).
		WatchesRawSource(crsource.Channel(r.buildSlotFreed, &handler.EnqueueRequestForObject{})).
		// A listener sweep (scanPrivatePorts, w4/665) or a read of an App's image
		// (startImageRead) ended off the worker, or a place for one is free
		// (registryReadGate).
		WatchesRawSource(crsource.Channel(r.appWoken, &handler.EnqueueRequestForObject{})).
		For(&appv1alpha1.App{}, crbuilder.WithPredicates(generationOrDeletionPredicate{})).
		// An App mid-change when the manager starts goes ahead of the
		// startup sweep (w5/m370 t003).
		WatchesRawSource(crsource.Kind(mgr.GetCache(), &appv1alpha1.App{}, inFlightFirstAtStart())).
		// Deployment readiness and rollout revisions live entirely in status, so
		// child resourceVersion updates must not inherit the App's generation-only
		// primary filter. Pod events close the shorter crash-loop window before the
		// Deployment controller has recomputed availableReplicas.
		Owns(&appsv1.Deployment{}, crbuilder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(appPodRequests),
			crbuilder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		// A build's push, a publish's last step and the end of a Job the App
		// waits on wake it at once, before its poll would (plane_wake.go,
		// w37/m1139, w37/045).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(planeObjectApp),
			crbuilder.WithPredicates(planePodDone)).
		Watches(&batchv1.Job{}, handler.EnqueueRequestsFromMapFunc(planeObjectApp),
			crbuilder.WithPredicates(planeJobEnded)).
		// A disk grow advances in the claim's status (w6/m557).
		Owns(&corev1.PersistentVolumeClaim{}, crbuilder.WithPredicates(diskClaimStatusChanged)).
		Owns(&networkingv1.Ingress{}, crbuilder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&networkingv1.NetworkPolicy{}, crbuilder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&batchv1.CronJob{}, crbuilder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		WithOptions(crcontroller.Options{MaxConcurrentReconciles: workers}).
		Named("app").
		Complete(requeueConflicts(r))
}

func appPodRequests(_ context.Context, object client.Object) []reconcile.Request {
	name := object.GetLabels()[labelApp]
	if name == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: object.GetNamespace(), Name: name}}}
}

// finalizerOverrunWindow returns the window past which a still-running
// finalization (App, Database or KeyValue) is surfaced as stalled. override is
// that reconciler's FinalizerOverrunAfter: a test seam so the overrun path can
// be exercised without a multi-minute wall-clock wait.
func finalizerOverrunWindow(override time.Duration) time.Duration {
	if override > 0 {
		return override
	}
	return finalizerOverrunAfter
}

// deletionOverran reports whether finalization has run past its bound. It keys
// on the App's own DeletionTimestamp — the wall-clock instant Kubernetes
// accepted the delete — so no extra status field is needed to remember when
// teardown began, and a manager restart mid-teardown still measures from the
// same origin.
func (r *AppReconciler) deletionOverran(app *appv1alpha1.App) bool {
	if app.DeletionTimestamp.IsZero() {
		return false
	}
	return time.Since(app.DeletionTimestamp.Time) >= finalizerOverrunWindow(r.FinalizerOverrunAfter)
}

// recordDeletionStalled stamps the DeletionStalled condition so a wedged
// finalizer (a static-content purge that keeps failing, a missing publish
// Secret, an S3 outage) is observable to operators within a bounded window
// instead of leaving the App Terminating and hidden indefinitely — the 2+-hour
// hang w3/m81 was promoted to close. It deliberately never force-removes the
// finalizer: the resource stays absent from tenant by-id reads (NotFound) and
// keeps counting against the workspace `terminating` quota (w6/m129) until
// cleanup succeeds, so no object prefix is silently orphaned behind
// scripts/delete-audit.sh. Idempotent — the message is a stable step label
// (the underlying error is logged separately), so meta.SetStatusCondition
// writes once and no-ops on later stalled passes.
func (r *AppReconciler) recordDeletionStalled(ctx context.Context, app *appv1alpha1.App, blockedStep string) {
	changed := meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type:               conditionDeletionStalled,
		Status:             metav1.ConditionTrue,
		Reason:             reasonCleanupExceededDeadline,
		ObservedGeneration: app.Generation,
		Message: fmt.Sprintf("app finalization has not completed within %s of deletion (%s); the finalizer is retained so no data is orphaned, the resource stays absent from tenant reads and keeps counting against the workspace terminating quota until cleanup succeeds",
			finalizerOverrunWindow(r.FinalizerOverrunAfter), blockedStep),
	})
	if !changed {
		return
	}
	logf.FromContext(ctx).Error(nil, "App finalization stalled past its bound; surfaced as DeletionStalled",
		"app", app.Name, "window", finalizerOverrunWindow(r.FinalizerOverrunAfter), "step", blockedStep)
	r.updateStatusRetrying(ctx, app, "recordDeletionStalled")
}

// handleAppDeletion runs the finalizer teardown for an App being deleted:
// cleans up build artifacts, cert-manager TLS Secrets, static-site S3 content,
// and Zot registry images that ownerRefs can't cascade to. Extracted from
// Reconcile to keep its cyclomatic complexity in check.
func (r *AppReconciler) handleAppDeletion(ctx context.Context, app *appv1alpha1.App) (ctrl.Result, error) {
	if controllerutil.ContainsFinalizer(app, finalizer) {
		log := logf.FromContext(ctx)
		var errs []error
		if app.Status.SandboxID != "" && r.Runtime != nil {
			if err := r.Runtime.Delete(ctx, app.Status.SandboxID); err != nil {
				errs = append(errs, fmt.Errorf("delete sandbox: %w", err))
			}
		}
		// Cross-namespace build/predeploy Jobs and kpack Images in the build
		// namespaces — ownerRefs are invalid across namespaces so nothing cascades.
		ns := r.buildNamespace(app.Namespace)
		cl := r.buildPlaneClient()
		// Latch static publish evidence before execution cleanup reaps the
		// publish Jobs that may be its only trace (w2/076).
		staticEvidenceErr := r.latchStaticPublishEvidence(ctx, app, ns, cl)
		executionPending, listed, err := r.reclaimAppExecution(ctx, app, ns, cl)
		errs = append(errs, err)
		externalPending, err := r.reclaimAppExternalArtifacts(ctx, app, ns, cl, listed.StoreWriter(), staticEvidenceErr)
		errs = append(errs, err)
		cleanupErr := errors.Join(errs...)
		// A finalization that outruns its bound is surfaced, not hidden (w3/m81):
		// stamp DeletionStalled and back the requeue off from settleRequeue to
		// childHealthRequeue so a wedged App stops hot-looping. The finalizer is
		// still retained on every non-terminal branch below.
		overran := r.deletionOverran(app)
		if cleanupErr != nil {
			if overran {
				r.recordDeletionStalled(ctx, app, "external/execution cleanup returned errors")
			}
			log.Error(cleanupErr, "App finalization cleanup blocked; preserving registry credentials",
				"app", app.Name, "executionPending", executionPending, "externalPending", externalPending)
			return ctrl.Result{}, cleanupErr
		}
		if executionPending || externalPending {
			if overran {
				step := "external resource cleanup still pending"
				if writer := listed.StoreWriter(); writer != "" && app.Spec.Type == appv1alpha1.TypeStaticSite {
					step = "static content is purged once nothing can write to it: waiting for " + writer
				}
				r.recordDeletionStalled(ctx, app, step)
				return ctrl.Result{RequeueAfter: childHealthRequeue}, nil
			}
			log.Info("App finalization cleanup pending; preserving registry credentials",
				"app", app.Name, "executionPending", executionPending, "externalPending", externalPending)
			return ctrl.Result{RequeueAfter: r.diskCleanupRequeue(app)}, updateStatusIfChanged(ctx, r.Client, app)
		}

		// Per-App registry credentials are the least-privilege authority used to
		// delete and then prove the repository absent. Revoke them only after all
		// execution and external artifacts have converged; otherwise a transient
		// registry/RBAC failure destroys the only credential that can retry safely.
		credentialsPending, err := r.revokeAppRegistryCredentials(ctx, app, ns, cl, listed)
		if err != nil {
			if overran {
				r.recordDeletionStalled(ctx, app, "registry credential revocation returned an error")
			}
			log.Error(err, "App finalization credential revocation blocked", "app", app.Name)
			return ctrl.Result{}, err
		}
		if credentialsPending {
			if overran {
				r.recordDeletionStalled(ctx, app, "registry credential revocation still pending")
				return ctrl.Result{RequeueAfter: childHealthRequeue}, nil
			}
			log.Info("App finalization credential revocation pending", "app", app.Name)
			return ctrl.Result{RequeueAfter: settleRequeue}, nil
		}
		controllerutil.RemoveFinalizer(app, finalizer)
		if err := r.Update(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
		r.stoppedCanceledBuilds.Delete(app.UID)
		r.suspendRouteMoved.Delete(app.UID)
		r.snapshotsCollected.Delete(app.UID)
		r.StaticMoves.Forget(app.UID)
	}
	return ctrl.Result{}, nil
}

// reclaimAppExecution also returns the reclaim's listing of namespace, so the
// rest of this pass deletes no build-namespace object by name that it lacks.
func (r *AppReconciler) reclaimAppExecution(ctx context.Context, app *appv1alpha1.App, namespace string, cl client.Client) (bool, build.Listing, error) {
	var errs []error
	pending := false
	owned := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: app.Labels[labelWorkspace], Namespace: app.Namespace}
	done, _, listed, err := build.ReclaimAppArtifacts(ctx, owned, namespace, cl)
	pending = pending || !done
	if err != nil {
		errs = append(errs, fmt.Errorf("reclaim build artifacts: %w", err))
	}
	if r.KpackNamespace != "" && r.KpackNamespace != namespace {
		done, _, _, err := build.ReclaimAppArtifacts(ctx, owned, r.KpackNamespace, cl)
		pending = pending || !done
		if err != nil {
			errs = append(errs, fmt.Errorf("reclaim buildpack build artifacts: %w", err))
		}
	}
	// The reclaim has just listed the namespace, so a name its listing lacks is
	// gone and is not read: a pending cleanup requeues every two seconds, and
	// each read of a gone name is a GET answered 404 (w22/131).
	if namespace != app.Namespace {
		for _, name := range r.knownBuildSecretNames(app) {
			if listed.LacksSecret(name) {
				continue
			}
			// Delete only a Secret this App owns; a same-named foreign/platform
			// Secret in the shared build namespace must survive the finalizer
			// (codex-security #5 — the loop used to delete by name, no owner check).
			done, deleteErr := deleteOwnedObject(ctx, cl, namespace, name, &corev1.Secret{}, owned)
			pending = pending || !done
			if deleteErr != nil {
				errs = append(errs, fmt.Errorf("delete copied build Secret %s: %w", name, deleteErr))
			}
		}
	}
	// round 12, finding 1: the execution NetworkPolicy name derives from the
	// workspace-local App name and lives in the shared build namespace, so the
	// bare deleteAndWait below would also remove a SAME-NAMED App's policy in
	// another workspace. Gate on the artifact ownership labels like the Secrets.
	if execPolicyName := build.JobName(app.Name, "execution-egress"); !listed.LacksNetworkPolicy(execPolicyName) {
		if done, deleteErr := deleteOwnedObject(ctx, cl, namespace, execPolicyName, &networkingv1.NetworkPolicy{}, owned); deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete execution NetworkPolicy: %w", deleteErr))
		} else {
			pending = pending || !done
		}
	}
	// ReclaimAppArtifacts removes the build reach's build-namespace half. Its
	// workspace halves are the App's own, but garbage collection takes them
	// only once this finalizer lets the App go, which a slow purge can hold
	// for hours: revoke them with the build they served (w9/124).
	for _, name := range buildIngressPolicyNames(app.Name) {
		done, deleteErr := deleteOwnedObject(ctx, r.Client, app.Namespace, name, &networkingv1.NetworkPolicy{}, owned)
		pending = pending || !done
		if deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete build reach NetworkPolicy %s: %w", name, deleteErr))
		}
	}
	return pending, listed, errors.Join(errs...)
}

// deleteOwnedObject deletes the named object in namespace only if it belongs to
// the given App identity (the artifactLabels UID). A foreign or platform object
// that happens to share the App-controlled name — possible in the SHARED build
// namespace, where object names derive from the workspace-local App name — is
// left untouched. NotFound and not-owned are both "done" (true, nothing to wait
// on); false means a delete was issued and the caller should requeue to observe
// it settle — the same semantics as deleteAndWait, plus the ownership gate
// (codex-security #5; extended to the execution NetworkPolicy and the
// build-namespace reg-pull mirror in codex-security round 12, finding 1).
func deleteOwnedObject(ctx context.Context, cl client.Client, namespace, name string, obj client.Object, owned execution.ArtifactIdentity) (bool, error) {
	if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	}
	if !owned.Owns(obj) {
		return true, nil // not ours — leave a foreign/platform object intact
	}
	if !obj.GetDeletionTimestamp().IsZero() {
		return false, nil
	}
	if err := cl.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
		return false, err
	}
	return false, nil
}

// reclaimAppExternalArtifacts drives the cleanup of what an App left outside
// the cluster. storeWriter names what of it could still write to the
// static-site store, "" for nothing (build.Listing.StoreWriter).
func (r *AppReconciler) reclaimAppExternalArtifacts(ctx context.Context, app *appv1alpha1.App, namespace string, cl client.Client, storeWriter string, staticEvidenceErr error) (bool, error) {
	var errs []error
	pending := false
	diskDone, diskErr := r.reconcileDiskSnapshotCleanup(ctx, app)
	pending = pending || !diskDone
	if diskErr != nil {
		errs = append(errs, fmt.Errorf("purge disk snapshots: %w", diskErr))
	}
	// Stop the Ingress/cert-manager producers before deleting their TLS Secret.
	// Otherwise ingress-shim can recreate the Secret on every finalizer pass and
	// make an otherwise residue-free image service wait indefinitely.
	tlsProducersDone, err := r.quiesceTLSProducers(ctx, app)
	pending = pending || !tlsProducersDone
	errs = append(errs, err)
	if tlsProducersDone {
		tlsDone, tlsErr := r.deleteTLSSecrets(ctx, app)
		pending = pending || !tlsDone
		errs = append(errs, tlsErr)
	}
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		var unavailable error
		if !r.StaticStore.Configured() {
			unavailable = fmt.Errorf("static purge configuration is unavailable")
		} else if credentialErr := r.staticPurgeKeys(ctx, app, namespace); credentialErr != nil {
			unavailable = fmt.Errorf("static publish %w", credentialErr)
		}
		if unavailable != nil {
			// Without the store or its credential the purge cannot run. That
			// blocks deletion only while content may exist: an App that never
			// dispatched a publish (e.g. a dev cluster with no publish
			// credential) has nothing in the object store (w2/076). Any
			// publish evidence, or failing to look for it, keeps the
			// finalizer failing closed.
			switch {
			case staticEvidenceErr != nil:
				errs = append(errs, unavailable, staticEvidenceErr)
			case staticPublishRecorded(app):
				errs = append(errs, unavailable)
			default:
				logf.FromContext(ctx).Info("static site never published; no object-store content to purge",
					"app", app.Name, "reason", unavailable.Error())
			}
		} else {
			done, purgeErr := r.reconcileStaticPurge(ctx, app, namespace, cl, storeWriter)
			pending = pending || !done
			if purgeErr != nil {
				errs = append(errs, fmt.Errorf("purge static content: %w", purgeErr))
			}
		}
	}
	cacheDone, cacheErr := r.reclaimBuildCache(ctx, app, namespace, cl)
	pending = pending || !cacheDone
	if cacheErr != nil {
		errs = append(errs, fmt.Errorf("purge build cache: %w", cacheErr))
	}
	if r.Registry != "" && r.appNeedsRegistryCred(app) && app.Annotations[annotRegistryPurgeComplete] != registryCredentialRotateTrue {
		done, registryErr := r.deleteRegistryRepo(ctx, app)
		pending = pending || !done
		if registryErr != nil {
			errs = append(errs, fmt.Errorf("delete registry images: %w", registryErr))
		} else if done {
			before := client.MergeFrom(app.DeepCopy())
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, annotRegistryPurgeComplete, registryCredentialRotateTrue)
			if patchErr := r.Patch(ctx, app, before); patchErr != nil {
				errs = append(errs, fmt.Errorf("record registry purge completion: %w", patchErr))
			}
		}
	}
	return pending, errors.Join(errs...)
}

// staticPurgeKeys returns nil once every key the purge of app's files needs is
// there: the shared one, or, where workspaces have keys of their own, the
// workspace's for its own root and the shared one, which the operator alone then
// uses, for what has not been moved from the shared roots.
func (r *AppReconciler) staticPurgeKeys(ctx context.Context, app *appv1alpha1.App, namespace string) error {
	cl, layout := r.buildPlaneClient(), staticLayoutOf(app)
	if r.StaticPublishKeys == nil {
		return validateAWSCredentialSecret(ctx, cl, namespace, r.StaticStore.Secret)
	}
	if len(layout.ownRoots(app)) > 0 && app.Annotations[annotStaticPurgeComplete] != string(app.UID) {
		if err := r.staticPublishKey(ctx, app, cl, namespace); err != nil {
			return err
		}
	}
	if len(layout.sharedRoots(app)) > 0 {
		return validateAWSCredentialSecret(ctx, cl, namespace, r.StaticStore.Secret)
	}
	return nil
}

// reconcileStaticPurge drives the purge of the App's files in the static-site
// store, and reports whether it is done. The purge Job lists the store once,
// so it is created only when storeWriter is "": an object stored after that
// would outlive the site (w8-routine/m1003). A purge that already runs, or is
// done, goes on.
//
// The Job holds the key app's other Jobs do. Where that is the workspace's own,
// it reaches the workspace's own root alone, and the operator itself erases what
// is left under the shared ones first (purgeSharedStaticRoots).
func (r *AppReconciler) reconcileStaticPurge(ctx context.Context, app *appv1alpha1.App, namespace string, cl client.Client, storeWriter string) (bool, error) {
	purged := app.Annotations[annotStaticPurgeComplete] == string(app.UID)
	if r.StaticPublishKeys != nil && !purged && staticLayoutOf(app).state != staticLayoutOwn {
		if storeWriter != "" {
			return false, nil
		}
		if done, err := r.purgeSharedStaticRoots(ctx, app); !done || err != nil {
			return false, err
		}
		purged = app.Annotations[annotStaticPurgeComplete] == string(app.UID)
	}
	layout, store := staticLayoutOf(app), r.staticStoreOf(app)
	roots := layout.ownRoots(app)
	if !store.WorkspaceKey {
		for _, root := range append(appIdentity(app).PurgePrefixes(app.Status.StaticPrefix), layout.sharedRoots(app)...) {
			if !slices.Contains(roots, root) {
				roots = append(roots, root)
			}
		}
	}
	job, err := publish.PurgeJob(app.Name, string(app.UID), app.Labels[labelWorkspace], app.Namespace, store, namespace, "", roots...)
	if err != nil {
		return false, err
	}
	if storeWriter != "" && !purged {
		err := cl.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{})
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("read purge Job %s: %w", job.Name, err)
		}
	}
	return reconcileCleanupJob(ctx, cl, app, job, annotStaticPurgeComplete)
}

// purgeSharedStaticRoots erases what app has under the shared roots, where no Job
// may hold the key that reaches them, and records it: a site that had no files
// elsewhere is purged, and another has the rest under its workspace's own root.
func (r *AppReconciler) purgeSharedStaticRoots(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	done, err := r.StaticMoves.Purge(ctx, app)
	if !done || err != nil {
		return false, err
	}
	if staticLayoutOf(app).state != staticLayoutShared {
		return true, setStaticLayout(ctx, r.Client, app, staticLayout{state: staticLayoutOwn})
	}
	return true, r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotStaticPurgeComplete, string(app.UID))
	})
}

// reclaimBuildCache deletes the App lifetime's S3 build caches (w9/m492) once
// the App is gone, through a durable cleanup Job in the build namespace, the
// only namespace that holds the cache store's credential. Only a source-built
// App can have a cache; every other App, and every App under the registry
// backend (whose cache repository leaves with the App's image repository), is
// done at once. A missing credential fails closed, as the static purge does:
// the App's layers would otherwise outlive it, and nothing else would say so.
//
// Where workspaces hold their own keys, the purge holds the App's workspace's
// key, which reaches only the App's current root: its root from before
// workspace keys is left to the bucket's 30-day expiry, and an App with no
// workspace, which no workspace key ever cached, is done at once. Until then
// the bucket-wide key purges both roots.
func (r *AppReconciler) reclaimBuildCache(ctx context.Context, app *appv1alpha1.App, namespace string, cl client.Client) (bool, error) {
	if !r.BuildCache || !r.BuildCacheStore.Configured() || app.Spec.Repo == "" {
		return true, nil
	}
	store := r.BuildCacheStore
	workspace := app.Labels[labelWorkspace]
	if r.BuildCacheKeys != nil {
		if !canonicalWorkspace.MatchString(workspace) {
			return true, nil
		}
		store.Secret = BuildCacheSecretName(workspace)
	}
	if app.Annotations[annotBuildCachePurgeComplete] != string(app.UID) {
		if err := validateAWSCredentialSecret(ctx, cl, namespace, store.Secret); err != nil {
			if r.BuildCacheKeys != nil {
				r.BuildCacheKeys.Kick(workspace)
			}
			return false, fmt.Errorf("build cache store %w", err)
		}
	}
	job, err := build.CachePurgeJob(app.Name, string(app.UID), workspace, app.Namespace,
		store, r.BuildCacheKeys == nil, namespace, cleanupJobName(buildCachePurgeJobPrefix, app.Name, app.UID))
	if err != nil {
		return false, err
	}
	return reconcileCleanupJob(ctx, cl, app, job, annotBuildCachePurgeComplete)
}

// validateAWSCredentialSecret fails before a Pod is dispatched, so a missing
// key is actionable instead of leaving the Job in CreateContainerConfigError.
func validateAWSCredentialSecret(ctx context.Context, cl client.Client, namespace, name string) error {
	_, err := awsCredentialSecret(ctx, cl, namespace, name)
	return err
}

// awsCredentialSecret reads a Secret that has to hold a complete S3 key.
func awsCredentialSecret(ctx context.Context, cl client.Client, namespace, name string) (*corev1.Secret, error) {
	var secret corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &secret); err != nil {
		return nil, fmt.Errorf("credential Secret %s/%s is unavailable: %w", namespace, name, err)
	}
	for _, key := range []string{backupAccessKey, backupSecretKey} {
		if len(secret.Data[key]) == 0 {
			return nil, fmt.Errorf("credential Secret %s/%s is missing key %s", namespace, name, key)
		}
	}
	return &secret, nil
}

// revokeAppRegistryCredentials reads no build-namespace Secret that listed,
// this pass's listing of namespace, lacks (w22/131).
func (r *AppReconciler) revokeAppRegistryCredentials(ctx context.Context, app *appv1alpha1.App, namespace string, cl client.Client, listed build.Listing) (bool, error) {
	if r.PerAppRegistry == nil {
		return false, nil
	}
	id := appIdentity(app)
	pullSec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: id.PullSecretName(), Namespace: app.Namespace}}
	if !r.appNeedsRegistryCred(app) {
		// A reconciler may temporarily have no Registry URL while deleting an
		// App that was issued credentials earlier. The owned pull Secret is the
		// durable evidence in that case; an external prebuilt App has neither
		// the registry-hosted image nor this Secret and remains a true no-op.
		if err := cl.Get(ctx, client.ObjectKeyFromObject(pullSec), pullSec); apierrors.IsNotFound(err) {
			return false, nil
		} else if err != nil {
			return false, fmt.Errorf("discover per-app registry credentials: %w", err)
		}
	}
	var errs []error
	pending := false
	if err := r.PerAppRegistry.RevokeCredsFor(ctx, id); err != nil {
		errs = append(errs, fmt.Errorf("revoke per-app registry credentials: %w", err))
	}
	owned := execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: app.Labels[labelWorkspace], Namespace: app.Namespace}
	terminating, namespaceErr := namespaceDeletionOwnsLocalCleanup(ctx, cl, app.Namespace)
	if namespaceErr != nil {
		errs = append(errs, namespaceErr)
	} else if !terminating {
		if done, deleteErr := deleteAndWait(ctx, cl, pullSec); deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete per-app pull Secret: %w", deleteErr))
		} else {
			pending = pending || !done
		}
	}
	if namespace != app.Namespace && !listed.LacksSecret(pullSec.Name) {
		// round 12, finding 1: the build-namespace reg-pull mirror carries the
		// same workspace-local App name and a same-named App in another
		// workspace builds and pulls with the object mirrored here — the bare
		// deleteAndWait would revoke ITS credential too. Gate on ownership.
		done, deleteErr := deleteOwnedObject(ctx, cl, namespace, pullSec.Name, &corev1.Secret{}, owned)
		if deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete build-namespace registry Secret: %w", deleteErr))
		} else {
			pending = pending || !done
		}
	}
	return pending, errors.Join(errs...)
}

func (r *AppReconciler) knownBuildSecretNames(app *appv1alpha1.App) []string {
	id := appIdentity(app)
	names := []string{build.JobName(app.Name, "registry-auth")}
	for _, name := range []string{
		app.Spec.CloneSecret,
		runtimeEnvSecret(app),
		nativeEnvSecretName(app.Name),
		nativeFilesSecretName(app.Name),
		buildManagedOIDCSecretName(app.Name),
		app.Spec.ExternalRegistryPullSecret,
		id.PullSecretName(),
	} {
		if name != "" {
			names = append(names, name)
		}
	}
	names = append(names, app.Spec.EnvFromSecrets...)
	names = append(names, app.Spec.FilesFromSecrets...)
	if app.Spec.EnvFromSecret != "" {
		names = append(names, app.Spec.EnvFromSecret)
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// recordTLSSecretHistory remembers every cert-manager TLS Secret ever selected
// for this App. cert-manager does not garbage-collect the Secret when the Certificate
// or Ingress is removed, so they would otherwise persist indefinitely. The
// Ingress is already cascaded via ownerRef; this cleans up the Secret it left.
// The retained set is capped at maxTLSSecretHistoryEntries (round 18): only
// historical (no longer in the spec) names are ever trimmed, smallest first —
// a live host's name is never dropped, so a capped App does not flap a
// re-record patch every reconcile. The prior annotation is stored sorted and
// every fresh append is live by construction, so the historical remainder stays
// sorted. Which historical names survive does not affect cleanup
// (deleteTLSSecrets prefix-sweeps "<app>-tls*" Secrets at App deletion).
func (r *AppReconciler) recordTLSSecretHistory(ctx context.Context, app *appv1alpha1.App) error {
	names := tlsSecretHistory(app)
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		seen[name] = struct{}{}
	}
	live := make(map[string]struct{})
	changed := false
	for idx, host := range app.Spec.EffectiveHosts(app.Name, r.BaseDomain) {
		name := appv1alpha1.TLSSecretName(app.Name, idx == 0, host)
		live[name] = struct{}{}
		if _, ok := seen[name]; !ok {
			names = append(names, name)
			seen[name] = struct{}{}
			changed = true
		}
	}
	if len(names) > maxTLSSecretHistoryEntries {
		kept := make([]string, 0, maxTLSSecretHistoryEntries)
		var historical []string
		for _, name := range names {
			if _, ok := live[name]; ok {
				kept = append(kept, name)
			} else {
				historical = append(historical, name)
			}
		}
		room := max(maxTLSSecretHistoryEntries-len(kept), 0)
		if room < len(historical) {
			historical = historical[len(historical)-room:]
		}
		names = append(kept, historical...)
		changed = true
	}
	if !changed {
		return nil
	}
	sort.Strings(names)
	raw, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotTLSSecretHistory, string(raw))
	})
}

func tlsSecretHistory(app *appv1alpha1.App) []string {
	var names []string
	if raw := app.Annotations[annotTLSSecretHistory]; raw != "" {
		_ = json.Unmarshal([]byte(raw), &names)
	}
	return names
}

// tlsSecretNameSet is every cert-manager TLS Secret name this App may own: the
// recorded history plus the names derived from the current effective hosts.
func (r *AppReconciler) tlsSecretNameSet(app *appv1alpha1.App) map[string]struct{} {
	names := make(map[string]struct{})
	for _, name := range tlsSecretHistory(app) {
		names[name] = struct{}{}
	}
	for idx, host := range app.Spec.EffectiveHosts(app.Name, r.BaseDomain) {
		names[appv1alpha1.TLSSecretName(app.Name, idx == 0, host)] = struct{}{}
	}
	return names
}

// quiesceTLSProducers removes every Ingress the App owns, then their
// Certificates, before TLS Secret cleanup. Kubernetes does not garbage-collect
// App-owned children while the App's finalizer is still present, so relying on
// owner references here creates a cycle: the finalizer waits for the Secret,
// while the live Certificate keeps recreating it, and cert-manager makes a
// deleted Certificate again for as long as an Ingress asks for it. Each stage is
// observed absent on a later pass before the next one starts.
func (r *AppReconciler) quiesceTLSProducers(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	ingressesDone := true
	for _, name := range append([]string{app.Name}, appv1alpha1.ChildIngressNames(app.Name)...) {
		done, err := r.deleteAppChild(ctx, app, &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}})
		if err != nil {
			return false, fmt.Errorf("delete TLS Ingress %s: %w", name, err)
		}
		ingressesDone = ingressesDone && done
	}
	if !ingressesDone {
		return false, nil
	}
	if r.ClusterIssuer == "" {
		return true, nil
	}

	var errs []error
	pending := false
	for name := range r.tlsSecretNameSet(app) {
		certificate := &unstructured.Unstructured{}
		certificate.SetGroupVersionKind(certManagerCertificateGVK)
		certificate.SetName(name)
		certificate.SetNamespace(app.Namespace)
		done, deleteErr := deleteAndWait(ctx, r.Client, certificate)
		pending = pending || !done
		if deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete TLS Certificate %s: %w", name, deleteErr))
		}
	}
	return !pending, errors.Join(errs...)
}

// otherAppsTLSSecretNames is every cert-manager TLS Secret name the other Apps
// of app's namespace may own (tlsSecretNameSet).
func (r *AppReconciler) otherAppsTLSSecretNames(ctx context.Context, app *appv1alpha1.App) (map[string]struct{}, error) {
	var apps appv1alpha1.AppList
	if err := r.List(ctx, &apps, client.InNamespace(app.Namespace)); err != nil {
		return nil, fmt.Errorf("list Apps for their TLS Secret names: %w", err)
	}
	names := map[string]struct{}{}
	for i := range apps.Items {
		if apps.Items[i].Name != app.Name {
			maps.Copy(names, r.tlsSecretNameSet(&apps.Items[i]))
		}
	}
	return names, nil
}

func (r *AppReconciler) deleteTLSSecrets(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	secretClient := r.buildPlaneClient()
	// Namespace deletion is the stronger garbage-collection boundary. Its
	// controller may remove the per-tenant RoleBinding before reconciling the App
	// finalizer, at which point listing Secrets is permanently Forbidden even
	// though every namespace-local Certificate and Secret is already guaranteed
	// to disappear. External/build cleanup still runs before this function.
	terminating, err := namespaceDeletionOwnsLocalCleanup(ctx, secretClient, app.Namespace)
	if err != nil {
		return false, err
	}
	if terminating {
		return true, nil
	}
	names := r.tlsSecretNameSet(app)
	others, err := r.otherAppsTLSSecretNames(ctx, app)
	if err != nil {
		return false, err
	}
	// Migration safety for Apps whose custom host was removed before m61 wrote
	// the history annotation. The prefix is not this App's alone: App "web-tls-shop"
	// owns "web-tls-shop-tls", so a name another App may own is left to it.
	var secrets metav1.PartialObjectMetadataList // names alone; the namespace's records can be large
	secrets.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("SecretList"))
	if err := secretClient.List(ctx, &secrets, client.InNamespace(app.Namespace)); err != nil {
		return false, fmt.Errorf("list TLS Secrets: %w", err)
	}
	for idx := range secrets.Items {
		name := secrets.Items[idx].Name
		if _, taken := others[name]; taken {
			continue
		}
		if name == app.Name+"-tls" || strings.HasPrefix(name, app.Name+"-tls-") {
			names[name] = struct{}{}
		}
	}
	var errs []error
	pending := false
	for name := range names {
		sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}}
		done, err := deleteAndWait(ctx, secretClient, sec)
		pending = pending || !done
		if err != nil {
			errs = append(errs, fmt.Errorf("delete TLS Secret %s: %w", name, err))
		}
	}
	return !pending, errors.Join(errs...)
}

// namespaceDeletionOwnsLocalCleanup reports whether namespace garbage
// collection is already authoritative for namespace-local objects. The tenant
// RoleBinding may disappear before an App finalizer runs, so attempting local
// cleanup after this point can otherwise retry Forbidden forever.
func namespaceDeletionOwnsLocalCleanup(ctx context.Context, cl client.Client, namespaceName string) (bool, error) {
	var namespace corev1.Namespace
	if err := cl.Get(ctx, client.ObjectKey{Name: namespaceName}, &namespace); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("get App namespace before local cleanup: %w", err)
	}
	return !namespace.DeletionTimestamp.IsZero(), nil
}

// deleteRegistryRepo removes all manifests for the app's image repository from
// the in-cluster OCI registry via the OCI Distribution Spec v2 HTTP API. Any
// error retains the finalizer; after manifest deletion a later list must prove
// the repository empty. Zot's periodic GC reclaims the unreferenced blobs.
func (r *AppReconciler) deleteRegistryRepo(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	id := appIdentity(app)
	// The build cache goes with the image (docs/ADR060 D3). It is a separate
	// repository holding by far the larger artifact — a mode=max cache measured
	// several times the image it caches — and this teardown also revokes its ACL
	// entry, so anything left behind would be unreachable as well as unowned.
	// Unconditional rather than gated on BEX_BUILD_CACHE: an App built while the
	// cache was enabled and deleted after it was turned off must still be
	// reclaimed, and a repository that never existed answers 404, which
	// deleteRegistryRepoNamed already treats as done.
	//
	// The cache's name before w5/m135 (PriorCacheRepo) is left alone: this
	// App's credential pass gave its claim on it back, and an App named
	// <name>-cache may own it as its image repository.
	repos := []string{id.Repo(), id.CacheRepo()}
	for _, repo := range repos {
		done, err := r.deleteRegistryRepoNamed(ctx, app, repo)
		if repo == id.CacheRepo() && errors.Is(err, errRegistryDenied) {
			// Zot honors a new grant only once it reloads the projected config,
			// and the cache phases push with this same credential: a cache grant
			// it has not honored let nothing be written.
			continue
		}
		if err != nil || !done {
			return done, err
		}
	}
	return true, nil
}

// errRegistryDenied is the registry refusing this App's credential a
// repository. Zot answers 403 for a repository the user holds no grant on,
// whether or not it exists.
var errRegistryDenied = errors.New("registry denied the App's credential")

func (r *AppReconciler) deleteRegistryRepoNamed(ctx context.Context, app *appv1alpha1.App, repo string) (bool, error) {
	requestCtx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	ctx = requestCtx
	if repo == "" {
		repo = app.Name
	}

	authHdr, ready, err := r.registryAuthHeader(ctx, app)
	if err != nil {
		return false, fmt.Errorf("registry auth: %w", err)
	}
	if !ready {
		return false, nil
	}

	// Resolved after the credential is known: a teardown that carries an
	// Authorization header must not fall back to plaintext for an off-cluster
	// registry (w8/013).
	base := registry.NormalizeBase(r.Registry)
	if authHdr != "" {
		if base, err = registry.CredentialedBase(r.Registry); err != nil {
			return false, err
		}
	}

	do := func(method, url string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept",
			"application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json")
		if authHdr != "" {
			req.Header.Set("Authorization", authHdr)
		}
		httpClient := r.HTTPClient
		if httpClient == nil {
			httpClient = boundedhttp.Shared
		}
		return httpClient.Do(req)
	}

	resp, err := do(http.MethodGet, fmt.Sprintf("%s/v2/%s/tags/list", base, repo))
	if err != nil {
		return false, fmt.Errorf("list tags: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return true, nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return false, fmt.Errorf("list tags of %s: status %d: %w", repo, resp.StatusCode, errRegistryDenied)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := boundedhttp.ReadAll(resp.Body)
		return false, fmt.Errorf("list tags: status %d: %s", resp.StatusCode, body)
	}
	var tagList struct {
		Tags []string `json:"tags"`
	}
	if err := boundedhttp.DecodeJSON(resp.Body, &tagList); err != nil {
		return false, fmt.Errorf("decode tags: %w", err)
	}
	if len(tagList.Tags) == 0 {
		return true, nil
	}

	seen := map[string]bool{}
	for _, tag := range tagList.Tags {
		r2, err := do(http.MethodHead, fmt.Sprintf("%s/v2/%s/manifests/%s", base, repo, tag))
		if err != nil {
			return false, fmt.Errorf("head manifest %s: %w", tag, err)
		}
		_ = r2.Body.Close()
		if r2.StatusCode == http.StatusNotFound {
			continue
		}
		if r2.StatusCode != http.StatusOK {
			return false, fmt.Errorf("head manifest %s: status %d", tag, r2.StatusCode)
		}
		digest := r2.Header.Get("Docker-Content-Digest")
		if digest == "" {
			return false, fmt.Errorf("head manifest %s: missing Docker-Content-Digest", tag)
		}
		if seen[digest] {
			continue
		}
		seen[digest] = true
		r3, err := do(http.MethodDelete, fmt.Sprintf("%s/v2/%s/manifests/%s", base, repo, digest))
		if err != nil {
			return false, fmt.Errorf("delete manifest %s: %w", digest, err)
		}
		body, _ := boundedhttp.ReadAll(r3.Body)
		_ = r3.Body.Close()
		if r3.StatusCode != http.StatusAccepted && r3.StatusCode != http.StatusOK {
			return false, fmt.Errorf("delete manifest %s: status %d: %s", digest, r3.StatusCode, body)
		}
	}
	return false, nil
}

// registryAuthHeader returns the least-privilege credential used to delete the
// App's own repository and a ready flag. In per-App mode it repairs credentials
// revoked by older finalizer code, then waits for Zot to activate them before
// cleanup proceeds. Shared-secret mode is retained as a fallback; a configured
// but missing/malformed Secret is an explicit retryable error, never an
// anonymous request that degrades into an opaque 401.
func (r *AppReconciler) registryAuthHeader(ctx context.Context, app *appv1alpha1.App) (string, bool, error) {
	if r.PerAppRegistry != nil {
		if err := r.PerAppRegistry.EnsureCredsFor(ctx, appIdentity(app), app.Namespace); err != nil {
			return "", false, fmt.Errorf("restore per-app credential: %w", err)
		}
		active, err := r.PerAppRegistry.EnsureActiveFor(ctx, appIdentity(app), app.Namespace)
		if err != nil {
			return "", false, fmt.Errorf("activate per-app credential: %w", err)
		}
		if !active {
			return "", false, nil
		}
		var sec corev1.Secret
		if err := r.PerAppRegistry.Client.Get(ctx, client.ObjectKey{
			Namespace: app.Namespace, Name: appIdentity(app).PullSecretName(),
		}, &sec); err != nil {
			return "", false, fmt.Errorf("read per-app pull Secret: %w", err)
		}
		header, err := dockerConfigAuthHeader(sec.Data, r.Registry)
		if err != nil {
			return "", false, fmt.Errorf("per-app pull Secret: %w", err)
		}
		return header, true, nil
	}

	header, err := r.builderAuthHeader(ctx, app)
	return header, err == nil, err
}

// RegistryPushSecretKey locates RegistryPushSecret: beside Zot's own Secrets
// where each App has a credential of its own, so that nothing in the build
// namespace holds one that reaches every repository, and otherwise in
// appNamespace's build namespace, where the builds that share it mount it. The
// Name is empty when none is configured.
func (r *AppReconciler) RegistryPushSecretKey(appNamespace string) client.ObjectKey {
	if r.PerAppRegistry != nil {
		return client.ObjectKey{Namespace: r.PerAppRegistry.ZotNamespace, Name: r.RegistryPushSecret}
	}
	return client.ObjectKey{Namespace: r.buildNamespace(appNamespace), Name: r.RegistryPushSecret}
}

// builderAuthHeader is the platform builder's credential (RegistryPushSecret),
// or anonymous when none is configured. Unlike a per-App credential, it is
// never pending activation.
func (r *AppReconciler) builderAuthHeader(ctx context.Context, app *appv1alpha1.App) (string, error) {
	key := r.RegistryPushSecretKey(app.Namespace)
	if key.Name == "" {
		return "", nil
	}
	var sec corev1.Secret
	if err := r.buildPlaneClient().Get(ctx, key, &sec); err != nil {
		return "", fmt.Errorf("read configured push Secret %s: %w", key, err)
	}
	header, err := dockerConfigAuthHeader(sec.Data, r.Registry)
	if err != nil {
		return "", fmt.Errorf("push Secret %s: %w", key, err)
	}
	return header, nil
}

func dockerConfigAuthHeader(secretData map[string][]byte, registryHost string) (string, error) {
	auths, err := dockerConfigAuths(secretData)
	if err != nil {
		return "", err
	}
	return dockerConfigEntryHeader(auths, registryHost)
}

type dockerConfigAuth struct {
	Auth     string `json:"auth"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// dockerConfigAuths parses a docker config Secret's auths map.
func dockerConfigAuths(secretData map[string][]byte) (map[string]dockerConfigAuth, error) {
	data := secretData[corev1.DockerConfigJsonKey]
	if len(data) == 0 {
		data = secretData["config.json"]
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("has neither %s nor config.json", corev1.DockerConfigJsonKey)
	}
	var cfg struct {
		Auths map[string]dockerConfigAuth `json:"auths"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse docker config: %w", err)
	}
	return cfg.Auths, nil
}

func dockerConfigEntryHeader(auths map[string]dockerConfigAuth, registryHost string) (string, error) {
	entry, ok := auths[registryHost]
	if !ok {
		return "", fmt.Errorf("docker config has no auth entry for %s", registryHost)
	}
	auth := strings.TrimSpace(entry.Auth)
	if auth == "" && (entry.Username != "" || entry.Password != "") {
		auth = base64.StdEncoding.EncodeToString([]byte(entry.Username + ":" + entry.Password))
	}
	if auth == "" {
		return "", fmt.Errorf("docker config auth entry for %s is empty", registryHost)
	}
	return "Basic " + auth, nil
}

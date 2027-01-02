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

// Package publish is the static-site publish plane: take the OCI image a
// static_site build produced (build plane, in-cluster BuildKit) and copy its
// PublishPath directory to the object-store origin, keyed by
// <bucket>/<appID>/<revision>/. It is the "different output sink" a static_site
// uses instead of running the image as a Deployment (w1/m21): the shared
// static-server then serves that prefix. Like the build plane it dispatches an
// in-cluster Job and observes it (nobody waits for the image pass that may
// follow, images.go) — no docker daemon, no host tools, no S3 client in
// the manager (the Job's store step holds the credentials via the S3 Secret,
// exactly the etcd/OpenBao/CNPG backup pattern, docs/ADR029-static-sites.md).
package publish

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DefaultAWSCLIImage is the S3 uploader image. Pinned < 2.23 because newer AWS
// CLIs send CRC64 checksums that S3-compatibles (Wasabi/Hetzner) reject — the
// same pin the etcd/OpenBao backup CronJobs use (docs/ADR011-etcd-backup-restore.md).
const DefaultAWSCLIImage = "ghcr.io/bex-co/bex-cnb-run:amazon-aws-cli-2.22.35-6977c83ae3dc@sha256:6977c83ae3dc99f28fcf8276b9ea5eec33833cd5be40574b34112e98113ec7a2"

// DefaultGitImage is the clone image the direct (no-Dockerfile) publish path
// uses (w9/010) — pinned like every other platform-plane image.
const DefaultGitImage = "ghcr.io/bex-co/bex-cnb-run:alpine-git-v2.52.0-4a0e72d49596@sha256:4a0e72d49596a1f5d3701aeedafdadc5c0da4062be4657c7bdc4017387f591cc"

// publishTimeout bounds a single publish Job's wall-clock; the Job's own
// activeDeadlineSeconds matches so a stuck upload is reaped, not left lingering.
const publishTimeout = 10 * time.Minute

// ObserveInterval is how often the App reconciler re-reads an in-flight
// publish Job: Ensure never blocks (round-13 #6 — two slow publishes must not
// occupy every App reconciler worker for the Job's whole lifetime), so the
// controller returns RequeueAfter this and re-observes, exactly the build
// plane's ADR060 §D1 shape.
const ObserveInterval = 3 * time.Second

// CloneStartInterval is ObserveInterval until a direct publish's clone is seen
// started: the deploy log shows `==> Cloning from` once the clone's start is
// recorded, and Render's arrives as the clone starts (w3-routine/259).
const CloneStartInterval = time.Second

// Component is the execution component label every publish Job carries. A
// publish Job that exists for an App is evidence it may have uploaded content
// (the operator's deletion purge decision reads it).
const Component = "publish"

// outVolume is the emptyDir the staging step copies the site into and the
// upload stores it from.
const outVolume = "out"
const outMount = "/out"

// extractStep names the step that stages the site from the built image.
const extractStep = "extract"

// The staging step beside the steps it stages for (w37/m1147,
// docs/ADR029-static-sites.md § The staging step beside the upload): with
// o.HelperImage and an o.Carrier image, extract is the publish pod's first
// container, not an init container before them, since the kubelet starts the
// next step only once it has noticed the one before it end, about a second
// later on production. variants and upload each make a FIFO in stagedVolume
// and wait on it (stagesignal), and extract writes to every one once the site
// is staged. The volume holds only those FIFOs, never the site.
const (
	stagedVolume        = "staged"
	stagedMount         = "/staged"
	stagedForVariants   = stagedMount + "/variants"
	stagedForUpload     = stagedMount + "/upload"
	stagedEmptyDirLimit = "1Mi"
)

// The variants step (w6/m744, docs/ADR029-static-sites.md § Files above the
// in-memory bound): after the site is staged, bex's own image writes a br and
// a gzip variant of each compressible file larger than the static server's
// encode bound (staticserver.Precompressed) into its own emptyDir, and the
// upload stores them beside the revision (identity.StaticVariantPrefix), so the
// shared server never encodes such a file. The step never fails the publish:
// past its byte or time budget, a file has no variant and is served identity.
const (
	variantsStep   = "variants"
	variantsVolume = "variants"
	variantsMount  = "/variants"
	// variantsTree holds the finished variants, laid out as
	// staticmanifest.VariantPath; variantsStaging holds the one being written;
	// variantsRunning is the file the step holds locked while it runs, which
	// the upload beside it waits on.
	variantsTree    = variantsMount + "/encoded"
	variantsStaging = variantsMount + "/partial"
	variantsRunning = variantsMount + "/running"
	// VariantsBinary is the step's entrypoint in bex's image (lego/Dockerfile).
	VariantsBinary = "/static-variants"
	// PublishBinary is the store step's entrypoint in bex's image
	// (cmd/static-publish, w37/m1138): it stores the site and its variants,
	// copies a retained publication in the store, or runs the image pass's
	// two steps there (ImagesJob).
	PublishBinary = "/static-publish"
	// variantsMaxBytes bounds the variants one publish writes, within
	// variantsEmptyDirLimit with room for filesystem overhead, and the upload
	// container's ephemeral-storage limit grows by that limit, so a site that
	// publishes today still fits beside its variants.
	variantsMaxBytes      = 512 << 20
	variantsEmptyDirLimit = "576Mi"
	// variantsTimeout bounds the step's encoding time; the Job's deadline
	// grows by it, so a publish that fits its deadline today still does.
	variantsTimeout = 2 * time.Minute
)

// Store is the operator's static-site object-store target: the S3-compatible
// bucket + endpoint (deployment-time config, BEX_STATIC_S3_ENDPOINT/BUCKET) and
// the name of a k8s Secret holding AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY
// (BEX_STATIC_PUBLISH_S3_SECRET). All three unset => static_site is unavailable,
// the way unset BEX_DB_BACKUP_* disables Postgres backups. The publish identity
// is write/delete scoped to the dedicated static bucket, or to the App's
// workspace in it (WorkspaceKey), and is deliberately distinct from the
// static-server's read-only identity and every backup/tfstate credential
// (docs/ADR029-static-sites.md).
type Store struct {
	// Bucket is the object-store bucket static content is published to (a bucket
	// dedicated to static sites, e.g. "bex-static").
	Bucket string
	// Endpoint is the S3-compatible endpoint URL, e.g.
	// "https://s3.eu-central-2.wasabisys.com".
	Endpoint string
	// Region is the S3 region (optional; some S3-compatibles need it). Read from
	// the Secret's AWS_DEFAULT_REGION when set there instead.
	Region string
	// Secret is a Secret (in the publish Job's namespace) with AWS_ACCESS_KEY_ID
	// and AWS_SECRET_ACCESS_KEY (optionally AWS_DEFAULT_REGION) keys.
	Secret string
	// WorkspaceKey says that Secret is the App's workspace's own key
	// (docs/ADR029-static-sites.md § Workspace publishing keys). It reaches the
	// workspace's own root alone, so everything published with it lies there,
	// and it may be seconds old, so the store step waits for the store to know
	// it (newKeyWait).
	WorkspaceKey bool
}

// WorkspaceSecretName is the build-namespace Secret holding one workspace's own
// publishing key, which reaches only identity.StaticPublishUser's prefix of the
// store.
func WorkspaceSecretName(workspace string) string { return "static-publish-" + workspace }

// OfWorkspace is s with workspace's own key.
func (s Store) OfWorkspace(workspace string) Store {
	s.Secret, s.WorkspaceKey = WorkspaceSecretName(workspace), true
	return s
}

// newKeyWait is how long a store step asks again when the store refuses a
// workspace's own key. A new one is honored within seconds.
const newKeyWait = "1m"

// Configured reports whether every field needed to publish is set. Unset => the
// static_site service type is unavailable (the reconciler fails such Apps with a
// clear message rather than half-reconciling).
func (s Store) Configured() bool {
	return s.Bucket != "" && s.Endpoint != "" && s.Secret != ""
}

// Options configures a single static-site publish. Exactly one source is set:
// Image (extract the built site from an OCI image — the build path), Repo
// (direct publish, w9/010 — clone the repo and publish RootDir/PublishPath
// as-is, the way Render handles a static site with no build step), or
// SourcePrefix (a rollback restoring a retained publication, w4/m197 — copy an
// earlier revision's published objects; PublishPath plays no part).
type Options struct {
	Image       string // OCI image the build produced (holds the built site)
	PublishPath string // dir within the image (or repo) to serve (App.spec.publishPath); unused by a retained copy
	// SourcePrefix is a retained revision prefix of this same App
	// ("[<workspace>/]<app>/rev-N/") to copy into Revision's prefix.
	SourcePrefix string
	// Direct-publish source (Repo mode):
	Repo    string // git URL to clone
	Ref     string // branch or commit; empty = the remote's default branch (HEAD)
	RootDir string // subdirectory of Repo the site lives under (App.spec.rootDir)
	// CloneSecret names a Secret (in Namespace, key "token") whose value
	// authenticates a private Repo clone — the same contract as
	// build.Options.CloneSecret; empty = public clone.
	CloneSecret string
	// GitImage overrides the clone image (tests / air-gapped).
	GitImage  string
	AppID     string        // the service name — used with Workspace for the object-key prefix (docs/ADR074)
	AppUID    string        // immutable App UID; prevents same-name recreation from reusing stale artifacts
	Revision  string        // e.g. "rev-7" — the last key segment (immutable per revision)
	Store     Store         // object-store target (bucket/endpoint/secret)
	Namespace string        // namespace the publish Job runs in
	Client    client.Client // cluster client used to create + watch the Job
	// Workspace/AppNamespace carry the tenant identity into the shared execution
	// namespace for logs, network policy, and admission selection.
	Workspace    string
	AppNamespace string
	// VerifyImage selects image-extract Pods for fail-closed signature admission.
	// It is set only when tenant signing is enabled; direct-clone publish does not
	// execute a tenant image and leaves it false.
	VerifyImage bool
	// Carrier says that Image is a static carrier (build.BuiltStaticCarrier),
	// whose shell and cp are bex's own: only its extract runs beside the
	// upload (stageBeside). Any other image runs its extract before it.
	Carrier bool
	// AWSCLIImage overrides the uploader image used without HelperImage
	// (tests / air-gapped).
	AWSCLIImage string
	// HelperImage is bex's own image. Its VariantsBinary writes the br and
	// gzip variants of the site's large compressible files (w6/m744), and its
	// PublishBinary stores the site and the variants, or copies a retained
	// publication in the store (w37/m1138). Empty keeps the aws-cli uploader
	// and skips the variants: such a file is then served identity.
	HelperImage string
	// OwnRoot says that Revision lies under the workspace's own root of the
	// store (identity.Identity.OwnStatic), with whatever key: an image pass's
	// does where workspaces have given their keys up since. One published with
	// Store.WorkspaceKey always does.
	OwnRoot bool
	// PullSecret names an imagePullSecret (in Namespace) that authenticates the
	// extract initContainer's pull of o.Image from an auth-enabled registry
	// (w7/m8). The publish Job runs in the build namespace, so this Secret must
	// exist there. Empty => unauthenticated pull (dev default).
	PullSecret string
}

// Prefix is the object-key prefix a publish writes under. Unlabeled Apps keep
// "<appID>/<revision>/"; labeled Apps use "<workspace>/<appID>/<revision>/"
// (docs/ADR074), or "st-<workspace>/<appID>/<revision>/" under the workspace's
// own root. The static-server reads the same prefix from App status.
func (o Options) Prefix() string {
	id := identity.ForApp(o.AppID, o.Workspace)
	if o.OwnRoot || o.Store.WorkspaceKey {
		id = id.OwnStatic()
	}
	return id.StaticPrefix(o.Revision)
}

// uri is the s3:// URI of prefix in the store's bucket.
func (s Store) uri(prefix string) string {
	return "s3://" + s.Bucket + "/" + prefix
}

// env names the store's region to a step, where the Secret does not.
func (s Store) env() []corev1.EnvVar {
	if s.Region == "" {
		return []corev1.EnvVar{}
	}
	return []corev1.EnvVar{{Name: "AWS_DEFAULT_REGION", Value: s.Region}}
}

// envFrom injects the store credential Secret.
func (s Store) envFrom() []corev1.EnvFromSource {
	return []corev1.EnvFromSource{{
		SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: s.Secret}},
	}}
}

// labels are those of a Job, or its pod, that component runs for o's App.
func (o Options) labels(component string, verifyImage bool) map[string]string {
	appNamespace := ""
	if o.AppNamespace != o.Namespace {
		appNamespace = o.AppNamespace
	}
	return execution.PodLabels(o.AppID, o.AppUID, component, o.Workspace, appNamespace, verifyImage)
}

// prefixFlag names the revision's prefix to each of bex's binaries.
const prefixFlag = "-prefix"

// storeStep is the command of PublishBinary's mode over o's revision in the
// store.
func (o Options) storeStep(mode string, args ...string) []string {
	step := []string{PublishBinary, mode, "-endpoint", o.Store.Endpoint, "-bucket", o.Store.Bucket, prefixFlag, o.Prefix()}
	if o.Store.WorkspaceKey {
		step = append(step, "-new-key-wait", newKeyWait)
	}
	return append(step, args...)
}

// StoresUnder is the prefix of the revision that job, a publish's or an image
// pass's, stores under, "" for a Job that names none.
func StoresUnder(job *batchv1.Job) string {
	for _, c := range job.Spec.Template.Spec.Containers {
		if i := slices.Index(c.Command, prefixFlag); i >= 0 && i+1 < len(c.Command) {
			return c.Command[i+1]
		}
		if c.Name == uploadStep && len(c.Args) > 3 { // aws-cli's sync (destURI)
			_, prefix, _ := strings.Cut(strings.TrimPrefix(c.Args[3], "s3://"), "/")
			return prefix
		}
	}
	return ""
}

// destURI is the s3:// sync target for this publish.
func (o Options) destURI() string {
	return o.Store.uri(o.Prefix())
}

// srcDir is the checkout-relative directory a direct publish copies:
// RootDir/PublishPath, cleaned. "." when both are empty/".".
func (o Options) srcDir() string {
	return path.Join(o.RootDir, o.PublishPath)
}

// PublishesRoot reports whether a static site's publish path is its service
// root directory itself; an unset path says nothing. Installed dependencies
// would be published with such a site, so neither the native static build
// nor a direct publish's hand-over installs them (w8/m86, w6/m786).
func PublishesRoot(publishPath string) bool {
	publishPath = strings.TrimSpace(publishPath)
	return publishPath != "" && path.Clean("/"+publishPath) == "/"
}

// imagePullSecrets returns the imagePullSecrets the publish pod carries so its
// extract initContainer authenticates the pull of o.Image from an auth-enabled
// registry (w7/m8). o.Image is always the in-cluster build output, so there is
// no registry-hosted check (unlike app_controller's imagePullSecrets) — it is
// attached whenever a pull Secret is configured, nil (omitted) otherwise.
func imagePullSecrets(pullSecret string) []corev1.LocalObjectReference {
	if pullSecret == "" {
		return nil
	}
	return []corev1.LocalObjectReference{{Name: pullSecret}}
}

// Phase is one publish Job's observed state — the build plane's Observation
// shape (ADR060 §D1) applied to the publish plane.
type Phase string

const (
	// PhasePublishing: the Job exists and has not reached a terminal condition;
	// the reconciler requeues after ObserveInterval instead of blocking. For a
	// direct publish it means the clone step has finished and the upload runs.
	PhasePublishing Phase = "publishing"
	// PhaseWaiting: a direct publish's Job is dispatched but none of its pods
	// is on a node yet. Message is the queued reason, in the deploy-reason
	// vocabulary the build plane's capacity wait uses.
	PhaseWaiting Phase = "waiting"
	// PhaseCloning: a direct publish's pod is on a node and its clone step has
	// not finished. Render counts the clone as the site's build (its build log
	// opens with "==> Cloning from"), so the reconciler reports a build in
	// progress, not a rollout (w32/028).
	PhaseCloning Phase = "cloning"
	// PhaseSucceeded: the Job completed — the revision is live at the origin.
	PhaseSucceeded Phase = "succeeded"
	// PhaseFailed: the Job failed (or its deadline reaped it). Message carries
	// the surfaced reason.
	PhaseFailed Phase = "failed"
	// PhaseHandedOver: a direct publish's clone found a dependency manifest
	// in the site's root directory and uploaded nothing (w6/m786). Render
	// installs such a site's dependencies before it publishes, so the
	// reconciler builds the release natively instead, with no build command.
	// StartedAt is when the clone step started, the start of that build.
	PhaseHandedOver Phase = "handed-over"
)

// Observation is Ensure's non-blocking result: what the publish Job currently
// looks like, never a wait.
type Observation struct {
	Phase   Phase
	Message string
	// UserError marks a failed publish whose cause is the tenant's own source
	// (a publish directory that does not exist, w4/493; a branch, commit or
	// repository the clone cannot fetch, w32/028), as opposed to a platform
	// fault (upload, store). The reconciler closes the deploy build_failed for
	// it, as Render fails the build for either.
	UserError bool
	// StartedAt/FinishedAt are a failed direct publish's clone window (see
	// cloneWindow), the build bex-api reports when it never saw the clone
	// running (w32/034). Zero when no pod recorded a finished clone step. A
	// hand-over (PhaseHandedOver) carries its clone's start alone. For an
	// in-flight or succeeded direct publish (PhaseCloning, PhasePublishing,
	// PhaseSucceeded), StartedAt is when the clone step started (w6/225).
	StartedAt  time.Time
	FinishedAt time.Time
	// CheckedOutAt is when a direct publish's clone step checked out the
	// commit (w6/225): FinishedAt of a clone init container that exited 0 or
	// missingDirectoryExit (reached a post-checkout directory check). Zero
	// while still cloning or when the fetch/checkout itself failed.
	CheckedOutAt time.Time
	// CheckoutOutput is what git printed as a direct publish's clone checked
	// the commit out (w41/034): its `Updating files` and `Filtering content`
	// meters, each one line of git's updates, which a build's log shows
	// between Render's clone lines. Read off a clone step that exited 0
	// (checkoutSaid); "" for every other clone, and for a checkout quick
	// enough that git drew no meter.
	CheckoutOutput string
	// Created reports that this call created the publish Job.
	Created bool
	// Unpublished is what a succeeded publish left out because the store
	// cannot name it (w8-routine/m988), as its upload reported it
	// (unpublishedFiles), with no generation; nil for none, and for a
	// restore, which copies what the store holds.
	Unpublished *appv1alpha1.UnpublishedFilesStatus
	// ImagesLeft is how many images of a succeeded publish have yet to get
	// their smaller forms, from an ImagesJob (imagesLeft).
	ImagesLeft int
}

// NextLook is how long the reconciler waits before it observes an in-flight
// publish again: CloneStartInterval for a direct publish just dispatched, or
// placed on a node with its clone not yet seen started, else ObserveInterval.
// A wait for a node keeps ObserveInterval, since it can last minutes.
func (o Observation) NextLook(direct bool) time.Duration {
	if direct && o.StartedAt.IsZero() && (o.Created || o.Phase == PhaseCloning) {
		return CloneStartInterval
	}
	return ObserveInterval
}

// Ensure dispatches the publish Job if absent and returns its CURRENT state
// without blocking (round-13 #6): the pre-round-13 helper polled inside the
// reconcile call for up to publishTimeout, so two slow tenant publishes
// occupied both production App workers and stalled unrelated reconciles. The
// Job's own activeDeadlineSeconds enforces the wall-clock bound the blocking
// loop used to own. Re-invocation for the same revision is idempotent: the Job
// is named per revision, so a retry reuses it after exact UID validation.
func Ensure(ctx context.Context, o Options) (Observation, error) {
	if err := validate(o); err != nil {
		if escapes, ok := errors.AsType[*escapeError](err); ok {
			return Observation{Phase: PhaseFailed, Message: escapes.userMessage(), UserError: true}, nil
		}
		return Observation{}, &InvalidError{err}
	}

	owned := execution.ArtifactIdentity{Name: o.AppID, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	want := PublishJob(o)
	cur, created, err := execution.EnsureOwnedJob(ctx, o.Client, want, owned, "publish")
	if err != nil {
		return Observation{}, err
	}
	if under := StoresUnder(cur); stageStep(cur) != stageStep(want) || under != "" && under != o.Prefix() {
		// The revision's name holds a Job that stages another way: the clone
		// of a release handed over to the native build (w6/m786), whose
		// publish now extracts the built image. Or it holds one that stores
		// under another root, from before workspaces got keys of their own or
		// after they gave them up. Remove it, and the next pass creates this
		// publish's own Job.
		if err := o.Client.Delete(ctx, cur, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return Observation{}, fmt.Errorf("publish: delete job %s staged by %s under %s: %w", cur.Name, stageStep(cur), under, err)
		}
		return Observation{Phase: PhasePublishing}, nil
	}
	// Best effort: a listing error or a pod already swept leaves the Job's
	// own conditions to decide, the Job-level reason and no clone window.
	pods, podsErr := jobPods(ctx, o.Client, cur)
	if podsErr != nil {
		pods = nil
	}
	stored := slices.IndexFunc(pods, func(pod corev1.Pod) bool { return metav1.IsControlledBy(&pod, cur) && Stored(&pod) })
	switch {
	case execution.JobHasCondition(cur, batchv1.JobComplete) || stored >= 0:
		// A pod of this Job that finished every step has stored the
		// revision, whatever the Job reads after it: the Job turns Complete
		// only once the kubelet has torn that pod down, 2–3 s later on
		// production (w37/045), and a deadline that reaps the teardown
		// changes nothing in the store.
		obs := Observation{Phase: PhaseSucceeded}
		if o.Repo != "" {
			obs.StartedAt, obs.CheckedOutAt, obs.CheckoutOutput = cloneRunTimes(pods)
		}
		if stored >= 0 {
			obs.Unpublished = unpublishedFiles(&pods[stored])
			obs.ImagesLeft = imagesLeft(&pods[stored])
		}
		return obs, nil
	case execution.JobHasCondition(cur, batchv1.JobFailed):
		// The Job's reason says a hand-over even once its pod is gone
		// (policyHandOver).
		if started, ok := handedOver(pods); o.Repo != "" && (ok || policyHandOver(cur, pods)) {
			return Observation{Phase: PhaseHandedOver, StartedAt: started}, nil
		}
		msg, userErr := failureMessage(cur, pods)
		obs := Observation{Phase: PhaseFailed, Message: msg, UserError: userErr}
		if o.Repo != "" {
			obs.StartedAt, obs.FinishedAt = cloneWindow(pods)
			started, checkedOut, said := cloneRunTimes(pods)
			if obs.StartedAt.IsZero() {
				obs.StartedAt = started
			}
			obs.CheckedOutAt, obs.CheckoutOutput = checkedOut, said
		}
		return obs, nil
	}
	if o.Repo != "" {
		obs := cloneProgress(pods, podsErr)
		obs.Created = created
		return obs, nil
	}
	return Observation{Phase: PhasePublishing, Created: created}, nil
}

// Stored reports whether pod, a publish Job's pod, has finished every step
// with exit 0: the revision is in the store. That, not the Job's Complete, is
// when Ensure reads the publish succeeded, so it is what the App reconciler
// wakes on (w37/045), as a build pod's push is (build.PushedImage).
func Stored(pod *corev1.Pod) bool {
	for _, c := range pod.Spec.Containers {
		if !slices.ContainsFunc(pod.Status.ContainerStatuses, func(cs corev1.ContainerStatus) bool {
			return cs.Name == c.Name && cs.State.Terminated != nil && cs.State.Terminated.ExitCode == 0
		}) {
			return false
		}
	}
	return len(pod.Spec.Containers) > 0
}

// unpublishedFiles is what the upload of pod, the pod that stored the
// revision, left out, from its termination message
// (identity.UnpublishedReport, w8-routine/m988). A Job whose pod was swept
// before a pass saw it loses the report, never the publish.
func unpublishedFiles(pod *corev1.Pod) *appv1alpha1.UnpublishedFilesStatus {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name != uploadStep || cs.State.Terminated == nil {
			continue
		}
		left, more := identity.ParseUnpublishedReport(cs.State.Terminated.Message)
		if len(left) == 0 && more == 0 {
			return nil
		}
		rec := &appv1alpha1.UnpublishedFilesStatus{Files: make([]appv1alpha1.UnpublishedFile, len(left)), More: int32(min(more, math.MaxInt32))}
		for i, f := range left {
			rec.Files[i] = appv1alpha1.UnpublishedFile(f)
		}
		return rec
	}
	return nil
}

// cloneProgress places an in-flight direct publish from its Job's pods and
// their listing's error: waiting for a node, cloning, or uploading once a
// pod's clone step has exited 0. Unlike the build plane's queue check, a spent
// attempt counts as placed, so a retry does not read as queued again. A failed
// listing reads as cloning: the deploy row refuses to move back from
// update_in_progress, while reading it as uploading could move a row still
// cloning past build_in_progress for good.
func cloneProgress(pods []corev1.Pod, err error) Observation {
	if err != nil {
		return Observation{Phase: PhaseCloning}
	}
	if len(pods) == 0 {
		return Observation{Phase: PhaseWaiting, Message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedCapacityPod)}
	}
	if started, ok := handedOver(pods); ok {
		return Observation{Phase: PhaseHandedOver, StartedAt: started}
	}
	placed := false
	for i := range pods {
		for _, cs := range pods[i].Status.InitContainerStatuses {
			if term := cs.State.Terminated; cs.Name == cloneStep && term != nil && term.ExitCode == 0 {
				return Observation{
					Phase:          PhasePublishing,
					StartedAt:      term.StartedAt.Time,
					CheckedOutAt:   term.FinishedAt.Time,
					CheckoutOutput: checkoutSaid(term),
				}
			}
		}
		placed = placed || pods[i].Spec.NodeName != ""
	}
	if placed {
		started, _, _ := cloneRunTimes(pods)
		return Observation{Phase: PhaseCloning, StartedAt: started}
	}
	return Observation{Phase: PhaseWaiting, Message: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonQueuedCapacityNoNode)}
}

// cloneRunTimes extracts when a direct publish's clone step started and
// checked out (w6/225), and what git printed as it checked out (w41/034),
// read off the pods' own container statuses. A clone container that got past
// its checkout (pastCheckout) provides both moments and git's output; an
// active or fetch-failed clone provides only its start.
func cloneRunTimes(pods []corev1.Pod) (started, checkedOut time.Time, said string) {
	for i := range pods {
		for _, cs := range pods[i].Status.InitContainerStatuses {
			if cs.Name != cloneStep {
				continue
			}
			if term := cs.State.Terminated; term != nil {
				if pastCheckout(term) {
					return term.StartedAt.Time, term.FinishedAt.Time, checkoutSaid(term)
				}
				if !term.StartedAt.IsZero() && (started.IsZero() || term.StartedAt.Time.Before(started)) {
					started = term.StartedAt.Time
				}
			}
			if run := cs.State.Running; run != nil && !run.StartedAt.IsZero() {
				if started.IsZero() || run.StartedAt.Time.Before(started) {
					started = run.StartedAt.Time
				}
			}
		}
	}
	return started, time.Time{}, ""
}

// checkoutOutputBytes bounds the clone step's termination message when it
// holds git's checkout output (w41/034): the end of that output alone, or a
// failure after the checkout with as much of that end as fits after it
// (checkedOutMark, w41/038). A long meter keeps its last updates and its `,
// done.`. It is within both the 4 KiB of the file the kubelet reads and a
// container's share of a pod's 12 KiB among four, so the kubelet cuts none
// of it.
const checkoutOutputBytes = 3072

// checkedOutMark is what the direct publish's clone writes after the failure
// of a step that ran once its checkout had succeeded, before git's output
// from that checkout (w41/038): a newline, then ASCII's record separator,
// which none of the clone's sentences holds. The failure comes first, so the
// first line the deploy log reads Render's root and publish directory lines
// from is the same with or without it.
const checkedOutMark = "\n\x1e"

// pastCheckout reports whether a direct publish's clone step got past its
// checkout: it exited 0, reached a post-checkout directory check
// (missingDirectoryExit), or failed after the checkout (checkedOutMark), on a
// submodule it could not fetch among others.
func pastCheckout(term *corev1.ContainerStateTerminated) bool {
	return term.ExitCode == 0 || term.ExitCode == missingDirectoryExit || strings.Contains(term.Message, checkedOutMark)
}

// checkoutSaid is what git printed as a direct publish's clone checked the
// commit out: the termination message of a clone step that exited 0
// (w41/034), or what follows checkedOutMark on one that failed after the
// checkout (w41/038); "" for any other, whose message is its failure alone. A
// message the clone cut to checkoutOutputBytes loses the partial update the
// cut left at its start, so each line opens with its meter's title. The App's
// status and the deploy row's text column hold neither NUL nor invalid UTF-8.
func checkoutSaid(term *corev1.ContainerStateTerminated) string {
	said, ok := term.Message, term.ExitCode == 0
	if !ok {
		_, said, ok = strings.Cut(term.Message, checkedOutMark)
	}
	if !ok {
		return ""
	}
	said = strings.ToValidUTF8(strings.ReplaceAll(said, "\x00", ""), "")
	if len(term.Message) >= checkoutOutputBytes {
		if i := strings.IndexAny(said, "\r\n"); i >= 0 {
			said = said[i+1:]
		}
	}
	return strings.TrimSpace(said)
}

// handedOver reports whether a pod's clone step exited with
// installHandoverExit, and when that step started.
func handedOver(pods []corev1.Pod) (time.Time, bool) {
	return cloneExited(pods, installHandoverExit)
}

// cloneExited reports whether a pod's clone step exited with code, and when
// that step started.
func cloneExited(pods []corev1.Pod, code int32) (time.Time, bool) {
	for i := range pods {
		for _, cs := range pods[i].Status.InitContainerStatuses {
			if term := cs.State.Terminated; cs.Name == cloneStep && term != nil && term.ExitCode == code {
				return term.StartedAt.Time, true
			}
		}
	}
	return time.Time{}, false
}

// policyHandOver reports whether a failed direct publish's pod failure
// policy failed it on the hand-over when no pod's clone step says so, its
// pods swept. The policy also fails the Job on a failure of the tenant's own
// source (w41/m12), so a pod's clone step that exited userSourceExit, or the
// condition's message naming that exit code (Kubernetes writes "… failed
// with exit code 66 matching FailJob rule at index 0"), is no hand-over.
func policyHandOver(job *batchv1.Job, pods []corev1.Pod) bool {
	if _, failed := cloneExited(pods, userSourceExit); failed || execution.JobFailedReason(job) != batchv1.JobReasonPodFailurePolicy {
		return false
	}
	return !strings.Contains(execution.JobFailureMessage(job, ""), "exit code "+strconv.Itoa(userSourceExit)+" ")
}

// stageStep names the step that stages a publish Job's site: clone, extract
// or fetch, which a restore's one step is.
func stageStep(job *batchv1.Job) string {
	if steps := job.Spec.Template.Spec.InitContainers; len(steps) > 0 {
		return steps[0].Name
	}
	if steps := job.Spec.Template.Spec.Containers; len(steps) > 0 && (steps[0].Name == restoreStep || steps[0].Name == extractStep) {
		return steps[0].Name
	}
	return ""
}

// jobNameLabel is the label the Job controller stamps on every pod it creates.
const jobNameLabel = "job-name"

// jobPods lists the pods job has created, across all of its attempts.
func jobPods(ctx context.Context, cl client.Client, job *batchv1.Job) ([]corev1.Pod, error) {
	var pods corev1.PodList
	err := cl.List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels{jobNameLabel: job.Name})
	return pods.Items, err
}

// maxFailureDetail bounds what a container's own error contributes to the App's
// status. A termination message can be 4 KiB; a status field is read by a human
// in a dashboard panel.
const maxFailureDetail = 512

// failureMessage explains a failed publish in the failing container's own words.
//
// The Job's own JobFailed condition only ever says "BackoffLimitExceeded: Job
// has reached the specified backoff limit" — true, and useless: the actual
// first-time-setup mistake on this surface is a Publish Directory that does not
// exist in the built image, where the extract step's `cp` already printed
// "can't stat '<path>/.': No such file or directory" and exited non-zero. That
// detail used to be discarded (w6/039's sibling, w6/038), leaving the user with
// nothing to fix. It is read back off the container's terminated state, which
// FallbackToLogsOnError populates from the log tail.
//
// The Job-level reason remains the fallback: a Job reaped by
// activeDeadlineSeconds has no failed container to quote.
func failureMessage(job *batchv1.Job, pods []corev1.Pod) (string, bool) {
	if detail, userErr := failedContainerDetail(pods); detail != "" {
		return detail, userErr
	}
	return execution.JobFailureMessage(job, "unknown publish failure"), false
}

// cloneWindow is when a direct publish's clone steps ran: from the earliest
// attempt's start to the latest one's finish, read off the pods' own container
// statuses, never the operator's observation clock (w32/034). Render counts
// the clone as the site's build, so this is the build window a deploy first
// observed already failed reports, as a build Job's own window is (w6/m123).
// Zero when no pod recorded a finished clone step.
func cloneWindow(pods []corev1.Pod) (start, finish time.Time) {
	for i := range pods {
		for _, cs := range pods[i].Status.InitContainerStatuses {
			term := cs.State.Terminated
			if cs.Name != cloneStep || term == nil || term.StartedAt.IsZero() || term.FinishedAt.IsZero() {
				continue
			}
			if start.IsZero() || term.StartedAt.Time.Before(start) {
				start = term.StartedAt.Time
			}
			if term.FinishedAt.After(finish) {
				finish = term.FinishedAt.Time
			}
		}
	}
	return start, finish
}

// userSourceExit is the exit code a publish step uses when the tenant's own
// source is the cause: a branch, commit, submodule or repository the clone
// cannot fetch (w32/028), or a root or publish directory that resolves
// outside the checkout. No tool the steps run exits with it (EX_NOINPUT), so
// it cannot be mistaken for a platform fault. A missing root or publish
// directory has its own code, missingDirectoryExit.
const userSourceExit = 66

// installHandoverExit is the exit code of a direct publish's clone that found
// a dependency manifest in the site's root directory (w6/m786): it stages and
// uploads nothing, and the reconciler builds the release natively, which
// installs the dependencies as Render does. Not a failure, and no tool the
// steps run exits with it either.
const installHandoverExit = 67

// missingDirectoryExit is the exit code of a publish step that found no root
// directory (w6/219) or no publish directory (w8/395): user source too, but
// worded as Render words it, so the deploy's log closes as Render's does.
// EX_DATAERR, which no tool the steps run exits with either.
const missingDirectoryExit = 65

// failUserSource is the clone script's fail() call for a user-source failure.
var failUserSource = "fail " + strconv.Itoa(userSourceExit)

// failedContainerDetail returns "<container>: <what it printed> (exit N)" for
// the first container of the Job's pods that terminated non-zero, or "" when
// nothing usable is recorded. A failure the tenant's source caused (exit
// userSourceExit) returns just what the step said, with no container name or
// exit code, and reports userErr; when it said more than one line, its output
// and then its sentence (a failed Git LFS download's, w41/032), it reads as
// the build's own failure with those lines as the publish step's output, cut
// to their end so the sentence survives. A step beside the staging step that
// exited stagesignal.NotStagedExit only waited for a site that never came: the
// staging step's own failure is read instead, and with none recorded (it
// never ran, its image unpulled) the staging step's fallback sentence. A root or publish directory that does not
// exist (exit missingDirectoryExit) reads as the build's own failure, with
// Render's lines as the publish step's output (w8/395, w6/219). A clone that
// failed after its checkout is read up to checkedOutMark, so git's output from
// the checkout stays out of the reason (w41/038). Best effort by
// construction: no pods (a listing error, or pods already swept) leaves the
// caller on the Job-level reason rather than failing the observation.
func failedContainerDetail(pods []corev1.Pod) (detail string, userErr bool) {
	waited := false
	for i := range pods {
		statuses := append(
			append([]corev1.ContainerStatus{}, pods[i].Status.InitContainerStatuses...),
			pods[i].Status.ContainerStatuses...,
		)
		for _, cs := range statuses {
			term := cs.State.Terminated
			if term == nil || term.ExitCode == 0 {
				continue
			}
			if term.ExitCode == stagesignal.NotStagedExit && (cs.Name == variantsStep || cs.Name == uploadStep) {
				waited = true
				continue
			}
			said := term.Message
			if cs.Name == cloneStep {
				// What follows the mark is git's output from the checkout,
				// the clone's line before its failure (checkoutSaid).
				said, _, _ = strings.Cut(said, checkedOutMark)
			}
			said = strings.TrimSpace(said)
			if said == "" {
				said = stepFailureFallback(cs.Name)
			}
			if term.ExitCode == userSourceExit && strings.Contains(said, "\n") {
				return appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, execution.FailureTail(said)), true
			}
			// The detail is copied onto the deploy row's failure_reason
			// text column, which Postgres refuses to hold NUL or invalid
			// UTF-8: make it storable before the cut (core.BoundText's
			// rule in bex-api), and cut on a rune boundary.
			said = strings.ToValidUTF8(strings.ReplaceAll(said, "\x00", ""), "")
			if len(said) > maxFailureDetail {
				cut := maxFailureDetail
				for cut > 0 && !utf8.RuneStart(said[cut]) {
					cut--
				}
				said = said[:cut] + "…"
			}
			switch term.ExitCode {
			case missingDirectoryExit:
				return appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, said), true
			case userSourceExit:
				return said, true
			}
			return fmt.Sprintf("%s: %s (exit %d)", cs.Name, said, term.ExitCode), false
		}
	}
	if waited {
		return extractStep + ": " + stepFailureFallback(extractStep), false
	}
	return "", false
}

// stepFailureFallback says which STEP of the publish broke when the container
// itself recorded nothing usable — a container OOM-killed or SIGKILLed writes
// no termination message, and Kubernetes' own `term.Reason` for the ordinary
// case is the bare word "Error".
//
// Quoting that word was the shape of the original complaint one level down: a
// user reading "clone: Error (exit 1)" learns nothing they did not already know
// from the deploy being marked failed. Naming the step at least tells them
// which half of the publish to look at, and for `upload` it says plainly that
// the failure is not on their side of the line.
func stepFailureFallback(container string) string {
	switch container {
	case cloneStep:
		return "the site's repository could not be staged for publishing"
	case extractStep:
		return "the built image's publish directory could not be staged for publishing"
	case restoreStep:
		return "the retained publication could not be staged for restoring"
	case variantsStep:
		return "the compressed copies of the site's large files could not be prepared; this is a platform fault, not a problem with your site"
	case uploadStep:
		return "the site was built but could not be uploaded to the static-site store; this is a platform fault, not a problem with your site"
	default:
		return "the publish step failed without recording a reason"
	}
}

// escapeError is a publish directory that leaves the repository checkout. The
// path is the tenant's own source, so Ensure reports it as a user error that
// fails the build in plain words (w21/050), as a directory that does not exist
// does (w4/493); Error keeps the internal wording for logs.
type escapeError struct {
	src, publishPath, rootDir string
}

func (e *escapeError) Error() string {
	return fmt.Sprintf("publish: rootDir/publishPath %q escapes the repository checkout", e.src)
}

// userMessage names the value the person typed, never the joined path or the
// internal field names. A publish directory is resolved from the Root Directory,
// which is the usual reason a `..` leaves the repository.
func (e *escapeError) userMessage() string {
	if e.rootDir == "" {
		return fmt.Sprintf("the publish directory %q is outside the repository", e.publishPath)
	}
	return fmt.Sprintf("the publish directory %q is outside the repository (it is resolved from the Root Directory %q)", e.publishPath, e.rootDir)
}

// InvalidError is Ensure refusing its input: no retry of the same release can
// succeed.
type InvalidError struct{ err error }

func (e *InvalidError) Error() string { return e.err.Error() }
func (e *InvalidError) Unwrap() error { return e.err }

// validate holds Ensure's input rules (formerly Publish's prologue).
func validate(o Options) error {
	if o.Client == nil {
		return fmt.Errorf("publish: nil client (in-cluster publish requires a cluster client)")
	}
	if o.AppUID == "" {
		return fmt.Errorf("publish: empty App UID")
	}
	sources := 0
	for _, set := range []bool{o.Image != "", o.Repo != "", o.SourcePrefix != ""} {
		if set {
			sources++
		}
	}
	if sources != 1 {
		return fmt.Errorf("publish: exactly one of Image (extract), Repo (direct publish) or SourcePrefix (retained copy) must be set")
	}
	if o.SourcePrefix != "" {
		// A retained copy reads only this App's own earlier revisions, never
		// another App's objects.
		if !appv1alpha1.ValidStaticPublicationPrefix(o.SourcePrefix) || !identity.ForApp(o.AppID, o.Workspace).OwnsStatic(o.SourcePrefix) {
			return fmt.Errorf("publish: retained publication %q is not one of this App's revisions", o.SourcePrefix)
		}
		if o.SourcePrefix == o.Prefix() {
			return fmt.Errorf("publish: retained publication %q is the revision being published", o.SourcePrefix)
		}
	} else if o.PublishPath == "" {
		return fmt.Errorf("publish: empty publishPath")
	}
	if o.Repo != "" {
		// The clone container cds to /work/<rootDir>/<publishPath>; refuse a
		// path that would escape the checkout.
		if src := o.srcDir(); src == ".." || strings.HasPrefix(src, "../") || path.IsAbs(src) {
			return &escapeError{src: src, publishPath: o.PublishPath, rootDir: o.RootDir}
		}
	}
	if !o.Store.Configured() {
		return fmt.Errorf("publish: object store not configured (set BEX_STATIC_S3_ENDPOINT/BUCKET/SECRET)")
	}
	return nil
}

// PublishJob constructs the extract+upload Job for o. It is a pure function (no
// cluster access) so the Job shape is unit-testable.
//
// Step "extract" runs the built image and copies PublishPath's contents into a
// shared emptyDir (PublishPath is passed via env, never interpolated into the
// shell string, so a hostile spec.publishPath can't inject): an init
// container, or with o.HelperImage and an o.Carrier image the pod's first
// container, beside the two steps that wait for its signal before they read
// the site (stageBeside, w37/m1147). With o.HelperImage set, container
// "variants" writes the large compressible files' variants into a second
// emptyDir while container
// "upload" runs bex's PublishBinary beside it, which stores the site under
// <appID>/<revision>/, removing any other key there (the revision prefix is exclusively this
// publish's, so that only prunes a re-publish of the same revision), then,
// once the variants step has ended, the variants beside it. Without it,
// "upload" runs aws-cli's sync of the site with
// --delete. A retained copy with o.HelperImage is one step, which copies the
// publication in the store (restorePod). The S3 credentials come from the
// Store.Secret via envFrom; the endpoint/bucket are explicit args from
// operator config.
func PublishJob(o Options) *batchv1.Job {
	awsImage := o.AWSCLIImage
	if awsImage == "" {
		awsImage = DefaultAWSCLIImage
	}

	deadline := int64(publishTimeout / time.Second)
	backoff := int32(1) // one attempt; a failed publish is a user/config error, not a flake
	ttl := int32(3600)  // reap the finished Job after an hour

	uploadEnv := o.Store.env()
	verifyImage := o.VerifyImage && o.Image != ""
	labels, podLabels := o.labels(Component, verifyImage), o.labels(Component, verifyImage)
	labels["app.bex.co/publish"], podLabels["app.bex.co/publish"] = o.AppID, o.AppID

	var podSpec corev1.PodSpec
	var failurePolicy *batchv1.PodFailurePolicy
	if o.SourcePrefix != "" && o.HelperImage != "" {
		podSpec = restorePod(o, uploadEnv)
	} else {
		// First step: stage the site's files into the shared emptyDir — from
		// the built image (extract), a retained publication (fetch) or
		// straight from a git checkout (direct publish).
		var stage corev1.Container
		var pullSecrets []corev1.LocalObjectReference
		switch {
		case o.SourcePrefix != "":
			stage = fetchContainer(o, awsImage, uploadEnv)
		case o.Image == "":
			stage = cloneContainer(o)
			// A hand-over is the clone's answer, not a fault, and a
			// failure of the tenant's own source fails the same way again
			// (w41/m12): no second attempt clones again (w6/m786).
			failurePolicy = &batchv1.PodFailurePolicy{Rules: []batchv1.PodFailurePolicyRule{{
				Action: batchv1.PodFailurePolicyActionFailJob,
				OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{
					ContainerName: new(cloneStep), Operator: batchv1.PodFailurePolicyOnExitCodesOpIn, Values: []int32{userSourceExit, installHandoverExit}, // the API server wants them ordered
				},
			}}}
		default:
			stage = extractContainer(o, o.stagesBeside())
			// The extract step pulls o.Image (the just-built Zot image):
			// authenticate it under an auth-enabled registry (w7/m8). Clone
			// mode pulls only public platform images, so it carries no pull
			// secret.
			pullSecrets = imagePullSecrets(o.PullSecret)
		}
		podSpec = stagedPod(o, awsImage, uploadEnv, stage, pullSecrets)
		if o.HelperImage != "" {
			deadline += int64(variantsTimeout / time.Second)
		}
	}
	execution.HardenPod(&podSpec)

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      JobName(o.AppID, o.Revision),
			Namespace: o.Namespace,
			Labels:    labels,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			PodFailurePolicy:        failurePolicy,
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: podLabels,
				},
				Spec: podSpec,
			},
		},
	}
}

// stagedPod is the publish pod that stages the site into the shared emptyDir
// with stage, then stores it: with o.HelperImage, beside the variants step,
// through bex's PublishBinary, else through aws-cli's sync.
func stagedPod(o Options, awsImage string, uploadEnv []corev1.EnvVar, stage corev1.Container, pullSecrets []corev1.LocalObjectReference) corev1.PodSpec {
	upload := corev1.Container{
		Name:  uploadStep,
		Image: awsImage,
		// --no-follow-symlinks prevents tenant-controlled output from
		// turning /proc or another uploader-local path into an S3 object.
		Args: []string{
			"s3", "sync", outMount, o.destURI(),
			"--endpoint-url", o.Store.Endpoint,
			"--no-follow-symlinks",
			"--delete",
		},
		Env:     uploadEnv,
		EnvFrom: o.Store.envFrom(),
		VolumeMounts: []corev1.VolumeMount{
			{Name: outVolume, MountPath: outMount, ReadOnly: true},
		},
		SecurityContext: readAnyFile(execution.RestrictedContainerSecurityContext()),
		Resources:       modestResources(),
	}
	podSpec := corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
		EnableServiceLinks: new(false),
		RestartPolicy:      corev1.RestartPolicyNever,
		ImagePullSecrets:   pullSecrets,
		Volumes:            []corev1.Volume{emptyDir(outVolume, publishEmptyDirLimit)},
		InitContainers:     []corev1.Container{stage},
		Containers:         []corev1.Container{upload},
	}
	if o.HelperImage != "" {
		addVariantsStep(&podSpec, o)
		if o.stagesBeside() {
			stageBeside(&podSpec)
		}
	}
	return podSpec
}

// stagesBeside reports whether o's extract runs beside the upload. The upload
// holds the store's credential, so only an image whose programs are bex's own
// may run while it does.
func (o Options) stagesBeside() bool {
	return o.HelperImage != "" && o.Carrier
}

// stageBeside makes the staging step the pod's first container, beside
// variants and upload rather than before them (w37/m1147): the kubelet
// starts all three in the pass that starts the pod, in order, and each of
// the other two makes a FIFO of its own in stagedVolume and reads the site
// only once the staging step has written Staged to it (stagesignal). A
// staging step that fails, or is killed mid-copy, closes the FIFOs without
// it: both exit stagesignal.NotStagedExit with nothing stored or encoded,
// and the pod fails under the staging step's name (failedContainerDetail).
// The staging step holds no credential and runs a carrier's own shell and cp
// (stagesBeside), and beside the site the FIFOs are all it shares with the
// upload.
func stageBeside(pod *corev1.PodSpec) {
	pod.Volumes = append(pod.Volumes, emptyDir(stagedVolume, stagedEmptyDirLimit))
	signals := map[string]string{variantsStep: stagedForVariants, uploadStep: stagedForUpload}
	for i := range pod.Containers {
		c := &pod.Containers[i]
		if signal, ok := signals[c.Name]; ok {
			c.Command = append(c.Command, "-staged", signal)
			c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: stagedVolume, MountPath: stagedMount})
		}
	}
	pod.Containers = append(pod.InitContainers[:1:1], pod.Containers...)
	pod.InitContainers = nil
}

// addVariantsStep adds the variants step beside the upload and makes the
// upload bex's PublishBinary, which stores the site, then the variants beside
// the revision, with every other key under either removed; a failure to store
// the variants leaves the site published: a file with no variant is served
// identity.
//
// The step is the pod's first container, not an init container after the
// staging step (w37/045): the kubelet starts a pod's next step about a second
// after the one before it ends, and a cached redeploy of a small site spent
// one such second on each of its three steps. The upload stores the site
// while the step encodes, and the variants once the step has released
// variantsRunning, which it holds locked while it runs. The step stays a
// container of its own, so the encoding of the tenant's files never runs
// beside the store credential, and a step killed mid-way still fails the
// pod under its own name (stepFailureFallback).
//
// The revision's manifest (identity.StaticManifestKey, w37/m1137) is removed
// before the site is stored, and stored after every variant. The static
// server takes a name the manifest does not list for a miss, so a manifest
// an earlier attempt stored for other files (a branch that moved between
// attempts) must not outlive a variants upload that fails: then the revision
// has none, and is served as one published before manifests. A removal that
// fails fails the attempt, as the site's own upload would.
//
// Both steps leave out a file whose key under the revision prefix the store
// cannot name (identity.StaticKeyFault, w8-routine/m988), and every entry but
// a regular file. A successful upload lists each, and each file it cannot
// read (w8-routine/489), on /dev/termination-log, which Ensure reads back
// (unpublishedFiles). That is its own report, never a quote of the store, so
// the default ReadFile policy keeps the credentials it holds out of it.
func addVariantsStep(pod *corev1.PodSpec, o Options) {
	pod.Volumes = append(pod.Volumes, emptyDir(variantsVolume, variantsEmptyDirLimit))
	upload := &pod.Containers[0]
	upload.Image = o.HelperImage
	upload.Command = o.storeStep("upload", "-site", outMount, "-variants", variantsTree, "-variants-running", variantsRunning,
		"-termination-log", "/dev/termination-log")
	upload.Args = nil
	upload.SecurityContext = readAnyFile(helperSecurityContext())
	upload.VolumeMounts = append(upload.VolumeMounts, corev1.VolumeMount{Name: variantsVolume, MountPath: variantsMount, ReadOnly: true})
	limit := upload.Resources.Limits[corev1.ResourceEphemeralStorage]
	limit.Add(resource.MustParse(variantsEmptyDirLimit))
	upload.Resources.Limits[corev1.ResourceEphemeralStorage] = limit
	// Ahead of the upload, so the kubelet starts it before the upload looks
	// for its lock (behind the staging step, stageBeside).
	pod.Containers = append([]corev1.Container{{
		Name:  variantsStep,
		Image: o.HelperImage,
		Command: []string{
			VariantsBinary, "-site", outMount, "-out", variantsTree, "-staging", variantsStaging, "-running", variantsRunning, prefixFlag, o.Prefix(),
			"-max-bytes", strconv.Itoa(variantsMaxBytes), "-max-duration", variantsTimeout.String(),
			"-termination-log", "/dev/termination-log",
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: outVolume, MountPath: outMount, ReadOnly: true},
			{Name: variantsVolume, MountPath: variantsMount},
		},
		// Root in the pod's user namespace with no capability reads what the
		// staging step wrote as root, as the upload does, and nothing more.
		SecurityContext: helperSecurityContext(),
		Resources:       variantsResources(),
	}}, pod.Containers...)
}

// restorePod copies a retained publication into the revision in the store
// (w4/m197, w37/m1138): one step, bex's PublishBinary, so no byte of the site
// is downloaded or uploaded again, and each object keeps the metadata the
// original publish stored, its variants and manifest included. Like `clone`
// it holds credentials, so it writes only fixed sentences, the fetch's own, or
// the number of images left (imagesLeft) to /dev/termination-log, under the
// default ReadFile policy. It keeps the
// fetch's name, so a failure reads as the fetch's did. It reads and writes no
// file, so it runs as the image's non-root user with no capability;
// bex-build-job-shape admits no pod without a volume, so it carries an empty
// one it never mounts.
func restorePod(o Options, env []corev1.EnvVar) corev1.PodSpec {
	security := execution.RestrictedContainerSecurityContext()
	security.RunAsNonRoot = new(true)
	security.ReadOnlyRootFilesystem = new(true)
	return corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
		EnableServiceLinks: new(false),
		RestartPolicy:      corev1.RestartPolicyNever,
		Volumes:            []corev1.Volume{emptyDir(outVolume, restoreEmptyDirLimit)},
		Containers: []corev1.Container{{
			Name:            restoreStep,
			Image:           o.HelperImage,
			Command:         o.storeStep("copy", "-source", o.SourcePrefix, "-termination-log", "/dev/termination-log"),
			Env:             env,
			EnvFrom:         o.Store.envFrom(),
			SecurityContext: security,
			Resources:       modestResources(),
		}},
	}
}

// restoreStep names the step that stages, or copies, a retained publication.
const restoreStep = "fetch"

// uploadStep names the step that stores a staged site.
const uploadStep = "upload"

// restoreEmptyDirLimit bounds the volume a restore carries and never uses.
const restoreEmptyDirLimit = "16Mi"

// helperSecurityContext is the context bex's own binaries read the staged site
// in: root in the pod's user namespace, as aws-cli ran, with no capability
// and a read-only root filesystem.
func helperSecurityContext() *corev1.SecurityContext {
	sc := execution.RestrictedContainerSecurityContext()
	sc.RunAsUser, sc.RunAsGroup = new(int64(0)), new(int64(0))
	sc.ReadOnlyRootFilesystem = new(true)
	return sc
}

// readAnyFile gives sc the one capability a step that reads files it did not
// write needs, DAC_OVERRIDE: root then reads a file whatever its owner and
// mode. The built image's site may hold another user's private files, and so
// may what a non-root extract staged. bex-build-job-shape admits it on
// exactly the steps that call this, extract and upload.
func readAnyFile(sc *corev1.SecurityContext) *corev1.SecurityContext {
	sc.Capabilities.Add = []corev1.Capability{"DAC_OVERRIDE"}
	return sc
}

// fetchContainer stages a retained publication (w4/m197): download the
// recorded revision prefix of this App into the shared emptyDir, which the
// ordinary upload container then syncs to the new revision — the same upload
// (and therefore the same object metadata derivation) the original publish
// used. It never runs the target's image or reads today's publish directory.
// An empty or vanished source is a failure in its own words: restoring
// nothing must not publish an empty site as a success. Like `clone` it holds
// credentials, so it writes only fixed messages to /dev/termination-log under
// the default ReadFile policy and never echoes aws-cli's own output.
func fetchContainer(o Options, awsImage string, env []corev1.EnvVar) corev1.Container {
	script := `set -e
fail() { printf '%s\n' "$2" > /dev/termination-log; exit "$1"; }
aws s3 sync "$SOURCE_URI" ` + outMount + ` --endpoint-url "$ENDPOINT" --no-progress --only-show-errors || fail $? "the retained publication $SOURCE_PREFIX could not be read from the static-site store; this is a platform fault, not a problem with your site"
[ -n "$(ls -A ` + outMount + `)" ] || fail 3 "the retained publication $SOURCE_PREFIX is empty or no longer available, so there is nothing to restore"`
	return corev1.Container{
		Name:    restoreStep,
		Image:   awsImage,
		Command: []string{"sh", "-c", script},
		Env: append(slices.Clone(env),
			corev1.EnvVar{Name: "SOURCE_URI", Value: o.Store.uri(o.SourcePrefix)},
			corev1.EnvVar{Name: "SOURCE_PREFIX", Value: o.SourcePrefix},
			corev1.EnvVar{Name: "ENDPOINT", Value: o.Store.Endpoint},
		),
		EnvFrom: o.Store.envFrom(),
		VolumeMounts: []corev1.VolumeMount{
			{Name: outVolume, MountPath: outMount},
		},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       modestResources(),
	}
}

// extractContainer stages the site from the built OCI image: run the image and
// copy PublishPath's contents into the shared emptyDir. PublishPath is passed
// via env (not the command string) so a hostile spec.publishPath can't inject
// shell. The trailing /. copies contents, not the dir itself.
//
// cp -RP copies the tree with its links as links and sets nothing on a
// directory it did not make, and every copy belongs to the step's own user,
// whose files bex's steps can then read. The store keeps no owner, mode or
// time, which cp -a would copy too: as root that takes CHOWN and FOWNER for
// another user's file, and GNU cp (Debian) fails for an image whose USER is
// not root, who may not set the volume's own times.
//
// A directory the build left no such path for fails in Render's sentence
// (w8/395): a native build checks it first (w8/291), so this is the backstop
// for a command that skipped that check, and for a Dockerfile build.
//
// No git metadata is staged (w41/m11): a native build's source carries the
// checkout's .git, so a site publishing an ancestor of it, or a command that
// copies its root directory into its output (`cp -r . public`), would upload
// it. A native static site's carrier leaves it out already
// (nativeStaticCarrier); this covers an image that is no carrier, before the
// steps beside it read the site as staged. The prune needs find, which every
// native image has; a Dockerfile build's image may not, and its build never
// saw the checkout's .git, which a Dockerfile build's context leaves out.
//
// beside is the step run beside the steps it stages for (stageBeside): it
// opens their FIFOs before anything else, so a step that fails at once is
// read as not staged at once, and writes Staged to them once the copy has
// succeeded. Its shell is the image's, so it uses nothing a POSIX sh lacks.
func extractContainer(o Options, beside bool) corev1.Container {
	script := "set -e\n"
	signals := []string{stagedForVariants, stagedForUpload}
	if beside {
		script += stagesignal.Open(signals)
	}
	script += `if [ ! -d "$PUBLISH_PATH" ]; then printf '` + renderlog.MissingPublishDirectoryHead + `%s` + renderlog.MissingPublishDirectoryEnd + `\n' "$PUBLISH_PATH" > /dev/termination-log; exit ` + strconv.Itoa(missingDirectoryExit) + `; fi
cp -RP "$PUBLISH_PATH"/. ` + outMount + `/
! command -v find >/dev/null 2>&1 || ` + execution.PruneGitMetadata(outMount+"/")
	mounts := []corev1.VolumeMount{{Name: outVolume, MountPath: outMount}}
	if beside {
		script += "\n" + stagesignal.Done(len(signals))
		mounts = append(mounts, corev1.VolumeMount{Name: stagedVolume, MountPath: stagedMount})
	}
	return corev1.Container{
		Name:                     extractStep,
		Image:                    o.Image,
		Command:                  []string{"sh", "-c", script},
		Env:                      []corev1.EnvVar{{Name: "PUBLISH_PATH", Value: o.PublishPath}},
		VolumeMounts:             mounts,
		SecurityContext:          readAnyFile(execution.RestrictedContainerSecurityContext()),
		Resources:                modestResources(),
		TerminationMessagePolicy: extractTerminationPolicy,
	}
}

// extractTerminationPolicy makes the extract step's own stderr readable back off
// the container status when it fails, which is what lets failureMessage tell a
// user their Publish Directory does not exist instead of quoting Kubernetes'
// generic backoff reason (w6/038).
//
// Deliberately applied to `extract` alone. It runs one `cp` and holds no
// credential, so its output is safe to echo verbatim. The other two containers
// both do: `upload` takes the object-store keys via envFrom, and `clone` carries
// GIT_AUTH_TOKEN for the credential helper — a log tail is the wrong place to
// bet on what a third-party CLI prints on an error path, so they keep the
// default policy and fall back to the Job-level reason.
const extractTerminationPolicy = corev1.TerminationMessageFallbackToLogsOnError

// directGitLimit bounds each Git LFS download of the direct publish's clone
// (execution.GitWithin, w41/m12): the checkout of the fetched commit and each
// submodule's update. Half the Job's publishTimeout, so the clone says why it
// stopped before the deadline reaps it, and the upload keeps the other half.
// Five minutes downloads the 2 GiB a publish can stage at 7 MB/s.
const directGitLimit = publishTimeout / 2

// directSubmodules brings in the submodules the published directory may hold
// (w8/m89), each failure in this operator's own words. Both are the tenant's
// source, as the build plane classifies them.
var directSubmodules = execution.GitSubmoduleUpdate(directGitLimit,
	func(command string) string {
		return command + ` || ` + failUserSource + ` "could not fetch the submodule \"$module\" — check that its repository exists and that bex has access to it"`
	},
	func(message string) string { return failUserSource + ` "` + message + `"` },
)

// directCheckout checks the fetched commit out with the fetch's options, so
// its Git LFS files download with the clone's credential, over HTTPS, as
// Render's clone downloads them (w41/m12). An LFS failure names its cause in
// this operator's words: one retrying cannot change is the tenant's source, a
// network fault or the time limit the platform's, which the Job's second
// attempt retries. The tenant's also says git's own lines above that
// sentence, as a build's log shows them (w41/032): this step's stderr reaches
// no log, so the deploy log writes them from the failure reason
// (failedContainerDetail). They came through bex_within, which leaves out each
// URL's credentials and query, so not the signed link a failed download names.
//
// A checkout that succeeds keeps git's output as "$bex_checked_out": its
// progress meters, `Filtering content` among them while the LFS files
// download (w41/034). The clone writes it as its termination message once
// everything else has succeeded, or after the failure of a step that came
// later (checkedOutMark, w41/038), and the deploy log writes it between
// Render's clone lines (checkoutSaid, Observation.CheckoutOutput), where a
// build's log shows it above the failure.
var directCheckout = execution.GitLFSCheckout(directGitLimit,
	failUserSource+` ${bex_said:+"$bex_said"} "$bex_lfs_said"`,
	`fail "$bex_checkout_rc" "$bex_lfs_said"`,
	`printf '%s\n' "$bex_said" >&2; fail "$bex_checkout_rc" "fetched \"$REF\" but could not check it out"`)

// cloneStep names the direct publish's staging container, whose progress and
// failures the reconciler reads off the pod.
const cloneStep = "clone"

// cloneDirectoryChecks enter the checkout's root directory, then its publish
// directory. Each that does not exist fails in Render's words, naming the path
// as configured: a root directory in Render's line for it, then the line its
// native builder writes when its cd fails, as Render's logs show them
// (w6/219); a publish directory in Render's sentence, not joined to the root
// directory (w8/395). Between the two, a root directory holding a
// package.json or a Gemfile hands the release over (installHandoverExit,
// w6/m786): Render installs a static site's dependencies before it reports
// its publish directory (Anaxagorius/S.I.R.E.#24). The publish Job installs
// nothing itself, since that would run the tenant's install scripts with its
// environment and secret files on the publish plane.
//
// Each directory must also resolve inside the checkout, so only the
// repository's own files are staged: one that resolves elsewhere through a
// committed link fails as the tenant's source, in the sentence a source
// build's clone gives the same link (w21/m411). In-repository links, monorepo
// roots and submodules all resolve inside it.
var cloneDirectoryChecks = `checkout="$(cd /work && pwd -P)"
contained() { case "$(pwd -P)/" in "$checkout"/*) ;; *) ` + failUserSource + ` "the $1 \"$2\" is a link that leaves the repository" ;; esac; }
cd "/work/$ROOT_DIR" || fail ` + strconv.Itoa(missingDirectoryExit) + ` "` + doubleQuoted(renderlog.MissingRootDirectory("$ROOT_DIR")) + `" "` + doubleQuoted(renderlog.RootDirectoryCdFailure("$ROOT_DIR")) + `"
contained "root directory" "$ROOT_DIR"
if [ -n "$INSTALL_HANDOVER" ] && { [ -f package.json ] || [ -f Gemfile ]; }; then fail ` + strconv.Itoa(installHandoverExit) + ` "the root directory holds a dependency manifest, so the site builds to install its dependencies"; fi
cd "/work/$SRC_DIR" || fail ` + strconv.Itoa(missingDirectoryExit) + ` "` + renderlog.MissingPublishDirectoryHead + `$PUBLISH_PATH` + renderlog.MissingPublishDirectoryEnd + `"
contained "publish directory" "$PUBLISH_PATH"`

// doubleQuoted is text as the inside of a double-quoted shell word: its
// quotes escaped, its variables expanded.
func doubleQuoted(text string) string { return strings.ReplaceAll(text, `"`, `\"`) }

// cloneContainer stages the site straight from the repository — the direct,
// no-Dockerfile publish path (w9/010): shallow-fetch Repo@Ref, then copy
// RootDir/PublishPath's contents into the shared emptyDir. All values arrive
// via env, never interpolated into the script, so a hostile spec can't inject
// shell. init+fetch (not clone --branch) so Ref may be a branch OR a commit
// sha; an unset Ref fetches the remote's default branch (HEAD). A private
// repo authenticates through the same CloneSecret token contract as the build
// plane (x-access-token basic auth), supplied to git via an inline credential
// helper so the token never lands in argv or on disk. Git metadata is never
// published (w4/565): a publish path of "." stages the repository root, whose
// .git would otherwise be served as site files.
func cloneContainer(o Options) corev1.Container {
	img := o.GitImage
	if img == "" {
		img = DefaultGitImage
	}
	ref := o.Ref
	if ref == "" {
		ref = "HEAD"
	}
	// The credential helper is execution.GitHubCredentialHelper — host-bound
	// to github.com; its SECURITY comment lives on the shared constant.
	//
	// Each step that can fail on the tenant's own input reports it in words
	// this operator wrote (w6/038). `clone` carries GIT_AUTH_TOKEN, so unlike
	// `extract` it must never echo its log tail: under the DEFAULT (ReadFile)
	// policy /dev/termination-log surfaces exactly what the script writes
	// there, its own sentence, and only git output that came through
	// bex_within, which leaves out each URL's credentials and query (a failed
	// LFS download's lines, w41/032; a successful checkout's meters,
	// w41/034). A fetch that fails is the tenant's to fix, whatever git's
	// exit: an unknown branch or commit, or a repository bex can no longer
	// read. It fails the build, as a repo build's clone does (w32/028, w7/m82).
	//
	// Once "$bex_checked_out" is set, the checkout has succeeded, and a later
	// failure writes checkedOutMark after its own lines, then as much of the
	// end of git's output as keeps the message within checkoutOutputBytes
	// (w41/038). A hand-over is no failure: its build clones again, and says
	// git's output itself.
	script := `set -e
fail() { fail_code=$1; shift; printf '%s\n' "$@" > /dev/termination-log; [ -z "${bex_checked_out+set}" ] || [ "$fail_code" -eq ` + strconv.Itoa(installHandoverExit) + ` ] || bex_say_checkout || :; exit "$fail_code"; }
bex_say_checkout() {
  printf '\036' >> /dev/termination-log
  [ -n "$bex_checked_out" ] || return 0
  bex_room=$((` + strconv.Itoa(checkoutOutputBytes) + ` - $(wc -c < /dev/termination-log)))
  [ "$bex_room" -le 0 ] || printf '%s\n' "$bex_checked_out" | tail -c "$bex_room" >> /dev/termination-log
}
` + execution.GitWithin + `mkdir -p /work && cd /work
git init -q .
git remote add origin "$REPO"
set -- ` + execution.GitHTTPSTransport + `
if [ -n "${GIT_AUTH_TOKEN:-}" ]; then set -- "$@" -c ` + execution.GitHubCredentialHelper + `; fi
git "$@" fetch -q --depth 1 origin -- "$REF" || ` + failUserSource + ` "could not fetch \"$REF\" from this service's repository — check that the branch or commit exists and that bex still has access to the repo"
` + directCheckout + `bex_checked_out="$bex_said"
` + directSubmodules + cloneDirectoryChecks + `
` + execution.PruneGitMetadata(".") + ` || fail $? "could not leave the repository's git metadata out of the upload"
cp -RP . ` + outMount + `/ || fail $? "the publish directory \"$SRC_DIR\" exists but its contents could not be staged for upload"
[ -z "$bex_checked_out" ] || printf '%s\n' "$bex_checked_out" | tail -c ` + strconv.Itoa(checkoutOutputBytes) + ` > /dev/termination-log || :`
	env := []corev1.EnvVar{
		{Name: "REPO", Value: o.Repo},
		{Name: "REF", Value: ref},
		{Name: "ROOT_DIR", Value: o.RootDir},
		{Name: "SRC_DIR", Value: o.srcDir()},
		{Name: "PUBLISH_PATH", Value: o.PublishPath},
		{Name: "GIT_TERMINAL_PROMPT", Value: "0"},
	}
	// A site publishing its root directory keeps the direct publish whatever
	// it holds: installed modules would be published with it.
	if !PublishesRoot(o.PublishPath) {
		env = append(env, corev1.EnvVar{Name: "INSTALL_HANDOVER", Value: "1"})
	}
	if o.CloneSecret != "" {
		env = append(env, corev1.EnvVar{
			Name: "GIT_AUTH_TOKEN",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: o.CloneSecret},
					Key:                  "token",
				},
			},
		})
	}
	return corev1.Container{
		Name:    cloneStep,
		Image:   img,
		Command: []string{"sh", "-c", script},
		Env:     env,
		VolumeMounts: []corev1.VolumeMount{
			{Name: outVolume, MountPath: outMount},
		},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       modestResources(),
	}
}

// Ephemeral-storage bounds for the publish Job (codex-security #3): tenant-
// controlled static output fills a disk-backed emptyDir with no SizeLimit and the
// containers carried only CPU/memory. Sized down — copy + sync is light; the build
// Job carries the larger bound.
const (
	publishEphemeralRequest = "1Gi"
	publishEphemeralLimit   = "2Gi"
	publishEmptyDirLimit    = "2Gi"
)

// emptyDir is a volume of the pod's own that holds up to limit.
func emptyDir(name, limit string) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: new(resource.MustParse(limit))}}}
}

// modestResources bounds the publish Job so a large upload can't starve the node
// (the same spirit as the build Job's limits, sized down — copy + sync is light).
func modestResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("100m"),
			corev1.ResourceMemory:           resource.MustParse("128Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse(publishEphemeralRequest),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("1"),
			corev1.ResourceMemory:           resource.MustParse("512Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse(publishEphemeralLimit),
		},
	}
}

// variantsCPULimit is the variants step's CPU limit: a core for each of its
// encoders (cmd/static-variants), so a site with several large files is not
// encoded one at a time; its request stays modestResources'.
const variantsCPULimit = "2"

// variantsResources are modestResources with variantsCPULimit.
func variantsResources() corev1.ResourceRequirements {
	r := modestResources()
	r.Limits[corev1.ResourceCPU] = resource.MustParse(variantsCPULimit)
	return r
}

// JobName is the deterministic per-revision publish Job name; the distinct
// "pub-" prefix avoids build-Job collisions. A name hit is read as "this
// revision is already published", so two revisions sharing a name would serve
// stale content — which is why truncation hashes rather than slices.
func JobName(appID, revision string) string {
	return appv1alpha1.RevisionJobName("pub-", appID, revision)
}

// purgeScript deletes everything under each s3:// address it is given, in
// order, and stops at the first failure with aws's own exit status.
const purgeScript = `for uri in "$@"; do
  aws s3 rm "$uri" --recursive --endpoint-url "$ENDPOINT" || exit
done`

// PurgeJob constructs the durable terminal cleanup Job for one exact App
// lifetime. The App finalizer creates, observes, and deletes this Job; success
// is persisted on the App before the Job is removed, so a manager restart can
// never acknowledge cleanup that has not completed. No prefixes means the App's
// own root; an empty one, which would name the whole bucket, is refused.
func PurgeJob(appName, appUID, workspace, appNamespace string, store Store, namespace, awsCLIImage string, prefixes ...string) (*batchv1.Job, error) {
	if awsCLIImage == "" {
		awsCLIImage = DefaultAWSCLIImage
	}
	if len(prefixes) == 0 {
		prefixes = identity.ForApp(appName, workspace).PurgePrefixes("")
	}
	command := []string{"sh", "-c", purgeScript, "purge"}
	for _, p := range prefixes {
		p = strings.TrimPrefix(p, "/")
		if strings.Trim(p, "/ ") == "" {
			return nil, fmt.Errorf("static purge for %q: an empty prefix names no App's files", appName)
		}
		command = append(command, execution.KubernetesLiteral(store.uri(p)))
	}
	deadline := int64((15 * time.Minute) / time.Second)
	backoff := int32(3)
	env := append([]corev1.EnvVar{{Name: "ENDPOINT", Value: store.Endpoint}}, store.env()...)
	sum := sha256.Sum256([]byte(appUID))
	// Same budget math as controller.cleanupJobName: the short form is
	// purge-<app>-<8 hex>; on overflow truncate the parent so
	// prefix+parent+suffix stays ≤ 63 (w4/064). The old "%.45s" fallback
	// produced 64-character names and left long static sites stuck terminating.
	const prefix = "purge-"
	jobName := fmt.Sprintf("%s%s-%x", prefix, appName, sum[:4])
	if len(jobName) > 63 {
		suffix := fmt.Sprintf("-%x", sum[:6])
		maxParent := max(63-len(prefix)-len(suffix), 1)
		parent := appName
		if len(parent) > maxParent {
			parent = parent[:maxParent]
		}
		jobName = prefix + parent + suffix
	}
	labels := execution.PodLabels(appName, appUID, "static-purge", workspace, appNamespace, false)
	labels["app.bex.co/purge"] = appName
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: namespace,
			Labels:    labels,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoff,
			ActiveDeadlineSeconds: &deadline,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
					EnableServiceLinks: new(false),
					RestartPolicy:      corev1.RestartPolicyNever,
					// bex-build's ValidatingAdmissionPolicy bex-build-job-shape
					// requires every Job in the namespace to declare at least one
					// emptyDir/non-crown-Secret volume (deploy/gitops/base/
					// operator-workload-admission.yaml) — a bare Job with no
					// Volumes field fails that check outright and its finalizer
					// retries forever. aws-home gives the CLI a writable HOME it
					// would otherwise get from the image's root filesystem.
					Volumes: []corev1.Volume{{
						Name:         "aws-home",
						VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
					}},
					Containers: []corev1.Container{{
						Name:    "purge",
						Image:   awsCLIImage,
						Command: command,
						Env:     env,
						EnvFrom: []corev1.EnvFromSource{{
							SecretRef: &corev1.SecretEnvSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: store.Secret},
							},
						}},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "aws-home", MountPath: "/root/.aws"},
						},
						SecurityContext: execution.RestrictedContainerSecurityContext(),
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceCPU:    resource.MustParse("50m"),
								corev1.ResourceMemory: resource.MustParse("64Mi"),
							},
						},
					}},
				},
			},
		},
	}
	execution.HardenPod(&job.Spec.Template.Spec)
	return job, nil
}

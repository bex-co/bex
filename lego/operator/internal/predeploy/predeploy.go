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

// Package predeploy is the bex pre-deploy plane: run App.spec.preDeployCommand
// to completion against the new revision's image BEFORE that revision serves
// traffic (Render's Pre-Deploy Command — typically a database migration). Like
// the build plane it does the work in a Kubernetes Job, but the shape differs on
// purpose:
//
//   - The Job's container IS the new image (the same env/secrets/pull secrets as
//     the app pod), so a migration runs against exactly what will serve — launched
//     the way the app's container is (the controller picks Command or Args).
//   - It NEVER retries (BackoffLimit 0): re-running a partially applied migration
//     can corrupt data, so a failed pre-deploy is terminal until the user pushes a
//     new revision.
//   - The operator observes it non-blocking (a single Get per reconcile, then
//     requeue), so the App CR can report the step Running/Succeeded/Failed while it
//     runs — which is what lets the deploy record surface the step's progress
//     (docs/ADR004-app-deployment.md, docs/ADR006-bex-api.md § deploy record).
//
// This package owns only the Job/pod scaffolding and observation; the controller
// supplies the container's image, command, and the same env/secrets the app pod
// gets (appEnv/envFromSources/imagePullSecrets), so "what a migration can reach"
// stays defined next to the app container, not duplicated here.
//
// The plane runs a second command in the same Job shape: Render's one-time
// initialDeployHook (StepInitialDeployHook, w33/m435). It differs in when the
// controller starts it (after the first release is live, never before a
// rollout), in what it may mount (the service's persistent disk) and in that a
// newer release never cancels it.
package predeploy

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Pod/Job labels. The predeploy label carries the service name (like build's
// "app.bex.co/build") so the backend can find the step's pod for its logs; the
// component label lets a namespace-wide list distinguish pre-deploy Jobs.
// LabelService aliases the canonical key in lego/types (v1alpha1), which the
// backend also reads.
const (
	LabelService = appv1alpha1.LabelPreDeploy
	// LabelEgressAppID is what the egress meter reads a pre-deploy pod's
	// service from. It aliases the canonical key in lego/types (v1alpha1),
	// shared with the meter; like the other labels here it avoids a
	// hand-written copy of the key.
	LabelEgressAppID = appv1alpha1.LabelEgressAppID
	// LabelComponent and labelWorkspace alias the canonical keys in
	// lego/types (v1alpha1), which the backend also reads.
	LabelComponent = appv1alpha1.LabelComponent
	ComponentValue = "predeploy"
	labelWorkspace = appv1alpha1.LabelWorkspace
	// containerName is the Job's single container.
	containerName = "predeploy"
)

// LabelStep says which of the plane's two commands a Job and its pod run
// (w33/m435). A Job without it was created by an operator that ran the hook
// as the pre-deploy step. Aliases the v1alpha1 canonical, which bex-api also
// reads, so the stamp and the log attribution can never drift apart.
const LabelStep = appv1alpha1.LabelPreDeployStep

// Step is a LabelStep value.
type Step string

const (
	// StepPreDeploy is a release's preDeployCommand, run before every rollout.
	// The zero Step means it.
	StepPreDeploy Step = "pre-deploy"
	// StepInitialDeployHook is the service's one-time initialDeployHook, run
	// after the first release is live. Aliases the v1alpha1 canonical.
	StepInitialDeployHook Step = Step(appv1alpha1.PreDeployStepInitialDeployHook)
)

// predeployTimeout bounds a single pre-deploy Job's wall-clock (its Job
// activeDeadlineSeconds). A hung migration is reaped as failed rather than
// blocking the rollout forever, matching the build Job's bounded-deadline
// pattern (docs/ADR004-app-deployment.md, w1/m33/t002). It is
// deploybudgets.PreDeployBudget — Render's pre-deploy limit
// (render.com/docs/deploys, deploy steps: build 120, pre-deploy 30, start
// 15). The backend's control-plane fallback, deploybudgets'
// PreDeployGateTimeout, lives beside it and must stay longer than this.
const predeployTimeout = deploybudgets.PreDeployBudget

// jobTTL reaps a finished pre-deploy Job (and its pod's logs) after an hour,
// same as build. The step's outcome survives on the App CR status / deploy
// record, so reaping the Job only drops the ephemeral pod logs.
const jobTTL = 3600

// State is the observed outcome of a pre-deploy Job.
type State string

const (
	// StatePending means the Job exists but has not reached a terminal condition
	// yet (its pod may still be scheduling or running).
	StatePending State = "Pending"
	// StateSucceeded means the Job completed with a zero exit — the rollout may
	// proceed.
	StateSucceeded State = "Succeeded"
	// StateFailed means the Job failed (non-zero exit or deadline exceeded) — the
	// rollout must be blocked and the previous revision left serving.
	StateFailed State = "Failed"
)

// Options configures one pre-deploy run. The container-shaping fields (Env,
// EnvFrom, ImagePullSecrets, SecurityContext, Resources, and the secret-file
// volume) are supplied by the controller so a migration runs with exactly the
// app pod's configuration.
type Options struct {
	Name         string   // service name (image repo name / label value)
	AppUID       string   // immutable App UID; prevents same-name recreation from reusing stale artifacts
	Namespace    string   // namespace the pre-deploy Job runs in
	Workspace    string   // owning tenant id (app.bex.co/workspace label); empty = omitted
	Environment  string   // the App's environment id (pod label only); empty = omitted
	Region       string   // the App's region, pod metadata only since w10/m1020 (appv1alpha1.LabelRegion); empty = omitted
	AppNamespace string   // namespace the App CR lives in; used for log attribution
	VerifyImage  bool     // select the Pod for signature admission when signing is enabled
	Image        string   // the new revision's image (same ref the Deployment will run)
	Command      []string // the controller's launch of App.spec.preDeployCommand (w8/172): in place of the image's program,
	Args         []string // or as arguments to its entrypoint, a native image's native-init (w8/350)
	Revision     string   // deterministic per-revision tag, e.g. "gen-7" (names the Job)
	Generation   int64    // release generation this step gates (stamped on the pod for traceability)
	Step         Step     // which command this is; empty means StepPreDeploy

	Env              []corev1.EnvVar
	EnvFrom          []corev1.EnvFromSource
	ImagePullSecrets []corev1.LocalObjectReference
	SecurityContext  *corev1.SecurityContext
	ContainerPolicy  string // persisted App policy, projected for workload admission
	FreePlan         bool   // a free-plan App: the pod carries execution.LabelFreePlan (w8/m127)
	// EgressAppID is the App's public id, stamped as LabelEgressAppID so the
	// direct egress meter bills the command's outbound traffic to its service,
	// as Render counts traffic any service initiates (w4/453). The pod still
	// carries no bex.co/app-id, so no Service selects it (w4/m181).
	EgressAppID string
	Resources   corev1.ResourceRequirements
	// ServingPool is the tier's dedicated serving node pool ("" = standard):
	// a migration runs at the App's tier size, so it needs the same node the
	// App does (w2/m250).
	ServingPool string
	// Volumes/VolumeMounts carry the app pod's /etc/secrets projection so a
	// migration can read the same secret files; nil when the app has none.
	//
	// A claim among them is the service's persistent disk, which only the
	// initial deploy hook mounts (Render: "downloading files to a persistent
	// disk"; its pre-deploy command has no disk access). The volume is
	// ReadWriteOnce, so that Job's pod sits on the instance's node
	// (sharesDisk), and it mounts the volume as the instance does: HostUsers
	// is the instance pod's own setting, since a pod user namespace needs an
	// idmappable filesystem, which the local-path class is not.
	Volumes      []corev1.Volume
	VolumeMounts []corev1.VolumeMount
	HostUsers    *bool

	Client client.Client
}

// sharesDisk reports a Job that mounts the service's persistent disk.
func (o Options) sharesDisk() bool {
	return slices.ContainsFunc(o.Volumes, func(v corev1.Volume) bool { return v.PersistentVolumeClaim != nil })
}

func (o Options) step() Step {
	if o.Step == "" {
		return StepPreDeploy
	}
	return o.Step
}

// JobName is the deterministic per-revision pre-deploy Job name: re-reconciling
// the same revision reuses that revision's Job, so a completed migration is
// never re-run. Two revisions must therefore never share a name — reuse would
// skip the second one's migration entirely.
func JobName(name, revision string) string {
	return appv1alpha1.PreDeployJobName(name, revision)
}

// HookJobName is the initial deploy hook's Job name for the release that was
// live when it started. One Job per release generation, like JobName: a hook
// that ended for a release is never run again for it.
func HookJobName(name, revision string) string {
	return appv1alpha1.InitialDeployHookJobName(name, revision)
}

func (o Options) jobName() string {
	if o.step() == StepInitialDeployHook {
		return HookJobName(o.Name, o.Revision)
	}
	return JobName(o.Name, o.Revision)
}

// Job constructs the pre-deploy Job for o (a pure function — no cluster access —
// so the Job shape is unit-testable). The single container is the new image with
// the app pod's env/secrets, running the argv the controller chose; it never
// restarts or retries and is bounded by predeployTimeout. The controller keeps
// any shell it names absolute because the runtime resolves a bare program
// against the app's own PATH, which may be empty or narrow (w8/m61).
func Job(o Options) *batchv1.Job {
	deadline := int64(predeployTimeout / time.Second)
	backoff := int32(0) // never retry a migration — a partial re-run can corrupt data
	ttl := int32(jobTTL)

	container := corev1.Container{
		Name:  containerName,
		Image: o.Image,
		// Always, digest or not: a cached image would otherwise start without
		// the pod's pull credentials, so another workspace naming a private
		// image@sha256 on a shared node could run it (w4/426).
		ImagePullPolicy: corev1.PullAlways,
		Command:         o.Command,
		Args:            o.Args,
		Env:             o.Env,
		EnvFrom:         o.EnvFrom,
		Resources:       o.Resources,
		SecurityContext: o.SecurityContext,
		VolumeMounts:    o.VolumeMounts,
	}

	appNamespace := ""
	if o.AppNamespace != "" && o.AppNamespace != o.Namespace {
		appNamespace = o.AppNamespace
	}
	labels := execution.PodLabels(o.Name, o.AppUID, ComponentValue, o.Workspace, appNamespace, o.VerifyImage)
	labels[LabelService] = o.Name
	labels[LabelStep] = string(o.step())
	// The release revision, as on build Jobs: bex-api meters pre-deploy runs as
	// build minutes and exempts the platform's own rebuilds by it (w6/m307).
	labels[appv1alpha1.LabelBuildRevision] = o.Revision
	podLabels := execution.PodLabels(o.Name, o.AppUID, ComponentValue, o.Workspace, appNamespace, o.VerifyImage)
	podLabels[LabelService] = o.Name
	podLabels[LabelStep] = string(o.step())
	// Every widened policy (image-v1, render-v1) carries its admission marker;
	// strict pre-deploy pods stay unlabeled.
	if len(appv1alpha1.ContainerPolicyCapabilities(o.ContainerPolicy)) > 0 {
		podLabels[execution.LabelContainerPolicy] = o.ContainerPolicy
	}
	if o.FreePlan {
		podLabels[execution.LabelFreePlan] = execution.FreePlanValue
	}
	// A pre-deploy command sends private traffic (a migration dials its
	// database) but receives none, whatever its service's type or plan
	// (w6/m640).
	podLabels[execution.LabelPrivateNetwork] = execution.PrivateNetworkSendOnly
	if o.EgressAppID != "" {
		podLabels[LabelEgressAppID] = o.EgressAppID
	}
	// A migration runs inside its service's environment: an isolated one's
	// boundary admits it to that environment's datastores and keeps it from
	// the rest of the workspace, as for the service's own pods.
	if o.Environment != "" {
		podLabels[execution.LabelEnvironment] = o.Environment
	}
	// It carries its service's region, as metadata (w4/m712; no policy
	// selects it since w10/m1020).
	if o.Region != "" {
		podLabels[appv1alpha1.LabelRegion] = o.Region
	}
	var owners []metav1.OwnerReference
	// App owner references are valid only for co-located Jobs. They also bind
	// the policy admission marker to the same App lifetime as the UID label.
	if o.AppUID != "" && o.AppNamespace == o.Namespace {
		owners = []metav1.OwnerReference{{
			APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App",
			Name: o.Name, UID: types.UID(o.AppUID), Controller: new(true),
		}}
	}
	podSpec := corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — the pre-deploy command — tenant code.
		EnableServiceLinks: new(false),
		RestartPolicy:      corev1.RestartPolicyNever,
		Containers:         []corev1.Container{container},
		ImagePullSecrets:   o.ImagePullSecrets,
		Volumes:            o.Volumes,
	}
	execution.HardenPod(&podSpec)
	execution.PlaceOnServingPool(&podSpec, o.ServingPool)
	if o.sharesDisk() {
		placeBesideInstance(&podSpec, o.Name, o.HostUsers)
		podSpec.Containers[0].Resources = spareCapacityResources(o.Resources)
	}
	// A command beside no disk may run on the overflow pool (ADR053 §
	// Overflow onto cpx); a Job the operator does not control keeps off it.
	if len(owners) > 0 {
		execution.TolerateOverflow(&podSpec)
	}

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:            o.jobName(),
			Namespace:       o.Namespace,
			Labels:          labels,
			OwnerReferences: owners,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					// The pod carries the service label so the backend can read the
					// step's logs by selector, plus the generation for traceability.
					Labels: podLabels,
					Annotations: map[string]string{
						"app.bex.co/generation": fmt.Sprintf("%d", o.Generation),
						// The Job never retries its command (a migration that
						// ran halfway may not be safe to run again), so node
						// scale-down waits for it to end, as for a cron run.
						execution.SafeToEvictAnnotation: "false",
					},
				},
				Spec: podSpec,
			},
		},
	}
}

// placeBesideInstance pins a disk-sharing pod to the node the service's own
// instance runs on. A ReadWriteOnce volume mounts a second time only there;
// anywhere else the pod waits on Multi-Attach until the Job's deadline. Only
// the service's instances carry a revision label (Job pods carry the app label
// alone), so the term never matches this pod or a sibling Job's. The pool
// selector HardenPod set is dropped: the instance's node is the one node this
// pod can run on, whatever pool it is in.
func placeBesideInstance(spec *corev1.PodSpec, service string, hostUsers *bool) {
	spec.HostUsers = hostUsers
	spec.NodeSelector = nil
	if spec.Affinity == nil {
		spec.Affinity = &corev1.Affinity{}
	}
	spec.Affinity.PodAffinity = &corev1.PodAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{
			LabelSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{execution.LabelApp: service},
				MatchExpressions: []metav1.LabelSelectorRequirement{{
					Key: appv1alpha1.LabelRevision, Operator: metav1.LabelSelectorOpExists,
				}},
			},
			TopologyKey: corev1.LabelHostname,
		}},
	}
}

// spareCapacityMemory is what a disk-sharing pod reserves of its node's
// memory, as the disk snapshot Job does.
var spareCapacityMemory = resource.MustParse("64Mi")

// spareCapacityResources keeps r's limits and reserves next to nothing. A
// disk-sharing pod can run on one node only, the instance's, and bin-packing
// fills nodes to their last millicores: a pod requesting the tier's full size
// there would wait out its Job's deadline unscheduled, and no autoscaler can
// add room to a node. So it runs on that node's spare capacity, up to the
// tier's limits (the disk snapshot Job's rule, learned the same way). Each
// zero is explicit: an absent request defaults to its limit.
func spareCapacityResources(r corev1.ResourceRequirements) corev1.ResourceRequirements {
	if len(r.Limits) == 0 {
		return r
	}
	requests := make(corev1.ResourceList, len(r.Limits))
	for name := range r.Limits {
		requests[name] = resource.MustParse("0")
	}
	if limit, ok := r.Limits[corev1.ResourceMemory]; ok {
		requests[corev1.ResourceMemory] = spareCapacityMemory
		if limit.Cmp(spareCapacityMemory) < 0 {
			requests[corev1.ResourceMemory] = limit
		}
	}
	return corev1.ResourceRequirements{Limits: r.Limits, Requests: requests}
}

// Ensure creates the pre-deploy Job if it does not already exist, returning the
// current Job either way. Idempotent per revision: a second call for the same
// revision reuses the exact-lifetime Job rather than starting another migration.
func Ensure(ctx context.Context, o Options) (*batchv1.Job, error) {
	if o.AppUID == "" {
		return nil, fmt.Errorf("predeploy: empty App UID")
	}
	identity := execution.ArtifactIdentity{Name: o.Name, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	cur, _, err := execution.EnsureOwnedJob(ctx, o.Client, Job(o), identity, "predeploy")
	return cur, err
}

// Observe reports a Job's pre-deploy state. A Job with neither terminal
// condition is StatePending; FailureMessage explains a StateFailed one.
func Observe(j *batchv1.Job) State {
	switch {
	case execution.JobHasCondition(j, batchv1.JobComplete):
		return StateSucceeded
	case execution.JobHasCondition(j, batchv1.JobFailed):
		return StateFailed
	default:
		return StatePending
	}
}

// FailureMessage explains a failed pre-deploy Job in the service owner's terms
// (w1/m149): the window it ran past, an out-of-memory kill, or the command's
// exit code read from the pod's terminated container. Never the Job
// controller's condition text — "BackoffLimitExceeded" only says a zero-retry
// Job failed once. Image failures name the cause instead of pointing to logs
// for a command that never started. Its own sentences are worded from the
// shared templates, which the dashboard words in its own language (w4/591).
// builds recognizes the platform's own builds, as for PullFailure.
func FailureMessage(ctx context.Context, cl client.Reader, j *batchv1.Job, builds BuildImage) string {
	return wordedFor(j, failureMessage(ctx, cl, j, builds))
}

// isHook reports a Job that runs the initial deploy hook.
func isHook(j *batchv1.Job) bool {
	return j.Labels[LabelStep] == string(StepInitialDeployHook)
}

// hookWording turns a pre-deploy failure sentence into the hook's: the same
// diagnosis names the command that failed, and the hook's output is in the
// deploy's log, not behind a "pre-deploy logs" filter.
var hookWording = strings.NewReplacer(
	"The pre-deploy command", "The initial deploy hook",
	"the pre-deploy command", "the initial deploy hook",
	"; check the pre-deploy logs", "",
	"there are no pre-deploy logs", "it wrote no output",
)

// wordedFor is msg for j's own command: a hook Job's failure names the hook.
func wordedFor(j *batchv1.Job, msg string) string {
	if msg == "" || !isHook(j) {
		return msg
	}
	return hookWording.Replace(msg)
}

func failureMessage(ctx context.Context, cl client.Reader, j *batchv1.Job, builds BuildImage) string {
	// A pod that never got its image never ran the command: no log to point
	// at, and the deadline only measured the pull retries (w8/m44).
	if w, image, _ := pullFailure(ctx, cl, j); w != nil {
		return pullFailureMessage(ctx, w, image, builds, jobCredential(ctx, cl, j))
	}
	if _, w := uncreatedContainer(ctx, cl, j); w != nil {
		logf.FromContext(ctx).Info("a pre-deploy container could not be created", "job", j.Name, "kubelet", w.Message)
		return uncreatedCause + "; the pre-deploy command never ran"
	}
	if execution.JobFailedReason(j) == batchv1.JobReasonDeadlineExceeded {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployWindowExceeded,
			appv1alpha1.DeployReasonParam{Name: "minutes", Value: strconv.Itoa(int(predeployTimeout / time.Minute))})
	}
	if t := terminatedContainer(ctx, cl, j); t != nil {
		exitCode := appv1alpha1.DeployReasonParam{Name: "code", Value: strconv.Itoa(int(t.ExitCode))}
		switch {
		case t.Reason == "StartError":
			return startErrorMessage(t.Message)
		case t.Reason == "OOMKilled":
			return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployOutOfMemory, exitCode)
		case t.ExitCode != 0:
			return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployExited, exitCode)
		}
	}
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployFailed)
}

// StartExecFailure matches runc's exec failure inside a StartError message:
// `exec: "/bin/sh": stat /bin/sh: no such file or directory`. It is the one
// parser for this shape: the controller's crash-loop diagnosis shares it so a
// runc message change updates both call sites at once.
var StartExecFailure = regexp.MustCompile(`exec: "([A-Za-z0-9._/+-]{1,256})": (.*)$`)

// startErrorMessage names the program the runtime could not launch, so the
// owner is not pointed at logs a command that never ran cannot have written.
func startErrorMessage(runtimeMsg string) string {
	m := StartExecFailure.FindStringSubmatch(runtimeMsg)
	if m == nil {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployCouldNotLaunch)
	}
	program, cause := m[1], m[2]
	code := appv1alpha1.DeployReasonPreDeployProgramNotExecuted
	switch {
	case strings.Contains(cause, "no such file or directory"), strings.Contains(cause, "executable file not found"):
		code = appv1alpha1.DeployReasonPreDeployProgramMissing
	case strings.Contains(cause, "permission denied"):
		code = appv1alpha1.DeployReasonPreDeployProgramNotExecutable
	}
	return appv1alpha1.FormatDeployReason(code, appv1alpha1.DeployReasonParam{Name: "program", Value: program})
}

// ImagePullGrace is how long a pod may wait on a permanent image-pull refusal
// (404/401/403) before failing (w8/m44, shared with cron runs in w35/m932).
// The kubelet's first ErrImagePull can be a registry blip; by 90s it has
// retried with back-off, and a tag that does not exist will not appear.
// Waiting out the Job deadline instead only delayed the same verdict behind a
// message about a command that never ran.
const ImagePullGrace = 90 * time.Second

// PullFailure explains a pending pre-deploy Job whose image cannot start.
// Malformed references fail immediately; permanent pull errors wait through
// ImagePullGrace. Transient errors retain the Job and rollout deadlines.
// builds recognizes the platform's own builds, whose failure is worded in
// product terms; nil treats every image as one the user supplied.
func PullFailure(ctx context.Context, cl client.Reader, j *batchv1.Job, now time.Time, builds BuildImage) string {
	w, image, created := pullFailure(ctx, cl, j)
	if !PermanentPullFailure(w, created, now) {
		return ""
	}
	return wordedFor(j, pullFailureMessage(ctx, w, image, builds, jobCredential(ctx, cl, j)))
}

// jobCredential is what j pulls its image with, as the app pod does.
func jobCredential(ctx context.Context, cl client.Reader, j *batchv1.Job) PullCredential {
	return PodCredential(ctx, cl, j.Namespace, j.Spec.Template.Labels[LabelService], j.Spec.Template.Spec.ImagePullSecrets)
}

// ContainerCreateGrace is how long a pre-deploy pod may wait in
// CreateContainerError after it was scheduled before its container is judged
// uncreatable: the same bound a cron run's pull that may pass gets (#731). The
// kubelet's next try may pass — a container starting on a new node before the
// node has its seccomp profile waits like this for some seconds — so the wait
// counts from scheduling, not from the pod's creation. A container in
// CreateContainerConfigError is not judged here: a referenced Secret can
// legitimately arrive while the step waits, as on a rollout, and the Job
// deadline bounds that wait.
const ContainerCreateGrace = 10 * time.Minute

// uncreatedCause is why a container that was pulled cannot be created, in the
// owner's terms and without the kubelet's node-local text — the advice the
// one-off job, cron run and service stall texts carry (#702, #731, #744).
const uncreatedCause = "The image was pulled, but its container could not be created. " +
	"If the image sets a USER, check that the image has that user"

// CreateFailure explains a pending pre-deploy Job whose container the runtime
// cannot create, "" while it still may: past ContainerCreateGrace from the
// pod's scheduling. The command never ran, as for a pull that cannot succeed.
func CreateFailure(ctx context.Context, cl client.Reader, j *batchv1.Job, now time.Time) string {
	pod, w := uncreatedContainer(ctx, cl, j)
	if w == nil {
		return ""
	}
	at := scheduledAt(pod)
	if at.IsZero() || now.Sub(at) < ContainerCreateGrace {
		return ""
	}
	logf.FromContext(ctx).Info("a pre-deploy container could not be created", "job", j.Name, "kubelet", w.Message)
	return wordedFor(j, uncreatedCause+"; the pre-deploy command never ran")
}

// uncreatedContainer is the pre-deploy container's CreateContainerError wait
// on the Job's pod, or nil while it is in any other state.
func uncreatedContainer(ctx context.Context, cl client.Reader, j *batchv1.Job) (*corev1.Pod, *corev1.ContainerStateWaiting) {
	pods := jobPods(ctx, cl, j)
	for i := range pods {
		p := &pods[i]
		for _, cs := range p.Status.ContainerStatuses {
			if w := cs.State.Waiting; cs.Name == containerName && w != nil &&
				w.Reason == appv1alpha1.ReasonCreateContainerError {
				return p, w
			}
		}
	}
	return nil, nil
}

// scheduledAt is when pod was bound to its node, zero when its status does not
// say yet.
func scheduledAt(p *corev1.Pod) time.Time {
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionTrue {
			return c.LastTransitionTime.Time
		}
	}
	return time.Time{}
}

// PermanentPullStatus reports whether a kubelet pull error message names a
// permanent registry refusal (404 not found, 401/403 access or credential
// denied) rather than a transient rate limit, 5xx, network error or bare
// backoff.
func PermanentPullStatus(kubelet string) bool {
	switch kubeletPullStatus(kubelet) {
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return true
	}
	return false
}

// PermanentPullFailure is shared by pre-deploy Jobs, rollout pods and cron
// runs. Malformed references cannot recover through retries. Missing-image and
// denied-auth answers wait through ImagePullGrace; network errors and plain
// backoff cannot shorten the deadline. Docker Hub answers a missing repository
// with "pull access denied, repository does not exist … insufficient_scope"
// rather than a 404, so that vocabulary counts too (w8/131): a fixed tag or
// credential arrives with a new deploy. GHCR answers every missing, private or
// wrong-credential pull with "403 Forbidden" at its token endpoint, so a 403
// (and the "denied:" code) counts the same way (w4/392); rate limits and 5xx
// stay transient.
func PermanentPullFailure(w *corev1.ContainerStateWaiting, created, now time.Time) bool {
	if w == nil {
		return false
	}
	if w.Reason == appv1alpha1.ReasonInvalidImageName {
		return true
	}
	if (w.Reason != "ErrImagePull" && w.Reason != appv1alpha1.ReasonImagePullBackOff) ||
		created.IsZero() || now.Sub(created) < ImagePullGrace {
		return false
	}
	return PermanentPullStatus(w.Message)
}

// BuildImage recognizes an image in the platform's own registry: a build.
// build is its short form, the repository and tag without the registry host
// or digest; ok is false for an image the user supplied. Only the controller
// knows the registry, so it supplies one.
type BuildImage func(image string) (build string, ok bool)

// BuildPullCause is why a pull of the platform's own build failed, in product
// terms, for the rollout's stall text and the pre-deploy plane's verdict
// alike. The kubelet's line only classifies the failure and is never printed:
// it names the cluster-internal registry host, the digest and the runtime's
// error, none of them the owner's to act on. advice is the step a missing
// build needs, since retention removed it and no retry can find it; it is ""
// for any other failure, the platform's own (internalPullFailure), which says
// what to do itself.
func BuildPullCause(build, kubelet string) (cause, advice string) {
	lower := strings.ToLower(kubelet)
	if strings.Contains(lower, "not found") || strings.Contains(lower, "manifest unknown") {
		return fmt.Sprintf("%s: the build this release runs on (%s) is no longer stored, so its image cannot be pulled", appv1alpha1.ImagePullStallWaiting, build),
			"Only a service's recent builds are kept. Deploy the commit again to build it."
	}
	return internalPullFailure(build), ""
}

// Image failures cannot be diagnosed from command logs: the command never ran.
// A build's pull failure reads as the rollout's does; an image the user
// supplied is worded as the Render cause the registry's answer names, as the
// rollout's is (UserPullFailure), or as one fixed sentence when it names none
// (UnnamedPullFailure), with the kubelet's line in the log. The step has
// ended, so a stall text reads as its outcome. cred is what the Job pulls with
// (jobCredential). The tail keeps "the pre-deploy command" for hookWording.
func pullFailureMessage(ctx context.Context, w *corev1.ContainerStateWaiting, image string, builds BuildImage, cred PullCredential) string {
	const neverRan = "; the pre-deploy command never ran"
	if w.Reason == appv1alpha1.ReasonInvalidImageName {
		return "image reference is invalid: " + w.Message + neverRan
	}
	if builds != nil {
		if build, ok := builds(image); ok {
			cause, advice := BuildPullCause(build, w.Message)
			if advice != "" {
				advice = ". " + advice
			}
			return appv1alpha1.TerminalStallText(cause) + neverRan + advice
		}
	}
	if cause, ok := UserPullFailure(image, w.Message, cred); ok {
		return appv1alpha1.TerminalStallText(cause) + neverRan
	}
	logf.FromContext(ctx).Info("an image pull failed with an error that names no cause", "image", image, "kubelet", w.Message)
	return appv1alpha1.TerminalStallText(UnnamedPullFailure(image)) + neverRan
}

// pullFailure is the pre-deploy container's image-pull wait on the Job's pod,
// with the image it waits on and the pod's creation time, or nil when it is
// not waiting on a pull error.
func pullFailure(ctx context.Context, cl client.Reader, j *batchv1.Job) (*corev1.ContainerStateWaiting, string, time.Time) {
	for _, p := range jobPods(ctx, cl, j) {
		for _, cs := range p.Status.ContainerStatuses {
			if w := cs.State.Waiting; cs.Name == containerName && w != nil &&
				(w.Reason == "ErrImagePull" || w.Reason == appv1alpha1.ReasonImagePullBackOff || w.Reason == appv1alpha1.ReasonInvalidImageName) {
				return w, cs.Image, p.CreationTimestamp.Time
			}
		}
	}
	return nil, "", time.Time{}
}

// terminatedContainer is the pre-deploy container's terminated state on the
// Job's pod, or nil when no pod reports one (reaped, or never started). With
// BackoffLimit 0 a Job runs exactly one pod.
func terminatedContainer(ctx context.Context, cl client.Reader, j *batchv1.Job) *corev1.ContainerStateTerminated {
	for _, p := range jobPods(ctx, cl, j) {
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Name == containerName && cs.State.Terminated != nil {
				return cs.State.Terminated
			}
		}
	}
	return nil
}

// Run is what the step's container shows of its command's run (w32/m572):
// when it started, as the kubelet reports it (whole seconds), and how it
// ended. The zero value is a command that has not run, or never will.
type Run struct {
	StartedAt metav1.Time
	// ExitCode is the container's exit status once its command ended on its
	// own or the kernel killed it for memory (OOMKilled); nil while it runs,
	// and for a run the Job's time limit stopped.
	ExitCode  *int32
	OOMKilled bool
}

// ContainerRun reads the Run of the step's container on j's pod. A container
// the runtime could not launch (StartError) never ran its command; one still
// waiting on its image has not started it.
func ContainerRun(ctx context.Context, cl client.Reader, j *batchv1.Job) Run {
	for _, p := range jobPods(ctx, cl, j) {
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Name != containerName {
				continue
			}
			if run := cs.State.Running; run != nil {
				return Run{StartedAt: run.StartedAt}
			}
			t := cs.State.Terminated
			if t == nil || t.Reason == "StartError" || t.StartedAt.IsZero() {
				return Run{}
			}
			out := Run{StartedAt: t.StartedAt}
			if execution.JobFailedReason(j) != batchv1.JobReasonDeadlineExceeded {
				code := t.ExitCode
				out.ExitCode, out.OOMKilled = &code, t.Reason == "OOMKilled"
			}
			return out
		}
	}
	return Run{}
}

// jobPods lists the Job's pods, nil on error.
func jobPods(ctx context.Context, cl client.Reader, j *batchv1.Job) []corev1.Pod {
	var pods corev1.PodList
	// The controller-uid label, not the Job name: a TTL-reaped Job recreated
	// under the same name must never borrow the old run's pod.
	if err := cl.List(ctx, &pods, client.InNamespace(j.Namespace),
		client.MatchingLabels{batchv1.ControllerUidLabel: string(j.UID)}); err != nil {
		return nil
	}
	return pods.Items
}

// CancelSuperseded deletes active (not Complete, not Failed) pre-deploy Jobs for
// the named service EXCEPT keep (the current revision's Job). This is the
// newest-wins policy — a new revision supersedes an older revision's in-flight
// migration — without disturbing the current one. Not-found on delete is
// tolerated (concurrent GC). An initial deploy hook's Job is never superseded:
// a one-time seed stopped halfway is worse than one that finishes, and its
// outcome gates nothing.
//
// appUID scopes the selection to this App's immutable, globally-unique UID
// (round-5 finding 5): the Job name derives from the workspace-local service
// name, so a name-only selector would interrupt (and could replay) a same-named
// App's migration from another lifetime/namespace. Empty appUID degrades to the
// prior name-only behavior.
func CancelSuperseded(ctx context.Context, name, appUID, namespace, keep string, cl client.Client) error {
	sel := client.MatchingLabels{LabelService: name}
	if appUID != "" {
		sel[execution.LabelAppUID] = appUID
	}
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, client.InNamespace(namespace), sel); err != nil {
		return fmt.Errorf("predeploy: list for %s: %w", name, err)
	}
	for i := range jobs.Items {
		j := &jobs.Items[i]
		if j.Name == keep || isHook(j) {
			continue
		}
		if execution.JobFinished(j) {
			continue
		}
		if err := cl.Delete(ctx, j); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("predeploy: cancel %s: %w", j.Name, err)
		}
	}
	return nil
}

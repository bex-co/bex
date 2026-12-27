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
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/placement"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The disk pre-pull (w6/m595, docs/ADR082-persistent-disks.md D3) puts a code
// deploy's new image on the volume's node before Recreate stops the old
// instance, so the new instance's pull is the imagePullPolicy: Always re-check
// alone (under 1 s) instead of a fetch of every new layer (1.0-48.9 s for the
// built images new to their node on production, 2026-11-21 to 2026-11-23).
//
// It is a Job beside the disk holder, on the holder's node: one pod with a
// container per image the new template runs that the running one does not.
// Each container's command is "/", a directory, which no image can execute:
// the kubelet pulls the image and creates the container, runc's exec fails
// ("is a directory"), and the container ends in StartError. So no tenant code
// runs, and the pod ends once every image is on the node. The kubelet posts a
// pod's container states once per sync, after the sync's last pull, so the pod
// reads as pulling until then (measured on the CAPD cluster, t002).
//
// The rollout writes its template once the holder has the volume mounted and
// the pull has ended, failed, or passed diskPrePullBound. The old instance
// serves throughout, so the wait costs the deploy time, not downtime. A
// restart or a plan change keeps every image and starts none, and so does a
// rollout without a hold: the volume then moves, and the new instance may
// start on any node.
//
// When the volume moves (w6/173), the new instance waits on its node for
// Hetzner's detach and attach (25-32 s), and the kubelet pulls its images only
// once the volume is mounted. So once the template is written and the new
// instance is bound to a node other than the volume's, the same Job starts
// there for every image the instance runs, which that node may lack, and the
// pull overlaps the move (prePullOnMove). Nothing waits for it.
//
// When a node is about to be drained (w9/m1194), drain-guard says so on the
// Deployment (placement.MovingFromAnnotation) and holds the drain. The Job then
// runs ahead of the move, on whichever other node the scheduler picks for a pod
// of the instance's size (prePullAheadOfMove), and the old instance serves
// until the pull has ended. On a node a roll has just added, every pod's pull
// queues behind the others', so a pull that starts with the move can outlast
// it.
//
// The operator deletes the Job once the template is written and its pull has
// ended, never while it still pulls: the kubelet serializes pulls, so the new
// instance's pull waits for that one and then finds the layers there, where a
// deletion would cancel it. A move's Job also stays, ended, until the instance
// has the volume.
const (
	diskPrePullPrefix    = "dskpul-"
	diskPrePullComponent = appv1alpha1.ComponentDiskPrePull
	// diskPrePullBound is how long a rollout waits for its pull. The largest
	// pull of a built image new to its node on production took 48.9 s (102
	// such pulls, median 8.2 s, p90 23.7 s; w6/m595), and the kubelet pulls
	// one image at a time, so a pull can also wait behind another. The old
	// instance serves while the rollout waits, and a pull past the bound
	// goes on in the kubelet with the new instance's pull behind it.
	diskPrePullBound = 90 * time.Second
	// diskPrePullPoll is the wait between checks of a pull still running.
	// The pre-pull pod's own events wake the pass when it ends.
	diskPrePullPoll = 5 * time.Second
	// diskPrePullPodBound is how long a pre-pull Job may be without a pod.
	// The Job controller makes it within a second unless the pod is refused:
	// the workspace's pod quota, or the signature webhook on an unsigned
	// image, which refuses the new instance too.
	diskPrePullPodBound = diskHoldMountBound
	// diskPrePullMoveBound is how long after a moving instance's binding its
	// pre-pull may start. Its detach and attach take 25-32 s, so a pass sees
	// the binding well within it. A move's pre-pull that has ended is kept
	// until its instance has the volume, but its TTL reaps it a minute after
	// it ends: within this bound, no pass finds it gone and pulls again.
	diskPrePullMoveBound = time.Duration(diskHolderTTLSeconds) * time.Second
)

// What a held rollout's write waited for (diskPrePullsTotal), moved for a
// pre-pull started on the node a moving volume's new instance is bound to, and
// ahead for one started before the drain that moves the instance.
const (
	diskPrePullPulled  = "pulled"
	diskPrePullFailed  = "failed"
	diskPrePullTimeout = "timeout"
	diskPrePullRefused = "refused"
	diskPrePullMoved   = "moved"
	diskPrePullAhead   = "ahead"
)

var diskPrePullsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "bex_disk_prepulls_total",
	Help: "Disk pre-pulls. A held rollout whose new template runs an image the running one does not counts what the template write waited for: pulled (every new image was on the volume's node), failed (a pull or the pre-pull's pod failed; the instance's own pull reports it), timeout (the pull was still running past its bound and goes on in the kubelet), refused (the pre-pull Job could not be created). moved counts a pre-pull started on the node a moving volume's new instance is bound to, which pulls while the volume detaches and attaches. ahead counts a pre-pull started off a node about to be drained, while the instance still serves there.",
}, []string{"result"})

func init() {
	ctrlmetrics.Registry.MustRegister(diskPrePullsTotal)
}

func diskPrePullName(appName string) string {
	return appv1alpha1.DiskChildName(diskPrePullPrefix, appName)
}

// diskPrePullJob is the Job whose one pod pulls images onto the node affinity
// leaves it, with the pull credentials of template, the pod template being
// rolled, and runs none of them. tier is that template's compute tier, whose
// serving pool the node is in when the tier names one.
//
// It carries template's verify-image label, so the signature webhook refuses
// an unsigned tenant image before any node pulls it, as it does for the
// instance. Like the holder, it carries the App's app label, so the App
// reconciles on its pod's events, and a component label, so no instance
// surface lists it, and never app.bex.co/app-id or the container policy label:
// bex-operator-workloads holds it to the strict container shape.
func diskPrePullJob(app *appv1alpha1.App, tier string, affinity *corev1.Affinity, images []string, template *corev1.PodTemplateSpec, scheme *runtime.Scheme) (*batchv1.Job, error) {
	verify := template.Labels[execution.LabelVerifyImage] == execution.VerifyImageEnabled
	labels := execution.PodLabels(app.Name, string(app.UID), diskPrePullComponent, "", "", verify)
	containers := make([]corev1.Container, len(images))
	for i, image := range images {
		containers[i] = corev1.Container{
			Name:  fmt.Sprintf("pull-%d", i),
			Image: image,
			// A directory: the exec fails in runc's init, after the pull.
			Command: []string{"/"},
			// As the instance pulls: a cached tenant image is still
			// re-checked against the registry's credentials (w4/426).
			ImagePullPolicy: prePullPolicy(template, image),
			Resources:       diskHolderResources(),
			// An explicit non-root user: the kubelet's runAsNonRoot check
			// would otherwise read the image's user and could stop the
			// container before its start (CreateContainerConfigError), and
			// the pod would never end.
			SecurityContext: diskHolderSecurityContext(),
		}
	}
	spec := corev1.PodSpec{
		RestartPolicy:                 corev1.RestartPolicyNever,
		AutomountServiceAccountToken:  new(false),
		EnableServiceLinks:            new(false),
		TerminationGracePeriodSeconds: new(int64(1)),
		ImagePullSecrets:              slices.Clone(template.Spec.ImagePullSecrets),
		Affinity:                      affinity,
		Containers:                    containers,
	}
	execution.TolerateServingPool(&spec, tiers.Compute.ServingPool(tier))
	applyPodSpecServerDefaults(&spec)
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: diskPrePullName(app.Name), Namespace: app.Namespace, Labels: labels},
		Spec: batchv1.JobSpec{
			// One pod, never replaced: a failed pull is a rollout without one.
			BackoffLimit: new(int32(0)),
			// The holder's: a pull still running when the template is written
			// is one the new instance's pull waits for, so the Job's own
			// deadline must not cancel it early.
			ActiveDeadlineSeconds:   new(diskHolderDeadlineSeconds),
			TTLSecondsAfterFinished: new(diskHolderTTLSeconds),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: maps.Clone(labels)},
				Spec:       spec,
			},
		},
	}
	return job, controllerutil.SetControllerReference(app, job, scheme)
}

// prePullPolicy is the policy template's instance pulls image with: Always for
// a tenant's image, IfNotPresent for bex's own helpers. An image the template
// does not name pulls as a tenant's.
func prePullPolicy(template *corev1.PodTemplateSpec, image string) corev1.PullPolicy {
	for _, c := range slices.Concat(template.Spec.InitContainers, template.Spec.Containers) {
		if c.Image == image && c.ImagePullPolicy != "" {
			return c.ImagePullPolicy
		}
	}
	for _, v := range template.Spec.Volumes {
		if v.Image != nil && v.Image.Reference == image && v.Image.PullPolicy != "" {
			return v.Image.PullPolicy
		}
	}
	return tenantImagePullPolicy
}

// diskPrePullImages is the images job pulls, in order.
func diskPrePullImages(job *batchv1.Job) []string {
	images := make([]string, len(job.Spec.Template.Spec.Containers))
	for i, c := range job.Spec.Template.Spec.Containers {
		images[i] = c.Image
	}
	return images
}

// newTemplateImages is every image projected runs that stored does not,
// sorted: what a rollout's new instance pulls that the volume's node may not
// have. A restart or a plan change keeps every image, so it names none.
func newTemplateImages(stored, projected *corev1.PodSpec) []string {
	running := podImages(stored)
	return slices.DeleteFunc(podImages(projected), func(image string) bool { return slices.Contains(running, image) })
}

// podImages is every image spec runs or mounts, once each, sorted. The
// kubelet pulls an image volume's image as it pulls a container's, before the
// pod's containers start (the health-probe helper's, w6/m624).
func podImages(spec *corev1.PodSpec) []string {
	containers := slices.Concat(spec.InitContainers, spec.Containers)
	images := make([]string, 0, len(containers)+len(spec.Volumes))
	for _, c := range containers {
		images = append(images, c.Image)
	}
	for _, v := range spec.Volumes {
		if v.Image != nil {
			images = append(images, v.Image.Reference)
		}
	}
	slices.Sort(images)
	return slices.Compact(images)
}

// prePullState is how far the kubelet is with a pre-pull pod's images.
type prePullState int

const (
	prePullPulling prePullState = iota
	prePullPulled
	prePullFailed
)

// diskPrePullState reads job and its pod (nil before the Job controller has
// made it). A container has its image once it has been created: it reads
// CreateContainerError or CreateContainerConfigError, or it has ended with
// the image resolved (StartError, the normal end). A pull that failed, a pod
// that cannot be scheduled or is deleted, and a Job that ended or never got
// its pod are failures.
func diskPrePullState(job *batchv1.Job, pod *corev1.Pod) prePullState {
	if !job.DeletionTimestamp.IsZero() {
		return prePullFailed
	}
	if pod == nil {
		if execution.JobFinished(job) || jobAge(job) >= diskPrePullPodBound {
			return prePullFailed
		}
		return prePullPulling
	}
	if !pod.DeletionTimestamp.IsZero() || podUnschedulable(pod) {
		return prePullFailed
	}
	pulled := 0
	for _, cs := range pod.Status.ContainerStatuses {
		switch {
		case cs.State.Waiting != nil:
			switch cs.State.Waiting.Reason {
			case "ErrImagePull", imagePullBackOff, reasonInvalidImageName, "ErrImageNeverPull", "RegistryUnavailable", "SignatureValidationFailed":
				return prePullFailed
			case createContainerConfigError, "CreateContainerError":
				pulled++
			}
		case cs.ImageID != "":
			pulled++
		default:
			// Ended or running with no image: killed before its create.
			return prePullFailed
		}
	}
	if pulled == len(pod.Spec.Containers) {
		return prePullPulled
	}
	if podEnded(pod) || execution.JobFinished(job) {
		return prePullFailed
	}
	return prePullPulling
}

// podUnschedulable reports a pod the scheduler could not place: its node
// takes no new pod any more.
func podUnschedulable(pod *corev1.Pod) bool {
	return pod.Spec.NodeName == "" && slices.ContainsFunc(pod.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == corev1.PodReasonUnschedulable
	})
}

// prePullThroughHold is the pre-pull's part of a held rollout's step onto
// node: start the pull of images, the new template's, and wait while it may
// still end within its bound. prePull names what the write waited for.
func (r *AppReconciler) prePullThroughHold(ctx context.Context, app *appv1alpha1.App, tier, node string, prePull *batchv1.Job, pods []corev1.Pod, images []string, template *corev1.PodTemplateSpec) diskHoldStep {
	if len(images) == 0 {
		return diskHoldStep{} // a restart or a plan change: nothing new to pull
	}
	log := logf.FromContext(ctx).WithValues("app", app.Name, "node", node)
	if prePull != nil && !metav1.IsControlledBy(prePull, app) {
		log.Info("a Job of another lifetime of this App has the pre-pull's name; rolling without a pre-pull", "job", prePull.Name)
		return diskHoldStep{prePull: diskPrePullRefused}
	}
	if prePull != nil && (diskJobNode(prePull) != node || !slices.Equal(diskPrePullImages(prePull), images)) {
		// An earlier rollout's, or one on a node the volume left.
		r.endDiskJob(ctx, prePull, "replaced")
		prePull = nil
	}
	if prePull == nil {
		return r.createDiskPrePull(ctx, app, tier, node, images, template)
	}
	switch diskPrePullState(prePull, jobPod(pods, prePull)) {
	case prePullPulled:
		return diskHoldStep{prePull: diskPrePullPulled}
	case prePullFailed:
		log.Info("the pre-pull failed; rolling without it", "job", prePull.Name)
		return diskHoldStep{prePull: diskPrePullFailed}
	}
	age := jobAge(prePull)
	if age >= diskPrePullBound {
		log.Info("the new image is still pulling; rolling on, and the instance's pull waits for it", "bound", diskPrePullBound)
		return diskHoldStep{prePull: diskPrePullTimeout}
	}
	return diskHoldStep{wait: min(diskPrePullPoll, diskPrePullBound-age)}
}

// createDiskPrePull starts app's pre-pull of images on node; the rollout
// waits for it.
func (r *AppReconciler) createDiskPrePull(ctx context.Context, app *appv1alpha1.App, tier, node string, images []string, template *corev1.PodTemplateSpec) diskHoldStep {
	log := logf.FromContext(ctx).WithValues("app", app.Name, "node", node)
	job, err := diskPrePullJob(app, tier, diskNodeAffinity(node), images, template, r.Scheme)
	if err == nil {
		err = r.Create(ctx, job)
	}
	switch {
	case err == nil:
		log.Info("pulling the new image onto the disk's node before the old instance stops", "job", job.Name, "images", images)
		return diskHoldStep{wait: diskHoldPoll}
	case apierrors.IsAlreadyExists(err):
		return diskHoldStep{wait: diskHoldPoll} // the cache has not seen it yet
	default:
		// Quota (count/jobs.batch) or admission: the rollout goes on.
		log.Error(err, "the pre-pull was refused; rolling without it")
		return diskHoldStep{prePull: diskPrePullRefused}
	}
}

// prePullOnMove is the pre-pull's part of a pass that finds a disk-bearing
// App's template written, whose volume is on node from (w6/173). A new
// instance bound to another node and not yet mounted waits there for the
// volume, so the pre-pull starts on that node for every image the instance
// runs, and the pull overlaps the detach and attach. A held rollout's
// pre-pull on the node the volume leaves is ended: nothing starts there.
//
// It reports a move in progress, during which settleDiskPrePull must leave
// the pre-pull: one that has ended stays until the instance has the volume,
// or the next pass would start it again.
func (r *AppReconciler) prePullOnMove(ctx context.Context, app *appv1alpha1.App, tier, from string, prePull *batchv1.Job, stored *appsv1.Deployment, replicas int32) bool {
	if replicas == 0 || from == "" || stored.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType ||
		!mountsDiskClaim(stored.Spec.Template.Spec, app.Name) || deploymentSettled(stored) {
		return false
	}
	log := logf.FromContext(ctx).WithValues("app", app.Name, "from", from)
	instances, err := r.currentInstances(ctx, stored)
	if err != nil {
		log.Error(err, "reading the new instance for the disk pre-pull failed")
		return false
	}
	i := slices.IndexFunc(instances, func(pod *corev1.Pod) bool { return pod.Spec.NodeName != from && !volumesMounted(pod) })
	if i < 0 {
		return false
	}
	instance := instances[i]
	node := instance.Spec.NodeName
	// Every image: the node may lack any of them.
	images := podImages(&stored.Spec.Template.Spec)
	switch {
	case prePull == nil:
	case !metav1.IsControlledBy(prePull, app):
		return true // another lifetime's: left alone
	case diskJobNode(prePull) == node && slices.Equal(diskPrePullImages(prePull), images):
		return true // the move's own, pulling or pulled
	case diskJobNode(prePull) == "" && slices.Equal(diskPrePullImages(prePull), images) && r.prePullRanOn(ctx, prePull, node):
		return true // prePullAheadOfMove's, and the instance followed it
	default:
		r.endDiskJob(ctx, prePull, diskHoldEndMoved)
	}
	if boundFor(instance) >= diskPrePullMoveBound {
		return true
	}
	job, err := diskPrePullJob(app, tier, diskNodeAffinity(node), images, &stored.Spec.Template, r.Scheme)
	r.startMovePrePull(logf.IntoContext(ctx, log.WithValues("to", node)), job, err, diskPrePullMoved)
	return true
}

// startMovePrePull creates job, a moving instance's pre-pull, unless building it
// failed with err, and counts it as result. Nothing depends on it: a refused one
// leaves the instance to pull its images itself.
func (r *AppReconciler) startMovePrePull(ctx context.Context, job *batchv1.Job, err error, result string) {
	log := logf.FromContext(ctx).WithValues("move", result)
	if err == nil {
		err = r.Create(ctx, job)
	}
	switch {
	case err == nil:
		log.Info("pulling the instance's images for its disk's move", "job", job.Name, "images", diskPrePullImages(job))
		diskPrePullsTotal.WithLabelValues(result).Inc()
	case !apierrors.IsAlreadyExists(err):
		// Quota or admission.
		log.Error(err, "the pre-pull for the disk's move was refused")
	}
}

// prePullAheadOfMove is the pre-pull's part of a pass that finds drain-guard's
// notice that node, where the App's instance serves, is about to be drained.
// It starts one pre-pull, on another node, for every image the instance runs,
// and reports that settleDiskPrePull must leave it: drain-guard reads its pod
// to know when to drain, and prePullOnMove, once the next instance is bound, to
// know whether it is where the images are. From then on those two decide.
func (r *AppReconciler) prePullAheadOfMove(ctx context.Context, app *appv1alpha1.App, tier string, prePull *batchv1.Job, stored *appsv1.Deployment, replicas int32) bool {
	node, noticed := placement.ReadMovingFrom(stored.Annotations)
	if node == "" || time.Since(noticed) >= diskHoldMaxAge || replicas == 0 ||
		stored.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType || !mountsDiskClaim(stored.Spec.Template.Spec, app.Name) {
		return false
	}
	log := logf.FromContext(ctx).WithValues("app", app.Name, "from", node)
	instances, err := r.currentInstances(ctx, stored)
	if err != nil {
		log.Error(err, "reading the instance for the disk pre-pull failed")
		return false
	}
	if !slices.ContainsFunc(instances, func(pod *corev1.Pod) bool { return pod.Spec.NodeName == node }) {
		// The move is under way until the next instance has the volume. The
		// Deployment's status can still read settled then, and so hide the
		// move from prePullOnMove.
		return prePull != nil && diskJobNode(prePull) == "" && !slices.ContainsFunc(instances, volumesMounted)
	}
	images := podImages(&stored.Spec.Template.Spec)
	switch {
	case prePull == nil:
	case !metav1.IsControlledBy(prePull, app):
		return true // another lifetime's: left alone
	case diskJobNode(prePull) == "" && slices.Equal(diskPrePullImages(prePull), images):
		return true // this notice's own, pulling or pulled
	default:
		r.endDiskJob(ctx, prePull, diskHoldEndMoved)
	}
	if time.Since(noticed) >= diskPrePullMoveBound {
		// Past the Job's TTL, as in prePullOnMove: an ended one may have been
		// reaped, and none starts again.
		return false
	}
	job, err := diskPrePullAheadJob(app, tier, node, images, &stored.Spec.Template, r.Scheme)
	r.startMovePrePull(logf.IntoContext(ctx, log), job, err, diskPrePullAhead)
	return true
}

// diskPrePullAheadJob is diskPrePullJob for an instance about to leave from,
// whose next node is not known: the scheduler places the pod by the instance's
// own rules and requests anywhere but there, and so where the instance fits.
func diskPrePullAheadJob(app *appv1alpha1.App, tier, from string, images []string, template *corev1.PodTemplateSpec, scheme *runtime.Scheme) (*batchv1.Job, error) {
	job, err := diskPrePullJob(app, tier, awayFromNode(template.Spec.Affinity, from), images, template, scheme)
	if err != nil {
		return nil, err
	}
	spec := &job.Spec.Template.Spec
	spec.NodeSelector = maps.Clone(template.Spec.NodeSelector)
	spec.Tolerations = slices.Clone(template.Spec.Tolerations)
	for _, c := range template.Spec.Containers {
		if c.Name == appContainerName {
			spec.Containers[0].Resources = *c.Resources.DeepCopy()
		}
	}
	return job, nil
}

// awayFromNode is affinity's required node terms, each also excluding node.
func awayFromNode(affinity *corev1.Affinity, node string) *corev1.Affinity {
	terms := []corev1.NodeSelectorTerm{{}}
	if affinity != nil && affinity.NodeAffinity != nil && affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
		terms = affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.DeepCopy().NodeSelectorTerms
	}
	for i := range terms {
		terms[i].MatchFields = append(terms[i].MatchFields, corev1.NodeSelectorRequirement{
			Key: placement.NodeNameField, Operator: corev1.NodeSelectorOpNotIn, Values: []string{node},
		})
	}
	return &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: terms},
	}}
}

// prePullRanOn reports that job's pod is or was on node.
func (r *AppReconciler) prePullRanOn(ctx context.Context, job *batchv1.Job, node string) bool {
	pod, err := r.prePullPod(ctx, job)
	return err == nil && pod != nil && pod.Spec.NodeName == node
}

// prePullPod is the pod of job, a pre-pull, nil while it has none.
func (r *AppReconciler) prePullPod(ctx context.Context, job *batchv1.Job) (*corev1.Pod, error) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels(job.Spec.Template.Labels)); err != nil {
		logf.FromContext(ctx).Error(err, "listing the pre-pull's pod failed", "job", job.Name)
		return nil, err
	}
	return jobPod(pods.Items, job), nil
}

// boundFor is how long ago pod was bound to its node, 0 when its status does
// not say yet.
func boundFor(pod *corev1.Pod) time.Duration {
	at := boundAt(pod)
	if at.IsZero() {
		return 0
	}
	return time.Since(at)
}

// boundAt is when pod was bound to its node, zero when its status does not say
// yet.
func boundAt(pod *corev1.Pod) time.Time {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionTrue {
			return c.LastTransitionTime.Time
		}
	}
	return time.Time{}
}

// settleDiskPrePull ends prePull once its rollout's template is written and
// its pull has ended, and at once when nothing starts on its node any more
// (the service is suspended or its disk detached) or it is older than the
// rollout budget. A pull still running is left to end: the new instance's
// pull waits for it.
func (r *AppReconciler) settleDiskPrePull(ctx context.Context, app *appv1alpha1.App, prePull *batchv1.Job, stored *appsv1.Deployment, replicas int32) {
	if prePull == nil || !metav1.IsControlledBy(prePull, app) || !prePull.DeletionTimestamp.IsZero() {
		return
	}
	switch {
	case replicas == 0 || !mountsDiskClaim(stored.Spec.Template.Spec, app.Name):
		r.endDiskJob(ctx, prePull, diskHoldEndStopped)
		return
	case jobAge(prePull) >= diskHoldMaxAge:
		r.endDiskJob(ctx, prePull, diskHoldEndExpired)
		return
	}
	pod, err := r.prePullPod(ctx, prePull)
	if err == nil && diskPrePullState(prePull, pod) != prePullPulling {
		r.endDiskJob(ctx, prePull, diskHoldEndFinished)
	}
}

// endOwnedDiskPrePull ends prePull when it is this App's.
func (r *AppReconciler) endOwnedDiskPrePull(ctx context.Context, app *appv1alpha1.App, prePull *batchv1.Job, reason string) {
	if prePull != nil && metav1.IsControlledBy(prePull, app) {
		r.endDiskJob(ctx, prePull, reason)
	}
}

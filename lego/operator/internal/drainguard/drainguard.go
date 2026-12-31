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

// Package drainguard keeps single-instance services and active cron runs up
// through node rolls (w1/m186, w35/004). A CAPI drain evicts a one-instance
// App's only pod before its replacement exists, so every roll of the tenant
// pool cost those services their start time, or hours when the replacement
// could not schedule (the 2026-10-24 beancount.io outage, w1/138), and cuts
// active cron runs mid-flight.
//
// drain-guard puts a CAPI pre-drain hook on every guarded Machine. CAPI neither
// cordons nor drains a deleting Machine while a pre-drain hook remains, so on
// deletion drain-guard cordons the node itself, rolls each bex App Deployment
// whose only Ready pods are there (RollingUpdate starts the replacement on
// another node before it retires the old pod), and releases the hook once none
// is left at risk, no active cron run pod remains on the node and the images of
// its disk services are on another (pullahead.go). The hold is bounded so
// neither a replacement that never becomes Ready nor a long-running cron job can
// pin the node.
//
// Cluster Autoscaler removes a node differently: it taints the node, evicts its
// pods itself, and deletes the Machine only once it is empty, so the hook never
// sees them (w1/m187). drain-guard therefore also watches Nodes, and evacuates a
// guarded node as soon as CA marks it, inside the delay CA sleeps between that
// taint and its drain (--node-delete-delay-after-taint).
//
// During a pool's roll it also keeps what a drain moves off the nodes the roll
// will drain next (steer.go, w9/m1194).
//
// The sandbox pool's hold is another kind: a drain ends a sandbox, and nothing
// can move one, so the hold waits hours for them to end (sandboxes.go).
//
// It runs as its own ServiceAccount, never the operator's; an admission policy
// confines its writes to the hook, the cordon, the leaving taint, the
// evacuation annotation and the notice of a disk service's move (pullahead.go)
// (deploy/gitops/base/drain-guard-admission.yaml).
package drainguard

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	"github.com/bex-co/bex/lego/operator/internal/capi"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// HookAnnotation is drain-guard's CAPI pre-drain hook; the value names its
	// owner, as CAPI's hook contract asks.
	HookAnnotation = "pre-drain.delete.hook.machine.cluster.x-k8s.io/" + hookOwner
	hookOwner      = "bex-drain-guard"

	// EvacuatedFromAnnotation rolls an App's pod template off a node. Its value
	// is the node, so applying it again for the same drain changes nothing.
	EvacuatedFromAnnotation = "drain-guard.bex.co/evacuated-from"

	// DefaultMaxHold bounds a hold from the Machine's deletion: long enough for
	// a replacement to pull and start (a new node included) or a short cron run
	// to finish, short enough that neither an unready release nor a long cron
	// run pins the roll.
	DefaultMaxHold = 10 * time.Minute

	// ScaleDownTaint is Cluster Autoscaler's NoSchedule taint on a node it has
	// decided to remove (cluster-autoscaler utils/taints ToBeDeletedTaint).
	ScaleDownTaint = "ToBeDeletedByClusterAutoscaler"

	// appLabel selects an App's pods; its Deployment carries the App's name.
	// appIDLabel marks runtime App pods (Deployment instances and cron runs),
	// excluding execution helper Jobs (pre-deploy, build, one-off AppJob, disk
	// backup/holder/pre-pull) which carry componentLabel and omit appIDLabel.
	// They alias the canonical keys in lego/types.
	appLabel       = appv1alpha1.LabelApp
	appIDLabel     = renderenv.LabelAppID
	componentLabel = appv1alpha1.LabelComponent
	// cnpgClusterLabel and keyValueLabel mark the pods of a Postgres and of a
	// Key Value instance. Neither carries appLabel.
	cnpgClusterLabel = "cnpg.io/cluster"
	keyValueLabel    = appv1alpha1.LabelKeyValue
	// nodeNameField is the pod field selector for the node a pod runs on.
	nodeNameField = "spec.nodeName"
	// recheck paces a held Machine, or a node CA has marked, while its
	// services hand over.
	recheck = 5 * time.Second
)

// Reconciler guards Machines and the nodes CA marks for removal. Machines and
// Workload are the same cluster in production (CAPI manages its own cluster)
// and two in the local mock.
type Reconciler struct {
	Machines client.Client
	Workload client.Client
	// Selector picks the Machines that get the hook (production: the tenant
	// serving pool). A deleting Machine that already carries the hook is held
	// whether or not it still matches.
	Selector labels.Selector
	MaxHold  time.Duration
	// SandboxSelector picks the Machines of the sandbox pool, whose hold waits
	// for the sandboxes there to end, SandboxMaxHold at most. Nil: none.
	SandboxSelector labels.Selector
	SandboxMaxHold  time.Duration
	Now             func() time.Time
	// Events records each hold and release on its Machine.
	Events events.EventRecorder

	// Memory of the Machine controller, which runs one reconcile at a time. A
	// restart forgets it: a hold in progress is announced again, and a pod
	// waits strandedAfter once more.
	holding map[types.UID]bool // Machines whose hold has been announced
	relaxed map[types.UID]bool // deleting Machines whose drain no longer steers
	swept   bool               // LeavingTaint has been checked since the start
}

// SetupWithManager watches Machines through mgr, whose cache must be scoped to
// the Machines' namespace (drain-guard's Role covers only that namespace), and
// the Nodes CA marks for removal through nodes, a cache of the workload cluster.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager, nodes cache.Cache) error {
	if err := ctrl.NewControllerManagedBy(mgr).Named("drain-guard").For(capi.NewMachine()).Complete(r); err != nil {
		return err
	}
	return ctrl.NewControllerManagedBy(mgr).Named("drain-guard-scale-down").
		WatchesRawSource(source.Kind(nodes, &corev1.Node{}, &handler.TypedEnqueueRequestForObject[*corev1.Node]{},
			predicate.NewTypedPredicateFuncs(markedForScaleDown))).
		Complete(reconcile.Func(r.ReconcileNode))
}

func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	m := capi.NewMachine()
	if err := r.Machines.Get(ctx, req.NamespacedName, m); err != nil {
		if apierrors.IsNotFound(err) {
			// Its drain is over, and so is the steering that went with it.
			// Another Machine still draining requeues itself.
			_, err := r.steer(ctx)
			return paced(logf.FromContext(ctx), "steering pods off the leaving nodes", ctrl.Result{}, err)
		}
		return ctrl.Result{}, err
	}
	_, hooked := m.GetAnnotations()[HookAnnotation]
	guarded := r.Selector.Matches(labels.Set(m.GetLabels())) || r.sandboxPool(m)
	if m.GetDeletionTimestamp() != nil {
		if !hooked && !guarded {
			return ctrl.Result{}, nil
		}
		// Steer before the hold starts any replacement, and until the Machine
		// is gone: the drain moves the services the hold does not.
		res := r.steered(ctx)
		if !hooked {
			return res, nil
		}
		held, err := r.hold(ctx, m)
		held, err = paced(logf.FromContext(ctx).WithValues("machine", m.GetName()), "holding the drain", held, err)
		if held.RequeueAfter == 0 {
			held = res
		}
		return held, err
	}
	if guarded != hooked {
		return ctrl.Result{}, r.setHook(ctx, m, guarded)
	}
	if !r.swept {
		return r.steered(ctx), nil
	}
	return ctrl.Result{}, nil
}

// hold keeps a deleting Machine's hook until no App Deployment on its node is
// at risk, no active cron run pod remains on it and no disk service on it still
// has its images being pulled elsewhere, then releases it. On a sandbox node it
// waits for the sandboxes alone (awaitSandboxes).
func (r *Reconciler) hold(ctx context.Context, m *unstructured.Unstructured) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("machine", m.GetName())
	nodeName := capi.NodeOf(m)
	held := r.now().Sub(m.GetDeletionTimestamp().Time)
	release := func(reason, message string) (ctrl.Result, error) {
		if err := r.setHook(ctx, m, false); err != nil {
			return ctrl.Result{}, err
		}
		r.released(logf.IntoContext(ctx, log), m, reason, message, held)
		return ctrl.Result{}, nil
	}

	if nodeName == "" {
		return release(releaseNoNode, "the Machine has no node")
	}
	log = log.WithValues("node", nodeName)
	sandboxes, bound, waitedFor := r.sandboxPool(m), r.MaxHold, r.appsWaitedFor
	if sandboxes {
		bound, waitedFor = r.SandboxMaxHold, r.sandboxesWaitedFor
	}
	if held >= bound {
		message := "the hold reached its bound"
		// What cannot be read is left out: the bound holds without it.
		if names, err := waitedFor(ctx, nodeName); err == nil && len(names) > 0 {
			message += " waiting for " + strings.Join(names, ", ")
		}
		return release(releaseTimeout, message)
	}
	var node corev1.Node
	if err := r.Workload.Get(ctx, client.ObjectKey{Name: nodeName}, &node); err != nil {
		if apierrors.IsNotFound(err) {
			return release(releaseNoNode, "the node is gone")
		}
		return ctrl.Result{}, err
	}
	if !nodeReady(&node) {
		return release(releaseNodeNotReady, "the node is not Ready, so nothing on it is serving")
	}
	if sandboxes {
		waiting, err := r.awaitSandboxes(logf.IntoContext(ctx, log), m, &node)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !waiting {
			return release(releaseReady, "no sandbox runs on the node")
		}
		return ctrl.Result{RequeueAfter: sandboxRecheck}, nil
	}
	r.announce(m, "while its services move")
	if !node.Spec.Unschedulable {
		// Cordon first, so neither a Deployment replacement nor a new cron run
		// lands on the node it leaves. CAPI's own drain would cordon it next
		// anyway.
		if err := r.cordon(logf.IntoContext(ctx, log), &node); err != nil {
			return ctrl.Result{}, err
		}
	}

	onNode, err := r.appPodsOnNode(ctx, nodeName)
	if err != nil {
		return ctrl.Result{}, err
	}
	atRisk, disks, err := r.atRisk(ctx, nodeName, onNode)
	if err != nil {
		return ctrl.Result{}, err
	}
	cronRuns := activeCronRuns(onNode)
	pulling := r.pullsAhead(logf.IntoContext(ctx, log), nodeName, disks)
	if len(atRisk) == 0 && len(cronRuns) == 0 && len(pulling) == 0 {
		return release(releaseReady, "every App on the node has a Ready instance elsewhere and no cron run is active")
	}
	if len(atRisk) > 0 {
		if err := r.evacuate(logf.IntoContext(ctx, log), nodeName, atRisk); err != nil {
			return ctrl.Result{}, err
		}
	}
	if len(cronRuns) > 0 {
		log.V(1).Info("waiting for active cron runs", "pods", cronRuns)
	}
	if len(pulling) > 0 {
		log.V(1).Info("waiting for disk services' images on the nodes they move to", "deployments", pulling)
	}
	return ctrl.Result{RequeueAfter: recheck}, nil
}

func (r *Reconciler) cordon(ctx context.Context, node *corev1.Node) error {
	before := node.DeepCopy()
	node.Spec.Unschedulable = true
	if err := r.Workload.Patch(ctx, node, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("cordon node %s: %w", node.Name, err)
	}
	logf.FromContext(ctx).Info("cordoned the node")
	return nil
}

// appsWaitedFor names the Deployments and cron runs a serving node's hold waits
// for.
func (r *Reconciler) appsWaitedFor(ctx context.Context, node string) ([]string, error) {
	onNode, err := r.appPodsOnNode(ctx, node)
	if err != nil {
		return nil, err
	}
	atRisk, _, err := r.atRisk(ctx, node, onNode)
	if err != nil {
		return nil, err
	}
	waiting := activeCronRuns(onNode)
	for i := range atRisk {
		waiting = append(waiting, atRisk[i].Namespace+"/"+atRisk[i].Name)
	}
	return waiting, nil
}

// steered runs steer and paces the next look while it is steering. A failure is
// logged and retried, never a reason not to hold: without the taint, Cluster
// API's own preference still steers.
func (r *Reconciler) steered(ctx context.Context) ctrl.Result {
	active, err := r.steer(ctx)
	if err != nil {
		logf.FromContext(ctx).Error(err, "steering pods off the leaving nodes")
	} else {
		r.swept = true
	}
	if active || err != nil {
		return ctrl.Result{RequeueAfter: recheck}
	}
	return ctrl.Result{}
}

// announce records the start of m's hold, once, and what ends it.
func (r *Reconciler) announce(m *unstructured.Unstructured, ends string) {
	if r.holding[m.GetUID()] {
		return
	}
	if r.holding == nil {
		r.holding = map[types.UID]bool{}
	}
	r.holding[m.GetUID()] = true
	holdsTotal.Inc()
	r.event(m, corev1.EventTypeNormal, "DrainHeld", "HoldDrain", "holding the drain of node "+capi.NodeOf(m)+" "+ends)
}

// released records the end of m's hold: why, how long it was, and what it
// leaves for the drain to take down.
func (r *Reconciler) released(ctx context.Context, m *unstructured.Unstructured, reason, message string, held time.Duration) {
	log := logf.FromContext(ctx)
	delete(r.holding, m.GetUID())
	releasesTotal.WithLabelValues(reason).Inc()
	holdSeconds.Observe(held.Seconds())
	var left leftToDrain
	if reason == releaseReady || reason == releaseTimeout {
		var err error
		if left, err = r.leftToDrain(ctx, capi.NodeOf(m)); err != nil {
			log.Error(err, "counting what the drain takes down")
		}
		leftToDrainTotal.WithLabelValues(leftDiskService).Add(float64(left.diskServices))
		leftToDrainTotal.WithLabelValues(leftDatastore).Add(float64(left.datastores))
		leftToDrainTotal.WithLabelValues(leftSandbox).Add(float64(left.sandboxes))
	}
	took := held.Round(time.Second).String()
	log.Info("releasing the pre-drain hook: "+message, "reason", reason, "held", took,
		"diskServices", left.diskServices, "datastores", left.datastores, "sandboxes", left.sandboxes)
	eventType := corev1.EventTypeNormal
	if reason == releaseTimeout {
		eventType = corev1.EventTypeWarning
	}
	r.event(m, eventType, "DrainReleased", "ReleaseDrain", fmt.Sprintf("released the drain after %s (%s): %s; left to the drain: %d disk-backed services, %d datastore pods, %d sandboxes",
		took, reason, message, left.diskServices, left.datastores, left.sandboxes))
}

func (r *Reconciler) event(m *unstructured.Unstructured, eventType, reason, action, note string) {
	const maxNote = 1024 // the API server refuses a longer one
	if len(note) > maxNote {
		note = note[:maxNote]
	}
	if r.Events != nil {
		r.Events.Eventf(m, nil, eventType, reason, action, "%s", note)
	}
}

// leftToDrain is what the drain takes down: the instances no hold protects,
// which cannot overlap a replacement, and the sandboxes that outlived theirs.
type leftToDrain struct{ diskServices, datastores, sandboxes int }

func (r *Reconciler) leftToDrain(ctx context.Context, node string) (leftToDrain, error) {
	var left leftToDrain
	pods, err := r.podsOnNode(ctx, node)
	if err != nil {
		return left, err
	}
	for i := range pods {
		pod := &pods[i]
		switch {
		case runningSandbox(pod):
			left.sandboxes++
		case !podReady(pod) || pod.DeletionTimestamp != nil || ownedByJob(pod):
		case pod.Labels[cnpgClusterLabel] != "" || pod.Labels[keyValueLabel] != "":
			left.datastores++
		case pod.Labels[appLabel] != "" && ownedByReplicaSet(pod):
			var dep appsv1.Deployment
			if err := r.Workload.Get(ctx, types.NamespacedName{Namespace: pod.Namespace, Name: pod.Labels[appLabel]}, &dep); err != nil {
				if apierrors.IsNotFound(err) {
					continue
				}
				return left, err
			}
			if dep.Spec.Strategy.Type == appsv1.RecreateDeploymentStrategyType {
				left.diskServices++
			}
		}
	}
	return left, nil
}

// ReconcileNode hands the at-risk Apps off a guarded node CA has marked for
// removal. There is no hook to hold: CA drains on its own clock, so drain-guard
// only starts the replacements and rechecks until none is left at risk. CA's
// taint is NoSchedule, so no cordon is needed and no replacement lands here.
func (r *Reconciler) ReconcileNode(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("node", req.Name)
	res, err := r.handOver(logf.IntoContext(ctx, log), req.Name)
	return paced(log, "handing over before the scale-down", res, err)
}

// paced turns a hand-over error into a retry at recheck's steady pace instead
// of controller-runtime's growing backoff: a failing API must never carry a
// hold past MaxHold, nor a hand-over past CA's delay.
func paced(log logr.Logger, msg string, res ctrl.Result, err error) (ctrl.Result, error) {
	if err != nil {
		log.Error(err, msg)
		return ctrl.Result{RequeueAfter: recheck}, nil
	}
	return res, nil
}

func (r *Reconciler) handOver(ctx context.Context, nodeName string) (ctrl.Result, error) {
	var node corev1.Node
	if err := r.Workload.Get(ctx, client.ObjectKey{Name: nodeName}, &node); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !markedForScaleDown(&node) || !nodeReady(&node) {
		return ctrl.Result{}, nil
	}
	if guarded, err := r.guardsNode(ctx, nodeName); err != nil || !guarded {
		return ctrl.Result{}, err
	}
	onNode, err := r.appPodsOnNode(ctx, nodeName)
	if err != nil {
		return ctrl.Result{}, err
	}
	atRisk, _, err := r.atRisk(ctx, nodeName, onNode)
	if err != nil || len(atRisk) == 0 {
		return ctrl.Result{}, err
	}
	if err := r.evacuate(ctx, nodeName, atRisk); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: recheck}, nil
}

// guardsNode reports whether node belongs to a guarded Machine, so the
// Machine selector stays the pool's only definition.
func (r *Reconciler) guardsNode(ctx context.Context, node string) (bool, error) {
	machines := capi.NewMachineList()
	if err := r.Machines.List(ctx, machines, client.MatchingLabelsSelector{Selector: r.Selector}); err != nil {
		return false, fmt.Errorf("list guarded Machines: %w", err)
	}
	return slices.ContainsFunc(machines.Items, func(m unstructured.Unstructured) bool { return capi.NodeOf(&m) == node }), nil
}

// evacuate rolls each at-risk App whose rollout has finished off node. One
// already handing over, or mid-rollout, is left alone: a rollout's new pods
// avoid the unschedulable node by themselves. A pod placed there before the node
// became unschedulable is not moved; the bound (or CA's delay) ends that wait.
func (r *Reconciler) evacuate(ctx context.Context, node string, atRisk []appsv1.Deployment) error {
	log := logf.FromContext(ctx)
	waiting := make([]string, 0, len(atRisk))
	for i := range atRisk {
		dep := &atRisk[i]
		waiting = append(waiting, dep.Namespace+"/"+dep.Name)
		if dep.Spec.Template.Annotations[EvacuatedFromAnnotation] == node || !rolledOut(dep) {
			continue
		}
		before := dep.DeepCopy()
		metav1.SetMetaDataAnnotation(&dep.Spec.Template.ObjectMeta, EvacuatedFromAnnotation, node)
		if err := r.Workload.Patch(ctx, dep, client.MergeFrom(before)); err != nil {
			return fmt.Errorf("evacuate %s/%s: %w", dep.Namespace, dep.Name, err)
		}
		log.Info("starting a replacement off the node", "deployment", dep.Namespace+"/"+dep.Name)
	}
	log.V(1).Info("waiting for replacements", "apps", waiting)
	return nil
}

func (r *Reconciler) appPodsOnNode(ctx context.Context, node string) ([]corev1.Pod, error) {
	return r.podsOnNode(ctx, node, client.HasLabels{appLabel})
}

func (r *Reconciler) podsOnNode(ctx context.Context, node string, opts ...client.ListOption) ([]corev1.Pod, error) {
	var onNode corev1.PodList
	if err := r.Workload.List(ctx, &onNode, append(opts, client.MatchingFields{nodeNameField: node})...); err != nil {
		return nil, fmt.Errorf("list pods on node %s: %w", node, err)
	}
	return onNode.Items, nil
}

// atRisk returns the App Deployments with a Ready pod on node and no Ready pod
// on any other node: the services a drain of node would take down. A Recreate
// Deployment (a persistent disk, ADR082) cannot overlap two pods, so it is left
// to the drain and returned in disks: the hold waits only for its images
// (pullahead.go). Only an App's ReplicaSet pods serve it: Job pods (cron runs,
// pre-deploy, backups) carry the same label and count neither on the node nor
// elsewhere.
func (r *Reconciler) atRisk(ctx context.Context, node string, onNode []corev1.Pod) (atRisk, disks []appsv1.Deployment, err error) {
	seen := map[types.NamespacedName]bool{}
	for i := range onNode {
		pod := &onNode[i]
		key := types.NamespacedName{Namespace: pod.Namespace, Name: pod.Labels[appLabel]}
		if seen[key] || !serving(pod) {
			continue
		}
		seen[key] = true
		var dep appsv1.Deployment
		if err := r.Workload.Get(ctx, key, &dep); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return nil, nil, err
		}
		if dep.Spec.Selector == nil || dep.Spec.Selector.MatchLabels[appLabel] != key.Name {
			continue
		}
		if dep.Spec.Strategy.Type == appsv1.RecreateDeploymentStrategyType {
			disks = append(disks, dep)
			continue
		}
		var pods corev1.PodList
		if err := r.Workload.List(ctx, &pods, client.InNamespace(key.Namespace), client.MatchingLabels{appLabel: key.Name}); err != nil {
			return nil, nil, fmt.Errorf("list pods of %s: %w", key, err)
		}
		if !slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool { return p.Spec.NodeName != node && serving(&p) }) {
			atRisk = append(atRisk, dep)
		}
	}
	return atRisk, disks, nil
}

// setHook adds or removes the pre-drain hook annotation.
func (r *Reconciler) setHook(ctx context.Context, m *unstructured.Unstructured, on bool) error {
	return setMachineHook(ctx, r.Machines, m, HookAnnotation, on)
}

// setMachineHook adds or removes one of drain-guard's hook annotations. The
// patch is raw: a merge patch computed from an unstructured Machine whose last
// annotation goes would send annotations: null rather than removing just this
// key.
func setMachineHook(ctx context.Context, machines client.Client, m *unstructured.Unstructured, hook string, on bool) error {
	value := "null"
	if on {
		value = `"` + hookOwner + `"`
	}
	patch := []byte(`{"metadata":{"annotations":{"` + hook + `":` + value + `}}}`)
	if err := machines.Patch(ctx, m, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return client.IgnoreNotFound(err)
	}
	return nil
}

func (r *Reconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// rolledOut reports a Deployment whose every replica runs its current template.
func rolledOut(dep *appsv1.Deployment) bool {
	want := int32(1)
	if dep.Spec.Replicas != nil {
		want = *dep.Spec.Replicas
	}
	return dep.Status.ObservedGeneration >= dep.Generation && dep.Status.UpdatedReplicas == want && dep.Status.Replicas == want
}

// serving is an App instance that answers traffic and is not on its way out.
func serving(pod *corev1.Pod) bool {
	return pod.DeletionTimestamp == nil && ownedByReplicaSet(pod) && podReady(pod)
}

func podReady(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

func ownedByReplicaSet(pod *corev1.Pod) bool {
	owner := metav1.GetControllerOf(pod)
	return owner != nil && owner.Kind == "ReplicaSet"
}

func activeCronRuns(onNode []corev1.Pod) []string {
	var pods []string
	for i := range onNode {
		if ActiveCronRunPod(&onNode[i]) {
			pods = append(pods, onNode[i].Namespace+"/"+onNode[i].Name)
		}
	}
	return pods
}

// ActiveCronRunPod reports a scheduled or manual cron run pod that is still in
// flight (Pending or Running, not deleting). Cron run pods are controlled by a
// batch/v1 Job and carry app.bex.co/app and bex.co/app-id with no
// app.bex.co/component; execution helper Jobs (pre-deploy, build, publish,
// one-off AppJob, disk backup/holder/pre-pull) carry app.bex.co/component and
// omit bex.co/app-id, so they are excluded.
func ActiveCronRunPod(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil || !ownedByJob(pod) {
		return false
	}
	if pod.Labels[appLabel] == "" || pod.Labels[appIDLabel] == "" || pod.Labels[componentLabel] != "" {
		return false
	}
	switch pod.Status.Phase {
	case corev1.PodSucceeded, corev1.PodFailed, corev1.PodUnknown:
		return false
	default:
		return true
	}
}

func ownedByJob(pod *corev1.Pod) bool {
	owner := metav1.GetControllerOf(pod)
	return owner != nil && owner.Kind == "Job" && owner.APIVersion == batchv1.SchemeGroupVersion.String()
}

func markedForScaleDown(node *corev1.Node) bool { return hasTaint(node, ScaleDownTaint) }

func nodeReady(node *corev1.Node) bool { return capi.ReadyStatus(node) == corev1.ConditionTrue }

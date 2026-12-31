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

package drainguard

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/operator/internal/apiserverhandoff"
	"github.com/bex-co/bex/lego/operator/internal/capi"
	"github.com/bex-co/bex/lego/operator/internal/placement"
)

// drainGuardUser is the identity the admission policy confines.
const drainGuardUser = "system:serviceaccount:bex-system:bex-drain-guard"

// TestAdmissionPolicyConfinesDrainGuard runs the production policy
// (deploy/gitops/base/drain-guard-admission.yaml) in a real API server. The
// identity holds cluster-admin here, so every denial below is the policy's,
// not RBAC's: drain-guard may set or clear its own hook, cordon a node outside
// the control plane, and mark an App for evacuation, and nothing else.
func TestAdmissionPolicyConfinesDrainGuard(t *testing.T) {
	env := &envtest.Environment{BinaryAssetsDirectory: envtestAssets(t), CRDs: []*apiextensionsv1.CustomResourceDefinition{machineCRD()}}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	ctx := context.Background()
	admin, err := client.New(cfg, client.Options{Scheme: testScheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	applyPolicy(ctx, t, admin)
	must(t, admin.Create(ctx, &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "drain-guard-test-admin"},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "cluster-admin"},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: drainGuardUser}},
	}))

	// Fixtures, created as admin.
	must(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: capiNS}}))
	must(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: tenantNS}}))
	plain, hookedM := testMachine("plain", false), testMachine("hooked", true)
	must(t, admin.Create(ctx, plain))
	must(t, admin.Create(ctx, hookedM))
	nodeA := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: doomed}}
	must(t, admin.Create(ctx, nodeA))
	// w9/m1192: the leaving control-plane node the hand-off asks to stop its
	// API server (cordoned by its drain), the same node not yet cordoned, one
	// already asked, and a cordoned worker.
	cpLabels := map[string]string{"node-role.kubernetes.io/control-plane": ""}
	cpCordoned := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cp-leaving", Labels: cpLabels}, Spec: corev1.NodeSpec{Unschedulable: true}}
	cpServing := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cp-serving", Labels: cpLabels}}
	cpAsked := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cp-asked", Labels: cpLabels,
		Annotations: map[string]string{apiserverhandoff.StopAnnotation: "2026-12-11T08:59:00Z"}}, Spec: corev1.NodeSpec{Unschedulable: true}}
	workerCordoned := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker-cordoned"}, Spec: corev1.NodeSpec{Unschedulable: true}}
	for _, n := range []*corev1.Node{cpCordoned, cpServing, cpAsked, workerCordoned} {
		must(t, admin.Create(ctx, n))
	}
	// w9/m1194: a node of an outgoing MachineSet, one drain-guard has marked
	// leaving, and one it marked before Cluster API lifted its own taint.
	leavingTaint := corev1.Taint{Key: LeavingTaint, Effect: corev1.TaintEffectNoSchedule}
	outgoing := outdated(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "outgoing"}})
	marked := outdated(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "marked"}})
	marked.Spec.Taints = append(marked.Spec.Taints, leavingTaint)
	rolledBack := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "rolled-back"}, Spec: corev1.NodeSpec{Taints: []corev1.Taint{leavingTaint}}}
	for _, n := range []*corev1.Node{outgoing, marked, rolledBack} {
		must(t, admin.Create(ctx, n))
	}
	handoffM := testMachine("handoff", false)
	controlPlane(handoffM)
	withHandoffHook(handoffM)
	must(t, admin.Create(ctx, handoffM))
	dep := deployment("web", 0, appsv1.RollingUpdateDeploymentStrategyType)
	dep.ObjectMeta = metav1.ObjectMeta{Namespace: tenantNS, Name: "web"}
	dep.Status = appsv1.DeploymentStatus{}
	dep.Spec.Template.Labels = map[string]string{appLabel: "web"}
	dep.Spec.Template.Spec.Containers = []corev1.Container{{Name: "app", Image: "example.invalid/app:1"}}
	must(t, admin.Create(ctx, dep))
	// A Deployment that is not an App's: its selector has no app.bex.co/app
	// label, so drain-guard never evacuates it and the policy must not let it.
	infra := dep.DeepCopy()
	infra.ObjectMeta = metav1.ObjectMeta{Namespace: tenantNS, Name: "infra"}
	infra.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{"component": "infra"}}
	infra.Spec.Template.Labels = map[string]string{"component": "infra"}
	must(t, admin.Create(ctx, infra))

	impersonated := rest.CopyConfig(cfg)
	impersonated.Impersonate = rest.ImpersonationConfig{UserName: drainGuardUser}
	guard, err := client.New(impersonated, client.Options{Scheme: testScheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	merge := func(obj client.Object, patch string) func() error {
		return func() error {
			return guard.Patch(ctx, obj, client.RawPatch(types.MergePatchType, []byte(patch)), client.DryRunAll)
		}
	}
	annotation := func(key, value string) string {
		return `{"metadata":{"annotations":{"` + key + `":` + value + `}}}`
	}
	// templateMetadata patches one field of the pod template's own metadata.
	templateMetadata := func(field string) string {
		return `{"spec":{"template":{"metadata":{` + field + `}}}}`
	}
	templateAnnotation := func(key, value string) string {
		return `{"spec":{"template":{"metadata":{"annotations":{"` + key + `":"` + value + `"}}}}}`
	}

	// changeNode writes change over the node as the API server holds it: its
	// own admission taints a node at creation.
	changeNode := func(n *corev1.Node, change func(*corev1.Node)) func() error {
		return func() error {
			live := &corev1.Node{}
			if err := admin.Get(ctx, client.ObjectKeyFromObject(n), live); err != nil {
				return err
			}
			before := live.DeepCopy()
			change(live)
			return guard.Patch(ctx, live, client.MergeFrom(before), client.DryRunAll)
		}
	}
	addTaint := func(key string, effect corev1.TaintEffect) func(*corev1.Node) {
		return func(n *corev1.Node) {
			n.Spec.Taints = append(n.Spec.Taints, corev1.Taint{Key: key, Effect: effect})
		}
	}
	markLeaving := addTaint(LeavingTaint, corev1.TaintEffectNoSchedule)
	clearLeaving := func(n *corev1.Node) { n.Spec.Taints = withoutTaint(n.Spec.Taints, LeavingTaint) }

	// The policy compiles asynchronously; wait until it denies a write.
	waitDenied(t, merge(nodeA, `{"metadata":{"labels":{"bex.co/pool":"platform"}}}`))

	cases := []struct {
		name  string
		allow bool
		write func() error
	}{
		{"machine: add its own hook", true, merge(plain, annotation(HookAnnotation, `"`+hookOwner+`"`))},
		{"machine: clear its own hook", true, merge(hookedM, annotation(HookAnnotation, "null"))},
		{"machine: hook with another owner", false, merge(plain, annotation(HookAnnotation, `"someone-else"`))},
		{"machine: another owner's hook", false, merge(plain, annotation("pre-drain.delete.hook.machine.cluster.x-k8s.io/other", `"x"`))},
		{"machine: any other annotation", false, merge(plain, annotation("x", `"y"`))},
		{"machine: a label", false, merge(plain, `{"metadata":{"labels":{"x":"y"}}}`)},
		{"machine: a spec field", false, merge(plain, `{"spec":{"clusterName":"other"}}`)},
		{"machine: delete", false, func() error { return guard.Delete(ctx, plain, client.DryRunAll) }},
		{"machine: add its own hand-off hook", true, merge(plain, annotation(HandoffHookAnnotation, `"`+hookOwner+`"`))},
		{"machine: clear its own hand-off hook", true, merge(handoffM, annotation(HandoffHookAnnotation, "null"))},
		{"machine: hand-off hook with another owner", false, merge(plain, annotation(HandoffHookAnnotation, `"someone-else"`))},
		{"machine: KCP's pre-terminate hook", false, merge(handoffM, annotation("pre-terminate.delete.hook.machine.cluster.x-k8s.io/kcp-cleanup", "null"))},
		{"node: ask a leaving control-plane node to stop its API server", true, merge(cpCordoned, annotation(apiserverhandoff.StopAnnotation, `"2026-12-11T08:59:00Z"`))},
		{"node: ask a control-plane node that is not cordoned", false, merge(cpServing, annotation(apiserverhandoff.StopAnnotation, `"2026-12-11T08:59:00Z"`))},
		{"node: ask a worker", false, merge(workerCordoned, annotation(apiserverhandoff.StopAnnotation, `"2026-12-11T08:59:00Z"`))},
		{"node: a request that is not a time", false, merge(cpCordoned, annotation(apiserverhandoff.StopAnnotation, `"yes"`))},
		{"node: change a request", false, merge(cpAsked, annotation(apiserverhandoff.StopAnnotation, `"2026-12-11T09:30:00Z"`))},
		{"node: withdraw a request", false, merge(cpAsked, annotation(apiserverhandoff.StopAnnotation, "null"))},
		{"node: a request plus another annotation", false, merge(cpCordoned, `{"metadata":{"annotations":{"`+apiserverhandoff.StopAnnotation+`":"2026-12-11T08:59:00Z","x":"y"}}}`)},
		{"node: a request plus an uncordon", false, merge(cpCordoned, `{"metadata":{"annotations":{"`+apiserverhandoff.StopAnnotation+`":"2026-12-11T08:59:00Z"}},"spec":{"unschedulable":false}}`)},
		{"node: cordon", true, merge(nodeA, `{"spec":{"unschedulable":true}}`)},
		{"node: cordon a control-plane node", false, merge(cpServing, `{"spec":{"unschedulable":true}}`)},
		{"node: uncordon", false, merge(nodeA, `{"spec":{"unschedulable":false}}`)},
		{"node: cordon plus a label", false, merge(nodeA, `{"metadata":{"labels":{"x":"y"}},"spec":{"unschedulable":true}}`)},
		{"node: cordon plus a taint", false, merge(nodeA, `{"spec":{"unschedulable":true,"taints":[{"key":"x","effect":"NoSchedule"}]}}`)},
		{"node: mark one of an outgoing MachineSet leaving", true, changeNode(outgoing, markLeaving)},
		{"node: clear its leaving mark", true, changeNode(marked, clearLeaving)},
		{"node: clear its leaving mark after a rollback", true, changeNode(rolledBack, clearLeaving)},
		{"node: mark a node nothing replaces leaving", false, changeNode(nodeA, markLeaving)},
		{"node: a leaving mark that evicts", false, changeNode(outgoing, addTaint(LeavingTaint, corev1.TaintEffectNoExecute))},
		{"node: a leaving mark with a value", false, changeNode(outgoing, func(n *corev1.Node) {
			markLeaving(n)
			n.Spec.Taints[len(n.Spec.Taints)-1].Value = "x"
		})},
		{"node: another taint on an outgoing node", false, changeNode(outgoing, addTaint("x", corev1.TaintEffectNoSchedule))},
		{"node: Cluster API's taint removed with the mark", false, changeNode(marked, func(n *corev1.Node) {
			clearLeaving(n)
			n.Spec.Taints = withoutTaint(n.Spec.Taints, OutdatedRevisionTaint)
		})},
		{"node: the mark plus a cordon", false, changeNode(outgoing, func(n *corev1.Node) { markLeaving(n); n.Spec.Unschedulable = true })},
		{"node: the mark plus a label", false, changeNode(outgoing, func(n *corev1.Node) { markLeaving(n); n.Labels = map[string]string{"x": "y"} })},
		{"node: an annotation", false, merge(nodeA, annotation("x", `"y"`))},
		{"node: delete", false, func() error { return guard.Delete(ctx, nodeA, client.DryRunAll) }},
		{"deployment: evacuation annotation", true, merge(dep, templateAnnotation(EvacuatedFromAnnotation, doomed))},
		{"deployment: evacuation to a non-node value", false, merge(dep, templateAnnotation(EvacuatedFromAnnotation, "Not A Node!"))},
		{"deployment: another template annotation", false, merge(dep, templateAnnotation("kubectl.kubernetes.io/restartedAt", "now"))},
		{"deployment: replicas", false, merge(dep, `{"spec":{"replicas":3}}`)},
		{"deployment: image", false, merge(dep, `{"spec":{"template":{"spec":{"containers":[{"name":"app","image":"evil:1"}]}}}}`)},
		{"deployment: an annotation", false, merge(dep, annotation("x", `"y"`))},
		{"deployment: the notice of a move", true, merge(dep, annotation(placement.MovingFromAnnotation, `"`+placement.MovingFrom(doomed, deletedAt)+`"`))},
		{"deployment: a notice of a move that names no time", false, merge(dep, annotation(placement.MovingFromAnnotation, `"`+doomed+`"`))},
		{"deployment: the notice of a move plus another annotation", false, merge(dep, `{"metadata":{"annotations":{"`+placement.MovingFromAnnotation+`":"`+placement.MovingFrom(doomed, deletedAt)+`","x":"y"}}}`)},
		{"deployment: the notice of a move on a Deployment that is not an App's", false, merge(infra, annotation(placement.MovingFromAnnotation, `"`+placement.MovingFrom(doomed, deletedAt)+`"`))},
		{"deployment: a template finalizer", false, merge(dep, templateMetadata(`"finalizers":["bex.co/hold"]`))},
		{"deployment: a template owner reference", false, merge(dep, templateMetadata(`"ownerReferences":[{"apiVersion":"v1","kind":"ConfigMap","name":"x","uid":"11111111-1111-1111-1111-111111111111"}]`))},
		{"deployment: a template generateName", false, merge(dep, templateMetadata(`"generateName":"web-"`))},
		{"deployment: a template name", false, merge(dep, templateMetadata(`"name":"web"`))},
		{"deployment: a template namespace", false, merge(dep, templateMetadata(`"namespace":"`+tenantNS+`"`))},
		{"deployment: the evacuation annotation on a Deployment that is not an App's", false, merge(infra, templateAnnotation(EvacuatedFromAnnotation, doomed))},
		{"deployment: create", false, func() error {
			other := dep.DeepCopy()
			other.ObjectMeta = metav1.ObjectMeta{Namespace: tenantNS, Name: "other"}
			return guard.Create(ctx, other, client.DryRunAll)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.write()
			switch {
			case tc.allow && err != nil:
				t.Fatalf("denied, want allowed: %v", err)
			case !tc.allow && err == nil:
				t.Fatal("allowed, want denied by the policy")
			case !tc.allow && !deniedByPolicy(err):
				t.Fatalf("denied, but not by the drain-guard policy: %v", err)
			}
		})
	}

	// drain-guard's own code, not a hand-written patch, passes the policy: it
	// evacuates an App's Deployment off the node by setting the template
	// annotation, with the identity the policy confines.
	live := &appsv1.Deployment{}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(dep), live))
	live.Status = appsv1.DeploymentStatus{ObservedGeneration: live.Generation, Replicas: 0, UpdatedReplicas: 0}
	if err := (&Reconciler{Workload: guard}).evacuate(ctx, doomed, []appsv1.Deployment{*live}); err != nil {
		t.Fatalf("evacuate: %v", err)
	}
	evacuated := &appsv1.Deployment{}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(dep), evacuated))
	if got := evacuated.Spec.Template.Annotations[EvacuatedFromAnnotation]; got != doomed {
		t.Fatalf("after evacuate the template annotation = %q, want %q", got, doomed)
	}

	// So do its own marking of an outgoing node and its notice of a disk
	// service's move (w9/m1194).
	checkRollWritesPass(ctx, t, admin, guard, outgoing, dep.Spec.Template)

	// drain-guard's own hand-off request passes the policy too (w9/m1192).
	liveNode := &corev1.Node{}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(cpCordoned), liveNode))
	askedAt := time.Date(2026, 12, 11, 8, 59, 0, 0, time.UTC)
	if _, err := (&HandoffReconciler{Workload: guard, Now: func() time.Time { return askedAt }}).ask(ctx, liveNode); err != nil {
		t.Fatalf("ask: %v", err)
	}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(cpCordoned), liveNode))
	if got := liveNode.Annotations[apiserverhandoff.StopAnnotation]; got != askedAt.Format(time.RFC3339) {
		t.Fatalf("after ask the stop request = %q, want %q", got, askedAt.Format(time.RFC3339))
	}

	// The policy confines only drain-guard: another identity may still label.
	if err := admin.Patch(ctx, nodeA, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"labels":{"x":"y"}}}`)), client.DryRunAll); err != nil {
		t.Fatalf("the policy denied another identity: %v", err)
	}

	// w35/004: drain-guard's own Reconcile holds a deleting Machine's pre-drain
	// hook for an active cron run pod under the production admission policy
	// (cordon + hold + release once terminal, and release at MaxHold), using
	// kube-apiserver's native spec.nodeName field selector.
	t.Run("cron run hold and release under admission", func(t *testing.T) {
		cronNode := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cron-node"}}
		must(t, admin.Create(ctx, cronNode))
		cronNode.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
		must(t, admin.Status().Update(ctx, cronNode))

		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Namespace: tenantNS, Name: "nightly-run-1"},
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers:    []corev1.Container{{Name: "app", Image: "example.invalid/cron:1"}},
					},
				},
			},
		}
		must(t, admin.Create(ctx, job))

		runPod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:       tenantNS,
				Name:            "nightly-run-1-pod",
				Labels:          map[string]string{appLabel: "nightly", appIDLabel: "crn-nightly"},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(job, batchv1.SchemeGroupVersion.WithKind("Job"))},
			},
			Spec: corev1.PodSpec{
				NodeName:      cronNode.Name,
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: "app", Image: "example.invalid/cron:1"}},
			},
		}
		must(t, admin.Create(ctx, runPod))
		runPod.Status.Phase = corev1.PodRunning
		must(t, admin.Status().Update(ctx, runPod))

		createDeletingMachine := func(name string) *unstructured.Unstructured {
			m := testMachine(name, true)
			m.SetFinalizers([]string{"machine.cluster.x-k8s.io"})
			must(t, admin.Create(ctx, m))
			_ = unstructured.SetNestedField(m.Object, cronNode.Name, "status", "nodeRef", "name")
			must(t, admin.Status().Update(ctx, m))
			must(t, admin.Delete(ctx, m))
			liveM := capi.NewMachine()
			must(t, admin.Get(ctx, types.NamespacedName{Namespace: capiNS, Name: name}, liveM))
			return liveM
		}

		cronM := createDeletingMachine("cron-hold")
		now := cronM.GetDeletionTimestamp().Add(time.Minute)
		r := &Reconciler{
			Machines: guard,
			Workload: guard,
			Selector: labels.SelectorFromSet(labels.Set{"nodepool": "bex-tenant-0"}),
			MaxHold:  DefaultMaxHold,
			Now:      func() time.Time { return now },
		}
		req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: cronM.GetName()}}

		res, err := r.Reconcile(ctx, req)
		if err != nil {
			t.Fatalf("reconcile while cron run active: %v", err)
		}
		if res.RequeueAfter != recheck {
			t.Fatalf("requeue = %v, want %v while cron run is Running", res.RequeueAfter, recheck)
		}
		var gotNode corev1.Node
		must(t, admin.Get(ctx, types.NamespacedName{Name: cronNode.Name}, &gotNode))
		if !gotNode.Spec.Unschedulable {
			t.Fatal("cron-node was not cordoned while holding for active cron run")
		}
		gotM := capi.NewMachine()
		must(t, admin.Get(ctx, req.NamespacedName, gotM))
		if _, ok := gotM.GetAnnotations()[HookAnnotation]; !ok {
			t.Fatal("pre-drain hook was released while cron run was Running")
		}

		// Transition the cron run pod to Succeeded: drain-guard releases the hook.
		must(t, admin.Get(ctx, client.ObjectKeyFromObject(runPod), runPod))
		runPod.Status.Phase = corev1.PodSucceeded
		must(t, admin.Status().Update(ctx, runPod))
		res, err = r.Reconcile(ctx, req)
		if err != nil {
			t.Fatalf("reconcile after cron run succeeded: %v", err)
		}
		if res.RequeueAfter != 0 {
			t.Fatalf("requeue = %v after cron run succeeded, want 0", res.RequeueAfter)
		}
		gotM = capi.NewMachine()
		must(t, admin.Get(ctx, req.NamespacedName, gotM))
		if _, ok := gotM.GetAnnotations()[HookAnnotation]; ok {
			t.Fatal("pre-drain hook was not released after cron run succeeded")
		}

		// A second active cron run still releases once the hold reaches DefaultMaxHold.
		runPod2 := runPod.DeepCopy()
		runPod2.ObjectMeta = metav1.ObjectMeta{
			Namespace:       tenantNS,
			Name:            "nightly-run-2-pod",
			Labels:          map[string]string{appLabel: "nightly", appIDLabel: "crn-nightly"},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(job, batchv1.SchemeGroupVersion.WithKind("Job"))},
		}
		runPod2.Status = corev1.PodStatus{}
		must(t, admin.Create(ctx, runPod2))
		runPod2.Status.Phase = corev1.PodRunning
		must(t, admin.Status().Update(ctx, runPod2))

		cronM2 := createDeletingMachine("cron-bound")
		req2 := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: cronM2.GetName()}}
		now = cronM2.GetDeletionTimestamp().Add(DefaultMaxHold)
		res, err = r.Reconcile(ctx, req2)
		if err != nil {
			t.Fatalf("reconcile at MaxHold: %v", err)
		}
		if res.RequeueAfter != 0 {
			t.Fatalf("requeue = %v at MaxHold, want 0", res.RequeueAfter)
		}
		gotM = capi.NewMachine()
		must(t, admin.Get(ctx, req2.NamespacedName, gotM))
		if _, ok := gotM.GetAnnotations()[HookAnnotation]; ok {
			t.Fatal("pre-drain hook outlived DefaultMaxHold")
		}
	})

	t.Run("sandbox hold and release under admission", func(t *testing.T) { checkSandboxHoldPasses(ctx, t, admin, guard) })
}

// checkSandboxHoldPasses holds and releases a deleting Machine of the sandbox
// pool. That needs no write of its own: the same cordon and the same hook, with
// the API server's own field and label selectors.
func checkSandboxHoldPasses(ctx context.Context, t *testing.T, admin, guard client.Client) {
	t.Helper()
	sandboxNS := tenantNS + "-sandbox"
	must(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: sandboxNS}}))
	for _, name := range []string{"sandbox-old", "sandbox-new"} {
		n := sandboxNode(name, true)
		status := n.Status
		must(t, admin.Create(ctx, n))
		// The API server's own admission taints a new node not-ready.
		n.Spec.Taints = []corev1.Taint{sandboxTaint}
		must(t, admin.Update(ctx, n))
		n.Status = status
		must(t, admin.Status().Update(ctx, n))

		m := testMachine(name, true)
		m.SetLabels(map[string]string{"nodepool": "bex-sandbox"})
		m.SetFinalizers([]string{"machine.cluster.x-k8s.io"})
		must(t, admin.Create(ctx, m))
		_ = unstructured.SetNestedField(m.Object, name, "status", "nodeRef", "name")
		must(t, admin.Status().Update(ctx, m))
	}
	turn := sandboxPod("turn", "sandbox-old", corev1.PodRunning)
	turn.Spec.Containers = []corev1.Container{{Name: "sandbox", Image: "example.invalid/agent:1"}}
	must(t, admin.Create(ctx, turn))
	turn.Status.Phase = corev1.PodRunning
	must(t, admin.Status().Update(ctx, turn))

	key := types.NamespacedName{Namespace: capiNS, Name: "sandbox-old"}
	old := capi.NewMachine()
	must(t, admin.Get(ctx, key, old))
	must(t, admin.Delete(ctx, old))
	r := &Reconciler{
		Machines: guard, Workload: guard,
		Selector: labels.SelectorFromSet(labels.Set{"nodepool": "bex-tenant-0"}), MaxHold: DefaultMaxHold,
		SandboxSelector: labels.SelectorFromSet(labels.Set{"nodepool": "bex-sandbox"}), SandboxMaxHold: DefaultSandboxMaxHold,
	}
	reconciled := func() (cordoned, hooked bool) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
		var n corev1.Node
		must(t, admin.Get(ctx, types.NamespacedName{Name: "sandbox-old"}, &n))
		m := capi.NewMachine()
		must(t, admin.Get(ctx, key, m))
		_, hooked = m.GetAnnotations()[HookAnnotation]
		return n.Spec.Unschedulable, hooked
	}
	for range 2 {
		if cordoned, hooked := reconciled(); !cordoned || !hooked {
			t.Fatalf("cordoned=%v hooked=%v while a sandbox runs, want both", cordoned, hooked)
		}
	}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(turn), turn))
	turn.Status.Phase = corev1.PodSucceeded
	must(t, admin.Status().Update(ctx, turn))
	if _, hooked := reconciled(); hooked {
		t.Fatal("the hook was not released once the sandbox ended")
	}
}

// checkRollWritesPass runs drain-guard's own writes for a roll, not hand-written
// patches, as the identity the policy confines: the leaving mark both ways on
// outgoing, and the notice of a disk service's move.
func checkRollWritesPass(ctx context.Context, t *testing.T, admin, guard client.Client, outgoing *corev1.Node, template corev1.PodTemplateSpec) {
	t.Helper()
	for _, on := range []bool{true, false} {
		n := &corev1.Node{}
		must(t, admin.Get(ctx, client.ObjectKeyFromObject(outgoing), n))
		if err := (&Reconciler{Workload: guard}).setLeaving(ctx, n, on); err != nil {
			t.Fatalf("setLeaving %t: %v", on, err)
		}
		must(t, admin.Get(ctx, client.ObjectKeyFromObject(outgoing), n))
		if hasTaint(n, LeavingTaint) != on || !hasTaint(n, OutdatedRevisionTaint) {
			t.Fatalf("after setLeaving %t the taints are %v", on, n.Spec.Taints)
		}
	}

	disk := deployment("disk", 0, appsv1.RecreateDeploymentStrategyType)
	disk.Spec.Template = *template.DeepCopy()
	disk.Spec.Template.Labels = map[string]string{appLabel: "disk"}
	disk.ResourceVersion = ""
	must(t, admin.Create(ctx, disk))
	if wait, err := (&Reconciler{Workload: guard}).pullAhead(ctx, doomed, disk); err != nil || !wait {
		t.Fatalf("pullAhead = %t, %v; want the notice given and waited for", wait, err)
	}
	must(t, admin.Get(ctx, client.ObjectKeyFromObject(disk), disk))
	if from, _ := placement.ReadMovingFrom(disk.Annotations); from != doomed {
		t.Fatalf("after pullAhead the notice names %q, want %q", from, doomed)
	}
}

// envtestAssets finds the API server binaries `make test` downloads, or skips.
func envtestAssets(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("KUBEBUILDER_ASSETS"); dir != "" {
		return dir
	}
	matches, _ := filepath.Glob(filepath.Join("..", "..", "bin", "k8s", "*"))
	if len(matches) == 0 {
		t.Skip("no envtest binaries: run through `make test`")
	}
	return matches[0]
}

// machineCRD is just enough of CAPI's Machine for admission to see one.
func machineCRD() *apiextensionsv1.CustomResourceDefinition {
	preserve := true
	return &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "machines.cluster.x-k8s.io"},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: capi.MachineGVK.Group,
			Names: apiextensionsv1.CustomResourceDefinitionNames{Plural: "machines", Singular: "machine", Kind: "Machine", ListKind: "MachineList"},
			Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
				Name: capi.MachineGVK.Version, Served: true, Storage: true,
				Schema:       &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: &preserve}},
				Subresources: &apiextensionsv1.CustomResourceSubresources{Status: &apiextensionsv1.CustomResourceSubresourceStatus{}},
			}},
		},
	}
}

func testMachine(name string, hooked bool) *unstructured.Unstructured {
	m := capi.NewMachine()
	m.SetNamespace(capiNS)
	m.SetName(name)
	m.SetLabels(map[string]string{"nodepool": "bex-tenant-0"})
	_ = unstructured.SetNestedField(m.Object, "bex", "spec", "clusterName")
	if hooked {
		withHook(m)
	}
	return m
}

func applyPolicy(ctx context.Context, t *testing.T, c client.Client) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "gitops", "base", "drain-guard-admission.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	for {
		obj := &unstructured.Unstructured{}
		if err := decoder.Decode(obj); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		must(t, c.Create(ctx, obj))
	}
}

func waitDenied(t *testing.T, write func() error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := write(); deniedByPolicy(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the drain-guard admission policy never took effect")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func deniedByPolicy(err error) bool {
	return err != nil && strings.Contains(err.Error(), "bex-drain-guard-writes")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

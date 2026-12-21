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
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m142: an instance lost with its node reports NodeLost, which the control
// plane records as server_hardware_failure instead of server_failed. An
// instance whose node only stopped reporting, with its pod untouched, reports
// NodeUnreachable instead, which the control plane holds until the node
// returns or the toleration passes (w9/m1192).
func TestNodeLoss(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	sel := map[string]string{"app": "web"}
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-x"},
		Spec:       appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: sel}},
	}
	named := func(name, node string, ready bool, conds ...corev1.PodCondition) *corev1.Pod {
		readyStatus := corev1.ConditionFalse
		if ready {
			readyStatus = corev1.ConditionTrue
		}
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-x", Labels: sel},
			Spec:       corev1.PodSpec{NodeName: node},
			Status: corev1.PodStatus{Conditions: append([]corev1.PodCondition{
				{Type: corev1.PodReady, Status: readyStatus},
			}, conds...)},
		}
	}
	pod := func(node string, ready bool, conds ...corev1.PodCondition) *corev1.Pod {
		return named("web-abc", node, ready, conds...)
	}
	node := func(name string, status corev1.ConditionStatus) *corev1.Node {
		return &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Status:     corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: status}}},
		}
	}
	disrupted := func(reason string) corev1.PodCondition {
		return corev1.PodCondition{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue, Reason: reason}
	}
	failed := func(p *corev1.Pod) *corev1.Pod {
		p.Status.Phase = corev1.PodFailed
		return p
	}
	deleting := func(p *corev1.Pod) *corev1.Pod {
		now := metav1.Now()
		p.DeletionTimestamp = &now
		p.Finalizers = []string{"test.bex.co/hold"} // the fake client keeps a deleting object only with a finalizer
		return p
	}
	lost, unreachable := appv1alpha1.ReasonNodeLost, appv1alpha1.ReasonNodeUnreachable
	for _, tc := range []struct {
		name       string
		objs       []client.Object
		wantReason string
		wantIn     string
	}{
		{"node not ready", []client.Object{pod("n1", false), node("n1", corev1.ConditionFalse)}, lost, "node not ready"},
		// The node stopped reporting and nothing touched the pod: it may still
		// run, and is back as it was if the node returns.
		{"node unreachable", []client.Object{pod("n1", false), node("n1", corev1.ConditionUnknown)}, unreachable, "node unreachable"},
		{"node removed", []client.Object{pod("n1", false)}, lost, "node removed"},
		{"taint-manager eviction", []client.Object{pod("n1", false, disrupted("DeletionByTaintManager")), node("n1", corev1.ConditionTrue)}, lost, "DeletionByTaintManager"},
		// Past the toleration the taint manager evicts it: replaced, not back.
		{"taint-manager eviction on an unreachable node", []client.Object{pod("n1", false, disrupted("DeletionByTaintManager")), node("n1", corev1.ConditionUnknown)}, lost, "DeletionByTaintManager"},
		{"pod being deleted on an unreachable node", []client.Object{deleting(pod("n1", false)), node("n1", corev1.ConditionUnknown)}, lost, "node unreachable"},
		{"pod GC after node deletion", []client.Object{pod("n1", false, disrupted("DeletionByPodGC"))}, lost, "DeletionByPodGC"},
		// One instance lost for good outranks another that is only unreachable.
		{"one unreachable, one on a removed node", []client.Object{named("web-a", "n1", false), node("n1", corev1.ConditionUnknown), named("web-b", "n2", false)}, lost, "web-b was lost with node n2 (node removed)"},
		// A drain is planned, not a failure; a healthy node means the
		// container's own problem; a ready pod is not lost at all.
		{"drain eviction on a healthy node", []client.Object{pod("n1", false, disrupted("EvictionByEvictionAPI")), node("n1", corev1.ConditionTrue)}, "", ""},
		{"unready on a healthy node", []client.Object{pod("n1", false), node("n1", corev1.ConditionTrue)}, "", ""},
		{"ready pod on a not-ready node", []client.Object{pod("n1", true), node("n1", corev1.ConditionFalse)}, "", ""},
		{"ready pod on an unreachable node", []client.Object{pod("n1", true), node("n1", corev1.ConditionUnknown)}, "", ""},
		{"unscheduled pod", []client.Object{pod("", false)}, "", ""},
		{"drained pod whose machine was then deleted", []client.Object{pod("n1", false, disrupted("EvictionByEvictionAPI"))}, "", ""},
		{"preempted pod on a not-ready node", []client.Object{pod("n1", false, disrupted("PreemptionByScheduler")), node("n1", corev1.ConditionFalse)}, "", ""},
		{"kubelet node-pressure eviction", []client.Object{pod("n1", false, disrupted("TerminationByKubelet")), node("n1", corev1.ConditionTrue)}, "", ""},
		{"old failed pod from a past node loss", []client.Object{failed(pod("n1", false, disrupted("DeletionByTaintManager"))), node("n1", corev1.ConditionTrue)}, "", ""},
		{"pod GC without a node name", []client.Object{pod("", false, disrupted("DeletionByPodGC"))}, lost, "lost with its node (DeletionByPodGC)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.objs...).Build()}
			reason, msg := r.nodeLoss(context.Background(), dep)
			if reason != tc.wantReason || (msg == "") != (tc.wantReason == "") || !strings.Contains(msg, tc.wantIn) {
				t.Fatalf("nodeLoss = (%q, %q), want (%q, containing %q)", reason, msg, tc.wantReason, tc.wantIn)
			}
		})
	}
}

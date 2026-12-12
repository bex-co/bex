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
	"maps"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A KeyValue in an isolated environment (labelNetworkIsolation on its CR, w8/m136)
// must leave the namespace's allow-same-namespace policy, which excludes every
// pod carrying that label. The label is a pod-template label for a newborn
// store, but an existing store must never restart because an environment's
// isolation flipped (a Valkey restart is downtime), so for it the template only
// adopts the desired value when the template changes for another reason (the
// lazy-adoption rule applyDeploymentSpec follows), and the running pod is
// relabelled in place by syncKeyValuePodIsolation.

// keyValueJobPeer selects the store's own backup and purge Job pods, which
// carry no isolation label and must still reach it. It keys on the parent-UID
// label they all carry, from before w6/139 took labelKeyValue off them as well
// as after, so a backup that runs across that operator upgrade keeps its path.
func keyValueJobPeer(kv *appv1alpha1.KeyValue) *metav1.LabelSelector {
	return &metav1.LabelSelector{
		MatchLabels: map[string]string{execution.LabelKeyValueUID: string(kv.UID)},
		MatchExpressions: []metav1.LabelSelectorRequirement{{
			Key:      appv1alpha1.LabelComponent,
			Operator: metav1.LabelSelectorOpIn,
			Values:   []string{keyValueBackupComponent, keyValueBackupPurgeComponent},
		}},
	}
}

// inPlacePodLabels are the store's pod labels that follow its environment:
// the isolation label (w8/220) and the environment label itself (w4/451),
// which NetworkPolicies select pods by, plus its region (labelRegion,
// w4/m712), metadata only since w10/m1020. The first two change when the
// store joins, leaves or is isolated with an environment, so for an existing
// workload none may roll a pod: they are relabelled in place instead. App pods
// follow the same rule since w4/m342 (relabelAppPods). The
// bex-operator-pod-labels admission policy
// (deploy/gitops/base/operator-pod-label-admission.yaml) must admit exactly
// these keys, or the relabel is denied and the store reads Failed (w3/055).
var inPlacePodLabels = []string{labelNetworkIsolation, labelEnvironment, labelRegion}

// holdIsolationLabel sets the in-place labels on tmpl to the CR's values
// (want), unless the workload already existed and the template is otherwise
// unchanged from before: then the existing template values stay so the pods
// are not rolled. The Valkey StatefulSet and its internal proxy Deployment
// both follow it; their running pods are relabelled in place instead.
func holdIsolationLabel(tmpl *corev1.PodTemplateSpec, existed bool, before *corev1.PodTemplateSpec, want map[string]string) {
	setInPlaceLabels(tmpl, want)
	if !existed || inPlaceLabelsEqual(before.Labels, tmpl.Labels) {
		return
	}
	if templateEqualIgnoringIsolation(before, tmpl) {
		setInPlaceLabels(tmpl, before.Labels)
	}
}

func setInPlaceLabels(tmpl *corev1.PodTemplateSpec, from map[string]string) {
	tmpl.Labels = withInPlaceLabels(tmpl.Labels, from)
}

// withInPlaceLabels returns a copy of labels whose in-place keys carry from's
// values, absent where from has none.
func withInPlaceLabels(labels, from map[string]string) map[string]string {
	labels = maps.Clone(labels)
	if labels == nil {
		labels = map[string]string{}
	}
	for _, key := range inPlacePodLabels {
		if v := from[key]; v == "" {
			delete(labels, key)
		} else {
			labels[key] = v
		}
	}
	return labels
}

func inPlaceLabelsEqual(a, b map[string]string) bool {
	for _, key := range inPlacePodLabels {
		if a[key] != b[key] {
			return false
		}
	}
	return true
}

// templateEqualIgnoringIsolation compares two pod templates apart from the
// in-place labels, which never roll a pod.
func templateEqualIgnoringIsolation(a, b *corev1.PodTemplateSpec) bool {
	strip := func(t *corev1.PodTemplateSpec) *corev1.PodTemplateSpec {
		c := t.DeepCopy()
		for _, key := range inPlacePodLabels {
			delete(c.Labels, key)
		}
		return c
	}
	return equality.Semantic.DeepEqual(strip(a), strip(b))
}

// syncKeyValuePodIsolation relabels the store's running StatefulSet pods and its
// internal proxy's pods to the isolation and region the CR carries. Patching
// metadata does not restart a pod, so same-environment clients keep their path
// through an isolation toggle (w8/220).
func (r *KeyValueReconciler) syncKeyValuePodIsolation(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	want := inPlaceLabelsOf(kv)
	if err := relabelPodsInPlace(ctx, r.Client, kv.Namespace, client.MatchingLabels{labelKeyValue: kv.Name}, want, func(pod *corev1.Pod, owner *metav1.OwnerReference) bool {
		return owner.Kind == "StatefulSet" && owner.Name == kv.Name
	}); err != nil {
		return err
	}
	// Proxy pods belong to the Deployment's ReplicaSets, which select them by the
	// proxy label (never the isolation label), so a relabel keeps them owned.
	return relabelPodsInPlace(ctx, r.Client, kv.Namespace, client.MatchingLabels{labelKeyValueInternalProxy: kv.Name}, want, func(pod *corev1.Pod, owner *metav1.OwnerReference) bool {
		return owner.Kind == kindReplicaSet
	})
}

// relabelPodsInPlace sets the in-place labels of the running pods selector
// matches in namespace to want's values (absent when want has none), for each
// live pod with a controller owner that owned accepts. Patching metadata does
// not restart a pod, and owners select their pods by other labels, so a
// relabelled pod stays owned.
func relabelPodsInPlace(ctx context.Context, cl client.Client, namespace string, selector client.MatchingLabels, want map[string]string, owned func(*corev1.Pod, *metav1.OwnerReference) bool) error {
	var pods corev1.PodList
	if err := cl.List(ctx, &pods, client.InNamespace(namespace), selector); err != nil {
		return err
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		owner := metav1.GetControllerOf(pod)
		if owner == nil || !owned(pod, owner) || !pod.DeletionTimestamp.IsZero() {
			continue
		}
		if inPlaceLabelsEqual(pod.Labels, want) {
			continue
		}
		patch := client.MergeFrom(pod.DeepCopy())
		pod.Labels = withInPlaceLabels(pod.Labels, want)
		if err := client.IgnoreNotFound(cl.Patch(ctx, pod, patch)); err != nil {
			return err
		}
	}
	return nil
}

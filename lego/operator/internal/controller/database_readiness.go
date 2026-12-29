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
	"cmp"
	"context"
	"time"

	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func (r *DatabaseReconciler) settleDatabaseReady(ctx context.Context, db *appv1alpha1.Database, exportRequeue time.Duration) (ctrl.Result, error) {
	if db.Spec.Recovery != nil && !db.Status.Provisioned {
		ready, err := r.recoveryEndpointReady(ctx, db)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ready {
			return r.settleDatabaseProvisioning(ctx, db, string(appv1alpha1.DBPhaseProvisioning),
				"waiting for the restored Postgres primary's read-write Service endpoint", soonerRequeue(3*time.Second, exportRequeue))
		}
	}

	// A running database is reconciled periodically, so only log the transition.
	wasReady := db.Status.Phase == appv1alpha1.DBPhaseReady
	db.Status.Phase = appv1alpha1.DBPhaseReady
	db.Status.Provisioned = true
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: appv1alpha1.ReasonProvisioned,
		Message: "postgres ready", ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	if !wasReady {
		logf.FromContext(ctx).Info("database ready", "name", db.Name, "host", db.Status.Host)
	}
	return ctrl.Result{RequeueAfter: max(0, exportRequeue)}, nil
}

func (r *DatabaseReconciler) settleDatabaseProvisioning(ctx context.Context, db *appv1alpha1.Database, reason, message string, requeue time.Duration) (ctrl.Result, error) {
	db.Status.Phase = appv1alpha1.DBPhaseProvisioning
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

const (
	// cnpgProbeQuery is CNPG's readiness strategy that connects from the
	// instance manager, bounded only by the kubelet's probe timeout.
	cnpgProbeQuery = "query"
	// singleInstanceReadinessTimeoutSeconds is ten times the 3s pg_isready
	// allows: a CPU-saturated 100m instance needs seconds of CPU time to
	// start the probe's backend.
	singleInstanceReadinessTimeoutSeconds int64 = 30
)

// A CNPG instance can be healthy before Kubernetes publishes it on the Service
// in the application connection URI. Wait for that route before first Ready.
func (r *DatabaseReconciler) recoveryEndpointReady(ctx context.Context, db *appv1alpha1.Database) (bool, error) {
	reader := cmp.Or(r.EndpointReader, client.Reader(r.Client))
	var slices discoveryv1.EndpointSliceList
	if err := reader.List(ctx, &slices, client.InNamespace(db.Namespace), client.MatchingLabels{
		discoveryv1.LabelServiceName: db.Name + "-" + cnpgReadWrite,
	}); err != nil {
		return false, err
	}
	for _, slice := range slices.Items {
		for _, endpoint := range slice.Endpoints {
			if len(endpoint.Addresses) > 0 && ptr.Deref(endpoint.Conditions.Ready, false) && !ptr.Deref(endpoint.Conditions.Terminating, false) {
				return true, nil
			}
		}
	}
	return false, nil
}

// singleInstanceReadiness is the readiness probe of a Cluster with one
// instance (w8/298, ADR009 § Readiness under load). CNPG's default strategy
// runs pg_isready, whose own 3s connect timeout ignores the kubelet's, so load
// alone took the lone Pod off the -rw Service. Clusters with standbys keep
// CNPG's defaults: there, readiness picks which instances serve.
func singleInstanceReadiness() map[string]any {
	return map[string]any{
		"type":           cnpgProbeQuery,
		"timeoutSeconds": singleInstanceReadinessTimeoutSeconds,
	}
}

// holdReadinessTiming keeps a live Cluster's readiness timeout in a desired
// spec whose Pods are not otherwise rolling. The timeout is part of every
// instance Pod's spec, so CNPG applies a change to it by restarting the
// instances; the strategy, which the instance manager reads from the Cluster
// at each check, changes in place.
func holdReadinessTiming(live *unstructured.Unstructured, desired map[string]any) {
	if _, projected, _ := unstructured.NestedMap(desired, "probes", "readiness"); !projected {
		return
	}
	timeout, found, _ := unstructured.NestedFieldNoCopy(live.Object, "spec", "probes", "readiness", "timeoutSeconds")
	if !found {
		unstructured.RemoveNestedField(desired, "probes", "readiness", "timeoutSeconds")
		return
	}
	_ = unstructured.SetNestedField(desired, timeout, "probes", "readiness", "timeoutSeconds")
}

// standbyLiveness is the liveness timing of a Cluster with a standby (w6/m1094,
// ADR009 § Failover). CNPG's liveness check answers for the server's process,
// not for its speed, and fails a primary that reaches neither the API server
// nor another instance. The kubelet then stops it, so a primary cut off from
// both takes no more writes by the time its standby is promoted. CNPG's 3
// failures 10 s apart find that after 22 to 32 s, these after 14 to 17 s. A
// check a busy instance answers late still takes the full 5 s to fail, so
// load now has to hold five in a row, instead of three, for the same 25 s.
func standbyLiveness() map[string]any {
	return map[string]any{
		"periodSeconds":    int64(3),
		"timeoutSeconds":   int64(5),
		"failureThreshold": int64(5),
	}
}

// holdLivenessTiming keeps a live Cluster's liveness timing, or the lack of
// one, in a desired spec whose Pods are not otherwise rolling: like the
// readiness timeout (holdReadinessTiming), it is part of the Pod spec.
func holdLivenessTiming(live *unstructured.Unstructured, desired map[string]any) {
	unstructured.RemoveNestedField(desired, "probes", "liveness")
	for key := range standbyLiveness() {
		if value, found, _ := unstructured.NestedFieldNoCopy(live.Object, "spec", "probes", "liveness", key); found {
			_ = unstructured.SetNestedField(desired, value, "probes", "liveness", key)
		}
	}
	if probes, ok := desired["probes"].(map[string]any); ok && len(probes) == 0 {
		delete(desired, "probes")
	}
}

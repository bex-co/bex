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
	"crypto/rand"
	"encoding/hex"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Postgres Datadog monitoring (render.com/docs/datadog, w6/m1097,
// ADR009 § Datadog monitoring). While Database.spec.datadog is set:
//
//   - the operator keeps the agent's Secret (DatadogAgentSecretName): the
//     datadog role's password and the agent's check configuration;
//   - the primary Cluster manages the datadog role, a member of pg_monitor;
//   - every instance Pod, the primary's, its standby's and each read
//     replica's, carries the label and annotations the Pod webhook
//     (internal/webhook/datadog_agent.go) adds the agent from.
//
// bex-api restarts the database on every change (spec.restartedAt), which is
// what brings the agent into, or out of, the Pods. A Database that never had
// Datadog projects exactly what it did before the field existed.

// datadogAgentChecks are the agent's check files, one per name in
// appv1alpha1.DatadogAgentCheckFiles. The agent reads nothing else: its
// conf.d is these files alone.
func datadogAgentChecks(password string) map[string]string {
	return map[string]string{
		"cpu.yaml":     "init_config:\ninstances:\n  - {}\n",
		"memory.yaml":  "init_config:\ninstances:\n  - {}\n",
		"network.yaml": "init_config:\ninstances:\n  - {}\n",
		// The database's own volume only, by its mount point in the Pod.
		"disk.yaml": "init_config:\ninstances:\n  - use_mount: true\n    mount_point_include:\n      - '^" + appv1alpha1.DatadogAgentDataPath + "$'\n",
		// The Pod's own PostgreSQL, over TLS on the loopback.
		"postgres.yaml": fmt.Sprintf("init_config:\ninstances:\n  - host: 127.0.0.1\n    port: 5432\n    username: %s\n    password: %q\n    dbname: postgres\n    ssl: require\n",
			appv1alpha1.DatadogMonitorRole, password),
	}
}

// datadogPasswordKey is the agent Secret's password entry, CNPG's for a role.
const datadogPasswordKey = "password"

// reconcileDatadogAgentSecret keeps the agent's Secret while Datadog is on,
// keeping the password it was created with, and deletes it once it is off.
// A database whose live Cluster has never had the monitor role costs no call.
func (r *DatabaseReconciler) reconcileDatadogAgentSecret(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured) error {
	cl := r.secretClient()
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.DatadogAgentSecretName(db.Name), Namespace: db.Namespace}}
	if db.Spec.Datadog == nil {
		if !clusterManagesDatadogRole(cluster) {
			return nil
		}
		if err := cl.Delete(ctx, sec); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		return nil
	}
	_, err := controllerutil.CreateOrUpdate(ctx, cl, sec, func() error {
		if sec.ResourceVersion != "" && !metav1.IsControlledBy(sec, db) {
			return fmt.Errorf("secret %s/%s is not this Database's", sec.Namespace, sec.Name)
		}
		password := string(sec.Data[datadogPasswordKey])
		if password == "" {
			raw := make([]byte, 24)
			if _, err := rand.Read(raw); err != nil {
				return err
			}
			password = hex.EncodeToString(raw)
		}
		// CNPG reads a managed role's password from a basic-auth Secret.
		sec.Type = corev1.SecretTypeBasicAuth
		sec.Data = map[string][]byte{
			corev1.BasicAuthUsernameKey: []byte(appv1alpha1.DatadogMonitorRole),
			datadogPasswordKey:          []byte(password),
		}
		for name, body := range datadogAgentChecks(password) {
			sec.Data[name] = []byte(body)
		}
		metav1.SetMetaDataLabel(&sec.ObjectMeta, execution.LabelProtectedFromTenantMount, execution.ProtectedFromTenantMount)
		return controllerutil.SetControllerReference(db, sec, r.Scheme)
	})
	return err
}

// datadogRole is the monitor role in the primary Cluster's managed roles:
// present while Datadog is on, and absent once it is off for a Cluster that
// still lists it, so its login goes with the monitoring. A Cluster that never
// had one gets no entry at all. name is the Database's.
func datadogRole(name string, datadog *appv1alpha1.DatabaseDatadog, retired bool) map[string]any {
	switch {
	case datadog != nil:
		return map[string]any{
			"name":           appv1alpha1.DatadogMonitorRole,
			cnpgEnsure:       cnpgPresent,
			"login":          true,
			"inRoles":        []any{insightsMonitorRole},
			"passwordSecret": map[string]any{"name": appv1alpha1.DatadogAgentSecretName(name)},
		}
	case retired:
		return map[string]any{"name": appv1alpha1.DatadogMonitorRole, cnpgEnsure: "absent"}
	default:
		return nil
	}
}

// withDatadogRole appends p's monitor role (datadogRole), if any, to roles.
func withDatadogRole(roles []any, p clusterParams) []any {
	if role := datadogRole(p.name, p.datadog, p.datadogRetired); role != nil {
		return append(roles, role)
	}
	return roles
}

// clusterManagesDatadogRole reports whether the live Cluster lists the
// monitor role, present or absent.
func clusterManagesDatadogRole(cluster *unstructured.Unstructured) bool {
	roles, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "managed", "roles")
	for _, role := range roles {
		if entry, ok := role.(map[string]any); ok && entry["name"] == appv1alpha1.DatadogMonitorRole {
			return true
		}
	}
	return false
}

// datadogInheritedMetadata adds what the Pod webhook reads to the labels and
// annotations every instance Pod of db inherits. tagID is the database-id the
// Pods' metrics carry: the Database's own, or a read replica's id. The plan's
// RAM and CPU are what the agent's system.mem.total and system.cpu.* describe
// (w6/m1157): the RAM Render sells, not the container's (ServerMemory). CNPG
// carries a changed annotation onto the running Pods in place, so adding
// them rolls no Pod; the webhook reads them when it creates the next one.
func datadogInheritedMetadata(db *appv1alpha1.Database, tagID string, plan tiers.PostgresTier, labels, annotations map[string]any) {
	if db.Spec.Datadog == nil {
		return
	}
	labels[appv1alpha1.LabelDatadogAgent] = appv1alpha1.DatadogAgentEnabled
	annotations[appv1alpha1.AnnotationDatadogSite] = db.Spec.Datadog.Site
	annotations[appv1alpha1.AnnotationDatadogAPIKeySecret] = db.Spec.Datadog.APIKeySecretName
	annotations[appv1alpha1.AnnotationDatadogAgentSecret] = appv1alpha1.DatadogAgentSecretName(db.Name)
	annotations[appv1alpha1.AnnotationDatadogDatabaseID] = tagID
	annotations[appv1alpha1.AnnotationDatadogPlanMemory] = plan.Memory
	annotations[appv1alpha1.AnnotationDatadogPlanCPU] = plan.CPU
}

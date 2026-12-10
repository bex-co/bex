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
	_ "embed"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/types/pgmonitoring"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	postgresMonitoringKey = "queries"
	cnpgSelectorKey       = "key"
)

//go:embed postgres-monitoring.yaml
var postgresMonitoringQueryTemplate string

var postgresMonitoringQueries = strings.NewReplacer(
	"BEX_RESERVED_POSTGRES_ROLES", pgmonitoring.ReservedPostgresRoleSQL("usename"),
	"BEX_INSIGHTS_QUERY_TAG", pgmonitoring.PostgresInsightsQueryTag,
).Replace(postgresMonitoringQueryTemplate)

// preparePostgresMonitoring installs the additional queries before referencing
// them. If the ConfigMap needs a retry, leave an existing reference in place
// and let database provisioning and lifecycle reconciliation proceed.
func (r *DatabaseReconciler) preparePostgresMonitoring(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured) (string, time.Duration) {
	name := db.Name + "-monitoring"
	configMap := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: db.Namespace}}
	cl := cmp.Or(r.ConfigMapClient, r.Client)
	var nameTaken bool
	_, err := controllerutil.CreateOrUpdate(ctx, cl, configMap, func() error {
		if configMap.ResourceVersion != "" && !metav1.IsControlledBy(configMap, db) {
			nameTaken = true
			return fmt.Errorf("monitoring ConfigMap %s/%s has no matching Database owner", configMap.Namespace, configMap.Name)
		}
		if err := controllerutil.SetControllerReference(db, configMap, r.Scheme); err != nil {
			return err
		}
		metav1.SetMetaDataLabel(&configMap.ObjectMeta, cnpgReloadLabel, "")
		configMap.Data = map[string]string{postgresMonitoringKey: postgresMonitoringQueries}
		return nil
	})
	if err == nil {
		return name, 0
	}

	logf.FromContext(ctx).Error(err, "reconciling Postgres monitoring queries")
	if nameTaken {
		return "", settleRequeue
	}
	references, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
	for _, reference := range references {
		if entry, ok := reference.(map[string]any); ok && entry["name"] == name && entry[cnpgSelectorKey] == postgresMonitoringKey {
			return name, settleRequeue
		}
	}
	return "", settleRequeue
}

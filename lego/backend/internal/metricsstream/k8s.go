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

package metricsstream

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// K8sWorkloads lists a workspace's streamable services from the cluster's App
// and Ingress objects. A workspace's id is its namespace.
type K8sWorkloads struct{ Client client.Client }

// Workloads implements Workloads.
func (k K8sWorkloads) Workloads(ctx context.Context, workspaceID string) ([]Workload, error) {
	var apps appv1alpha1.AppList
	if err := k.Client.List(ctx, &apps, client.InNamespace(workspaceID)); err != nil {
		return nil, err
	}
	var ingresses networkingv1.IngressList
	if err := k.Client.List(ctx, &ingresses, client.InNamespace(workspaceID)); err != nil {
		return nil, fmt.Errorf("list ingresses: %w", err)
	}
	base := &core.Base{Client: k.Client, Namespace: workspaceID}
	var out []Workload
	for _, a := range core.ServiceApps(apps.Items) {
		switch a.Spec.Type {
		case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker, "":
		default:
			continue // static sites, cron jobs
		}
		if a.Labels[core.LabelTenant] != workspaceID {
			continue
		}
		svc := Workload{ID: core.AppPublicID(&a), Name: core.AppPublicName(&a), App: a.DeepCopy()}
		if a.Spec.Type == appv1alpha1.TypeWebService || a.Spec.Type == "" {
			// A failed router lookup leaves the HTTP metrics out and keeps the rest.
			if routers, err := base.TraefikRouterNames(ctx, &a); err == nil {
				svc.Routers = routers
				svc.RouterHost = routerHosts(ingresses.Items, routers)
			}
		}
		out = append(out, svc)
	}
	return out, nil
}

// routerHosts maps each router to the host its Ingress rule serves, by
// resolving every rule's router on its own.
func routerHosts(ingresses []networkingv1.Ingress, routers []string) map[string]string {
	hosts := map[string]string{}
	for i := range ingresses {
		for _, rule := range ingresses[i].Spec.Rules {
			single := ingresses[i].DeepCopy()
			single.Spec.Rules = []networkingv1.IngressRule{rule}
			names, err := core.TraefikRouterNamesForIngress(single)
			if err != nil {
				continue
			}
			for _, n := range names {
				if slices.Contains(routers, n) {
					hosts[n] = rule.Host
				}
			}
		}
	}
	return hosts
}

// Datastores lists a workspace's running Postgres and Key Value instances from
// their Database and KeyValue objects, each with the reads of its own series.
// A Postgres's read replicas are resources of their own, named after the
// replica, and a deleting datastore streams nothing.
func (k K8sWorkloads) Datastores(ctx context.Context, workspaceID string) ([]Datastore, error) {
	var dbs appv1alpha1.DatabaseList
	if err := k.Client.List(ctx, &dbs, client.InNamespace(workspaceID)); err != nil {
		return nil, err
	}
	var kvs appv1alpha1.KeyValueList
	if err := k.Client.List(ctx, &kvs, client.InNamespace(workspaceID)); err != nil {
		return nil, fmt.Errorf("list key values: %w", err)
	}
	var out []Datastore
	for i := range dbs.Items {
		if db := &dbs.Items[i]; db.DeletionTimestamp.IsZero() && db.Labels[core.LabelTenant] == workspaceID {
			out = append(out, postgresDatastore(db))
		}
	}
	for i := range kvs.Items {
		if kv := &kvs.Items[i]; kv.DeletionTimestamp.IsZero() && kv.Labels[core.LabelTenant] == workspaceID {
			out = append(out, keyValueDatastore(kv))
		}
	}
	return out, nil
}

func postgresDatastore(db *appv1alpha1.Database) Datastore {
	limit := float64(tiers.Postgres.Resolve(db.Spec.Plan).MaxConnections)
	disk := float64(tiers.Postgres.EffectiveStorageGB(db.Spec.Plan, db.Spec.StorageGB, db.Status.AllocatedStorageGB)) * metrics.BytesPerGiB
	name := cmp.Or(db.Spec.Name, db.Name)
	d := Datastore{ID: db.Name, Name: name, ProjectID: db.Labels[core.LabelProject], EnvironmentID: db.Labels[core.LabelEnvironment], Cluster: db.Name, ReplicaIDs: map[string]string{}}
	var pool float64
	target := metrics.PostgresStream{Namespace: db.Namespace, Cluster: db.Name, ConnectionLimit: limit, DiskBytes: disk}
	if db.Spec.Pooler {
		pool = float64(tiers.Postgres.Resolve(db.Spec.Plan).PoolerPoolSize())
		target.Pooler, target.PoolSize = appv1alpha1.DatabasePoolerName(db.Name), pool
	}
	for _, r := range db.Spec.ReadReplicas {
		cluster := appv1alpha1.ReadReplicaClusterName(db.Name, r.IDKey())
		id := core.ReadReplicaID(db.Name, r.IDKey())
		target.ReplicaClusters = append(target.ReplicaClusters, cluster)
		d.ReplicaIDs[cluster] = id
		replica := metrics.PostgresStream{Namespace: db.Namespace, Cluster: cluster, Replica: true, ConnectionLimit: limit, DiskBytes: disk}
		if db.Spec.Pooler {
			replica.Pooler, replica.PoolSize = appv1alpha1.ReadReplicaPoolerName(db.Name, r.IDKey()), pool
		}
		d.Replicas = append(d.Replicas, Datastore{ID: id, Name: name + "-" + r.Name, Cluster: cluster, Queries: metrics.StreamPostgresQueries(replica)})
	}
	d.Queries = metrics.StreamPostgresQueries(target)
	return d
}

func keyValueDatastore(kv *appv1alpha1.KeyValue) Datastore {
	return Datastore{ID: kv.Name, Name: cmp.Or(kv.Spec.Name, kv.Name), ProjectID: kv.Labels[core.LabelProject], EnvironmentID: kv.Labels[core.LabelEnvironment], Queries: metrics.StreamKeyValueQueries(metrics.KeyValueStream{
		Namespace: kv.Namespace, Name: kv.Name,
		ConnectionLimit: float64(tiers.Valkey.Resolve(kv.Spec.Plan).ConnectionLimit),
		DiskBytes:       float64(tiers.Valkey.EffectiveStorageGB(kv.Spec.Plan, kv.Spec.StorageGB, kv.Status.AllocatedStorageGB)) * metrics.BytesPerGiB,
	})}
}

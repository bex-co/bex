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

package postgres

import (
	"context"
	"slices"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/datastorelogs"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The managed-Postgres log shapes are the shared datastore ones: the wire
// contract and the read path are identical to Key Value's, so they live in one
// place. Aliases keep the Postgres-facing names the adapters register.
type (
	// DatabaseLogQuery is the filter set for QueryDatabaseLogs.
	DatabaseLogQuery = datastorelogs.Query
	// DatabaseLogEntry is one CNPG log line in Render's log shape.
	DatabaseLogEntry = datastorelogs.Entry
	// DatabaseLogQuerySource lets the dedicated Postgres compatibility adapters
	// reuse the generic logs core without importing the logs package here.
	DatabaseLogQuerySource = datastorelogs.Source
)

// QueryDatabaseLogs is the dedicated Postgres adapters' compatibility verb.
// Typed dpg- ids delegate to the generic durable logs core in production;
// isolated tests retain the direct CNPG pod path. Non-Postgres resource ids
// (srv-, red-) never delegate to the generic logs query (w34-routine/127).
// Results are oldest-first and capped at q.Limit. ErrLogsUnavailable is
// returned when the selected path has no source; unknown instances return
// ErrNotFound.
func (s *Service) QueryDatabaseLogs(ctx context.Context, name string, q DatabaseLogQuery) ([]DatabaseLogEntry, error) {
	// A read-replica id ("<primary>-ro-<key>") is a Postgres id too: the
	// generic logs core resolves it to the replica's own cluster, as it does
	// for the generic logs surfaces. KindOf alone misses it, and falling
	// through answered not-found for a replica that exists.
	if s.DatabaseLogs != nil {
		if kind, ok := ids.KindOf(name); ok && kind == ids.Postgres {
			return s.DatabaseLogs(ctx, name, q)
		}
		if _, _, isReplica := core.SplitReadReplicaID(name); isReplica {
			return s.DatabaseLogs(ctx, name, q)
		}
	}
	target, err := s.resolveLiveTarget(ctx, core.RelCanViewLogs, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	if err := q.Resolve(); err != nil {
		return nil, err
	}
	if s.PodLogs == nil {
		return nil, core.ErrLogsUnavailable
	}
	pods, err := s.DatabasePods(ctx, d)
	if err != nil {
		return nil, err
	}
	if target.isReplica() {
		cluster := appv1alpha1.ReadReplicaClusterName(d.Name, target.replica.IDKey())
		pods = slices.DeleteFunc(pods, func(p corev1.Pod) bool { return p.Labels[core.PodLabelCNPGCluster] != cluster })
	}
	names := make([]string, 0, len(pods))
	for i := range pods {
		names = append(names, pods[i].Name)
	}
	return datastorelogs.Collect(ctx, datastorelogs.Instance{
		// The Database's OWN namespace (ADR043 D8), not the shared one: pod logs
		// are read from where the CNPG pods actually run.
		Namespace: d.Namespace,
		Name:      d.Name,
		Kind:      datastorelogs.KindPostgres,
		Container: core.CNPGPostgresContainer,
		Pods:      names,
		PodLogs:   s.PodLogs,
	}, q)
}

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

package store

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// RetiredUsageResource is a deleted resource the usage meters still owe hours
// for, through the hour it was deleted in (w4/m173; ADR023). Apps are retired
// by a trigger on their row's deletion (migration 0151); datastores, which
// have no row, by their delete verbs through UsageRetirementRecorder.
type RetiredUsageResource struct {
	ResourceKind string
	ResourceID   string
	WorkspaceID  string
	// Name is an App's service name (its pod identity derives from it) or a
	// datastore's CR name; Namespace, Display and Public are datastores' only.
	Name        string
	Namespace   string
	Display     string
	Public      bool
	Tier        string
	ServiceType string
	CreatedAt   time.Time
	RetiredAt   time.Time
	// Egress is a deleted App's last resolved egress identity, nil when its
	// live egress meter never resolved one (w6/m333).
	Egress *EgressIdentity
}

// EgressIdentity is what the egress meter needs to read a service's bandwidth
// without its App CR: the Traefik router names its Ingresses carried, which
// key the HTTP counter, and whether it has direct (non-static-site) egress,
// whose counters are keyed by its id (w6/m333; ADR023).
type EgressIdentity struct {
	Routers []string
	Direct  bool
}

// AppMeterKinds are the meters every App has.
var AppMeterKinds = [...]string{
	UsageKindInstanceSeconds,
	UsageKindEgressBytes,
	UsageKindBuildSeconds,
}

// RetiredAppKinds are the meters a deleted App owes its final hours to. Pods
// and build Jobs are named from the derived CR identity, but egress is keyed
// by router names only the live CR supplies, so it is owed only when the live
// meter recorded them (w6/m333). A deleted build source owes only its last
// builds: a carrier never runs instances (w2/m254).
func RetiredAppKinds(r RetiredUsageResource) []string {
	switch k, ok := ids.KindOf(r.ResourceID); {
	case ok && k == ids.BuildSource:
		return []string{UsageKindBuildSeconds}
	case r.Egress != nil:
		return AppMeterKinds[:]
	default:
		return []string{UsageKindInstanceSeconds, UsageKindBuildSeconds}
	}
}

// RetiredUsageDebts are the meters each deleted App still owes hours to: its
// RetiredAppKinds, and its disk, which the disk meter bills from the closed
// disk period.
type RetiredUsageDebts map[string][]string

// RetiredUsageDebtsOf collects the debts of the Apps among retired.
func RetiredUsageDebtsOf(retired []RetiredUsageResource) RetiredUsageDebts {
	debts := RetiredUsageDebts{}
	for _, r := range retired {
		if r.ResourceKind == ResourceKindService {
			owed := append(slices.Clone(RetiredAppKinds(r)), UsageKindDiskGBSeconds)
			if r.ServiceType == appv1alpha1.TypeCronJob {
				owed = append(owed, UsageKindCronInstanceSeconds)
			}
			debts[r.ResourceID] = owed
		}
	}
	return debts
}

// Unfillable reports whether no meter will ever write the hours a coverage
// stream is missing: the stream is a deleted App's, in a kind the App is not
// owed. Egress without a recorded identity is the usual one. Coverage passes
// such a hole at once and reports the stream degraded, and the unmetered-hour
// gauge leaves it out (w4/637): it is an undercount, not a delay.
func (d RetiredUsageDebts) Unfillable(resourceKind, serviceID, kind string) bool {
	owed, deleted := d[serviceID]
	return deleted && resourceKind == ResourceKindService && !slices.Contains(owed, kind)
}

// RecordAppEgressIdentity keeps the egress identity the live meter resolved
// for an App, so its final hours can be metered after it is deleted, and the
// history of its router names, so a metrics read covering a host since
// removed still reads that host's traffic (w6/m869, AppRouterNamesSince). An
// unchanged identity rewrites nothing.
//
// A name is current until a record leaves it out, which marks it gone then,
// never before it stopped serving; a name gone longer than
// routerNamesKept is forgotten. An App with no row keeps no history.
func (s *PGStore) RecordAppEgressIdentity(ctx context.Context, appID string, identity EgressIdentity) error {
	routers := nonNil(identity.Routers)
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO usage_egress_identities (service_id, routers, direct) VALUES ($1, $2, $3)
			 ON CONFLICT (service_id) DO UPDATE SET routers = EXCLUDED.routers, direct = EXCLUDED.direct, recorded_at = CURRENT_TIMESTAMP
			 WHERE usage_egress_identities.routers IS DISTINCT FROM EXCLUDED.routers
			    OR usage_egress_identities.direct IS DISTINCT FROM EXCLUDED.direct`,
			// Known with no routers stays distinct from never resolved (no row).
			appID, routers, identity.Direct); err != nil {
			return err
		}
		// The three parts touch disjoint rows: names left out and current,
		// names left out and long gone, and the names recorded.
		_, err := tx.Exec(ctx,
			`WITH gone AS (
			     UPDATE app_router_names SET gone_at = CURRENT_TIMESTAMP
			     WHERE service_id = $1 AND gone_at IS NULL AND router <> ALL ($2::text[])
			 ), forgotten AS (
			     DELETE FROM app_router_names
			     WHERE service_id = $1 AND gone_at < CURRENT_TIMESTAMP - $3::interval AND router <> ALL ($2::text[])
			 )
			 INSERT INTO app_router_names (service_id, router)
			 SELECT DISTINCT $1, router FROM unnest($2::text[]) AS router
			 WHERE EXISTS (SELECT 1 FROM apps WHERE id = $1)
			 ON CONFLICT (service_id, router) DO UPDATE SET gone_at = NULL WHERE app_router_names.gone_at IS NOT NULL`,
			appID, routers, routerNamesKept)
		return err
	})
}

// routerNamesKept is how long a gone router name is kept: past the furthest
// back a metrics chart reads, with two days over for month-to-date
// bandwidth, which sums a calendar month.
var routerNamesKept = core.LongestMetricsRetention() + 2*24*time.Hour

// AppRouterNamesSince is every router name serviceID's Ingresses carried at
// or after since: the current ones and those gone since (w6/m869). Over-
// reading is harmless, as a name holds only the traffic its own host served.
func (s *PGStore) AppRouterNamesSince(ctx context.Context, serviceID string, since time.Time) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT router FROM app_router_names
		 WHERE service_id = $1 AND (gone_at IS NULL OR gone_at >= $2)
		 ORDER BY router`, serviceID, since.UTC())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// RecordRetiredCronRuns keeps the runs a cron job's status showed when it was
// deleted, for the hours its usage meter still owes (w4/870). The deletion
// itself kept every run with an ended fact (migration 0450) and those stand;
// this adds the ones without, a run in flight above all. Call it after the
// App's row is deleted: a run ends no later than the recorded deletion, and an
// App never retired keeps nothing, so a repeated delete changes nothing.
func (s *PGStore) RecordRetiredCronRuns(ctx context.Context, appID string, runs []appv1alpha1.CronRun) error {
	var keys []string
	var started []time.Time
	var finished []*time.Time
	for _, run := range runs {
		began, ok := parseObservedTime(run.EffectiveStartedAt())
		if !ok || run.Name == "" {
			continue // its container never started: it ran no time
		}
		var ended *time.Time
		if run.FinishedAt != "" {
			at, ok := parseObservedTime(run.FinishedAt)
			if !ok {
				continue
			}
			ended = &at
		}
		keys = append(keys, cronRunSourceKey(appID, run.Name, cronRunEnded))
		started = append(started, began)
		finished = append(finished, ended)
	}
	if len(keys) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO usage_retired_cron_runs (app_id, source_key, started_at, finished_at)
		 SELECT r.resource_id, run.source_key, run.started_at, LEAST(run.finished_at, r.retired_at)
		 FROM usage_retired_resources AS r,
		      unnest($2::text[], $3::timestamptz[], $4::timestamptz[]) AS run (source_key, started_at, finished_at)
		 WHERE r.resource_kind = 'service' AND r.resource_id = $1
		   AND run.started_at < LEAST(run.finished_at, r.retired_at)
		 ON CONFLICT DO NOTHING`, appID, keys, started, finished)
	return err
}

// UsageRetirementRecorder records a datastore's retirement before its CR is
// deleted.
type UsageRetirementRecorder interface {
	RecordRetiredUsageResource(ctx context.Context, r RetiredUsageResource) error
}

// RetiredDatastoreFor is what metering needs from a Database or KeyValue CR
// about to be deleted; ok is false for anything else, or a CR no workspace
// owns (which the meters never listed).
func RetiredDatastoreFor(obj client.Object) (r RetiredUsageResource, ok bool) {
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		r = RetiredUsageResource{ResourceKind: ResourceKindPostgres, Display: o.Spec.Name, Public: o.Spec.Public, Tier: o.Spec.Plan}
	case *appv1alpha1.KeyValue:
		r = RetiredUsageResource{ResourceKind: ResourceKindKeyValue, Display: o.Spec.Name, Public: o.Spec.Public, Tier: o.Spec.Plan}
	default:
		return RetiredUsageResource{}, false
	}
	r.WorkspaceID = obj.GetLabels()[core.LabelTenant]
	r.ResourceID, r.Name, r.Namespace = obj.GetName(), obj.GetName(), obj.GetNamespace()
	r.CreatedAt = core.CreatedAt(obj).UTC()
	return r, r.WorkspaceID != ""
}

// RecordRetiredUsageResource stores r, retired now. Retiring the same resource
// again (a delete retried after one that failed) replaces the record.
func (s *PGStore) RecordRetiredUsageResource(ctx context.Context, r RetiredUsageResource) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO usage_retired_resources (resource_kind, resource_id, workspace_id, name, namespace, display_name, public, tier, service_type, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 ON CONFLICT (resource_kind, resource_id) DO UPDATE SET
		   workspace_id = EXCLUDED.workspace_id, name = EXCLUDED.name, namespace = EXCLUDED.namespace,
		   display_name = EXCLUDED.display_name, public = EXCLUDED.public, tier = EXCLUDED.tier,
		   service_type = EXCLUDED.service_type, created_at = EXCLUDED.created_at, retired_at = EXCLUDED.retired_at`,
		NormalizeResourceKind(r.ResourceKind), r.ResourceID, r.WorkspaceID, r.Name, r.Namespace, r.Display, r.Public, r.Tier, r.ServiceType, r.CreatedAt.UTC())
	return err
}

// ListRetiredUsageResources returns the resources retired at or after since
// whose workspace still exists.
func (s *PGStore) ListRetiredUsageResources(ctx context.Context, since time.Time) ([]RetiredUsageResource, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT r.resource_kind, r.resource_id, r.workspace_id, r.name, r.namespace, r.display_name, r.public, r.tier, r.service_type, r.created_at, r.retired_at,
		        i.routers, i.direct
		 FROM usage_retired_resources AS r
		 LEFT JOIN usage_egress_identities AS i ON r.resource_kind = 'service' AND i.service_id = r.resource_id
		 WHERE r.retired_at >= $1 AND EXISTS (SELECT 1 FROM tenants AS t WHERE t.id = r.workspace_id)
		 ORDER BY r.retired_at, r.resource_kind, r.resource_id`, since.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetiredUsageResource
	for rows.Next() {
		var r RetiredUsageResource
		var routers []string
		var direct *bool
		if err := rows.Scan(&r.ResourceKind, &r.ResourceID, &r.WorkspaceID, &r.Name, &r.Namespace, &r.Display, &r.Public, &r.Tier, &r.ServiceType, &r.CreatedAt, &r.RetiredAt,
			&routers, &direct); err != nil {
			return nil, err
		}
		if direct != nil {
			r.Egress = &EgressIdentity{Routers: routers, Direct: *direct}
		}
		r.CreatedAt, r.RetiredAt = r.CreatedAt.UTC(), r.RetiredAt.UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// PruneRetiredUsageResources drops records retired before before — their
// hours are past the meters' catch-up window — and records whose workspace no
// longer exists, which has no usage left to write.
//
// An egress identity goes with the last record that needs it: once its App is
// neither live nor retired, nothing will meter it again. A cron job's kept runs
// go with its record.
func (s *PGStore) PruneRetiredUsageResources(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx,
		`DELETE FROM usage_retired_resources AS r
		 WHERE r.retired_at < $1 OR NOT EXISTS (SELECT 1 FROM tenants AS t WHERE t.id = r.workspace_id)`,
		before.UTC())
	if err != nil {
		return 0, err
	}
	if _, err := s.Pool.Exec(ctx,
		`DELETE FROM usage_egress_identities AS i
		 WHERE NOT EXISTS (SELECT 1 FROM apps AS a WHERE a.id = i.service_id)
		   AND NOT EXISTS (SELECT 1 FROM usage_retired_resources AS r WHERE r.resource_kind = 'service' AND r.resource_id = i.service_id)`); err != nil {
		return 0, err
	}
	if _, err := s.Pool.Exec(ctx,
		`DELETE FROM usage_retired_cron_runs AS c
		 WHERE NOT EXISTS (SELECT 1 FROM usage_retired_resources AS r WHERE r.resource_kind = 'service' AND r.resource_id = c.app_id)`); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

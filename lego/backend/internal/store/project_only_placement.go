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
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The placement repair of w1/m764. On Render a service, Postgres or Key Value
// belongs to a project only through one of its environments. bex used to
// allow a resource in a project with no environment; no write makes one any
// more, and this repair settles the ones that exist. Each moves into the
// first environment of its project, oldest first, that is not protected,
// isolated or IP-restricted: joining it changes neither who may change the
// resource nor how it is reached, and pods take the environment's label in
// place, without a restart. A resource whose project has no such environment
// leaves the project instead, which changes nothing about how it runs.

// placementRepairCaller is the caller the repair's audit rows name, as a
// worker's system rows name the worker (core.RecordDatabaseSystemEffect).
const placementRepairCaller = "placement-repair"

// projectOnlyGrace keeps the repair off a datastore placed in the last two
// minutes: a membership write that moves one between projects writes its
// project label before its environment label, and one caught between the two
// is not project-only.
const projectOnlyGrace = 2 * time.Minute

// SettledPlacement is one resource the repair moved: Kind is a ResourceKind*,
// and EnvironmentID is the environment it joined, "" when it left ProjectID
// instead.
type SettledPlacement struct {
	Kind          string
	ID            string
	TenantID      string
	ProjectID     string
	EnvironmentID string
}

// firstOpenEnvironment is the repair's choice among a project's environments,
// listed oldest first: the first that is not protected, isolated or
// IP-restricted.
func firstOpenEnvironment(environments []Environment) (Environment, bool) {
	for _, e := range environments {
		if !e.ACLBearing() {
			return e, true
		}
	}
	return Environment{}, false
}

// SettleProjectOnlyServices settles every service row in a project with no
// environment, one UPDATE per project in one transaction over the rows it
// locks, and records each move as the service_moved row of a system caller.
// Rows another replica's run holds are skipped, and a row a concurrent write
// placed meanwhile is not one any more, so the repair is safe to run twice,
// and on several replicas at once.
func (s *PGStore) SettleProjectOnlyServices(ctx context.Context) ([]core.ServicePlacementChange, error) {
	var changes []core.ServicePlacementChange
	tenants := map[string]string{}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		loose, err := queryServicePlacements(ctx, tx,
			`SELECT id, name, project_id, environment_id FROM apps
			 WHERE project_id IS NOT NULL AND environment_id IS NULL AND type <> '`+TypeBuildSource+`'
			 ORDER BY name FOR UPDATE SKIP LOCKED`)
		if err != nil || len(loose) == 0 {
			return err
		}
		byProject := map[string][]string{}
		locked := make([]string, len(loose))
		for i, p := range loose {
			byProject[*p.projectID] = append(byProject[*p.projectID], p.id)
			locked[i] = p.id
		}
		for projectID, serviceIDs := range byProject {
			environments, err := listEnvironments(ctx, tx, projectID)
			if err != nil {
				return err
			}
			first, _ := firstOpenEnvironment(environments)
			if _, err := tx.Exec(ctx,
				`UPDATE apps SET environment_id = NULLIF($2::text, ''),
				        project_id = CASE WHEN $2::text = '' THEN NULL ELSE project_id END,
				        updated_at = now()
				 WHERE project_id = $1 AND environment_id IS NULL AND id = ANY($3)`,
				projectID, first.ID, serviceIDs); err != nil {
				return err
			}
		}
		after, err := queryServicePlacements(ctx, tx, `SELECT id, name, project_id, environment_id FROM apps WHERE id = ANY($1)`, locked)
		if err != nil {
			return err
		}
		changes = placementChanges(loose, after)
		rows, err := tx.Query(ctx, `SELECT id, tenant_id FROM apps WHERE id = ANY($1)`, locked)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, tenant string
			if err := rows.Scan(&id, &tenant); err != nil {
				return err
			}
			tenants[id] = tenant
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for _, c := range changes {
		ev := core.AuditEvent{
			Verb: core.AuditVerbEnvironmentServiceMoved, Resource: core.WorkspaceObject(tenants[c.ServiceID]), Target: core.ServiceTarget(c.ServiceID),
			Outcome: core.AuditAllowed, At: now, Caller: placementRepairCaller, CallerMethod: "internal",
			ProjectFrom: c.ProjectFrom, ProjectTo: c.ProjectTo, EnvironmentFrom: c.EnvironmentFrom, EnvironmentTo: c.EnvironmentTo,
		}
		if err := s.Record(ctx, ev); err != nil {
			log.Printf("placement repair: record a service move: %v", err)
		}
	}
	return changes, nil
}

// projectOnlySettler is what the repair needs of the store; *PGStore has it.
type projectOnlySettler interface {
	SettleProjectOnlyServices(ctx context.Context) ([]core.ServicePlacementChange, error)
	ListEnvironments(ctx context.Context, projectID string) ([]Environment, error)
	Record(ctx context.Context, ev core.AuditEvent) error
}

// SettleProjectOnlyResources runs the repair once: the service rows, then the
// Postgres and Key Value CRs this control plane owns. bex-api starts it with
// its projector, so every deploy runs it; the projector then mirrors each
// settled row's environment onto its App CR, whose pods the operator
// relabels in place. It logs counts only.
func (r *Reconciler) SettleProjectOnlyResources(ctx context.Context) ([]SettledPlacement, error) {
	st, ok := r.Store.(projectOnlySettler)
	if !ok {
		return nil, nil
	}
	changes, err := st.SettleProjectOnlyServices(ctx)
	if err != nil {
		return nil, fmt.Errorf("settle project-only services: %w", err)
	}
	settled := make([]SettledPlacement, 0, len(changes))
	for _, c := range changes {
		p := SettledPlacement{Kind: ResourceKindService, ID: c.ServiceID}
		if c.ProjectFrom != nil {
			p.ProjectID = *c.ProjectFrom
		}
		if c.EnvironmentTo != nil {
			p.EnvironmentID = *c.EnvironmentTo
		}
		settled = append(settled, p)
	}
	if len(settled) > 0 {
		r.Kick()
	}
	datastores, err := r.settleProjectOnlyDatastores(ctx, st, time.Now())
	settled = append(settled, datastores...)
	logSettled(settled)
	return settled, err
}

func logSettled(settled []SettledPlacement) {
	type tally struct{ placed, ungrouped int }
	counts := map[string]tally{}
	for _, p := range settled {
		c := counts[p.Kind]
		if p.EnvironmentID != "" {
			c.placed++
		} else {
			c.ungrouped++
		}
		counts[p.Kind] = c
	}
	for _, kind := range []string{ResourceKindService, ResourceKindPostgres, ResourceKindKeyValue} {
		if c := counts[kind]; c.placed+c.ungrouped > 0 {
			log.Printf("placement repair: %d project-only %s placed in an environment, %d taken out of their project", c.placed, kind, c.ungrouped)
		}
	}
}

// settleProjectOnlyDatastores settles every Postgres and Key Value CR that
// carries a project and no environment, with the ownership checks of the
// projector's datastore placement repair. A CR changed since it was listed
// conflicts and is left for the next run.
func (r *Reconciler) settleProjectOnlyDatastores(ctx context.Context, st projectOnlySettler, now time.Time) ([]SettledPlacement, error) {
	repair := newDatastorePlacementRepair(r)
	if repair == nil {
		return nil, nil
	}
	hasProject, _ := labels.NewRequirement(core.LabelProject, selection.Exists, nil)
	noEnvironment, _ := labels.NewRequirement(core.LabelEnvironment, selection.DoesNotExist, nil)
	selector := client.MatchingLabelsSelector{Selector: labels.NewSelector().Add(*hasProject, *noEnvironment)}
	var databases appv1alpha1.DatabaseList
	if err := r.Client.List(ctx, &databases, selector); err != nil {
		return nil, fmt.Errorf("list project-only Postgres: %w", err)
	}
	var keyValues appv1alpha1.KeyValueList
	if err := r.Client.List(ctx, &keyValues, selector); err != nil {
		return nil, fmt.Errorf("list project-only Key Value: %w", err)
	}
	var objects []client.Object
	for i := range databases.Items {
		objects = append(objects, &databases.Items[i])
	}
	for i := range keyValues.Items {
		objects = append(objects, &keyValues.Items[i])
	}
	var settled []SettledPlacement
	var errs []error
	for _, obj := range objects {
		p, ok, err := repair.settleProjectOnly(ctx, st, obj, now)
		if err != nil {
			errs = append(errs, err)
		}
		if !ok {
			continue
		}
		settled = append(settled, p)
		verb, target := datastoreMoveRecord(p)
		if err := st.Record(ctx, core.AuditEvent{
			Verb: verb, Resource: core.WorkspaceObject(p.TenantID), Target: target, Outcome: core.AuditAllowed,
			At: now.UTC(), Caller: placementRepairCaller, CallerMethod: "internal",
		}); err != nil {
			log.Printf("placement repair: record a %s move: %v", p.Kind, err)
		}
	}
	return settled, errors.Join(errs...)
}

// datastoreMoveRecord is the verb and target of a settled datastore's row: the
// placement write the repair stands in for.
func datastoreMoveRecord(p SettledPlacement) (verb, target string) {
	if p.Kind == ResourceKindKeyValue {
		if p.EnvironmentID == "" {
			return core.AuditVerbKeyValueUngroup, core.KeyValueTarget(p.ID)
		}
		return core.AuditVerbKeyValueSetEnvironmentID, core.KeyValueTarget(p.ID)
	}
	if p.EnvironmentID == "" {
		return core.AuditVerbPostgresUngroup, core.DatabaseTarget(p.ID)
	}
	return core.AuditVerbPostgresSetEnvironmentID, core.DatabaseTarget(p.ID)
}

// settleProjectOnly moves one project-only datastore into its project's first
// open environment, or takes it out of the project when there is none. Only
// labels change: an open environment admits every source, so its member needs
// no inbound-IP layer (the projected layer stays nil, as it is now), the spec
// and its generation stay put, and the operator relabels the pods in place.
func (p *datastorePlacementRepair) settleProjectOnly(ctx context.Context, st projectOnlySettler, obj client.Object, now time.Time) (SettledPlacement, bool, error) {
	placement := obj.GetLabels()
	projectID := placement[core.LabelProject]
	if obj.GetDeletionTimestamp() != nil || projectID == "" || placement[core.LabelEnvironment] != "" {
		return SettledPlacement{}, false, nil
	}
	if touched, err := time.Parse(time.RFC3339Nano, obj.GetAnnotations()[resourcemeta.UpdatedAtAnnotation]); err == nil && now.Sub(touched) < projectOnlyGrace {
		return SettledPlacement{}, false, nil
	}
	workspace, err := p.owned(ctx, obj)
	if errors.Is(err, errAnotherControlPlane) {
		return SettledPlacement{}, false, nil
	}
	if err != nil {
		return SettledPlacement{}, false, err
	}
	project, err := p.project(ctx, projectID)
	switch {
	case errors.Is(err, ErrNotFound):
		// A project that is gone is the projector's datastore repair's to clear.
		return SettledPlacement{}, false, nil
	case err != nil:
		return SettledPlacement{}, false, fmt.Errorf("read project of %s/%s: %w", obj.GetNamespace(), obj.GetName(), err)
	case project.TenantID != workspace:
		return SettledPlacement{}, false, fmt.Errorf("datastore %s/%s project belongs to another workspace", obj.GetNamespace(), obj.GetName())
	}
	environments, err := p.projectEnvironments(ctx, st, projectID)
	if err != nil {
		return SettledPlacement{}, false, fmt.Errorf("list the environments of %s/%s's project: %w", obj.GetNamespace(), obj.GetName(), err)
	}
	kind := ResourceKindPostgres
	if _, ok := obj.(*appv1alpha1.KeyValue); ok {
		kind = ResourceKindKeyValue
	}
	settled := SettledPlacement{Kind: kind, ID: obj.GetName(), TenantID: workspace, ProjectID: projectID}
	before := obj.DeepCopyObject().(client.Object)
	if e, ok := firstOpenEnvironment(environments); ok {
		placement[core.LabelEnvironment] = e.ID
		settled.EnvironmentID = e.ID
	} else {
		delete(placement, core.LabelProject)
	}
	obj.SetLabels(placement)
	resourcemeta.Touch(obj, now)
	// Comparing resourceVersion makes a concurrent placement win.
	if err := p.reconciler.Client.Patch(ctx, obj, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})); err != nil {
		return SettledPlacement{}, false, fmt.Errorf("settle %s/%s: %w", obj.GetNamespace(), obj.GetName(), err)
	}
	return settled, true, nil
}

// projectEnvironments lists projectID's environments once per run.
func (p *datastorePlacementRepair) projectEnvironments(ctx context.Context, st projectOnlySettler, projectID string) ([]Environment, error) {
	if value, ok := p.projectEnvironmentLists[projectID]; ok {
		return value.value, value.err
	}
	value, err := st.ListEnvironments(ctx, projectID)
	p.projectEnvironmentLists[projectID] = placementLookup[[]Environment]{value: value, err: err}
	return value, err
}

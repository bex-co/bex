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

package apps

import (
	"context"
	"errors"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// previewStackCreates runs, for each resource the apply would create, the plan
// that create runs before its first write (w5/m126), so a preview refuses what
// the apply would: a taken name, a claimed host, a registry credential that
// cannot apply, the create-time secret limits, and admission (the CRD's rules
// and the plan's count cap). plan is the current-state plan; its create actions
// are the resources the apply creates. A refusal comes back located at its
// resource; any other failure (a store or cluster read) is returned.
func (s *Service) previewStackCreates(ctx context.Context, st parsedStack, plan BlueprintPlan, snap *workspaceSnapshot) (blueprintResourceErrors, error) {
	creates := map[BlueprintResourceKind]map[string]bool{}
	for _, action := range plan.Actions {
		if action.Operation != BlueprintPlanCreate {
			continue
		}
		if creates[action.Kind] == nil {
			creates[action.Kind] = map[string]bool{}
		}
		creates[action.Kind][action.Name] = true
	}
	if len(creates) == 0 {
		return nil, nil
	}
	ctx, err := s.withStackWorkspaceIPLayer(ctx)
	if err != nil {
		return nil, err
	}
	// planned is each kind's creates in the order the apply makes them.
	planned := map[BlueprintResourceKind][]string{}
	var refused blueprintResourceErrors
	// record notes a planned create and its plan's answer: a manifest problem
	// is a refusal at the resource, any other error ends the preview.
	record := func(kind BlueprintResourceKind, name string, err error) error {
		planned[kind] = append(planned[kind], name)
		if err == nil {
			return nil
		}
		if !blueprintManifestProblem(err) {
			return err
		}
		refused = append(refused, blueprintResourceError{kind: kind, name: name, err: err})
		return nil
	}
	for _, b := range st.buildSources {
		if !creates[BlueprintResourceBuildSource][b.name] {
			continue
		}
		err := resourcemeta.CheckRequestedRegion(b.region)
		if err == nil {
			req := b.svc.req
			req.Name = ids.New(ids.BuildSource)
			var desired appv1alpha1.AppSpec
			if desired, err = blueprintReadSpec(ctx, req); err == nil {
				req.buildSource.shape(&desired)
				_, err = s.planStackApp(ctx, req, desired)
			}
		}
		if fatal := record(BlueprintResourceBuildSource, b.name, err); fatal != nil {
			return nil, fatal
		}
	}
	// A link to an existing build source is checked as the apply's is.
	if st.linksBuildSources() {
		carriers, err := snap.buildSources(ctx)
		if err != nil {
			return nil, err
		}
		st.services = slices.Clone(st.services)
		st.resolveBuildSourceIDs(carriers)
	}
	for _, svc := range st.services {
		if !creates[BlueprintResourceService][svc.req.Name] {
			continue
		}
		svc = withoutFreeWorkerPlan(svc, nil)
		desired, err := blueprintReadSpec(ctx, svc.req)
		if err == nil {
			_, err = s.planStackApp(ctx, svc.req, desired)
		}
		if apierrors.IsAlreadyExists(err) {
			var readErr error
			if err, readErr = previewNameHeld(ctx, svc.req.Name, snap); readErr != nil {
				return nil, readErr
			}
		}
		if fatal := record(BlueprintResourceService, svc.req.Name, err); fatal != nil {
			return nil, fatal
		}
	}
	// The apply's grouping assignment needs environments it creates, so a
	// preview plans each datastore ungrouped; grouping adds only environment
	// membership (labels and an allow-list), which admission does not judge.
	// The one-free-Postgres rule is the plan's: it judges a free create
	// together with the file's moves onto free (blueprintFreeDatabaseRefusals).
	tenantID, scoped := s.Tenant(ctx)
	for _, db := range st.databases {
		if !creates[BlueprintResourcePostgres][db.name] {
			continue
		}
		d, err := s.planStackDatabase(ctx, db, core.EnvironmentAssignment{})
		if err == nil {
			err = postgres.CountCap.CreateError(s.DryRunCreate(ctx, d))
		}
		if fatal := record(BlueprintResourcePostgres, db.name, err); fatal != nil {
			return nil, fatal
		}
	}
	// The one-free-Key-Value rule is the plan's, judged on the workspace the
	// whole file leaves (blueprintFreeKeyValueRefusals) — a store the file
	// moves off free frees the slot for a create, whatever the file order,
	// and every claim past the first is refused naming the holder.
	if len(st.keyValues) > 0 {
		liveKeyValues, err := snap.keyValues(ctx)
		if err != nil {
			return nil, err
		}
		freeKeyValueSlots, err := snap.freeKeyValueSlots(ctx)
		if err != nil {
			return nil, err
		}
		freeKeyValueRefusals := blueprintFreeKeyValueRefusals(st.keyValues, func(name string) *appv1alpha1.KeyValue {
			existing, _ := uniqueKeyValueByDisplayName(liveKeyValues.Items, scoped, tenantID, name)
			return existing
		}, freeKeyValueSlots)
		for _, kv := range st.keyValues {
			if !creates[BlueprintResourceKeyValue][kv.name] {
				continue
			}
			err := freeKeyValueRefusals[kv.name]
			// A paused tier is refused here as the apply refuses it: without this
			// the preview says valid and prices a store the create then rejects
			// with INSTANCE_TYPE_UNAVAILABLE (compute's paused-tier rule).
			if err == nil {
				err = keyvalue.ErrPausedPlan(kv.spec.Plan, "")
			}
			if err == nil {
				var resource *appv1alpha1.KeyValue
				if resource, err = s.planStackKeyValue(ctx, kv, core.EnvironmentAssignment{}); err == nil {
					err = keyvalue.CountCap.CreateError(s.DryRunCreate(ctx, resource))
				}
			}
			if fatal := record(BlueprintResourceKeyValue, kv.name, err); fatal != nil {
				return nil, fatal
			}
		}
	}
	overGroups, err := s.previewEnvGroupCreates(ctx, st, creates[BlueprintResourceEnvVarGroup])
	if err != nil {
		return nil, err
	}
	refused = append(refused, overGroups...)
	overCap, err := s.previewStackCountCaps(ctx, planned, refused)
	if err != nil {
		return nil, err
	}
	overBuildSources, err := s.previewBuildSourceCeiling(ctx, planned[BlueprintResourceBuildSource], refused)
	if err != nil {
		return nil, err
	}
	return append(append(refused, overCap...), overBuildSources...), nil
}

// refuseStackCreates is previewStackCreates as an apply's preflight, run on
// the apply's own current-state plan (actions) before its first write, so a
// create validate refuses writes nothing: it was refused by its own create,
// after the stack's projects, environments, env groups, datastores and build
// sources were written (w34-routine/300). st comes with its registry
// credentials resolved, as validate's does. The preview writes nothing, so
// its questions share one memo, as validate's do; the apply asks its own.
func (s *Service) refuseStackCreates(ctx context.Context, st parsedStack, actions []BlueprintPlanAction, snap *workspaceSnapshot) error {
	refused, err := s.previewStackCreates(core.WithRequestMemo(ctx), st, BlueprintPlan{Actions: actions}, snap)
	if err != nil {
		return err
	}
	if len(refused) > 0 {
		return refused
	}
	return nil
}

// previewEnvGroupCreates refuses the first env group the stack creates past
// the workspace's group limit (EnvGroupCreatesFit), in the order the apply
// creates them. Each create's own check sees today's count, so a file whose
// groups fit one at a time but not together passed until the first past the
// limit, after the file's groupings and earlier groups were written
// (w22/m1210).
func (s *Service) previewEnvGroupCreates(ctx context.Context, st parsedStack, creates map[string]bool) (blueprintResourceErrors, error) {
	if s.EnvGroupCreatesFit == nil || len(creates) == 0 {
		return nil, nil
	}
	var names []string
	for _, g := range st.envGroups {
		if creates[g.name] {
			names = append(names, g.name)
		}
	}
	fits, err := s.EnvGroupCreatesFit(ctx, len(names))
	if err == nil || fits >= len(names) {
		return nil, nil
	}
	if !blueprintManifestProblem(err) {
		return nil, err
	}
	return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: names[fits], err: err}}, nil
}

// previewBuildSourceCeiling refuses the first planned build source create past
// the workspace's plan ceiling (QuotaCapsForPlan.BuildSources, BUILD_SOURCE_LIMIT).
// When room <= 0, each create's own planNewApp already ran checkBuildSourceCeiling.
func (s *Service) previewBuildSourceCeiling(ctx context.Context, names []string, refused blueprintResourceErrors) (blueprintResourceErrors, error) {
	if len(names) == 0 {
		return nil, nil
	}
	tenantID, _ := s.Tenant(ctx)
	room, limit, ok, err := s.buildSourceCeilingRoom(ctx, tenantID)
	if err != nil || !ok || room <= 0 || int64(len(names)) <= room {
		return nil, err
	}
	first := names[room]
	if refused.refuses(BlueprintResourceBuildSource, first) {
		return nil, nil
	}
	return blueprintResourceErrors{{
		kind: BlueprintResourceBuildSource,
		name: first,
		err:  errBuildSourceLimit(limit),
	}}, nil
}

// previewStackCountCaps refuses the first new resource of each kind past the
// workspace's count cap. Each create's own dry-run sees today's count, so a
// stack creating several can pass every one while the apply's later creates
// are refused. A workspace with no quota yet has no cap to bind.
func (s *Service) previewStackCountCaps(ctx context.Context, planned map[BlueprintResourceKind][]string, refused blueprintResourceErrors) (blueprintResourceErrors, error) {
	// One create of a kind is its own dry-run's to judge.
	several := false
	for _, names := range planned {
		several = several || len(names) > 1
	}
	if !several {
		return nil, nil
	}
	tenantID, _ := s.Tenant(ctx)
	quota := &corev1.ResourceQuota{}
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: s.TenantNamespace(tenantID), Name: core.TenantQuotaName}, quota); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	var overCap blueprintResourceErrors
	for _, kind := range []struct {
		kind     BlueprintResourceKind
		countCap core.CountCap
	}{
		{BlueprintResourceService, serviceCountCap},
		{BlueprintResourcePostgres, postgres.CountCap},
		{BlueprintResourceKeyValue, keyvalue.CountCap},
	} {
		names := planned[kind.kind]
		room, limit, ok := kind.countCap.Room(quota)
		// With no room, every create's own dry-run has already been refused.
		if !ok || room <= 0 || int64(len(names)) <= room {
			continue
		}
		first := names[room]
		if refused.refuses(kind.kind, first) {
			continue
		}
		overCap = append(overCap, blueprintResourceError{kind: kind.kind, name: first, err: kind.countCap.Exceeded(limit)})
	}
	return overCap, nil
}

// previewNameHeld answers a planned service create whose dry-run admission
// passed but whose App object name storage found taken (the API server checks
// the name last). The plan creates only names the workspace snapshot lacks, so
// the holder is normally the customer's just-deleted service still in its
// teardown: the create is planned, and approving it creates the service under
// its own object name beside the old App (w2/m365). Any other holder is the
// name conflict a create would meet.
func previewNameHeld(ctx context.Context, name string, snap *workspaceSnapshot) (refusal, fatal error) {
	deleting, err := snap.serviceDeleting(ctx, name)
	if err != nil {
		return nil, err
	}
	if deleting {
		return nil, nil
	}
	return errServiceNameInUse(name), nil
}

// blueprintManifestProblem reports a refusal the manifest can fix, which a
// preview reports at its resource rather than failing on.
func blueprintManifestProblem(err error) bool {
	return errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrConflict)
}

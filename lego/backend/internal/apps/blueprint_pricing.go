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
	"cmp"
	"context"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintEstimatedPricing projects a validated parsed stack to its always-on
// monthly cost (the Render blueprint "Estimated pricing" panel, on bex's
// price sheet). It prices what bex would actually provision: plans resolve
// through the same defaults the create path applies (omitted service plan ⇒
// the paid default, omitted database plan ⇒ basic-256mb, omitted Key Value
// plan ⇒ starter, omitted database storage ⇒ Render's default size for the
// plan); the parse has already written the datastore defaults into each spec.
// Those are create defaults: callers pass stackAtKeptSettings, so an existing
// resource is priced with the plan, disk, scaling, storage, standby and
// replicas it keeps where its entry omits them.
// Static sites run no instance, so they carry no line; a persistent service
// disk rides its service's line as a provisioned-storage figure (ADR082 D8).
// Free tiers and runtime-dependent costs (cron, autoscaling, multi-instance)
// are handled by the estimator itself.
func blueprintEstimatedPricing(st parsedStack) *pricing.MonthlyEstimate {
	resources := make([]pricing.MonthlyResource, 0, len(st.services)+len(st.databases)+len(st.keyValues))
	for _, svc := range st.services {
		svcType := effectiveType(svc.req.Type)
		if svcType == appv1alpha1.TypeStaticSite {
			continue
		}
		tier, err := resolveTierForType(svcType, svc.req.Plan)
		if err != nil {
			continue // parse already rejected invalid plans; never reached on a valid stack
		}
		resources = append(resources, pricing.MonthlyResource{
			Name:         svc.req.Name,
			ResourceKind: store.ResourceKindService,
			Tier:         tier,
			TierLabel:    tierDisplayName(tier),
			Instances:    int(svc.req.Replicas),
			Autoscaling:  svc.req.Autoscaling != nil,
			Cron:         svcType == appv1alpha1.TypeCronJob,
			// Render's Blueprint panel shows a Disks group; bex's absence of one
			// used to be a recorded divergence (ADR018) because disks were a
			// non-goal. The disk rides its service's line as a storage figure,
			// the same shape a datastore's volume does.
			StorageGB: blueprintDiskSizeGB(svc.req.Disk),
		})
	}
	for _, db := range st.databases {
		resources = append(resources, pricing.MonthlyResource{
			Name:         db.name,
			ResourceKind: store.ResourceKindPostgres,
			Tier:         db.spec.Plan,
			// The Postgres family's own spelling, so the Blueprint panel names a
			// plan exactly as the Postgres plan picker does (1c-2g, Basic 256MB).
			TierLabel:        postgres.TierDisplayName(db.spec.Plan),
			StorageGB:        postgres.DatabaseStorageHighWater(&appv1alpha1.Database{Spec: db.spec}),
			HighAvailability: db.spec.HighAvailability,
			ReadReplicas:     len(db.spec.ReadReplicas),
		})
	}
	for _, kv := range st.keyValues {
		plan := kv.spec.Plan
		storage := kv.spec.StorageGB
		if t, ok := tiers.Valkey.ByID(plan); ok {
			storage = max(storage, t.StorageGB)
		}
		resources = append(resources, pricing.MonthlyResource{
			Name:         kv.name,
			ResourceKind: store.ResourceKindKeyValue,
			Tier:         plan,
			// The Key Value family's own spelling (3g → "3 GB",
			// pro_plus → "Pro Plus"), as its plan picker shows it — the
			// compute title-caser would render "3g" and "Pro_plus".
			TierLabel: keyvalue.TierDisplayName(plan),
			StorageGB: storage,
		})
	}
	est := pricing.Default.MonthlyEstimate(resources)
	return &est
}

// stackAtKeptSettings is st with each entry that names an existing resource on
// that resource's own billed settings where the entry omits them: the plan
// (w33/006), a service's disk or its size, instance count and autoscaling, and a
// Postgres's storage, standby and read replicas (w34-routine/339). The parse
// writes each kind's create default, or nothing, into an omitted field, but a
// sync or adopt keeps an existing resource's value, as Render "retains the
// current compute plan for an existing service" (BlueprintServiceFieldPolicies,
// ApplyBlueprintDatabaseSpec, ApplyBlueprintKeyValueSpec). The default is what
// a create costs, not what this apply leaves running, so the estimate and the
// paid-intent gate both read this stack. Existence is the apply's own lookup:
// the snapshot's services by manifest name, a datastore by its unique display
// name. Without a cluster client nothing exists. st itself is not changed: the
// apply writes from the parse.
func (s *Service) stackAtKeptSettings(ctx context.Context, st parsedStack, snap *workspaceSnapshot) (parsedStack, error) {
	if s.Client == nil {
		return st, nil
	}
	omits := func(fields map[string]BlueprintField, name string) bool {
		_, declared := fields[name]
		return !declared
	}
	// A service with no field record is re-applied whole, plan included
	// (applyBlueprintServiceSpec), so only a recorded omission keeps a setting.
	recorded := func(svc parsedService) bool { return svc.fields != nil }
	if slices.ContainsFunc(st.services, recorded) {
		services, err := snap.services(ctx)
		if err != nil {
			return parsedStack{}, err
		}
		st.services = slices.Clone(st.services)
		for i := range st.services {
			svc := &st.services[i]
			live := services[svc.req.Name]
			if live == nil || !recorded(*svc) {
				continue
			}
			if omits(svc.fields, "plan") {
				// An untiered service runs on the catalog default, as
				// normalizeTierOrPlan reads an empty plan.
				svc.req.Plan = cmp.Or(live.Spec.Tier, tiers.Compute.Default().ID)
			}
			if omits(svc.fields, "disk") {
				svc.req.Disk = serviceDiskView(live.Spec.Disk)
			} else if svc.req.Disk != nil && live.Spec.Disk != nil && blueprintOmitsDiskSize(svc.fields) {
				kept := *svc.req.Disk
				kept.SizeGB = live.Spec.Disk.SizeGB
				svc.req.Disk = &kept
			}
			// numInstances leaves autoscaling as it is, and is not applied
			// beside a scaling block (probeBlueprintServiceSpec).
			if omits(svc.fields, "scaling") {
				if kept := autoscalingView(live); kept.Enabled {
					svc.req.Autoscaling = &SetAutoscalingRequest{
						MinInstances:        kept.MinInstances,
						MaxInstances:        kept.MaxInstances,
						TargetCPUPercent:    kept.TargetCPUPercent,
						TargetMemoryPercent: kept.TargetMemoryPercent,
					}
				}
			}
			if omits(svc.fields, "numInstances") || !omits(svc.fields, "scaling") {
				svc.req.Replicas = live.Spec.Replicas
			}
		}
	}
	tenantID, scoped := s.Tenant(ctx)
	if len(st.databases) > 0 {
		databases, err := snap.databases(ctx)
		if err != nil {
			return parsedStack{}, err
		}
		st.databases = slices.Clone(st.databases)
		for i := range st.databases {
			db := &st.databases[i]
			live, _ := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, db.name)
			if live == nil {
				continue
			}
			if omits(db.fields, "plan") {
				db.spec.Plan = cmp.Or(live.Spec.Plan, tiers.Postgres.Default().ID)
			}
			if omits(db.fields, "diskSizeGB") {
				// Storage never shrinks, so a plan change keeps the
				// allocated size and raises it only to the new plan's floor.
				db.spec.StorageGB = postgres.DatabaseStorageBaseline(live, db.spec.Plan)
			}
			if omits(db.fields, "highAvailability") {
				db.spec.HighAvailability = live.Spec.HighAvailability
			}
			if omits(db.fields, "readReplicas") {
				db.spec.ReadReplicas = slices.Clone(live.Spec.ReadReplicas)
			}
		}
	}
	if slices.ContainsFunc(st.keyValues, func(kv parsedKeyValue) bool { return omits(kv.fields, "plan") }) {
		keyValues, err := snap.keyValues(ctx)
		if err != nil {
			return parsedStack{}, err
		}
		st.keyValues = slices.Clone(st.keyValues)
		for i := range st.keyValues {
			kv := &st.keyValues[i]
			if !omits(kv.fields, "plan") {
				continue
			}
			if live, _ := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, kv.name); live != nil {
				kv.spec.Plan = cmp.Or(live.Spec.Plan, tiers.Valkey.Default().ID)
			}
		}
	}
	return st, nil
}

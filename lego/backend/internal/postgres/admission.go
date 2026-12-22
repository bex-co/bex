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
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CheckDatabaseAdmission validates capacity and paid features against the full
// proposed spec. A nil current means creation. Updates preserve existing
// out-of-policy state through unrelated edits and permit disabling features;
// they cannot add capacity or strand features on an unsupported target plan.
// HA keeps its separate presence-aware gate from CheckHighAvailabilityPlan.
func CheckDatabaseAdmission(current *appv1alpha1.Database, desired appv1alpha1.DatabaseSpec) error {
	plan := admissionPlanID(desired.Plan)
	planChanged := current == nil || plan != admissionPlanID(current.Spec.Plan)
	storageChanged := current == nil || desired.StorageGB != current.Spec.StorageGB
	replicasChanged := current == nil || !slices.Equal(desired.ReadReplicas, current.Spec.ReadReplicas)
	// A renamed replica keeps its key, and with it its instance: a set whose
	// keys are the ones in effect adds no capacity (w6/m1160).
	instancesChanged := current == nil || (replicasChanged &&
		!slices.Equal(readReplicaIdentities(desired.ReadReplicas), readReplicaIdentities(current.Spec.ReadReplicas)))
	checkReplicas := len(desired.ReadReplicas) > 0 && (planChanged || storageChanged || instancesChanged)
	checkNames := len(desired.ReadReplicas) > 0 && replicasChanged
	checkAutoscaling := desired.DiskAutoscaling && (planChanged || current == nil || !current.Spec.DiskAutoscaling)
	checkPooler := desired.Pooler && (planChanged || current == nil || !current.Spec.Pooler)
	if !planChanged && !storageChanged && !checkReplicas && !checkNames && !checkAutoscaling && !checkPooler {
		return nil
	}
	if checkNames {
		if err := checkReadReplicaNames(current, desired.ReadReplicas); err != nil {
			return err
		}
	}
	tier, ok := tiers.Postgres.ByID(plan)
	if !ok {
		return UnsupportedPlanError(plan)
	}
	if desired.StorageGB < 0 {
		return core.NewBadRequestError("POSTGRES_STORAGE_INVALID", "diskSizeGB must not be negative", map[string]any{"field": "diskSizeGB"})
	}
	var highWater int32
	if current != nil {
		highWater = DatabaseStorageHighWater(current)
		if storageChanged {
			if err := validateDatabaseStorageResize(current, desired.Plan, &desired.StorageGB); err != nil {
				return err
			}
		}
	}
	storage := tiers.Postgres.EffectiveStorageGB(plan, desired.StorageGB, highWater)
	if planChanged || storageChanged {
		if maximum := tiers.Postgres.MaxStorageGB(plan); storage > maximum {
			code := "POSTGRES_STORAGE_LIMIT_EXCEEDED"
			message := fmt.Sprintf("Postgres storage is limited to %d GB; the requested or allocated size is %d GB", maximum, storage)
			if !tier.SupportsDiskAutoscaling() {
				code = "POSTGRES_STORAGE_PLAN_UNSUPPORTED"
				message = fmt.Sprintf("free Postgres storage is fixed at %d GB; upgrade to a paid plan for %d GB of storage", maximum, storage)
			}
			return core.NewBadRequestError(code, message, map[string]any{"field": "diskSizeGB", "plan": plan, "maxStorageGB": maximum, "storageGB": storage})
		}
	}
	if checkReplicas {
		limit := tier.MaxReadReplicas()
		if limit == 0 {
			// Named as the request spelled the plan, or by its spec-based id
			// when it named none; the remedy fits what the request did: adding
			// replicas, or moving a database that has them (w8/246).
			named := desired.Plan
			if !planChanged || named == "" {
				named = tiers.PostgresSpecID(plan)
			}
			remedy := "choose a plan with at least " + renderCPU(tiers.PostgresReadReplicaMinCPU) + " CPU (for example 0.5c-1g) to add read replicas"
			if current != nil && len(current.Spec.ReadReplicas) > 0 && planChanged {
				remedy = "remove read replicas before selecting this plan"
			}
			return core.NewBadRequestError("POSTGRES_READ_REPLICA_PLAN_UNSUPPORTED",
				fmt.Sprintf("read replicas require a Postgres plan with at least %s CPU; plan %q has %s CPU; %s", renderCPU(tiers.PostgresReadReplicaMinCPU), named, renderCPU(tier.CPU), remedy),
				map[string]any{"field": "readReplicas", "plan": named, "cpu": renderCPU(tier.CPU)})
		}
		if len(desired.ReadReplicas) > limit {
			return core.NewBadRequestError("POSTGRES_READ_REPLICA_LIMIT_EXCEEDED",
				fmt.Sprintf("a Postgres database supports at most %d read replicas", limit),
				map[string]any{"field": "readReplicas", "maxReadReplicas": limit})
		}
		if storage < tiers.PostgresReadReplicaMinStorageGB {
			return core.NewBadRequestError("POSTGRES_READ_REPLICA_STORAGE_UNSUPPORTED",
				fmt.Sprintf("read replicas require at least %d GB of Postgres storage; effective storage is %d GB", tiers.PostgresReadReplicaMinStorageGB, storage),
				map[string]any{"field": "readReplicas", "minStorageGB": tiers.PostgresReadReplicaMinStorageGB, "storageGB": storage})
		}
	}
	if checkAutoscaling && !tier.SupportsDiskAutoscaling() {
		return core.NewBadRequestError("POSTGRES_DISK_AUTOSCALING_PLAN_UNSUPPORTED",
			"disk autoscaling requires a paid Postgres plan; "+paidFeatureRemedy("disk autoscaling", current != nil && current.Spec.DiskAutoscaling, planChanged),
			map[string]any{"field": "enableDiskAutoscaling", "plan": plan})
	}
	if checkPooler && !tier.SupportsConnectionPooling() {
		return core.NewBadRequestError("POSTGRES_CONNECTION_POOL_PLAN_UNSUPPORTED",
			"connection pooling requires a paid Postgres plan; "+paidFeatureRemedy("connection pooling", current != nil && current.Spec.Pooler, planChanged),
			map[string]any{"field": "connectionPool", "plan": plan})
	}
	return nil
}

// paidFeatureRemedy fits a paid-only feature's refusal to what the request
// did, as the read-replica refusal does (w8/246): moving a database that has
// the feature onto the free plan drops it first; asking for it on a free plan
// chooses a paid plan instead (w8/311).
func paidFeatureRemedy(feature string, had, planChanged bool) string {
	if had && planChanged {
		return "disable " + feature + " before selecting the free plan"
	}
	return "choose a paid plan (for example 0.1c-256mb) to enable " + feature
}

// readReplicaNameMaxLength keeps a replica's external SNI label,
// <database id>-ro-<key> (the operator's databaseServerAltDNSNames), within
// one DNS label. Every database id has the same length, so the bound is fixed.
// A new replica's name is its key (ReplaceReadReplicas), so it is bound too.
var readReplicaNameMaxLength = validation.DNS1123LabelMaxLength - len(core.ReadReplicaID(id.Derive(id.Postgres), ""))

// checkReadReplicaNames refuses a replica set the operator cannot address: a
// repeated name or key, or a new replica whose name or key cannot form its
// hostname label. Render's name is a free-form display name, but bex builds a
// new replica's <database id>-ro-<key> from its name, so a new name must be a
// lowercase DNS label. A replica whose key the database already declares is
// kept as it is, with the name a rename gave it, so an unrelated edit never
// strands a replica created before this rule.
func checkReadReplicaNames(current *appv1alpha1.Database, desired []appv1alpha1.DatabaseReadReplica) error {
	kept := map[string]bool{}
	if current != nil {
		for _, r := range current.Spec.ReadReplicas {
			kept[r.IDKey()] = true
		}
	}
	names := make(map[string]bool, len(desired))
	keys := make(map[string]bool, len(desired))
	for _, r := range desired {
		if names[r.Name] || keys[r.IDKey()] {
			return core.NewBadRequestError("POSTGRES_READ_REPLICA_NAME_DUPLICATE",
				"read replica names must be unique",
				map[string]any{"field": "readReplicas"})
		}
		names[r.Name], keys[r.IDKey()] = true, true
		if kept[r.IDKey()] {
			continue
		}
		if !isReplicaHostLabel(r.Name) || (r.Key != "" && !isReplicaHostLabel(r.Key)) {
			return core.NewBadRequestError("POSTGRES_READ_REPLICA_NAME_INVALID",
				fmt.Sprintf("read replica name must be 1-%d lowercase letters, digits or hyphens, starting and ending with a letter or digit; it becomes part of the replica's hostname", readReplicaNameMaxLength),
				map[string]any{"field": "readReplicas", "maxLength": readReplicaNameMaxLength})
		}
	}
	return nil
}

// isReplicaHostLabel reports whether a new replica's name or key can form its
// hostname label, <database id>-ro-<key>.
func isReplicaHostLabel(s string) bool {
	return len(s) <= readReplicaNameMaxLength && len(validation.IsDNS1123Label(s)) == 0
}

func admissionPlanID(plan string) string {
	if plan == "" {
		return tiers.Postgres.Default().ID
	}
	return tiers.Postgres.CanonicalID(plan)
}

// UnknownPlanError is the 400 for a plan no Postgres tier names, listing the
// tier ids, on an update or a recovery. REST's schema gate answers it for an
// update's plan outside Render's enum (w32/121).
func UnknownPlanError() error {
	return fmt.Errorf("%w: %s", core.ErrBadRequest, planChoices())
}

// UnsupportedPlanError is a create's refusal of a plan no Postgres tier names,
// UnknownPlanError coded POSTGRES_PLAN_UNSUPPORTED. Its params name plan unless
// it is "": REST's schema gate answers it for a create, and never echoes a
// submitted value (w32/121).
func UnsupportedPlanError(plan string) error {
	params := map[string]any{"field": "plan"}
	if plan != "" {
		params["plan"] = plan
	}
	return core.NewBadRequestError("POSTGRES_PLAN_UNSUPPORTED", planChoices(), params)
}

func planChoices() string {
	return "plan must be one of " + strings.Join(tiers.Postgres.IDs(), "|")
}

func checkPostgresPatchAdmission(current *appv1alpha1.Database, patch PostgresPatch) error {
	if err := validateDatabaseStorageResize(current, patchPlanID(current, patch), patch.DiskSizeGB); err != nil {
		return err
	}
	if err := checkHighAvailabilityPatch(current, patch.Plan, patch.EnableHighAvailability); err != nil {
		return err
	}
	desired := current.DeepCopy()
	patch.apply(desired)
	return CheckDatabaseAdmission(current, desired.Spec)
}

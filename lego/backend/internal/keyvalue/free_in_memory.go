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

package keyvalue

import (
	"fmt"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// freeInMemoryCode is the stable code for asking an in-memory Free Key Value
// for persistence or a disk it cannot have (w4/m726).
const freeInMemoryCode = "KEY_VALUE_FREE_IN_MEMORY"

// storageInvalidCode and storageLimitExceededCode mirror Postgres's storage
// validation codes for negative and over-cap Key Value storage requests.
const (
	storageInvalidCode       = "KEY_VALUE_STORAGE_INVALID"
	storageLimitExceededCode = "KEY_VALUE_STORAGE_LIMIT_EXCEEDED"
)

// CheckStorage validates a requested Key Value storage size against plan.
// Negative sizes are rejected on every plan; an in-memory plan (free) rejects
// any positive disk size with KEY_VALUE_FREE_IN_MEMORY; paid plans are bounded
// by tiers.Valkey.MaxStorageGB(plan). 0 means the plan default.
func CheckStorage(plan string, storageGB int32) error {
	if storageGB < 0 {
		return core.NewBadRequestError(storageInvalidCode, "storageGB must not be negative",
			map[string]any{"field": "storageGB"})
	}
	if storageGB == 0 {
		return nil
	}
	canonical := tiers.Valkey.CanonicalID(plan)
	if canonical == "" {
		canonical = tiers.Valkey.Default().ID
	}
	if tiers.Valkey.Resolve(canonical).InMemory() {
		return core.NewBadRequestError(freeInMemoryCode,
			fmt.Sprintf("Free Key Value instances have no disk, so storageGB cannot be set on the free plan (got %d); choose a paid plan (starter or larger) for a disk", storageGB),
			map[string]any{"field": "storageGB", "plan": core.FreePlanID})
	}
	if maximum := tiers.Valkey.MaxStorageGB(canonical); maximum > 0 && storageGB > maximum {
		return core.NewBadRequestError(storageLimitExceededCode,
			fmt.Sprintf("Key Value storage is limited to %d GB; requested %d GB", maximum, storageGB),
			map[string]any{"field": "storageGB", "plan": canonical, "maxStorageGB": maximum, "storageGB": storageGB})
	}
	return nil
}

// persistenceDurableDefault is the mode a store takes when it moves from Free
// onto a plan with a volume and names none: the CRD's default, as a new paid
// store gets.
const persistenceDurableDefault = "journal-snapshot"

// inMemory reports whether kv is Render's in-memory Free Key Value (w4/m726):
// it has no volume, so a restart, or a move to a paid plan, deletes its data.
// A Free store created before w4/m726 has a volume, which its
// status.allocatedStorageGB records (the operator leaves it 0 for a store with
// none), and keeps it; so does one whose spec.storageGB asks for one.
func inMemory(kv *appv1alpha1.KeyValue) bool {
	return tiers.Valkey.EffectiveStorageGB(kv.Spec.Plan, kv.Spec.StorageGB, kv.Status.AllocatedStorageGB) == 0
}

// SettleFreeSpec fits next, the spec a store is about to be written with, to
// Render's Free Key Value (render.com/docs/free, w4/m726): in memory, 25 MB,
// no disk. live is the store as it is, nil for a new one; declared says
// whether this write names a persistence mode, which a create's own mode
// always does.
//
//   - A store that stays in memory (a new Free store, or an in-memory one that
//     stays Free) runs without persistence: a new one with no mode gets off,
//     and a durable mode or a disk size asked of it is refused with the remedy,
//     a paid plan.
//   - An in-memory store moving to a paid plan gets a volume there, and with no
//     mode named it takes journal_snapshot, the default a new paid store gets.
//     As on Render, the move deletes its data (the operator replaces its
//     StatefulSet).
//   - A store with a volume, every one created before w4/m726 included, keeps
//     its own persistence.
func SettleFreeSpec(live *appv1alpha1.KeyValue, next *appv1alpha1.KeyValueSpec, declared bool) error {
	if live != nil && !inMemory(live) {
		return nil
	}
	if live == nil {
		declared = declared || next.PersistenceMode != ""
		if err := CheckStorage(next.Plan, next.StorageGB); err != nil {
			return err
		}
	}
	staysInMemory := inMemory(&appv1alpha1.KeyValue{Spec: *next})
	switch {
	case staysInMemory && declared && next.PersistenceMode != appv1alpha1.KeyValuePersistenceOff:
		mode := crdToRender(next.PersistenceMode)
		return core.NewBadRequestError(freeInMemoryCode,
			fmt.Sprintf("Free Key Value instances have no persistence, so persistenceMode must be off on the free plan, not %q; choose a paid plan (starter or larger) for snapshot or journal_snapshot", mode),
			map[string]any{"field": "persistenceMode", "persistenceMode": mode, "plan": core.FreePlanID})
	case staysInMemory && live == nil:
		next.PersistenceMode = appv1alpha1.KeyValuePersistenceOff
	case !staysInMemory && live != nil && !declared:
		next.PersistenceMode = persistenceDurableDefault
	}
	return nil
}

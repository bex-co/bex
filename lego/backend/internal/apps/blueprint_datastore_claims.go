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
	"fmt"
	"maps"
	"slices"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w33/m959: a Blueprint follows its Postgres and Key Value by id. Matched by
// display name alone, a datastore renamed outside the file (REST, GraphQL, MCP
// or the dashboard) was lost: the Blueprint stopped listing it, and the next
// sync created a second, empty, billed one under the declared name, or failed
// on the one-free rule the renamed original held. The Blueprint is the source
// of truth ("if any such changes conflict with Blueprint-defined configuration,
// the next Blueprint sync overwrites them",
// render.com/docs/infrastructure-as-code), so the sync renames it back, as it
// renames an env group back (w8/382). Each claim records the id of the
// datastore it holds (RecordBlueprintResourceID); a claim recorded before that
// has no id and keeps matching by name until the next sync records one.

// datastoreRename is a declared datastore whose claimed id has another name
// now: id is the datastore, current the name it has.
type datastoreRename struct{ id, current string }

// followBlueprintDatastores makes the snapshot read the Postgres and Key
// Value databases blueprintID's claims hold under the names st declares them
// as, so every lookup by declared name in the plan, the validation and the
// apply finds the datastore the claim holds, renamed or not. Each renamed one
// is recorded (renamedDatastore) for the plan's name change and the apply's
// rename back (renameDatastoresBack). A declared name another datastore has
// taken since is refused, naming both: renaming the claimed one back cannot
// take it, and adopting the other would leave the claimed one unmanaged.
// blueprintID "" (a bare validate, a first create) follows nothing.
func (snap *workspaceSnapshot) followBlueprintDatastores(ctx context.Context, blueprintID string, st parsedStack) error {
	if blueprintID == "" || snap.s.Blueprints == nil || (len(st.databases) == 0 && len(st.keyValues) == 0) {
		return nil
	}
	if snap.followed != blueprintID {
		claims, err := snap.s.Blueprints.ListBlueprintResourceClaims(ctx, snap.claimTenantID(ctx), blueprintID)
		if err != nil {
			return fmt.Errorf("reading the Blueprint's resource claims: %w", err)
		}
		declared := blueprintDeclaredClaims(st)
		follow := map[store.BlueprintResourceKey]string{}
		for _, c := range claims {
			if c.ResourceID != "" && declared[c.Key()] && (c.Kind == store.BlueprintClaimDatabase || c.Kind == store.BlueprintClaimKeyValue) {
				follow[c.Key()] = c.ResourceID
			}
		}
		snap.followed, snap.datastoreClaims = blueprintID, follow
		// A kind already listed follows now; one listed later follows then.
		if snap.databaseList != nil {
			snap.followDatabaseClaims()
		}
		if snap.keyValueList != nil {
			snap.followKeyValueClaims()
		}
	}
	// Listing a kind follows its claims, which records its refusals.
	if len(keysOfKind(store.BlueprintClaimDatabase, snap.datastoreClaims)) > 0 {
		if _, err := snap.databases(ctx); err != nil {
			return err
		}
	}
	if len(keysOfKind(store.BlueprintClaimKeyValue, snap.datastoreClaims)) > 0 {
		if _, err := snap.keyValues(ctx); err != nil {
			return err
		}
	}
	refused := append(slices.Clone(snap.datastoreRefusals[store.BlueprintClaimDatabase]), snap.datastoreRefusals[store.BlueprintClaimKeyValue]...)
	if len(refused) > 0 {
		return refused
	}
	return nil
}

// claimTenantID is the workspace the snapshot's claims are read in.
func (snap *workspaceSnapshot) claimTenantID(ctx context.Context) string {
	if snap.tenantID != "" {
		return snap.tenantID
	}
	return snap.s.blueprintTenantID(ctx)
}

// listedDatastores is one listed datastore kind, read and written by index.
type listedDatastores struct {
	n      int
	object func(int) client.Object
	name   func(int) *string
}

func (snap *workspaceSnapshot) listedDatabases() listedDatastores {
	items := snap.databaseList.Items
	return listedDatastores{len(items), func(i int) client.Object { return &items[i] }, func(i int) *string { return &items[i].Spec.Name }}
}

func (snap *workspaceSnapshot) listedKeyValues() listedDatastores {
	items := snap.keyValueList.Items
	return listedDatastores{len(items), func(i int) client.Object { return &items[i] }, func(i int) *string { return &items[i].Spec.Name }}
}

func (snap *workspaceSnapshot) followDatabaseClaims() {
	snap.followClaims(store.BlueprintClaimDatabase, snap.listedDatabases())
}

func (snap *workspaceSnapshot) followKeyValueClaims() {
	snap.followClaims(store.BlueprintClaimKeyValue, snap.listedKeyValues())
}

// keysOfKind is m's keys of kind in declared-name order.
func keysOfKind[V any](kind store.BlueprintClaimKind, m map[store.BlueprintResourceKey]V) []store.BlueprintResourceKey {
	var keys []store.BlueprintResourceKey
	for key := range m {
		if key.Kind == kind {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b store.BlueprintResourceKey) int { return cmp.Compare(a.Name, b.Name) })
	return keys
}

// followClaims gives each listed datastore of kind that a followed claim
// holds under another name the claim's declared name, recording the rename,
// or records the refusal when another datastore has that name.
func (snap *workspaceSnapshot) followClaims(kind store.BlueprintClaimKind, listed listedDatastores) {
	maps.DeleteFunc(snap.datastoreRenames, func(key store.BlueprintResourceKey, _ datastoreRename) bool { return key.Kind == kind })
	delete(snap.datastoreRefusals, kind)
	keys := keysOfKind(kind, snap.datastoreClaims)
	if len(keys) == 0 {
		return
	}
	byID := make(map[string]int, listed.n)
	holder := make(map[string]string, listed.n)
	for i := range listed.n {
		byID[listed.object(i).GetName()] = i
		holder[*listed.name(i)] = listed.object(i).GetName()
	}
	noun := "Postgres database"
	if kind == store.BlueprintClaimKeyValue {
		noun = "Key Value"
	}
	for _, key := range keys {
		id := snap.datastoreClaims[key]
		i, live := byID[id]
		// A claimed datastore that no longer exists is recreated by name, as
		// Render recreates a deleted Blueprint resource.
		if !live || *listed.name(i) == key.Name {
			continue
		}
		current := *listed.name(i)
		if other, taken := holder[key.Name]; taken {
			if snap.datastoreRefusals == nil {
				snap.datastoreRefusals = map[store.BlueprintClaimKind]blueprintResourceErrors{}
			}
			snap.datastoreRefusals[kind] = append(snap.datastoreRefusals[kind], blueprintResourceError{kind: blueprintClaimResourceKind(kind), name: key.Name, err: fmt.Errorf(
				"%w: this Blueprint manages %s %s, which was renamed to %q outside the file, and another %s (%s) now has the name %q; rename or delete one of them, then sync again",
				core.ErrBadRequest, noun, id, current, noun, other, key.Name)})
			continue
		}
		if snap.datastoreRenames == nil {
			snap.datastoreRenames = map[store.BlueprintResourceKey]datastoreRename{}
		}
		snap.datastoreRenames[key] = datastoreRename{id: id, current: current}
		*listed.name(i) = key.Name
	}
}

// renamedDatastore is the name the datastore declared as name has now, when
// the Blueprint's claim followed it through a rename outside the file.
func (snap *workspaceSnapshot) renamedDatastore(kind store.BlueprintClaimKind, name string) (string, bool) {
	if snap == nil {
		return "", false
	}
	renamed, ok := snap.datastoreRenames[store.BlueprintResourceKey{Kind: kind, Name: name}]
	return renamed.current, ok
}

// liveDatastoreName is the name the datastore id has now: listed, its name in
// the snapshot, unless a followed rename shows it under its declared name.
func (snap *workspaceSnapshot) liveDatastoreName(kind store.BlueprintClaimKind, id, listed string) string {
	if snap != nil {
		for key, renamed := range snap.datastoreRenames {
			if key.Kind == kind && renamed.id == id {
				return renamed.current
			}
		}
	}
	return listed
}

// renameDatastoresBack gives each followed datastore of kind its declared
// name again: the apply's first write to it, before it is updated by that
// name, so the sync converges the one datastore the claim holds. The patch
// lands on the listed object, so the snapshot then reads it as it is.
func (snap *workspaceSnapshot) renameDatastoresBack(ctx context.Context, kind store.BlueprintClaimKind) error {
	keys := keysOfKind(kind, snap.datastoreRenames)
	if len(keys) == 0 {
		return nil
	}
	listed := snap.listedDatabases()
	if kind == store.BlueprintClaimKeyValue {
		listed = snap.listedKeyValues()
	}
	for _, key := range keys {
		renamed := snap.datastoreRenames[key]
		for i := range listed.n {
			obj := listed.object(i)
			if obj.GetName() != renamed.id {
				continue
			}
			*listed.name(i) = renamed.current
			base := obj.DeepCopyObject().(client.Object)
			*listed.name(i) = key.Name
			if err := snap.s.Client.Patch(ctx, obj, client.MergeFrom(base)); err != nil {
				return fmt.Errorf("renaming %s back to %q: %w", renamed.id, key.Name, err)
			}
			break
		}
		delete(snap.datastoreRenames, key)
	}
	return nil
}

// recordPlannedDatastoreIDs records, on each of b's datastore claims made
// before claims recorded an id, the id of the datastore the plan resolved its
// declared name to, when b manages that datastore: one the plan would only
// associate waits for the apply. Only an applied sync's ownership stamp records
// ids otherwise, so a Blueprint whose syncs change nothing would never be
// followed through a rename.
func (s *Service) recordPlannedDatastoreIDs(ctx context.Context, b store.Blueprint, actions []BlueprintPlanAction) error {
	if s.Blueprints == nil {
		return nil
	}
	planned := map[store.BlueprintResourceKey]string{}
	for _, a := range actions {
		if a.ResourceID == "" || a.Associate || a.Operation == BlueprintPlanAssociate || a.Operation == BlueprintPlanCreate || a.Operation == BlueprintPlanDetach {
			continue
		}
		switch a.Kind {
		case BlueprintResourcePostgres:
			planned[store.BlueprintResourceKey{Kind: store.BlueprintClaimDatabase, Name: a.Name}] = a.ResourceID
		case BlueprintResourceKeyValue:
			planned[store.BlueprintResourceKey{Kind: store.BlueprintClaimKeyValue, Name: a.Name}] = a.ResourceID
		}
	}
	if len(planned) == 0 {
		return nil
	}
	claims, err := s.Blueprints.ListBlueprintResourceClaims(ctx, b.TenantID, b.ID)
	if err != nil {
		return fmt.Errorf("reading the Blueprint's resource claims: %w", err)
	}
	for _, c := range claims {
		if id := planned[c.Key()]; id != "" && c.ResourceID == "" {
			if err := s.Blueprints.RecordBlueprintResourceID(ctx, b.TenantID, c.Kind, c.Name, b.ID, id); err != nil {
				return fmt.Errorf("recording the id of %s %q on the Blueprint's claim: %w", c.Kind, c.Name, err)
			}
		}
	}
	return nil
}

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
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m726: a Blueprint's Free Key Value is Render's in-memory one. It is
// created with persistence off, a durable mode on it is refused in the plan
// and the apply, and a sync that moves it to a paid plan gives it journal +
// snapshot, the paid default, unless the file names a mode.
func TestBlueprintFreeKeyValueIsInMemory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _ := newService(nil)
	free := keyValuesBlueprint("free-cache", "free")
	result, err := svc.DeployStack(ctx, DeployRequest{Manifest: free})
	if err != nil {
		t.Fatal(err)
	}
	id := result.KeyValues[0].ID
	if got := storedKeyValue(t, svc, id).Spec.PersistenceMode; got != appv1alpha1.KeyValuePersistenceOff {
		t.Fatalf("a Blueprint Free store's persistence = %q, want off", got)
	}

	durable := free + "    persistenceMode: journal-snapshot\n"
	validation, err := svc.ValidateBlueprint(ctx, "", durable, "")
	if err != nil || validation.Valid || len(validation.Errors) == 0 || !strings.Contains(validation.Errors[0].Error, "no persistence") {
		t.Fatalf("plan of a durable Free store = %+v, err %v; want it refused", validation, err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: durable}); err == nil || !strings.Contains(err.Error(), "no persistence") {
		t.Fatalf("sync of a durable Free store: %v, want it refused", err)
	}
	if got := storedKeyValue(t, svc, id).Spec.PersistenceMode; got != appv1alpha1.KeyValuePersistenceOff {
		t.Fatalf("a refused sync wrote persistence %q", got)
	}

	upgrade := keyValuesBlueprint("free-cache", "starter")
	validation, err = svc.ValidateBlueprint(ctx, "", upgrade, "")
	if err != nil || !validation.Valid || validation.Plan == nil || len(validation.Plan.Actions) != 1 {
		t.Fatalf("plan of the upgrade = %+v, err %v", validation, err)
	}
	// The plan names the persistence the upgrade sets, as the apply writes it.
	changes := validation.Plan.Actions[0].ChangedFields
	if i := slices.IndexFunc(changes, func(c BlueprintFieldChange) bool { return c.Path == "persistenceMode" }); i < 0 || changes[i].From != "off" || changes[i].To != "journal-snapshot" {
		t.Fatalf("upgrade plan changes = %+v, want persistenceMode off → journal-snapshot", changes)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: upgrade}); err != nil {
		t.Fatal(err)
	}
	if spec := storedKeyValue(t, svc, id).Spec; spec.Plan != "starter" || spec.PersistenceMode != "journal-snapshot" {
		t.Fatalf("upgraded store = %+v, want starter with journal + snapshot", spec)
	}

	// A new Free store declaring a durable mode is refused at its create too.
	other, _ := newService(nil)
	if _, err := other.DeployStack(ctx, DeployRequest{Manifest: durable}); err == nil || !strings.Contains(err.Error(), "no persistence") {
		t.Fatalf("create of a durable Free store: %v, want it refused", err)
	}
}

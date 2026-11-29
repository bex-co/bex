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
	"sync/atomic"
	"testing"

	"github.com/graphql-go/graphql"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprint_name_unique_test.go is w8/250. Render keeps Blueprint names unique
// among approved Blueprints in a workspace. Render's create and the approval
// enforced that; the one-step create and a rename did not, so two copies of
// one file both took the repository's name.

const codeBlueprintNameTaken = "BLUEPRINT_NAME_TAKEN"

func TestOneStepCreateRefusesATakenBlueprintName(t *testing.T) {
	svc, fs := connectionService(t)
	ctx := ownershipCtx()
	connectA(t, svc) // "bpA", in sync

	for _, req := range []CreateBlueprintRequest{
		{Repo: repoBex, Branch: "main", Path: pathCron, Name: "bpA"},
		{Repo: repoBex, Branch: "main", Path: pathCron, Name: "BPA"}, // ignoring case
		{Repo: repoBex, Branch: "main", Path: pathSite, Name: "bpA", ExistingResources: store.BlueprintExistingCreateNew},
	} {
		_, err := svc.CreateBlueprint(ctx, connOwner, req)
		if got := coded(t, err); got != codeBlueprintNameTaken {
			t.Fatalf("create %+v answered %s, want %s", req, got, codeBlueprintNameTaken)
		}
		if len(fs.blueprints) != 1 {
			t.Fatalf("the refused create %+v left %d Blueprints, want the first alone", req, len(fs.blueprints))
		}
	}
	// A name is compared, and stored, without the spaces around it.
	if _, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathCron, Name: "  bpA "}); coded(t, err) != codeBlueprintNameTaken {
		t.Fatalf("create under a taken name with spaces around it = %v, want %s", err, codeBlueprintNameTaken)
	}
	created, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathCron, Name: " bpB "})
	if err != nil || created.Name != "bpB" {
		t.Fatalf("create under a free name = %q, err %v, want it stored trimmed", created.Name, err)
	}
}

// A create that sends no name is never refused for the default it was given:
// it gets the repository's name, and a copy gets that name with its suffix.
func TestOneStepCreateWithoutANameGetsAFreeDefault(t *testing.T) {
	svc, _ := connectionService(t)
	ctx := ownershipCtx()

	// While the repository's name is free there is nothing to suggest.
	if fresh, err := svc.previewBlueprintWith(ctx, connOwner, repoBex, "main", pathSite, blueprintPreviewOptions{}); err != nil || fresh.SuggestedName != "" {
		t.Fatalf("review in an empty workspace suggests %q (err %v), want nothing", fresh.SuggestedName, err)
	}
	first, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite})
	if err != nil || first.Name != "bex" {
		t.Fatalf("first unnamed create = %q, err %v, want the repository's name", first.Name, err)
	}
	review, err := svc.previewBlueprintWith(ctx, connOwner, repoBex, "main", pathSite, blueprintPreviewOptions{ExistingResources: store.BlueprintExistingCreateNew})
	if err != nil || review.ResourceSuffix == "" || review.SuggestedName != "bex-"+review.ResourceSuffix {
		t.Fatalf("review of a copy suggests %q (suffix %q, err %v), want the repository's name with the suffix", review.SuggestedName, review.ResourceSuffix, err)
	}
	copied, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite,
		ExistingResources: store.BlueprintExistingCreateNew, ResourceSuffix: review.ResourceSuffix})
	if err != nil || copied.Name != review.SuggestedName {
		t.Fatalf("unnamed copy = %q, err %v, want the reviewed %q", copied.Name, err, review.SuggestedName)
	}
	// A form that proposes its own default asks about that name.
	form, err := svc.previewBlueprintWith(ctx, connOwner, repoBex, "main", pathCron, blueprintPreviewOptions{Name: "my-stack"})
	if err != nil || form.SuggestedName != "" {
		t.Fatalf("review under a free form default suggests %q (err %v), want nothing", form.SuggestedName, err)
	}
	form, err = svc.previewBlueprintWith(ctx, connOwner, repoBex, "main", pathCron, blueprintPreviewOptions{Name: "BEX"})
	if err != nil || form.SuggestedName != "BEX-2" {
		t.Fatalf("review under a taken form default suggests %q (err %v), want BEX-2", form.SuggestedName, err)
	}
	// A Blueprint without a suffix is numbered.
	adopt, err := svc.previewBlueprintWith(ctx, connOwner, repoBex, "main", pathCron, blueprintPreviewOptions{})
	if err != nil || adopt.SuggestedName != "bex-2" {
		t.Fatalf("review of another file suggests %q (err %v), want bex-2", adopt.SuggestedName, err)
	}
	other, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathCron})
	if err != nil || other.Name != "bex-2" {
		t.Fatalf("unnamed create of another file = %q, err %v, want bex-2", other.Name, err)
	}
}

// Repeating a create whose apply failed continues that Blueprint. It is not
// refused by the name its own failed attempt took.
func TestARetriedCreateIsNotRefusedByItsOwnName(t *testing.T) {
	svc, fs := connectionService(t)
	ctx := ownershipCtx()
	failing := &atomic.Bool{}
	svc.Client = failingAppWrites{Client: svc.Client, failing: failing}
	req := CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite, Name: "again"}

	failing.Store(true)
	if _, err := svc.CreateBlueprint(ctx, connOwner, req); err == nil {
		t.Fatal("the first attempt should fail while the API server refuses writes")
	}
	failing.Store(false)
	retried, err := svc.CreateBlueprint(ctx, connOwner, req)
	if err != nil || retried.Name != "again" || len(fs.blueprints) != 1 {
		t.Fatalf("retry = %q, %d Blueprints, err %v, want the same Blueprint under its name", retried.Name, len(fs.blueprints), err)
	}
}

func TestRenameRefusesATakenBlueprintName(t *testing.T) {
	svc, _ := connectionService(t)
	ctx := ownershipCtx()
	a := connectA(t, svc)
	b, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathCron, Name: "bpB"})
	if err != nil {
		t.Fatal(err)
	}
	taken := "BPa"
	if _, err := svc.UpdateBlueprint(ctx, b.ID, connOwner, UpdateBlueprintRequest{Name: &taken}); coded(t, err) != codeBlueprintNameTaken {
		t.Fatalf("rename to a taken name = %v, want %s", err, codeBlueprintNameTaken)
	}
	// Its own name in another case is its own.
	if got, err := svc.UpdateBlueprint(ctx, a.ID, connOwner, UpdateBlueprintRequest{Name: &taken}); err != nil || got.Name != taken {
		t.Fatalf("rename to its own name in another case = %q, err %v", got.Name, err)
	}
	padded, blank := " bpa ", "   "
	if _, err := svc.UpdateBlueprint(ctx, b.ID, connOwner, UpdateBlueprintRequest{Name: &padded}); coded(t, err) != codeBlueprintNameTaken {
		t.Fatalf("rename to a taken name with spaces around it = %v, want %s", err, codeBlueprintNameTaken)
	}
	if _, err := svc.UpdateBlueprint(ctx, b.ID, connOwner, UpdateBlueprintRequest{Name: &blank}); err == nil {
		t.Fatal("rename to a blank name was accepted")
	}
	free := "bpC"
	if _, err := svc.UpdateBlueprint(ctx, b.ID, connOwner, UpdateBlueprintRequest{Name: &free}); err != nil {
		t.Fatalf("rename to a free name: %v", err)
	}
}

// TestBlueprintNameExists pins w3/140: GraphQL blueprintNameExists(name, ownerId)
// matches blueprintNameTaken's case-insensitive approved-Blueprint rule and
// excepts a Blueprint's own name when blueprintId (exs- or blp-) is passed.
func TestBlueprintNameExists(t *testing.T) {
	svc, fs := connectionService(t)
	ctx := ownershipCtx()
	a := connectA(t, svc) // "bpA", approved (in_sync)
	b, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathCron, Name: "bpB"})
	if err != nil {
		t.Fatal(err)
	}
	// An unapproved ("created") Blueprint, a disconnected Blueprint, and an
	// approved Blueprint in another workspace never count as taking a name.
	fs.blueprints["blp-unapproved"] = store.Blueprint{
		ID: "blp-unapproved", TenantID: connOwner, Name: "pending-bp", Status: store.BlueprintStatusCreated,
	}
	fs.blueprints["blp-gone"] = store.Blueprint{
		ID: "blp-gone", TenantID: connOwner, Name: "gone-bp", Status: "disconnected",
	}
	fs.blueprints["blp-other-ws"] = store.Blueprint{
		ID: "blp-other-ws", TenantID: "tea-other", Name: "other-ws-bp", Status: store.BlueprintStatusInSync,
	}

	schema := blueprintSchema(t, svc)
	query := `query ($name: String!, $ownerId: String, $blueprintId: String) {
		blueprintNameExists(name: $name, ownerId: $ownerId, blueprintId: $blueprintId)
	}`
	check := func(name, ownerID, blueprintID string) bool {
		t.Helper()
		vars := map[string]any{"name": name}
		if ownerID != "" {
			vars["ownerId"] = ownerID
		}
		if blueprintID != "" {
			vars["blueprintId"] = blueprintID
		}
		res := graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        ctx,
			RequestString:  query,
			VariableValues: vars,
		})
		if len(res.Errors) != 0 {
			t.Fatalf("blueprintNameExists(%q, owner=%q, bp=%q): %v", name, ownerID, blueprintID, res.Errors)
		}
		got, ok := res.Data.(map[string]any)["blueprintNameExists"].(bool)
		if !ok {
			t.Fatalf("blueprintNameExists(%q) data = %#v, want bool", name, res.Data)
		}
		return got
	}

	for _, tc := range []struct {
		label       string
		name        string
		ownerID     string
		blueprintID string
		want        bool
	}{
		{"taken exact without blueprintId", "bpA", connOwner, "", true},
		{"taken case-insensitive without blueprintId", "BPA", connOwner, "", true},
		{"taken padded with spaces", "  bpA  ", connOwner, "", true},
		{"taken by another Blueprint (exs- id)", "bpA", connOwner, b.ID, true},
		{"taken by another Blueprint case-insensitive", "bPa", connOwner, b.ID, true},
		{"Blueprint's own name (exs- public id)", "bpA", connOwner, a.ID, false},
		{"Blueprint's own name different case (exs- id)", "BPA", connOwner, a.ID, false},
		{"Blueprint's own name (blp- storage id)", "bpA", connOwner, ids.BlueprintStorageID(a.ID), false},
		{"Blueprint's own name resolved without ownerId", "bpA", "", a.ID, false},
		{"other Blueprint's name resolved without ownerId", "bpB", "", a.ID, true},
		{"free name", "bpC", connOwner, b.ID, false},
		{"blank name", "   ", connOwner, b.ID, false},
		// A Blueprint awaiting its first approval is renamed freely at save
		// time: UpdateBlueprint skips the taken-name check for status created
		// and approval refuses instead, so the live check must not report
		// taken for it either.
		{"created Blueprint asking about a taken name is free until approval", "bpA", connOwner, "blp-unapproved", false},
		{"created Blueprint asking about a taken name in another case is free", "BPA", connOwner, "blp-unapproved", false},
		{"unapproved created Blueprint does not take name", "pending-bp", connOwner, b.ID, false},
		{"disconnected Blueprint does not take name", "gone-bp", connOwner, b.ID, false},
		{"other workspace's Blueprint does not take name", "other-ws-bp", connOwner, b.ID, false},
	} {
		if got := check(tc.name, tc.ownerID, tc.blueprintID); got != tc.want {
			t.Errorf("%s: blueprintNameExists(%q, owner=%q, bp=%q) = %v, want %v",
				tc.label, tc.name, tc.ownerID, tc.blueprintID, got, tc.want)
		}
	}

	// Passing a Blueprint id from another workspace with connOwner is refused.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: query,
		VariableValues: map[string]any{
			"name":        "other-ws-bp",
			"ownerId":     connOwner,
			"blueprintId": ids.BlueprintPublicID("blp-other-ws"),
		},
	})
	if len(res.Errors) == 0 {
		t.Fatalf("cross-workspace blueprintId succeeded with %#v, want refusal", res.Data)
	}
}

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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"testing"
	"time"
)

func TestPGClaimBlueprintResource(t *testing.T) {
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "claim")
	a := lifecycleBlueprint(t, st, tenant, "claim-a")
	b := lifecycleBlueprint(t, st, tenant, "claim-b")
	ctx := context.Background()

	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimService, "web", a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimService, "web", b.ID, ""); !errors.Is(err, ErrBlueprintResourceConflict) {
		t.Fatalf("second claim = %v, want ErrBlueprintResourceConflict", err)
	}
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimService, "web", b.ID, a.ID); err != nil {
		t.Fatalf("takeover: %v", err)
	}
	owner, err := st.GetBlueprintResourceOwner(ctx, tenant.ID, BlueprintClaimService, "web")
	if err != nil || owner != b.ID {
		t.Fatalf("owner = %q (%v), want %q", owner, err, b.ID)
	}
	// Stale expected owner after intervening takeover.
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimService, "web", a.ID, a.ID); !errors.Is(err, ErrBlueprintResourceConflict) {
		t.Fatalf("stale takeover = %v, want conflict", err)
	}
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, "web", a.ID, ""); err != nil {
		t.Fatal(err)
	}
	other := lifecycleTenant(t, st, "claim-other")
	otherBlueprint := lifecycleBlueprint(t, st, other, "claim-other")
	if err := st.ClaimBlueprintResource(ctx, other.ID, BlueprintClaimService, "api", otherBlueprint.ID, ""); err != nil {
		t.Fatal(err)
	}
	owners, err := st.BlueprintResourceOwners(ctx, tenant.ID)
	want := map[BlueprintResourceKey]string{{Kind: BlueprintClaimService, Name: "web"}: b.ID, {Kind: BlueprintClaimDatabase, Name: "web"}: a.ID}
	if err != nil || !maps.Equal(owners, want) {
		t.Fatalf("workspace owners = %v (%v), want %v and no other workspace's claim", owners, err, want)
	}
	if err := st.ReleaseBlueprintResourceClaims(ctx, tenant.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	owner, err = st.GetBlueprintResourceOwner(ctx, tenant.ID, BlueprintClaimService, "web")
	if err != nil || owner != "" {
		t.Fatalf("after release owner = %q (%v)", owner, err)
	}
	_ = time.Now()
}

// w33/m959: a claim records the id of the datastore it holds, so a sync can
// follow it through a rename outside the file. A claim recorded before the id
// reads "" and keeps resolving by name; only the holding Blueprint records an
// id, re-claiming keeps it, and a takeover drops the previous owner's.
func TestPGBlueprintResourceClaimRecordsItsResourceID(t *testing.T) {
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "claim-id")
	a := lifecycleBlueprint(t, st, tenant, "claim-id-a")
	b := lifecycleBlueprint(t, st, tenant, "claim-id-b")
	ctx := context.Background()
	idOf := func(blueprintID string) string {
		t.Helper()
		claims, err := st.ListBlueprintResourceClaims(ctx, tenant.ID, blueprintID)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range claims {
			if c.Kind == BlueprintClaimDatabase && c.Name == "db" {
				return c.ResourceID
			}
		}
		t.Fatalf("claims %+v hold no database db", claims)
		return ""
	}

	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, "db", a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := idOf(a.ID); got != "" {
		t.Fatalf("a claim before any sync recorded its id reads %q, want \"\"", got)
	}
	if err := st.RecordBlueprintResourceID(ctx, tenant.ID, BlueprintClaimDatabase, "db", b.ID, "dpg-other"); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordBlueprintResourceID(ctx, tenant.ID, BlueprintClaimDatabase, "db", a.ID, "dpg-a"); err != nil {
		t.Fatal(err)
	}
	if got := idOf(a.ID); got != "dpg-a" {
		t.Fatalf("claim id = %q, want dpg-a (another Blueprint cannot record one on a's claim)", got)
	}
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, "db", a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := idOf(a.ID); got != "dpg-a" {
		t.Fatalf("after a re-claim the id is %q, want dpg-a kept", got)
	}
	if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, "db", b.ID, a.ID); err != nil {
		t.Fatalf("takeover: %v", err)
	}
	if got := idOf(b.ID); got != "" {
		t.Fatalf("after a takeover the id is %q, want the previous owner's dropped", got)
	}
	if err := st.RecordBlueprintResourceID(ctx, tenant.ID, BlueprintClaimDatabase, "db", b.ID, ""); err == nil {
		t.Fatal("recording an empty id succeeded, want missing identity")
	}
}

// TestPGBlueprintClaimsANameOfAnyLength (w6/465): a Postgres's or a Key Value's
// name has no limit and the claim's primary key does, so a longer name is keyed
// by its hash and read back whole.
func TestPGBlueprintClaimsANameOfAnyLength(t *testing.T) {
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "claim-long")
	a := lifecycleBlueprint(t, st, tenant, "claim-long-a")
	b := lifecycleBlueprint(t, st, tenant, "claim-long-b")
	ctx := t.Context()
	// Random text: Postgres compresses an index entry, and a repeated letter
	// would fit.
	raw := make([]byte, 6000)
	_, _ = rand.Read(raw)
	long := hex.EncodeToString(raw)
	for _, name := range []string{long, long + "x", " "} {
		if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, name, a.ID, ""); err != nil {
			t.Fatalf("claim of %d bytes: %v", len(name), err)
		}
		if err := st.ClaimBlueprintResource(ctx, tenant.ID, BlueprintClaimDatabase, name, b.ID, ""); !errors.Is(err, ErrBlueprintResourceConflict) {
			t.Fatalf("second claim of %d bytes = %v, want ErrBlueprintResourceConflict", len(name), err)
		}
		if err := st.RecordBlueprintResourceID(ctx, tenant.ID, BlueprintClaimDatabase, name, a.ID, "dpg-"+name[len(name)-1:]); err != nil {
			t.Fatal(err)
		}
	}
	claims, err := st.ListBlueprintResourceClaims(ctx, tenant.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, c := range claims {
		ids[c.Name] = c.ResourceID
	}
	if want := map[string]string{long: "dpg-" + long[len(long)-1:], long + "x": "dpg-x", " ": "dpg- "}; !maps.Equal(ids, want) {
		t.Fatalf("claims hold %d names, want the %d typed", len(ids), len(want))
	}
	owners, err := st.BlueprintResourceOwners(ctx, tenant.ID)
	if err != nil || owners[BlueprintResourceKey{Kind: BlueprintClaimDatabase, Name: long}] != a.ID {
		t.Fatalf("workspace owners miss the long name (%v)", err)
	}
	if err := st.ReleaseBlueprintResourceClaim(ctx, tenant.ID, BlueprintClaimDatabase, long, a.ID); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{long: "", long + "x": a.ID} {
		if owner, err := st.GetBlueprintResourceOwner(ctx, tenant.ID, BlueprintClaimDatabase, name); err != nil || owner != want {
			t.Fatalf("after the release the owner = %q (%v), want %q", owner, err, want)
		}
	}
}

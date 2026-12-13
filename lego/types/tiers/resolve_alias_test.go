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

package tiers

import "testing"

// TestResolveAcceptsEveryAcceptedSpelling: every spelling CanonicalID maps
// to a rung — the rung's own id and each Render alias (spec-based, legacy
// underscore, Blueprint space) — resolves to that rung through Resolve and
// EffectiveStorageGB, the projections the operator sizes servers from and
// metrics bill from, exactly as MaxStorageGB already accepts them. Before
// the fix an alias spelling fell back to the default tier here while
// MaxStorageGB judged the same spelling as the named tier, so sizing and
// the storage ceiling could disagree on one stored plan.
func TestResolveAcceptsEveryAcceptedSpelling(t *testing.T) {
	checked := 0
	for alias, id := range postgresInputAliases {
		checked++
		tier, ok := Postgres.ByID(id)
		if !ok {
			t.Fatalf("postgres alias %q targets %q, which is not a catalog tier", alias, id)
		}
		if got := Postgres.Resolve(alias); got.ID != id {
			t.Errorf("Postgres.Resolve(%q) = %q, want %q", alias, got.ID, id)
		}
		if got, want := Postgres.EffectiveStorageGB(alias, 0, 0), tier.StorageGB; got != want {
			t.Errorf("Postgres.EffectiveStorageGB(%q, 0, 0) = %d, want the %q floor %d", alias, got, id, want)
		}
		if got, want := Postgres.EffectiveStorageGB(alias, 0, 0), Postgres.EffectiveStorageGB(id, 0, 0); got != want {
			t.Errorf("Postgres.EffectiveStorageGB(%q) = %d, spelling %q gives %d", alias, got, id, want)
		}
	}
	if checked != len(postgresInputAliases) || checked == 0 {
		t.Fatalf("checked %d postgres aliases, map has %d", checked, len(postgresInputAliases))
	}

	checked = 0
	for alias, id := range valkeyInputAliases {
		checked++
		tier, ok := Valkey.ByID(id)
		if !ok {
			t.Fatalf("valkey alias %q targets %q, which is not a catalog tier", alias, id)
		}
		if got := Valkey.Resolve(alias); got.ID != id {
			t.Errorf("Valkey.Resolve(%q) = %q, want %q", alias, got.ID, id)
		}
		if got, want := Valkey.EffectiveStorageGB(alias, 0, 0), tier.StorageGB; got != want {
			t.Errorf("Valkey.EffectiveStorageGB(%q, 0, 0) = %d, want the %q floor %d", alias, got, id, want)
		}
	}
	if checked != len(valkeyInputAliases) || checked == 0 {
		t.Fatalf("checked %d valkey aliases, map has %d", checked, len(valkeyInputAliases))
	}

	// The Blueprint space spelling of a multi-word valkey rung is an accepted
	// spelling too (CanonicalID maps it), so it resolves the same way.
	for _, space := range []string{"pro plus", "pro max", "pro ultra"} {
		id := Valkey.CanonicalID(space)
		if got := Valkey.Resolve(space); got.ID != id {
			t.Errorf("Valkey.Resolve(%q) = %q, want %q", space, got.ID, id)
		}
	}

	// A spelling with no rung is still unknown: the default, as before.
	for _, unknown := range []string{"2c-8g", "basic_8gb"} {
		if got := Postgres.Resolve(unknown); got.ID != Postgres.Default().ID {
			t.Errorf("Postgres.Resolve(%q) = %q, want default %q", unknown, got.ID, Postgres.Default().ID)
		}
	}
	if got := Valkey.Resolve("100g"); got.ID != Valkey.Default().ID {
		t.Errorf("Valkey.Resolve(%q) = %q, want default %q", "100g", got.ID, Valkey.Default().ID)
	}
}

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

package apikeys

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w9/m1017: a key's createdBy is its creator's usr- id on every read, while the
// stored subject still drives the own-key checks.
func TestKeyCreatorIsThePersonsUsrIDOnEveryRead(t *testing.T) {
	svc, keys, binder := scopedService(memberRoles())
	svc.UserIDs = coretest.UserIDs{"dev": "own-d1a2b3c4d5e6f7g8h9i0", "boss": "own-b1a2b3c4d5e6f7g8h9i0"}

	created, err := svc.CreateAPIKey(asPerson("dev"), "", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Errorf("create answers createdBy %q, want the creator's usr- id", created.CreatedBy)
	}
	// Every reply below runs through the sentinel: the creators' own- ids and
	// the stranger's client UUID never appear in a body (the subjects "dev"
	// and "boss" are too short to search for).
	leaks := []string{"11111111-1111-4111-8111-111111111111"}
	coretest.AssertNoIdentityLeak(t, "create API key", created, leaks...)
	if got := keys.keys[created.ID].CreatedBy; got != "dev" {
		t.Errorf("the stored creator = %q, want the subject the checks use", got)
	}

	// A key with no recorded creator, and one a person with no user id made,
	// read empty: never a subject or a client UUID.
	keys.keys["key-legacy"] = APIKey{ID: "key-legacy", Name: "legacy"}
	binder.bound["key-legacy"] = "tea-a"
	keys.keys["key-stranger"] = APIKey{ID: "key-stranger", Name: "stranger", CreatedBy: "11111111-1111-4111-8111-111111111111"}
	binder.bound["key-stranger"] = "tea-a"

	own, err := svc.ListAPIKeys(asPerson("dev"), "", false)
	if err != nil || len(own) != 1 || own[0].CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Fatalf("a Developer's own list = %+v, %v; the own-key check must still match the subject", own, err)
	}
	coretest.AssertNoIdentityLeak(t, "list own API keys", own, leaks...)
	all, err := svc.ListAPIKeys(asPerson("boss"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "list all API keys", all, leaks...)
	want := map[string]string{created.ID: "usr-d1a2b3c4d5e6f7g8h9i0", "key-legacy": "", "key-stranger": ""}
	for _, k := range all {
		if w, ok := want[k.ID]; !ok || k.CreatedBy != w {
			t.Errorf("the Admin's list shows key %s createdBy %q, want %q", k.ID, k.CreatedBy, w)
		}
	}

	edited, err := svc.UpdateAPIKeyPermissions(asPerson("dev"), "", created.ID, *grantEntries("services:read"))
	if err != nil || edited.CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Errorf("update answers createdBy %q (%v), want the creator's usr- id", edited.CreatedBy, err)
	}
	coretest.AssertNoIdentityLeak(t, "update API key", edited, leaks...)
}

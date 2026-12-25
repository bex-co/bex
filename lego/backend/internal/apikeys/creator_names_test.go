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
	const noUserID = "11111111-1111-4111-8111-111111111111"
	roles := memberRoles()
	roles[noUserID] = "viewer"
	svc, keys, _ := scopedService(roles)
	svc.UserIDs = coretest.UserIDs{"dev": "own-d1a2b3c4d5e6f7g8h9i0", "boss": "own-b1a2b3c4d5e6f7g8h9i0"}

	created, err := svc.CreateAPIKey(asPerson("dev"), "", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Errorf("create answers createdBy %q, want the creator's usr- id", created.CreatedBy)
	}
	// Every reply below runs through the sentinel: the creators' own- ids and
	// a subject that is a UUID never appear in a body (the subject "dev" is
	// too short to search for).
	leaks := []string{noUserID}
	coretest.AssertNoIdentityLeak(t, "create API key", created, leaks...)
	if got := keys.keys[created.ID].CreatedBy; got != "dev" {
		t.Errorf("the stored creator = %q, want the subject the checks use", got)
	}

	own, err := svc.ListAPIKeys(asPerson("dev"), "")
	if err != nil || len(own) != 1 || own[0].CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Fatalf("a Developer's own list = %+v, %v; the own-key check must still match the subject", own, err)
	}
	coretest.AssertNoIdentityLeak(t, "list own API keys", own, leaks...)
	// A person with no user id reads their key with an empty creator, never
	// their subject.
	if _, err := svc.CreateAPIKey(asPerson(noUserID), "", "no-user-id", nil); err != nil {
		t.Fatal(err)
	}
	nameless, err := svc.ListAPIKeys(asPerson(noUserID), "")
	if err != nil || len(nameless) != 1 || nameless[0].CreatedBy != "" {
		t.Fatalf("a person with no user id lists %+v, %v; want their one key with no creator named", nameless, err)
	}
	coretest.AssertNoIdentityLeak(t, "list a nameless person's API keys", nameless, leaks...)

	edited, err := svc.UpdateAPIKeyPermissions(asPerson("dev"), "", created.ID, *grantEntries("services:read"))
	if err != nil || edited.CreatedBy != "usr-d1a2b3c4d5e6f7g8h9i0" {
		t.Errorf("update answers createdBy %q (%v), want the creator's usr- id", edited.CreatedBy, err)
	}
	coretest.AssertNoIdentityLeak(t, "update API key", edited, leaks...)
}

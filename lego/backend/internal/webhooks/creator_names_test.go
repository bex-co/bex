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

package webhooks

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w9/m1017: an endpoint's createdBy is the creator's usr- id on every read; a
// creator that names no person (a deleted key's client UUID, an unlisted
// subject) reads empty, never the raw value.
func TestEndpointCreatorIsTheCreatorsUsrID(t *testing.T) {
	st := newFakeEndpointStore()
	s := &Service{
		Base: &core.Base{
			Namespace:   "default",
			Authz:       adminsChecker{"user-a": true, "key-admin": true},
			KeyCreators: coretest.KeyCreators{"key-admin": "user-a"},
		},
		Store:   st,
		UserIDs: coretest.UserIDs{"user-a": "own-a1a2b3c4d5e6f7g8h9i0"},
	}
	const usr = "usr-a1a2b3c4d5e6f7g8h9i0"
	person := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: core.MethodSession, Human: true})
	view, err := s.Create(person, CreateRequest{Name: "a", URL: "https://example.com/a", EventTypes: []string{TypeDeployEnded}, Enabled: true})
	if err != nil || view.CreatedBy != usr {
		t.Fatalf("create answered createdBy %q (%v), want %q", view.CreatedBy, err, usr)
	}
	// Legacy rows: one still holding a live key's client id, one holding a
	// subject no one is listed under.
	st.rows["whk-key"] = storeRow("whk-key", view.OwnerID, "key-admin")
	st.rows["whk-gone"] = storeRow("whk-gone", view.OwnerID, "33333333-3333-4333-8333-333333333333")

	// No reply names the creator by subject, an own- id or a key's client id.
	leaks := []string{"user-a", "key-admin", "33333333-3333-4333-8333-333333333333"}
	coretest.AssertNoIdentityLeak(t, "create endpoint", view, leaks...)
	got, err := s.Get(person, "", view.ID)
	if err != nil || got.CreatedBy != usr {
		t.Errorf("get createdBy = %q (%v), want %q", got.CreatedBy, err, usr)
	}
	for id, want := range map[string]string{"whk-key": usr, "whk-gone": ""} {
		v, err := s.Get(person, "", id)
		coretest.AssertNoIdentityLeak(t, "get endpoint "+id, v, leaks...)
		if err != nil || v.CreatedBy != want {
			t.Errorf("endpoint %s createdBy = %q (%v), want %q", id, v.CreatedBy, err, want)
		}
	}
	page, err := s.ListPage(person, nil, "", 50)
	if err != nil || len(page) != 3 {
		t.Fatalf("list = %d endpoints (%v), want 3", len(page), err)
	}
	coretest.AssertNoIdentityLeak(t, "list endpoints", page, leaks...)
	for _, v := range page {
		if v.CreatedBy != usr && v.CreatedBy != "" {
			t.Errorf("list shows createdBy %q, want a usr- id or empty", v.CreatedBy)
		}
	}
}

func storeRow(id, tenantID, createdBy string) store.WebhookEndpoint {
	return store.WebhookEndpoint{ID: id, TenantID: tenantID, Name: id, URL: "https://example.com/" + id, EventTypes: []string{TypeDeployEnded}, Enabled: true, CreatedBy: createdBy}
}

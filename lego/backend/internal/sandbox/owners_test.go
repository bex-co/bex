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

package sandbox

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func ownerKeyCtx(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: clientID, ClientID: clientID, Method: core.MethodOAuth2})
}

func ownersService() *Service {
	return &Service{
		Base: &core.Base{KeyCreators: staticKeyCreators{creators: map[string]string{
			"key-dev": "kratos-dev", "key-other": "kratos-dev", "key-orphan-owner": "kratos-gone",
		}}},
		UserIDs: fakeUserIDs{"kratos-dev": "own-cph1rs3idesc73a2b2mg", "kratos-peer": "own-peer00000000000000a"},
	}
}

// w9/m1015: a key's sandbox is its creator's, whichever credential made it.
func TestAKeysSandboxBelongsToItsCreator(t *testing.T) {
	s := ownersService()
	if got := s.actingOwner(ownerKeyCtx("key-dev")); got != "kratos-dev" {
		t.Errorf("a key's owner label = %q, want its creator's subject", got)
	}
	if got := s.actingOwner(identityCtx("kratos-dev")); got != "kratos-dev" {
		t.Errorf("a session's owner label = %q", got)
	}
	if got := s.actingOwner(ownerKeyCtx("unregistered")); got != "unregistered" {
		t.Errorf("a client with no recorded creator = %q, want its own subject", got)
	}
	if got := s.sandboxMetadata(ownerKeyCtx("key-dev"), "tea-a", "node", PlanStandard, 0, &NetworkPolicy{}, 1, 1)[metadataOwner]; got != "kratos-dev" {
		t.Errorf("stored owner = %q, want the creator", got)
	}
}

func TestOwnershipComparesThePersonNotTheCredential(t *testing.T) {
	s := ownersService()
	cases := []struct {
		name   string
		ctx    context.Context
		owner  string
		reach  bool
		reason string
	}{
		{"session reaches what its key made after t001", identityCtx("kratos-dev"), "kratos-dev", true, ""},
		{"key reaches what its creator's session made", ownerKeyCtx("key-dev"), "kratos-dev", true, ""},
		{"session reaches what a key made before t001", identityCtx("kratos-dev"), "key-other", true, ""},
		{"key reaches its own client id row", ownerKeyCtx("key-dev"), "key-dev", true, ""},
		{"a second key of the same person", ownerKeyCtx("key-other"), "key-dev", true, ""},
		{"another developer is refused", identityCtx("kratos-peer"), "kratos-dev", false, ""},
		{"another developer is refused a key's row", identityCtx("kratos-peer"), "key-dev", false, ""},
		{"a key with no recorded creator reaches nothing of a person", ownerKeyCtx("unregistered"), "kratos-dev", false, ""},
	}
	for _, tc := range cases {
		got, err := s.ownerCheck(tc.ctx, "tea-a")(tc.owner)
		if err != nil || got != tc.reach {
			t.Errorf("%s: reach = %v (%v), want %v", tc.name, got, err, tc.reach)
		}
	}
}

func TestReadsNameThePersonByUsrID(t *testing.T) {
	s := ownersService()
	boxes := []Sandbox{
		{ID: "a", Owner: "kratos-dev"},                           // a person
		{ID: "b", Owner: "key-dev"},                              // a live key of that person
		{ID: "c", Owner: "key-orphan-owner"},                     // a key whose creator has no user id
		{ID: "d", Owner: "2f22861b-7522-4538-9ef7-3e6aa4d2f4a1"}, // a client with no creator
		{ID: "e", Owner: "local"},
		{ID: "f", Owner: "usr-cph1rs3idesc73a2b2mg"}, // already named
	}
	if err := s.nameOwners(context.Background(), boxes); err != nil {
		t.Fatal(err)
	}
	// The identity subject, the key's client id, a key whose creator is gone and
	// the unattributed client UUID never reach a reply (w9/158).
	leaks := []string{"kratos-dev", "key-dev", "key-orphan-owner", "2f22861b-7522-4538-9ef7-3e6aa4d2f4a1", "own-cph1rs3idesc73a2b2mg"}
	coretest.AssertNoIdentityLeak(t, "sandbox list", boxes, leaks...)
	want := []string{"usr-cph1rs3idesc73a2b2mg", "usr-cph1rs3idesc73a2b2mg", "", "", "", "usr-cph1rs3idesc73a2b2mg"}
	for i, box := range boxes {
		if box.Owner != want[i] {
			t.Errorf("sandbox %s owner = %q, want %q", box.ID, box.Owner, want[i])
		}
	}
	// An execution recorded through a key, and one from before, read the same.
	rows := []store.SandboxExecution{{ID: "x1", Subject: "kratos-dev"}, {ID: "x2", Subject: "key-dev"}, {ID: "x3", Subject: "unregistered-uuid"}}
	views, err := s.executionViews(context.Background(), rows)
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "sandbox executions", views, append(leaks, "unregistered-uuid")...)
	for i, wantUser := range []string{"usr-cph1rs3idesc73a2b2mg", "usr-cph1rs3idesc73a2b2mg", ""} {
		if views[i].UserID != wantUser {
			t.Errorf("execution %s userId = %q, want %q", views[i].ID, views[i].UserID, wantUser)
		}
	}
}

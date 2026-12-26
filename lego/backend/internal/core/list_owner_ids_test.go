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

package core_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w8/m149: an unfiltered Render list spans every workspace the caller belongs
// to; a named ownerId narrows it; a caller with no membership of its own keeps
// the single-workspace default.
func TestListOwnerIDsSpansTheCallersWorkspaces(t *testing.T) {
	human := core.WithIdentity(context.Background(), core.Identity{Subject: "dana", Method: "session"})
	members := func(_ context.Context, identity core.Identity) ([]string, error) {
		if identity.Subject == "dana" {
			return []string{"tea-a", "tea-b"}, nil
		}
		return nil, nil
	}
	base := &core.Base{Workspace: coretest.Workspaces{"tea-a", "tea-b"}, MemberWorkspaceIDs: members}

	for _, tc := range []struct {
		name   string
		base   *core.Base
		ctx    context.Context
		owners []string
		want   []string
	}{
		{"omitted spans the caller's workspaces", base, human, nil, []string{"tea-a", "tea-b"}},
		{"named owners narrow", base, human, []string{"tea-b"}, []string{"tea-b"}},
		{"a machine identity keeps the default", base, core.WithIdentity(context.Background(), core.Identity{Subject: "cli-key"}), nil, nil},
		{"an unidentified caller keeps the default", base, context.Background(), nil, nil},
		{"store-off keeps the default", &core.Base{MemberWorkspaceIDs: members}, human, nil, nil},
	} {
		got, err := tc.base.ListOwnerIDs(tc.ctx, tc.owners)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: ListOwnerIDs = %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}

	down := &core.Base{Workspace: coretest.Workspaces{"tea-a"}, MemberWorkspaceIDs: func(context.Context, core.Identity) ([]string, error) {
		return nil, errors.New("store down")
	}}
	if _, err := down.ListOwnerIDs(human, nil); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("membership lookup failure = %v, want ErrAuthzUnavailable (never a silent single-workspace answer)", err)
	}
}

// An unfiltered list spans the caller's memberships and skips one it cannot
// read; a named owner the caller cannot read is answered as the list's
// OwnerAnswer says (FindOwners).
func TestListForCallerSkipsUnreadableMemberWorkspaces(t *testing.T) {
	human := core.WithIdentity(context.Background(), core.Identity{Subject: "dana", Method: "session"})
	base := &core.Base{Workspace: coretest.Workspaces{"tea-a", "tea-b"},
		MemberWorkspaceIDs: func(context.Context, core.Identity) ([]string, error) { return []string{"tea-a", "tea-b"}, nil }}
	list := func(_ context.Context, owner string) ([]string, error) {
		if owner == "tea-b" {
			return nil, core.ErrForbidden
		}
		return []string{owner + "/item"}, nil
	}
	if got, err := core.ListForCaller(human, base, core.FirstOwnerNotFound, nil, list); err != nil || !slices.Equal(got, []string{"tea-a/item"}) {
		t.Errorf("unfiltered = %v, %v; want tea-a's items with tea-b skipped", got, err)
	}
	if got, err := core.ListForCaller(human, base, core.FirstOwnerNotFound, []string{""}, list); err != nil || !slices.Equal(got, []string{"tea-a/item"}) {
		t.Errorf("a blank owner alone = %v, %v; want it read as absent", got, err)
	}
	if _, err := core.ListForCaller(human, base, core.FirstOwnerNotFound, []string{"tea-b"}, list); !errors.Is(err, core.ErrNotFound) || err.Error() != "not found: owner: tea-b" {
		t.Errorf("named unreadable owner = %v, want 404 not found: owner: tea-b", err)
	}
	if got, err := core.ListForCaller(human, base, core.OwnersSkipped, []string{"tea-b", "tea-a"}, list); err != nil || !slices.Equal(got, []string{"tea-a/item"}) {
		t.Errorf("skipped unreadable owner = %v, %v; want tea-a's items alone", got, err)
	}
	if got, err := core.ListForCaller(human, base, core.OwnersSkipped, []string{"tea-b"}, list); err != nil || len(got) != 0 {
		t.Errorf("only an unreadable owner, skipped = %v, %v; want no row, not every workspace's", got, err)
	}
	if got, err := core.ListForCaller(context.Background(), base, core.OwnersSkipped, nil, list); err != nil || !slices.Equal(got, []string{"/item"}) {
		t.Errorf("no identity = %v, %v; want the single default list", got, err)
	}
}

// FindOwners reads a list's ownerId pieces as Render's lists answer one they
// cannot find (read live 2026-12-25, w6/421): a workspace that exists
// nowhere and one the caller holds no role in alike, a refusal with a cause
// of its own kept, and the ids repeated only when they are made of an id's
// characters (ADR006).
func TestFindOwnersAnswersAnOwnerItCannotFindAsRendersListsDo(t *testing.T) {
	ctx := context.Background()
	asked := map[string]int{}
	find := func(_ context.Context, owner string) error {
		asked[owner]++
		switch owner {
		case "tea-a", "tea-c":
			return nil
		case "tea-nowhere":
			return core.ErrNotFound
		case "tea-scope":
			return core.NewInsufficientScopeError(core.ScopeRead)
		case "tea-down":
			return core.ErrAuthzUnavailable
		}
		return core.WithJoinHint(core.ErrForbidden, owner) // a role refusal, however wrapped
	}
	for _, tc := range []struct {
		answer core.OwnerAnswer
		pieces []string
		found  []string
		named  bool
		refuse string
	}{
		{core.OwnersSkipped, nil, nil, false, ""},
		{core.OwnersSkipped, []string{"", ""}, nil, false, ""},
		{core.OwnersSkipped, []string{"tea-b", "tea-a", "tea-nowhere", "tea-a", "tea-c"}, []string{"tea-a", "tea-c"}, true, ""},
		{core.OwnersSkipped, []string{" tea-a"}, nil, true, ""},
		{core.FirstOwnerNotFound, []string{"", "tea-a"}, []string{"tea-a"}, true, ""},
		{core.FirstOwnerNotFound, []string{"tea-a", "tea-b", "tea-nowhere"}, nil, true, "not found: owner: tea-b"},
		{core.FirstOwnerNotFound, []string{",tea-nowhere"}, nil, true, "not found: owner"},
		{core.FirstOwnerNotFound, []string{"TEA-B"}, nil, true, "not found: owner"},
		{core.OwnersNotFound, []string{""}, nil, false, ""},
		{core.OwnersNotFound, []string{"tea-a", ""}, []string{"tea-a"}, true, ""},
		{core.OwnersNotFound, []string{"tea-b", "", "tea-a", "tea-nowhere", "tea-b"}, nil, true, "not found: owners tea-b, tea-nowhere, tea-b"},
		{core.OwnersNotFound, []string{"tea-b", " tea-a"}, nil, true, "not found: owners"},
		{core.OwnersNotFoundBlankToo, []string{""}, nil, true, "not found: owners "},
		{core.OwnersNotFoundBlankToo, []string{"", ""}, nil, true, "not found: owners , "},
		{core.OwnersNotFoundBlankToo, []string{"tea-a", ""}, nil, true, "not found: owners "},
		{core.OwnersNotFoundBlankToo, []string{"", "tea-b"}, nil, true, "not found: owners , tea-b"},
		{core.OwnersNotFoundBlankToo, []string{"tea-a", "tea-c", "tea-a"}, []string{"tea-a", "tea-c"}, true, ""},
	} {
		found, named, err := core.FindOwners(ctx, tc.answer, tc.pieces, find)
		if tc.refuse != "" {
			if !errors.Is(err, core.ErrNotFound) || err.Error() != tc.refuse {
				t.Errorf("FindOwners(%d, %q) = %v, want 404 %q", tc.answer, tc.pieces, err, tc.refuse)
			}
			continue
		}
		if err != nil || named != tc.named || !slices.Equal(found, tc.found) {
			t.Errorf("FindOwners(%d, %q) = %v, %v, %v; want %v, %v", tc.answer, tc.pieces, found, named, err, tc.found, tc.named)
		}
	}
	// A refusal with a cause of its own is not one it cannot find.
	for _, owner := range []string{"tea-scope", "tea-down"} {
		for _, answer := range []core.OwnerAnswer{core.OwnersSkipped, core.FirstOwnerNotFound, core.OwnersNotFound, core.OwnersNotFoundBlankToo} {
			if _, _, err := core.FindOwners(ctx, answer, []string{"tea-a", owner}, find); errors.Is(err, core.ErrNotFound) || err == nil {
				t.Errorf("FindOwners(%d, %s) = %v, want its own refusal", answer, owner, err)
			}
		}
	}
	// Each owner is asked once, however often it is named.
	clear(asked)
	_, _, _ = core.FindOwners(ctx, core.OwnersNotFound, []string{"tea-a", "tea-b", "tea-a", "tea-b"}, find)
	if asked["tea-a"] != 1 || asked["tea-b"] != 1 {
		t.Errorf("asked = %v, want each owner once", asked)
	}
}

// FirstEnvironmentNotFound answers the first environment the caller cannot
// find, in the order sent, a blank piece dropped; an error that does not say
// so leaves the filter alone.
func TestFirstEnvironmentNotFound(t *testing.T) {
	ctx := context.Background()
	workspace := func(_ context.Context, id string) (string, error) {
		switch id {
		case "evm-a":
			return "tea-a", nil
		case "evm-down":
			return "", core.ErrAuthzUnavailable
		case "evm-foreign":
			return "", core.ErrForbidden
		}
		return "", core.ErrNotFound
	}
	for pieces, want := range map[string]string{
		"":                      "",
		",evm-a,":               "",
		"evm-a,evm-down":        "",
		"evm-a,evm-b,evm-c":     "not found: environment: evm-b",
		",evm-foreign,evm-b":    "not found: environment: evm-foreign",
		"evm-a, evm-a":          "not found: environment",
		"evm-down,Sk-Live-1234": "not found: environment",
	} {
		err := core.FirstEnvironmentNotFound(ctx, strings.Split(pieces, ","), workspace)
		if want == "" {
			if err != nil {
				t.Errorf("FirstEnvironmentNotFound(%q) = %v, want none", pieces, err)
			}
			continue
		}
		if !errors.Is(err, core.ErrNotFound) || err.Error() != want {
			t.Errorf("FirstEnvironmentNotFound(%q) = %v, want 404 %q", pieces, err, want)
		}
	}
	if err := core.FirstEnvironmentNotFound(ctx, []string{"evm-b"}, nil); err != nil {
		t.Errorf("unwired = %v, want none", err)
	}
}

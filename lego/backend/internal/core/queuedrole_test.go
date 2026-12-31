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

package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// adminRelations is what model.fga gives an Admin and not a Developer, with
// every role it gives it to.
func TestAdminRelationsAreTheModels(t *testing.T) {
	want := map[string][]string{}
	for _, relation := range modelRoleRelations["admin"] {
		if slices.Contains(modelRoleRelations["developer"], relation) {
			continue
		}
		for role, relations := range modelRoleRelations {
			if slices.Contains(relations, relation) {
				want[relation] = append(want[relation], role)
			}
		}
	}
	if len(want) == 0 {
		t.Fatalf("%s gives an Admin nothing of their own: the parser or the model changed", modelPath)
	}
	for relation, roles := range want {
		slices.Sort(roles)
		if got := slices.Sorted(slices.Values(adminRelations[relation])); !slices.Equal(got, roles) {
			t.Errorf("adminRelations[%s] = %v, want %v as in %s", relation, got, roles, modelPath)
		}
	}
	if len(adminRelations) != len(want) {
		t.Errorf("adminRelations = %v, want only %v", adminRelations, want)
	}
}

// roleQueue is what OpenFGA is still owed: the role each subject's membership
// has. asked are the subjects it was asked about.
type roleQueue struct {
	owed  map[string]string
	err   error
	asked []string
}

func (q *roleQueue) QueuedRole(_ context.Context, _, subject string) (string, bool, error) {
	q.asked = append(q.asked, subject)
	role, queued := q.owed[subject]
	return role, queued, q.err
}

// decisions asks for relation on tea-a on every path a verb or a projection
// takes, and returns the refusal they agree on.
func decisions(t *testing.T, b *Base, ctx context.Context, relation string) error {
	t.Helper()
	object := WorkspaceObject("tea-a")
	err := b.AuthorizeOn(ctx, relation, object)
	if fresh := b.AuthorizeFreshOn(ctx, relation, object); (fresh == nil) != (err == nil) {
		t.Errorf("%s: AuthorizeFreshOn = %v, AuthorizeOn = %v", relation, fresh, err)
	}
	if ok, holdsErr := b.HoldsFresh(ctx, relation, object); holdsErr == nil && ok != (err == nil) {
		t.Errorf("%s: HoldsFresh = %v, AuthorizeOn = %v", relation, ok, err)
	}
	if d := b.CanDecisionOn(ctx, relation, object); d.Allowed() != (err == nil) {
		t.Errorf("%s: CanDecisionOn = %+v, AuthorizeOn = %v", relation, d, err)
	}
	return err
}

// While OpenFGA is owed a member's role, it answers an Admin's relation only
// for a role that has it. Every other relation is OpenFGA's alone.
func TestAQueuedRoleDecidesTheAdminRelations(t *testing.T) {
	person := WithIdentity(context.Background(), Identity{Subject: "person-a", Method: MethodSession})
	for name, tc := range map[string]struct {
		ctx     context.Context
		queued  map[string]string
		refused []string
		whose   string
	}{
		"nothing queued":                 {ctx: person},
		"another member's":               {ctx: person, queued: map[string]string{"person-b": "viewer"}},
		"on the way to Viewer":           {ctx: person, queued: map[string]string{"person-a": "viewer"}, refused: []string{RelCanManage, RelCanManageBilling}, whose: "your "},
		"on the way to Developer":        {ctx: person, queued: map[string]string{"person-a": "developer"}, refused: []string{RelCanManage, RelCanManageBilling}, whose: "your "},
		"on the way to Billing":          {ctx: person, queued: map[string]string{"person-a": "billing"}, refused: []string{RelCanManage}, whose: "your "},
		"Admin, owed again":              {ctx: person, queued: map[string]string{"person-a": "admin"}},
		"a key of someone stepping down": {ctx: keyContext("key-a"), queued: map[string]string{"person-a": "developer"}, refused: []string{RelCanManage, RelCanManageBilling}, whose: "the key creator's "},
		"a key that follows them":        {ctx: keyContext("key-a"), queued: map[string]string{"key-a": "developer"}, refused: []string{RelCanManage, RelCanManageBilling}, whose: "your "},
	} {
		t.Run(name, func(t *testing.T) {
			m := newRoleModel()
			m.grant("person-a", "tea-a", "admin")
			m.grant("key-a", "tea-a", "admin")
			q := &roleQueue{owed: tc.queued}
			b := &Base{Authz: m, Workspace: fakeWorkspace{"key-a": "tea-a"}, QueuedRole: q.QueuedRole,
				KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a"}}}
			for _, relation := range modelRoleRelations["admin"] {
				q.asked = nil
				err := decisions(t, b, tc.ctx, relation)
				if want := slices.Contains(tc.refused, relation); want != (err != nil) {
					t.Errorf("%s = %v, want refused %v", relation, err, want)
				} else if want && (!errors.Is(err, ErrForbidden) || !strings.Contains(err.Error(), tc.whose+"workspace role change is still being applied")) {
					t.Errorf("%s = %v, want a 403 that says %srole change is still being applied", relation, err, tc.whose)
				}
				if adminRelations[relation] == nil && len(q.asked) != 0 {
					t.Errorf("%s read the queue for %v, want no read", relation, q.asked)
				}
			}
		})
	}
}

// The queue only ever refuses: whoever OpenFGA refuses stays refused, without a
// read, and a queue that cannot answer is no yes.
func TestTheRoleQueueGrantsNothing(t *testing.T) {
	m := newRoleModel()
	m.grant("dev-a", "tea-a", "developer")
	m.grant("admin-a", "tea-a", "admin")
	q := &roleQueue{owed: map[string]string{"dev-a": "admin"}}
	b := &Base{Authz: m, QueuedRole: q.QueuedRole}
	as := func(subject string) context.Context {
		return WithIdentity(context.Background(), Identity{Subject: subject, Method: MethodSession})
	}
	if err := decisions(t, b, as("dev-a"), RelCanManage); !errors.Is(err, ErrForbidden) || len(q.asked) != 0 {
		t.Errorf("a Developer on the way to Admin = %v after %d reads, want OpenFGA's refusal and none", err, len(q.asked))
	}
	q.err = errors.New("db down")
	if err := decisions(t, b, as("admin-a"), RelCanManage); !errors.Is(err, ErrAuthzUnavailable) {
		t.Errorf("an unreadable queue = %v, want ErrAuthzUnavailable", err)
	}
	if err := decisions(t, b, as("admin-a"), RelCanCreate); err != nil {
		t.Errorf("an unreadable queue refused an ordinary relation: %v", err)
	}
}

// A workspace delete's retry is the store's decision once OpenFGA has refused
// its Admin (AuthorizeWorkspaceOrRecorded), whatever is queued.
func TestARecordedAdminNeedsNoSettledRole(t *testing.T) {
	q := &roleQueue{owed: map[string]string{"person-a": "admin"}}
	b := &Base{Authz: newRoleModel(), QueuedRole: q.QueuedRole}
	ctx := WithIdentity(context.Background(), Identity{Subject: "person-a", Method: MethodSession})
	if _, err := b.AuthorizeWorkspaceOrRecorded(ctx, RelCanManage, "tea-a",
		func(context.Context, string, string) (bool, error) { return true, nil }); err != nil {
		t.Fatalf("the retry = %v, want it admitted", err)
	}
}

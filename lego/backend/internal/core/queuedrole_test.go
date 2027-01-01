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
	"time"
)

// relationRoles is every relation of model.fga that some role lacks, with every
// role the model gives it to.
func TestRelationRolesAreTheModels(t *testing.T) {
	want := 0
	for _, relation := range modelRelations {
		var roles []string
		for role, relations := range modelRoleRelations {
			if slices.Contains(relations, relation) {
				roles = append(roles, role)
			}
		}
		if len(roles) == len(modelRoleRelations) {
			roles = nil // a role change takes it from nobody
		} else {
			want++
		}
		slices.Sort(roles)
		if got := slices.Sorted(slices.Values(relationRoles[relation])); !slices.Equal(got, roles) {
			t.Errorf("relationRoles[%s] = %v, want %v as in %s", relation, got, roles, modelPath)
		}
	}
	if want == 0 || len(relationRoles) != want {
		t.Errorf("relationRoles = %v, want the model's %d", relationRoles, want)
	}
}

// roleQueue is what OpenFGA is still owed: the role each subject's membership
// has. asked are the subjects it was asked about, and looks how often it was
// asked whether it holds anything.
type roleQueue struct {
	owed  map[string]string
	err   error
	asked []string
	looks int
}

func (q *roleQueue) QueuedRole(_ context.Context, _, subject string) (string, bool, error) {
	q.asked = append(q.asked, subject)
	role, queued := q.owed[subject]
	return role, queued, q.err
}

func (q *roleQueue) AnyRoleQueued(context.Context) (bool, error) {
	q.looks++
	return len(q.owed) > 0, q.err
}

// sessionModel is roleModel with the model's agent session ags-a of tea-a,
// which inherits every relation from its workspace.
type sessionModel struct{ *roleModel }

const sessionA = AgentSessionObjectPrefix + "ags-a"

func (m sessionModel) parent(object string) string {
	if object == sessionA {
		return WorkspaceObject("tea-a")
	}
	return object
}

func (m sessionModel) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	return m.roleModel.Check(ctx, subject, relation, m.parent(object))
}

func (m sessionModel) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return m.roleModel.CheckFresh(ctx, subject, relation, m.parent(object))
}

func asPerson(subject string) context.Context {
	return WithIdentity(context.Background(), Identity{Subject: subject, Method: MethodSession})
}

// decisions asks for relation on object on every path a verb or a projection
// takes, and returns the refusal they agree on.
func decisions(t *testing.T, b *Base, ctx context.Context, relation, object string) error {
	t.Helper()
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

// While OpenFGA is owed a member's role, they hold what both the role it still
// has and the role they are getting give, on a workspace and on its agent
// sessions: nothing of the old role alone, and nothing of the new one early.
func TestAQueuedRoleTakesTheOldRoleAwayAtOnce(t *testing.T) {
	person := asPerson("person-a")
	type queueCase struct {
		ctx     context.Context
		has     string // OpenFGA's role for person-a and for their key
		queued  map[string]string
		getting string // the role that decides beside OpenFGA's; "" for none
		whose   string
	}
	cases := map[string]queueCase{
		"nothing queued":                 {ctx: person, has: "admin"},
		"another member's":               {ctx: person, has: "admin", queued: map[string]string{"person-b": "viewer"}},
		"a key of someone stepping down": {ctx: keyContext("key-a"), has: "admin", queued: map[string]string{"person-a": "viewer"}, getting: "viewer", whose: "the key creator's "},
		"a key that follows them":        {ctx: keyContext("key-a"), has: "admin", queued: map[string]string{"key-a": "developer"}, getting: "developer", whose: "your "},
	}
	for has := range modelRoleRelations {
		for getting := range modelRoleRelations {
			cases[has+" on the way to "+getting] = queueCase{ctx: person, has: has, queued: map[string]string{"person-a": getting}, getting: getting, whose: "your "}
		}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := newRoleModel()
			m.grant("person-a", "tea-a", tc.has)
			m.grant("key-a", "tea-a", tc.has)
			q := &roleQueue{owed: tc.queued}
			b := &Base{Authz: sessionModel{m}, Workspace: fakeWorkspace{"key-a": "tea-a"}, QueuedRole: q.QueuedRole,
				TwoFactor:   &recordingGate{objectWorkspace: map[string]string{sessionA: "tea-a"}},
				KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a"}}}
			for _, object := range []string{WorkspaceObject("tea-a"), sessionA} {
				for _, relation := range modelRelations {
					q.asked = nil
					err := decisions(t, b, tc.ctx, relation, object)
					had := slices.Contains(modelRoleRelations[tc.has], relation)
					keeps := tc.getting == "" || slices.Contains(modelRoleRelations[tc.getting], relation)
					switch {
					case had && keeps && err != nil:
						t.Errorf("%s on %s = %v, want it allowed", relation, object, err)
					case !had && (!errors.Is(err, ErrForbidden) || strings.Contains(err.Error(), "still being applied")):
						t.Errorf("%s on %s = %v, want OpenFGA's own refusal", relation, object, err)
					case had && !keeps && (!errors.Is(err, ErrForbidden) || !strings.Contains(err.Error(), tc.whose+"workspace role change is still being applied")):
						t.Errorf("%s on %s = %v, want a 403 that says %srole change is still being applied", relation, object, err, tc.whose)
					}
					if (!had || relationRoles[relation] == nil) && len(q.asked) != 0 {
						t.Errorf("%s on %s read the queue for %v, want no read", relation, object, q.asked)
					}
				}
			}
			if tc.whose == "your " && tc.ctx == person {
				// What a member may give a key of theirs is asked by name.
				for _, relation := range modelRelations {
					ok, err := b.SubjectHoldsFresh(tc.ctx, "person-a", relation, WorkspaceObject("tea-a"))
					want := slices.Contains(modelRoleRelations[tc.has], relation) && slices.Contains(modelRoleRelations[tc.getting], relation)
					if ok != want || err != nil {
						t.Errorf("SubjectHoldsFresh(%s) = %v, %v, want %v", relation, ok, err, want)
					}
				}
			}
		})
	}
}

// The queue only ever refuses: whoever OpenFGA refuses stays refused, without a
// read, and a queue that cannot answer is no yes, nor a no to what every role
// holds.
func TestTheRoleQueueGrantsNothing(t *testing.T) {
	m := newRoleModel()
	m.grant("dev-a", "tea-a", "developer")
	m.grant("admin-a", "tea-a", "admin")
	q := &roleQueue{owed: map[string]string{"dev-a": "admin"}}
	b := &Base{Authz: m, QueuedRole: q.QueuedRole}
	object := WorkspaceObject("tea-a")
	if err := decisions(t, b, asPerson("dev-a"), RelCanManage, object); !errors.Is(err, ErrForbidden) || len(q.asked) != 0 {
		t.Errorf("a Developer on the way to Admin = %v after %d reads, want OpenFGA's refusal and none", err, len(q.asked))
	}
	q.err = errors.New("db down")
	for relation := range relationRoles {
		if err := decisions(t, b, asPerson("admin-a"), relation, object); !errors.Is(err, ErrAuthzUnavailable) {
			t.Errorf("%s with an unreadable queue = %v, want ErrAuthzUnavailable", relation, err)
		}
	}
	for _, relation := range []string{RelCanView, RelCanManageSSHKeys} {
		if err := decisions(t, b, asPerson("admin-a"), relation, object); err != nil {
			t.Errorf("an unreadable queue refused %s, which every role holds: %v", relation, err)
		}
	}
}

// A cached decision, which the pages' reads and probes ride, reads no member's
// row while nothing is queued. A fresh one always does.
func TestACachedDecisionReadsAMembersRowOnlyWhileARoleIsQueued(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "admin")
	q := &roleQueue{}
	now := time.Now()
	b := &Base{Authz: m, QueuedRole: q.QueuedRole, AnyRoleQueued: glanceAtRoleQueue(q.AnyRoleQueued, func() time.Time { return now })}
	person, object := asPerson("person-a"), WorkspaceObject("tea-a")
	cached := func() (refused []string) {
		for relation := range relationRoles {
			if !b.CanDecisionOn(person, relation, object).Allowed() {
				refused = append(refused, relation)
			}
		}
		slices.Sort(refused)
		return refused
	}

	for range 3 {
		if refused := cached(); refused != nil {
			t.Fatalf("with nothing queued, refused %v", refused)
		}
	}
	for _, relation := range []string{RelCanViewLogs, RelCanViewActivity} {
		if err := b.AuthorizeOn(person, relation, object); err != nil {
			t.Fatalf("%s = %v", relation, err)
		}
	}
	if len(q.asked) != 0 || q.looks != 1 {
		t.Fatalf("cached decisions read %d rows and looked %d times, want 0 and 1", len(q.asked), q.looks)
	}
	q.owed = map[string]string{"person-a": "viewer"}
	if err := b.AuthorizeOn(person, RelCanCreate, object); !errors.Is(err, ErrForbidden) || len(q.asked) != 1 {
		t.Fatalf("a write = %v after %d reads, want it refused at once after 1", err, len(q.asked))
	}
	now = now.Add(roleQueueGlanceTTL)
	var want []string
	for relation, roles := range relationRoles {
		if !slices.Contains(roles, "viewer") {
			want = append(want, relation)
		}
	}
	slices.Sort(want)
	if refused := cached(); !slices.Equal(refused, want) || q.looks != 2 {
		t.Fatalf("%v later, refused %v after %d looks, want %v after 2", roleQueueGlanceTTL, refused, q.looks, want)
	}
}

// The S3 gateway's fresh decisions read no member's row while nothing is queued
// either. One made after the next look follows the queue, and an outage of the
// database is a refusal only once the last look is too old to stand.
func TestAProgramThatGlancesFirstReadsAMembersRowOnlyWhileARoleIsQueued(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "developer")
	m.grant("person-b", "tea-a", "developer")
	q := &roleQueue{}
	now := time.Now()
	b := &Base{Authz: m, QueuedRole: queuedRoleAfterGlance(q, func() time.Time { return now })}
	expect := func(when string, after time.Duration, person string, want error, looks, asked int) {
		t.Helper()
		now = now.Add(after)
		q.looks, q.asked = 0, nil
		for _, relation := range []string{RelCanViewSensitive, RelCanCreate} {
			if err := b.AuthorizeOn(asPerson(person), relation, WorkspaceObject("tea-a")); !errors.Is(err, want) {
				t.Errorf("%s: %s = %v, want %v", when, relation, err, want)
			}
		}
		if q.looks != looks || len(q.asked) != asked {
			t.Errorf("%s: %d looks and %d rows read, want %d and %d", when, q.looks, len(q.asked), looks, asked)
		}
	}
	expect("nothing queued", 0, "person-a", nil, 1, 0)
	expect("nothing queued, again", roleQueueGlanceTTL-1, "person-a", nil, 0, 0)
	q.owed = map[string]string{"person-a": "viewer"}
	expect("the next look", 1, "person-a", ErrForbidden, 1, 2)
	expect("somebody else", 0, "person-b", nil, 0, 2)
	q.owed = map[string]string{"person-a": "admin"}
	expect("a role on its way up", 0, "person-a", nil, 0, 2)
	q.owed = nil
	expect("the role applied", 0, "person-a", nil, 0, 2)
	expect("nothing queued any more", roleQueueGlanceTTL, "person-a", nil, 1, 0)
	q.err = errors.New("db down")
	expect("a short outage", roleQueueGlanceTTL, "person-a", nil, 1, 0)
	expect("a long one", PositiveTTL, "person-a", ErrAuthzUnavailable, 2, 0)
}

// An ordinary read outlives a short outage of the database as it does without
// the question: the last answer stands as long as a cached decision may, and
// the database is not asked again at once.
func TestAnUnreadableRoleQueueKeepsItsLastAnswerForAWhile(t *testing.T) {
	q := &roleQueue{}
	now := time.Now()
	glance := glanceAtRoleQueue(q.AnyRoleQueued, func() time.Time { return now })
	ctx := context.Background()
	look := func(after time.Duration) (bool, error) {
		now = now.Add(after)
		return glance(ctx)
	}
	if some, err := look(0); some || err != nil {
		t.Fatalf("an empty queue = %v, %v", some, err)
	}
	q.err = errors.New("db down")
	for range 2 {
		if some, err := look(roleQueueGlanceTTL / 2); some || err != nil {
			t.Fatalf("a queue that stopped answering = %v, %v, want the last answer", some, err)
		}
	}
	if _, err := look(0); err != nil || q.looks != 2 {
		t.Fatalf("the next read = %v after %d looks, want the last answer after 2", err, q.looks)
	}
	if _, err := look(PositiveTTL); err == nil {
		t.Fatal("a queue unreadable for longer than a cached decision lives still answered")
	}
	q.err, q.owed = nil, map[string]string{"person-a": "viewer"}
	if some, err := look(0); !some || err != nil {
		t.Fatalf("the queue back = %v, %v, want it read again at once", some, err)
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

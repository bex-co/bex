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

package agentsessions

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// usrAlice and usrCarol are the usr- spelling of the own- ids minted for the
// two subjects below.
const (
	usrAlice = "usr-ae0000000000000000aa"
	usrCarol = "usr-ce0000000000000000cc"
)

// subjectOwners is a user-id table that also inverts, as *store.PGStore does.
type subjectOwners struct{ coretest.UserIDs }

func (s subjectOwners) SubjectForOwnerID(_ context.Context, ownID string) (string, error) {
	for subject, own := range s.UserIDs {
		if own == ownID {
			return subject, nil
		}
	}
	return "", store.ErrNotFound
}

func nameThePeople(svc *Service) {
	svc.UserIDs = subjectOwners{coretest.UserIDs{
		"alice": strings.Replace(usrAlice, "usr-", "own-", 1),
		"carol": strings.Replace(usrCarol, "usr-", "own-", 1),
	}}
	svc.KeyCreators = coretest.KeyCreators{"key-alice": "alice", "key-orphan": ""}
}

// peopleLeaks are the raw spellings the three tests below seed: a subject, a
// key's client id, a client that is no one, and the own- ids (w9/158).
var peopleLeaks = []string{"alice", "carol", "key-alice", "key-orphan", "6f1c2e0a-3b7d-4c55-9a1e-0d2f4b8c7e11"}

// A session reads its creator as the person's usr- id, a key's sessions as
// the member who minted it, and one that names no person reads empty (never a
// subject or client id); createdBy filters take the usr- id or a raw subject.
func TestSessionCreatorsAndFilterAreUsrIDs(t *testing.T) {
	svc, st, fga, _ := fixture()
	fga.members["carol"] = fga.members["alice"]
	fga.members["key-alice"] = fga.members["alice"]
	nameThePeople(svc)
	made := map[string]string{}
	for _, who := range []string{"alice", "key-alice", "carol", "carol-2"} {
		ctx := caller(strings.TrimSuffix(who, "-2"))
		if who == "key-alice" {
			ctx = apiKeyCaller(who)
		}
		view, err := svc.Create(ctx, createInput())
		if err != nil {
			t.Fatalf("create as %s: %v", who, err)
		}
		made[who] = view.ID
		st.now = st.now.Add(1)
	}
	// A row from before attribution holds a key's own client id; one holds a
	// client that is no key and no member.
	legacy, ghost := made["carol"], made["carol-2"]
	row := st.rows[legacy]
	row.CreatedBy = "key-alice"
	st.rows[legacy] = row
	row = st.rows[ghost]
	row.CreatedBy = "6f1c2e0a-3b7d-4c55-9a1e-0d2f4b8c7e11"
	st.rows[ghost] = row

	ctx := caller("alice")
	for id, want := range map[string]string{made["alice"]: usrAlice, made["key-alice"]: usrAlice, legacy: usrAlice, ghost: ""} {
		got, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		coretest.AssertNoIdentityLeak(t, "session "+id, got, peopleLeaks...)
		if got.CreatedBy != want {
			t.Errorf("session %s createdBy = %q, want %q", id, got.CreatedBy, want)
		}
	}
	listed, _, err := svc.List(ctx, ListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "session list", listed, peopleLeaks...)
	for _, v := range listed {
		if len(v.CreatedBy) > 0 && !strings.HasPrefix(v.CreatedBy, "usr-") {
			t.Errorf("list names %q, not a usr- id", v.CreatedBy)
		}
	}
	// The key-made session is stored as alice (ActingSubject), so alice's
	// usr- id and her raw subject both list it with hers; an unknown usr- id
	// lists none.
	want := []string{made["alice"], made["key-alice"]}
	slices.Sort(want)
	for _, filter := range [][]string{{usrAlice}, {"alice"}} {
		if got := listIDs(t, svc, ctx, ListRequest{CreatedBy: filter}); !slices.Equal(slices.Sorted(slices.Values(got)), want) {
			t.Errorf("createdBy=%v = %v, want %v", filter, got, want)
		}
	}
	if got := listIDs(t, svc, ctx, ListRequest{CreatedBy: []string{"usr-zz0000000000000000zz"}}); len(got) != 0 {
		t.Errorf("an unknown usr- id lists %v, want none", got)
	}
	if got := listIDs(t, svc, ctx, ListRequest{CreatedBy: []string{usrAlice, usrCarol}}); len(got) != 2 {
		t.Errorf("createdBy=alice,carol = %v, want the two alice rows (carol's were rewritten to a key and a ghost client)", got)
	}
}

// An automation reads createdBy as a usr- id, a key-made one as its creator.
func TestAutomationCreatorReadsUsrID(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{"alice": "developer", "key-alice": "developer"}}
	nameThePeople(svc)
	byKey, err := svc.CreateAgentAutomation(apiKeyCaller("key-alice"), "tea-a", automationInput("by-key"))
	if err != nil {
		t.Fatal(err)
	}
	byMember, err := svc.CreateAgentAutomation(caller("alice"), "tea-a", automationInput("by-member"))
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "create automation", []any{byKey, byMember}, peopleLeaks...)
	if byKey.CreatedBy != usrAlice || byMember.CreatedBy != usrAlice {
		t.Fatalf("createdBy = %q (key), %q (member), want %s", byKey.CreatedBy, byMember.CreatedBy, usrAlice)
	}
	list, err := svc.AgentAutomations(caller("alice"), "tea-a", false, "", 10)
	if err != nil || len(list.Automations) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	coretest.AssertNoIdentityLeak(t, "list automations", list, peopleLeaks...)
	for _, a := range list.Automations {
		if a.CreatedBy != usrAlice {
			t.Errorf("listed %s createdBy = %q, want %s", a.Name, a.CreatedBy, usrAlice)
		}
	}
	// The scheduler still runs as the stored subject.
	if got, _ := svc.AgentAutomation(caller("alice"), "tea-a", byKey.ID); got.CreatedBy != usrAlice {
		t.Errorf("read createdBy = %q", got.CreatedBy)
	}
}

// A data-use acknowledgement made with a key records the key's creator, and
// reads as that member's usr- id; an acknowledger that names no one reads empty.
func TestDataUseAcknowledgementReadsUsrID(t *testing.T) {
	t.Cleanup(agentsession.SetProfileRequiresDataUseForTest("muse", true))
	envs := newFakeEnvironments()
	svc := environmentService("tea-a", envs)
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{"alice": "admin", "key-alice": "admin"}}
	nameThePeople(svc)
	got, err := svc.UpdateEnvironment(apiKeyCaller("key-alice"), "tea-a", EnvironmentInput{AcknowledgeAgentDataUse: []string{"muse"}})
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "acknowledge data use", got, peopleLeaks...)
	if by := got.AgentDataUse[0].AcknowledgedBy; by == nil || *by != usrAlice {
		t.Fatalf("acknowledgedBy = %v, want %s", by, usrAlice)
	}
	if stored := envs.rows["tea-a"].DataUseAcks["muse"].By; stored != "alice" {
		t.Fatalf("stored acknowledger = %q, want the key's creator alice", stored)
	}
	ack := envs.rows["tea-a"].DataUseAcks["muse"]
	ack.By = "deleted:own-gone"
	envs.rows["tea-a"].DataUseAcks["muse"] = ack
	got, err = svc.Environment(caller("alice"), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	coretest.AssertNoIdentityLeak(t, "read data use", got, append(peopleLeaks, "own-gone")...)
	if by := got.AgentDataUse[0].AcknowledgedBy; by == nil || *by != "" {
		t.Fatalf("a deleted acknowledger reads %v, want empty", by)
	}
}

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

package deploys

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m756: a deploy's page names who triggered it, Render's
// triggerDetails.user, only where a person did and the caller may read people.

// deployLeaks are the raw spellings these deploy tests seed (w9/158): a
// person's identity subject and an API key's client id. A reply names a
// person by usr- id and email only.
var deployLeaks = []string{"kratos-alice", "kratos-bob", "kratos-gone", "key-client", "key-old"}

// people is the identity directory: the subjects that are people (own- ids)
// and their emails. A former member is still a person with an email; an
// API key's client is neither.
type people struct {
	emails     map[string]string
	ownIDs     map[string]string
	failEmails bool
	emailReads int
	idReads    int
}

func (p *people) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	p.emailReads++
	if p.failEmails {
		return nil, errors.New("kratos down")
	}
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := p.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

func (p *people) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	p.idReads++
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := p.ownIDs[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

func directory() *people {
	return &people{
		emails: map[string]string{
			"kratos-alice": "alice@example.com",
			// Bob has left the workspace: his account and email remain.
			"kratos-bob": "bob@example.com",
		},
		ownIDs: map[string]string{
			"kratos-alice": "own-00000000000000000001",
			"kratos-bob":   "own-00000000000000000002",
			// An account since deleted keeps its id, and no email.
			"kratos-gone": "own-00000000000000000003",
		},
	}
}

// triggerUserFixture is one service whose deploys each name their trigger and
// the subject that opened it.
func triggerUserFixture(t *testing.T, deploys ...store.Deploy) (*Service, *people) {
	t.Helper()
	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	ds := newFakeStore()
	for i := range deploys {
		deploys[i].AppID, deploys[i].Status = "srv-1", store.DeployLive
		deploys[i].CreatedAt = at.Add(-time.Duration(i) * time.Minute)
		deploys[i].UpdatedAt = deploys[i].CreatedAt
	}
	ds.byApp["srv-1"] = deploys
	a := sampleApp("web", "srv-1")
	a.Labels[core.LabelTenant] = "tea-a"
	svc, _ := newService(ds, a)
	dir := directory()
	svc.Emails, svc.UserIDs = dir, dir
	return svc, dir
}

func triggerUserOf(t *testing.T, svc *Service, ctx context.Context, deployID string) any {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx, RequestString: `{
		deploy(serviceId: "web", deployId: "` + deployID + `") { triggerDetails { user { id email } } }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	coretest.AssertNoIdentityLeak(t, "GraphQL deploy triggerDetails", res.Data, deployLeaks...)
	return res.Data.(map[string]any)["deploy"].(map[string]any)["triggerDetails"].(map[string]any)["user"]
}

func TestTriggerUserNamesThePersonWhoTriggeredADeploy(t *testing.T) {
	svc, _ := triggerUserFixture(t,
		store.Deploy{ID: "dep-manual", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-api", Trigger: store.TriggerAPI, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-rollback", Trigger: store.TriggerRollback, TriggeredBy: "kratos-alice", RollbackOf: "dep-manual"},
		store.Deploy{ID: "dep-env", Trigger: store.TriggerConfigChange, TriggeredBy: "kratos-alice"},
	)
	want := map[string]any{"id": "usr-00000000000000000001", "email": "alice@example.com"}
	for _, id := range []string{"dep-manual", "dep-api", "dep-rollback", "dep-env"} {
		got, _ := triggerUserOf(t, svc, context.Background(), id).(map[string]any)
		if got["id"] != want["id"] || got["email"] != want["email"] {
			t.Errorf("%s: user = %v, want %v", id, got, want)
		}
	}
}

// A member who has since left still answers their email, as the events feed
// names them: the deploy page says no more about them than bex did.
func TestTriggerUserOfAFormerMemberKeepsTheirEmail(t *testing.T) {
	svc, _ := triggerUserFixture(t, store.Deploy{ID: "dep-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-bob"})
	got, _ := triggerUserOf(t, svc, context.Background(), "dep-1").(map[string]any)
	if got["email"] != "bob@example.com" || got["id"] != "usr-00000000000000000002" {
		t.Errorf("user = %v, want Bob", got)
	}
}

// Nobody is named for a deploy no person triggered, whatever subject opened
// it: the platform's rebuild, an API key, an auto-deploy on a push, a
// Blueprint sync, a deploy hook, a restart; nor for a subject whose account is
// gone, and none when the lookup fails, which never fails the read.
func TestTriggerUserIsNullWhenNoPersonTriggeredTheDeploy(t *testing.T) {
	svc, dir := triggerUserFixture(t,
		store.Deploy{ID: "dep-platform", Trigger: store.TriggerDeployedByRender, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-key", Trigger: store.TriggerAPI, TriggeredBy: "key-client-1"},
		store.Deploy{ID: "dep-push", Trigger: store.TriggerNewCommit},
		store.Deploy{ID: "dep-blueprint", Trigger: store.TriggerBlueprintSync, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-hook", Trigger: store.TriggerDeployHook},
		store.Deploy{ID: "dep-restart", Trigger: store.TriggerRestart, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-settings", Trigger: store.TriggerSettingsChange, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-gone", Trigger: store.TriggerManual, TriggeredBy: "kratos-gone"},
	)
	for _, id := range []string{"dep-platform", "dep-key", "dep-push", "dep-blueprint", "dep-hook", "dep-restart", "dep-settings", "dep-gone"} {
		if got := triggerUserOf(t, svc, context.Background(), id); got != nil {
			t.Errorf("%s: user = %v, want null", id, got)
		}
	}

	dir.failEmails = true
	svc.Store.(*fakeStore).byApp["srv-1"] = append(svc.Store.(*fakeStore).byApp["srv-1"],
		store.Deploy{ID: "dep-x", AppID: "srv-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice", Status: store.DeployLive})
	if got := triggerUserOf(t, svc, context.Background(), "dep-x"); got != nil {
		t.Errorf("a failed lookup: user = %v, want null", got)
	}
}

// The list names each page's people in one read of each lookup, and none
// when the selection does not ask for them.
func TestTriggerUsersOnTheListAreOneReadPerPage(t *testing.T) {
	svc, dir := triggerUserFixture(t,
		store.Deploy{ID: "dep-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-2", Trigger: store.TriggerManual, TriggeredBy: "kratos-bob"},
		store.Deploy{ID: "dep-3", Trigger: store.TriggerAPI, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-4", Trigger: store.TriggerNewCommit},
	)
	schema := testSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ deploys(serviceId: "web") { id triggerDetails { user { email } } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	want := map[string]any{"dep-1": "alice@example.com", "dep-2": "bob@example.com", "dep-3": "alice@example.com", "dep-4": nil}
	for _, row := range res.Data.(map[string]any)["deploys"].([]any) {
		d := row.(map[string]any)
		var got any
		if u, ok := d["triggerDetails"].(map[string]any)["user"].(map[string]any); ok {
			got = u["email"]
		}
		if got != want[d["id"].(string)] {
			t.Errorf("%s: email = %v, want %v", d["id"], got, want[d["id"].(string)])
		}
	}
	if dir.emailReads != 1 || dir.idReads != 1 {
		t.Errorf("reads = %d emails, %d ids, want one each", dir.emailReads, dir.idReads)
	}

	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ deploys(serviceId: "web") { id trigger } }`})
	if len(res.Errors) > 0 || dir.emailReads != 1 || dir.idReads != 1 {
		t.Errorf("a list without triggerDetails read people: %v, %d/%d", res.Errors, dir.emailReads, dir.idReads)
	}
}

// keyGrant answers one fixed grant for every API key.
type keyGrant core.KeyGrant

func (g keyGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

func scopedKey(entries ...core.KeyGrantEntry) keyGrant {
	return keyGrant{Grants: entries}
}

var apiKey = core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}

// A scoped API key reads the person only when it may also read the
// workspace's people (View workspace members); a key with All, and a key with
// both, read them. The deploy itself still reads.
func TestTriggerUserNeedsViewWorkspaceMembersOnAScopedKey(t *testing.T) {
	deploysRead := core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead}
	workspacesRead := core.KeyGrantEntry{Permission: "workspaces", Level: core.KeyLevelRead}
	for name, tc := range map[string]struct {
		grant keyGrant
		want  any
	}{
		"deploys only":           {scopedKey(deploysRead), nil},
		"deploys and workspaces": {scopedKey(deploysRead, workspacesRead), "alice@example.com"},
		"All":                    {keyGrant(core.AllKeyGrant()), "alice@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := triggerUserFixture(t, store.Deploy{ID: "dep-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice"})
			svc.KeyGrants = tc.grant
			var got any
			if u, ok := triggerUserOf(t, svc, core.WithIdentity(context.Background(), apiKey), "dep-1").(map[string]any); ok {
				got = u["email"]
			}
			if got != tc.want {
				t.Errorf("email = %v, want %v", got, tc.want)
			}
		})
	}
}

// memberOf allows only its workspace's member.
type memberOf struct{ subject string }

func (c memberOf) Check(_ context.Context, subject, _, _ string) (bool, error) {
	return subject == c.subject, nil
}

// A member of another workspace reads neither the deploy nor who triggered it.
func TestTriggerUserIsNotReadByAnotherWorkspacesMember(t *testing.T) {
	svc, dir := triggerUserFixture(t, store.Deploy{ID: "dep-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice"})
	svc.Authz = memberOf{subject: "kratos-alice"}
	outsider := core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-mallory", Method: "session", Human: true})
	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: outsider,
		RequestString: `{ deploy(serviceId: "web", deployId: "dep-1") { triggerDetails { user { email } } } }`})
	if len(res.Errors) == 0 || res.Errors[0].Message != core.ErrForbidden.Error() {
		t.Fatalf("errors = %v, want forbidden", res.Errors)
	}
	if d := res.Data.(map[string]any)["deploy"]; d != nil {
		t.Errorf("deploy = %v, want null", d)
	}
	if dir.emailReads != 0 || dir.idReads != 0 {
		t.Errorf("a refused read looked people up: %d/%d", dir.emailReads, dir.idReads)
	}
}

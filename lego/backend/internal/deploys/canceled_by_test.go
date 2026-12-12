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
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m762: a deploy a person canceled says who, Render's canceledBy and
// canceledWithApiKey, only where the caller may read people.

var alice = core.Identity{Subject: "kratos-alice", Method: "session", Human: true}

// personalToken is a person asking with a personal API token: a human OAuth
// token, whose subject is the person (core.Identity: sub distinct from the
// client) rather than a key client. Render's kind=api names them with "via
// API", so the cancel records the key flag beside the person.
var personalToken = core.Identity{Subject: "kratos-alice", Method: core.MethodOAuth2, ClientID: "cli", Human: true, CanonicalScopes: core.ScopeWrite}

// Cancel records who asked on each of its three closing writes: a deferred
// deploy, one waiting on its build, and one with a release.
func TestCancelRecordsWhoAskedOnEveryPath(t *testing.T) {
	for name, tc := range map[string]struct {
		caller core.Identity
		row    store.Deploy
		want   store.DeployCanceler
	}{
		"a release, by a person":                       {alice, store.Deploy{Status: store.DeployBuildInProgress, Generation: 1}, store.DeployCanceler{Subject: "kratos-alice"}},
		"a release, by a person with a personal token": {personalToken, store.Deploy{Status: store.DeployBuildInProgress, Generation: 1}, store.DeployCanceler{Subject: "kratos-alice", APIKey: true}},
		"a release, by an API key":                     {apiKey, store.Deploy{Status: store.DeployBuildInProgress, Generation: 1}, store.DeployCanceler{Subject: "key-client", APIKey: true}},
		"a deferred deploy":                            {alice, store.Deploy{Status: store.DeployQueued, Deferred: true}, store.DeployCanceler{Subject: "kratos-alice"}},
		"a deploy awaiting its build": {apiKey, store.Deploy{Status: store.DeployCreated, AwaitingBuild: true, BuildID: "bld-0000000000000000000a"},
			store.DeployCanceler{Subject: "key-client", APIKey: true}},
	} {
		t.Run(name, func(t *testing.T) {
			ds := newDeferringStore()
			tc.row.ID, tc.row.AppID, tc.row.CreatedAt = "dep-1", "srv-1", time.Now()
			ds.byApp["srv-1"] = []store.Deploy{tc.row}
			svc, _ := newService(ds, sampleApp("web", "srv-1"))
			svc.KeyGrants = keyGrant(core.AllKeyGrant())
			got, err := svc.Cancel(core.WithIdentity(context.Background(), tc.caller), "web", "dep-1")
			if err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			stored, _ := ds.GetDeploy(context.Background(), "srv-1", "dep-1")
			if stored.Status != store.DeployCanceled || stored.CanceledBy != tc.want {
				t.Errorf("stored = %q by %+v, want canceled by %+v", stored.Status, stored.CanceledBy, tc.want)
			}
			if got.canceledBy != tc.want.Subject || got.CanceledWithAPIKey != tc.want.APIKey {
				t.Errorf("answer = %q (key %v), want %+v", got.canceledBy, got.CanceledWithAPIKey, tc.want)
			}
		})
	}
}

// A cancel that loses to the reconciler records nothing.
func TestCancelThatLosesRecordsNoCanceler(t *testing.T) {
	ds := newFakeStore()
	first, _ := ds.CreateDeploy(context.Background(), "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	if won, err := ds.CloseDeploy(context.Background(), first.ID, store.DeployLive, "web:v1"); err != nil || !won {
		t.Fatalf("close: won=%v err=%v", won, err)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	if _, err := svc.Cancel(core.WithIdentity(context.Background(), alice), "web", first.ID); err == nil {
		t.Fatal("a cancel of a live deploy succeeded")
	}
	if stored, _ := ds.GetDeploy(context.Background(), "srv-1", first.ID); stored.CanceledBy != (store.DeployCanceler{}) {
		t.Errorf("a lost cancel recorded %+v", stored.CanceledBy)
	}
}

// cancelUserFixture is triggerUserFixture with each deploy that names a
// canceler or a cancel reason closed canceled.
func cancelUserFixture(t *testing.T, deploys ...store.Deploy) (*Service, *people) {
	t.Helper()
	svc, dir := triggerUserFixture(t, deploys...)
	rows := svc.Store.(*fakeStore).byApp["srv-1"]
	for i, d := range rows {
		if d.CanceledBy != (store.DeployCanceler{}) || d.CancelReason != "" {
			rows[i].Status, rows[i].FinishedAt = store.DeployCanceled, &d.CreatedAt
		}
	}
	return svc, dir
}

const cancelSelection = `canceledBy { id email avatarDownload { url } } canceledWithApiKey`

// canceledByOf answers a deploy's canceledBy and canceledWithApiKey.
func canceledByOf(t *testing.T, svc *Service, ctx context.Context, deployID string) (any, any) {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx, RequestString: `{
		deploy(serviceId: "web", deployId: "` + deployID + `") { ` + cancelSelection + ` }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	coretest.AssertNoIdentityLeak(t, "GraphQL deploy canceledBy", res.Data, deployLeaks...)
	d := res.Data.(map[string]any)["deploy"].(map[string]any)
	return d["canceledBy"], d["canceledWithApiKey"]
}

func TestCanceledByNamesThePersonWhoCanceledADeploy(t *testing.T) {
	svc, _ := cancelUserFixture(t,
		store.Deploy{ID: "dep-alice", Trigger: store.TriggerNewCommit, CanceledBy: store.DeployCanceler{Subject: "kratos-alice"}},
		// Bob has left the workspace: his email still names him.
		store.Deploy{ID: "dep-bob", Trigger: store.TriggerNewCommit, CanceledBy: store.DeployCanceler{Subject: "kratos-bob"}},
	)
	for id, want := range map[string]map[string]any{
		"dep-alice": {"id": "usr-00000000000000000001", "email": "alice@example.com"},
		"dep-bob":   {"id": "usr-00000000000000000002", "email": "bob@example.com"},
	} {
		user, withKey := canceledByOf(t, svc, context.Background(), id)
		got, _ := user.(map[string]any)
		if got["id"] != want["id"] || got["email"] != want["email"] || withKey != false {
			t.Errorf("%s: canceledBy = %v (key %v), want %v without a key", id, user, withKey, want)
		}
	}
}

// Nobody is named for a cancel no person asked for: an API key's (whose
// client is never served as a user, though the flag says a key asked), a
// supersede, an account since deleted, a deploy still open whatever it
// records; and none when the lookup fails, which never fails the read.
func TestCanceledByIsNullWhenNoPersonCanceledTheDeploy(t *testing.T) {
	svc, dir := cancelUserFixture(t,
		store.Deploy{ID: "dep-key", Trigger: store.TriggerAPI, CanceledBy: store.DeployCanceler{Subject: "key-client", APIKey: true}},
		store.Deploy{ID: "dep-superseded", Trigger: store.TriggerNewCommit, CancelReason: "Superseded by dep-new"},
		store.Deploy{ID: "dep-gone", Trigger: store.TriggerNewCommit, CanceledBy: store.DeployCanceler{Subject: "kratos-gone"}},
		store.Deploy{ID: "dep-live", Trigger: store.TriggerNewCommit},
	)
	for id, wantKey := range map[string]any{"dep-key": true, "dep-superseded": false, "dep-gone": false, "dep-live": false} {
		if user, withKey := canceledByOf(t, svc, context.Background(), id); user != nil || withKey != wantKey {
			t.Errorf("%s: canceledBy = %v (key %v), want null (key %v)", id, user, withKey, wantKey)
		}
	}

	rows := svc.Store.(*fakeStore).byApp["srv-1"]
	rows[len(rows)-1].CanceledBy = store.DeployCanceler{Subject: "kratos-alice"}
	if user, _ := canceledByOf(t, svc, context.Background(), "dep-live"); user != nil {
		t.Errorf("a deploy not canceled names its canceler: %v", user)
	}

	dir.failEmails = true
	if user, _ := canceledByOf(t, svc, context.Background(), "dep-gone"); user != nil {
		t.Errorf("a failed lookup: canceledBy = %v, want null", user)
	}
}

// The list names a page's triggers and cancelers together in one read of
// each lookup, and reads no one when the selection asks for neither.
func TestCancelersAndTriggersOnTheListAreOneReadPerPage(t *testing.T) {
	svc, dir := cancelUserFixture(t,
		store.Deploy{ID: "dep-1", Trigger: store.TriggerManual, TriggeredBy: "kratos-bob", CanceledBy: store.DeployCanceler{Subject: "kratos-alice"}},
		store.Deploy{ID: "dep-2", Trigger: store.TriggerManual, TriggeredBy: "kratos-alice"},
		store.Deploy{ID: "dep-3", Trigger: store.TriggerNewCommit, CanceledBy: store.DeployCanceler{Subject: "kratos-bob"}},
	)
	schema := testSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ deploys(serviceId: "web") { id triggerDetails { user { email } } canceledBy { email } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	email := func(u any) any {
		if m, ok := u.(map[string]any); ok {
			return m["email"]
		}
		return nil
	}
	want := map[string][2]any{
		"dep-1": {"bob@example.com", "alice@example.com"},
		"dep-2": {"alice@example.com", nil},
		"dep-3": {nil, "bob@example.com"},
	}
	for _, row := range res.Data.(map[string]any)["deploys"].([]any) {
		d := row.(map[string]any)
		got := [2]any{email(d["triggerDetails"].(map[string]any)["user"]), email(d["canceledBy"])}
		if got != want[d["id"].(string)] {
			t.Errorf("%s: trigger, canceler = %v, want %v", d["id"], got, want[d["id"].(string)])
		}
	}
	if dir.emailReads != 1 || dir.idReads != 1 {
		t.Errorf("reads = %d emails, %d ids, want one each", dir.emailReads, dir.idReads)
	}

	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ deploys(serviceId: "web") { id canceledWithApiKey } }`})
	if len(res.Errors) > 0 || dir.emailReads != 1 || dir.idReads != 1 {
		t.Errorf("a list without people read them: %v, %d/%d", res.Errors, dir.emailReads, dir.idReads)
	}
}

// unreadableGrant is a grant lookup that fails: the canceler fails closed.
type unreadableGrant struct{}

func (unreadableGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant{}, errors.New("openfga down")
}

// A scoped key reads the canceler only with View workspace members, on
// deploy, deploys and cancelDeploy's answer: the email never reaches a key
// that cannot read members, nor one whose grant cannot be read, and the
// deploy itself still reads.
func TestCanceledByNeedsViewWorkspaceMembersOnAScopedKey(t *testing.T) {
	deploysRead := core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead}
	deploysWrite := core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelWrite}
	workspacesRead := core.KeyGrantEntry{Permission: "workspaces", Level: core.KeyLevelRead}
	for name, tc := range map[string]struct {
		grant core.KeyGrantResolver
		want  any
	}{
		"deploys only":           {scopedKey(deploysRead, deploysWrite), nil},
		"an unreadable grant":    {unreadableGrant{}, nil},
		"deploys and workspaces": {scopedKey(deploysRead, deploysWrite, workspacesRead), "alice@example.com"},
		"All":                    {keyGrant(core.AllKeyGrant()), "alice@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := cancelUserFixture(t, store.Deploy{ID: "dep-1", Trigger: store.TriggerNewCommit, CanceledBy: store.DeployCanceler{Subject: "kratos-alice"}})
			svc.KeyGrants = tc.grant
			ctx := core.WithIdentity(context.Background(), apiKey)
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx, RequestString: `{
				deploy(serviceId: "web", deployId: "dep-1") { canceledBy { email } }
				deploys(serviceId: "web") { canceledBy { email } }
			}`})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL: %v", res.Errors)
			}
			data := res.Data.(map[string]any)
			for surface, d := range map[string]any{"deploy": data["deploy"], "deploys": data["deploys"].([]any)[0]} {
				var got any
				if u, ok := d.(map[string]any)["canceledBy"].(map[string]any); ok {
					got = u["email"]
				}
				if got != tc.want {
					t.Errorf("%s: canceler email = %v, want %v", surface, got, tc.want)
				}
			}
			if tc.want == nil {
				if body, _ := json.Marshal(res.Data); strings.Contains(string(body), "alice@example.com") {
					t.Errorf("a refused key read the email: %s", body)
				}
			}
		})
	}
}

// cancelDeploy answers its own cancel: the person who asked names
// themselves, and a scoped key's cancel names nobody, its flag set.
func TestCancelDeployMutationAnswersItsCanceler(t *testing.T) {
	deploysOnly := scopedKey(core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead}, core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelWrite})
	for name, tc := range map[string]struct {
		caller   core.Identity
		wantUser any
		wantKey  bool
	}{
		"a person":                  {alice, "alice@example.com", false},
		"a key with deploys access": {apiKey, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			ds := newFakeStore()
			open, _ := ds.CreateDeploy(context.Background(), "srv-1", store.TriggerManual, "web:v1", 1, store.CommitInfo{}, "kratos-alice")
			svc, _ := newService(ds, sampleApp("web", "srv-1"))
			dir := directory()
			svc.Emails, svc.UserIDs, svc.KeyGrants = dir, dir, deploysOnly
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: core.WithIdentity(context.Background(), tc.caller),
				RequestString: `mutation { cancelDeploy(serviceId: "web", deployId: "` + open.ID + `") { status ` + cancelSelection + ` } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL: %v", res.Errors)
			}
			coretest.AssertNoIdentityLeak(t, "GraphQL cancelDeploy", res.Data, deployLeaks...)
			d := res.Data.(map[string]any)["cancelDeploy"].(map[string]any)
			var user any
			if u, ok := d["canceledBy"].(map[string]any); ok {
				user = u["email"]
			}
			if d["status"] != store.DeployCanceled || user != tc.wantUser || d["canceledWithApiKey"] != tc.wantKey {
				t.Errorf("cancelDeploy = %v, want canceled by %v (key %v)", d, tc.wantUser, tc.wantKey)
			}
		})
	}
}

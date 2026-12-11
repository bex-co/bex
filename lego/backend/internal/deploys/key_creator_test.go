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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m805: a deploy or a cancel an API key asks for records the member who
// minted the key (core.ActingSubject), so the deploy page names her as
// Render's names the user an API key belongs to.

// keyCreatorsOfAlice: apiKey's client was minted by Alice; key-old before
// the created-by stamp existed.
var keyCreatorsOfAlice = coretest.KeyCreators{"key-client": "kratos-alice", "key-old": ""}

// failingKeyCreators is a key registry that cannot answer.
type failingKeyCreators struct{}

func (failingKeyCreators) APIKeyCreator(context.Context, string) (string, bool, error) {
	return "", false, errors.New("hydra down")
}

// newestDeploy is the row the last verb opened (the fake store is newest-first).
func newestDeploy(t *testing.T, svc *Service) store.Deploy {
	t.Helper()
	rows := svc.Store.(*fakeStore).byApp["srv-1"]
	if len(rows) == 0 {
		t.Fatal("no deploy rows")
	}
	return rows[0]
}

// mcpSessionAs is newMCPSession with every call made as ctx's caller.
func mcpSessionAs(t *testing.T, svc *Service, ctx context.Context) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// Each surface's deploy verb, asked with an attributed API key, records the
// key's creator, and GraphQL's triggerDetails.user names her to the key.
func TestAPIKeyDeploysRecordTheKeysCreatorOnEverySurface(t *testing.T) {
	svc, _, d1 := rollbackFixture(t, true)
	svc.KeyCreators = keyCreatorsOfAlice
	svc.KeyGrants = keyGrant(core.AllKeyGrant())
	dir := directory()
	svc.Emails, svc.UserIDs = dir, dir
	ctx := core.WithIdentity(context.Background(), apiKey)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	cs := mcpSessionAs(t, svc, ctx)

	verbs := []struct {
		name    string
		trigger string
		named   bool
		run     func(t *testing.T)
	}{
		{"REST trigger", store.TriggerAPI, true, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/deploys", strings.NewReader(`{}`)).WithContext(ctx))
			if rec.Code != http.StatusCreated && rec.Code != http.StatusAccepted {
				t.Fatalf("POST deploys = %d %s", rec.Code, rec.Body)
			}
		}},
		{"GraphQL trigger", store.TriggerManual, true, func(t *testing.T) {
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx,
				RequestString: `mutation { triggerDeploy(serviceId: "web") { id } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("triggerDeploy: %v", res.Errors)
			}
		}},
		{"GraphQL rollback", store.TriggerRollback, true, func(t *testing.T) {
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx,
				RequestString: `mutation { rollbackService(serviceId: "web", deployId: "` + d1.ID + `") { id } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("rollbackService: %v", res.Errors)
			}
		}},
		{"MCP rollback", store.TriggerRollback, true, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "rollback_deploy",
				Arguments: map[string]any{"serviceId": "web", "deployId": d1.ID}})
			if err != nil || res.IsError {
				t.Fatalf("rollback_deploy: %v %+v", err, res)
			}
		}},
		// A restart's row records who asked, though Render names nobody for
		// it (the fake store records it under another trigger, so only the
		// subject is read here).
		{"restart", "", false, func(t *testing.T) {
			if _, err := svc.Restart(ctx, "web"); err != nil {
				t.Fatalf("Restart: %v", err)
			}
		}},
	}
	for _, v := range verbs {
		t.Run(v.name, func(t *testing.T) {
			v.run(t)
			d := newestDeploy(t, svc)
			if d.TriggeredBy != "kratos-alice" {
				t.Fatalf("opened %q triggered by %q, want kratos-alice", d.Trigger, d.TriggeredBy)
			}
			if v.trigger != "" {
				if d.Trigger != v.trigger {
					t.Fatalf("opened %q, want %q", d.Trigger, v.trigger)
				}
				user, _ := triggerUserOf(t, svc, ctx, d.ID).(map[string]any)
				if got := user["email"]; (got == "alice@example.com") != v.named {
					t.Errorf("triggerDetails.user = %v, want Alice named: %v", user, v.named)
				}
			}
			if _, err := svc.Store.(*fakeStore).CloseDeploy(context.Background(), d.ID, store.DeployLive, d.Image); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A key nothing attributes records its own client, which names nobody: one
// minted before the created-by stamp, and any key while the registry cannot
// answer, whose deploy still opens.
func TestAPIKeyDeployWithNoCreatorNamesNobody(t *testing.T) {
	for name, tc := range map[string]struct {
		keys   core.KeyCreatorResolver
		caller core.Identity
		want   string
	}{
		"a key with no recorded creator": {keyCreatorsOfAlice, core.Identity{Subject: "key-old", ClientID: "key-old", Method: core.MethodOAuth2}, "key-old"},
		"a failed creator lookup":        {failingKeyCreators{}, apiKey, "key-client"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, _ := rollbackFixture(t, true)
			svc.KeyCreators = tc.keys
			dir := directory()
			svc.Emails, svc.UserIDs = dir, dir
			ctx := core.WithIdentity(context.Background(), tc.caller)
			if _, err := svc.Trigger(ctx, "web", TriggerParams{}); err != nil {
				t.Fatalf("Trigger: %v", err)
			}
			d := newestDeploy(t, svc)
			if d.TriggeredBy != tc.want {
				t.Errorf("triggered by %q, want %q", d.TriggeredBy, tc.want)
			}
			if got := triggerUserOf(t, svc, context.Background(), d.ID); got != nil {
				t.Errorf("triggerDetails.user = %v, want null", got)
			}
		})
	}
}

// A scoped key without View workspace members reads the deploy its creator
// opened, but not her: w1/m756's rule holds for the creator too.
func TestAPIKeyDeploysCreatorNeedsViewWorkspaceMembers(t *testing.T) {
	svc, _, _ := rollbackFixture(t, true)
	svc.KeyCreators = keyCreatorsOfAlice
	svc.KeyGrants = scopedKey(
		core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead},
		core.KeyGrantEntry{Permission: "deploys_run", Level: core.KeyLevelRun},
	)
	dir := directory()
	svc.Emails, svc.UserIDs = dir, dir
	ctx := core.WithIdentity(context.Background(), apiKey)
	if _, err := svc.Trigger(ctx, "web", TriggerParams{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	d := newestDeploy(t, svc)
	if d.TriggeredBy != "kratos-alice" {
		t.Fatalf("triggered by %q, want kratos-alice", d.TriggeredBy)
	}
	if got := triggerUserOf(t, svc, ctx, d.ID); got != nil {
		t.Errorf("a key without View workspace members read user = %v, want null", got)
	}
}

// A build source's fan-out opens each linked service's deploy as the key's
// creator too.
func TestAPIKeyBuildFanOutRecordsTheKeysCreator(t *testing.T) {
	svc, ds, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
	svc.KeyCreators = keyCreatorsOfAlice
	ctx := core.WithIdentity(context.Background(), apiKey)
	res, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: store.BuildDeployScopeAutoDeployOnly}})
	if err != nil {
		t.Fatalf("TriggerBuild: %v", err)
	}
	if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != autoID {
		t.Fatalf("deploys = %+v, want the auto-deploy service's", res.Deploys)
	}
	rows := ds.byApp[autoID]
	if len(rows) != 1 || rows[0].TriggeredBy != "kratos-alice" {
		t.Fatalf("linked deploy rows = %+v, want one triggered by kratos-alice", rows)
	}
}

// A rollback and a restart that wait behind the deploy in flight record the
// key's creator on their deferred row, which keeps it when it runs.
func TestAPIKeyDeferredDeploysRecordTheKeysCreator(t *testing.T) {
	for name, verb := range map[string]func(svc *Service, ctx context.Context, target string) (DeployView, error){
		"rollback": func(svc *Service, ctx context.Context, target string) (DeployView, error) {
			return svc.Rollback(ctx, "web", target)
		},
		"restart": func(svc *Service, ctx context.Context, _ string) (DeployView, error) { return svc.Restart(ctx, "web") },
	} {
		t.Run(name, func(t *testing.T) {
			ds, svc, target := imageServiceRollingOut(t)
			svc.KeyCreators = keyCreatorsOfAlice
			d, err := verb(svc, core.WithIdentity(context.Background(), apiKey), target)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if d.Status != store.DeployQueued || rowOf(t, ds, d.ID).TriggeredBy != "kratos-alice" {
				t.Fatalf("%s = %+v by %q, want a deferred deploy by kratos-alice", name, d, rowOf(t, ds, d.ID).TriggeredBy)
			}
			settle(t, ds, svc, "dep-flight")
			if ran := rowOf(t, ds, d.ID); ran.Status == store.DeployQueued || ran.TriggeredBy != "kratos-alice" {
				t.Errorf("once run: %q by %q, want it running by kratos-alice", ran.Status, ran.TriggeredBy)
			}
		})
	}
}

// A cancel an attributed key asks for records its creator beside the key
// flag, on each closing path, and GraphQL names her with canceledWithApiKey.
func TestAPIKeyCancelRecordsTheKeysCreator(t *testing.T) {
	for name, row := range map[string]store.Deploy{
		"a release":                   {Status: store.DeployBuildInProgress, Generation: 1},
		"a deferred deploy":           {Status: store.DeployQueued, Deferred: true},
		"a deploy awaiting its build": {Status: store.DeployCreated, AwaitingBuild: true, BuildID: "bld-0000000000000000000a"},
	} {
		t.Run(name, func(t *testing.T) {
			ds := newDeferringStore()
			row.ID, row.AppID, row.Trigger = "dep-1", "srv-1", store.TriggerNewCommit
			ds.byApp["srv-1"] = []store.Deploy{row}
			svc, _ := newService(ds, sampleApp("web", "srv-1"))
			svc.KeyCreators = keyCreatorsOfAlice
			svc.KeyGrants = keyGrant(core.AllKeyGrant())
			dir := directory()
			svc.Emails, svc.UserIDs = dir, dir
			ctx := core.WithIdentity(context.Background(), apiKey)
			if _, err := svc.Cancel(ctx, "web", "dep-1"); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			want := store.DeployCanceler{Subject: "kratos-alice", APIKey: true}
			if stored, _ := ds.GetDeploy(context.Background(), "srv-1", "dep-1"); stored.CanceledBy != want {
				t.Fatalf("canceled by %+v, want %+v", stored.CanceledBy, want)
			}
			user, withKey := canceledByOf(t, svc, ctx, "dep-1")
			if got, _ := user.(map[string]any); got["email"] != "alice@example.com" || withKey != true {
				t.Errorf("canceledBy = %v (key %v), want Alice with a key", user, withKey)
			}
		})
	}
}

// triggerDetailsOf answers a deploy's triggerDetails type and userAgent.
func triggerDetailsOf(t *testing.T, svc *Service, ctx context.Context, deployID string) (any, any) {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: ctx, RequestString: `{
		deploy(serviceId: "web", deployId: "` + deployID + `") { triggerDetails { type userAgent } }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	details := res.Data.(map[string]any)["deploy"].(map[string]any)["triggerDetails"].(map[string]any)
	return details["type"], details["userAgent"]
}

// Every stored trigger answers Render's triggerDetails.type; a deploy, a
// manual trigger and a rollback opened with an OAuth token answer "api" and
// the client that sent it, which no other type carries.
func TestTriggerDetailsTypeAndUserAgentAreRenders(t *testing.T) {
	const agent = "render-cli/2.1.0"
	cases := []struct {
		row       store.Deploy
		wantType  string
		wantAgent any
	}{
		{store.Deploy{Trigger: store.TriggerAPI, TriggeredWithAPIKey: true, TriggerUserAgent: agent}, "api", agent},
		{store.Deploy{Trigger: store.TriggerAPI, TriggeredWithAPIKey: true}, "api", nil},
		// A deploy REST opened before w1/m805 recorded no origin.
		{store.Deploy{Trigger: store.TriggerAPI}, "api", nil},
		{store.Deploy{Trigger: store.TriggerManual, TriggeredWithAPIKey: true, TriggerUserAgent: agent}, "api", agent},
		{store.Deploy{Trigger: store.TriggerRollback, RollbackOf: "dep-x", TriggeredWithAPIKey: true, TriggerUserAgent: agent}, "api", agent},
		{store.Deploy{Trigger: store.TriggerManual}, "manual", nil},
		{store.Deploy{Trigger: store.TriggerRollback, RollbackOf: "dep-x"}, "rollback", nil},
		{store.Deploy{Trigger: store.TriggerCreate}, "first_build", nil},
		{store.Deploy{Trigger: store.TriggerDeployHook}, "deploy_key", nil},
		{store.Deploy{Trigger: store.TriggerNewCommit}, "new_commit", nil},
		// An API key's environment change is still Render's env_updated, and
		// carries no client.
		{store.Deploy{Trigger: store.TriggerConfigChange, TriggeredWithAPIKey: true, TriggerUserAgent: agent}, "env_updated", nil},
		{store.Deploy{Trigger: store.TriggerSettingsChange}, "updated_property", nil},
		{store.Deploy{Trigger: store.TriggerServiceResumed}, "resumed", nil},
		{store.Deploy{Trigger: store.TriggerDeployedByRender}, "system", nil},
		{store.Deploy{Trigger: store.TriggerBlueprintSync}, "iac", nil},
		{store.Deploy{Trigger: store.TriggerRestart, TriggeredWithAPIKey: true, TriggerUserAgent: agent}, "other", nil},
	}
	rows := make([]store.Deploy, len(cases))
	for i, tc := range cases {
		rows[i] = tc.row
		rows[i].ID = "dep-" + string(rune('a'+i))
	}
	svc, _ := triggerUserFixture(t, rows...)
	for i, tc := range cases {
		gotType, gotAgent := triggerDetailsOf(t, svc, context.Background(), rows[i].ID)
		if gotType != tc.wantType || gotAgent != tc.wantAgent {
			t.Errorf("%s (key %v, agent %q): type %v agent %v, want %v %v", tc.row.Trigger, tc.row.TriggeredWithAPIKey, tc.row.TriggerUserAgent, gotType, gotAgent, tc.wantType, tc.wantAgent)
		}
	}
}

// A scoped key with only View deploys reads the type and the client, which
// name no person, though not who triggered the deploy.
func TestTriggerDetailsClientNeedsOnlyViewDeploys(t *testing.T) {
	svc, _ := triggerUserFixture(t, store.Deploy{ID: "dep-1", Trigger: store.TriggerAPI, TriggeredBy: "kratos-alice", TriggeredWithAPIKey: true, TriggerUserAgent: "curl/8.7.1"})
	svc.KeyGrants = scopedKey(core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead})
	ctx := core.WithIdentity(context.Background(), apiKey)
	if gotType, gotAgent := triggerDetailsOf(t, svc, ctx, "dep-1"); gotType != "api" || gotAgent != "curl/8.7.1" {
		t.Errorf("type %v agent %v, want api curl/8.7.1", gotType, gotAgent)
	}
	if user := triggerUserOf(t, svc, ctx, "dep-1"); user != nil {
		t.Errorf("user = %v, want null without View workspace members", user)
	}
}

// A deploy or a cancel an API key made before w1/m805 stored the key's own
// client, not its creator. The deploy page names the creator from it at read
// time, as the events feed names her for the same deploy (w37/011), in one
// more read of each lookup for the page. A key with no recorded creator, a
// revoked key and a key whose creator's account is gone still name nobody,
// and a scoped key without View workspace members reads nobody.
func TestPreKeyCreatorStampDeploysNameTheKeysCreator(t *testing.T) {
	keys := coretest.KeyCreators{"key-client": "kratos-alice", "key-old": "", "key-orphan": "kratos-gone"}
	byKey := func(id, subject string) store.Deploy {
		return store.Deploy{ID: id, Trigger: store.TriggerAPI, TriggeredBy: subject,
			CanceledBy: store.DeployCanceler{Subject: subject, APIKey: true}}
	}
	rows := []store.Deploy{
		byKey("dep-key", "key-client"),
		{ID: "dep-key-manual", Trigger: store.TriggerManual, TriggeredBy: "key-client"},
		{ID: "dep-key-push", Trigger: store.TriggerNewCommit, TriggeredBy: "key-client"},
		byKey("dep-old", "key-old"),
		byKey("dep-revoked", "key-revoked"),
		byKey("dep-orphan", "key-orphan"),
	}
	aliceRef := map[string]any{"id": "usr-00000000000000000001", "email": "alice@example.com"}
	want := map[string][2]map[string]any{ // deploy → {triggerDetails.user, canceledBy}
		"dep-key":        {aliceRef, aliceRef},
		"dep-key-manual": {aliceRef, nil},
	}
	for name, tc := range map[string]struct {
		grant keyGrant
		named bool
	}{
		"members visible":  {keyGrant(core.AllKeyGrant()), true},
		"deploys readable": {scopedKey(core.KeyGrantEntry{Permission: "deploys", Level: core.KeyLevelRead}), false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, dir := cancelUserFixture(t, slices.Clone(rows)...)
			svc.KeyCreators, svc.KeyGrants = keys, tc.grant
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: core.WithIdentity(context.Background(), apiKey),
				RequestString: `{ deploys(serviceId: "web") { id triggerDetails { user { id email } } canceledBy { id email } } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL: %v", res.Errors)
			}
			for _, row := range res.Data.(map[string]any)["deploys"].([]any) {
				d := row.(map[string]any)
				id := d["id"].(string)
				wantPeople := want[id]
				if !tc.named {
					wantPeople = [2]map[string]any{}
				}
				for i, got := range []any{d["triggerDetails"].(map[string]any)["user"], d["canceledBy"]} {
					if wantRef := wantPeople[i]; wantRef == nil {
						if got != nil {
							t.Errorf("%s person %d = %v, want null", id, i, got)
						}
					} else if ref, _ := got.(map[string]any); ref["id"] != wantRef["id"] || ref["email"] != wantRef["email"] {
						t.Errorf("%s person %d = %v, want %v", id, i, got, wantRef)
					}
				}
			}
			if tc.named && (dir.emailReads != 2 || dir.idReads != 2) {
				t.Errorf("reads = %d emails, %d ids, want two each: the page's subjects, then its keys' creators", dir.emailReads, dir.idReads)
			}
		})
	}
}

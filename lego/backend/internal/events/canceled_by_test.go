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

package events

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m762: a deploy_ended reason names who canceled the deploy, as Render's
// dashboard reads it (ServerDeployEndedEvents), on GraphQL only: Render's
// public reason has no canceler, so REST and MCP stay as they were.

func cancelFeedFixture() (*Service, *directory) {
	ended := func(id, cancelReason string, by store.DeployCanceler) store.ServiceEventRow {
		return store.ServiceEventRow{Key: id + ":ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: id, Status: store.DeployCanceled, CancelReason: cancelReason, CanceledBy: by}
	}
	st := &fakeStore{rows: []store.ServiceEventRow{
		ended("dep-alice", "", store.DeployCanceler{Subject: "kratos-alice"}),
		ended("dep-token", "", store.DeployCanceler{Subject: "kratos-alice", APIKey: true}),
		ended("dep-key", "", store.DeployCanceler{Subject: "key-client", APIKey: true}),
		ended("dep-gone", "", store.DeployCanceler{Subject: "kratos-gone"}),
		ended("dep-superseded", "Superseded by dep-new", store.DeployCanceler{}),
		{Key: "dep-live:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-live", Status: store.DeployLive},
	}}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	dir := testDirectory()
	// An account since deleted keeps its id, and no email.
	dir.ownIDs["kratos-gone"] = "own-00000000000000000003"
	svc.Identities, svc.UserIDs = dir, dir
	return svc, dir
}

// gqlReasons answers each deploy_ended's GraphQL reason by its deploy.
func gqlReasons(t *testing.T, svc *Service, ctx context.Context) map[string]map[string]any {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ serviceEvents(serviceId: "web") {
		details { deployId reason { newDeploy { id } canceledBy { id email avatarDownload { url } } canceledWithApiKey } }
	} }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	out := map[string]map[string]any{}
	for _, ev := range res.Data.(map[string]any)["serviceEvents"].([]any) {
		d := ev.(map[string]any)["details"].(map[string]any)
		out[d["deployId"].(string)] = d["reason"].(map[string]any)
	}
	return out
}

func TestDeployEndedReasonNamesWhoCanceledOnGraphQL(t *testing.T) {
	svc, dir := cancelFeedFixture()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-alice", Method: "session", Human: true})
	got := gqlReasons(t, svc, ctx)

	alice, _ := got["dep-alice"]["canceledBy"].(map[string]any)
	if alice["id"] != "usr-00000000000000000001" || alice["email"] != "alice@example.com" || got["dep-alice"]["canceledWithApiKey"] != false {
		t.Errorf("a person's cancel = %v, want Alice without a key", got["dep-alice"])
	}
	// A key's client is never served as a user; the flag still says a key asked.
	if got["dep-key"]["canceledBy"] != nil || got["dep-key"]["canceledWithApiKey"] != true {
		t.Errorf("a key's cancel = %v, want no person, with a key", got["dep-key"])
	}
	// A person's personal token names them, with the key flag: the dashboard's
	// "via API" entry, which a machine key's cancel never earns.
	token, _ := got["dep-token"]["canceledBy"].(map[string]any)
	if token["id"] != "usr-00000000000000000001" || token["email"] != "alice@example.com" || got["dep-token"]["canceledWithApiKey"] != true {
		t.Errorf("a personal token's cancel = %v, want Alice with a key", got["dep-token"])
	}
	if got["dep-gone"]["canceledBy"] != nil {
		t.Errorf("a deleted account's cancel = %v, want no person", got["dep-gone"])
	}
	superseded := got["dep-superseded"]
	if nd, _ := superseded["newDeploy"].(map[string]any); nd["id"] != "dep-new" || superseded["canceledBy"] != nil || superseded["canceledWithApiKey"] != false {
		t.Errorf("a supersede = %v, want newDeploy and no canceler", superseded)
	}
	if got["dep-live"]["canceledBy"] != nil || got["dep-live"]["canceledWithApiKey"] != false {
		t.Errorf("a live deploy = %v, want no canceler", got["dep-live"])
	}
	// The cancelers ride the feed's one read of each lookup.
	if dir.emailReads != 1 || dir.idReads != 1 {
		t.Errorf("reads = %d emails, %d ids, want one each", dir.emailReads, dir.idReads)
	}
}

// A scoped key without View workspace members reads no canceler, so never
// the email; with it, and with All, it reads the person. A grant that cannot
// be read fails closed.
func TestDeployEndedCancelerNeedsViewWorkspaceMembersOnAScopedKey(t *testing.T) {
	monitoring := core.KeyGrantEntry{Permission: "monitoring", Level: core.KeyLevelRead}
	workspaces := core.KeyGrantEntry{Permission: "workspaces", Level: core.KeyLevelRead}
	for name, tc := range map[string]struct {
		grant core.KeyGrantResolver
		want  any
	}{
		"monitoring only":           {scopedKey(monitoring), nil},
		"monitoring and workspaces": {scopedKey(monitoring, workspaces), "alice@example.com"},
		"all":                       {keyGrant(core.AllKeyGrant()), "alice@example.com"},
		"unreadable grant":          {failingGrants{}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := cancelFeedFixture()
			svc.KeyGrants = tc.grant
			got := gqlReasons(t, svc, core.WithIdentity(context.Background(), feedAPIKey))
			var email any
			if u, ok := got["dep-alice"]["canceledBy"].(map[string]any); ok {
				email = u["email"]
			}
			if email != tc.want {
				t.Errorf("canceler email = %v, want %v", email, tc.want)
			}
		})
	}
}

// REST and MCP answer Render's public reason, which names no canceler: a
// person's cancel reads {} there, as it did before.
func TestDeployEndedCancelerStaysOffRESTAndMCP(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-alice", Method: "session", Human: true})

	svc, _ := cancelFeedFixture()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/events", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST status %d: %s", rec.Code, rec.Body)
	}
	assertNoCanceler(t, "REST", rec.Body.String())

	svc, _ = cancelFeedFixture()
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_events", Arguments: map[string]any{"serviceId": "web"}})
	if err != nil || result.IsError {
		t.Fatalf("MCP call: %v %+v", err, result)
	}
	assertNoCanceler(t, "MCP", result.Content[0].(*mcp.TextContent).Text)
}

func assertNoCanceler(t *testing.T, surface, body string) {
	t.Helper()
	for _, leak := range []string{"canceledBy", "canceledWithApiKey", "alice@example.com", "kratos-alice", "key-client"} {
		if strings.Contains(body, leak) {
			t.Errorf("%s answer carries %q: %s", surface, leak, body)
		}
	}
	if !strings.Contains(body, `"reason":{}`) {
		t.Errorf("%s answer has no empty reason for a person's cancel: %s", surface, body)
	}
}

// w3-routine/300: a canceled cron run's user is who canceled it, or who
// triggered it when the platform stopped it. GraphQL's reason tells the two
// apart; REST and MCP keep Render's details, which name no canceler.
func TestCronJobRunEndedNamesItsCancelerOnGraphQL(t *testing.T) {
	ended := func(runID, status, caller, canceler string) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "fact:cron:srv-1:" + runID + ":ended", At: now, Source: store.EventSourceFact,
			FactType: TypeCronJobRunEnded, FactStatus: status, FactRunID: runID,
			Caller: caller, CanceledBy: store.DeployCanceler{Subject: canceler}}
	}
	svc := newService(&fakeStore{rows: []store.ServiceEventRow{
		ended("crr-canceled", store.EventStatusCanceled, "kratos-alice", "kratos-alice"),
		ended("crr-stopped", store.EventStatusCanceled, "kratos-alice", ""),
		ended("crr-ran", store.EventStatusSucceeded, "kratos-alice", ""),
	}}, sampleApp("web", "srv-1", "tea-a"))
	dir := testDirectory()
	svc.Identities, svc.UserIDs = dir, dir
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-alice", Method: "session", Human: true})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ serviceEvents(serviceId: "web") {
		details { cronJobRunId user { email } reason { canceledBy { email } canceledWithApiKey } }
	} }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	alice := map[string]any{"email": "alice@example.com"}
	want := map[string]any{
		"crr-canceled": map[string]any{"canceledBy": alice, "canceledWithApiKey": false},
		"crr-stopped":  nil,
		"crr-ran":      nil,
	}
	got := res.Data.(map[string]any)["serviceEvents"].([]any)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %d", got, len(want))
	}
	for _, ev := range got {
		d := ev.(map[string]any)["details"].(map[string]any)
		runID := d["cronJobRunId"].(string)
		if !reflect.DeepEqual(d["reason"], want[runID]) || !reflect.DeepEqual(d["user"], alice) {
			t.Errorf("%s = %v, want user %v and reason %v", runID, d, alice, want[runID])
		}
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/events", nil).WithContext(ctx))
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "crr-canceled") ||
		strings.Contains(body, `"reason"`) || strings.Contains(body, "canceledBy") {
		t.Errorf("REST = %d %s, want the runs with no reason and no canceler", rec.Code, body)
	}
}

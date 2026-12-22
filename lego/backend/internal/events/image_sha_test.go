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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w37/m1121: GraphQL ServiceEventDetails.imageSha is the digest a deploy's
// image resolved to when it went live, which Render's dashboard titles a
// tag-only image deploy with. It rides with the image, as Deploy.imageSha
// does: null while unknown and for a Git-backed deploy. REST and MCP answer
// Render's public deploy event members, which carry no digest.

var imageSHAFixtureDigest = "sha256:9f86d081884c7d659a2feaa0c55ad015" + strings.Repeat("0", 32)

func imageSHAFixtureRows() []store.ServiceEventRow {
	const tag = "docker.io/library/nginx:latest"
	deploy := func(key, phase, image, sha string) store.ServiceEventRow {
		id, _, _ := strings.Cut(key, ":")
		r := store.ServiceEventRow{Key: key, At: now, Source: store.EventSourceDeploy, Phase: phase, DeployID: id, Image: image, ImageSHA: sha}
		if phase == store.EventPhaseEnded {
			r.Status = store.DeployLive
		} else {
			r.Trigger = store.TriggerAPI
		}
		return r
	}
	git := deploy("dep-git:ended", store.EventPhaseEnded, "zot.bex-registry.svc:5000/ws/web:gen-3", imageSHAFixtureDigest)
	git.CommitID, git.DeployRepo = "0123456789abcdef0123456789abcdef01234567", "https://github.com/acme/web"
	return []store.ServiceEventRow{
		deploy("dep-tag:started", store.EventPhaseStarted, tag, imageSHAFixtureDigest),
		deploy("dep-tag:ended", store.EventPhaseEnded, tag, imageSHAFixtureDigest),
		deploy("dep-unknown:ended", store.EventPhaseEnded, tag, ""),
		git,
	}
}

// wantImageSHA is each fixture row's GraphQL imageSha.
var wantImageSHA = map[string]any{
	"dep-tag:started":   imageSHAFixtureDigest,
	"dep-tag:ended":     imageSHAFixtureDigest,
	"dep-unknown:ended": nil,
	"dep-git:ended":     nil,
}

func imageSHASchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func imageSHACtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-alice", Method: "session", Human: true})
}

func TestServiceEventsGraphQLCarryTheDeployImageDigest(t *testing.T) {
	rows := imageSHAFixtureRows()
	svc := newService(&fakeStore{rows: rows}, sampleApp("web", "srv-1", "tea-a"))
	res := graphql.Do(graphql.Params{Schema: imageSHASchema(t, svc), Context: imageSHACtx(),
		RequestString: `{ serviceEvents(serviceId: "web") { id details { image imageSha } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	byID := map[string]string{}
	for _, r := range rows {
		byID[ids.Derive(ids.Event, r.Key)] = r.Key
	}
	got := res.Data.(map[string]any)["serviceEvents"].([]any)
	if len(got) != len(rows) {
		t.Fatalf("serviceEvents = %d events, want %d", len(got), len(rows))
	}
	for _, ev := range got {
		key := byID[ev.(map[string]any)["id"].(string)]
		details := ev.(map[string]any)["details"].(map[string]any)
		if details["imageSha"] != wantImageSHA[key] {
			t.Errorf("%s imageSha = %v, want %v", key, details["imageSha"], wantImageSHA[key])
		}
	}
}

func TestServiceEventGraphQLByIDCarriesTheDeployImageDigest(t *testing.T) {
	for _, row := range imageSHAFixtureRows() {
		t.Run(row.Key, func(t *testing.T) {
			svc := newService(&fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-1"}}, sampleApp("web", "srv-1", "tea-a"))
			res := graphql.Do(graphql.Params{Schema: imageSHASchema(t, svc), Context: imageSHACtx(),
				RequestString: fmt.Sprintf(`{ serviceEvent(id: %q) { details { imageSha } } }`, ids.Derive(ids.Event, row.Key))})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL: %v", res.Errors)
			}
			details := res.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any)
			if details["imageSha"] != wantImageSHA[row.Key] {
				t.Errorf("imageSha = %v, want %v", details["imageSha"], wantImageSHA[row.Key])
			}
		})
	}
}

// REST and MCP keep Render's deploy event members: no digest on the feed or
// by id.
func TestDeployImageDigestStaysOffRESTAndMCP(t *testing.T) {
	ctx := imageSHACtx()
	rows := imageSHAFixtureRows()
	assertNoDigest := func(t *testing.T, surface, body string) {
		t.Helper()
		if !strings.Contains(body, "nginx:latest") {
			t.Fatalf("%s answer has no tag-only deploy event: %s", surface, body)
		}
		for _, leak := range []string{"imageSha", "imageSHA", imageSHAFixtureDigest} {
			if strings.Contains(body, leak) {
				t.Errorf("%s answer carries %q: %s", surface, leak, body)
			}
		}
	}

	mux := http.NewServeMux()
	newService(&fakeStore{rows: rows, lookup: store.ServiceEventLookup{Event: rows[1], ServiceID: "srv-1"}}, sampleApp("web", "srv-1", "tea-a")).RegisterREST(mux)
	for _, path := range []string{"/v1/services/web/events", "/v1/events/" + ids.Derive(ids.Event, rows[1].Key)} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST %s: status %d: %s", path, rec.Code, rec.Body)
		}
		assertNoDigest(t, "REST "+path, rec.Body.String())
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	newService(&fakeStore{rows: rows, lookup: store.ServiceEventLookup{Event: rows[1], ServiceID: "srv-1"}}, sampleApp("web", "srv-1", "tea-a")).RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	for _, call := range []*mcp.CallToolParams{
		{Name: "list_service_events", Arguments: map[string]any{"serviceId": "web"}},
		{Name: "get_service_event", Arguments: map[string]any{"id": ids.Derive(ids.Event, rows[1].Key)}},
	} {
		result, err := session.CallTool(ctx, call)
		if err != nil || result.IsError {
			t.Fatalf("MCP %s: %v %+v", call.Name, err, result)
		}
		payload, _ := json.Marshal(result.StructuredContent)
		assertNoDigest(t, "MCP "+call.Name, string(payload))
	}
}

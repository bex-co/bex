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

package logs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// Render's answers to `GET /v1/logs/values?label=level` and `label=method`,
// read live with the reference account's Render CLI login on 2026-12-22 and
// 2026-12-23 (w6/344): the same lists, in this order, on a web service, a
// static site, a cron job and a database whose lines carry fewer, beside any
// filter and under `limit=2`. Written out here, not read from the code.
var (
	renderLevels  = []string{"debug", "info", "notice", "warning", "error", "critical", "alert", "emergency"}
	renderMethods = []string{"GET", "HEAD", "POST", "PUT", "DELETE", "CONNECT", "OPTIONS", "TRACE", "PATCH"}
	renderLists   = map[string][]string{LabelLevel: renderLevels, LabelMethod: renderMethods}
)

// listedValuesOnEverySurface reads label's values for resources with filters
// on REST's GET /v1/logs/values, GraphQL's logLabelValues (one resource at a
// time, as it takes one) and MCP's list_log_label_values, by surface.
func listedValuesOnEverySurface(t *testing.T, svc *Service, cs *mcp.ClientSession, label string, resources []string, filters url.Values) map[string][]string {
	t.Helper()
	const start = "2026-07-05T00:00:00Z"
	out := map[string][]string{}
	name := fmt.Sprintf("%s %v %s", label, resources, filters.Encode())

	params := url.Values{"resource": resources, "label": {label}, "startTime": {start}}
	for k, v := range filters {
		params[k] = v
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+params.Encode())
	var rest []string
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
		t.Fatalf("REST %s => %d %s", name, rec.Code, rec.Body)
	}
	out["REST"] = rest

	args := map[string]any{"resource": resources, "label": label, "startTime": start}
	for k, v := range filters {
		if k != "limit" {
			args[k] = v
		}
	}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
	}
	var viaMCP []string
	rendertest.DecodeMCPText(t, res, &viaMCP)
	out["MCP"] = viaMCP

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, resource := range resources {
		gqlArgs := fmt.Sprintf("resource:%q, label:%q, startTime:%q", resource, label, start)
		for k, v := range filters {
			switch k {
			case "limit":
				gqlArgs += ", limit:" + v[0]
			case "text", "type":
				gqlArgs += fmt.Sprintf(", %s:%q", k, v[0])
			default:
				gqlArgs += fmt.Sprintf(", %s:[%q]", k, v[0])
			}
		}
		var gql []string
		for _, v := range runQuery(t, schema, "{ logLabelValues("+gqlArgs+") }")["logLabelValues"].([]any) {
			gql = append(gql, v.(string))
		}
		out["GraphQL "+resource] = gql
	}
	return out
}

// level and method answer Render's lists, in Render's order, on REST,
// GraphQL and MCP, for a web service, a cron job, a static site, a Postgres
// and a Key Value, whatever their lines carry (the fixture's web lines carry
// two levels and two methods, its datastores' one level and none) and
// whatever filters sit beside them; neither REST's nor GraphQL's limit
// shortens them, and a read of several resources answers the one list.
func TestLevelAndMethodValuesAreRendersListsOnEverySurface(t *testing.T) {
	svc, _ := newMixedResourceService()
	cs := connectTestMCP(t, svc)
	resources := [][]string{{"web"}, {"nightly"}, {"site"}, {postgresID}, {keyValueID}, {"web", postgresID, keyValueID}}
	filters := []url.Values{
		nil,
		{"type": {LogTypeRequest}},
		{"type": {LogTypeApp}},
		{"method": {"GET"}},
		{"level": {"error"}},
		{"statusCode": {"599"}},
		{"text": {"no line carries this"}},
		{"limit": {"3"}},
	}
	for label, want := range renderLists {
		for _, rs := range resources {
			fs := filters
			if !slices.ContainsFunc(rs, func(r string) bool { return !core.IsDatastoreResource(r) }) {
				// A service still refuses an unknown type (w6/346).
				fs = append(slices.Clone(filters), url.Values{"type": {"bogus"}})
			}
			for _, f := range fs {
				for surface, got := range listedValuesOnEverySurface(t, svc, cs, label, rs, f) {
					if !slices.Equal(got, want) {
						t.Errorf("%s %s %v %s = %v, want Render's %v", surface, label, rs, f.Encode(), got, want)
					}
				}
			}
		}
	}

	// The other labels are still the lines' values, which REST's limit does
	// not shorten either (w6/352): the fixture's web service has two status
	// codes.
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource=web&label=statusCode&startTime=2026-07-05T00:00:00Z&limit=1")
	if rec.Code != http.StatusOK || rec.Body.String() != "[\"200\",\"404\"]\n" {
		t.Errorf("statusCode limit=1 => %d %s, want [\"200\",\"404\"]", rec.Code, rec.Body)
	}
}

// The lists need no store: a read with none answers them where any other
// label answers 503.
func TestLevelAndMethodValuesNeedNoStore(t *testing.T) {
	svc, _ := newMixedResourceService()
	svc.LabelValues = nil
	cs := connectTestMCP(t, svc)
	for label, want := range renderLists {
		for _, rs := range [][]string{{"web"}, {postgresID}, {keyValueID}} {
			for surface, got := range listedValuesOnEverySurface(t, svc, cs, label, rs, nil) {
				if !slices.Equal(got, want) {
					t.Errorf("%s %s %v without the store = %v, want Render's %v", surface, label, rs, got, want)
				}
			}
		}
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource=web&label=statusCode&startTime=2026-07-05T00:00:00Z")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("statusCode without the store => %d %s, want 503", rec.Code, rec.Body)
	}
}

// The lists are an answer about a resource the caller may read: a caller
// who may not read its logs, or a resource that does not exist, reads the
// refusal, and a filter is still judged before the list is answered.
func TestLevelAndMethodValuesFollowAuthorizationAndValidation(t *testing.T) {
	svc, _ := newMixedResourceService()
	for _, label := range []string{LabelLevel, LabelMethod} {
		rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource=srv-nope0000000000000000&label="+label)
		if rec.Code != http.StatusNotFound {
			t.Errorf("unknown resource %s => %d %s, want 404", label, rec.Code, rec.Body)
		}
		rec = serveREST(svc, http.MethodGet, "/v1/logs/values?resource=web&label="+label+"&direction=sideways")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("bad direction %s => %d %s, want 400", label, rec.Code, rec.Body)
		}
	}
	svc.Base.Authz = denyLogChecker{}
	for _, label := range []string{LabelLevel, LabelMethod} {
		for _, resource := range []string{"web", postgresID, keyValueID} {
			rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+resource+"&label="+label)
			if rec.Code != http.StatusForbidden {
				t.Errorf("denied %s %s => %d %s, want 403", resource, label, rec.Code, rec.Body)
			}
		}
	}
}

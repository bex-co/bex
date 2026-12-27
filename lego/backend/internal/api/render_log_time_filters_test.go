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

package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// unparsedTime is Render's schema decoder's refusal of a time that does not
// parse, for a value made of an id's characters.
func unparsedTime(field, value string) string {
	return `could not parse filter parameters: schema: error converting value for "` + field + `". Details: parsing time "` + value +
		`" as "2006-01-02T15:04:05Z07:00": cannot parse "` + value + `" as "2006"`
}

// TestRenderLogReadsRefuseATimeAsRendersDo is Render's live read of its three
// log reads' startTime and endTime (2026-12-27, w6/m1173) through the composed
// server: a time that does not parse is refused in its schema decoder's words,
// the last comma piece or repeat the value, a second error counted, before
// every other parameter is judged. GraphQL answers the same sentence.
func TestRenderLogReadsRefuseATimeAsRendersDo(t *testing.T) {
	env := newCensusEnv(t)
	read := filterReads{env}
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	for path, fixed := range map[string]string{
		"logs": "ownerId=tea-a&resource=srv-aaaaaaaaaaaaaaaaaaaa", "logs/values": "ownerId=tea-a&resource=srv-aaaaaaaaaaaaaaaaaaaa&label=level", "logs/subscribe": "ownerId=tea-a&resource=srv-aaaaaaaaaaaaaaaaaaaa",
	} {
		t.Run(path, func(t *testing.T) {
			env.t = t
			taken := env.restRaw(path, fixed+"&startTime="+at)
			if taken.status == http.StatusBadRequest {
				t.Fatalf("GET /v1/%s = %d %s, want a time that parses taken", path, taken.status, taken.body)
			}
			for _, field := range []string{"startTime", "endTime"} {
				bad := field + "=yesterday"
				for query, message := range map[string]string{
					bad: unparsedTime(field, "yesterday"), field + "=": unparsedTime(field, ""), field: unparsedTime(field, ""),
					field + "=" + at + ",yesterday":               unparsedTime(field, "yesterday"),
					field + "=" + at + "&" + field + "=yesterday": unparsedTime(field, "yesterday"),
					field + "=%3Cx%3E":                            `could not parse filter parameters: schema: error converting value for "` + field + `"`,
				} {
					read.refuses(path, fixed+"&"+query, http.StatusBadRequest, message)
				}
				for _, query := range []string{field + "=yesterday," + at, bad + "&" + field + "=" + at} {
					if got := env.restRaw(path, fixed+"&"+query); got.status != taken.status {
						t.Errorf("GET /v1/%s?%s = %d %s, want the last time read, %d", path, query, got.status, got.body, taken.status)
					}
				}
				// Alone, it answers before the owner, the resource and the label
				// are missed.
				read.refuses(path, bad, http.StatusBadRequest, unparsedTime(field, "yesterday"))
				for _, other := range []string{"ownerId=", "ownerId=tea-b", "ownerId=tea-nowhere", "limit=x", "limit=0", "limit=5000", "direction=x", "region=mars"} {
					read.refuses(path, bad+"&"+other, http.StatusBadRequest, unparsedTime(field, "yesterday"))
				}
				if path == "logs/values" {
					for _, label := range []string{"", "nope"} {
						read.refuses(path, "ownerId=tea-a&resource=srv-aaaaaaaaaaaaaaaaaaaa&"+bad+"&label="+label, http.StatusBadRequest, unparsedTime(field, "yesterday"))
					}
				}
				if got := env.restRaw(path, fixed+"&"+bad+"&foo=1"); got.status != http.StatusBadRequest || !strings.HasSuffix(got.message, " (and 1 other error)") {
					t.Errorf("GET /v1/%s beside an undeclared parameter = %d %s, want both counted", path, got.status, got.body)
				}
			}
			if got := env.restRaw(path, fixed+"&startTime=yesterday&endTime=bad"); got.status != http.StatusBadRequest ||
				(got.message != unparsedTime("startTime", "yesterday")+" (and 1 other error)" && got.message != unparsedTime("endTime", "bad")+" (and 1 other error)") {
				t.Errorf("GET /v1/%s with two times that do not parse = %d %s, want one named and the other counted", path, got.status, got.body)
			}
		})
	}
	env.t = t
	for field, args := range map[string]map[string]any{"logs": {"resource": "web"}, "logLabelValues": {"resource": "web", "label": "level"}} {
		args["startTime"] = "yesterday"
		if got := env.graphql(field, args); !got.refused || got.message != unparsedTime("startTime", "yesterday") {
			t.Errorf("%s(startTime: yesterday) = %s, want REST's sentence", field, got)
		}
	}
}

// TestRenderSandboxListsHideAWorkspaceTheCallerCannotSee is Render's live read
// of its sandbox lists' ownerId (2026-12-27, w6/m1173) through the composed
// server: a workspace the caller is not in and one that exists nowhere answer
// 404 `not found` alike, after a limit, a cursor and a status that do not
// parse, and before the rows. A group's snapshot list answers the group's own
// 404, as the reads of one group do. A write keeps its 403, and so does a
// caller whose token lacks the scope.
func TestRenderSandboxListsHideAWorkspaceTheCallerCannotSee(t *testing.T) {
	env := newCensusEnv(t)
	env.t = t
	read := filterReads{env}
	group, foreignGroup := env.fixture["sbg-1"], env.foreign["sbg"]
	for _, path := range []string{"sandboxes", "sandbox-groups"} {
		for _, owner := range []string{"tea-b", "tea-nowhere", ids.New(ids.Workspace)} {
			read.refuses(path, "ownerId="+owner, http.StatusNotFound, "not found")
			for _, first := range []string{"limit=x", "cursor=x"} {
				if got := env.restRaw(path, "ownerId="+owner+"&"+first); got.status != http.StatusBadRequest {
					t.Errorf("GET /v1/%s?ownerId=%s&%s = %d %s, want 400 first", path, owner, first, got.status, got.body)
				}
			}
		}
		if got := env.restRaw(path, "ownerId=tea-a"); got.status != http.StatusOK || got.body == "[]\n" {
			t.Errorf("GET /v1/%s?ownerId=tea-a = %d %s, want the workspace's rows", path, got.status, got.body)
		}
		read.refuses(path, "", http.StatusBadRequest, "ownerId is required")
	}
	if got := env.restRaw("sandboxes", "ownerId=tea-b&status=nope"); got.status != http.StatusBadRequest {
		t.Errorf("GET /v1/sandboxes with an unknown status = %d %s, want 400 before the workspace", got.status, got.body)
	}
	snapshots := func(id string) string { return "sandbox-groups/" + id + "/snapshots" }
	for _, owner := range []string{"tea-b", "tea-nowhere"} {
		read.refuses(snapshots(group), "ownerId="+owner, http.StatusNotFound, "sandbox group not found")
	}
	read.refuses(snapshots(foreignGroup), "ownerId=tea-a", http.StatusNotFound, "sandbox group not found")
	read.refuses(snapshots(ids.New(ids.SandboxGroup)), "ownerId=tea-a", http.StatusNotFound, "sandbox group not found")

	for _, owner := range []string{"tea-b", "tea-nowhere"} {
		for field, args := range map[string]map[string]any{"sandboxes": {}, "sandboxGroups": {}} {
			args["ownerId"] = owner
			if got := env.graphql(field, args); !got.refused || got.message != "not found" {
				t.Errorf("%s(ownerId: %s) = %s, want not found", field, owner, got)
			}
		}
		rec := do(t, env.h, http.MethodPost, "/v1/sandbox-groups", testToken, `{"ownerId":"`+owner+`","name":"new"}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST /v1/sandbox-groups in %s = %d %s, want 403", owner, rec.Code, rec.Body)
		}
	}
	env.ctx = core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeCloudAgents})
	for _, field := range []string{"sandboxes", "sandboxGroups"} {
		if got := env.graphql(field, map[string]any{"ownerId": "tea-b"}); !got.refused || !strings.Contains(got.message, core.InsufficientScopeMessage) {
			t.Errorf("%s for a token without the scope = %s, want the scope's refusal", field, got)
		}
	}
}

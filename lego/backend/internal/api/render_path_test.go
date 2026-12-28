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
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// w6/457: an id sent escaped in a Render operation's path names nothing, as on
// Render, whose router reads such a path as sent (read live 2026-12-28 on the
// reference account, read-only). Each read below finds its row by the id, and
// answers the id with any of its own characters escaped what it answers any
// other id of nothing.
func TestAnIDEscapedInARenderPathNamesNothing(t *testing.T) {
	env := newCensusEnv(t)
	for _, read := range []struct{ path, id string }{ // %s is where the id goes
		{"services/%s", "srv-aaaaaaaaaaaaaaaaaaaa"},
		{"services/%s/deploys", "srv-aaaaaaaaaaaaaaaaaaaa"},
		{"services/%s/env-vars", "web"},
		{"services/web/env-vars/%s", "ALPHA"},
		{"projects/%s", env.fixture["prj-1"]},
		{"postgres/%s", env.fixture["pg-1"]},
		{"key-value/%s", env.fixture["kv-1"]},
		{"registrycredentials/%s", env.fixture["rgc-hub"]},
		{"webhooks/%s", env.fixture["whk-1"]},
		{"blueprints/%s", env.fixture["blp-1"]},
		{"blueprints/%s/syncs", env.fixture["blp-1"]},
		{"build-sources/%s", env.fixture["bds-1"]},
		{"build-sources/%s/builds", env.fixture["bds-1"]},
		{"owners/%s", "tea-a"},
	} {
		if got := env.restRaw(fmt.Sprintf(read.path, read.id), ""); got.status != http.StatusOK {
			t.Errorf("GET /v1/"+read.path+" = %d %s, want 200", read.id, got.status, got.body)
			continue
		}
		escape := func(at int) string {
			return fmt.Sprintf("%s%%%02x%s", read.id[:at], read.id[at], read.id[at+1:])
		}
		// An id of nothing holding a character no answer repeats (ADR006).
		want := env.restRaw(fmt.Sprintf(read.path, "a%25b"), "")
		if want.status != http.StatusNotFound {
			t.Errorf("GET /v1/"+read.path+" = %d %s, want 404", "a%25b", want.status, want.body)
		}
		sent := []string{escape(0), escape(len(read.id) - 1), strings.ReplaceAll(escape(0), "%", "%25")}
		if hyphen := strings.Index(read.id, "-"); hyphen > 0 {
			sent = append(sent, escape(hyphen), strings.ToUpper(escape(hyphen)[:hyphen+3])+read.id[hyphen+1:])
		}
		for _, id := range sent {
			if got := env.restRaw(fmt.Sprintf(read.path, id), ""); got.status != want.status || got.body != want.body {
				t.Errorf("GET /v1/"+read.path+" = %d %s, want what an id of nothing answers: %d %s", id, got.status, got.body, want.status, want.body)
			}
		}
	}

	// A write finds nothing by it either.
	project := env.fixture["prj-1"]
	rec := do(t, env.h, http.MethodDelete, "/v1/projects/p%72"+project[2:], testToken, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("DELETE a project by an escaped id = %d %s, want 404", rec.Code, rec.Body)
	}
	if got := env.restRaw("projects/"+project, ""); got.status != http.StatusOK {
		t.Errorf("GET /v1/projects/%s after it = %d %s, want 200", project, got.status, got.body)
	}
}

// w6/457: only a one-segment parameter holding an escape of an id's own
// character is read as sent. A name a client has to escape, a literal and an
// object's key are not.
func TestParametersAsSent(t *testing.T) {
	for _, tc := range []struct{ pattern, sent, want string }{
		{"GET /v1/services/{id}", "/v1/services/s%72v-a", "/v1/services/s%2572v-a"},
		{"GET /v1/services/{id}", "/v1/services/srv%2Da%20b", "/v1/services/srv%252Da%2520b"},
		{"GET /v1/services/{id}", "/v1/services/%5f%5A%7a%4f%30", "/v1/services/%255f%255A%257a%254f%2530"},
		{"GET /v1/services/{id}/deploys/{deployId}", "/v1/services/srv-a/deploys/d%65p-a", "/v1/services/srv-a/deploys/d%2565p-a"},
		{"GET /v1/services/{id}/custom-domains/{name}", "/v1/services/s%72v-a/custom-domains/%2A.example.com", "/v1/services/s%2572v-a/custom-domains/%2A.example.com"},
		{"GET /v1/services/{id}/secret-files/{name}", "/v1/services/srv-a/secret-files/a%20%2B%2F%2E%7E%25%C3%A9", "/v1/services/srv-a/secret-files/a%20%2B%2F%2E%7E%25%C3%A9"},
		{"GET /v1/services/{id}", "/v1/s%65rvices/srv-a", "/v1/s%65rvices/srv-a"},
		{"GET /v1/objects/{ownerId}/{region}/{key...}", "/v1/objects/t%65a-a/oregon/%61/%62", "/v1/objects/t%2565a-a/oregon/%61/%62"},
	} {
		if got := parametersAsSent(tc.pattern, tc.sent); got != tc.want {
			t.Errorf("parametersAsSent(%q, %q) = %q, want %q", tc.pattern, tc.sent, got, tc.want)
		}
	}
}

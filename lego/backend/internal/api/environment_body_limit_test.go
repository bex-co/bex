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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// w4/m363: a service's or group's secret files hold Render's 1 MB of contents,
// and a 1 MiB file of `"` characters JSON-escapes to 2 MiB — past the default
// 2 MiB body cap. The routes that write secret files take the environment cap,
// so such a Render-valid write reaches its handler; every other route keeps
// the global cap.
func TestSecretFileWritesTakeTheEnvironmentBodyCap(t *testing.T) {
	const global = 2 << 20 // BEX_MAX_BODY_BYTES' default
	quoted, err := json.Marshal(map[string]string{"content": strings.Repeat(`"`, 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	if len(quoted) <= global {
		t.Fatalf("the escaped body is %d bytes; the case needs one past the global cap", len(quoted))
	}
	// The worst whole batch: both maps full, every byte escaped to two.
	worst := 2*(1<<20+512<<10) + 64<<10
	if worst > secrets.MaxEnvironmentBodyBytes {
		t.Fatalf("MaxEnvironmentBodyBytes = %d, under a doubled full environment (%d)", secrets.MaxEnvironmentBodyBytes, worst)
	}

	var reached int
	handler := restBodyLimit(global)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		reached = len(body)
		w.WriteHeader(http.StatusOK)
	}))
	serve := func(method, path string, body []byte) int {
		reached = 0
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(string(body))))
		return rec.Code
	}

	for _, route := range []struct{ method, path string }{
		{http.MethodPut, "/v1/services/srv-a/secret-files/cert.pem"},
		{http.MethodPut, "/v1/services/srv-a/secret-files"},
		{http.MethodPut, "/v1/build-sources/bds-a/secret-files/cert.pem"},
		{http.MethodPatch, "/v1/services/srv-a/environment"},
		{http.MethodPut, "/v1/env-groups/evg-a/secret-files/cert.pem"},
		{http.MethodPatch, "/v1/env-groups/evg-a/environment"},
		{http.MethodPatch, "/v1/env-groups/evg-a/contents"},
		// The creates that seed secret files (w4/657).
		{http.MethodPost, "/v1/services"},
		{http.MethodPost, "/v1/env-groups"},
		{http.MethodPost, "/v1/build-sources"},
	} {
		if code := serve(route.method, route.path, quoted); code != http.StatusOK || reached != len(quoted) {
			t.Errorf("%s %s with a 1 MiB file of quotes = %d (read %d), want it to reach the handler", route.method, route.path, code, reached)
		}
		if code := serve(route.method, route.path, make([]byte, secrets.MaxEnvironmentBodyBytes+1)); code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s past the environment cap = %d, want 413", route.method, route.path, code)
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/v1/services/srv-a/deploys"},
		{http.MethodPost, "/v1/projects"},
		{http.MethodPut, "/v1/services/srv-a/env-vars"},
		{http.MethodPatch, "/v1/services/srv-a"},
		{http.MethodPatch, "/v1/agent-environment"},
	} {
		if code := serve(route.method, route.path, quoted); code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s past the global cap = %d, want 413", route.method, route.path, code)
		}
	}

	if got := environmentBodyLimit(0); got != 0 {
		t.Errorf("a disabled global cap = %d, want it to stay disabled", got)
	}
	if got := environmentBodyLimit(8 << 20); got != 8<<20 {
		t.Errorf("a global cap above the environment's = %d, want the global", got)
	}
}

// w36/005: the dashboard saves secret files through POST /graphql, so a group
// whose files total Render's 1 MB, 2 MiB once JSON escapes every quote, saves
// there as it does on REST and MCP. A body past the environment cap answers
// 413 whole, never 400 after a truncated read, and a disabled global cap
// still leaves GraphQL a bound.
func TestGraphQLTakesTheEnvironmentBodyCap(t *testing.T) {
	half := strings.Repeat(`"`, 1<<19)
	writers := []struct {
		name, query string
		variables   func(id string) map[string]any
		files       map[string]string
	}{
		{
			name:  "patchEnvGroupEnvironment",
			query: `mutation($id: String!, $f: [EnvGroupSecretFilePatchInput!]) { patchEnvGroupEnvironment(id:$id, saveMode:"save_only", secretFiles:$f) { revision } }`,
			variables: func(id string) map[string]any {
				return map[string]any{"id": id, "f": []any{
					map[string]any{"name": "a.pem", "content": half},
					map[string]any{"name": "b.pem", "content": half},
				}}
			},
			files: map[string]string{"a.pem": half, "b.pem": half},
		},
		{
			name:  "setEnvGroupSecretFile",
			query: `mutation($id: String!, $content: String) { setEnvGroupSecretFile(id:$id, name:"cert.pem", content:$content) }`,
			variables: func(id string) map[string]any {
				return map[string]any{"id": id, "content": half + half}
			},
			files: map[string]string{"cert.pem": half + half},
		},
	}
	for _, global := range []int64{2 << 20, 0} {
		t.Run(fmt.Sprintf("global=%d", global), func(t *testing.T) {
			base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
				Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }}
			srv := NewServer(base, Deps{Secrets: newMemSecretStore(), EnvGroupsStore: envgroupstest.New()})
			srv.HydraAdminURL = fakeHydraURL(t)
			srv.MaxBodyBytes = global
			h := buildHandler(t, srv)

			for i, w := range writers {
				rec := do(t, h, http.MethodPost, "/v1/env-groups", testToken, fmt.Sprintf(`{"name":"full-%d","ownerId":"tea-cli"}`, i))
				var group struct{ ID string }
				if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &group) != nil {
					t.Fatalf("create group = %d %s", rec.Code, rec.Body)
				}
				body, err := json.Marshal(map[string]any{"query": w.query, "variables": w.variables(group.ID)})
				if err != nil {
					t.Fatal(err)
				}
				if len(body) <= 2<<20 {
					t.Fatalf("%s body is %d bytes; the case needs one past the global cap", w.name, len(body))
				}
				rec = do(t, h, http.MethodPost, "/graphql", testToken, string(body))
				if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"errors"`) {
					t.Fatalf("%s with 1 MiB of quotes = %d %.300s", w.name, rec.Code, rec.Body)
				}
				for name, want := range w.files {
					rec := do(t, h, http.MethodGet, "/v1/env-groups/"+group.ID+"/secret-files/"+name, testToken, "")
					var file struct{ Content string }
					if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &file) != nil || file.Content != want {
						t.Fatalf("%s stored %s = %d (%d bytes), want the %d bytes written", w.name, name, rec.Code, len(file.Content), len(want))
					}
				}
			}

			// A valid query padded past the cap: only the cap can refuse it.
			query := `{"query":"{ __typename }"}`
			padded := query + strings.Repeat(" ", secrets.MaxEnvironmentBodyBytes+1-len(query))
			if rec := do(t, h, http.MethodPost, "/graphql", testToken, padded); rec.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("a body past the environment cap = %d %.300s, want 413", rec.Code, rec.Body)
			}
			if rec := do(t, h, http.MethodPost, "/graphql", testToken, padded[:secrets.MaxEnvironmentBodyBytes]); rec.Code != http.StatusOK {
				t.Errorf("a body at the environment cap = %d %.300s, want 200", rec.Code, rec.Body)
			}
		})
	}
}

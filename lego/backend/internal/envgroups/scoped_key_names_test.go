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

package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w36/m921: Render's envGroup omits envVars and secretFiles "if the caller
// doesn't have the permission to read the environment group's secret values".
// A scoped key without env_group_values: read learns no variable key,
// secret-file name or revision from any env-group answer: REST's write
// answers, MCP's group tools and GraphQL's group fields, as REST's read
// already gave it. Granting the values restores them; a grant that cannot be
// read withholds them.

// groupNames are what the viewOnlyGroup fixture's answers may not carry to a
// caller not shown them: its variable's key, its file's name and a revision.
var groupNames = []string{"API_KEY", "cert.pem", envGroupRevisionPrefix}

// namedAnswer is one surface's answer to a group read or write.
type namedAnswer struct {
	surface string
	body    string
	// fields is the group object as JSON, for REST and MCP, whose groups
	// leave the withheld fields out rather than empty them.
	fields map[string]any
}

// groupAnswers runs each call as key against svc's REST, MCP and GraphQL and
// returns their answers, failing the test on any refusal.
type groupAnswers struct {
	t      *testing.T
	svc    *Service
	key    context.Context
	cs     *mcp.ClientSession
	schema *graphql.Schema
	out    []namedAnswer
}

func newGroupAnswers(t *testing.T, svc *Service, key context.Context) *groupAnswers {
	return &groupAnswers{t: t, svc: svc, key: key, cs: mcpSessionAs(t, svc, key), schema: envGroupSchema(t, svc)}
}

func (a *groupAnswers) rest(method, path, body string) {
	a.t.Helper()
	rec := serveRESTContext(a.key, a.svc, method, path, body)
	if rec.Code >= 300 {
		a.t.Fatalf("REST %s %s = %d %s", method, path, rec.Code, rec.Body)
	}
	var fields map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		a.t.Fatalf("REST %s %s: %v", method, path, err)
	}
	a.out = append(a.out, namedAnswer{surface: "REST " + method + " " + path, body: rec.Body.String(), fields: fields})
}

func (a *groupAnswers) tool(name string, args map[string]any) {
	a.t.Helper()
	res, err := a.cs.CallTool(a.key, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || res.IsError {
		a.t.Fatalf("MCP %s: %v %+v", name, err, res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		a.t.Fatalf("MCP %s: %v", name, err)
	}
	if list, ok := fields["envGroups"].([]any); ok {
		for i, g := range list {
			group, _ := g.(map[string]any)
			a.out = append(a.out, namedAnswer{surface: fmt.Sprintf("MCP %s #%d", name, i), body: string(raw), fields: group})
		}
		return
	}
	a.out = append(a.out, namedAnswer{surface: "MCP " + name, body: string(raw), fields: fields})
}

func (a *groupAnswers) graphql(doc string) {
	a.t.Helper()
	res := graphql.Do(graphql.Params{Schema: *a.schema, Context: a.key, RequestString: doc})
	if len(res.Errors) > 0 {
		a.t.Fatalf("GraphQL %s: %v", doc, res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	a.out = append(a.out, namedAnswer{surface: "GraphQL " + doc, body: string(raw)})
}

// withholds fails each answer that carries a group name or a revision, or,
// for REST and MCP, the envVars, secretFiles or revision field at all.
func (a *groupAnswers) withholds() {
	a.t.Helper()
	for _, ans := range a.out {
		for _, name := range groupNames {
			if strings.Contains(ans.body, name) {
				a.t.Errorf("%s carries %q: %s", ans.surface, name, ans.body)
			}
		}
		for _, field := range []string{"envVars", "secretFiles", "revision"} {
			if _, present := ans.fields[field]; present {
				a.t.Errorf("%s carries the %s field: %s", ans.surface, field, ans.body)
			}
		}
	}
}

// shows fails each answer that lacks a group name or its revision.
func (a *groupAnswers) shows() {
	a.t.Helper()
	for _, ans := range a.out {
		for _, name := range groupNames {
			if !strings.Contains(ans.body, name) {
				a.t.Errorf("%s lacks %q: %s", ans.surface, name, ans.body)
			}
		}
	}
}

const groupFields = `{ id name revision envVars { key } secretFiles { name } }`

func TestAScopedKeyLearnsGroupNamesOnlyWithTheValuesGrant(t *testing.T) {
	keyCtx := func(svc *Service, entries ...string) context.Context {
		svc.KeyGrants = coretest.KeyGrants{"key-1": core.KeyGrantFromEntries(entries)}
		return core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	}
	reads := func(a *groupAnswers, id string) {
		a.t.Helper()
		a.rest(http.MethodGet, "/v1/env-groups/"+id, "")
		a.tool("get_env_group", map[string]any{"id": id})
		a.tool("list_env_groups", map[string]any{})
		a.graphql(`{ envGroup(id: "` + id + `") ` + groupFields + ` }`)
		a.graphql(`{ envGroups ` + groupFields + ` }`)
	}
	// Writes that change no variable: the answer is the whole group.
	metadataWrites := func(a *groupAnswers, id string) {
		a.t.Helper()
		a.rest(http.MethodPatch, "/v1/env-groups/"+id, `{"name":"shared"}`)
		a.rest(http.MethodPatch, "/v1/env-groups/"+id+"/environment", `{"environmentId":""}`)
		a.tool("rename_env_group", map[string]any{"id": id, "name": "shared"})
		a.tool("move_env_group", map[string]any{"id": id})
		a.graphql(`mutation { renameEnvGroup(id: "` + id + `", name: "shared") ` + groupFields + ` }`)
		a.graphql(`mutation { moveEnvGroup(id: "` + id + `", environmentId: "") ` + groupFields + ` }`)
	}

	t.Run("env_groups read", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read"))
		reads(a, id)
		a.withholds()
	})

	t.Run("env_groups read_write", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read_write"))
		reads(a, id)
		metadataWrites(a, id)
		a.rest(http.MethodPost, "/v1/env-groups", `{"name":"made-rest"}`)
		a.tool("create_env_group", map[string]any{"name": "made-mcp"})
		a.graphql(`mutation { createEnvGroup(name: "made-gql") ` + groupFields + ` }`)
		a.withholds()
	})

	// A key that may set values but not read them names the variables it
	// writes, and learns none of the group's from the answer.
	t.Run("env_group_values write", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read_write", "env_group_values:write"))
		a.rest(http.MethodPut, "/v1/env-groups/"+id+"/env-vars/OTHER", `{"value":"v"}`)
		a.rest(http.MethodPut, "/v1/env-groups/"+id+"/secret-files/other.txt", `{"content":"c"}`)
		const files = `[{"name":"cert.pem","content":"c"}]`
		const vars = `[{"key":"API_KEY","value":"v"}]`
		a.rest(http.MethodPost, "/v1/env-groups", `{"name":"made-rest","envVars":`+vars+`,"secretFiles":`+files+`}`)
		a.tool("create_env_group", map[string]any{
			"name": "made-mcp", "envVars": []map[string]any{{"key": "API_KEY", "value": "v"}},
			"secretFiles": []map[string]any{{"name": "cert.pem", "content": "c"}},
		})
		a.graphql(`mutation { createEnvGroup(name: "made-gql", envVars: [{key: "API_KEY", value: "v"}], secretFiles: [{name: "cert.pem", content: "c"}]) ` + groupFields + ` }`)
		a.withholds()
	})

	t.Run("env_group_values read restores them", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read_write", "env_group_values:read_write"))
		reads(a, id)
		metadataWrites(a, id)
		a.rest(http.MethodPost, "/v1/env-groups/"+id+"/clone", `{"name":"clone-rest"}`)
		a.tool("clone_env_group", map[string]any{"id": id, "name": "clone-mcp"})
		a.graphql(`mutation { cloneEnvGroup(id: "` + id + `", name: "clone-gql") ` + groupFields + ` }`)
		a.shows()
	})

	// A session and an All key are shown them too: the dashboard's editors
	// read the names they always did.
	t.Run("session", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, testCtx())
		reads(a, id)
		metadataWrites(a, id)
		a.shows()
	})

	// A grant that cannot be read withholds them from the answers that do
	// not fail on it.
	t.Run("grant unreadable", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		key := keyCtx(svc)
		svc.KeyGrants = failingKeyGrants{err: errors.New("grant store down")}
		a := newGroupAnswers(t, svc, key)
		a.tool("get_env_group", map[string]any{"id": id})
		a.tool("list_env_groups", map[string]any{})
		a.graphql(`{ envGroup(id: "` + id + `") ` + groupFields + ` }`)
		a.graphql(`{ envGroups ` + groupFields + ` }`)
		a.rest(http.MethodPatch, "/v1/env-groups/"+id, `{"name":"renamed"}`)
		a.withholds()
		if !slices.ContainsFunc(a.out, func(ans namedAnswer) bool { return strings.Contains(ans.body, "renamed") }) {
			t.Errorf("the rename's answer does not name the group it renamed: %+v", a.out)
		}
	})
}

// w36/006: an environment patch answers every name the group holds after
// it, and its revision, only to a caller shown them (namesShown). A key
// granted only to set the group's values patches it on every surface and
// learns only the names it wrote: never the fixture's API_KEY or cert.pem,
// nor a revision.
func TestAPatchAnswersTheGroupsNamesOnlyToACallerShownThem(t *testing.T) {
	keyCtx := func(svc *Service, entries ...string) context.Context {
		svc.KeyGrants = coretest.KeyGrants{"key-1": core.KeyGrantFromEntries(entries)}
		return core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	}
	patches := func(a *groupAnswers, id string) {
		a.t.Helper()
		a.rest(http.MethodPatch, "/v1/env-groups/"+id+"/contents",
			`{"saveMode":"save_only","envVars":[{"key":"OTHER","value":"v"}],"secretFiles":[{"name":"other.txt","content":"c"}]}`)
		a.tool("patch_env_group_environment", map[string]any{
			"id": id, "saveMode": "save_only",
			"envVars":     []map[string]any{{"key": "OTHER", "value": "v"}},
			"secretFiles": []map[string]any{{"name": "other.txt", "content": "c"}},
		})
		a.graphql(`mutation { patchEnvGroupEnvironment(id: "` + id + `", saveMode: "save_only", envVars: [{key: "OTHER", value: "v"}],
			secretFiles: [{name: "other.txt", content: "c"}]) { envVarKeys secretFileNames revision } }`)
	}
	// namesOnly fails each answer that lacks the patch's own names or carries
	// one of the group's others, or its revision.
	namesOnly := func(a *groupAnswers) {
		a.t.Helper()
		for _, ans := range a.out {
			for _, name := range groupNames {
				if strings.Contains(ans.body, name) {
					a.t.Errorf("%s carries %q: %s", ans.surface, name, ans.body)
				}
			}
			if !strings.Contains(ans.body, `"envVarKeys":["OTHER"]`) || !strings.Contains(ans.body, `"secretFileNames":["other.txt"]`) {
				a.t.Errorf("%s does not name exactly what the patch wrote: %s", ans.surface, ans.body)
			}
		}
	}

	t.Run("env_group_values write", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read_write", "env_group_values:write"))
		patches(a, id)
		namesOnly(a)
	})

	t.Run("grant unreadable", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		key := keyCtx(svc)
		svc.KeyGrants = failingKeyGrants{err: errors.New("grant store down")}
		a := newGroupAnswers(t, svc, key)
		patches(a, id)
		namesOnly(a)
	})

	t.Run("may write but not read the values", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, refuseRelation{relation: core.RelCanViewSensitive})
		a := newGroupAnswers(t, svc, testCtx())
		patches(a, id)
		namesOnly(a)
	})

	t.Run("env_group_values read_write", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, keyCtx(svc, "env_groups:read_write", "env_group_values:read_write"))
		patches(a, id)
		a.shows()
	})

	t.Run("session", func(t *testing.T) {
		svc, id, _ := viewOnlyGroup(t, nil)
		a := newGroupAnswers(t, svc, testCtx())
		patches(a, id)
		a.shows()
	})
}

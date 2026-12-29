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

package agentsessions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeSecretScopes is the agent_secret_scopes table.
type fakeSecretScopes struct {
	rows    map[string]map[string]store.AgentSecretScope // workspace -> name -> row
	listErr error
	upserts int
}

func newFakeSecretScopes() *fakeSecretScopes {
	return &fakeSecretScopes{rows: map[string]map[string]store.AgentSecretScope{}}
}

func (f *fakeSecretScopes) ListAgentSecretScopes(_ context.Context, ws string) ([]store.AgentSecretScope, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []store.AgentSecretScope
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range f.rows[ws] {
			if !yield(k) {
				return
			}
		}
	}) {
		out = append(out, f.rows[ws][name])
	}
	return out, nil
}

func (f *fakeSecretScopes) UpsertAgentSecretScope(_ context.Context, ws string, in store.AgentSecretScope) error {
	if f.rows[ws] == nil {
		f.rows[ws] = map[string]store.AgentSecretScope{}
	}
	f.rows[ws][in.Name] = in
	f.upserts++
	return nil
}

func (f *fakeSecretScopes) DeleteAgentSecretScope(_ context.Context, ws, name string) error {
	delete(f.rows[ws], name)
	return nil
}

func (f *fakeSecretScopes) put(ws, name, scope, repo string) {
	_ = f.UpsertAgentSecretScope(context.Background(), ws, store.AgentSecretScope{Name: name, Scope: scope, Repo: repo})
}

func scopePtr(s string) *string { return &s }

func TestAgentSecretScopesOnEverySurface(t *testing.T) {
	svc, keys := secretService()
	scopes := newFakeSecretScopes()
	svc.SecretScopes = scopes
	// A secret stored before scopes existed has no row: it stays explicit.
	keys.data = map[string]map[string]string{workspaceSecretPath("tea-a", "LEGACY"): {agentSecretValueField: "legacy-value"}}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(caller("admin")))
		return rec
	}

	// A new secret without a scope is workspace-wide (Devin's organization
	// secrets).
	rec := serve(http.MethodPut, "/v1/agent-secrets/ORG_TOKEN?ownerId=tea-a", `{"value":"org-value"}`)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"name":"ORG_TOKEN","scope":"workspace"}`+"\n" {
		t.Fatalf("REST new secret = %d %s", rec.Code, rec.Body.String())
	}
	// A repo scope names its repository; the name is normalized like a
	// session's repo so the two compare equal.
	rec = serve(http.MethodPut, "/v1/agent-secrets/REPO_TOKEN?ownerId=tea-a", `{"value":"repo-value","scope":"repo","repo":"Bex-Co/App.git"}`)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"name":"REPO_TOKEN","scope":"repo","repo":"bex-co/app"}`+"\n" {
		t.Fatalf("REST repo secret = %d %s", rec.Code, rec.Body.String())
	}
	// Rotating the legacy secret without a scope keeps it explicit.
	if out, err := svc.SetAgentSecret(caller("admin"), "tea-a", "LEGACY", AgentSecretInput{Value: new("rotated")}); err != nil || out.Scope != store.AgentSecretScopeExplicit {
		t.Fatalf("rotate legacy = %+v %v", out, err)
	}
	// A scope-only update keeps the value.
	if out, err := svc.SetAgentSecret(caller("admin"), "tea-a", "ORG_TOKEN", AgentSecretInput{Scope: scopePtr("explicit")}); err != nil || out.Scope != "explicit" {
		t.Fatalf("rescope = %+v %v", out, err)
	}
	if keys.data[workspaceSecretPath("tea-a", "ORG_TOKEN")][agentSecretValueField] != "org-value" {
		t.Fatal("a scope-only update changed the value")
	}
	// Asking for the scope a secret already has writes nothing.
	before := scopes.upserts
	if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "ORG_TOKEN", AgentSecretInput{Scope: scopePtr("explicit")}); err != nil || scopes.upserts != before {
		t.Fatalf("a no-op rescope = %v, %d writes", err, scopes.upserts-before)
	}

	// GraphQL and MCP read the same scopes, and set them.
	schema := environmentSchema(t, svc)
	result := graphql.Do(graphql.Params{Schema: schema, Context: caller("admin"),
		RequestString: `mutation { setAgentSecret(ownerId: "tea-a", name: "ORG_TOKEN", scope: "workspace") { name scope repo } }`})
	if len(result.Errors) != 0 {
		t.Fatalf("GraphQL rescope = %v", result.Errors)
	}
	result = graphql.Do(graphql.Params{Schema: schema, Context: caller("dev"),
		RequestString: `{ agentSecrets(ownerId: "tea-a") { secrets { name scope repo } } }`})
	got, _ := json.Marshal(result.Data)
	want := `{"agentSecrets":{"secrets":[{"name":"LEGACY","repo":null,"scope":"explicit"},{"name":"ORG_TOKEN","repo":null,"scope":"workspace"},{"name":"REPO_TOKEN","repo":"bex-co/app","scope":"repo"}]}}`
	if len(result.Errors) != 0 || string(got) != want {
		t.Fatalf("GraphQL list = %s %v", got, result.Errors)
	}
	client := newMCPClient(t, caller("admin"), svc)
	res, err := client.CallTool(caller("admin"), &mcp.CallToolParams{Name: "set_agent_secret",
		Arguments: map[string]any{"ownerId": "tea-a", "name": "LEGACY", "scope": "repo", "repo": "bex-co/app"}})
	if err != nil || res.IsError {
		t.Fatalf("MCP rescope = %+v %v", res, err)
	}
	rec = serve(http.MethodGet, "/v1/agent-secrets?ownerId=tea-a", "")
	if !strings.Contains(rec.Body.String(), `{"name":"LEGACY","scope":"repo","repo":"bex-co/app"}`) {
		t.Fatalf("REST list after MCP rescope = %s", rec.Body.String())
	}
	assertNoSecretValue(t, "REST list", rec.Body.String())
	for _, v := range []string{"org-value", "repo-value", "rotated"} {
		if strings.Contains(rec.Body.String(), v) {
			t.Fatalf("REST list leaked a value: %s", rec.Body.String())
		}
	}

	// Delete removes the scope with the secret.
	if err := svc.DeleteAgentSecret(caller("admin"), "tea-a", "REPO_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if _, ok := scopes.rows["tea-a"]["REPO_TOKEN"]; ok {
		t.Fatal("the scope outlived its secret")
	}
	// A new secret of a deleted name starts from the default, not the old row.
	scopes.put("tea-a", "REPO_TOKEN", "repo", "bex-co/old")
	if out, err := svc.SetAgentSecret(caller("admin"), "tea-a", "REPO_TOKEN", AgentSecretInput{Value: new("again")}); err != nil || out.Scope != "workspace" || out.Repo != "" {
		t.Fatalf("recreated secret = %+v %v", out, err)
	}
}

func TestAgentSecretScopeRefusals(t *testing.T) {
	svc, _ := secretService()
	svc.SecretScopes = newFakeSecretScopes()
	for _, tc := range []struct {
		name string
		in   AgentSecretInput
		code string
	}{
		{"unknown scope", AgentSecretInput{Value: new("v"), Scope: scopePtr("team")}, "AGENT_SECRET_SCOPE_INVALID"},
		{"repo scope without a repo", AgentSecretInput{Value: new("v"), Scope: scopePtr("repo")}, "AGENT_SECRET_SCOPE_INVALID"},
		{"repo scope with a URL", AgentSecretInput{Value: new("v"), Scope: scopePtr("repo"), Repo: new("https://github.com/a/b")}, "AGENT_SECRET_SCOPE_INVALID"},
		{"workspace scope naming a repo", AgentSecretInput{Value: new("v"), Scope: scopePtr("workspace"), Repo: new("a/b")}, "AGENT_SECRET_SCOPE_INVALID"},
		{"a repo without a scope", AgentSecretInput{Value: new("v"), Repo: new("a/b")}, "AGENT_SECRET_SCOPE_INVALID"},
		{"a new secret with neither a value nor a scope", AgentSecretInput{}, "AGENT_SECRET_VALUE_INVALID"},
		{"a rescope of a name with no secret", AgentSecretInput{Scope: scopePtr("workspace")}, "AGENT_SECRET_NOT_FOUND"},
	} {
		if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "NEW_ONE", tc.in); codeOf(err) != tc.code {
			t.Errorf("%s: err = %v, want %s", tc.name, err, tc.code)
		}
	}
	if _, err := svc.SetAgentSecret(caller("dev"), "tea-a", "NEW_ONE", AgentSecretInput{Value: new("v"), Scope: scopePtr("workspace")}); err == nil {
		t.Fatal("a developer scoped a secret")
	}
}

// A scope with no value rescopes an existing secret (ADR098 D9): for a name
// the workspace has no secret for, it answers delete's 404 and writes nothing,
// even where a deleted secret's scope row is left and at the secret limit.
func TestRescopingAMissingSecretIsNotFound(t *testing.T) {
	svc, keys := secretService()
	scopes := newFakeSecretScopes()
	svc.SecretScopes = scopes
	scopes.put("tea-a", "GONE", store.AgentSecretScopeWorkspace, "")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, name := range []string{"QA_NOPE", "GONE"} {
		before := scopes.upserts
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/agent-secrets/"+name+"?ownerId=tea-a", strings.NewReader(`{"scope":"explicit"}`)).WithContext(caller("admin")))
		var body struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Params  map[string]any `json:"params"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusNotFound || body.Code != "AGENT_SECRET_NOT_FOUND" || body.Message != "no workspace agent secret has this name" || body.Params != nil || strings.Contains(rec.Body.String(), name) {
			t.Fatalf("rescope of %s = %d %s", name, rec.Code, rec.Body.String())
		}
		if scopes.upserts != before || len(keys.data) != 0 {
			t.Fatalf("rescope of %s wrote %d scope rows, values %v", name, scopes.upserts-before, keys.data)
		}
	}
	for i := range maxWorkspaceAgentSecrets {
		if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "S"+strings.Repeat("A", i), AgentSecretInput{Value: new("value")}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "QA_NOPE", AgentSecretInput{Scope: scopePtr("workspace")}); codeOf(err) != "AGENT_SECRET_NOT_FOUND" {
		t.Fatalf("rescope of a missing name at the limit = %v", err)
	}
	// Authorization still answers first, so a developer learns no names.
	if _, err := svc.SetAgentSecret(caller("dev"), "tea-a", "QA_NOPE", AgentSecretInput{Scope: scopePtr("workspace")}); err == nil || codeOf(err) == "AGENT_SECRET_NOT_FOUND" {
		t.Fatalf("a developer's rescope of a missing name = %v", err)
	}
}

// storedRepoSecretFixture holds one secret, REPO_SEC, with the value "stored"
// (at the returned path) and scoped to acme/a.
func storedRepoSecretFixture() (*Service, *deleteErrModelKeys, *fakeSecretScopes, *recordingRepoBuilds, string) {
	svc, keys, scopes, builds := secretBuildTriggerFixture()
	path := workspaceSecretPath("tea-a", "REPO_SEC")
	keys.data = map[string]map[string]string{path: {agentSecretValueField: "stored"}}
	scopes.put("tea-a", "REPO_SEC", store.AgentSecretScopeRepo, "acme/a")
	return svc, keys, scopes, builds, path
}

// setSecretOn sends one secret write on surface as who, body's keys as sent,
// and returns the refusal's text, "" when it was saved.
func setSecretOn(t *testing.T, svc *Service, surface, name string, body map[string]any, who string) string {
	t.Helper()
	a := newModelSurfaces(t, svc).a
	switch surface {
	case "REST":
		if status, _, text := restRefusal(a, http.MethodPut, "/v1/agent-secrets/"+name+"?ownerId=tea-a", body, who); status != http.StatusOK {
			return text
		}
		return ""
	case "GraphQL":
		result := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: caller(who), VariableValues: body,
			RequestString: `mutation($value: String, $scope: String, $repo: String) { setAgentSecret(ownerId: "tea-a", name: "` + name + `", value: $value, scope: $scope, repo: $repo) { name } }`})
		if len(result.Errors) == 0 {
			return ""
		}
		text, _ := json.Marshal(result.Errors)
		return string(text)
	default:
		args := withOwner(body)
		args["name"] = name
		_, text := a.mcp("set_agent_secret", args, who)
		return text
	}
}

// w34-routine/605: a caller whose variable is empty sends value "". Read as
// left out, a rotation was answered as saved and sessions kept the old secret.
// A repo sent without a scope is refused however blank it is: it would leave a
// new secret workspace-wide.
func TestASecretValueOrRepoSentEmptyIsRefused(t *testing.T) {
	const (
		badValue = "a secret value must be 1 B to 32 KiB with no NUL byte"
		badRepo  = "only a repo scope names a repository"
	)
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for _, tc := range []struct {
			label, secret string
			body          map[string]any
			code, says    string
		}{
			{"an empty rotation", "REPO_SEC", map[string]any{"value": ""}, "AGENT_SECRET_VALUE_INVALID", badValue},
			{"an empty rotation with a scope", "REPO_SEC", map[string]any{"value": "", "scope": "workspace"}, "AGENT_SECRET_VALUE_INVALID", badValue},
			{"an empty new secret with a scope", "NEW_SEC", map[string]any{"value": "", "scope": "workspace"}, "AGENT_SECRET_VALUE_INVALID", badValue},
			{"an empty repo", "REPO_SEC", map[string]any{"repo": ""}, "AGENT_SECRET_SCOPE_INVALID", badRepo},
			{"a new secret with a blank repo", "NEW_SEC", map[string]any{"value": "new", "repo": "  "}, "AGENT_SECRET_SCOPE_INVALID", badRepo},
			{"a rotation with a repo and no scope", "REPO_SEC", map[string]any{"value": "new", "repo": "acme/b"}, "AGENT_SECRET_SCOPE_INVALID", badRepo},
		} {
			t.Run(surface+"/"+tc.label, func(t *testing.T) {
				svc, keys, scopes, builds, path := storedRepoSecretFixture()
				writes := scopes.upserts

				text := setSecretOn(t, svc, surface, tc.secret, tc.body, "admin")
				if !strings.Contains(text, tc.code) || !strings.Contains(text, tc.says) {
					t.Errorf("answer = %q, want %s: %s", text, tc.code, tc.says)
				}
				if len(keys.data) != 1 || keys.data[path][agentSecretValueField] != "stored" || scopes.upserts != writes {
					t.Errorf("a refused write left values %v and wrote %d scope rows", keys.data, scopes.upserts-writes)
				}
				assertSecretChangedBuilds(t, "a refused write", builds.drain())

				// A caller without access reads the access refusal, as for a
				// value that would be saved.
				denied := setSecretOn(t, svc, surface, tc.secret, map[string]any{"value": "good"}, "dev")
				if got := setSecretOn(t, svc, surface, tc.secret, tc.body, "dev"); denied == "" || got != denied {
					t.Errorf("a developer reads %q, want the access refusal %q", got, denied)
				}
			})
		}
	}
}

// Leaving the value out, or null on REST and GraphQL, still changes the scope
// alone (MCP's input schema refuses a null), and leaving the scope out still
// rotates the value alone.
func TestASecretFieldLeftOutKeepsWhatIsStored(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for _, tc := range []struct {
			label              string
			body               map[string]any
			value, scope, repo string
		}{
			{"scope alone", map[string]any{"scope": "explicit"}, "stored", "explicit", ""},
			{"null value and repo", map[string]any{"value": nil, "scope": "explicit", "repo": nil}, "stored", "explicit", ""},
			{"workspace scope with an empty repo", map[string]any{"scope": "workspace", "repo": ""}, "stored", "workspace", ""},
			{"value alone", map[string]any{"value": "rotated"}, "rotated", "repo", "acme/a"},
		} {
			if surface == "MCP" && tc.label == "null value and repo" {
				continue
			}
			t.Run(surface+"/"+tc.label, func(t *testing.T) {
				svc, keys, scopes, _, path := storedRepoSecretFixture()
				if text := setSecretOn(t, svc, surface, "REPO_SEC", tc.body, "admin"); text != "" {
					t.Fatalf("refused: %s", text)
				}
				want := store.AgentSecretScope{Name: "REPO_SEC", Scope: tc.scope, Repo: tc.repo}
				if got := scopes.rows["tea-a"]["REPO_SEC"]; got != want || keys.data[path][agentSecretValueField] != tc.value {
					t.Errorf("stored %v with scope %+v, want %q with %+v", keys.data[path], got, tc.value, want)
				}
			})
		}
	}
}

// The secrets a session receives by scope stay within the session total: the
// workspace-scoped values plus the largest one repository's repo-scoped ones.
func TestScopedSecretsStayWithinTheSessionTotal(t *testing.T) {
	svc, _ := secretService()
	svc.SecretScopes = newFakeSecretScopes()
	big := strings.Repeat("x", maxSecretValueBytes) // 32 KiB; four fill 128 KiB
	for i, name := range []string{"W1", "W2", "W3"} {
		if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", name, AgentSecretInput{Value: new(big)}); err != nil {
			t.Fatalf("workspace secret %d = %v", i, err)
		}
	}
	// Repo-scoped secrets of different repositories never reach one session
	// together, so each repository has its own room.
	for _, repo := range []string{"a/one", "a/two"} {
		if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "R_"+strings.ReplaceAll(repo, "/", "_"), AgentSecretInput{Value: new(big), Scope: scopePtr("repo"), Repo: new(repo)}); err != nil {
			t.Fatalf("repo secret for %s = %v", repo, err)
		}
	}
	if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "R_MORE", AgentSecretInput{Value: new("y"), Scope: scopePtr("repo"), Repo: new("a/one")}); codeOf(err) != "AGENT_SECRET_LIMIT_EXCEEDED" {
		t.Fatalf("a repository past the total = %v", err)
	}
	if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "W4", AgentSecretInput{Value: new("y")}); codeOf(err) != "AGENT_SECRET_LIMIT_EXCEEDED" {
		t.Fatalf("a workspace secret past the total = %v", err)
	}
	// Explicit secrets never count: only sessions that name them receive them.
	if _, err := svc.SetAgentSecret(caller("admin"), "tea-a", "E1", AgentSecretInput{Value: new(big), Scope: scopePtr("explicit")}); err != nil {
		t.Fatalf("explicit secret = %v", err)
	}
}

func scopedSessionFixture(t *testing.T) (*Service, *fakeStore, *fakeLifecycle, *fakeModelKeys, *fakeSecretScopes) {
	t.Helper()
	svc, st, lc, keys := secretSessionFixture(t)
	scopes := newFakeSecretScopes()
	svc.SecretScopes = scopes
	for name, value := range map[string]string{"ORG_TOKEN": "org-value", "REPO_TOKEN": "repo-value", "OTHER_REPO": "other-value", "ONLY_NAMED": "named-value"} {
		keys.data[workspaceSecretPath("tea-a", name)] = map[string]string{agentSecretValueField: value}
	}
	scopes.put("tea-a", "ORG_TOKEN", store.AgentSecretScopeWorkspace, "")
	scopes.put("tea-a", "REPO_TOKEN", store.AgentSecretScopeRepo, "bex-co/example")
	scopes.put("tea-a", "OTHER_REPO", store.AgentSecretScopeRepo, "bex-co/other")
	scopes.put("tea-a", "ONLY_NAMED", store.AgentSecretScopeExplicit, "")
	// A row with no value behind it (deleted since) is skipped, not fatal.
	scopes.put("tea-a", "GONE", store.AgentSecretScopeWorkspace, "")
	// Another workspace's scopes never apply.
	keys.data[workspaceSecretPath("tea-b", "B_TOKEN")] = map[string]string{agentSecretValueField: "b-value"}
	scopes.put("tea-b", "B_TOKEN", store.AgentSecretScopeWorkspace, "")
	return svc, st, lc, keys, scopes
}

func TestDispatchAppliesScopedSecretsWithoutNames(t *testing.T) {
	svc, st, lc, _, _ := scopedSessionFixture(t)
	view, err := svc.Create(caller("alice"), createInput()) // bex-co/example, no secretNames
	if err != nil {
		t.Fatal(err)
	}
	if lc.driverEnv["ORG_TOKEN"] != "org-value" || lc.driverEnv["REPO_TOKEN"] != "repo-value" {
		t.Fatalf("scoped secrets missing from the dispatch env: %v", slices.Sorted(func(yield func(string) bool) {
			for k := range lc.driverEnv {
				if !yield(k) {
					return
				}
			}
		}))
	}
	for _, name := range []string{"OTHER_REPO", "ONLY_NAMED", "GONE", "B_TOKEN", "STRIPE_KEY"} {
		if _, ok := lc.driverEnv[name]; ok {
			t.Errorf("%s reached a session it is not scoped to", name)
		}
	}
	// Every applied value is on the driver's scrub list.
	if lc.driverEnv[secretNamesEnv] != "ORG_TOKEN,REPO_TOKEN" {
		t.Fatalf("%s = %q", secretNamesEnv, lc.driverEnv[secretNamesEnv])
	}
	want := []store.AppliedSecret{{Name: "ORG_TOKEN", Source: "workspace"}, {Name: "REPO_TOKEN", Source: "repo"}}
	if !slices.Equal(st.rows[view.ID].AppliedSecrets, want) {
		t.Fatalf("recorded applied secrets = %v", st.rows[view.ID].AppliedSecrets)
	}
	got, err := svc.Get(caller("alice"), view.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.AppliedSecrets, []AppliedSecret{{Name: "ORG_TOKEN", Source: "workspace"}, {Name: "REPO_TOKEN", Source: "repo"}}) {
		t.Fatalf("view appliedSecrets = %v", got.AppliedSecrets)
	}
	body, _ := json.Marshal(got)
	for _, v := range []string{"org-value", "repo-value"} {
		if strings.Contains(string(body), v) {
			t.Fatalf("the view leaked a value: %s", body)
		}
	}
	if len(got.SecretNames) != 0 {
		t.Fatalf("scoped secrets were frozen into secretNames: %v", got.SecretNames)
	}
}

// A session that an app approved for bex.cloud_agents alone starts gets the
// workspace's agent secrets as any session does: every workspace-scoped one,
// every one scoped to its repository, and an explicit one it names (user
// decision 2026-12-29; ADR094 D9). Asking for bex.sensitive here would lock
// the agents that sign in with that scope out of every workspace with a
// workspace-scoped secret, so instead the consent page's line for the scope
// says that its agents use them. The token is marked as the MCP seam marks a
// call to the cloud-agents toolset (api.mcpMarkCloudAgentsToolset); unmarked,
// it may not start a session at all.
func TestACloudAgentsTokensSessionGetsTheWorkspaceAgentSecrets(t *testing.T) {
	svc, st, lc, _, _ := scopedSessionFixture(t)
	token := core.Identity{Subject: "alice", Method: core.MethodOAuth2, Human: true, ClientID: "claude", CanonicalScopes: core.ScopeCloudAgents}
	if _, err := svc.Create(core.WithIdentity(context.Background(), token), createInput()); !core.IsInsufficientScope(err) {
		t.Fatalf("an unmarked bex.cloud_agents create = %v, want insufficient_token_scope", err)
	}
	token.CloudAgentsToolset = true
	in := createInput()
	in.SecretNames = []string{"ONLY_NAMED"}
	view, err := svc.Create(core.WithIdentity(context.Background(), token), in)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"ORG_TOKEN": "org-value", "REPO_TOKEN": "repo-value", "ONLY_NAMED": "named-value"} {
		if lc.driverEnv[name] != value {
			t.Errorf("%s is not in the session's env", name)
		}
	}
	want := []store.AppliedSecret{{Name: "ONLY_NAMED", Source: "explicit"}, {Name: "ORG_TOKEN", Source: "workspace"}, {Name: "REPO_TOKEN", Source: "repo"}}
	if !slices.Equal(st.rows[view.ID].AppliedSecrets, want) {
		t.Fatalf("applied = %v, want %v", st.rows[view.ID].AppliedSecrets, want)
	}
}

func TestDispatchSourcesNamedInlineAndScopedSecrets(t *testing.T) {
	svc, st, lc, _, scopes := scopedSessionFixture(t)
	in := createInput()
	in.SecretNames = []string{"ONLY_NAMED", "ORG_TOKEN"}
	in.Secrets = []SecretInput{{Name: "REPO_TOKEN", Value: inlineValue}}
	view, err := svc.Create(caller("alice"), in)
	if err != nil {
		t.Fatal(err)
	}
	// A name the session attached keeps its own source; the inline value
	// wins over the repo-scoped secret of the same name.
	want := []store.AppliedSecret{{Name: "ONLY_NAMED", Source: "explicit"}, {Name: "ORG_TOKEN", Source: "explicit"}, {Name: "REPO_TOKEN", Source: "inline"}}
	if !slices.Equal(st.rows[view.ID].AppliedSecrets, want) {
		t.Fatalf("applied = %v", st.rows[view.ID].AppliedSecrets)
	}
	if lc.driverEnv["REPO_TOKEN"] != inlineValue || lc.driverEnv["ONLY_NAMED"] != "named-value" {
		t.Fatal("named and inline values did not win")
	}

	// A workspace secret added later reaches the session's next turn, and
	// a rescoped one leaves it.
	scopes.put("tea-a", "OTHER_REPO", store.AgentSecretScopeWorkspace, "")
	row := st.rows[view.ID]
	row.Phase = PhaseCompleted
	st.rows[view.ID] = row
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: view.ID, Prompt: "again"}); err != nil {
		t.Fatal(err)
	}
	if lc.driverEnv["OTHER_REPO"] != "other-value" {
		t.Fatal("a newly workspace-scoped secret did not reach the next turn")
	}
	if !strings.Contains(lc.driverEnv[secretNamesEnv], "OTHER_REPO") {
		t.Fatalf("the new secret is not scrubbed: %q", lc.driverEnv[secretNamesEnv])
	}
}

func TestScopeReadFailureFailsTheDispatch(t *testing.T) {
	svc, st, lc, _, scopes := scopedSessionFixture(t)
	scopes.listErr = errors.New("postgres down")
	view, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	if lc.created != 0 {
		t.Fatal("a sandbox started without knowing which secrets apply")
	}
	if st.rows[view.ID].FailureReason == "" {
		t.Fatal("the dispatch failure was not recorded")
	}
}

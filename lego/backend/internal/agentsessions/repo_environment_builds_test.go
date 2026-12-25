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
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The build status file is untrusted: only ADR111 D2's codes are believed,
// strings are bounded, and an absent or torn file is still building.
func TestParseBuildStatus(t *testing.T) {
	long := strings.Repeat("x", maxBuildStepOutput+100) + "tail"
	cases := []struct {
		name   string
		raw    string
		done   bool
		code   string
		head   string
		reason string
	}{
		{name: "absent", raw: "", done: false},
		{name: "torn", raw: `{"state":"succ`, done: false},
		{name: "no verdict", raw: `{"state":"running"}`, done: false},
		{name: "success", raw: `{"state":"succeeded","build":{"head":"0123456789abcdef0123456789abcdef01234567","steps":[]}}`, done: true, head: "0123456789abcdef0123456789abcdef01234567"},
		{name: "success with a bad head", raw: `{"state":"succeeded","build":{"head":"main; rm -rf /","steps":[]}}`, done: true},
		{name: "setup failed", raw: `{"state":"failed","code":"setup_failed","error":"setup step \"deps\"\nexited with code 2"}`, done: true, code: buildFailedSetup, reason: `setup step "deps" exited with code 2`},
		{name: "step timeout", raw: `{"state":"failed","code":"step_timeout","error":"3h"}`, done: true, code: buildFailedStepTimeout, reason: "3h"},
		{name: "a build timeout the driver no longer reports", raw: `{"state":"failed","code":"build_timeout","error":"3h"}`, done: true, code: buildFailedInternalError, reason: "3h"},
		{name: "a code the driver may not claim", raw: `{"state":"failed","code":"storage_limit_reached"}`, done: true, code: buildFailedInternalError, reason: "the build failed"},
		{name: "session code", raw: `{"state":"failed","code":"AGENT_SESSION_SETUP_FAILED","error":"x"}`, done: true, code: buildFailedInternalError, reason: "x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, failure, done := parseBuildStatus(tc.raw)
			if done != tc.done {
				t.Fatalf("done = %v", done)
			}
			if !done {
				return
			}
			if tc.code == "" {
				if failure != nil || report.head != tc.head {
					t.Fatalf("report = %+v failure = %+v", report, failure)
				}
				return
			}
			if failure == nil || failure.code != tc.code || failure.reason != tc.reason {
				t.Fatalf("failure = %+v, want %s %q", failure, tc.code, tc.reason)
			}
		})
	}
	steps := make([]string, 0, maxBuildSteps+5)
	for range maxBuildSteps + 5 {
		steps = append(steps, `{"name":"`+strings.Repeat("n", 100)+`","exitCode":0,"durationMs":-5,"output":"`+long+`"}`)
	}
	report, _, done := parseBuildStatus(`{"state":"succeeded","build":{"steps":[` + strings.Join(steps, ",") + `]}}`)
	var got []RepoEnvironmentBuildStep
	if !done || json.Unmarshal(report.steps, &got) != nil || len(got) != maxBuildSteps {
		t.Fatalf("bounded steps = %d", len(got))
	}
	if r := []rune(got[0].Name); len(r) != maxBuildStepName+1 || got[0].DurationMs != 0 || len(got[0].Output) != maxBuildStepOutput || !strings.HasSuffix(got[0].Output, "tail") {
		t.Fatalf("bounded step = name %d runes, duration %d, output %d bytes", len(r), got[0].DurationMs, len(got[0].Output))
	}
}

// The steps are stored in a jsonb column, which cannot store NUL
// (outputschema.go): a setup step whose output carries a NUL must lose it
// before bounding, under the cap and over it alike, or recording the
// build's completion fails outright. The name path already maps control
// runes away (boundedText); the output tail path must make the same
// storable cut (core.BoundText's rule, w34-routine/250).
func TestParseBuildStatusStepOutputDropsNul(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   string
	}{
		{"under the cap", "a" + string(rune(0)) + "b", "ab"},
		{"over the cap", strings.Repeat("x", maxBuildStepOutput+10) + string(rune(0)) + "tail", strings.Repeat("x", maxBuildStepOutput-4) + "tail"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawJSON, err := json.Marshal(map[string]any{
				"state": "succeeded",
				"build": map[string]any{"steps": []map[string]any{
					{"name": "deps", "exitCode": 0, "durationMs": 1, "output": tc.output},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			report, _, done := parseBuildStatus(string(rawJSON))
			if !done {
				t.Fatalf("parseBuildStatus(%s) not done", rawJSON)
			}
			var got []RepoEnvironmentBuildStep
			if err := json.Unmarshal(report.steps, &got); err != nil || len(got) != 1 {
				t.Fatalf("stored steps = %s (%v)", report.steps, err)
			}
			if strings.ContainsRune(got[0].Output, rune(0)) {
				t.Errorf("stored output carries NUL jsonb cannot store: %q", got[0].Output[:min(len(got[0].Output), 20)])
			}
			if got[0].Output != tc.want {
				t.Errorf("output len %d, want %d; got prefix %q", len(got[0].Output), len(tc.want), got[0].Output[:min(len(got[0].Output), 20)])
			}
		})
	}
}

// ADR111 D3: the daily refresh rebuilds a repository that never built, whose
// newest build is a day old (less its jitter), of another version, or a
// settled success on an older agent image in its slot, and retries a build
// bex failed after a while; it leaves a fresh build, and a fresh tenant
// failure, alone.
func TestRefreshDue(t *testing.T) {
	now := slotStart("tea-a", "acme/api")
	recent := now.Add(-time.Hour)
	build := func(status, code, version, base string, created time.Time) *store.AgentRepoEnvironmentBuild {
		finished := created.Add(time.Minute)
		return &store.AgentRepoEnvironmentBuild{Status: status, FailureCode: code, Version: version, BaseImage: base, CreatedAt: created, FinishedAt: &finished}
	}
	cases := []struct {
		name   string
		newest *store.AgentRepoEnvironmentBuild
		due    bool
	}{
		{"never built", nil, true},
		{"fresh success", build("success", "", "v1", "agent:1", recent), false},
		{"a day old", build("success", "", "v1", "agent:1", now.Add(-24*time.Hour)), true},
		{"within the spread", build("success", "", "v1", "agent:1", now.Add(-20*time.Hour)), false},
		{"another version", build("failed", "setup_failed", "v0", "agent:1", recent), true},
		{"older agent image, settled", build("success", "", "v1", "agent:0", recent), true},
		{"older agent image, minutes old", build("success", "", "v1", "agent:0", now.Add(-10*time.Minute)), false},
		{"tenant failure", build("failed", "setup_failed", "v1", "agent:0", recent), false},
		{"bex failure just now", build("failed", "internal_error", "v1", "agent:1", now.Add(-2*time.Minute)), false},
		{"bex failure a while ago", build("failed", "internal_error", "v1", "agent:1", now.Add(-20*time.Minute)), true},
	}
	for _, tc := range cases {
		r := store.AgentRepoEnvironmentRefresh{WorkspaceID: "tea-a", Repo: "acme/api", Version: "v1", Newest: tc.newest}
		if got := refreshDue(r, "agent:1", now); got != tc.due {
			t.Errorf("%s: due = %v, want %v", tc.name, got, tc.due)
		}
	}
	// Each failure of bex's in a row waits longer for the next build.
	var waits []time.Duration
	for failures := 1; failures <= 20; failures++ {
		r := store.AgentRepoEnvironmentRefresh{WorkspaceID: "tea-a", Repo: "acme/api", Version: "v1", InternalFailures: failures}
		wait := time.Duration(0)
		for ; ; wait += time.Minute {
			failed := now.Add(-wait)
			r.Newest = build("failed", "internal_error", "v1", "agent:1", failed.Add(-time.Minute))
			if refreshDue(r, "agent:1", now) {
				break
			}
		}
		waits = append(waits, wait)
	}
	if want := []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 4 * time.Hour}; !slices.Equal(waits[:6], want) || waits[19] != 4*time.Hour {
		t.Fatalf("waits after failures in a row = %v, want %v and no longer", waits, want)
	}
	// A changed environment does not wait for it.
	if r := (store.AgentRepoEnvironmentRefresh{WorkspaceID: "tea-a", Repo: "acme/api", Version: "v2", InternalFailures: 9, Newest: build("failed", "internal_error", "v1", "agent:1", now)}); !refreshDue(r, "agent:1", now) {
		t.Fatal("a changed environment waited for the retry of the old one")
	}
	if j := refreshJitter("tea-a", "acme/api"); j < 0 || j >= repoEnvironmentRefreshSpread || j != refreshJitter("tea-a", "acme/api") {
		t.Fatalf("jitter = %s, want a fixed share of the spread", j)
	}
	// Outside its slot a settled build of an older agent image waits, so an
	// image release spreads its rebuilds over the spread.
	other := now.Add(buildRefreshSlot)
	r := store.AgentRepoEnvironmentRefresh{WorkspaceID: "tea-a", Repo: "acme/api", Version: "v1", Newest: build("success", "", "v1", "agent:0", other.Add(-time.Hour))}
	if refreshDue(r, "agent:1", other) {
		t.Fatal("a build of an older agent image was due outside its slot")
	}
	slots := map[bool]int{}
	for i := range int(repoEnvironmentRefreshSpread / buildRefreshSlot) {
		slots[inRefreshSlot("tea-a", "acme/api", now.Add(time.Duration(i)*buildRefreshSlot))]++
	}
	if slots[true] != 1 {
		t.Fatalf("a repository falls in %d slots of one spread, want 1", slots[true])
	}
}

// slotStart is a time inside the repository's refresh slot.
func slotStart(workspaceID, repo string) time.Time {
	spread := int64(repoEnvironmentRefreshSpread)
	base := time.Unix(0, time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC).UnixNano()/spread*spread).UTC()
	return base.Add(refreshJitter(workspaceID, repo).Truncate(buildRefreshSlot) + time.Minute)
}

func (r *recordingRepoBuilds) drain() []store.NewAgentRepoEnvironmentBuild {
	out := r.queued
	r.queued = nil
	return out
}

type deleteErrModelKeys struct {
	*fakeModelKeys
	deleteErr error
}

func (k *deleteErrModelKeys) Delete(ctx context.Context, path string) error {
	if k.deleteErr != nil {
		return k.deleteErr
	}
	return k.fakeModelKeys.Delete(ctx, path)
}

func secretBuildTriggerFixture() (*Service, *deleteErrModelKeys, *fakeSecretScopes, *recordingRepoBuilds) {
	svc, rawKeys := secretService()
	keys := &deleteErrModelKeys{fakeModelKeys: rawKeys}
	scopes := newFakeSecretScopes()
	builds := &recordingRepoBuilds{}
	svc.ModelKeys = keys
	svc.SecretScopes = scopes
	// Each repository the tests scope secrets to has setup steps: only those
	// rebuild on a secret change (ADR111 D3).
	envs := newFakeRepoEnvs()
	for _, repo := range []string{"acme/a", "acme/b", "acme/c", "acme/d", "acme/gql-a", "acme/gql-b", "acme/mcp", "acme/rest"} {
		envs.rows["tea-a/"+repo] = store.AgentRepoEnvironment{WorkspaceID: "tea-a", Repo: repo, SetupSteps: 1, Version: "v-" + repo}
	}
	svc.RepoEnvs = envs
	svc.RepoBuilds = builds
	svc.Builders = &fakeBuilders{base: "agent:1"}
	return svc, keys, scopes, builds
}

func assertSecretChangedBuilds(t *testing.T, label string, got []store.NewAgentRepoEnvironmentBuild, wantRepos ...string) {
	t.Helper()
	gotRepos := make([]string, 0, len(got))
	for _, b := range got {
		if b.WorkspaceID != "tea-a" || b.Trigger != buildTriggerSecretChanged || b.IfIdle {
			t.Fatalf("%s: unexpected queued build %+v", label, b)
		}
		gotRepos = append(gotRepos, b.Repo)
	}
	if !slices.Equal(gotRepos, wantRepos) {
		t.Fatalf("%s: queued secret_changed builds for %v, want %v", label, gotRepos, wantRepos)
	}
}

// ADR111 D3 & D6: creating, rotating, rescoping away from a repo, moving
// between repos, or deleting a repo-scoped secret triggers secret_changed on
// every affected repository; workspace and explicit secrets trigger none.
func TestRepoSecretRescopeAndDeleteTriggerBuilds(t *testing.T) {
	svc, keys, scopes, builds := secretBuildTriggerFixture()
	admin := caller("admin")

	// Control: creating a repo secret triggers secret_changed on its repo.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Value: new("v1"), Scope: scopePtr("repo"), Repo: new("acme/a")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "create repo secret", builds.drain(), "acme/a")

	// No-op rescope (same repo after normalization, empty value) triggers nothing.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("repo"), Repo: new("Acme/A.git")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "no-op rescope", builds.drain())

	// Rotating value on the same repo (scope omitted) triggers once on acme/a.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Value: new("v2")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rotate repo secret", builds.drain(), "acme/a")

	// Rescoping repo A -> explicit triggers secret_changed on repo A.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("explicit")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope repo -> explicit", builds.drain(), "acme/a")

	// Rescoping explicit -> repo A triggers secret_changed on repo A.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("repo"), Repo: new("acme/a")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope explicit -> repo", builds.drain(), "acme/a")

	// Rescoping repo A -> workspace triggers secret_changed on repo A.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("workspace")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope repo -> workspace", builds.drain(), "acme/a")

	// Rescoping workspace -> repo A triggers secret_changed on repo A.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("repo"), Repo: new("acme/a")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope workspace -> repo", builds.drain(), "acme/a")

	// Rescoping repo A -> repo B triggers secret_changed on both A and B.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("repo"), Repo: new("acme/b")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope repo A -> repo B", builds.drain(), "acme/a", "acme/b")

	// Rescoping repo B -> repo C while rotating value triggers both B and C once.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REPO_SEC", AgentSecretInput{Value: new("v3"), Scope: scopePtr("repo"), Repo: new("acme/c")}); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "rescope+rotate repo B -> repo C", builds.drain(), "acme/b", "acme/c")

	// Unauthorized developer cannot rescope or delete, and triggers nothing.
	if _, err := svc.SetAgentSecret(caller("dev"), "tea-a", "REPO_SEC", AgentSecretInput{Scope: scopePtr("explicit")}); err == nil {
		t.Fatal("developer rescoped a secret")
	}
	if err := svc.DeleteAgentSecret(caller("dev"), "tea-a", "REPO_SEC"); err == nil {
		t.Fatal("developer deleted a secret")
	}
	assertSecretChangedBuilds(t, "unauthorized calls", builds.drain())

	// Failed OpenBao delete does not delete the scope row or trigger a build.
	keys.deleteErr = errors.New("openbao down")
	if err := svc.DeleteAgentSecret(admin, "tea-a", "REPO_SEC"); err == nil {
		t.Fatal("expected delete failure when secret store fails")
	}
	keys.deleteErr = nil
	if scopes.rows["tea-a"]["REPO_SEC"].Repo != "acme/c" {
		t.Fatalf("scope row mutated on failed secret delete: %+v", scopes.rows["tea-a"]["REPO_SEC"])
	}
	assertSecretChangedBuilds(t, "failed secret delete", builds.drain())

	// Deleting a repo-scoped secret triggers secret_changed on its repo.
	if err := svc.DeleteAgentSecret(admin, "tea-a", "REPO_SEC"); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "delete repo secret", builds.drain(), "acme/c")

	// Deleting a missing secret returns not found and triggers nothing.
	if err := svc.DeleteAgentSecret(admin, "tea-a", "REPO_SEC"); codeOf(err) != codeSecretNotFound {
		t.Fatalf("delete missing secret = %v", err)
	}
	assertSecretChangedBuilds(t, "delete missing secret", builds.drain())

	// A scope-store read blip must not block revoking a secret from OpenBao.
	if _, err := svc.SetAgentSecret(admin, "tea-a", "REVOKE_ME", AgentSecretInput{Value: new("v1"), Scope: scopePtr("repo"), Repo: new("acme/d")}); err != nil {
		t.Fatal(err)
	}
	builds.drain()
	scopes.listErr = errors.New("postgres read blip")
	if err := svc.DeleteAgentSecret(admin, "tea-a", "REVOKE_ME"); err != nil {
		t.Fatalf("scope read failure blocked secret revocation: %v", err)
	}
	scopes.listErr = nil
	if _, ok := keys.data[workspaceSecretPath("tea-a", "REVOKE_ME")]; ok {
		t.Fatal("secret value remained in store after delete")
	}
	assertSecretChangedBuilds(t, "delete with scope read failure", builds.drain())

	// Workspace, explicit, and legacy (no scope row) secrets trigger no builds
	// on create, rotate, rescope between each other, or delete.
	keys.data[workspaceSecretPath("tea-a", "LEGACY_SEC")] = map[string]string{agentSecretValueField: "legacy"}
	if _, err := svc.SetAgentSecret(admin, "tea-a", "WS_SEC", AgentSecretInput{Value: new("w1"), Scope: scopePtr("workspace")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAgentSecret(admin, "tea-a", "WS_SEC", AgentSecretInput{Value: new("w2")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAgentSecret(admin, "tea-a", "WS_SEC", AgentSecretInput{Scope: scopePtr("explicit")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAgentSecret(admin, "tea-a", "WS_SEC", AgentSecretInput{Scope: scopePtr("workspace")}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAgentSecret(admin, "tea-a", "WS_SEC"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAgentSecret(admin, "tea-a", "EXP_SEC", AgentSecretInput{Value: new("e1"), Scope: scopePtr("explicit")}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAgentSecret(admin, "tea-a", "EXP_SEC"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAgentSecret(admin, "tea-a", "LEGACY_SEC"); err != nil {
		t.Fatal(err)
	}
	assertSecretChangedBuilds(t, "non-repo secrets", builds.drain())
}

// REST, GraphQL, and MCP all share Service.SetAgentSecret and
// Service.DeleteAgentSecret, so rescoping away and deleting a repo-scoped
// secret trigger secret_changed consistently on every surface.
func TestRepoSecretRescopeAndDeleteTriggersAcrossSurfaces(t *testing.T) {
	svc, _, _, builds := secretBuildTriggerFixture()
	admin := caller("admin")

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(admin))
		return rec
	}
	schema := environmentSchema(t, svc)
	client := newMCPClient(t, admin, svc)

	// REST: set repo -> rescope to explicit -> reattach repo -> delete.
	if rec := serve(http.MethodPut, "/v1/agent-secrets/REST_SEC?ownerId=tea-a", `{"value":"v1","scope":"repo","repo":"acme/rest"}`); rec.Code != http.StatusOK {
		t.Fatalf("REST create = %d %s", rec.Code, rec.Body.String())
	}
	assertSecretChangedBuilds(t, "REST create", builds.drain(), "acme/rest")
	if rec := serve(http.MethodPut, "/v1/agent-secrets/REST_SEC?ownerId=tea-a", `{"scope":"explicit"}`); rec.Code != http.StatusOK {
		t.Fatalf("REST rescope = %d %s", rec.Code, rec.Body.String())
	}
	assertSecretChangedBuilds(t, "REST rescope -> explicit", builds.drain(), "acme/rest")
	if rec := serve(http.MethodPut, "/v1/agent-secrets/REST_SEC?ownerId=tea-a", `{"scope":"repo","repo":"acme/rest"}`); rec.Code != http.StatusOK {
		t.Fatalf("REST reattach = %d %s", rec.Code, rec.Body.String())
	}
	builds.drain()
	if rec := serve(http.MethodDelete, "/v1/agent-secrets/REST_SEC?ownerId=tea-a", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("REST delete = %d %s", rec.Code, rec.Body.String())
	}
	assertSecretChangedBuilds(t, "REST delete", builds.drain(), "acme/rest")

	// GraphQL: set repo -> move repo A to repo B -> delete.
	res := graphql.Do(graphql.Params{Schema: schema, Context: admin,
		RequestString: `mutation { setAgentSecret(ownerId: "tea-a", name: "GQL_SEC", value: "v1", scope: "repo", repo: "acme/gql-a") { name } }`})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL create = %v", res.Errors)
	}
	assertSecretChangedBuilds(t, "GraphQL create", builds.drain(), "acme/gql-a")
	res = graphql.Do(graphql.Params{Schema: schema, Context: admin,
		RequestString: `mutation { setAgentSecret(ownerId: "tea-a", name: "GQL_SEC", scope: "repo", repo: "acme/gql-b") { name } }`})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL move = %v", res.Errors)
	}
	assertSecretChangedBuilds(t, "GraphQL move repo A -> B", builds.drain(), "acme/gql-a", "acme/gql-b")
	res = graphql.Do(graphql.Params{Schema: schema, Context: admin,
		RequestString: `mutation { deleteAgentSecret(ownerId: "tea-a", name: "GQL_SEC") }`})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL delete = %v", res.Errors)
	}
	assertSecretChangedBuilds(t, "GraphQL delete", builds.drain(), "acme/gql-b")

	// MCP: set repo -> rescope to workspace -> reattach repo -> delete.
	mcpRes, err := client.CallTool(admin, &mcp.CallToolParams{Name: "set_agent_secret",
		Arguments: map[string]any{"ownerId": "tea-a", "name": "MCP_SEC", "value": "v1", "scope": "repo", "repo": "acme/mcp"}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP create = %+v %v", mcpRes, err)
	}
	assertSecretChangedBuilds(t, "MCP create", builds.drain(), "acme/mcp")
	mcpRes, err = client.CallTool(admin, &mcp.CallToolParams{Name: "set_agent_secret",
		Arguments: map[string]any{"ownerId": "tea-a", "name": "MCP_SEC", "scope": "workspace"}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP rescope = %+v %v", mcpRes, err)
	}
	assertSecretChangedBuilds(t, "MCP rescope -> workspace", builds.drain(), "acme/mcp")
	mcpRes, err = client.CallTool(admin, &mcp.CallToolParams{Name: "set_agent_secret",
		Arguments: map[string]any{"ownerId": "tea-a", "name": "MCP_SEC", "scope": "repo", "repo": "acme/mcp"}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP reattach = %+v %v", mcpRes, err)
	}
	builds.drain()
	mcpRes, err = client.CallTool(admin, &mcp.CallToolParams{Name: "delete_agent_secret",
		Arguments: map[string]any{"ownerId": "tea-a", "name": "MCP_SEC"}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP delete = %+v %v", mcpRes, err)
	}
	assertSecretChangedBuilds(t, "MCP delete", builds.drain(), "acme/mcp")
}

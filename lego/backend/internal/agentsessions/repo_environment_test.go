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
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeRepoEnvs struct {
	rows map[string]store.AgentRepoEnvironment // workspace/repo
}

func newFakeRepoEnvs() *fakeRepoEnvs {
	return &fakeRepoEnvs{rows: map[string]store.AgentRepoEnvironment{}}
}

func (f *fakeRepoEnvs) ListAgentRepoEnvironments(_ context.Context, ws string) ([]store.AgentRepoEnvironment, error) {
	var out []store.AgentRepoEnvironment
	for _, row := range f.rows {
		if row.WorkspaceID == ws {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out, nil
}

func (f *fakeRepoEnvs) GetAgentRepoEnvironment(_ context.Context, ws, repo string) (store.AgentRepoEnvironment, error) {
	row, ok := f.rows[ws+"/"+repo]
	if !ok {
		return store.AgentRepoEnvironment{}, store.ErrNotFound
	}
	return row, nil
}

func (f *fakeRepoEnvs) UpsertAgentRepoEnvironment(_ context.Context, ws, repo string, setup, checks json.RawMessage, maxRepos int) (store.AgentRepoEnvironment, bool, error) {
	previous, ok := f.rows[ws+"/"+repo]
	if !ok {
		rows, _ := f.ListAgentRepoEnvironments(context.Background(), ws)
		if len(rows) >= maxRepos {
			return store.AgentRepoEnvironment{}, false, store.ErrAgentRepoEnvironmentLimit
		}
	}
	var steps []json.RawMessage
	if err := json.Unmarshal(setup, &steps); err != nil {
		return store.AgentRepoEnvironment{}, false, err
	}
	row := store.AgentRepoEnvironment{WorkspaceID: ws, Repo: repo, Setup: setup, SetupSteps: len(steps), Checks: checks, Version: string(setup), UpdatedAt: time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)}
	f.rows[ws+"/"+repo] = row
	return row, !ok || previous.Version != row.Version, nil
}

func (f *fakeRepoEnvs) DeleteAgentRepoEnvironment(_ context.Context, ws, repo string) error {
	if _, ok := f.rows[ws+"/"+repo]; !ok {
		return store.ErrNotFound
	}
	delete(f.rows, ws+"/"+repo)
	return nil
}

func TestRepoEnvironmentsOnEverySurface(t *testing.T) {
	svc, _ := secretService()
	envs := newFakeRepoEnvs()
	svc.RepoEnvs = envs
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(method, path, body, who string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(caller(who)))
		return rec
	}

	body := `{"setup":[{"name":"deps","run":"npm ci"}],"checks":[{"name":"test","run":"npm test"}]}`
	rec := serve(http.MethodPut, "/v1/agent-repo-environments/Acme/API?ownerId=tea-a", body, "admin")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"repo":"acme/api"`) {
		t.Fatalf("REST set = %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(http.MethodPut, "/v1/agent-repo-environments/acme/api?ownerId=tea-a", body, "dev"); rec.Code != http.StatusForbidden {
		t.Fatalf("a developer set an environment: %d", rec.Code)
	}

	// GraphQL and MCP write and read the same rows.
	schema := environmentSchema(t, svc)
	result := graphql.Do(graphql.Params{Schema: schema, Context: caller("admin"),
		RequestString: `mutation { setAgentRepoEnvironment(ownerId: "tea-a", repo: "acme/web", setup: [], checks: [{name: "lint", run: "npm run lint"}]) { repo checks { name run } } }`})
	if len(result.Errors) != 0 {
		t.Fatalf("GraphQL set = %v", result.Errors)
	}
	client := newMCPClient(t, caller("admin"), svc)
	res, err := client.CallTool(caller("admin"), &mcp.CallToolParams{Name: "set_agent_repo_environment",
		Arguments: map[string]any{"ownerId": "tea-a", "repo": "acme/cli", "setup": []any{map[string]any{"name": "build", "run": "go build ./..."}}, "checks": []any{}}})
	if err != nil || res.IsError {
		t.Fatalf("MCP set = %+v %v", res, err)
	}

	// Developers read (the environment shapes the sessions they start).
	result = graphql.Do(graphql.Params{Schema: schema, Context: caller("dev"),
		RequestString: `{ agentRepoEnvironments(ownerId: "tea-a") { environments { repo setup { name run } checks { name } } } }`})
	got, _ := json.Marshal(result.Data)
	want := `{"agentRepoEnvironments":{"environments":[{"checks":[{"name":"test"}],"repo":"acme/api","setup":[{"name":"deps","run":"npm ci"}]},{"checks":[],"repo":"acme/cli","setup":[{"name":"build","run":"go build ./..."}]},{"checks":[{"name":"lint"}],"repo":"acme/web","setup":[]}]}}`
	if len(result.Errors) != 0 || string(got) != want {
		t.Fatalf("GraphQL list = %s %v", got, result.Errors)
	}
	rec = serve(http.MethodGet, "/v1/agent-repo-environments?ownerId=tea-a", "", "dev")
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"repo":`) != 3 {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body.String())
	}

	// Delete, then a second delete is a named 404 on every surface.
	if rec := serve(http.MethodDelete, "/v1/agent-repo-environments/acme/cli?ownerId=tea-a", "", "admin"); rec.Code != http.StatusNoContent {
		t.Fatalf("REST delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(http.MethodDelete, "/v1/agent-repo-environments/acme/cli?ownerId=tea-a", "", "admin"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "AGENT_REPO_ENVIRONMENT_NOT_FOUND") {
		t.Fatalf("REST second delete = %d %s", rec.Code, rec.Body.String())
	}
	res, err = client.CallTool(caller("admin"), &mcp.CallToolParams{Name: "delete_agent_repo_environment", Arguments: map[string]any{"ownerId": "tea-a", "repo": "acme/cli"}})
	if err != nil || !res.IsError || !strings.Contains(mcpText(res), "AGENT_REPO_ENVIRONMENT_NOT_FOUND") {
		t.Fatalf("MCP second delete = %+v %v", res, err)
	}
}

func mcpText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}

func TestRepoEnvironmentRefusals(t *testing.T) {
	svc, _ := secretService()
	svc.RepoEnvs = newFakeRepoEnvs()
	step := func(name, run string) RepoStep { return RepoStep{Name: name, Run: run} }
	many := func(n int) []RepoStep {
		out := make([]RepoStep, n)
		for i := range out {
			out[i] = step("s"+strings.Repeat("x", i), "true")
		}
		return out
	}
	for _, tc := range []struct {
		name string
		repo string
		in   RepoEnvironmentInput
		code string
	}{
		{"not owner/name", "acme", RepoEnvironmentInput{Setup: []RepoStep{step("a", "true")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"empty", "acme/api", RepoEnvironmentInput{}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"too many steps", "acme/api", RepoEnvironmentInput{Setup: many(maxRepoSetupSteps + 1)}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"too many checks", "acme/api", RepoEnvironmentInput{Checks: many(maxRepoChecks + 1)}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"bad name", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("-x", "true")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"duplicate name", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("a", "true"), step("a", "false")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"empty command", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("a", "")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"whitespace setup command", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("a", "   ")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"whitespace check command", "acme/api", RepoEnvironmentInput{Checks: []RepoStep{step("a", "   \t\n  ")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"long setup", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("a", strings.Repeat("x", maxRepoSetupRunBytes+1))}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"long check", "acme/api", RepoEnvironmentInput{Checks: []RepoStep{step("a", strings.Repeat("x", maxRepoCheckRunBytes+1))}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"NUL byte", "acme/api", RepoEnvironmentInput{Setup: []RepoStep{step("a", "a\x00b")}}, "AGENT_REPO_ENVIRONMENT_INVALID"},
		{"past the 64 KiB total", "acme/api", RepoEnvironmentInput{Setup: func() []RepoStep {
			out := make([]RepoStep, 9)
			for i := range out {
				out[i] = step("s"+strings.Repeat("x", i), strings.Repeat("y", maxRepoSetupRunBytes-16))
			}
			return out
		}()}, "AGENT_REPO_ENVIRONMENT_INVALID"},
	} {
		if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", tc.repo, tc.in); codeOf(err) != tc.code {
			t.Errorf("%s: err = %v, want %s", tc.name, err, tc.code)
		}
	}
	ok := RepoEnvironmentInput{Checks: []RepoStep{step("test", "go test ./...")}}
	for i := range maxRepoEnvironments {
		if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/r"+strings.Repeat("x", i), ok); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/one-too-many", ok); codeOf(err) != "AGENT_REPO_ENVIRONMENT_LIMIT_EXCEEDED" {
		t.Fatalf("past the limit = %v", err)
	}
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/r", ok); err != nil {
		t.Fatalf("replacing an existing environment at the limit = %v", err)
	}
	svc.RepoEnvs = nil
	if _, err := svc.RepoEnvironments(caller("admin"), "tea-a"); codeOf(err) != "AGENT_REPO_ENVIRONMENTS_UNAVAILABLE" {
		t.Fatalf("no store = %v", err)
	}
}

// The 64 KiB encoded total is a boundary on what json.Marshal writes, not
// on the raw commands: exactly at the cap saves, one byte past it refuses
// with field "environment", and Go's `<>&` escaping counts toward it (a
// payload under the cap in raw UTF-8 but over it encoded refuses). The
// dashboard card mirrors this count (repoEnvironmentBytes), and this test is
// its oracle.
func TestRepoEnvironmentTotalCapBoundary(t *testing.T) {
	svc, _ := secretService()
	svc.RepoEnvs = newFakeRepoEnvs()
	mk := func(n, runLen int, fill string) []RepoStep {
		out := make([]RepoStep, n)
		for i := range out {
			out[i] = RepoStep{Name: "s" + strings.Repeat("x", i), Run: strings.Repeat(fill, runLen)}
		}
		return out
	}
	fieldOf := func(err error) string {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) {
			t.Fatalf("err = %v, want a coded AGENT_REPO_ENVIRONMENT_INVALID", err)
		}
		field, _ := coded.Params["field"].(string)
		return field
	}

	// The `&` shape is under the cap in raw UTF-8 bytes but over it once
	// Go escapes each `&` to six bytes; it refuses, while the same shape in
	// `x` saves.
	html := mk(9, 7000, "&")
	plain := mk(9, 7000, "x")
	raw, _ := json.Marshal(plain)
	checks, _ := json.Marshal([]RepoStep{})
	if len(raw)+len(checks) >= maxRepoEnvironmentBytes {
		t.Fatalf("premise: raw %d bytes is not under the cap", len(raw)+len(checks))
	}
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/plain", RepoEnvironmentInput{Setup: plain}); err != nil {
		t.Fatalf("plain 9x7000 under the cap: %v", err)
	}
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/html", RepoEnvironmentInput{Setup: html}); err == nil {
		t.Fatalf("html-escaped 9x7000 saved, want a refusal past the encoded total")
	} else if fieldOf(err) != "environment" {
		t.Fatalf("html-escaped refusal field = %q, want environment", fieldOf(err))
	}

	// Exactly at the cap saves; one byte past it refuses on the environment.
	// The base runs leave room to pad the last one within its own 8 KiB cap.
	base := mk(10, 6500, "x")
	measured, _ := json.Marshal(base)
	pad := maxRepoEnvironmentBytes - (len(measured) + len(checks))
	if pad <= 0 {
		t.Fatalf("premise: base already %d bytes past the cap", -pad)
	}
	at := append(append([]RepoStep{}, base[:9]...), RepoStep{Name: base[9].Name, Run: base[9].Run + strings.Repeat("x", pad)})
	if len(at[9].Run) > maxRepoSetupRunBytes {
		t.Fatalf("premise: padded run %d bytes breaks the per-run cap", len(at[9].Run))
	}
	sized, _ := json.Marshal(at)
	if len(sized)+len(checks) != maxRepoEnvironmentBytes {
		t.Fatalf("premise: sized %d bytes, want exactly the cap", len(sized)+len(checks))
	}
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/at", RepoEnvironmentInput{Setup: at}); err != nil {
		t.Fatalf("exactly at the cap: %v", err)
	}
	past := append(append([]RepoStep{}, base[:9]...), RepoStep{Name: base[9].Name, Run: base[9].Run + strings.Repeat("x", pad+1)})
	if _, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/past", RepoEnvironmentInput{Setup: past}); err == nil {
		t.Fatalf("one byte past the cap saved, want a refusal")
	} else if fieldOf(err) != "environment" {
		t.Fatalf("past-the-cap refusal field = %q, want environment", fieldOf(err))
	}
}

func TestDispatchCarriesTheSessionRepositorysEnvironment(t *testing.T) {
	svc, _, lc, _ := secretSessionFixture(t)
	envs := newFakeRepoEnvs()
	svc.RepoEnvs = envs
	if _, _, err := envs.UpsertAgentRepoEnvironment(context.Background(), "tea-a", "bex-co/example",
		json.RawMessage(`[{"name":"deps","run":"npm ci"}]`), json.RawMessage(`[{"name":"test","run":"npm test"}]`), 50); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatal(err)
	}
	var got RepoEnvironmentInput
	if err := json.Unmarshal([]byte(lc.driverEnv[repoEnvironmentEnv]), &got); err != nil {
		t.Fatalf("%s = %q: %v", repoEnvironmentEnv, lc.driverEnv[repoEnvironmentEnv], err)
	}
	if len(got.Setup) != 1 || got.Setup[0].Run != "npm ci" || len(got.Checks) != 1 || got.Checks[0].Name != "test" {
		t.Fatalf("delivered environment = %+v", got)
	}
	// A session on another repository, or none, gets no environment.
	in := createInput()
	in.Repo = str("bex-co/other")
	if _, err := svc.Create(caller("alice"), in); err != nil {
		t.Fatal(err)
	}
	if v, ok := lc.driverEnv[repoEnvironmentEnv]; ok {
		t.Fatalf("another repository received %q", v)
	}
}

func TestOnlyTheSetupFailureCodeIsBelievedFromTheDriver(t *testing.T) {
	c, st, _, id := completerFixture(`{"state":"failed","error":"setup step \"deps\" exited with code 7","code":"AGENT_SESSION_SETUP_FAILED"}`, nil)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseFailed || row.FailureReasonCode != FailureCodeSetupFailed || !strings.Contains(row.FailureReason, `"deps" exited with code 7`) {
		t.Fatalf("row = %+v", row)
	}
	c, st, _, id = completerFixture(`{"state":"failed","error":"boom","code":"STRUCTURED_OUTPUT_MISSING"}`, nil)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseFailed || row.FailureReasonCode != "" {
		t.Fatalf("a code the driver may not set was believed: %+v", row)
	}
}

type recordingRepoBuilds struct {
	RepoEnvironmentBuildStore
	queued []store.NewAgentRepoEnvironmentBuild
}

func (r *recordingRepoBuilds) QueueAgentRepoEnvironmentBuild(_ context.Context, in store.NewAgentRepoEnvironmentBuild) (store.AgentRepoEnvironmentBuild, error) {
	r.queued = append(r.queued, in)
	return store.AgentRepoEnvironmentBuild{
		ID:          "arb-test",
		WorkspaceID: in.WorkspaceID,
		Repo:        in.Repo,
		Trigger:     in.Trigger,
		Status:      "queued",
		CreatedAt:   time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC),
	}, nil
}

func (r *recordingRepoBuilds) AgentRepoSnapshotInUse(context.Context, string, string, time.Duration) (bool, error) {
	return true, nil
}

func (r *recordingRepoBuilds) LatestAgentRepoEnvironmentBuilds(_ context.Context, _ string) ([]store.AgentRepoEnvironmentBuild, error) {
	return nil, nil
}

func TestRepoEnvironmentRejectsWhitespaceOnlyRunAcrossSurfaces(t *testing.T) {
	svc, _ := secretService()
	envs := newFakeRepoEnvs()
	builds := &recordingRepoBuilds{}
	svc.RepoEnvs = envs
	svc.RepoBuilds = builds
	svc.Builders = &fakeBuilders{base: "agent:1"}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(caller("admin")))
		return rec
	}
	schema := environmentSchema(t, svc)
	client := newMCPClient(t, caller("admin"), svc)

	// 1. Direct Service calls: whitespace-only setup and check commands refuse
	// with AGENT_REPO_ENVIRONMENT_INVALID and field "setup"/"checks", persist
	// nothing, and queue no build.
	for _, tc := range []struct {
		name      string
		in        RepoEnvironmentInput
		wantField string
	}{
		{"setup spaces", RepoEnvironmentInput{Setup: []RepoStep{{Name: "init", Run: "   "}}}, "setup"},
		{"setup tabs and newlines", RepoEnvironmentInput{Setup: []RepoStep{{Name: "init", Run: "   \t\n  "}}}, "setup"},
		{"setup unicode space", RepoEnvironmentInput{Setup: []RepoStep{{Name: "init", Run: "\u00a0"}}}, "setup"},
		{"checks spaces", RepoEnvironmentInput{Checks: []RepoStep{{Name: "lint", Run: "   "}}}, "checks"},
		{"checks tabs and newlines", RepoEnvironmentInput{Checks: []RepoStep{{Name: "lint", Run: "\t\n"}}}, "checks"},
	} {
		_, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/ws", tc.in)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "AGENT_REPO_ENVIRONMENT_INVALID" {
			t.Errorf("service %s: err = %v, want AGENT_REPO_ENVIRONMENT_INVALID", tc.name, err)
			continue
		}
		if field, _ := coded.Params["field"].(string); field != tc.wantField {
			t.Errorf("service %s: field = %q, want %q", tc.name, field, tc.wantField)
		}
	}

	// 2. MCP set_agent_repo_environment rejects whitespace-only setup and checks.
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"setup", map[string]any{"ownerId": "tea-a", "repo": "acme/mcp-setup", "setup": []any{map[string]any{"name": "init", "run": "   "}}, "checks": []any{}}},
		{"checks", map[string]any{"ownerId": "tea-a", "repo": "acme/mcp-checks", "setup": []any{}, "checks": []any{map[string]any{"name": "lint", "run": "\t\n"}}}},
	} {
		res, err := client.CallTool(caller("admin"), &mcp.CallToolParams{Name: "set_agent_repo_environment", Arguments: tc.args})
		if err != nil {
			t.Fatalf("MCP %s: transport err = %v", tc.name, err)
		}
		if !res.IsError || !strings.Contains(mcpText(res), "AGENT_REPO_ENVIRONMENT_INVALID") {
			t.Errorf("MCP %s: res = isError=%v text=%q, want AGENT_REPO_ENVIRONMENT_INVALID", tc.name, res.IsError, mcpText(res))
		}
	}

	// 3. REST PUT /v1/agent-repo-environments/{owner}/{repo} rejects whitespace-only setup and checks.
	for _, tc := range []struct {
		name      string
		repo      string
		body      string
		wantField string
	}{
		{"setup", "acme/rest-setup", `{"setup":[{"name":"init","run":"   \t\n  "}],"checks":[]}`, `"field":"setup"`},
		{"checks", "acme/rest-checks", `{"setup":[],"checks":[{"name":"lint","run":"   "}]}`, `"field":"checks"`},
	} {
		rec := serve(http.MethodPut, "/v1/agent-repo-environments/"+tc.repo+"?ownerId=tea-a", tc.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "AGENT_REPO_ENVIRONMENT_INVALID") || !strings.Contains(rec.Body.String(), tc.wantField) {
			t.Errorf("REST %s: %d %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 4. GraphQL setAgentRepoEnvironment rejects whitespace-only setup and checks.
	for _, tc := range []struct {
		name      string
		query     string
		wantField string
	}{
		{"setup", `mutation { setAgentRepoEnvironment(ownerId: "tea-a", repo: "acme/gql-setup", setup: [{name: "init", run: "   "}], checks: []) { repo } }`, "setup"},
		{"checks", `mutation { setAgentRepoEnvironment(ownerId: "tea-a", repo: "acme/gql-checks", setup: [], checks: [{name: "lint", run: " \t\n "}]) { repo } }`, "checks"},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: caller("admin"), RequestString: tc.query})
		if len(res.Errors) == 0 {
			t.Errorf("GraphQL %s: succeeded, want AGENT_REPO_ENVIRONMENT_INVALID", tc.name)
			continue
		}
		ext := res.Errors[0].Extensions
		if ext["code"] != "AGENT_REPO_ENVIRONMENT_INVALID" || ext["field"] != tc.wantField {
			t.Errorf("GraphQL %s: extensions = %v, want code=AGENT_REPO_ENVIRONMENT_INVALID field=%s", tc.name, ext, tc.wantField)
		}
	}

	if len(envs.rows) != 0 {
		t.Fatalf("whitespace-only inputs persisted %d environments: %+v", len(envs.rows), envs.rows)
	}
	if len(builds.queued) != 0 {
		t.Fatalf("whitespace-only inputs queued %d builds: %+v", len(builds.queued), builds.queued)
	}

	// 5. Positive control: indented multi-line commands pass verbatim without
	// mangling shell indentation, and setup saves still queue a build.
	indentedSetup := "  echo ok\n  echo done\n"
	indentedCheck := "  go test ./...\n"
	saved, err := svc.SetRepoEnvironment(caller("admin"), "tea-a", "acme/indented", RepoEnvironmentInput{
		Setup:  []RepoStep{{Name: "init", Run: indentedSetup}},
		Checks: []RepoStep{{Name: "test", Run: indentedCheck}},
	})
	if err != nil {
		t.Fatalf("indented multi-line commands refused: %v", err)
	}
	if len(saved.Setup) != 1 || saved.Setup[0].Run != indentedSetup {
		t.Fatalf("setup run mutated: got %q, want %q", saved.Setup[0].Run, indentedSetup)
	}
	if len(saved.Checks) != 1 || saved.Checks[0].Run != indentedCheck {
		t.Fatalf("checks run mutated: got %q, want %q", saved.Checks[0].Run, indentedCheck)
	}
	if len(builds.queued) != 1 || builds.queued[0].Repo != "acme/indented" {
		t.Fatalf("expected 1 queued build for valid setup, got %+v", builds.queued)
	}
}

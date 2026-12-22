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

package main_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// blueprintAPI answers POST /v1/blueprints with outcome, for a Blueprint whose
// data is deliberately full of render-shaped values that must survive.
func blueprintAPI(t *testing.T, outcome string) *httptest.Server {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/blueprints" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"blueprint": map[string]any{
				"id": "exs-runtime1", "name": "render-x", "repo": "https://render.com/acme/render-x",
				"branch": "main", "path": "render.yaml", "ownerId": "tea-bex", "status": "created", "autoSync": true,
			},
			"planningOutcome": outcome,
			"sync":            nil,
			"notices": []map[string]any{{
				"severity": "warning",
				"message":  "service render-x reads RENDER_EXTERNAL_URL from render.yaml",
			}},
		})
	}))
	t.Cleanup(api.Close)
	return api
}

// runAgainst runs bex against api and returns stdout and stderr; the exit
// code is the caller's concern (a failed plan exits 1 by design).
func runAgainst(t *testing.T, apiURL string, args ...string) (string, string) {
	t.Helper()
	command := bexAgainst(t, apiURL, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	_ = command.Run()
	return stdout.String(), stderr.String()
}

// The data values a rewrite must never touch.
var renderShapedData = []string{"render-x", "render.yaml", "https://render.com/acme/render-x", "RENDER_EXTERNAL_URL"}

// v2.44.0 moved `blueprints create|plan|approve|update` out of `ea` (the
// hidden `ea blueprints` still works) and its next steps name the root path
// from either one.
func TestBlueprintNextStepsNameBex(t *testing.T) {
	for _, prefix := range [][]string{{"blueprints"}, {"ea", "blueprints"}} {
		t.Run(strings.Join(prefix, " "), func(t *testing.T) {
			testBlueprintNextSteps(t, prefix)
		})
	}
}

func testBlueprintNextSteps(t *testing.T, prefix []string) {
	create := append(append([]string{}, prefix...), "create", "--repo", "https://github.com/acme/render-x", "--branch", "main")

	t.Run("text", func(t *testing.T) {
		stdout, stderr := runAgainst(t, blueprintAPI(t, "planned").URL, append(create, "-o", "text")...)
		if !strings.Contains(stdout, "Next:\n  bex blueprints approve exs-runtime1") {
			t.Fatalf("text next step does not name bex:\n%s\nstderr: %s", stdout, stderr)
		}
		if strings.Contains(stdout, "render ea ") {
			t.Fatalf("text output still names render:\n%s", stdout)
		}
		for _, data := range renderShapedData {
			if !strings.Contains(stdout, data) {
				t.Errorf("text output lost data %q:\n%s", data, stdout)
			}
		}
	})

	t.Run("json", func(t *testing.T) {
		stdout, stderr := runAgainst(t, blueprintAPI(t, "no_changes").URL, append(create, "-o", "json")...)
		var out struct {
			Data struct {
				Blueprint struct{ Name, Repo, Path string }
				Notices   []struct{ Message string }
			}
			Meta struct{ Next string }
		}
		if err := json.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("json output: %v\n%s\nstderr: %s", err, stdout, stderr)
		}
		want := `Nothing to approve. If this is unexpected, update "render.yaml" and push your changes to the remote "main" branch, then re-plan with "bex blueprints plan exs-runtime1".`
		if out.Meta.Next != want {
			t.Fatalf("meta.next = %q, want %q", out.Meta.Next, want)
		}
		if bp := out.Data.Blueprint; bp.Name != "render-x" || bp.Repo != "https://render.com/acme/render-x" || bp.Path != "render.yaml" ||
			len(out.Data.Notices) != 1 || out.Data.Notices[0].Message != "service render-x reads RENDER_EXTERNAL_URL from render.yaml" {
			t.Fatalf("data changed: %+v", out.Data)
		}
	})

	t.Run("yaml", func(t *testing.T) {
		stdout, stderr := runAgainst(t, blueprintAPI(t, "failed").URL, append(create, "-o", "yaml")...)
		var out struct {
			Data struct {
				Blueprint struct{ Name, Path string }
			}
			Meta struct{ Next string }
		}
		if err := yaml.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("yaml output: %v\n%s\nstderr: %s", err, stdout, stderr)
		}
		if out.Meta.Next != `fix the errors above, then run "bex blueprints plan exs-runtime1"` {
			t.Fatalf("meta.next = %q", out.Meta.Next)
		}
		if out.Data.Blueprint.Name != "render-x" || out.Data.Blueprint.Path != "render.yaml" {
			t.Fatalf("data changed: %+v", out.Data)
		}
	})
}

// `plan` and an `update` that plans a sync print the same next step, which
// names two commands, on both of v2.44.0's paths and in every format
// (w6/m1155). The stub answers the PATCH an update sends and the sync both
// commands plan, with the no-changes outcome production gave.
func TestBlueprintPlanAndUpdateNextStepsNameBex(t *testing.T) {
	const id = "exs-d0k8jv3e4t2s73a1b2c0"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blueprints/"+id+"/syncs":
			_, _ = w.Write([]byte(`{"planningOutcome":"no_changes","sync":null,"notices":[]}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/blueprints/"+id:
			_, _ = w.Write([]byte(`{"id":"` + id + `","name":"render-x","repo":"https://github.com/acme/render-x","branch":"release","path":"render.yaml","ownerId":"tea-bex","status":"in_sync","autoSync":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)
	want := `No changes to approve. No further action is needed for this result. If you previously planned changes that are still waiting for approval, running "bex blueprints approve ` + id + `" now will approve that earlier plan. If you expected changes from this run, push your Blueprint file changes to the Blueprint's branch, then re-plan with "bex blueprints plan ` + id + `".`
	for _, prefix := range [][]string{{"blueprints"}, {"ea", "blueprints"}} {
		for _, verb := range [][]string{{"plan", id}, {"update", id, "--branch", "release"}} {
			for _, format := range []string{"text", "json", "yaml"} {
				args := append(append(append([]string{}, prefix...), verb...), "-o", format)
				stdout, stderr := runAgainst(t, api.URL, args...)
				var next string
				var err error
				var out struct {
					Meta struct{ Next string }
				}
				switch format {
				case "text":
					_, next, _ = strings.Cut(stdout, "Next:\n  ")
					next, _, _ = strings.Cut(next, "\n")
				case "json":
					err = json.Unmarshal([]byte(stdout), &out)
					next = out.Meta.Next
				case "yaml":
					err = yaml.Unmarshal([]byte(stdout), &out)
					next = out.Meta.Next
				}
				if err != nil || next != want {
					t.Errorf("bex %s: next step = %q (%v), want %q\nstdout: %s\nstderr: %s", strings.Join(args, " "), next, err, want, stdout, stderr)
				}
			}
		}
	}
}

func TestWorkspaceCurrentWithoutWorkspaceNamesBex(t *testing.T) {
	api := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(api.Close)
	command := bexAgainst(t, api.URL, "workspace", "current", "-o", "text")
	home := envValue(command.Env, "HOME")
	if err := os.WriteFile(filepath.Join(home, ".bex", "cli.yaml"), []byte("version: 1\napi:\n  key: test-access-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err == nil {
		t.Fatal("workspace current without a workspace must fail")
	}
	if !strings.Contains(stderr.String(), "Use `bex workspace set` to set a workspace") || strings.Contains(stderr.String(), "`render workspace set`") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v
		}
	}
	return ""
}

// w2/073 (user decision D2=A, 2026-11-11): run-time copy that names Render as
// the product reads Bex. Render's own CLI names Render; the bex CLI names Bex.
func TestBlueprintApproveNextStepNamesBex(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/blueprints/exs-d0k8jv3e4t2s73a1b2c0/approve" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"exe-d0k8jv3e4t2s73a1b2c1","status":"pending","blueprintId":"exs-d0k8jv3e4t2s73a1b2c0"}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(api.Close)
	for _, prefix := range [][]string{{"blueprints"}, {"ea", "blueprints"}} {
		args := append(append([]string{}, prefix...), "approve", "exs-d0k8jv3e4t2s73a1b2c0", "-o", "json")
		stdout, stderr := runAgainst(t, api.URL, args...)
		var out struct {
			Meta struct{ Next string }
		}
		if err := json.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("%v: json output: %v\n%s\nstderr: %s", prefix, err, stdout, stderr)
		}
		want := "Bex will start applying your planned changes. Monitor progress at the provided dashboard URL, or check the affected services with `bex services` and `bex deploys` commands."
		if out.Meta.Next != want {
			t.Fatalf("%v: meta.next = %q, want %q", prefix, out.Meta.Next, want)
		}
	}
}

// w8/419 (D2=A): `keyvalues create` (and its `kv` alias) opens with "Created
// Bex Key Value", from --output text, from --confirm in a terminal (forced
// here with -o interactive) and from the wizard, which prints the same
// heading. JSON and YAML stay byte-exact, as does a name that repeats the
// heading.
func TestKeyValueCreateHeadingNamesBex(t *testing.T) {
	const name = "Created Render Key Value render-x"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/key-value" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "red-runtime1", "name": name, "plan": "free", "region": "oregon", "status": "creating",
			"owner":   map[string]any{"id": "tea-bex", "name": "render-x", "type": "team"},
			"options": map[string]any{"maxmemoryPolicy": "allkeys_lru"}, "ipAllowList": []any{},
			"version": "8", "createdAt": "2026-12-04T00:00:00Z", "updatedAt": "2026-12-04T00:00:00Z",
		})
	}))
	t.Cleanup(api.Close)
	for _, resource := range []string{"keyvalues", "kv"} {
		create := []string{resource, "create", "--name", name, "--plan", "free", "--confirm"}
		for _, output := range []string{"text", "interactive"} {
			stdout, stderr := runAgainst(t, api.URL, append(create, "-o", output)...)
			want := "Created Bex Key Value\n\nName: " + name + "\nID: red-runtime1\nWorkspace: render-x (tea-bex)\n"
			if !strings.HasPrefix(stdout, want) || strings.Count(stdout, "Created Render Key Value") != 1 {
				t.Errorf("bex %s create -o %s: stdout = %q, want it to open %q\nstderr: %s", resource, output, stdout, want, stderr)
			}
		}

		stdout, stderr := runAgainst(t, api.URL, append(create, "-o", "json")...)
		var doc struct{ Data struct{ Name string } }
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc.Data.Name != name || strings.Contains(stdout, "Bex") {
			t.Errorf("bex %s create -o json: %v, stdout = %s\nstderr: %s", resource, err, stdout, stderr)
		}
		stdout, stderr = runAgainst(t, api.URL, append(create, "-o", "yaml")...)
		var ydoc struct{ Data struct{ Name string } }
		if err := yaml.Unmarshal([]byte(stdout), &ydoc); err != nil || ydoc.Data.Name != name || strings.Contains(stdout, "Bex") {
			t.Errorf("bex %s create -o yaml: %v, stdout = %s\nstderr: %s", resource, err, stdout, stderr)
		}
	}
}

// logoutCommand is `bex logout` against api in a fresh home, which holds a
// stored login when stored is set, with env added to a RENDER_*-free
// environment.
func logoutCommand(t *testing.T, apiURL string, stored bool, env ...string) *exec.Cmd {
	t.Helper()
	home := t.TempDir()
	if stored {
		if err := os.MkdirAll(filepath.Join(home, ".bex"), 0o700); err != nil {
			t.Fatal(err)
		}
		config := "version: 1\ndashboard_url: https://dashboard.bex.co\napi:\n  key: test-oauth-token\n  host: " + apiURL + "/v1/\n"
		if err := os.WriteFile(filepath.Join(home, ".bex", "cli.yaml"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(buildBex(), "logout")
	command.Env = append(withoutRenderEnv(os.Environ()), "HOME="+home, "BEX_HOST="+apiURL+"/v1/", "BEX_NO_UPDATE_NOTIFIER=1")
	command.Env = append(command.Env, env...)
	return command
}

// A logout whose token revocation fails tells the user to revoke it in the Bex
// dashboard (w2/082).
func TestLogoutRevokeFailureNamesBex(t *testing.T) {
	api := httptest.NewServer(http.NotFoundHandler()) // the revoke answers 404
	t.Cleanup(api.Close)
	output, err := logoutCommand(t, api.URL, true).CombinedOutput()
	if err != nil {
		t.Fatalf("logout: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "revoke your token in the Bex dashboard: https://dashboard.bex.co/settings#cli-tokens") || strings.Contains(string(output), "Render dashboard") {
		t.Fatalf("logout output = %q", output)
	}
}

// w32/009: `logout` names the variable the user set. The launcher fills
// RENDER_API_KEY from BEX_API_KEY or BEX_ACCESS_TOKEN (w7/m426), and
// upstream's copy named its own variable, which such a user cannot find in
// their environment. A RENDER_API_KEY the user did set keeps upstream's name,
// unless Render issued it: bex withholds that one (w8-routine/481).
func TestLogoutNamesTheVariableTheUserSet(t *testing.T) {
	const (
		bexKey      = "BEX_API_KEY=bex_test-key-id_test-key-secret"
		bexToken    = "BEX_ACCESS_TOKEN=test-access-token"
		renderKey   = "RENDER_API_KEY=bex_user-key-id_user-key-secret"
		renderIssue = "RENDER_API_KEY=rnd_user"
	)
	for _, tc := range []struct {
		name   string
		stored bool // a stored login, whose revoke answers revoke
		revoke int
		env    []string
		want   string
		absent string
	}{
		{name: "bex token, no stored login", env: []string{bexToken},
			want:   "You are authenticated via the BEX_ACCESS_TOKEN environment variable.\n",
			absent: "RENDER_API_KEY"},
		{name: "the user's own upstream key", env: []string{renderKey},
			want:   "You are authenticated via the RENDER_API_KEY environment variable.\n",
			absent: "BEX_ACCESS_TOKEN"},
		{name: "both set: upstream's key is the one in force", env: []string{bexToken, renderKey},
			want:   "You are authenticated via the RENDER_API_KEY environment variable.\n",
			absent: "BEX_ACCESS_TOKEN"},
		{name: "bex token and a stored login, revoked", stored: true, revoke: http.StatusNoContent, env: []string{bexToken},
			want:   "OAuth credentials cleared. Note: BEX_ACCESS_TOKEN is still set in your environment.\n",
			absent: "RENDER_API_KEY"},
		{name: "bex token and a stored login, revoke fails", stored: true, revoke: http.StatusNotFound, env: []string{bexToken},
			want:   "settings#cli-tokens\nNote: BEX_ACCESS_TOKEN is still set in your environment.\n",
			absent: "RENDER_API_KEY"},
		{name: "bex api key, no stored login", env: []string{bexKey},
			want:   "You are authenticated via the BEX_API_KEY environment variable.\n",
			absent: "RENDER_API_KEY"},
		{name: "bex api key and bex token: the key is the one in force", env: []string{bexToken, bexKey},
			want:   "You are authenticated via the BEX_API_KEY environment variable.\n",
			absent: "BEX_ACCESS_TOKEN"},
		{name: "bex api key beside the user's own upstream key", env: []string{bexKey, renderKey},
			want:   "You are authenticated via the RENDER_API_KEY environment variable.\n",
			absent: "BEX_API_KEY"},
		{name: "bex api key and a stored login, revoked", stored: true, revoke: http.StatusNoContent, env: []string{bexKey},
			want:   "OAuth credentials cleared. Note: BEX_API_KEY is still set in your environment.\n",
			absent: "RENDER_API_KEY"},
		{name: "bex api key and a stored login, revoke fails", stored: true, revoke: http.StatusNotFound, env: []string{bexKey},
			want:   "settings#cli-tokens\nNote: BEX_API_KEY is still set in your environment.\n",
			absent: "RENDER_API_KEY"},
		{name: "a Render-issued key and a stored login, revoked", stored: true, revoke: http.StatusNoContent, env: []string{renderIssue},
			want:   "Successfully logged out of Bex.\n",
			absent: "RENDER_API_KEY"},
		{name: "a Render-issued key beside bex token: the token is the one in force", env: []string{bexToken, renderIssue},
			want:   "You are authenticated via the BEX_ACCESS_TOKEN environment variable.\n",
			absent: "RENDER_API_KEY"},
		{name: "a Render-issued key alone", env: []string{renderIssue},
			want:   "You are not currently logged in. Run `bex login` to authenticate.\n",
			absent: "RENDER_API_KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(cmp.Or(tc.revoke, http.StatusNotFound))
			}))
			t.Cleanup(api.Close)
			command := logoutCommand(t, api.URL, tc.stored, tc.env...)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			if err := command.Run(); err != nil {
				t.Fatalf("logout: %v\nstderr: %s", err, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) || strings.Contains(stdout.String(), tc.absent) {
				t.Fatalf("logout stdout = %q, want %q and no %s", stdout.String(), tc.want, tc.absent)
			}
		})
	}
}

// w32/009: a bad BEX_OUTPUT is reported under its own name. Upstream prints
// the message itself before any command runs, so it reaches neither the
// returned-error nor the stdout rewrite. The launcher does not validate the
// variable: like upstream, help still answers with a bad value.
func TestBadOutputVariableIsNamedAsSet(t *testing.T) {
	api := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(api.Close)
	for _, tc := range []struct {
		env  string
		args []string
		want string
	}{
		{"BEX_OUTPUT=bogus", []string{"services"}, "invalid BEX_OUTPUT value: bogus\n"},
		{"BEX_OUTPUT=bogus", []string{"agent", "list"}, "invalid BEX_OUTPUT value: bogus\n"},
		{"RENDER_OUTPUT=bogus", []string{"services"}, "invalid RENDER_OUTPUT value: bogus\n"},
	} {
		command := bexAgainst(t, api.URL, tc.args...)
		command.Env = append(command.Env, tc.env)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		_ = command.Run()
		if code := command.ProcessState.ExitCode(); code != 1 || stderr.String() != tc.want || stdout.Len() != 0 {
			t.Fatalf("%s bex %s: exit %d, stdout = %q, stderr = %q; want exit 1 and stderr %q",
				tc.env, strings.Join(tc.args, " "), code, stdout.String(), stderr.String(), tc.want)
		}
	}
	help := bexAgainst(t, api.URL, "services", "--help")
	help.Env = append(help.Env, "BEX_OUTPUT=bogus")
	if output, err := help.CombinedOutput(); err != nil || strings.Contains(string(output), "invalid") {
		t.Fatalf("BEX_OUTPUT=bogus bex services --help: %v\n%s", err, output)
	}
}

// w8/255: `psql` without --command in a script answers a usage hint. Upstream
// returns it as one error whose second line reads "Usage: render psql …"; the
// launcher's rewrite did not treat "Usage: " as the start of a command.
func TestPsqlWithoutACommandNamesBex(t *testing.T) {
	api := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(api.Close)
	for _, args := range [][]string{
		{"psql", "dpg-runtime1", "-o", "json"},
		{"psql", "dpg-runtime1", "-o", "text", "--", "-At", "-c", "select 1"},
	} {
		command := bexAgainst(t, api.URL, args...)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		if err := command.Run(); err == nil {
			t.Fatalf("bex %s without --command must fail", strings.Join(args, " "))
		}
		want := `Usage: bex psql <postgresID> --command "SELECT ..." -o json`
		if !strings.Contains(stderr.String(), want) || strings.Contains(stderr.String(), "render psql") {
			t.Fatalf("bex %s: stderr = %q, want %q", strings.Join(args, " "), stderr.String(), want)
		}
	}
}

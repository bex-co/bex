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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// notOfferedRequest is one request of lego/cli/testdata/sandbox-not-offered-contract.json
// with the refusal the pinned Render CLI is given for it.
type notOfferedRequest struct {
	Request struct {
		Method string         `json:"method"`
		Path   string         `json:"path"`
		Query  string         `json:"query"`
		Body   map[string]any `json:"body"`
		Status int            `json:"status"`
	} `json:"request"`
	Refusal map[string]string `json:"refusal"`
}

// send is the request as the pinned client sends it, with token as its bearer
// ("" for none), to path in place of its own.
func (r notOfferedRequest) send(t *testing.T, handler http.Handler, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	if r.Request.Query != "" {
		path += "?" + r.Request.Query
	}
	body := ""
	if r.Request.Body != nil {
		raw, _ := json.Marshal(r.Request.Body)
		body = string(raw)
	}
	return do(t, handler, r.Request.Method, path, token, body)
}

// notOfferedServer is bex-api's composed server (auth gate, scope gate, Render
// request validator, strict decoding) over a sandbox runtime that fails the
// test when a request reaches it: a refusal by name reads no sandbox, and
// neither does a shared-filesystem list or create, which it serves from
// memory (w6/m888).
func notOfferedServer(t *testing.T) http.Handler {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a refused request reached the sandbox runtime: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)
	srv := NewServer(&core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-bex"}, Authz: &fakeChecker{allow: true},
	}, Deps{
		SandboxClient:          sandbox.NewClient(upstream.URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter,

		SandboxSharedFilesystems: &memSharedFilesystems{},
	})
	srv.HydraAdminURL = fakeHydraURL(t)
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

// w3/m747 t004, t005: the requests Render CLI v2.40.0 sends for sandbox ports
// at a public URL and for shared filesystems, both early access on Render and
// not offered by bex, go through the composed server (auth gate, scope gate,
// Render request validator, strict decoding) and each gets the refusal the
// contract records, which lego/cli/sandbox_not_offered_contract_test.go proves
// the pinned client prints. Before, the routes answered the router's bare
// "not found" and the create answered `unknown field "exposedPorts"`. w8/m783
// added v2.41.0's `shared-filesystems create`, whose POST answered the
// router's 405 "method not allowed".
//
// No refusal reads a sandbox: the runtime is never asked, a caller with no
// credential gets the 401 every route gives, and a sandbox id that does not
// exist gets the same answer as one that does, so the refusal tells nobody
// whether an id exists.
//
// w6/m888 t003 serves `shared-filesystems create` and `list`
// (TestPinnedCLISharedFilesystemCommandsAreServed). The contract still records
// their old refusal, which lego/cli's test prints, until t007 rewrites it; a
// sandbox create that mounts one stays refused here.
func TestPinnedCLIPortsAndASharedFilesystemMountAreRefusedByName(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "sandbox-not-offered-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Sandbox  string                       `json:"sandbox"`
		Commands map[string]notOfferedRequest `json:"commands"`
		Routes   map[string]notOfferedRequest `json:"routes"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	requests := maps.Clone(c.Routes)
	maps.Copy(requests, c.Commands)
	maps.DeleteFunc(requests, func(_ string, r notOfferedRequest) bool { return r.Request.Path == "/v1/shared-filesystems" })
	// Every route sandbox.NotOfferedRoutes mounts is in the contract, and so
	// are the two create fields.
	if want := len(sandbox.NotOfferedRoutes) + 2; len(requests) != want {
		t.Fatalf("the contract has %d requests, want %d: one per not-offered route and one per refused create field", len(requests), want)
	}
	handler := notOfferedServer(t)

	otherSandbox := "sbx-" + strings.Repeat("z", 20)
	for name, tc := range requests {
		t.Run(name, func(t *testing.T) {
			rec := tc.send(t, handler, tc.Request.Path, testToken)
			var got map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			if rec.Code != tc.Request.Status {
				t.Fatalf("= %d %s, the pinned CLI was given %d", rec.Code, rec.Body, tc.Request.Status)
			}
			// The CLI prints the code it is given, so one the contract does
			// not carry must not be written.
			for _, key := range []string{"id", "code", "message"} {
				if text, _ := got[key].(string); text != tc.Refusal[key] {
					t.Errorf("%s = %q, the pinned CLI was given %q (%s)", key, text, tc.Refusal[key], rec.Body)
				}
			}
			if strings.Contains(rec.Body.String(), "unknown field") {
				t.Errorf("the refusal leaks the decoder's words: %s", rec.Body)
			}

			if anonymous := tc.send(t, handler, tc.Request.Path, ""); anonymous.Code != http.StatusUnauthorized {
				t.Errorf("with no credential = %d %s, want 401", anonymous.Code, anonymous.Body)
			}
			if other := strings.ReplaceAll(tc.Request.Path, c.Sandbox, otherSandbox); other != tc.Request.Path {
				if again := tc.send(t, handler, other, testToken); again.Code != rec.Code || again.Body.String() != rec.Body.String() {
					t.Errorf("another sandbox id = %d %s, want the same answer as %d %s", again.Code, again.Body, rec.Code, rec.Body)
				}
			}
		})
	}
}

// w6/m888 t003: the pinned CLI's own `shared-filesystems create --name data`
// and `shared-filesystems list` requests, as the contract records them, are
// served through the composed server: the create answers 201 with Render's
// SharedFilesystem, the same create again 200 with the same id, and the list a
// plain array holding it. Neither reads a sandbox, and each needs a credential.
func TestPinnedCLISharedFilesystemCommandsAreServed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "sandbox-not-offered-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Workspace string                       `json:"workspace"`
		Commands  map[string]notOfferedRequest `json:"commands"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	create, list := c.Commands["shared-filesystems create"], c.Commands["shared-filesystems list"]
	if create.Request.Method != http.MethodPost || list.Request.Method != http.MethodGet {
		t.Fatalf("the contract has no shared-filesystems create and list: %+v %+v", create, list)
	}
	name, _ := create.Request.Body["name"].(string)
	handler := notOfferedServer(t)

	first := create.send(t, handler, create.Request.Path, testToken)
	if first.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", first.Code, first.Body)
	}
	created := servedSharedFilesystem(t, first.Body.Bytes(), c.Workspace, name)
	again := create.send(t, handler, create.Request.Path, testToken)
	if again.Code != http.StatusOK {
		t.Fatalf("the same create again = %d %s, want 200", again.Code, again.Body)
	}
	if same := servedSharedFilesystem(t, again.Body.Bytes(), c.Workspace, name); same != created {
		t.Fatalf("the same create again = %+v, want %+v unchanged", same, created)
	}

	listed := list.send(t, handler, list.Request.Path, testToken)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || listed.Code != http.StatusOK || len(items) != 1 {
		t.Fatalf("list = %d %s, want 200 and a plain array of one", listed.Code, listed.Body)
	}
	if got := servedSharedFilesystem(t, items[0], c.Workspace, name); got != created {
		t.Fatalf("listed %+v, want %+v", got, created)
	}
	for _, tc := range []notOfferedRequest{create, list} {
		if anonymous := tc.send(t, handler, tc.Request.Path, ""); anonymous.Code != http.StatusUnauthorized {
			t.Errorf("%s with no credential = %d %s, want 401", tc.Request.Method, anonymous.Code, anonymous.Body)
		}
	}
}

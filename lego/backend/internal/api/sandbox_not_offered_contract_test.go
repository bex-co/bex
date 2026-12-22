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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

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

// servedCommand is one of the contract's served commands: the request the
// pinned client sends and bex-api's answer, which lego/cli's test feeds the
// client.
type servedCommand struct {
	Request struct {
		Method string         `json:"method"`
		Path   string         `json:"path"`
		Query  string         `json:"query"`
		Body   map[string]any `json:"body"`
		Status int            `json:"status"`
	} `json:"request"`
	Again  int             `json:"again"`
	Answer json.RawMessage `json:"answer"`
}

// pinnedCLIContract is lego/cli/testdata/sandbox-not-offered-contract.json:
// the served shared-filesystem commands, and v2.46.0's delete (w6/m1159).
type pinnedCLIContract struct {
	Workspace string                   `json:"workspace"`
	Served    map[string]servedCommand `json:"served"`
	Delete    servedCommand            `json:"delete"`
}

func loadPinnedCLIContract(t *testing.T) pinnedCLIContract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "sandbox-not-offered-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c pinnedCLIContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// send is the request as the pinned client sends it, with token as its bearer.
func (r servedCommand) send(t *testing.T, handler http.Handler, token string) *httptest.ResponseRecorder {
	t.Helper()
	path := r.Request.Path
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

// matchesAnswer checks bex-api's answer against the one the contract feeds
// the pinned client: every field the contract records is there, with the same
// value, except those that differ by run (ids and times), which only have to
// be there. Arrays are compared item by item.
func matchesAnswer(t *testing.T, what string, got []byte, recorded json.RawMessage, varies ...string) {
	t.Helper()
	var want, have any
	if err := json.Unmarshal(recorded, &want); err != nil {
		t.Fatalf("%s: the contract's answer: %v", what, err)
	}
	if err := json.Unmarshal(got, &have); err != nil {
		t.Fatalf("%s: bex-api answered %s: %v", what, got, err)
	}
	var match func(path string, want, have any)
	match = func(path string, want, have any) {
		switch w := want.(type) {
		case map[string]any:
			h, ok := have.(map[string]any)
			if !ok {
				t.Errorf("%s%s = %v, want an object", what, path, have)
				return
			}
			for key, value := range w {
				got, present := h[key]
				if !present {
					t.Errorf("%s%s lacks %q, which the contract's answer has", what, path, key)
					continue
				}
				if slices.Contains(varies, key) {
					continue
				}
				match(path+"."+key, value, got)
			}
		case []any:
			h, ok := have.([]any)
			if !ok || len(h) != len(w) {
				t.Errorf("%s%s = %v, want %d items", what, path, have, len(w))
				return
			}
			for i := range w {
				match(fmt.Sprintf("%s[%d]", path, i), w[i], h[i])
			}
		default:
			if !reflect.DeepEqual(want, have) {
				t.Errorf("%s%s = %v, the contract's answer has %v", what, path, have, want)
			}
		}
	}
	match("", want, have)
}

// w6/m888 t003, t004, t007: the pinned CLI's own `shared-filesystems create
// --name data`, `sfs list` and `sandboxes create --shared-filesystem
// data:/data` requests, as the contract records them, are served through the
// composed server: the create answers 201, then 200 with the same id; the
// list a plain array holding it; and the sandbox create 201 with the mount,
// which the store's agent provisioned and OpenSandbox was asked to mount.
// Each answer carries every field of the one lego/cli's test feeds the pinned
// client, with the same values, ids and times aside. Each needs a credential.
func TestPinnedCLISharedFilesystemCommandsAreServed(t *testing.T) {
	c := loadPinnedCLIContract(t)
	create, list, mount := c.Served["shared-filesystems create"], c.Served["sfs list"], c.Served["sandboxes create --shared-filesystem"]
	if create.Request.Method != http.MethodPost || list.Request.Method != http.MethodGet || mount.Request.Method != http.MethodPost {
		t.Fatalf("the contract serves no shared-filesystems create, sfs list and sandboxes create --shared-filesystem: %+v", c.Served)
	}
	name, _ := create.Request.Body["name"].(string)
	served := newServedMounts(t)

	first := create.send(t, served.handler, testToken)
	if first.Code != create.Request.Status || first.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", first.Code, first.Body)
	}
	created := servedSharedFilesystem(t, first.Body.Bytes(), c.Workspace, name)
	matchesAnswer(t, "create", first.Body.Bytes(), create.Answer, "id", "createdAt")
	again := create.send(t, served.handler, testToken)
	if again.Code != create.Again || again.Code != http.StatusOK {
		t.Fatalf("the same create again = %d %s, want 200", again.Code, again.Body)
	}
	if same := servedSharedFilesystem(t, again.Body.Bytes(), c.Workspace, name); same != created {
		t.Fatalf("the same create again = %+v, want %+v unchanged", same, created)
	}

	listed := list.send(t, served.handler, testToken)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || listed.Code != list.Request.Status || len(items) != 1 {
		t.Fatalf("list = %d %s, want 200 and a plain array of one", listed.Code, listed.Body)
	}
	if got := servedSharedFilesystem(t, items[0], c.Workspace, name); got != created {
		t.Fatalf("listed %+v, want %+v", got, created)
	}
	matchesAnswer(t, "list", listed.Body.Bytes(), list.Answer, "id", "createdAt")

	sandboxAnswer := mount.send(t, served.handler, testToken)
	if sandboxAnswer.Code != mount.Request.Status || sandboxAnswer.Code != http.StatusCreated {
		t.Fatalf("sandboxes create --shared-filesystem = %d %s, want 201", sandboxAnswer.Code, sandboxAnswer.Body)
	}
	matchesAnswer(t, "sandboxes create", sandboxAnswer.Body.Bytes(), mount.Answer, "id", "createdAt", "sandboxGroupId")
	var box struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(sandboxAnswer.Body.Bytes(), &box)
	if got := served.agentCalls(); !slices.Equal(got, []string{c.Workspace + "/" + created.ID}) {
		t.Fatalf("store agent calls = %v, want one for %s", got, created.ID)
	}
	if got := served.mountedVolumes(t, box.ID); !slices.Equal(got, []string{"shared-filesystems:" + created.ID + "@/data"}) {
		t.Fatalf("OpenSandbox was asked for volumes %v, want %s's directory at /data", got, created.ID)
	}

	for _, tc := range []servedCommand{create, list, mount} {
		if anonymous := tc.send(t, served.handler, ""); anonymous.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with no credential = %d %s, want 401", tc.Request.Method, tc.Request.Path, anonymous.Code, anonymous.Body)
		}
	}
}

// w6/m1159: Render CLI v2.46.0's `sfs delete <name> --confirm` finds the
// filesystem in the list, then sends the contract's DELETE for its id. The
// composed server answers it 204 with no body (w8-routine/m986), the list no
// longer holds the filesystem, and the same delete again answers the
// contract's 404.
func TestPinnedCLISharedFilesystemDeleteIsServed(t *testing.T) {
	c := loadPinnedCLIContract(t)
	create, list, del := c.Served["shared-filesystems create"], c.Served["sfs list"], c.Delete
	if del.Request.Method != http.MethodDelete || !strings.HasPrefix(del.Request.Path, list.Request.Path+"/sfs-") {
		t.Fatalf("the contract records no sfs delete of a listed filesystem: %+v", del.Request)
	}
	name, _ := create.Request.Body["name"].(string)
	served := newServedMounts(t)
	created := servedSharedFilesystem(t, create.send(t, served.handler, testToken).Body.Bytes(), c.Workspace, name)

	path := list.Request.Path + "/" + created.ID
	if got := do(t, served.handler, del.Request.Method, path, testToken, ""); got.Code != del.Request.Status || got.Body.Len() != 0 {
		t.Fatalf("DELETE %s = %d %q, want the contract's %d with no body", path, got.Code, got.Body, del.Request.Status)
	}
	listed := list.send(t, served.handler, testToken)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || len(items) != 0 {
		t.Fatalf("list after the delete = %d %s, want an empty array", listed.Code, listed.Body)
	}
	if again := do(t, served.handler, del.Request.Method, path, testToken, ""); again.Code != del.Again {
		t.Fatalf("the same DELETE again = %d %s, want the contract's %d", again.Code, again.Body, del.Again)
	}
}

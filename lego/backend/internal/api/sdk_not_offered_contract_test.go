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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// w22/053: the run operation `sync` of the generated clients'
// connect-sandbox-run, as internal/sandbox/testdata/sdk-v1.18.0-contract.json
// records it, goes through the composed server and gets the refusal the
// contract names: a sentence saying the operation is not offered, which both
// SDKs raise as a ClientError carrying it. The pinned enum admits the
// operation to the service, which refuses it before reading or resuming the
// sandbox. Shared filesystems are served since w6/m888
// (TestSDKSharedFilesystemCallsAreServed), sandbox ports since w22/m939
// (TestSDKPortsCallsAreServed), and the run operation `session` since
// w22/m1208 (internal/sandbox/connect_session_test.go).
//
// Every refusal is a refused input of an operation bex serves (a create
// field, a run operation), so it answers 400 on its own route: bex mounts no
// route only to refuse it.
func TestSDKNotOfferedCallsAreRefusedByName(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.18.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		NotOffered struct {
			Requests map[string]struct {
				Method  string          `json:"method"`
				Path    string          `json:"path"`
				Body    json.RawMessage `json:"body"`
				Refusal struct {
					Status  int    `json:"status"`
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"refusal"`
			} `json:"requests"`
		} `json:"notOffered"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	handler := notOfferedServer(t)
	bind := strings.NewReplacer("$SANDBOX", "sbx-"+strings.Repeat("s", 20), "$OWNER", "tea-bex").Replace
	if _, refused := c.NotOffered.Requests["runs.session"]; refused {
		t.Error("the contract still refuses runs.session, which bex serves since w22/m1208")
	}

	for name, tc := range c.NotOffered.Requests {
		if tc.Refusal.Status != http.StatusBadRequest {
			t.Errorf("%s is refused with %d, want the 400 of a refused input on a route bex serves", name, tc.Refusal.Status)
		}
		t.Run(name, func(t *testing.T) {
			body := ""
			if len(tc.Body) > 0 {
				body = bind(string(tc.Body))
			}
			rec := do(t, handler, tc.Method, "/v1"+bind(tc.Path), testToken, body)
			// Python parses the body as JSON before it raises, and both SDKs
			// put its message in the error.
			var got struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("= %d %q, which is not the JSON error the SDKs parse: %v", rec.Code, rec.Body, err)
			}
			if rec.Code != tc.Refusal.Status || got.Message != tc.Refusal.Message || got.Code != tc.Refusal.Code {
				t.Errorf("= %d %s, want %d with code %q and message %q", rec.Code, rec.Body, tc.Refusal.Status, tc.Refusal.Code, tc.Refusal.Message)
			}
			if anonymous := do(t, handler, tc.Method, "/v1"+bind(tc.Path), "", body); anonymous.Code != http.StatusUnauthorized {
				t.Errorf("with no credential = %d %s, want 401", anonymous.Code, anonymous.Body)
			}
		})
	}
}

// The pinned path enum rejects an unknown operation at the REST gate.
func TestRenderRunOperationRejectsValueOutsidePinnedEnum(t *testing.T) {
	rec := do(t, notOfferedServer(t), http.MethodPost, "/v1/sandboxes/sbx-"+strings.Repeat("s", 20)+"/runs/attach/token?ownerId=tea-bex", testToken, "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "operation must be one of sync|stream|session") {
		t.Errorf("an unknown run operation = %d %s, want the gate's 400 naming the enum", rec.Code, rec.Body)
	}
}

// w6/m888 t003, t004, t007: the SDK v1.13.0 sharedFilesystems.create() and
// list() requests and a sandbox create that mounts one, as the contract
// records them, go through the composed server: create answers 201 with
// Render's SharedFilesystem, the same create again 200 with the same id (both
// statuses the SDK accepts), list a plain array holding it, and the sandbox
// create 201 with the mount, which the store's agent provisioned and
// OpenSandbox was asked to mount, and which a read of the sandbox answers.
//
// w6/325: what Python v1.17.0 and TypeScript v1.18.0 added (w8-routine/m986).
// A read-only mount answers readOnly: true and OpenSandbox was asked for a
// read-only volume. The delete answers the contract's 409
// shared_filesystem_in_use while a sandbox that has not ended mounts the
// filesystem, then 204 (the store's agent purges it after the answer), and
// then the 404 both SDKs raise as SharedFilesystemNotFoundError.
func TestSDKSharedFilesystemCallsAreServed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.18.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	type request struct {
		Method  string          `json:"method"`
		Path    string          `json:"path"`
		Body    json.RawMessage `json:"body"`
		Success []int           `json:"success"`
	}
	var c struct {
		Codes []struct {
			Code   string `json:"code"`
			Status int    `json:"status"`
		} `json:"codes"`
		Statuses []struct {
			ID     string `json:"id"`
			Status int    `json:"status"`
		} `json:"statuses"`
		Requests struct {
			Create   request `json:"sharedFilesystems.create"`
			List     request `json:"sharedFilesystems.list"`
			Mount    request `json:"create(sharedFilesystems)"`
			ReadOnly request `json:"create(sharedFilesystems readOnly)"`
			Delete   request `json:"sharedFilesystems.delete"`
		} `json:"requests"`
		NotOffered struct {
			Requests map[string]json.RawMessage `json:"requests"`
		} `json:"notOffered"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	create, list, mount := c.Requests.Create, c.Requests.List, c.Requests.Mount
	readOnly, remove := c.Requests.ReadOnly, c.Requests.Delete
	if create.Method != http.MethodPost || list.Method != http.MethodGet || mount.Method != http.MethodPost ||
		readOnly.Method != http.MethodPost || remove.Method != http.MethodDelete {
		t.Fatalf("the contract has no served sharedFilesystems.create, list, delete, create(sharedFilesystems) and its readOnly: %+v %+v %+v %+v %+v",
			create, list, remove, mount, readOnly)
	}
	inUse, gone := 0, 0
	for _, row := range c.Codes {
		if row.Code == sandbox.CodeSharedFilesystemInUse {
			inUse = row.Status
		}
	}
	for _, row := range c.Statuses {
		if row.ID == "sharedFilesystemPath404" {
			gone = row.Status
		}
	}
	if inUse == 0 || gone == 0 {
		t.Fatalf("the contract maps no shared_filesystem_in_use code (%d) or sharedFilesystemPath404 status (%d)", inUse, gone)
	}
	for name := range c.NotOffered.Requests {
		if strings.Contains(strings.ToLower(name), "sharedfilesystem") {
			t.Errorf("the contract still refuses %s", name)
		}
	}
	bind := strings.NewReplacer("$OWNER", "tea-bex").Replace
	bindID := func(path, id string) string { return strings.ReplaceAll(path, "$SFS", id) }
	var body struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(create.Body, &body); err != nil {
		t.Fatal(err)
	}
	served := newServedMounts(t)
	send := func(r request) *httptest.ResponseRecorder {
		t.Helper()
		payload := ""
		if len(r.Body) > 0 {
			payload = bind(string(r.Body))
		}
		rec := do(t, served.handler, r.Method, "/v1"+bind(r.Path), testToken, payload)
		if !slices.Contains(r.Success, rec.Code) {
			t.Fatalf("%s %s = %d %s, which the SDK does not accept (%v)", r.Method, r.Path, rec.Code, rec.Body, r.Success)
		}
		return rec
	}

	first := send(create)
	again := send(create)
	if first.Code != http.StatusCreated || again.Code != http.StatusOK {
		t.Fatalf("create twice = %d then %d, want 201 then 200", first.Code, again.Code)
	}
	created := servedSharedFilesystem(t, first.Body.Bytes(), "tea-bex", body.Name)
	if same := servedSharedFilesystem(t, again.Body.Bytes(), "tea-bex", body.Name); same != created {
		t.Fatalf("the same create again = %+v, want %+v unchanged", same, created)
	}
	listed := send(list)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || len(items) != 1 {
		t.Fatalf("list = %s, want a plain array of one", listed.Body)
	}
	if got := servedSharedFilesystem(t, items[0], "tea-bex", body.Name); got != created {
		t.Fatalf("listed %+v, want %+v", got, created)
	}

	var mounts struct {
		SharedFilesystems []sandbox.SandboxSharedFilesystem `json:"sharedFilesystems"`
	}
	if err := json.Unmarshal(mount.Body, &mounts); err != nil || len(mounts.SharedFilesystems) != 1 {
		t.Fatalf("the contract's create(sharedFilesystems) body %s mounts no filesystem", mount.Body)
	}
	want := mounts.SharedFilesystems[0]
	sandboxAnswer := send(mount)
	var box struct {
		ID                string                            `json:"id"`
		SharedFilesystems []sandbox.SandboxSharedFilesystem `json:"sharedFilesystems"`
	}
	if err := json.Unmarshal(sandboxAnswer.Body.Bytes(), &box); err != nil || !slices.Equal(box.SharedFilesystems, mounts.SharedFilesystems) {
		t.Fatalf("create(sharedFilesystems) = %s, want sharedFilesystems %+v", sandboxAnswer.Body, mounts.SharedFilesystems)
	}
	if got := served.agentCalls(); !slices.Equal(got, []string{"tea-bex/" + created.ID}) {
		t.Fatalf("store agent calls = %v, want one for the filesystem %s", got, created.ID)
	}
	if got := served.mountedVolumes(t, box.ID); !slices.Equal(got, []string{"shared-filesystems:" + created.ID + "@" + want.MountPath}) {
		t.Fatalf("OpenSandbox was asked for volumes %v, want %s's directory at %s", got, created.ID, want.MountPath)
	}
	read := do(t, served.handler, http.MethodGet, "/v1/sandboxes/"+box.ID+"?ownerId=tea-bex", testToken, "")
	box.SharedFilesystems = nil
	if err := json.Unmarshal(read.Body.Bytes(), &box); err != nil || read.Code != http.StatusOK || !slices.Equal(box.SharedFilesystems, mounts.SharedFilesystems) {
		t.Fatalf("get after the create = %d %s, want sharedFilesystems %+v", read.Code, read.Body, mounts.SharedFilesystems)
	}
	if strings.Contains(read.Body.String(), "readOnly") {
		t.Fatalf("a writable mount reads %s, want no readOnly, which Python reads as read_only=False", read.Body)
	}

	var roMounts struct {
		SharedFilesystems []sandbox.SandboxSharedFilesystem `json:"sharedFilesystems"`
	}
	if err := json.Unmarshal(readOnly.Body, &roMounts); err != nil || len(roMounts.SharedFilesystems) != 1 || !roMounts.SharedFilesystems[0].ReadOnly {
		t.Fatalf("the contract's create(sharedFilesystems readOnly) body %s mounts no filesystem read-only", readOnly.Body)
	}
	roAnswer := send(readOnly)
	var roBox struct {
		ID                string                            `json:"id"`
		SharedFilesystems []sandbox.SandboxSharedFilesystem `json:"sharedFilesystems"`
	}
	if err := json.Unmarshal(roAnswer.Body.Bytes(), &roBox); err != nil || !slices.Equal(roBox.SharedFilesystems, roMounts.SharedFilesystems) {
		t.Fatalf("create(sharedFilesystems readOnly) = %s, want sharedFilesystems %+v", roAnswer.Body, roMounts.SharedFilesystems)
	}
	ro := roMounts.SharedFilesystems[0]
	if got := served.mountedVolumes(t, roBox.ID); !slices.Equal(got, []string{"shared-filesystems:" + created.ID + "@" + ro.MountPath + ":ro"}) {
		t.Fatalf("OpenSandbox was asked for volumes %v, want %s's directory at %s, read-only", got, created.ID, ro.MountPath)
	}
	read = do(t, served.handler, http.MethodGet, "/v1/sandboxes/"+roBox.ID+"?ownerId=tea-bex", testToken, "")
	roBox.SharedFilesystems = nil
	if err := json.Unmarshal(read.Body.Bytes(), &roBox); err != nil || read.Code != http.StatusOK || !slices.Equal(roBox.SharedFilesystems, roMounts.SharedFilesystems) {
		t.Fatalf("get after the read-only create = %d %s, want sharedFilesystems %+v", read.Code, read.Body, roMounts.SharedFilesystems)
	}

	// The in-memory store reads its mounts from inUse; the store's own read
	// of the sandboxes that have not ended is TestDeleteSharedFilesystemPG's.
	path := "/v1" + bindID(remove.Path, created.ID)
	served.fs.mu.Lock()
	served.fs.inUse = map[string]bool{created.ID: true}
	served.fs.mu.Unlock()
	refused := do(t, served.handler, remove.Method, path, testToken, "")
	var refusal struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(refused.Body.Bytes(), &refusal); err != nil || refused.Code != inUse || refusal.Code != sandbox.CodeSharedFilesystemInUse {
		t.Fatalf("delete while mounted = %d %s, want %d %s", refused.Code, refused.Body, inUse, sandbox.CodeSharedFilesystemInUse)
	}
	served.fs.mu.Lock()
	served.fs.inUse = nil
	served.fs.mu.Unlock()
	if deleted := do(t, served.handler, remove.Method, path, testToken, ""); !slices.Contains(remove.Success, deleted.Code) || deleted.Body.Len() != 0 {
		t.Fatalf("delete once nothing mounts it = %d %q, want %v and no body", deleted.Code, deleted.Body, remove.Success)
	}
	if got := served.purges(t); !slices.Equal(got, []string{"tea-bex/" + created.ID}) {
		t.Fatalf("store agent purges = %v, want one for %s", got, created.ID)
	}
	if again := do(t, served.handler, remove.Method, path, testToken, ""); again.Code != gone {
		t.Fatalf("a second delete = %d %s, want the %d both SDKs raise as SharedFilesystemNotFoundError", again.Code, again.Body, gone)
	}
	if listed := send(list); strings.TrimSpace(listed.Body.String()) != "[]" {
		t.Fatalf("list after the delete = %s, want []", listed.Body)
	}
}

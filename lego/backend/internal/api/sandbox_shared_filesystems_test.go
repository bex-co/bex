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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// memSharedFilesystems is sandbox.SharedFilesystemStore over a slice, keyed
// as the table's unique key is (workspace, name).
type memSharedFilesystems struct {
	mu   sync.Mutex
	rows []store.SharedFilesystem
	// inUse are the ids a sandbox that has not ended mounts, which a delete
	// refuses as the store's mount read would.
	inUse map[string]bool
}

func (m *memSharedFilesystems) EnsureSharedFilesystem(_ context.Context, workspaceID, region, name string) (store.SharedFilesystem, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fs := range m.rows {
		if fs.WorkspaceID == workspaceID && fs.Name == name {
			return fs, false, nil
		}
	}
	fs := store.SharedFilesystem{ID: ids.New(ids.SharedFilesystem), WorkspaceID: workspaceID, Name: name, Region: region, CreatedAt: time.Now().UTC()}
	m.rows = append(m.rows, fs)
	return fs, true, nil
}

func (m *memSharedFilesystems) SharedFilesystemWorkspace(_ context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fs := range m.rows {
		if fs.ID == id {
			return fs.WorkspaceID, nil
		}
	}
	return "", store.ErrNotFound
}

func (m *memSharedFilesystems) DeleteSharedFilesystem(_ context.Context, workspaceID, id string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, fs := range m.rows {
		if fs.WorkspaceID != workspaceID || fs.ID != id {
			continue
		}
		if m.inUse[id] {
			return store.ErrSharedFilesystemInUse
		}
		m.rows = slices.Delete(m.rows, i, i+1)
		return nil
	}
	return store.ErrNotFound
}

func (m *memSharedFilesystems) SharedFilesystems(_ context.Context, workspaceID string) ([]store.SharedFilesystem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []store.SharedFilesystem{}
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].WorkspaceID == workspaceID {
			out = append(out, m.rows[i])
		}
	}
	return out, nil
}

// sfsID is Render's shared filesystem id: sfs- and 20 characters.
var sfsID = regexp.MustCompile(`^sfs-[0-9a-v]{20}$`)

// servedSharedFilesystem reads a create's or a list item's body as Render's
// SharedFilesystem and checks its shape.
func servedSharedFilesystem(t *testing.T, raw []byte, owner, name string) sandbox.SharedFilesystem {
	t.Helper()
	var fs sandbox.SharedFilesystem
	if err := json.Unmarshal(raw, &fs); err != nil {
		t.Fatalf("body %s is not a shared filesystem: %v", raw, err)
	}
	if !sfsID.MatchString(fs.ID) || fs.OwnerID != owner || fs.Name != name || fs.Region != "oregon" || fs.CreatedAt.IsZero() {
		t.Fatalf("shared filesystem = %s, want an sfs- id, ownerId %s, name %s, region oregon and createdAt", raw, owner, name)
	}
	return fs
}

// servedMounts is bex-api's composed server with shared filesystems served
// end to end (w6/m888 t007): the filesystems and the sandbox records in
// memory, a store agent and an OpenSandbox runtime of its own, which record
// what they are asked.
type servedMounts struct {
	handler http.Handler
	fs      *memSharedFilesystems
	mu      sync.Mutex
	agent   []string          // "<workspace>/<sfs id>" of each agent PUT
	purged  []string          // "<workspace>/<sfs id>" of each agent DELETE
	creates []json.RawMessage // each OpenSandbox create's body
}

func newServedMounts(t *testing.T) *servedMounts {
	t.Helper()
	s := &servedMounts{fs: &memSharedFilesystems{}}
	runtime := fakeOpenSandboxServer(t)
	recording := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/sandboxes" {
			body, _ := io.ReadAll(r.Body)
			s.mu.Lock()
			s.creates = append(s.creates, body)
			s.mu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		runtime.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(recording.Close)
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, id, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/v1/workspaces/"), "/filesystems/")
		switch {
		case !ok:
			http.NotFound(w, r)
		case r.Method == http.MethodDelete:
			// A deleted filesystem's purge, after the delete answered
			// (w8-routine/m986).
			s.mu.Lock()
			s.purged = append(s.purged, ws+"/"+id)
			s.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut:
			s.mu.Lock()
			s.agent = append(s.agent, ws+"/"+id)
			s.mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"workspaceId":%q,"id":%q,"usedBytes":0,"limitBytes":107374182400}`, ws, id)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(agent.Close)
	records := newConformSandboxStore("tea-bex")
	s.handler, _ = serverWith(t, &core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-bex"}, Authz: &fakeChecker{allow: true},
	}, Deps{
		SandboxClient:                sandbox.NewClient(recording.URL),
		SandboxTemplates:             map[string]sandbox.Template{"base": {Image: "alpine:3", Entrypoint: []string{"sh"}, CPU: "1", Memory: "2Gi"}},
		SandboxDefaultTemplate:       "base",
		SandboxDefaultPlan:           sandbox.Plan1C2G,
		SandboxGroups:                records,
		SandboxRecords:               records,
		SandboxSharedFilesystems:     s.fs,
		SandboxSharedFilesystemAgent: sandbox.NewSharedFilesystemAgent(agent.URL),
	})
	return s
}

// mountedVolumes waits for the OpenSandbox create of the sandbox stamped
// publicID, which runs after the create answers, and returns the subPath and
// mountPath of each volume it asked for, with ":ro" after a read-only one.
func (s *servedMounts) mountedVolumes(t *testing.T, publicID string) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		creates := slices.Clone(s.creates)
		s.mu.Unlock()
		for _, raw := range creates {
			var body struct {
				Metadata map[string]string `json:"metadata"`
				Volumes  []struct {
					MountPath string `json:"mountPath"`
					SubPath   string `json:"subPath"`
					ReadOnly  bool   `json:"readOnly"`
					PVC       struct {
						ClaimName string `json:"claimName"`
					} `json:"pvc"`
				} `json:"volumes"`
			}
			if json.Unmarshal(raw, &body) != nil || body.Metadata["bex.co/sandbox-id"] != publicID {
				continue
			}
			var out []string
			for _, v := range body.Volumes {
				volume := v.PVC.ClaimName + ":" + v.SubPath + "@" + v.MountPath
				if v.ReadOnly {
					volume += ":ro"
				}
				out = append(out, volume)
			}
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("OpenSandbox was never asked to create %s", publicID)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *servedMounts) agentCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.agent)
}

// purges waits for the store agent's purge of one deleted filesystem, which
// runs after the delete answers, and returns every purge it was asked for.
func (s *servedMounts) purges(t *testing.T) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		purged := slices.Clone(s.purged)
		s.mu.Unlock()
		if len(purged) > 0 {
			return purged
		}
		if time.Now().After(deadline) {
			t.Fatal("the store agent was never asked to purge the deleted filesystem")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// sharedFilesystemKeyServer is bex-api with sandboxes wired (over a runtime
// that fails the test when asked: neither route reads a sandbox), shared
// filesystems in memory, scoped key grants the test edits, and an audit sink.
func sharedFilesystemKeyServer(t *testing.T) (*Server, *grantStore, *fakeAuditSink) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a shared-filesystem request reached the sandbox runtime: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	sink := &fakeAuditSink{}
	base := &core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default", KeyGrants: grants, Audit: sink,
		Workspace: fakeWorkspace{"key-sfs": "tea-bex"}, Authz: &fakeChecker{allow: true},
	}
	srv := NewServer(base, Deps{
		SandboxClient:            sandbox.NewClient(upstream.URL),
		SandboxSharedFilesystems: &memSharedFilesystems{},
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv, grants, sink
}

// w6/m888 t003: Render's "Shared filesystems" key permission gates both
// operations, and nothing else does. A Read key lists and is refused the
// create; Read & write creates (201, then 200 with the same id); a key with
// neither level, even one with Sandboxes Read & write, is refused both. Each
// refusal is Render's 403 naming the permission, and writes one denied audit
// row naming the operation.
func TestSharedFilesystemsNeedTheirOwnKeyPermission(t *testing.T) {
	srv, grants, sink := sharedFilesystemKeyServer(t)
	key := keyOf("key-sfs")
	const list, create = "/v1/shared-filesystems?ownerId=tea-bex", `{"ownerId":"tea-bex","name":"data"}`
	denials := func() []core.AuditEvent {
		var out []core.AuditEvent
		for _, ev := range auditOfVerb(sink.events, core.AuditVerbScopeClass) {
			if ev.Outcome == core.AuditDenied {
				out = append(out, ev)
			}
		}
		return out
	}
	refused := func(t *testing.T, method, path, body, op, action string) {
		t.Helper()
		before := len(denials())
		status, got := restAs(t, srv, key, method, path, body)
		if !grantRefused(status, got) {
			t.Fatalf("%s %s = %d %v, want 403 %s", method, path, status, got, core.KeyPermissionDeniedCode)
		}
		if msg, _ := got["message"].(string); !strings.Contains(msg, action) {
			t.Errorf("refusal %v does not name %q", got, action)
		}
		rows := denials()
		if len(rows) != before+1 || !strings.Contains(rows[len(rows)-1].Target, op) {
			t.Fatalf("denied audit rows = %+v, want one more naming %s", rows, op)
		}
	}

	grants.set(key.Subject, grantOf("sandboxes:read_write", "sandbox_execution:execute", "sandbox_credentials:write"))
	refused(t, http.MethodGet, list, "", "REST GET /v1/shared-filesystems", "List shared filesystems")
	refused(t, http.MethodPost, "/v1/shared-filesystems", create, "REST POST /v1/shared-filesystems", "Create shared filesystems")

	grants.set(key.Subject, grantOf("shared_filesystems:read"))
	refused(t, http.MethodPost, "/v1/shared-filesystems", create, "REST POST /v1/shared-filesystems", "Create shared filesystems")
	status, body := restAs(t, srv, key, http.MethodGet, list, "")
	if status != http.StatusOK {
		t.Fatalf("Read key list = %d %v, want 200", status, body)
	}

	grants.set(key.Subject, grantOf("shared_filesystems:read_write"))
	before := len(denials())
	first, firstBody := restAs(t, srv, key, http.MethodPost, "/v1/shared-filesystems", create)
	again, againBody := restAs(t, srv, key, http.MethodPost, "/v1/shared-filesystems", create)
	if first != http.StatusCreated || again != http.StatusOK || firstBody["id"] != againBody["id"] {
		t.Fatalf("Read & write key creates = %d %v then %d %v, want 201 then 200 with the same id", first, firstBody, again, againBody)
	}
	if len(denials()) != before {
		t.Fatalf("an allowed create wrote a denial: %+v", denials())
	}

	grants.set(key.Subject, grantOf("shared_filesystems:read"))
	req := httptest.NewRequest(http.MethodGet, list, nil).WithContext(core.WithIdentity(context.Background(), key))
	rec := httptest.NewRecorder()
	mux := srv.restHandler()
	srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
	var items []json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil || rec.Code != http.StatusOK || len(items) != 1 {
		t.Fatalf("Read key list = %d %s, want a plain array with the one filesystem", rec.Code, rec.Body)
	}
	if fs := servedSharedFilesystem(t, items[0], "tea-bex", "data"); fs.ID != firstBody["id"] {
		t.Fatalf("listed %s, want the created %v", fs.ID, firstBody["id"])
	}

	// w8-routine/m986: the delete, Render CLI v2.46.0's `DELETE
	// /shared-filesystems/{id}` with no owner and no body, is the Read &
	// write level's too.
	del := fmt.Sprintf("/v1/shared-filesystems/%v", firstBody["id"])
	refused(t, http.MethodDelete, del, "", "REST DELETE /v1/shared-filesystems/{sharedFilesystemId}", "Delete shared filesystems")
	grants.set(key.Subject, grantOf("sandboxes:read_write", "sandbox_execution:execute", "sandbox_credentials:write"))
	refused(t, http.MethodDelete, del, "", "REST DELETE /v1/shared-filesystems/{sharedFilesystemId}", "Delete shared filesystems")
	grants.set(key.Subject, grantOf("shared_filesystems:read_write"))
	if status, body := restAs(t, srv, key, http.MethodDelete, del, ""); status != http.StatusNoContent {
		t.Fatalf("Read & write key delete = %d %v, want 204", status, body)
	}
	if status, body := restAs(t, srv, key, http.MethodDelete, del, ""); status != http.StatusNotFound || body["message"] != "shared filesystem not found" {
		t.Fatalf("a second delete = %d %v, want Render's 404 \"shared filesystem not found\"", status, body)
	}
}
